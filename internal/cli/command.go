package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"runtime/debug"
	"strings"

	"github.com/Joaopedroaquino/mujina/internal/judge"
	"github.com/Joaopedroaquino/mujina/internal/pick"
	"github.com/Joaopedroaquino/mujina/internal/postgres"
)

const (
	defaultRules = "mujina.rules"
	defaultRows  = 1000
	tagline      = "Looks like your users. Has no face."
)

type command struct {
	from, to      postgres.Link
	look          bool
	rows          int
	only          []pick.Only
	said          judge.Rules
	rules         string
	replace, json bool
	help, version bool
	// begun says that the target was touched.
	begun bool
}

func parse(args []string) (*command, error) {
	c := &command{}
	f := flag.NewFlagSet("mujina", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.IntVar(&c.rows, "rows", defaultRows, "")
	f.StringVar(&c.rules, "rules", defaultRules, "")
	f.BoolVar(&c.replace, "replace", false, "")
	f.BoolVar(&c.json, "json", false, "")
	f.BoolVar(&c.version, "version", false, "")
	say := func(keep bool) func(string) error {
		return func(column string) error {
			c.said = append(c.said, judge.Rule{Column: column, Keep: keep})
			return nil
		}
	}
	f.Func("keep", "", say(true))
	f.Func("hide", "", say(false))
	f.Func("only", "", func(typed string) error {
		one, err := pick.ParseOnly(typed)
		c.only = append(c.only, one)
		return err
	})

	// The flag package stops at the first word that is not a flag, and people write them anywhere.
	var words []string
	for {
		err := f.Parse(args)
		if errors.Is(err, flag.ErrHelp) {
			c.help = true
			return c, nil
		}
		if err != nil {
			return nil, err
		}
		if f.NArg() == 0 {
			break
		}
		words = append(words, f.Arg(0))
		args = f.Args()[1:]
	}

	switch {
	case c.version:
		return c, nil
	case len(words) == 0 || words[0] == "help":
		c.help = true
		return c, nil
	case words[0] == "look":
		c.look = true
		words = words[1:]
	}
	if want := map[bool]int{true: 1, false: 2}[c.look]; len(words) != want {
		if c.look {
			return nil, errors.New("mujina look needs one address: the database to look at")
		}
		return nil, errors.New("mujina needs two addresses: the database to read, and the copy to make")
	}
	if c.rows < 0 {
		return nil, fmt.Errorf("--rows cannot be %d", c.rows)
	}
	switch {
	case len(c.only) > 0 && c.look:
		return nil, errors.New("--only chooses rows, and mujina look is about columns")
	case len(c.only) > 0 && c.rows == 0:
		return nil, errors.New("--only needs rows, and --rows 0 is for none")
	}
	var err error
	if c.from, err = postgres.ParseLink(words[0]); err != nil {
		return nil, fmt.Errorf("the first address: %w", err)
	}
	if !c.look {
		if c.to, err = postgres.ParseLink(words[1]); err != nil {
			return nil, fmt.Errorf("the second address: %w", err)
		}
	}
	return c, nil
}

// released is written by the release. Otherwise Go knows the version.
var released string

func version() string {
	if released != "" {
		return released
	}
	info, ok := debug.ReadBuildInfo()
	if !ok || !strings.HasPrefix(info.Main.Version, "v") || strings.HasPrefix(info.Main.Version, "v0.0.0-") {
		return "from source"
	}
	return strings.TrimPrefix(info.Main.Version, "v")
}

func help(p paint) string {
	return "\n" + welcome(p) + `

Mujina makes a small copy of a Postgres database, with nobody in it.
What it does not recognise as harmless, it hides.

  mujina ` + p.bold("<from> <to>") + `     make the copy. The first database is only read
  mujina ` + p.bold("look <from>") + `     say what would happen to each column, and why

` + p.bold("Choices") + `
  --rows 1000          rows to start from in each table. What they point to comes too.
                       With 0, only the structure is copied
  --only table.column=value
                       start from these rows, and take only what belongs to them. It can be
                       repeated
  --keep table.column  leave a column as it is
  --hide table.column  hide a column
  --rules file         where to read more of these. mujina.rules is read when it is here
  --replace            delete the old copy first, but only if Mujina made it
  --json               write the report for a program to read
  --version

` + p.bold("Examples") + `
  mujina "$PRODUCTION_URL" postgres://postgres:postgres@localhost/shop
  mujina "$PRODUCTION_URL" postgres://postgres:postgres@localhost/shop --only customers.id=42

The copy is different each time. Set MUJINA_SECRET to get the same one again.
It exits with 0 when the copy is made, 1 when it is not, 2 when the command is wrong, and 3 when the
copy is made and something of the schema is not in it.
`
}
