package mask

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// Masker hides the values of one copy. It is not safe for concurrent use.
type Masker struct {
	secret []byte
	// taken says which value owns each result, so that two people do not become the same one.
	taken map[string]string
	// tries says how many results a value had to give up, when it is not zero.
	tries map[string]int
}

// New makes a Masker. Whoever has the secret can check a guess about a hidden value, so it should be
// random, and forgotten when the copy is done.
func New(secret []byte) *Masker {
	return &Masker{secret: secret, taken: map[string]string{}, tries: map[string]int{}}
}

// Func hides one value. The seed is the same for the whole row.
type Func func(v schema.Value, seed string) schema.Value

// Column returns the function that hides the values of a column. The list is for Listed.
func (m *Masker) Column(c *schema.Column, a Action, list []string) (Func, error) {
	hide, err := m.element(c.Family, a, list)
	if err != nil {
		return nil, fmt.Errorf("column %s: %w", c.Name, err)
	}
	if a == Null {
		return func(schema.Value, string) schema.Value { return schema.Value{} }, nil
	}
	// Positions are numbers all the way down, and some of their arrays are written in another way.
	if c.Array && a != Keep && a != Empty && c.Family != schema.Position {
		one := hide
		hide = func(s, seed string) string {
			return elements(s, func(e string) string { return one(e, seed) })
		}
	}
	return func(v schema.Value, seed string) schema.Value {
		if v.Valid {
			v.Text = hide(v.Text, seed)
		}
		return v
	}, nil
}

func (m *Masker) element(f schema.Family, a Action, list []string) (func(s, seed string) string, error) {
	//exhaustive:enforce
	switch a {
	case Keep, Null:
		return func(s, _ string) string { return s }, nil
	case Shape:
		return func(s, _ string) string { return m.Text(s) }, nil
	case Digits:
		return func(s, _ string) string { return m.Number(s) }, nil
	case Shift:
		return m.Days, nil
	case Leaves:
		if f == schema.HStore {
			return func(s, _ string) string { return m.HStore(s) }, nil
		}
		return func(s, _ string) string { return m.JSON(s) }, nil
	case Identifier:
		return func(s, _ string) string { return m.UUID(s) }, nil
	case Network:
		return func(s, _ string) string { return m.Network(s) }, nil
	case Hardware:
		return func(s, _ string) string { return m.Hardware(s) }, nil
	case Empty:
		return func(string, string) string { return "" }, nil
	case Short:
		return m.unless(f, func(s string) bool { return utf8.RuneCountInString(s) <= ShortLength })
	case Listed:
		known := make(map[string]bool, len(list))
		for _, v := range list {
			known[v] = true
		}
		return m.unless(f, func(s string) bool { return known[s] })
	case Computed, Undecided:
	}
	return nil, fmt.Errorf("nothing hides it with %q", a)
}

// unless keeps the values that are fine, and hides the rest the way their family is hidden.
func (m *Masker) unless(f schema.Family, fine func(string) bool) (func(s, seed string) string, error) {
	hide, err := m.element(f, Hiding(f), nil)
	if err != nil {
		return nil, err
	}
	return func(s, seed string) string {
		if fine(s) {
			return s
		}
		return hide(s, seed)
	}, nil
}

// dice returns the same numbers for the same words.
func (m *Masker) dice(words ...string) *rand.Rand {
	mac := hmac.New(sha256.New, m.secret)
	for _, w := range words {
		_, _ = fmt.Fprintf(mac, "%d:%s", len(w), w)
	}
	return rand.New(rand.NewChaCha8([32]byte(mac.Sum(nil))))
}

const (
	// longText is where two results are too unlikely to be the same to be worth the memory.
	longText = 100
	// manyTries is where there are probably no free results left, as with a column of single digits.
	manyTries = 200
)

// once hides a value with roll, and tries again when the result is the value itself or belongs to
// another value. Upper and lower case count as the same, because an index may think so.
func (m *Masker) once(kind, s string, roll func(r *rand.Rand) string) string {
	low := strings.ToLower(s)
	if len(s) > longText {
		return roll(m.dice(kind, low, "0"))
	}
	name := kind + ":" + low
	for try := m.tries[name]; ; try++ {
		out := roll(m.dice(kind, low, strconv.Itoa(try)))
		result := kind + ":" + strings.ToLower(out)
		owner, found := m.taken[result]
		free := !found || owner == low
		switch {
		case result != name && free, try >= 2*manyTries, result != name && try >= manyTries:
			if !found {
				m.taken[result] = low
			}
			if try > 0 {
				m.tries[name] = try
			}
			return out
		}
	}
}
