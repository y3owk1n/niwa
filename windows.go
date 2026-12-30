package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
)

// windows reports whether the machine runs Windows. Its recipe is PowerShell.
func (m machine) windows() bool {
	_, err := fs.Stat(recipes, "machines/"+m.kind()+".ps1")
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
// session. The connection goes through Lima's server, which has a known key. It
// stays open for the next command, so its proxy must not hold on to the output of
// this one, or whoever reads that waits forever.
func (m machine) inWindowsSession() []string {
	return []string{
		"-o", "ProxyCommand=ssh -F " + quote(filepath.Join(m.dir(), "ssh.config")) + " -W 127.0.0.1:2222 lima-" + string(m) + " 2>/dev/null",
		"-o", `ControlPath="` + filepath.Join(m.dir(), "desktop.sock") + `"`, "-o", "ControlMaster=auto", "-o", "ControlPersist=yes", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-o", "LogLevel=ERROR",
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
// everything else that the connection started. The script comes on the input of
// the command. PowerShell can do the same, but takes seconds longer to start.
// Without a log, the program gets a new one, and niwa log shows it.
func windowsApp(args []string, log string) (command, script string, err error) {
	program, err := windowsCommand(args)
	if err != nil {
		return "", "", err
	}
	file := `C:\Users\lab\AppData\Local\Temp\niwa-` + rand.Text() + ".js"
	return windowsSession + "more > " + file + " & cscript //nologo " + file, "var command = " + jscriptString(program) + ", log = " + jscriptString(log) + windowsAppScript, nil
}

const windowsAppScript = `;
var files = new ActiveXObject("Scripting.FileSystemObject");
files.DeleteFile(WScript.ScriptFullName);
if (!log) {
  log = "C:\\Users\\lab\\app.log";
  try { files.DeleteFile(log) } catch (e) {}
  if (files.FileExists(log)) log = "C:\\Users\\lab\\app-" + new Date().getTime() + ".log"; // another program has it open
  var name = files.CreateTextFile("C:\\niwa\\app-log", true); name.Write(log); name.Close();
  var id = files.CreateTextFile("C:\\niwa\\app-id", true); id.WriteLine(new Date().getTime()); id.Close();
}
var wmi = GetObject("winmgmts:root\\cimv2"), hidden = wmi.Get("Win32_ProcessStartup").SpawnInstance_();
hidden.ShowWindow = 0;
var process = wmi.Get("Win32_Process"), start = process.Methods_("Create").InParameters.SpawnInstance_();
start.CommandLine = "cmd /c (" + command + ") > " + log + " 2>&1";
start.CurrentDirectory = "C:\\Users\\lab";
start.ProcessStartupInformation = hidden;
WScript.Quit(process.ExecMethod_("Create", start).ReturnValue);
`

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

// windowsForms loads faster this way than with Add-Type.
const windowsForms = `[void][Reflection.Assembly]::LoadWithPartialName("System.Windows.Forms")
`

const windowsLayout = windowsForms + `[System.Windows.Forms.Screen]::AllScreens | Sort-Object Primary -Descending | ForEach-Object { $b = $_.Bounds; "$($b.X) $($b.Y) $($b.Width) $($b.Height)" }`

// windowsMonitors turns the second monitor on or off, and waits for Windows to
// do it. One script does both, because PowerShell takes a second to start.
func (m machine) windowsMonitors(count string) error {
	mode := "/internal"
	if count == "2" {
		mode = "/extend"
	}
	return m.powershell(windowsForms+"DisplaySwitch.exe "+mode+`
foreach ($i in 1..100) {
  if ([System.Windows.Forms.SystemInformation]::MonitorCount -eq `+count+`) { exit 0 }
  Start-Sleep -Milliseconds 100
}
[Console]::Error.WriteLine("the number of monitors did not change to `+count+`")
exit 1`, io.Discard)
}

const edge = `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`

// openEdgeOnce uses up the welcome tab that covers the first page. Edge has no
// policy against it. The window is closed with a key, because Edge opens the old
// tabs again after a kill.
func (m machine) openEdgeOnce() error {
	if err := m.app([]string{edge, "--no-first-run", "about:blank"}); err != nil {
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

// windowsAdmin runs a script from its input, because a command line has at most 8191
// characters.
const windowsAdmin = `powershell -NoProfile -ExecutionPolicy Bypass -Command "iex ([Console]::In.ReadToEnd())"`

func (m machine) asAdmin(what, script string) error {
	var errs bytes.Buffer
	if err := m.ssh(windowsAdmin, strings.NewReader(script), io.Discard, &errs); err != nil {
		return fmt.Errorf("%s: %w\n%s", what, err, tail(errs.Bytes(), 5))
	}
	return nil
}

// hidePointer has the graphics cards draw the pointer, as on Linux. Windows would draw it
// into the screen, over the text that a check reads.
func (m machine) hidePointer() error {
	return m.asAdmin("move the pointer to the graphics card", windowsPointer)
}

const windowsPointer = `$ProgressPreference = 'SilentlyContinue'
$ErrorActionPreference = 'Stop'
foreach ($card in Get-PnpDevice -Class Display -Status OK) {
  $key = (Get-PnpDeviceProperty -InstanceId $card.InstanceId -KeyName DEVPKEY_Device_Driver).Data
  Set-ItemProperty "HKLM:\SYSTEM\CurrentControlSet\Control\Class\$key" HWCursor 1
  pnputil /restart-device $card.InstanceId | Out-Null
  if ($LASTEXITCODE) { throw "the graphics card did not restart: $LASTEXITCODE" }
}
Start-Sleep 3`

// quietWindows turns off what Windows does by itself, and waits until it is quiet. A reset
// sets the clock forward, and every job that was due since the save would start at once.
// Some jobs belong to the SYSTEM account, so a job of that account turns them off.
func (m machine) quietWindows() error {
	return m.asAdmin("turn off the jobs of Windows", windowsQuiet)
}

const windowsQuiet = `$ProgressPreference = $WarningPreference = 'SilentlyContinue'
$ErrorActionPreference = 'Stop'
$off = 'Get-ScheduledTask | Where-Object TaskName -notlike niwa-* | Disable-ScheduledTask -ErrorAction SilentlyContinue'
Register-ScheduledTask niwa-quiet -User SYSTEM -RunLevel Highest -Force -Action (New-ScheduledTaskAction -Execute powershell.exe -Argument "-NoProfile -Command $off") | Out-Null
Start-ScheduledTask niwa-quiet
do { Start-Sleep 1 } while ((Get-ScheduledTask niwa-quiet).State -ne 'Ready')
Unregister-ScheduledTask niwa-quiet -Confirm:$false
# Windows starts its update service again after a while. With the policy it does nothing then.
$policy = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU'
New-Item -Force $policy | Out-Null
Set-ItemProperty $policy NoAutoUpdate 1
foreach ($name in 'UsoSvc', 'wuauserv', 'edgeupdate', 'edgeupdatem') {
  Set-Service $name -StartupType Disabled
  Stop-Service $name -Force -ErrorAction SilentlyContinue
}
Get-Process MicrosoftEdgeUpdate, MoUsoCoreWorker -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Set-MpPreference -ScanScheduleDay Never -RemediationScheduleDay Never -SignatureScheduleDay Never -SignatureUpdateInterval 0 -SignatureUpdateCatchupInterval 0 -DisableCatchupQuickScan $true -DisableCatchupFullScan $true
# Defender holds a new program for up to 18 seconds, until a server of Microsoft answers. After
# a reset, each program is new again.
Set-MpPreference -MAPSReporting Disabled -SubmitSamplesConsent NeverSend -DisableBlockAtFirstSeen $true
# OneDrive and the tips of Windows open over the program of a check, and take its focus.
Get-Process OneDrive, OneDrive.Sync.Service -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Remove-ItemProperty HKCU:\Software\Microsoft\Windows\CurrentVersion\Run OneDrive -ErrorAction SilentlyContinue
$policy = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\OneDrive'
New-Item -Force $policy | Out-Null
Set-ItemProperty $policy DisableFileSyncNGSC 1
$tips = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager'
foreach ($name in 'SoftLandingEnabled', 'SystemPaneSuggestionsEnabled', 'SilentInstalledAppsEnabled', 'SubscribedContent-338389Enabled') { Set-ItemProperty $tips $name 0 }
$setup = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\UserProfileEngagement'
if (!(Test-Path $setup)) { New-Item $setup | Out-Null }
Set-ItemProperty $setup ScoobeSystemSettingEnabled 0
$quiet = 0
foreach ($i in 1..60) {
  Start-Sleep 2
  $busy = (Get-CimInstance Win32_PerfFormattedData_PerfOS_Processor -Filter "Name='_Total'").PercentProcessorTime
  if ($busy -lt 10) { $quiet++ } else { $quiet = 0 }
  if ($quiet -ge 3) { break }
}
# A reset loads all memory that is not zero. This empties the cache for files, and Windows
# then writes zeros over the free memory.
$system = Add-Type -PassThru -Name Memory -Namespace Niwa -MemberDefinition @'
[DllImport("ntdll.dll")] public static extern int NtSetSystemInformation(int kind, ref int command, int size);
[DllImport("ntdll.dll")] public static extern int RtlAdjustPrivilege(int privilege, bool on, bool thread, out bool was);
'@
$was = $false
[void]$system::RtlAdjustPrivilege(13, $true, $false, [ref]$was) # SeProfileSingleProcessPrivilege
foreach ($command in 3, 4) { # write what changed to the disk, then empty the cache
  $result = $system::NtSetSystemInformation(80, [ref]$command, 4)
  if ($result) { throw "Windows does not empty its cache: $result" }
}
Start-Sleep 15
exit 0`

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
