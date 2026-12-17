package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reh3376/career-site/services/api/internal/handlers"
	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
)

// QueryPm with group_by (FR-PMD-19, FR-PMD-20, ADR 0037), checked the
// way the queries of rows are: against a second working-out that knows
// nothing about SQL. Here it groups the export's rows in Go, drops
// every group under the minimum group size, and works each measure out
// by hand. The engine is right when it returns the same groups with
// the same figures in the same order.

// groupBudget is qBudget with a minimum group size.
func groupBudget(k int) handlers.ServiceAuthConfig {
	cfg := qBudget
	cfg.MinGroupSize = k
	return cfg
}

// gPeople is how many respondents newGroupWorld seeds, and gUsable how
// many of them the usable scope holds: all but one excluded and two
// test runs.
const (
	gPeople = 34
	gUsable = 31
)

// newGroupWorld seeds enough respondents that groups come in every
// size: a role most of them share and roles two or three hold, firms
// of one, answers not given, and four months of submissions. k is the
// minimum group size the server is run with.
func newGroupWorld(t *testing.T, k int) *qWorld {
	t.Helper()
	q := &qWorld{pmdWorld: newPmdWorld(t, groupBudget(k)), ids: map[string]string{}}
	w := q.pmdWorld
	roles, firms, years, sizes := options(t, "role"), options(t, "firm_size"), options(t, "years_pm"), options(t, "job_size")
	tasks, tools := itemIDs(pmworkflow.KindTask, 6), itemIDs(pmworkflow.KindTool, 3)
	splits, questions := itemIDs(pmworkflow.KindTimeSplit, 3), itemIDs(pmworkflow.KindQuestion, 2)
	companies := []string{"Quarry Row Builders", "Tidewater Mechanical", "Lantern Electric", "Saltbox Interiors"}
	kcrs := []string{"keep", "keep", "change", "remove", ""}
	// Monday 3 August 2026: the buckets a week, a month and a quarter
	// cut all fall inside what follows.
	base := time.Date(2026, 8, 3, 6, 0, 0, 0, time.UTC)

	for i := range gPeople {
		role := roles[0]
		switch i % 8 {
		case 4, 5:
			role = roles[1]
		case 6:
			role = roles[min(2, len(roles)-1)]
		case 7:
			// One or two people to a role: never enough to be shown.
			role = roles[min(3+(i/8)%2, len(roles)-1)]
		}
		p := pmworkflow.Profile{
			Role: role, Company: companies[i%len(companies)],
			FirmSize: firms[(i/2)%len(firms)], YearsPM: years[(i*3)%len(years)], JobSize: sizes[i%len(sizes)],
			JobTypes: "Fit-out", Support: fmt.Sprintf("Support %d", i),
		}
		if i%12 == 11 {
			p.Company = fmt.Sprintf("Solo Works %d", i)
		}
		if i%9 == 0 {
			p.FirmSize = ""
		}
		if i%7 == 3 {
			p.YearsPM = ""
		}
		if i%6 == 5 {
			p.JobSize = ""
		}
		if i%10 != 3 {
			p.ActiveJobs = ptr(i % 9)
		}
		in := pmworkflow.Current
		in.FormVersion = w.form
		resp := pmworkflow.Response{
			Consent: true, FormVersion: in.FormVersion, ConsentVersion: in.ConsentVersion, Synthetic: i >= gPeople-2,
			Profile: p, Notes: fmt.Sprintf("note %d", i),
			ContactEmail: fmt.Sprintf("%s-%d@example.test", secretEmailPart, i), WantsFollowup: true,
		}
		for j := range 5 {
			ta := pmworkflow.TaskAnswer{TaskID: tasks[(i+j)%len(tasks)], KCR: kcrs[(i+2*j)%len(kcrs)]}
			if (i+j)%6 != 0 {
				ta.Pain = ptr(1 + (i*3+j*2)%5)
			}
			if (i+j)%4 != 1 {
				ta.Hours = ptr(float64((i+3*j)%7) + 0.25*float64(j%3))
			}
			if ta.Empty() {
				ta.KCR = "keep"
			}
			resp.Tasks = append(resp.Tasks, ta)
		}
		for j := range 2 {
			to := pmworkflow.ToolAnswer{ToolID: tools[(i+j)%len(tools)], Uses: []string{"yes", "yes", "no", ""}[(i+j)%4]}
			if (i+j)%3 != 0 {
				to.Hours = ptr(float64(1 + (i+2*j)%9))
			}
			if to.Uses == "" && to.Hours == nil {
				to.Uses = "no"
			}
			resp.Tools = append(resp.Tools, to)
		}
		resp.TimeSplit = []pmworkflow.SplitAnswer{
			{SplitID: splits[i%len(splits)], Percent: 30 + i%40},
			{SplitID: splits[(i+1)%len(splits)], Percent: 20 + (i*7)%30},
		}
		resp.Open = []pmworkflow.OpenAnswer{{QuestionID: questions[i%len(questions)], Answer: fmt.Sprintf("Answer %d", i)}}
		if err := in.Check(&resp); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
		def := []byte(`{"formVersion":"` + w.form + `","marker":"pmd-instrument"}`)
		id, err := w.repo.PMWInsert(w.ctx, &in, def, &resp)
		if err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
		q.ids[strconv.Itoa(i)] = id
		switch {
		case i == gPeople-3:
			w.judge(id, "excluded")
		case i%10 == 4:
			w.judge(id, "hold")
		case i%10 != 7:
			w.judge(id, "accepted")
		}
		at := base.Add(time.Duration(i)*72*time.Hour + time.Duration((i*5)%24)*time.Hour)
		if _, err := w.pool.Exec(w.ctx, `UPDATE pmw_respondents SET submitted_at = $2 WHERE public_id = $1`, id, at); err != nil {
			t.Fatal(err)
		}
	}
	q.load()
	if n := len(q.rows["respondents"]); n != gUsable {
		t.Fatalf("the usable scope holds %d of this world's respondents, want %d", n, gUsable)
	}
	return q
}

// ---- the second way of working out a grouped answer

// gKey is one key of a group_by and gMeasure one measure, as a test
// asks for them.
type gKey struct {
	col, bucket string
	bins        []float64
}

func (k gKey) body() any {
	switch {
	case k.bucket != "":
		return map[string]any{"col": k.col, "bucket": k.bucket}
	case k.bins != nil:
		return map[string]any{"col": k.col, "bins": k.bins}
	}
	return k.col
}

type gMeasure struct{ fn, col, as string }

func (m gMeasure) body() map[string]any {
	out := map[string]any{"fn": m.fn, "as": m.as}
	if m.col != "" {
		out["col"] = m.col
	}
	return out
}

func keyBodies(keys []gKey) []any {
	out := make([]any, len(keys))
	for i, k := range keys {
		out[i] = k.body()
	}
	return out
}

func measureBodies(ms []gMeasure) []any {
	out := make([]any, len(ms))
	for i, m := range ms {
		out[i] = m.body()
	}
	return out
}

// gGroup is one group as the reference worked it out.
type gGroup struct {
	// shown is each key as an answer shows it. place is each key as an
	// order's last resort sorts it: the key itself, or for bins the
	// number of the bin.
	shown, place []any
	users        map[string]bool
	rows         []map[string]any
	// vals is each measure's value, by its name.
	vals map[string]any
}

func binLabel(edges []float64, idx int) string {
	f := func(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }
	switch {
	case idx == 0:
		return "<" + f(edges[0])
	case idx == len(edges):
		return ">=" + f(edges[idx-1])
	}
	return f(edges[idx-1]) + "-" + f(edges[idx])
}

