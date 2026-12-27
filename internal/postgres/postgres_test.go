package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Joaopedroaquino/mujina/internal/copier"
	"github.com/Joaopedroaquino/mujina/internal/judge"
	"github.com/Joaopedroaquino/mujina/internal/pick"
	"github.com/Joaopedroaquino/mujina/internal/postgres"
)

// server returns the address of a Postgres where databases can be made and deleted. "make test" starts
// one. Without it, these tests are skipped.
func server(t *testing.T) string {
	t.Helper()
	s := os.Getenv("MUJINA_TEST_POSTGRES")
	if s == "" {
		t.Skip("MUJINA_TEST_POSTGRES is not set. Run make test")
	}
	return s
}

func connect(t *testing.T, address string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.WithoutCancel(t.Context())) })
	return conn
}

func do(t *testing.T, conn *pgx.Conn, sql string) {
	t.Helper()
	if _, err := conn.PgConn().Exec(t.Context(), sql).ReadAll(); err != nil {
		t.Fatalf("%.80s: %v", sql, err)
	}
}

// ask returns the first column of a query, as text.
func ask(t *testing.T, conn *pgx.Conn, sql string) []string {
	t.Helper()
	results, err := conn.PgConn().Exec(t.Context(), sql).ReadAll()
	if err != nil {
		t.Fatalf("%.80s: %v", sql, err)
	}
	var all []string
	for _, row := range results[0].Rows {
		all = append(all, string(row[0]))
	}
	return all
}

// database returns the address of a database that does not exist, and deletes it at the end.
func database(t *testing.T) string {
	t.Helper()
	u, err := url.Parse(server(t))
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("mujina_test_%08x", rand.Uint32())
	t.Cleanup(func() {
		conn, err := pgx.Connect(context.Background(), server(t))
		if err == nil {
			_, _ = conn.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
			_ = conn.Close(context.Background())
		}
	})
	u.Path = "/" + name
	return u.String()
}

// town makes a database from testdata/town.sql.
func town(t *testing.T, more ...string) (address string, conn *pgx.Conn) {
	t.Helper()
	sql, err := os.ReadFile("testdata/town.sql")
	if err != nil {
		t.Fatal(err)
	}
	address = database(t)
	do(t, connect(t, server(t)), "CREATE DATABASE "+address[strings.LastIndex(address, "/")+1:strings.LastIndex(address+"?", "?")])
	conn = connect(t, address)
	do(t, conn, string(sql))
	for _, one := range more {
		do(t, conn, one)
	}
	return address, conn
}

func link(t *testing.T, address string) postgres.Link {
	t.Helper()
	l, err := postgres.ParseLink(address)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func run(t *testing.T, from, to string, rows int, rules judge.Rules, replace bool) (*copier.Result, error) {
	t.Helper()
	ctx := t.Context()
	src, err := postgres.OpenSource(ctx, link(t, from))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close(ctx) }()
	plan, err := copier.Look(ctx, src, rules)
	if err != nil {
		return nil, err
	}
	if err := plan.Verdicts.Undecided(plan.Database); err != nil {
		return nil, err
	}
	dst, err := postgres.CreateTarget(ctx, link(t, to), replace)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dst.Close(ctx) }()
	return copier.Copy(ctx, src, dst, plan, copier.Options{Rows: rows, Secret: []byte("test")})
}

