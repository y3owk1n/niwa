package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// limactl comes from PATH, and finds QEMU there too.
func limactl(stop context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(stop, "limactl", args...)
	c.Env = append(os.Environ(), "LIMA_HOME="+filepath.Join(home(), "lima"))
	return c
}

// lima is the engine of a machine that runs Linux or Windows.
type lima struct{ m machine }

func (l lima) sshName() string { return "lima-" + string(l.m) }

func (l lima) diskFile() string { return "lima.yaml" }

func (l lima) pidFile() string { return "qemu.pid" }

func (l lima) ready() error { return errors.Join(hostReady(), qemuSaves()) }

func (l lima) version() (string, error) { return qemuVersion() }

// run runs limactl quietly, and shows what it said when it fails.
func (l lima) run(args ...string) error { return l.runQEMU("", args...) }

// runQEMU also gives QEMU more options, for the commands that start it.
func (l lima) runQEMU(options string, args ...string) error {
	return l.runUntil(context.Background(), options, args...)
}

func (l lima) runUntil(stop context.Context, options string, args ...string) error {
	m := l.m
	c := limactl(stop, append([]string{"--tty=false"}, args...)...)
	if options != "" {
		if err := hostReady(); err != nil {
			return err
		}
		c.Env = append(c.Env, "QEMU_SYSTEM_"+strings.ToUpper(arch)+"="+qemuProgram+" "+options)
	}
	out, err := c.CombinedOutput()
	if err == nil {
		return nil
	}
	why := limaSaid(err, out).Error()
	if options != "" {
		if said := l.qemuSaid(); said != "" && strings.HasPrefix(why, "exiting, status=") { // only Lima's own state
			why = said
		} else if said != "" {
			why += "\n" + said
		}
	}
	return fmt.Errorf("%s: limactl %s: %s", m, args[0], why)
}

// limaPrints returns what limactl prints.
func limaPrints(args ...string) (string, error) {
	var out, log bytes.Buffer
	c := limactl(context.Background(), args...)
	c.Stdout, c.Stderr = &out, &log
	if err := c.Run(); err != nil {
		return "", limaSaid(err, log.Bytes())
	}
	return out.String(), nil
}

var (
	limaError    = regexp.MustCompile(`(?m)^time=\S+ level=(?:fatal|error) msg=(".*"|\S+)`)
	limaDownload = regexp.MustCompile("(?s)^failed to download `([^`]+)`: (?:Get \"[^\"]*\": )?(.*)")
)

const noDownload = "could not download"

// limaSaid is why limactl failed. Its log also has a lot that is no reason.
func limaSaid(err error, log []byte) error {
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New("niwa needs Lima, and there is no limactl on your PATH")
	}
	var why []string
	for _, l := range limaError.FindAllSubmatch(log, -1) {
		text, bad := strconv.Unquote(string(l[1]))
		if bad != nil {
			text = string(l[1])
		}
		if d := limaDownload.FindStringSubmatch(text); d != nil {
			text = fmt.Sprintf(noDownload+" %s: %s\ncheck your connection, then try again", d[1], d[2])
		}
		why = append(why, text)
	}
	if why == nil {
		return fmt.Errorf("%w\n%s", err, tail(log, 15))
	}
	return errors.New(strings.Join(why, "\n"))
}

