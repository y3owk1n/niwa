package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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
	return append(args, "-o", "ConnectTimeout=30", m.engine().sshName()) // a busy computer can need 10 seconds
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

// exitCode is the code of a program that ended with an error, or -1.
func exitCode(err error) int {
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return -1
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// run runs a command in the desktop session.
func (m machine) run(args []string) error {
	err := m.inDesktop(args, os.Stdin, os.Stdout, os.Stderr)
	if exitCode(err) == 255 { // SSH's own code too
		say("niwa", "exit code 255, so the connection to %s broke or the command ended with it", m)
	}
	return err
}

func (m machine) inDesktop(args []string, in io.Reader, out, errs io.Writer) error {
	script, opts, err := m.guest().command(args)
	if err != nil {
		return err
	}
	return m.ssh(script, in, out, errs, opts...)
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

func (m machine) shell() error {
	if err := m.on(); err != nil {
		return err
	}
	script, opts := m.guest().shell()
	c := exec.Command("ssh", append(m.sshArgs(append(opts, "-t")...), script)...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}
