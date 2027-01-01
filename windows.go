package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"
)

// windows is the guest of a machine that runs Windows.
type windows struct{ m machine }

func (w windows) recipeFile() string { return w.m.kind() + ".ps1" }

func (w windows) memory() int { return 8 }

func (w windows) finished() string { return "5" }

func (w windows) screenOptions() string { return windowsScreen + windowsMouse }

func (w windows) frame() string { return windowsTemplate + windowsScreen }

const windowsTemplate = `base: template:windows-11
images: [{location: %q, arch: aarch64}]
arch: aarch64
tpm: false
cpus: 4
memory: 8GiB
disk: 64GiB
user: {name: lab}
video: {display: vnc}
`

// Without this the installer stops for minutes at a time while it reads its
// disc, because QEMU's USB controller loses interrupts. It is only for the
// install, because with it QEMU 11.2 crashes when it loads a saved state.
const windowsInstall = windowsScreen + " -global qemu-xhci.msi=off -global qemu-xhci.msix=off"

// watchInstaller restarts an installer that hangs before it writes to the disk.
// Some do, and the cause is unknown. A good one writes after about 15 seconds.
func (w windows) watchInstaller() {
	for range 10 {
		for range 90 {
			time.Sleep(time.Second)
			if w.diskWritten() {
				return
			}
		}
		q, err := w.m.qmp()
		if err != nil {
			continue
		}
		say(string(w.m), "the installer hangs, starting it again")
		_ = q.do("system_reset", nil)
		for range 5 { // press any key to boot from CD
			_ = q.press("enter")
			time.Sleep(time.Second)
		}
		q.conn.Close()
	}
}

func (w windows) diskWritten() bool {
	q, err := w.m.qmp()
	if err != nil {
		return false
	}
	defer q.conn.Close()
	b, err := q.ask("query-blockstats", nil)
	if err != nil {
		return false
	}
	var disks []struct {
		Device string
		Stats  struct {
			Written int64 `json:"wr_bytes"`
		}
	}
	if json.Unmarshal(b, &disks) != nil {
		return false
	}
	for _, d := range disks {
		if d.Device == "virtio0" && d.Stats.Written > 1<<20 {
			return true
		}
	}
	return false
}

// The screen that Lima gives Windows has 800 by 600 pixels.
// Windows' driver uses one output of a card, so each monitor has its own card.
// Its main monitor is the one in the highest slot, and niwa view shows the first
// one that is named here.
const windowsScreen = "-device virtio-gpu-pci,id=gpu0,xres=1920,yres=1080,addr=0x1e -device virtio-gpu-pci,id=gpu1,xres=1920,yres=1080,addr=0x1d"

// The tablet reaches only the main monitor, and the mouse both. A machine gets it with
// its next save, so it is not part of frame.
const windowsMouse = " -device virtio-mouse-pci,addr=0x1c"

// windowsSession sets PATH. Its argument does nothing in env.cmd, but Windows'
// SSH server hides the console of a command that contains this name. Any other
// command opens a terminal window, which takes the focus from the app under test.
const windowsSession = `call C:\niwa\env.cmd ssh-pkcs11-helper.exe & `

// session makes ssh use the server that runs inside the desktop
// session. The connection goes through Lima's server, which has a known key. It
// stays open for the next command, so its proxy must not hold on to the output of
// this one, or whoever reads that waits forever.
func (w windows) session() []string {
	return []string{
		"-o", "ProxyCommand=ssh -F " + quote(filepath.Join(w.m.dir(), "ssh.config")) + " -W 127.0.0.1:2222 lima-" + string(w.m) + " 2>/dev/null",
		"-o", `ControlPath="` + filepath.Join(w.m.dir(), "desktop.sock") + `"`, "-o", "ControlMaster=auto", "-o", "ControlPersist=yes", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-o", "LogLevel=ERROR",
	}
}

// leaving ends the shared connection. After a reset, Windows does not know it any more.
func (w windows) leaving() {
	_ = exec.Command("ssh", "-o", `ControlPath="`+filepath.Join(w.m.dir(), "desktop.sock")+`"`, "-O", "exit", string(w.m)).Run()
}

var (
	backslashes = regexp.MustCompile(`(\\*)("|$)`)
	cmdSpecial  = regexp.MustCompile(`[()%!^"<>&|]`)
)

