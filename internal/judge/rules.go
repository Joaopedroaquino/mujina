package judge

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// Rule is what a person said about one column.
type Rule struct {
	// Column is table.column, or schema.table.column.
	Column string
	Keep   bool
}

// Rules is everything that people said.
type Rules []Rule

// ParseRules reads a file with one rule on each line:
//
//	keep orders.status   # nobody is called "paid"
//	hide users.nickname
func ParseRules(r io.Reader) (Rules, error) {
	var rules Rules
	lines := bufio.NewScanner(r)
	for n := 1; lines.Scan(); n++ {
		line, _, _ := strings.Cut(lines.Text(), "#")
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		if len(words) != 2 || words[0] != "keep" && words[0] != "hide" {
			return nil, fmt.Errorf("line %d: write \"keep table.column\" or \"hide table.column\"", n)
		}
		rules = append(rules, Rule{Column: words[1], Keep: words[0] == "keep"})
	}
	return rules, lines.Err()
}

// match finds the column of each rule. A rule about a column that is not there is an error, because a
// wrong letter in a "hide" would leave the right column readable.
func (r Rules) match(db *schema.Database) (map[place]Rule, error) {
	names := map[string]place{}
	for t, i := range db.Columns() {
		names[t.String()+"."+t.Columns[i].Name] = place{t, i}
		names[t.Space+"."+t.Name+"."+t.Columns[i].Name] = place{t, i}
	}
	said := map[place]Rule{}
	for _, rule := range r {
		at, found := names[rule.Column]
		if !found {
			return nil, fmt.Errorf("there is no column called %s", rule.Column)
		}
		if before, twice := said[at]; twice && before.Keep != rule.Keep {
			return nil, fmt.Errorf("one rule keeps and another hides %s", at)
		}
		said[at] = rule
	}
	return said, nil
}
