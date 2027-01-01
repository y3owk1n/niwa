package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// appFailed is an error when the last app ended with one. An app that ended well can have
// given its window to a program that already ran.
func (m machine) appFailed() error {
	var out bytes.Buffer
	stop, cancel := context.WithTimeout(context.Background(), 5*time.Second) // the program can freeze the machine
	defer cancel()
	if err := m.sshUntil(stop, m.guest().exitCode(), nil, &out, io.Discard); err != nil {
		return nil // no app says that it failed
	}
	if code := strings.TrimSpace(out.String()); code != "" && code != "0" {
		return fmt.Errorf("the program ended on %s with exit code %s", m, code)
	}
	return nil
}

// open shows a page in a browser. A page without a scheme is a file, and its path
// starts at the folder where the tool's files are.
func (m machine) open(page string, monitor int) error {
	to, err := url.Parse(page)
	if err != nil {
		return err
	}
	if to.Scheme == "" {
		base := &url.URL{Scheme: "file", Path: m.guest().pages()}
		if !strings.HasPrefix(to.Path, "/") {
			t, err := anyTool()
			if err != nil {
				return err
			}
			base.Path += t.Name + "/"
		}
		to = base.ResolveReference(to)
	}
	if to.Scheme == "file" { // a browser would open its own page about the missing file
		file, look := m.guest().missing(to.Path)
		err := m.ssh(look, nil, io.Discard, io.Discard)
		if exitCode(err) == 1 {
			return fmt.Errorf("%s has no file %s, copy it with: niwa push %s FILE", m, file, m)
		}
		if err != nil {
			return fmt.Errorf("cannot look for %s on %s: %w", file, m, err)
		}
	}
	return m.guest().browse(to.String(), monitor)
}

// printLog prints the output of the last app, or says why there is none.
func (m machine) printLog() error {
	if err := m.on(); err != nil {
		return err
	}
	app, _, log, err := m.guest().logSince(context.Background(), "", 0)
	if err != nil {
		return err
	}
	if app == "" {
		say("", "no app started on %s since its reset, start one with: niwa app %s PROGRAM", m, m)
	} else if len(log) == 0 {
		say("", "the last app on %s printed nothing", m)
	}
	_, err = os.Stdout.Write(log)
	return err
}

// appLog is the output of the last app, or nothing.
func (m machine) appLog() []byte {
	stop, cancel := context.WithTimeout(context.Background(), 10*time.Second) // the app can freeze the machine
	defer cancel()
	_, _, log, _ := m.guest().logSince(stop, "", 0)
	return log
}

// systemLog is what the system wrote since a time, or nothing. It does not need the desktop.
func (m machine) systemLog(since time.Time) []byte {
	script := m.guest().systemLog(since)
	if script == "" {
		return nil
	}
	stop, cancel := context.WithTimeout(context.Background(), 10*time.Second) // the machine can be stuck
	defer cancel()
	var out bytes.Buffer
	_ = m.sshUntil(stop, script, nil, &out, io.Discard)
	return out.Bytes()
}

// cutLog reads what logSince of a guest got: the id of the app, from where it is, and the
// rest is its log.
func cutLog(out []byte) (now string, from int, more []byte) {
	first, rest, _ := bytes.Cut(out, []byte("\n"))
	second, more, _ := bytes.Cut(rest, []byte("\n"))
	from, _ = strconv.Atoi(strings.TrimSpace(string(second)))
	return string(bytes.TrimSpace(first)), from, more
}

// follow prints what the last app writes, and goes on with the next app, until Ctrl+C.
// It asks again and again, because a reset ends every connection.
func (m machine) follow() error {
	if err := m.on(); err != nil {
		return err
	}
	// It has its own connection. When two commands share one, Windows can lose the end of
	// the input of the other, and a copy of files then hangs.
	own := []string{
		"-o", `ControlPath="` + filepath.Join(m.dir(), "log.sock") + `"`, "-o", "ControlPersist=5",
		"-o", "ServerAliveInterval=2", "-o", "ServerAliveCountMax=2",
	}
	id, n := "", 0
	for ; ; time.Sleep(300 * time.Millisecond) {
		now, from, more, err := m.guest().logSince(context.Background(), id, n, own...)
		if err != nil || now == "" { // it resets, or no app started yet
			continue
		}
		if id != "" && (now != id || from < n) {
			say(string(m), "another app started")
		}
		id, n = now, from+len(more)
		if _, err := os.Stdout.Write(more); err != nil {
			return err
		}
	}
}

// quit ends every process of a program, and returns when they are gone. A state that is
// saved earlier would have them still exiting.
func (m machine) quit(program string) error {
	if strings.ContainsAny(program, `/\"%&|<>^`) {
		return fmt.Errorf("%s is not the name of a program, such as firefox", program)
	}
	err := m.guest().quit(program)
	if exitCode(err) >= 0 {
		return fmt.Errorf("%s still runs on %s", program, m)
	}
	return err
}
