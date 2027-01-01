package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// macos is the guest of a machine that runs macOS. What it shares with Linux, such as a
// shell and the folders of the tools, it takes from there.
type macos struct{ linux }

func newMacos(m machine) macos { return macos{linux{m}} }

func (g macos) recipeFile() string { return g.m.kind() + ".zsh" }

func (g macos) memory() int { return macMemory }

func (g macos) finished() string { return "2" }

func (g macos) screenOptions() string { return "" }

func (g macos) frame() string { return macLetIn + macShape }

func (g macos) plan(*recipe) (plan, error) {
	image := os.Getenv("NIWA_MACOS_IPSW")
	if image != "" {
		var err error
		if image, err = filepath.Abs(image); err != nil {
			return plan{}, err
		}
		if i, err := os.Stat(image); err != nil || i.IsDir() {
			return plan{}, errors.New("NIWA_MACOS_IPSW is not the path of a macOS installer, see " + docs + "macos.md")
		}
	}
	return plan{config: image, step: "installing macOS", download: "macOS"}, nil
}

func (g macos) setUp(script string, log io.Writer) error {
	return g.m.ssh("sudo env"+ownOptions()+" zsh -eu", strings.NewReader(script), log, log)
}

func (g macos) desktopUp() error {
	return g.m.waitFor(5*time.Minute, "pgrep -x Dock && pgrep -x Finder")
}

// macQuiet waits until the processors do almost nothing for some seconds, or for three
// minutes. Before that it starts Safari once, because the first start takes long, and turns the
// screen saver off, which macOS keeps for each identity of a Mac.
const macQuiet = `defaults -currentHost write com.apple.screensaver idleTime -int 0
open -a Safari about:blank; sleep 15; pkill -x Safari
quiet=0
for i in $(seq 45); do
  idle=$(top -l 2 -n 0 -s 3 | awk '/^CPU usage/{n = $7} END{print int(n)}')
  if [ $idle -ge 95 ]; then quiet=$((quiet + 1)); else quiet=0; fi
  [ $quiet -lt 3 ] || exit 0
done`

// settle also loads the machine once. The first load after a boot gives the monitor another id,
// and macOS can then leave its spaces at the old one. A new size brings them along, and the id
// stays in all later loads.
func (g macos) settle() error {
	_ = g.m.ssh(macQuiet, nil, io.Discard, io.Discard) // one that is never quiet works too
	if err := g.m.save("first"); err != nil {
		return err
	}
	for _, h := range []int{macHeight + 100, macHeight} {
		if err := g.resize(1, macWidth, h, 1); err != nil {
			return err
		}
	}
	return mac{g.m}.drop("first")
}

func (g macos) colours() error {
	return g.m.ssh("/usr/local/libexec/niwa-colours", nil, io.Discard, os.Stderr)
}

func (g macos) received() (int64, bool) { return 0, false }

func (g macos) leaving() {}

func (g macos) loading(<-chan struct{}) {}

func (g macos) clock(now time.Time, _ string) string {
	return "sudo date -u " + now.UTC().Format("010215042006.05")
}

// macSession runs the rest as a part of the desktop, where the clipboard and the windows are.
const macSession = `PATH=/usr/local/bin:$PATH; for d in /opt/*(N/); do PATH=$d:$PATH; done; export PATH LANG=en_US.UTF-8; cd /tmp; `

func inMacSession(args []string) string {
	words := make([]string, 0, len(args))
	for _, a := range args {
		words = append(words, quote(a))
	}
	return macSession + "exec " + strings.Join(words, " ")
}

func (g macos) command(args []string) (script string, ssh []string, err error) {
	return inMacSession(args), nil, nil
}

func (g macos) shell() (script string, ssh []string) { return macSession + "exec zsh", nil }

func (g macos) clipboard() error {
	return g.m.ssh(inMacSession([]string{"pbpaste"}), nil, os.Stdout, os.Stderr)
}

func (g macos) setClipboard(text string) error {
	return g.m.ssh(inMacSession([]string{"pbcopy"}), strings.NewReader(text), os.Stdout, os.Stderr)
}

func (g macos) program(command string) []string { return []string{"zsh", "-c", command} }

func (g macos) script(text string) ([]string, io.Reader) { return g.program(text), nil }

func (g macos) app(args []string) error {
	return g.m.ssh(inMacSession(append([]string{"/usr/local/libexec/niwa-app"}, args...)), nil, os.Stdout, os.Stderr)
}

