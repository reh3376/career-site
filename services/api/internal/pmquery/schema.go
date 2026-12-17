// Package pmquery turns a question about one PM workflow dataset into
// SQL over that dataset's view (FR-PMD-18, ADR 0036).
//
// It is the one place a caller's words become a statement, so the rule
// that keeps it safe is short and is kept here: nothing a caller sends
// is ever part of the SQL text. A column is looked up in the schema and
// the schema's own spelling is written out; an operator and a direction
// are matched against fixed lists and a fixed fragment is written out;
// every value is a bound parameter. TestNoRequestTextReachesTheSQL
// holds the package to that.
//
// The package reads nothing and knows no database. It is given a schema
// (the codebook's columns, with what each allows) and a request, and
// returns a Plan: statements and their arguments, which internal/users
// runs inside a read-only transaction.
package pmquery

import (
	"fmt"
	"regexp"
	"slices"
	"time"
)

// What one query may ask for. The manifest reports these.
const (
	MaxSelect     = 60
	MaxConditions = 50
	MaxDepth      = 4
	MaxInValues   = 200
	MaxOrderKeys  = 6
	DefaultLimit  = 100
	MaxLimit      = 500

	// SortTextChars is how much of a text value an order compares.
	// Rows alike that far fall to the next key, so the order is still
	// total; the bound keeps a page token, which carries the last row's
	// keys, a fixed size whatever a respondent typed.
	SortTextChars = 256

	// PageTokenLife is how long a page token works after its query's
	// as-of moment.
	PageTokenLife = time.Hour

	maxValueChars    = 500
	maxSearchChars   = 100
	minContainsChars = 2
	maxWarnings      = 20
)

// What one grouped query may ask for. The manifest reports these too.
const (
	MaxGroupKeys     = 4
	MaxMeasures      = 10
	MaxLimitPerGroup = 100
	MaxBinEdges      = 20
	MaxPartitionKeys = 4

	// MinGroupFloor is the smallest minimum group size a query is ever
	// compiled with, whatever it is handed: under three, "a group" is a
	// person and somebody who knows them.
	MinGroupFloor = 3

	// measurePlaces is how many decimal places a worked-out measure is
	// rounded to, so that a mean is the same number whoever adds it up.
	measurePlaces = 6
)

// TypedSep stands between a value a respondent chose and what they
// typed after it (Column.Typed).
const TypedSep = ": "

// TypeObject is the type of a dist measure's column: an object of
// value to count. No column of a dataset has it.
const TypeObject = "object"

// Column types, the codebook's own names for them.
const (
	TypeString = "string"
	TypeInt    = "int"
	TypeNumber = "number"
	TypeBool   = "bool"
	TypeTime   = "time"
	TypeEnum   = "enum"
)

// Column is one column of a dataset and what a query may do with it.
type Column struct {
	Name string
	Type string
	// Order is an ordered enum's values, lowest first. A comparison or a
	// sort on the column goes by a value's place here, not its spelling.
	// Nil for every other column.
	Order []string
	// Allowed is the values the codebook lists for the column, as text.
	// A condition naming another gets a warning, never a refusal: an
	// older form version may have had it. Nil when the codebook lists
	// none.
	Allowed []string
	// Operators is what a condition on the column may use.
	Operators []string
	// Needs is the token scope the column needs beyond the scope its
	// rows are read at; empty for none.
	Needs string
	// Groupable is whether a grouped query may group by the column, and
	// Measures is what one may work out from it.
	Groupable bool
	Measures  []string
	// FreeText is text the respondent typed.
	FreeText bool
	// RowsOnly is a column a query of summaries only may not name at
	// all, in any part of it: free text, and what says which company.
	RowsOnly bool
	// Typed is the one value of an enum column that a respondent may
	// follow with words of their own: a row holding "<Typed>: <words>"
	// chose that value and typed the rest. A query of summaries only
	// reads the value chosen and never the words, in every part of it.
	// Empty for a column with no such value.
	Typed string

	// atLeast is the least number a condition may compare the column
	// with. Only a grouped query's count of respondents has one, the
	// minimum group size: no column of a dataset does.
	atLeast int
}

// Dataset is one dataset: its view, its columns in the view's order,
// and the columns that tell one row from every other.
type Dataset struct {
	Name    string
	View    string
	Columns []Column
	// Key is what identifies a row, most significant first. Every order
	// ends with it, so no two rows ever compare equal.
	Key []string
}

