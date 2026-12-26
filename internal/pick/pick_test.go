package pick

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// memory is a database where each row says which rows it points to, by the position of the reference.
type memory map[*schema.Table]map[schema.Address][]schema.Address

func (m memory) Newest(_ context.Context, t *schema.Table, n int) ([]schema.Address, error) {
	var rows []schema.Address
	for i := range min(n, len(m[t])) {
		rows = append(rows, row(i))
	}
	return rows, nil
}

func (m memory) Parents(_ context.Context, t *schema.Table, r schema.Reference, rows []schema.Address) ([]schema.Address, error) {
	at := slices.IndexFunc(t.References, func(o schema.Reference) bool { return o.Table == r.Table })
	var parents []schema.Address
	for _, one := range rows {
		if to := m[t][one][at]; to != "" {
			parents = append(parents, to)
		}
	}
	return parents, nil
}

func (m memory) Having(_ context.Context, t *schema.Table, _ int, value string, n int) ([]schema.Address, error) {
	var rows []schema.Address
	for i := range m[t] {
		if len(rows) < n && (value == "any" || string(i) == value) {
			rows = append(rows, i)
		}
	}
	return rows, nil
}

func (m memory) Children(_ context.Context, t *schema.Table, r schema.Reference, rows []schema.Address, n int) ([]schema.Address, error) {
	at := slices.IndexFunc(t.References, func(o schema.Reference) bool { return o.Table == r.Table })
	var children []schema.Address
	for i := range len(m[t]) {
		if to := m[t][row(i)][at]; to != "" && slices.Contains(rows, to) && len(children) < n {
			children = append(children, row(i))
		}
	}
	return children, nil
}

func row(i int) schema.Address { return schema.Address(fmt.Sprintf("row %04d", i)) }

// random makes a database where each table points to one in "links" of the others, and to itself.
func random(r *rand.Rand, links int) (memory, *schema.Database) {
	db := &schema.Database{}
	for i := range 1 + r.IntN(6) {
		db.Tables = append(db.Tables, &schema.Table{Name: fmt.Sprint("t", i), Columns: []schema.Column{{Name: "id"}}})
	}
	m := memory{}
	for _, one := range db.Tables {
		for _, other := range db.Tables { // itself too
			if r.IntN(links) == 0 {
				one.References = append(one.References, schema.Reference{Table: other})
			}
		}
		m[one] = map[schema.Address][]schema.Address{}
		for i := range 1 + r.IntN(300) {
			m[one][row(i)] = make([]schema.Address, len(one.References))
		}
	}
	for _, one := range db.Tables {
		for i := range len(m[one]) { // in order, so that a seed always makes the same database
			for at, ref := range one.References {
				if r.IntN(4) > 0 {
					m[one][row(i)][at] = row(r.IntN(len(m[ref.Table])))
				}
			}
		}
	}
	return m, db
}

// nothingIsMissing checks that every row that a chosen one points to was chosen too.
func (m memory) nothingIsMissing(t *testing.T, seed uint64, got *Selection) {
	t.Helper()
	for one, rows := range got.Rows {
		for _, address := range rows {
			for i, to := range m[one][address] {
				if _, found := slices.BinarySearch(got.Rows[one.References[i].Table], to); to != "" && !found {
					t.Fatalf("seed %d: %s %s points to %s %s, which was left behind", seed, one, address, one.References[i].Table, to)
				}
			}
		}
	}
}