func (g macos) exitCode() string {
	return `launchctl print gui/$UID/$(cat /tmp/app.job) | awk '/^\tlast exit code = [0-9]/{print $5} /^\tlast terminating signal = /{print 128 + $NF}'`
}

func (g macos) logSince(stop context.Context, id string, n int, ssh ...string) (now string, from int, more []byte, err error) {
	var out bytes.Buffer
	err = g.m.sshUntil(stop, fmt.Sprintf(`f=/tmp/app.log; now=$(stat -f '%%i %%B' $f) || exit 0
n=%d; [ "$now" = %s ] && [ $(stat -f %%z $f) -ge $n ] || n=0
echo "$now"; echo $n; tail -c +$((n + 1)) $f`, n, quote(id)), nil, &out, io.Discard, ssh...)
	now, from, more = cutLog(out.Bytes())
	return now, from, more, err
}

func (g macos) systemLog(time.Time) string { return "" }

func (g macos) quit(program string) error {
	return g.m.ssh(inMacSession([]string{"sh", "-c", `sudo pkill -x -- "$0"
for i in $(seq 50); do pgrep -x -- "$0" > /dev/null || exit 0; [ "$i" -lt 25 ] || sudo pkill -KILL -x -- "$0"; sleep 0.2; done; exit 1`, program}), nil, os.Stdout, os.Stderr)
}

func (g macos) browse(address string, _ int) error {
	return g.m.ssh(inMacSession([]string{"open", "-a", "Safari", address}), nil, os.Stdout, os.Stderr)
}

// The framework of Apple gives a macOS machine one monitor.
func (g macos) card(monitor int) (device string, head int) { return "", monitor - 1 }

var errOneMonitor = errors.New("a macOS machine has one monitor, because Apple's framework allows no more")

func (g macos) layout() ([]box, error) {
	var out bytes.Buffer
	err := g.m.ssh("/usr/local/libexec/niwa-layout", nil, &out, io.Discard)
	return boxes(out.String()), err
}

func (g macos) setMonitors(count string) error {
	if count != "1" {
		return errOneMonitor
	}
	return nil
}

func (g macos) resize(monitor, w, h int, scale float64) error {
	if monitor > 1 {
		return errOneMonitor
	}
	if scale != 1 && scale != 2 {
		return errors.New("macOS has the scales 1 and 2")
	}
	size := map[string]any{"w": w, "h": h, "density": int(macDensity * scale * scale)}
	err := g.reconfigure(size, time.Second)
	if err != nil && strings.Contains(err.Error(), notNow) {
		err = g.reload(size)
	}
	if err != nil {
		return err
	}
	want := fmt.Sprintf("%d %d", int(float64(w)/scale), int(float64(h)/scale))
	if err := g.m.waitFor(10*time.Second, "/usr/local/libexec/niwa-layout | grep -q ' "+want+"$'"); err != nil {
		return fmt.Errorf("macOS did not take the size %dx%d at the scale %g, see: niwa monitors %s", w, h, scale, g.m)
	}
	return g.colours()
}

const notNow = "at this time"

// reconfigure tries again for a moment, because macOS refuses a new size just after a load.
func (g macos) reconfigure(size map[string]any, limit time.Duration) error {
	for end := time.Now().Add(limit); ; time.Sleep(100 * time.Millisecond) {
		err := mac{g.m}.ask("niwa-size", size)
		if err == nil || !strings.Contains(err.Error(), notNow) || time.Now().After(end) {
			return err
		}
	}
}

// reload saves the machine as it is, and loads it with one more pixel per inch. macOS takes that
// for another monitor. Apple's framework refuses a new size for the monitor of the save, but not
// for another one.
func (g macos) reload(size map[string]any) error {
	e, tag := mac{g.m}, "reload"
	defer func() { _ = e.drop(tag) }()
	if err := e.ask("niwa-save", map[string]any{"tag": tag}); err != nil {
		return err
	}
	w, h, density := monitorSize(g.m.savedState(tag))
	if err := writeMonitorSize(g.m.savedState(tag), w, h, density+1); err != nil {
		return err
	}
	if err := e.load(tag); err != nil {
		return err
	}
	if err := g.reconfigure(size, 10*time.Second); err != nil { // before the clock, later it is refused at times
		return err
	}
	return g.m.waitFor(20*time.Second, g.clock(time.Now(), tag))
}

func (g macos) aim(_ *pointer, monitor int, _ picture) error {
	if monitor > 1 {
		return errOneMonitor
	}
	return nil
}
