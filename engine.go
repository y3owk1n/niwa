package main

import (
	"context"
	"os"
	"path/filepath"
)

// An engine runs a machine and keeps its saved states. Lima does this for Linux and
// Windows, with QEMU. Only Apple's own framework can run macOS. Both take the same commands
// for the screen and the input, see qmp.
type engine interface {
	ready() error             // what keeps this computer from running it
	version() (string, error) // of what saves it, because a saved state loads only there
	sshName() string          // what its ssh.config calls it
	diskFile() string         // is there when the machine is
	pidFile() string          // is there when it runs

	create(stop context.Context, how plan) error // makes it, and starts it
	download() (address string, bytes int64)     // what create downloads right now
	start() error                                // boots its disk
	shutDown() error                             // as its own menu does
	discard() error                              // at once
	delete() error
	running() bool

	tags() ([]string, error)  // names the saved states
	save(tag string) error    // and turns it off, or keeps the disk when it is off
	load(tag string) error    // from now on it runs as it was then
	restore(tag string) error // puts the disk of a machine that is off back
	drop(tag string) error

	view(q *qmp) error // opens the live screen
}

func (m machine) engine() engine {
	if m.isMac() {
		return mac{m}
	}
	return lima{m}
}

// isMac tells a macOS machine, or a name that only one could have.
func (m machine) isMac() bool { return filepath.Dir(m.dir()) == macs() }

func macs() string { return filepath.Join(home(), "mac") }

// filesOf finds a file of this name in the folders of all machines.
func filesOf(name string) ([]string, error) {
	limas, err := filepath.Glob(filepath.Join(home(), "lima", "*", name))
	if err != nil {
		return nil, err
	}
	macs, err := filepath.Glob(filepath.Join(macs(), "*", name))
	return append(limas, macs...), err
}

// dir is the folder of the machine. Lima wants all of its own in one place. A copy has a
// name that no recipe has, so its folder tells what it is.
func (m machine) dir() string {
	dir := filepath.Join(macs(), string(m))
	if _, err := os.Stat(dir); err == nil {
		return dir
	}
	if _, err := recipes.Open("machines/" + string(m) + ".zsh"); err == nil {
		return dir
	}
	return filepath.Join(home(), "lima", string(m))
}

// space is what deleting the machine would free.
func (m machine) space() int64 {
	bytes := diskUse(m.dir())
	if !m.isMac() || m.kind() != string(m) {
		return bytes
	}
	copies, _ := filesOf(filepath.Base(m.origin()))
	for _, c := range copies {
		if machine(filepath.Base(filepath.Dir(c))).kind() == string(m) {
			return bytes
		}
	}
	// Its disk and its saved states share most of their space, so none of them counts as its own.
	built := filepath.Join(m.savedState("built"), macStateDisk)
	if i, err := os.Stat(built); err == nil {
		bytes += blocks(i) - ownSize(built, i)
	}
	return bytes
}

func (m machine) running() bool { return m.engine().running() }

// discard stops the machine at once. Only saved states are kept, and a desktop
// can ignore the power button.
func (m machine) discard() error { return m.engine().discard() }

func (m machine) delete() error { return m.engine().delete() }

func (m machine) tags() ([]string, error) { return m.engine().tags() }

func (m machine) start() error {
	if m.running() {
		return nil
	}
	return m.engine().start()
}
