package pmquery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
)

// Request is one question, as the caller asked it. Scope is already
// resolved and allowed: this package decides which columns a token may
// name, not which rows it may read.
type Request struct {
	Dataset     string
	Scope       string
	Select      []string
	Where       *Cond
	OrderBy     []OrderKey
	FormVersion string

	// GroupBy makes it a grouped query: one row per group, of Measures,
	// kept by Having. MinGroup is the fewest respondents a group may
	// hold and be answered about (group.go).
	GroupBy  []GroupKey
	Measures []Measure
	Having   *Cond
	MinGroup int
	// LimitPerGroup keeps the first so many rows of each partition, in
	// OrderBy's order: of each value of the first group key, or for a
	// query of rows of each combination of PartitionBy's columns.
	LimitPerGroup int
	PartitionBy   []string
	// SummariesOnly is a token that may ask for summaries and nothing
	// else: it must group, and may not name a column marked RowsOnly.
	SummariesOnly bool
}

// Cond is one condition: exactly one of And, Or, Not, or Col with Op.
type Cond struct {
	And, Or []*Cond
	Not     *Cond
	Col, Op string
	// Value is the JSON value sent, decoded: a string, a float64, a
	// bool, a []any, or nil for JSON null. HasValue is false when no
	// value was sent at all.
	Value    any
	HasValue bool
}

// OrderKey is one key of an order. Dir is asc, desc or empty for asc;
// Nulls is last, first or empty for last.
type OrderKey struct {
	Col, Dir, Nulls string
}

// OutColumn is one column of the answer.
type OutColumn struct {
	Name, Type string
}

// Plan is a compiled question: what it returns, and the statements
// that return it.
type Plan struct {
	Dataset, Scope string
	// Columns are the answer's columns, in order.
	Columns []OutColumn
	// Warnings are for the caller: things that are allowed and probably
	// not meant.
	Warnings []string
	// Used is every column the request named, once each, in the order
	// it first named them; "*" stands for a select left empty. It is
	// what the audit row keeps of a query: which columns, never which
	// values.
	Used []string
	// Hash names the question: the same for two requests that ask the
	// same thing, whatever page they ask for. A page token is tied to
	// it.
	Hash string

	from, snapshot string
	selects        []string
	where          string
	keys           []sortKey
	// grp is set for a grouped query (group.go). part and perGroup are
	// a query of rows that keeps the first perGroup of each partition.
	grp      *grouping
	part     []string
	perGroup int
	// args are the statement's parameters in the order they were made:
	// the conditions' first, counted by whereArgs, then any the order
	// needs. A count has no order, and the database refuses a parameter
	// no part of a statement uses.
	args      []any
	whereArgs int
}

// The operators a condition can use.
var operators = []string{
	"eq", "ne", "in", "nin", "lt", "lte", "gt", "gte", "between",
	"is_null", "not_null", "contains", "starts_with",
}

var comparisons = map[string]string{"lt": "<", "lte": "<=", "gt": ">", "gte": ">="}

// parentPrefix is how a child dataset names a column of the parent.
const parentPrefix = "respondent."

// ref is a column a request named, resolved.
type ref struct {
	name string // as the request spelt it
	col  *Column
	sql  string // alias."column", from the schema
}

// sortKey is one key of an order: a caller's, or one of the row's own.
type sortKey struct {
	// expr is what rows are ordered by; text renders a row's value of
	// it as text, for the page token; cast turns that text back.
	expr, text, cast string
	desc, nullsFirst bool
}

type compiler struct {
	ds, parent *Dataset
	holds      func(scope string) bool
	args       []any
	orders     map[string]string // an ordered column's sql to its rank expression
	leaves     int
	warnings   []string
	used       []string
	// summaries is a request that may name no column marked RowsOnly.
	summaries bool
	// typed is each column with a typed value, as a summaries-only
	// request reads it: written once, so its parameters are bound once.
	typed map[string]string
	// out is set while a grouped query's having and order are compiled:
	// the names they may use are then the answer's columns, its group
	// keys and measures, and no column of the dataset.
	out map[string]ref
}

