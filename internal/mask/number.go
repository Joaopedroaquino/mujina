package mask

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"time"
)

// Number changes the digits of a number, or of a list of them. The sign, the point and the amount of
// digits stay, so the result fits where the original did. Zero stays zero.
func (m *Masker) Number(s string) string {
	if !strings.ContainsAny(s, "123456789") {
		return s
	}
	return m.once("number", s, func(r *rand.Rand) string { return digits(s, r) })
}

func digits(s string, r *rand.Rand) string {
	out := []byte(s)
	for i := 0; i < len(out); {
		if !isDigit(out[i]) {
			i++
			continue
		}
		end := i
		for end < len(out) && isDigit(out[end]) {
			end++
		}
		// The power in 1.5e-07 stays: another one could be too large for the type.
		if i > 0 && (out[i-1] == 'e' || i > 1 && out[i-2] == 'e') {
			i = end
			continue
		}
		fraction := i > 0 && out[i-1] == '.'
		for at := i; at < end; at++ {
			if at > i || fraction {
				out[at] = '0' + byte(r.IntN(10))
			} else if out[at] != '0' {
				out[at] = '1' + byte(r.IntN(first(out[at], end-i)))
			}
		}
		i = end
	}
	return string(out)
}

// first says how many digits the first one can become, from 1 up. A number with as many digits as the
// largest of its type must not grow: 32767, 2147483647 and 9223372036854775807 are the largest.
func first(digit byte, size int) int {
	if size == 5 || size == 10 || size == 19 {
		return max(1, int(digit-'1'))
	}
	return 9
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// mostDays is how far a day can go. It is enough to lose a birthday, and keeps the season.
const mostDays = 60

var day = regexp.MustCompile(`\d{4,}-\d{2}-\d{2}`)

// Days moves every day in the text by the same amount, which depends only on the seed. In a row, what
// happened first still happened first.
func (m *Masker) Days(s, seed string) string {
	r := m.dice("days", seed)
	move := 1 + r.IntN(mostDays)
	if r.IntN(2) == 0 {
		move = -move
	}
	return day.ReplaceAllStringFunc(s, func(found string) string {
		t, err := time.Parse(time.DateOnly, found)
		if err != nil {
			return "2000-01-01"
		}
		return t.AddDate(0, 0, move).Format(time.DateOnly)
	})
}
