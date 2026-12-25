package postgres

import (
	"slices"
	"strings"
	"testing"
)

func TestParseLink(t *testing.T) {
	l, err := ParseLink("postgres://ana:p%40ss@db.example.com:6432/shop?schema=public&sslmode=require&pgbouncer=true")
	if err != nil {
		t.Fatal(err)
	}
	if got := l.url.String(); got != "postgres://ana@db.example.com:6432/shop?sslmode=require" || l.password != "p@ss" {
		t.Errorf("got %s", got)
	}
	if got := l.String(); got != "shop on db.example.com:6432" {
		t.Errorf("shown as %q", got)
	}
	for _, bad := range []string{"", "shop", "mysql://a/b", "postgres://ana:hunter2@host", "postgres://ana:hunter2@ho st/x", "postgres://ana:hunter2@host:port/x"} {
		if _, err := ParseLink(bad); err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%q got the error %v", bad, err)
		}
	}
}

func TestAllowed(t *testing.T) {
	for definition, want := range map[string][]string{
		`CHECK ((status = ANY (ARRAY['paid'::text, 'it''s'::text])))`:                                                  {"paid", "it's"},
		`CHECK (((status)::text = ANY ((ARRAY['paid'::character varying, 'sent'::character varying])::text[])))`:       {"paid", "sent"},
		`CHECK (((status)::text = ANY (ARRAY[('paid'::character varying)::text, ('sent'::character varying)::text])))`: {"paid", "sent"},
		`CHECK ((balance > (0)::numeric))`: nil,
		`CHECK ((email ~ '^a'::text))`:     nil,
		`CHECK (((status = ANY (ARRAY['paid'::text, 'sent'::text])) OR (status ~ '^x'::text)))`: nil,
	} {
		if got := allowed(definition); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", definition, got, want)
		}
	}
}

func TestSteps(t *testing.T) {
	got := steps("\\restrict abc\nSET x = 0;\n\n--\n-- Name: a; Type: TABLE; Schema: public; Owner: -\n--\n\nCREATE TABLE a ();\n\n\n" +
		"--\n-- Name: USER MAPPING ana SERVER s; Type: USER MAPPING; Schema: -; Owner: -\n--\n\nCREATE USER MAPPING;\n\n\\unrestrict abc\n")
	if len(got) != 3 || got[0].SQL != "SET x = 0;\n\n" || got[1].Kind != "TABLE" || got[1].Name != "a" || got[1].SQL != "CREATE TABLE a ();" {
		t.Fatalf("got %+v", got)
	}
	in, out := apart(got)
	if len(in) != 2 || len(out) != 1 || out[0].SQL != "CREATE USER MAPPING;" {
		t.Errorf("got %+v and %+v", in, out)
	}
}