// Compile checks a request against the schema and writes its
// statements. holds says whether the calling token holds a scope. An
// *Error comes back for anything the caller got wrong.
func Compile(s *Schema, r Request, holds func(scope string) bool) (*Plan, error) {
	ds, ok := s.Datasets[r.Dataset]
	if !ok {
		return nil, invalid("unknown dataset %s", quote(r.Dataset))
	}
	_, filter, err := pmworkflow.DataScopeFilter(r.Scope)
	if err != nil {
		return nil, invalid("scope must be curated, usable or test")
	}
	c := &compiler{ds: ds, parent: s.Datasets[s.Parent], holds: holds, orders: map[string]string{}, typed: map[string]string{}, summaries: r.SummariesOnly}
	p := &Plan{Dataset: ds.Name, Scope: r.Scope}

	// The rows, at the scope, and the parent's for a child dataset. The
	// scope's filter goes on each side on its own, inside a subselect,
	// so it reads the view's own column whichever side it is on.
	p.from = "(SELECT * FROM " + ds.View + " WHERE (" + filter + ")) d"
	p.snapshot = `d."updated_at"`
	if ds != c.parent {
		p.from += " JOIN (SELECT * FROM " + c.parent.View + " WHERE (" + filter + `)) r ON r."user_id" = d."user_id"`
		p.snapshot = `r."updated_at"`
	}

	switch {
	case len(r.GroupBy) > 0:
		if err := c.group(p, r); err != nil {
			return nil, err
		}
		p.args, p.Warnings, p.Used = c.args, c.warnings, c.used
		p.Hash = hashOf(r)
		return p, nil
	case r.SummariesOnly:
		return nil, &Error{Denied: true, msg: "this token reads summaries only: a query from it names what to group by in group_by, and what to work out in measures"}
	case len(r.Measures) > 0 || r.Having != nil:
		return nil, invalid("measures and having belong to a grouped query: name what to group by in group_by")
	}

	if len(r.Select) > MaxSelect {
		return nil, invalid("select names at most %d columns", MaxSelect)
	}
	if len(r.Select) == 0 {
		c.use("*")
		for i := range ds.Columns {
			col := &ds.Columns[i]
			if col.Needs != "" && !holds(col.Needs) {
				continue
			}
			p.Columns = append(p.Columns, OutColumn{Name: col.Name, Type: col.Type})
			p.selects = append(p.selects, `d."`+col.Name+`"`)
		}
	}
	for _, name := range r.Select {
		rf, err := c.resolve(name)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(p.Columns, func(o OutColumn) bool { return o.Name == rf.name }) {
			return nil, invalid("select names %s twice", rf.name)
		}
		p.Columns = append(p.Columns, OutColumn{Name: rf.name, Type: rf.col.Type})
		p.selects = append(p.selects, rf.sql)
	}

	if p.where, err = c.conditions(r); err != nil {
		return nil, err
	}
	p.whereArgs = len(c.args)

	if p.keys, err = c.order(r.OrderBy); err != nil {
		return nil, err
	}
	if err := c.partition(p, r); err != nil {
		return nil, err
	}
	// The row's own identity, after whatever was asked for: no two rows
	// compare equal, so a page boundary never falls between twins.
	for _, name := range ds.Key {
		col := ds.column(name)
		x := `d."` + col.Name + `"`
		k := sortKey{expr: x, text: x + "::text", cast: cast(col.Type)}
		if col.Type == TypeString || col.Type == TypeEnum {
			k = sortKey{expr: x + ` COLLATE "C"`, text: x, cast: "text"}
		}
		p.keys = append(p.keys, k)
	}

	p.args, p.Warnings, p.Used = c.args, c.warnings, c.used
	p.Hash = hashOf(r)
	return p, nil
}

