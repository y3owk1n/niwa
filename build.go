package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// create builds the machine. One that is there is an error, or is built again. It
// comes back when that fails.
func (m machine) create(again bool) error {
	done, err := m.built()
	if err != nil {
		return err
	}
	if k := m.kind(); k != string(m) {
		return fmt.Errorf("%s is a copy of %s, to renew it run: %s", m, k, m.rebuild())
	}
	if done && !again {
		return fmt.Errorf("%s exists, build it again with: niwa create --again %s", m, m)
	}
	stop, ended := untilStopped()
	defer ended()
	off := context.AfterFunc(stop, func() { _ = m.discard() }) // which ends the step that runs
	err = m.build(stop, done)
	if off(); stop.Err() != nil {
		_ = m.discard()
		_ = m.lima("stop", "--force", string(m)) // Lima itself can still be starting it
		err = errStopped
	}
	if back, backErr := m.bringBack(); backErr != nil {
		return errors.Join(err, backErr)
	} else if back && stop.Err() != nil {
		return fmt.Errorf("%w, %s is back as it was", err, m)
	} else if back {
		return fmt.Errorf("%w\n%s is back as it was. To look at the machine that failed, run: niwa delete %s, then niwa create %s", err, m, m, m)
	}
	return err
}

// aside is where a machine waits while a new one is built in its place.
func (m machine) aside() string { return filepath.Join(home(), "replaced", string(m)) }

func (m machine) setAside() error {
	if err := errors.Join(m.discard(), os.MkdirAll(filepath.Dir(m.aside()), 0o755)); err != nil {
		return err
	}
	return os.Rename(m.dir(), m.aside())
}

// bringBack ends a build that replaces a machine. Without a finished new one, the
// old one comes back.
func (m machine) bringBack() (back bool, err error) {
	if _, err := os.Stat(m.aside()); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if _, err := os.Stat(m.signature()); err == nil { // the last thing that a build writes
		return false, os.RemoveAll(m.aside())
	}
	if m.exists() {
		if err := m.delete(); err != nil {
			return false, err
		}
	}
	if err := os.RemoveAll(m.dir()); err != nil {
		return false, err
	}
	return true, os.Rename(m.aside(), m.dir())
}

func (m machine) build(until context.Context, replace bool) error {
	r, err := m.recipe()
	if err != nil {
		return err
	}
	how, err := m.guest().plan(&r)
	if err != nil {
		return err
	}
	if err := errors.Join(hostReady(), qemuSaves()); err != nil {
		return err
	}
	if replace {
		err = m.setAside()
	} else if m.exists() {
		say(string(m), "its last build did not finish, building it again")
		err = m.delete()
	}
	if err != nil {
		return err
	}
	b := building{m: m, recipe: r, scripts: r.parts}
	if regexp.MustCompile(`(?m)^[^#\n]`).MatchString(r.script) { // fedora is only its parts
		b.scripts = append(slices.Clone(r.parts), "")
	}
	if err := b.boot(until, how); err != nil {
		return err
	}
	if err := b.setUp(); err != nil {
		return err
	}
	if err := m.lima("stop", string(m)); err != nil {
		return err
	}
	if err := m.lima("snapshot", "create", string(m), "--tag", "built"); err != nil {
		return err
	}
	last := b.number() + " "
	if !toErr.live {
		say(string(m), "%ssaving it", last)
	}
	if err := m.finish(r, last); err != nil {
		return err
	}
	sum, _, err := m.sources()
	if err != nil {
		return err
	}
	return m.sign(sum)
}

// building is one build of a machine. It counts its steps, which are the first boot, each
// script, and the save.
type building struct {
	m machine
	recipe
	scripts []string // the parts, and "" for the script of the recipe itself
	step    int
}

func (b *building) number() string {
	b.step++
	return fmt.Sprintf("%d/%d", b.step, len(b.scripts)+2)
}

func (b *building) boot(until context.Context, how plan) error {
	f, err := os.CreateTemp("", "niwa-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(how.config)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if how.watch != nil {
		go how.watch()
	}
	defer b.m.progress(b.number(), how.step, how.download)()
	return b.m.firstBoot(until, how.options, how.limit, f.Name())
}

