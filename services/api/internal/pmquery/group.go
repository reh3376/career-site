package pmquery

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A grouped query (FR-PMD-19, FR-PMD-20, ADR 0037): one row per group
// of rows, holding what was worked out for the group and never a row
// of the dataset.
//
// The rule this file exists to keep is that an answer says nothing
// about fewer than k respondents, k being the minimum group size. It
// is kept in the statement, not after it, so there is no step in which
// a small group's figures exist and wait to be removed:
//
//	b  the rows the question matches, as of its moment
//	g  b grouped: each group's keys, its respondents, its aggregates
//	s  the groups of g holding at least k respondents
//	h  the groups of s the having keeps
//
// and everything a caller can see or steer comes from s or after it.
// A group under k is not in s. So it has no row in the answer, its
// keys included; nothing sorts by it, no having can test it, and it is
// in no share's total. Its keys are left out with its figures because
// a key is an answer: "role X, firm size Y, marked this task remove"
// is a fact about somebody even with every number beside it blanked.
//
// The same rule is kept inside a group that is shown. A figure worked
// out from a column is about the respondents who gave the column a
// value, who can be fewer than the group: it is NULL unless at least k
// of them did. A dist or a mode names a value only when at least k of
// the group's respondents gave it.
//
// What is left of the small groups is a count of how many there were
// (Stats), and that is a figure about the respondents in them: it is
// told only when they number at least k between them. So one group of
// a few left out, and none, read the same. The handler tells it to a
// token that reads rows and never to one that reads summaries only: a
// key's possible values are a short list, and a count of the ones not
// shown would say which of them a few respondents hold. For the same
// reason that token is told "too few" whenever no group holds k: an
// empty answer that is not "too few" says small groups exist.

// GroupKey is one key of a group_by: a column as it stands, a time cut
// to a bucket, or a number sorted into bins.
type GroupKey struct {
	Col string `json:"col"`
	// Bucket is day, week, month or quarter, for a time.
	Bucket string `json:"bucket,omitempty"`
	// Bins are a number's bin edges, rising.
	Bins []float64 `json:"bins,omitempty"`
}

// Measure is one thing to work out for each group.
type Measure struct {
	Fn  string `json:"fn"`
	Col string `json:"col,omitempty"`
	As  string `json:"as"`
}

// The measures a grouped query can ask for.
var measureFns = []string{
	"count", "count_respondents", "sum", "mean", "min", "max",
	"median", "p25", "p75", "p90", "stddev", "share", "dist", "mode",
}

var percentiles = map[string]string{"median": "0.5", "p25": "0.25", "p75": "0.75", "p90": "0.9"}

var buckets = []string{"day", "week", "month", "quarter"}

var aliasRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)

// What a having may ask of a measure, by what the measure is.
var (
	numberOps = []string{"eq", "ne", "in", "nin", "lt", "lte", "gt", "gte", "between", "is_null", "not_null"}
	labelOps  = []string{"eq", "ne", "in", "nin", "is_null", "not_null"}
)

// minGroup is the minimum group size a query is compiled with.
func minGroup(k int) int { return max(k, MinGroupFloor) }

// grouping is a grouped query's statement, in the pieces its three
// statements (a page, the total, what was left out) are put together
// from. Aliases are made here, g1.. for group keys, x1.. for what a
// measure reads, a1.. for aggregates and m1.. for measures: no name a
// caller chose is in the statement.
type grouping struct {
	k     int
	nkeys int
	// base is b's columns after the respondent: each group key, then
	// each column a measure reads.
	base []string
	// aggs is g's columns after its keys and its respondents.
	aggs []agg
	// dists and modes are the measures, counted from one, that are a
	// dist or a mode. Each is worked out apart (a count for every value
	// is a grouping of its own) and joined to its group.
	dists, modes []int
	// cols is s's columns after its keys and its respondents: the
	// measures.
	cols   []string
	having string
	// outs is the answer's columns, as the last SELECT writes them.
	outs []string
}

// agg is one aggregate of g: its alias, what works it out, and the
// column it is worked out from (x1..), empty for one that reads none.
type agg struct{ as, expr, of string }

