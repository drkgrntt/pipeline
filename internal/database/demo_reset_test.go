package database_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// "install" adds one line to the crontab. It must never throw away the lines
// already there because they could not be read. psql and crontab are fakes.
func TestDemoResetInstallKeepsTheCrontab(t *testing.T) {
	script, err := os.ReadFile("../../scripts/demo-reset.sh")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		list    string // what the fake "crontab -l" does
		ok      bool
		written []string // nil means the crontab is not written
	}{
		"existing lines stay": {`cat "$HOME/old"`, true, []string{"0 1 * * * keep-me", "demo-reset.sh >>"}},
		"no crontab yet":      {`echo "no crontab for someone" >&2; exit 1`, true, []string{"demo-reset.sh >>"}},
		"listing fails":       {`echo "crontabs/someone: Permission denied" >&2; exit 1`, false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(path, body string) {
				t.Helper()
				full := filepath.Join(dir, path)
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			write("scripts/demo-reset.sh", string(script))
			write("bin/psql", "#!/bin/sh\n")
			write("bin/crontab", "#!/bin/sh\nif [ \"$1\" = -l ]; then\n"+c.list+"\nelse\ncat > \"$HOME/new\"\nfi\n")
			write("old", "0 1 * * * keep-me\n")

			cmd := exec.Command("sh", filepath.Join(dir, "scripts/demo-reset.sh"), "install")
			cmd.Env = []string{"HOME=" + dir, "PATH=" + filepath.Join(dir, "bin") + ":/usr/bin:/bin"}
			out, err := cmd.CombinedOutput()
			if (err == nil) != c.ok {
				t.Errorf("error = %v, want success %v\n%s", err, c.ok, out)
			}
			got, err := os.ReadFile(filepath.Join(dir, "new"))
			if c.written == nil {
				if err == nil {
					t.Errorf("the crontab was overwritten with %q", got)
				}
				return
			}
			if lines := strings.Split(strings.TrimRight(string(got), "\n"), "\n"); len(lines) != len(c.written) {
				t.Fatalf("crontab = %q, want %d lines", got, len(c.written))
			}
			for _, want := range c.written {
				if !strings.Contains(string(got), want) {
					t.Errorf("crontab lacks %q: %q", want, got)
				}
			}
		})
	}
}