// keyOf is a row's value of a group key: as shown, and as placed.
func (q *qWorld) keyOf(dataset string, row map[string]any, k gKey) (shown, place any) {
	v, _ := q.value(dataset, row, k.col)
	if v == nil {
		return nil, nil
	}
	switch {
	case k.bucket != "":
		at := asTime(q.t, v).UTC()
		y, m, d := at.Date()
		switch k.bucket {
		case "day":
			at = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		case "week":
			at = time.Date(y, m, d-(int(at.Weekday())+6)%7, 0, 0, 0, 0, time.UTC)
		case "month":
			at = time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
		case "quarter":
			at = time.Date(y, time.Month((int(m)-1)/3*3+1), 1, 0, 0, 0, 0, time.UTC)
		default:
			q.t.Fatalf("the reference has no bucket %q", k.bucket)
		}
		s := at.Format(time.RFC3339)
		return s, s
	case k.bins != nil:
		idx := 0
		for _, e := range k.bins {
			if v.(float64) >= e {
				idx++
			}
		}
		return binLabel(k.bins, idx), float64(idx)
	}
	return v, v
}

// groups works a grouped query out from the export's rows: the groups
// of at least k respondents with their measures, in no order; how many
// groups were under k, which is told only when those groups hold at
// least k respondents between them and is 0 here when they do not; and
// how many respondents matched in all.
func (q *qWorld) groups(dataset string, where map[string]any, keys []gKey, ms []gMeasure, k int) (shown []*gGroup, leftOut, matched int) {
	q.t.Helper()
	byID := map[string]*gGroup{}
	var ids []string
	everyone := map[string]bool{}
	for _, row := range q.rows[dataset] {
		if where != nil && !q.matches(dataset, row, where) {
			continue
		}
		user := row["user_id"].(string)
		everyone[user] = true
		g := &gGroup{users: map[string]bool{}}
		var id strings.Builder
		for _, key := range keys {
			s, p := q.keyOf(dataset, row, key)
			g.shown, g.place = append(g.shown, s), append(g.place, p)
			fmt.Fprintf(&id, "%T:%v|", s, s)
		}
		if have, ok := byID[id.String()]; ok {
			g = have
		} else {
			byID[id.String()] = g
			ids = append(ids, id.String())
		}
		g.users[user] = true
		g.rows = append(g.rows, row)
	}
	total := 0
	inSmall := map[string]bool{}
	for _, id := range ids {
		if g := byID[id]; len(g.users) < k {
			leftOut++
			for user := range g.users {
				inSmall[user] = true
			}
		} else {
			shown = append(shown, g)
			total += len(g.users)
		}
	}
	if len(inSmall) < k {
		leftOut = 0
	}
	for _, g := range shown {
		g.vals = map[string]any{}
		for _, m := range ms {
			g.vals[m.as] = q.measure(dataset, g, m, k, total)
		}
	}
	return shown, leftOut, len(everyone)
}

func round6(x float64) float64 { return math.Round(x*1e6) / 1e6 }

