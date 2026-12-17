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
	everyOp = operators
	textOps = []string{"eq", "ne", "in", "nin", "is_null", "not_null", "contains", "starts_with"}
	enumOps = []string{"eq", "ne", "in", "nin", "is_null", "not_null", "starts_with"}
	sizeOps = []string{"eq", "ne", "in", "nin", "is_null", "not_null", "lt", "lte", "gt", "gte", "between", "starts_with"}
	numOps  = []string{"eq", "ne", "in", "nin", "is_null", "not_null", "lt", "lte", "gt", "gte", "between"}
	boolOps = []string{"eq", "ne", "in", "nin", "is_null", "not_null"}
)

const companyScope = "pmw.read.company"

func testSchema(t *testing.T) *Schema {
	t.Helper()
	s := &Schema{Parent: "respondents", Datasets: map[string]*Dataset{
		"respondents": {
			Name: "respondents", View: "v_pmw_respondents", Key: []string{"user_id"},
			Columns: []Column{
				{Name: "user_id", Type: TypeString, Operators: textOps},
				{Name: "submitted_at", Type: TypeTime, Operators: numOps},
				{Name: "form_version", Type: TypeEnum, Operators: enumOps, Allowed: []string{"v1", "v2"}},
				{Name: "role", Type: TypeEnum, Operators: enumOps, Allowed: []string{"Project manager", "Estimator"}},
				{Name: "firm_size", Type: TypeEnum, Operators: sizeOps,
					Order: []string{"1-10", "11-50", "51-200"}, Allowed: []string{"1-10", "11-50", "51-200"}},
				{Name: "active_jobs", Type: TypeInt, Operators: numOps},
				{Name: "usable", Type: TypeBool, Operators: boolOps},
				{Name: "notes", Type: TypeString, Operators: textOps},
				{Name: "updated_at", Type: TypeTime, Operators: numOps},
				{Name: "company_key", Type: TypeString, Operators: textOps, Needs: companyScope},
			},
		},
		"tasks": {
			Name: "tasks", View: "v_pmw_tasks", Key: []string{"user_id", "position", "task_id"},
			Columns: []Column{
				{Name: "user_id", Type: TypeString, Operators: textOps},
				{Name: "form_version", Type: TypeEnum, Operators: enumOps, Allowed: []string{"v1", "v2"}},
				{Name: "task_id", Type: TypeString, Operators: textOps},
				{Name: "position", Type: TypeInt, Operators: numOps},
				{Name: "pain", Type: TypeInt, Operators: numOps, Allowed: []string{"1", "2", "3", "4", "5"}},
				{Name: "hours", Type: TypeNumber, Operators: numOps},
				{Name: "note", Type: TypeString, Operators: textOps},
				{Name: "company_key", Type: TypeString, Operators: textOps, Needs: companyScope},
			},
		},
	}}
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	return s
}

func none(string) bool { return false }
func all(string) bool  { return true }

func leaf(col, op string, v any) *Cond { return &Cond{Col: col, Op: op, Value: v, HasValue: true} }
func bare(col, op string) *Cond        { return &Cond{Col: col, Op: op} }

// statements is every statement a plan can write, with a cursor that
// exercises each key.
func statements(t *testing.T, p *Plan) (string, []any) {
	t.Helper()
	after := make([]*string, p.Keys())
	for i := range after {
		if i%2 == 0 {
			v := "0"
			after[i] = &v
		}
	}
	page, args, err := p.Page(time.Unix(0, 0), after, 10)
	if err != nil {
		t.Fatal(err)
	}
	count, _ := p.Count(time.Unix(0, 0))
	return page + "\n" + count, args
}

