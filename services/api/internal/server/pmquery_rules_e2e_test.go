package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reh3376/career-site/services/api/internal/handlers"
	"github.com/reh3376/career-site/services/api/internal/pmquery"
	"github.com/reh3376/career-site/services/api/internal/servicetoken"
)

// QueryPm's rules, end to end: what it refuses, who may name which
// column, what a page token is good for, and what a query reads while
// the data moves under it (FR-PMD-18, docs/pm-data-api.md 11.13).

func not(n int, inner map[string]any) map[string]any {
	for range n {
		inner = map[string]any{"not": inner}
	}
	return inner
}

func TestQueryPmRefusesWhatItCannotAnswer(t *testing.T) {
	q := newQueryWorld(t)
	pain := map[string]any{"col": "pain", "op": "eq", "value": 1}
	var fiftyOne, sixtyOne []any
	for range 51 {
		fiftyOne = append(fiftyOne, pain)
	}
	for range 61 {
		sixtyOne = append(sixtyOne, "pain")
	}
	seven := []any{}
	for _, c := range []string{"pain", "hours", "note", "kcr", "tools", "frequency", "task_id"} {
		seven = append(seven, map[string]any{"col": c})
	}
	cases := []struct {
		name string
		body map[string]any
		says string
	}{
		{"no dataset", map[string]any{}, "dataset"},
		{"a dataset there is not", map[string]any{"dataset": "jobs"}, "dataset"},
		{"every dataset at once", map[string]any{"dataset": "all"}, "dataset"},
		{"a scope there is not", map[string]any{"dataset": "tasks", "scope": "everything"}, "scope"},
		{"an unknown column", map[string]any{"dataset": "tasks", "select": []string{"nope"}}, `unknown column "nope"`},
		{"a contact column", map[string]any{"dataset": "respondents", "select": []string{"contact_email"}}, `unknown column "contact_email"`},
		{"a curator's column", map[string]any{"dataset": "respondents", "where": map[string]any{"col": "review_note", "op": "not_null"}}, `unknown column "review_note"`},
		{"a table's own column", map[string]any{"dataset": "respondents", "orderBy": []any{map[string]any{"col": "id"}}}, `unknown column "id"`},
		{"a child's column on respondents", map[string]any{"dataset": "respondents", "select": []string{"pain"}}, `unknown column "pain"`},
		{"respondent. on respondents", map[string]any{"dataset": "respondents", "select": []string{"respondent.role"}}, "name the column itself"},
		{"an unknown operator", map[string]any{"dataset": "tasks", "where": map[string]any{"col": "pain", "op": "like", "value": 1}}, `unknown operator "like"`},
		{"an operator the column lacks", map[string]any{"dataset": "tasks", "where": map[string]any{"col": "note", "op": "gt", "value": "a"}}, "note does not take gt"},
		{"a string for a number", map[string]any{"dataset": "tasks", "where": map[string]any{"col": "pain", "op": "eq", "value": "4"}}, "must be a whole number"},
		{"a number for text", map[string]any{"dataset": "tasks", "where": map[string]any{"col": "note", "op": "eq", "value": 4}}, "must be a string"},
		{"a date for a time", map[string]any{"dataset": "tasks", "where": map[string]any{"col": "submitted_at", "op": "gt", "value": "2026-12-16"}}, "must be a time such as"},
		{"no value", map[string]any{"dataset": "tasks", "where": map[string]any{"col": "pain", "op": "eq"}}, "use is_null"},
		{"a null value", map[string]any{"dataset": "tasks", "where": map[string]any{"col": "pain", "op": "eq", "value": nil}}, "use is_null"},
		{"a value for is_null", map[string]any{"dataset": "tasks", "where": map[string]any{"col": "pain", "op": "is_null", "value": 1}}, "is_null takes no value"},
		{"an ordered value with no place", map[string]any{"dataset": "respondents", "where": map[string]any{"col": "firm_size", "op": "gte", "value": "huge"}}, "is not one of them"},
		{"between without a pair", map[string]any{"dataset": "tasks", "where": map[string]any{"col": "pain", "op": "between", "value": []any{1}}}, "takes [low, high]"},
		{"contains of one character", map[string]any{"dataset": "tasks", "where": map[string]any{"col": "note", "op": "contains", "value": "x"}}, "2 to 100 characters"},
		{"an empty condition", map[string]any{"dataset": "tasks", "where": map[string]any{}}, "exactly one of and, or, not, or col with op"},
		{"two forms in one", map[string]any{"dataset": "tasks", "where": map[string]any{"col": "pain", "op": "eq", "value": 1, "not": pain}}, "exactly one of"},
		{"five deep", map[string]any{"dataset": "tasks", "where": not(5, pain)}, "nest at most 4 deep"},
		{"a thousand deep", map[string]any{"dataset": "tasks", "where": not(1000, pain)}, "nest at most 4 deep"},
		{"fifty-one conditions", map[string]any{"dataset": "tasks", "where": map[string]any{"and": fiftyOne}}, "at most 50 conditions"},
		{"sixty-one columns", map[string]any{"dataset": "tasks", "select": sixtyOne}, "select"},
		{"seven order keys", map[string]any{"dataset": "tasks", "orderBy": seven}, "order_by"},
		{"a column twice", map[string]any{"dataset": "tasks", "select": []string{"pain", "pain"}}, "select names pain twice"},
		{"a direction there is not", map[string]any{"dataset": "tasks", "orderBy": []any{map[string]any{"col": "pain", "dir": "up"}}}, "dir"},
		{"a limit past the most", map[string]any{"dataset": "tasks", "limit": 501}, "limit"},
		{"a limit below nothing", map[string]any{"dataset": "tasks", "limit": -1}, "limit"},
		// What the later steps of the query engine will take is not
		// taken yet, and says so by name.
		{"a shape", map[string]any{"dataset": "tasks", "shape": "wide"}, `unknown field "shape"`},
		{"a format", map[string]any{"dataset": "tasks", "format": "csv"}, `unknown field "format"`},
		{"a misspelt field inside a measure", map[string]any{"dataset": "tasks", "groupBy": []any{"role"}, "measures": []any{map[string]any{"fn": "count", "name": "n"}}}, `unknown field "name"`},
		{"a misspelt field", map[string]any{"dataset": "tasks", "orderby": []any{}}, `unknown field "orderby"`},
		{"a misspelt field inside a condition", map[string]any{"dataset": "tasks", "where": map[string]any{"col": "pain", "op": "eq", "val": 1}}, `unknown field "val"`},
	}
	for _, tc := range cases {
		r := q.call(pmdQuery, tc.body, bearer(q.all)...)
		if r.status != http.StatusBadRequest || r.code != "invalid_argument" || !strings.Contains(r.message, tc.says) {
			t.Errorf("%s: %d %s, want invalid_argument saying %q", tc.name, r.status, r.body, tc.says)
		}
		if bytes.Contains(r.body, []byte("pmw_")) || bytes.Contains(r.body, []byte("SELECT")) {
			t.Errorf("%s: the refusal carries data or a statement: %s", tc.name, r.body)
		}
	}
	// A column that exists only in a table is refused in the words any
	// misspelt column is: the answer does not say there is such a thing.
	// (It does say the name back, which is the caller's own word.)
	for _, hidden := range []string{"contact_email", "review_note", "reviewed_by", "company", "tenant_id"} {
		r := q.call(pmdQuery, map[string]any{"dataset": "respondents", "select": []string{hidden}}, bearer(q.all)...)
		if r.status != http.StatusBadRequest || r.message != `unknown column "`+hidden+`"` {
			t.Errorf("%s: %d %s", hidden, r.status, r.body)
		}
	}
	// The limits themselves are allowed.
	for name, body := range map[string]map[string]any{
		"four deep":        {"dataset": "tasks", "where": not(4, pain)},
		"fifty conditions": {"dataset": "tasks", "where": map[string]any{"or": fiftyOne[:50]}},
		"limit 500":        {"dataset": "tasks", "limit": 500},
		"limit 1":          {"dataset": "tasks", "limit": 1},
	} {
		if r := q.call(pmdQuery, body, bearer(q.all)...); r.status != http.StatusOK {
			t.Errorf("%s: %d %s", name, r.status, r.body)
		}
	}
}

