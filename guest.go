package main

import (
	"context"
	"io"
	"io/fs"
	"time"
)

// A guest is the system that a machine runs. It is all that differs between Linux, Windows,
// and macOS inside the machine, so a new system needs a type with these functions, and nothing else.
type guest interface {
	// Its build.
	recipeFile() string                       // the name of its script in machines
	memory() int                              // in GB, as its config says
	screenOptions() string                    // what QEMU gets for its screen and input
	frame() string                            // what niwa builds it from besides its scripts
	plan(r *recipe) (plan, error)             // how to make a machine from its image
	setUp(script string, log io.Writer) error // runs a part of its script
	installed() error                         // drops what only its install needs, while it is off
	desktopUp() error                         // waits for the desktop after a boot
	settle() error                            // makes it quiet before it is saved
	finished() string                         // changes when settle does
	received() (bytes int64, ok bool)         // what reached its network card

	// Its saved states.
	leaving()                        // before a reset
	loading(started <-chan struct{}) // while a stopped machine loads
	clock(now time.Time, tag string) string

	// Its desktop session.
	command(args []string) (script string, ssh []string, err error)
	shell() (script string, ssh []string)
	clipboard() error
	setClipboard(text string) error
	program(command string) []string                        // a command line as an AI writes it
	script(text string) (command []string, input io.Reader) // the same for a whole script

	// Its programs.
	folder(tool string) string
	unpack(folder string, names []string) string // a script that replaces them with a tar on its input
	app(args []string) error
	exitCode() string // a script that prints the code of the last app
	logSince(stop context.Context, id string, n int, ssh ...string) (now string, from int, more []byte, err error)
	quit(program string) error
	systemLog(since time.Time) string          // a script that prints the log of the system, if niwa can read it
	pages() string                             // the folder of all tools, as a browser names it
	missing(path string) (file, script string) // a script that fails when the file of a page is not there
	browse(address string, monitor int) error

	// Its monitors and pointer.
	card(monitor int) (device string, head int)
	layout() ([]box, error)
	resize(monitor, w, h int, scale float64) error
	setMonitors(count string) error
	aim(to *pointer, monitor int, p picture) error
	viewed(q *qmp) error // before somebody uses it in a viewer
}

// A plan is how Lima makes a machine from its image.
type plan struct {
	config, options, limit string
	step, download         string // what niwa says meanwhile
	watch                  func()
}

func (m machine) guest() guest {
	if _, err := fs.Stat(recipes, "machines/"+m.kind()+".ps1"); err == nil {
		return windows{m}
	}
	if m.isMac() {
		return newMacos(m)
	}
	return linux{m}
}
