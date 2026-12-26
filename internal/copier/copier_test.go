package copier

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Joaopedroaquino/mujina/internal/judge"
	"github.com/Joaopedroaquino/mujina/internal/pick"
	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// town is a source in memory: people who live in houses.
type town struct {
	people, houses *schema.Table
	rows           map[*schema.Table][]schema.Row
	broken         error
}

func newTown() *town {
	houses := &schema.Table{Name: "houses", Primary: []int{0}, Columns: []schema.Column{
		{Name: "id", Family: schema.Small}, {Name: "address", Family: schema.Text},
	}}
	people := &schema.Table{Name: "people", Primary: []int{0}, Columns: []schema.Column{
		{Name: "email", Family: schema.Text},
		{Name: "initials", Family: schema.Text, Generated: true},
		{Name: "born", Family: schema.Day},
		{Name: "married", Family: schema.Day},
		{Name: "house", Family: schema.Small},
		{Name: "shape", Type: "geometry", Family: schema.Unknown, Nullable: true},
	}, References: []schema.Reference{{From: []int{4}, Table: houses, To: []int{0}}}}
	v := func(all ...string) (r schema.Row) {
		for _, s := range all {
			r = append(r, schema.Value{Text: s, Valid: s != "NULL"})
		}
		return r
	}
	return &town{people: people, houses: houses, rows: map[*schema.Table][]schema.Row{
		houses: {v("1", "Rua das Flores, 10"), v("2", "Rua do Sol, 5"), v("3", "-")},
		people: {v("ana@acme.com", "1990-05-17", "2015-05-18", "3", "POINT"), v("rui@acme.com", "1985-01-02", "NULL", "2", "NULL")},
	}}
}

func (s *town) Schema(context.Context) (*schema.Database, error) {
	return schema.New([]*schema.Table{s.houses, s.people}), nil
}

func (s *town) Definition(context.Context) (schema.Definition, error) {
	return schema.Definition{}, nil
}

func (s *town) Newest(_ context.Context, t *schema.Table, n int) (all []schema.Address, _ error) {
	for i := range min(n, len(s.rows[t])) {
		all = append(all, schema.Address(strconv.Itoa(i)))
	}
	return all, nil
}

func (s *town) at(t *schema.Table, a schema.Address) schema.Row {
	var i int
	_, _ = fmt.Sscan(string(a), &i)
	return s.rows[t][i]
}

func (s *town) Parents(_ context.Context, t *schema.Table, _ schema.Reference, rows []schema.Address) (all []schema.Address, _ error) {
	for _, a := range rows {
		for i, house := range s.rows[s.houses] {
			if house[0] == s.at(t, a)[3] {
				all = append(all, schema.Address(strconv.Itoa(i)))
			}
		}
	}
	return all, nil
}

func (s *town) Having(_ context.Context, t *schema.Table, column int, value string, _ int) (all []schema.Address, _ error) {
	for i, r := range s.rows[t] {
		if r[column].Text == value {
			all = append(all, schema.Address(strconv.Itoa(i)))
		}
	}
	return all, nil
}

func (s *town) Children(_ context.Context, t *schema.Table, _ schema.Reference, rows []schema.Address, _ int) (all []schema.Address, _ error) {
	for _, a := range rows {
		for i, person := range s.rows[t] {
			if person[3] == s.at(s.houses, a)[0] {
				all = append(all, schema.Address(strconv.Itoa(i)))
			}
		}
	}
	return all, nil
}

func (s *town) Rows(_ context.Context, t *schema.Table, rows []schema.Address) iter.Seq2[schema.Row, error] {
	return func(yield func(schema.Row, error) bool) {
		for _, a := range rows {
			if !yield(slices.Clone(s.at(t, a)), nil) {
				return
			}
		}
		if s.broken != nil {
			yield(nil, s.broken)
		}
	}
}

// empty is a target in memory.
type empty struct {
	rows      map[string][]schema.Row
	discarded bool
	stuck     error
}

func (e *empty) Prepare(context.Context, schema.Definition) ([]schema.Problem, error) {
	return nil, nil
}

func (e *empty) Finish(context.Context, schema.Definition) ([]schema.Problem, error) {
	return []schema.Problem{{Step: schema.Step{Kind: "INDEX", Name: "x"}, Err: errors.New("no")}}, nil
}

