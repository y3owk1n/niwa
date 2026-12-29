package main

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

//go:embed machines
var recipes embed.FS

//go:embed setup.sh
var setupScript string

// A machine is a Lima VM built from the recipe of the same name.
type machine string

func home() string {
	if h := os.Getenv("NIWA_HOME"); h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".niwa")
}

func (m machine) dir() string { return filepath.Join(home(), "lima", string(m)) }

func (m machine) exists() bool {
	_, err := os.Stat(filepath.Join(m.dir(), "lima.yaml"))
	return err == nil
}

// setup fetches Lima and QEMU on a Mac. Elsewhere they come from PATH.
func setup() error {
	if runtime.GOOS != "darwin" {
		_, err := exec.LookPath("limactl")
		return err
	}
	c := exec.Command("bash", "-c", setupScript, "setup", filepath.Join(home(), "tools"))
	c.Stdout, c.Stderr = os.Stderr, os.Stderr
	return c.Run()
}

func limactl(args ...string) *exec.Cmd {
	tools := filepath.Join(home(), "tools", "bin")
	bin := filepath.Join(tools, "limactl")
	if _, err := os.Stat(bin); err != nil {
		bin = "limactl"
	}
	c := exec.Command(bin, args...)
	c.Env = append(os.Environ(), "LIMA_HOME="+filepath.Join(home(), "lima"), "PATH="+tools+":"+os.Getenv("PATH"))
	return c
}

