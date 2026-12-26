package postgres

import (
	"cmp"
	"context"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// Source is a database that is only read. Everything is read in one transaction that cannot write,
// so the copy is of a single moment, and nobody has to stop working.
type Source struct {
	link    Link
	conn    *pgx.Conn
	tx      pgx.Tx
	catalog *catalog
	major   int
	// parts has the name of each table that has rows, by the number that Postgres gave it.
	parts map[uint32]string

	// DockerDump is told the server major version when Definition uses Docker for pg_dump.
	// It may be nil.
	DockerDump func(major int)
}

// settings make both sides write and read values in the same way.
var settings = []string{
	"client_encoding = 'UTF8'", "datestyle = 'ISO, YMD'", "intervalstyle = 'postgres'", "timezone = 'UTC'",
	"lc_monetary = 'C'", "extra_float_digits = 3", "bytea_output = 'hex'",
	"statement_timeout = 0", "idle_in_transaction_session_timeout = 0",
	// Waiting for a lock would make others wait behind us.
	"lock_timeout = '5s'",
	// With row security, a table could look smaller than it is. An error is better.
	"row_security = off",
}

// OpenSource connects, and starts the only transaction that there will be.
func OpenSource(ctx context.Context, l Link) (*Source, error) {
	conn, err := l.connect(ctx)
	if err != nil {
		return nil, err
	}
	s := &Source{link: l, conn: conn, parts: map[uint32]string{}}
	if err := s.start(ctx); err != nil {
		_ = conn.Close(ctx)
		return nil, fmt.Errorf("cannot read %s: %w", l, reason(err))
	}
	return s, nil
}

func (s *Source) start(ctx context.Context) (err error) {
	s.tx, err = s.conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	for _, one := range settings {
		if _, err := s.tx.Exec(ctx, "SET LOCAL "+one); err != nil {
			return err
		}
	}
	var version string
	if err := s.tx.QueryRow(ctx, "SHOW server_version_num").Scan(&version); err != nil {
		return err
	}
	number, err := strconv.Atoi(version)
	if err != nil {
		return err
	}
	if s.major = number / 10000; s.major < oldest {
		return fmt.Errorf("it is Postgres %d, and the oldest that works is %d", s.major, oldest)
	}
	return nil
}

// oldest is the first version of Postgres that the tests run on.
const oldest = 14

// Close ends the transaction. There is never anything to save.
func (s *Source) Close(ctx context.Context) error { return s.conn.Close(ctx) }

// Schema reads the tables, and looks at some values to learn what they are like.
func (s *Source) Schema(ctx context.Context) (*schema.Database, error) {
	c, err := readCatalog(ctx, s.tx)
	if err != nil {
		return nil, err
	}
	s.catalog = c
	db := schema.New(c.tables)
	for _, t := range db.Tables {
		if err := s.lookAtValues(ctx, t); err != nil {
			return nil, fmt.Errorf("looking at %s: %w", t, reason(err))
		}
	}
	return db, nil
}

const (
	// looked is how many rows are looked at in each table.
	looked = 10_000
	// wide is the largest value, in bytes, that can be the name of a group.
	wide = 200
	// together is how many columns are asked about at once. Postgres has a limit.
	together = 200
)

// lookAtValues fills the facts of the columns that could be a group or a short code. Values that are
// too wide are never read: they count as very long.
func (s *Source) lookAtValues(ctx context.Context, t *schema.Table) error {
	var columns []*schema.Column
	for _, c := range t.Written() {
		if (c.Family == schema.Text || c.Family == schema.Number) && !c.Array {
			columns = append(columns, c)
		}
	}
	for some := range slices.Chunk(columns, together) {
		var inside, outside []string
		var into []any
		values := make([][]*string, len(some))
		for i, c := range some {
			inside = append(inside, fmt.Sprintf("%s AS c%d", name(c.Name), i))
			outside = append(outside, fmt.Sprintf(`count(c%[1]d),
				coalesce(max(CASE WHEN pg_column_size(c%[1]d) > %[2]d THEN %[2]d ELSE length(c%[1]d::text) END), 0),
				(SELECT array_agg(v) FROM (SELECT DISTINCT CASE WHEN pg_column_size(c%[1]d) <= %[2]d THEN c%[1]d::text END AS v
					FROM sample WHERE c%[1]d IS NOT NULL LIMIT %[3]d) few)`, i, wide, schema.Few+1))
			into = append(into, &c.Facts.Counted, &c.Facts.Longest, &values[i])
		}
		sql := fmt.Sprintf("WITH sample AS MATERIALIZED (SELECT %s FROM %s LIMIT %d) SELECT %s FROM sample",
			strings.Join(inside, ", "), s.from(t), looked, strings.Join(outside, ", "))
		if err := s.tx.QueryRow(ctx, sql).Scan(into...); err != nil {
			return err
		}
		for i, c := range some {
			if len(values[i]) <= schema.Few && !slices.Contains(values[i], nil) {
				for _, v := range values[i] {
					c.Facts.Values = append(c.Facts.Values, *v)
				}
			}
		}
	}
	return nil
}

// from is how a table is written after FROM. The rows of a partitioned table are in its partitions,
// and the rows of any other table are only its own.
func (s *Source) from(t *schema.Table) string {
	if s.catalog.info[t].partitioned {
		return name(t.Space, t.Name)
	}
	return "ONLY " + name(t.Space, t.Name)
}

// Newest implements pick.Source.
func (s *Source) Newest(ctx context.Context, t *schema.Table, n int) ([]schema.Address, error) {
	last := make([]string, len(t.Primary))
	for i, at := range t.Primary {
		last[i] = name(t.Columns[at].Name) + " DESC"
	}
	sql := "SELECT tableoid::text || ctid::text FROM " + s.from(t)
	if len(last) > 0 {
		sql += " ORDER BY " + strings.Join(last, ", ")
	}
	return s.addresses(ctx, fmt.Sprintf("%s LIMIT %d", sql, n))
}

// Parents implements pick.Source.
func (s *Source) Parents(ctx context.Context, t *schema.Table, r schema.Reference, rows []schema.Address) ([]schema.Address, error) {
	var on []string
	for i := range r.From {
		on = append(on, fmt.Sprintf("parent.%s = child.%s", name(r.Table.Columns[r.To[i]].Name), name(t.Columns[r.From[i]].Name)))
	}
	var all []schema.Address
	for part, places := range byPart(rows) {
		from, err := s.part(ctx, part)
		if err != nil {
			return nil, err
		}
		some, err := s.addresses(ctx, fmt.Sprintf(
			"SELECT DISTINCT parent.tableoid::text || parent.ctid::text FROM ONLY %s child JOIN %s parent ON %s WHERE child.ctid = ANY ($1::text::tid[])",
			from, s.from(r.Table), strings.Join(on, " AND ")), places)
		if err != nil {
			return nil, err
		}
		all = append(all, some...)
	}
	return all, nil
}

// Having implements pick.Source. Postgres reads the value as the type of the column.
func (s *Source) Having(ctx context.Context, t *schema.Table, column int, value string, n int) ([]schema.Address, error) {
	return s.last(ctx, t, fmt.Sprintf("WHERE this.%s = $1", name(t.Columns[column].Name)), value, n)
}

// Children implements pick.Source.
func (s *Source) Children(ctx context.Context, t *schema.Table, r schema.Reference, rows []schema.Address, n int) ([]schema.Address, error) {
	var on []string
	for i := range r.From {
		on = append(on, fmt.Sprintf("parent.%s = this.%s", name(r.Table.Columns[r.To[i]].Name), name(t.Columns[r.From[i]].Name)))
	}
	var all []schema.Address
	for part, places := range byPart(rows) {
		from, err := s.part(ctx, part)
		if err != nil {
			return nil, err
		}
		which := fmt.Sprintf("JOIN ONLY %s parent ON %s WHERE parent.ctid = ANY ($1::text::tid[])", from, strings.Join(on, " AND "))
		some, err := s.last(ctx, t, which, places, n-len(all))
		if err != nil {
			return nil, err
		}
		if all = append(all, some...); len(all) == n {
			break
		}
	}
	return all, nil
}

// last returns up to n rows of a table, called "this", among the ones that a condition finds.
//
// With OFFSET 0, Postgres finds the rows first and sorts them after. Without it, it may read the whole
// table from the end, because it hopes to find enough of them on the way.
func (s *Source) last(ctx context.Context, t *schema.Table, which, argument string, n int) ([]schema.Address, error) {
	columns, order := []string{"this.tableoid::text || this.ctid::text AS address"}, []string{}
	for i, at := range t.Primary {
		columns = append(columns, fmt.Sprintf("this.%s AS k%d", name(t.Columns[at].Name), i))
		order = append(order, fmt.Sprintf("k%d DESC", i))
	}
	sql := fmt.Sprintf("SELECT address FROM (SELECT %s FROM %s this %s OFFSET 0) found", strings.Join(columns, ", "), s.from(t), which)
	if len(order) > 0 {
		sql += " ORDER BY " + strings.Join(order, ", ")
	}
	return s.addresses(ctx, fmt.Sprintf("%s LIMIT %d", sql, n), argument)
}

func (s *Source) addresses(ctx context.Context, sql string, args ...any) ([]schema.Address, error) {
	rows, err := s.tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, reason(err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[schema.Address])
}

// byPart splits addresses such as 16385(0,1) by table, and writes the places as a list of Postgres.
func byPart(rows []schema.Address) iter.Seq2[uint32, string] {
	return func(yield func(uint32, string) bool) {
		id := func(a schema.Address) string { before, _, _ := strings.Cut(string(a), "("); return before }
		sorted := slices.SortedStableFunc(slices.Values(rows), func(a, b schema.Address) int { return cmp.Compare(id(a), id(b)) })
		for len(sorted) > 0 {
			first := id(sorted[0])
			end := slices.IndexFunc(sorted, func(a schema.Address) bool { return id(a) != first })
			if end < 0 {
				end = len(sorted)
			}
			places := make([]string, end)
			for i, a := range sorted[:end] {
				places[i] = `"` + strings.TrimPrefix(string(a), first) + `"`
			}
			number, _ := strconv.ParseUint(first, 10, 32)
			if !yield(uint32(number), "{"+strings.Join(places, ",")+"}") {
				return
			}
			sorted = sorted[end:]
		}
	}
}

// part is the full name of a table with rows.
func (s *Source) part(ctx context.Context, id uint32) (string, error) {
	if found, ok := s.parts[id]; ok {
		return found, nil
	}
	var space, table string
	err := s.tx.QueryRow(ctx, "SELECT n.nspname, c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.oid = $1", id).Scan(&space, &table)
	if err != nil {
		return "", reason(err)
	}
	s.parts[id] = name(space, table)
	return s.parts[id], nil
}

// readAtOnce is how many rows are asked for in one query.
const readAtOnce = 5000

// Rows reads the rows at some addresses. The values are only good until the next row.
func (s *Source) Rows(ctx context.Context, t *schema.Table, rows []schema.Address) iter.Seq2[schema.Row, error] {
	var columns []string
	for _, c := range t.Written() {
		columns = append(columns, name(c.Name))
	}
	return func(yield func(schema.Row, error) bool) {
		row := make(schema.Row, len(columns))
		for some := range slices.Chunk(rows, readAtOnce) {
			for part, places := range byPart(some) {
				from, err := s.part(ctx, part)
				if err != nil {
					yield(nil, err)
					return
				}
				// Values stay as text, exactly as Postgres writes them. Nothing is lost on the way.
				result := s.conn.PgConn().ExecParams(ctx, fmt.Sprintf("SELECT %s FROM ONLY %s WHERE ctid = ANY ($1::text::tid[])",
					strings.Join(columns, ", "), from), [][]byte{[]byte(places)}, nil, nil, nil)
				for result.NextRow() {
					for i, v := range result.Values() {
						row[i] = schema.Value{Text: string(v), Valid: v != nil}
					}
					if !yield(row, nil) {
						_, _ = result.Close()
						return
					}
				}
				if _, err := result.Close(); err != nil {
					yield(nil, reason(err))
					return
				}
			}
		}
	}
}
