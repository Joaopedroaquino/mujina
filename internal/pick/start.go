package pick

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// Only is what a person asked for: the rows with a value in a column.
type Only struct {
	// Column is table.column, or schema.table.column.
	Column string
	Value  string
}

// ParseOnly reads table.column=value. It is not SQL, so nothing that is typed can run in the database.
func ParseOnly(s string) (Only, error) {
	column, value, found := strings.Cut(s, "=")
	column = strings.TrimSpace(column)
	if !found || !strings.Contains(column, ".") {
		return Only{}, errors.New("write it as table.column=value")
	}
	return Only{Column: column, Value: strings.TrimSpace(value)}, nil
}

// Start is where a choice starts: the rows that somebody asked for.
type Start struct {
	// Column is as it was written. The value is not here, because it can be somebody's e-mail.
	Column string
	Table  *schema.Table
	Rows   []schema.Address
	// More says that there are other rows with the same value, which were left behind.
	More bool
}

// Find looks for up to n rows of each thing that somebody asked for. To find nothing is an error: it is
// better to hear about a wrong number now than to wonder about an empty copy.
func Find(ctx context.Context, src Source, db *schema.Database, only []Only, n int) ([]Start, error) {
	var all []Start
	for _, one := range only {
		t, i, found := db.Find(one.Column)
		if !found {
			return nil, fmt.Errorf("there is no column called %s", one.Column)
		}
		rows, err := src.Having(ctx, t, i, one.Value, n+1)
		if err != nil {
			return nil, fmt.Errorf("looking for %s: %w", one.Column, err)
		}
		if len(rows) == 0 {
			return nil, fmt.Errorf("no row of %s has that value in %s", t, t.Columns[i].Name)
		}
		all = append(all, Start{Column: one.Column, Table: t, Rows: rows[:min(n, len(rows))], More: len(rows) > n})
	}
	return all, nil
}