// The rule the package exists to keep. A marker goes into every place
// a request carries a value; it must come out among the arguments and
// never in the text of a statement.
func TestNoRequestTextReachesTheSQL(t *testing.T) {
	const marker = `zq9'); DROP TABLE pmw_respondents; --`
	s := testSchema(t)
	where := &Cond{And: []*Cond{
		leaf("task_id", "eq", marker),
		leaf("note", "ne", marker),
		leaf("task_id", "in", []any{marker, "D01"}),
		leaf("note", "nin", []any{marker}),
		leaf("note", "contains", marker),
		leaf("task_id", "starts_with", marker),
		leaf("respondent.role", "eq", marker),
		leaf("respondent.notes", "contains", marker),
		{Or: []*Cond{leaf("form_version", "eq", marker), {Not: leaf("respondent.user_id", "eq", marker)}}},
	}}
	p, err := Compile(s, Request{
		Dataset: "tasks", Scope: "curated", Where: where, FormVersion: marker,
		OrderBy: []OrderKey{{Col: "note"}, {Col: "respondent.firm_size", Dir: "desc", Nulls: "first"}},
	}, all)
	if err != nil {
		t.Fatal(err)
	}
	sql, args := statements(t, p)
	if strings.Contains(sql, "zq9") || strings.Contains(sql, "DROP") {
		t.Fatalf("a request's value is in the statement:\n%s", sql)
	}
	held := 0
	for _, a := range args {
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
	// Ten conditions and the form version.
	if held != 11 {
		t.Errorf("the marker is bound %d times, want 11: once per place it was sent", held)
	}

	// The same marker as a column, an operator, a direction: refused,
	// and not written anywhere.
	for name, r := range map[string]Request{
		"select":  {Dataset: "tasks", Scope: "curated", Select: []string{marker}},
		"col":     {Dataset: "tasks", Scope: "curated", Where: leaf(marker, "eq", "x")},
		"parent":  {Dataset: "tasks", Scope: "curated", Where: leaf("respondent."+marker, "eq", "x")},
		"op":      {Dataset: "tasks", Scope: "curated", Where: leaf("note", marker, "x")},
		"order":   {Dataset: "tasks", Scope: "curated", OrderBy: []OrderKey{{Col: marker}}},
		"dir":     {Dataset: "tasks", Scope: "curated", OrderBy: []OrderKey{{Col: "note", Dir: marker}}},
		"nulls":   {Dataset: "tasks", Scope: "curated", OrderBy: []OrderKey{{Col: "note", Nulls: marker}}},
		"dataset": {Dataset: marker, Scope: "curated"},
		"scope":   {Dataset: "tasks", Scope: marker},
	} {
		var refusal *Error
		if _, err := Compile(s, r, all); !errors.As(err, &refusal) || refusal.Denied {
			t.Errorf("the marker as %s: %v, want a refusal", name, err)
		}
	}
}

// Every statement reads a v_pmw_ view and nothing else, in a shape that
// cannot write: one SELECT, no semicolon.
func TestAStatementReadsOnlyTheViews(t *testing.T) {
	s := testSchema(t)
	from := regexp.MustCompile(`(?i)\b(?:from|join)\s+(\S+)`)
	for _, r := range []Request{
		{Dataset: "respondents", Scope: "usable"},
		{Dataset: "tasks", Scope: "test", Select: []string{"task_id", "respondent.role"},
			Where: leaf("pain", "gte", 4.0), OrderBy: []OrderKey{{Col: "respondent.firm_size"}}},
	} {
		p, err := Compile(s, r, all)
		if err != nil {
			t.Fatal(err)
		}
		sql, _ := statements(t, p)
		for _, m := range from.FindAllStringSubmatch(sql, -1) {
			if target := m[1]; target != "(SELECT" && !strings.HasPrefix(target, "v_pmw_") {
				t.Errorf("a statement reads %q:\n%s", target, sql)
			}
		}
		for _, banned := range []string{";", "--", "/*", "INSERT", "UPDATE ", "DELETE", "pmw_contacts", "pmw_review_events", "pmw_withdrawals"} {
			if strings.Contains(sql, banned) {
				t.Errorf("a statement holds %q:\n%s", banned, sql)
			}
		}
		for _, q := range strings.Split(sql, "\n") {
			if !strings.HasPrefix(q, "SELECT ") {
				t.Errorf("a statement that is not a SELECT: %s", q)
			}
		}
	}
	// The scope's filter is on each side of a child's join, and a
	// child's rows are held to the parent's clock.
	p, _ := Compile(s, Request{Dataset: "tasks", Scope: "test"}, all)
	sql, _ := statements(t, p)
	if strings.Count(sql, "WHERE (is_synthetic AND review_status <> 'excluded')") != 4 {
		t.Errorf("the test scope's filter is not on both sides of both statements:\n%s", sql)
	}
	if strings.Count(sql, `r."updated_at" <= $`) != 2 {
		t.Errorf("a child's rows are not held to the respondent's updated_at:\n%s", sql)
	}
}

func TestWhatACompileRefuses(t *testing.T) {
	s := testSchema(t)
	deep := leaf("pain", "eq", 1.0)
	for range MaxDepth + 1 {
		deep = &Cond{Not: deep}
	}
	var many []*Cond
	for range MaxConditions + 1 {
		many = append(many, leaf("pain", "eq", 1.0))
	}
	long := strings.Repeat("x", maxValueChars+1)
	big := make([]any, MaxInValues+1)
	for i := range big {
		big[i] = "x"
	}
	cases := map[string]struct {
		r    Request
		want string
	}{
		"an unknown dataset":           {Request{Dataset: "nope"}, "unknown dataset"},
		"an unknown column":            {Request{Dataset: "tasks", Select: []string{"nope"}}, `unknown column "nope"`},
		"an unknown parent column":     {Request{Dataset: "tasks", Select: []string{"respondent.nope"}}, `unknown column "respondent.nope"`},
		"a child's column on a parent": {Request{Dataset: "respondents", Select: []string{"pain"}}, `unknown column "pain"`},
		"respondent. on respondents":   {Request{Dataset: "respondents", Select: []string{"respondent.role"}}, "name the column itself"},
		"a column selected twice":      {Request{Dataset: "tasks", Select: []string{"pain", "pain"}}, "select names pain twice"},
		"an order named twice":         {Request{Dataset: "tasks", OrderBy: []OrderKey{{Col: "pain"}, {Col: "pain", Dir: "desc"}}}, "order_by names pain twice"},
		"a bad direction":              {Request{Dataset: "tasks", OrderBy: []OrderKey{{Col: "pain", Dir: "up"}}}, "dir is asc or desc"},
		"a bad nulls":                  {Request{Dataset: "tasks", OrderBy: []OrderKey{{Col: "pain", Nulls: "middle"}}}, "nulls is last or first"},
		"too many order keys": {Request{Dataset: "tasks", OrderBy: []OrderKey{
			{Col: "pain"}, {Col: "hours"}, {Col: "note"}, {Col: "task_id"}, {Col: "position"}, {Col: "user_id"}, {Col: "form_version"}}}, "at most 6 keys"},
		"an unknown operator":            {Request{Dataset: "tasks", Where: leaf("pain", "like", 1.0)}, `unknown operator "like"`},
		"an operator the column lacks":   {Request{Dataset: "tasks", Where: leaf("pain", "contains", "x")}, "pain does not take contains"},
		"a comparison on plain text":     {Request{Dataset: "tasks", Where: leaf("note", "gt", "x")}, "note does not take gt"},
		"a string for an int":            {Request{Dataset: "tasks", Where: leaf("pain", "eq", "4")}, "pain is int: a value for it must be a whole number"},
		"a fraction for an int":          {Request{Dataset: "tasks", Where: leaf("pain", "eq", 4.5)}, "must be a whole number"},
		"a string for a number":          {Request{Dataset: "tasks", Where: leaf("hours", "gt", "2")}, "must be a number"},
		"a number for text":              {Request{Dataset: "tasks", Where: leaf("note", "eq", 4.0)}, "must be a string"},
		"a string for a bool":            {Request{Dataset: "respondents", Where: leaf("usable", "eq", "true")}, "must be true or false"},
		"a date that is not a time":      {Request{Dataset: "respondents", Where: leaf("submitted_at", "gt", "2026-12-16")}, "must be a time such as"},
		"an object for a value":          {Request{Dataset: "tasks", Where: leaf("note", "eq", map[string]any{"a": 1})}, "must be a string"},
		"no value":                       {Request{Dataset: "tasks", Where: bare("pain", "eq")}, "needs a value; to ask for rows without one, use is_null"},
		"a null value":                   {Request{Dataset: "tasks", Where: leaf("pain", "eq", nil)}, "use is_null"},
		"a value for is_null":            {Request{Dataset: "tasks", Where: leaf("pain", "is_null", 1.0)}, "is_null takes no value"},
		"in without a list":              {Request{Dataset: "tasks", Where: leaf("pain", "in", 1.0)}, "takes a list of 1 to 200 values"},
		"in with an empty list":          {Request{Dataset: "tasks", Where: leaf("pain", "in", []any{})}, "takes a list of 1 to 200 values"},
		"in with too many":               {Request{Dataset: "tasks", Where: leaf("note", "in", big)}, "takes a list of 1 to 200 values"},
		"in with a wrong type inside":    {Request{Dataset: "tasks", Where: leaf("pain", "in", []any{1.0, "2"})}, "must be a whole number"},
		"between without a pair":         {Request{Dataset: "tasks", Where: leaf("pain", "between", []any{1.0})}, "takes [low, high]"},
		"contains of one character":      {Request{Dataset: "tasks", Where: leaf("note", "contains", "x")}, "takes text of 2 to 100 characters"},
		"starts_with of nothing":         {Request{Dataset: "tasks", Where: leaf("note", "starts_with", "")}, "takes text of 1 to 100 characters"},
		"contains of a number":           {Request{Dataset: "tasks", Where: leaf("note", "contains", 12.0)}, "takes text of 2 to 100 characters"},
		"a value too long":               {Request{Dataset: "tasks", Where: leaf("note", "eq", long)}, "at most 500 characters"},
		"an ordered value with no place": {Request{Dataset: "respondents", Where: leaf("firm_size", "gte", "huge")}, `"huge" is not one of them: 1-10, 11-50, 51-200`},
		"an ordered range with no place": {Request{Dataset: "respondents", Where: leaf("firm_size", "between", []any{"1-10", "huge"})}, "is not one of them"},
		"an empty condition":             {Request{Dataset: "tasks", Where: &Cond{}}, "exactly one of and, or, not, or col with op"},
		"two forms in one condition":     {Request{Dataset: "tasks", Where: &Cond{Col: "pain", Op: "eq", Value: 1.0, HasValue: true, Not: leaf("pain", "eq", 2.0)}}, "exactly one of"},
		"and with or":                    {Request{Dataset: "tasks", Where: &Cond{And: []*Cond{leaf("pain", "eq", 1.0)}, Or: []*Cond{leaf("pain", "eq", 2.0)}}}, "exactly one of"},
		"col without op":                 {Request{Dataset: "tasks", Where: &Cond{Col: "pain"}}, "needs col and op"},
		"op without col":                 {Request{Dataset: "tasks", Where: &Cond{Op: "eq", Value: 1.0, HasValue: true}}, "needs col and op"},
		"a missing child":                {Request{Dataset: "tasks", Where: &Cond{And: []*Cond{nil}}}, "a condition is missing"},
		"nesting too deep":               {Request{Dataset: "tasks", Where: deep}, "nest at most 4 deep"},
		"too many conditions":            {Request{Dataset: "tasks", Where: &Cond{And: many}}, "at most 50 conditions"},
	}
	for name, tc := range cases {
		tc.r.Scope = "curated"
		_, err := Compile(s, tc.r, all)
		var refusal *Error
		if !errors.As(err, &refusal) || refusal.Denied || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v\n  want a refusal saying %q", name, err, tc.want)
		}
	}

	// The limits themselves are allowed: four deep, fifty conditions.
	four := leaf("pain", "eq", 1.0)
	for range MaxDepth {
		four = &Cond{Not: four}
	}
	if _, err := Compile(s, Request{Dataset: "tasks", Scope: "curated", Where: four}, all); err != nil {
		t.Errorf("four deep: %v", err)
	}
	if _, err := Compile(s, Request{Dataset: "tasks", Scope: "curated", Where: &Cond{And: many[:MaxConditions]}}, all); err != nil {
		t.Errorf("fifty conditions: %v", err)
	}
}

