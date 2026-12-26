package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Joaopedroaquino/mujina/internal/copier"
	"github.com/Joaopedroaquino/mujina/internal/judge"
	"github.com/Joaopedroaquino/mujina/internal/mask"
	"github.com/Joaopedroaquino/mujina/internal/pick"
	"github.com/Joaopedroaquino/mujina/internal/schema"
)

func mujina(t *testing.T, args ...string) (code int, out, problems string) {
	t.Helper()
	var o, e bytes.Buffer
	code = Run(t.Context(), args, Env{Out: &o, Err: &e, Getenv: func(string) string { return "" }})
	return code, o.String(), e.String()
}

func TestWrongCommands(t *testing.T) {
	const db = "postgres://ana:hunter2@localhost/shop"
	for want, args := range map[string][]string{
		"needs two addresses":                 {db},
		"look needs one address":              {"look"},
		"look needs one address: ":            {"look", db, db},
		"the first address: write":            {"shop", db},
		"the second address: write":           {db, "shop"},
		"--rows cannot be -1":                 {db, db, "--rows", "-1"},
		"flag provided but not defined: -row": {db, "--row", "1", db},
		"write it as table.column=value":      {db, db, "--only", "customers.id"},
		"mujina look is about columns":        {"look", db, "--only", "customers.id=42"},
		"--rows 0 is for none":                {db, db, "--rows", "0", "--only", "customers.id=42"},
	} {
		code, out, problems := mujina(t, args...)
		if code != Misused || out != "" || !strings.Contains(problems, want) || strings.Contains(problems, "hunter2") {
			t.Errorf("%q: got %d, %q, %q", args, code, out, problems)
		}
	}
}

func TestFlagsGoAnywhere(t *testing.T) {
	c, err := parse([]string{"--rows=5", "postgres://h/a", "--keep", "t.x", "postgres://h/b", "--hide", "t.y", "--json"})
	if err != nil || c.rows != 5 || !c.json || c.from.Database() != "a" || c.to.Database() != "b" {
		t.Fatalf("got %+v, %v", c, err)
	}
	if fmt.Sprint(c.said) != "[{t.x true} {t.y false}]" {
		t.Errorf("got the rules %v", c.said)
	}
}

func TestHelpAndVersion(t *testing.T) {
	for _, args := range [][]string{{}, {"--help"}, {"-h"}, {"help"}} {
		if code, out, _ := mujina(t, args...); code != Done || !strings.Contains(out, tagline) || strings.Contains(out, "\x1b") {
			t.Errorf("%q: got %d, %q", args, code, out)
		}
	}
	if code, out, _ := mujina(t, "--version"); code != Done || !strings.HasPrefix(out, "mujina ") {
		t.Errorf("got %d, %q", code, out)
	}
}

func TestAFailureSaysWhatHappenedToTheData(t *testing.T) {
	const nowhere = "postgres://ana:hunter2@127.0.0.1:1/shop"
	code, _, problems := mujina(t, nowhere, nowhere)
	if code != Failed || !strings.Contains(problems, "There is no copy. shop on 127.0.0.1:1 was only read.") || strings.Contains(problems, "ana") {
		t.Errorf("got %d, %q", code, problems)
	}
	code, _, problems = mujina(t, "look", nowhere)
	if code != Failed || !strings.Contains(problems, "Nothing was changed.") {
		t.Errorf("got %d, %q", code, problems)
	}
	missing := filepath.Join(t.TempDir(), "missing.rules")
	code, _, problems = mujina(t, "look", nowhere, "--rules", missing)
	if code != Misused || !strings.Contains(problems, missing) || !strings.Contains(problems, "Nothing was changed.") {
		t.Errorf("got %d, %q", code, problems)
	}
}

func TestAMessageEndsOnce(t *testing.T) {
	c, err := parse([]string{"look", "postgres://a/shop"})
	if err != nil {
		t.Fatal(err)
	}
	const windows = "The system cannot find the file specified."
	if got := explain(t.Context(), errors.New(windows), c); got != windows+"\nNothing was changed." {
		t.Errorf("got %q", got)
	}
}

func TestHalfOfACopyIsNotASecret(t *testing.T) {
	c, err := parse([]string{"postgres://a/shop", "postgres://b/shop"})
	if err != nil {
		t.Fatal(err)
	}
	got := explain(t.Context(), fmt.Errorf("the network is gone. %w", copier.ErrHalf), c)
	if strings.Contains(got, "There is no copy") || !strings.Contains(got, "shop on b has half of a copy") {
		t.Errorf("got %q", got)
	}
}