// Grouped reports whether the plan answers with groups, not rows.
func (p *Plan) Grouped() bool { return p.grp != nil }

// MinGroup is the minimum group size a grouped plan was compiled with.
func (p *Plan) MinGroup() int {
	if p.grp == nil {
		return 0
	}
	return p.grp.k
}

// keyed is a group key, resolved.
type keyed struct {
	// name and typ are the answer's column; expr is what b groups by,
	// and show what the last SELECT returns for it.
	name, typ, expr, show string
	// cond is the key as a having tests it and sort as an order sorts
	// by it. They differ for bins, tested by label and sorted by place.
	cond, sort ref
	// tie is the key itself as the order's last resort.
	tie sortKey
}

// group compiles a grouped query into p.
func (c *compiler) group(p *Plan, r Request) error {
	switch {
	case len(r.GroupBy) > MaxGroupKeys:
		return invalid("group_by holds at most %d keys", MaxGroupKeys)
	case len(r.Select) > 0:
		return invalid("select is for a query of rows; a grouped query's columns are its group keys and its measures")
	case len(r.PartitionBy) > 0:
		return invalid("partition_by is for a query of rows; with group_by, limit_per_group keeps the first groups of each value of the first group key")
	case len(r.Measures) == 0:
		return invalid("a grouped query needs measures: what to work out for each group")
	case len(r.Measures) > MaxMeasures:
		return invalid("a grouped query takes at most %d measures", MaxMeasures)
	case r.LimitPerGroup < 0 || r.LimitPerGroup > MaxLimitPerGroup:
		return invalid("limit_per_group is 1 to %d", MaxLimitPerGroup)
	case r.LimitPerGroup > 0 && len(r.OrderBy) == 0:
		return invalid("limit_per_group keeps the first groups in order_by's order, so it needs an order_by")
	}
	g := &grouping{k: minGroup(r.MinGroup), nkeys: len(r.GroupBy)}
	p.grp, p.perGroup = g, r.LimitPerGroup

	var err error
	if p.where, err = c.conditions(r); err != nil {
		return err
	}
	p.whereArgs = len(c.args)

	// What a having and an order may name: the answer's own columns.
	conds, sorts := map[string]ref{}, map[string]ref{}
	var ties []sortKey
	for i, k := range r.GroupBy {
		alias := "g" + strconv.Itoa(i+1)
		key, err := c.groupKey(k, alias)
		if err != nil {
			return err
		}
		if _, twice := conds[key.name]; twice {
			return invalid("group_by names %s twice", key.name)
		}
		g.base = append(g.base, key.expr+" AS "+alias)
		g.outs = append(g.outs, key.show)
		p.Columns = append(p.Columns, OutColumn{Name: key.name, Type: key.typ})
		conds[key.name], sorts[key.name] = key.cond, key.sort
		ties = append(ties, key.tie)
	}
	if r.LimitPerGroup > 0 && g.nkeys == 1 {
		c.warn("limit_per_group keeps the first groups of each value of the first group key; with one group key there is one group to each, so it leaves nothing out")
	}

	for j, m := range r.Measures {
		col, err := c.measure(g, m, j+1)
		if err != nil {
			return err
		}
		if _, taken := conds[m.As]; taken {
			return invalid("two columns of the answer would be named %s; a measure needs a name of its own", m.As)
		}
		alias := "m" + strconv.Itoa(j+1)
		g.outs = append(g.outs, alias)
		p.Columns = append(p.Columns, OutColumn{Name: m.As, Type: col.Type})
		rf := ref{name: m.As, col: col, sql: alias}
		conds[m.As], sorts[m.As] = rf, rf
	}

	if r.Having != nil {
		c.out = conds
		g.having, err = c.cond(r.Having, 1)
		c.out = nil
		if err != nil {
			return err
		}
	}
	c.out = sorts
	keys, err := c.order(r.OrderBy)
	c.out = nil
	if err != nil {
		return err
	}
	// Every group key after whatever was asked for. No two groups share
	// all their keys, so no two compare equal and a page boundary never
	// falls between twins.
	p.keys = append(keys, ties...)
	return nil
}

