package judge

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Joaopedroaquino/mujina/internal/mask"
	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// Verdicts has one verdict for each column of each table, in the same order.
type Verdicts map[*schema.Table][]Verdict

// All judges a whole database. The rules win over Mujina, and columns that point to each other always
// get the same verdict: if only one end were hidden, the reference would point to nothing.
func All(db *schema.Database, rules Rules) (Verdicts, error) {
	said, err := rules.match(db)
	if err != nil {
		return nil, err
	}
	all := Verdicts{}
	for _, t := range db.Tables {
		all[t] = make([]Verdict, len(t.Columns))
		for i := range t.Columns {
			all[t][i] = Column(&t.Columns[i])
		}
	}
	for _, group := range linked(db) {
		v, err := together(group, all, said)
		if err != nil {
			return nil, err
		}
		for _, at := range group {
			if !at.table.Columns[at.column].Generated {
				all[at.table][at.column] = v(at)
			}
		}
	}
	return all, nil
}

// place is one column of one table.
type place struct {
	table  *schema.Table
	column int
}

func (p place) String() string { return p.table.String() + "." + p.table.Columns[p.column].Name }

// linked returns the columns in groups. Two columns are in the same one when a chain of references
// connects them, so most groups have a single column.
func linked(db *schema.Database) [][]place {
	leader := map[place]place{}
	var find func(p place) place
	find = func(p place) place {
		if up, ok := leader[p]; ok && up != p {
			leader[p] = find(up)
			return leader[p]
		}
		return p
	}
	for _, t := range db.Tables {
		for _, r := range t.References {
			for n := range r.From {
				leader[find(place{t, r.From[n]})] = find(place{r.Table, r.To[n]})
			}
		}
	}
	index := map[place]int{}
	var groups [][]place
	for t, i := range db.Columns() {
		top := find(place{t, i})
		n, found := index[top]
		if !found {
			n = len(groups)
			index[top] = n
			groups = append(groups, nil)
		}
		groups[n] = append(groups[n], place{t, i})
	}
	return groups
}

// together finds the verdict of a group: what a rule says, or else what hides the most.
func together(group []place, all Verdicts, said map[place]Rule) (func(place) Verdict, error) {
	var by *place
	for _, at := range group {
		if _, ok := said[at]; !ok {
			continue
		}
		if by != nil && said[*by].Keep != said[at].Keep {
			return nil, fmt.Errorf("one rule keeps and another hides %s and %s, and one points to the other", *by, at)
		}
		if by == nil {
			by = &at
		}
	}

	if by != nil {
		return func(at place) Verdict {
			reason := "you said so"
			if at != *by {
				reason = fmt.Sprintf("it goes with %s, and you said so", *by)
			}
			if said[*by].Keep {
				return Verdict{Action: mask.Keep, Reason: reason, Yours: true}
			}
			v := hide(&at.table.Columns[at.column], reason)
			v.Yours = true
			return v
		}, nil
	}

	most := group[0]
	for _, at := range group[1:] {
		if strength(all[at.table][at.column]) > strength(all[most.table][most.column]) {
			most = at
		}
	}
	winner := all[most.table][most.column]
	if at := slices.IndexFunc(group, func(p place) bool { return all[p.table][p.column].placed }); at >= 0 {
		if winner.named {
			reason := fmt.Sprintf("%s, but it goes with %s, which says where the row is stored", winner.Reason, group[at])
			return func(place) Verdict { return Verdict{Reason: reason} }, nil
		}
		most = group[at]
		winner = all[most.table][most.column]
	}
	if winner.Action == mask.Listed {
		winner.List = nil
		for _, at := range group {
			winner.List = append(winner.List, all[at.table][at.column].List...)
		}
	}
	return func(at place) Verdict {
		v := winner
		if own := all[at.table][at.column]; own.Action != winner.Action {
			v.Reason = fmt.Sprintf("it goes with %s: %s", most, winner.Reason)
		} else if own.Action != mask.Listed {
			v.Reason = own.Reason
		}
		return v
	}, nil
}

// strength is how much a verdict hides. A verdict that stops the copy is the strongest.
func strength(v Verdict) int {
	switch {
	case v.Action == mask.Undecided:
		return 6
	case v.Action == mask.Null:
		return 5
	case v.Action.Hides() && v.named:
		return 4
	case v.Action.Hides():
		return 3
	case v.Action == mask.Short:
		return 2
	case v.Action == mask.Listed:
		return 1
	}
	return 0
}

// ErrUndecided is about columns that Mujina can neither keep nor hide by itself.
var ErrUndecided = errors.New("somebody has to decide")

// Undecided returns an error with every column that stops the copy, or nil.
func (v Verdicts) Undecided(db *schema.Database) error {
	var all []error
	for t, i := range db.Columns() {
		if one := v[t][i]; one.Action == mask.Undecided {
			at := place{t, i}
			all = append(all, fmt.Errorf("%w about %s: %s. If it is harmless, add --keep %s", ErrUndecided, at, one.Reason, at))
		}
	}
	return errors.Join(all...)
}
