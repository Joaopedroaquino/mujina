package postgres

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// families says how each type is treated. A type that is not here is hidden by leaving it out, or
// stops the copy. Only add one when internal/mask can hide it.
var families = map[string]schema.Family{
	"text": schema.Text, "varchar": schema.Text, "bpchar": schema.Text, "char": schema.Text, "name": schema.Text,
	"citext": schema.Text, "ltree": schema.Text,
	"bool": schema.Bool,
	"uuid": schema.UUID,
	"int2": schema.Small, "int4": schema.Small, "oid": schema.Small,
	"int4range": schema.Small, "int4multirange": schema.Small,
	"int8": schema.Number, "numeric": schema.Number, "float4": schema.Number, "float8": schema.Number, "money": schema.Number,
	"date": schema.Day, "daterange": schema.Day, "datemultirange": schema.Day,
	"timestamp": schema.Moment, "timestamptz": schema.Moment, "tsrange": schema.Moment, "tstzrange": schema.Moment,
	"tsmultirange": schema.Moment, "tstzmultirange": schema.Moment,
	"time": schema.Clock, "timetz": schema.Clock, "interval": schema.Clock,
	"json": schema.JSON, "jsonb": schema.JSON, "hstore": schema.HStore,
	"bytea": schema.Binary,
	"inet":  schema.Network, "cidr": schema.Network,
	"macaddr": schema.Hardware, "macaddr8": schema.Hardware,
	"point": schema.Position, "line": schema.Position, "lseg": schema.Position, "box": schema.Position,
	"path": schema.Position, "polygon": schema.Position, "circle": schema.Position,
	"vector": schema.Position, "halfvec": schema.Position, "cube": schema.Position,
	"tsvector": schema.Search,
}

// columnsSQL has one row for each column. A type can be a domain over an array of another domain, so
// it follows them down to a type that is not made from another one. Tables that belong to an
// extension are left out, because the extension fills them.
const columnsSQL = `
WITH RECURSIVE base AS (
	SELECT oid, oid AS root, typbasetype AS next, typnotnull AS required FROM pg_type
	UNION ALL
	SELECT b.oid, t.oid, t.typbasetype, b.required OR t.typnotnull FROM base b JOIN pg_type t ON t.oid = b.next
	WHERE b.next <> 0
), plain AS (
	SELECT b.oid, b.required, t.typname, t.typtype, t.typcategory, t.typelem FROM base b JOIN pg_type t ON t.oid = b.root
	WHERE b.next = 0
)
SELECT c.oid, n.nspname, c.relname, c.relkind = 'p', greatest(c.reltuples, 0)::bigint,
	a.attnum, a.attname, format_type(a.atttypid, a.atttypmod),
	coalesce(e.typname, p.typname), coalesce(e.typtype, p.typtype) = 'e', e.oid IS NOT NULL,
	NOT (a.attnotnull OR p.required), a.attgenerated <> '',
	c.relkind = 'p' AND EXISTS (
		SELECT 1 FROM pg_partition_tree(c.oid) tree
		JOIN pg_partitioned_table k ON k.partrelid = tree.relid AND k.partstrat IN ('l', 'r')
		JOIN pg_attribute x ON x.attrelid = tree.relid AND x.attnum = ANY (k.partattrs::int2[])
		WHERE x.attname = a.attname)
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
JOIN plain p ON p.oid = a.atttypid
LEFT JOIN plain e ON p.typcategory = 'A' AND e.oid = p.typelem
WHERE c.relkind IN ('r', 'p') AND NOT c.relispartition AND c.relpersistence <> 't'
	AND n.nspname <> 'information_schema' AND n.nspname !~ '^pg_'
	AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e')
ORDER BY n.nspname, c.relname, a.attnum`

const uniqueSQL = `
SELECT indrelid, indisprimary, (indkey::int2[])[0:indnkeyatts - 1] FROM pg_index
WHERE indisunique AND indrelid = ANY ($1::oid[]) ORDER BY indexrelid`

const constraintsSQL = `
SELECT conrelid, contype::text, conkey, confrelid, coalesce(confkey, '{}'), pg_get_constraintdef(oid) FROM pg_constraint
WHERE contype IN ('f', 'c') AND conparentid = 0 AND conkey IS NOT NULL AND conrelid = ANY ($1::oid[]) ORDER BY oid`