// conditions writes a request's where and its form_version shorthand
// as one condition, empty when it has neither.
func (c *compiler) conditions(r Request) (string, error) {
	var conds []string
	if r.Where != nil {
		w, err := c.cond(r.Where, 1)
		if err != nil {
			return "", err
		}
		conds = append(conds, w)
	}
	if fv := r.FormVersion; fv != "" {
		w, err := c.leaf(&Cond{Col: "form_version", Op: "eq", Value: fv, HasValue: true})
		if err != nil {
			return "", err
		}
		conds = append(conds, w)
	}
	return strings.Join(conds, " AND "), nil
}

// order writes the sort keys a request's order_by asks for. What a
// name means is resolve's to say: a column of the dataset, or for a
// grouped query a column of its answer.
func (c *compiler) order(in []OrderKey) ([]sortKey, error) {
	if len(in) > MaxOrderKeys {
		return nil, invalid("order_by holds at most %d keys", MaxOrderKeys)
	}
	var (
		keys    []sortKey
		ordered []string
	)
	for _, k := range in {
		rf, err := c.resolve(k.Col)
		if err != nil {
			return nil, err
		}
		if rf.col.Type == TypeObject {
			return nil, invalid("%s is a dist, which has no order to sort by", rf.name)
		}
		if slices.Contains(ordered, rf.sql) {
			return nil, invalid("order_by names %s twice", rf.name)
		}
		ordered = append(ordered, rf.sql)
		var desc, first bool
		switch k.Dir {
		case "", "asc":
		case "desc":
			desc = true
		default:
			return nil, invalid("an order's dir is asc or desc")
		}
		switch k.Nulls {
		case "", "last":
		case "first":
			first = true
		default:
			return nil, invalid("an order's nulls is last or first")
		}
		key := c.key(rf)
		key.desc, key.nullsFirst = desc, first
		keys = append(keys, key)
	}
	return keys, nil
}

// partition reads limit_per_group and partition_by on a query of rows:
// the first so many rows of each combination of the partition's values,
// in the order asked for.
func (c *compiler) partition(p *Plan, r Request) error {
	if r.LimitPerGroup == 0 && len(r.PartitionBy) == 0 {
		return nil
	}
	if r.LimitPerGroup < 1 || r.LimitPerGroup > MaxLimitPerGroup {
		return invalid("limit_per_group is 1 to %d, and partition_by needs it", MaxLimitPerGroup)
	}
	if len(r.PartitionBy) == 0 {
		return invalid("limit_per_group keeps the first rows of each partition: name the partition's columns in partition_by, or group with group_by")
	}
	if len(r.PartitionBy) > MaxPartitionKeys {
		return invalid("partition_by names at most %d columns", MaxPartitionKeys)
	}
	if len(r.OrderBy) == 0 {
		return invalid("limit_per_group keeps the first rows in order_by's order, so it needs an order_by")
	}
	for _, name := range r.PartitionBy {
		rf, err := c.resolve(name)
		if err != nil {
			return err
		}
		if rf.col.FreeText {
			return invalid("%s is free text, which is not something to partition by", rf.name)
		}
		x := operand(rf)
		if slices.Contains(p.part, x) {
			return invalid("partition_by names %s twice", rf.name)
		}
		p.part = append(p.part, x)
	}
	p.perGroup = r.LimitPerGroup
	return nil
}

func (c *compiler) arg(v any) string {
	c.args = append(c.args, v)
	return "$" + strconv.Itoa(len(c.args))
}

func (c *compiler) use(name string) {
	if !slices.Contains(c.used, name) {
		c.used = append(c.used, name)
	}
}

func (c *compiler) warn(format string, args ...any) {
	w := fmt.Sprintf(format, args...)
	if len(c.warnings) < maxWarnings && !slices.Contains(c.warnings, w) {
		c.warnings = append(c.warnings, w)
	}
}