// A column that needs a scope is refused by name wherever it is named,
// as permission_denied, and is simply absent from a select left empty.
func TestAColumnThatNeedsAScope(t *testing.T) {
	s := testSchema(t)
	for name, r := range map[string]Request{
		"select":        {Dataset: "tasks", Select: []string{"company_key"}},
		"where":         {Dataset: "tasks", Where: leaf("company_key", "eq", "x")},
		"nested where":  {Dataset: "tasks", Where: &Cond{Or: []*Cond{leaf("pain", "eq", 1.0), {Not: leaf("company_key", "is_null", nil)}}}},
		"order":         {Dataset: "tasks", OrderBy: []OrderKey{{Col: "company_key"}}},
		"parent select": {Dataset: "tasks", Select: []string{"respondent.company_key"}},
		"parent where":  {Dataset: "tasks", Where: leaf("respondent.company_key", "starts_with", "x")},
		"parent order":  {Dataset: "tasks", OrderBy: []OrderKey{{Col: "respondent.company_key"}}},
		"on the parent": {Dataset: "respondents", Select: []string{"company_key"}},
	} {
		r.Scope = "curated"
		_, err := Compile(s, r, none)
		var refusal *Error
		if !errors.As(err, &refusal) || !refusal.Denied || !strings.HasSuffix(err.Error(), "company_key needs "+companyScope) {
			t.Errorf("%s without the scope: %v", name, err)
		}
		if strings.HasPrefix(name, "parent") && !strings.Contains(err.Error(), "column respondent.company_key needs") {
			t.Errorf("%s: the refusal does not name the column as asked: %v", name, err)
		}
		if _, err := Compile(s, r, all); err != nil {
			t.Errorf("%s with the scope: %v", name, err)
		}
	}

	names := func(p *Plan) []string {
		var out []string
		for _, c := range p.Columns {
			out = append(out, c.Name)
		}
		return out
	}
	without, err := Compile(s, Request{Dataset: "tasks", Scope: "curated"}, none)
	if err != nil {
		t.Fatal(err)
	}
	with, _ := Compile(s, Request{Dataset: "tasks", Scope: "curated"}, all)
	if slices.Contains(names(without), "company_key") || !slices.Contains(names(with), "company_key") {
		t.Errorf("an empty select: without the scope %v, with it %v", names(without), names(with))
	}
	sql, _ := statements(t, without)
	if strings.Contains(sql, "company_key") {
		t.Errorf("a token without the scope has the column in its statement:\n%s", sql)
	}
	if len(names(with)) != len(s.Datasets["tasks"].Columns) {
		t.Errorf("an empty select with every scope is %d columns, want the dataset's %d", len(names(with)), len(s.Datasets["tasks"].Columns))
	}
}