// windowsCommand writes a command for cmd.exe, so that the program gets the
// arguments unchanged.
func windowsCommand(args []string) (string, error) {
	shell := strings.EqualFold(args[0], "cmd") // it does not read \" as a quote
	words := make([]string, 0, len(args))
	for i, a := range args {
		if strings.ContainsAny(a, "\r\n") {
			return "", errors.New("a command on Windows cannot contain a line break, put it in a file")
		}
		if i == 0 && strings.Contains(a, " ") { // cmd finds the program before it reads a ^
			words = append(words, `"`+a+`"`)
			continue
		}
		if a == "" || strings.ContainsAny(a, " \t\"") {
			if !shell {
				a = backslashes.ReplaceAllStringFunc(a, func(s string) string {
					if q, ok := strings.CutSuffix(s, `"`); ok {
						return q + q + `\"`
					}
					return s + s
				})
			}
			a = `"` + a + `"`
		}
		words = append(words, cmdSpecial.ReplaceAllString(a, "^$0"))
	}
	return windowsSession + strings.Join(words, " "), nil
}

// windowsApp starts a program that outlives the SSH connection. Windows ends
// everything else that the connection started. The script comes on the input of
// the command. PowerShell can do the same, but takes seconds longer to start.
// Without a log, the program gets a new one, and niwa log shows it.
func windowsApp(args []string, log string) (command, script string, err error) {
	program, err := windowsCommand(args)
	if err != nil {
		return "", "", err
	}
	file := `C:\Users\lab\AppData\Local\Temp\niwa-` + rand.Text() + ".js"
	return windowsSession + "more > " + file + " & cscript //nologo " + file, "var command = " + jscriptString(program) + ", log = " + jscriptString(log) + ";\n" + windowsAppScript, nil
}

//go:embed windows/app.js
var windowsAppScript string

// jscriptString writes a string for a script in any encoding.
func jscriptString(s string) string {
	var b strings.Builder
	for _, u := range utf16.Encode([]rune(s)) {
		if u < ' ' || u > '~' || u == '"' || u == '\\' {
			fmt.Fprintf(&b, `\u%04x`, u)
		} else {
			b.WriteByte(byte(u))
		}
	}
	return `"` + b.String() + `"`
}

// powershell runs a script in the desktop session.
func (w windows) powershell(script string, out io.Writer) error {
	var errs bytes.Buffer
	if err := w.m.ssh(windowsSession+windowsScript, windowsInput("$ProgressPreference = 'SilentlyContinue'\n"+script), out, &errs, w.session()...); err != nil {
		return fmt.Errorf("powershell: %w\n%s", err, tail(errs.Bytes(), 5))
	}
	return nil
}

// windowsForms loads faster this way than with Add-Type.
const windowsForms = `[void][Reflection.Assembly]::LoadWithPartialName("System.Windows.Forms")
`

// windowsPixels has Windows answer in pixels, as it does for a program that knows about
// scales. Other programs get numbers that depend on the scale of the first monitor.

//go:embed windows/pixels.ps1
var windowsPixels string

// windowsLayout also prints the scale of the first monitor, at the end of each line.

//go:embed windows/layout.ps1
var windowsLayout string

func (w windows) resize(monitor, width, height int, scale float64) error {
	var refused bytes.Buffer
	if err := w.powershell(fmt.Sprintf("$monitor, $w, $h, $percent = %d, %d, %d, %.0f\n", monitor, width, height, scale*100)+windowsForms+windowsSize, &refused); err != nil {
		return err
	}
	if refused.Len() > 0 {
		return errors.New(strings.TrimSpace(refused.String()))
	}
	return nil
}

// windowsSize has no documented way to set the scale. The kinds -3 and -4 are what the
// settings of Windows use. They count steps from the scale that Windows recommends.

//go:embed windows/size.ps1
var windowsSize string

//go:embed windows/monitors.ps1
var windowsMonitors string

// setMonitors turns the second monitor on or off, and waits for Windows to
// do it. One script does both, because PowerShell takes a second to start.
func (w windows) setMonitors(count string) error {
	mode := "/internal"
	if count == "2" {
		mode = "/extend"
	}
	return w.powershell("$count, $mode = "+count+", '"+mode+"'\n"+windowsForms+windowsMonitors, io.Discard)
}

const edge = `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`

// openEdgeOnce uses up the welcome tab that covers the first page. Edge has no
// policy against it. The window is closed with a key, because Edge opens the old
// tabs again after a kill.
func (w windows) openEdgeOnce() error {
	if err := w.launch([]string{edge, "--no-first-run", "about:blank"}, "nul"); err != nil {
		return err
	}
	time.Sleep(15 * time.Second)
	if err := w.m.key("alt+f4"); err != nil {
		return err
	}
	time.Sleep(3 * time.Second)
	// What stays in the background would open the next window without focus.
	_ = w.m.ssh("taskkill /f /im msedge.exe", nil, io.Discard, io.Discard)
	return nil
}