// A value no answer can hold is a warning, not a refusal, and the
// answer is what such a query deserves: nothing.
func TestQueryPmWarnsOfAValueNoAnswerHolds(t *testing.T) {
	q := newQueryWorld(t)
	r := q.call(pmdQuery, map[string]any{
		"dataset": "respondents", "scope": "usable", "formVersion": q.form, "includeTotal": true,
		"where": map[string]any{"col": "role", "op": "eq", "value": "project MANAGER"},
	}, bearer(q.all)...)
	warnings, _ := json.Marshal(r.json["warnings"])
	if r.status != http.StatusOK || string(warnings) != `["\"project MANAGER\" is not a value the codebook lists for role"]` {
		t.Fatalf("%d, warnings %s: %s", r.status, warnings, r.body)
	}
	// Zero is said, not left out: a caller asked for a total.
	if r.json["rowCount"] != nil || !bytes.Contains(r.body, []byte(`"totalCount":0`)) {
		t.Errorf("no rows should be rowCount absent and totalCount 0: %s", r.body)
	}
	// Without the question, no total at all.
	plain := q.call(pmdQuery, map[string]any{"dataset": "respondents", "scope": "usable", "formVersion": q.form}, bearer(q.all)...)
	if _, has := plain.json["totalCount"]; has || plain.json["warnings"] != nil {
		t.Errorf("a query that asked for no total and earned no warning: %s", plain.body[:min(len(plain.body), 300)])
	}
}

// A search is for the text as typed. A percent sign or an underscore in
// it is a character to find and not a pattern, so a search cannot be
// widened by what a caller types.
func TestQueryPmSearchesForTheTextAsTyped(t *testing.T) {
	q := newQueryWorld(t)
	who := func(op, value string) []string {
		t.Helper()
		rows, _ := q.ask(q.all, map[string]any{
			"dataset": "respondents", "scope": "usable", "formVersion": q.form, "select": []string{"user_id"},
			"where": map[string]any{"col": "notes", "op": op, "value": value},
		})
		var out []string
		for _, row := range rows {
			out = append(out, row["user_id"].(string))
		}
		return sorted(out...)
	}
	for _, tc := range []struct {
		op, value string
		want      []string
	}{
		{"contains", "50%", []string{q.ids["dee"]}},
		{"contains", "R_S", []string{q.ids["dee"]}},
		{"contains", "0% OF", []string{q.ids["cal"]}},
		// As patterns these would match: "d%s" any note with a d and a
		// later s, "e_s" the two that hold "the same".
		{"contains", "d%s", nil},
		{"contains", "e_s", nil},
		{"contains", "%%", nil},
		{"contains", `\\`, nil},
		{"starts_with", "100%", []string{q.ids["cal"]}},
		{"starts_with", "1__", nil},
		{"starts_with", "%", nil},
		{"starts_with", "ALL CAPS", sorted(q.ids["eli"], q.ids["fay"])},
		{"eq", "ALL CAPS NOTE", []string{q.ids["eli"]}},
		{"eq", "all caps%", nil},
	} {
		if got := who(tc.op, tc.value); !slices.Equal(got, sorted(tc.want...)) {
			t.Errorf("%s %q: %v, want %v", tc.op, tc.value, got, tc.want)
		}
	}
}

