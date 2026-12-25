package mask

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Joaopedroaquino/mujina/internal/schema"
)

func masker() *Masker { return New([]byte("a secret for tests")) }

func TestTextKeepsWhatItLooksLike(t *testing.T) {
	for in, want := range map[string]string{
		"Ana Souza":                `^[AEIOU][^aeiou][aeiou] [B-Z][aeiou][aeiou][^aeiou][aeiou]$`,
		"+55 (11) 98765-4321":      `^\+\d\d \(\d\d\) \d{5}-\d{4}$`,
		"ana.souza@email.test":     `^[a-z]{3}\.[a-z]{5}@[a-z]{5}\.zzzz$`,
		"see https://acme.com/ana": `^[a-z]{3} https://[a-z]{4}\.zzz/[a-z]{3}$`,
		"João":                     `^[B-Z][aeiou]\p{L}[aeiou]$`,
		"Иван":                     `^\p{Lu}\p{Ll}{3}$`,
		"山田太郎":                     `^\p{Han}{4}$`,
		"김철수":                      `^\p{Hangul}{3}$`,
		"— !":                      `^— !$`,
		"":                         `^$`,
	} {
		got := masker().Text(in)
		if !regexp.MustCompile(want).MatchString(got) {
			t.Errorf("%q became %q, which does not look like %s", in, got, want)
		}
		if utf8.RuneCountInString(got) != utf8.RuneCountInString(in) {
			t.Errorf("%q became %q, which has another length", in, got)
		}
		if got == in && hasSomething(in) {
			t.Errorf("%q was not hidden", in)
		}
	}
}

func TestTextKeepsWhatProgramsRead(t *testing.T) {
	m := masker()
	if got := m.Text("2024-05-17T10:30:00Z"); !regexp.MustCompile(`^2024-\d\d-\d\dT10:30:00Z$`).MatchString(got) || strings.HasPrefix(got, "2024-05-17") {
		t.Errorf("a moment became %q", got)
	}
	id := "6F9619FF-8B86-4011-B42D-00C04FC964FF"
	if got := m.Text(id); got != m.UUID(id) || !wholeUUID.MatchString(got) {
		t.Errorf("a UUID became %q", got)
	}
}

func TestTheSameValueAlwaysBecomesTheSame(t *testing.T) {
	m := masker()
	first := m.Text("ana@acme.com")
	for i := range 1000 {
		m.Text("somebody else " + strconv.Itoa(i))
	}
	if again := m.Text("ana@acme.com"); again != first {
		t.Errorf("became %q and then %q", first, again)
	}
	if upper := m.Text("ANA@acme.com"); !strings.EqualFold(upper, first) {
		t.Errorf("in upper case it became %q, and in lower case %q", upper, first)
	}
	if other := New([]byte("another secret")).Text("ana@acme.com"); other == first {
		t.Error("another secret gave the same result")
	}
}

// With names this short, results repeat by chance unless somebody checks.
func TestTwoValuesNeverBecomeTheSame(t *testing.T) {
	m := masker()
	owner := map[string]string{}
	for _, a := range consonants {
		for _, b := range vowels {
			for _, c := range "bcdfg" {
				in := string([]rune{a, b, c})
				out := m.Text(in)
				if out == in {
					t.Errorf("%q was not hidden", in)
				}
				if before, found := owner[out]; found {
					t.Fatalf("%q and %q both became %q", before, in, out)
				}
				owner[out] = in
			}
		}
	}
}

func TestAWordKeepsLessThanHalfOfItself(t *testing.T) {
	m := masker()
	for i := range 50_000 {
		out := m.Text("Helena " + strconv.Itoa(i))
		same := 0
		for at, c := range "Helena" {
			if rune(out[at]) == c {
				same++
			}
		}
		if same > 3 {
			t.Fatalf("Helena became %s", out)
		}
	}
}

