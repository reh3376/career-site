package handlers

import (
	"context"
	"errors"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
	"github.com/reh3376/career-site/services/api/internal/servicetoken"
	"github.com/reh3376/career-site/services/api/internal/users"
)

// The codebook (FSD FR-PMD-16, GetPmCodebook): what each dataset's
// columns hold and what a query may do with them, and every item the
// survey has asked across form versions by canonical id.
//
// pmdColumns is the column whitelist: every column a token can read,
// in the order the view gives it. It is written by hand, because a
// column's meaning, its answers and whether it is free text are not in
// the database, and TestTheCodebookListsEveryColumnOfEveryView holds it
// to the views, so a column cannot be added to a view and served
// without being described here first.

// pmdCodebookVersion names the codebook's columns and their rules.
// TestTheCodebookVersionNamesItsColumns pins a fingerprint of
// pmdColumns to it: changing a column means a new version.
const pmdCodebookVersion = "pmw-codebook-2"

// Column types, as the codebook names them.
const (
	colString = "string"
	colInt    = "int"
	colNumber = "number"
	colBool   = "bool"
	colTime   = "time"
	colEnum   = "enum"
)

// pmdVocab is what a column's allowed values come from: the stored and
// served form versions, and the items of the version asked about.
type pmdVocab struct {
	formVersions, consentVersions []string
	items                         []pmworkflow.CodebookItem
}

func (v *pmdVocab) options(id string) []any {
	for _, it := range v.items {
		if it.Kind == pmworkflow.KindProfile && it.ID == id {
			return anyOf(it.Options)
		}
	}
	return nil
}

// ids is the item ids of one kind, in the form's order, and fields is
// one field of each task, without repeats (sections, groups, units).
func (v *pmdVocab) ids(kind string) []any {
	var out []string
	for _, it := range v.items {
		if it.Kind == kind {
			out = append(out, it.ID)
		}
	}
	return anyOf(out)
}

func (v *pmdVocab) taskField(get func(pmworkflow.CodebookItem) string) []any {
	var out []string
	for _, it := range v.items {
		if it.Kind == pmworkflow.KindTask && !slices.Contains(out, get(it)) {
			out = append(out, get(it))
		}
	}
	return anyOf(out)
}

// canonical is every id a canonical_id column can hold. The company
// question is an item and has no row of its own (its answer is the
// company columns), so its id is in no such column.
func (v *pmdVocab) canonical() []any {
	out := make([]string, 0, len(v.items))
	for _, it := range v.items {
		if it.Kind == pmworkflow.KindProfile && it.ID == pmworkflow.CompanyItemID {
			continue
		}
		out = append(out, it.CanonicalID())
	}
	return anyOf(out)
}

func anyOf[T any](xs []T) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

func fixed(xs ...any) func(*pmdVocab) []any { return func(*pmdVocab) []any { return xs } }

// pmdCol describes one column.
type pmdCol struct {
	name, typ, desc string
	nullable        bool
	// freeText is text the respondent typed: never a group key.
	freeText bool
	// ordered is an enum whose allowed values are a range.
	ordered bool
	// identifying is a column that can name a respondent's firm on its
	// own; scope is the token scope it needs, empty for curated. An
	// identifying column always needs more than curated.
	identifying bool
	scope       string
	values      func(*pmdVocab) []any
	// typed is the one value of the column a respondent may follow with
	// words of their own, stored as "<value>: <words>".
	typed string
}

// needs is the token scope a column is read with.
func (c pmdCol) needs() string {
	if c.scope == "" {
		return servicetoken.ScopeCurated
	}
	return c.scope
}

func (c pmdCol) groupable() bool { return !c.freeText && c.name != "user_id" }

// rowsOnly is a column a token that reads summaries only may not name
// in any part of a query (FR-PMD-21): the respondent's id, which picks
// out one person exactly; what a respondent typed, which can say
// anything; and the company columns, the group id included, which say
// who a group is.
func (c pmdCol) rowsOnly() bool {
	return c.name == "user_id" || c.freeText || c.identifying ||
		slices.ContainsFunc(pmdCompany, func(x pmdCol) bool { return x.name == c.name })
}

