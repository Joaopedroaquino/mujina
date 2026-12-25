package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// Target is the new database. It is always one that did not exist, or that was empty, or that Mujina
// made before.
type Target struct {
	link Link
	conn *pgx.Conn
	// made says that this run created the database, and may delete it.
	made bool
	// aside has the checks that were taken out while the rows go in.
	aside []check
}

// check is a rule of the schema about the values of one row.
type check struct{ change, owner, name, definition string }

// mark is written on the databases that Mujina makes. Only those are ever replaced.
const mark = "Made by Mujina. It is a copy, and it can be replaced."

func (l Link) marked() string {
	return "COMMENT ON DATABASE " + name(l.Database()) + " IS '" + mark + "'"
}

// ErrNotEmpty is about a target with something in it.
var ErrNotEmpty = errors.New("it is not empty")

// CreateTarget makes the database, and never touches one that has something in it. With replace, it
// first deletes the one that is there, but only if Mujina made it.
func CreateTarget(ctx context.Context, l Link, replace bool) (*Target, error) {
	conn, err := l.connect(ctx)
	switch {
	case hasCode(err, "3D000"): // there is no such database
		return create(ctx, l, "CREATE DATABASE "+name(l.Database())+" TEMPLATE template0")
	case err != nil:
		return nil, err
	}
	var things int
	var ours bool
	err = conn.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname <> 'information_schema' AND n.nspname !~ '^pg_'
			AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = c.oid AND d.deptype = 'e')),
		coalesce((SELECT shobj_description(oid, 'pg_database') FROM pg_database WHERE datname = current_database()) = $1, false)`,
		mark).Scan(&things, &ours)
	if err != nil {
		_ = conn.Close(ctx)
		return nil, fmt.Errorf("cannot look at %s: %w", l, reason(err))
	}
	if things == 0 {
		// From now on everything in it is a copy, so it can be replaced like one. Without permission to
		// mark it, the copy is still good.
		_, _ = conn.Exec(ctx, l.marked())
		return prepared(ctx, &Target{link: l, conn: conn, made: ours})
	}
	_ = conn.Close(ctx)
	if !ours {
		return nil, fmt.Errorf("%s: %w, and Mujina did not make it. Choose another name", l, ErrNotEmpty)
	}
	if !replace {
		return nil, fmt.Errorf("%s: %w. Mujina made it, so --replace can delete it and make another one", l, ErrNotEmpty)
	}
	return create(ctx, l, "DROP DATABASE "+name(l.Database())+" WITH (FORCE)", "CREATE DATABASE "+name(l.Database())+" TEMPLATE template0")
}

func create(ctx context.Context, l Link, statements ...string) (*Target, error) {
	if err := l.elsewhere(ctx, statements...); err != nil {
		return nil, fmt.Errorf("cannot create %s: %w", l, reason(err))
	}
	conn, err := l.connect(ctx)
	if err != nil {
		return nil, err
	}
	t := &Target{link: l, conn: conn, made: true}
	if _, err := conn.Exec(ctx, l.marked()); err != nil {
		return nil, errors.Join(fmt.Errorf("cannot mark %s: %w", l, reason(err)), t.Discard(ctx))
	}
	return prepared(ctx, t)
}

// elsewhere runs statements about a database while connected to another one.
func (l Link) elsewhere(ctx context.Context, statements ...string) error {
	conn, err := l.at("postgres").connect(ctx)
	if hasCode(err, "3D000") {
		conn, err = l.at("template1").connect(ctx)
	}
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	for _, s := range statements {
		if _, err := conn.Exec(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

func prepared(ctx context.Context, t *Target) (*Target, error) {
	for _, one := range append(settings, "synchronous_commit = off") {
		if _, err := t.conn.Exec(ctx, "SET "+one); err != nil {
			return nil, errors.Join(reason(err), t.Discard(ctx))
		}
	}
	return t, nil
}

// Close ends the connection. The copy stays.
func (t *Target) Close(ctx context.Context) error { return t.conn.Close(ctx) }

// Discard deletes a copy that did not get to the end. A database that was there before is not deleted,
// and that is an error, because half of a copy stays in it.
func (t *Target) Discard(ctx context.Context) error {
	_ = t.conn.Close(ctx)
	if !t.made {
		return fmt.Errorf("%s was there before", t.link)
	}
	return t.link.elsewhere(ctx, "DROP DATABASE IF EXISTS "+name(t.link.Database())+" WITH (FORCE)")
}

// Prepare builds the tables, still without keys. The checks of the schema wait too: a hidden value may
// not respect them, and that is no reason to have no copy.
func (t *Target) Prepare(ctx context.Context, d schema.Definition) ([]schema.Problem, error) {
	problems := t.run(ctx, d.Before)
	for _, p := range problems {
		if p.Step.Kind == "TABLE" {
			all := make([]error, 0, len(problems))
			for _, p := range problems {
				all = append(all, fmt.Errorf("%s %s: %w", strings.ToLower(p.Step.Kind), p.Step.Name, p.Err))
			}
			return nil, fmt.Errorf("the target could not build every table:\n%w", errors.Join(all...))
		}
	}
	return problems, t.setChecksAside(ctx)
}

func (t *Target) run(ctx context.Context, steps []schema.Step) []schema.Problem {
	var problems []schema.Problem
	for _, s := range steps {
		if s.Kind == "" {
			// These are settings, and an older server does not know them all.
			for one := range strings.SplitSeq(s.SQL, ";\n") {
				_, _ = t.conn.PgConn().Exec(ctx, one).ReadAll()
			}
			continue
		}
		if _, err := t.conn.PgConn().Exec(ctx, s.SQL).ReadAll(); err != nil && !harmless(s, err) {
			problems = append(problems, schema.Problem{Step: s, Err: reason(err)})
		}
	}
	return problems
}

// harmless is about things that every new database already has.
func harmless(s schema.Step, err error) bool {
	return s.Kind == "COMMENT" || s.Kind == "SCHEMA" && hasCode(err, "42P06")
}

const checksSQL = `
SELECT CASE WHEN c.contypid = 0 THEN 'TABLE' ELSE 'DOMAIN' END,
	CASE WHEN c.contypid = 0 THEN c.conrelid::regclass::text ELSE c.contypid::regtype::text END,
	c.conname, pg_get_constraintdef(c.oid)