// resolve finds the column a request named. The SQL it hands back is
// built from the schema's spelling of the column, which Schema.Check
// held to a plain identifier; the request's spelling goes no further
// than an error message.
func (c *compiler) resolve(name string) (ref, error) {
	if c.out != nil {
		rf, ok := c.out[name]
		if !ok {
			return ref{}, invalid("%s is neither a group key nor a measure of this query, which is all its having and order_by can name", quote(name))
		}
		return rf, nil
	}
	d, alias, bare := c.ds, "d", name
	if rest, ok := strings.CutPrefix(name, parentPrefix); ok {
		if c.ds == c.parent {
			return ref{}, invalid("respondent.<column> is for the other datasets; on %s name the column itself", c.ds.Name)
		}
		d, alias, bare = c.parent, "r", rest
	}
	col := d.column(bare)
	if col == nil {
		return ref{}, invalid("unknown column %s", quote(name))
	}
	// Before the scope a column needs: a token that reads summaries only
	// could not be given that scope, so it is not told to go and get it.
	if c.summaries && col.RowsOnly {
		return ref{}, &Error{Denied: true, msg: "column " + name + " is read as rows only, and this token reads summaries only"}
	}
	if col.Needs != "" && !c.holds(col.Needs) {
		return ref{}, &Error{Denied: true, msg: "column " + name + " needs " + col.Needs}
	}
	c.use(name)
	sql := alias + `."` + col.Name + `"`
	if c.summaries && col.Typed != "" {
		// What a respondent typed after the value is free text, and a
		// query of summaries only reads none: for it the column is the
		// value chosen, wherever the query names it. So no condition of
		// its can feel its way along what somebody typed, and no key,
		// dist or mode can hand it back.
		folded, ok := c.typed[sql]
		if !ok {
			folded = "CASE WHEN starts_with(" + sql + ", " + c.arg(col.Typed+TypedSep) + "::text) THEN " + c.arg(col.Typed) + "::text ELSE " + sql + " END"
			c.typed[sql] = folded
		}
		sql = folded
	}
	return ref{name: name, col: col, sql: sql}, nil
}

// cond writes one condition. depth counts and, or and not from the
// outermost, which is 1.
//
// Every condition it writes is true or false and never NULL, so NOT is
// a complement: "not pain >= 4" is every row whose pain is under 4 and
// every row with no pain at all, where SQL's own NOT would drop the
// second lot without a word.
func (c *compiler) cond(n *Cond, depth int) (string, error) {
	if n == nil {
		return "", invalid("a condition is missing")
	}
	isLeaf := n.Col != "" || n.Op != "" || n.HasValue
	forms := 0
	for _, has := range []bool{len(n.And) > 0, len(n.Or) > 0, n.Not != nil, isLeaf} {
		if has {
			forms++
		}
	}
	if forms != 1 {
		return "", invalid("a condition is exactly one of and, or, not, or col with op")
	}
	if isLeaf {
		return c.leaf(n)
	}
	if depth > MaxDepth {
		return "", invalid("conditions nest at most %d deep", MaxDepth)
	}
	if n.Not != nil {
		inner, err := c.cond(n.Not, depth+1)
		if err != nil {
			return "", err
		}
		return "(NOT " + inner + ")", nil
	}
	list, joiner := n.And, " AND "
	if len(n.Or) > 0 {
		list, joiner = n.Or, " OR "
	}
	parts := make([]string, 0, len(list))
	for _, child := range list {
		s, err := c.cond(child, depth+1)
		if err != nil {
			return "", err
		}
		parts = append(parts, s)
	}
	return "(" + strings.Join(parts, joiner) + ")", nil
}

