// Package copier makes the copy. It puts the other packages together, and it is the only place where
// a value that was read meets the function that hides it.
package copier

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"strings"
	"time"

	"github.com/Joaopedroaquino/mujina/internal/judge"
	"github.com/Joaopedroaquino/mujina/internal/mask"
	"github.com/Joaopedroaquino/mujina/internal/pick"
	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// Source is the database that people use. Nothing here can change it.
type Source interface {
	pick.Source
	// Schema describes the tables, and what the values are like.
	Schema(ctx context.Context) (*schema.Database, error)
	// Definition says how to build the database again.
	Definition(ctx context.Context) (schema.Definition, error)
	// Rows reads the rows at some addresses. A row is only good until the next one.
	Rows(ctx context.Context, t *schema.Table, rows []schema.Address) iter.Seq2[schema.Row, error]
}

// Target is the new database.
type Target interface {
	// Prepare builds what the rows need. The problems do not stop the copy, and the error does.
	Prepare(ctx context.Context, d schema.Definition) ([]schema.Problem, error)
	// Load writes the rows of a table.
	Load(ctx context.Context, t *schema.Table, rows iter.Seq2[schema.Row, error]) error
	// Finish builds what is better built when the rows are there.
	Finish(ctx context.Context, d schema.Definition) ([]schema.Problem, error)
	// Discard deletes what was made so far, or says why it did not.
	Discard(ctx context.Context) error
}

// Plan is what will happen to each column.
type Plan struct {
	Database *schema.Database
	Verdicts judge.Verdicts
}

// Look decides about every column, and changes nothing.
func Look(ctx context.Context, src Source, rules judge.Rules) (*Plan, error) {
	db, err := src.Schema(ctx)
	if err != nil {
		return nil, err
	}
	verdicts, err := judge.All(db, rules)
	if err != nil {
		return nil, err
	}
	return &Plan{Database: db, Verdicts: verdicts}, nil
}

// Options are the choices of a copy.
type Options struct {
	// Rows is how many rows of each table to start from. The rows that they need come too.
	Rows int
	// Start has the rows that somebody asked for. Then only what belongs to them comes, and what they
	// need. See pick.Rows.
	Start []pick.Start
	// Secret decides what each value becomes. See mask.New.
	Secret []byte
	// Doing is told what is being done, in a few words. It may be nil.
	Doing func(what string)
}

// Result is what was done.
type Result struct {
	Tables []TableResult
	// Problems are parts of the definition that did not work. The copy was made without them.
	Problems []schema.Problem
	// LeftOut are parts of the definition that were left out on purpose.
	LeftOut []schema.Step
}

// TableResult is about one table.
type TableResult struct {
	Table *schema.Table
	Rows  int
	// Hidden is how many values were changed or left out.
	Hidden int
	// Same is how many values had to be hidden and had nothing to hide: a zero, a dash, an empty text.
	Same int
	// More says that other rows belong to the start, and were left behind.
	More bool
	// Apart says that nothing connects the table to the start. Its rows can be of anybody.
	Apart bool
}

// ErrHalf is when a copy failed and what was made could not be deleted.
var ErrHalf = errors.New("half of the copy was left behind")

// Copy makes the copy. When it returns an error there is no copy, not even half of one, or the error is
// also ErrHalf.
func Copy(ctx context.Context, src Source, dst Target, plan *Plan, o Options) (result *Result, err error) {
	if err := plan.Verdicts.Undecided(plan.Database); err != nil {
		return nil, err
	}
	doing := func(what string, args ...any) {
		if o.Doing != nil {
			o.Doing(fmt.Sprintf(what, args...))
		}
	}
	defer func() {
		if err == nil {
			return
		}
		// Whoever gave up on the copy still wants the half of it gone.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if e := dst.Discard(ctx); e != nil {
			err = fmt.Errorf("%w. %w: %w", err, ErrHalf, e)
		}
	}()

	doing("reading how it is built")
	definition, err := src.Definition(ctx)
	if err != nil {
		return nil, err
	}
	doing("choosing the rows")
	selection, err := pick.Rows(ctx, src, plan.Database, o.Rows, o.Start)
	if err != nil {
		return nil, err
	}
	doing("building the tables")
	problems, err := dst.Prepare(ctx, definition)
	if err != nil {
		return nil, err
	}

	result = &Result{Problems: problems, LeftOut: definition.LeftOut}
	masker := mask.New(o.Secret)
	for _, t := range plan.Database.Tables {
		doing("copying %s", t)
		c, err := newCurtain(masker, t, plan.Verdicts[t])
		if err != nil {
			return nil, fmt.Errorf("table %s: %w", t, err)
		}
		if err := dst.Load(ctx, t, c.over(src.Rows(ctx, t, selection.Rows[t]))); err != nil {
			return nil, fmt.Errorf("copying %s: %w", t, err)
		}
		c.result.More, c.result.Apart = selection.Cut[t], selection.Apart[t]
		result.Tables = append(result.Tables, c.result)
	}

	doing("building the keys and the indexes")
	problems, err = dst.Finish(ctx, definition)
	if err != nil {
		return nil, err
	}
	result.Problems = append(result.Problems, problems...)
	return result, nil
}

// curtain hides the rows of one table as they go by.
type curtain struct {
	hide   []mask.Func
	hides  []bool
	key    []int
	result TableResult
}

func newCurtain(m *mask.Masker, t *schema.Table, verdicts []judge.Verdict) (*curtain, error) {
	c := &curtain{result: TableResult{Table: t}}
	for i, column := range t.Written() {
		hide, err := m.Column(column, verdicts[i].Action, verdicts[i].List)
		if err != nil {
			return nil, err
		}
		if column.Primary {
			c.key = append(c.key, len(c.hide))
		}
		c.hide = append(c.hide, hide)
		c.hides = append(c.hides, verdicts[i].Action.Hides())
	}
	return c, nil
}

// over returns the same rows, hidden.
func (c *curtain) over(rows iter.Seq2[schema.Row, error]) iter.Seq2[schema.Row, error] {
	return func(yield func(schema.Row, error) bool) {
		for row, err := range rows {
			if err != nil {
				yield(nil, err)
				return
			}
			seed := c.seed(row)
			for i, v := range row {
				row[i] = c.hide[i](v, seed)
				switch {
				case !c.hides[i] || !v.Valid:
				case row[i] == v:
					c.result.Same++
				default:
					c.result.Hidden++
				}
			}
			c.result.Rows++
			if !yield(row, nil) {
				return
			}
		}
	}
}

// seed is what makes a row different from the others: its key, or all of it when there is no key.
func (c *curtain) seed(row schema.Row) string {
	s := strings.Builder{}
	s.WriteString(c.result.Table.String())
	write := func(v schema.Value) { _, _ = fmt.Fprintf(&s, "|%d:%s", len(v.Text), v.Text) }
	for _, i := range c.key {
		write(row[i])
	}
	if len(c.key) == 0 {
		for _, v := range row {
			write(v)
		}
	}
	return s.String()
}