func TestThePlanSaysWhatItReturnsAndUsed(t *testing.T) {
	s := testSchema(t)
	p, err := Compile(s, Request{
		Dataset: "tasks", Scope: "curated",
		Select:  []string{"task_id", "pain", "respondent.role", "hours"},
		Where:   &Cond{And: []*Cond{leaf("pain", "gte", 3.0), leaf("respondent.firm_size", "lt", "51-200"), leaf("note", "contains", "rfi")}},
		OrderBy: []OrderKey{{Col: "hours", Dir: "desc"}, {Col: "respondent.role"}},
	}, all)
	if err != nil {
		t.Fatal(err)
	}
	want := []OutColumn{{"task_id", TypeString}, {"pain", TypeInt}, {"respondent.role", TypeEnum}, {"hours", TypeNumber}}
	if !slices.Equal(p.Columns, want) {
		t.Errorf("columns = %v, want %v", p.Columns, want)
	}
	used := []string{"task_id", "pain", "respondent.role", "hours", "respondent.firm_size", "note"}
	if !slices.Equal(p.Used, used) {
		t.Errorf("used = %v, want %v", p.Used, used)
	}
	if p.Keys() != 2+3 {
		t.Errorf("%d sort keys, want the two asked for and the row's three", p.Keys())
	}
	star, _ := Compile(s, Request{Dataset: "tasks", Scope: "curated", FormVersion: "v1"}, all)
	if !slices.Equal(star.Used, []string{"*", "form_version"}) {
		t.Errorf("an empty select with a form version used %v", star.Used)
	}
}