func (b *building) setUp() error {
	keep := func() {}
	defer func() { keep() }() // also when a script fails, because it will run again
	for _, p := range b.scripts {
		name, what, script := p, "setting up "+p, b.script
		if p != "" {
			var err error
			if script, err = readPart(p); err != nil {
				return err
			}
		} else if name = string(b.m); slices.Contains(b.parts, name) {
			what = "setting up the rest of " + name
		} else {
			what = "setting up " + name
		}
		var log bytes.Buffer
		stop := b.m.progress(b.number(), what, "")
		err := b.m.guest().setUp(script, &log)
		stop()
		if err != nil {
			return fmt.Errorf("%s failed in %s: %w\n%s", b.m, name, err, tail(log.Bytes(), 20))
		}
		if folder := header(script, "cache"); folder != "" {
			packages := b.m.cache(b.image, folder)
			if err := packages.fill(); err != nil {
				return err
			}
			keep = func() {
				if err := packages.keep(); err != nil { // the machine is fine without
					say(string(b.m), "could not keep its packages for the next build: %v", err)
				}
			}
		}
	}
	return nil
}

// finish boots a machine from its built disk, and saves it as "base".
func (m machine) finish(r recipe, number string) error {
	_, done := m.busy(number + "waiting until it is quiet, to save it")
	defer done()
	if err := m.start(); err != nil {
		return err
	}
	if r.desktop {
		if m.guest().desktopUp() != nil {
			return fmt.Errorf("the desktop never came up, look with: niwa shot %s", m)
		}
		if err := m.guest().settle(); err != nil {
			return err
		}
	}
	return m.save("base")
}

// signature is the file with what the machine was built from.
func (m machine) signature() string { return filepath.Join(m.dir(), "niwa-signature") }

// sources returns a sum of all that niwa builds the machine from, and the
// version of QEMU.
func (m machine) sources() (sum, qemu string, err error) {
	r, err := m.recipe()
	if err != nil {
		return "", "", err
	}
	h := sha256.New()
	h.Write([]byte(template + windowsTemplate + strings.TrimSuffix(m.guest().screenOptions(), windowsMouse) + r.script))
	for _, p := range r.parts {
		script, err := readPart(p)
		if err != nil {
			return "", "", err
		}
		h.Write([]byte(script))
	}
	qemu, err = qemuVersion()
	return fmt.Sprintf("%x", h.Sum(nil)), qemu, err
}

var qemuVersion = sync.OnceValues(func() (string, error) {
	out, err := exec.Command(qemuProgram, "--version").Output()
	first, _, _ := strings.Cut(string(out), "\n")
	return first, err
})

var qemuNumber = regexp.MustCompile(`version ([0-9]+)\.([0-9]+)`)

// qemuSaves returns an error for a QEMU that cannot load all that it saved. When it
// saves or loads a second monitor, QEMU 9.2 to 11.1 picks the format by a byte of
// another field, and one in 16 times the two do not match.
func qemuSaves() error {
	v, err := qemuVersion()
	if err != nil {
		return fmt.Errorf("find out the version of QEMU: %w", err)
	}
	n := qemuNumber.FindStringSubmatch(v)
	if n == nil {
		return nil
	}
	major, _ := strconv.Atoi(n[1])
	minor, _ := strconv.Atoi(n[2])
	if at := major*100 + minor; at < 902 || at >= 1102 {
		return nil
	}
	return fmt.Errorf("QEMU %s.%s sometimes cannot load a machine that it saved, install 11.2 or newer, see %slinux.md", n[1], n[2], docs)
}

// sign writes down what the machine was built from, and what saved it.
func (m machine) sign(sum string) error {
	qemu, err := qemuVersion()
	if err != nil {
		return err
	}
	return os.WriteFile(m.signature(), []byte(sum+"\n"+qemu+"\n"+processor()+"\n"+m.guest().finished()+"\n"), 0o644)
}

// outdated says why the machine should be built again, or nothing. An older
// niwa did not write down what it built a machine from.
func (m machine) outdated() string {
	b, err := os.ReadFile(m.signature())
	if err != nil {
		return ""
	}
	sum, qemu, err := m.sources()
	if err != nil { // the machine of another tool
		return ""
	}
	was := strings.Split(string(b), "\n")
	switch {
	case len(was) < 2:
		return ""
	case was[1] != qemu && len(was) < 4: // a newer niwa saves it again by itself
		return "QEMU is another version, so its saved states do not load"
	case was[0] != sum:
		return "its script changed"
	}
	return ""
}

// outdated names the machines that niwa list says to build again. A copy is made again
// from its original, so it is not among them.
func outdated() (names []string, err error) {
	all, _, err := status()
	for _, m := range all {
		if m.kind() != string(m) {
			continue
		}
		if done, err := m.built(); m.outdated() != "" || err == nil && !done {
			names = append(names, string(m))
		}
	}
	return names, err
}
