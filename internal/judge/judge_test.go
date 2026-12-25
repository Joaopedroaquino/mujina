package judge

import (
	"bufio"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Joaopedroaquino/mujina/internal/mask"
	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// TestColumns reads the columns that people sent. See testdata/columns.txt.
func TestColumns(t *testing.T) {
	f, err := os.Open("testdata/columns.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	lines := bufio.NewScanner(f)
	for n := 1; lines.Scan(); n++ {
		line := lines.Text()
		if strings.TrimSpace(line) == "" || line[0] == '#' {
			continue
		}
		part := strings.Split(line, "|")
		if len(part) != 4 {
			t.Fatalf("columns.txt:%d: want 4 parts, got %d", n, len(part))
		}
		for i := range part {
			part[i] = strings.TrimSpace(part[i])
		}
		column, err := parse(part[1], part[2], part[3])
		if err != "" {
			t.Fatalf("columns.txt:%d: %s", n, err)
		}
		if v := Column(&column); outcome(v) != part[0] {
			t.Errorf("columns.txt:%d: %s (%s; %s) got %s, because %s. Want %s",
				n, part[1], part[2], part[3], outcome(v), v.Reason, part[0])
		}
	}
}

func outcome(v Verdict) string {
	switch {
	case v.Action == mask.Undecided:
		return "stop"
	case v.Action.Hides():
		return "hide"
	}
	return "keep"
}

func parse(name, kind, values string) (c schema.Column, problem string) {
	_, c.Name, _ = strings.Cut(name, ".")
	words := strings.Fields(kind)
	c.Family, c.Type = schema.Family(words[0]), words[0]
	if words[0] == "unknown" {
		c.Family = schema.Unknown
	}
	for _, w := range words[1:] {
		switch w {
		case "key":
			c.Key, c.Primary = true, true
		case "unique":
			c.Key = true
		case "linked":
			c.Key, c.Linked = true, true
		case "null":
			c.Nullable = true
		case "partition":
			c.Partition = true
		default:
			return c, "there is no " + w
		}
	}
	few, isFew := strings.CutPrefix(values, "few: ")
	switch {
	case isFew:
		c.Facts.Values = strings.Split(few, ", ")
		c.Facts.Counted = 100 * len(c.Facts.Values)
		c.Facts.Longest = len(slices.MaxFunc(c.Facts.Values, func(a, b string) int { return len(a) - len(b) }))
	case values == "many":
		c.Facts.Counted, c.Facts.Longest = 1000, 30
	case values == "short":
		c.Facts.Counted, c.Facts.Longest = 1000, 3
	case values != "none":
		return c, "there are no values called " + values
	}
	return c, ""
}

func TestWordsAreUsable(t *testing.T) {
	v, err := load()
	if err != nil {
		t.Fatal(err)
	}
	for part, all := range v {
		for _, words := range all {
			for _, w := range words {
				if core := strings.Trim(w, "*"); core != w && len(core) < 3 {
					t.Errorf("[%s] %q would match too much", part, w)
				}
			}
		}
	}
}

func TestSplit(t *testing.T) {
	for name, want := range map[string]string{
		"customer_email": "customer email", "customerEmail": "customer email", "CustomerID": "customer id",
		"CPFCliente": "cpf cliente", "endereço 2": "endereco", "id": "id", "ADDRESS": "address", "__x1y": "x y", "123": "",
	} {
		if got := strings.Join(split(name), " "); got != want {
			t.Errorf("%q has the words %q, want %q", name, got, want)
		}
	}
}

// shop has a customer that is identified by an e-mail, and orders that point to it.
func shop() (db *schema.Database, customers, orders *schema.Table) {
	customers = &schema.Table{Space: "public", Name: "customers", Primary: []int{0}, Columns: []schema.Column{
		{Name: "email", Type: "text", Family: schema.Text}, {Name: "active", Type: "boolean", Family: schema.Bool},
	}}
	orders = &schema.Table{Space: "sales", Name: "orders", Primary: []int{0}, Columns: []schema.Column{
		{Name: "id", Type: "bigint", Family: schema.Number},
		{Name: "buyer", Type: "text", Family: schema.Text, Allowed: []string{"x"}},
		{Name: "where", Type: "geometry", Family: schema.Unknown},
		{Name: "twice", Type: "text", Family: schema.Text, Generated: true},
	}, References: []schema.Reference{{From: []int{1}, Table: customers, To: []int{0}}}}
	return schema.New([]*schema.Table{customers, orders}), customers, orders
}

func TestBothEndsOfAReferenceGetTheSame(t *testing.T) {
	db, customers, orders := shop()
	v, err := All(db, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := v[orders][1]; got.Action != mask.Shape || !strings.Contains(got.Reason, "customers.email") {
		t.Errorf("the order got %+v, and the customer %+v", got, v[customers][0])
	}

	v, err = All(db, Rules{{Column: "sales.orders.buyer", Keep: true}})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := v[orders][1], v[customers][0]; a.Action != mask.Keep || b.Action != mask.Keep || !b.Yours {
		t.Errorf("a rule about one end gave %+v and %+v", a, b)
	}
}

// The day of an event says in which partition it is. A note about the event has the day too.
func TestWhereARowIsStoredCannotChange(t *testing.T) {
	for name, want := range map[string]mask.Action{"day": mask.Keep, "birth_date": mask.Undecided} {
		events := &schema.Table{Name: "events", Columns: []schema.Column{{Name: "day", Family: schema.Day, Partition: true}}}
		notes := &schema.Table{
			Name: "notes", Columns: []schema.Column{{Name: name, Family: schema.Day}},
			References: []schema.Reference{{From: []int{0}, Table: events, To: []int{0}}},
		}
		v, err := All(schema.New([]*schema.Table{notes, events}), nil)
		if err != nil {
			t.Fatal(err)
		}
		if a, b := v[events][0], v[notes][0]; a.Action != want || b.Action != want {
			t.Errorf("%s: got %+v and %+v, want %q", name, a, b, want)
		}
	}
}

func TestSomebodyHasToDecide(t *testing.T) {
	db, _, orders := shop()
	v, err := All(db, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = v.Undecided(db)
	if !errors.Is(err, ErrUndecided) || !strings.Contains(err.Error(), "--keep sales.orders.where") {
		t.Errorf("got %v", err)
	}
	v, err = All(db, Rules{{Column: "sales.orders.where", Keep: true}, {Column: "sales.orders.twice", Keep: true}})
	if err != nil || v.Undecided(db) != nil {
		t.Errorf("after a rule: %v, %v", err, v.Undecided(db))
	}
	if got := v[orders][3].Action; got != mask.Computed {
		t.Errorf("a rule made a computed column %q", got)
	}
}

func TestRules(t *testing.T) {
	rules, err := ParseRules(strings.NewReader("# ours\n\nkeep customers.active # why\n  hide public.customers.email\n"))
	if err != nil || !slices.Equal(rules, Rules{{"customers.active", true}, {"public.customers.email", false}}) {
		t.Fatalf("got %v, %v", rules, err)
	}
	for _, bad := range []string{"keep", "drop customers.email", "keep a b"} {
		if _, err := ParseRules(strings.NewReader(bad)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	db, _, _ := shop()
	for name, rules := range map[string]Rules{
		"a column that is not there": {{"customers.emial", false}},
		"a rule against another":     {{"customers.email", false}, {"public.customers.email", true}},
		"two ends that disagree":     {{"customers.email", false}, {"sales.orders.buyer", true}},
	} {
		if _, err := All(db, rules); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
