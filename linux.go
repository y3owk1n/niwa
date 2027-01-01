package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// linux is the guest of a machine that runs Linux, with any desktop or none.
type linux struct{ m machine }

func (l linux) recipeFile() string { return l.m.kind() + ".sh" }

func (l linux) memory() int { return 4 }

func (l linux) finished() string { return "2" }

// linuxScreen replaces Lima's own graphics card, which has no id and one output.
const linuxScreen = "-display vnc=127.0.0.1:0,to=99,password=on -device virtio-gpu-pci,id=gpu0,max_outputs=2 -device virtio-keyboard-pci -device virtio-tablet-pci"

func (l linux) screenOptions() string { return linuxScreen }

func (l linux) frame() string { return linuxTemplate + linuxScreen }

const linuxTemplate = `%s
vmType: qemu
plain: true
cpus: 4
memory: 4GiB
disk: 32GiB
user: {name: lab, home: /home/lab}
video: {display: none}
`

func (l linux) plan(r *recipe) (plan, error) {
	image := "base: template:_images/" + r.image
	if strings.Contains(r.image, "://") {
		image = "images: [{location: " + r.image + "}]"
	}
	return plan{
		config: fmt.Sprintf(linuxTemplate, image), options: linuxScreen, limit: "10m",
		step: "starting " + r.image, download: "its image",
	}, nil
}

// aptAgain repeats apt-get when a download failed, in the scripts of a machine. Despite its own
// retries, apt gives up at once when a connection ends just after a whole file. It keeps the
// files that it has. A failed update only warns.
const aptAgain = `apt-get() {
  local try code log; log=$(mktemp)
  for try in 1 2 3; do
    [ $try = 1 ] || sleep 2
    code=0; command apt-get "$@" 2> "$log" || code=$?
    grep -q 'Failed to fetch' "$log" || break
  done
  cat "$log" >&2; rm "$log"; return $code
}
`

func (l linux) setUp(script string, log io.Writer) error {
	root := "sudo env DEBIAN_FRONTEND=noninteractive" + ownOptions()
	// What root writes to the home of lab would stay its own.
	return l.m.ssh(root+" bash -eu && sudo chown -R lab:lab /home/lab", strings.NewReader(aptAgain+script), log, log)
}

// ownOptions are the variables of the user that a script of a machine can read.
func ownOptions() (all string) {
	for _, v := range os.Environ() {
		if strings.HasPrefix(v, "NIWA_") {
			all += " " + quote(v)
		}
	}
	return all
}

func (l linux) installed() error { return nil }

