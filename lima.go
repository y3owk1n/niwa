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

// lima runs limactl quietly, and shows what it said when it fails.
func (m machine) lima(args ...string) error { return m.limaQEMU("", args...) }

// limaQEMU also gives QEMU more options, for the commands that start it.
func (m machine) limaQEMU(options string, args ...string) error {
	return m.limaUntil(context.Background(), options, args...)
}

func (m machine) limaUntil(stop context.Context, options string, args ...string) error {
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
		if said := m.qemuSaid(); said != "" && strings.HasPrefix(why, "exiting, status=") { // only Lima's own state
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
			text = fmt.Sprintf("could not download %s: %s\ncheck your connection, then try again", d[1], d[2])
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
func (m machine) qemuSaid() string {
	var lines []string
	for range 20 {
		b, _ := os.ReadFile(filepath.Join(m.dir(), "ha.stderr.log"))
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

func (m machine) running() bool {
	out, _ := limactl(context.Background(), "list", "--format", "{{.Status}}", string(m)).Output()
	return strings.TrimSpace(string(out)) == "Running"
}

func (m machine) start() error {
	if m.running() {
		return nil
	}
	return m.boot(m.screenOptions(), "5m", string(m))
}

// boot starts what Lima calls instance, which is the name or a config to create it from.
// Lima chooses a free port for SSH, and another program can take it before QEMU does.
// A second start gets a new port.
func (m machine) boot(options, limit string, instance ...string) error {
	return m.bootUntil(context.Background(), options, limit, instance...)
}

func (m machine) bootUntil(stop context.Context, options, limit string, instance ...string) error {
	err := m.limaUntil(stop, options, append([]string{"start", "--timeout", limit}, instance...)...)
	if err != nil && strings.Contains(err.Error(), "Could not set up host forwarding rule") {
		err = m.limaQEMU(options, "start", "--timeout", limit, string(m))
	}
	return err
}

// linuxScreen replaces Lima's own graphics card, which has no id and one output.
const linuxScreen = "-display vnc=127.0.0.1:0,to=99,password=on -device virtio-gpu-pci,id=gpu0,max_outputs=2 -device virtio-keyboard-pci -device virtio-tablet-pci"

func (m machine) screenOptions() string {
	if m.windows() {
		return windowsScreen + windowsMouse
	}
	return linuxScreen
}

// discard stops the machine at once. Only saved states are kept, and a desktop
// can ignore the power button.
func (m machine) discard() error {
	if !m.running() {
		return nil
	}
	if q, err := m.qmp(); err == nil {
		_ = q.do("quit", nil) // QEMU can close the socket before it answers
		q.conn.Close()
	}
	return m.lima("stop", "--force", string(m))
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

func (m machine) delete() error { return m.lima("delete", "--force", string(m)) }

// tags names the saved states.
func (m machine) tags() ([]string, error) {
	if _, err := os.Stat(filepath.Join(m.dir(), "disk")); errors.Is(err, fs.ErrNotExist) {
		return nil, nil // the download of its image failed
	}
	out, err := limaPrints("snapshot", "list", string(m), "--quiet")
	if err != nil {
		return nil, fmt.Errorf("%s: cannot read its saved states: %w", m, err)
	}
	return strings.Fields(out), nil
}

// status names every machine that exists, and whether it runs.
func status() (names []machine, state map[machine]string, err error) {
	if _, err := os.Stat(filepath.Join(home(), "lima")); errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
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