func example() report {
	users := &schema.Table{Space: "public", Name: "users", Rows: 1234567, Columns: []schema.Column{
		{Name: "id", Type: "bigint"}, {Name: "email", Type: "text"}, {Name: "plan", Type: "text"}, {Name: "shape", Type: "geometry"},
	}}
	return report{
		from: "shop on db", to: "shop on localhost", took: 420 * time.Millisecond,
		plan: &copier.Plan{Database: &schema.Database{Tables: []*schema.Table{users}}, Verdicts: judge.Verdicts{users: {
			{Action: mask.Keep, Reason: "it identifies a row, and not a person"},
			{Action: mask.Shape, Reason: `the name says "email"`},
			{Action: mask.Listed, Reason: "a few values that repeat a lot", List: []string{"a real value"}},
			{Reason: "nothing hides the type geometry, and it cannot be left out"},
		}}},
		result: &copier.Result{
			Tables:   []copier.TableResult{{Table: users, Rows: 1000, Hidden: 999, Same: 1}},
			Problems: []schema.Problem{{Step: schema.Step{Kind: "CHECK", Name: "users x"}, Err: errors.New("hidden values do not respect it")}},
			LeftOut:  []schema.Step{{Kind: "USER MAPPING", Name: "app", SQL: "password 'hunter2'"}},
		},
	}
}

func TestReports(t *testing.T) {
	r := example()
	var look, made, data bytes.Buffer
	if err := errors.Join(r.write(&look, false, r.look), r.write(&made, false, r.copy), r.write(&data, true, nil)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"users  about 1,234,567 rows", "id     readable    it identifies", "email  hidden", "shape  you decide", "1 column of 4 would be hidden"} {
		if !strings.Contains(look.String(), want) {
			t.Errorf("%q is not in\n%s", want, look.String())
		}
	}
	for _, want := range []string{"1,000 rows in 1 table, made in 400ms", "999 values hidden, in 1 of 4 columns", "users.plan", "check users x", "user mapping app"} {
		if !strings.Contains(made.String(), want) {
			t.Errorf("%q is not in\n%s", want, made.String())
		}
	}
	var parsed reportData
	if err := json.Unmarshal(data.Bytes(), &parsed); err != nil || parsed.Tables[0].Columns[3].Action != "undecided" || parsed.Seconds != 0.42 {
		t.Errorf("got %+v, %v", parsed, err)
	}
	for _, out := range []string{look.String(), made.String(), data.String()} {
		if strings.Contains(out, "a real value") || strings.Contains(out, "hunter2") {
			t.Errorf("something that is not for people to see is in\n%s", out)
		}
	}
	if r.incomplete() {
		t.Error("a check that holds for new rows counts as missing")
	}
	r.result.Problems[0].Step.Kind = "INDEX"
	if !r.incomplete() {
		t.Error("a missing index does not count")
	}
}

func TestAReportOfSomeRowsSaysWhatIsNotTheirs(t *testing.T) {
	r := example()
	users := r.plan.Database.Tables[0]
	orders, settings, unused := &schema.Table{Name: "orders"}, &schema.Table{Name: "settings"}, &schema.Table{Name: "unused"}
	r.plan.Database.Tables = append(r.plan.Database.Tables, orders, settings, unused)
	r.start = []pick.Start{
		{Column: "users.id", Table: users, Rows: []schema.Address{"a"}},
		{Column: "users.email", Table: users, Rows: []schema.Address{"a", "b"}},
		{Column: "orders.id", Table: orders, Rows: []schema.Address{"a"}},
	}
	r.result.Tables = append(r.result.Tables, copier.TableResult{Table: orders, Rows: 1000, More: true},
		copier.TableResult{Table: settings, Rows: 3, Apart: true}, copier.TableResult{Table: unused, Apart: true})

	var made, data bytes.Buffer
	if err := errors.Join(r.write(&made, false, r.copy), r.write(&data, true, nil)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"It has 2 rows of users and 1 row of orders, what points to them, and", "--rows takes more\n    orders\n",
		"whoever they belong to\n    settings\n", "Do not share this copy.",
	} {
		if !strings.Contains(made.String(), want) {
			t.Errorf("%q is not in\n%s", want, made.String())
		}
	}
	var parsed reportData
	if err := json.Unmarshal(data.Bytes(), &parsed); err != nil || len(parsed.Only) != 3 || parsed.Only[1] != (onlyData{"users.email", 2}) ||
		!parsed.Tables[1].More || !parsed.Tables[2].Apart || parsed.Tables[0].More || parsed.Tables[0].Apart {
		t.Errorf("got %+v, %v", parsed, err)
	}
}