// groupKey resolves one key of a group_by. alias is the name its value
// has from b onward.
func (c *compiler) groupKey(k GroupKey, alias string) (keyed, error) {
	rf, err := c.resolve(k.Col)
	if err != nil {
		return keyed{}, err
	}
	col := rf.col
	switch {
	case col.FreeText:
		return keyed{}, invalid("%s is free text, and a grouped query cannot group by what a respondent typed", rf.name)
	case !col.Groupable:
		return keyed{}, invalid("%s cannot be grouped by: a group of it would be one respondent", rf.name)
	case k.Bucket != "" && len(k.Bins) > 0:
		return keyed{}, invalid("a group key takes bucket or bins, never both")
	}

	switch {
	case col.Type == TypeTime:
		if len(k.Bins) > 0 || !slices.Contains(buckets, k.Bucket) {
			return keyed{}, invalid("%s is a time, and is grouped by a bucket: %s", rf.name, strings.Join(buckets, ", "))
		}
		// The bucket's first moment, in UTC whatever the server's zone
		// is. A week starts on Monday.
		out := ref{name: rf.name, sql: alias, col: &Column{Name: col.Name, Type: TypeTime, Operators: col.Operators}}
		return keyed{
			name: rf.name, typ: TypeTime, show: alias, cond: out, sort: out,
			expr: "date_trunc('" + k.Bucket + "', " + rf.sql + ", 'UTC')",
			tie: sortKey{expr: alias, cast: "timestamptz",
				text: "to_char(" + alias + ` AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')`},
		}, nil

	case k.Bucket != "":
		return keyed{}, invalid("bucket is for a time, and %s is %s", rf.name, col.Type)

	case len(k.Bins) > 0:
		if col.Type != TypeInt && col.Type != TypeNumber {
			return keyed{}, invalid("bins are for a number, and %s is %s", rf.name, col.Type)
		}
		labels, err := binLabels(rf.name, k.Bins)
		if err != nil {
			return keyed{}, err
		}
		// A value's bin is its place among the edges: 0 under the first,
		// and one more for each edge it has reached. Grouped and sorted
		// by that place, shown and tested by its label.
		label := "(" + c.arg(labels) + "::text[])[" + alias + " + 1]"
		return keyed{
			name: rf.name, typ: TypeString, show: label,
			expr: "width_bucket(" + rf.sql + "::float8, " + c.arg(k.Bins) + "::float8[])",
			cond: ref{name: rf.name, sql: label, col: &Column{Name: col.Name, Type: TypeString, Operators: labelOps, Allowed: labels}},
			sort: ref{name: rf.name, sql: alias, col: &Column{Name: col.Name, Type: TypeInt}},
			tie:  sortKey{expr: alias, text: alias + "::text", cast: "int"},
		}, nil
	}

	as := *col
	out := ref{name: rf.name, sql: alias, col: &as}
	tie := sortKey{expr: alias, text: alias + "::text", cast: cast(col.Type)}
	if col.Type == TypeString || col.Type == TypeEnum {
		// The whole value, not the folded start of it an order compares:
		// two groups can share that and are still two groups.
		tie = sortKey{expr: alias + ` COLLATE "C"`, text: alias, cast: "text"}
	}
	return keyed{name: rf.name, typ: col.Type, expr: rf.sql, show: alias, cond: out, sort: out, tie: tie}, nil
}

// binLabels checks a number's bin edges and names the bins they make:
// one under the first edge, one from each edge to the next, and one
// from the last edge up.
func binLabels(name string, edges []float64) ([]string, error) {
	if len(edges) > MaxBinEdges {
		return nil, invalid("bins for %s list at most %d edges", name, MaxBinEdges)
	}
	text := make([]string, len(edges))
	for i, e := range edges {
		if math.IsNaN(e) || math.Abs(e) > 1e12 || (i > 0 && e <= edges[i-1]) {
			return nil, invalid("bins for %s are numbers, each larger than the one before", name)
		}
		text[i] = strconv.FormatFloat(e, 'f', -1, 64)
	}
	labels := []string{"<" + text[0]}
	for i := 1; i < len(text); i++ {
		labels = append(labels, text[i-1]+"-"+text[i])
	}
	return append(labels, ">="+text[len(text)-1]), nil
}

