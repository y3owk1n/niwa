package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

var errBusy = errors.New("another niwa uses it")

// lock keeps other niwa processes off the machine until unlock is called. A
// check's own commands do not take it.
func (m machine) lock() (unlock func(), err error) {
	free, err := m.tryLock()
	if errors.Is(err, errBusy) {
		say(string(m), "waiting for another niwa to finish with it")
		free, err = m.flock(syscall.LOCK_EX)
	}
	if err != nil {
		return nil, err
	}
	back, err := m.bringBack()
	if err != nil {
		free()
		return nil, err
	}
	if back {
		say(string(m), "its last build was cut off, so the machine from before is back")
	}
	m.used()
	return func() { m.used(); free() }, nil
}

// tryLock is lock, but returns errBusy when it would have to wait.
func (m machine) tryLock() (unlock func(), err error) {
	unlock, err = m.flock(syscall.LOCK_EX | syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		err = errBusy
	}
	return unlock, err
}

func (m machine) flock(how int) (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Dir(m.lockFile()), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(m.lockFile(), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

func (m machine) lockFile() string { return filepath.Join(home(), "locks", string(m)) }

// used notes that somebody uses the machine now, as the time of its lock file.
func (m machine) used() {
	now := time.Now()
	_ = os.Chtimes(m.lockFile(), now, now) // a machine that nobody locked yet has none
}

// lastUse is when a niwa command last used the machine, or when it started. While
// somebody watches its screen, that is now.
func (m machine) lastUse() (last time.Time) {
	for _, f := range []string{m.lockFile(), filepath.Join(m.dir(), m.engine().pidFile())} {
		if i, err := os.Stat(f); err == nil && i.ModTime().After(last) {
			last = i.ModTime()
		}
	}
	if q, err := m.qmp(); err == nil {
		defer q.conn.Close()
		if vnc, err := q.vnc(); err == nil && len(vnc.Clients) > 0 {
			return time.Now()
		}
	}
	return last
}
