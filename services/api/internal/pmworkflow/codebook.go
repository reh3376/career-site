package pmworkflow

import (
	"encoding/json"
	"fmt"
	"slices"
)

// The codebook (FR-PMD-16): every item a form version asks, named by
// the id it carries in every dataset, so answers given under different
// versions can be put side by side.
//
// An id is canonical. A task, tool, time split row or question keeps
// its id in every version for as long as it means the same thing; a
// rewording that keeps the meaning keeps the id and is reported as
// changed, and a task that means something else gets a new id. An id is
// never reused, and testdata/instrument_ids.json, checked by
// TestEveryIDIsInTheLedger, is what makes that a rule rather than a
// habit: a new id, a reworded item or a retired id each has to be
// written into the ledger on purpose.

// Kinds of codebook item.
const (
	KindTask      = "task"
	KindTool      = "tool"
	KindTimeSplit = "time_split"
	KindQuestion  = "question"
	KindProfile   = "profile"
)

// How an item compares with the version before it: new, the same,
// reworded (what the respondent read or could answer differs: its
// text, its options, its hours unit, or whether a tool asks for the
// product), moved (only where it sits differs: its section or group),
// or gone. Removed is only ever reported for the version that dropped
// an item.
const (
	ChangeAdded    = "added"
	ChangeSame     = "same"
	ChangeReworded = "reworded"
	ChangeMoved    = "moved"
	ChangeRemoved  = "removed"
)

// CanonicalID is the id an item carries across every form version and
// in every dataset's canonical_id column: its kind and its id, as
// task.D01, tool.T01, time_split.S1, question.Q1 or profile.role. The
// views build the same string (migration 00084).
func CanonicalID(kind, id string) string { return kind + "." + id }

// The profile fields, by their column in the respondents dataset and
// their item_id in the answers dataset, with the label the answers
// dataset gives them (migration 00083). The first four offer a fixed
// list of answers, which the instrument holds; the rest are typed.
var profileFields = []struct{ id, label string }{
	{"role", "Your role"},
	{"firm_size", "Firm size (people)"},
	{"years_pm", "Years as a PM"},
	{"job_size", "Typical job size"},
	{"active_jobs", "Active jobs right now"},
	{"job_types", "Typical job types"},
	{"support", "Who supports you"},
	{"time_split_other", "Other time, described"},
	{"notes", "Anything else?"},
}

// CompanyItemID is the company question's item id: the column that
// holds what the respondent typed. It is the one profile item with no
// row in the answers dataset, where its answer would be the company's
// name in a column every token reads; its answer is the company
// columns every dataset ends with (migration 00085).
const CompanyItemID = "company_name"

// CodebookItem is one item a form version asks.
type CodebookItem struct {
	ID           string
	Kind         string
	SectionID    string
	SectionTitle string
	Group        string
	Text         string
	HoursUnit    string
	AsksProduct  bool
	Options      []string
}

// CanonicalID is this item's id across form versions.
func (a CodebookItem) CanonicalID() string { return CanonicalID(a.Kind, a.ID) }

// compare says how b, a later version of the item, differs from a.
func (a CodebookItem) compare(b CodebookItem) string {
	switch {
	case a.Kind != b.Kind || a.Text != b.Text || a.HoursUnit != b.HoursUnit ||
		a.AsksProduct != b.AsksProduct || !slices.Equal(a.Options, b.Options):
		return ChangeReworded
	case a.SectionID != b.SectionID || a.SectionTitle != b.SectionTitle || a.Group != b.Group:
		return ChangeMoved
	}
	return ChangeSame
}

// same reports whether two items read the same and sit in the same place.
func (a CodebookItem) same(b CodebookItem) bool { return a.compare(b) == ChangeSame && a.ID == b.ID }

// Codebook lists the instrument's items in the form's order: tasks by
// section, then tools, the time split, the open questions and the
// profile fields.
func (in *Instrument) Codebook() []CodebookItem {
	var out []CodebookItem
	for _, s := range in.Sections {
		for _, g := range s.Groups {
			for _, t := range g.Tasks {
				out = append(out, CodebookItem{ID: t.ID, Kind: KindTask, SectionID: s.ID, SectionTitle: s.Title,
					Group: g.Label, Text: t.Text, HoursUnit: s.HoursUnit})
			}
		}
	}
	for _, t := range in.Tools {
		out = append(out, CodebookItem{ID: t.ID, Kind: KindTool, Text: t.Name, AsksProduct: t.AsksProduct})
	}
	for _, r := range in.TimeSplits {
		out = append(out, CodebookItem{ID: r.ID, Kind: KindTimeSplit, Text: r.Text})
	}
	for _, q := range in.Questions {
		out = append(out, CodebookItem{ID: q.ID, Kind: KindQuestion, Text: q.Text})
	}
	// The company question, in the versions that ask it, is the first
	// thing the profile asks.
	if in.Company.Label != "" {
		out = append(out, CodebookItem{ID: CompanyItemID, Kind: KindProfile, Text: in.Company.Label})
	}
	return append(out, profileItems(in.Roles, in.FirmSizes, in.YearsPM, in.JobSizes)...)
}

