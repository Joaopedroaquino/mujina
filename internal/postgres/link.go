// Package postgres reads a database that must not change, and writes another one that did not exist.
//
// Source and Target are kept apart on purpose. Nothing that writes is reachable from a Source.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Link is the address of a database.
type Link struct {
	// url has everything but the password, so that it can be given to other programs.
	url      *url.URL
	password string
}

// known are the parts of an address that Postgres understands. Some programs add their own, and
// Postgres refuses the whole address because of them.
var known = []string{
	"sslmode", "sslcert", "sslkey", "sslrootcert", "sslcrl", "sslsni", "channel_binding", "connect_timeout",
	"application_name", "options", "target_session_attrs", "gssencmode", "host", "port", "user", "dbname",
}

// ParseLink reads an address such as postgres://user:password@host:5432/database.
func ParseLink(s string) (Link, error) {
	u, err := url.Parse(s)
	// The error of url.Parse has the address in it, and the address has a password.
	if err != nil || u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return Link{}, errors.New("write the address of a database as postgres://user:password@host:5432/name")
	}
	if strings.Trim(u.Path, "/") == "" {
		return Link{}, errors.New("the address does not say which database. It ends in /name")
	}
	query := u.Query()
	for name := range query {
		if !slices.Contains(known, name) {
			query.Del(name)
		}
	}
	u.RawQuery = query.Encode()
	l := Link{url: u}
	if u.User != nil {
		l.password, _ = u.User.Password()
		u.User = url.User(u.User.Username())
	}
	return l, nil
}

// Database is the name of the database.
func (l Link) Database() string { return strings.Trim(l.url.Path, "/") }

// String is safe to show: it has no user and no password.
func (l Link) String() string {
	host := l.url.Host
	if host == "" {
		host = "this computer"
	}
	return fmt.Sprintf("%s on %s", l.Database(), host)
}

// at is the same server, with another database.
func (l Link) at(database string) Link {
	u := *l.url
	u.Path = "/" + database
	return Link{url: &u, password: l.password}
}

func (l Link) connect(ctx context.Context) (*pgx.Conn, error) {
	config, err := pgx.ParseConfig(l.url.String())
	if err != nil {
		return nil, fmt.Errorf("cannot understand the address of %s", l)
	}
	if l.password != "" {
		config.Password = l.password
	}
	// Prepared statements do not survive some of the programs that share connections.
	config.DefaultQueryExecMode = pgx.QueryExecModeExec
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("cannot connect to %s: %w", l, reason(err))
	}
	return conn, nil
}

// reason makes an error shorter, and leaves out the user that pgx writes in it.
func reason(err error) error {
	if e, ok := errors.AsType[*pgconn.PgError](err); ok {
		return e
	}
	if e, ok := errors.AsType[*pgconn.ConnectError](err); ok {
		if inner := errors.Unwrap(e); inner != nil {
			return inner
		}
	}
	return err
}

func hasCode(err error, codes ...string) bool {
	e, ok := errors.AsType[*pgconn.PgError](err)
	return ok && slices.Contains(codes, e.Code)
}

func name(parts ...string) string { return pgx.Identifier(parts).Sanitize() }
