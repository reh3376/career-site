package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/reh3376/career-site/services/api/internal/handlers"
	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
	"github.com/reh3376/career-site/services/api/internal/servicetoken"
)

// What holds a grouped query to its rules (FR-PMD-19 to FR-PMD-21, ADR
// 0037): who may ask one, what a token that reads summaries only is
// refused, what the audit row keeps, and how its pages are read.

// at is the world as another scope holds it: the same seeded
// respondents, with the reference rows read at that scope.
func (q *qWorld) at(scope string) *qWorld {
	q.t.Helper()
	c := *q
	c.rows, c.parents = map[string][]map[string]any{}, map[string]map[string]any{}
	for _, name := range qDatasets {
		c.rows[name] = q.reference(name, scope)
	}
	for _, row := range c.rows["respondents"] {
		c.parents[row["user_id"].(string)] = row
	}
	return &c
}

// The summaries scope on its own: a token that can be handed to
// something that should see figures and never a response. It asks
// grouped questions of the curated scope and is answered as any token
// is; every other way to read is closed to it.
func TestATokenThatReadsSummariesOnlyReadsNoRow(t *testing.T) {
	t.Parallel()
	const k = 5
	q := newGroupWorld(t, k)
	id, only := q.token(servicetoken.ScopeAggregate)
	cur := q.at("curated")
	if n := len(cur.rows["respondents"]); n < 2*k {
		t.Fatalf("the curated scope holds %d respondents, too few to group", n)
	}
	type m = map[string]any
	n := m{"fn": "count_respondents", "as": "n"}
	var said [][]byte

	// What it may call, and what each tells it.
	man := q.call(pmdManifest, m{}, bearer(only)...)
	said = append(said, man.body)
	if man.status != http.StatusOK || man.json["summariesOnly"] != true {
		t.Fatalf("the manifest: %d %s", man.status, man.body)
	}
	tok, _ := man.json["token"].(m)
	if got := fmt.Sprint(tok["scopes"]); got != "[pmw.read.aggregate]" {
		t.Errorf("the manifest says the token holds %s", got)
	}
	for _, c := range anyList(man.json["counts"]) {
		if c.(m)["scope"] != "curated" {
			t.Errorf("the manifest counts a scope the token does not read: %v", c)
		}
	}
	for _, d := range anyList(man.json["datasets"]) {
		for _, col := range anyList(d.(m)["columns"]) {
			if name := col.(string); name == "user_id" || strings.HasPrefix(name, "company_") || name == "notes" || name == "note" || name == "answer" {
				t.Errorf("the manifest lists %s.%s to a token that may not name it", d.(m)["name"], name)
			}
		}
	}
	book := q.call(pmdCodebook, m{}, bearer(only)...)
	said = append(said, book.body)
	if book.status != http.StatusOK {
		t.Fatalf("the codebook: %d %s", book.status, book.body)
	}

	// A grouped question, answered as the reference answers it at the
	// curated scope: every measure of a column it may read.
	for _, ms := range cur.gMeasuresFor("tasks") {
		ms = slices.DeleteFunc(ms, func(x gMeasure) bool { return x.col == "user_id" })
		g := gQuery{dataset: "tasks", keys: []gKey{{col: "role"}, {col: "kcr"}}, measures: ms, scope: "curated", token: only}
		cur.checkGroups("a summaries-only token", g, k, 500)
		cur.checkGroups("a summaries-only token, paged", g, k, 2)
	}
	whole := gQuery{
		dataset: "tasks", scope: "curated", token: only,
		where: m{"col": "pain", "op": "gte", "value": 2.0},
		keys:  []gKey{{col: "submitted_at", bucket: "quarter"}, {col: "hours", bins: []float64{2, 4}}, {col: "respondent.is_synthetic"}},
		measures: []gMeasure{{fn: "count_respondents", as: "n"}, {fn: "share", as: "portion"}, {fn: "mean", col: "pain", as: "mean_pain"},
			{fn: "dist", col: "kcr", as: "marks"}, {fn: "mode", col: "role", as: "usual_role"}},
		having:  m{"col": "n", "op": "gte", "value": 5},
		keep:    func(x *gGroup) bool { return len(x.users) >= 5 },
		orderBy: []map[string]any{{"col": "mean_pain", "dir": "desc"}},
	}
	cur.checkGroups("a summaries-only token, every part of a query", whole, k, 500)
	rows, pages := q.ask(only, whole.body(q.form, 500))
	for _, p := range pages {
		said = append(said, p.body)
	}
	if len(rows) == 0 {
		t.Fatal("the query every part of which is used returns no groups")
	}

	base := func(change m) m {
		b := m{"dataset": "tasks", "formVersion": q.form, "groupBy": []any{"role"}, "measures": []any{n}}
		for name, v := range change {
			if v == nil {
				delete(b, name)
			} else {
				b[name] = v
			}
		}
		return b
	}
	// Every way to read rows, and every column that is read as rows
	// only, in every part of a query that can name a column.
	const rowsOnly = "is read as rows only, and this token reads summaries only"
	refusals := map[string]struct {
		body m
		says string
	}{
		"rows":                    {base(m{"groupBy": nil, "measures": nil}), "this token reads summaries only"},
		"rows, selected":          {base(m{"groupBy": nil, "measures": nil, "select": []any{"pain"}}), "this token reads summaries only"},
		"rows, the first of each": {base(m{"groupBy": nil, "measures": nil, "partitionBy": []any{"role"}, "limitPerGroup": 1, "orderBy": []any{m{"col": "pain"}}}), "this token reads summaries only"},
		"measures and no keys":    {base(m{"groupBy": nil}), "this token reads summaries only"},
		"the usable scope":        {base(m{"scope": "usable"}), "this token does not hold the scope pmw.read.usable"},
		"the test scope":          {base(m{"scope": "test"}), "this token does not hold the scope pmw.read.test"},
	}
	for _, col := range []string{"user_id", "respondent.user_id", "note", "respondent.notes", "respondent.support", "company_group", "respondent.company_group", "company_key", "company_name"} {
		says := "column " + col + " " + rowsOnly
		refusals[col+" in a where"] = struct {
			body m
			says string
		}{base(m{"where": m{"col": col, "op": "not_null"}}), says}
		refusals[col+" under a not"] = struct {
			body m
			says string
		}{base(m{"where": m{"or": []any{m{"col": "pain", "op": "eq", "value": 1}, m{"not": m{"col": col, "op": "eq", "value": "x"}}}}}), says}
		refusals[col+" as a key"] = struct {
			body m
			says string
		}{base(m{"groupBy": []any{"role", col}}), says}
		refusals[col+" in a measure"] = struct {
			body m
			says string
		}{base(m{"measures": []any{n, m{"fn": "count", "col": col, "as": "c"}}}), says}
	}
	for name, c := range refusals {
		r := q.call(pmdQuery, c.body, bearer(only)...)
		said = append(said, r.body)
		if r.status != http.StatusForbidden || r.code != "permission_denied" || !strings.Contains(r.message, c.says) {
			t.Errorf("%s: %d %s %q, want 403 saying %q", name, r.status, r.code, r.message, c.says)
		}
	}
	if r := q.call(pmdCodebook, m{"scope": "usable"}, bearer(only)...); r.status != http.StatusForbidden {
		t.Errorf("the codebook at the usable scope: %d %s", r.status, r.body)
	}

	// Every other procedure of the API, with a request each would
	// answer for a token that reads rows.
	someone := cur.rows["respondents"][0]["user_id"].(string)
	closed := map[string]m{
		pmdList:       {"scope": "curated"},
		pmdGet:        {"respondentId": someone},
		pmdExport:     {"dataset": "respondents", "scope": "curated", "format": "json"},
		pmdInstrument: {"formVersion": q.form},
		pmdRemovals:   {},
	}
	for proc, body := range closed {
		if ok := q.call(proc, body, bearer(q.all)...); ok.status != http.StatusOK {
			t.Fatalf("%s refuses a token that reads rows, so its refusal below means nothing: %d %s", proc, ok.status, ok.body)
		}
		r := q.call(proc, body, bearer(only)...)
		said = append(said, r.body)
		if r.status != http.StatusForbidden || r.code != "permission_denied" || !strings.Contains(r.message, "pmw.read.curated") {
			t.Errorf("%s: %d %s, want 403 naming the scope that reads rows", proc, r.status, r.body)
		}
	}

	// In everything it was ever told: no respondent's id, no company's
	// name, key or group, nothing a respondent typed.
	banned := regexp.MustCompile("pmw_[a-z0-9]{12}|cg_[0-9a-f]{12}|(?i:quarry row|tidewater|lantern electric|saltbox|solo works)|note [0-9]|Support [0-9]|Answer [0-9]")
	for _, body := range said {
		q.leaks("a reply to a summaries-only token", body)
		if found := banned.Find(body); found != nil {
			t.Errorf("a reply to a summaries-only token holds %q: %.300s", found, body)
		}
	}
	// The pattern is one the rows would trip: a token that reads rows is
	// told all of it.
	if held := len(banned.FindAllString(mustJSON(t, cur.rows["respondents"]), -1)); held < 4*len(cur.rows["respondents"]) {
		t.Errorf("the curated rows hold %d of what the check above looks for, too few for the check to mean anything", held)
	}
	// And each call it made left its row, the refused ones too.
	rowsLeft := q.auditRows(id)
	denied := 0
	for _, row := range rowsLeft {
		if strings.HasSuffix(row, " permission_denied") {
			denied++
		}
	}
	if denied != len(refusals)+1+len(closed) {
		t.Errorf("%d refusals in the audit log, want %d: %v", denied, len(refusals)+1+len(closed), rowsLeft)
	}
}

