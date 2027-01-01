package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Two projects can want the same machine at the same time. The first one gets the
// machine, and niwa makes a copy for the other. Inside a project, the name of the
// machine means that copy, so its checks and commands stay the same.

// ownMachine tells the commands of a check which machine a name means, as kde=kde-neru.
const ownMachine = "NIWA_MACHINE"

// own is the machine that a name means in the project of this folder.
func own(name string) machine {
	if was, is, ok := strings.Cut(os.Getenv(ownMachine), "="); ok && was == name {
		return machine(is)
	}
	if t, err := loadTool(); err == nil {
		if c := t.ownCopy(machine(name)); c.exists() {
			return c
		}
	}
	return machine(name)
}

// These lock the machine of a command. Building and deleting go by the exact name.
func byName(m machine) (machine, func(), error) {
	unlock, err := m.lock()
	return m, unlock, err
}

// ofProject takes the project's copy, if there is one.
func ofProject(m machine) (machine, func(), error) { return byName(own(string(m))) }

// reserved also keeps other projects off the machine from now on. Outside a project it
// cannot.
func reserved(m machine) (machine, func(), error) {
	t, err := loadTool()
	if err != nil {
		return byName(m)
	}
	keep := true
	return t.take(m, &keep)
}

// running is reserved, but leaves the project's copy alone when it runs. Nobody asked for
// a reset.
func running(m machine) (machine, func(), error) {
	if c := own(string(m)); c != m && c.running() {
		return byName(c)
	}
	return reserved(m)
}

// place tells projects apart. Two checkouts of one project are two of them.
func (t *tool) place() string {
	if dir, err := filepath.EvalSymlinks(t.dir); err == nil {
		return dir
	}
	return t.dir
}

var notInName = regexp.MustCompile(`[^A-Za-z0-9]+`)

// ownCopy names the project's copy of a machine, whether it exists or not. The name is
// short, because the path of a socket has it.
func (t *tool) ownCopy(m machine) machine {
	name := notInName.ReplaceAllString(t.Name, "-")
	name = strings.Trim(name[:min(len(name), 16)], "-")
	for i := 1; ; i++ {
		c := machine(fmt.Sprintf("%s-%s", m, name))
		if name == "" || i > 1 {
			c += machine(fmt.Sprintf("-%d", i))
		}
		if dir, _ := c.owner(); dir == t.place() {
			return c
		}
		if _, err := c.recipe(); err != nil && !c.exists() {
			return c
		}
	}
}

func (m machine) ownerFile() string { return filepath.Join(m.dir(), "niwa-owner") }

// owner is the folder of the project that niwa made this copy for, and the machine
// that it stands for. Both are empty for every other machine.
func (m machine) owner() (dir, called string) {
	b, _ := os.ReadFile(m.ownerFile())
	dir, called, _ = strings.Cut(string(b), "\n")
	return dir, called
}

// called is the name that the project uses for the machine.
func (m machine) called() string {
	if _, name := m.owner(); name != "" {
		return name
	}
	return string(m)
}

// holder is the project that checks on the machine now, or that keeps it from an
// earlier command. The lock file has its folder.
func (m machine) holder() string {
	b, _ := os.ReadFile(m.lockFile())
	return string(b)
}

func (m machine) hold(dir string) { _ = os.WriteFile(m.lockFile(), []byte(dir), 0o644) }

// claimed is true while another project works by hand on the machine.
func (t *tool) claimed(m machine) bool {
	h := m.holder()
	return h != "" && h != t.place() && m.running() && time.Since(m.lastUse()) < idle
}

// take locks the machine for this project, or a copy when another project uses it. When
// keep is true at the unlock, it stays the project's.
func (t *tool) take(m machine, keep *bool) (_ machine, unlock func(), err error) {
	c := t.ownCopy(m)
	for !c.exists() {
		free, err := m.tryLock()
		busy := errors.Is(err, errBusy)
		if err == nil {
			free()
		} else if !busy {
			return m, nil, err
		}
		h := m.holder()
		if busy && h != "" && h != t.place() && hasRoom(m) || !busy && t.claimed(m) {
			err := m.copyFor(t, c, busy)
			if err == nil || c.exists() { // or the project has just made it elsewhere
				say(string(m), "%s uses it, so this project gets the copy %s", h, c)
				break
			}
			if !busy {
				return m, nil, err
			}
		}
		if unlock, err = m.lock(); err != nil {
			return m, nil, err
		}
		if !busy || !t.claimed(m) {
			return m, t.holding(m, unlock, keep), nil
		}
		unlock()
	}
	if unlock, err = c.lock(); err != nil {
		return m, nil, err
	}
	if c.outdated() != "" && m.outdated() == "" { // somebody built the machine again
		err := errors.Join(c.discard(), c.delete())
		unlock()
		if err != nil {
			return m, nil, err
		}
		return t.take(m, keep)
	}
	return c, t.holding(c, unlock, keep), nil
}

func (t *tool) holding(m machine, unlock func(), keep *bool) func() {
	kept := m.holder() == t.place() && m.running()
	m.hold(t.place())
	return func() {
		if !*keep && !kept {
			m.hold("")
		}
		unlock()
	}
}

// hasRoom tells whether a copy of the machine fits in the memory next to all that runs.
func hasRoom(m machine) bool {
	r := newRoom()
	return r.share(m.guest().memory(), nil) == nil && r.size >= m.guest().memory()
}

// copyFor makes the project's copy. A busy machine keeps its lock, so this waits until
// QEMU answers. QEMU serves one program at a time, so nothing loads or saves a state
// during the copy.
func (m machine) copyFor(t *tool, c machine, busy bool) error {
	owner := t.place() + "\n" + string(m)
	if !busy {
		return m.copy(c, owner)
	}
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if c.exists() {
		return nil
	}
	if done, err := m.built(); err != nil || !done {
		return errors.Join(err, fmt.Errorf("%s is not built yet", m))
	}
	for range 100 {
		var q *qmp
		if q, err = m.qmp(); err == nil {
			defer q.conn.Close()
			return m.clone(c, owner, q, onlyShared)
		}
		time.Sleep(300 * time.Millisecond) // it starts, or restarts after a save
	}
	return err
}

// jobCopy makes a copy that shares the checks of a machine for one run, and is gone after
// drop. The machine is locked, so an old copy is from a niwa that was killed.
func (t *tool) jobCopy(m machine, number int) (c machine, drop func(), err error) {
	c = machine(fmt.Sprintf("%s-job%d", m, number))
	if m.isMac() {
		return c, nil, errors.New("a copy of a macOS machine has to boot, which takes longer than the checks")
	}
	if dir, _ := c.owner(); c.exists() && dir == "" {
		return c, nil, fmt.Errorf("%s exists", c)
	}
	unlock, err := c.lock()
	if err != nil {
		return c, nil, err
	}
	remove := func() error {
		if !c.exists() {
			return nil
		}
		return errors.Join(c.discard(), c.delete())
	}
	drop = func() {
		if err := remove(); err != nil {
			say(string(c), "could not delete it: %v", err)
		}
		unlock()
	}
	var q *qmp
	err = remove()
	if err == nil && m.running() {
		if q, err = m.qmp(); err == nil {
			defer q.conn.Close()
		}
	}
	if err == nil {
		err = m.clone(c, t.place()+"\n"+m.called(), q, onlyShared)
	}
	if err != nil {
		drop()
	}
	return c, drop, err
}