func (d *Dataset) column(name string) *Column {
	for i := range d.Columns {
		if d.Columns[i].Name == name {
			return &d.Columns[i]
		}
	}
	return nil
}

// Schema is the datasets a query can be asked of. Parent is the one
// every other hangs off by user_id: its columns are reachable from a
// child as respondent.<column>, and its updated_at is what a query's
// as-of moment is held against.
type Schema struct {
	Parent   string
	Datasets map[string]*Dataset
}

var (
	identRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	viewRE  = regexp.MustCompile(`^v_pmw_[a-z_]{1,40}$`)
)

var knownTypes = []string{TypeString, TypeInt, TypeNumber, TypeBool, TypeTime, TypeEnum}

// Check refuses a schema this package could not write safe SQL from.
// Names are written into statements, so each is held to a shape that
// needs no quoting; nothing else in the package checks again.
func (s *Schema) Check() error {
	parent, ok := s.Datasets[s.Parent]
	if !ok {
		return fmt.Errorf("pmquery: no parent dataset %q", s.Parent)
	}
	for _, need := range []string{"user_id", "updated_at"} {
		if parent.column(need) == nil {
			return fmt.Errorf("pmquery: parent dataset %s has no %s column", s.Parent, need)
		}
	}
	for name, d := range s.Datasets {
		if d.Name != name || !identRE.MatchString(name) {
			return fmt.Errorf("pmquery: dataset name %q", name)
		}
		if !viewRE.MatchString(d.View) {
			return fmt.Errorf("pmquery: dataset %s reads %q, which is not a v_pmw_ view", name, d.View)
		}
		if d.column("user_id") == nil {
			return fmt.Errorf("pmquery: dataset %s has no user_id column", name)
		}
		seen := map[string]bool{}
		for _, c := range d.Columns {
			if !identRE.MatchString(c.Name) || seen[c.Name] {
				return fmt.Errorf("pmquery: column name %s.%q", name, c.Name)
			}
			seen[c.Name] = true
			if !slices.Contains(knownTypes, c.Type) {
				return fmt.Errorf("pmquery: column %s.%s has type %q", name, c.Name, c.Type)
			}
			if c.Order != nil && c.Type != TypeEnum {
				return fmt.Errorf("pmquery: column %s.%s has an order and is not an enum", name, c.Name)
			}
			for _, op := range c.Operators {
				if !slices.Contains(operators, op) {
					return fmt.Errorf("pmquery: column %s.%s takes an unknown operator %q", name, c.Name, op)
				}
			}
			for _, fn := range c.Measures {
				if !slices.Contains(measureFns, fn) {
					return fmt.Errorf("pmquery: column %s.%s takes an unknown measure %q", name, c.Name, fn)
				}
			}
			// A group key is a value somebody answered, shown beside a
			// count. Free text and the respondent's own id are the two
			// that would make a group of one out of everybody.
			if c.Groupable && (c.FreeText || c.Name == "user_id") {
				return fmt.Errorf("pmquery: column %s.%s is marked groupable, and must never be", name, c.Name)
			}
			if c.FreeText && !c.RowsOnly {
				return fmt.Errorf("pmquery: column %s.%s is free text and not marked for rows only", name, c.Name)
			}
			if c.Typed != "" && (c.Type != TypeEnum || c.RowsOnly || c.Order != nil) {
				return fmt.Errorf("pmquery: column %s.%s has a typed value and must be a plain enum a summary may read", name, c.Name)
			}
		}
		if len(d.Key) == 0 || d.Key[0] != "user_id" {
			return fmt.Errorf("pmquery: dataset %s's key must start with user_id", name)
		}
		for _, k := range d.Key {
			if d.column(k) == nil {
				return fmt.Errorf("pmquery: dataset %s's key names %q, which it does not have", name, k)
			}
		}
	}
	return nil
}

// Error is a refusal the caller can act on: a request that is not a
// query (invalid_argument), or one that names a column the token may
// not read (permission_denied).
type Error struct {
	// Denied is true when the request was understood and the token
	// lacks a scope it needs.
	Denied bool
	msg    string
}

func (e *Error) Error() string { return e.msg }

func invalid(format string, args ...any) error {
	return &Error{msg: fmt.Sprintf(format, args...)}
}