// How many groups an answer left out is told to a token that reads
// rows, which could count them itself. A token that reads summaries
// only is never told. The values a key can hold are a short list the
// codebook gives, so a count equal to the values not shown says each of
// them is somebody's: "keep is shown and three were left out" names
// change, remove and unmarked as held by a few, which is the very
// thing leaving a small group's keys out is for.
func TestASummariesOnlyTokenIsNotToldHowManyGroupsWereLeftOut(t *testing.T) {
	t.Parallel()
	const k = 5
	q := newGroupWorld(t, k)
	_, only := q.token(servicetoken.ScopeAggregate)
	cur := q.at("curated")
	// An answer as a caller can compare two: everything but the moment
	// and the hash of the state.
	told := func(token string, body map[string]any) string {
		r := q.call(pmdQuery, body, bearer(token)...)
		if r.status != http.StatusOK {
			t.Fatalf("%v: %d %s", body, r.status, r.body)
		}
		delete(r.json, "asOf")
		delete(r.json, "snapshotHash")
		b, _ := json.Marshal(r.json)
		return string(b)
	}
	nobody := map[string]any{"col": "submitted_at", "op": "lt", "value": "2000-01-01T00:00:00Z"}
	tried, empty := 0, 0
	for _, g := range []gQuery{
		{dataset: "tasks", keys: []gKey{{col: "task_id"}, {col: "kcr"}, {col: "role"}, {col: "respondent.firm_size"}}},
		{dataset: "respondents", keys: []gKey{{col: "role"}, {col: "firm_size"}, {col: "years_pm"}, {col: "job_size"}}},
		{dataset: "tools", keys: []gKey{{col: "tool_id"}, {col: "uses"}, {col: "role"}, {col: "respondent.years_pm"}}},
		{dataset: "tasks", keys: []gKey{{col: "kcr"}}, where: map[string]any{"col": "task_id", "op": "eq", "value": itemIDs(pmworkflow.KindTask, 1)[0]}},
		{dataset: "tasks", keys: []gKey{{col: "role"}, {col: "kcr"}}},
		{dataset: "tasks", keys: []gKey{{col: "task_id"}, {col: "kcr"}}},
		{dataset: "tasks", keys: []gKey{{col: "respondent.years_pm"}, {col: "task_id"}}},
		{dataset: "respondents", keys: []gKey{{col: "firm_size"}, {col: "years_pm"}}},
		{dataset: "respondents", keys: []gKey{{col: "active_jobs", bins: []float64{2, 3}}}},
	} {
		g.measures, g.scope = []gMeasure{{fn: "count_respondents", as: "n"}}, "curated"
		// The reference counts the groups left out when they hold at
		// least k respondents between them: the cases worth asking.
		shown, leftOut, matched := cur.groups(g.dataset, g.where, g.keys, g.measures, k)
		if leftOut == 0 {
			continue
		}
		if len(shown) == 0 {
			// Enough respondents match, every one in a group of a few. A
			// token that reads rows is told how many groups that was. To
			// a token that reads summaries only, an empty answer that is
			// not "too few" would say small groups exist, so it is given
			// the answer a question nobody matches gets.
			if matched < k {
				continue
			}
			empty++
			body := g.body(q.form, 500)
			none := gQuery{dataset: g.dataset, keys: g.keys, measures: g.measures, scope: g.scope, where: nobody}.body(q.form, 500)
			const tooFew = `"suppression":{"k":5,"tooFew":true}`
			if got, want := told(only, body), told(only, none); got != want || !strings.Contains(got, tooFew) || strings.Contains(got, `"rows"`) {
				t.Errorf("%s: %d respondents match in %d groups of a few, and a summaries-only token is told\n  %s\nof a question nobody matches\n  %s", g, matched, leftOut, got, want)
			}
			if got := told(q.plain, body); !strings.Contains(got, fmt.Sprintf(`"suppression":{"k":5,"suppressedGroups":%d}`, leftOut)) || strings.Contains(got, `"rows"`) {
				t.Errorf("%s: a token that reads rows is told %s, want no rows and %d groups left out", g, got, leftOut)
			}
			continue
		}
		tried++
		for _, limit := range []int{500, 1} {
			rows, pages := q.ask(q.plain, g.body(q.form, limit))
			for i, p := range pages {
				if sup, _ := p.json["suppression"].(map[string]any); sup["suppressedGroups"] != float64(leftOut) {
					t.Errorf("%s, limit %d, page %d: a token that reads rows is told %v, want %d groups left out", g, limit, i+1, p.json["suppression"], leftOut)
				}
			}
			sums, pages := q.ask(only, g.body(q.form, limit))
			if !reflect.DeepEqual(sums, rows) || len(sums) != len(shown) {
				t.Errorf("%s, limit %d: a summaries-only token is given %d groups, a token that reads rows %d, the reference %d", g, limit, len(sums), len(rows), len(shown))
			}
			for i, p := range pages {
				if !reflect.DeepEqual(p.json["suppression"], map[string]any{"k": float64(k)}) {
					t.Errorf("%s, limit %d, page %d: a summaries-only token is told %v of an answer that left out %d groups; want the minimum and nothing else",
						g, limit, i+1, p.json["suppression"], leftOut)
				}
			}
		}
	}
	if tried < 3 || empty < 1 {
		t.Fatalf("%d of the groupings leave out groups holding %d respondents between them beside a group that shows, and %d have no group to show: the fixture no longer asks the question", tried, k, empty)
	}
}

