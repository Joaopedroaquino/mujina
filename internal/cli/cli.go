// Package cli is what people and programs see: the arguments, the words and the exit codes.
package cli

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/Joaopedroaquino/mujina/internal/copier"
	"github.com/Joaopedroaquino/mujina/internal/judge"
	"github.com/Joaopedroaquino/mujina/internal/pick"
	"github.com/Joaopedroaquino/mujina/internal/postgres"
)

// The exit codes. Scripts depend on them, so they do not change.
const (
	// Done is when everything worked.
	Done = 0
	// Failed is when there is no copy.
	Failed = 1
	// Misused is when the command does not make sense.
	Misused = 2
	// Incomplete is when there is a copy, and something of the schema is not in it.
	Incomplete = 3
)

// Env is the world around the command.
type Env struct {
	Out, Err io.Writer
	Getenv   func(string) string
	// Live says that somebody is looking at Err as it is written.
	Live bool
	// Colour says that Out can have colours.
	Colour bool
}

// Terminal is the Env of a real terminal, or of a file when the output goes to one.
func Terminal(out, err *os.File, getenv func(string) string) Env {
	plain := getenv("NO_COLOR") != "" || getenv("TERM") == "dumb"
	forced := getenv("CLICOLOR_FORCE") != "" && getenv("CLICOLOR_FORCE") != "0"
	return Env{Out: out, Err: err, Getenv: getenv, Live: isTerminal(err) && !plain, Colour: (isTerminal(out) || forced) && !plain}
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&fs.ModeCharDevice != 0
}

// Run does what the arguments say, and returns the exit code.
func Run(ctx context.Context, args []string, env Env) int {
	c, err := parse(args)
	if err != nil {
		_, _ = fmt.Fprintf(env.Err, "%v.\nRun mujina --help to see how it works.\n", err)
		return Misused
	}
	paint := paint{on: env.Colour}
	switch {
	case c.help:
		_, _ = fmt.Fprint(env.Out, help(paint))
		return Done
	case c.version:
		_, _ = fmt.Fprintln(env.Out, "mujina", version())
		return Done
	}
	code, err := c.run(ctx, env, paint)
	if err != nil {
		_, _ = fmt.Fprintf(env.Err, "\n%s\n", explain(ctx, err, c))
	}
	return code
}

func (c *command) run(ctx context.Context, env Env, paint paint) (int, error) {
	start := time.Now()
	rules, file, err := c.readRules()
	if err != nil {
		return Misused, err
	}
	doing := func(what string) {
		if env.Live && !c.json {
			_, _ = fmt.Fprintf(env.Err, "\r\x1b[K  %s…", what)
		}
	}
	quiet := func() {
		if env.Live && !c.json {
			_, _ = fmt.Fprint(env.Err, "\r\x1b[K")
		}
	}
	defer quiet()

	doing("connecting to " + c.from.String())
	src, err := postgres.OpenSource(ctx, c.from)
	if err != nil {
		return Failed, err
	}
	defer func() { _ = src.Close(context.WithoutCancel(ctx)) }()
	src.DockerDump = func(major int) {
		dumpNotice(env.Err, quiet, c.json, major)
	}
	doing("looking at the tables")
	plan, err := copier.Look(ctx, src, rules)
	if err != nil {
		return Failed, err
	}
	report := report{paint: paint, from: c.from.String(), rules: file, plan: plan}
	undecided := plan.Verdicts.Undecided(plan.Database)

	if c.look {
		quiet()
		if err := report.write(env.Out, c.json, report.look); err != nil {
			return Failed, err
		}
		if undecided != nil {
			return Failed, undecided
		}
		return Done, nil
	}
	// The target only starts to exist when there is nothing left to ask.
	if undecided != nil {
		return Failed, undecided
	}
	if len(c.only) > 0 {
		doing("looking for the rows")
	}
	if report.start, err = pick.Find(ctx, src, plan.Database, c.only, c.rows); err != nil {
		return Failed, err
	}
	c.begun = true
	doing("creating " + c.to.String())
	dst, err := postgres.CreateTarget(ctx, c.to, c.replace)
	if err != nil {
		return Failed, err
	}
	defer func() { _ = dst.Close(context.WithoutCancel(ctx)) }()
	report.result, err = copier.Copy(ctx, src, dst, plan, copier.Options{Rows: c.rows, Start: report.start, Secret: secret(env), Doing: doing})
	if err != nil {
		return Failed, err
	}
	report.to, report.took = c.to.String(), time.Since(start)
	quiet()
	if err := report.write(env.Out, c.json, report.copy); err != nil {
		return Failed, err
	}
	if report.incomplete() {
		return Incomplete, nil
	}
	return Done, nil
}

// dumpNotice is a line for people, not a progress update or part of a report.
func dumpNotice(w io.Writer, quiet func(), json bool, major int) {
	if !json {
		quiet()
		_, _ = fmt.Fprintf(w, "There is no pg_dump %d or newer here, so this uses the one in Docker. It is slower.\n", major)
	}
}

func (c *command) readRules() (rules judge.Rules, file string, err error) {
	f, err := os.Open(c.rules)
	switch {
	case errors.Is(err, fs.ErrNotExist) && c.rules == defaultRules:
	case err != nil:
		return nil, "", err
	default:
		defer func() { _ = f.Close() }()
		file = c.rules
		if rules, err = judge.ParseRules(f); err != nil {
			return nil, "", fmt.Errorf("%s: %w", c.rules, err)
		}
	}
	// What was typed now comes after what was written before, and must agree with it.
	return append(rules, c.said...), file, nil
}

// secret is different for each copy, unless somebody wants the same copy again.
func secret(env Env) []byte {
	if s := env.Getenv("MUJINA_SECRET"); s != "" {
		return []byte(s)
	}
	random := make([]byte, 32)
	_, _ = rand.Read(random) // it never fails
	return random
}

// explain says what happened to each database, because that is the first thing that anybody wants to
// know.
func explain(ctx context.Context, err error, c *command) string {
	what := strings.TrimRight(err.Error(), ".") // the messages of Windows already end with one
	if ctx.Err() != nil {
		what = "Stopped"
	}
	// With --replace there can be an old copy, and until then it is still there.
	if c.look || c.replace && !c.begun {
		return what + ".\nNothing was changed."
	}
	if errors.Is(err, copier.ErrHalf) {
		return fmt.Sprintf("%s.\n%s has half of a copy. To delete it and start again, use --replace. %s was only read.", what, c.to, c.from)
	}
	return fmt.Sprintf("%s.\nThere is no copy. %s was only read.", what, c.from)
}