// operators follows the query spec: every column takes equality, sets
// and null tests; numbers, times and ordered enums take comparisons and
// ranges; text takes a substring and a prefix, an enum a prefix.
func (c pmdCol) operators() []string {
	ops := []string{"eq", "ne", "in", "nin", "is_null", "not_null"}
	if c.typ == colInt || c.typ == colNumber || c.typ == colTime || (c.typ == colEnum && c.ordered) {
		ops = append(ops, "lt", "lte", "gt", "gte", "between")
	}
	switch c.typ {
	case colString:
		ops = append(ops, "contains", "starts_with")
	case colEnum:
		ops = append(ops, "starts_with")
	}
	return ops
}

// measures is what a grouped query can take of the column.
func (c pmdCol) measures() []string {
	switch c.typ {
	case colInt, colNumber:
		m := []string{"count", "sum", "mean", "min", "max", "median", "p25", "p75", "p90", "stddev"}
		if c.values != nil {
			m = append(m, "dist")
		}
		return m
	case colEnum:
		return []string{"count", "dist", "mode"}
	case colBool:
		return []string{"count", "dist"}
	case colTime:
		return []string{"count", "min", "max"}
	}
	return []string{"count"}
}

// pmdRoleOther is the role a respondent may type their own after. The
// view serves it as "Other: " and the words (migration 00085).
const pmdRoleOther = "Other"

var (
	pmdKCR      = fixed("", "keep", "change", "remove")
	pmdUses     = fixed("", "yes", "no")
	pmdPain     = fixed(1, 2, 3, 4, 5)
	pmdStatuses = fixed("", "accepted", "hold")
)

// The columns every child dataset starts with: who answered, when, and
// the two profile answers most often grouped on.
var pmdLead = []pmdCol{
	{name: "user_id", typ: colString, desc: "The respondent's random id: pmw_ and twelve characters, issued when they submitted."},
	{name: "submitted_at", typ: colTime, desc: "When the response was stored."},
	{name: "form_version", typ: colEnum, desc: "The form version the respondent answered.",
		values: func(v *pmdVocab) []any { return anyOf(v.formVersions) }},
	{name: "is_synthetic", typ: colBool, desc: "True for a test run. Only the test scope holds test runs, and it holds nothing else."},
	{name: "review_status", typ: colEnum, values: pmdStatuses,
		desc: "The owner's judgement: empty when not yet reviewed, accepted, or hold. Excluded responses are never served."},
	{name: "usable", typ: colBool, desc: "True for a real response that is not excluded: the usable scope."},
	{name: "curated", typ: colBool, desc: "True for a real response the owner accepted: the curated scope."},
	{name: "role", typ: colEnum, typed: pmdRoleOther,
		desc:   "The respondent's role as chosen; empty when not given. One who chose Other and typed a role has \"Other: \" and what they typed. A token that reads summaries only reads that as Other.",
		values: func(v *pmdVocab) []any { return v.options("role") }},
	{name: "firm_size", typ: colEnum, ordered: true, desc: "People in the respondent's firm, as a range; empty when not given.",
		values: func(v *pmdVocab) []any { return v.options("firm_size") }},
}

func lead(more ...pmdCol) []pmdCol { return append(slices.Clone(pmdLead), more...) }

var pmdCanonical = pmdCol{name: "canonical_id", typ: colEnum, nullable: true, values: (*pmdVocab).canonical,
	desc: "The item's id in every form version: its kind and id, as task.D01. Null for a task or tool the respondent added."}