func TestWarningsAreForValuesNoAnswerHolds(t *testing.T) {
	s := testSchema(t)
	p, err := Compile(s, Request{Dataset: "respondents", Scope: "curated", FormVersion: "v9", Where: &Cond{And: []*Cond{
		leaf("role", "eq", "Project Manager"),
		leaf("role", "in", []any{"Estimator", "Foreman"}),
		leaf("role", "ne", ""),
		leaf("notes", "eq", "anything"),
		leaf("role", "eq", "Project Manager"),
	}}}, all)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`"Project Manager" is not a value the codebook lists for role`,
		`"Foreman" is not a value the codebook lists for role`,
		`"v9" is not a value the codebook lists for form_version`,
	}
	if !slices.Equal(p.Warnings, want) {
		t.Errorf("warnings:\n  got  %q\n  want %q", p.Warnings, want)
	}
	tasks, _ := Compile(s, Request{Dataset: "tasks", Scope: "curated", Where: leaf("pain", "in", []any{5.0, 6.0})}, all)
	if !slices.Equal(tasks.Warnings, []string{`"6" is not a value the codebook lists for pain`}) {
		t.Errorf("a number outside the scale: %q", tasks.Warnings)
	}
}

// The hash names the question: defaults spelt out or left out are one
// question, and anything that changes the rows or their order is
// another.
func TestTheHashNamesTheQuestion(t *testing.T) {
	s := testSchema(t)
	hash := func(r Request) string {
		t.Helper()
		r.Dataset, r.Scope = "tasks", "curated"
		p, err := Compile(s, r, all)
		if err != nil {
			t.Fatal(err)
		}
		return p.Hash
	}
	base := Request{Select: []string{"pain"}, Where: leaf("pain", "gte", 3.0), OrderBy: []OrderKey{{Col: "hours"}}}
	spelt := base
	spelt.OrderBy = []OrderKey{{Col: "hours", Dir: "asc", Nulls: "last"}}
	if hash(base) != hash(spelt) {
		t.Error("asc and nulls last spelt out is a different hash from leaving them out")
	}
	if len(hash(base)) != 64 {
		t.Errorf("hash %q is not a SHA-256 in hex", hash(base))
	}
	seen := map[string]string{hash(base): "base"}
	for name, r := range map[string]Request{
		"another column":    {Select: []string{"hours"}, Where: base.Where, OrderBy: base.OrderBy},
		"another value":     {Select: base.Select, Where: leaf("pain", "gte", 4.0), OrderBy: base.OrderBy},
		"another operator":  {Select: base.Select, Where: leaf("pain", "gt", 3.0), OrderBy: base.OrderBy},
		"negated":           {Select: base.Select, Where: &Cond{Not: base.Where}, OrderBy: base.OrderBy},
		"another direction": {Select: base.Select, Where: base.Where, OrderBy: []OrderKey{{Col: "hours", Dir: "desc"}}},
		"nulls first":       {Select: base.Select, Where: base.Where, OrderBy: []OrderKey{{Col: "hours", Nulls: "first"}}},
		"no order":          {Select: base.Select, Where: base.Where},
		"a form version":    {Select: base.Select, Where: base.Where, OrderBy: base.OrderBy, FormVersion: "v1"},
	} {
		h := hash(r)
		if other, dup := seen[h]; dup {
			t.Errorf("%s has the hash of %s", name, other)
		}
		seen[h] = name
	}
	usable := base
	usable.Dataset, usable.Scope = "tasks", "usable"
	p, _ := Compile(s, usable, all)
	if _, dup := seen[p.Hash]; dup {
		t.Error("another scope has the same hash")
	}
}