func TestNothingPointsToARowThatWasLeftBehind(t *testing.T) {
	for seed := range uint64(200) {
		m, db := random(rand.New(rand.NewPCG(seed, 1)), 3)
		got, err := Rows(t.Context(), m, db, 5, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, one := range db.Tables {
			if len(got.Rows[one]) < min(5, len(m[one])) {
				t.Fatalf("seed %d: %s has %d rows", seed, one, len(got.Rows[one]))
			}
		}
		if len(got.Cut) > 0 || len(got.Apart) > 0 {
			t.Fatalf("seed %d: without a start, got %v and %v", seed, got.Cut, got.Apart)
		}
		m.nothingIsMissing(t, seed, got)
	}
}

// reach is what Rows should find from a start, written in the dullest way: go down until nothing
// changes, and then go up until nothing changes.
func (m memory) reach(db *schema.Database, start Start, apart map[*schema.Table]bool, n int) map[*schema.Table]map[schema.Address]bool {
	in := map[*schema.Table]map[schema.Address]bool{}
	for _, t := range db.Tables {
		in[t] = map[schema.Address]bool{}
	}
	in[start.Table][start.Rows[0]] = true
	spread := func(down bool) {
		for changed := true; changed; {
			changed = false
			for _, child := range db.Tables {
				for address, points := range m[child] {
					for i, to := range points {
						parents := in[child.References[i].Table]
						switch {
						case to == "" || in[child][address] == parents[to]:
						case down && parents[to]:
							in[child][address], changed = true, true
						case !down && in[child][address]:
							parents[to], changed = true, true
						}
					}
				}
			}
		}
	}
	spread(true)
	for t := range apart {
		for i := range min(n, len(m[t])) {
			in[t][row(i)] = true
		}
	}
	spread(false)
	return in
}

// Every row has a reason to be there: it belongs to the start, or something that does needs it.
func TestOnlyWhatBelongsToTheStartIsTaken(t *testing.T) {
	cuts, aparts := 0, 0
	for seed := range uint64(400) {
		r := rand.New(rand.NewPCG(seed, 2))
		m, db := random(r, 5)
		table := db.Tables[r.IntN(len(db.Tables))]
		start, err := Find(t.Context(), m, db, []Only{{Column: table.Name + ".id", Value: string(row(r.IntN(len(m[table]))))}}, 1)
		if err != nil {
			t.Fatal(err)
		}
		n := 1 + r.IntN(12)
		got, err := Rows(t.Context(), m, db, n, start)
		if err != nil {
			t.Fatal(err)
		}
		m.nothingIsMissing(t, seed, got)
		aparts += len(got.Apart)
		cuts += len(got.Cut)
		want := m.reach(db, start[0], got.Apart, n)
		for _, one := range db.Tables {
			for _, address := range got.Rows[one] {
				if !want[one][address] {
					t.Fatalf("seed %d: %s %s has no reason to be there", seed, one, address)
				}
			}
			if len(got.Cut) == 0 && len(got.Rows[one]) != len(want[one]) {
				t.Fatalf("seed %d: %s has %d rows, and %d belong to the start", seed, one, len(got.Rows[one]), len(want[one]))
			}
			if got.Cut[one] && len(got.Rows[one]) < n {
				t.Fatalf("seed %d: %s was cut with %d rows, and %d fit", seed, one, len(got.Rows[one]), n)
			}
		}
	}
	if cuts < 50 || aparts < 50 {
		t.Errorf("there were %d cuts and %d tables apart, which are too few to say anything", cuts, aparts)
	}
}

// A shop is why going down and going up are not the same.
func TestAProductDoesNotBringTheOrdersOfEverybody(t *testing.T) {
	id := []schema.Column{{Name: "id"}}
	customers, products, settings := &schema.Table{Name: "customers", Columns: id}, &schema.Table{Name: "products"}, &schema.Table{Name: "settings"}
	orders := &schema.Table{Name: "orders", References: []schema.Reference{{Table: customers}, {Table: products}}}
	db := &schema.Database{Tables: []*schema.Table{customers, products, orders, settings}}
	m := memory{customers: {}, products: {row(0): nil}, orders: {}, settings: {row(0): nil, row(1): nil}}
	for i := range 10 {
		m[customers][row(i)] = nil
		m[orders][row(i)] = []schema.Address{row(i / 5), row(0)} // the first one has 5, and so has the second
	}
	start, err := Find(t.Context(), m, db, []Only{{"customers.id", string(row(1))}}, 100)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Rows(t.Context(), m, db, 100, start)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows[customers]) != 1 || len(got.Rows[orders]) != 5 || len(got.Rows[products]) != 1 || len(got.Rows[settings]) != 2 {
		t.Errorf("got %v", got.Rows)
	}
	if !got.Apart[settings] || len(got.Apart) != 1 || len(got.Cut) != 0 {
		t.Errorf("apart: %v, cut: %v", got.Apart, got.Cut)
	}

	if got, err = Rows(t.Context(), m, db, 3, start); err != nil || len(got.Rows[orders]) != 3 || !got.Cut[orders] || len(got.Cut) != 1 {
		t.Errorf("with 3 rows: got %v, cut: %v, %v", got.Rows[orders], got.Cut, err)
	}
	if got, err = Rows(t.Context(), m, db, 5, start); err != nil || len(got.Rows[orders]) != 5 || len(got.Cut) != 0 {
		t.Errorf("with exactly what fits: got %v, cut: %v, %v", got.Rows[orders], got.Cut, err)
	}
}