// textOf is a value as a dist names it.
func textOf(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

// measure works one measure out for one group. total is the
// respondents of every group shown, added up.
func (q *qWorld) measure(dataset string, g *gGroup, m gMeasure, k, total int) any {
	q.t.Helper()
	switch {
	case m.fn == "count_respondents":
		return float64(len(g.users))
	case m.fn == "share":
		return round6(float64(len(g.users)) / float64(total))
	case m.fn == "count" && m.col == "":
		return float64(len(g.rows))
	}
	var (
		col   qCol
		vals  []any
		users []string
	)
	for _, row := range g.rows {
		v, c := q.value(dataset, row, m.col)
		col = c
		if v != nil {
			vals, users = append(vals, v), append(users, row["user_id"].(string))
		}
	}
	// Each value given, with its rows and the respondents who gave it.
	rows, people := map[string]float64{}, map[string]map[string]bool{}
	gave := map[string]bool{}
	for i, v := range vals {
		name := textOf(v)
		rows[name]++
		if people[name] == nil {
			people[name] = map[string]bool{}
		}
		people[name][users[i]] = true
		gave[users[i]] = true
	}
	// A dist and a mode are of the values at least k of the group's
	// respondents gave. One fewer gave is not named.
	if m.fn == "dist" {
		out := map[string]any{}
		for name, n := range rows {
			if len(people[name]) >= k {
				out[name] = n
			}
		}
		return out
	}
	if m.fn == "mode" {
		best, most := any(nil), 0.0
		for name, n := range rows {
			if len(people[name]) < k {
				continue
			}
			if b, _ := best.(string); best == nil || n > most || (n == most && name < b) {
				best, most = name, n
			}
		}
		return best
	}
	// Every other figure of a column is about the respondents who gave
	// the column a value: fewer than k of them, and it is not given,
	// the count of values included.
	if len(gave) < k {
		return nil
	}
	if m.fn == "count" {
		return float64(len(vals))
	}
	if col.typ == "time" {
		best := vals[0]
		for _, v := range vals[1:] {
			if c := asTime(q.t, v).Compare(asTime(q.t, best)); (m.fn == "min" && c < 0) || (m.fn == "max" && c > 0) {
				best = v
			}
		}
		return asTime(q.t, best).UTC().Format(time.RFC3339)
	}
	nums := make([]float64, len(vals))
	sum := 0.0
	for i, v := range vals {
		nums[i] = v.(float64)
		sum += nums[i]
	}
	slices.Sort(nums)
	n := float64(len(nums))
	at := func(p float64) float64 {
		pos := p * (n - 1)
		lo, hi := int(math.Floor(pos)), int(math.Ceil(pos))
		return round6(nums[lo] + (pos-float64(lo))*(nums[hi]-nums[lo]))
	}
	switch m.fn {
	case "sum":
		return round6(sum)
	case "mean":
		return round6(sum / n)
	case "min":
		return nums[0]
	case "max":
		return nums[len(nums)-1]
	case "median":
		return at(0.5)
	case "p25":
		return at(0.25)
	case "p75":
		return at(0.75)
	case "p90":
		return at(0.9)
	case "stddev":
		if len(nums) < 2 {
			return nil
		}
		ss := 0.0
		for _, x := range nums {
			ss += (x - sum/n) * (x - sum/n)
		}
		return round6(math.Sqrt(ss / (n - 1)))
	}
	q.t.Fatalf("the reference has no measure %q", m.fn)
	return nil
}

// alike is whether an answer's value is the reference's: numbers to
// the sixth decimal place, a dist value by value, the rest exactly.
func alike(got, want any) bool {
	switch w := want.(type) {
	case nil:
		return got == nil
	case float64:
		g, ok := got.(float64)
		// Within a millionth of the reference, and itself a figure of no
		// more than six decimal places, which is what the document says
		// every worked-out figure is.
		return ok && math.Abs(g-w) <= 2e-6 && math.Abs(g*1e6-math.Round(g*1e6)) < 1e-3
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok || len(g) != len(w) {
			return false
		}
		for name, v := range w {
			if !alike(g[name], v) {
				return false
			}
		}
		return true
	}
	return got == want
}

// groupOrder orders two groups by an order_by and then by every group
// key, as the reference document says a grouped answer is ordered.
func (q *qWorld) groupOrder(dataset string, keys []gKey, orderBy []map[string]any) func(a, b *gGroup) int {
	null := func(first bool, an, bn bool) (int, bool) {
		switch {
		case an && bn:
			return 0, true
		case an:
			return map[bool]int{true: -1, false: 1}[first], true
		case bn:
			return map[bool]int{true: 1, false: -1}[first], true
		}
		return 0, false
	}
	plain := func(a, b any) int {
		switch x := a.(type) {
		case string:
			return strings.Compare(x, b.(string))
		case float64:
			return cmpFloat(x, b.(float64))
		case bool:
			return btoi(x) - btoi(b.(bool))
		}
		return 0
	}
	return func(a, b *gGroup) int {
		for _, o := range orderBy {
			name, _ := o["col"].(string)
			desc, first := o["dir"] == "desc", o["nulls"] == "first"
			var va, vb any
			cmp := plain
			if i := slices.IndexFunc(keys, func(k gKey) bool { return k.col == name }); i >= 0 {
				va, vb = a.place[i], b.place[i]
				if k := keys[i]; k.bucket == "" && k.bins == nil {
					// A plain key sorts as its column does in a query of
					// rows: an ordered answer by place, text folded.
					_, col := q.value(dataset, a.rows[0], name)
					switch {
					case col.typ == "enum" && col.ordered:
						if _, ok := rankOf(col, va); !ok {
							va = nil
						}
						if _, ok := rankOf(col, vb); !ok {
							vb = nil
						}
						cmp = func(x, y any) int { return compareValues(q.t, col, x, y) }
					case col.typ == "string" || col.typ == "enum":
						va, vb = folded(va), folded(vb)
					}
				}
			} else {
				va, vb = a.vals[name], b.vals[name]
				if s, ok := va.(string); ok && !strings.HasSuffix(s, "Z") {
					va = folded(va) // a mode
				}
				if s, ok := vb.(string); ok && !strings.HasSuffix(s, "Z") {
					vb = folded(vb)
				}
			}
			c, done := null(first, va == nil, vb == nil)
			if !done {
				if c = cmp(va, vb); desc {
					c = -c
				}
			}
			if c != 0 {
				return c
			}
		}
		for i := range keys {
			c, done := null(false, a.place[i] == nil, b.place[i] == nil)
			if !done {
				c = plain(a.place[i], b.place[i])
			}
			if c != 0 {
				return c
			}
		}
		return 0
	}
}

// gQuery is a grouped query as a test asks it, with what the reference
// needs that the request cannot tell it: the having as a function.
type gQuery struct {
	dataset  string
	where    map[string]any
	keys     []gKey
	measures []gMeasure
	having   map[string]any
	keep     func(*gGroup) bool
	orderBy  []map[string]any
	perGroup int
	// scope is the scope asked for, usable when empty, and token the
	// token that asks, the one holding every scope when empty.
	scope, token string
}

func (g gQuery) body(form string, limit int) map[string]any {
	scope := g.scope
	if scope == "" {
		scope = "usable"
	}
	body := map[string]any{
		"dataset": g.dataset, "scope": scope, "formVersion": form, "limit": limit,
		"groupBy": keyBodies(g.keys), "measures": measureBodies(g.measures), "includeTotal": true,
	}
	if g.where != nil {
		body["where"] = g.where
	}
	if g.having != nil {
		body["having"] = g.having
	}
	if g.orderBy != nil {
		body["orderBy"] = g.orderBy
	}
	if g.perGroup > 0 {
		body["limitPerGroup"] = g.perGroup
	}
	return body
}

func (g gQuery) String() string {
	b, _ := json.Marshal(g.body("", 0))
	return string(b)
}

// expectGroups is the answer the reference gives a grouped query: the
// groups in order, how many were left out, how many respondents the
// question matched, and how many groups hold at least k before any
// having.
func (q *qWorld) expectGroups(g gQuery, k int) (want []*gGroup, leftOut, matched, ofEnough int) {
	q.t.Helper()
	shown, leftOut, matched := q.groups(g.dataset, g.where, g.keys, g.measures, k)
	ofEnough = len(shown)
	for _, grp := range shown {
		if g.keep == nil || g.keep(grp) {
			want = append(want, grp)
		}
	}
	before := q.groupOrder(g.dataset, g.keys, g.orderBy)
	sort.SliceStable(want, func(i, j int) bool { return before(want[i], want[j]) < 0 })
	if g.perGroup > 0 {
		// The first so many of each value of the first key, in order.
		seen := map[string]int{}
		kept := want[:0:0]
		for _, grp := range want {
			id := fmt.Sprintf("%T:%v", grp.shown[0], grp.shown[0])
			if seen[id]++; seen[id] <= g.perGroup {
				kept = append(kept, grp)
			}
		}
		want = kept
	}
	return want, leftOut, matched, ofEnough
}

// checkGroups asks a grouped query at a page size and holds every page
// of the answer to the reference: the same groups, in the same order,
// with the same figures, the same count of what was left out, and no
// group under k anywhere. A token that reads summaries only is held to
// being told no count of what was left out, whatever it was, and "too
// few" whenever no group holds k.
func (q *qWorld) checkGroups(what string, g gQuery, k, limit int) {
	q.t.Helper()
	want, leftOut, matched, ofEnough := q.expectGroups(g, k)
	token := g.token
	if token == "" {
		token = q.all
	}
	rows, pages := q.ask(token, g.body(q.form, limit))
	fail := func(format string, args ...any) {
		q.t.Helper()
		q.t.Errorf("%s, limit %d\n  %s\n  %s", what, limit, g, fmt.Sprintf(format, args...))
	}
	if len(rows) != len(want) {
		fail("got %d groups, want %d", len(rows), len(want))
		return
	}
	for i, row := range rows {
		if len(row) != len(g.keys)+len(g.measures) {
			fail("group %d has %d columns, want %d: %v", i, len(row), len(g.keys)+len(g.measures), row)
			return
		}
		for j, key := range g.keys {
			if !alike(row[key.col], want[i].shown[j]) {
				fail("group %d: key %s is %v, want %v", i, key.col, row[key.col], want[i].shown[j])
				return
			}
		}
		for _, m := range g.measures {
			if !alike(row[m.as], want[i].vals[m.as]) {
				fail("group %d %v: %s is %v, want %v", i, want[i].shown, m.as, row[m.as], want[i].vals[m.as])
				return
			}
		}
	}
	for i, page := range pages {
		sup, _ := page.json["suppression"].(map[string]any)
		if sup == nil || sup["k"] != float64(k) {
			fail("page %d says suppression %v, want k %d", i+1, page.json["suppression"], k)
			return
		}
		wantLeft, wantFew := float64(leftOut), matched < k || q.rowless[token] && ofEnough == 0
		if wantFew || q.rowless[token] {
			wantLeft = 0
		}
		gotLeft, _ := sup["suppressedGroups"].(float64)
		gotFew, _ := sup["tooFew"].(bool)
		if gotLeft != wantLeft || gotFew != wantFew {
			fail("page %d says %v left out, too few %v; want %v, %v", i+1, gotLeft, gotFew, wantLeft, wantFew)
			return
		}
		if total, _ := page.json["totalCount"].(float64); int(total) != len(want) {
			fail("page %d says totalCount %v, and the answer holds %d groups", i+1, page.json["totalCount"], len(want))
			return
		}
	}
}

// ---- the sweeps

// gMeasuresFor is every measure the codebook lists for a dataset's
// columns, each under a name of its own, with the two that read no
// column.
func (q *qWorld) gMeasuresFor(dataset string) [][]gMeasure {
	var all []gMeasure
	for _, name := range q.order[dataset] {
		col := q.cols[dataset][name]
		if col.freeText || strings.HasPrefix(name, "company_") {
			continue
		}
		for _, fn := range col.measures {
			all = append(all, gMeasure{fn: fn, col: name, as: fmt.Sprintf("m%d", len(all))})
		}
	}
	// Ten to a query, the most one takes, with the two about respondents
	// in every one.
	var out [][]gMeasure
	for len(all) > 0 {
		n := min(8, len(all))
		out = append(out, append([]gMeasure{{fn: "count_respondents", as: "n"}, {fn: "share", as: "portion"}}, all[:n]...))
		all = all[n:]
	}
	return out
}

// Every measure of every column, for groups made three ways: by a
// column of the dataset, by one of the respondent's, and by both.
func TestQueryPmWorksOutEveryMeasureOfEveryColumn(t *testing.T) {
	t.Parallel()
	const k = 3
	q := newGroupWorld(t, k)
	checked := 0
	for _, dataset := range qDatasets {
		keysets := [][]gKey{{{col: "role"}}, {{col: "firm_size"}, {col: "role"}}}
		if dataset != "respondents" {
			keysets = append(keysets, []gKey{{col: "respondent.years_pm"}}, []gKey{{col: "canonical_id"}})
		}
		for _, keys := range keysets {
			for _, ms := range q.gMeasuresFor(dataset) {
				q.checkGroups("measures", gQuery{dataset: dataset, keys: keys, measures: ms}, k, 500)
				checked++
			}
		}
	}
	if checked < 60 {
		t.Fatalf("only %d grouped queries were checked", checked)
	}
}

// Every column the codebook says can be grouped by, alone: a time by
// each bucket, a number as it stands and in bins.
func TestQueryPmGroupsByEveryColumnThatCanBeGroupedBy(t *testing.T) {
	t.Parallel()
	const k = 3
	q := newGroupWorld(t, k)
	ms := []gMeasure{{fn: "count", as: "rows"}, {fn: "count_respondents", as: "n"}, {fn: "share", as: "portion"}}
	checked := 0
	for _, dataset := range qDatasets {
		for _, name := range q.order[dataset] {
			col := q.cols[dataset][name]
			if !col.groupable {
				continue
			}
			var keysets [][]gKey
			switch col.typ {
			case "time":
				for _, b := range []string{"day", "week", "month", "quarter"} {
					keysets = append(keysets, []gKey{{col: name, bucket: b}})
				}
			case "int", "number":
				keysets = [][]gKey{{{col: name}}, {{col: name, bins: []float64{1, 2.5, 4, 30}}}, {{col: name, bins: []float64{0}}}}
			default:
				keysets = [][]gKey{{{col: name}}}
			}
			for _, keys := range keysets {
				q.checkGroups("group by", gQuery{dataset: dataset, keys: keys, measures: ms}, k, 500)
				q.checkGroups("group by, paged", gQuery{dataset: dataset, keys: keys, measures: ms}, k, 2)
				checked++
			}
		}
	}
	if checked < 100 {
		t.Fatalf("only %d group keys were checked", checked)
	}
}

// A grouped answer in every order it can be asked for: by each of its
// columns, up and down, with the groups that have no value last and
// first, and the same at every page size.
func TestQueryPmOrdersGroupsEveryWay(t *testing.T) {
	t.Parallel()
	const k = 3
	q := newGroupWorld(t, k)
	measures := []gMeasure{
		{fn: "mean", col: "pain", as: "mean_pain"}, {fn: "count_respondents", as: "n"},
		{fn: "mode", col: "task_group", as: "usual_group"}, {fn: "max", col: "submitted_at", as: "latest"},
		{fn: "stddev", col: "hours", as: "spread"},
	}
	// Two groupings, so that an ordered answer, plain text and a bin are
	// each a key of one with groups enough to be out of order.
	for _, keys := range [][]gKey{
		{{col: "respondent.years_pm"}, {col: "kcr"}},
		{{col: "hours", bins: []float64{1, 3, 5}}, {col: "task_id"}},
	} {
		g := gQuery{dataset: "tasks", keys: keys, measures: measures}
		if want, _, _, _ := q.expectGroups(g, k); len(want) < 12 {
			t.Fatalf("%v makes %d groups, too few to tell one order from another", keys, len(want))
		}
		names := []string{keys[0].col, keys[1].col, "mean_pain", "n", "usual_group", "latest", "spread"}
		for _, name := range names {
			for _, dir := range []string{"asc", "desc"} {
				for _, nulls := range []string{"last", "first"} {
					g.orderBy = []map[string]any{{"col": name, "dir": dir, "nulls": nulls}}
					q.checkGroups("order", g, k, 500)
				}
			}
			second := "n"
			if name == second {
				second = "mean_pain"
			}
			g.orderBy = []map[string]any{{"col": name, "dir": "desc"}, {"col": second}}
			for _, limit := range []int{1, 3} {
				q.checkGroups("order, paged", g, k, limit)
			}
		}
	}
}

// Conditions before the grouping and after it, and the first groups of
// each value of the first key.
func TestQueryPmFiltersGroupsBeforeAndAfter(t *testing.T) {
	t.Parallel()
	const k = 3
	q := newGroupWorld(t, k)
	roles := options(t, "role")
	num := func(g *gGroup, name string) (float64, bool) {
		f, ok := g.vals[name].(float64)
		return f, ok
	}
	base := gQuery{
		dataset: "tasks",
		keys:    []gKey{{col: "role"}, {col: "task_id"}},
		measures: []gMeasure{
			{fn: "mean", col: "pain", as: "mean_pain"}, {fn: "count_respondents", as: "n"},
			{fn: "dist", col: "kcr", as: "marks"}, {fn: "share", as: "portion"},
		},
		orderBy: []map[string]any{{"col": "role"}, {"col": "mean_pain", "dir": "desc"}},
	}
	cases := map[string]func(g *gQuery){
		"where on the dataset": func(g *gQuery) {
			g.where = map[string]any{"col": "pain", "op": "gte", "value": 2.0}
		},
		"where on the respondent": func(g *gQuery) {
			g.where = map[string]any{"and": []any{
				map[string]any{"col": "respondent.active_jobs", "op": "not_null"},
				map[string]any{"not": map[string]any{"col": "kcr", "op": "eq", "value": ""}},
			}}
		},
		"having on a measure": func(g *gQuery) {
			g.having = map[string]any{"col": "mean_pain", "op": "gt", "value": 3}
			g.keep = func(x *gGroup) bool { f, ok := num(x, "mean_pain"); return ok && f > 3 }
		},
		"having that a missing value answers": func(g *gQuery) {
			g.having = map[string]any{"not": map[string]any{"col": "mean_pain", "op": "lte", "value": 3}}
			g.keep = func(x *gGroup) bool { f, ok := num(x, "mean_pain"); return !ok || f > 3 }
		},
		"having on a key and a count": func(g *gQuery) {
			g.having = map[string]any{"and": []any{
				map[string]any{"col": "role", "op": "eq", "value": roles[0]},
				map[string]any{"col": "n", "op": "gte", "value": 5},
			}}
			g.keep = func(x *gGroup) bool { return x.shown[0] == roles[0] && len(x.users) >= 5 }
		},
		"having on a share": func(g *gQuery) {
			g.having = map[string]any{"col": "portion", "op": "between", "value": []any{0.03, 0.2}}
			g.keep = func(x *gGroup) bool { f, _ := num(x, "portion"); return f >= 0.03 && f <= 0.2 }
		},
		"the first two of each role": func(g *gQuery) { g.perGroup = 2 },
		"the first one of each role, of those a having keeps": func(g *gQuery) {
			g.perGroup = 1
			g.having = map[string]any{"col": "n", "op": "gte", "value": 4}
			g.keep = func(x *gGroup) bool { return len(x.users) >= 4 }
		},
	}
	for name, change := range cases {
		g := base
		change(&g)
		for _, limit := range []int{500, 2} {
			q.checkGroups(name, g, k, limit)
		}
	}
	// A having on a bin is by its label.
	bins := gQuery{
		dataset: "tasks", keys: []gKey{{col: "hours", bins: []float64{1, 3, 5}}},
		measures: []gMeasure{{fn: "count_respondents", as: "n"}},
		having:   map[string]any{"col": "hours", "op": "in", "value": []any{"1-3", ">=5"}},
		keep:     func(x *gGroup) bool { return x.shown[0] == "1-3" || x.shown[0] == ">=5" },
	}
	q.checkGroups("having on a bin", bins, k, 500)
	if want, _, _, _ := q.expectGroups(bins, k); len(want) != 2 {
		t.Fatalf("the having on a bin keeps %d groups, want 2", len(want))
	}
}

// ---- the rule

// smallGroups asks every grouping the sweep below asks, at a minimum
// group size, and returns how many groups in all were left out.
func gKeysets(q *qWorld, dataset string) [][]gKey {
	sets := [][]gKey{
		{{col: "role"}}, {{col: "firm_size"}}, {{col: "role"}, {col: "firm_size"}},
		{{col: "company_group"}}, {{col: "company_key"}}, {{col: "submitted_at", bucket: "month"}},
		{{col: "role"}, {col: "firm_size"}, {col: "review_status"}, {col: "submitted_at", bucket: "quarter"}},
	}
	if dataset != "respondents" {
		sets = append(sets,
			[]gKey{{col: "respondent.years_pm"}, {col: "respondent.job_size"}},
			[]gKey{{col: "respondent.active_jobs", bins: []float64{2, 5}}, {col: "role"}},
			[]gKey{{col: "canonical_id"}, {col: "role"}},
		)
	}
	if _, ok := q.cols[dataset]["kcr"]; ok {
		sets = append(sets, []gKey{{col: "role"}, {col: "firm_size"}, {col: "kcr"}}, []gKey{{col: "kcr"}, {col: "pain"}})
	}
	return sets
}

// The rule the whole of this is for: nothing in an answer is about
// fewer respondents than the minimum group size. Every grouping here is
// asked at the default minimum of five, where most of this world's
// groups are too small, and each answer is read three ways. The groups
// in it are the reference's, so none is small. Its raw bytes hold the
// keys of no group that was left out. And what it says was left out is
// what the reference counted.
func TestQueryPmNeverAnswersAboutASmallGroup(t *testing.T) {
	t.Parallel()
	const k = 5
	q := newGroupWorld(t, k)
	ms := []gMeasure{{fn: "count_respondents", as: "n"}, {fn: "count", as: "rows"}, {fn: "share", as: "portion"}}
	asked, hidden := 0, 0
	for _, dataset := range qDatasets {
		for _, keys := range gKeysets(q, dataset) {
			g := gQuery{dataset: dataset, keys: keys, measures: ms}
			q.checkGroups("small groups", g, k, 500)
			asked++

			// Every group the rows make, and which of them are small.
			all, _, _ := q.groups(dataset, nil, keys, nil, 1)
			rows, pages := q.ask(q.all, g.body(q.form, 500))
			for _, row := range rows {
				if n, _ := row["n"].(float64); n < k {
					t.Errorf("%s by %v: a group of %v respondents was answered about: %v", dataset, keys, n, row)
				}
			}
			for _, small := range all {
				if len(small.users) >= k {
					continue
				}
				hidden++
				for _, row := range rows {
					same := true
					for i, key := range keys {
						same = same && alike(row[key.col], small.shown[i])
					}
					if same {
						t.Errorf("%s by %v: the answer names a group of %d: %v", dataset, keys, len(small.users), row)
					}
				}
				// A one-respondent company's key is in no part of the
				// reply, not only in no row.
				for i, key := range keys {
					if s, ok := small.shown[i].(string); ok && strings.HasPrefix(key.col, "company_") && len(small.users) == 1 {
						for _, page := range pages {
							if strings.Contains(string(page.body), s) {
								t.Errorf("%s by %v: the reply carries %q, the %s of a single respondent", dataset, keys, s, key.col)
							}
						}
					}
				}
			}
		}
	}
	if asked < 40 || hidden < 200 {
		t.Fatalf("%d groupings asked and %d small groups among them: too few to mean anything", asked, hidden)
	}
}

// A question that fewer respondents match than the minimum says one
// thing whoever they are and however many: nothing. One respondent
// matching, four matching and none matching are told the same, so the
// answer cannot be used to find out whether somebody answered a
// particular way.
func TestQueryPmSaysTheSameOfAFewAsOfNone(t *testing.T) {
	t.Parallel()
	const k = 5
	q := newGroupWorld(t, k)
	ms := []gMeasure{{fn: "count_respondents", as: "n"}, {fn: "mean", col: "pain", as: "mean_pain"}, {fn: "dist", col: "kcr", as: "marks"}}
	keys := []gKey{{col: "task_id"}, {col: "kcr"}}
	one := map[string]any{"col": "user_id", "op": "eq", "value": q.ids["0"]}
	four := map[string]any{"col": "user_id", "op": "in", "value": []any{q.ids["0"], q.ids["1"], q.ids["2"], q.ids["3"]}}
	none := map[string]any{"col": "user_id", "op": "eq", "value": "pmw_nobodyatall0"}
	five := map[string]any{"col": "user_id", "op": "in", "value": []any{q.ids["0"], q.ids["1"], q.ids["2"], q.ids["3"], q.ids["5"]}}

	said := func(where map[string]any) string {
		g := gQuery{dataset: "tasks", where: where, keys: keys, measures: ms}
		_, pages := q.ask(q.all, g.body(q.form, 500))
		body := map[string]any{}
		for name, v := range pages[0].json {
			// The moment and what names it differ from call to call.
			if name != "asOf" && name != "snapshotHash" {
				body[name] = v
			}
		}
		b, _ := json.Marshal(body)
		return string(b)
	}
	nothing := said(none)
	for name, where := range map[string]map[string]any{"one respondent": one, "four respondents": four} {
		if got := said(where); got != nothing {
			t.Errorf("%s matching is told apart from none matching:\n  %s\n  %s", name, got, nothing)
		}
	}
	// No rows, and so no row count: a zero is left out of the JSON.
	for _, want := range []string{`"tooFew":true`, `"k":5`, `"totalCount":0`} {
		if !strings.Contains(nothing, want) {
			t.Errorf("an answer about too few says %s, without %s", nothing, want)
		}
	}
	if strings.Contains(nothing, "suppressedGroups") || strings.Contains(nothing, `"rows"`) || strings.Contains(nothing, "rowCount") {
		t.Errorf("an answer about too few says how much it left out: %s", nothing)
	}
	// Five is enough to be answered about, and says so.
	if got := said(five); strings.Contains(got, "tooFew") || !strings.Contains(got, "suppressedGroups") {
		t.Errorf("five respondents matching, the minimum: %s", got)
	}
	// And the same question of the same five, as rows, is still rows.
	q.checkGroups("five matching", gQuery{dataset: "tasks", where: five, keys: []gKey{{col: "is_synthetic"}}, measures: ms}, k, 500)
}

// What a group's figures are made of never includes a group that was
// left out, and a dist never names a value too few of the group's
// respondents gave: a share is of the groups shown, and a value a few
// gave is in no dist, by name or by count.
func TestQueryPmKeepsSmallGroupsOutOfSharesAndDists(t *testing.T) {
	t.Parallel()
	const k = 5
	q := newGroupWorld(t, k)
	g := gQuery{
		dataset: "respondents", keys: []gKey{{col: "role"}},
		measures: []gMeasure{{fn: "count_respondents", as: "n"}, {fn: "share", as: "portion"}, {fn: "dist", col: "job_size", as: "sizes"}, {fn: "dist", col: "review_status", as: "judged"},
			{fn: "mode", col: "years_pm", as: "usual_years"}},
	}
	q.checkGroups("shares and dists", g, k, 500)
	rows, pages := q.ask(q.all, g.body(q.form, 500))
	every, _, _ := q.groups(g.dataset, nil, g.keys, g.measures, 1)
	if len(every) <= len(rows) || len(rows) < 2 {
		t.Fatalf("%d roles shown of %d: the world no longer has a small role", len(rows), len(every))
	}
	// What each role's dists would hold if a value one respondent gave
	// were named: the answer must hold fewer.
	named := map[any]map[string]int{}
	for _, grp := range every {
		named[grp.shown[0]] = map[string]int{}
		for _, name := range []string{"sizes", "judged"} {
			named[grp.shown[0]][name] = len(grp.vals[name].(map[string]any))
		}
	}
	sum, shown, hid, noMode := 0.0, 0.0, 0, 0
	for _, row := range rows {
		part, _ := row["portion"].(float64)
		n, _ := row["n"].(float64)
		sum, shown = sum+part, shown+n
		for _, name := range []string{"sizes", "judged"} {
			dist := row[name].(map[string]any)
			for value, count := range dist {
				// A count of rows, and on this dataset a row is a
				// respondent.
				if c, ok := count.(float64); !ok || c < k {
					t.Errorf("role %v: %s says %v of %q, which is not a count of at least the minimum", row["role"], name, count, value)
				}
			}
			hid += named[row["role"]][name] - len(dist)
		}
		if row["usual_years"] == nil {
			noMode++
		}
	}
	if math.Abs(sum-1) > 1e-5 {
		t.Errorf("the shares of the roles shown add up to %v, want 1: a role left out is in the total", sum)
	}
	if shown >= gUsable {
		t.Errorf("the roles shown hold %v respondents of %d: nothing was left out", shown, gUsable)
	}
	if hid == 0 {
		t.Error("no dist left a value out: the world no longer has a value few of a role gave")
	}
	if noMode == 0 {
		t.Error("every role has a usual answer: the world no longer has a role no value of which enough gave")
	}
	// The marker an earlier build put where a small count was, which
	// said that somebody gave the value.
	for _, page := range pages {
		if bytes.Contains(page.body, []byte("<k")) {
			t.Errorf("an answer marks where a value was left out: %s", page.body)
		}
	}
}

// A figure worked out from a column is about the respondents who gave
// the column a value. A group can be large and they can be few: twenty
// marked a task and one said how long it takes. The mean of that
// group's hours is then one person's answer, so it is not given, and
// nor is anything else worked out from the column, down to the count
// of values, which would say "one".
func TestQueryPmGivesNoFigureFromAColumnFewRespondentsGave(t *testing.T) {
	t.Parallel()
	const k = 5
	q := newGroupWorld(t, k)
	type m = map[string]any
	// Every row with no hours, and the rows of a few respondents that
	// have them: in each group the hours are those few's.
	for name, few := range map[string][]any{
		"one":  {q.ids["0"]},
		"four": {q.ids["0"], q.ids["1"], q.ids["2"], q.ids["3"]},
		"none": {"pmw_nobodyatall0"},
	} {
		where := m{"or": []any{m{"col": "hours", "op": "is_null"}, m{"col": "user_id", "op": "in", "value": few}}}
		g := gQuery{dataset: "tasks", where: where, keys: []gKey{{col: "is_added"}}}
		for _, fn := range []string{"count", "sum", "mean", "min", "max", "median", "p25", "p75", "p90", "stddev"} {
			g.measures = append(g.measures, gMeasure{fn: fn, col: "hours", as: "h_" + fn})
		}
		q.checkGroups(name+" gave the column a value", g, k, 500)
		rows, _ := q.ask(q.all, g.body(q.form, 500))
		if len(rows) == 0 {
			t.Fatalf("%s: no group is shown, so nothing was tested", name)
		}
		for _, row := range rows {
			for _, x := range g.measures {
				if row[x.as] != nil {
					t.Errorf("%s gave hours, and the answer says their %s is %v", name, x.fn, row[x.as])
				}
			}
		}
		// The same groups say everything else about themselves.
		g.measures = []gMeasure{{fn: "count_respondents", as: "n"}, {fn: "count", as: "rows"}, {fn: "mean", col: "pain", as: "mean_pain"}, {fn: "count", col: "pain", as: "pains"}}
		q.checkGroups(name+" gave the column a value, the group's other figures", g, k, 500)
		rows, _ = q.ask(q.all, g.body(q.form, 500))
		for _, row := range rows {
			if n, _ := row["n"].(float64); n < 2*k || row["mean_pain"] == nil || row["pains"] == nil {
				t.Errorf("%s: a group of %v is given mean pain %v from %v values", name, row["n"], row["mean_pain"], row["pains"])
			}
		}
	}
	// Five gave it, the minimum: the figures are theirs and are given.
	five := []any{q.ids["0"], q.ids["1"], q.ids["2"], q.ids["3"], q.ids["5"]}
	g := gQuery{dataset: "tasks", where: m{"or": []any{m{"col": "hours", "op": "is_null"}, m{"col": "user_id", "op": "in", "value": five}}},
		keys: []gKey{{col: "is_synthetic"}}, measures: []gMeasure{{fn: "count", col: "hours", as: "given"}, {fn: "mean", col: "hours", as: "mean_hours"}}}
	q.checkGroups("five gave the column a value", g, k, 500)
	rows, _ := q.ask(q.all, g.body(q.form, 500))
	if len(rows) != 1 || rows[0]["given"] == nil || rows[0]["mean_hours"] == nil {
		t.Errorf("five respondents gave hours and the answer is %v", rows)
	}
}

// How many groups were left out is a figure about the respondents in
// them, and is held to the rule every other figure is. A question
// written to match one person beside a group large enough to show is
// answered the same whether that person is there or not: by the count
// of groups left out as by everything else.
func TestQueryPmSaysNothingOfAFewBesideAGroupThatShows(t *testing.T) {
	t.Parallel()
	const k = 5
	q := newGroupWorld(t, k)
	type m = map[string]any
	// A task enough respondents marked, and another one of them marked.
	byTask := map[string]map[string]bool{}
	for _, row := range q.rows["tasks"] {
		id := row["task_id"].(string)
		if byTask[id] == nil {
			byTask[id] = map[string]bool{}
		}
		byTask[id][row["user_id"].(string)] = true
	}
	var anchor, other, who string
	for id, users := range byTask {
		if len(users) >= 2*k && (anchor == "" || id < anchor) {
			anchor = id
		}
	}
	for id, users := range byTask {
		if id == anchor {
			continue
		}
		for user := range users {
			if other == "" || id+user < other+who {
				other, who = id, user
			}
		}
	}
	if anchor == "" || other == "" {
		t.Fatal("the world no longer has a task enough marked and another")
	}
	ms := []gMeasure{{fn: "count_respondents", as: "n"}, {fn: "count", as: "rows"}, {fn: "share", as: "portion"},
		{fn: "mean", col: "hours", as: "mean_hours"}, {fn: "count", col: "pain", as: "pains"}, {fn: "dist", col: "kcr", as: "marks"}, {fn: "mode", col: "kcr", as: "usual"}}
	said := func(what string, where m, keys []gKey) string {
		t.Helper()
		g := gQuery{dataset: "tasks", where: where, keys: keys, measures: ms}
		q.checkGroups(what, g, k, 500)
		_, pages := q.ask(q.all, g.body(q.form, 500))
		body := m{}
		for name, v := range pages[0].json {
			if name != "asOf" && name != "snapshotHash" {
				body[name] = v
			}
		}
		b, _ := json.Marshal(body)
		return string(b)
	}
	beside := func(target m) m {
		return m{"or": []any{m{"col": "task_id", "op": "eq", "value": anchor}, m{"and": []any{m{"col": "task_id", "op": "eq", "value": other}, target}}}}
	}
	keys := []gKey{{col: "task_id"}}
	nobody := said("nobody beside a group", beside(m{"col": "user_id", "op": "eq", "value": "pmw_nobodyatall0"}), keys)
	if !strings.Contains(nobody, strconv.Quote(anchor)) || strings.Contains(nobody, "tooFew") || strings.Contains(nobody, "suppressedGroups") {
		t.Fatalf("the group that shows, alone: %s", nobody)
	}
	few := []any{who}
	for _, row := range q.rows["tasks"] {
		if user := row["user_id"].(string); row["task_id"] == other && len(few) < k-1 && !slices.Contains(few, any(user)) {
			few = append(few, user)
		}
	}
	if len(few) != k-1 {
		t.Fatalf("%d respondents marked %s, want at least %d", len(few), other, k-1)
	}
	for name, target := range map[string]m{
		"one respondent":  {"col": "user_id", "op": "eq", "value": who},
		"four of them":    {"col": "user_id", "op": "in", "value": few},
		"one, by a guess": {"and": []any{m{"col": "user_id", "op": "eq", "value": who}, m{"col": "position", "op": "gte", "value": 0.0}}},
	} {
		if got := said(name+" beside a group", beside(target), keys); got != nobody {
			t.Errorf("%s beside a group that shows is told apart from nobody:\n  %s\n  %s", name, got, nobody)
		}
	}
	// Enough of them beside it, and they are a group of their own.
	enough := slices.Clone(few)
	for _, row := range q.rows["tasks"] {
		if user := row["user_id"].(string); row["task_id"] == other && len(enough) < k && !slices.Contains(enough, any(user)) {
			enough = append(enough, user)
		}
	}
	if got := said("five beside a group", beside(m{"col": "user_id", "op": "in", "value": enough}), keys); got == nobody || !strings.Contains(got, strconv.Quote(other)) {
		t.Errorf("five respondents beside a group that shows are not a group: %s", got)
	}

	// Bins cut to put one respondent's answer in a bin of its own say
	// nothing of it either: the bin is left out and not counted.
	jobs := map[float64]map[string]bool{}
	for _, row := range q.rows["respondents"] {
		if n, ok := row["active_jobs"].(float64); ok {
			if jobs[n] == nil {
				jobs[n] = map[string]bool{}
			}
			jobs[n][row["user_id"].(string)] = true
		}
	}
	top := -1.0
	for n := range jobs {
		top = max(top, n)
	}
	if len(jobs[top]) >= k {
		t.Fatalf("%d respondents have %v active jobs, the most: want fewer than the minimum", len(jobs[top]), top)
	}
	ask := func(edges []float64) (m, []map[string]any) {
		g := gQuery{dataset: "respondents", where: m{"col": "active_jobs", "op": "not_null"}, keys: []gKey{{col: "active_jobs", bins: edges}},
			measures: []gMeasure{{fn: "count_respondents", as: "n"}}}
		q.checkGroups("a bin of a few", g, k, 500)
		rows, pages := q.ask(q.all, g.body(q.form, 500))
		sup, _ := pages[0].json["suppression"].(m)
		return sup, rows
	}
	sup, rows := ask([]float64{top})
	if len(rows) != 1 || sup["suppressedGroups"] != nil || sup["tooFew"] != nil {
		t.Errorf("a bin holding %d respondents beside one that shows: %v, suppression %v; want the one bin and no word of the other", len(jobs[top]), rows, sup)
	}
	// And a bin nobody is in reads the same.
	supNone, rowsNone := ask([]float64{top + 100})
	if len(rowsNone) != 1 || fmt.Sprint(supNone) != fmt.Sprint(sup) {
		t.Errorf("an empty bin beside one that shows: %v, suppression %v; a bin of a few said %v", rowsNone, supNone, sup)
	}
}

// A having cannot ask after a group of fewer than the minimum, even to
// be told there is none.
func TestQueryPmRefusesAHavingThatAsksAfterSmallGroups(t *testing.T) {
	t.Parallel()
	q := newGroupWorld(t, 5)
	body := func(having map[string]any) map[string]any {
		return map[string]any{
			"dataset": "tasks", "scope": "usable", "formVersion": q.form, "groupBy": []any{"role"},
			"measures": []any{map[string]any{"fn": "count_respondents", "as": "n"}, map[string]any{"fn": "count", "as": "rows"}},
			"having":   having,
		}
	}
	for name, having := range map[string]map[string]any{
		"lt":      {"col": "n", "op": "lt", "value": 4},
		"eq":      {"col": "n", "op": "eq", "value": 1},
		"in":      {"col": "n", "op": "in", "value": []any{7, 2}},
		"between": {"col": "n", "op": "between", "value": []any{0, 9}},
		"nested":  {"not": map[string]any{"or": []any{map[string]any{"col": "n", "op": "gte", "value": 3}}}},
	} {
		r := q.call(pmdQuery, body(having), bearer(q.all)...)
		if r.status != http.StatusBadRequest || !strings.Contains(r.message, "no group of fewer than 5") {
			t.Errorf("having %s: %d %s, want 400 naming the minimum", name, r.status, r.body)
		}
	}
	// The minimum itself, and a count of rows, are fair questions.
	for name, having := range map[string]map[string]any{
		"at the minimum": {"col": "n", "op": "gte", "value": 5},
		"rows":           {"col": "rows", "op": "lt", "value": 2},
	} {
		if r := q.call(pmdQuery, body(having), bearer(q.all)...); r.status != http.StatusOK {
			t.Errorf("having %s: %d %s, want 200", name, r.status, r.body)
		}
	}
}

// What a grouped query is refused for, each in words that say what to
// change.
func TestQueryPmRefusesAGroupedQueryItCannotAnswer(t *testing.T) {
	t.Parallel()
	q := newGroupWorld(t, 5)
	n := map[string]any{"fn": "count_respondents", "as": "n"}
	type m = map[string]any
	cases := map[string]struct {
		change m
		want   string
	}{
		"no measures":                {m{"measures": nil}, "needs measures"},
		"select with group_by":       {m{"select": []any{"role"}}, "select is for a query of rows"},
		"partition_by with group_by": {m{"partitionBy": []any{"role"}, "limitPerGroup": 2, "orderBy": []any{m{"col": "n"}}}, "partition_by is for a query of rows"},
		"five keys":                  {m{"groupBy": []any{"role", "firm_size", "kcr", "pain", "task_id"}}, "at most 4"},
		"eleven measures": {m{"measures": []any{n, m{"fn": "count", "as": "a"}, m{"fn": "count", "as": "b"}, m{"fn": "count", "as": "c"}, m{"fn": "count", "as": "d"}, m{"fn": "count", "as": "e"},
			m{"fn": "count", "as": "f"}, m{"fn": "count", "as": "g"}, m{"fn": "count", "as": "h"}, m{"fn": "count", "as": "i"}, m{"fn": "count", "as": "j"}}}, "at most 10"},
		"by the respondent":              {m{"groupBy": []any{"user_id"}}, "user_id cannot be grouped by"},
		"by free text":                   {m{"groupBy": []any{"note"}}, "note is free text"},
		"by the respondent's free text":  {m{"groupBy": []any{"respondent.notes"}}, "respondent.notes is free text"},
		"by an unknown column":           {m{"groupBy": []any{"nothing_here"}}, `unknown column "nothing_here"`},
		"a key twice":                    {m{"groupBy": []any{"role", "role"}}, "group_by names role twice"},
		"a time without a bucket":        {m{"groupBy": []any{"submitted_at"}}, "submitted_at is a time, and is grouped by a bucket"},
		"a time by an unknown bucket":    {m{"groupBy": []any{m{"col": "submitted_at", "bucket": "year"}}}, "day, week, month, quarter"},
		"a bucket on a number":           {m{"groupBy": []any{m{"col": "pain", "bucket": "week"}}}, "bucket is for a time"},
		"bins on text":                   {m{"groupBy": []any{m{"col": "role", "bins": []any{1, 2}}}}, "bins are for a number"},
		"bins that do not rise":          {m{"groupBy": []any{m{"col": "pain", "bins": []any{1, 3, 3}}}}, "each larger than the one before"},
		"bins that are not numbers":      {m{"groupBy": []any{m{"col": "pain", "bins": []any{1, "2"}}}}, "bins is a list of 1 to 20 numbers"},
		"twenty-one bins":                {m{"groupBy": []any{m{"col": "pain", "bins": []any{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21}}}}, "bins is a list of 1 to 20 numbers"},
		"a bucket and bins":              {m{"groupBy": []any{m{"col": "pain", "bucket": "week", "bins": []any{1}}}}, "never both"},
		"a misspelt field of a key":      {m{"groupBy": []any{m{"col": "pain", "bin": []any{1}}}}, `unknown field "bin" in a group key`},
		"a key that is a number":         {m{"groupBy": []any{7}}, "a group key is a column's name"},
		"an unknown measure":             {m{"measures": []any{m{"fn": "variance", "col": "pain", "as": "v"}}}, `unknown measure "variance"`},
		"a measure the column lacks":     {m{"measures": []any{m{"fn": "mean", "col": "kcr", "as": "v"}}}, "kcr does not take mean"},
		"a measure of free text":         {m{"measures": []any{m{"fn": "mode", "col": "note", "as": "v"}}}, "note does not take mode"},
		"a measure without a column":     {m{"measures": []any{m{"fn": "mean", "as": "v"}}}, "mean needs a col"},
		"a column for count_respondents": {m{"measures": []any{m{"fn": "count_respondents", "col": "pain", "as": "v"}}}, "takes no col"},
		"a column for share":             {m{"measures": []any{m{"fn": "share", "col": "pain", "as": "v"}}}, "takes no col"},
		"a measure with no name":         {m{"measures": []any{m{"fn": "count"}}}, "a measure's name (as)"},
		"a measure named in capitals":    {m{"measures": []any{m{"fn": "count", "as": "Rows"}}}, "a measure's name (as)"},
		"a measure named as a column":    {m{"measures": []any{m{"fn": "count", "as": "pain"}}}, "pain is a column of tasks"},
		"two measures of one name":       {m{"measures": []any{n, m{"fn": "count", "as": "n"}}}, "named n"},
		"having without group_by":        {m{"groupBy": nil, "measures": nil, "having": m{"col": "n", "op": "gte", "value": 5}}, "belong to a grouped query"},
		"measures without group_by":      {m{"groupBy": nil}, "belong to a grouped query"},
		"having on a column":             {m{"having": m{"col": "pain", "op": "gte", "value": 2}}, "neither a group key nor a measure"},
		"order by a column":              {m{"orderBy": []any{m{"col": "pain"}}}, "neither a group key nor a measure"},
		"order by a dist":                {m{"measures": []any{n, m{"fn": "dist", "col": "kcr", "as": "marks"}}, "orderBy": []any{m{"col": "marks"}}}, "marks is a dist"},
		"having on a dist":               {m{"measures": []any{n, m{"fn": "dist", "col": "kcr", "as": "marks"}}, "having": m{"col": "marks", "op": "not_null"}}, "marks cannot be used in a condition"},
		"having with text for a number":  {m{"having": m{"col": "n", "op": "gte", "value": "five"}}, "a whole number"},
		"limit_per_group without order":  {m{"limitPerGroup": 2}, "needs an order_by"},
		"limit_per_group of 101":         {m{"limitPerGroup": 101, "orderBy": []any{m{"col": "n"}}}, "limit_per_group is 1 to 100"},
		"limit_per_group on rows":        {m{"groupBy": nil, "measures": nil, "limitPerGroup": 2, "orderBy": []any{m{"col": "pain"}}}, "name the partition's columns in partition_by"},
		"partition_by without a limit":   {m{"groupBy": nil, "measures": nil, "partitionBy": []any{"role"}, "orderBy": []any{m{"col": "pain"}}}, "limit_per_group is 1 to 100, and partition_by needs it"},
		"partition_by without an order":  {m{"groupBy": nil, "measures": nil, "partitionBy": []any{"role"}, "limitPerGroup": 2}, "needs an order_by"},
		"partition_by free text":         {m{"groupBy": nil, "measures": nil, "partitionBy": []any{"note"}, "limitPerGroup": 2, "orderBy": []any{m{"col": "pain"}}}, "note is free text"},
		"partition_by five columns":      {m{"groupBy": nil, "measures": nil, "partitionBy": []any{"role", "firm_size", "kcr", "pain", "task_id"}, "limitPerGroup": 2, "orderBy": []any{m{"col": "pain"}}}, "at most 4"},
		"partition_by a column twice":    {m{"groupBy": nil, "measures": nil, "partitionBy": []any{"role", "role"}, "limitPerGroup": 2, "orderBy": []any{m{"col": "pain"}}}, "partition_by names role twice"},
	}
	for name, c := range cases {
		body := m{"dataset": "tasks", "scope": "usable", "formVersion": q.form, "groupBy": []any{"role"}, "measures": []any{n}}
		for field, v := range c.change {
			if v == nil {
				delete(body, field)
			} else {
				body[field] = v
			}
		}
		r := q.call(pmdQuery, body, bearer(q.all)...)
		if r.status != http.StatusBadRequest || r.code != "invalid_argument" || !strings.Contains(r.message, c.want) {
			t.Errorf("%s: %d %s %q, want 400 invalid_argument holding %q", name, r.status, r.code, r.message, c.want)
		}
	}
	// A company's name needs its scope as a group key as it does anywhere.
	r := q.call(pmdQuery, m{"dataset": "tasks", "scope": "usable", "formVersion": q.form, "groupBy": []any{"company_key"}, "measures": []any{n}}, bearer(q.plain)...)
	if r.status != http.StatusForbidden || !strings.Contains(r.message, "column company_key needs pmw.read.company") {
		t.Errorf("grouping by company_key without its scope: %d %s", r.status, r.body)
	}
}