// Every parameter a statement is handed is used by it, and it uses no
// other: the database refuses a statement with a parameter nothing
// reads ("could not determine data type"), which is how asking for a
// total while sorting by an ordered answer once failed. The order's
// parameters belong to the page and not to the count.
func TestEveryParameterAStatementIsHandedIsUsed(t *testing.T) {
	uses := func(sql string, n int) (missing, extra []int) {
		seen := map[int]bool{}
		for _, m := range regexp.MustCompile(`\$(\d+)`).FindAllStringSubmatch(sql, -1) {
			i, _ := strconv.Atoi(m[1])
			seen[i] = true
			if i > n {
				extra = append(extra, i)
			}
		}
		for i := 1; i <= n; i++ {
			if !seen[i] {
				missing = append(missing, i)
			}
		}
		return missing, extra
	}
	sizes := leaf("firm_size", "gte", "11-50")
	for name, r := range map[string]Request{
		"nothing asked":                     {Dataset: "respondents", Scope: "usable"},
		"an ordered answer sorted":          {Dataset: "respondents", Scope: "usable", OrderBy: []OrderKey{{Col: "firm_size"}}},
		"sorted and filtered by it":         {Dataset: "respondents", Scope: "usable", Where: sizes, OrderBy: []OrderKey{{Col: "firm_size", Dir: "desc"}}},
		"filtered by it, sorted by another": {Dataset: "respondents", Scope: "usable", Where: sizes, OrderBy: []OrderKey{{Col: "role"}, {Col: "active_jobs"}}},
		"the respondent's, from a child": {Dataset: "tasks", Scope: "test", Where: leaf("pain", "in", []any{1.0, 2.0}),
			OrderBy: []OrderKey{{Col: "respondent.firm_size", Nulls: "first"}, {Col: "hours"}}, FormVersion: "v1"},
		"every kind of condition": {Dataset: "tasks", Scope: "curated", Where: &Cond{And: []*Cond{
			leaf("pain", "between", []any{1.0, 3.0}), leaf("note", "contains", "ab"), leaf("note", "starts_with", "a"),
			{Not: leaf("respondent.firm_size", "lt", "51-200")}, bare("hours", "is_null"), leaf("respondent.submitted_at", "gt", "2026-12-16T00:00:00Z"),
		}}, OrderBy: []OrderKey{{Col: "respondent.firm_size"}, {Col: "respondent.submitted_at", Dir: "desc"}, {Col: "note"}}},
	} {
		p, err := Compile(testSchema(t), r, all)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		at := time.Unix(0, 0)
		first, firstArgs, _ := p.Page(at, nil, 10)
		last := "0"
		after := make([]*string, p.Keys())
		for i := range after {
			if i%2 == 0 {
				after[i] = &last
			}
		}
		next, nextArgs, _ := p.Page(at, after, 10)
		count, countArgs := p.Count(at)
		for what, st := range map[string]struct {
			sql  string
			args []any
		}{"the first page": {first, firstArgs}, "a later page": {next, nextArgs}, "the count": {count, countArgs}} {
			if missing, extra := uses(st.sql, len(st.args)); missing != nil || extra != nil {
				t.Errorf("%s, %s: of %d parameters, unused %v and unknown %v\n%s", name, what, len(st.args), missing, extra, st.sql)
			}
		}
		if strings.Contains(count, "ORDER BY") || strings.Contains(count, "LIMIT") {
			t.Errorf("%s: the count is ordered or limited: %s", name, count)
		}
	}
}

