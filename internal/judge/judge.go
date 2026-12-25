// Package judge decides, for each column, whether it is harmless.
//
// It only looks at names, types and a summary of the values, and it reads and writes nothing. When it
// does not know, it hides. A mistake must cost a dull copy, and not somebody's phone number.
package judge

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Joaopedroaquino/mujina/internal/mask"
	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// Verdict is what happens to a column, and why.
type Verdict struct {
	Action mask.Action
	// Reason is for people. It never has a value from the database in it.
	Reason string
	// List has the values that mask.Listed lets through. They are real data: do not show them.
	List []string
	// Yours says that a rule decided, and not Mujina.
	Yours bool

	// named says that the name of the column is what makes it personal.
	named bool
	// placed says that the value cannot change, because it says where the row is stored.
	placed bool
}

// Column judges one column by itself, with nothing said about it by anybody.
//
// The questions are in order, and the first one with an answer decides. The last answer is always to
// hide, so a new question can only be about what is harmless, or about what comes before one.
func Column(c *schema.Column) Verdict {
	name := split(c.Name)
	for _, ask := range []func(*schema.Column, []string) (Verdict, bool){
		computed,
		closed,
		sensitive,
		placed,
		limited,
		identifier,
		shortKey,
		event,
		smallNumber,
		group,
	} {
		if v, ok := ask(c, name); ok {
			return v
		}
	}
	return hide(c, "nothing says that it is harmless")
}

func keep(reason string) (Verdict, bool) { return Verdict{Action: mask.Keep, Reason: reason}, true }

func hide(c *schema.Column, reason string) Verdict {
	a := mask.Hiding(c.Family)
	if a != mask.Undecided {
		return Verdict{Action: a, Reason: reason}
	}
	if c.Nullable {
		return Verdict{Action: mask.Null, Reason: fmt.Sprintf("nothing hides the type %s, so it is left out", c.Type)}
	}
	return Verdict{Reason: fmt.Sprintf("nothing hides the type %s, and it cannot be left out", c.Type)}
}

func computed(c *schema.Column, _ []string) (Verdict, bool) {
	return Verdict{Action: mask.Computed, Reason: "the database computes it from the other columns"}, c.Generated
}

func closed(c *schema.Column, _ []string) (Verdict, bool) {
	switch c.Family {
	case schema.Bool:
		return keep("true or false")
	case schema.Enum:
		return keep("a closed list of values")
	}
	return Verdict{}, false
}

// sensitive finds the words that make a column personal. A number that ends in "id" points to a row,
// even when the row has a phone, unless the whole expression is about a document, as in "tax id".
func sensitive(c *schema.Column, name []string) (Verdict, bool) {
	found, at := words.find(secret, name)
	if found != nil && canIdentify(c) {
		before, after := at > 0 && name[0] == "id", at+len(found) < len(name) && name[len(name)-1] == "id"
		if before || after {
			found = nil
		}
	}
	if found == nil && c.Family == schema.Text && len(c.Allowed) == 0 {
		found, _ = words.find(person, name)
	}
	if found == nil {
		return Verdict{}, false
	}
	reason := fmt.Sprintf("the name says %q", strings.Join(found, " "))
	if c.Partition {
		return Verdict{Reason: reason + ", but it says where the row is stored"}, true
	}
	v := hide(c, reason)
	v.named = true
	return v, true
}

// placed is about the columns that say in which partition a row goes. A row with another value could
// have no place to go.
func placed(c *schema.Column, _ []string) (Verdict, bool) {
	return Verdict{Action: mask.Keep, Reason: "it says where the row is stored", placed: true}, c.Partition
}

func limited(c *schema.Column, _ []string) (Verdict, bool) {
	reason := "the schema only lets a few values in"
	return Verdict{Action: mask.Listed, List: c.Allowed, Reason: reason}, len(c.Allowed) > 0
}

func identifier(c *schema.Column, name []string) (Verdict, bool) {
	named := len(name) > 0 && (name[0] == "id" || name[len(name)-1] == "id")
	if canIdentify(c) && (c.Primary || c.Linked || named) {
		return keep("it identifies a row, and not a person")
	}
	return Verdict{}, false
}

func canIdentify(c *schema.Column) bool {
	return c.Family == schema.Small || c.Family == schema.Number || c.Family == schema.UUID
}

func shortKey(c *schema.Column, _ []string) (Verdict, bool) {
	short := c.Facts.Counted > 0 && c.Facts.Longest <= mask.ShortLength
	return Verdict{Action: mask.Short, Reason: "a short code in a key"}, c.Family == schema.Text && c.Key && short
}

func event(c *schema.Column, _ []string) (Verdict, bool) {
	switch c.Family {
	case schema.Moment:
		return keep("it says when something happened")
	case schema.Clock:
		return keep("a time without a day")
	}
	return Verdict{}, false
}

func smallNumber(c *schema.Column, _ []string) (Verdict, bool) {
	if c.Family == schema.Small {
		return keep("too small to be a phone or a document")
	}
	return Verdict{}, false
}

// repeats is how many times each value has to show up, on average, for a column to be a group.
const repeats = 20

// group is about columns that put rows into groups, as a status does. People repeat too, in a column
// that says who took care of an order. So the name or one of the values must be a word for a group.
func group(c *schema.Column, name []string) (Verdict, bool) {
	n := len(c.Facts.Values)
	if n == 0 || n > schema.Few || c.Facts.Counted < n*repeats {
		return Verdict{}, false
	}
	groups := Verdict{Action: mask.Listed, List: c.Facts.Values, Reason: "a few values that repeat a lot"}
	switch c.Family {
	case schema.Number:
		return groups, true
	case schema.Text:
		found, _ := words.find(label, name)
		for _, v := range c.Facts.Values {
			if !looksLikeLabel(v) {
				return Verdict{}, false
			}
			if w, _ := words.find(value, split(v)); len(w) == len(split(v)) && w != nil {
				found = w
			}
		}
		return groups, found != nil
	}
	return Verdict{}, false
}

// looksLikeLabel refuses what no group is called: an e-mail, a number with many digits, a sentence.
func looksLikeLabel(s string) bool {
	digits := 0
	for _, c := range s {
		if c == '@' {
			return false
		}
		if unicode.IsDigit(c) {
			digits++
		}
	}
	return digits < 4 && utf8.RuneCountInString(s) <= 30 && len(strings.Fields(s)) <= 4
}