// measure resolves the j-th measure (from one) and adds what works it
// out to g. It hands back the measure as a column of the answer.
func (c *compiler) measure(g *grouping, m Measure, j int) (*Column, error) {
	if !slices.Contains(measureFns, m.Fn) {
		return nil, invalid("unknown measure %s; the measures are %s", quote(m.Fn), strings.Join(measureFns, ", "))
	}
	if !aliasRE.MatchString(m.As) {
		return nil, invalid("a measure's name (as) is a lower-case letter, then up to forty lower-case letters, digits and underscores")
	}
	if c.ds.column(m.As) != nil {
		return nil, invalid("%s is a column of %s; a measure needs a name of its own", m.As, c.ds.Name)
	}
	n := strconv.Itoa(j)
	as, x := "a"+n, "x"+n
	out := &Column{Name: m.As, Type: TypeNumber, Operators: numberOps}
	rounded := func(expr string) string {
		return "round((" + expr + ")::numeric, " + strconv.Itoa(measurePlaces) + ")::float8"
	}

	// The two that are about the group's respondents and read no column.
	switch m.Fn {
	case "count_respondents", "share":
		if m.Col != "" {
			return nil, invalid("%s counts respondents and takes no col", m.Fn)
		}
		if m.Fn == "share" {
			// Over the groups in the answer: s holds no other, so a small
			// group is in no share's total.
			g.cols = append(g.cols, rounded("g.n::numeric / NULLIF(sum(g.n) OVER (), 0)")+" AS m"+n)
			return out, nil
		}
		out.Type, out.atLeast = TypeInt, g.k
		g.cols = append(g.cols, "g.n AS m"+n)
		return out, nil
	}
	if m.Fn == "count" && m.Col == "" {
		out.Type = TypeInt
		g.aggs = append(g.aggs, agg{as: as, expr: "count(*)"})
		g.cols = append(g.cols, "g."+as+" AS m"+n)
		return out, nil
	}

	if m.Col == "" {
		return nil, invalid("%s needs a col to be worked out from", m.Fn)
	}
	rf, err := c.resolve(m.Col)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(rf.col.Measures, m.Fn) {
		return nil, invalid("%s does not take %s; it takes %s", rf.name, m.Fn, strings.Join(rf.col.Measures, ", "))
	}
	g.base = append(g.base, operand(rf)+" AS "+x)
	whole := rf.col.Type == TypeInt

	var expr string
	switch m.Fn {
	case "count":
		out.Type, expr = TypeInt, "count("+x+")"
	case "sum":
		expr = rounded("sum(" + x + ")")
		if whole {
			out.Type, expr = TypeInt, "sum("+x+")::bigint"
		}
	case "mean":
		expr = rounded("avg(" + x + ")")
	case "min", "max":
		out.Type, expr = rf.col.Type, m.Fn+"("+x+")"
	case "median", "p25", "p75", "p90":
		expr = rounded("percentile_cont(" + percentiles[m.Fn] + ") WITHIN GROUP (ORDER BY " + x + "::float8)")
	case "stddev":
		expr = rounded("stddev_samp(" + x + ")")
	case "mode":
		// The most common of the values at least k of the group's
		// respondents gave; NULL when there is none. A value a few gave
		// is not a candidate, however many rows of theirs hold it.
		out.Type, out.Operators = TypeEnum, labelOps
		g.modes = append(g.modes, j)
		g.cols = append(g.cols, "f"+n+".a AS m"+n)
		return out, nil
	case "dist":
		// How many rows hold each value at least k of the group's
		// respondents gave. A value fewer gave is left out, name and
		// count, as a small group is: the name is an answer too.
		out.Type, out.Operators = TypeObject, nil
		g.dists = append(g.dists, j)
		g.cols = append(g.cols, "COALESCE(d"+n+".a, '{}'::jsonb) AS m"+n)
		return out, nil
	}
	g.aggs = append(g.aggs, agg{as: as, expr: expr, of: x})
	g.cols = append(g.cols, "g."+as+" AS m"+n)
	return out, nil
}