// The company's name and key, in a query: refused by name wherever
// they are named without pmw.read.company, the column's name as the
// request spelt it; absent from a select left empty; and the group,
// which every token reads, usable every way.
func TestQueryPmHoldsCompanyColumnsToTheirScope(t *testing.T) {
	q := newQueryWorld(t)
	base := func(dataset string, more map[string]any) map[string]any {
		body := map[string]any{"dataset": dataset, "scope": "usable", "formVersion": q.form}
		for k, v := range more {
			body[k] = v
		}
		return body
	}
	for name, tc := range map[string]struct {
		body map[string]any
		col  string
	}{
		"select the name":       {base("respondents", map[string]any{"select": []string{"user_id", "company_name"}}), "company_name"},
		"select the key":        {base("tasks", map[string]any{"select": []string{"company_key"}}), "company_key"},
		"filter on the key":     {base("respondents", map[string]any{"where": map[string]any{"col": "company_key", "op": "eq", "value": "northfield-builders"}}), "company_key"},
		"filter, nested":        {base("tools", map[string]any{"where": not(3, map[string]any{"col": "company_name", "op": "contains", "value": "north"})}), "company_name"},
		"sort by the key":       {base("answers", map[string]any{"orderBy": []any{map[string]any{"col": "company_key"}}}), "company_key"},
		"the respondent's name": {base("tasks", map[string]any{"select": []string{"task_id", "respondent.company_name"}}), "respondent.company_name"},
		"the respondent's key":  {base("time_split", map[string]any{"where": map[string]any{"col": "respondent.company_key", "op": "starts_with", "value": "n"}}), "respondent.company_key"},
		"sort by respondent's":  {base("open_answers", map[string]any{"orderBy": []any{map[string]any{"col": "respondent.company_key", "dir": "desc"}}}), "respondent.company_key"},
	} {
		r := q.call(pmdQuery, tc.body, bearer(q.plain)...)
		want := "column " + tc.col + " needs pmw.read.company"
		if r.status != http.StatusForbidden || r.code != "permission_denied" || r.message != want {
			t.Errorf("%s without the scope: %d %s, want 403 %q", name, r.status, r.body, want)
		}
		if bytes.Contains(r.body, []byte("pmw_")) || bytes.Contains(bytes.ToLower(r.body), []byte("northfield")) {
			t.Errorf("%s: the refusal carries data: %s", name, r.body)
		}
		if r := q.call(pmdQuery, tc.body, bearer(q.all)...); r.status != http.StatusOK {
			t.Errorf("%s with the scope: %d %s", name, r.status, r.body)
		}
	}

	for _, dataset := range qDatasets {
		without := q.call(pmdQuery, base(dataset, nil), bearer(q.plain)...)
		with := q.call(pmdQuery, base(dataset, nil), bearer(q.all)...)
		if without.status != http.StatusOK || with.status != http.StatusOK {
			t.Fatalf("%s: %d and %d", dataset, without.status, with.status)
		}
		names := func(r reply) []string {
			var out []string
			for _, c := range anyList(r.json["columns"]) {
				out = append(out, c.(map[string]any)["name"].(string))
			}
			return out
		}
		all := names(with)
		if got, want := names(without), all[:len(all)-2]; !slices.Equal(got, want) || !slices.Equal(all[len(all)-3:], []string{"company_group", "company_name", "company_key"}) {
			t.Errorf("%s: without the scope %v, with it %v", dataset, got, all)
		}
		for _, banned := range []string{"company_name", "company_key", "Northfield", "northfield", "Harbor", "harbor-mechanical", "Zephyr"} {
			if bytes.Contains(without.body, []byte(banned)) {
				t.Errorf("%s: a token without the scope was served %q", dataset, banned)
			}
		}
		if !bytes.Contains(without.body, []byte(`"company_group":"cg_`)) {
			t.Errorf("%s: no company_group for a token without the scope", dataset)
		}
	}

	// The group works every way for a token without the scope: two
	// spellings of one company are one group, found by it and sorted by
	// it.
	rows, _ := q.ask(q.plain, base("respondents", map[string]any{"select": []string{"user_id", "company_group"}}))
	groupOf := map[string]string{}
	for _, row := range rows {
		groupOf[row["user_id"].(string)] = row["company_group"].(string)
	}
	if groupOf[q.ids["ada"]] != groupOf[q.ids["ben"]] || groupOf[q.ids["cal"]] != groupOf[q.ids["dee"]] || groupOf[q.ids["ada"]] == groupOf[q.ids["cal"]] {
		t.Fatalf("groups: %v", groupOf)
	}
	same, _ := q.ask(q.plain, base("respondents", map[string]any{
		"select":  []string{"user_id"},
		"where":   map[string]any{"col": "company_group", "op": "eq", "value": groupOf[q.ids["ada"]]},
		"orderBy": []any{map[string]any{"col": "company_group"}},
	}))
	if len(same) != 2 {
		t.Errorf("%d respondents in ada's group, want her and ben: %v", len(same), same)
	}
	// And a test run under the same company name is not in it.
	test, _ := q.ask(q.plain, map[string]any{"dataset": "respondents", "scope": "test", "formVersion": q.form, "select": []string{"user_id", "company_group"}})
	for _, row := range test {
		if row["company_group"] == groupOf[q.ids["ada"]] {
			t.Errorf("a test run shares a real company's group: %v", row)
		}
	}
}

