package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed machines
var recipes embed.FS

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

// kind is the name of the recipe. A copy of a machine keeps that name in a file.
func (m machine) kind() string {
	if b, err := os.ReadFile(m.origin()); err == nil {
		return string(b)
	}
	return string(m)
}

func (m machine) origin() string { return filepath.Join(m.dir(), "niwa-copy-of") }

// rebuild says how to build the machine again.
func (m machine) rebuild() string {
	if dir, name := m.owner(); dir != "" { // the next niwa up or check copies it again
		return fmt.Sprintf("niwa create --again %s", name)
	}
	if k := m.kind(); k != string(m) {
		return fmt.Sprintf("niwa delete %s, then niwa copy %s %s", m, k, m)
	}
	return fmt.Sprintf("niwa create --again %s", m)
}

// arch is what QEMU and Lima call the processor of this computer. A machine has the
// same one, because everything else is slow.
var arch = map[string]string{"arm64": "aarch64", "amd64": "x86_64"}[runtime.GOARCH]

var qemuProgram = "qemu-system-" + arch

func (m machine) exists() bool {
	_, err := os.Stat(filepath.Join(m.dir(), "lima.yaml"))
	return err == nil
}

const docs = "https://github.com/y3owk1n/niwa/blob/main/docs/"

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

// known returns an error for a name that no machine has.
func (m machine) known() error {
	if m.exists() {
		return nil
	}
	_, err := m.recipe()
	return err
}

// on returns an error that says what to do, unless the machine runs.
func (m machine) on() error {
	if !m.exists() {
		if err := m.known(); err != nil {
			return err
		}
		return fmt.Errorf("%s is not built yet, run: niwa create %s", m, m)
	}
	b, _ := os.ReadFile(filepath.Join(m.dir(), "qemu.pid"))
	if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err != nil || syscall.Kill(pid, 0) != nil {
		return fmt.Errorf("%s is off, run: niwa start %s", m, m)
	}
	return nil
}

