// Package schema describes a database without saying which program runs it.
//
// It is plain data. A new kind of database is supported by filling these types in, and the rest of
// Mujina does not have to know about it.
package schema

import (
	"iter"
	"slices"
	"strings"
)

// Database is everything that can be copied.
type Database struct {
	Tables []*Table
}

// Table is one table. Partitions belong to their parent, and are not tables of their own.
type Table struct {
	// Space is the namespace. Postgres calls it a schema.
	Space string
	Name  string
	// Rows is an estimate.
	Rows    int64
	Columns []Column
	// Primary has the positions of the primary key, in order. It is empty when there is none.
	Primary []int
	// Unique has the other keys.
	Unique     [][]int
	References []Reference
}

// String is the name that people write: without the namespace, when it is the usual one.
func (t *Table) String() string {
	if t.Space == "" || t.Space == "public" {
		return t.Name
	}
	return t.Space + "." + t.Name
}

// Written goes through the columns that a copy writes. The database computes the others.
func (t *Table) Written() iter.Seq2[int, *Column] {
	return func(yield func(int, *Column) bool) {
		for i := range t.Columns {
			if c := &t.Columns[i]; !c.Generated && !yield(i, c) {
				return
			}
		}
	}
}

// Reference is a foreign key. From[i] in this table points to To[i] in the other one.
type Reference struct {
	From  []int
	Table *Table
	To    []int
}

// Column is one column, with what its values are like.
type Column struct {
	Name string
	// Type is what the database calls it, for messages.
	Type string
	// Family is what Mujina calls it, for decisions. For an array, it is the family of the elements.
	Family Family
	Array  bool

	Nullable bool
	// Generated columns are computed by the database, and cannot be written.
	Generated bool
	// Partition columns decide where a row is stored.
	Partition bool
	// Allowed has the only values that the schema lets in, or nothing when anything goes.
	Allowed []string

	// Primary says that the column is part of the primary key.
	Primary bool
	// Key says that the column is part of any key, or of a reference at either end.
	Key bool
	// Linked says that the column is part of a reference, at either end.
	Linked bool

	Facts Facts
}

// Facts is what is known about the values of a column. It holds real data, so it is only for
// decisions: never print it, log it or write it anywhere.
type Facts struct {
	// Counted is how many values were looked at. With zero, the rest means nothing.
	Counted int
	// Values has every distinct value among them, or nothing when they are more than Few.
	Values []string
	// Longest is the number of characters of the longest one.
	Longest int
}

// Few is the largest number of distinct values that Facts lists.
const Few = 40

// Family groups the types that Mujina treats the same way.
type Family string

// The families. Unknown is the zero value on purpose: what nobody classified is not harmless.
const (
	Unknown Family = ""
	Text    Family = "text"
	Bool    Family = "bool"
	Enum    Family = "enum"
	UUID    Family = "uuid"
	// Small is a number too small to hold a phone or a document.
	Small Family = "small"
	// Number is any other number.
	Number Family = "number"
	Day    Family = "day"
	Moment Family = "moment"
	// Clock is a time without a day, or an amount of time.
	Clock    Family = "clock"
	JSON     Family = "json"
	HStore   Family = "hstore"
	Binary   Family = "binary"
	Network  Family = "network"
	Hardware Family = "hardware"
	// Position is a list of numbers that says where something is: a point, a path, a vector.
	Position Family = "position"
	// Search is an index of words, made from another column.
	Search Family = "search"
)

// New puts tables together, and marks the columns that are part of keys and references.
func New(tables []*Table) *Database {
	for _, t := range tables {
		for _, key := range append([][]int{t.Primary}, t.Unique...) {
			for _, i := range key {
				t.Columns[i].Key = true
			}
		}
		for _, i := range t.Primary {
			t.Columns[i].Primary = true
		}
		for _, r := range t.References {
			for n := range r.From {
				from, to := &t.Columns[r.From[n]], &r.Table.Columns[r.To[n]]
				from.Key, from.Linked = true, true
				to.Key, to.Linked = true, true
			}
		}
	}
	return &Database{Tables: tables}
}

// Columns goes through every column, with its table and its position.
func (d *Database) Columns() iter.Seq2[*Table, int] {
	return func(yield func(*Table, int) bool) {
		for _, t := range d.Tables {
			for i := range t.Columns {
				if !yield(t, i) {
					return
				}
			}
		}
	}
}

// Find returns the column that somebody wrote as table.column, or as schema.table.column.
func (d *Database) Find(name string) (t *Table, column int, found bool) {
	for _, t := range d.Tables {
		for _, table := range []string{t.String(), t.Space + "." + t.Name} {
			rest, ok := strings.CutPrefix(name, table+".")
			if !ok {
				continue
			}
			if i := slices.IndexFunc(t.Columns, func(c Column) bool { return c.Name == rest }); i >= 0 {
				return t, i, true
			}
		}
	}
	return nil, 0, false
}

// Value is what is in one column of one row, as text. The zero Value is NULL.
type Value struct {
	Text  string
	Valid bool
}

// Row has one value for each column that is written, in the order of Table.Written.
type Row []Value

// Address says where a row is. Only the database that gave it knows how to read it.
type Address string

// Definition is what it takes to build an empty database with the same shape.
type Definition struct {
	// Before is run first: types, tables, functions.
	Before []Step
	// After is run when the rows are in: keys, indexes, references, triggers.
	After []Step
	// LeftOut is never run. It would connect the copy to other servers.
	LeftOut []Step
}

// Step makes one thing of the definition.
type Step struct {
	Kind string
	Name string
	// SQL can have a password in it. Show the kind and the name instead.
	SQL string
}

// Problem is a step that did not work, in a copy that was made anyway.
type Problem struct {
	Step Step
	Err  error
}