// The company columns every dataset ends with (migration 00085, the
// owner's decision of 2026-12-16). The group is the one every token
// reads: the same id for everyone at one firm, and not the firm. The
// name and the key say which firm, so they need pmw.read.company.
var pmdCompany = []pmdCol{
	{name: "company_group", typ: colString, nullable: true,
		desc: "An opaque id shared by every respondent who named the same company: cg_ and twelve characters, random, never worked out from the name. Null when no company was asked (form versions before pmw-2026-12-16.4)."},
	{name: "company_name", typ: colString, freeText: true, identifying: true, scope: servicetoken.ScopeCompany,
		desc: "The company as the respondent typed it, cleaned of stray spacing, or as the owner corrected it; empty when none was asked."},
	{name: "company_key", typ: colString, identifying: true, scope: servicetoken.ScopeCompany,
		desc: "The company's grouping key: lower-case words joined by hyphens, with accents, a leading \"the\" and trailing legal forms removed, so spellings of one name share a key; empty when none was asked."},
}

func init() {
	for name, cols := range pmdColumns {
		pmdColumns[name] = append(cols, pmdCompany...)
	}
}

// pmdColumns is every column of every dataset, in the views' order,
// before the company columns init appends to each.
var pmdColumns = map[string][]pmdCol{
	"respondents": {
		pmdLead[0], pmdLead[1], pmdLead[2],
		{name: "consent_version", typ: colEnum, desc: "The consent text the respondent agreed to.",
			values: func(v *pmdVocab) []any { return anyOf(v.consentVersions) }},
		{name: "seconds_to_complete", typ: colInt, nullable: true, desc: "Seconds from opening the form to submitting it, as the page measured; null when not measured."},
		pmdLead[3], pmdLead[4],
		{name: "review_reason", typ: colEnum, values: fixed(""),
			desc: "Why a response was excluded. Only an excluded response has a reason, and none is served, so it is always empty here."},
		{name: "reviewed_at", typ: colTime, nullable: true, desc: "When the owner last judged it; null when not yet reviewed."},
		pmdLead[5], pmdLead[6], pmdLead[7], pmdLead[8],
		{name: "years_pm", typ: colEnum, ordered: true, desc: "Years as a project manager, as a range; empty when not given.",
			values: func(v *pmdVocab) []any { return v.options("years_pm") }},
		{name: "active_jobs", typ: colInt, nullable: true, desc: "Jobs the respondent is running now, 0 to 100; null when not given."},
		{name: "job_size", typ: colEnum, ordered: true, desc: "The respondent's typical job size, as a range; empty when not given.",
			values: func(v *pmdVocab) []any { return v.options("job_size") }},
		{name: "job_types", typ: colString, freeText: true, desc: "The kinds of job the respondent runs, as typed."},
		{name: "support", typ: colString, freeText: true, desc: "Who supports the respondent, as typed."},
		{name: "time_split_other", typ: colString, freeText: true, desc: "What the respondent's Other time is spent on, as typed."},
		{name: "notes", typ: colString, freeText: true, desc: "Anything else the respondent wrote at the end of the form."},
		{name: "answered_tasks", typ: colInt, desc: "Tasks the respondent marked up, the ones they added included."},
		{name: "added_tasks", typ: colInt, desc: "Tasks the respondent added."},
		{name: "tools_used", typ: colInt, desc: "Tools the respondent said they use."},
		{name: "time_split_total", typ: colInt, desc: "The respondent's time split shares added up: about 100 when given, 0 when skipped, never past 150."},
		{name: "updated_at", typ: colTime, desc: "When the response last changed: stored, judged, or moved between the real and test lanes."},
	},
	"tasks": lead(
		pmdCol{name: "section_id", typ: colEnum, desc: "The section the task is in.",
			values: func(v *pmdVocab) []any {
				return v.taskField(func(i pmworkflow.CodebookItem) string { return i.SectionID })
			}},
		pmdCol{name: "task_group", typ: colEnum, desc: "The group the task sits in within its section; empty when none, and for a task the respondent added.",
			values: func(v *pmdVocab) []any { return v.taskField(func(i pmworkflow.CodebookItem) string { return i.Group }) }},
		pmdCol{name: "task_id", typ: colString, desc: "The task's id in its form version, as D01; X01 and up for tasks the respondent added."},
		pmdCol{name: "task_text", typ: colString, freeText: true, desc: "The task as the respondent read it, or as they typed it when they added it."},
		pmdCol{name: "is_added", typ: colBool, desc: "True for a task the respondent added."},
		pmdCol{name: "position", typ: colInt, desc: "The task's place in the form; 1000 and up for tasks the respondent added."},
		pmdCol{name: "kcr", typ: colEnum, values: pmdKCR, desc: "Keep, change or remove, as the respondent marked it; empty when not marked."},
		pmdCol{name: "frequency", typ: colString, freeText: true, desc: "How often the task happens, as typed."},
		pmdCol{name: "hours", typ: colNumber, nullable: true, desc: "Hours spent on the task, 0 to 200, counted in hours_unit; null when not given."},
		pmdCol{name: "hours_unit", typ: colEnum, desc: "What hours is counted in, from the task's section.",
			values: func(v *pmdVocab) []any {
				return v.taskField(func(i pmworkflow.CodebookItem) string { return i.HoursUnit })
			}},
		pmdCol{name: "tools", typ: colString, freeText: true, desc: "The tools used for the task, as typed."},
		pmdCol{name: "pain", typ: colInt, nullable: true, ordered: true, values: pmdPain, desc: "How painful the task is, 1 (easy) to 5 (painful); null when not given."},
		pmdCol{name: "note", typ: colString, freeText: true, desc: "The respondent's note on the task."},
		pmdCanonical,
	),
	"tools": lead(
		pmdCol{name: "tool_id", typ: colString, desc: "The tool's id in its form version, as T01; TX1 and up for tools the respondent added."},
		pmdCol{name: "tool_name", typ: colString, freeText: true, desc: "The tool as the respondent read it, or as they typed it when they added it."},
		pmdCol{name: "is_added", typ: colBool, desc: "True for a tool the respondent added."},
		pmdCol{name: "position", typ: colInt, desc: "The tool's place in the form; 100 and up for tools the respondent added."},
		pmdCol{name: "uses", typ: colEnum, values: pmdUses, desc: "Whether the respondent uses it; empty when not answered."},
		pmdCol{name: "product", typ: colString, freeText: true, desc: "Which product, as typed."},
		pmdCol{name: "used_for", typ: colString, freeText: true, desc: "What the respondent uses it for, as typed."},
		pmdCol{name: "hours", typ: colNumber, nullable: true, desc: "Hours a week spent in it, 0 to 200; null when not given."},
		pmdCol{name: "frustration", typ: colString, freeText: true, desc: "What frustrates the respondent about it, as typed."},
		pmdCanonical,
	),
	"time_split": lead(
		pmdCol{name: "split_id", typ: colEnum, desc: "The time split row's id, as S1.",
			values: func(v *pmdVocab) []any { return v.ids(pmworkflow.KindTimeSplit) }},
		pmdCol{name: "activity", typ: colString, desc: "The row as the respondent read it."},
		pmdCol{name: "position", typ: colInt, desc: "The row's place in the form."},
		pmdCol{name: "percent", typ: colInt, desc: "The share of the respondent's time, 1 to 100; a row left at 0 is not stored. A respondent's shares are meant to add up to 100 and are not forced to (time_split_total has the sum; past 150 is refused)."},
		pmdCanonical,
	),
	"open_answers": lead(
		pmdCol{name: "question_id", typ: colEnum, desc: "The question's id, as Q1.",
			values: func(v *pmdVocab) []any { return v.ids(pmworkflow.KindQuestion) }},
		pmdCol{name: "question_text", typ: colString, desc: "The question as the respondent read it."},
		pmdCol{name: "position", typ: colInt, desc: "The question's place in the form."},
		pmdCol{name: "answer", typ: colString, freeText: true, desc: "The respondent's answer."},
		pmdCanonical,
	),
	"answers": lead(
		pmdCol{name: "part", typ: colEnum, values: fixed("profile", "task", "tool", "time_split", "open_question"),
			desc: "Which part of the form the row answers."},
		pmdCol{name: "part_order", typ: colInt, values: fixed(0, 1, 2, 3, 4), desc: "The part's place in the form: profile 0, tasks 1, tools 2, time split 3, open questions 4."},
		pmdCol{name: "section_id", typ: colEnum, nullable: true, desc: "For a task, its section; null for other parts.",
			values: func(v *pmdVocab) []any {
				return v.taskField(func(i pmworkflow.CodebookItem) string { return i.SectionID })
			}},
		pmdCol{name: "item_group", typ: colEnum, nullable: true, desc: "For a task, its group; null for other parts.",
			values: func(v *pmdVocab) []any { return v.taskField(func(i pmworkflow.CodebookItem) string { return i.Group }) }},
		pmdCol{name: "item_id", typ: colString, desc: "The item's id in its form version: a task, tool, time split row or question id, or a profile field's column."},
		pmdCol{name: "item_text", typ: colString, freeText: true, desc: "The item as the respondent read it, or as they typed it when they added it."},
		pmdCol{name: "is_added", typ: colBool, desc: "True for a task or tool the respondent added."},
		pmdCol{name: "position", typ: colInt, desc: "The item's place within its part."},
		pmdCol{name: "kcr", typ: colEnum, nullable: true, values: pmdKCR, desc: "For a task, keep, change or remove; null for other parts."},
		pmdCol{name: "frequency", typ: colString, nullable: true, freeText: true, desc: "For a task, how often, as typed; null for other parts."},
		pmdCol{name: "hours", typ: colNumber, nullable: true, desc: "For a task or tool, hours spent, 0 to 200; null otherwise or when not given."},
		pmdCol{name: "hours_unit", typ: colEnum, nullable: true, desc: "For a task, what hours is counted in; null for other parts.",
			values: func(v *pmdVocab) []any {
				return v.taskField(func(i pmworkflow.CodebookItem) string { return i.HoursUnit })
			}},
		pmdCol{name: "tools", typ: colString, nullable: true, freeText: true, desc: "For a task, the tools used, as typed; null for other parts."},
		pmdCol{name: "pain", typ: colInt, nullable: true, ordered: true, values: pmdPain, desc: "For a task, 1 (easy) to 5 (painful); null otherwise or when not given."},
		pmdCol{name: "note", typ: colString, nullable: true, freeText: true, desc: "For a task, the respondent's note; null for other parts."},
		pmdCol{name: "uses", typ: colEnum, nullable: true, values: pmdUses, desc: "For a tool, whether it is used; null for other parts."},
		pmdCol{name: "product", typ: colString, nullable: true, freeText: true, desc: "For a tool, which product, as typed; null for other parts."},
		pmdCol{name: "used_for", typ: colString, nullable: true, freeText: true, desc: "For a tool, what it is used for, as typed; null for other parts."},
		pmdCol{name: "frustration", typ: colString, nullable: true, freeText: true, desc: "For a tool, what frustrates, as typed; null for other parts."},
		pmdCol{name: "percent", typ: colInt, nullable: true, desc: "For a time split row, the share of time, 1 to 100; null for other parts."},
		pmdCol{name: "answer", typ: colString, nullable: true, freeText: true, desc: "For a profile field or open question, the answer as given; null for other parts."},
		pmdCol{name: "canonical_id", typ: colEnum, nullable: true, values: (*pmdVocab).canonical,
			desc: "The item's id in every form version: its kind and id, as task.D01 or profile.role. Null for a task or tool the respondent added."},
	),
}