func TestNumberFitsWhereTheOriginalDid(t *testing.T) {
	m := masker()
	for _, in := range []string{"32767", "-32768", "2147483647", "9223372036854775807", "7", "10", "12345678901"} {
		bits := map[int]int{5: 16, 10: 32, 19: 64}[len(strings.TrimPrefix(in, "-"))]
		if bits == 0 {
			bits = 64
		}
		got := m.Number(in)
		if _, err := strconv.ParseInt(got, 10, bits); err != nil || len(got) != len(in) || got == in {
			t.Errorf("%s became %s: %v", in, got, err)
		}
	}
	for in, want := range map[string]string{
		"0": `^0$`, "0.00": `^0\.00$`, "-1234.50": `^-[1-9]\d{3}\.\d\d$`, "1.5e-07": `^[1-9]\.\de-07$`,
		"NaN": `^NaN$`, "(-23.55,-46.63)": `^\(-[1-9]\d\.\d\d,-[1-9]\d\.\d\d\)$`,
	} {
		if got := m.Number(in); !regexp.MustCompile(want).MatchString(got) {
			t.Errorf("%s became %s, want %s", in, got, want)
		}
	}
}

func TestDaysMoveTogether(t *testing.T) {
	m := masker()
	for i := range 200 {
		seed := strconv.Itoa(i)
		start, end := m.Days("2024-02-28", seed), m.Days("2024-03-01 10:00:00+00", seed)
		if start == "2024-02-28" || start >= end || !strings.HasSuffix(end, " 10:00:00+00") {
			t.Fatalf("a stay became %s to %s", start, end)
		}
	}
	if got := m.Days("infinity", "x"); got != "infinity" {
		t.Errorf("infinity became %q", got)
	}
}