func (l linux) desktopUp() error {
	if err := l.m.waitFor(90*time.Second, "test -s /tmp/session.env"); err != nil {
		return err
	}
	time.Sleep(2 * time.Second)
	return nil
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

func (l linux) settle() error {
	_ = l.m.ssh(untilQuiet, nil, io.Discard, io.Discard) // a desktop that is never quiet works too
	return nil
}

func (l linux) received() (total int64, ok bool) {
	var out bytes.Buffer
	if err := l.m.ssh("cat /sys/class/net/e*/statistics/rx_bytes", nil, &out, io.Discard); err != nil {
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

func (l linux) leaving() {}

var bootID = regexp.MustCompile(`instance-id: (iid-[0-9]+)`)

// loading tells Lima that a loaded machine is up. Lima gives each start a new
// id and waits until the machine's boot writes it to a file, but a saved state
// has the id of an older start. It repeats, because Lima writes the id and the
// SSH port at some point after the start.
func (l linux) loading(started <-chan struct{}) {
	for {
		if b, err := os.ReadFile(filepath.Join(l.m.dir(), "cidata.iso")); err == nil {
			if id := bootID.FindSubmatch(b); id != nil {
				_ = l.m.ssh("echo "+string(id[1])+" | sudo tee /run/lima-boot-done", nil, io.Discard, io.Discard)
			}
		}
		select {
		case <-started:
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (l linux) clock(now time.Time, tag string) string {
	set := fmt.Sprintf("sudo date -s @%d", now.Unix())
	if tag == "base" { // the new time would set off the system's own jobs, such as apt update, after each reset
		set = "sudo systemctl stop '*.timer'; " + set
	}
	return set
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

func (l linux) command(args []string) (script string, ssh []string, err error) {
	return inSession(args), nil, nil
}

func (l linux) shell() (script string, ssh []string) { return session + "exec bash", nil }

func (l linux) clipboard() error {
	return l.withClipboard("exec wl-paste --no-newline", "exec xclip -o -selection clipboard", nil)
}

func (l linux) setClipboard(text string) error {
	// Both stay to hand out the text, so they must not hold the output.
	return l.withClipboard("exec wl-copy > /dev/null 2>&1", "exec xclip -i -selection clipboard > /dev/null 2>&1", strings.NewReader(text))
}

func (l linux) withClipboard(wayland, x11 string, in io.Reader) error {
	return l.m.ssh(inSession([]string{"sh", "-c", `tool=xclip; [ -z "$WAYLAND_DISPLAY" ] || tool=wl-copy
command -v $tool > /dev/null || { echo "this machine has no $tool, a desktop gets it with: $0" >&2; exit 1; }
if [ $tool = wl-copy ]; then ` + wayland + `; fi
` + x11, l.m.rebuild()}), in, os.Stdout, os.Stderr)
}

func (l linux) program(command string) []string { return []string{"bash", "-c", command} }

func (l linux) script(text string) ([]string, io.Reader) { return l.program(text), nil }

func (l linux) folder(tool string) string { return "/opt/" + tool }

func (l linux) unpack(folder string, names []string) string {
	script := "sudo mkdir -p " + folder + " && cd " + folder + " && sudo rm -rf --"
	for _, n := range names {
		script += " " + quote(n)
	}
	return script + " && sudo tar --no-same-owner -xf - && sudo chmod -R a+rX ."
}

func (l linux) app(args []string) error {
	// An older app still has the removed app.exit open, and cannot write to the new one.
	return l.m.ssh(inSession([]string{"sh", "-c", `rm -f /tmp/app.log /tmp/app.exit
setsid sh -c '"$@" 3>&-; echo $? >&3' sh "$@" > /tmp/app.log 2>&1 < /dev/null 3> /tmp/app.exit &`, "sh"}, args...), nil, os.Stdout, os.Stderr)
}

func (l linux) exitCode() string { return "cat /tmp/app.exit" }

func (l linux) logSince(stop context.Context, id string, n int, ssh ...string) (now string, from int, more []byte, err error) {
	var out bytes.Buffer
	err = l.m.sshUntil(stop, fmt.Sprintf(`f=/tmp/app.log; now=$(stat -c '%%i %%W' $f) || exit 0
n=%d; [ "$now" = %s ] && [ $(stat -c %%s $f) -ge $n ] || n=0
echo "$now"; echo $n; tail -c +$((n + 1)) $f`, n, quote(id)), nil, &out, io.Discard, ssh...)
	now, from, more = cutLog(out.Bytes())
	return now, from, more, err
}

// systemLog leaves out what the saved state had already. The audit lines are mostly niwa's own
// connections.
func (l linux) systemLog(since time.Time) string {
	return fmt.Sprintf("sudo journalctl -b --since @%d --no-pager --no-hostname -o short-precise _TRANSPORT=journal + _TRANSPORT=stdout + _TRANSPORT=syslog + _TRANSPORT=kernel", since.Unix())
}

// quit gives a program ten seconds to exit. Linux keeps only 15 characters of a name.
func (l linux) quit(program string) error {
	return l.m.ssh(inSession([]string{"sh", "-c", `name=$(printf %.15s "$0"); sudo pkill -x -- "$name"
for i in $(seq 100); do pgrep -x -- "$name" > /dev/null || exit 0; [ "$i" -lt 50 ] || sudo pkill -KILL -x -- "$name"; sleep 0.2; done; exit 1`, program}), nil, os.Stdout, os.Stderr)
}

func (l linux) pages() string { return "/opt/" }

func (l linux) missing(path string) (file, script string) { return path, "test -e " + quote(path) }

func (l linux) browse(address string, _ int) error {
	// Firefox shows its controls to other programs on GNOME only when it is asked to.
	return l.m.ssh(inSession([]string{"sh", "-c", `command -v firefox > /dev/null || { echo "this machine has no browser" >&2; exit 1; }
MOZ_ENABLE_WAYLAND=1 GNOME_ACCESSIBILITY=1 setsid firefox "$0" > /dev/null 2>&1 < /dev/null &`, address}), nil, os.Stdout, os.Stderr)
}

func (l linux) card(monitor int) (device string, head int) { return "gpu0", monitor - 1 }

func (l linux) layout() ([]box, error) {
	stop, cancel := context.WithTimeout(context.Background(), 20*time.Second) // the whole machine can be stuck
	defer cancel()
	var out, errs bytes.Buffer
	err := l.m.sshUntil(stop, inSession([]string{"timeout", "10", "/etc/niwa/layout"}), nil, &out, &errs)
	if exitCode(err) == 124 || stop.Err() != nil {
		return nil, fmt.Errorf("%w, look with: niwa shot %s", errFrozen, l.m)
	}
	if err != nil {
		return nil, fmt.Errorf("%w\n%s", err, tail(errs.Bytes(), 5))
	}
	return boxes(out.String()), nil
}

func (l linux) resize(monitor, w, h int, scale float64) error {
	return l.desktopScript("screen", strconv.Itoa(w), strconv.Itoa(h), strconv.FormatFloat(scale, 'f', -1, 64), fmt.Sprintf("Virtual-%d", monitor))
}

func (l linux) setMonitors(count string) error {
	if err := l.desktopScript("monitors", count); err != nil {
		return err
	}
	// GNOME keeps the windows on a monitor for some seconds after it is gone.
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if strconv.Itoa(len(l.m.layout())) == count {
			return nil
		}
	}
	return fmt.Errorf("the desktop of %s still has another number of monitors, look with: niwa monitors %s", l.m, l.m)
}

func (l linux) desktopScript(name string, args ...string) error {
	file := "/etc/niwa/" + name
	missing := fmt.Sprintf("niwa: %s %v", l.m, errNoDesktop)
	if r, err := l.m.recipe(); err == nil && r.desktop {
		missing = fmt.Sprintf("niwa: %s cannot do this, because its script does not write %s", l.m, file)
	}
	return l.m.run(append([]string{"sh", "-c", `[ -x "$1" ] || { echo "$0" >&2; exit 1; }; exec "$@"`, missing, file}, args...))
}

func (l linux) aim(to *pointer, monitor int, _ picture) error {
	layout := l.m.layout()
	if len(layout) < monitor {
		if monitor > 1 {
			return l.m.offError(monitor)
		}
		return nil
	}
	to.at, to.all = layout[monitor-1], whole(layout)
	// On a desktop with this script, the tablet covers only the monitor that has
	// the pointer. The script moves the pointer to the right one.
	if len(layout) > 1 && l.m.ssh(inSession([]string{"/etc/niwa/point", strconv.Itoa(monitor)}), nil, io.Discard, io.Discard) == nil {
		to.all, to.moved = to.at, true
	}
	return nil
}

func (l linux) viewed(*qmp) error { return nil }