func TestTown(t *testing.T) {
	t.Parallel()
	from, src := town(t)
	to := database(t)

	result, err := run(t, from, to, 100, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	dst := connect(t, to)

	t.Run("nothing of anybody is left", func(t *testing.T) {
		for _, table := range []string{"people", `"Order Items"`, "billing.events", "billing.notes", "vehicles", "trucks", "diary"} {
			for _, row := range ask(t, dst, "SELECT t::text FROM "+table+" t") {
				for _, secret := range []string{"Anastasia", "acme", "secret1", "Avenida", "PLATE", "LORRY", "diary", "200.1.2.", "nickname", "midnight", "deadbeef"} {
					if strings.Contains(row, secret) {
						t.Fatalf("%q is still in %s: %s", secret, table, row)
					}
				}
			}
		}
	})

	t.Run("hstore fields stay and values change", func(t *testing.T) {
		const checks = `SELECT
			(fields ? 'display_name' AND fields ? 'mail' AND fields ? 'nothing'
				AND fields ? 'empty' AND fields ? 'literal_null'
				AND NOT fields ? 'synthetic@example.com'
				AND cardinality(akeys(fields)) = 6
				AND fields->'nothing' IS NULL AND fields->'empty' = ''
				AND fields->'literal_null' IS NOT NULL AND fields->'literal_null' <> 'NULL'
				AND fields->'display_name' = note
				AND fields->'display_name' <> E'Dummy \n"Name" \\ path => comma,'
				AND fields->'mail' <> 'synthetic@example.com'
				AND fields->'mail' = others[1]->'mail'
				AND others[2] IS NULL AND others[3] = ''::hstore
				AND optional IS NULL)::text FROM preferences WHERE id = 1
			UNION ALL SELECT (fields = ''::hstore AND cardinality(others) = 0
				AND optional = ''::hstore)::text FROM preferences WHERE id = 2`
		if got := ask(t, dst, checks); !slices.Equal(got, []string{"true", "true"}) {
			t.Errorf("hstore checks failed: %v", got)
		}
		if got := ask(t, src, "SELECT fields->'mail' FROM preferences WHERE id = 1"); !slices.Equal(got, []string{"synthetic@example.com"}) {
			t.Error("the source hstore changed")
		}
	})

	t.Run("what identifies one person identifies another", func(t *testing.T) {
		if got := ask(t, dst, "SELECT count(*) - count(DISTINCT cpf) FROM people"); got[0] != "0" {
			t.Errorf("%s documents became the same", got[0])
		}
		before := ask(t, src, "SELECT cpf FROM people")
		for _, cpf := range ask(t, dst, "SELECT cpf FROM people") {
			if slices.Contains(before, cpf) {
				t.Errorf("the document %s is somebody's", cpf)
			}
		}
	})

	t.Run("groups stay readable", func(t *testing.T) {
		for sql, want := range map[string]string{
			"SELECT DISTINCT kind FROM billing.events ORDER BY 1": "login logout",
			"SELECT DISTINCT status FROM teams ORDER BY 1":        "active archived",
			"SELECT DISTINCT position FROM players":               "left",
			"SELECT DISTINCT country FROM teams":                  "BR",
			"SELECT DISTINCT mood FROM people":                    "happy",
		} {
			if got := strings.Join(ask(t, dst, sql), " "); got != want {
				t.Errorf("%s: got %q, want %q", sql, got, want)
			}
		}
	})

	t.Run("the shape is the same", func(t *testing.T) {
		// The things that a schema has, without the ones that were left out on purpose.
		const things = `
			SELECT conrelid::regclass || ' ' || conname || ' ' || pg_get_constraintdef(oid) || ' ' || convalidated FROM pg_constraint
			WHERE connamespace::regnamespace::text IN ('public', 'billing') AND conname NOT IN ('email_address_check', 'people_balance_check')
			UNION ALL SELECT indexdef FROM pg_indexes WHERE schemaname IN ('public', 'billing')
			UNION ALL SELECT tgrelid::regclass || ' ' || tgname FROM pg_trigger WHERE NOT tgisinternal
			UNION ALL SELECT viewname FROM pg_views WHERE schemaname = 'public'
			UNION ALL SELECT sequencename || ' ' || last_value FROM pg_sequences
			ORDER BY 1`
		want, got := ask(t, src, things), ask(t, dst, things)
		for _, one := range want {
			if !slices.Contains(got, one) {
				t.Errorf("missing: %s", one)
			}
		}
	})

	t.Run("a check that could not come back whole still holds for new rows", func(t *testing.T) {
		var got []string
		for _, p := range result.Problems {
			got = append(got, p.Step.Name+": "+p.Err.Error())
		}
		slices.Sort(got)
		// The first one is about Postgres, which cannot look inside an array of a domain.
		if len(got) != 2 || !strings.HasPrefix(got[0], "public.email_address email_address_check: old rows were not checked") ||
			got[1] != "public.people people_balance_check: hidden values do not respect it. New ones have to" {
			t.Errorf("got the problems %q", got)
		}
		if got := ask(t, dst, "SELECT conname FROM pg_constraint WHERE NOT convalidated ORDER BY 1"); !slices.Equal(got, []string{"email_address_check", "people_balance_check"}) {
			t.Errorf("the checks that only hold for new rows are %v", got)
		}
	})

	t.Run("nothing leads to other servers", func(t *testing.T) {
		if got := ask(t, dst, "SELECT count(*) FROM pg_foreign_server"); got[0] != "0" {
			t.Errorf("there are %s foreign servers", got[0])
		}
		if len(result.LeftOut) != 3 {
			t.Errorf("got %d things left out, want 3", len(result.LeftOut))
		}
	})

	t.Run("dates of a row keep their order", func(t *testing.T) {
		if got := ask(t, dst, "SELECT count(*) FROM people WHERE email = boss OR born IS NULL"); got[0] != "0" {
			t.Errorf("%s rows are wrong", got[0])
		}
	})

	t.Run("a new row does not get the number of an old one", func(t *testing.T) {
		do(t, dst, `INSERT INTO "Order Items" ("select") VALUES (1)`)
	})

	t.Run("the source did not change", func(t *testing.T) {
		if got := ask(t, src, "SELECT count(*) FROM people"); got[0] != "1000" {
			t.Errorf("there are %s people", got[0])
		}
	})
}

// Somebody has a boss in upper case, events in many partitions, and notes that point to them with three
// columns. The events of the boss are not of this person.
func TestOnlyOnePerson(t *testing.T) {
	t.Parallel()
	from, _ := town(t)
	src, err := postgres.OpenSource(t.Context(), link(t, from))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close(t.Context()) }()
	plan, err := copier.Look(t.Context(), src, nil)
	if err != nil {
		t.Fatal(err)
	}
	only := func(rows int, asked ...pick.Only) (*pgx.Conn, map[string]copier.TableResult) {
		t.Helper()
		start, err := pick.Find(t.Context(), src, plan.Database, asked, rows)
		if err != nil {
			t.Fatal(err)
		}
		to := database(t)
		dst, err := postgres.CreateTarget(t.Context(), link(t, to), false)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = dst.Close(t.Context()) }()
		result, err := copier.Copy(t.Context(), src, dst, plan, copier.Options{Rows: rows, Start: start, Secret: []byte("test")})
		if err != nil {
			t.Fatal(err)
		}
		tables := map[string]copier.TableResult{}
		for _, one := range result.Tables {
			tables[one.Table.String()] = one
		}
		return connect(t, to), tables
	}

	dst, tables := only(100, pick.Only{Column: "people.email", Value: "Person302@acme.com"})
	// Person 302 is the boss of 604 and 605. Above are 151, 75, 37, 18, 9, 4, 2 and 1.
	for sql, want := range map[string]string{
		"SELECT count(*) FROM people":                                      "11",
		"SELECT string_agg(id::text, ' ' ORDER BY id) FROM billing.events": "301 603 604 1301 1603 1604 2301 2603 2604 3301 3603 3604 4301 4603 4604",
		"SELECT count(event_day) FROM billing.notes":                       "15",
		"SELECT count(*) FROM billing.notes WHERE event_day IS NULL":       "0",
		`SELECT count(*) FROM "Order Items"`:                               "50",
		"SELECT count(*) FROM diary":                                       "40",
	} {
		if got := ask(t, dst, sql); got[0] != want {
			t.Errorf("%s: got %s, want %s", sql, got[0], want)
		}
	}
	for table, apart := range map[string]bool{"people": false, "billing.events": false, "billing.notes": false, "teams": true, "diary": true} {
		if one := tables[table]; one.Apart != apart || one.More {
			t.Errorf("%s: got %+v", table, one)
		}
	}

	// The events of the person fill the table, before the ones of who is further away. The last come first.
	dst, tables = only(4, pick.Only{Column: "people.email", Value: "person302@acme.com"})
	if got := ask(t, dst, "SELECT id FROM billing.events ORDER BY id"); !slices.Equal(got, []string{"1301", "2301", "3301", "4301"}) || !tables["billing.events"].More || tables["people"].More {
		t.Errorf("got the events %v, and %+v", got, tables)
	}

	for want, asked := range map[string]pick.Only{
		"no row of people has that value in email":   {Column: "people.email", Value: "nobody@acme.com"},
		"invalid input syntax for type bigint":       {Column: "people.cpf", Value: "x' OR true --"},
		"operator does not exist: json":              {Column: "billing.events.payload", Value: "{}"},
		"there is no column called people.telephone": {Column: "people.telephone", Value: "1"},
	} {
		// Each error ends the transaction, so each one has its own.
		src, err := postgres.OpenSource(t.Context(), link(t, from))
		if err != nil {
			t.Fatal(err)
		}
		plan, err := copier.Look(t.Context(), src, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pick.Find(t.Context(), src, plan.Database, []pick.Only{asked}, 5); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
		_ = src.Close(t.Context())
	}
}