// qemuSaid is why the last start failed. Lima keeps what QEMU wrote, and its own last
// words, in a log only. Those words can come a moment after limactl ends.
func (l lima) qemuSaid() string {
	var lines []string
	for range 20 {
		b, _ := os.ReadFile(filepath.Join(l.m.dir(), "ha.stderr.log"))
		lines = nil
		for line := range bytes.Lines(b) {
			var l struct{ Level, Msg string }
			if json.Unmarshal(line, &l) != nil {
				continue
			}
			said, ok := strings.CutPrefix(l.Msg, "qemu[stderr]: ")
			if ok || l.Level == "fatal" {
				lines = append(lines, said)
			}
			if l.Level == "fatal" {
				return strings.Join(lines, "\n")
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	return strings.Join(lines, "\n")
}

func (l lima) running() bool {
	out, _ := limactl(context.Background(), "list", "--format", "{{.Status}}", string(l.m)).Output()
	return strings.TrimSpace(string(out)) == "Running"
}

// boot starts what Lima calls instance, which is the name or a config to create it from.
func (l lima) boot(options, limit string, instance ...string) error {
	return l.bootUntil(context.Background(), options, limit, instance...)
}

// bootUntil starts it again after an error that can be gone the next time. Lima chooses a
// free port for SSH, and another program can take it before QEMU does. A new start gets a
// new port. The download of an image can lose its connection.
func (l lima) bootUntil(stop context.Context, options, limit string, instance ...string) error {
	for try := 1; ; try++ {
		err := l.runUntil(stop, options, append([]string{"start", "--timeout", limit}, instance...)...)
		if err == nil || stop.Err() != nil || try == 3 {
			return err
		}
		if strings.Contains(err.Error(), noDownload) {
			say(string(l.m), "the download of its image failed, trying again")
		} else if !strings.Contains(err.Error(), "Could not set up host forwarding rule") {
			return err
		}
		instance = []string{string(l.m)} // Lima has it by now
	}
}

func (l lima) discard() error {
	if !l.running() {
		return nil
	}
	if q, err := l.m.qmp(); err == nil {
		_ = q.do("quit", nil) // QEMU can close the socket before it answers
		q.conn.Close()
	}
	return l.run("stop", "--force", string(l.m))
}

// tell gives QEMU one command.
func (m machine) tell(command string) error {
	q, err := m.qmp()
	if err != nil {
		return err
	}
	defer q.conn.Close()
	return q.do(command, nil)
}

func (l lima) delete() error { return l.run("delete", "--force", string(l.m)) }

func (l lima) tags() ([]string, error) {
	m := l.m
	if _, err := os.Stat(filepath.Join(m.dir(), "disk")); errors.Is(err, fs.ErrNotExist) {
		return nil, nil // the download of its image failed
	}
	out, err := limaPrints("snapshot", "list", string(m), "--quiet")
	if err != nil {
		return nil, fmt.Errorf("%s: cannot read its saved states: %w", m, err)
	}
	return strings.Fields(out), nil
}

// create makes the machine from a config. It also downloads its image.
func (l lima) create(stop context.Context, how plan) error {
	f, err := os.CreateTemp("", "niwa-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(how.config)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return l.firstBoot(stop, how.options, how.limit, f.Name())
}

func (l lima) start() error { return l.boot(l.m.guest().screenOptions(), "5m", string(l.m)) }

func (l lima) shutDown() error { return l.run("stop", string(l.m)) }

// save keeps the machine as it is now. On a Mac, QEMU 11.2 leaves the firmware's flash chip
// writable after a save, and the machine then hangs when it changes a firmware setting. So
// it goes on only after a load.
func (l lima) save(tag string) error {
	on := l.running()
	if on {
		// QEMU forgets a graphics command that it gets just before a save, and the desktop
		// then waits for it forever. While the machine stands still, QEMU finishes them.
		if err := l.m.tell("stop"); err != nil {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
	err := l.run("snapshot", "create", string(l.m), "--tag", tag)
	if err != nil && on {
		err = errors.Join(err, l.m.tell("cont"))
	}
	if err != nil {
		return err
	}
	return l.discard()
}

func (l lima) load(tag string) error {
	if l.running() {
		l.m.guest().leaving()
		if err := l.restore(tag); err != nil {
			return err
		}
		return l.m.tell("cont") // a save or a copy that was cut off leaves it paused
	}
	// The disk lost power when the machine stopped. Loading the state needs no
	// boot from it, and is faster.
	started := make(chan struct{})
	go l.m.guest().loading(started)
	defer close(started)
	return l.boot(l.m.guest().screenOptions()+" -loadvm "+quote(tag), "2m", string(l.m))
}

func (l lima) restore(tag string) error { return l.run("snapshot", "apply", string(l.m), "--tag", tag) }

func (l lima) drop(tag string) error { return l.run("snapshot", "delete", string(l.m), "--tag", tag) }

// status names every machine that exists, and whether it runs.
func status() (names []machine, state map[machine]string, err error) {
	names, state, err = limaStatus()
	if err != nil {
		return nil, nil, err
	}
	dirs, err := os.ReadDir(macs())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	for _, d := range dirs {
		m := machine(d.Name())
		if !m.exists() {
			continue
		}
		names = append(names, m)
		if state[m] = "Stopped"; m.running() {
			state[m] = "Running"
		}
	}
	return names, state, nil
}

func limaStatus() (names []machine, state map[machine]string, err error) {
	if _, err := os.Stat(filepath.Join(home(), "lima")); errors.Is(err, fs.ErrNotExist) {
		return nil, map[machine]string{}, nil
	}
	out, err := limaPrints("list", "--format", "{{.Name}}\t{{.Status}}")
	if err != nil {
		return nil, nil, fmt.Errorf("cannot list the machines: %w", err)
	}
	state = map[machine]string{}
	for line := range strings.Lines(out) {
		name, s, _ := strings.Cut(strings.TrimSpace(line), "\t")
		names = append(names, machine(name))
		state[machine(name)] = s
	}
	return names, state, nil
}