func TestAStartThatDoesNotFitIsCut(t *testing.T) {
	people := &schema.Table{Name: "people", Columns: []schema.Column{{Name: "id"}}}
	db := &schema.Database{Tables: []*schema.Table{people}}
	m := memory{people: {row(0): nil, row(1): nil, row(2): nil}}
	start, err := Find(t.Context(), m, db, []Only{{"people.id", "any"}}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Rows(t.Context(), m, db, 2, start); err != nil || len(got.Rows[people]) != 2 || !got.Cut[people] {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestFind(t *testing.T) {
	people := &schema.Table{Name: "people", Columns: []schema.Column{{Name: "id"}}}
	db := &schema.Database{Tables: []*schema.Table{people}}
	m := memory{people: {row(0): nil, row(1): nil, row(2): nil}}
	for n, more := range map[int]bool{2: true, 3: false} {
		got, err := Find(t.Context(), m, db, []Only{{"people.id", "any"}}, n)
		if err != nil || len(got) != 1 || len(got[0].Rows) != n || got[0].More != more {
			t.Errorf("up to %d: got %+v, %v", n, got, err)
		}
	}
	for want, only := range map[string]Only{
		"there is no column called people.email": {"people.email", "x"},
		"no row of people has that value in id":  {"people.id", "ana@acme.com"},
	} {
		if _, err := Find(t.Context(), m, db, []Only{only}, 5); err == nil || err.Error() != want {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}

func TestParseOnly(t *testing.T) {
	for typed, want := range map[string]Only{
		"customers.id=42":        {"customers.id", "42"},
		"customers.id = 42":      {"customers.id", "42"},
		"billing.notes.body=a=b": {"billing.notes.body", "a=b"},
		"customers.nick=":        {"customers.nick", ""},
	} {
		if got, err := ParseOnly(typed); err != nil || got != want {
			t.Errorf("%q: got %+v, %v", typed, got, err)
		}
	}
	for _, typed := range []string{"", "42", "id=42", "customers.id", "customers.id 42"} {
		if _, err := ParseOnly(typed); err == nil {
			t.Errorf("%q was accepted", typed)
		}
	}
}

func TestOnlyWhatIsNeededIsTaken(t *testing.T) {
	table := &schema.Table{Name: "versions"}
	table.References = []schema.Reference{{Table: table}}
	m := memory{table: {}}
	for i := range 100 {
		m[table][row(i)] = []schema.Address{""}
	}
	m[table][row(1)][0], m[table][row(50)][0], m[table][row(51)][0] = row(50), row(51), row(50)

	got, err := Rows(t.Context(), m, &schema.Database{Tables: []*schema.Table{table}}, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []schema.Address{row(0), row(1), row(50), row(51)}; !slices.Equal(got.Rows[table], want) {
		t.Errorf("got %v, want %v", got.Rows[table], want)
	}
}

type broken struct{ memory }

func (broken) Parents(context.Context, *schema.Table, schema.Reference, []schema.Address) ([]schema.Address, error) {
	return nil, errors.New("the network is gone")
}

func TestAnErrorSaysWhere(t *testing.T) {
	a, b := &schema.Table{Name: "orders"}, &schema.Table{Name: "people"}
	a.References = []schema.Reference{{Table: b}}
	m := broken{memory{a: {row(0): {row(0)}}, b: {row(0): nil}}}
	_, err := Rows(t.Context(), m, &schema.Database{Tables: []*schema.Table{a, b}}, 1, nil)
	if err == nil || err.Error() != "following orders to people: the network is gone" {
		t.Errorf("got %v", err)
	}
}