func (c *compiler) leaf(n *Cond) (string, error) {
	if c.leaves++; c.leaves > MaxConditions {
		return "", invalid("a query holds at most %d conditions", MaxConditions)
	}
	if n.Col == "" || n.Op == "" {
		return "", invalid("a condition on a column needs col and op")
	}
	if !slices.Contains(operators, n.Op) {
		return "", invalid("unknown operator %s; the operators are %s", quote(n.Op), strings.Join(operators, ", "))
	}
	rf, err := c.resolve(n.Col)
	if err != nil {
		return "", err
	}
	if len(rf.col.Operators) == 0 {
		return "", invalid("%s cannot be used in a condition", rf.name)
	}
	if !slices.Contains(rf.col.Operators, n.Op) {
		return "", invalid("%s does not take %s; it takes %s", rf.name, n.Op, strings.Join(rf.col.Operators, ", "))
	}
	x := operand(rf)

	switch n.Op {
	case "is_null", "not_null":
		if n.Value != nil {
			return "", invalid("%s takes no value", n.Op)
		}
		if n.Op == "is_null" {
			return "(" + x + " IS NULL)", nil
		}
		return "(" + x + " IS NOT NULL)", nil
	}
	if !n.HasValue || n.Value == nil {
		return "", invalid("%s on %s needs a value; to ask for rows without one, use is_null", n.Op, rf.name)
	}

	switch n.Op {
	case "eq", "ne":
		v, text, err := scalar(rf, n.Value)
		if err != nil {
			return "", err
		}
		c.known(rf, text)
		s := "COALESCE(" + x + " = " + c.arg(v) + "::" + cast(rf.col.Type) + ", false)"
		if n.Op == "ne" {
			s = "(NOT " + s + ")"
		}
		return s, nil

	case "in", "nin":
		list, ok := n.Value.([]any)
		if !ok || len(list) == 0 || len(list) > MaxInValues {
			return "", invalid("%s on %s takes a list of 1 to %d values", n.Op, rf.name, MaxInValues)
		}
		vals, err := c.list(rf, list)
		if err != nil {
			return "", err
		}
		s := "COALESCE(" + x + " = ANY(" + c.arg(vals) + "::" + cast(rf.col.Type) + "[]), false)"
		if n.Op == "nin" {
			s = "(NOT " + s + ")"
		}
		return s, nil

	case "lt", "lte", "gt", "gte":
		left, right, err := c.comparable(rf, n.Value)
		if err != nil {
			return "", err
		}
		return "COALESCE(" + left + " " + comparisons[n.Op] + " " + right + ", false)", nil

	case "between":
		pair, ok := n.Value.([]any)
		if !ok || len(pair) != 2 {
			return "", invalid("between on %s takes [low, high]", rf.name)
		}
		left, low, err := c.comparable(rf, pair[0])
		if err != nil {
			return "", err
		}
		_, high, err := c.comparable(rf, pair[1])
		if err != nil {
			return "", err
		}
		return "COALESCE(" + left + " BETWEEN " + low + " AND " + high + ", false)", nil

	case "contains", "starts_with":
		s, ok := n.Value.(string)
		least := 1
		if n.Op == "contains" {
			least = minContainsChars
		}
		if chars := utf8.RuneCountInString(s); !ok || chars < least || chars > maxSearchChars {
			return "", invalid("%s on %s takes text of %d to %d characters", n.Op, rf.name, least, maxSearchChars)
		}
		// Functions, not LIKE: a % or an _ in what the caller typed is
		// a character to find, not a pattern.
		if n.Op == "contains" {
			return "COALESCE(position(lower(" + c.arg(s) + "::text) in lower(" + x + ")) > 0, false)", nil
		}
		return "COALESCE(starts_with(lower(" + x + "), lower(" + c.arg(s) + "::text)), false)", nil
	}
	return "", invalid("unknown operator %s", quote(n.Op))
}

// comparable writes the two sides of an ordering comparison: the
// column and one value. An ordered enum is compared by place, so its
// value has to be one of the places.
func (c *compiler) comparable(rf ref, v any) (left, right string, err error) {
	if rf.col.Order == nil {
		val, _, err := scalar(rf, v)
		if err != nil {
			return "", "", err
		}
		return operand(rf), c.arg(val) + "::" + cast(rf.col.Type), nil
	}
	s, ok := v.(string)
	at := slices.Index(rf.col.Order, s)
	if !ok || at < 0 {
		return "", "", invalid("%s is compared by the order of its values, and %s is not one of them: %s",
			rf.name, quote(fmt.Sprint(v)), strings.Join(rf.col.Order, ", "))
	}
	return c.rank(rf), c.arg(at+1) + "::int", nil
}

