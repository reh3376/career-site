package pmquery

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

var (
	countOnly = []string{"count"}
	labelFns  = []string{"count", "dist", "mode"}
	numberFns = []string{"count", "sum", "mean", "min", "max", "median", "p25", "p75", "p90", "stddev", "dist"}
	timeFns   = []string{"count", "min", "max"}
)

// groupSchema is testSchema with what a grouped query reads of a
// column: whether it can be grouped by, its measures, and whether it
// is read as rows only.
func groupSchema(t *testing.T) *Schema {
	t.Helper()
	s := &Schema{Parent: "respondents", Datasets: map[string]*Dataset{
		"respondents": {
			Name: "respondents", View: "v_pmw_respondents", Key: []string{"user_id"},
			Columns: []Column{
				{Name: "user_id", Type: TypeString, Operators: textOps, Measures: countOnly, RowsOnly: true},
				{Name: "submitted_at", Type: TypeTime, Operators: numOps, Groupable: true, Measures: timeFns},
				{Name: "form_version", Type: TypeEnum, Operators: enumOps, Allowed: []string{"v1", "v2"}, Groupable: true, Measures: labelFns},
				{Name: "role", Type: TypeEnum, Operators: enumOps, Allowed: []string{"Project manager", "Estimator", "Other"}, Groupable: true, Measures: labelFns, Typed: "Other"},
				{Name: "firm_size", Type: TypeEnum, Operators: sizeOps, Groupable: true, Measures: labelFns,
					Order: []string{"1-10", "11-50", "51-200"}, Allowed: []string{"1-10", "11-50", "51-200"}},
				{Name: "active_jobs", Type: TypeInt, Operators: numOps, Groupable: true, Measures: numberFns},
				{Name: "usable", Type: TypeBool, Operators: boolOps, Groupable: true, Measures: []string{"count", "dist"}},
				{Name: "notes", Type: TypeString, Operators: textOps, Measures: countOnly, FreeText: true, RowsOnly: true},
				{Name: "updated_at", Type: TypeTime, Operators: numOps},
				{Name: "company_group", Type: TypeString, Operators: textOps, Groupable: true, Measures: labelFns, RowsOnly: true},
				{Name: "company_key", Type: TypeString, Operators: textOps, Groupable: true, Measures: labelFns, RowsOnly: true, Needs: companyScope},
			},
		},
		"tasks": {
			Name: "tasks", View: "v_pmw_tasks", Key: []string{"user_id", "position", "task_id"},
			Columns: []Column{
				{Name: "user_id", Type: TypeString, Operators: textOps, Measures: countOnly, RowsOnly: true},
				{Name: "form_version", Type: TypeEnum, Operators: enumOps, Allowed: []string{"v1", "v2"}, Groupable: true, Measures: labelFns},
				{Name: "task_id", Type: TypeString, Operators: textOps, Groupable: true, Measures: labelFns},
				{Name: "position", Type: TypeInt, Operators: numOps, Measures: countOnly},
				{Name: "pain", Type: TypeInt, Operators: numOps, Allowed: []string{"1", "2", "3", "4", "5"}, Groupable: true, Measures: numberFns},
				{Name: "hours", Type: TypeNumber, Operators: numOps, Groupable: true, Measures: numberFns},
				{Name: "note", Type: TypeString, Operators: textOps, Measures: countOnly, FreeText: true, RowsOnly: true},
				{Name: "company_key", Type: TypeString, Operators: textOps, Groupable: true, Measures: labelFns, RowsOnly: true, Needs: companyScope},
			},
		},
	}}
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	return s
}

