package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/reh3376/career-site/services/api/internal/handlers"
	"github.com/reh3376/career-site/services/api/internal/pmquery"
	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
	"github.com/reh3376/career-site/services/api/internal/servicetoken"
)

// QueryPm, end to end over HTTP (FR-PMD-18, docs/pm-data-api.md 11.13).
//
// The three sweeps run side by side (t.Parallel), each in a world of
// its own: between them they ask some five thousand questions.
//
// The sweeps below do not say what the right answer is row by row.
// They work it out a second way and compare: every row of a dataset is
// read through ExportPmDataset, which shares no code with the query
// engine, and the filter or the order under test is applied to those
// rows here, in Go, by the rules the reference documents. A query is
// right when it returns the same rows in the same order. The second
// way knows nothing about SQL, so a mistake in what the engine writes
// cannot hide in it.

// qBudget is a budget the sweeps cannot reach: they make a few thousand
// calls in a few seconds.
var qBudget = handlers.ServiceAuthConfig{Enabled: true, PerMinute: 1e7, ExportsPerMinute: 1e7, Burst: 1e7}

// qCol is a column as the codebook describes it.
type qCol struct {
	name, typ string
	ordered   bool
	allowed   []string
	ops       []string
	// What a grouped query may do with it.
	groupable, freeText bool
	measures            []string
}

// qWorld is a seeded world and the reference to check answers against.
type qWorld struct {
	*pmdWorld
	// all holds every scope; plain every scope but pmw.read.company.
	all, plain     string
	allID, plainID string
	// ids are the seeded respondents by name.
	ids map[string]string
	// cols is each dataset's columns, by name, and order the names as
	// the dataset carries them.
	cols  map[string]map[string]qCol
	order map[string][]string
	// asked counts the queries the sweeps have sent.
	asked int
	// rows is each dataset's rows at the usable scope, this world's
	// only, as the export has them, and parents the respondents rows by
	// id.
	rows    map[string][]map[string]any
	parents map[string]map[string]any
}

var qDatasets = []string{"respondents", "tasks", "tools", "time_split", "open_answers", "answers"}

// qKeys is what tells one row from another, per dataset: the reference
// document's tie-breakers.
var qKeys = map[string][]string{
	"respondents":  {"user_id"},
	"tasks":        {"user_id", "position", "task_id"},
	"tools":        {"user_id", "position", "tool_id"},
	"time_split":   {"user_id", "position", "split_id"},
	"open_answers": {"user_id", "position", "question_id"},
	"answers":      {"user_id", "part_order", "position", "item_id"},
}

func options(t *testing.T, id string) []string {
	t.Helper()
	in := pmworkflow.Current
	for _, it := range in.Codebook() {
		if it.Kind == pmworkflow.KindProfile && it.ID == id {
			return it.Options
		}
	}
	t.Fatalf("the instrument has no %s options", id)
	return nil
}

func itemIDs(kind string, n int) []string {
	in := pmworkflow.Current
	var out []string
	for _, it := range in.Codebook() {
		if it.Kind == kind && len(out) < n {
			out = append(out, it.ID)
		}
	}
	return out
}

func ptr[T any](v T) *T { return &v }