FROM pg_constraint c JOIN pg_namespace n ON n.oid = c.connamespace
WHERE c.contype = 'c' AND c.conislocal AND c.coninhcount = 0 AND n.nspname <> 'information_schema' AND n.nspname !~ '^pg_'
	AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid IN (c.conrelid, c.contypid) AND d.deptype = 'e')
ORDER BY c.oid`

func (t *Target) setChecksAside(ctx context.Context) error {
	rows, err := t.conn.Query(ctx, checksSQL)
	if err != nil {
		return reason(err)
	}
	t.aside, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (c check, err error) {
		return c, row.Scan(&c.change, &c.owner, &c.name, &c.definition)
	})
	if err != nil {
		return reason(err)
	}
	for _, c := range t.aside {
		if _, err := t.conn.Exec(ctx, fmt.Sprintf("ALTER %s %s DROP CONSTRAINT %s", c.change, c.owner, name(c.name))); err != nil {
			return reason(err)
		}
	}
	return nil
}

// Load writes the rows of a table.
func (t *Target) Load(ctx context.Context, table *schema.Table, rows iter.Seq2[schema.Row, error]) error {
	var columns []string
	for _, c := range table.Written() {
		columns = append(columns, name(c.Name))
	}
	next, stop := iter.Pull2(rows)
	defer stop()
	in := &copyText{next: next}
	_, err := t.conn.PgConn().CopyFrom(ctx, in, fmt.Sprintf("COPY %s (%s) FROM STDIN", name(table.Space, table.Name), strings.Join(columns, ", ")))
	if in.err != nil {
		return in.err // the target only knows that the rows stopped coming
	}
	return reason(err)
}

// copyText writes rows as COPY reads them: a tab between values, a line for each row, and \N for NULL.
type copyText struct {
	next func() (schema.Row, error, bool)
	line bytes.Buffer
	err  error
}

var escapes = strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`, "\t", `\t`)

func (c *copyText) Read(p []byte) (int, error) {
	for c.line.Len() < len(p) {
		row, err, more := c.next()
		if err != nil {
			c.err = err
			return 0, err
		}
		if !more {
			break
		}
		for i, v := range row {
			if i > 0 {
				c.line.WriteByte('\t')
			}
			if !v.Valid {
				c.line.WriteString(`\N`)
				continue
			}
			_, _ = escapes.WriteString(&c.line, v.Text)
		}
		c.line.WriteByte('\n')
	}
	if c.line.Len() == 0 {
		return 0, io.EOF
	}
	return c.line.Read(p)
}

// Finish builds everything that waited for the rows, and brings the checks back. What does not work is
// returned, and the rest of the copy is still good.
func (t *Target) Finish(ctx context.Context, d schema.Definition) ([]schema.Problem, error) {
	problems := t.run(ctx, d.After)
	for _, c := range t.aside {
		add := fmt.Sprintf("ALTER %s %s ADD CONSTRAINT %s %s", c.change, c.owner, name(c.name), c.definition)
		_, err := t.conn.Exec(ctx, add)
		if err == nil {
			continue
		}
		// The rule is still good for the rows that programs write from now on.
		if _, again := t.conn.Exec(ctx, add+" NOT VALID"); again == nil && hasCode(err, "23514") {
			err = errors.New("hidden values do not respect it. New ones have to")
		} else if again == nil {
			err = fmt.Errorf("old rows were not checked, because of another problem: %w", reason(err))
		}
		problems = append(problems, schema.Problem{Step: schema.Step{Kind: "CHECK", Name: c.owner + " " + c.name, SQL: add}, Err: err})
	}
	_, err := t.conn.Exec(ctx, "ANALYZE")
	return problems, reason(err)
}