// every is every statement a plan can write: the first page, a later
// one, the total, and for a grouped plan what was left out.
func every(t *testing.T, p *Plan) map[string]struct {
	sql  string
	args []any
} {
	t.Helper()
	at := time.Unix(0, 0)
	last := "0"
	after := make([]*string, p.Keys())
	for i := range after {
		if i%2 == 0 {
			after[i] = &last
		}
	}
	out := map[string]struct {
		sql  string
		args []any
	}{}
	first, firstArgs, err := p.Page(at, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	next, nextArgs, err := p.Page(at, after, 10)
	if err != nil {
		t.Fatal(err)
	}
	count, countArgs := p.Count(at)
	out["the first page"] = struct {
		sql  string
		args []any
	}{first, firstArgs}
	out["a later page"] = struct {
		sql  string
		args []any
	}{next, nextArgs}
	out["the total"] = struct {
		sql  string
		args []any
	}{count, countArgs}
	if p.Grouped() {
		stats, statsArgs := p.Stats(at)
		out["what was left out"] = struct {
			sql  string
			args []any
		}{stats, statsArgs}
	}
	return out
}

// A grouped query that uses every part of one: a key of each kind, a
// measure of each kind, a where, a having, an order and a limit to a
// group.
func fullGroup() Request {
	return Request{
		Dataset: "tasks", Scope: "usable", FormVersion: "v1", MinGroup: 5,
		Where: &Cond{And: []*Cond{leaf("pain", "gte", 2.0), leaf("respondent.firm_size", "gte", "11-50")}},
		GroupBy: []GroupKey{
			{Col: "respondent.role"}, {Col: "respondent.submitted_at", Bucket: "week"},
			{Col: "hours", Bins: []float64{1, 5, 10}}, {Col: "respondent.firm_size"},
		},
		Measures: []Measure{
			{Fn: "count", As: "rows"}, {Fn: "count_respondents", As: "n"}, {Fn: "share", As: "portion"},
			{Fn: "mean", Col: "pain", As: "mean_pain"}, {Fn: "p90", Col: "hours", As: "long_hours"},
			{Fn: "dist", Col: "task_id", As: "which"}, {Fn: "mode", Col: "respondent.form_version", As: "usual_form"},
			{Fn: "max", Col: "respondent.submitted_at", As: "latest"}, {Fn: "sum", Col: "pain", As: "total_pain"},
			{Fn: "stddev", Col: "hours", As: "spread"},
		},
		Having: &Cond{And: []*Cond{
			leaf("n", "gte", 6.0), leaf("mean_pain", "between", []any{1.0, 4.5}),
			leaf("hours", "in", []any{"1-5", ">=10"}), leaf("usual_form", "eq", "v1"),
			leaf("respondent.firm_size", "lte", "51-200"),
		}},
		OrderBy:       []OrderKey{{Col: "respondent.firm_size", Dir: "desc"}, {Col: "mean_pain"}, {Col: "hours", Nulls: "first"}, {Col: "usual_form"}},
		LimitPerGroup: 3,
	}
}

func refused(t *testing.T, s *Schema, r Request, holds func(string) bool) *Error {
	t.Helper()
	_, err := Compile(s, r, holds)
	var refusal *Error
	if !errors.As(err, &refusal) {
		t.Fatalf("compile gave %v, want a refusal", err)
	}
	return refusal
}

// The rule the package keeps, for a grouped query: nothing a caller
// sent is in the text of a statement. Not a value, and not a measure's
// name, which is the one thing here a caller makes up.
func TestNoRequestTextReachesAGroupedStatement(t *testing.T) {
	const marker = `zq9'); DROP TABLE pmw_respondents; --`
	s := groupSchema(t)
	r := fullGroup()
	r.FormVersion = marker
	r.Where = &Cond{And: []*Cond{leaf("task_id", "eq", marker), leaf("note", "contains", marker), leaf("respondent.role", "in", []any{marker})}}
	for i := range r.Measures {
		r.Measures[i].As = "zq9_" + strconv.Itoa(i)
	}
	r.Having = &Cond{And: []*Cond{leaf("zq9_6", "eq", marker), leaf("respondent.role", "ne", marker), leaf("hours", "eq", marker), leaf("zq9_1", "gte", 6.0)}}
	r.OrderBy = []OrderKey{{Col: "zq9_3"}, {Col: "zq9_6", Dir: "desc"}}
	p, err := Compile(s, r, all)
	if err != nil {
		t.Fatal(err)
	}
	for what, st := range every(t, p) {
		if strings.Contains(st.sql, "zq9") || strings.Contains(st.sql, "DROP") {
			t.Errorf("%s holds what the request sent:\n%s", what, st.sql)
		}
	}
	held := 0
	for _, a := range every(t, p)["the first page"].args {
		switch v := a.(type) {
		case string:
			if v == marker {
				held++
			}
		case []string:
			if slices.Contains(v, marker) {
				held++
			}
		}
	}
	// Three in the where, the form version, three in the having.
	if held != 7 {
		t.Errorf("the marker is bound %d times, want 7: once per place it was sent", held)
	}
	// And the answer's columns carry the names asked for, which is the
	// one place they belong.
	if got := p.Columns[len(r.GroupBy)].Name; got != "zq9_0" {
		t.Errorf("the first measure's column is named %q", got)
	}

	// The marker where a name goes: refused, and not written anywhere.
	n := []Measure{{Fn: "count_respondents", As: "n"}}
	for name, r := range map[string]Request{
		"a group key":      {GroupBy: []GroupKey{{Col: marker}}, Measures: n},
		"a parent's key":   {GroupBy: []GroupKey{{Col: "respondent." + marker}}, Measures: n},
		"a bucket":         {GroupBy: []GroupKey{{Col: "respondent.submitted_at", Bucket: marker}}, Measures: n},
		"a measure":        {GroupBy: []GroupKey{{Col: "pain"}}, Measures: []Measure{{Fn: marker, As: "n"}}},
		"a measure's col":  {GroupBy: []GroupKey{{Col: "pain"}}, Measures: []Measure{{Fn: "mean", Col: marker, As: "n"}}},
		"a measure's name": {GroupBy: []GroupKey{{Col: "pain"}}, Measures: []Measure{{Fn: "count", As: marker}}},
		"a having's col":   {GroupBy: []GroupKey{{Col: "pain"}}, Measures: n, Having: leaf(marker, "eq", 1.0)},
		"an order's col":   {GroupBy: []GroupKey{{Col: "pain"}}, Measures: n, OrderBy: []OrderKey{{Col: marker}}},
		"a partition":      {PartitionBy: []string{marker}, LimitPerGroup: 2, OrderBy: []OrderKey{{Col: "pain"}}},
	} {
		r.Dataset, r.Scope = "tasks", "usable"
		if e := refused(t, s, r, all); e.Denied {
			t.Errorf("the marker as %s is refused as a matter of scope: %v", name, e)
		}
	}
	// A name that would be a statement of its own is not a name.
	for _, as := range []string{"n; DROP", `n"`, "n n", "N", "1n", "", "n-1", "m1) FROM g; --", strings.Repeat("a", 42)} {
		r := Request{Dataset: "tasks", Scope: "usable", GroupBy: []GroupKey{{Col: "pain"}}, Measures: []Measure{{Fn: "count", As: as}}}
		if e := refused(t, s, r, all); !strings.Contains(e.Error(), "a measure's name (as)") {
			t.Errorf("a measure named %q: %v", as, e)
		}
	}
}

// Every grouped statement reads a v_pmw_ view or one of its own steps
// and nothing else, in a shape that cannot write.
func TestAGroupedStatementReadsOnlyTheViews(t *testing.T) {
	s := groupSchema(t)
	from := regexp.MustCompile(`(?i)\b(?:from|join)\s+(\S+)`)
	steps := regexp.MustCompile(`^(b|g|s|h|t|w|q\)?|[df][0-9]+)\)?,?$`)
	parted := Request{Dataset: "tasks", Scope: "test", Select: []string{"task_id", "respondent.role"}, Where: leaf("pain", "gte", 4.0),
		OrderBy: []OrderKey{{Col: "hours", Dir: "desc"}}, PartitionBy: []string{"respondent.role", "task_id"}, LimitPerGroup: 2}
	for name, r := range map[string]Request{"grouped": fullGroup(), "partitioned": parted} {
		p, err := Compile(s, r, all)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for what, st := range every(t, p) {
			// "IS NOT DISTINCT FROM" compares two values and reads nothing.
			for _, m := range from.FindAllStringSubmatch(strings.ReplaceAll(st.sql, "IS NOT DISTINCT FROM", "IS"), -1) {
				target := m[1]
				if target != "(SELECT" && !strings.HasPrefix(target, "v_pmw_") && !steps.MatchString(target) {
					t.Errorf("%s, %s reads %q:\n%s", name, what, target, st.sql)
				}
			}
			for _, banned := range []string{";", "--", "/*", "INSERT", "UPDATE ", "DELETE", "pmw_contacts", "pmw_review_events", "pmw_withdrawals"} {
				if strings.Contains(st.sql, banned) {
					t.Errorf("%s, %s holds %q:\n%s", name, what, banned, st.sql)
				}
			}
			if !strings.HasPrefix(st.sql, "SELECT ") && !strings.HasPrefix(st.sql, "WITH b AS MATERIALIZED (SELECT ") {
				t.Errorf("%s, %s is not a SELECT: %s", name, what, st.sql)
			}
		}
	}
}

// The rule a grouped statement exists to keep, read off its text: the
// groups are cut to the minimum in one place, before anything a caller
// can see or steer, and each later step reads only what that left.
func TestAGroupedStatementDropsSmallGroupsBeforeAnythingReadsThem(t *testing.T) {
	p, err := Compile(groupSchema(t), fullGroup(), all)
	if err != nil {
		t.Fatal(err)
	}
	for _, what := range []string{"the first page", "a later page", "the total"} {
		sql := every(t, p)[what].sql
		at := func(piece string) int {
			t.Helper()
			i := strings.Index(sql, piece)
			if i < 0 {
				t.Fatalf("%s has no %q:\n%s", what, piece, sql)
			}
			return i
		}
		cut := regexp.MustCompile(`FROM g( LEFT JOIN [df][0-9]+ ON \([^)]*\))* WHERE g\.n >= \$[0-9]+::int\)`)
		if len(cut.FindAllString(sql, -1)) != 1 {
			t.Fatalf("%s does not cut the groups to the minimum exactly once:\n%s", what, sql)
		}
		s, h := at(", s AS (SELECT "), at(", h AS (SELECT * FROM s WHERE ")
		if !(s < h) {
			t.Errorf("%s tests the having before the small groups are gone:\n%s", what, sql)
		}
		// After s, nothing reads g or b again: the having, the limit to a
		// group, the order and the page all read what s kept.
		rest := sql[h:]
		if regexp.MustCompile(`\bFROM (g|b)\b`).MatchString(rest) || strings.Contains(rest, "g.") {
			t.Errorf("%s reads the uncut groups after cutting them:\n%s", what, rest)
		}
		// A share's total is of the groups kept. It is written in s, and
		// s reads g through the cut.
		if share := at("sum(g.n) OVER ()"); !(s < share && share < h) {
			t.Errorf("%s works a share out somewhere other than among the groups kept:\n%s", what, sql)
		}
	}
	// What was left out is counted from the groups under the minimum,
	// and returns three numbers and no key: the groups, the respondents
	// in them, and everybody the question matches.
	stats := every(t, p)["what was left out"].sql
	if !regexp.MustCompile(`\) q\) SELECT \(SELECT count\(\*\) FROM \(SELECT DISTINCT g1, g2, g3, g4 FROM w WHERE n < (\$[0-9]+)::int\) q\), \(SELECT count\(DISTINCT u\) FROM w WHERE n < (\$[0-9]+)::int\), \(SELECT count\(DISTINCT u\) FROM b\), \(SELECT count\(\*\) FROM \(SELECT DISTINCT g1, g2, g3, g4 FROM w WHERE NOT \(n < (\$[0-9]+)::int\)\) q\)$`).MatchString(stats) {
		t.Errorf("what was left out is not four counts:\n%s", stats)
	}
	// A group is sized there as it is in a page: by its respondents,
	// each counted once.
	if !strings.Contains(stats, ", w AS (SELECT g1, g2, g3, g4, u, count(*) OVER (PARTITION BY g1, g2, g3, g4) AS n FROM (SELECT DISTINCT g1, g2, g3, g4, u FROM b) q)") {
		t.Errorf("what was left out does not size a group by its respondents:\n%s", stats)
	}
	// The minimum is bound, never written, and is the number compiled
	// with.
	if got := every(t, p)["the total"].args; !slices.Contains(got, any(5)) {
		t.Errorf("the total is not handed the minimum group size: %v", got)
	}
}

// A figure worked out from a column is about the respondents who gave
// the column a value, and they can be fewer than the group. Read off
// the statement: every such figure is given only when at least the
// minimum of the group's respondents have a value, the count of values
// included, and a count of rows, which reads no column, is given as it
// is.
func TestAFigureFromAColumnNeedsEnoughRespondentsWhoGaveIt(t *testing.T) {
	r := Request{Dataset: "tasks", Scope: "usable", MinGroup: 5, GroupBy: []GroupKey{{Col: "respondent.role"}}}
	fns := []string{"count", "sum", "mean", "min", "max", "median", "p25", "p75", "p90", "stddev"}
	r.Measures = []Measure{{Fn: "count", As: "rows"}}
	for _, fn := range fns {
		r.Measures = append(r.Measures, Measure{Fn: fn, Col: "hours", As: "m_" + fn})
	}
	// Ten is the most one query takes, so the count of rows goes alone.
	r.Measures = r.Measures[1:]
	p, err := Compile(groupSchema(t), r, all)
	if err != nil {
		t.Fatal(err)
	}
	for what, st := range every(t, p) {
		if what == "what was left out" {
			continue
		}
		for j := range fns {
			n := strconv.Itoa(j + 1)
			held := regexp.MustCompile(`, CASE WHEN count\(DISTINCT u\) FILTER \(WHERE x` + n + ` IS NOT NULL\) >= (\$[0-9]+)::int THEN [^,]+(, [0-9]+\)::float8)? END AS a` + n + `[, ]`)
			m := held.FindStringSubmatch(st.sql)
			if m == nil {
				t.Fatalf("%s: %s of a column is not held to the respondents who gave it:\n%s", what, fns[j], st.sql)
			}
			// The same parameter the groups are cut with.
			if !strings.Contains(st.sql, "WHERE g.n >= "+m[1]+"::int)") {
				t.Errorf("%s: %s is held to %s, which is not what the groups are cut to:\n%s", what, fns[j], m[1], st.sql)
			}
		}
		if got := strings.Count(st.sql, " AS a"); got != len(fns) {
			t.Errorf("%s holds %d aggregates, want %d", what, got, len(fns))
		}
	}

	r.Measures = []Measure{{Fn: "count", As: "rows"}, {Fn: "count_respondents", As: "n"}}
	p, err = Compile(groupSchema(t), r, all)
	if err != nil {
		t.Fatal(err)
	}
	if sql := every(t, p)["the first page"].sql; !strings.Contains(sql, ", count(*) AS a1 FROM b GROUP BY g1)") || strings.Contains(sql, "FILTER") {
		t.Errorf("a count of rows reads no column and is given as it is:\n%s", sql)
	}
}

// A dist and a mode name a value only when at least the minimum of the
// group's respondents gave it: a value a few gave is left out, name
// and count, and nothing marks where it was.
func TestADistAndAModeNameOnlyValuesEnoughRespondentsGave(t *testing.T) {
	r := Request{Dataset: "tasks", Scope: "usable", MinGroup: 5, GroupBy: []GroupKey{{Col: "respondent.role"}, {Col: "pain"}},
		Measures: []Measure{{Fn: "count_respondents", As: "n"}, {Fn: "dist", Col: "task_id", As: "which"}, {Fn: "mode", Col: "respondent.form_version", As: "usual"}}}
	p, err := Compile(groupSchema(t), r, all)
	if err != nil {
		t.Fatal(err)
	}
	const cells = `FROM (SELECT g1, g2, x%s::text AS v, count(*) AS c FROM b WHERE x%s IS NOT NULL GROUP BY g1, g2, x%s HAVING count(DISTINCT u) >= $K::int) q`
	for what, st := range every(t, p) {
		if what == "what was left out" {
			continue
		}
		k := regexp.MustCompile(`WHERE g\.n >= (\$[0-9]+)::int\)`).FindStringSubmatch(st.sql)
		if k == nil {
			t.Fatalf("%s does not cut its groups:\n%s", what, st.sql)
		}
		of := func(n string) string { return strings.ReplaceAll(strings.ReplaceAll(cells, "%s", n), "$K", k[1]) }
		dist := ", d2 AS (SELECT g1, g2, jsonb_object_agg(v, c) AS a " + of("2") + " GROUP BY g1, g2)"
		mode := ", f3 AS (SELECT DISTINCT ON (g1, g2) g1, g2, v AS a " + of("3") + ` ORDER BY g1, g2, c DESC, v COLLATE "C")`
		for name, piece := range map[string]string{"dist": dist, "mode": mode} {
			if !strings.Contains(st.sql, piece) {
				t.Errorf("%s: the %s is not of values enough respondents gave; want\n%s\nin\n%s", what, name, piece, st.sql)
			}
		}
		for _, banned := range []string{"<k", "mode()", "to_jsonb"} {
			if strings.Contains(st.sql, banned) {
				t.Errorf("%s holds %q:\n%s", what, banned, st.sql)
			}
		}
		for _, join := range []string{
			" LEFT JOIN d2 ON (g.g1 IS NOT DISTINCT FROM d2.g1 AND g.g2 IS NOT DISTINCT FROM d2.g2)",
			" LEFT JOIN f3 ON (g.g1 IS NOT DISTINCT FROM f3.g1 AND g.g2 IS NOT DISTINCT FROM f3.g2)",
		} {
			if !strings.Contains(st.sql, join) {
				t.Errorf("%s does not join each to its own group, missing values and all: no %q in\n%s", what, join, st.sql)
			}
		}
	}
}

// What a respondent typed after choosing a role is free text. A query
// of summaries only reads the role chosen, in every part of it, so no
// condition can feel its way along what was typed and no key, dist or
// mode can hand it back. A query from a token that reads rows reads the
// column as the view has it.
func TestASummariesOnlyRequestReadsTheValueChosenAndNotWhatWasTyped(t *testing.T) {
	s := groupSchema(t)
	bare := regexp.MustCompile(`r\."role"`)
	folded := regexp.MustCompile(`CASE WHEN starts_with\(r\."role", (\$[0-9]+)::text\) THEN (\$[0-9]+)::text ELSE r\."role" END`)
	for name, r := range map[string]Request{
		"a where":       {Dataset: "tasks", GroupBy: []GroupKey{{Col: "pain"}}, Measures: []Measure{{Fn: "count_respondents", As: "n"}}, Where: leaf("respondent.role", "starts_with", "Other: Est")},
		"a nested one":  {Dataset: "tasks", GroupBy: []GroupKey{{Col: "pain"}}, Measures: []Measure{{Fn: "count_respondents", As: "n"}}, Where: &Cond{Or: []*Cond{leaf("pain", "eq", 1.0), {Not: leaf("respondent.role", "eq", "Other: Estimator")}}}},
		"a key":         {Dataset: "tasks", GroupBy: []GroupKey{{Col: "respondent.role"}}, Measures: []Measure{{Fn: "count_respondents", As: "n"}}, Having: leaf("respondent.role", "ne", "Other"), OrderBy: []OrderKey{{Col: "respondent.role"}}},
		"a dist":        {Dataset: "tasks", GroupBy: []GroupKey{{Col: "pain"}}, Measures: []Measure{{Fn: "dist", Col: "respondent.role", As: "roles"}}},
		"a mode":        {Dataset: "tasks", GroupBy: []GroupKey{{Col: "pain"}}, Measures: []Measure{{Fn: "mode", Col: "respondent.role", As: "usual"}}},
		"a count":       {Dataset: "tasks", GroupBy: []GroupKey{{Col: "pain"}}, Measures: []Measure{{Fn: "count", Col: "respondent.role", As: "given"}}},
		"its own table": {Dataset: "respondents", GroupBy: []GroupKey{{Col: "role"}}, Measures: []Measure{{Fn: "dist", Col: "role", As: "roles"}}, Where: leaf("role", "in", []any{"Other", "Estimator"})},
		"all at once": {Dataset: "tasks", GroupBy: []GroupKey{{Col: "respondent.role"}}, Where: leaf("respondent.role", "ne", "Estimator"),
			Measures: []Measure{{Fn: "dist", Col: "respondent.role", As: "roles"}, {Fn: "mode", Col: "respondent.role", As: "usual"}}},
	} {
		r.Scope, r.MinGroup = "curated", 5
		role, fold := bare, folded
		if r.Dataset == "respondents" {
			role = regexp.MustCompile(`d\."role"`)
			fold = regexp.MustCompile(`CASE WHEN starts_with\(d\."role", (\$[0-9]+)::text\) THEN (\$[0-9]+)::text ELSE d\."role" END`)
		}
		r.SummariesOnly = true
		p, err := Compile(s, r, none)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for what, st := range every(t, p) {
			folds := fold.FindAllStringSubmatch(st.sql, -1)
			if len(folds) == 0 {
				t.Errorf("%s, %s: the role is never read as the value chosen:\n%s", name, what, st.sql)
				continue
			}
			// The column twice in each reading of it, and nowhere else.
			if got := len(role.FindAllString(st.sql, -1)); got != 2*len(folds) {
				t.Errorf("%s, %s: the role as typed is read outside the value chosen (%d readings, %d of them folded):\n%s", name, what, got, len(folds), st.sql)
			}
			for _, m := range folds {
				at := func(param string) any {
					n, _ := strconv.Atoi(param[1:])
					return st.args[n-1]
				}
				if at(m[1]) != "Other: " || at(m[2]) != "Other" {
					t.Errorf("%s, %s: a value starting %q is read as %q, want \"Other: \" as \"Other\"", name, what, at(m[1]), at(m[2]))
				}
			}
		}

		// The same question from a token that reads rows.
		r.SummariesOnly = false
		p, err = Compile(s, r, none)
		if err != nil {
			t.Fatalf("%s, reading rows: %v", name, err)
		}
		for what, st := range every(t, p) {
			if fold.MatchString(st.sql) || strings.Contains(st.sql, "CASE WHEN starts_with(") {
				t.Errorf("%s, %s: a token that reads rows is not given the role as the view has it:\n%s", name, what, st.sql)
			}
		}
	}

	// A column with a typed value is a plain enum a summary may read.
	for name, change := range map[string]func(*Column){
		"free text":  func(c *Column) { c.Type = TypeString },
		"rows only":  func(c *Column) { c.RowsOnly = true },
		"an ordered": func(c *Column) { c.Order = c.Allowed },
	} {
		bad := groupSchema(t)
		col := bad.Datasets["respondents"].column("role")
		change(col)
		if err := bad.Check(); err == nil || !strings.Contains(err.Error(), "typed value") {
			t.Errorf("a typed value on %s column: %v", name, err)
		}
	}
}

// The minimum group size has a floor, whatever the server is set to.
func TestTheMinimumGroupSizeHasAFloor(t *testing.T) {
	s := groupSchema(t)
	for asked, want := range map[int]int{0: 3, 1: 3, 2: 3, 3: 3, 5: 5, 12: 12} {
		r := fullGroup()
		r.MinGroup, r.Having = asked, nil
		p, err := Compile(s, r, all)
		if err != nil {
			t.Fatal(err)
		}
		if p.MinGroup() != want {
			t.Errorf("compiled with %d, the plan's minimum is %d, want %d", asked, p.MinGroup(), want)
		}
	}
	rows, _ := Compile(s, Request{Dataset: "tasks", Scope: "usable"}, all)
	if rows.Grouped() || rows.MinGroup() != 0 {
		t.Error("a query of rows says it is grouped")
	}
}

// Every statement of a grouped or partitioned plan uses each parameter
// it is handed and no other. The database refuses one that does not.
func TestEveryParameterAGroupedStatementIsHandedIsUsed(t *testing.T) {
	s := groupSchema(t)
	n := []Measure{{Fn: "count_respondents", As: "n"}}
	bare := fullGroup()
	bare.Where, bare.Having, bare.OrderBy, bare.LimitPerGroup, bare.FormVersion = nil, nil, nil, 0, ""
	noHaving := fullGroup()
	noHaving.Having = nil
	for name, r := range map[string]Request{
		"every part":             fullGroup(),
		"keys and measures only": bare,
		"no having":              noHaving,
		"one key":                {Dataset: "respondents", Scope: "curated", GroupBy: []GroupKey{{Col: "role"}}, Measures: n},
		"bins sorted and tested": {Dataset: "tasks", Scope: "curated", GroupBy: []GroupKey{{Col: "hours", Bins: []float64{2}}}, Measures: n,
			Having: leaf("hours", "ne", "<2"), OrderBy: []OrderKey{{Col: "hours", Dir: "desc"}}},
		"an ordered key sorted": {Dataset: "respondents", Scope: "curated", GroupBy: []GroupKey{{Col: "firm_size"}, {Col: "role"}}, Measures: n,
			OrderBy: []OrderKey{{Col: "firm_size"}}, LimitPerGroup: 1},
		"two dists": {Dataset: "tasks", Scope: "curated", GroupBy: []GroupKey{{Col: "pain"}},
			Measures: []Measure{{Fn: "dist", Col: "task_id", As: "a"}, {Fn: "dist", Col: "respondent.role", As: "b"}}},
		"rows partitioned": {Dataset: "tasks", Scope: "test", Where: leaf("respondent.firm_size", "gte", "11-50"),
			OrderBy: []OrderKey{{Col: "respondent.firm_size"}, {Col: "hours", Dir: "desc"}}, PartitionBy: []string{"respondent.role"}, LimitPerGroup: 2},
	} {
		p, err := Compile(s, r, all)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for what, st := range every(t, p) {
			seen := map[int]bool{}
			for _, m := range regexp.MustCompile(`\$(\d+)`).FindAllStringSubmatch(st.sql, -1) {
				i, _ := strconv.Atoi(m[1])
				seen[i] = true
			}
			for i := 1; i <= len(st.args); i++ {
				if !seen[i] {
					t.Errorf("%s, %s: parameter %d of %d is not used\n%s", name, what, i, len(st.args), st.sql)
				}
			}
			if len(seen) != len(st.args) {
				t.Errorf("%s, %s: %d parameters used and %d handed\n%s", name, what, len(seen), len(st.args), st.sql)
			}
			if what != "the first page" && what != "a later page" && (strings.Contains(st.sql, " LIMIT ") || strings.Contains(st.sql, ") ORDER BY ")) {
				t.Errorf("%s, %s is ordered or limited: %s", name, what, st.sql)
			}
		}
	}
}

func TestCompactHandsAStatementOnlyWhatItUses(t *testing.T) {
	q, args := compact("SELECT $3, $1, $3 WHERE $5 = $1", []any{"a", "b", "c", "d", "e"})
	if q != "SELECT $1, $2, $1 WHERE $3 = $2" || !slices.Equal(args, []any{"c", "a", "e"}) {
		t.Errorf("compact gave %q %v", q, args)
	}
	// More than nine, so that $1 is not taken for the start of $12.
	list := make([]any, 12)
	for i := range list {
		list[i] = i + 1
	}
	q, args = compact("SELECT $12, $1, $11", list)
	if q != "SELECT $1, $2, $3" || !slices.Equal(args, []any{12, 1, 11}) {
		t.Errorf("compact gave %q %v", q, args)
	}
	// One nothing was bound to is left for the database to refuse.
	q, args = compact("SELECT $2, $7, $0", []any{"a", "b"})
	if q != "SELECT $1, $7, $0" || !slices.Equal(args, []any{"b"}) {
		t.Errorf("compact gave %q %v", q, args)
	}
}

// What a token that reads summaries only may ask: a grouped query that
// names no column read as rows only, in any part of it.
func TestASummariesOnlyRequest(t *testing.T) {
	s := groupSchema(t)
	n := []Measure{{Fn: "count_respondents", As: "n"}}
	ok := Request{Dataset: "tasks", Scope: "curated", SummariesOnly: true, GroupBy: []GroupKey{{Col: "respondent.role"}, {Col: "pain"}},
		Measures: []Measure{{Fn: "count_respondents", As: "n"}, {Fn: "mean", Col: "hours", As: "mean_hours"}, {Fn: "dist", Col: "task_id", As: "which"}},
		Where:    leaf("respondent.firm_size", "gte", "11-50"), Having: leaf("mean_hours", "gt", 1.0), OrderBy: []OrderKey{{Col: "n", Dir: "desc"}}}
	if _, err := Compile(s, ok, none); err != nil {
		t.Fatalf("a grouped query of columns anyone may summarise: %v", err)
	}

	denied := func(name string, r Request, says string) {
		t.Helper()
		r.Dataset, r.Scope, r.SummariesOnly = "tasks", "curated", true
		// Holding the company scope would not change it: the token could
		// not have been made with it.
		for _, holds := range []func(string) bool{none, all} {
			e := refused(t, s, r, holds)
			if !e.Denied || !strings.Contains(e.Error(), says) {
				t.Errorf("%s: %v (denied %v), want a refusal of scope saying %q", name, e, e.Denied, says)
			}
		}
	}
	const rows = "is read as rows only, and this token reads summaries only"
	denied("rows", Request{}, "reads summaries only: a query from it names what to group by")
	denied("rows selected", Request{Select: []string{"pain"}}, "reads summaries only")
	denied("rows partitioned", Request{PartitionBy: []string{"pain"}, LimitPerGroup: 1, OrderBy: []OrderKey{{Col: "pain"}}}, "reads summaries only")
	denied("measures with no keys", Request{Measures: n}, "reads summaries only")
	for name, col := range map[string]string{
		"the respondent": "user_id", "free text": "note", "the respondent's free text": "respondent.notes",
		"a company's name": "company_key", "a company's group": "respondent.company_group", "the parent's respondent": "respondent.user_id",
	} {
		denied(name+" in a where", Request{GroupBy: []GroupKey{{Col: "pain"}}, Measures: n, Where: leaf(col, "eq", "x")}, "column "+col+" "+rows)
		denied(name+" in a nested where", Request{GroupBy: []GroupKey{{Col: "pain"}}, Measures: n,
			Where: &Cond{Or: []*Cond{leaf("pain", "eq", 1.0), {Not: bare(col, "is_null")}}}}, "column "+col+" "+rows)
		denied(name+" as a key", Request{GroupBy: []GroupKey{{Col: col}}, Measures: n}, "column "+col+" "+rows)
		denied(name+" in a measure", Request{GroupBy: []GroupKey{{Col: "pain"}}, Measures: []Measure{{Fn: "count", Col: col, As: "c"}}}, "column "+col+" "+rows)
	}

	// A token that reads rows too is held to none of it but the scope a
	// company's name needs.
	both := Request{Dataset: "tasks", Scope: "curated", GroupBy: []GroupKey{{Col: "respondent.company_group"}},
		Measures: []Measure{{Fn: "count", Col: "note", As: "notes"}}, Where: leaf("user_id", "ne", "x")}
	if _, err := Compile(s, both, none); err != nil {
		t.Errorf("a token that reads rows, grouping by the company group: %v", err)
	}
	both.GroupBy = []GroupKey{{Col: "company_key"}}
	if e := refused(t, s, both, none); !e.Denied || !strings.Contains(e.Error(), "column company_key needs "+companyScope) {
		t.Errorf("grouping by a company's name without its scope: %v", e)
	}
	if _, err := Compile(s, both, all); err != nil {
		t.Errorf("grouping by a company's name with its scope: %v", err)
	}
}

// A having may not ask after a group of fewer than the minimum, and
// the minimum it is held to is the plan's own.
func TestAHavingCannotAskAfterSmallGroups(t *testing.T) {
	s := groupSchema(t)
	compile := func(k int, having *Cond) error {
		_, err := Compile(s, Request{Dataset: "tasks", Scope: "curated", MinGroup: k, GroupBy: []GroupKey{{Col: "pain"}},
			Measures: []Measure{{Fn: "count_respondents", As: "n"}, {Fn: "count", As: "rows"}, {Fn: "mean", Col: "hours", As: "mean_hours"}}, Having: having}, all)
		return err
	}
	for name, c := range map[string]struct {
		k      int
		having *Cond
		ok     bool
	}{
		"under the minimum":             {5, leaf("n", "lt", 4.0), false},
		"equal to one":                  {5, leaf("n", "eq", 1.0), false},
		"a list holding one under":      {5, leaf("n", "in", []any{9.0, 4.0}), false},
		"a range from under":            {5, leaf("n", "between", []any{4.0, 9.0}), false},
		"nested under a not":            {5, &Cond{Not: &Cond{Or: []*Cond{leaf("n", "gte", 4.0)}}}, false},
		"under the floor, set lower":    {1, leaf("n", "gte", 2.0), false},
		"the minimum itself":            {5, leaf("n", "gte", 5.0), true},
		"the floor, set lower":          {1, leaf("n", "gte", 3.0), true},
		"a range from the minimum":      {5, leaf("n", "between", []any{5.0, 9.0}), true},
		"whether it has a value":        {5, bare("n", "not_null"), true},
		"a count of rows under":         {5, leaf("rows", "lt", 2.0), true},
		"another measure under":         {5, leaf("mean_hours", "lt", 2.0), true},
		"at a larger minimum, under it": {12, leaf("n", "gte", 11.0), false},
	} {
		err := compile(c.k, c.having)
		if c.ok && err != nil {
			t.Errorf("%s: refused: %v", name, err)
		}
		if !c.ok && (err == nil || !strings.Contains(err.Error(), "no group of fewer than "+strconv.Itoa(max(c.k, MinGroupFloor)))) {
			t.Errorf("%s: %v, want a refusal naming the minimum", name, err)
		}
	}
}

// A grouped query's hash names the question and the minimum it was
// answered under, and a query of rows hashes as it did before there
// were grouped ones.
func TestAGroupedHashNamesTheQuestionAndTheMinimum(t *testing.T) {
	s := groupSchema(t)
	hash := func(r Request) string {
		t.Helper()
		p, err := Compile(s, r, all)
		if err != nil {
			t.Fatal(err)
		}
		return p.Hash
	}
	base := fullGroup()
	seen := map[string]string{hash(base): "base"}
	change := func(name string, f func(r *Request)) {
		t.Helper()
		r := fullGroup()
		f(&r)
		h := hash(r)
		if other, dup := seen[h]; dup {
			t.Errorf("%s has the hash of %s", name, other)
		}
		seen[h] = name
	}
	change("another minimum", func(r *Request) { r.MinGroup = 6 })
	change("another key", func(r *Request) { r.GroupBy[0].Col = "respondent.form_version" })
	change("another bucket", func(r *Request) { r.GroupBy[1].Bucket = "month" })
	change("other bins", func(r *Request) {
		r.GroupBy = slices.Clone(r.GroupBy)
		r.GroupBy[2].Bins = []float64{1, 5, 11}
		r.Having = nil
	})
	change("another measure", func(r *Request) { r.Measures = slices.Clone(r.Measures); r.Measures[3].Fn = "median" })
	change("another having", func(r *Request) { r.Having = leaf("n", "gte", 7.0) })
	change("no having", func(r *Request) { r.Having = nil })
	change("another limit to a group", func(r *Request) { r.LimitPerGroup = 2 })
	change("no limit to a group", func(r *Request) { r.LimitPerGroup = 0 })

	// The floor is the minimum, so a setting under it is the same
	// question as the floor.
	low, floor := fullGroup(), fullGroup()
	low.MinGroup, floor.MinGroup, low.Having, floor.Having = 1, 3, nil, nil
	if hash(low) != hash(floor) {
		t.Error("a minimum under the floor hashes apart from the floor")
	}

	// A query of rows: the same hash whatever the server's minimum, and
	// the hash it had in the release before grouped queries.
	rows := Request{Dataset: "tasks", Scope: "curated", Select: []string{"pain"}, Where: leaf("pain", "gte", 3.0), OrderBy: []OrderKey{{Col: "hours"}}}
	with := rows
	with.MinGroup = 5
	if hash(rows) != hash(with) {
		t.Error("the minimum group size is part of the hash of a query of rows")
	}
	const before = "3a167888c635f4927f8b1b1db0f01c773b40344b17a28973dc27c7a5ff78dbd9"
	if got := hash(rows); got != before {
		t.Errorf("a query of rows hashes to %s, and hashed to %s before grouped queries: page tokens out in the world would stop working", got, before)
	}
	parted := rows
	parted.PartitionBy, parted.LimitPerGroup = []string{"respondent.role"}, 2
	if hash(parted) == hash(rows) {
		t.Error("a partition is not part of the hash")
	}
}

// What a grouped plan says it returns: a column for each key and each
// measure, in the order asked, each of the type the answer carries.
func TestAGroupedPlanSaysWhatItReturns(t *testing.T) {
	p, err := Compile(groupSchema(t), fullGroup(), all)
	if err != nil {
		t.Fatal(err)
	}
	want := []OutColumn{
		{Name: "respondent.role", Type: TypeEnum}, {Name: "respondent.submitted_at", Type: TypeTime},
		{Name: "hours", Type: TypeString}, {Name: "respondent.firm_size", Type: TypeEnum},
		{Name: "rows", Type: TypeInt}, {Name: "n", Type: TypeInt}, {Name: "portion", Type: TypeNumber},
		{Name: "mean_pain", Type: TypeNumber}, {Name: "long_hours", Type: TypeNumber}, {Name: "which", Type: TypeObject},
		{Name: "usual_form", Type: TypeEnum}, {Name: "latest", Type: TypeTime}, {Name: "total_pain", Type: TypeInt},
		{Name: "spread", Type: TypeNumber},
	}
	if !slices.Equal(p.Columns, want) {
		t.Errorf("columns\n got %v\nwant %v", p.Columns, want)
	}
	// The order asked for, then every group key: no two groups tie.
	if p.Keys() != 4+4 {
		t.Errorf("the plan sorts by %d keys, want the four asked for and the four group keys", p.Keys())
	}
	// The columns the query read, by name, for the audit row: each once,
	// and no measure's name among them.
	for _, name := range []string{"pain", "hours", "task_id", "respondent.role", "respondent.submitted_at", "respondent.firm_size", "respondent.form_version"} {
		if !slices.Contains(p.Used, name) {
			t.Errorf("the plan does not say it used %s: %v", name, p.Used)
		}
	}
	for _, name := range p.Used {
		if strings.HasPrefix(name, "mean_") || name == "n" || name == "portion" || name == "which" {
			t.Errorf("the plan says it used %s, which is a measure's name: %v", name, p.Used)
		}
	}
}

// A bucket is cut in UTC, whatever zone the server or its session
// keeps. The test database keeps UTC, where the two cannot be told
// apart by an answer, so this reads the statement.
func TestABucketIsCutInUTC(t *testing.T) {
	s := groupSchema(t)
	for _, bucket := range buckets {
		r := Request{Dataset: "tasks", Scope: "curated", MinGroup: 5,
			GroupBy:  []GroupKey{{Col: "respondent.submitted_at", Bucket: bucket}},
			Measures: []Measure{{Fn: "count_respondents", As: "n"}}}
		p, err := Compile(s, r, all)
		if err != nil {
			t.Fatalf("%s: %v", bucket, err)
		}
		cut := regexp.MustCompile(`date_trunc\('` + bucket + `', [^()]+, 'UTC'\)`)
		for name, st := range every(t, p) {
			if n := strings.Count(st.sql, "date_trunc("); n != 1 || !cut.MatchString(st.sql) {
				t.Errorf("%s, %s: %d date_trunc, and none of it cut in UTC:\n%s", bucket, name, n, st.sql)
			}
		}
	}
}