// pmdDatasetText says what one row of each dataset is.
var pmdDatasetText = map[string]string{
	"respondents":  "One row per respondent: who they are, when they answered and how their response was judged.",
	"tasks":        "One row per task a respondent marked up, the ones they added included.",
	"tools":        "One row per tool a respondent answered about, the ones they added included.",
	"time_split":   "One row per time split row a respondent gave a share to.",
	"open_answers": "One row per open question a respondent answered.",
	"answers":      "One row per answer, every part of the form, in the form's order: everything one respondent said.",
}

// GetPmCodebook says what can be read and how, across form versions.
func (h *PmData) GetPmCodebook(
	ctx context.Context,
	req *connect.Request[v1.GetPmCodebookRequest],
) (*connect.Response[v1.GetPmCodebookResponse], error) {
	c, err := h.caller(ctx)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	// The scope a query would be asked at, so a token that reads
	// summaries only reads the codebook of the one scope it has.
	scope, summaries, err := h.queryScope(c, m.GetScope())
	if err != nil {
		return nil, err
	}
	datasets := pmdDatasetOrder
	if d := strings.TrimSpace(m.GetDataset()); d != "" {
		if _, ok := pmdColumns[d]; !ok {
			return nil, connect.NewError(connect.CodeInvalidArgument,
				errors.New("dataset must be respondents, tasks, tools, time_split, open_answers or answers"))
		}
		datasets = []string{d}
	}
	want := strings.TrimSpace(m.GetFormVersion())
	if len(want) > 64 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("form_version is too long"))
	}

	versions, err := h.versionsFor(ctx, summaries)
	if err != nil {
		return nil, h.fail("codebook", err)
	}
	if want == "" {
		want = h.instrument.FormVersion
	}
	at := slices.IndexFunc(versions, func(v pmdVersion) bool { return v.form == want })
	if at < 0 {
		return nil, connect.NewError(connect.CodeNotFound, errors.New(
			"no form version of that name is stored or served; GetPmCodebook lists them in formVersions"))
	}
	counts, err := h.users.PMWVersionCounts(ctx, scope)
	if err != nil {
		return nil, h.fail("codebook", err)
	}

	vocab := &pmdVocab{items: versions[at].items}
	out := &v1.GetPmCodebookResponse{
		CodebookVersion: pmdCodebookVersion,
		FormVersion:     want,
		MinGroupSize:    int32(h.auth.Config().MinGroupSize),
	}
	for _, v := range versions {
		vocab.formVersions = append(vocab.formVersions, v.form)
		if !slices.Contains(vocab.consentVersions, v.consent) {
			vocab.consentVersions = append(vocab.consentVersions, v.consent)
		}
		fv := &v1.PmCodebookFormVersion{
			FormVersion: v.form, ConsentVersion: v.consent, Current: v.form == h.instrument.FormVersion,
		}
		// A version is first stored with the first response under it, so
		// this is when one respondent submitted. A token that reads
		// summaries only is not given it.
		if v.stored != nil && !summaries {
			fv.FirstServedAt = timestamppb.New(v.stored.FirstServedAt.UTC())
		}
		// How many answered a version, and when the last of them did, are
		// answers. A token that reads summaries only is given neither of
		// a version fewer than the minimum group size answered.
		if n, ok := counts[v.form]; ok && !(summaries && n.Respondents < h.auth.Config().MinGroupSize) {
			fv.Respondents = int32(n.Respondents)
			fv.LastSubmittedAt = timestamppb.New(n.LastSubmittedAt.UTC())
		}
		out.FormVersions = append(out.FormVersions, fv)
	}
	for _, name := range datasets {
		ds := &v1.PmCodebookDataset{Name: name, Description: pmdDatasetText[name]}
		for _, col := range pmdColumns[name] {
			pc, err := col.proto(vocab)
			if err != nil {
				return nil, h.fail("codebook", err)
			}
			ds.Columns = append(ds.Columns, pc)
		}
		out.Datasets = append(out.Datasets, ds)
	}
	out.Items = codebookItems(versions)
	return connect.NewResponse(out), nil
}