// Each scope a query is asked at holds its own rows and no others, and
// no scope holds an excluded response, by any question.
func TestQueryPmReadsEachScopeAndNoOther(t *testing.T) {
	q := newQueryWorld(t)
	who := func(names ...string) []string {
		var out []string
		for _, n := range names {
			out = append(out, q.ids[n])
		}
		return sorted(out...)
	}
	want := map[string][]string{
		"curated": who("ada", "ben", "cal", "fay", "gus"),
		"usable":  who("ada", "ben", "cal", "dee", "eli", "fay", "gus", "hal", "ivy"),
		"test":    who("kit", "lou"),
	}
	excluded := q.ids["jon"]
	for scope, ids := range want {
		for _, dataset := range qDatasets {
			rows, _ := q.ask(q.all, map[string]any{"dataset": dataset, "scope": scope, "formVersion": q.form, "select": []string{"user_id"}})
			var got []string
			for _, row := range rows {
				if id := row["user_id"].(string); !slices.Contains(got, id) {
					got = append(got, id)
				}
			}
			if !same(got, ids) {
				t.Errorf("%s at %s: %v, want %v", dataset, scope, sorted(got...), ids)
			}
		}
		// Asked for by id, by a condition that is true of it, and by
		// the negation of one that is not: still not there.
		for name, where := range map[string]map[string]any{
			"by id":       {"col": "user_id", "op": "eq", "value": excluded},
			"by its note": {"col": "notes", "op": "eq", "value": "never served"},
			"by an or":    {"or": []any{map[string]any{"col": "user_id", "op": "in", "value": []any{excluded}}, map[string]any{"col": "job_types", "op": "eq", "value": "Excluded"}}},
			"by a not":    {"and": []any{map[string]any{"not": map[string]any{"col": "user_id", "op": "ne", "value": excluded}}}},
		} {
			r := q.call(pmdQuery, map[string]any{"dataset": "respondents", "scope": scope, "where": where, "includeTotal": true}, bearer(q.all)...)
			if r.status != http.StatusOK || r.json["rows"] != nil || !bytes.Contains(r.body, []byte(`"totalCount":0`)) {
				t.Errorf("the excluded response %s at %s: %d %s", name, scope, r.status, r.body)
			}
		}
	}
	// A scope the token does not hold is refused before anything is read.
	_, curated := q.token(servicetoken.ScopeCurated)
	for _, scope := range []string{"usable", "test", "synthetic"} {
		r := q.call(pmdQuery, map[string]any{"dataset": "tasks", "scope": scope}, bearer(curated)...)
		if r.status != http.StatusForbidden || r.code != "permission_denied" || !strings.Contains(r.message, "does not hold the scope") {
			t.Errorf("a curated token at %s: %d %s", scope, r.status, r.body)
		}
	}
	// The old name for the test scope is the test scope.
	old, _ := q.ask(q.all, map[string]any{"dataset": "respondents", "scope": "synthetic", "formVersion": q.form, "select": []string{"user_id"}})
	if len(old) != 2 {
		t.Errorf("scope synthetic returned %d rows, want the two test runs", len(old))
	}
}