func TestTheSameSecretMakesTheSameCopy(t *testing.T) {
	t.Parallel()
	from, _ := town(t)
	const all = "SELECT p::text FROM people p ORDER BY email"
	var copies [2][]string
	for i := range copies {
		to := database(t)
		if _, err := run(t, from, to, 50, nil, false); err != nil {
			t.Fatal(err)
		}
		copies[i] = ask(t, connect(t, to), all)
	}
	if len(copies[0]) == 0 || !slices.Equal(copies[0], copies[1]) {
		t.Errorf("the copies have %d and %d people, and they are not the same", len(copies[0]), len(copies[1]))
	}
}

func TestSomebodyDecidesAboutAnUnknownType(t *testing.T) {
	t.Parallel()
	from, _ := town(t, "UPDATE odd SET tree = '<a/>'; ALTER TABLE odd ALTER tree SET NOT NULL")
	to := database(t)
	_, err := run(t, from, to, 10, nil, false)
	if !errors.Is(err, judge.ErrUndecided) || !strings.Contains(err.Error(), "--keep odd.tree") {
		t.Fatalf("got %v", err)
	}
	if _, err := pgx.Connect(t.Context(), to); err == nil {
		t.Error("a database was made before anybody decided")
	}
	if _, err := run(t, from, to, 10, judge.Rules{{Column: "odd.tree", Keep: true}}, false); err != nil {
		t.Fatal(err)
	}
	if got := ask(t, connect(t, to), "SELECT tree FROM odd"); !slices.Equal(got, []string{"<a/>"}) {
		t.Errorf("got %v", got)
	}
}

