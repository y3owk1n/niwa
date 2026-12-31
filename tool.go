package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// A tool is what niwa.toml describes: the project under test.
type tool struct {
	Name     string
	Build    string   // runs on this computer, in the folder of niwa.toml
	Files    []string // copied to /opt/NAME, which is on PATH
	Prepare  string   // runs once per machine, and the result is saved
	Checks   string   // folder of executables
	Timeout  int      // seconds that a check or prepare can take
	Machines []string // what check runs on when no machine is named
	Recipes  string   // folder of the tool's own machines
	dir      string
}

var errNoTool = errors.New("no niwa.toml in this folder or above it, write one with: niwa init")

// anyTool is for files that need no niwa.toml. Without one, they go to a folder of their own.
func anyTool() (*tool, error) {
	t, err := loadTool()
	if errors.Is(err, errNoTool) {
		return &tool{Name: "files"}, nil
	}
	return t, err
}

func loadTool() (*tool, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	for {
		file := filepath.Join(dir, "niwa.toml")
		if _, err := os.Stat(file); err == nil {
			t := &tool{dir: dir, Timeout: 600}
			meta, err := toml.DecodeFile(file, t)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
			if u := meta.Undecoded(); len(u) > 0 {
				return nil, fmt.Errorf("%s: unknown key %s", file, u[0])
			}
			if t.Name == "" || strings.ContainsAny(t.Name, "/ '") {
				return nil, fmt.Errorf("%s: name is missing or has a space, slash or quote", file)
			}
			if t.Timeout <= 0 {
				return nil, fmt.Errorf("%s: timeout is a number of seconds above 0", file)
			}
			return t, nil
		}
		if dir == filepath.Dir(dir) {
			return nil, errNoTool
		}
		dir = filepath.Dir(dir)
	}
}

const firstTool = `name = "%[1]s"
# Runs on this computer. The machines have the same kind of processor.
# build = "CGO_ENABLED=0 GOOS=linux go build -o build/%[1]s ."
# Copied to the machine, to a folder on its PATH.
# files = ["build/%[1]s"]
checks = "checks"
machines = ["fedora"]
`

const firstCheck = `#!/bin/bash
# Runs on this computer. $1 is the name of the machine.
set -euo pipefail
out=$(niwa run "$1" uname) # run your tool here
[ "$out" = Linux ] || { echo "want Linux, got $out"; exit 1; }
`

// initTool writes a niwa.toml and a check that passes, and replaces no file.
func initTool() error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	name := regexp.MustCompile(`[^A-Za-z0-9._-]+`).ReplaceAllString(filepath.Base(dir), "-")
	files := []struct {
		path, text string
		mode       os.FileMode
	}{
		{"niwa.toml", fmt.Sprintf(firstTool, name), 0o644},
		{"checks/works", firstCheck, 0o755},
	}
	for _, f := range files {
		if _, err := os.Lstat(f.path); err == nil {
			return fmt.Errorf("%s exists", f.path)
		}
	}
	if err := os.MkdirAll("checks", 0o755); err != nil {
		return err
	}
	for _, f := range files {
		if err := os.WriteFile(f.path, []byte(f.text), f.mode); err != nil {
			return err
		}
		fmt.Println(f.path)
	}
	say("", "run the check with: niwa check")
	return nil
}

// command runs something of the tool's on this computer, with niwa on PATH.
func (t *tool) command(ctx context.Context, name string, args ...string) (*exec.Cmd, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	c := exec.CommandContext(ctx, name, args...)
	c.Dir = t.dir
	c.Env = append(os.Environ(), "PATH="+filepath.Dir(self)+":"+os.Getenv("PATH"))
	return c, nil
}

func (t *tool) build() error {
	if t.Build == "" {
		return nil
	}
	c, err := t.command(context.Background(), "bash", "-euc", t.Build)
	if err != nil {
		return err
	}
	c.Stdout, c.Stderr = os.Stderr, os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("the build of niwa.toml failed: %w", err)
	}
	return nil
}

func (t *tool) push(m machine) error {
	if len(t.Files) == 0 {
		return nil
	}
	paths := make([]string, 0, len(t.Files))
	for _, f := range t.Files {
		path := os.ExpandEnv(f)
		if !filepath.IsAbs(path) {
			path = filepath.Join(t.dir, path)
		}
		paths = append(paths, path)
	}
	return t.copyIn(m, paths)
}

// folder is where the files of the tool are on a machine.
func (t *tool) folder(m machine) string {
	if m.windows() {
		return `C:\opt\` + t.Name
	}
	return "/opt/" + t.Name
}

// copyIn puts files and folders in the folder of the tool on the machine.
func (t *tool) copyIn(m machine, paths []string) error {
	var pack, names []string
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("cannot copy %s to %s: %w", path, m, errors.Unwrap(err))
		}
		pack = append(pack, "-C", filepath.Dir(path), filepath.Base(path))
		names = append(names, filepath.Base(path))
	}
	// Removing the old copy first lets a running program be replaced.
	dir := t.folder(m)
	script := "sudo mkdir -p " + dir + " && cd " + dir + " && sudo rm -rf --"
	for _, n := range names {
		script += " " + quote(n)
	}
	script += " && sudo tar --no-same-owner -xf - && sudo chmod -R a+rX ."
	if m.windows() {
		script = `(mkdir "` + dir + `"`
		for _, n := range names {
			script += fmt.Sprintf(` & rmdir /s /q "%[1]s\%[2]s" & del /q "%[1]s\%[2]s"`, dir, n)
		}
		script += `) 2>nul & tar -xf - -C "` + dir + `"`
	}
	if err := m.unpack(pack, script); err != nil {
		return fmt.Errorf("cannot copy %s to %s: %w", strings.Join(names, ", "), m, err)
	}
	return nil
}

// unpack packs files with tar, and gives them to a script on the machine.
func (m machine) unpack(files []string, script string) error {
	tar := exec.Command("tar", append([]string{"--no-xattrs", "-cf", "-"}, files...)...)
	tar.Env = append(os.Environ(), "COPYFILE_DISABLE=1")
	var tarSaid, said bytes.Buffer
	tar.Stderr = &tarSaid
	out, err := tar.StdoutPipe()
	if err != nil {
		return err
	}
	if err := tar.Start(); err != nil {
		return err
	}
	if err = m.ssh(script, out, io.Discard, &said); err != nil {
		_ = out.Close() // tar would wait forever for someone to read the rest
		_ = tar.Wait()
	} else if err = tar.Wait(); err != nil {
		said = tarSaid
	}
	if text := strings.TrimSpace(said.String()); err != nil && text != "" {
		err = fmt.Errorf("%w\n%s", err, text)
	}
	return err
}

func up(m machine) error {
	t, err := loadTool()
	if err != nil {
		return err
	}
	if err := t.build(); err != nil {
		return err
	}
	stop, done := untilStopped()
	defer done()
	_, ended := m.busy("resetting it and copying the tool in")
	defer ended()
	tag, err := t.prepare(stop, m)
	if err != nil {
		return err
	}
	if err := t.fresh(m, tag); err != nil {
		return err
	}
	ended()
	fmt.Println(m)
	return nil
}
