package main

import (
	"encoding/base64"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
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

// The screen that Lima gives Windows has 800 by 600 pixels.
const windowsScreen = "-device virtio-gpu-pci,xres=1920,yres=1080"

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
	var b []byte
	for _, u := range utf16.Encode([]rune(script)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return windowsSession + "powershell -NoProfile -EncodedCommand " + base64.StdEncoding.EncodeToString(b), nil
}