// built reports whether create got to its end. When it did not, there is no saved
// state to start from.
func (m machine) built() (bool, error) {
	if !m.exists() {
		return false, nil
	}
	tags, err := m.tags()
	return slices.Contains(tags, "base"), err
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

// firstBoot also downloads the image. It changes to Fedora's main server when a mirror is
// so slow that the download would take hours.
func (m machine) firstBoot(stop context.Context, options, limit, config string) error {
	slow, leave := context.WithCancel(stop)
	defer leave()
	done := make(chan struct{})
	go m.watchMirror(done, leave)
	err := m.bootUntil(slow, options, limit, "--name", string(m), config)
	close(done)
	if slow.Err() == nil || stop.Err() != nil {
		return err
	}
	file := filepath.Join(m.dir(), "lima.yaml")
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if err := os.WriteFile(file, bytes.ReplaceAll(b, []byte(fedoraMirrors), []byte(fedoraMain)), 0o644); err != nil {
		return err
	}
	return m.boot(options, limit, string(m))
}

const (
	fedoraMirrors = "https://download.fedoraproject.org/" // sends you on to a mirror near you
	fedoraMain    = "https://dl.fedoraproject.org/"
	slowMirror    = 1e6 // bytes in a second, which is ten minutes for an image
)

// watchMirror calls leave when Fedora's main server is much faster than the mirror that
// Lima downloads from. A slow connection makes both slow, and it then stays.
func (m machine) watchMirror(done <-chan struct{}, leave func()) {
	every := 15 * time.Second
	for last := int64(0); ; {
		select {
		case <-done:
			return
		case <-time.After(every):
		}
		image, now := m.download()
		if image != "" && !strings.HasPrefix(image, fedoraMirrors) {
			return
		}
		speed := float64(now-last) / every.Seconds()
		known := last > 0 && now >= last
		if last = now; !known || speed >= slowMirror {
			continue
		}
		other := speedOf(fedoraMain + strings.TrimPrefix(image, fedoraMirrors))
		if again, _ := m.download(); again == image && other > 3*speed {
			say(string(m), "slow mirror (%.1f MB/s), changing to Fedora's main server", speed/1e6)
			leave()
			return
		}
		last, every = 0, 2*every // the measurement takes from the download too
	}
}

// speedOf is how many bytes a second a server sends.
func speedOf(address string) float64 {
	stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ask, err := http.NewRequestWithContext(stop, http.MethodGet, address, nil)
	if err != nil {
		return 0
	}
	start := time.Now()
	answer, err := http.DefaultClient.Do(ask)
	if err != nil {
		return 0
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		return 0
	}
	n, _ := io.Copy(io.Discard, answer.Body)
	return float64(n) / time.Since(start).Seconds()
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

type recipe struct {
	image   string
	parts   []string
	desktop bool
	script  string
}

// ownRecipes is the folder that niwa.toml names under recipes, if any.
func ownRecipes() (string, error) {
	t, err := loadTool()
	if errors.Is(err, errNoTool) || err == nil && t.Recipes == "" {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(t.dir, t.Recipes), nil
}

// readRecipe reads a recipe or a part, from niwa or from the tool. All tools
// share their machines, so a tool cannot replace one of niwa's.
func readRecipe(name string) ([]byte, error) {
	b, err := recipes.ReadFile("machines/" + name)
	dir, ownErr := ownRecipes()
	if ownErr != nil || dir == "" {
		return b, errors.Join(err, ownErr)
	}
	own, ownErr := os.ReadFile(filepath.Join(dir, name))
	if err == nil && ownErr == nil {
		return nil, fmt.Errorf("%s has the name of one that niwa has, rename it", filepath.Join(dir, name))
	}
	if err == nil {
		return b, nil
	}
	return own, ownErr
}

// imageAMD64 is the header of the image for x86-64, where the other one does not fit.
const imageAMD64 = "image-amd64"

// header reads a comment such as "# image: fedora-44".
func header(script, name string) string {
	if f := regexp.MustCompile(`(?m)^# ` + name + `: (.*)$`).FindStringSubmatch(script); f != nil {
		return f[1]
	}
	return ""
}

func (m machine) recipe() (r recipe, err error) {
	file := m.kind() + ".sh"
	if m.windows() {
		file = m.kind() + ".ps1"
	}
	b, err := readRecipe(file)
	if errors.Is(err, fs.ErrNotExist) {
		names, _ := completeMachines()
		if near := closest(string(m), names); near != "" {
			return r, fmt.Errorf("no machine named %s, did you mean %s?", m, near)
		}
		return r, fmt.Errorf("no machine named %s, see: niwa machines", m)
	}
	if err != nil {
		return r, err
	}
	r.script = string(b)
	r.image = header(r.script, "image")
	if other := header(r.script, imageAMD64); other != "" && runtime.GOARCH == "amd64" {
		r.image = other
	} else if other != "" { // it makes no difference here, so its change needs no new build
		r.script = strings.Replace(r.script, "# "+imageAMD64+": "+other+"\n", "", 1)
	}
	r.parts, r.desktop = strings.Fields(header(r.script, "parts")), header(r.script, "desktop") == "yes"
	return r, nil
}

// memory is what the machine takes, in GB. The templates say the same.
func (m machine) memory() int {
	if m.windows() {
		return 8
	}
	return 4
}

const template = `%s
vmType: qemu
plain: true
cpus: 4
memory: 4GiB
disk: 32GiB
user: {name: lab, home: /home/lab}
video: {display: none}
`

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

func (m machine) busy(what string) (w *wait, done func()) {
	return busy(string(m), string(m)+": "+what)
}

// progress says that a step of a build runs, and how fast it downloads. A slow server can
// take many minutes. Without a terminal it says so after 30 seconds, and then every minute.
func (m machine) progress(number, step string) (stop func()) {
	if !toErr.live {
		say(string(m), "%s %s", number, step)
	}
	w, end := m.busy(number + " " + step)
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(3 * time.Second)
		defer tick.Stop()
		start := time.Now()
		due := start.Add(30 * time.Second)
		got, up := m.received()
		speed := rate{bytes: got, at: start}
		image, size := "", int64(0)
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			address, got := m.download()
			if address != image { // it starts, ends, or changes to another server
				what := step
				if image = address; image != "" {
					what, size = "downloading its image", sizeOf(image)
					if m.windows() {
						what = "downloading its drivers"
					}
				}
				if w.is(string(m) + ": " + number + " " + what); !toErr.live {
					say(string(m), "%s %s", number, what)
				}
				speed, due = rate{bytes: got, at: time.Now()}, time.Now().Add(30*time.Second)
				continue
			}
			if !toErr.live && time.Now().Before(due) {
				continue
			}
			note := ""
			if image != "" {
				note = amount(got, size, speed.of(got))
			} else if up {
				if got, ok := m.received(); ok && speed.of(got) > 1e5 { // else it does not download now
					note = fmt.Sprintf("%.1f MB/s", speed.speed/1e6)
				}
			}
			if w.says(note); toErr.live {
				continue
			}
			if due = time.Now().Add(time.Minute); image != "" {
				say(string(m), "downloaded %s", note)
				continue
			}
			if note != "" {
				note = ", " + note
			}
			say(string(m), "still %s after %s%s", step, elapsed(time.Since(start)), note)
		}
	}()
	return func() { close(done); end() }
}

// A rate is how many bytes come in a second. A server sends unevenly, so the last seconds
// count only a part.
type rate struct {
	bytes int64
	at    time.Time
	speed float64
}

func (r *rate) of(bytes int64) float64 {
	now := float64(max(0, bytes-r.bytes)) / time.Since(r.at).Seconds()
	if r.speed > 0 {
		now = 0.7*r.speed + 0.3*now
	}
	*r = rate{bytes, time.Now(), now}
	return now
}

// amount says how much of a download is done. A server can hide its size, which is then 0.
func amount(got, size int64, speed float64) string {
	text := fmt.Sprintf("%.0f MB, %.1f MB/s", float64(got)/1e6, speed/1e6)
	if size <= 0 {
		return text
	}
	text = fmt.Sprintf("%.0f of %.0f MB, %.1f MB/s", float64(got)/1e6, float64(size)/1e6, speed/1e6)
	if speed > 0 {
		left := time.Duration(float64(size-got) / speed * float64(time.Second))
		if text += ", "; left > 2*time.Minute {
			text += fmt.Sprintf("%.0fm left", left.Minutes())
		} else {
			text += fmt.Sprintf("%s left", max(left.Round(10*time.Second), 10*time.Second))
		}
	}
	return text
}

// sizeOf asks a server for the size of a file.
func sizeOf(address string) int64 {
	stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ask, err := http.NewRequestWithContext(stop, http.MethodHead, address, nil)
	if err != nil {
		return 0
	}
	answer, err := http.DefaultClient.Do(ask)
	if err != nil {
		return 0
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		return 0
	}
	return answer.ContentLength
}

// limaDownloads is the folder where Lima keeps the images that it downloads.
func limaDownloads() (string, error) {
	dir, err := os.UserCacheDir()
	return filepath.Join(dir, "lima", "download"), err
}

// download is what Lima downloads for the machine right now, and how many bytes it has.
func (m machine) download() (address string, got int64) {
	dir, err := limaDownloads()
	if err != nil {
		return "", 0
	}
	config, err := os.ReadFile(filepath.Join(m.dir(), "lima.yaml"))
	if err != nil {
		return "", 0
	}
	newest := time.Now().Add(-time.Minute) // an older one broke off
	parts, _ := filepath.Glob(filepath.Join(dir, "*", "*", "data.*"))
	for _, p := range parts {
		from, _ := os.ReadFile(filepath.Join(filepath.Dir(p), "url"))
		if i, err := os.Stat(p); err == nil && i.ModTime().After(newest) && len(from) > 0 && bytes.Contains(config, from) {
			address, got, newest = string(from), i.Size(), i.ModTime()
		}
	}
	return address, got
}

// received is how many bytes reached the network card of a Linux machine.
func (m machine) received() (total int64, ok bool) {
	if m.windows() || !m.exists() {
		return 0, false
	}
	var out bytes.Buffer
	if err := m.ssh("cat /sys/class/net/e*/statistics/rx_bytes", nil, &out, io.Discard); err != nil {
		return 0, false
	}
	for _, card := range strings.Fields(out.String()) {
		n, err := strconv.ParseInt(card, 10, 64)
		if err != nil {
			return 0, false
		}
		total += n
	}
	return total, true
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

// ready makes sure that the machine has a saved state that loads here. One from another
// QEMU or processor does not. The built disk then boots and is saved again, which is
// much faster than a build.
func (m machine) ready() error {
	var tags []string
	if m.exists() {
		var err error
		if tags, err = m.tags(); err != nil {
			return err
		}
	}
	saved := slices.Contains(tags, "base")
	if !slices.Contains(tags, "built") { // an older niwa did not keep it
		if saved {
			return nil
		}
		return m.create(false)
	}
	b, _ := os.ReadFile(m.signature()) // a build that was cut off has none
	was := append(strings.Split(string(b), "\n"), "", "", "")
	qemu, err := qemuVersion()
	if err != nil || saved && was[1] == qemu && was[2] == processor() && was[3] == m.finished() {
		return err
	}
	say(string(m), "niwa or QEMU changed since it was saved, so it is saved again")
	r, err := m.recipe()
	if err != nil {
		return err
	}
	if err := m.discard(); err != nil {
		return err
	}
	for _, t := range tags {
		if t != "built" {
			if err := m.lima("snapshot", "delete", string(m), "--tag", t); err != nil {
				return err
			}
		}
	}
	if err := m.lima("snapshot", "apply", string(m), "--tag", "built"); err != nil {
		return err
	}
	if err := m.finish(r, ""); err != nil {
		return err
	}
	return m.sign(was[0]) // its script can have changed since the build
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

// begin makes sure that the machine is there and runs. A stopped one starts
// from its saved state, and a running one stays as it is.
func (m machine) begin() error {
	if err := m.ready(); err != nil {
		return err
	}
	if m.running() {
		return nil
	}
	return m.reset("base")
}

var copyName = regexp.MustCompile(`^[A-Za-z0-9]+([._-][A-Za-z0-9]+)*$`)

// copy makes a second machine from this one and its saved states.
func (m machine) copy(to machine, owner string) error {
	if to.exists() {
		return fmt.Errorf("%s exists, delete it with: niwa delete %s", to, to)
	}
	if _, err := to.recipe(); err == nil || !copyName.MatchString(string(to)) {
		return fmt.Errorf("%s cannot be the name of a copy, use one such as %s-2", to, m)
	}
	for _, one := range []machine{m, to} {
		unlock, err := one.lock()
		if err != nil {
			return err
		}
		defer unlock()
	}
	if done, err := m.built(); err != nil {
		return err
	} else if !done {
		return fmt.Errorf("%s is not built yet, run: niwa create %s", m, m)
	}
	var q *qmp
	if m.running() {
		var err error
		if q, err = m.qmp(); err != nil {
			return err
		}
		defer q.conn.Close()
	}
	return m.clone(to, owner, q, shareSpace)
}

// clone copies the files of the machine, for the project that owner names, if any. One
// that runs has a connection to its QEMU.
func (m machine) clone(to machine, owner string, q *qmp, share string) (err error) {
	if q != nil { // while it stands still, all that it saved is on the disk
		if err := q.do("stop", nil); err != nil {
			return err
		}
		defer func() { err = errors.Join(err, q.do("cont", nil)) }()
	}
	if err := errors.Join(os.RemoveAll(to.dir()), os.Mkdir(to.dir(), 0o700)); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(to.dir()))
		}
	}()
	if err := os.WriteFile(to.origin(), []byte(m.kind()), 0o644); err != nil {
		return err
	}
	if owner != "" {
		if err := os.WriteFile(to.ownerFile(), []byte(owner), 0o644); err != nil {
			return err
		}
	}
	files, err := os.ReadDir(m.dir())
	if err != nil {
		return err
	}
	for _, f := range files {
		if ext := filepath.Ext(f.Name()); !f.Type().IsRegular() || ext == ".pid" || ext == ".log" || f.Name() == "niwa-owner" {
			continue
		}
		c := exec.Command("cp", share, filepath.Join(m.dir(), f.Name()), to.dir())
		if out, err := c.CombinedOutput(); err != nil {
			return fmt.Errorf("copy %s: %w\n%s", m, err, out)
		}
	}
	return nil
}