// What an owner may put on a token: something that reads. The scope
// that reads rows, or the summaries scope alone; the scopes that add to
// rows only beside the one that reads them. The table holds the same
// rule, so a row written past the API is refused too.
func TestATokenIsGrantedOnlyScopesThatReadSomething(t *testing.T) {
	t.Parallel()
	w := newPmdWorld(t, generous)
	const cur, agg = servicetoken.ScopeCurated, servicetoken.ScopeAggregate
	for name, c := range map[string]struct {
		scopes []string
		why    string
	}{
		"summaries alone":             {[]string{agg}, ""},
		"summaries beside rows":       {[]string{cur, agg}, ""},
		"every scope there is":        {[]string{cur, servicetoken.ScopeUsable, servicetoken.ScopeTest, servicetoken.ScopeCompany, agg}, ""},
		"summaries and usable":        {[]string{agg, servicetoken.ScopeUsable}, "pmw.read.usable adds to what pmw.read.curated reads"},
		"summaries and test runs":     {[]string{agg, servicetoken.ScopeTest}, "pmw.read.test adds to what pmw.read.curated reads"},
		"summaries and company names": {[]string{agg, servicetoken.ScopeCompany}, "pmw.read.company adds to what pmw.read.curated reads"},
		"usable alone":                {[]string{servicetoken.ScopeUsable}, "a token needs pmw.read.curated or pmw.read.aggregate"},
		"nothing":                     {nil, "a token needs pmw.read.curated or pmw.read.aggregate"},
	} {
		r := w.call(adminCreate, map[string]any{"name": "pmd-e2e", "scopes": c.scopes, "expiresInDays": 30, "reason": "end to end test"}, "Cookie", w.adminCookie)
		if c.why == "" {
			tok, _ := r.json["token"].(map[string]any)
			id, _ := tok["id"].(string)
			if r.status != http.StatusOK || id == "" {
				t.Errorf("%s: %d %s, want a token", name, r.status, r.body)
				continue
			}
			w.tokens = append(w.tokens, id)
			continue
		}
		if r.status != http.StatusBadRequest || !strings.Contains(r.message, c.why) || strings.Contains(string(r.body), "cst_") {
			t.Errorf("%s: %d %s, want 400 saying %q and no token", name, r.status, r.body, c.why)
		}
	}

	// The table's own rule, tried on a token this test made.
	id, _ := w.token(cur)
	for name, scopes := range map[string][]string{
		"summaries and usable":    {agg, servicetoken.ScopeUsable},
		"summaries and test runs": {agg, servicetoken.ScopeTest},
		"summaries and company":   {agg, servicetoken.ScopeCompany},
		"summaries twice":         {agg, agg},
		"usable alone":            {servicetoken.ScopeUsable},
		"none":                    {},
		"a scope there is not":    {cur, "pmw.write"},
	} {
		_, err := w.pool.Exec(w.ctx, `UPDATE service_tokens SET scopes = $2 WHERE id = $1`, id, scopes)
		if err == nil || !strings.Contains(err.Error(), "service_tokens_scopes_ck") {
			t.Errorf("the table took the scopes of %s: %v", name, err)
		}
	}
	for name, scopes := range map[string][]string{"summaries alone": {agg}, "summaries beside rows": {agg, cur}} {
		if _, err := w.pool.Exec(w.ctx, `UPDATE service_tokens SET scopes = $2 WHERE id = $1`, id, scopes); err != nil {
			t.Errorf("the table refused %s: %v", name, err)
		}
	}
}

// Every scope answers a grouped question from its own rows and holds
// it to the same minimum. The test scope is two test runs in this
// world, and two is too few to say anything about.
func TestQueryPmGroupsEachScopeAndHoldsEachToTheMinimum(t *testing.T) {
	t.Parallel()
	const k = 3
	q := newGroupWorld(t, k)
	ms := []gMeasure{{fn: "count_respondents", as: "n"}, {fn: "mean", col: "pain", as: "mean_pain"}, {fn: "dist", col: "kcr", as: "marks"}}
	sizes := map[string]int{}
	for _, scope := range []string{"curated", "usable", "test"} {
		at := q.at(scope)
		sizes[scope] = len(at.rows["respondents"])
		for _, keys := range [][]gKey{{{col: "is_synthetic"}}, {{col: "role"}}, {{col: "review_status"}, {col: "kcr"}}} {
			at.checkGroups("at "+scope, gQuery{dataset: "tasks", keys: keys, measures: ms, scope: scope}, k, 500)
		}
	}
	if !(sizes["test"] == 2 && sizes["curated"] > k && sizes["usable"] > sizes["curated"]) {
		t.Fatalf("the scopes hold %v respondents: the test scope should hold two, and the others more than the minimum", sizes)
	}
	r := q.call(pmdQuery, map[string]any{"dataset": "tasks", "scope": "test", "formVersion": q.form, "groupBy": []any{"role"},
		"measures": []any{map[string]any{"fn": "count_respondents", "as": "n"}}}, bearer(q.all)...)
	sup, _ := r.json["suppression"].(map[string]any)
	if r.status != http.StatusOK || sup["tooFew"] != true || r.json["rows"] != nil {
		t.Errorf("two test runs, grouped: %d %s", r.status, r.body)
	}
}

