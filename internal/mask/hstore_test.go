package mask

import (
	"strings"
	"testing"
)

func TestHStoreKeepsFieldsAndHidesValues(t *testing.T) {
	m := masker()
	value := `Dummy "Name" \ path => comma,`
	in := `"name"=>"Dummy \"Name\" \\ path => comma,", "uid12345"=>"12345", "synthetic@example.com"=>"NULL", "missing"=>NULL, "empty"=>""`
	var want strings.Builder
	// The same ordinary text is hidden in the same way inside and outside hstore.
	want.WriteString(`"name"=>`)
	quote(&want, m.Text(value))
	want.WriteString(", ")
	quote(&want, m.Text("uid12345"))
	want.WriteString("=>")
	quote(&want, m.Text("12345"))
	want.WriteString(", ")
	quote(&want, m.Text("synthetic@example.com"))
	want.WriteString("=>")
	quote(&want, m.Text("NULL"))
	want.WriteString(`, "missing"=>NULL, "empty"=>""`)
	for range 2 {
		if got := m.HStore(in); got != want.String() {
			t.Errorf("hstore became %q, want %q", got, want.String())
		}
	}
	if got := masker().HStore(in); got != want.String() {
		t.Error("same secret did not give the same document")
	}
	if got := New([]byte("another secret")).HStore(in); got == want.String() {
		t.Error("another secret gave the same document")
	}
}

func TestHStoreUnreadableBecomesEmpty(t *testing.T) {
	for _, in := range []string{
		"",
		"not a document",
		`"name"=>"Dummy",`,
		`"name"=>"Dummy", "other"=>"unterminated`,
		`"name"=>"Dummy" trailing`,
		`"name"=>NULLstuff`,
		`"name"=>"Dummy" "other"=>NULL`,
		`"name"=>"unfinished\`,
		`"name" "Dummy"`,
	} {
		if got := masker().HStore(in); got != "" {
			t.Errorf("unreadable hstore %q became %q", in, got)
		}
	}
}