func (c pmdCol) proto(v *pmdVocab) (*v1.PmCodebookColumn, error) {
	pc := &v1.PmCodebookColumn{
		Name: c.name, Type: c.typ, Nullable: c.nullable, Description: c.desc, Ordered: c.ordered,
		Sortable: true, Filterable: true, Groupable: c.groupable(), Operators: c.operators(),
		FreeText: c.freeText, Identifying: c.identifying, Scope: c.needs(), Measures: c.measures(),
	}
	if c.values != nil {
		for _, x := range c.values(v) {
			val, err := structpb.NewValue(x)
			if err != nil {
				return nil, err
			}
			pc.AllowedValues = append(pc.AllowedValues, val)
		}
	}
	return pc, nil
}

// pmdVersion is one form version with its items: every stored one,
// oldest first, then the one served now if nothing is stored under it.
type pmdVersion struct {
	form, consent string
	stored        *users.PMWStoredInstrument
	items         []pmworkflow.CodebookItem
}

// versionsFor is the form versions a token is told of. A token that
// reads rows is told every one. A version is stored when the first
// response under it is, test runs and excluded responses too, so that
// a version is listed says somebody answered it. A token that reads
// summaries only is told of the version the survey serves now, which
// anyone can read off the survey, and of each other version at least
// the minimum group size of accepted respondents answered: the ones
// its manifest lists.
func (h *PmData) versionsFor(ctx context.Context, summaries bool) ([]pmdVersion, error) {
	versions, err := h.codebookVersions(ctx)
	if err != nil || !summaries {
		return versions, err
	}
	counts, err := h.users.PMWVersionCounts(ctx, pmworkflow.DataScopeCurated)
	if err != nil {
		return nil, err
	}
	k := h.auth.Config().MinGroupSize
	return slices.DeleteFunc(versions, func(v pmdVersion) bool {
		return v.form != h.instrument.FormVersion && counts[v.form].Respondents < k
	}), nil
}