// A query of rows that keeps the first few of each partition: the rows
// the reference keeps, in the same order, at every page size.
func TestQueryPmKeepsTheFirstRowsOfEachPartition(t *testing.T) {
	t.Parallel()
	q := newGroupWorld(t, 5)
	type m = map[string]any
	checked := 0
	for _, c := range []struct {
		dataset string
		part    []string
		orderBy []map[string]any
		where   m
		n       int
	}{
		{"tasks", []string{"role"}, []map[string]any{{"col": "pain", "dir": "desc"}}, nil, 3},
		{"tasks", []string{"respondent.years_pm", "task_id"}, []map[string]any{{"col": "hours", "dir": "desc", "nulls": "first"}, {"col": "pain"}}, nil, 1},
		{"tasks", []string{"user_id"}, []map[string]any{{"col": "pain", "dir": "desc"}}, m{"col": "kcr", "op": "ne", "value": ""}, 2},
		{"tasks", []string{"hours"}, []map[string]any{{"col": "respondent.submitted_at"}}, nil, 2},
		{"respondents", []string{"firm_size", "role"}, []map[string]any{{"col": "submitted_at", "dir": "desc"}}, nil, 1},
		{"respondents", []string{"company_group"}, []map[string]any{{"col": "active_jobs", "dir": "desc"}}, nil, 1},
		{"tools", []string{"tool_id"}, []map[string]any{{"col": "hours", "dir": "desc"}}, m{"col": "uses", "op": "eq", "value": "yes"}, 4},
		{"answers", []string{"part", "role"}, []map[string]any{{"col": "submitted_at"}}, nil, 100},
	} {
		byID := map[string]map[string]any{}
		for _, row := range q.rows[c.dataset] {
			byID[identity(c.dataset, row)] = row
		}
		// The whole answer in order, then the first n of each partition
		// as they come: a partition's own order is the answer's.
		all := q.expect(c.dataset, c.where, c.orderBy)
		seen := map[string]int{}
		var want []string
		for _, id := range all {
			var key strings.Builder
			for _, name := range c.part {
				v, _ := q.value(c.dataset, byID[id], name)
				fmt.Fprintf(&key, "%T:%v|", v, v)
			}
			if seen[key.String()]++; seen[key.String()] <= c.n {
				want = append(want, id)
			}
		}
		if c.n < 100 && (len(want) == len(all) || len(want) < 3) {
			t.Fatalf("%s by %v: the reference keeps %d of %d rows, which tests nothing", c.dataset, c.part, len(want), len(all))
		}
		for _, limit := range []int{500, 3, 1} {
			body := m{"dataset": c.dataset, "scope": "usable", "formVersion": q.form, "limit": limit, "select": qKeys[c.dataset],
				"partitionBy": c.part, "limitPerGroup": c.n, "orderBy": c.orderBy, "includeTotal": true}
			if c.where != nil {
				body["where"] = c.where
			}
			rows, pages := q.ask(q.all, body)
			got := make([]string, len(rows))
			for i, row := range rows {
				got[i] = identity(c.dataset, row)
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s, the first %d by %v, limit %d\n  got  %d rows %v\n  want %d rows %v", c.dataset, c.n, c.part, limit, len(got), short(got), len(want), short(want))
			}
			for i, p := range pages {
				if total, _ := p.json["totalCount"].(float64); int(total) != len(want) {
					t.Errorf("%s by %v, limit %d: page %d says totalCount %v, want %d", c.dataset, c.part, limit, i+1, p.json["totalCount"], len(want))
					break
				}
				if p.json["suppression"] != nil {
					t.Errorf("%s by %v: a query of rows says something was suppressed: %s", c.dataset, c.part, p.body)
					break
				}
			}
			checked++
		}
	}
	if checked != 24 {
		t.Fatalf("%d partitioned queries checked", checked)
	}
	// A company's name partitions rows for a token that holds its scope
	// and for no other.
	body := m{"dataset": "respondents", "scope": "usable", "formVersion": q.form, "partitionBy": []any{"company_key"}, "limitPerGroup": 1, "orderBy": []any{m{"col": "submitted_at"}}}
	if r := q.call(pmdQuery, body, bearer(q.plain)...); r.status != http.StatusForbidden || !strings.Contains(r.message, "column company_key needs pmw.read.company") {
		t.Errorf("partitioning by a company's name without its scope: %d %s", r.status, r.body)
	}
	if r := q.call(pmdQuery, body, bearer(q.all)...); r.status != http.StatusOK {
		t.Errorf("partitioning by a company's name with its scope: %d %s", r.status, r.body)
	}
}

// A grouped query's pages are one answer: tied to the question and the
// token, read as of the first page, and each group on one page only.
func TestQueryPmPagesGroupsAsOfTheFirstPage(t *testing.T) {
	// Not in parallel: what names the state a query read covers the
	// whole scope, and another test's world coming or going beside this
	// one would move it.
	const k = 3
	q := newGroupWorld(t, k)
	type m = map[string]any
	body := func(change m) m {
		b := m{
			"dataset": "tasks", "scope": "usable", "formVersion": q.form, "limit": 2, "includeTotal": true,
			"groupBy":  []any{"role", "kcr"},
			"measures": []any{m{"fn": "count_respondents", "as": "n"}, m{"fn": "mean", "col": "pain", "as": "mean_pain"}, m{"fn": "count", "as": "rows"}},
			"having":   m{"col": "rows", "op": "gte", "value": 1},
			"orderBy":  []any{m{"col": "n", "dir": "desc"}},
		}
		for name, v := range change {
			if v == nil {
				delete(b, name)
			} else {
				b[name] = v
			}
		}
		return b
	}
	whole, _ := q.ask(q.all, body(m{"limit": 500}))
	first := q.call(pmdQuery, body(nil), bearer(q.all)...)
	token, _ := first.json["nextPageToken"].(string)
	if first.status != http.StatusOK || token == "" || len(whole) < 5 {
		t.Fatalf("a first page of %d groups with no next: %d %s", len(whole), first.status, first.body)
	}

	// The same question, with only what does not change it changed.
	for name, change := range map[string]m{
		"the same":          {"pageToken": token},
		"another page size": {"pageToken": token, "limit": 5},
		"without the total": {"pageToken": token, "includeTotal": false},
	} {
		if r := q.call(pmdQuery, body(change), bearer(q.all)...); r.status != http.StatusOK {
			t.Errorf("%s: %d %s", name, r.status, r.body)
		}
	}
	// Another question, or another's token.
	other := m{"fn": "count_respondents", "as": "n"}
	for name, change := range map[string]m{
		"another key":            {"groupBy": []any{"role", "pain"}},
		"the keys in turn":       {"groupBy": []any{"kcr", "role"}},
		"another measure":        {"measures": []any{other, m{"fn": "median", "col": "pain", "as": "mean_pain"}, m{"fn": "count", "as": "rows"}}},
		"a measure renamed":      {"measures": []any{other, m{"fn": "mean", "col": "pain", "as": "pain_mean"}, m{"fn": "count", "as": "rows"}}},
		"another having":         {"having": m{"col": "rows", "op": "gte", "value": 2}},
		"no having":              {"having": nil},
		"another order":          {"orderBy": []any{m{"col": "n"}}},
		"a limit to a group":     {"limitPerGroup": 1},
		"another where":          {"where": m{"col": "pain", "op": "gte", "value": 2}},
		"another scope":          {"scope": "curated"},
		"rows, not groups":       {"groupBy": nil, "measures": nil, "having": nil, "orderBy": nil},
		"rows in the same order": {"groupBy": nil, "measures": nil, "having": nil, "orderBy": []any{m{"col": "pain", "dir": "desc"}}},
	} {
		change["pageToken"] = token
		r := q.call(pmdQuery, body(change), bearer(q.all)...)
		if r.status != http.StatusBadRequest || !strings.Contains(r.message, "page token does not match this query") {
			t.Errorf("%s: %d %s, want the token refused", name, r.status, r.body)
		}
	}
	if r := q.call(pmdQuery, body(m{"pageToken": token}), bearer(q.plain)...); r.status != http.StatusBadRequest || !strings.Contains(r.message, "page token does not match this query") {
		t.Errorf("another token's page token: %d %s", r.status, r.body)
	}

	// Responses arrive between the pages. No later page counts them:
	// the pages together are the answer as it was at the first.
	for range 4 {
		q.submit(false)
	}
	rest, pages := q.ask(q.all, body(m{"pageToken": token}))
	got := append(anyList(first.json["rows"]), toAny(rest)...)
	if a, b := mustJSON(t, got), mustJSON(t, toAny(whole)); a != b {
		t.Errorf("pages read across four arrivals differ from the answer at the first page:\n  %s\n  %s", a, b)
	}
	for i, p := range pages {
		if p.json["asOf"] != first.json["asOf"] || p.json["totalCount"] != first.json["totalCount"] || p.json["warnings"] != nil ||
			mustJSON(t, p.json["suppression"]) != mustJSON(t, first.json["suppression"]) {
			t.Errorf("page %d after the arrivals: %s", i+2, p.body)
		}
	}
	// Asked afresh, the arrivals are in it.
	if fresh, _ := q.ask(q.all, body(m{"limit": 500})); mustJSON(t, toAny(fresh)) == mustJSON(t, toAny(whole)) {
		t.Error("four more responses changed nothing in a fresh answer: the arrivals are not in the groups the test reads")
	}
	// No group on two pages, none missed: every pair of keys once.
	seen := map[string]bool{}
	for _, row := range got {
		r := row.(m)
		id := fmt.Sprint(r["role"], "|", r["kcr"])
		if seen[id] {
			t.Errorf("the group %s is on two pages", id)
		}
		seen[id] = true
	}
}

