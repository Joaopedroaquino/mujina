// Command brand draws every image in docs/assets. Run it with "make images".
//
// It reads what the commands of scripts/demo.sh really said, so no picture in the README is invented.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const assets = "docs/assets"

func main() {
	if len(os.Args) != 2 {
		_, _ = fmt.Fprintln(os.Stderr, "Run make images.")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(said string) error {
	var problems []error
	read := func(name string) string {
		text, err := os.ReadFile(filepath.Join(said, name))
		problems = append(problems, err)
		return string(text)
	}
	before, report, after := read("before"), read("report"), read("after")
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("reading what the demo said: %w", err)
	}
	short, _, _ := strings.Cut(report, "\n  \x1b[1mStill readable")

	images := map[string]string{"icon": icon(dark), "social": social(dark)}
	for _, t := range []theme{dark, light} {
		images["logo-"+t.name] = logo(t)
		images["report-"+t.name] = terminal(report, t, 86, `mujina "$PRODUCTION" "$LOCAL"`)
		images["demo-"+t.name] = session([]scene{
			{`psql "$PRODUCTION" -c "TABLE last_customers"`, before},
			{`mujina "$PRODUCTION" "$LOCAL"`, short},
			{`psql "$LOCAL" -c "TABLE last_customers"`, after},
		}, t, 86, "a small copy of production")
	}
	for name, image := range images {
		if err := os.WriteFile(filepath.Join(assets, name+".svg"), []byte(image), 0o600); err != nil {
			return fmt.Errorf("drawing %s: %w", name, err)
		}
	}
	return nil
}