func TestJSONKeepsTheStructure(t *testing.T) {
	in := `{"name":"Ana Souza","tags":["vip",1,null,true,{}],"ana@acme.com":{"id":9007199254740993},"note":"<b>\"hi\"</b>"}`
	got := masker().JSON(in)
	want := regexp.MustCompile(`^\{"name":"[^"]{9}","tags":\["[a-z]{3}",\d,null,true,\{\}\],"[a-z]{3}@[a-z]{4}\.zzz":\{"id":\d{16}\},"note":"<[a-z]>\\"[a-z]{2}\\"</[a-z]>"\}$`)
	if !want.MatchString(got) || !json.Valid([]byte(got)) {
		t.Errorf("became %s", got)
	}
	for _, secret := range []string{"Ana", "Souza", "vip", "acme", "9007199254740993"} {
		if strings.Contains(got, secret) {
			t.Errorf("%q is still in %s", secret, got)
		}
	}
	for in, want := range map[string]string{`true`: `true`, `[]`: `[]`, ``: `{}`, `{"a":`: `{}`, `[1`: `{}`, `00`: `{}`, `{} {}`: `{}`} {
		if got := masker().JSON(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}

func TestNetworkStaysPrivateAndValid(t *testing.T) {
	m := masker()
	for in, inside := range map[string]string{
		"200.147.3.157": "10.0.0.0/8", "200.147.3.157/24": "10.0.0.0/8", "200.147.3.0/24": "10.0.0.0/8", "2804:14c::1": "fd00::/8",
	} {
		got := m.Network(in)
		text, _, _ := strings.Cut(got, "/")
		if a, err := netip.ParseAddr(text); err != nil || !netip.MustParsePrefix(inside).Contains(a) {
			t.Errorf("%s became %s", in, got)
		}
	}
	if got := m.Network("200.147.3.0/24"); !strings.HasSuffix(got, ".0/24") {
		t.Errorf("a whole network became %s, which is not one", got)
	}
	if got := m.Hardware("08:00:2b:01:02:03"); !regexp.MustCompile(`^02(:[0-9a-f]{2}){5}$`).MatchString(got) {
		t.Errorf("a hardware address became %s", got)
	}
}

func TestColumn(t *testing.T) {
	text := func(s string) schema.Value { return schema.Value{Text: s, Valid: true} }
	hidden := func(want string) string { return want }
	for _, c := range []struct {
		name   string
		column schema.Column
		action Action
		list   []string
		in     schema.Value
		want   string // a pattern, or "NULL"
	}{
		{"keep", schema.Column{}, Keep, nil, text("paid"), `^paid$`},
		{"null stays null", schema.Column{Family: schema.Text}, Shape, nil, schema.Value{}, "NULL"},
		{"null hides", schema.Column{}, Null, nil, text("x"), "NULL"},
		{"empty", schema.Column{Family: schema.Binary}, Empty, nil, text(`\x01`), `^$`},
		{"a listed value", schema.Column{Family: schema.Text}, Listed, []string{"paid"}, text("paid"), `^paid$`},
		{"a value that nobody listed", schema.Column{Family: schema.Text}, Listed, []string{"paid"}, text("Ana Souza"), `^[^A]\w{2} [^S]\w{4}$|^\w+ \w+$`},
		{"a number that nobody listed", schema.Column{Family: schema.Number}, Listed, []string{"5"}, text("12345"), `^1\d{4}$`},
		{"a short code", schema.Column{Family: schema.Text}, Short, nil, text("GRU"), `^GRU$`},
		{"a long value among short codes", schema.Column{Family: schema.Text}, Short, nil, text("GRU-ana"), `^[^a]\w*-\w{3}$|^\w{3}-\w{3}$`},
		{"an array", schema.Column{Family: schema.Text, Array: true}, Shape, nil, text(`{ana,"a \"b\" c",NULL,{x,""}}`), hidden(`^\{"\w{3}","\w \\"\w\\" \w",NULL,\{"\w",""\}\}$`)},
		{"an array that starts elsewhere", schema.Column{Family: schema.Small, Array: true}, Digits, nil, text(`[5:6]={7,8}`), `^\[5:6\]=\{"\d","\d"\}$`},
	} {
		t.Run(c.name, func(t *testing.T) {
			hide, err := masker().Column(&c.column, c.action, c.list)
			if err != nil {
				t.Fatal(err)
			}
			got := hide(c.in, "row 1")
			if !got.Valid {
				got.Text = "NULL"
			}
			if !regexp.MustCompile(c.want).MatchString(got.Text) || c.action != Keep && c.name[0] == 'a' && got.Text == c.in.Text && !strings.Contains(c.want, c.in.Text) {
				t.Errorf("%q became %q, want %s", c.in.Text, got.Text, c.want)
			}
		})
	}
}

func TestNobodyDecidedMeansNoCopy(t *testing.T) {
	if _, err := masker().Column(&schema.Column{Name: "mystery"}, Undecided, nil); err == nil {
		t.Error("a column that nobody decided about got a way through")
	}
	if _, err := masker().Column(&schema.Column{Name: "mystery"}, Listed, []string{"a"}); err == nil {
		t.Error("a list was accepted for a type that nothing hides")
	}
}

func FuzzText(f *testing.F) {
	for _, s := range []string{"Ana", "ana@acme.com", "https://x.yy", "2024-01-01", "\xff\x00", "İstanbul", "ﬁ"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if !utf8.ValidString(s) {
			t.Skip("a database does not store it")
		}
		got := masker().Text(s)
		if !utf8.ValidString(got) || utf8.RuneCountInString(got) != utf8.RuneCountInString(s) {
			t.Errorf("%q became %q", s, got)
		}
	})
}

func FuzzJSON(f *testing.F) {
	for _, s := range []string{`{"a":[1,"b",null]}`, `[]`, `"x"`, `{"a":{"b":{}}}`, `1e999`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if got := masker().JSON(s); !json.Valid([]byte(got)) {
			t.Errorf("%q became %q, which is not JSON", s, got)
		}
	})
}

func BenchmarkText(b *testing.B) {
	m := masker()
	for i := 0; b.Loop(); i++ {
		m.Text(fmt.Sprintf("ana.souza.%d@acme.com", i))
	}
}