// groupKeys is g1..gn with a prefix on each, joined.
func (g *grouping) groupKeys(prefix string) string {
	keys := make([]string, g.nkeys)
	for i := range keys {
		keys[i] = prefix + "g" + strconv.Itoa(i+1)
	}
	return strings.Join(keys, ", ")
}

// rows is b: the rows the question matches as of asOf, cut down to the
// respondent, the group keys and what the measures read.
func (p *Plan) rows(asOf string) string {
	q := `b AS MATERIALIZED (SELECT d."user_id" AS u`
	for _, col := range p.grp.base {
		q += ", " + col
	}
	q += " FROM " + p.from + " WHERE " + p.snapshot + " <= " + asOf + "::timestamptz"
	if p.where != "" {
		q += " AND " + p.where
	}
	return q + ")"
}

// groups is the statement as far as h: the groups of at least k
// respondents that the having keeps. asOf and k are placeholders.
func (p *Plan) groups(asOf, k string) string {
	g := p.grp
	keys := g.groupKeys("")
	var b strings.Builder
	b.WriteString("WITH " + p.rows(asOf))
	b.WriteString(", g AS (SELECT " + keys + ", count(DISTINCT u) AS n")
	for _, a := range g.aggs {
		expr := a.expr
		if a.of != "" {
			// A figure worked out from a column is about the respondents
			// who gave the column a value. In a group of twenty where
			// one did, a mean is that one's answer. So: at least k of
			// them, or nothing, the count of values included, which
			// would otherwise say "one".
			expr = "CASE WHEN count(DISTINCT u) FILTER (WHERE " + a.of + " IS NOT NULL) >= " + k + "::int THEN " + expr + " END"
		}
		b.WriteString(", " + expr + " AS " + a.as)
	}
	b.WriteString(" FROM b GROUP BY " + keys + ")")

	// A group's values of a column, each with its rows, kept only when
	// at least k of the group's respondents gave it. Sized by
	// respondents, not rows: nine rows from one person are one person.
	cells := func(n string) string {
		return "(SELECT " + keys + ", x" + n + "::text AS v, count(*) AS c FROM b WHERE x" + n + " IS NOT NULL" +
			" GROUP BY " + keys + ", x" + n + " HAVING count(DISTINCT u) >= " + k + "::int) q"
	}
	var joins string
	join := func(t string) {
		on := make([]string, g.nkeys)
		for i := range on {
			key := "g" + strconv.Itoa(i+1)
			on[i] = "g." + key + " IS NOT DISTINCT FROM " + t + "." + key
		}
		joins += " LEFT JOIN " + t + " ON (" + strings.Join(on, " AND ") + ")"
	}
	for _, j := range g.dists {
		n := strconv.Itoa(j)
		b.WriteString(", d" + n + " AS (SELECT " + keys + ", jsonb_object_agg(v, c) AS a FROM " + cells(n) + " GROUP BY " + keys + ")")
		join("d" + n)
	}
	for _, j := range g.modes {
		n := strconv.Itoa(j)
		// Of two values as common, the first by code point, so the
		// answer does not depend on the order rows came in.
		b.WriteString(", f" + n + " AS (SELECT DISTINCT ON (" + keys + ") " + keys + ", v AS a FROM " + cells(n) +
			" ORDER BY " + keys + `, c DESC, v COLLATE "C")`)
		join("f" + n)
	}

	// The one place a small group is dropped, and everything after reads
	// from here.
	b.WriteString(", s AS (SELECT " + g.groupKeys("g.") + ", g.n AS n")
	for _, col := range g.cols {
		b.WriteString(", " + col)
	}
	b.WriteString(" FROM g" + joins + " WHERE g.n >= " + k + "::int)")
	b.WriteString(", h AS (SELECT * FROM s")
	if g.having != "" {
		b.WriteString(" WHERE " + g.having)
	}
	b.WriteString(")")
	return b.String()
}