// windowsScript runs what windowsInput gives it, because a command line has at most 8191
// characters.
const (
	windowsScript = `powershell -NoProfile -ExecutionPolicy Bypass -Command "` + readScript + `"`
	readScript    = `$script = while ($null -ne ($line = [Console]::In.ReadLine()) -and $line -ne '#end') { $line }; iex ($script -join [char]10)`
)

// windowsInput marks the end of a script. The SSH server of Windows can lose the end of the
// input, and PowerShell would then wait for it forever.
func windowsInput(script string) io.Reader {
	return strings.NewReader(script + "\n#end\n")
}

func (w windows) asAdmin(what, script string) error {
	var errs bytes.Buffer
	if err := w.m.ssh(windowsScript, windowsInput(script), io.Discard, &errs); err != nil {
		return fmt.Errorf("%s: %w\n%s", what, err, tail(errs.Bytes(), 5))
	}
	return nil
}

// hidePointer has the graphics cards draw the pointer, as on Linux. Windows would draw it
// into the screen, over the text that a check reads.
func (w windows) hidePointer() error {
	return w.asAdmin("move the pointer to the graphics card", windowsPointer)
}

//go:embed windows/pointer.ps1
var windowsPointer string

// quiet turns off what Windows does by itself, and waits until it is quiet. A reset
// sets the clock forward, and every job that was due since the save would start at once.
// Some jobs belong to the SYSTEM account, so a job of that account turns them off.
func (w windows) quiet() error {
	return w.asAdmin("turn off the jobs of Windows", windowsQuiet)
}

//go:embed windows/quiet.ps1
var windowsQuiet string

// placePointer puts the pointer on a pixel of the second monitor, and returns its scale.
func (w windows) placePointer(x, y int) (scale float64, err error) {
	var out bytes.Buffer
	if err := w.powershell(fmt.Sprintf("$x, $y = %d, %d\n", x, y)+windowsForms+windowsPixels+windowsPlace, &out); err != nil {
		return 0, err
	}
	_, err = fmt.Sscan(out.String(), &scale)
	return scale, err
}

// windowsPlace also turns off that a fast mouse goes further.

//go:embed windows/place.ps1
var windowsPlace string

func (w windows) plan(r *recipe) (p plan, err error) {
	if r.image, err = filepath.Abs(os.Getenv("NIWA_WINDOWS_ISO")); err != nil {
		return p, err
	}
	if i, err := os.Stat(r.image); err != nil || i.IsDir() {
		return p, errors.New("set NIWA_WINDOWS_ISO to the path of the Windows installer, see " + docs + "windows.md")
	}
	if runtime.GOARCH != "arm64" {
		return p, errors.New("the windows machine is Windows for ARM, and this computer has an x86-64 processor, so niwa cannot run it yet")
	}
	return plan{
		config: fmt.Sprintf(windowsTemplate, r.image), options: windowsInstall, limit: "60m",
		step: "installing Windows", download: "its drivers", watch: w.watchInstaller,
	}, nil
}

func (w windows) setUp(script string, log io.Writer) error {
	return w.m.ssh(windowsScript, windowsInput(script), log, log)
}

// installed drops the copies that Lima made of the installer and its drivers. After the
// install, Lima only reads the label at the start of such a disc.
func (w windows) installed() error {
	return errors.Join(shorten(filepath.Join(w.m.dir(), "iso")), shorten(filepath.Join(w.m.dir(), "virtio-win")))
}

func (w windows) desktopUp() error {
	if err := w.m.waitFor(3*time.Minute, windowsSession+"tasklist | findstr explorer.exe", w.session()...); err != nil {
		return err
	}
	time.Sleep(15 * time.Second)
	return nil
}

func (w windows) settle() error {
	return errors.Join(w.hidePointer(), w.setMonitors("1"), w.openEdgeOnce(), w.quiet())
}

func (w windows) received() (int64, bool) { return 0, false }

func (w windows) loading(<-chan struct{}) {}

func (w windows) clock(now time.Time, _ string) string {
	return now.UTC().Format("date 01-02-2006 && time 15:04:05")
}

func (w windows) command(args []string) (script string, ssh []string, err error) {
	script, err = windowsCommand(args)
	return script, w.session(), err
}

func (w windows) shell() (script string, ssh []string) {
	return windowsSession + "powershell -NoLogo", w.session()
}

func (w windows) clipboard() error {
	return w.powershell(`[Console]::OutputEncoding = New-Object Text.UTF8Encoding $false
$text = Get-Clipboard -Raw
if ($null -eq $text) { [Console]::Error.WriteLine("the clipboard has no text"); exit 1 }
[Console]::Out.Write($text)`, os.Stdout)
}

func (w windows) setClipboard(text string) error {
	return w.powershell(`Set-Clipboard -Value ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String("`+base64.StdEncoding.EncodeToString([]byte(text))+`")))`, io.Discard)
}