// A page token continues the one question it came from, at its scope,
// for its token, for an hour. Anything else is refused, in words that
// say which.
func TestQueryPmPageTokensAreTiedToTheirQuery(t *testing.T) {
	q := newQueryWorld(t)
	body := func(more map[string]any) map[string]any {
		b := map[string]any{
			"dataset": "tasks", "scope": "usable", "formVersion": q.form, "limit": 2,
			"select":  []string{"user_id", "task_id", "pain"},
			"where":   map[string]any{"col": "pain", "op": "gte", "value": 2},
			"orderBy": []any{map[string]any{"col": "pain", "dir": "desc"}},
		}
		for k, v := range more {
			if v == nil {
				delete(b, k)
			} else {
				b[k] = v
			}
		}
		return b
	}
	first := q.call(pmdQuery, body(nil), bearer(q.all)...)
	token, _ := first.json["nextPageToken"].(string)
	if first.status != http.StatusOK || token == "" {
		t.Fatalf("a first page with no next: %d %s", first.status, first.body)
	}
	if !regexp.MustCompile(`^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]{43}$`).MatchString(token) {
		t.Errorf("the token is not a payload and a signature: %s", token)
	}

	// The same question, with only what does not change it changed.
	for name, more := range map[string]map[string]any{
		"the same":            {"pageToken": token},
		"another page size":   {"pageToken": token, "limit": 5},
		"asking for a total":  {"pageToken": token, "includeTotal": true},
		"defaults spelt out":  {"pageToken": token, "orderBy": []any{map[string]any{"col": "pain", "dir": "desc", "nulls": "last"}}},
		"the scope's default": {"pageToken": token},
	} {
		if r := q.call(pmdQuery, body(more), bearer(q.all)...); r.status != http.StatusOK || r.json["asOf"] != first.json["asOf"] {
			t.Errorf("%s: %d %s", name, r.status, r.body)
		}
	}

	mismatch := "page token does not match this query"
	for name, more := range map[string]map[string]any{
		"another condition": {"pageToken": token, "where": map[string]any{"col": "pain", "op": "gte", "value": 3}},
		"no condition":      {"pageToken": token, "where": nil},
		"another order":     {"pageToken": token, "orderBy": []any{map[string]any{"col": "pain"}}},
		"nulls first":       {"pageToken": token, "orderBy": []any{map[string]any{"col": "pain", "dir": "desc", "nulls": "first"}}},
		"another select":    {"pageToken": token, "select": []string{"user_id", "task_id"}},
		"another dataset":   {"pageToken": token, "dataset": "answers", "select": []string{"user_id", "pain"}},
		"another scope":     {"pageToken": token, "scope": "test"},
		"another form":      {"pageToken": token, "formVersion": "pmw-2026-12-15"},
		"no form":           {"pageToken": token, "formVersion": nil},
	} {
		r := q.call(pmdQuery, body(more), bearer(q.all)...)
		if r.status != http.StatusBadRequest || r.code != "invalid_argument" || r.message != mismatch {
			t.Errorf("%s: %d %s, want 400 %q", name, r.status, r.body, mismatch)
		}
	}
	// Another service token, with every scope the first has.
	_, twin := q.token(servicetoken.ScopeCurated, servicetoken.ScopeUsable, servicetoken.ScopeTest, servicetoken.ScopeCompany)
	if r := q.call(pmdQuery, body(map[string]any{"pageToken": token}), bearer(twin)...); r.status != http.StatusBadRequest || r.message != mismatch {
		t.Errorf("another token's page token: %d %s", r.status, r.body)
	}

	// Not this server's, or not as it was issued.
	list := q.call(pmdList, map[string]any{"scope": "usable", "pageSize": 1}, bearer(q.all)...)
	oldKind, _ := list.json["nextPageToken"].(string)
	payload, sig, _ := strings.Cut(token, ".")
	forged := map[string]string{
		"nothing like one":    "abc",
		"a list's page token": oldKind,
		"a changed payload":   payload[:len(payload)-2] + "AA." + sig,
		"a changed signature": payload + "." + sig[:len(sig)-2] + "AA",
		"no signature":        payload,
		"another server's":    mustToken(t, []byte("another server's secret"), token),
	}
	for name, tok := range forged {
		r := q.call(pmdQuery, body(map[string]any{"pageToken": tok}), bearer(q.all)...)
		if tok == "" {
			t.Fatalf("%s: no token to try", name)
		}
		if r.status != http.StatusBadRequest || r.message != "page_token is not one this API issued" {
			t.Errorf("%s: %d %s", name, r.status, r.body)
		}
	}

	// An hour after the query's first page, and not a second less.
	signer := pmquery.NewSigner(pmdPageSecret)
	cur, err := signer.Open(token)
	if err != nil {
		t.Fatalf("the test's own signer cannot open the token: %v", err)
	}
	aged := func(by time.Duration) string {
		c := *cur
		c.AsOf = time.Now().Add(-by)
		tok, err := signer.Sign(c)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	if r := q.call(pmdQuery, body(map[string]any{"pageToken": aged(pmquery.PageTokenLife + time.Minute)}), bearer(q.all)...); r.status != http.StatusBadRequest || !strings.HasPrefix(r.message, "page token has expired") {
		t.Errorf("a token an hour and a minute old: %d %s", r.status, r.body)
	}
	if r := q.call(pmdQuery, body(map[string]any{"pageToken": aged(pmquery.PageTokenLife - time.Minute)}), bearer(q.all)...); r.status != http.StatusOK {
		t.Errorf("a token fifty-nine minutes old: %d %s", r.status, r.body)
	}
	// The token says nothing its holder was not served: no name, no
	// key, no address, and only the sort key of the row it stopped at.
	raw, _ := b64url(payload)
	q.leaks("a page token", raw)
	if bytes.Contains(bytes.ToLower(raw), []byte("northfield")) {
		t.Errorf("a page token carries a company: %s", raw)
	}
}

func b64url(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }

// mustToken re-signs a token's cursor under another secret.
func mustToken(t *testing.T, secret []byte, token string) string {
	t.Helper()
	cur, err := pmquery.NewSigner(pmdPageSecret).Open(token)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pmquery.NewSigner(secret).Sign(*cur)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// What a query reads while the data moves: the first page fixes a
// moment, and nothing stored, judged or withdrawn after it is on a
// later page. A response that changed is left out and the caller is
// told; one that arrived is simply not part of the question.
func TestQueryPmReadsAsOfItsFirstPage(t *testing.T) {
	q := newQueryWorld(t)
	body := map[string]any{
		"dataset": "respondents", "scope": "usable", "formVersion": q.form, "limit": 2, "includeTotal": true,
		"select": []string{"user_id", "review_status"}, "orderBy": []any{map[string]any{"col": "submitted_at"}},
	}
	page := func(token string) reply {
		t.Helper()
		b := map[string]any{}
		for k, v := range body {
			b[k] = v
		}
		if token != "" {
			b["pageToken"] = token
		}
		r := q.call(pmdQuery, b, bearer(q.all)...)
		if r.status != http.StatusOK {
			t.Fatalf("page: %d %s", r.status, r.body)
		}
		return r
	}
	first := page("")
	if first.json["totalCount"] != float64(9) || len(ids(first)) != 2 || first.json["warnings"] != nil {
		t.Fatalf("the first page: %s", first.body)
	}
	asOf, hash := first.json["asOf"], first.json["snapshotHash"]
	if at, err := time.Parse(time.RFC3339Nano, asOf.(string)); err != nil || time.Since(at) > time.Minute || time.Since(at) < 0 {
		t.Errorf("asOf %v is not the moment of the first page", asOf)
	}
	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(hash.(string)) {
		t.Errorf("snapshotHash %v", hash)
	}

	// A response arrives. It is not part of this question: not on a
	// later page, not in the total, and no cause for a warning.
	arrived := q.submit(false)
	second := page(first.json["nextPageToken"].(string))
	if second.json["totalCount"] != float64(9) || second.json["asOf"] != asOf || second.json["snapshotHash"] != hash || second.json["warnings"] != nil {
		t.Fatalf("after an arrival, the second page: %s", second.body)
	}

	// One not yet served is judged, and one is withdrawn. Both are gone
	// from the pages left, the hash has moved, and the caller is told
	// on every page from here on, not only the first to notice.
	q.judge(q.ids["ivy"], "hold")
	if ok, err := q.repo.PMWWithdraw(q.ctx, q.ids["hal"], secretNote, q.adminID); err != nil || !ok {
		t.Fatalf("withdraw: %v %v", ok, err)
	}
	third := page(second.json["nextPageToken"].(string))
	fourth := page(third.json["nextPageToken"].(string))
	served := slices.Concat(ids(first), ids(second), ids(third), ids(fourth))
	if slices.Contains(served, q.ids["ivy"]) || slices.Contains(served, q.ids["hal"]) || slices.Contains(served, arrived) {
		t.Errorf("a response that changed, left or arrived after the first page was served: %v", served)
	}
	if len(served) != 7 || len(sorted(served...)) != len(slices.Compact(sorted(served...))) || fourth.json["nextPageToken"] != nil {
		t.Errorf("%d rows over four pages, want the seven that did not change, once each, and no fifth page: %s", len(served), fourth.body)
	}
	for name, r := range map[string]reply{"third": third, "fourth": fourth} {
		warnings, _ := json.Marshal(r.json["warnings"])
		if !strings.Contains(string(warnings), "has changed since this query's first page") {
			t.Errorf("the %s page does not say the pages are no longer one state: %s", name, warnings)
		}
		if r.json["snapshotHash"] == hash || r.json["asOf"] != asOf || r.json["totalCount"] != float64(7) {
			t.Errorf("the %s page: hash %v (first %v), asOf %v, total %v", name, r.json["snapshotHash"], hash, r.json["asOf"], r.json["totalCount"])
		}
	}
	q.leaks("a warning", third.body)

	// Asked again from the start, the question reads today: the arrival
	// and the judged one are there, the withdrawn one is not.
	again, _ := q.ask(q.all, body)
	var now []string
	for _, row := range again {
		now = append(now, row["user_id"].(string))
		if row["user_id"] == q.ids["ivy"] && row["review_status"] != "hold" {
			t.Errorf("ivy asked again: %v", row)
		}
	}
	if len(now) != 9 || !slices.Contains(now, arrived) || !slices.Contains(now, q.ids["ivy"]) || slices.Contains(now, q.ids["hal"]) {
		t.Errorf("asked again: %v", now)
	}

	// A child dataset's rows are held to their respondent's clock: a
	// respondent judged part-way through takes their rows with them.
	tasks := map[string]any{"dataset": "tasks", "scope": "usable", "formVersion": q.form, "limit": 2, "select": []string{"user_id", "task_id"},
		"orderBy": []any{map[string]any{"col": "respondent.submitted_at", "dir": "desc"}}}
	one := q.call(pmdQuery, tasks, bearer(q.all)...)
	q.judge(q.ids["ada"], "hold")
	tasks["pageToken"] = one.json["nextPageToken"]
	rest, _ := q.ask(q.all, tasks)
	for _, row := range rest {
		if row["user_id"] == q.ids["ada"] {
			t.Fatalf("a task of a respondent judged after the first page was served: %v", row)
		}
	}
	if len(rest) == 0 {
		t.Fatal("no later pages to check")
	}
}

// Rows stored within one second of each other: a query takes a time to
// the second, as a row shows it. Sorted by it they tie and fall to the
// row's own order, a page boundary between them loses none, and a
// condition on it treats them alike.
func TestQueryPmPagesRowsStoredWithinOneSecond(t *testing.T) {
	q := newQueryWorld(t)
	var seconds, moments int
	if err := q.pool.QueryRow(q.ctx, `
    SELECT count(DISTINCT date_trunc('second', updated_at)), count(DISTINCT updated_at)
      FROM pmw_respondents WHERE form_version = $1 AND NOT is_synthetic AND review_status <> 'excluded'`, q.form).Scan(&seconds, &moments); err != nil {
		t.Fatal(err)
	}
	if moments != 9 || seconds >= moments {
		t.Fatalf("%d respondents' updated_at fall in %d seconds at %d moments: the seed does not put two in one second", 9, seconds, moments)
	}
	for _, dir := range []string{"asc", "desc"} {
		var want []string
		rows, err := q.pool.Query(q.ctx, `
      SELECT public_id FROM pmw_respondents
       WHERE form_version = $1 AND NOT is_synthetic AND review_status <> 'excluded'
       ORDER BY CASE WHEN $2 = 'asc' THEN date_trunc('second', updated_at) END ASC,
                CASE WHEN $2 = 'desc' THEN date_trunc('second', updated_at) END DESC, public_id`, q.form, dir)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id string
			_ = rows.Scan(&id)
			want = append(want, id)
		}
		rows.Close()
		for _, limit := range []int{1, 2, 500} {
			got, _ := q.ask(q.all, map[string]any{
				"dataset": "respondents", "scope": "usable", "formVersion": q.form, "limit": limit,
				"select": []string{"user_id"}, "orderBy": []any{map[string]any{"col": "updated_at", "dir": dir}},
			})
			var have []string
			for _, row := range got {
				have = append(have, row["user_id"].(string))
			}
			if !slices.Equal(have, want) {
				t.Errorf("by updated_at %s, %d at a time:\n  got  %v\n  want %v", dir, limit, have, want)
			}
		}
	}
	// A condition compares a time as a row shows it, to the second.
	// Take a second that holds more than one of them: "eq" with the
	// time copied from a row finds every row of that second, "gt" none
	// of them, and a fraction of a second in the value changes nothing.
	shown, _ := q.ask(q.all, map[string]any{
		"dataset": "respondents", "scope": "usable", "formVersion": q.form, "select": []string{"user_id", "updated_at"},
	})
	perSecond := map[string][]string{}
	for _, row := range shown {
		at := row["updated_at"].(string)
		if !regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$`).MatchString(at) {
			t.Fatalf("a row's updated_at is not to the second: %q", at)
		}
		perSecond[at] = append(perSecond[at], row["user_id"].(string))
	}
	var busy string
	for at, ids := range perSecond {
		if len(ids) > 1 {
			busy = at
		}
	}
	if busy == "" {
		t.Fatal("no second holds two respondents: nothing to tell a second from a microsecond")
	}
	who := func(op string, value any) []string {
		t.Helper()
		rows, _ := q.ask(q.all, map[string]any{
			"dataset": "respondents", "scope": "usable", "formVersion": q.form, "select": []string{"user_id"},
			"where": map[string]any{"col": "updated_at", "op": op, "value": value},
		})
		var out []string
		for _, row := range rows {
			out = append(out, row["user_id"].(string))
		}
		return sorted(out...)
	}
	var later, same, earlier []string
	for at, ids := range perSecond {
		switch {
		case at > busy:
			later = append(later, ids...)
		case at == busy:
			same = append(same, ids...)
		default:
			earlier = append(earlier, ids...)
		}
	}
	fraction := strings.TrimSuffix(busy, "Z") + ".999999Z"
	for name, tc := range map[string]struct {
		got, want []string
	}{
		"eq the second":                 {who("eq", busy), same},
		"eq with a fraction":            {who("eq", fraction), same},
		"in":                            {who("in", []any{busy}), same},
		"ne":                            {who("ne", busy), append(slices.Clone(earlier), later...)},
		"gt":                            {who("gt", busy), later},
		"gt with a fraction":            {who("gt", fraction), later},
		"gte":                           {who("gte", busy), append(slices.Clone(same), later...)},
		"gte with a fraction":           {who("gte", fraction), append(slices.Clone(same), later...)},
		"lt":                            {who("lt", busy), earlier},
		"lte":                           {who("lte", busy), append(slices.Clone(earlier), same...)},
		"between the second and itself": {who("between", []any{busy, fraction}), same},
	} {
		if !slices.Equal(tc.got, sorted(tc.want...)) {
			t.Errorf("updated_at %s %s: %v, want %v", name, busy, tc.got, sorted(tc.want...))
		}
	}
}

// A query ends on its last row. A last page that happens to be full
// carries no token for an empty page after it.
func TestQueryPmEndsOnTheLastRow(t *testing.T) {
	q := newQueryWorld(t)
	for _, tc := range []struct{ limit, pages int }{{1, 9}, {3, 3}, {4, 3}, {9, 1}, {10, 1}, {500, 1}} {
		body := map[string]any{"dataset": "respondents", "scope": "usable", "formVersion": q.form, "limit": tc.limit, "select": []string{"user_id"}}
		pages, rows := 0, 0
		for {
			r := q.call(pmdQuery, body, bearer(q.all)...)
			if r.status != http.StatusOK {
				t.Fatalf("limit %d: %d %s", tc.limit, r.status, r.body)
			}
			pages++
			n := len(anyList(r.json["rows"]))
			rows += n
			if n == 0 {
				t.Errorf("limit %d: page %d is empty", tc.limit, pages)
			}
			token, _ := r.json["nextPageToken"].(string)
			if token == "" || pages > 20 {
				break
			}
			body["pageToken"] = token
		}
		if pages != tc.pages || rows != 9 {
			t.Errorf("limit %d: %d rows over %d pages, want 9 over %d", tc.limit, rows, pages, tc.pages)
		}
	}
}

// One audit row per query: which token, what dataset and scope, a name
// for the question and the columns it read. Never a value from a
// condition, which can be a respondent's own words.
func TestQueryPmLeavesAnAuditRowThatHoldsNoValues(t *testing.T) {
	q := newQueryWorld(t)
	const term = "zzsecretsearchterm"
	ask := map[string]any{
		"dataset": "tasks", "scope": "usable", "formVersion": q.form, "limit": 4, "includeTotal": true,
		"select": []string{"user_id", "task_id", "respondent.years_pm"},
		"where": map[string]any{"or": []any{
			map[string]any{"col": "note", "op": "contains", "value": term},
			map[string]any{"col": "pain", "op": "gte", "value": 3},
			map[string]any{"col": "respondent.notes", "op": "eq", "value": term + " in full"},
		}},
		"orderBy": []any{map[string]any{"col": "hours", "dir": "desc"}},
	}
	first := q.call(pmdQuery, ask, bearer(q.plain)...)
	if first.status != http.StatusOK {
		t.Fatalf("%d %s", first.status, first.body)
	}
	ask["pageToken"] = first.json["nextPageToken"]
	q.call(pmdQuery, ask, bearer(q.plain)...)
	q.call(pmdQuery, map[string]any{"dataset": "tasks", "where": map[string]any{"col": term, "op": "eq", "value": term}}, bearer(q.plain)...)
	q.call(pmdQuery, map[string]any{"dataset": "tasks", "where": map[string]any{"col": "company_name", "op": "eq", "value": term}}, bearer(q.plain)...)

	rows, err := q.pool.Query(q.ctx, `SELECT payload_json::text FROM audit_log WHERE actor_service_token = $1 AND action = $2 ORDER BY id`, q.plainID, pmdQuery)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var payloads []map[string]any
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(text, term) || strings.Contains(text, "pmw_") {
			t.Errorf("an audit row holds a condition's value or an id: %s", text)
		}
		var p map[string]any
		_ = json.Unmarshal([]byte(text), &p)
		payloads = append(payloads, p)
	}
	if len(payloads) != 4 {
		t.Fatalf("%d audit rows, want one per call: %v", len(payloads), payloads)
	}
	ok1, ok2, bad, denied := payloads[0], payloads[1], payloads[2], payloads[3]
	cols, _ := json.Marshal(ok1["columns"])
	if ok1["outcome"] != "ok" || ok1["dataset"] != "tasks" || ok1["scope"] != "usable" || ok1["row_count"] != float64(4) ||
		ok1["limit"] != float64(4) || ok1["include_total"] != true || ok1["form_version"] != q.form ||
		string(cols) != `["user_id","task_id","respondent.years_pm","note","pain","respondent.notes","form_version","hours"]` {
		t.Errorf("the first page's row: %v", ok1)
	}
	hash, _ := ok1["query_hash"].(string)
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(hash) || ok2["query_hash"] != hash {
		t.Errorf("the question's name: %q on the first page, %v on the second", hash, ok2["query_hash"])
	}
	// A question that was never understood has no name and no columns:
	// what it called a column is the caller's word, and is not kept.
	if bad["outcome"] != "invalid_argument" || bad["query_hash"] != nil || bad["columns"] != nil {
		t.Errorf("the refused query's row: %v", bad)
	}
	if denied["outcome"] != "permission_denied" || denied["query_hash"] != nil || denied["columns"] != nil {
		t.Errorf("the denied query's row: %v", denied)
	}
}

// A statement that runs past its time is stopped and the caller told to
// narrow the question. The table is locked from another connection, so
// the page's statement waits until the limit stops it.
func TestQueryPmStopsAStatementThatRunsTooLong(t *testing.T) {
	cfg := qBudget
	cfg.QueryTimeout = 150 * time.Millisecond
	w := newPmdWorld(t, cfg)
	w.submit(false)
	_, token := w.token(servicetoken.ScopeCurated, servicetoken.ScopeUsable)

	tx, err := w.pool.Begin(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(w.ctx) }()
	// The session holding the lock is ended by the database after five
	// idle seconds, so a query that is not stopped comes back late and
	// fails this test, and does not hang it.
	if _, err := tx.Exec(w.ctx, `SET LOCAL idle_in_transaction_session_timeout = '5s'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(w.ctx, `LOCK TABLE pmw_respondents IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	r := w.call(pmdQuery, map[string]any{"dataset": "respondents", "scope": "usable"}, bearer(token)...)
	took := time.Since(began)
	_ = tx.Rollback(w.ctx)
	if r.status != http.StatusTooManyRequests || r.code != "resource_exhausted" || r.message != "query too expensive; narrow it" {
		t.Fatalf("%d %s, want 429 resource_exhausted", r.status, r.body)
	}
	if took < 100*time.Millisecond || took > 3*time.Second {
		t.Errorf("stopped after %s, want about the 150ms limit", took)
	}
	// And with the lock gone, the same question is answered.
	if r := w.call(pmdQuery, map[string]any{"dataset": "respondents", "scope": "usable", "formVersion": w.form}, bearer(token)...); r.status != http.StatusOK || r.json["rowCount"] != float64(1) {
		t.Errorf("after the lock: %d %s", r.status, r.body)
	}
}

// The manifest says which codebook describes the datasets and what a
// query is held to.
func TestTheManifestSaysWhatAQueryIsHeldTo(t *testing.T) {
	w := newPmdWorld(t, handlers.ServiceAuthConfig{Enabled: true, PerMinute: 60, ExportsPerMinute: 10})
	_, token := w.token(servicetoken.ScopeCurated)
	r := w.call(pmdManifest, map[string]any{}, bearer(token)...)
	if r.status != http.StatusOK || r.json["codebookVersion"] != "pmw-codebook-2" {
		t.Fatalf("%d codebookVersion %v", r.status, r.json["codebookVersion"])
	}
	limits, _ := r.json["limits"].(map[string]any)
	for name, want := range map[string]float64{
		"maxSelectColumns": 60, "maxConditions": 50, "maxConditionDepth": 4, "maxInValues": 200,
		"maxOrderKeys": 6, "maxQueryMillis": 2000, "pageTokenSeconds": 3600,
		"defaultPageSize": 100, "maxPageSize": 500,
	} {
		if limits[name] != want {
			t.Errorf("limits.%s = %v, want %v", name, limits[name], want)
		}
	}
}