func TestTargetIsNeverSomebodysDatabase(t *testing.T) {
	t.Parallel()
	from, src := town(t)

	// The worst mistake: the two addresses are the same.
	for _, replace := range []bool{false, true} {
		if _, err := run(t, from, from, 10, nil, replace); !errors.Is(err, postgres.ErrNotEmpty) {
			t.Errorf("replace %v: got %v", replace, err)
		}
	}
	if got := ask(t, src, "SELECT count(*) FROM people"); got[0] != "1000" {
		t.Fatalf("there are %s people", got[0])
	}

	to := database(t)
	if _, err := run(t, from, to, 10, nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, from, to, 10, nil, false); !errors.Is(err, postgres.ErrNotEmpty) || !strings.Contains(err.Error(), "--replace") {
		t.Errorf("a second copy got %v", err)
	}
	connect(t, to) // somebody is using the old copy
	if _, err := run(t, from, to, 10, nil, true); err != nil {
		t.Errorf("replacing got %v", err)
	}
}

// Docker makes an empty database when it is asked to, so this is how many people start.
func TestAnEmptyDatabaseCanBeTheTarget(t *testing.T) {
	t.Parallel()
	from, _ := town(t)
	to := database(t)
	do(t, connect(t, server(t)), "CREATE DATABASE "+link(t, to).Database())

	dst, err := postgres.CreateTarget(t.Context(), link(t, to), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := dst.Discard(t.Context()); err == nil {
		t.Error("nobody was told that the database is still there")
	}
	for _, replace := range []bool{false, true} {
		if _, err := run(t, from, to, 10, nil, replace); err != nil {
			t.Errorf("replace %v: %v", replace, err)
		}
	}
}

func TestSourceCannotWrite(t *testing.T) {
	t.Parallel()
	from, conn := town(t)
	src, err := postgres.OpenSource(t.Context(), link(t, from))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close(t.Context()) }()
	// The only way in is what Source asks for. This is what the server thinks of the transaction.
	if got := ask(t, conn, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND state = 'idle in transaction'"); got[0] != "1" {
		t.Errorf("there are %s transactions open, want 1", got[0])
	}
	if err := src.TryToWrite(t.Context()); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Errorf("writing in the source got %v", err)
	}
}
