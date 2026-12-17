package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
	"github.com/reh3376/career-site/services/api/internal/auditpolicy"
	"github.com/reh3376/career-site/services/api/internal/pmquery"
	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
	"github.com/reh3376/career-site/services/api/internal/users"
)

// QueryPm (FR-PMD-18, ADR 0036): a question about one dataset, answered
// a page at a time.
//
// This file is the join between three things that each own one part.
// The codebook's column table (pmdColumns) says what exists and what
// each column allows; internal/pmquery turns a request into statements
// against that and nothing else; internal/users runs them in a
// read-only transaction. What is decided here is only what belongs to
// the call: which scope, which token, which page.

// pmdRowKeys is what tells one row of each dataset from every other,
// most significant first: the respondent, then the row's place in the
// form, then the id that is the row's primary key, so that two rows
// can never tie even if two items were ever given one place.
var pmdRowKeys = map[string][]string{
	"respondents":  {"user_id"},
	"tasks":        {"user_id", "position", "task_id"},
	"tools":        {"user_id", "position", "tool_id"},
	"time_split":   {"user_id", "position", "split_id"},
	"open_answers": {"user_id", "position", "question_id"},
	"answers":      {"user_id", "part_order", "position", "item_id"},
}

// pmdQueryTimeout is the longest one statement of a query may run.
const pmdQueryTimeout = 2 * time.Second

// query is a column as the query engine needs it described.
func (c pmdCol) query(v *pmdVocab) pmquery.Column {
	out := pmquery.Column{
		Name: c.name, Type: c.typ, Operators: c.operators(), Needs: c.scope,
		Groupable: c.groupable(), Measures: c.measures(), FreeText: c.freeText, RowsOnly: c.rowsOnly(),
		Typed: c.typed,
	}
	if c.values == nil {
		return out
	}
	vals := c.values(v)
	out.Allowed = make([]string, len(vals))
	for i, x := range vals {
		out.Allowed[i] = fmt.Sprint(x)
	}
	if c.ordered && c.typ == colEnum {
		out.Order = out.Allowed
	}
	return out
}

// querySchema is the codebook's columns as a schema to compile against,
// with the allowed values of the form the survey serves today: an
// ordered answer is compared by its place among that form's options.
// The form versions it lists are the ones the token's codebook does,
// so a warning about a version that is not listed says no more to a
// token that reads summaries only than its codebook did.
func (h *PmData) querySchema(ctx context.Context, summaries bool) (*pmquery.Schema, error) {
	versions, err := h.versionsFor(ctx, summaries)
	if err != nil {
		return nil, err
	}
	vocab := &pmdVocab{}
	for _, v := range versions {
		vocab.formVersions = append(vocab.formVersions, v.form)
		if !slices.Contains(vocab.consentVersions, v.consent) {
			vocab.consentVersions = append(vocab.consentVersions, v.consent)
		}
		if v.form == h.instrument.FormVersion {
			vocab.items = v.items
		}
	}
	s := &pmquery.Schema{Parent: "respondents", Datasets: map[string]*pmquery.Dataset{}}
	for name, cols := range pmdColumns {
		d := &pmquery.Dataset{Name: name, View: pmworkflow.Datasets[name], Key: pmdRowKeys[name]}
		for _, c := range cols {
			d.Columns = append(d.Columns, c.query(vocab))
		}
		s.Datasets[name] = d
	}
	return s, s.Check()
}

// condOf reads a request's condition. It stops at the first level past
// what a query may nest, so a request made of ten thousand nested nots
// is refused at the fifth and not walked to the bottom.
func condOf(in *v1.PmCondition, depth int) (*pmquery.Cond, error) {
	if in == nil {
		return nil, nil
	}
	if depth > pmquery.MaxDepth+1 {
		return nil, fmt.Errorf("conditions nest at most %d deep", pmquery.MaxDepth)
	}
	out := &pmquery.Cond{Col: in.GetCol(), Op: in.GetOp()}
	if in.GetValue() != nil {
		out.HasValue, out.Value = true, in.GetValue().AsInterface()
	}
	list := func(from []*v1.PmCondition) ([]*pmquery.Cond, error) {
		var to []*pmquery.Cond
		for _, child := range from {
			if child == nil {
				return nil, errors.New("a condition is missing")
			}
			c, err := condOf(child, depth+1)
			if err != nil {
				return nil, err
			}
			to = append(to, c)
		}
		return to, nil
	}
	var err error
	if out.And, err = list(in.GetAnd()); err != nil {
		return nil, err
	}
	if out.Or, err = list(in.GetOr()); err != nil {
		return nil, err
	}
	if out.Not, err = condOf(in.GetNot(), depth+1); err != nil {
		return nil, err
	}
	return out, nil
}

