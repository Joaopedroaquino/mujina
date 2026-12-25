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

func row(i int) schema.Address { return schema.Address(fmt.Sprintf("row %04d", i)) }

func TestNothingPointsToARowThatWasLeftBehind(t *testing.T) {
	for seed := range uint64(200) {
		r := rand.New(rand.NewPCG(seed, 1))
		db := &schema.Database{}
		for i := range 1 + r.IntN(6) {
			db.Tables = append(db.Tables, &schema.Table{Name: fmt.Sprint("t", i)})
		}
		m := memory{}
		for _, one := range db.Tables {
			for _, other := range db.Tables { // itself too
				if r.IntN(3) == 0 {
					one.References = append(one.References, schema.Reference{Table: other})
				}
			}
			m[one] = map[schema.Address][]schema.Address{}
			for i := range 1 + r.IntN(300) {
				m[one][row(i)] = make([]schema.Address, len(one.References))
			}
		}
		for _, one := range db.Tables {
			for _, to := range m[one] {
				for i, ref := range one.References {
					if r.IntN(4) > 0 {
						to[i] = row(r.IntN(len(m[ref.Table])))
					}
				}
			}
		}

		got, err := Rows(t.Context(), m, db, 5)
		if err != nil {
			t.Fatal(err)
		}
		for _, one := range db.Tables {
			if len(got[one]) < min(5, len(m[one])) {
				t.Fatalf("seed %d: %s has %d rows", seed, one, len(got[one]))
			}
			for _, address := range got[one] {
				for i, to := range m[one][address] {
					if _, found := slices.BinarySearch(got[one.References[i].Table], to); to != "" && !found {
						t.Fatalf("seed %d: %s %s points to %s %s, which was left behind", seed, one, address, one.References[i].Table, to)
					}
				}
			}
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

	got, err := Rows(t.Context(), m, &schema.Database{Tables: []*schema.Table{table}}, 2)
	if want := []schema.Address{row(0), row(1), row(50), row(51)}; err != nil || !slices.Equal(got[table], want) {
		t.Errorf("got %v, %v, want %v", got[table], err, want)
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
	_, err := Rows(t.Context(), m, &schema.Database{Tables: []*schema.Table{a, b}}, 1)
	if err == nil || err.Error() != "following orders to people: the network is gone" {
		t.Errorf("got %v", err)
	}
}
