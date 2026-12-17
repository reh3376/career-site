package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/reh3376/career-site/services/api/internal/handlers"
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
// is told once there are enough.
func TestASummariesOnlyTokenIsToldNothingOfAFew(t *testing.T) {
	// Not in parallel: the counts are the whole scope's, every world's.
	for name, k := range map[string]int{"a minimum no count reaches": 1_000_000, "a minimum the count reaches": 3} {
		w := newPmdWorld(t, handlers.ServiceAuthConfig{Enabled: true, PerMinute: 600, ExportsPerMinute: 60, MinGroupSize: k})
		for range 3 {
			w.judge(w.submit(false), "accepted")
		}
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
		if accepted < 3 || !slices.Contains(anyList(full.json["formVersions"]), any(current)) || full.json["maxUpdatedAt"] == nil {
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
		if len(anyList(sumBook.json["formVersions"])) != len(anyList(fullBook.json["formVersions"])) {
			t.Errorf("%s: the two codebooks list different form versions", name)
		}
		counts := anyList(sum.json["counts"])
		if int(accepted) < k {
			for _, field := range []string{"counts", "formVersions", "consentVersions", "maxUpdatedAt"} {
				if got, told := sum.json[field]; told {
					t.Errorf("%s: a summaries-only token's manifest has %s %v, about fewer than the minimum", name, field, got)
				}
			}
			for _, v := range anyList(sumBook.json["formVersions"]) {
				m := v.(map[string]any)
				if m["respondents"] != nil || m["lastSubmittedAt"] != nil {
					t.Errorf("%s: a summaries-only token's codebook says of %v: %v respondents, last at %v", name, m["formVersion"], m["respondents"], m["lastSubmittedAt"])
				}
			}
			if version(fullBook, current)["respondents"] == nil {
				t.Errorf("%s: a token that reads rows is given no count for %s", name, current)
			}
			continue
		}
		if len(counts) != 1 || counts[0].(map[string]any)["respondents"] != accepted {
			t.Errorf("%s: a summaries-only token is told %v, want the one count of %v", name, counts, accepted)
		}
		if !slices.Contains(anyList(sum.json["formVersions"]), any(current)) || len(anyList(sum.json["consentVersions"])) == 0 ||
			sum.json["maxUpdatedAt"] != full.json["maxUpdatedAt"] {
			t.Errorf("%s: a summaries-only token is told versions %v and %v, last change %v; want %s among them and %v",
				name, sum.json["formVersions"], sum.json["consentVersions"], sum.json["maxUpdatedAt"], current, full.json["maxUpdatedAt"])
		}
		got, want := version(sumBook, current), version(fullBook, current)
		if got["respondents"] != want["respondents"] || got["lastSubmittedAt"] != want["lastSubmittedAt"] || want["respondents"] == nil {
			t.Errorf("%s: the codebooks say of %s: %v at %v, and %v at %v", name, current, got["respondents"], got["lastSubmittedAt"], want["respondents"], want["lastSubmittedAt"])
		}
	}
}
