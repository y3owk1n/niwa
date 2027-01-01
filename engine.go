package main

import "context"

// An engine runs a machine and keeps its saved states. Lima does this, with QEMU. Each
// engine takes the same commands for the screen and the input, see qmp.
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

func (m machine) engine() engine { return lima{m} }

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
