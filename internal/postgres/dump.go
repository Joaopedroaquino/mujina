package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"

	"github.com/Joaopedroaquino/mujina/internal/schema"
)

// Definition asks pg_dump how to build the database. It has done this for decades, and knows more
// about Postgres than Mujina ever will.
func (s *Source) Definition(ctx context.Context) (schema.Definition, error) {
	run, docker, err := findDump(ctx, s.major, dumpPaths())
	if err != nil {
		return schema.Definition{}, err
	}
	if docker && s.DockerDump != nil {
		s.DockerDump(s.major)
	}
	var before, after string
	var errs [2]error
	var both sync.WaitGroup
	both.Go(func() { before, errs[0] = run(ctx, s.link, "pre-data") })
	both.Go(func() { after, errs[1] = run(ctx, s.link, "post-data") })
	both.Wait()
	if err := errors.Join(errs[:]...); err != nil {
		return schema.Definition{}, err
	}

	var d schema.Definition
	d.Before, d.LeftOut = apart(steps(before))
	var more []schema.Step
	d.After, more = apart(steps(after))
	d.LeftOut = append(d.LeftOut, more...)
	sequences, err := s.sequences(ctx)
	d.After = append(d.After, sequences...)
	return d, err
}

// sequences makes the next number of the copy the same as in the source, so that a new row does not
// get the number of an old one.
func (s *Source) sequences(ctx context.Context) ([]schema.Step, error) {
	rows, err := s.tx.Query(ctx, "SELECT schemaname, sequencename, last_value FROM pg_sequences WHERE last_value IS NOT NULL ORDER BY 1, 2")
	if err != nil {
		return nil, reason(err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (schema.Step, error) {
		var space, sequence string
		var last int64
		err := row.Scan(&space, &sequence, &last)
		full := "'" + strings.ReplaceAll(name(space, sequence), "'", "''") + "'"
		return schema.Step{Kind: "SEQUENCE SET", Name: sequence, SQL: fmt.Sprintf("SELECT pg_catalog.setval(%s, %d)", full, last)}, err
	})
}

// outward are the things that make a database talk to other servers. A user mapping has a password.
var outward = []string{"FOREIGN DATA WRAPPER", "SERVER", "USER MAPPING", "FOREIGN TABLE", "SUBSCRIPTION", "PUBLICATION"}

func apart(all []schema.Step) (in, out []schema.Step) {
	for _, s := range all {
		if slices.Contains(outward, s.Kind) {
			out = append(out, s)
		} else {
			in = append(in, s)
		}
	}
	return in, out
}

var (
	// title is what pg_dump writes before each thing.
	title = regexp.MustCompile(`(?m)^--\n-- Name: (.+); Type: (.+); Schema: .+; Owner: .*\n--\n`)
	// restrict is for psql, and Postgres does not understand it.
	restrict = regexp.MustCompile(`(?m)^\\(un)?restrict .*\n`)
)

// steps splits what pg_dump wrote. The first step has only settings, and no name.
func steps(dump string) []schema.Step {
	dump = restrict.ReplaceAllString(dump, "")
	found := title.FindAllStringSubmatchIndex(dump, -1)
	if len(found) == 0 {
		return []schema.Step{{SQL: dump}}
	}
	all := []schema.Step{{SQL: dump[:found[0][0]]}}
	for i, at := range found {
		end := len(dump)
		if i+1 < len(found) {
			end = found[i+1][0]
		}
		all = append(all, schema.Step{Name: dump[at[2]:at[3]], Kind: dump[at[4]:at[5]], SQL: strings.TrimSpace(dump[at[1]:end])})
	}
	return all
}

type dumper func(ctx context.Context, l Link, section string) (string, error)

// findDump looks for a pg_dump that can read a server of this version, and for Docker when there is
// none. A pg_dump older than the server refuses to work.
func findDump(ctx context.Context, major int, paths []string) (dumper, bool, error) {
	best, path := 0, ""
	for _, p := range paths {
		out, err := exec.CommandContext(ctx, p, "--version").Output()
		if err != nil {
			continue
		}
		v, _ := strconv.Atoi(regexp.MustCompile(`\d+`).FindString(string(out)))
		if v >= major && (best == 0 || v < best) {
			best, path = v, p
		}
	}
	if path != "" {
		return func(ctx context.Context, l Link, section string) (string, error) {
			return dump(ctx, l, l.url.String(), section, path)
		}, false, nil
	}
	if docker, err := exec.LookPath("docker"); err == nil && exec.CommandContext(ctx, docker, "info").Run() == nil {
		return inDocker(ctx, docker, major), true, nil
	}
	return nil, false, fmt.Errorf("the source is Postgres %d, and there is no pg_dump %d or newer here. Install it, or start Docker", major, major)
}

func dumpPaths() []string {
	var all []string
	if p, err := exec.LookPath("pg_dump"); err == nil {
		all = append(all, p)
	}
	for _, where := range []string{
		"/opt/homebrew/opt/libpq/bin", "/opt/homebrew/opt/postgresql@*/bin", "/usr/local/opt/libpq/bin", "/usr/local/opt/postgresql@*/bin",
		"/Applications/Postgres.app/Contents/Versions/*/bin", "/usr/lib/postgresql/*/bin", "/usr/pgsql-*/bin",
	} {
		found, _ := filepath.Glob(filepath.Join(where, "pg_dump"))
		all = append(all, found...)
	}
	return all
}

// inDocker runs the pg_dump that comes with Postgres. From inside a container, this computer has
// another name.
func inDocker(ctx context.Context, docker string, major int) dumper {
	image := fmt.Sprintf("postgres:%d", major)
	if exec.CommandContext(ctx, docker, "image", "inspect", image).Run() != nil {
		image += "-alpine" // it is smaller to download
	}
	return func(ctx context.Context, l Link, section string) (string, error) {
		args := []string{docker, "run", "--rm", "-e", "PGPASSWORD"}
		u := *l.url
		if h := u.Hostname(); runtime.GOOS == "linux" {
			args = append(args, "--network", "host")
		} else if h == "localhost" || h == "127.0.0.1" || h == "::1" {
			u.Host = "host.docker.internal"
			if p := l.url.Port(); p != "" {
				u.Host += ":" + p
			}
		}
		return dump(ctx, l, u.String(), section, append(args, image, "pg_dump")...)
	}
}

func dump(ctx context.Context, l Link, address, section string, command ...string) (string, error) {
	args := slices.Concat(command[1:], []string{
		"--schema-only", "--section=" + section, "--encoding=UTF8", "--lock-wait-timeout=5000",
		"--no-owner", "--no-privileges", "--no-tablespaces", "--no-security-labels", "--no-publications", "--no-subscriptions",
		"--dbname=" + address,
	})
	cmd := exec.CommandContext(ctx, command[0], args...)
	cmd.Env = os.Environ()
	if l.password != "" {
		cmd.Env = append(cmd.Env, "PGPASSWORD="+l.password)
	}
	var out, problems bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &problems
	if err := cmd.Run(); err != nil {
		lines := strings.Split(strings.TrimSpace(problems.String()), "\n")
		return "", fmt.Errorf("pg_dump could not read how %s is built: %s", l, lines[len(lines)-1])
	}
	return out.String(), nil
}