func TestNumber(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567"} {
		if got := number(n); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

// TestAll is the whole program, from the arguments to the exit code.
func TestAll(t *testing.T) {
	server := os.Getenv("MUJINA_TEST_POSTGRES")
	if server == "" {
		t.Skip("MUJINA_TEST_POSTGRES is not set. Run make test")
	}
	conn, err := pgx.Connect(t.Context(), server)
	if err != nil {
		t.Fatal(err)
	}
	do := func(on *pgx.Conn, sql string) {
		t.Helper()
		if _, err := on.PgConn().Exec(t.Context(), sql).ReadAll(); err != nil {
			t.Fatal(err)
		}
	}
	name := fmt.Sprintf("mujina_test_%08x", rand.Uint32())
	at := func(database string) string {
		u, _ := url.Parse(server)
		u.Path = "/" + database
		return u.String()
	}
	do(conn, "CREATE DATABASE "+name)
	defer func() {
		do(conn, "DROP DATABASE IF EXISTS "+name+"_copy WITH (FORCE)")
		do(conn, "DROP DATABASE "+name+" WITH (FORCE)")
		_ = conn.Close(t.Context())
	}()
	src, err := pgx.Connect(t.Context(), at(name))
	if err != nil {
		t.Fatal(err)
	}
	do(src, `CREATE TABLE users (id int PRIMARY KEY, email text, nick text); INSERT INTO users SELECT i, 'ana' || i || '@acme.com', 'ann' FROM generate_series(1, 30) i`)
	_ = src.Close(t.Context())

	rules := filepath.Join(t.TempDir(), "rules")
	if err := os.WriteFile(rules, []byte("keep users.nick # ours\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, problems := mujina(t, "look", at(name), "--rules", rules); code != Done || !strings.Contains(out, "nick   readable    you said so") {
		t.Errorf("look: got %d, %q, %q", code, out, problems)
	}
	if code, _, problems := mujina(t, "look", at(name), "--hide", "users.emial"); code != Failed || !strings.Contains(problems, "there is no column called users.emial") {
		t.Errorf("a wrong name: got %d, %q", code, problems)
	}
	code, out, problems := mujina(t, at(name), at(name+"_copy"), "--rows", "10", "--json")
	var data reportData
	if err := json.Unmarshal([]byte(out), &data); err != nil || code != Done || data.Tables[0].Rows != 10 || data.Tables[0].Hidden != 20 || strings.Contains(problems, "uses the one in Docker") {
		t.Errorf("copy: got %d, %q, %q, %v", code, out, problems, err)
	}
	if code, _, problems := mujina(t, at(name), at(name+"_copy")); code != Failed || !strings.Contains(problems, "--replace") {
		t.Errorf("a second copy: got %d, %q", code, problems)
	}
	// A wrong number is found before the old copy is deleted, and the value is not repeated.
	code, _, problems = mujina(t, at(name), at(name+"_copy"), "--replace", "--only", "users.email=nobody@acme.com")
	if code != Failed || !strings.Contains(problems, "no row of users has that value in email.\nNothing was changed.") || strings.Contains(problems, "nobody") {
		t.Errorf("a value that is not there: got %d, %q", code, problems)
	}
	if code, _, problems := mujina(t, at(name), at(name+"_copy")); code != Failed || !strings.Contains(problems, "--replace") {
		t.Errorf("the old copy is gone: got %d, %q", code, problems)
	}
	code, out, problems = mujina(t, at(name), at(name+"_copy"), "--replace", "--only", "users.email=ana7@acme.com", "--only", "users.id = 8")
	if code != Done || !strings.Contains(out, "2 rows in 1 table") || !strings.Contains(out, "It has 2 rows of users, what points to them, and") || strings.Contains(out, "ana7") {
		t.Errorf("only some rows: got %d, %q, %q", code, out, problems)
	}
	if code, out, problems := mujina(t, at(name), at(name+"_copy"), "--replace", "--rows", "0"); code != Done || !strings.Contains(out, "0 rows in 1 table") {
		t.Errorf("only the structure: got %d, %q, %q", code, out, problems)
	}
}

func TestDumpNoticeIsForPeople(t *testing.T) {
	const want = "There is no pg_dump 16 or newer here, so this uses the one in Docker. It is slower.\n"
	for _, json := range []bool{false, true} {
		var out bytes.Buffer
		cleared := false
		dumpNotice(&out, func() { cleared = true }, json, 16)
		if !json && (out.String() != want || !cleared) {
			t.Errorf("text notice: got %q, cleared=%v", out.String(), cleared)
		}
		if json && (out.Len() != 0 || cleared) {
			t.Errorf("JSON mode: got %q, cleared=%v", out.String(), cleared)
		}
	}
}
