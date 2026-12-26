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
	// Having returns up to n rows with a value in a column, the last ones first.
	Having(ctx context.Context, t *schema.Table, column int, value string, n int) ([]schema.Address, error)
	// Parents returns the rows that these ones point to.
	Parents(ctx context.Context, t *schema.Table, r schema.Reference, rows []schema.Address) ([]schema.Address, error)
	// Children returns up to n rows of a table that point to these ones, the last ones first. The
	// reference is of the table, and the rows are of the one that it points to.
	Children(ctx context.Context, t *schema.Table, r schema.Reference, rows []schema.Address, n int) ([]schema.Address, error)
}

// Selection is what was chosen.
type Selection struct {
	// Rows has the ones of each table, in order.
	Rows map[*schema.Table][]schema.Address
	// Cut has the tables where more rows belong to the start than the ones that came.
	Cut map[*schema.Table]bool
	// Apart has the tables that no reference connects to the start. Their last rows came, and they can
	// be of anybody.
	Apart map[*schema.Table]bool
}

// batch is how many rows are asked about at once.
const batch = 2000

// Rows chooses up to n rows of each table, and all the rows that they need. With a start, it chooses
// up to n rows of each table among what belongs to it.
//
// What belongs to a customer are the orders that point to the customer, and the items that point to
// those orders. Then come the products that the items need, and it stops there. If it also took what
// points to a product, it would come back with the orders of everybody else.
func Rows(ctx context.Context, src Source, db *schema.Database, n int, start []Start) (*Selection, error) {
	c := &choice{src: src, db: db, chosen: map[*schema.Table]map[schema.Address]bool{}, pending: map[*schema.Table][]schema.Address{}}
	s := &Selection{Rows: map[*schema.Table][]schema.Address{}, Cut: map[*schema.Table]bool{}, Apart: map[*schema.Table]bool{}}
	for _, one := range start {
		c.add(one.Table, one.Rows)
		if one.More {
			s.Cut[one.Table] = true
		}
	}
	if err := c.down(ctx, n, s.Cut); err != nil {
		return nil, err
	}

	near := connected(db, start)
	for _, t := range db.Tables {
		if near[t] {
			continue
		}
		if len(start) > 0 {
			s.Apart[t] = true
		}
		rows, err := src.Newest(ctx, t, n)
		if err != nil {
			return nil, fmt.Errorf("choosing rows of %s: %w", t, err)
		}
		c.add(t, rows)
	}
	if err := c.up(ctx); err != nil {
		return nil, err
	}
	for t, rows := range c.chosen {
		s.Rows[t] = slices.Sorted(maps.Keys(rows))
	}
	return s, nil
}

// choice is a selection that is being made.
type choice struct {
	src    Source
	db     *schema.Database
	chosen map[*schema.Table]map[schema.Address]bool
	// pending has the rows that were chosen and not followed yet.
	pending map[*schema.Table][]schema.Address
}

func (c *choice) add(t *schema.Table, rows []schema.Address) {
	if c.chosen[t] == nil {
		c.chosen[t] = map[schema.Address]bool{}
	}
	for _, r := range rows {
		if !c.chosen[t][r] {
			c.chosen[t][r] = true
			c.pending[t] = append(c.pending[t], r)
		}
	}
}

// follow goes through the rows that are pending, and through the ones that it adds on the way. Tables
// may point to each other in circles, and to themselves. It ends because each row is only followed once.
func (c *choice) follow(step func(t *schema.Table, rows []schema.Address) error) error {
	for len(c.pending) > 0 {
		for _, t := range c.db.Tables {
			rows := c.pending[t]
			delete(c.pending, t)
			for some := range slices.Chunk(rows, batch) {
				if err := step(t, some); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// up adds every row that the chosen ones need.
func (c *choice) up(ctx context.Context) error {
	for t, rows := range c.chosen {
		c.pending[t] = slices.Sorted(maps.Keys(rows))
	}
	return c.follow(func(t *schema.Table, rows []schema.Address) error {
		for _, r := range t.References {
			parents, err := c.src.Parents(ctx, t, r, rows)
			if err != nil {
				return fmt.Errorf("following %s to %s: %w", t, r.Table, err)
			}
			c.add(r.Table, parents)
		}
		return nil
	})
}

// down adds what belongs to the chosen rows, until a table has n of them. It says which tables had more.
func (c *choice) down(ctx context.Context, n int, cut map[*schema.Table]bool) error {
	return c.follow(func(parent *schema.Table, rows []schema.Address) error {
		for _, t := range c.db.Tables {
			for _, r := range t.References {
				if r.Table != parent || cut[t] {
					continue
				}
				// To ask for one more than what fits is how to know that there are more.
				limit := max(n, len(c.chosen[t]))
				children, err := c.src.Children(ctx, t, r, rows, limit+1)
				if err != nil {
					return fmt.Errorf("finding what %s has in %s: %w", parent, t, err)
				}
				for _, one := range children {
					if len(c.chosen[t]) >= limit && !c.chosen[t][one] {
						cut[t] = true
						break
					}
					c.add(t, []schema.Address{one})
				}
			}
		}
		return nil
	})
}

// connected has the tables that a chain of references connects to the start, in any direction.
func connected(db *schema.Database, start []Start) map[*schema.Table]bool {
	near := map[*schema.Table]bool{}
	for _, one := range start {
		near[one.Table] = true
	}
	for before := -1; before != len(near); {
		before = len(near)
		for _, t := range db.Tables {
			for _, r := range t.References {
				if near[t] || near[r.Table] {
					near[t], near[r.Table] = true, true
				}
			}
		}
	}
	return near
}
