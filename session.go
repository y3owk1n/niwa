package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func (m machine) waitFor(limit time.Duration, script string, opts ...string) error {
	end := time.Now().Add(limit)
	opts = append(opts, "-o", "ConnectTimeout=5") // it tries again
	for {
		err := m.ssh(script, nil, io.Discard, io.Discard, opts...)
		if err == nil || time.Now().After(end) || m.on() != nil {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (m machine) sshArgs(more ...string) []string {
	args := append([]string{"-F", filepath.Join(m.dir(), "ssh.config")}, more...)
	return append(args, "-o", "ConnectTimeout=30", "lima-"+string(m)) // a busy computer can need 10 seconds
}

// ssh runs a script outside the desktop session. On Windows it runs as
// administrator.
func (m machine) ssh(script string, in io.Reader, out, errs io.Writer, opts ...string) error {
	return m.sshUntil(context.Background(), script, in, out, errs, opts...)
}

func (m machine) sshUntil(stop context.Context, script string, in io.Reader, out, errs io.Writer, opts ...string) error {
	if err := m.on(); err != nil {
		return err
	}
	c := exec.CommandContext(stop, "ssh", append(m.sshArgs(opts...), script)...)
	if stop.Done() != nil {
		c.WaitDelay = time.Second // the shared connection can hold the output open
	}
	c.Env = append(os.Environ(), "LC_ALL=C.UTF-8")
	c.Stdin, c.Stdout, c.Stderr = in, out, errs
	return c.Run()
}

const session = `[ ! -s /tmp/session.env ] || . /tmp/session.env; for d in /opt/*/; do PATH=$d:$PATH; done; export PATH; cd /tmp; `

// inSession is the shell text that runs a command inside the desktop session.
func inSession(args []string, more ...string) string {
	words := make([]string, 0, len(args)+len(more))
	for _, a := range append(slices.Clone(args), more...) {
		words = append(words, quote(a))
	}
	return session + "exec " + strings.Join(words, " ")
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// run runs a command in the desktop session.
func (m machine) run(args []string) error {
	err := m.inDesktop(args, os.Stdin, os.Stdout, os.Stderr)
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() == 255 { // SSH's own code too
		say("niwa", "exit code 255, so the connection to %s broke or the command ended with it", m)
	}
	return err
}

func (m machine) inDesktop(args []string, in io.Reader, out, errs io.Writer) error {
	if m.windows() {
		command, err := windowsCommand(args)
		if err != nil {
			return err
		}
		return m.ssh(command, in, out, errs, m.inWindowsSession()...)
	}
	return m.ssh(inSession(args), in, out, errs)
}

// runUntil runs a command again until it succeeds, and shows what it printed the
// last time.
func (m machine) runUntil(args []string, limit time.Duration) error {
	if err := m.on(); err != nil {
		return err
	}
	for end := time.Now().Add(limit); ; time.Sleep(200 * time.Millisecond) {
		var out, errs bytes.Buffer
		err := m.inDesktop(args, nil, &out, &errs)
		if err != nil && time.Now().Before(end) {
			continue
		}
		_, outErr := out.WriteTo(os.Stdout)
		_, errsErr := errs.WriteTo(os.Stderr)
		if err != nil {
			return err
		}
		return errors.Join(outErr, errsErr)
	}
}

// clipboard prints the text on the clipboard.
func (m machine) clipboard() error {
	if m.windows() {
		return m.powershell(`[Console]::OutputEncoding = New-Object Text.UTF8Encoding $false
$text = Get-Clipboard -Raw
if ($null -eq $text) { [Console]::Error.WriteLine("the clipboard has no text"); exit 1 }
[Console]::Out.Write($text)`, os.Stdout)
	}
	return m.withClipboard("exec wl-paste --no-newline", "exec xclip -o -selection clipboard", nil)
}

// setClipboard puts a text on the clipboard.
func (m machine) setClipboard(text string) error {
	if m.windows() {
		return m.powershell(`Set-Clipboard -Value ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String("`+base64.StdEncoding.EncodeToString([]byte(text))+`")))`, io.Discard)
	}
	// Both stay to hand out the text, so they must not hold the output.
	return m.withClipboard("exec wl-copy > /dev/null 2>&1", "exec xclip -i -selection clipboard > /dev/null 2>&1", strings.NewReader(text))
}

func (m machine) withClipboard(wayland, x11 string, in io.Reader) error {
	return m.ssh(inSession([]string{"sh", "-c", `tool=xclip; [ -z "$WAYLAND_DISPLAY" ] || tool=wl-copy
command -v $tool > /dev/null || { echo "this machine has no $tool, a desktop gets it with: $0" >&2; exit 1; }
if [ $tool = wl-copy ]; then ` + wayland + `; fi
` + x11, m.rebuild()}), in, os.Stdout, os.Stderr)
}

func (m machine) shell() error {
	if err := m.on(); err != nil {
		return err
	}
	opts, script := []string{"-t"}, session+"exec bash"
	if m.windows() {
		opts, script = append(m.inWindowsSession(), "-t"), windowsSession+"powershell -NoLogo"
	}
	c := exec.Command("ssh", append(m.sshArgs(opts...), script)...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}