func toAny(rows []map[string]any) []any {
	out := make([]any, len(rows))
	for i, r := range rows {
		out[i] = r
	}
	return out
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// What a grouped query leaves in the audit log: that it was answered
// in groups, how many, how many were left out, and the columns it
// read. Not a value, not a name the caller made up, and not a key of
// any group.
func TestAGroupedQueryLeavesAnAuditRowThatHoldsNoAnswer(t *testing.T) {
	t.Parallel()
	const k = 5
	q := newGroupWorld(t, k)
	type m = map[string]any
	const term = "zzsecretsearchterm"
	id, token := q.token(servicetoken.ScopeCurated, servicetoken.ScopeUsable)
	ask := m{
		"dataset": "tasks", "scope": "usable", "formVersion": q.form, "limit": 3, "includeTotal": true,
		"where":         m{"or": []any{m{"col": "note", "op": "contains", "value": term}, m{"col": "pain", "op": "gte", "value": 1}}},
		"groupBy":       []any{"role", m{"col": "hours", "bins": []any{2, 4}}},
		"measures":      []any{m{"fn": "count_respondents", "as": "zzalias_n"}, m{"fn": "mean", "col": "pain", "as": "zzalias_mean"}, m{"fn": "dist", "col": "respondent.years_pm", "as": "zzalias_dist"}},
		"having":        m{"col": "zzalias_mean", "op": "gte", "value": 1.25},
		"orderBy":       []any{m{"col": "zzalias_mean", "dir": "desc"}},
		"limitPerGroup": 2,
	}
	first := q.call(pmdQuery, ask, bearer(token)...)
	sup, _ := first.json["suppression"].(m)
	if first.status != http.StatusOK || first.json["rowCount"] != float64(3) || sup["suppressedGroups"] == nil {
		t.Fatalf("the query should serve three groups and leave some out: %d %s", first.status, first.body)
	}
	// One that too few match, one refused, one denied.
	few := m{"dataset": "tasks", "scope": "usable", "formVersion": q.form, "groupBy": []any{"role"},
		"measures": []any{m{"fn": "count_respondents", "as": "n"}}, "where": m{"col": "user_id", "op": "eq", "value": q.ids["0"]}}
	if r := q.call(pmdQuery, few, bearer(token)...); r.status != http.StatusOK || !strings.Contains(string(r.body), `"tooFew":true`) {
		t.Fatalf("a question one respondent matches: %d %s", r.status, r.body)
	}
	q.call(pmdQuery, m{"dataset": "tasks", "groupBy": []any{term}, "measures": []any{m{"fn": "count", "as": term}}}, bearer(token)...)
	q.call(pmdQuery, m{"dataset": "tasks", "groupBy": []any{"company_key"}, "measures": []any{m{"fn": "count", "as": "c"}}}, bearer(token)...)

	rows, err := q.pool.Query(q.ctx, `SELECT payload_json::text FROM audit_log WHERE actor_service_token = $1 AND action = $2 ORDER BY id`, id, pmdQuery)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var payloads []m
	roles := options(t, "role")
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{term, "pmw_", "zzalias", roles[0], roles[1], "1.25", `"<k"`} {
			if strings.Contains(text, banned) {
				t.Errorf("an audit row holds %q, a value, a name the caller chose or a group's key: %s", banned, text)
			}
		}
		var p m
		_ = json.Unmarshal([]byte(text), &p)
		payloads = append(payloads, p)
	}
	if len(payloads) != 4 {
		t.Fatalf("%d audit rows, want one per call: %v", len(payloads), payloads)
	}
	ok, tooFew, bad, denied := payloads[0], payloads[1], payloads[2], payloads[3]
	cols, _ := json.Marshal(ok["columns"])
	if ok["outcome"] != "ok" || ok["answer"] != "groups" || ok["rows_served"] != "3" || ok["row_count"] != float64(3) ||
		ok["left_out"] != fmt.Sprint(sup["suppressedGroups"]) || ok["limit_per_group"] != float64(2) || ok["scope"] != "usable" ||
		string(cols) != `["note","pain","form_version","role","hours","respondent.years_pm"]` {
		t.Errorf("the grouped query's row: %v", ok)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(fmt.Sprint(ok["query_hash"])) {
		t.Errorf("the question's name: %v", ok["query_hash"])
	}
	// The log is the owner's, and says what the caller was not told:
	// that the question matched somebody, and in how many groups.
	if tooFew["outcome"] != "ok" || tooFew["answer"] != "groups" || tooFew["rows_served"] != "0" || tooFew["left_out"] != "1" {
		t.Errorf("the row of the question too few matched: %v", tooFew)
	}
	if bad["outcome"] != "invalid_argument" || bad["query_hash"] != nil || bad["columns"] != nil || bad["answer"] != nil {
		t.Errorf("the refused query's row: %v", bad)
	}
	if denied["outcome"] != "permission_denied" || denied["query_hash"] != nil || denied["answer"] != nil {
		t.Errorf("the denied query's row: %v", denied)
	}

	// A query of rows says so, and has nothing left out to count.
	_, plain := q.plainID, q.plain
	q.call(pmdQuery, m{"dataset": "tasks", "scope": "usable", "formVersion": q.form, "limit": 2}, bearer(plain)...)
	var answer, served, leftOut *string
	if err := q.pool.QueryRow(q.ctx, `SELECT payload_json->>'answer', payload_json->>'rows_served', payload_json->>'left_out'
	    FROM audit_log WHERE actor_service_token = $1 AND action = $2 ORDER BY id DESC LIMIT 1`, q.plainID, pmdQuery).Scan(&answer, &served, &leftOut); err != nil {
		t.Fatal(err)
	}
	if answer == nil || *answer != "rows" || served == nil || *served != "2" || leftOut != nil {
		t.Errorf("a query of rows left answer %v, rows_served %v, left_out %v", answer, served, leftOut)
	}
}

// The manifest says what a grouped query is held to, the minimum group
// size the server is set to among it, and the first group of each key
// alone is said to leave nothing out.
func TestTheManifestSaysWhatAGroupedQueryIsHeldTo(t *testing.T) {
	t.Parallel()
	for set, want := range map[int]float64{0: 5, 2: 3, 8: 8} {
		w := newPmdWorld(t, handlers.ServiceAuthConfig{Enabled: true, PerMinute: 60, ExportsPerMinute: 10, MinGroupSize: set})
		_, token := w.token(servicetoken.ScopeCurated)
		r := w.call(pmdManifest, map[string]any{}, bearer(token)...)
		limits, _ := r.json["limits"].(map[string]any)
		for name, v := range map[string]float64{
			"minGroupSize": want, "maxGroupKeys": 4, "maxMeasures": 10, "maxLimitPerGroup": 100, "maxBinEdges": 20, "maxPartitionKeys": 4,
		} {
			if limits[name] != v {
				t.Errorf("PMD_MIN_GROUP_SIZE=%d: limits.%s = %v, want %v", set, name, limits[name], v)
			}
		}
		if r.json["summariesOnly"] != nil {
			t.Errorf("a token that reads rows is told it reads summaries only: %s", r.body)
		}
		// And a grouped answer says the same minimum.
		q := w.call(pmdQuery, map[string]any{"dataset": "respondents", "formVersion": w.form, "groupBy": []any{"role"},
			"measures": []any{map[string]any{"fn": "count_respondents", "as": "n"}}}, bearer(token)...)
		sup, _ := q.json["suppression"].(map[string]any)
		if q.status != http.StatusOK || sup["k"] != want || sup["tooFew"] != true {
			t.Errorf("PMD_MIN_GROUP_SIZE=%d: a grouped answer from an empty world: %d %s", set, q.status, q.body)
		}
	}
}

// The first groups of each value of the first key, when there is one
// key, is every group: said, not silently done.
func TestQueryPmWarnsWhenALimitToAGroupLeavesNothingOut(t *testing.T) {
	t.Parallel()
	q := newGroupWorld(t, 3)
	type m = map[string]any
	body := m{"dataset": "tasks", "scope": "usable", "formVersion": q.form, "groupBy": []any{"role"}, "limitPerGroup": 1,
		"measures": []any{m{"fn": "count_respondents", "as": "n"}}, "orderBy": []any{m{"col": "n", "dir": "desc"}}}
	r := q.call(pmdQuery, body, bearer(q.all)...)
	if r.status != http.StatusOK || !strings.Contains(mustJSON(t, r.json["warnings"]), "with one group key there is one group to each") {
		t.Errorf("a limit to a group with one key: %d %s", r.status, r.body)
	}
	body["groupBy"] = []any{"role", "kcr"}
	if r := q.call(pmdQuery, body, bearer(q.all)...); r.status != http.StatusOK || r.json["warnings"] != nil {
		t.Errorf("a limit to a group with two keys: %d %s", r.status, r.body)
	}
}

// A count is an answer too, and so is which form versions were answered
// and when a response last changed. A token that reads summaries only
// is told none of them about fewer respondents than the minimum group
// size, by the manifest or by the codebook, and is told what any token
// is told once there are enough. A form version is stored with the
// first response under it, so that one is listed at all says somebody
// answered it, and when it was first stored says when: such a token is
// told of the version the survey serves, which is no secret, and of
// each other version enough answered, and of no time a version was
// first stored.
func TestASummariesOnlyTokenIsToldNothingOfAFew(t *testing.T) {
	// Not in parallel: the counts are the whole scope's, every world's.
	// Three answer this world's version: a minimum of three lists it, and
	// a minimum of four, one more than answered it, does not.
	const seeded = 3
	for name, k := range map[string]int{"a minimum no count reaches": 1_000_000, "a minimum the count reaches": seeded, "a minimum one over the count": seeded + 1} {
		w := newPmdWorld(t, handlers.ServiceAuthConfig{Enabled: true, PerMinute: 600, ExportsPerMinute: 60, MinGroupSize: k})
		for range seeded {
			w.judge(w.submit(false), "accepted")
		}
		// And one accepted response under the version the survey serves,
		// which such a token is told of however few answered it.
		w.acceptServed()
		_, rows := w.token(servicetoken.ScopeCurated)
		_, only := w.token(servicetoken.ScopeAggregate)
		full := w.call(pmdManifest, map[string]any{}, bearer(rows)...)
		sum := w.call(pmdManifest, map[string]any{}, bearer(only)...)
		fullBook := w.call(pmdCodebook, map[string]any{}, bearer(rows)...)
		sumBook := w.call(pmdCodebook, map[string]any{}, bearer(only)...)
		for _, r := range []reply{full, sum, fullBook, sumBook} {
			if r.status != http.StatusOK {
				t.Fatalf("%s: %d %v", name, r.status, r.json)
			}
		}
		var accepted float64
		for _, c := range anyList(full.json["counts"]) {
			if m := c.(map[string]any); m["scope"] == "curated" && m["status"] == "accepted" {
				accepted, _ = m["respondents"].(float64)
			}
		}
		// The version this world stores its responses under, which holds
		// exactly the three made above.
		current := w.form
		if accepted < seeded || !slices.Contains(anyList(full.json["formVersions"]), any(current)) || full.json["maxUpdatedAt"] == nil {
			t.Fatalf("%s: a token that reads rows is told %v accepted, versions %v, last change %v: want the three seeded, their version and a time",
				name, accepted, full.json["formVersions"], full.json["maxUpdatedAt"])
		}
		// Each form version as the two codebooks give it.
		version := func(r reply, form string) map[string]any {
			for _, v := range anyList(r.json["formVersions"]) {
				if m := v.(map[string]any); m["formVersion"] == form {
					return m
				}
			}
			t.Fatalf("%s: a codebook lists no form version %s", name, form)
			return nil
		}
		listed := func(r reply) (forms []string) {
			for _, v := range anyList(r.json["formVersions"]) {
				forms = append(forms, v.(map[string]any)["formVersion"].(string))
			}
			return forms
		}
		served := pmworkflow.Current.FormVersion
		if !slices.Contains(listed(fullBook), current) || !slices.Contains(listed(fullBook), served) || version(fullBook, current)["firstServedAt"] == nil {
			t.Fatalf("%s: a token that reads rows is told of versions %v, and that %s was first stored at %v", name, listed(fullBook), current, version(fullBook, current)["firstServedAt"])
		}
		// The version served is listed to anyone, and is the codebook
		// such a token is given when it names none.
		if !slices.Contains(listed(sumBook), served) || version(sumBook, served)["current"] != true || sumBook.json["formVersion"] != served {
			t.Errorf("%s: a summaries-only token's codebook is of %v and lists %v, want the version served, %s", name, sumBook.json["formVersion"], listed(sumBook), served)
		}
		for _, v := range anyList(sumBook.json["formVersions"]) {
			if m := v.(map[string]any); m["firstServedAt"] != nil {
				t.Errorf("%s: a summaries-only token is told %v was first stored at %v, which is when one respondent answered", name, m["formVersion"], m["firstServedAt"])
			}
		}
		// Listed is not counted: a version it is told of, the one served
		// above all, has a count and a last submission only when the
		// minimum answered it.
		if n, _ := version(fullBook, served)["respondents"].(float64); n < 1 {
			t.Fatalf("%s: a token that reads rows is told %v accepted respondents answered the version served, want the one made above", name, version(fullBook, served)["respondents"])
		}
		for _, v := range anyList(sumBook.json["formVersions"]) {
			m := v.(map[string]any)
			want := version(fullBook, m["formVersion"].(string))
			n, _ := want["respondents"].(float64)
			switch {
			case int(n) < k && (m["respondents"] != nil || m["lastSubmittedAt"] != nil):
				t.Errorf("%s: a summaries-only token's codebook says of %v, which %v answered: %v respondents, last at %v", name, m["formVersion"], n, m["respondents"], m["lastSubmittedAt"])
			case int(n) >= k && (m["respondents"] != want["respondents"] || m["lastSubmittedAt"] != want["lastSubmittedAt"]):
				t.Errorf("%s: a summaries-only token's codebook says of %v: %v at %v, and a token that reads rows is told %v at %v",
					name, m["formVersion"], m["respondents"], m["lastSubmittedAt"], want["respondents"], want["lastSubmittedAt"])
			}
		}
		// No item's history names a version the token is not told of.
		for _, item := range anyList(sumBook.json["items"]) {
			for _, v := range anyList(item.(map[string]any)["versions"]) {
				if form, _ := v.(map[string]any)["formVersion"].(string); !slices.Contains(listed(sumBook), form) {
					t.Errorf("%s: a summaries-only token's codebook follows %v into %s, a version it does not list", name, item.(map[string]any)["canonicalId"], form)
				}
			}
		}
		// Asked for by name, and named in a question.
		byName := w.call(pmdCodebook, map[string]any{"formVersion": current}, bearer(only)...)
		unknown := w.call(pmdCodebook, map[string]any{"formVersion": "pmd-no-such-version"}, bearer(only)...)
		asked := w.call(pmdQuery, map[string]any{"dataset": "respondents", "formVersion": current, "groupBy": []any{"role"},
			"measures": []any{map[string]any{"fn": "count_respondents", "as": "n"}}}, bearer(only)...)
		nowhere := w.call(pmdQuery, map[string]any{"dataset": "respondents", "formVersion": "pmd-no-such-version", "groupBy": []any{"role"},
			"measures": []any{map[string]any{"fn": "count_respondents", "as": "n"}}}, bearer(only)...)
		if asked.status != http.StatusOK || nowhere.status != http.StatusOK || unknown.status != http.StatusNotFound {
			t.Fatalf("%s: a question of a version: %d and %d, a codebook of none: %d", name, asked.status, nowhere.status, unknown.status)
		}
		const notListed = "is not a value the codebook lists for form_version"
		if !strings.Contains(fmt.Sprint(nowhere.json["warnings"]), notListed) {
			t.Errorf("%s: a question of a version nobody answered warns %v", name, nowhere.json["warnings"])
		}
		// The manifest's count and last change are the whole scope's,
		// every world's.
		counts := anyList(sum.json["counts"])
		if int(accepted) < k {
			for _, field := range []string{"counts", "formVersions", "consentVersions", "maxUpdatedAt"} {
				if got, told := sum.json[field]; told {
					t.Errorf("%s: a summaries-only token's manifest has %s %v, about fewer than the minimum", name, field, got)
				}
			}
		} else if len(counts) != 1 || counts[0].(map[string]any)["respondents"] != accepted || sum.json["maxUpdatedAt"] != full.json["maxUpdatedAt"] {
			t.Errorf("%s: a summaries-only token is told %v, last change %v; want the one count of %v, and %v", name, counts, sum.json["maxUpdatedAt"], accepted, full.json["maxUpdatedAt"])
		}
		// What is said of a version goes by who answered that version.
		if got := version(fullBook, current)["respondents"]; got != float64(seeded) {
			t.Fatalf("%s: a token that reads rows is told %v answered %s, want %d", name, got, current, seeded)
		}
		if seeded < k {
			// A version a few answered is one it is told nothing of: not
			// listed, not to be had by name, and a question naming it is
			// answered as one naming a version nobody answered.
			if slices.Contains(listed(sumBook), current) || slices.Contains(anyList(sum.json["formVersions"]), any(current)) {
				t.Errorf("%s: a summaries-only token is told of %s, which fewer than the minimum answered: codebook %v, manifest %v", name, current, listed(sumBook), sum.json["formVersions"])
			}
			if byName.status != http.StatusNotFound || byName.message != unknown.message {
				t.Errorf("%s: the codebook of a version a few answered: %d %q; of one nobody did: %d %q", name, byName.status, byName.message, unknown.status, unknown.message)
			}
			same := func(r reply) string {
				b, _ := json.Marshal(map[string]any{"rows": r.json["rows"], "suppression": r.json["suppression"], "totalCount": r.json["totalCount"],
					"warnings": strings.ReplaceAll(fmt.Sprint(r.json["warnings"]), current, "pmd-no-such-version")})
				return string(b)
			}
			if same(asked) != same(nowhere) || !strings.Contains(fmt.Sprint(asked.json["warnings"]), notListed) {
				t.Errorf("%s: a question of a version a few answered is told apart from one nobody did:\n  %s\n  %s", name, same(asked), same(nowhere))
			}
			continue
		}
		if !slices.Contains(listed(sumBook), current) || byName.status != http.StatusOK || strings.Contains(fmt.Sprint(asked.json["warnings"]), notListed) {
			t.Errorf("%s: a version enough answered: listed in %v, its codebook %d, a question of it warns %v", name, listed(sumBook), byName.status, asked.json["warnings"])
		}
		if !slices.Contains(anyList(sum.json["formVersions"]), any(current)) || len(anyList(sum.json["consentVersions"])) == 0 {
			t.Errorf("%s: a summaries-only token's manifest lists versions %v and %v; want %s among them", name, sum.json["formVersions"], sum.json["consentVersions"], current)
		}
		got, want := version(sumBook, current), version(fullBook, current)
		if got["respondents"] != want["respondents"] || got["lastSubmittedAt"] != want["lastSubmittedAt"] {
			t.Errorf("%s: the codebooks say of %s: %v at %v, and %v at %v", name, current, got["respondents"], got["lastSubmittedAt"], want["respondents"], want["lastSubmittedAt"])
		}
	}
}

// acceptServed stores one accepted real response under the version the
// survey serves, through the survey's own method, and removes it when
// the test ends. A run made that way is a test run, so it is marked a
// real one as the owner's console marks one.
func (w *pmdWorld) acceptServed() string {
	w.t.Helper()
	company := "Northfield Builders"
	r := w.surveyRun(&company)
	id, _ := r.json["respondentId"].(string)
	if r.status != http.StatusOK || id == "" {
		w.t.Fatalf("a run under the version served: %d %v", r.status, r.json)
	}
	if err := w.repo.PMWSetTest(w.ctx, id, false, "", w.adminID); err != nil {
		w.t.Fatalf("make %s a real response: %v", id, err)
	}
	w.judge(id, "accepted")
	return id
}

// chosen is the world as a token that reads summaries only reads it:
// a role somebody chose Other for and typed is Other, with what they
// typed gone, in every dataset.
func (q *qWorld) chosen() *qWorld {
	c := *q
	c.rows, c.parents = map[string][]map[string]any{}, map[string]map[string]any{}
	for name, rows := range q.rows {
		for _, row := range rows {
			cp := maps.Clone(row)
			if role, _ := cp["role"].(string); strings.HasPrefix(role, "Other: ") {
				cp["role"] = "Other"
			}
			c.rows[name] = append(c.rows[name], cp)
		}
	}
	for _, row := range c.rows["respondents"] {
		c.parents[row["user_id"].(string)] = row
	}
	return &c
}

// What a respondent types after choosing Other for their role is free
// text in a column of fixed answers. A token that reads summaries only
// reads no free text, so it reads the role as Other: as a key, in a
// dist, as a mode, and in a condition, where what was typed could
// otherwise be felt out a letter at a time. A token that reads rows
// reads the column as its rows have it.
func TestASummariesOnlyTokenReadsTheRoleChosenAndNotWhatWasTyped(t *testing.T) {
	t.Parallel()
	const k = 5
	q := newGroupWorld(t, k)
	_, only := q.token(servicetoken.ScopeAggregate)
	type m = map[string]any

	// Ten accepted respondents chose Other and typed a role: six the
	// same words, four words of their own.
	var ids []string
	for _, row := range q.at("curated").rows["respondents"] {
		ids = append(ids, row["user_id"].(string))
	}
	slices.Sort(ids)
	if len(ids) < 4*k {
		t.Fatalf("the curated scope holds %d respondents, too few", len(ids))
	}
	for i, id := range ids[:10] {
		words := "Shared words"
		if i >= 6 {
			words = fmt.Sprintf("Own words %d", i)
		}
		if _, err := q.pool.Exec(q.ctx, `UPDATE pmw_respondents SET role = 'Other', role_other = $2 WHERE public_id = $1`, id, words); err != nil {
			t.Fatal(err)
		}
	}
	rows := q.at("curated")
	sums := rows.chosen()
	typed := 0
	for _, row := range rows.rows["respondents"] {
		if strings.HasPrefix(row["role"].(string), "Other: ") {
			typed++
		}
	}
	if typed != 10 {
		t.Fatalf("%d curated rows hold a typed role, want the ten made above", typed)
	}

	n := gMeasure{fn: "count_respondents", as: "n"}
	// Everything it is told, but for the warnings, which hand a caller
	// back the value it sent ("... is not a value the codebook lists")
	// and say that of any words, typed by somebody or not.
	var said [][]byte
	note := func(pages []reply) {
		for _, p := range pages {
			told := maps.Clone(p.json)
			delete(told, "warnings")
			said = append(said, []byte(mustJSON(t, told)))
		}
	}
	ask := func(what string, g gQuery) []map[string]any {
		t.Helper()
		g.scope, g.token = "curated", only
		sums.checkGroups(what+", a summaries-only token", g, k, 500)
		out, pages := q.ask(only, g.body(q.form, 500))
		note(pages)
		return out
	}
	// As a key: one group of the ten, named Other.
	byRole := ask("the role as a key", gQuery{dataset: "respondents", keys: []gKey{{col: "role"}}, measures: []gMeasure{n}})
	if !slices.ContainsFunc(byRole, func(r map[string]any) bool { return r["role"] == "Other" && r["n"] == 10.0 }) {
		t.Errorf("a summaries-only token grouping by role: %v, want Other with the ten who typed one", byRole)
	}
	// In a dist and as a mode, from the respondents and from a child.
	for _, dataset := range []string{"respondents", "tasks"} {
		got := ask("the role in a dist and a mode", gQuery{dataset: dataset, keys: []gKey{{col: "is_synthetic"}},
			measures: []gMeasure{n, {fn: "dist", col: "role", as: "roles"}, {fn: "mode", col: "role", as: "usual"}, {fn: "count", col: "role", as: "given"}}})
		if len(got) != 1 || got[0]["roles"].(map[string]any)["Other"] == nil {
			t.Errorf("%s: a summaries-only token's dist of the role: %v, want Other in it", dataset, got)
		}
	}
	ask("the parent's role as a key", gQuery{dataset: "tasks", keys: []gKey{{col: "respondent.role"}, {col: "kcr"}}, measures: []gMeasure{n, {fn: "mean", col: "pain", as: "mean_pain"}}})
	// In a condition: the option matches all ten, and what was typed
	// matches nobody, by its start, in whole or in a list.
	if got := ask("the option in a where", gQuery{dataset: "respondents", where: m{"col": "role", "op": "eq", "value": "Other"}, keys: []gKey{{col: "is_synthetic"}}, measures: []gMeasure{n}}); len(got) != 1 || got[0]["n"] != 10.0 {
		t.Errorf("a summaries-only token asking for role Other: %v, want the ten", got)
	}
	for name, where := range map[string]m{
		"its start":        {"col": "role", "op": "starts_with", "value": "Other: Sh"},
		"the whole of it":  {"col": "role", "op": "eq", "value": "Other: Shared words"},
		"in a list":        {"col": "role", "op": "in", "value": []any{"Other: Shared words", "Other: Own words 6"}},
		"from a child":     {"col": "respondent.role", "op": "starts_with", "value": "Other: "},
		"under a not, not": {"not": m{"not": m{"col": "role", "op": "starts_with", "value": "Other: S"}}},
	} {
		dataset := "respondents"
		if name == "from a child" {
			dataset = "tasks"
		}
		got, pages := q.ask(only, gQuery{dataset: dataset, scope: "curated", where: where, keys: []gKey{{col: "is_synthetic"}}, measures: []gMeasure{n}}.body(q.form, 500))
		sup, _ := pages[0].json["suppression"].(m)
		if len(got) != 0 || sup["tooFew"] != true {
			t.Errorf("a summaries-only token asking after what was typed, %s: %v, suppression %v; want what nobody matching is told", name, got, sup)
		}
		note(pages)
		// Told the same whether or not anybody typed it.
		if name != "under a not, not" && name != "from a child" {
			never := maps.Clone(where)
			never["value"] = map[string]any{"its start": "Other: Zz", "the whole of it": "Other: Nobody typed this", "in a list": []any{"Other: Nobody typed this", "Other: Nor this"}}[name]
			_, other := q.ask(only, gQuery{dataset: dataset, scope: "curated", where: never, keys: []gKey{{col: "is_synthetic"}}, measures: []gMeasure{n}}.body(q.form, 500))
			strip := func(r reply) string {
				told := maps.Clone(r.json)
				for _, field := range []string{"warnings", "asOf", "snapshotHash"} {
					delete(told, field)
				}
				return mustJSON(t, told) + fmt.Sprint(len(anyList(r.json["warnings"])))
			}
			if strip(pages[0]) != strip(other[0]) {
				t.Errorf("what somebody typed is told apart from what nobody did, %s:\n  %s\n  %s", name, strip(pages[0]), strip(other[0]))
			}
		}
		sums.checkGroups("what was typed in a where, "+name, gQuery{dataset: dataset, scope: "curated", token: only, where: where, keys: []gKey{{col: "is_synthetic"}}, measures: []gMeasure{n}}, k, 500)
	}
	for _, body := range said {
		if found := regexp.MustCompile(`(?i)words|Other: `).Find(body); found != nil {
			t.Errorf("a reply to a summaries-only token holds %q: %.300s", found, body)
		}
	}
	if len(said) < 10 {
		t.Fatalf("%d replies were read, too few", len(said))
	}

	// A token that reads rows is given the column as its rows have it.
	// Six typed the same words and are a group; each of the four who
	// typed their own is a group of one, and is left out as any is.
	g := gQuery{dataset: "respondents", scope: "curated", keys: []gKey{{col: "role"}}, measures: []gMeasure{n}}
	rows.checkGroups("the role as a key, a token that reads rows", g, k, 500)
	got, _ := q.ask(q.all, g.body(q.form, 500))
	if !slices.ContainsFunc(got, func(r map[string]any) bool { return r["role"] == "Other: Shared words" && r["n"] == 6.0 }) {
		t.Errorf("a token that reads rows grouping by role: %v, want the six who typed the same words", got)
	}
	for _, r := range got {
		if role, _ := r["role"].(string); strings.Contains(role, "Own words") || role == "Other" {
			t.Errorf("a token that reads rows grouping by role is given %v", r)
		}
	}
	dist := gQuery{dataset: "respondents", scope: "curated", keys: []gKey{{col: "is_synthetic"}}, measures: []gMeasure{n, {fn: "dist", col: "role", as: "roles"}}}
	rows.checkGroups("the role in a dist, a token that reads rows", dist, k, 500)
	got, pages := q.ask(q.all, dist.body(q.form, 500))
	if len(got) != 1 || got[0]["roles"].(map[string]any)["Other: Shared words"] != 6.0 || bytes.Contains(pages[0].body, []byte("Own words")) {
		t.Errorf("a token that reads rows, a dist of the role: %s; want the words six typed and none that one did", pages[0].body)
	}
}