// operand is a column as a condition compares it and an order sorts by
// it. A time is taken to the second, which is how every row shows it:
// compared any finer, "eq" with a time copied from a row would find
// nothing and "gt" with it would find that row. scalar drops the
// fraction from the value's side.
func operand(rf ref) string {
	if rf.col.Type == TypeTime {
		return "date_trunc('second', " + rf.sql + ")"
	}
	return rf.sql
}

// rank is an ordered enum's place in its order, NULL for a value with
// no place: an answer not given, or one an older form version offered.
func (c *compiler) rank(rf ref) string {
	if expr, ok := c.orders[rf.sql]; ok {
		return expr
	}
	expr := "array_position(" + c.arg(rf.col.Order) + "::text[], " + rf.sql + ")"
	c.orders[rf.sql] = expr
	return expr
}

// key is the sort key a caller's order_by entry makes.
func (c *compiler) key(rf ref) sortKey {
	x := rf.sql
	switch {
	case rf.col.Order != nil:
		r := c.rank(rf)
		return sortKey{expr: r, text: "(" + r + ")::text", cast: "int"}
	case rf.col.Type == TypeString, rf.col.Type == TypeEnum:
		// Folded, in the C collation, so the order is the same on every
		// server, and cut to a fixed length (SortTextChars).
		folded := "left(lower(" + x + "), " + strconv.Itoa(SortTextChars) + ")"
		return sortKey{expr: folded + ` COLLATE "C"`, text: folded, cast: "text"}
	case rf.col.Type == TypeTime:
		// To the second, as a condition compares it and a row shows it
		// (operand). Rows stored within one second tie and fall to the
		// next key, so the order can be worked out from the rows alone.
		// The token carries the same second, never a finer time cut
		// short, which would skip the rest of its second.
		cut := operand(rf)
		return sortKey{expr: cut, cast: "timestamptz",
			text: "to_char(" + cut + ` AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')`}
	}
	return sortKey{expr: x, text: x + "::text", cast: cast(rf.col.Type)}
}

// list converts an in-list to one typed slice the driver can bind.
func (c *compiler) list(rf ref, in []any) (any, error) {
	var (
		strs  []string
		ints  []int64
		nums  []float64
		bools []bool
		times []time.Time
	)
	for _, item := range in {
		v, text, err := scalar(rf, item)
		if err != nil {
			return nil, err
		}
		c.known(rf, text)
		switch t := v.(type) {
		case string:
			strs = append(strs, t)
		case int64:
			ints = append(ints, t)
		case float64:
			nums = append(nums, t)
		case bool:
			bools = append(bools, t)
		case time.Time:
			times = append(times, t)
		}
	}
	switch rf.col.Type {
	case TypeInt:
		return ints, nil
	case TypeNumber:
		return nums, nil
	case TypeBool:
		return bools, nil
	case TypeTime:
		return times, nil
	}
	return strs, nil
}

// known warns about a value the codebook does not list for a column.
func (c *compiler) known(rf ref, text string) {
	// An empty text is "not given" on every column that has one, listed
	// or not.
	if rf.col.Allowed != nil && text != "" && !slices.Contains(rf.col.Allowed, text) {
		c.warn("%s is not a value the codebook lists for %s", quote(text), rf.name)
	}
}

// scalar checks one value against a column's type and returns what to
// bind, and the value as text.
func scalar(rf ref, v any) (bound any, text string, err error) {
	wrong := func(want string) error {
		return invalid("%s is %s: a value for it must be %s", rf.name, rf.col.Type, want)
	}
	switch rf.col.Type {
	case TypeInt:
		f, ok := v.(float64)
		if !ok || f != math.Trunc(f) || math.Abs(f) > 1<<53 {
			return nil, "", wrong("a whole number")
		}
		// A count of respondents, in a grouped query's having. No group
		// under the minimum is there to be compared, and a condition
		// written as if one were is refused and not quietly empty.
		if least := rf.col.atLeast; least > 0 && f < float64(least) {
			return nil, "", invalid("%s counts respondents, and no group of fewer than %d is ever in an answer: a condition may not compare it with a smaller number", rf.name, least)
		}
		return int64(f), strconv.FormatInt(int64(f), 10), nil
	case TypeNumber:
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, "", wrong("a number")
		}
		return f, strconv.FormatFloat(f, 'g', -1, 64), nil
	case TypeBool:
		b, ok := v.(bool)
		if !ok {
			return nil, "", wrong("true or false")
		}
		return b, strconv.FormatBool(b), nil
	case TypeTime:
		s, _ := v.(string)
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, "", wrong(`a time such as "2026-12-16T15:04:05Z"`)
		}
		// To the second, as the column is compared (operand).
		return t.Truncate(time.Second), s, nil
	}
	s, ok := v.(string)
	if !ok {
		return nil, "", wrong("a string")
	}
	if utf8.RuneCountInString(s) > maxValueChars {
		return nil, "", invalid("a value for %s is at most %d characters", rf.name, maxValueChars)
	}
	return s, s, nil
}

