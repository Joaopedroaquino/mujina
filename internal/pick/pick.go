// Package pick chooses which rows go into the copy.
//
// A small piece of a database is only useful when nothing in it points to a row that was left behind.
// So it takes a few rows of each table, and then every row that they point to, and every row that
// those point to, until there is nothing missing.
package pick

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// Source answers what has to be asked to a database.
type Source interface {
	// Newest returns up to n rows of a table. They are the last ones when the table can tell.
	Newest(ctx context.Context, t *schema.Table, n int) ([]schema.Address, error)
	// Parents returns the rows that these ones point to.
	Parents(ctx context.Context, t *schema.Table, r schema.Reference, rows []schema.Address) ([]schema.Address, error)
}

// Selection has the rows that were chosen in each table.
type Selection map[*schema.Table][]schema.Address

// batch is how many rows are asked about at once.
const batch = 2000

// Rows chooses up to n rows of each table, and all the rows that they need.
func Rows(ctx context.Context, src Source, db *schema.Database, n int) (Selection, error) {
	chosen := map[*schema.Table]map[schema.Address]bool{}
	pending := map[*schema.Table][]schema.Address{}
	add := func(t *schema.Table, rows []schema.Address) {
		if chosen[t] == nil {
			chosen[t] = map[schema.Address]bool{}
		}
		for _, r := range rows {
			if !chosen[t][r] {
				chosen[t][r] = true
				pending[t] = append(pending[t], r)
			}
		}
	}

	for _, t := range db.Tables {
		rows, err := src.Newest(ctx, t, n)
		if err != nil {
			return nil, fmt.Errorf("choosing rows of %s: %w", t, err)
		}
		add(t, rows)
	}

	// Tables may point to each other in circles, and to themselves. It ends because each row is only
	// followed once.
	for len(pending) > 0 {
		for _, t := range db.Tables {
			rows := pending[t]
			delete(pending, t)
			for some := range slices.Chunk(rows, batch) {
				for _, r := range t.References {
					parents, err := src.Parents(ctx, t, r, some)
					if err != nil {
						return nil, fmt.Errorf("following %s to %s: %w", t, r.Table, err)
					}
					add(r.Table, parents)
				}
			}
		}
	}

	selection := Selection{}
	for t, rows := range chosen {
		selection[t] = slices.Sorted(maps.Keys(rows))
	}
	return selection, nil
}