// groupKeyOf reads one key of a group_by: a column's name, or an object
// naming the column with a bucket or with bins. It is a JSON value and
// not a message so that the plain case can be a plain string; the
// price is that the strict decoder cannot refuse a misspelt field here,
// so this does.
func groupKeyOf(v *structpb.Value) (pmquery.GroupKey, error) {
	shape := errors.New("a group key is a column's name, or an object with col and either bucket or bins")
	text := func(f *structpb.Value) (string, error) {
		s, ok := f.GetKind().(*structpb.Value_StringValue)
		if !ok {
			return "", shape
		}
		return s.StringValue, nil
	}
	switch k := v.GetKind().(type) {
	case *structpb.Value_StringValue:
		return pmquery.GroupKey{Col: k.StringValue}, nil
	case *structpb.Value_StructValue:
		var (
			out pmquery.GroupKey
			err error
		)
		for name, f := range k.StructValue.GetFields() {
			switch name {
			case "col":
				out.Col, err = text(f)
			case "bucket":
				out.Bucket, err = text(f)
			case "bins":
				list, ok := f.GetKind().(*structpb.Value_ListValue)
				if !ok || len(list.ListValue.GetValues()) == 0 || len(list.ListValue.GetValues()) > pmquery.MaxBinEdges {
					return out, fmt.Errorf("bins is a list of 1 to %d numbers", pmquery.MaxBinEdges)
				}
				for _, e := range list.ListValue.GetValues() {
					n, ok := e.GetKind().(*structpb.Value_NumberValue)
					if !ok {
						return out, fmt.Errorf("bins is a list of 1 to %d numbers", pmquery.MaxBinEdges)
					}
					out.Bins = append(out.Bins, n.NumberValue)
				}
			default:
				return out, fmt.Errorf("unknown field %s in a group key; its fields are col, bucket and bins", strconv.Quote(truncateForError(name)))
			}
			if err != nil {
				return out, err
			}
		}
		return out, nil
	}
	return pmquery.GroupKey{}, shape
}

