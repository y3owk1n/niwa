package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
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

// build makes the machine and saves it, booted, as "base". A finished machine in
// its place is set aside.
func (m machine) build(until context.Context, replace bool) error {
	r, err := m.recipe()
	if err != nil {
		return err
	}
	image := "base: template:_images/" + r.image
	if strings.Contains(r.image, "://") {
		image = "images: [{location: " + r.image + "}]"
	}
	config, limit, options := fmt.Sprintf(template, image), "10m", m.screenOptions()
	root := "sudo env"
	for _, v := range os.Environ() { // a script can have its own options
		if strings.HasPrefix(v, "NIWA_") {
			root += " " + quote(v)
		}
	}
	root += " bash -eu"
	if m.windows() {
		if r.image, err = filepath.Abs(os.Getenv("NIWA_WINDOWS_ISO")); err != nil {
			return err
		}
		if i, err := os.Stat(r.image); err != nil || i.IsDir() {
			return errors.New("set NIWA_WINDOWS_ISO to the path of the Windows installer, see " + docs + "windows.md")
		}
		if runtime.GOARCH != "arm64" {
			return errors.New("the windows machine is Windows for ARM, and this computer has an x86-64 processor, so niwa cannot run it yet")
		}
		config, limit, options = fmt.Sprintf(windowsTemplate, r.image), "60m", windowsInstall
		root = windowsScript
	}
	if err := errors.Join(hostReady(), qemuSaves()); err != nil {
		return err
	}
	if replace {
		if err := m.setAside(); err != nil {
			return err
		}
	} else if m.exists() {
		say(string(m), "its last build did not finish, building it again")
		if err := m.delete(); err != nil {
			return err
		}
	}
	f, err := os.CreateTemp("", "niwa-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(config)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if m.windows() {
		go m.watchInstaller()
	}
	parts := slices.Clone(r.parts)
	if regexp.MustCompile(`(?m)^[^#\n]`).MatchString(r.script) { // fedora is only its parts
		parts = append(parts, "")
	}
	step, steps := 0, len(parts)+2 // it also starts, and saves
	number := func() string { step++; return fmt.Sprintf("%d/%d", step, steps) }
	what := "starting " + r.image
	if m.windows() {
		what = "installing Windows"
	}
	stop := m.progress(number(), what)
	err = m.firstBoot(until, options, limit, f.Name())
	stop()
	if err != nil {
		return err
	}
	var packages *cache
	keep := func() {
		if packages == nil {
			return
		}
		if err := packages.keep(); err != nil { // the machine is fine without
			say(string(m), "could not keep its packages for the next build: %v", err)
		}
		packages = nil
	}
	defer keep() // also when a script fails, because it will run again
	for _, p := range parts {
		name, script := string(m), r.script
		if p != "" {
			b, err := readRecipe("parts/" + p + ".sh")
			if err != nil {
				return err
			}
			name, script = p, string(b)
		}
		what := "setting up " + name
		if p == "" && slices.Contains(r.parts, name) {
			what = "setting up the rest of " + name
		}
		var log bytes.Buffer
		stop := m.progress(number(), what)
		var in io.Reader = strings.NewReader(script)
		if m.windows() {
			in = windowsInput(script)
		}
		err := m.ssh(root, in, &log, &log)
		stop()
		if err != nil {
			return fmt.Errorf("%s failed in %s: %w\n%s", m, name, err, tail(log.Bytes(), 20))
		}
		if folder := header(script, "cache"); folder != "" {
			c := m.cache(r.image, folder)
			if err := c.fill(); err != nil {
				return err
			}
			packages = &c
		}
	}
	keep()
	if err := m.lima("stop", string(m)); err != nil {
		return err
	}
	if err := m.lima("snapshot", "create", string(m), "--tag", "built"); err != nil {
		return err
	}
	last := number() + " "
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

// untilQuiet waits until the processors do almost nothing for 4 seconds, or for a minute.
// What a desktop still does at the save, it does again after each reset. Hyprland draws
// without a pause for its first 20 seconds.
const untilQuiet = `busy() { awk '/^cpu /{print $2+$3+$4+$7+$8}' /proc/stat; }
quiet=0
for i in $(seq 30); do
  was=$(busy); sleep 2
  if [ $(($(busy) - was)) -lt 10 ]; then quiet=$((quiet + 1)); else quiet=0; fi
  [ $quiet -lt 2 ] || exit 0
done`

// finished changes when finish does. ready then saves a machine again, without a new build.
func (m machine) finished() string {
	if m.windows() {
		return "4"
	}
	return "2"
}

// finish boots a machine from its built disk, and saves it as "base".
func (m machine) finish(r recipe, number string) error {
	_, done := m.busy(number + "waiting until it is quiet, to save it")
	defer done()
	if err := m.start(); err != nil {
		return err
	}
	if r.desktop {
		up, settle := m.waitFor(90*time.Second, "test -s /tmp/session.env"), 2*time.Second
		if m.windows() {
			up, settle = m.waitFor(3*time.Minute, windowsSession+"tasklist | findstr explorer.exe", m.inWindowsSession()...), 15*time.Second
		}
		if up != nil {
			return fmt.Errorf("the desktop never came up, look with: niwa shot %s", m)
		}
		time.Sleep(settle)
		if m.windows() {
			if err := errors.Join(m.hidePointer(), m.monitors("1"), m.openEdgeOnce(), m.quietWindows()); err != nil {
				return err
			}
		} else {
			_ = m.ssh(untilQuiet, nil, io.Discard, io.Discard) // a desktop that is never quiet works too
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
	h.Write([]byte(template + windowsTemplate + strings.TrimSuffix(m.screenOptions(), windowsMouse) + r.script))
	for _, p := range r.parts {
		b, err := readRecipe("parts/" + p + ".sh")
		if err != nil {
			return "", "", err
		}
		h.Write(b)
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
	return os.WriteFile(m.signature(), []byte(sum+"\n"+qemu+"\n"+processor()+"\n"+m.finished()+"\n"), 0o644)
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