func orderOf(keys []sortKey) string {
	order := make([]string, len(keys))
	for i, k := range keys {
		dir, nulls := " ASC", " NULLS LAST"
		if k.desc {
			dir = " DESC"
		}
		if k.nullsFirst {
			nulls = " NULLS FIRST"
		}
		order[i] = k.expr + dir + nulls
	}
	return strings.Join(order, ", ")
}

// kept finishes a grouped statement's WITH and says where its groups
// are read from and under what condition: h as it is, or with
// limit_per_group the first so many of each value of the first key.
func (p *Plan) kept(q string, add func(any) string) (with, from, cond string) {
	if p.perGroup == 0 {
		return q, "h", ""
	}
	q += ", t AS (SELECT h.*, row_number() OVER (PARTITION BY g1 ORDER BY " + orderOf(p.keys) + ") AS rn FROM h)"
	return q, "t", "rn <= " + add(p.perGroup) + "::int"
}

// groupPage writes a grouped query's page: the answer's columns, the
// sort key as text, and last the group's respondents, which is not
// part of the answer. It is there so whoever serves the page can check
// the rule this file keeps one more time before it leaves.
func (p *Plan) groupPage(asOf time.Time, after []*string, rows int) (string, []any) {
	args := slices.Clone(p.args)
	add := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	with, from, cond := p.kept(p.groups(add(asOf), add(p.grp.k)), add)
	// Each under a name of its own. An ORDER BY reads a bare name as a
	// column of the result before one of the table, and the answer's
	// columns and its sort key are the same names twice over.
	var cols []string
	for i, out := range p.grp.outs {
		cols = append(cols, out+" AS o"+strconv.Itoa(i+1))
	}
	for i, k := range p.keys {
		cols = append(cols, k.text+" AS t"+strconv.Itoa(i+1))
	}
	conds := make([]string, 0, 2)
	if cond != "" {
		conds = append(conds, cond)
	}
	if after != nil {
		conds = append(conds, keyset(p.keys, after, add))
	}
	q := with + " SELECT " + strings.Join(cols, ", ") + ", n AS held FROM " + from
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	q += " ORDER BY " + orderOf(p.keys) + " LIMIT " + add(rows) + "::int"
	return compact(q, args)
}

// groupCount writes the statement that counts the groups in a grouped
// query's answer, over every page. Never a group that was left out.
func (p *Plan) groupCount(asOf time.Time) (string, []any) {
	args := slices.Clone(p.args)
	add := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	with, from, cond := p.kept(p.groups(add(asOf), add(p.grp.k)), add)
	q := with + " SELECT count(*) FROM " + from
	if cond != "" {
		q += " WHERE " + cond
	}
	return compact(q, args)
}

// Stats writes the statement that says what a grouped query left out:
// how many groups hold fewer respondents than the minimum, how many
// respondents those groups hold between them, how many respondents the
// question matches in all, and how many groups hold at least the
// minimum. The last three are for the server alone. They decide what
// may be said (the first is a figure about the respondents left out,
// so it may not be told when they number fewer than the minimum; and
// an answer with no group of the minimum is "too few" to a token that
// reads summaries only), and are never themselves part of an answer.
func (p *Plan) Stats(asOf time.Time) (string, []any) {
	args := slices.Clone(p.args)
	add := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	keys := p.grp.groupKeys("")
	small := "n < " + add(p.grp.k) + "::int"
	// w is one row to a respondent of a group, with how many
	// respondents the group holds.
	q := "WITH " + p.rows(add(asOf)) +
		", w AS (SELECT " + keys + ", u, count(*) OVER (PARTITION BY " + keys + ") AS n FROM (SELECT DISTINCT " + keys + ", u FROM b) q)" +
		" SELECT (SELECT count(*) FROM (SELECT DISTINCT " + keys + " FROM w WHERE " + small + ") q)," +
		" (SELECT count(DISTINCT u) FROM w WHERE " + small + ")," +
		" (SELECT count(DISTINCT u) FROM b)," +
		" (SELECT count(*) FROM (SELECT DISTINCT " + keys + " FROM w WHERE NOT (" + small + ")) q)"
	return compact(q, args)
}