func (w windows) program(command string) []string { return words(command) }

func (w windows) script(text string) ([]string, io.Reader) {
	return []string{"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", readScript}, windowsInput(anyText(text))
}

// anyText is a script for PowerShell that reads and prints characters of any language.
// Windows would read the input in its old code page. As in bash, the last command decides the
// exit code.
func anyText(script string) string {
	script += "\nif (-not $?) { if ($LASTEXITCODE) { exit $LASTEXITCODE }; exit 1 }"
	return `$ProgressPreference = 'SilentlyContinue'
[Console]::OutputEncoding = New-Object Text.UTF8Encoding $false
iex ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('` + base64.StdEncoding.EncodeToString([]byte(script)) + `')))`
}

// words splits a command for Windows. Quotes keep a path with spaces together.
func words(command string) []string {
	var all []string
	for _, w := range regexp.MustCompile(`(?:[^\s"]|"[^"]*")+`).FindAllString(command, -1) {
		all = append(all, strings.ReplaceAll(w, `"`, ""))
	}
	return all
}

func (w windows) folder(tool string) string { return `C:\opt\` + tool }

func (w windows) unpack(folder string, names []string) string {
	script := `(mkdir "` + folder + `"`
	for _, n := range names {
		script += fmt.Sprintf(` & rmdir /s /q "%[1]s\%[2]s" & del /q "%[1]s\%[2]s"`, folder, n)
	}
	return script + `) 2>nul & tar -xf - -C "` + folder + `"`
}

func (w windows) app(args []string) error { return w.launch(args, "") }

func (w windows) launch(args []string, log string) error {
	command, script, err := windowsApp(args, log)
	if err != nil {
		return err
	}
	return w.m.ssh(command, strings.NewReader(script), os.Stdout, os.Stderr, w.session()...)
}

func (w windows) exitCode() string {
	return `for /f %i in (C:\niwa\app-id) do @type C:\niwa\app-exit-%i`
}

func (w windows) logSince(stop context.Context, id string, n int, ssh ...string) (now string, from int, more []byte, err error) {
	var out bytes.Buffer
	err = w.m.sshUntil(stop, `(type C:\niwa\app-id || echo() & echo 0& for /f "delims=" %f in (C:\niwa\app-log) do @type "%f"`, nil, &out, io.Discard, ssh...)
	if code := exitCode(err); code >= 0 && code != 255 { // no app started yet, and 255 is of SSH
		err = nil
	}
	now, from, more = cutLog(out.Bytes())
	if now == id && len(more) >= n { // cmd can only print the whole log
		return now, n, more[n:], err
	}
	return now, from, more, err
}

func (w windows) systemLog(time.Time) string { return "" }

func (w windows) quit(program string) error {
	if filepath.Ext(program) == "" {
		program += ".exe"
	}
	if err := w.m.on(); err != nil {
		return err
	}
	_ = w.m.ssh(`taskkill /f /im "`+program+`"`, nil, io.Discard, io.Discard) // it can be gone already
	return w.m.waitFor(20*time.Second, `tasklist /fo csv /nh /fi "imagename eq `+program+`" | find "," > nul && exit 1 || exit 0`)
}

func (w windows) pages() string { return "/C:/opt/" }

func (w windows) missing(path string) (file, script string) {
	file = strings.ReplaceAll(strings.TrimPrefix(path, "/"), "/", `\`)
	return file, `if not exist "` + file + `" exit 1`
}

func (w windows) browse(address string, monitor int) error {
	args := []string{edge, "--no-first-run", "--start-maximized"}
	if all := w.m.layout(); monitor > 0 && monitor <= len(all) { // it goes where its last window was
		at := all[monitor-1] // Edge counts in units of the first monitor's scale
		args = append(args, fmt.Sprintf("--window-position=%.0f,%.0f", at.X/at.First, at.Y/at.First))
	}
	return w.launch(append(args, address), "nul")
}

func (w windows) card(monitor int) (device string, head int) {
	return fmt.Sprintf("gpu%d", monitor-1), 0
}

func (w windows) layout() ([]box, error) {
	var out bytes.Buffer
	err := w.powershell(windowsForms+windowsPixels+windowsLayout, &out)
	return boxes(out.String()), err
}

// aim uses the tablet on the main monitor, and the mouse on the second one.
func (w windows) aim(to *pointer, monitor int, p picture) error {
	if w.m.off(monitor, p) {
		return w.m.offError(monitor)
	}
	to.choose = true
	if monitor == 2 {
		to.place = w.placePointer
	}
	return nil
}

// viewed has the tablet move the pointer. A viewer sends places, which the mouse cannot take.
func (w windows) viewed(q *qmp) error { return q.use(true) }