// lima runs limactl quietly, and shows what it said when it fails.
func (m machine) lima(args ...string) error {
	out, err := limactl(append([]string{"--tty=false"}, args...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("limactl %s: %w\n%s", strings.Join(args, " "), err, tail(out, 15))
	}
	return nil
}

func (m machine) running() bool {
	out, _ := limactl("list", "--format", "{{.Status}}", string(m)).Output()
	return strings.TrimSpace(string(out)) == "Running"
}

func (m machine) start() error {
	if m.running() {
		return nil
	}
	return m.lima("start", "--timeout", "5m", string(m))
}

// discard stops the machine at once. Only saved states are kept, and a desktop
// can ignore the power button.
func (m machine) discard() error {
	if !m.running() {
		return nil
	}
	if q, err := m.qmp(); err == nil {
		q.do("quit", nil)
		q.conn.Close()
	}
	return m.lima("stop", "--force", string(m))
}

type recipe struct {
	image   string
	parts   []string
	desktop bool
	script  string
}

func (m machine) recipe() (r recipe, err error) {
	b, err := recipes.ReadFile("machines/" + string(m) + ".sh")
	if err != nil {
		return r, fmt.Errorf("no machine named %s, see: niwa machines", m)
	}
	r.script = string(b)
	header := func(name string) string {
		if f := regexp.MustCompile(`(?m)^# ` + name + `: (.*)$`).FindStringSubmatch(r.script); f != nil {
			return f[1]
		}
		return ""
	}
	r.image, r.parts, r.desktop = header("image"), strings.Fields(header("parts")), header("desktop") == "yes"
	return r, nil
}

const template = `%s
vmType: qemu
plain: true
cpus: 4
memory: 4GiB
disk: 32GiB
user: {name: lab, home: /home/lab}
video: {display: vnc}
`

// create builds the machine once and saves it, booted, as "base".
func (m machine) create() error {
	r, err := m.recipe()
	if err != nil {
		return err
	}
	if m.exists() {
		return fmt.Errorf("%s exists, remove it with: niwa delete %s", m, m)
	}
	image := "base: template:_images/" + r.image
	if strings.Contains(r.image, "://") {
		image = "images: [{location: " + r.image + "}]"
	}
	f, err := os.CreateTemp("", "niwa-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	fmt.Fprintf(f, template, image)
	f.Close()
	fmt.Fprintf(os.Stderr, "%s: starting %s\n", m, r.image)
	if err := m.lima("start", "--timeout", "10m", "--name", string(m), f.Name()); err != nil {
		return err
	}
	for _, p := range append(slices.Clone(r.parts), "") {
		name, script := string(m), r.script
		if p != "" {
			b, err := recipes.ReadFile("machines/parts/" + p + ".sh")
			if err != nil {
				return err
			}
			name, script = p, string(b)
		}
		fmt.Fprintf(os.Stderr, "%s: setting up %s\n", m, name)
		var log bytes.Buffer
		root := "sudo env NIWA_DEBIAN_MIRROR=" + quote(os.Getenv("NIWA_DEBIAN_MIRROR")) + " bash -eu"
		if err := m.ssh(root, strings.NewReader(script), &log, &log); err != nil {
			return fmt.Errorf("%s failed in %s: %w\n%s", m, name, err, tail(log.Bytes(), 20))
		}
	}
	if err := m.lima("stop", string(m)); err != nil {
		return err
	}
	if err := m.start(); err != nil {
		return err
	}
	if r.desktop {
		if err := m.waitFor(90*time.Second, "test -s /tmp/session.env"); err != nil {
			return fmt.Errorf("the desktop never came up, look with: niwa shot %s", m)
		}
		time.Sleep(2 * time.Second)
	}
	return m.save("base")
}

func (m machine) save(tag string) error {
	return m.lima("snapshot", "create", string(m), "--tag", tag)
}

// lock keeps other niwa processes off the machine until unlock is called. A
// check's own commands do not take it.
func (m machine) lock() (unlock func(), err error) {
	dir := filepath.Join(home(), "locks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, string(m)), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		fmt.Fprintf(os.Stderr, "%s: waiting for another niwa to finish with it\n", m)
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
			return nil, err
		}
	}
	return func() { f.Close() }, nil
}

// tags names the saved states.
func (m machine) tags() []string {
	out, _ := limactl("snapshot", "list", string(m), "--quiet").Output()
	return strings.Fields(string(out))
}

// reset puts the machine back to a saved state, and its clock to now.
func (m machine) reset(tag string) error {
	if err := m.start(); err != nil {
		return err
	}
	if err := m.lima("snapshot", "apply", string(m), "--tag", tag); err != nil {
		return err
	}
	return m.waitFor(20*time.Second, fmt.Sprintf("sudo date -s @%d", time.Now().Unix()))
}

func (m machine) waitFor(limit time.Duration, script string) error {
	end := time.Now().Add(limit)
	for {
		err := m.ssh(script, nil, io.Discard, io.Discard)
		if err == nil || time.Now().After(end) {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (m machine) sshArgs(more ...string) []string {
	return append([]string{"-F", filepath.Join(m.dir(), "ssh.config"), "-o", "ConnectTimeout=5"}, append(more, "lima-"+string(m))...)
}

func (m machine) ssh(script string, in io.Reader, out, errs io.Writer) error {
	if !m.exists() {
		return fmt.Errorf("%s is not built yet, run: niwa create %s", m, m)
	}
	c := exec.Command("ssh", append(m.sshArgs(), script)...)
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

func (m machine) shell() error {
	c := exec.Command("ssh", append(m.sshArgs("-t"), session+"exec bash")...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

func (m machine) shot(file string) error {
	if filepath.Ext(file) != ".png" {
		return errors.New("a screenshot's name ends in .png")
	}
	return m.lima("screenshot", string(m), "--output", file)
}

// size is the screen's size in pixels, which is what click counts in.
func (m machine) size() (w, h int, err error) {
	dir, err := os.MkdirTemp("", "niwa")
	if err != nil {
		return 0, 0, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "shot.png")
	if err := m.shot(file); err != nil {
		return 0, 0, err
	}
	f, err := os.Open(file)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	c, err := png.DecodeConfig(f)
	return c.Width, c.Height, err
}

func listRecipes() error {
	files, err := fs.Glob(recipes, "machines/*.sh")
	for _, f := range files {
		b, _ := recipes.ReadFile(f)
		first, _, _ := strings.Cut(string(b), "\n")
		fmt.Printf("%-10s %s\n", strings.TrimSuffix(filepath.Base(f), ".sh"), strings.TrimPrefix(first, "# "))
	}
	return err
}

func listMachines() error {
	c := limactl("list", "--format", "{{.Name}}\t{{.Status}}")
	c.Stdout = os.Stdout
	return c.Run()
}

func tail(b []byte, n int) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}
