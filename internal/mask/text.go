package mask

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"unicode"
)

var (
	wholeUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
	wholeDay  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}([T ]\d{2}:\d{2}[\d:.,]*( ?(Z|UTC|[+-]\d{2}(:?\d{2})?))?)?$`)
	// scheme is kept, so that an address on the web is still one.
	scheme = regexp.MustCompile(`(?i)\bhttps?://`)
	// ending is the last part of the name of a computer, in an e-mail or in an address on the web.
	ending = regexp.MustCompile(`(?i)((?:@|https?://)[^\s/@:?#"'<>]*\.)(\pL{2,})`)
)

// Text changes letters into letters and digits into digits. Vowels stay vowels, so that a name can
// still be said, and everything that is not a letter or a digit stays.
//
// What programs read keeps working: a UUID becomes a UUID, a day becomes a day, and an e-mail stays
// an e-mail, at an address that cannot exist.
func (m *Masker) Text(s string) string {
	switch {
	case !hasSomething(s):
		return s
	case wholeUUID.MatchString(s):
		return m.UUID(s)
	case wholeDay.MatchString(s):
		return m.Days(s, s)
	}
	return m.once("text", s, func(r *rand.Rand) string { return shape(s, r) })
}

func shape(s string, r *rand.Rand) string {
	var out strings.Builder
	out.Grow(len(s))
	from := 0
	for _, at := range scheme.FindAllStringIndex(s, -1) {
		out.WriteString(words(s[from:at[0]], r))
		out.WriteString(s[at[0]:at[1]])
		from = at[1]
	}
	out.WriteString(words(s[from:], r))

	// No real address on the internet ends in z's, so a test that sends e-mails reaches nobody.
	return ending.ReplaceAllStringFunc(out.String(), func(found string) string {
		dot := strings.LastIndexByte(found, '.') + 1
		return found[:dot] + strings.Repeat("z", len([]rune(found[dot:])))
	})
}

var word = regexp.MustCompile(`[\pL\pN]+`)

// words changes each word by itself. By chance, Helena could become Helema. Nobody would trust that,
// so a word that kept more than half of its letters gets other ones.
func words(s string, r *rand.Rand) string {
	return word.ReplaceAllStringFunc(s, func(w string) string {
		before := []rune(w)
		after := make([]rune, len(before))
		for range manyTries {
			same := 0
			for i, c := range before {
				if after[i] = letter(c, r); after[i] == c {
					same++
				}
			}
			if len(before) < 4 || same <= len(before)/2 {
				break
			}
		}
		return string(after)
	})
}

const (
	vowels     = "aeiou"
	consonants = "bcdfghjklmnpqrstvwxyz"
	accented   = "áàâãäéèêëíìîïóòôõöúùûü"
)

// letter returns another character of the same kind.
func letter(c rune, r *rand.Rand) rune {
	low := unicode.ToLower(c)
	switch {
	case c >= '0' && c <= '9':
		return '0' + rune(r.IntN(10))
	case strings.ContainsRune(vowels, low):
		return sameCase(c, pick(vowels, r))
	case low >= 'a' && low <= 'z':
		return sameCase(c, pick(consonants, r))
	case strings.ContainsRune(accented, low):
		return sameCase(c, pick(accented, r))
	case unicode.Is(unicode.Latin, c):
		return sameCase(c, pick(consonants, r))
	case unicode.IsDigit(c):
		return '0' + rune(r.IntN(10))
	case unicode.Is(unicode.Han, c):
		return between('一', '龥', r)
	case unicode.Is(unicode.Hangul, c):
		return between('가', '힣', r)
	case unicode.IsLetter(c):
		return neighbour(c, r)
	}
	return c
}

func pick(from string, r *rand.Rand) rune {
	all := []rune(from)
	return all[r.IntN(len(all))]
}

func between(first, last rune, r *rand.Rand) rune {
	return first + rune(r.IntN(int(last-first)+1))
}

func sameCase(as, c rune) rune {
	if unicode.IsUpper(as) {
		return unicode.ToUpper(c)
	}
	return c
}

// neighbour returns a letter of the same alphabet. Alphabets are written close together, so it looks
// at the 64 characters around this one.
func neighbour(c rune, r *rand.Rand) rune {
	first := c &^ 63
	for range 256 {
		n := first + rune(r.IntN(64))
		if unicode.IsLetter(n) && unicode.IsUpper(n) == unicode.IsUpper(c) {
			return n
		}
	}
	return 'x'
}

// hasSomething says whether there is anything to hide. A dash has nothing.
func hasSomething(s string) bool {
	return strings.ContainsFunc(s, func(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) })
}