func cast(typ string) string {
	switch typ {
	case TypeInt:
		return "bigint"
	case TypeNumber:
		return "float8"
	case TypeBool:
		return "boolean"
	case TypeTime:
		return "timestamptz"
	}
	return "text"
}

// quote shows a caller's own word back to them, shortened.
func quote(s string) string {
	if utf8.RuneCountInString(s) > 80 {
		s = string([]rune(s)[:80]) + "..."
	}
	return strconv.Quote(s)
}

// Keys is how many values a page token for this plan carries.
func (p *Plan) Keys() int { return len(p.keys) }

// Page writes the statement for one page: rows of the answer's columns
// followed by the row's sort key as text, in order, starting after the
// key given (nil for the first page), at most rows of them, read as of
// asOf.
func (p *Plan) Page(asOf time.Time, after []*string, rows int) (string, []any, error) {
	if after != nil && len(after) != len(p.keys) {
		return "", nil, errors.New("pmquery: a cursor of the wrong length")
	}
	if p.grp != nil {
		q, args := p.groupPage(asOf, after, rows)
		return q, args, nil
	}
	if p.perGroup > 0 {
		q, args := p.partPage(asOf, after, rows)
		return q, args, nil
	}
	args := slices.Clone(p.args)
	add := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	cols := slices.Clone(p.selects)
	order := make([]string, 0, len(p.keys))
	for _, k := range p.keys {
		cols = append(cols, k.text)
		dir, nulls := " ASC", " NULLS LAST"
		if k.desc {
			dir = " DESC"
		}
		if k.nullsFirst {
			nulls = " NULLS FIRST"
		}
		order = append(order, k.expr+dir+nulls)
	}
	var b strings.Builder
	b.WriteString("SELECT " + strings.Join(cols, ", ") + " FROM " + p.from)
	b.WriteString(" WHERE " + p.snapshot + " <= " + add(asOf) + "::timestamptz")
	if p.where != "" {
		b.WriteString(" AND " + p.where)
	}
	if after != nil {
		b.WriteString(" AND " + keyset(p.keys, after, add))
	}
	b.WriteString(" ORDER BY " + strings.Join(order, ", "))
	b.WriteString(" LIMIT " + add(rows) + "::int")
	return b.String(), args, nil
}

// keyset is the keyset condition: the rows that sort after a key. With
// keys k1..kn and the last row's values v1..vn, a row is after when,
// for some i, it equals the last row on every key before i and falls
// after it on key i. Where a NULL falls depends on the key's own
// "nulls first" or "nulls last", so each key writes its own "after".
func keyset(keys []sortKey, vals []*string, add func(any) string) string {
	bound := make([]string, len(vals))
	for i, v := range vals {
		if v != nil {
			// Bound as text and cast twice, so the driver never has to
			// guess how a string becomes a number or a time.
			bound[i] = add(*v) + "::text::" + keys[i].cast
		}
	}
	equal := func(i int) string {
		if vals[i] == nil {
			return keys[i].expr + " IS NULL"
		}
		return keys[i].expr + " = " + bound[i]
	}
	var ors []string
	for i, k := range keys {
		var next string
		switch {
		case vals[i] == nil && k.nullsFirst:
			next = k.expr + " IS NOT NULL"
		case vals[i] == nil:
			continue // nothing sorts after a NULL that sorts last
		case k.nullsFirst && k.desc:
			next = k.expr + " < " + bound[i]
		case k.nullsFirst:
			next = k.expr + " > " + bound[i]
		case k.desc:
			next = "(" + k.expr + " < " + bound[i] + " OR " + k.expr + " IS NULL)"
		default:
			next = "(" + k.expr + " > " + bound[i] + " OR " + k.expr + " IS NULL)"
		}
		ands := make([]string, 0, i+1)
		for j := range i {
			ands = append(ands, equal(j))
		}
		ors = append(ors, "("+strings.Join(append(ands, next), " AND ")+")")
	}
	if len(ors) == 0 {
		return "FALSE"
	}
	return "(" + strings.Join(ors, " OR ") + ")"
}

