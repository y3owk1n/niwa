package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A mistake in niwa.toml stops niwa before it touches a machine.
func TestCheckReportsMistakes(t *testing.T) {
	for name, c := range map[string]struct{ toml, want string }{
		"no niwa.toml":  {"", "no niwa.toml"},
		"unknown key":   {`nmae = "x"`, "unknown key nmae"},
		"no name":       {`checks = "checks"`, "name is missing"},
		"unusable name": {`name = "my tool"`, "has a space"},
		"no checks":     {`name = "x"`, "names no checks folder"},
		"no machine":    {"name = \"x\"\nchecks = \"checks\"", "name a machine"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, "checks", "deep"), 0o755); err != nil {
				t.Fatal(err)
			}
			if c.toml != "" {
				if err := os.WriteFile(filepath.Join(dir, "niwa.toml"), []byte(c.toml), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(filepath.Join(dir, "checks", "deep")) // found from a folder below
			if err := run([]string{"check"}); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
		})
	}
}

// Windows cannot do two things that Linux can, and niwa says so before it
// touches the machine.
func TestWindowsReportsMistakes(t *testing.T) {
	t.Setenv("NIWA_HOME", t.TempDir())
	t.Setenv("NIWA_WINDOWS_ISO", "")
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"no installer":          {[]string{"create", "windows"}, "NIWA_WINDOWS_ISO"},
		"line break in command": {[]string{"run", "windows", "powershell", "a\nb"}, "line break"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := run(c.args); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
		})
	}
}
