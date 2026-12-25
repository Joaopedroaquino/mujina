package judge

import (
	"bufio"
	"embed"
	"fmt"
	"strings"
	"unicode"
)

// files has one list of words for each language. All of them are used at once, because nobody should
// have to say which language a database is in.
//
//go:embed words/*.txt
var files embed.FS

// The parts of a file of words.
const (
	// person is for texts that say who somebody is, or that somebody wrote.
	person = "person"
	// secret is for values that must be hidden even when they are numbers or days.
	secret = "secret"
	// label is for columns that put rows into groups.
	label = "label"
	// value is for what is written in those columns.
	value = "value"
)

// vocabulary has the words of each part. A word can be more than one word, as in "tax id".
type vocabulary map[string][][]string

var words = mustLoad()

func mustLoad() vocabulary {
	v, err := load()
	if err != nil {
		panic(err) // the files are part of the program
	}
	return v
}

func load() (vocabulary, error) {
	v := vocabulary{person: nil, secret: nil, label: nil, value: nil}
	list, err := files.ReadDir("words")
	if err != nil {
		return nil, err
	}
	for _, f := range list {
		text, err := files.ReadFile("words/" + f.Name())
		if err != nil {
			return nil, err
		}
		part := ""
		lines := bufio.NewScanner(strings.NewReader(string(text)))
		for n := 1; lines.Scan(); n++ {
			line := strings.TrimSpace(lines.Text())
			switch {
			case line == "" || line[0] == '#':
			case line[0] == '[':
				part = strings.Trim(line, "[]")
				if _, found := v[part]; !found {
					return nil, fmt.Errorf("words/%s:%d: there is no part called %q", f.Name(), n, part)
				}
			case part == "":
				return nil, fmt.Errorf("words/%s:%d: %q comes before the first part", f.Name(), n, line)
			case line != plain(line):
				return nil, fmt.Errorf("words/%s:%d: write %q as %q", f.Name(), n, line, plain(line))
			default:
				v[part] = append(v[part], strings.Fields(line))
			}
		}
	}
	return v, nil
}

// find returns the longest words of a part that are in the name, as they are in the name.
func (v vocabulary) find(part string, name []string) (found []string, at int) {
	for _, want := range v[part] {
		for i := 0; i+len(want) <= len(name); i++ {
			if len(want) > len(found) && matches(want, name[i:i+len(want)]) {
				found, at = name[i:i+len(want)], i
			}
		}
	}
	return found, at
}

func matches(want, name []string) bool {
	for i := range want {
		if !matchesWord(want[i], name[i]) {
			return false
		}
	}
	return true
}

// matchesWord accepts the plural, and anything where the word has a star.
func matchesWord(want, word string) bool {
	core := strings.Trim(want, "*")
	before, after := strings.HasPrefix(want, "*"), strings.HasSuffix(want, "*")
	switch {
	case word == core || word == core+"s" || word == core+"es":
		return true
	case before && after:
		return strings.Contains(word, core)
	case before:
		return strings.HasSuffix(strings.TrimSuffix(word, "s"), core)
	case after:
		return strings.HasPrefix(word, core)
	}
	return false
}

// split takes a name apart: customerEmail, customer_email and "Customer E-mail 2" have words in them.
func split(name string) []string {
	var out []string
	var word []rune
	end := func() {
		if len(word) > 0 {
			out = append(out, plain(string(word)))
			word = word[:0]
		}
	}
	all := []rune(name)
	for i, c := range all {
		switch {
		case !unicode.IsLetter(c):
			end()
			continue
		case unicode.IsUpper(c) && i > 0:
			lowBefore := unicode.IsLower(all[i-1])
			lowAfter := i+1 < len(all) && unicode.IsLower(all[i+1])
			if lowBefore || lowAfter && unicode.IsUpper(all[i-1]) {
				end()
			}
		}
		word = append(word, c)
	}
	end()
	return out
}

var accents = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u", "ç", "c", "ñ", "n",
)

// plain is a word in lower case, without accents. Programmers leave them out of names.
func plain(s string) string { return accents.Replace(strings.ToLower(s)) }