func (e *empty) Discard(ctx context.Context) error {
	e.discarded = true
	return errors.Join(ctx.Err(), e.stuck)
}

func (e *empty) Load(_ context.Context, t *schema.Table, rows iter.Seq2[schema.Row, error]) error {
	for r, err := range rows {
		if err != nil {
			return err
		}
		e.rows[t.Name] = append(e.rows[t.Name], slices.Clone(r))
	}
	return nil
}

func TestCopy(t *testing.T) {
	src, dst := newTown(), &empty{rows: map[string][]schema.Row{}}
	plan, err := Look(t.Context(), src, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := Copy(t.Context(), src, dst, plan, Options{Rows: 1, Secret: []byte("test")})
	if err != nil {
		t.Fatal(err)
	}

	// One row of each table, and the house of that person.
	if houses, people := dst.rows["houses"], dst.rows["people"]; len(houses) != 2 || len(people) != 1 {
		t.Fatalf("got %d houses and %d people", len(houses), len(people))
	}
	ana := dst.rows["people"][0]
	if ana[3].Text != "3" || dst.rows["houses"][1][0].Text != "3" {
		t.Errorf("ana lives in %v, and the houses are %v", ana[3], dst.rows["houses"])
	}
	if ana[1].Text >= ana[2].Text {
		t.Errorf("ana was born in %s and got married in %s", ana[1].Text, ana[2].Text)
	}
	if ana[4].Valid {
		t.Errorf("a type that nothing hides was copied: %v", ana[4])
	}
	if all := fmt.Sprint(dst.rows); strings.Contains(all, "ana") || strings.Contains(all, "Flores") || strings.Contains(all, "1990-05-17") {
		t.Errorf("something was not hidden: %s", all)
	}
	if got, want := result.Tables[0], (TableResult{Table: src.houses, Rows: 2, Hidden: 1, Same: 1}); got != want {
		t.Errorf("houses: got %+v, want %+v", got, want)
	}
	if len(result.Problems) != 1 || dst.discarded {
		t.Errorf("a problem at the end got %+v, discarded: %v", result.Problems, dst.discarded)
	}
}

func TestACopyOfOneHouse(t *testing.T) {
	src, dst := newTown(), &empty{rows: map[string][]schema.Row{}}
	plan, err := Look(t.Context(), src, nil)
	if err != nil {
		t.Fatal(err)
	}
	start, err := pick.Find(t.Context(), src, plan.Database, []pick.Only{{Column: "houses.id", Value: "2"}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	result, err := Copy(t.Context(), src, dst, plan, Options{Rows: 1, Start: start, Secret: []byte("test")})
	if err != nil {
		t.Fatal(err)
	}
	if houses, people := dst.rows["houses"], dst.rows["people"]; len(houses) != 1 || houses[0][0].Text != "2" || len(people) != 1 || people[0][3].Text != "2" {
		t.Errorf("got the houses %v and the people %v", houses, people)
	}
	for _, one := range result.Tables {
		if one.More || one.Apart {
			t.Errorf("got %+v", one)
		}
	}
}

func TestAnErrorLeavesNoCopy(t *testing.T) {
	src, dst := newTown(), &empty{rows: map[string][]schema.Row{}}
	plan, err := Look(t.Context(), src, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	src.broken = context.Canceled
	cancel()
	if _, err := Copy(ctx, src, dst, plan, Options{Rows: 5}); err == nil || err.Error() != "copying houses: context canceled" || !dst.discarded {
		t.Errorf("got %v, discarded: %v", err, dst.discarded)
	}
	dst.stuck = errors.New("it was there before")
	if _, err := Copy(ctx, src, dst, plan, Options{Rows: 5}); !errors.Is(err, ErrHalf) || !errors.Is(err, context.Canceled) {
		t.Errorf("when it cannot be deleted: got %v", err)
	}
}

func TestNothingStartsWhileSomebodyHasToDecide(t *testing.T) {
	src, dst := newTown(), &empty{}
	src.people.Columns[5].Nullable = false
	plan, err := Look(t.Context(), src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Copy(t.Context(), src, dst, plan, Options{Rows: 5}); !errors.Is(err, judge.ErrUndecided) || dst.discarded {
		t.Errorf("got %v, discarded: %v", err, dst.discarded)
	}
}