// QueryPm answers a question about one dataset.
func (h *PmData) QueryPm(
	ctx context.Context,
	req *connect.Request[v1.QueryPmRequest],
) (*connect.Response[v1.QueryPmResponse], error) {
	c, err := h.caller(ctx)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	scope, summaries, err := h.queryScope(c, m.GetScope())
	if err != nil {
		return nil, err
	}
	bad := func(format string, args ...any) error {
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf(format, args...))
	}
	limit := int(m.GetLimit())
	if limit < 0 || limit > pmquery.MaxLimit {
		return nil, bad("limit is 1 to %d", pmquery.MaxLimit)
	}
	if limit == 0 {
		limit = pmquery.DefaultLimit
	}
	if len(m.GetFormVersion()) > 64 {
		return nil, bad("form_version is too long")
	}
	where, err := condOf(m.GetWhere(), 1)
	if err != nil {
		return nil, bad("%s", err.Error())
	}
	having, err := condOf(m.GetHaving(), 1)
	if err != nil {
		return nil, bad("%s", err.Error())
	}
	q := pmquery.Request{
		Dataset: m.GetDataset(), Scope: scope, Select: m.GetSelect(),
		Where: where, FormVersion: m.GetFormVersion(),
		Having: having, MinGroup: h.auth.Config().MinGroupSize, SummariesOnly: summaries,
		LimitPerGroup: int(m.GetLimitPerGroup()), PartitionBy: m.GetPartitionBy(),
	}
	for _, k := range m.GetOrderBy() {
		q.OrderBy = append(q.OrderBy, pmquery.OrderKey{Col: k.GetCol(), Dir: k.GetDir(), Nulls: k.GetNulls()})
	}
	// Counted before they are read: the engine refuses a list that is
	// too long, and should not be handed a million keys to count.
	if len(m.GetGroupBy()) > pmquery.MaxGroupKeys {
		return nil, bad("group_by holds at most %d keys", pmquery.MaxGroupKeys)
	}
	if len(m.GetMeasures()) > pmquery.MaxMeasures {
		return nil, bad("a grouped query takes at most %d measures", pmquery.MaxMeasures)
	}
	for _, k := range m.GetGroupBy() {
		key, err := groupKeyOf(k)
		if err != nil {
			return nil, bad("%s", err.Error())
		}
		q.GroupBy = append(q.GroupBy, key)
	}
	for _, x := range m.GetMeasures() {
		q.Measures = append(q.Measures, pmquery.Measure{Fn: x.GetFn(), Col: x.GetCol(), As: x.GetAlias()})
	}

	schema, err := h.querySchema(ctx, summaries)
	if err != nil {
		return nil, h.fail("query", err)
	}
	plan, err := pmquery.Compile(schema, q, func(s string) bool { return slices.Contains(c.Scopes, s) })
	if err != nil {
		var refusal *pmquery.Error
		if !errors.As(err, &refusal) {
			return nil, h.fail("query", err)
		}
		if refusal.Denied {
			return nil, connect.NewError(connect.CodePermissionDenied, refusal)
		}
		return nil, connect.NewError(connect.CodeInvalidArgument, refusal)
	}
	// From here the question is one the server understood, and the
	// audit row says which: its name and the columns it read.
	auditpolicy.Note(ctx, "query_hash", plan.Hash)
	auditpolicy.Note(ctx, "columns", plan.Used)

	var (
		asOf  *time.Time
		after []*string
		first string
	)
	if token := m.GetPageToken(); token != "" {
		cur, err := h.pages.Open(token)
		if err != nil {
			return nil, bad("page_token is not one this API issued")
		}
		// A token continues one question, at one scope, for the token
		// it was issued to. Anything else is a different query.
		if cur.Query != plan.Hash || cur.Scope != scope || cur.Token != c.ID || len(cur.After) != plan.Keys() {
			return nil, bad("page token does not match this query")
		}
		if h.now().After(cur.AsOf.Add(pmquery.PageTokenLife)) {
			return nil, bad("page token has expired: a query's pages are served for an hour after its first; ask again from the start")
		}
		asOf, after, first = &cur.AsOf, cur.After, cur.Snapshot
	}

	timeout := h.auth.Config().QueryTimeout
	if timeout <= 0 {
		timeout = pmdQueryTimeout
	}
	// One row more than asked for, which is how it knows there is a
	// next page without counting.
	page, err := h.users.PMWRunQuery(ctx, plan, asOf, after, limit+1, m.GetIncludeTotal(), timeout)
	if errors.Is(err, users.ErrQueryTooExpensive) {
		return nil, connect.NewError(connect.CodeResourceExhausted, errors.New("query too expensive; narrow it"))
	}
	if err != nil {
		return nil, h.fail("query", err)
	}
	rows := page.Rows
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	// A group's row ends with how many respondents it holds, which is
	// not part of the answer. The statement has already left out every
	// group under the minimum; this is the same rule checked once more,
	// by other code, at the last point a wrong answer could be stopped.
	extra, sup := 0, (*v1.PmSuppression)(nil)
	if plan.Grouped() {
		extra, sup = 1, &v1.PmSuppression{K: int32(plan.MinGroup())}
		if err := groupsHeld(page.Rows, plan.MinGroup(), page.Matched); err != nil {
			return nil, h.fail("query", err)
		}
		// How many groups were left out is a figure about the
		// respondents in them, and is held to the rule every other
		// figure is: told when they number at least the minimum between
		// them, and otherwise not, so that one group of a few left out
		// reads as none does. Without that, a condition written to match
		// one person beside a group large enough to show would be
		// answered yes or no by this count alone. When the whole
		// question matches fewer than the minimum, that is said instead.
		//
		// A token that reads summaries only is never told it. The values
		// a key can hold are a short list the codebook gives, so a count
		// equal to the values not shown says each of them is somebody's:
		// the small groups named after all, by elimination. A token that
		// reads rows could list them anyway. For the same reason that
		// token is told "too few" whenever no group holds the minimum,
		// however many matched: an empty answer that is not "too few"
		// says at least two small groups exist, and where the key has
		// two values, which.
		switch {
		case page.Matched < plan.MinGroup(), summaries && page.OfEnough == 0:
			sup.TooFew = true
		case !summaries && page.LeftOutHeld >= plan.MinGroup():
			sup.SuppressedGroups = int32(page.LeftOut)
		}
	}
	auditpolicy.Note(ctx, "answer", map[bool]string{false: "rows", true: "groups"}[plan.Grouped()])
	auditpolicy.Note(ctx, "rows_served", strconv.Itoa(len(rows)))
	if plan.Grouped() {
		auditpolicy.Note(ctx, "left_out", strconv.Itoa(page.LeftOut))
	}

	out := &v1.QueryPmResponse{
		RowCount:     int32(len(rows)),
		AsOf:         timestamppb.New(page.AsOf.UTC()),
		SnapshotHash: h.snapshotHash(page.AsOf, scope, page.Counts, page.Forms),
		Warnings:     plan.Warnings,
		Suppression:  sup,
	}
	for _, col := range plan.Columns {
		out.Columns = append(out.Columns, &v1.PmQueryColumn{Name: col.Name, Type: col.Type})
	}
	n := len(plan.Columns)
	for _, raw := range rows {
		if len(raw) != n+plan.Keys()+extra {
			return nil, h.fail("query", fmt.Errorf("a row of %d values, want %d", len(raw), n+plan.Keys()+extra))
		}
		obj := make(map[string]any, n)
		for i, col := range plan.Columns {
			obj[col.Name] = raw[i]
		}
		s, err := structpb.NewStruct(plain(obj))
		if err != nil {
			return nil, h.fail("query", err)
		}
		out.Rows = append(out.Rows, s)
	}
	if page.Total != nil {
		total := int32(*page.Total)
		out.TotalCount = &total
	}
	if first == "" {
		first = out.SnapshotHash
	} else if first != out.SnapshotHash {
		// Judged, corrected, moved or withdrawn since, which takes a
		// response out of the pages left; or, rarely, one whose storing
		// had begun and not finished at as_of, which puts it in them.
		out.Warnings = append(out.Warnings,
			"what this scope held at as_of has changed since this query's first page: a response was judged, corrected, withdrawn, or was still being stored; this query's pages can miss a row, so ask again from the start for a complete read")
	}
	if more {
		last := rows[len(rows)-1]
		key := make([]*string, plan.Keys())
		for i := range key {
			switch v := last[n+i].(type) {
			case nil:
			case string:
				key[i] = &v
			default:
				return nil, h.fail("query", fmt.Errorf("sort key %d came back as %T", i, v))
			}
		}
		out.NextPageToken, err = h.pages.Sign(pmquery.Cursor{
			Query: plan.Hash, Scope: scope, Token: c.ID, AsOf: page.AsOf, Snapshot: first, After: key,
		})
		if err != nil {
			return nil, h.fail("query", err)
		}
	}
	if proto.Size(out) > h.maxBytes {
		return nil, connect.NewError(connect.CodeResourceExhausted, fmt.Errorf(
			"the response is over %d MB; ask for fewer rows with limit, or fewer columns with select",
			pmdMaxResponseBytes>>20))
	}
	return connect.NewResponse(out), nil
}