func (h *PmData) codebookVersions(ctx context.Context) ([]pmdVersion, error) {
	stored, err := h.users.PMWInstruments(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]pmdVersion, 0, len(stored)+1)
	for i := range stored {
		items, err := pmworkflow.CodebookFromDefinition(stored[i].Definition)
		if err != nil {
			return nil, err
		}
		out = append(out, pmdVersion{form: stored[i].FormVersion, consent: stored[i].ConsentVersion, stored: &stored[i], items: items})
	}
	if !slices.ContainsFunc(out, func(v pmdVersion) bool { return v.form == h.instrument.FormVersion }) {
		out = append(out, pmdVersion{form: h.instrument.FormVersion, consent: h.instrument.ConsentVersion, items: h.instrument.Codebook()})
	}
	return out, nil
}

// codebookItems follows every item through the versions: what it was
// in each, and how it changed from the version before. A version with
// no items (a stand-in, not a form) is skipped, so it neither drops
// every item nor adds them back.
func codebookItems(versions []pmdVersion) []*v1.PmCodebookItem {
	byID := map[string]*v1.PmCodebookItem{}
	var order []string
	var prev []pmworkflow.CodebookItem
	for _, v := range versions {
		if len(v.items) == 0 {
			continue
		}
		ch := pmworkflow.CompareCodebooks(prev, v.items)
		for _, it := range v.items {
			id := it.CanonicalID()
			ci, ok := byID[id]
			if !ok {
				ci = &v1.PmCodebookItem{CanonicalId: id, Kind: it.Kind}
				byID[id] = ci
			}
			ci.Versions = append(ci.Versions, &v1.PmCodebookItemVersion{
				FormVersion: v.form, ItemId: it.ID, Text: it.Text, Change: ch.Change[id],
				SectionId: it.SectionID, Group: it.Group, HoursUnit: it.HoursUnit,
				Options: it.Options, AsksProduct: it.AsksProduct,
			})
		}
		for _, it := range ch.Removed {
			byID[it.CanonicalID()].Versions = append(byID[it.CanonicalID()].Versions, &v1.PmCodebookItemVersion{
				FormVersion: v.form, ItemId: it.ID, Change: pmworkflow.ChangeRemoved,
			})
		}
		// The newest version's order first, then items it no longer asks.
		var now []string
		for _, it := range v.items {
			now = append(now, it.CanonicalID())
		}
		for _, id := range order {
			if !slices.Contains(now, id) {
				now = append(now, id)
			}
		}
		order = now
		prev = v.items
	}
	out := make([]*v1.PmCodebookItem, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out
}
