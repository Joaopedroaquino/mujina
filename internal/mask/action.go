// Package mask hides values.
//
// Every function here is a calculation: a value goes in, another one comes out, and nothing is read
// or written anywhere. The same value always becomes the same thing within a copy, whatever the
// column it is in. That is what keeps a customer's orders with the customer.
package mask

import "github.com/Joaopedroaquino/mujina/internal/schema"

// Action is something that can be done to the values of a column.
type Action string

// The actions. Undecided is the zero value on purpose: a column that nobody decided about is not
// copied.
const (
	Undecided Action = ""

	// Keep copies the value as it is.
	Keep Action = "keep"
	// Listed keeps the values of a known list, and hides any other that shows up.
	Listed Action = "listed"
	// Short keeps values up to ShortLength characters, and hides the longer ones.
	Short Action = "short"

	// Shape changes letters into letters and digits into digits.
	Shape Action = "shape"
	// Digits changes the digits of a number. The sign and the size stay.
	Digits Action = "digits"
	// Shift moves the days of a row, all by the same amount.
	Shift Action = "shift"
	// Leaves hides the values inside a JSON document or hstore, and leaves its structure.
	Leaves Action = "leaves"
	// Identifier makes another UUID.
	Identifier Action = "identifier"
	// Network makes a private network address.
	Network Action = "network"
	// Hardware makes a hardware address that no company sells.
	Hardware Action = "hardware"
	// Empty leaves nothing inside.
	Empty Action = "empty"
	// Null leaves nothing at all.
	Null Action = "null"

	// Computed columns are not copied. The new database computes them, from values already hidden.
	Computed Action = "computed"
)

// ShortLength is the most characters that Short lets through. It fits the codes that people make up
// for airports, currencies, countries and seats, and few things that say who somebody is.
const ShortLength = 5

// Hides says that nothing of the original value is left to be read.
func (a Action) Hides() bool {
	//exhaustive:enforce
	switch a {
	case Shape, Digits, Shift, Leaves, Identifier, Network, Hardware, Empty, Null:
		return true
	case Undecided, Keep, Listed, Short, Computed:
	}
	return false
}

// Hiding is the action that hides a family of types. It is Undecided when there is none: a made up
// value of an enum is not one, and another true or false may be the same.
func Hiding(f schema.Family) Action {
	//exhaustive:enforce
	switch f {
	case schema.Text:
		return Shape
	case schema.Small, schema.Number, schema.Position:
		return Digits
	case schema.Day, schema.Moment:
		return Shift
	case schema.UUID:
		return Identifier
	case schema.JSON, schema.HStore:
		return Leaves
	case schema.Network:
		return Network
	case schema.Hardware:
		return Hardware
	case schema.Binary, schema.Search:
		return Empty
	case schema.Bool, schema.Enum, schema.Clock, schema.Unknown:
	}
	return Undecided
}
