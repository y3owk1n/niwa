package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// windows reports whether the machine runs Windows. Its recipe is PowerShell.
func (m machine) windows() bool {
	_, err := fs.Stat(recipes, "machines/"+string(m)+".ps1")
	return err == nil
}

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
func (m machine) watchInstaller() {
	for range 10 {
		for range 90 {
			time.Sleep(time.Second)
			if m.diskWritten() {
				return
			}
		}
		q, err := m.qmp()
		if err != nil {
			continue
		}
		fmt.Fprintf(os.Stderr, "%s: the installer hangs, starting it again\n", m)
		_ = q.do("system_reset", nil)
		for range 5 { // press any key to boot from CD
			_ = q.press("enter")
			time.Sleep(time.Second)
		}
		q.conn.Close()
	}
}

func (m machine) diskWritten() bool {
	q, err := m.qmp()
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

// windowsSession sets PATH. Its argument does nothing in env.cmd, but Windows'
// SSH server hides the console of a command that contains this name. Any other
// command opens a terminal window, which takes the focus from the app under test.
const windowsSession = `call C:\niwa\env.cmd ssh-pkcs11-helper.exe & `

// inWindowsSession makes ssh use the server that runs inside the desktop
// session. The connection goes through Lima's server, which has a known key.
func (m machine) inWindowsSession() []string {
	return []string{
		"-o", "ProxyCommand=ssh -F " + quote(filepath.Join(m.dir(), "ssh.config")) + " -W 127.0.0.1:2222 lima-" + string(m),
		"-o", "ControlPath=none", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-o", "LogLevel=ERROR",
	}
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
// everything else that the connection started.
func windowsApp(args []string) (string, error) {
	command, err := windowsCommand(args)
	if err != nil {
		return "", err
	}
	script := `$ErrorActionPreference = 'Stop'; $ProgressPreference = 'SilentlyContinue'
$log = 'C:\Users\lab\app.log'
Remove-Item $log -ErrorAction SilentlyContinue
if (Test-Path $log) { $log = "C:\Users\lab\app-$PID.log" } # another program has it open
$hidden = New-CimInstance -ClientOnly Win32_ProcessStartup -Property @{ShowWindow = [uint16]0}
$r = Invoke-CimMethod Win32_Process -MethodName Create -Arguments @{
	CommandLine = 'cmd /c (' + '` + strings.ReplaceAll(command, "'", "''") + `' + ') > ' + $log + ' 2>&1'
	CurrentDirectory = 'C:\Users\lab'
	ProcessStartupInformation = $hidden
}
exit $r.ReturnValue`
	return powershellCommand(script), nil
}

func powershellCommand(script string) string {
	var b []byte
	for _, u := range utf16.Encode([]rune(script)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return windowsSession + "powershell -NoProfile -EncodedCommand " + base64.StdEncoding.EncodeToString(b)
}

// powershell runs a script in the desktop session.
func (m machine) powershell(script string, out io.Writer) error {
	var errs bytes.Buffer
	if err := m.ssh(powershellCommand("$ProgressPreference = 'SilentlyContinue'\n"+script), nil, out, &errs, m.inWindowsSession()...); err != nil {
		return fmt.Errorf("powershell: %w\n%s", err, tail(errs.Bytes(), 5))
	}
	return nil
}

const windowsLayout = `Add-Type -AssemblyName System.Windows.Forms
[System.Windows.Forms.Screen]::AllScreens | Sort-Object Primary -Descending | ForEach-Object { $b = $_.Bounds; "$($b.X) $($b.Y) $($b.Width) $($b.Height)" }`

// windowsMonitors turns the second monitor on or off, and waits for Windows to
// do it.
func (m machine) windowsMonitors(count string) error {
	mode := "/internal"
	if count == "2" {
		mode = "/extend"
	}
	if err := m.powershell("DisplaySwitch.exe "+mode, io.Discard); err != nil {
		return err
	}
	for range 20 {
		if strconv.Itoa(len(m.layout())) == count {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("%s did not change to %s monitors", m, count)
}

// openEdgeOnce uses up the welcome tab that covers the first page. Edge has no
// policy against it. The window is closed with a key, because Edge opens the old
// tabs again after a kill.
func (m machine) openEdgeOnce() error {
	if err := m.app([]string{`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`, "--no-first-run", "about:blank"}); err != nil {
		return err
	}
	time.Sleep(15 * time.Second)
	if err := m.key("alt+f4"); err != nil {
		return err
	}
	time.Sleep(3 * time.Second)
	// What stays in the background would open the next window without focus.
	_ = m.ssh("taskkill /f /im msedge.exe", nil, io.Discard, io.Discard)
	return nil
}

// windowsClick clicks on the second monitor. The tablet cannot reach it, so this
// is not a hardware event.
func (m machine) windowsClick(x, y int) error {
	return m.powershell(fmt.Sprintf(windowsClickScript, x, y), io.Discard)
}

const windowsClickScript = `$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$user = Add-Type -PassThru -Name U -Namespace W -MemberDefinition '[DllImport("user32.dll")] public static extern void mouse_event(uint f, uint x, uint y, uint d, UIntPtr e);'
$s = [System.Windows.Forms.Screen]::AllScreens | Where-Object { !$_.Primary }
if (!$s) { throw 'the second monitor is off' }
[System.Windows.Forms.Cursor]::Position = New-Object System.Drawing.Point(($s.Bounds.X + %d), ($s.Bounds.Y + %d))
Start-Sleep -Milliseconds 80; $user::mouse_event(2, 0, 0, 0, [UIntPtr]::Zero)
Start-Sleep -Milliseconds 80; $user::mouse_event(4, 0, 0, 0, [UIntPtr]::Zero)`