// inner is a query of rows as a subselect that numbers each row within
// its partition: the row's columns as c1.., its sort key as k1.. and
// that key as text as t1.., when cols is true, and its number as rn.
func (p *Plan) inner(asOf string, cols bool) string {
	var list []string
	if cols {
		for i, sel := range p.selects {
			list = append(list, sel+" AS c"+strconv.Itoa(i+1))
		}
		for i, k := range p.keys {
			n := strconv.Itoa(i + 1)
			list = append(list, k.expr+" AS k"+n, k.text+" AS t"+n)
		}
	}
	list = append(list, "row_number() OVER (PARTITION BY "+strings.Join(p.part, ", ")+" ORDER BY "+orderOf(p.keys)+") AS rn")
	q := "(SELECT " + strings.Join(list, ", ") + " FROM " + p.from + " WHERE " + p.snapshot + " <= " + asOf + "::timestamptz"
	if p.where != "" {
		q += " AND " + p.where
	}
	return q + ") x"
}

// partPage writes a page of a query of rows that keeps the first
// perGroup rows of each partition.
func (p *Plan) partPage(asOf time.Time, after []*string, rows int) (string, []any) {
	args := slices.Clone(p.args)
	add := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	// The same order outside the subselect as inside it, by the keys it
	// handed out. A collation does not travel with a column, so a text
	// key is told its own again.
	outer := slices.Clone(p.keys)
	cols := make([]string, 0, len(p.selects)+len(p.keys))
	for i := range p.selects {
		cols = append(cols, "c"+strconv.Itoa(i+1))
	}
	for i, k := range p.keys {
		n := strconv.Itoa(i + 1)
		cols = append(cols, "t"+n)
		outer[i].expr = "k" + n
		if k.cast == "text" {
			outer[i].expr += ` COLLATE "C"`
		}
	}
	q := "SELECT " + strings.Join(cols, ", ") + " FROM " + p.inner(add(asOf), true) +
		" WHERE rn <= " + add(p.perGroup) + "::int"
	if after != nil {
		q += " AND " + keyset(outer, after, add)
	}
	q += " ORDER BY " + orderOf(outer) + " LIMIT " + add(rows) + "::int"
	return compact(q, args)
}

// partCount counts the rows such a query keeps, over every page.
func (p *Plan) partCount(asOf time.Time) (string, []any) {
	args := slices.Clone(p.args)
	add := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	q := "SELECT count(*) FROM " + p.inner(add(asOf), false) + " WHERE rn <= " + add(p.perGroup) + "::int"
	return compact(q, args)
}

var paramRE = regexp.MustCompile(`\$[0-9]+`)

// compact hands a statement only the parameters it uses, renumbered in
// the order it first uses them. The pieces of a plan are written once,
// against one list of parameters, and each statement is some of the
// pieces: a count has no order, a tally of what was left out has no
// having. The database refuses a parameter that no part of a statement
// uses, so each statement gets its own list here and no piece has to
// know which statements it will be part of.
//
// It reads "$" and digits as a parameter wherever they stand, which is
// safe because nothing else in a statement can hold them: no text a
// caller sent is ever part of one.
func compact(q string, args []any) (string, []any) {
	renumbered := map[string]string{}
	var used []any
	q = paramRE.ReplaceAllStringFunc(q, func(old string) string {
		if to, ok := renumbered[old]; ok {
			return to
		}
		n, err := strconv.Atoi(old[1:])
		if err != nil || n < 1 || n > len(args) {
			// A parameter nothing was bound to. Left as it is, so the
			// database says so, and not quietly bound to something else.
			return old
		}
		used = append(used, args[n-1])
		renumbered[old] = "$" + strconv.Itoa(len(used))
		return renumbered[old]
	})
	return q, used
}