// A time is a time to the second wherever a query uses it: the column
// is cut to it in a condition and in the order, the value before it is
// bound, and the page token carries the second and nothing finer.
func TestATimeIsComparedToTheSecond(t *testing.T) {
	at := "2026-12-16T15:04:05.987654Z"
	for _, where := range []*Cond{
		leaf("submitted_at", "eq", at), leaf("submitted_at", "ne", at), leaf("submitted_at", "gt", at),
		leaf("submitted_at", "lte", at), leaf("submitted_at", "in", []any{at}),
		leaf("submitted_at", "between", []any{at, at}),
		leaf("respondent.updated_at", "gte", at),
	} {
		dataset, col := "respondents", `d."submitted_at"`
		if strings.HasPrefix(where.Col, "respondent.") {
			dataset, col = "tasks", `r."updated_at"`
		}
		p, err := Compile(testSchema(t), Request{
			Dataset: dataset, Scope: "usable", Where: where,
			OrderBy: []OrderKey{{Col: where.Col}},
		}, all)
		if err != nil {
			t.Fatalf("%s: %v", where.Op, err)
		}
		if want := "date_trunc('second', " + col + ")"; !strings.Contains(p.where, want) || strings.Count(p.where, col) != strings.Count(p.where, want) {
			t.Errorf("%s: the condition does not compare %s to the second: %s", where.Op, col, p.where)
		}
		if k := p.keys[0]; k.expr != "date_trunc('second', "+col+")" || !strings.Contains(k.text, k.expr) ||
			!strings.Contains(k.text, `HH24:MI:SS"Z"`) || k.cast != "timestamptz" {
			t.Errorf("%s: the order is not by the second, or its token is not: %+v", where.Op, k)
		}
		cut := time.Date(2026, 12, 16, 15, 4, 5, 0, time.UTC)
		found := false
		for _, a := range p.args {
			switch v := a.(type) {
			case time.Time:
				found = found || v.Equal(cut)
				if !v.Equal(cut) {
					t.Errorf("%s: bound %s, want it cut to %s", where.Op, v, cut)
				}
			case []time.Time:
				found = found || (len(v) == 1 && v[0].Equal(cut))
			}
		}
		if !found {
			t.Errorf("%s: no time was bound: %v", where.Op, p.args)
		}
	}
}

