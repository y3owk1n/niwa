package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// A machine is a Lima VM built from the recipe of the same name.
type machine string

func home() string {
	if h := os.Getenv("NIWA_HOME"); h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".niwa")
}

func (m machine) dir() string { return filepath.Join(home(), "lima", string(m)) }

// kind is the name of the recipe. A copy of a machine keeps that name in a file.
func (m machine) kind() string {
	if b, err := os.ReadFile(m.origin()); err == nil {
		return string(b)
	}
	return string(m)
}

func (m machine) origin() string { return filepath.Join(m.dir(), "niwa-copy-of") }

// rebuild says how to build the machine again.
func (m machine) rebuild() string {
	if dir, name := m.owner(); dir != "" { // the next niwa up or check copies it again
		return fmt.Sprintf("niwa create --again %s", name)
	}
	if k := m.kind(); k != string(m) {
		return fmt.Sprintf("niwa delete %s, then niwa copy %s %s", m, k, m)
	}
	return fmt.Sprintf("niwa create --again %s", m)
}

// arch is what QEMU and Lima call the processor of this computer. A machine has the
// same one, because everything else is slow.
var arch = map[string]string{"arm64": "aarch64", "amd64": "x86_64"}[runtime.GOARCH]

var qemuProgram = "qemu-system-" + arch

func (m machine) exists() bool {
	_, err := os.Stat(filepath.Join(m.dir(), m.engine().diskFile()))
	return err == nil
}

const docs = "https://github.com/y3owk1n/niwa/blob/main/docs/"

// known returns an error for a name that no machine has.
func (m machine) known() error {
	if m.exists() {
		return nil
	}
	_, err := m.recipe()
	return err
}

// on returns an error that says what to do, unless the machine runs.
func (m machine) on() error {
	if !m.exists() {
		if err := m.known(); err != nil {
			return err
		}
		return fmt.Errorf("%s is not built yet, run: niwa create %s", m, m)
	}
	b, _ := os.ReadFile(filepath.Join(m.dir(), m.engine().pidFile()))
	if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err != nil || syscall.Kill(pid, 0) != nil {
		return fmt.Errorf("%s is off, run: niwa start %s", m, m)
	}
	return nil
}

// built reports whether create got to its end. When it did not, there is no saved
// state to start from.
func (m machine) built() (bool, error) {
	if !m.exists() {
		return false, nil
	}
	tags, err := m.tags()
	return slices.Contains(tags, "base"), err
}
