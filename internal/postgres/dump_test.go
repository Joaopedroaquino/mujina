package postgres

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFindDumpReportsDockerFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test uses executable shell scripts as local commands")
	}
	where := t.TempDir()
	t.Setenv("PATH", where)
	script := func(name, body string) string {
		t.Helper()
		path := filepath.Join(where, name)
		// #nosec G306 -- This synthetic command must be executable; the directory and script are private.
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	older := script("pg_dump15", "echo 'pg_dump (PostgreSQL) 15.6'\n")
	newer := script("pg_dump17", "echo 'pg_dump (PostgreSQL) 17.2'\n")

	if run, docker, err := findDump(t.Context(), 16, []string{older}); run != nil || docker || err == nil {
		t.Errorf("without a usable command: Docker=%v, error=%v", docker, err)
	}
	script("docker", "exit 0\n")
	for _, test := range []struct {
		name   string
		paths  []string
		docker bool
	}{
		{"new enough local command", []string{newer, older}, false},
		{"old local command", []string{older}, true},
		{"no local command", nil, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			run, docker, err := findDump(t.Context(), 16, test.paths)
			if run == nil || docker != test.docker || err != nil {
				t.Errorf("got Docker=%v and error=%v, want Docker=%v and no error", docker, err, test.docker)
			}
		})
	}
	script("docker", "exit 1\n")
	if run, docker, err := findDump(t.Context(), 16, nil); run != nil || docker || err == nil {
		t.Errorf("with unavailable Docker: Docker=%v, error=%v", docker, err)
	}
}