func profileItems(lists ...[]string) []CodebookItem {
	out := make([]CodebookItem, 0, len(profileFields))
	for i, f := range profileFields {
		it := CodebookItem{ID: f.id, Kind: KindProfile, Text: f.label}
		if i < len(lists) {
			it.Options = slices.Clone(lists[i])
		}
		out = append(out, it)
	}
	return out
}

// storedForm is the part of a stored definition the codebook reads. A
// definition is the survey's GetPmWorkflowForm reply as protobuf JSON,
// so the names are camelCase; anything else in it (the consent text,
// fields an older version had) is ignored.
type storedForm struct {
	Sections []struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		HoursUnit string `json:"hoursUnit"`
		Groups    []struct {
			Label string `json:"label"`
			Tasks []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"tasks"`
		} `json:"groups"`
	} `json:"sections"`
	Tools []struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		AsksProduct bool   `json:"asksProduct"`
	} `json:"tools"`
	TimeSplits []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"timeSplits"`
	Questions []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"questions"`
	ProfileOptions struct {
		Roles     []string `json:"roles"`
		FirmSizes []string `json:"firmSizes"`
		YearsPm   []string `json:"yearsPm"`
		JobSizes  []string `json:"jobSizes"`
	} `json:"profileOptions"`
	// Absent from the versions that asked for no company.
	CompanyQuestion struct {
		Label string `json:"label"`
	} `json:"companyQuestion"`
}

// CodebookFromDefinition reads the items out of a stored definition,
// in the same order Codebook gives them. A definition with no sections
// is not a form (a test's stand-in) and gives an empty codebook.
func CodebookFromDefinition(definition []byte) ([]CodebookItem, error) {
	var f storedForm
	if err := json.Unmarshal(definition, &f); err != nil {
		return nil, fmt.Errorf("pm workflow: read stored definition: %w", err)
	}
	if len(f.Sections) == 0 {
		return nil, nil
	}
	in := Instrument{
		Tools: make([]Tool, 0, len(f.Tools)), TimeSplits: make([]Row, 0, len(f.TimeSplits)),
		Questions: make([]Row, 0, len(f.Questions)),
		Roles:     f.ProfileOptions.Roles, FirmSizes: f.ProfileOptions.FirmSizes,
		YearsPM: f.ProfileOptions.YearsPm, JobSizes: f.ProfileOptions.JobSizes,
		Company: CompanyQuestion{Label: f.CompanyQuestion.Label},
	}
	for _, s := range f.Sections {
		sec := Section{ID: s.ID, Title: s.Title, HoursUnit: s.HoursUnit}
		for _, g := range s.Groups {
			grp := Group{Label: g.Label}
			for _, t := range g.Tasks {
				grp.Tasks = append(grp.Tasks, Task{ID: t.ID, Text: t.Text})
			}
			sec.Groups = append(sec.Groups, grp)
		}
		in.Sections = append(in.Sections, sec)
	}
	for _, t := range f.Tools {
		in.Tools = append(in.Tools, Tool{ID: t.ID, Name: t.Name, AsksProduct: t.AsksProduct})
	}
	for _, r := range f.TimeSplits {
		in.TimeSplits = append(in.TimeSplits, Row{ID: r.ID, Text: r.Name})
	}
	for _, q := range f.Questions {
		in.Questions = append(in.Questions, Row{ID: q.ID, Text: q.Text})
	}
	return in.Codebook(), nil
}

// Changes is how one version's codebook differs from the one before,
// keyed by canonical id.
type Changes struct {
	// Change maps each canonical id of the newer version to added,
	// same, reworded or moved.
	Change map[string]string
	// Removed lists the canonical ids the older version had and the
	// newer one does not, in the older version's order.
	Removed []CodebookItem
}

// CompareCodebooks compares a version's codebook with the one before
// it. With no previous version (prev nil), everything is added.
func CompareCodebooks(prev, cur []CodebookItem) Changes {
	before := make(map[string]CodebookItem, len(prev))
	for _, it := range prev {
		before[it.CanonicalID()] = it
	}
	c := Changes{Change: make(map[string]string, len(cur))}
	now := make(map[string]bool, len(cur))
	for _, it := range cur {
		id := it.CanonicalID()
		now[id] = true
		if old, ok := before[id]; ok {
			c.Change[id] = old.compare(it)
		} else {
			c.Change[id] = ChangeAdded
		}
	}
	for _, it := range prev {
		if !now[it.CanonicalID()] {
			c.Removed = append(c.Removed, it)
		}
	}
	return c
}