// newQueryWorld seeds respondents chosen to make a wrong answer show:
// answers not given beside answers given, text that differs only in
// case, text with a percent sign and an underscore in it, two long
// texts alike for their first 256 characters, numbers that tie, one
// response of every review status, and a pair of job types ("Data
// centres", "Database rooms") that code point order and a dictionary's
// order put opposite ways round, since a dictionary skips the space.
func newQueryWorld(t *testing.T) *qWorld {
	t.Helper()
	q := &qWorld{pmdWorld: newPmdWorld(t, qBudget), ids: map[string]string{}}
	w := q.pmdWorld
	roles, firms, years, sizes := options(t, "role"), options(t, "firm_size"), options(t, "years_pm"), options(t, "job_size")
	tasks, tools := itemIDs(pmworkflow.KindTask, 8), itemIDs(pmworkflow.KindTool, 4)
	splits, questions := itemIDs(pmworkflow.KindTimeSplit, 4), itemIDs(pmworkflow.KindQuestion, 3)
	long := strings.Repeat("the same opening words for a long while ", 7) // 280 characters

	type person struct {
		name, company, role, firm, years, size, jobTypes, notes, status string
		jobs                                                            *int
		test                                                            bool
	}
	people := []person{
		{"ada", "Northfield Builders", roles[0], firms[0], years[0], sizes[0], "Schools and clinics", "Mostly RFIs", "accepted", ptr(3), false},
		{"ben", "Northfield Builders, Inc.", roles[1], firms[2], years[2], sizes[1], "", "", "accepted", nil, false},
		{"cal", "harbor mechanical", roles[0], "", "", "", "Tenant fit-out", "100% of my day is email", "accepted", ptr(12), false},
		{"dee", "Harbor Mechanical", roles[1], firms[1], years[1], sizes[0], "tenant fit-out", "under_score and 50% signs", "hold", ptr(0), false},
		{"eli", "Zephyr Electric", roles[0], firms[len(firms)-1], years[len(years)-1], sizes[len(sizes)-1], "Data centres", "ALL CAPS NOTE", "", ptr(7), false},
		{"fay", "Alder & Finch", roles[1], firms[1], years[0], sizes[1], "data centres", "all caps note", "accepted", ptr(7), false},
		{"gus", "Elan Interiors", roles[0], firms[0], years[1], "", "Database rooms", "café résumé naïve", "accepted", nil, false},
		{"hal", "Birch Civil", roles[0], firms[2], "", sizes[0], "Roads", long + "ending one", "hold", ptr(1), false},
		{"ivy", "Cedar Concrete", roles[1], "", years[2], sizes[1], "roads", long + "ending two", "", ptr(1), false},
		{"jon", "Dune Roofing", roles[0], firms[0], years[0], sizes[0], "Excluded", "never served", "excluded", ptr(2), false},
		{"kit", "Northfield Builders", roles[0], firms[1], years[1], sizes[0], "Test run", "a test run", "accepted", ptr(4), true},
		{"lou", "Test Only Co", roles[1], firms[0], "", "", "Test run", "another test run", "", nil, true},
	}
	kcrs := []string{"keep", "change", "remove", ""}
	for i, p := range people {
		in := pmworkflow.Current
		in.FormVersion = w.form
		resp := pmworkflow.Response{
			Consent: true, FormVersion: in.FormVersion, ConsentVersion: in.ConsentVersion, Synthetic: p.test,
			Profile: pmworkflow.Profile{
				Company: p.company, Role: p.role, FirmSize: p.firm, YearsPM: p.years, JobSize: p.size,
				JobTypes: p.jobTypes, Support: "Support " + p.name, ActiveJobs: p.jobs,
			},
			Notes: p.notes, TimeSplitOther: "",
			ContactEmail: fmt.Sprintf("%s-%s@example.test", secretEmailPart, p.name), WantsFollowup: true,
		}
		// Three to five tasks each, never the same mark-up twice: pain
		// and hours cycle at different lengths, with gaps.
		for j := 0; j < 3+i%3; j++ {
			ta := pmworkflow.TaskAnswer{TaskID: tasks[(i+j)%len(tasks)], KCR: kcrs[(i+j)%len(kcrs)]}
			if (i+j)%4 != 0 {
				ta.Pain = ptr(1 + (i*2+j)%5)
			}
			if (i+j)%3 != 0 {
				ta.Hours = ptr(float64((i+2*j)%6) + 0.5*float64(j%2))
			}
			switch (i + j) % 5 {
			case 0:
				ta.Note = "Chasing submittals by Email"
			case 1:
				ta.Note = "chasing SUBMITTALS by phone"
			case 2:
				ta.Note = "100%_done never"
			}
			ta.Tools = []string{"Spreadsheet", "spreadsheet", "", "Procore"}[(i+j)%4]
			ta.Frequency = []string{"Daily", "", "weekly"}[(i+j)%3]
			if ta.Empty() {
				ta.KCR = "keep"
			}
			resp.Tasks = append(resp.Tasks, ta)
		}
		if i%2 == 0 {
			resp.Tasks = append(resp.Tasks, pmworkflow.TaskAnswer{Added: true, SectionID: "daily", Text: "Added by " + p.name, KCR: "change", Pain: ptr(4)})
		}
		for j := 0; j < 1+i%3; j++ {
			to := pmworkflow.ToolAnswer{ToolID: tools[(i+j)%len(tools)], Uses: []string{"yes", "no", ""}[(i+j)%3], UsedFor: "Used for " + p.name}
			if (i+j)%2 == 0 {
				to.Hours = ptr(float64(1 + (i+j)%7))
			}
			resp.Tools = append(resp.Tools, to)
		}
		resp.TimeSplit = []pmworkflow.SplitAnswer{{SplitID: splits[i%len(splits)], Percent: 30 + i}, {SplitID: splits[(i+1)%len(splits)], Percent: 20 + (i*7)%30}}
		resp.Open = []pmworkflow.OpenAnswer{{QuestionID: questions[i%len(questions)], Answer: "Answer from " + p.name}}
		if i%2 == 1 {
			resp.Open = append(resp.Open, pmworkflow.OpenAnswer{QuestionID: questions[(i+1)%len(questions)], Answer: "second answer, " + strings.ToUpper(p.name)})
		}
		if err := in.Check(&resp); err != nil {
			t.Fatalf("seed %s: %v", p.name, err)
		}
		def := []byte(`{"formVersion":"` + w.form + `","marker":"pmd-instrument"}`)
		id, err := w.repo.PMWInsert(w.ctx, &in, def, &resp)
		if err != nil {
			t.Fatalf("seed %s: %v", p.name, err)
		}
		q.ids[p.name] = id
		if p.status != "" {
			w.judge(id, p.status)
		}
		// Whole seconds, a minute apart: a row carries its times to the
		// second, so the reference can only order times that differ by
		// one. What a query does within a second has a test of its own.
		base := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
		if _, err := w.pool.Exec(w.ctx, `
      UPDATE pmw_respondents
         SET submitted_at = $2,
             reviewed_at = CASE WHEN reviewed_at IS NULL THEN NULL ELSE $3::timestamptz END
       WHERE public_id = $1`, id, base.Add(time.Duration(i)*time.Minute), base.Add(time.Duration(100-i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}

	q.load()
	if len(q.rows["respondents"]) != 9 {
		t.Fatalf("the usable scope holds %d of this world's respondents, want 9", len(q.rows["respondents"]))
	}
	return q
}

// load makes the world's tokens and reads what its answers are checked
// against: the codebook, and every dataset's rows at the usable scope.
func (q *qWorld) load() {
	t, w := q.t, q.pmdWorld
	t.Helper()
	q.allID, q.all = w.token(servicetoken.ScopeCurated, servicetoken.ScopeUsable, servicetoken.ScopeTest, servicetoken.ScopeCompany)
	q.plainID, q.plain = w.token(servicetoken.ScopeCurated, servicetoken.ScopeUsable, servicetoken.ScopeTest)

	// The codebook, for what each column is and allows.
	q.cols, q.order = map[string]map[string]qCol{}, map[string][]string{}
	cb := w.call(pmdCodebook, map[string]any{"scope": "usable"}, bearer(q.all)...)
	if cb.status != http.StatusOK {
		t.Fatalf("codebook: %d %s", cb.status, cb.body)
	}
	for _, d := range cb.json["datasets"].([]any) {
		ds := d.(map[string]any)
		name := ds["name"].(string)
		q.cols[name] = map[string]qCol{}
		for _, c := range ds["columns"].([]any) {
			cm := c.(map[string]any)
			col := qCol{name: cm["name"].(string), typ: cm["type"].(string)}
			col.ordered, _ = cm["ordered"].(bool)
			for _, v := range anyList(cm["allowedValues"]) {
				col.allowed = append(col.allowed, fmt.Sprint(v))
			}
			for _, v := range anyList(cm["operators"]) {
				col.ops = append(col.ops, v.(string))
			}
			col.groupable, _ = cm["groupable"].(bool)
			col.freeText, _ = cm["freeText"].(bool)
			for _, v := range anyList(cm["measures"]) {
				col.measures = append(col.measures, v.(string))
			}
			q.cols[name][col.name] = col
			q.order[name] = append(q.order[name], col.name)
		}
	}
	// The reference rows: the export, which the query engine has no
	// part in.
	q.rows, q.parents = map[string][]map[string]any{}, map[string]map[string]any{}
	for _, name := range qDatasets {
		q.rows[name] = q.reference(name, "usable")
	}
	for _, row := range q.rows["respondents"] {
		q.parents[row["user_id"].(string)] = row
	}
}

func anyList(v any) []any {
	l, _ := v.([]any)
	return l
}

// reference is a dataset's rows at a scope, this world's only, from the
// export.
func (q *qWorld) reference(dataset, scope string) []map[string]any {
	q.t.Helper()
	// This world's respondents by id. The scope holds every world's, and
	// with a dozen worlds seeded side by side that is more than one
	// response may carry.
	ids := make([]string, 0, len(q.ids))
	for _, id := range q.ids {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	r := q.call(pmdExport, map[string]any{"dataset": dataset, "scope": scope, "format": "json", "respondentIds": ids}, bearer(q.all)...)
	if r.status != http.StatusOK {
		q.t.Fatalf("export %s at %s: %d %s", dataset, scope, r.status, r.body)
	}
	var out []map[string]any
	for _, row := range exportRows(q.t, r) {
		if row["form_version"] == q.form {
			out = append(out, row)
		}
	}
	return out
}

// ---- the second way of working out an answer

// value is a row's value of a column, a parent's for respondent.<col>.
func (q *qWorld) value(dataset string, row map[string]any, name string) (any, qCol) {
	q.t.Helper()
	if rest, ok := strings.CutPrefix(name, "respondent."); ok {
		parent := q.parents[row["user_id"].(string)]
		col, known := q.cols["respondents"][rest]
		if !known || parent == nil {
			q.t.Fatalf("no respondents column %q, or no parent row", rest)
		}
		return parent[rest], col
	}
	col, known := q.cols[dataset][name]
	if !known {
		q.t.Fatalf("no %s column %q", dataset, name)
	}
	return row[name], col
}

func rankOf(c qCol, v any) (int, bool) {
	s, ok := v.(string)
	at := slices.Index(c.allowed, s)
	return at, ok && at >= 0
}

func asTime(t *testing.T, v any) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, v.(string))
	if err != nil {
		t.Fatalf("not a time: %v", v)
	}
	return at
}

// compareValues orders two values of a column that are both there.
func compareValues(t *testing.T, c qCol, a, b any) int {
	t.Helper()
	switch {
	case c.typ == "enum" && c.ordered:
		ra, _ := rankOf(c, a)
		rb, _ := rankOf(c, b)
		return ra - rb
	case c.typ == "int", c.typ == "number":
		return cmpFloat(a.(float64), b.(float64))
	case c.typ == "bool":
		return btoi(a.(bool)) - btoi(b.(bool))
	case c.typ == "time":
		return asTime(t, a).Compare(asTime(t, b))
	}
	return strings.Compare(a.(string), b.(string))
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// matches is whether a row satisfies a condition, by the reference's
// rules: a null matches no comparison, so ne, nin and not do match it;
// an ordered enum compares by place; contains and starts_with ignore
// case and nothing else does.
func (q *qWorld) matches(dataset string, row map[string]any, cond map[string]any) bool {
	q.t.Helper()
	if list, ok := cond["and"].([]any); ok {
		for _, c := range list {
			if !q.matches(dataset, row, c.(map[string]any)) {
				return false
			}
		}
		return true
	}
	if list, ok := cond["or"].([]any); ok {
		for _, c := range list {
			if q.matches(dataset, row, c.(map[string]any)) {
				return true
			}
		}
		return false
	}
	if inner, ok := cond["not"].(map[string]any); ok {
		return !q.matches(dataset, row, inner)
	}
	v, col := q.value(dataset, row, cond["col"].(string))
	op, want := cond["op"].(string), cond["value"]
	// An ordered enum's answer with no place among the options has
	// nothing to be compared by.
	placed := func(x any) bool {
		if col.typ == "enum" && col.ordered {
			_, ok := rankOf(col, x)
			return ok
		}
		return x != nil
	}
	equal := func(x any) bool {
		if v == nil {
			return false
		}
		if col.typ == "time" {
			return asTime(q.t, v).Equal(asTime(q.t, x))
		}
		return v == x
	}
	switch op {
	case "is_null":
		return v == nil
	case "not_null":
		return v != nil
	case "eq":
		return equal(want)
	case "ne":
		return !equal(want)
	case "in", "nin":
		in := slices.ContainsFunc(want.([]any), equal)
		return in == (op == "in")
	case "lt", "lte", "gt", "gte":
		if !placed(v) {
			return false
		}
		c := compareValues(q.t, col, v, want)
		return map[string]bool{"lt": c < 0, "lte": c <= 0, "gt": c > 0, "gte": c >= 0}[op]
	case "between":
		pair := want.([]any)
		return placed(v) && compareValues(q.t, col, v, pair[0]) >= 0 && compareValues(q.t, col, v, pair[1]) <= 0
	case "contains":
		return v != nil && strings.Contains(strings.ToLower(v.(string)), strings.ToLower(want.(string)))
	case "starts_with":
		return v != nil && strings.HasPrefix(strings.ToLower(v.(string)), strings.ToLower(want.(string)))
	}
	q.t.Fatalf("the reference has no operator %q", op)
	return false
}

// before orders two rows by an order_by and then by the row's own key,
// by the reference's rules: text folded and cut to 256 characters and
// compared by code point, an ordered enum by place, a value that is not
// there (or has no place) where nulls says.
func (q *qWorld) before(dataset string, orderBy []map[string]any) func(a, b map[string]any) int {
	return func(a, b map[string]any) int {
		for _, k := range orderBy {
			name, _ := k["col"].(string)
			va, col := q.value(dataset, a, name)
			vb, _ := q.value(dataset, b, name)
			if col.typ == "enum" && col.ordered {
				if _, ok := rankOf(col, va); !ok {
					va = nil
				}
				if _, ok := rankOf(col, vb); !ok {
					vb = nil
				}
			} else if col.typ == "string" || col.typ == "enum" {
				va, vb = folded(va), folded(vb)
			}
			desc, first := k["dir"] == "desc", k["nulls"] == "first"
			var c int
			switch {
			case va == nil && vb == nil:
			case va == nil:
				c = map[bool]int{true: -1, false: 1}[first]
			case vb == nil:
				c = map[bool]int{true: 1, false: -1}[first]
			default:
				if c = compareValues(q.t, col, va, vb); desc {
					c = -c
				}
			}
			if c != 0 {
				return c
			}
		}
		for _, name := range qKeys[dataset] {
			var c int
			switch va := a[name].(type) {
			case string:
				c = strings.Compare(va, b[name].(string))
			case float64:
				c = cmpFloat(va, b[name].(float64))
			}
			if c != 0 {
				return c
			}
		}
		return 0
	}
}

func folded(v any) any {
	s, ok := v.(string)
	if !ok {
		return nil
	}
	r := []rune(strings.ToLower(s))
	if len(r) > pmquery.SortTextChars {
		r = r[:pmquery.SortTextChars]
	}
	return string(r)
}

// identity names a row by its dataset's key.
func identity(dataset string, row map[string]any) string {
	parts := make([]string, 0, 4)
	for _, k := range qKeys[dataset] {
		parts = append(parts, fmt.Sprint(row[k]))
	}
	return strings.Join(parts, "|")
}

// expect is the identities the reference says a query returns, in
// order.
func (q *qWorld) expect(dataset string, where map[string]any, orderBy []map[string]any) []string {
	q.t.Helper()
	// Through JSON, as the server will read it: a number is a float64
	// there whatever it was written as here.
	if where != nil {
		b, _ := json.Marshal(where)
		where = nil
		_ = json.Unmarshal(b, &where)
	}
	var keep []map[string]any
	for _, row := range q.rows[dataset] {
		if where == nil || q.matches(dataset, row, where) {
			keep = append(keep, row)
		}
	}
	slices.SortFunc(keep, q.before(dataset, orderBy))
	out := make([]string, len(keep))
	for i, row := range keep {
		out[i] = identity(dataset, row)
	}
	return out
}

// ---- asking

// ask runs a query through every page and returns the rows, with each
// page's reply.
func (q *qWorld) ask(token string, body map[string]any) ([]map[string]any, []reply) {
	q.t.Helper()
	var rows []map[string]any
	var pages []reply
	req := map[string]any{}
	for k, v := range body {
		req[k] = v
	}
	for {
		r := q.call(pmdQuery, req, bearer(token)...)
		if r.status != http.StatusOK {
			q.t.Fatalf("QueryPm %v: %d %s", body, r.status, r.body)
		}
		q.leaks("a query", r.body)
		pages = append(pages, r)
		for _, row := range anyList(r.json["rows"]) {
			rows = append(rows, row.(map[string]any))
		}
		next, _ := r.json["nextPageToken"].(string)
		if next == "" {
			return rows, pages
		}
		if len(pages) > 2000 {
			q.t.Fatalf("QueryPm %v never reached a last page", body)
		}
		req["pageToken"] = next
	}
}

// got is the identities a query returned, in order.
func (q *qWorld) got(dataset string, where map[string]any, orderBy []map[string]any, limit int) []string {
	q.t.Helper()
	// Only the row's key comes back: enough to say which rows and in
	// what order, and a fraction of the bytes. What a row carries is
	// TestQueryPmReturnsTheColumnsAskedFor's to check.
	// And the total: it is a statement of its own, with the same
	// conditions and none of the order, so it is asked for with every
	// order and with a third of the conditions. Not on a paged read,
	// where it would be counted again for every page.
	q.asked++
	total := limit >= 500 && (orderBy != nil || q.asked%3 == 0)
	body := map[string]any{"dataset": dataset, "scope": "usable", "formVersion": q.form, "limit": limit, "select": qKeys[dataset], "includeTotal": total}
	if where != nil {
		body["where"] = where
	}
	if orderBy != nil {
		body["orderBy"] = orderBy
	}
	rows, pages := q.ask(q.all, body)
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = identity(dataset, row)
	}
	for i, page := range pages {
		if !total {
			break
		}
		if total, ok := page.json["totalCount"].(float64); !ok && len(rows) > 0 || int(total) != len(rows) {
			w, _ := json.Marshal(where)
			o, _ := json.Marshal(orderBy)
			q.t.Errorf("%s, where %s, orderBy %s: page %d says totalCount %v, and the pages hold %d rows", dataset, w, o, i+1, page.json["totalCount"], len(rows))
			break
		}
	}
	return out
}

func (q *qWorld) check(what, dataset string, where map[string]any, orderBy []map[string]any, limit int) {
	q.t.Helper()
	want, got := q.expect(dataset, where, orderBy), q.got(dataset, where, orderBy, limit)
	if !slices.Equal(got, want) {
		w, _ := json.Marshal(where)
		o, _ := json.Marshal(orderBy)
		q.t.Errorf("%s on %s, limit %d\n  where   %s\n  orderBy %s\n  got  %d rows %v\n  want %d rows %v",
			what, dataset, limit, w, o, len(got), short(got), len(want), short(want))
	}
}

func short(ids []string) []string {
	if len(ids) > 12 {
		return append(slices.Clone(ids[:12]), "...")
	}
	return ids
}

// ---- the sweeps

// Every column of every dataset, sorted each way a sort can go: up and
// down, with the rows that have no value last and first.
func TestQueryPmSortsEveryColumnEveryWay(t *testing.T) {
	t.Parallel()
	q := newQueryWorld(t)
	checked := 0
	for _, dataset := range qDatasets {
		for _, name := range q.order[dataset] {
			for _, dir := range []string{"asc", "desc"} {
				for _, nulls := range []string{"last", "first"} {
					q.check("sort by "+name, dataset, nil, []map[string]any{{"col": name, "dir": dir, "nulls": nulls}}, 500)
					checked++
				}
			}
			// And a page at a time, which is where a wrong "after" for a
			// null or a tie would drop or repeat a row: four or five
			// pages, whatever the dataset's size.
			size := max(3, len(q.rows[dataset])/4)
			paged := []map[string]any{{"col": name, "nulls": "first"}}
			if checked%8 == 0 {
				paged = []map[string]any{{"col": name, "dir": "desc"}}
			}
			q.check("paged sort by "+name, dataset, nil, paged, size)
		}
	}
	if checked < 560 {
		t.Fatalf("only %d sorts were checked: the sweep is not covering the codebook", checked)
	}
	// The seed has what makes these sorts mean something.
	sizes := map[string]bool{}
	for _, row := range q.rows["respondents"] {
		sizes[row["firm_size"].(string)] = true
	}
	if !sizes[""] || len(sizes) < 4 {
		t.Fatalf("the seed's firm sizes are %v: no answer not given, or too few to order", sizes)
	}
}

// An ordered answer sorts by its place among the options, which is not
// its spelling: "11-50" comes before "51-200" and after "1-10".
func TestQueryPmOrdersAnOrderedAnswerByPlace(t *testing.T) {
	q := newQueryWorld(t)
	rows, _ := q.ask(q.all, map[string]any{
		"dataset": "respondents", "scope": "usable", "formVersion": q.form,
		"select": []string{"user_id", "firm_size"}, "orderBy": []map[string]any{{"col": "firm_size"}},
	})
	firms := options(t, "firm_size")
	last, spelt := -1, []string{}
	for _, row := range rows {
		at := slices.Index(firms, row["firm_size"].(string))
		if at < 0 {
			at = len(firms) // not given: after every place, nulls last
		}
		if at < last {
			t.Fatalf("firm sizes out of the options' order: %v", rows)
		}
		last = at
		spelt = append(spelt, row["firm_size"].(string))
	}
	if sort.StringsAreSorted(spelt[:len(spelt)-2]) {
		t.Skipf("the options happen to sort the same by spelling (%v): this seed cannot tell place from spelling", spelt)
	}
}

// Several keys, at page sizes from one row to all of them: the same
// rows in the same order every time, none twice and none missing.
func TestQueryPmPagesTheSameAtEverySize(t *testing.T) {
	q := newQueryWorld(t)
	cases := []struct {
		dataset string
		where   map[string]any
		order   []map[string]any
	}{
		{"respondents", nil, []map[string]any{{"col": "role"}, {"col": "active_jobs", "dir": "desc", "nulls": "first"}}},
		{"respondents", nil, []map[string]any{{"col": "notes", "dir": "desc"}, {"col": "firm_size", "nulls": "first"}}},
		{"respondents", nil, []map[string]any{{"col": "company_key"}, {"col": "submitted_at", "dir": "desc"}}},
		// Two notes alike for their first 256 characters tie, whatever
		// follows, and fall to the next key: here the one whose years
		// are given comes first, though its note ends "two".
		{"respondents", nil, []map[string]any{{"col": "notes"}, {"col": "years_pm"}}},
		{"respondents", nil, []map[string]any{{"col": "job_types"}}},
		{"tasks", nil, []map[string]any{{"col": "pain", "dir": "desc"}, {"col": "hours", "dir": "desc", "nulls": "last"}}},
		{"tasks", nil, []map[string]any{{"col": "respondent.years_pm", "nulls": "first"}, {"col": "kcr"}, {"col": "note", "dir": "desc"}}},
		{"tasks", map[string]any{"col": "pain", "op": "gte", "value": 2}, []map[string]any{{"col": "tools"}, {"col": "is_added", "dir": "desc"}}},
		{"answers", nil, []map[string]any{{"col": "part", "dir": "desc"}, {"col": "hours", "nulls": "first"}, {"col": "answer"}}},
		{"tools", nil, []map[string]any{{"col": "uses"}, {"col": "hours", "dir": "desc", "nulls": "first"}, {"col": "respondent.active_jobs"}}},
		{"time_split", nil, []map[string]any{{"col": "percent", "dir": "desc"}}},
		{"open_answers", nil, nil},
	}
	for _, tc := range cases {
		for _, limit := range []int{1, 2, 3, 500} {
			q.check("paging", tc.dataset, tc.where, tc.order, limit)
		}
	}
	// A page is as long as asked and no longer, and says how many in all.
	rows, pages := q.ask(q.all, map[string]any{"dataset": "tasks", "scope": "usable", "formVersion": q.form, "limit": 4, "includeTotal": true})
	total := len(q.rows["tasks"])
	if len(rows) != total || len(pages) != (total+3)/4 {
		t.Fatalf("%d rows over %d pages, want %d over %d", len(rows), len(pages), total, (total+3)/4)
	}
	for i, p := range pages {
		want := 4
		if i == len(pages)-1 {
			want = total - 4*(len(pages)-1)
		}
		if p.json["rowCount"] != float64(want) || p.json["totalCount"] != float64(total) {
			t.Errorf("page %d: rowCount %v totalCount %v, want %d and %d", i, p.json["rowCount"], p.json["totalCount"], want, total)
		}
		if p.json["asOf"] != pages[0].json["asOf"] || p.json["snapshotHash"] != pages[0].json["snapshotHash"] {
			t.Errorf("page %d reads as of %v (%v), the first as of %v (%v)", i,
				p.json["asOf"], p.json["snapshotHash"], pages[0].json["asOf"], pages[0].json["snapshotHash"])
		}
	}
}

// values is a column's distinct values among a dataset's rows, in the
// column's own order, without the rows that have none.
func (q *qWorld) values(dataset, name string) []any {
	q.t.Helper()
	var out []any
	var col qCol
	for _, row := range q.rows[dataset] {
		v, c := q.value(dataset, row, name)
		col = c
		if v != nil && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	if col.typ == "enum" && col.ordered {
		out = slices.DeleteFunc(out, func(v any) bool { _, ok := rankOf(col, v); return !ok })
	}
	slices.SortFunc(out, func(a, b any) int { return compareValues(q.t, col, a, b) })
	return out
}

// conditions is one condition per operator a column takes, on values
// the data holds, so that each one splits the rows.
func (q *qWorld) conditions(dataset, name string) []map[string]any {
	q.t.Helper()
	_, col := q.value(dataset, q.rows[dataset][0], name)
	vals := q.values(dataset, name)
	leaf := func(op string, v any) map[string]any {
		if v == nil {
			return map[string]any{"col": name, "op": op}
		}
		return map[string]any{"col": name, "op": op, "value": v}
	}
	var out []map[string]any
	for _, op := range col.ops {
		switch op {
		case "is_null", "not_null":
			out = append(out, leaf(op, nil))
		case "eq", "ne":
			for _, v := range pick(vals) {
				out = append(out, leaf(op, v))
			}
			if col.typ == "string" || col.typ == "enum" {
				out = append(out, leaf(op, ""))
			}
		case "in", "nin":
			if len(vals) > 0 {
				out = append(out, leaf(op, []any{vals[0], vals[len(vals)-1]}), leaf(op, []any{vals[len(vals)/2]}))
			}
		case "lt", "lte", "gt", "gte":
			for _, v := range pick(vals) {
				out = append(out, leaf(op, v))
			}
		case "between":
			if len(vals) > 0 {
				out = append(out, leaf(op, []any{vals[0], vals[len(vals)/2]}), leaf(op, []any{vals[len(vals)/2], vals[len(vals)-1]}))
			}
		case "contains", "starts_with":
			for _, v := range pick(vals) {
				r := []rune(v.(string))
				if len(r) < 2 {
					continue
				}
				// The other case from the data's, and for contains a
				// piece from the middle.
				piece := r[:min(len(r), 3)]
				if op == "contains" {
					from := len(r) / 3
					piece = r[from:min(len(r), from+4)]
				}
				if len(piece) < 2 || len(piece) > 100 {
					continue
				}
				out = append(out, leaf(op, swapCase(string(piece))))
			}
		}
	}
	return out
}

// pick is a few of a column's values: the ends and the middle.
func pick(vals []any) []any {
	switch len(vals) {
	case 0:
		return nil
	case 1, 2:
		return vals
	}
	return []any{vals[0], vals[len(vals)/2], vals[len(vals)-1]}
}

func swapCase(s string) string {
	if up := strings.ToUpper(s); up != s {
		return up
	}
	return strings.ToLower(s)
}

// Every operator each column takes, on every column of every dataset,
// alone and negated.
func TestQueryPmFiltersEveryColumnByEveryOperator(t *testing.T) {
	t.Parallel()
	q := newQueryWorld(t)
	checked, split := 0, 0
	ops := map[string]int{}
	for _, dataset := range qDatasets {
		total := len(q.rows[dataset])
		for _, name := range q.order[dataset] {
			// The columns every dataset starts and ends with are swept
			// on respondents, tasks and answers; on the three small
			// datasets, only the columns that are their own.
			if _, shared := q.cols["tasks"][name]; shared && slices.Contains([]string{"tools", "time_split", "open_answers"}, dataset) &&
				!slices.Contains([]string{"position", "hours", "is_added"}, name) {
				continue
			}
			conds := q.conditions(dataset, name)
			for i, cond := range conds {
				q.check("filter", dataset, cond, nil, 500)
				checked++
				ops[cond["op"].(string)]++
				if n := len(q.expect(dataset, cond, nil)); n > 0 && n < total {
					split++
				}
				// Negated, and inside an or with its neighbour: the
				// places a null would go missing if a condition could be
				// unknown.
				switch i % 4 {
				case 0:
					q.check("negated filter", dataset, map[string]any{"not": cond}, nil, 500)
				case 2:
					other := conds[(i+1)%len(conds)]
					q.check("nested filter", dataset, map[string]any{"or": []any{
						map[string]any{"not": cond},
						map[string]any{"and": []any{cond, map[string]any{"not": other}}},
					}}, nil, 500)
				}
			}
		}
	}
	for _, op := range []string{"eq", "ne", "in", "nin", "lt", "lte", "gt", "gte", "between", "is_null", "not_null", "contains", "starts_with"} {
		if ops[op] < 20 {
			t.Errorf("%s was checked %d times: the sweep is not covering it", op, ops[op])
		}
	}
	// A sweep whose conditions all matched everything or nothing would
	// pass with the where ignored.
	if checked < 700 || split < checked/3 {
		t.Fatalf("%d conditions checked, %d of them splitting the rows: too few to mean anything", checked, split)
	}
}

// A child dataset reaches the respondent's own columns, the ones it
// does not carry, to filter, to sort and to read.
func TestQueryPmReachesTheRespondentFromEveryChildDataset(t *testing.T) {
	t.Parallel()
	q := newQueryWorld(t)
	for _, dataset := range qDatasets[1:] {
		for _, name := range []string{"respondent.years_pm", "respondent.active_jobs", "respondent.job_size", "respondent.notes", "respondent.job_types", "respondent.reviewed_at", "respondent.updated_at", "respondent.company_key"} {
			for _, cond := range q.conditions(dataset, name) {
				q.check("filter by the respondent", dataset, cond, nil, 500)
			}
			q.check("sort by the respondent", dataset, nil, []map[string]any{{"col": name, "dir": "desc", "nulls": "first"}}, 500)
			q.check("paged sort by the respondent", dataset, nil, []map[string]any{{"col": name}}, max(3, len(q.rows[dataset])/4))
		}
		rows, pages := q.ask(q.all, map[string]any{
			"dataset": dataset, "scope": "usable", "formVersion": q.form,
			"select": []string{"user_id", "respondent.years_pm", "respondent.active_jobs", "respondent.company_name"},
		})
		if len(rows) != len(q.rows[dataset]) {
			t.Fatalf("%s: %d rows, want %d", dataset, len(rows), len(q.rows[dataset]))
		}
		for _, row := range rows {
			parent := q.parents[row["user_id"].(string)]
			if len(row) != 4 || row["respondent.years_pm"] != parent["years_pm"] ||
				row["respondent.active_jobs"] != parent["active_jobs"] || row["respondent.company_name"] != parent["company_name"] {
				t.Fatalf("%s row %v, its respondent has years_pm %v, active_jobs %v, company_name %v",
					dataset, row, parent["years_pm"], parent["active_jobs"], parent["company_name"])
			}
		}
		cols, _ := json.Marshal(pages[0].json["columns"])
		if string(cols) != `[{"name":"user_id","type":"string"},{"name":"respondent.years_pm","type":"enum"},{"name":"respondent.active_jobs","type":"int"},{"name":"respondent.company_name","type":"string"}]` {
			t.Errorf("%s: columns = %s", dataset, cols)
		}
	}
}

// What a query returns: the columns asked for, in the order asked for,
// every one on every row, typed as the codebook types them; and with no
// select, the dataset's own columns as the export has them.
func TestQueryPmReturnsTheColumnsAskedFor(t *testing.T) {
	q := newQueryWorld(t)
	for _, dataset := range qDatasets {
		rows, pages := q.ask(q.all, map[string]any{"dataset": dataset, "scope": "usable", "formVersion": q.form})
		var names []string
		for _, c := range anyList(pages[0].json["columns"]) {
			cm := c.(map[string]any)
			names = append(names, cm["name"].(string))
			if want := q.cols[dataset][cm["name"].(string)].typ; cm["type"] != want {
				t.Errorf("%s.%s is typed %v, the codebook says %s", dataset, cm["name"], cm["type"], want)
			}
		}
		if !slices.Equal(names, q.order[dataset]) {
			t.Errorf("%s with no select returns %v, the dataset's columns are %v", dataset, names, q.order[dataset])
		}
		// Row for row what the export says, value for value.
		byID := map[string]map[string]any{}
		for _, row := range q.rows[dataset] {
			byID[identity(dataset, row)] = row
		}
		for _, row := range rows {
			want := byID[identity(dataset, row)]
			if len(row) != len(names) {
				t.Fatalf("%s: a row of %d values, want every one of %d columns: %v", dataset, len(row), len(names), row)
			}
			for _, name := range names {
				if got, ok := row[name]; !ok || got != want[name] {
					t.Fatalf("%s row %s: %s = %v (present %v), the export has %v", dataset, identity(dataset, row), name, got, ok, want[name])
				}
			}
		}
	}
	// A select is returned in its own order, whatever the dataset's.
	rows, pages := q.ask(q.all, map[string]any{
		"dataset": "tasks", "scope": "usable", "formVersion": q.form, "limit": 3,
		"select": []string{"pain", "user_id", "note", "task_id"},
	})
	cols, _ := json.Marshal(pages[0].json["columns"])
	if string(cols) != `[{"name":"pain","type":"int"},{"name":"user_id","type":"string"},{"name":"note","type":"string"},{"name":"task_id","type":"string"}]` {
		t.Errorf("columns = %s", cols)
	}
	for _, row := range rows {
		if len(row) != 4 {
			t.Fatalf("a row of %d values for a select of four: %v", len(row), row)
		}
	}
	// A page's rows are in the body in the order asked for, not only in
	// the decoded list.
	if !bytes.Contains(pages[0].body, []byte(`"rows":[`)) {
		t.Errorf("a page without rows: %s", pages[0].body)
	}
}