// groupsHeld is the minimum group size checked on the rows of a grouped
// answer, each of which ends with how many respondents its group
// holds. A row under k, a row that does not say, or any row at all
// when the whole question matched fewer than k respondents, is an
// error, and the handler then serves nothing.
func groupsHeld(rows [][]any, k, matched int) error {
	for _, raw := range rows {
		var held int64
		if len(raw) > 0 {
			held, _ = raw[len(raw)-1].(int64)
		}
		if held < int64(k) || matched < k {
			return errors.New("a group under the minimum group size reached the answer; nothing was served")
		}
	}
	return nil
}

// snapshotHash names what a query read: the moment, the scope, how many
// respondents the scope held at each review status, and their form
// versions. Short enough to cite. It moves when a response the scope
// holds is judged, corrected, moved or withdrawn after the moment, and
// not when a new one arrives, which no page of the query reads.
//
// One case it exists to catch is not a change at all. A row is stamped
// when its transaction begins and seen when it commits, so a response
// whose storing straddles the first page's moment is stamped before
// as_of and was not there to read. A later page sees it. The count
// moves, the hash with it, and the caller is told.
//
// It is keyed. What it names is a moment the caller is told, a scope
// it chose, and a few small numbers: unkeyed, anyone could try every
// count until one gave the hash, and read off how many respondents a
// scope holds. That is an answer a grouped query refuses to give about
// a few (FR-PMD-20), and a token that reads summaries only is given
// this hash with every answer. Keyed, it can be compared with another
// and nothing can be worked out from it.
func (h *PmData) snapshotHash(asOf time.Time, scope string, counts map[string]int, forms []string) string {
	var b strings.Builder
	b.WriteString(asOf.UTC().Format(time.RFC3339Nano) + "|" + scope)
	for _, status := range []string{"accepted", "hold", "unreviewed"} {
		fmt.Fprintf(&b, "|%s=%d", status, counts[status])
	}
	b.WriteString("|" + strings.Join(forms, ","))
	mac := hmac.New(sha256.New, h.snap)
	mac.Write([]byte(b.String()))
	return hex.EncodeToString(mac.Sum(nil)[:8])
}

// snapshotLabel separates the key that names a snapshot from every
// other use of the secret it is derived from.
const snapshotLabel = "career-site pm data snapshot hash v1"

// snapshotKey derives snapshotHash's key from a server secret.
func snapshotKey(secret []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(snapshotLabel))
	return mac.Sum(nil)
}