func TestASchemaThatCannotBeWrittenSafelyIsRefused(t *testing.T) {
	bad := func(change func(*Schema)) error {
		s := testSchema(t)
		change(s)
		return s.Check()
	}
	for name, change := range map[string]func(*Schema){
		"a column name with a quote":  func(s *Schema) { s.Datasets["tasks"].Columns[0].Name = `x" OR 1=1 --` },
		"a column name in capitals":   func(s *Schema) { s.Datasets["tasks"].Columns[2].Name = "Task" },
		"a repeated column":           func(s *Schema) { s.Datasets["tasks"].Columns[3].Name = "task_id" },
		"a table for a view":          func(s *Schema) { s.Datasets["tasks"].View = "pmw_contacts" },
		"a view with a statement":     func(s *Schema) { s.Datasets["tasks"].View = "v_pmw_tasks; DROP TABLE x" },
		"an unknown type":             func(s *Schema) { s.Datasets["tasks"].Columns[4].Type = "json" },
		"an unknown operator":         func(s *Schema) { s.Datasets["tasks"].Columns[4].Operators = []string{"like"} },
		"an order on a number":        func(s *Schema) { s.Datasets["tasks"].Columns[4].Order = []string{"1"} },
		"a key that is not a column":  func(s *Schema) { s.Datasets["tasks"].Key = []string{"user_id", "nope"} },
		"a key not starting with id":  func(s *Schema) { s.Datasets["tasks"].Key = []string{"position"} },
		"no key":                      func(s *Schema) { s.Datasets["tasks"].Key = nil },
		"no parent":                   func(s *Schema) { s.Parent = "nope" },
		"a parent without updated_at": func(s *Schema) { s.Datasets["respondents"].Columns[8].Name = "changed_at" },
		"a dataset under another name": func(s *Schema) {
			s.Datasets["jobs"] = s.Datasets["tasks"]
		},
	} {
		if err := bad(change); err == nil {
			t.Errorf("%s: the schema was accepted", name)
		}
	}
}