func (m machine) delete() error { return m.lima("delete", "--force", string(m)) }

// save keeps the machine as it is now, and restarts QEMU. On a Mac, QEMU 11.2
// leaves the firmware's flash chip writable after a save, and the machine then
// hangs when it changes a firmware setting.
func (m machine) save(tag string) error {
	// QEMU forgets a graphics command that it gets just before a save, and the desktop
	// then waits for it forever. While the machine stands still, QEMU finishes them.
	if err := m.tell("stop"); err != nil {
		return err
	}
	time.Sleep(100 * time.Millisecond)
	if err := m.lima("snapshot", "create", string(m), "--tag", tag); err != nil {
		return errors.Join(err, m.tell("cont"))
	}
	if err := m.discard(); err != nil {
		return err
	}
	return m.reset(tag)
}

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
	for _, f := range []string{m.lockFile(), filepath.Join(m.dir(), "qemu.pid")} {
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

// reset puts the machine back to a saved state, and its clock to now.
func (m machine) reset(tag string) error {
	var err error
	if m.running() {
		if m.windows() {
			m.closeDesktop()
		}
		if err = m.lima("snapshot", "apply", string(m), "--tag", tag); err == nil {
			err = m.tell("cont") // a save or a copy that was cut off leaves it paused
		}
	} else {
		// The disk lost power when the machine stopped. Loading the state needs no
		// boot from it, and is faster.
		started := make(chan struct{})
		if !m.windows() {
			go m.markBooted(started)
		}
		err = m.boot(m.screenOptions()+" -loadvm "+quote(tag), "2m", string(m))
		close(started)
	}
	if err != nil && notLoaded.MatchString(err.Error()) {
		return fmt.Errorf("%w\nthe saved state of %s does not load, build it again with: %s", err, m, m.rebuild())
	}
	if err != nil {
		return err
	}
	clock := fmt.Sprintf("sudo date -s @%d", time.Now().Unix())
	if tag == "base" { // the new time would set off the system's own jobs, such as apt update, after each reset
		clock = "sudo systemctl stop '*.timer'; " + clock
	}
	if m.windows() {
		clock = time.Now().UTC().Format("date 01-02-2006 && time 15:04:05")
	}
	if err := m.waitFor(20*time.Second, clock); err != nil {
		return fmt.Errorf("%s does not answer after its reset (%w), look with: niwa shot %s", m, err, m)
	}
	return nil
}

// notLoaded finds what QEMU says about a saved state that it cannot load.
var notLoaded = regexp.MustCompile(`(?i)snapshot|vm state|savevm|section footer`)

var bootID = regexp.MustCompile(`instance-id: (iid-[0-9]+)`)

// markBooted tells Lima that a loaded machine is up. Lima gives each start a new
// id and waits until the machine's boot writes it to a file, but a saved state
// has the id of an older start. It repeats, because Lima writes the id and the
// SSH port at some point after the start.
func (m machine) markBooted(started <-chan struct{}) {
	for {
		if b, err := os.ReadFile(filepath.Join(m.dir(), "cidata.iso")); err == nil {
			if id := bootID.FindSubmatch(b); id != nil {
				_ = m.ssh("echo "+string(id[1])+" | sudo tee /run/lima-boot-done", nil, io.Discard, io.Discard)
			}
		}
		select {
		case <-started:
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
}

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

// recipeFiles lists the recipes of niwa, then those of the tool.
func recipeFiles() ([]string, error) {
	files, err := fs.Glob(recipes, "machines/*.*")
	if err != nil {
		return nil, err
	}
	dir, err := ownRecipes()
	if err != nil || dir == "" {
		return files, err
	}
	own, err := filepath.Glob(filepath.Join(dir, "*.sh"))
	return append(files, own...), err
}

func recipeName(file string) string {
	return strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
}

func listRecipes(asJSON bool) error {
	files, err := recipeFiles()
	if err != nil {
		return err
	}
	type recipe struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Desktop     bool   `json:"desktop"`
	}
	all := make([]recipe, 0, len(files))
	for _, f := range files {
		b, err := readRecipe(filepath.Base(f))
		if err != nil {
			return err
		}
		first, _, _ := strings.Cut(string(b), "\n")
		all = append(all, recipe{recipeName(f), strings.TrimPrefix(first, "# "), header(string(b), "desktop") == "yes"})
	}
	if asJSON {
		return printJSON(all)
	}
	for _, r := range all {
		fmt.Printf("%s %s\n", toOut.paint(bold, fmt.Sprintf("%-16s", r.Name)), r.Description)
	}
	return nil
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

func listMachines(asJSON bool) error {
	names, state, err := status()
	if err != nil {
		return err
	}
	list := make([]listed, 0, len(names))
	old := 0
	for _, m := range names {
		l := listed{Name: string(m), State: state[m], Bytes: diskUse(m.dir()), Note: m.outdated()}
		if done, err := m.built(); err == nil && !done {
			l.Note = "its build did not finish"
			if unlock, err := m.tryLock(); err == nil {
				unlock()
			} else if errors.Is(err, errBusy) {
				l.Note, l.Building = "another niwa builds it", true
			}
		}
		if l.Note != "" && !l.Building {
			l.Fix = m.rebuild()
			if m.kind() == string(m) {
				old++
			}
		}
		if k := m.kind(); k != string(m) {
			l.CopyOf = k
		}
		if dir, name := m.owner(); dir != "" {
			l.CopyOf, l.Project = name, dir
		}
		list = append(list, l)
	}
	if asJSON {
		return printJSON(list)
	}
	if len(list) == 0 {
		say("", "no machine is built yet, build one with: niwa create fedora")
	}
	wide := columns(names)
	if toOut.live && len(list) > 0 {
		fmt.Println(toOut.paint(dim, fmt.Sprintf("%-*s %-8s %8s", wide, "NAME", "STATE", "DISK")))
	}
	for _, l := range list {
		fmt.Println(l.line(wide))
	}
	if old > 1 {
		say("", "build all of these again with: niwa create --outdated")
	}
	return nil
}

// A listed machine is what niwa list --json prints for each one.
type listed struct {
	Name     string `json:"name"`
	State    string `json:"state"` // Running or Stopped
	Bytes    int64  `json:"bytes"`
	CopyOf   string `json:"copy_of,omitempty"`
	Project  string `json:"project,omitempty"` // the folder that the copy is for
	Building bool   `json:"building,omitempty"`
	Note     string `json:"note,omitempty"`
	Fix      string `json:"fix,omitempty"` // a command
}

func (l listed) line(wide int) string {
	copied, note := "", ""
	if l.CopyOf != "" {
		copied = "  copy of " + l.CopyOf
	}
	if l.Project != "" {
		copied += " for " + l.Project
	}
	if l.Note != "" {
		note = "  " + l.Note
	}
	if l.Fix != "" {
		note += ", run: " + l.Fix
	}
	colour := dim
	if l.State == "Running" {
		colour = green
	}
	return fmt.Sprintf("%s %s %5.1f GB%s%s", toOut.paint(bold, fmt.Sprintf("%-*s", wide, l.Name)),
		toOut.paint(colour, fmt.Sprintf("%-8s", l.State)), float64(l.Bytes)/1e9, toOut.paint(dim, copied), toOut.paint(yellow, note))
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

// downAll stops every machine that runs, except those that a niwa works on.
func downAll() error {
	names, state, err := status()
	for _, m := range names {
		if state[m] != "Running" {
			continue
		}
		unlock, busy := m.tryLock()
		if errors.Is(busy, errBusy) {
			fmt.Printf("%s stays on, another niwa uses it\n", m)
			continue
		}
		if busy != nil {
			err = errors.Join(err, busy)
			continue
		}
		err = errors.Join(err, m.discard())
		unlock()
	}
	return err
}

func tail(b []byte, n int) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}
