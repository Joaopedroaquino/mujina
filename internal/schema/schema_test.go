package schema

import "testing"

func TestNewMarksKeysAndBothEndsOfAReference(t *testing.T) {
	people := &Table{Name: "people", Columns: []Column{{Name: "id"}, {Name: "email"}, {Name: "age"}}, Primary: []int{0}, Unique: [][]int{{1}}}
	orders := &Table{Name: "orders", Columns: []Column{{Name: "id"}, {Name: "email"}}, References: []Reference{{From: []int{1}, Table: people, To: []int{1}}}}
	db := New([]*Table{people, orders})

	want := map[string][2]bool{ // key, linked
		"people.id": {true, false}, "people.email": {true, true}, "people.age": {false, false},
		"orders.id": {false, false}, "orders.email": {true, true},
	}
	for table, i := range db.Columns() {
		c := table.Columns[i]
		if got := [2]bool{c.Key, c.Linked}; got != want[table.String()+"."+c.Name] {
			t.Errorf("%s.%s: key and linked are %v, want %v", table, c.Name, got, want[table.String()+"."+c.Name])
		}
	}
}

func TestTableNameLeavesOutTheUsualNamespace(t *testing.T) {
	for want, table := range map[string]Table{
		"orders":         {Space: "public", Name: "orders"},
		"billing.orders": {Space: "billing", Name: "orders"},
	} {
		if got := table.String(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
