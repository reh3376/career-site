package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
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
	out := pmquery.Column{Name: c.name, Type: c.typ, Operators: c.operators(), Needs: c.scope}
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
func (h *PmData) querySchema(ctx context.Context) (*pmquery.Schema, error) {
	versions, err := h.codebookVersions(ctx)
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
	scope, err := h.scopeFor(c, m.GetScope())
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
	q := pmquery.Request{
		Dataset: m.GetDataset(), Scope: scope, Select: m.GetSelect(),
		Where: where, FormVersion: m.GetFormVersion(),
	}
	for _, k := range m.GetOrderBy() {
		q.OrderBy = append(q.OrderBy, pmquery.OrderKey{Col: k.GetCol(), Dir: k.GetDir(), Nulls: k.GetNulls()})
	}

	schema, err := h.querySchema(ctx)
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

	out := &v1.QueryPmResponse{
		RowCount:     int32(len(rows)),
		AsOf:         timestamppb.New(page.AsOf.UTC()),
		SnapshotHash: snapshotHash(page.AsOf, scope, page.Counts, page.Forms),
		Warnings:     plan.Warnings,
	}
	for _, col := range plan.Columns {
		out.Columns = append(out.Columns, &v1.PmQueryColumn{Name: col.Name, Type: col.Type})
	}
	n := len(plan.Columns)
	for _, raw := range rows {
		if len(raw) != n+plan.Keys() {
			return nil, h.fail("query", fmt.Errorf("a row of %d values, want %d", len(raw), n+plan.Keys()))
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
func snapshotHash(asOf time.Time, scope string, counts map[string]int, forms []string) string {
	var b strings.Builder
	b.WriteString(asOf.UTC().Format(time.RFC3339Nano) + "|" + scope)
	for _, status := range []string{"accepted", "hold", "unreviewed"} {
		fmt.Fprintf(&b, "|%s=%d", status, counts[status])
	}
	b.WriteString("|" + strings.Join(forms, ","))
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:8])
}