// Count writes the statement that counts every row the question
// matches, as of asOf.
func (p *Plan) Count(asOf time.Time) (string, []any) {
	if p.grp != nil {
		return p.groupCount(asOf)
	}
	if p.perGroup > 0 {
		return p.partCount(asOf)
	}
	// Only the conditions' parameters: a count has no order to use the
	// rest (Plan.args).
	args := append(slices.Clone(p.args[:p.whereArgs]), asOf)
	q := "SELECT count(*) FROM " + p.from + " WHERE " + p.snapshot + " <= $" + strconv.Itoa(len(args)) + "::timestamptz"
	if p.where != "" {
		q += " AND " + p.where
	}
	return q, args
}

// hashOf names a question. Two requests that differ only in what they
// leave to the default (asc, nulls last) are the same question.
func hashOf(r Request) string {
	type key struct {
		Col   string `json:"col"`
		Desc  bool   `json:"desc"`
		First bool   `json:"nullsFirst"`
	}
	q := struct {
		Dataset     string   `json:"dataset"`
		Scope       string   `json:"scope"`
		Select      []string `json:"select"`
		Where       any      `json:"where"`
		OrderBy     []key    `json:"orderBy"`
		FormVersion string   `json:"formVersion"`
		// Left out when not asked for, so a query of rows has the name
		// it had before a query could group.
		GroupBy       []GroupKey `json:"groupBy,omitempty"`
		Measures      []Measure  `json:"measures,omitempty"`
		Having        any        `json:"having,omitempty"`
		MinGroup      int        `json:"minGroup,omitempty"`
		LimitPerGroup int        `json:"limitPerGroup,omitempty"`
		PartitionBy   []string   `json:"partitionBy,omitempty"`
	}{
		Dataset: r.Dataset, Scope: r.Scope, Select: r.Select, Where: canon(r.Where), FormVersion: r.FormVersion,
		Measures: r.Measures, LimitPerGroup: r.LimitPerGroup, PartitionBy: r.PartitionBy,
	}
	if len(r.GroupBy) > 0 {
		// The minimum group size is part of a grouped question: the same
		// request under another minimum has another answer, and a page
		// token must not carry one into the other.
		q.GroupBy, q.MinGroup = r.GroupBy, minGroup(r.MinGroup)
		if r.Having != nil {
			q.Having = canon(r.Having)
		}
	}
	for _, k := range r.OrderBy {
		q.OrderBy = append(q.OrderBy, key{Col: k.Col, Desc: k.Dir == "desc", First: k.Nulls == "first"})
	}
	b, _ := json.Marshal(q)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func canon(n *Cond) any {
	if n == nil {
		return nil
	}
	list := func(in []*Cond) []any {
		out := make([]any, len(in))
		for i, c := range in {
			out[i] = canon(c)
		}
		return out
	}
	switch {
	case len(n.And) > 0:
		return map[string]any{"and": list(n.And)}
	case len(n.Or) > 0:
		return map[string]any{"or": list(n.Or)}
	case n.Not != nil:
		return map[string]any{"not": canon(n.Not)}
	}
	return map[string]any{"col": n.Col, "op": n.Op, "value": n.Value}
}