// catalog has the tables with what only Postgres knows about them.
type catalog struct {
	tables []*schema.Table
	// info is about each table. Partitioned tables have no rows of their own.
	info map[*schema.Table]*tableInfo
	byID map[uint32]*schema.Table
}

type tableInfo struct {
	id          uint32
	partitioned bool
	// position finds a column by the number that Postgres gave it.
	position map[int16]int
}

func readCatalog(ctx context.Context, tx pgx.Tx) (*catalog, error) {
	c := &catalog{info: map[*schema.Table]*tableInfo{}, byID: map[uint32]*schema.Table{}}
	if err := c.readColumns(ctx, tx); err != nil {
		return nil, fmt.Errorf("reading the tables: %w", err)
	}
	if err := c.readKeys(ctx, tx); err != nil {
		return nil, fmt.Errorf("reading the keys: %w", err)
	}
	if err := c.readConstraints(ctx, tx); err != nil {
		return nil, fmt.Errorf("reading the references: %w", err)
	}
	return c, nil
}

func (c *catalog) readColumns(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, columnsSQL)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id            uint32
			table         schema.Table
			column        schema.Column
			number        int16
			typeName      string
			partitioned   bool
			enum, isArray bool
		)
		err := rows.Scan(&id, &table.Space, &table.Name, &partitioned, &table.Rows, &number, &column.Name, &column.Type,
			&typeName, &enum, &isArray, &column.Nullable, &column.Generated, &column.Partition)
		if err != nil {
			return err
		}
		column.Family, column.Array = families[typeName], isArray
		if enum {
			column.Family = schema.Enum
		}
		t, found := c.byID[id]
		if !found {
			t = &table
			c.byID[id] = t
			c.tables = append(c.tables, t)
			c.info[t] = &tableInfo{id: id, partitioned: partitioned, position: map[int16]int{}}
		}
		c.info[t].position[number] = len(t.Columns)
		t.Columns = append(t.Columns, column)
	}
	return rows.Err()
}

func (c *catalog) ids() []uint32 {
	ids := make([]uint32, 0, len(c.tables))
	for _, t := range c.tables {
		ids = append(ids, c.info[t].id)
	}
	return ids
}

func (c *catalog) readKeys(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, uniqueSQL, c.ids())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uint32
		var primary bool
		var numbers []int16
		if err := rows.Scan(&id, &primary, &numbers); err != nil {
			return err
		}
		t := c.byID[id]
		// An index over a calculation has zeros where the columns would be.
		key := c.positions(t, slices.DeleteFunc(numbers, func(n int16) bool { return n == 0 }))
		if primary {
			t.Primary = key
		} else if len(key) > 0 {
			t.Unique = append(t.Unique, key)
		}
	}
	return rows.Err()
}

func (c *catalog) readConstraints(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, constraintsSQL, c.ids())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, other uint32
		var kind, definition string
		var from, to []int16
		if err := rows.Scan(&id, &kind, &from, &other, &to, &definition); err != nil {
			return err
		}
		t := c.byID[id]
		if kind == "c" {
			if len(from) == 1 {
				t.Columns[c.info[t].position[from[0]]].Allowed = allowed(definition)
			}
			continue
		}
		if parent, found := c.byID[other]; found {
			t.References = append(t.References, schema.Reference{From: c.positions(t, from), Table: parent, To: c.positions(parent, to)})
		}
	}
	return rows.Err()
}

func (c *catalog) positions(t *schema.Table, numbers []int16) []int {
	out := make([]int, 0, len(numbers))
	for _, n := range numbers {
		out = append(out, c.info[t].position[n])
	}
	return out
}

var (
	// listCheck is how Postgres writes CHECK (status IN ('paid', 'sent')).
	listCheck = regexp.MustCompile(`^CHECK \(\(+[^()]+\)?(?:::[\w ]+)? = ANY \(+ARRAY\[((?:\(?'(?:[^']|'')*'(?:::[\w ]+)?(?:\)::[\w ]+)?(?:, )?)+)\][^']*\)$`)
	literal   = regexp.MustCompile(`'((?:[^']|'')*)'`)
)

// allowed returns the values that a constraint lets in, when it is a list and nothing more.
func allowed(definition string) []string {
	found := listCheck.FindStringSubmatch(definition)
	if found == nil {
		return nil
	}
	var values []string
	for _, v := range literal.FindAllStringSubmatch(found[1], -1) {
		values = append(values, strings.ReplaceAll(v[1], "''", "'"))
	}
	return values
}
