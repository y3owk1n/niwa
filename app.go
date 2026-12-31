package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// app starts a program in the desktop session and leaves it running.
func (m machine) app(args []string) error {
	if m.windows() {
		command, script, err := windowsApp(args, "")
		if err != nil {
			return err
		}
		return m.ssh(command, strings.NewReader(script), os.Stdout, os.Stderr, m.inWindowsSession()...)
	}
	// An older app still has the removed app.exit open, and cannot write to the new one.
	return m.ssh(inSession([]string{"sh", "-c", `rm -f /tmp/app.log /tmp/app.exit
setsid sh -c '"$@" 3>&-; echo $? >&3' sh "$@" > /tmp/app.log 2>&1 < /dev/null 3> /tmp/app.exit &`, "sh"}, args...), nil, os.Stdout, os.Stderr)
}

// appFailed is an error when the last app ended with one. An app that ended well can have
// given its window to a program that already ran.
func (m machine) appFailed() error {
	script := "cat /tmp/app.exit"
	if m.windows() {
		script = `for /f %i in (C:\niwa\app-id) do @type C:\niwa\app-exit-%i`
	}
	var out bytes.Buffer
	stop, cancel := context.WithTimeout(context.Background(), 5*time.Second) // the program can freeze the machine
	defer cancel()
	if err := m.sshUntil(stop, script, nil, &out, io.Discard); err != nil {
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
		base := &url.URL{Scheme: "file", Path: "/opt/"}
		if m.windows() {
			base.Path = "/C:/opt/"
		}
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
		file, look := to.Path, "test -e "+quote(to.Path)
		if m.windows() {
			file = strings.ReplaceAll(strings.TrimPrefix(to.Path, "/"), "/", `\`)
			look = `if not exist "` + file + `" exit 1`
		}
		err := m.ssh(look, nil, io.Discard, io.Discard)
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			return fmt.Errorf("%s has no file %s, copy it with: niwa push %s FILE", m, file, m)
		}
		if err != nil {
			return err
		}
	}
	if m.windows() {
		args := []string{edge, "--no-first-run", "--start-maximized"}
		if all := m.layout(); monitor > 0 && monitor <= len(all) { // it goes where its last window was
			at := all[monitor-1] // Edge counts in units of the first monitor's scale
			args = append(args, fmt.Sprintf("--window-position=%.0f,%.0f", at.X/at.First, at.Y/at.First))
		}
		command, script, err := windowsApp(append(args, to.String()), "nul")
		if err != nil {
			return err
		}
		return m.ssh(command, strings.NewReader(script), os.Stdout, os.Stderr, m.inWindowsSession()...)
	}
	// Firefox shows its controls to other programs on GNOME only when it is asked to.
	return m.ssh(inSession([]string{"sh", "-c", `command -v firefox > /dev/null || { echo "this machine has no browser" >&2; exit 1; }
MOZ_ENABLE_WAYLAND=1 GNOME_ACCESSIBILITY=1 setsid firefox "$0" > /dev/null 2>&1 < /dev/null &`, to.String()}), nil, os.Stdout, os.Stderr)
}

// appLog is the output of the last app, or nothing.
func (m machine) appLog() []byte {
	stop, cancel := context.WithTimeout(context.Background(), 10*time.Second) // the app can freeze the machine
	defer cancel()
	_, _, log, _ := m.logSince(stop, "", 0)
	return log
}

// logSince returns what the last app wrote after its first n bytes. When that is not the
// app with this id, or a reset made its log shorter, from is 0 and it returns the whole log.
func (m machine) logSince(stop context.Context, id string, n int, opts ...string) (now string, from int, more []byte, err error) {
	script := fmt.Sprintf(`f=/tmp/app.log; now=$(stat -c '%%i %%W' $f) || exit 0
n=%d; [ "$now" = %s ] && [ $(stat -c %%s $f) -ge $n ] || n=0
echo "$now"; echo $n; tail -c +$((n + 1)) $f`, n, quote(id))
	if m.windows() {
		script = `(type C:\niwa\app-id || echo() & echo 0& for /f "delims=" %f in (C:\niwa\app-log) do @type "%f"`
	}
	var out bytes.Buffer
	if err := m.sshUntil(stop, script, nil, &out, io.Discard, opts...); err != nil && !m.windows() {
		return "", 0, nil, err
	}
	first, rest, _ := bytes.Cut(out.Bytes(), []byte("\n"))
	second, more, _ := bytes.Cut(rest, []byte("\n"))
	now = string(bytes.TrimSpace(first))
	from, _ = strconv.Atoi(string(second))
	if m.windows() && now == id && len(more) >= n { // cmd can only print the whole log
		return now, n, more[n:], nil
	}
	return now, from, more, nil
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
		now, from, more, err := m.logSince(context.Background(), id, n, own...)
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
	var err error
	if m.windows() {
		if filepath.Ext(program) == "" {
			program += ".exe"
		}
		if err := m.on(); err != nil {
			return err
		}
		_ = m.ssh(`taskkill /f /im "`+program+`"`, nil, io.Discard, io.Discard) // it can be gone already
		err = m.waitFor(20*time.Second, `tasklist /fo csv /nh /fi "imagename eq `+program+`" | find "," > nul && exit 1 || exit 0`)
	} else {
		// Linux keeps only 15 characters of a name. A program gets ten seconds to exit.
		err = m.ssh(inSession([]string{"sh", "-c", `name=$(printf %.15s "$0"); sudo pkill -x -- "$name"
for i in $(seq 100); do pgrep -x -- "$name" > /dev/null || exit 0; [ "$i" -lt 50 ] || sudo pkill -KILL -x -- "$name"; sleep 0.2; done; exit 1`, program}), nil, os.Stdout, os.Stderr)
	}
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		return fmt.Errorf("%s still runs on %s", program, m)
	}
	return err
}
