// Command brand draws every image in docs/assets. Run it with "make images".
//
// It reads a real report from the standard input, so the picture in the README is never invented.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const (
	assets  = "docs/assets"
	columns = 86
)

func main() {
	if err := run(os.Stdin); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(in io.Reader) error {
	report, err := io.ReadAll(in)
	if err != nil {
		return fmt.Errorf("reading the report: %w", err)
	}
	images := map[string]string{"icon": icon(dark), "social": social(dark)}
	for _, t := range []theme{dark, light} {
		images["logo-"+t.name] = logo(t)
		if len(report) > 0 {
			images["report-"+t.name] = terminal(string(report), t, columns, `mujina "$PRODUCTION" postgres://localhost/shop`)
		}
	}
	for name, image := range images {
		if err := os.WriteFile(filepath.Join(assets, name+".svg"), []byte(image), 0o600); err != nil {
			return fmt.Errorf("drawing %s: %w", name, err)
		}
	}
	return nil
}
