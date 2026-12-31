package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ready makes sure that the machine has a saved state that loads here. One from another
// QEMU or processor does not. The built disk then boots and is saved again, which is
// much faster than a build.
func (m machine) ready() error {
	var tags []string
	if m.exists() {
		var err error
		if tags, err = m.tags(); err != nil {
			return err
		}
	}
	saved := slices.Contains(tags, "base")
	if !slices.Contains(tags, "built") { // an older niwa did not keep it
		if saved {
			return nil
		}
		return m.create(false)
	}
	b, _ := os.ReadFile(m.signature()) // a build that was cut off has none
	was := append(strings.Split(string(b), "\n"), "", "", "")
	qemu, err := qemuVersion()
	if err != nil || saved && was[1] == qemu && was[2] == processor() && was[3] == m.finished() {
		return err
	}
	say(string(m), "niwa or QEMU changed since it was saved, so it is saved again")
	r, err := m.recipe()
	if err != nil {
		return err
	}
	if err := m.discard(); err != nil {
		return err
	}
	for _, t := range tags {
		if t != "built" {
			if err := m.lima("snapshot", "delete", string(m), "--tag", t); err != nil {
				return err
			}
		}
	}
	if err := m.lima("snapshot", "apply", string(m), "--tag", "built"); err != nil {
		return err
	}
	if err := m.finish(r, ""); err != nil {
		return err
	}
	return m.sign(was[0]) // its script can have changed since the build
}

// begin makes sure that the machine is there and runs. A stopped one starts
// from its saved state, and a running one stays as it is.
func (m machine) begin() error {
	if err := m.ready(); err != nil {
		return err
	}
	if m.running() {
		return nil
	}
	return m.reset("base")
}

var copyName = regexp.MustCompile(`^[A-Za-z0-9]+([._-][A-Za-z0-9]+)*$`)

// copy makes a second machine from this one and its saved states.
func (m machine) copy(to machine, owner string) error {
	if to.exists() {
		return fmt.Errorf("%s exists, delete it with: niwa delete %s", to, to)
	}
	if _, err := to.recipe(); err == nil || !copyName.MatchString(string(to)) {
		return fmt.Errorf("%s cannot be the name of a copy, use one such as %s-2", to, m)
	}
	for _, one := range []machine{m, to} {
		unlock, err := one.lock()
		if err != nil {
			return err
		}
		defer unlock()
	}
	if done, err := m.built(); err != nil {
		return err
	} else if !done {
		return fmt.Errorf("%s is not built yet, run: niwa create %s", m, m)
	}
	var q *qmp
	if m.running() {
		var err error
		if q, err = m.qmp(); err != nil {
			return err
		}
		defer q.conn.Close()
	}
	return m.clone(to, owner, q, shareSpace)
}

// clone copies the files of the machine, for the project that owner names, if any. One
// that runs has a connection to its QEMU.
func (m machine) clone(to machine, owner string, q *qmp, share string) (err error) {
	if q != nil { // while it stands still, all that it saved is on the disk
		if err := q.do("stop", nil); err != nil {
			return err
		}
		defer func() { err = errors.Join(err, q.do("cont", nil)) }()
	}
	if err := errors.Join(os.RemoveAll(to.dir()), os.Mkdir(to.dir(), 0o700)); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(to.dir()))
		}
	}()
	if err := os.WriteFile(to.origin(), []byte(m.kind()), 0o644); err != nil {
		return err
	}
	if owner != "" {
		if err := os.WriteFile(to.ownerFile(), []byte(owner), 0o644); err != nil {
			return err
		}
	}
	files, err := os.ReadDir(m.dir())
	if err != nil {
		return err
	}
	for _, f := range files {
		if ext := filepath.Ext(f.Name()); !f.Type().IsRegular() || ext == ".pid" || ext == ".log" || f.Name() == "niwa-owner" {
			continue
		}
		c := exec.Command("cp", share, filepath.Join(m.dir(), f.Name()), to.dir())
		if out, err := c.CombinedOutput(); err != nil {
			return fmt.Errorf("copy %s: %w\n%s", m, err, out)
		}
	}
	return nil
}

// save keeps the machine as it is now, and restarts QEMU. On a Mac, QEMU 11.2
// leaves the firmware's flash chip writable after a save, and the machine then
// hangs when it changes a firmware setting.
func (m machine) save(tag string) error {
	// QEMU forgets a graphics command that it gets just before a save, and the desktop
	// then waits for it forever. While the machine stands still, QEMU finishes them.
	if err := m.tell("stop"); err != nil {
		return err
	}
	time.Sleep(100 * time.Millisecond)
	if err := m.lima("snapshot", "create", string(m), "--tag", tag); err != nil {
		return errors.Join(err, m.tell("cont"))
	}
	if err := m.discard(); err != nil {
		return err
	}
	return m.reset(tag)
}

// reset puts the machine back to a saved state, and its clock to now.
func (m machine) reset(tag string) error {
	var err error
	if m.running() {
		if m.windows() {
			m.closeDesktop()
		}
		if err = m.lima("snapshot", "apply", string(m), "--tag", tag); err == nil {
			err = m.tell("cont") // a save or a copy that was cut off leaves it paused
		}
	} else {
		// The disk lost power when the machine stopped. Loading the state needs no
		// boot from it, and is faster.
		started := make(chan struct{})
		if !m.windows() {
			go m.markBooted(started)
		}
		err = m.boot(m.screenOptions()+" -loadvm "+quote(tag), "2m", string(m))
		close(started)
	}
	if err != nil && notLoaded.MatchString(err.Error()) {
		return fmt.Errorf("%w\nthe saved state of %s does not load, build it again with: %s", err, m, m.rebuild())
	}
	if err != nil {
		return err
	}
	clock := fmt.Sprintf("sudo date -s @%d", time.Now().Unix())
	if tag == "base" { // the new time would set off the system's own jobs, such as apt update, after each reset
		clock = "sudo systemctl stop '*.timer'; " + clock
	}
	if m.windows() {
		clock = time.Now().UTC().Format("date 01-02-2006 && time 15:04:05")
	}
	if err := m.waitFor(20*time.Second, clock); err != nil {
		return fmt.Errorf("%s does not answer after its reset (%w), look with: niwa shot %s", m, err, m)
	}
	return nil
}

// notLoaded finds what QEMU says about a saved state that it cannot load.
var notLoaded = regexp.MustCompile(`(?i)snapshot|vm state|savevm|section footer`)

var bootID = regexp.MustCompile(`instance-id: (iid-[0-9]+)`)

// markBooted tells Lima that a loaded machine is up. Lima gives each start a new
// id and waits until the machine's boot writes it to a file, but a saved state
// has the id of an older start. It repeats, because Lima writes the id and the
// SSH port at some point after the start.
func (m machine) markBooted(started <-chan struct{}) {
	for {
		if b, err := os.ReadFile(filepath.Join(m.dir(), "cidata.iso")); err == nil {
			if id := bootID.FindSubmatch(b); id != nil {
				_ = m.ssh("echo "+string(id[1])+" | sudo tee /run/lima-boot-done", nil, io.Discard, io.Discard)
			}
		}
		select {
		case <-started:
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
}
