package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// mac is the engine of a macOS machine. For each one that runs, there is a process of niwa
// that owns it, see hostMac.
type mac struct{ m machine }

// A change to one of these is a change to what a saved state fits, see version.
const (
	macMemory              = 8  // GB
	macDisk                = 64 // GB, of which it takes what it uses
	macWidth, macHeight    = 1280, 800
	macDensity             = 80 // pixels per inch. From about 200, macOS draws everything twice as large.
	macUser                = "lab"
	macPassword            = "niwa" // Apple wants four characters
	macShape               = "1"
	macHostCommand         = "mac-host"
	macRelayCommand        = "mac-relay"
	macState, macStateDisk = "memory", "disk"
	macSize                = "size" // of its monitor, in pixels and pixels per inch
)

func (e mac) sshName() string { return "niwa-" + string(e.m) }

func (e mac) diskFile() string { return macStateDisk }

func (e mac) pidFile() string { return "vm.pid" }

// version is the system of this Mac. An update can change what a saved state looks like.
func (e mac) version() (string, error) {
	out, err := exec.Command("sysctl", "-n", "kern.osversion").Output()
	return "macOS " + strings.TrimSpace(string(out)) + " " + macShape, err
}

func (e mac) ready() error {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return errors.New("a macOS machine runs only on a Mac with Apple silicon")
	}
	out, err := exec.Command("sw_vers", "-productVersion").Output()
	if err != nil {
		return err
	}
	if major, _ := strconv.Atoi(strings.Split(strings.TrimSpace(string(out)), ".")[0]); major < 27 {
		return fmt.Errorf("a macOS machine needs macOS 27 or newer on this Mac, which has %s", bytes.TrimSpace(out))
	}
	return nil
}

func (e mac) file(name string) string { return filepath.Join(e.m.dir(), name) }

// savedState is a folder with the disk, the firmware, and the memory. Without the memory,
// the machine was off.
func (m machine) savedState(tag string) string { return filepath.Join(m.dir(), "saved", tag) }

// copyState copies what the machine writes to.
func copyState(from, to string) error {
	for _, name := range []string{"disk", "aux"} {
		_ = os.Remove(filepath.Join(to, name))
		if out, err := exec.Command("cp", shareSpace, filepath.Join(from, name), filepath.Join(to, name)).CombinedOutput(); err != nil {
			return fmt.Errorf("copy its %s: %w\n%s", name, err, out)
		}
	}
	b, err := os.ReadFile(filepath.Join(from, macSize))
	if errors.Is(err, fs.ErrNotExist) { // it has the first one
		return os.RemoveAll(filepath.Join(to, macSize))
	}
	return errors.Join(err, os.WriteFile(filepath.Join(to, macSize), b, 0o644))
}

// monitorSize is the size that the machine in this folder has, or had when it was saved. A load
// sets the monitor to the size in the configuration, and macOS takes another size for a new monitor.
func monitorSize(dir string) (w, h, density int) {
	b, _ := os.ReadFile(filepath.Join(dir, macSize))
	if n, _ := fmt.Sscan(string(b), &w, &h, &density); n != 3 {
		return macWidth, macHeight, macDensity
	}
	return w, h, density
}

func writeMonitorSize(dir string, w, h, density int) error {
	return os.WriteFile(filepath.Join(dir, macSize), fmt.Appendln(nil, w, h, density), 0o644)
}

func (e mac) running() bool {
	if _, err := os.Stat(e.file(e.pidFile())); err != nil { // it is there once the machine runs
		return false
	}
	c, err := net.Dial("unix", e.file("qmp.sock")) // a process that was killed leaves both files
	if err != nil {
		return false
	}
	return c.Close() == nil
}

// boot starts the machine. Apple's own process for the machine ends a moment after the one of
// niwa, and keeps the files locked until then.
func (e mac) boot(how ...string) error {
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(300 * time.Millisecond) {
		err := e.bootOnce(how...)
		if err != nil && strings.Contains(err.Error(), "exceeds the limit") {
			return errors.New("two macOS machines run on this Mac already, and macOS allows no more, turn one off with: niwa down MACHINE")
		}
		if err == nil || !strings.Contains(err.Error(), "Failed to lock") || time.Now().After(end) {
			return err
		}
	}
}

// bootOnce starts the process of the machine, and waits until the machine runs. How is for
// hostMac.
func (e mac) bootOnce(how ...string) error {
	self, err := signed()
	if err != nil {
		return err
	}
	log, err := os.Create(e.file("vm.log"))
	if err != nil {
		return err
	}
	defer log.Close()
	_ = os.Remove(e.file(e.pidFile()))
	c := exec.Command(self, append([]string{macHostCommand, string(e.m)}, how...)...)
	c.Stdout, c.Stderr = log, log
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // ctrl+c in niwa is not for the machine
	if err := c.Start(); err != nil {
		return err
	}
	ended := make(chan struct{})
	go func() { _ = c.Wait(); close(ended) }()
	for {
		if e.running() {
			return e.writeSSH()
		}
		select {
		case <-ended:
			b, _ := os.ReadFile(log.Name())
			return fmt.Errorf("%s: %s", e.m, tail(b, 10))
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// writeSSH has ssh reach the machine through the socket of its process, so neither its
// address nor a firewall matters.
func (e mac) writeSSH() error {
	return os.WriteFile(e.file("ssh.config"), fmt.Appendf(nil, `Host %s
  HostName 127.0.0.1
  User %s
  IdentityFile "%s"
  IdentitiesOnly yes
  ProxyCommand nc -U '%s'
  StrictHostKeyChecking no
  UserKnownHostsFile /dev/null
  LogLevel ERROR
`, e.sshName(), macUser, e.file("key"), e.file("ssh.sock")), 0o644)
}

func (e mac) start() error {
	if err := e.boot("disk"); err != nil {
		return err
	}
	return e.m.waitFor(5*time.Minute, "true")
}

func (e mac) shutDown() error {
	_ = e.m.ssh("sudo shutdown -h now", nil, io.Discard, io.Discard) // the connection can break before the answer
	return e.untilOff(2 * time.Minute)
}

func (e mac) untilOff(limit time.Duration) error {
	for end := time.Now().Add(limit); e.running(); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			return fmt.Errorf("%s does not turn off, look with: niwa shot %s", e.m, e.m)
		}
	}
	return nil
}

func (e mac) discard() error {
	if !e.running() {
		return nil
	}
	if err := e.m.tell("quit"); err != nil {
		return err
	}
	return e.untilOff(20 * time.Second)
}

func (e mac) delete() error { return errors.Join(e.discard(), os.RemoveAll(e.m.dir())) }

func (e mac) tags() (tags []string, err error) {
	dirs, err := os.ReadDir(filepath.Join(e.m.dir(), "saved"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	for _, d := range dirs {
		tags = append(tags, d.Name())
	}
	return tags, err
}

// ask sends the process of the machine a command that QEMU does not have.
func (e mac) ask(command string, args map[string]any) error {
	q, err := e.m.qmp()
	if err != nil {
		return err
	}
	defer q.conn.Close()
	return q.do(command, args)
}

func (e mac) save(tag string) error {
	if e.running() {
		err := e.ask("niwa-save", map[string]any{"tag": tag})
		if err == nil && tag == "base" && e.m.kind() == string(e.m) {
			err = e.keepWork()
		}
		return errors.Join(err, e.discard())
	}
	dir := e.m.savedState(tag)
	return errors.Join(os.RemoveAll(dir), os.MkdirAll(dir, 0o755), copyState(e.m.dir(), dir))
}

// keepWork lets copies start from what macOS did in its first minutes, such as the index of
// Spotlight. A copy then needs a minute less until it is quiet.
func (e mac) keepWork() error {
	if err := e.m.tell("cont"); err != nil {
		return err
	}
	if err := e.shutDown(); err != nil {
		return err
	}
	return e.save("built")
}

func (e mac) load(tag string) error {
	var err error
	if e.running() {
		err = e.ask("niwa-load", map[string]any{"tag": tag})
	} else {
		err = e.boot("load", tag)
	}
	if err == nil || !strings.Contains(err.Error(), notRestored) {
		return err
	}
	_ = e.untilOff(10 * time.Second) // its process ends a moment later, and would pass for a machine that runs
	if strings.Contains(err.Error(), "permission denied") {
		return errors.New("this Mac is locked, and macOS then keeps the saved states of macOS machines encrypted, unlock it and try again")
	}
	return fmt.Errorf("%w\nbuild the machine again with: %s", err, e.m.rebuild())
}

// keepAwake keeps the display on, because this Mac locks itself after it turns off. A saved
// state does not load then.
func keepAwake() (stop func()) {
	c := exec.Command("caffeinate", "-di", "-w", strconv.Itoa(os.Getpid()))
	if c.Start() != nil {
		return func() {}
	}
	return func() { _, _ = c.Process.Kill(), c.Wait() }
}

const notRestored = "load the saved state"

func (e mac) restore(tag string) error { return copyState(e.m.savedState(tag), e.m.dir()) }

func (e mac) drop(tag string) error { return os.RemoveAll(e.m.savedState(tag)) }

// copyTo makes another machine from the built disk. A Mac has an identity, and two with the
// same one cannot run together. A saved state loads only with its own, so the copy has none
// until it has booted, see ready.
func (e mac) copyTo(to machine) error {
	self, err := signed()
	if err != nil {
		return err
	}
	built := to.savedState("built")
	if err := errors.Join(os.MkdirAll(built, 0o755), copyState(e.m.savedState("built"), built), copyState(built, to.dir())); err != nil {
		return err
	}
	for _, name := range []string{"model", "key", "key.pub", filepath.Base(e.m.signature())} {
		if out, err := exec.Command("cp", "-p", e.file(name), to.dir()).CombinedOutput(); err != nil {
			return fmt.Errorf("copy its %s: %w\n%s", name, err, out)
		}
	}
	if out, err := exec.Command(self, macHostCommand, string(to), "identity").CombinedOutput(); err != nil {
		return fmt.Errorf("give %s an identity: %w\n%s", to, err, out)
	}
	return nil
}

func (e mac) view(q *qmp) error { return q.do("niwa-view", nil) }

// create installs macOS, makes the user, and turns off what protects the system. That
// protection keeps even root from giving a program the permission to control the screen.
func (e mac) create(stop context.Context, how plan) error {
	image, err := macImage(stop, how.config)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(e.m.dir(), 0o700); err != nil {
		return err
	}
	self, err := signed()
	if err != nil {
		return err
	}
	if out, err := exec.CommandContext(stop, self, macHostCommand, string(e.m), "install", image).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w\n%s", e.m, err, tail(out, 10))
	}
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "niwa", "-f", e.file("key")).CombinedOutput(); err != nil {
		return fmt.Errorf("make a key for ssh: %w\n%s", err, out)
	}
	if err := e.boot("first"); err != nil {
		return err
	}
	if err := e.letIn(stop); err != nil {
		return err
	}
	if err := e.unprotect(); err != nil {
		return err
	}
	return e.start()
}

// unprotect turns System Integrity Protection off. Only a person in the recovery system can
// do that, so niwa reads its screen and types.
func (e mac) unprotect() error {
	// Or the recovery system of a new machine asks for a language.
	if err := e.m.ssh("sudo nvram prev-lang:kbd=en-US:0", nil, io.Discard, io.Discard); err != nil {
		return err
	}
	if err := e.shutDown(); err != nil {
		return err
	}
	if err := e.boot("recovery"); err != nil {
		return err
	}
	see := func(text string) func() error {
		return func() error { _, err := e.m.findText(1, text, 3*time.Minute); return err }
	}
	click := func(text string) func() error {
		return func() error { return e.m.clickText(1, text, "left", 3*time.Minute) }
	}
	key := func(combo string) func() error { return func() error { return e.m.key(combo) } }
	enter := func(text string) func() error { return func() error { return e.m.typeText(text + "\n") } }
	larger := key("super+=") // the small text of the terminal is hard to read
	for _, step := range []func() error{
		click("Options"), click("Continue"), see("Utilities"),
		key("super+shift+t"), see("bash"), larger, larger, larger, larger,
		enter("csrutil disable"), see("y/n"), enter("y"), see("password"), enter(macPassword), see("Protection is off"),
		enter("halt"),
	} {
		if err := step(); err != nil {
			file := filepath.Join(home(), "shots", string(e.m)+"-recovery.png")
			if os.MkdirAll(filepath.Dir(file), 0o755) == nil && e.m.shot(1, file) == nil {
				err = fmt.Errorf("%w\nsee %s", err, file)
			}
			return fmt.Errorf("turn off the protection of macOS: %w", err)
		}
	}
	return e.untilOff(time.Minute)
}

// letIn gives the new user niwa's key and sudo without a password. Until the relay runs, the
// machine is only there on the network.
func (e mac) letIn(stop context.Context) error {
	address, err := os.ReadFile(e.file("address"))
	if err != nil {
		return err
	}
	key, err := os.ReadFile(e.file("key.pub"))
	if err != nil {
		return err
	}
	answer := e.file("password")
	if err := os.WriteFile(answer, []byte("#!/bin/sh\necho "+macPassword+"\n"), 0o700); err != nil {
		return err
	}
	defer os.Remove(answer)
	program, err := os.Executable()
	if err != nil {
		return err
	}
	self, err := os.Open(program)
	if err != nil {
		return err
	}
	defer self.Close()
	var said []byte
	for end := time.Now().Add(5 * time.Minute); ; time.Sleep(time.Second) {
		if ip := leased(string(address)); ip != "" {
			if _, err := self.Seek(0, io.SeekStart); err != nil {
				return err
			}
			c := exec.CommandContext(stop, "ssh", "-o", "ConnectTimeout=5", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-o", "LogLevel=ERROR",
				"-o", "PubkeyAuthentication=no", "-o", "NumberOfPasswordPrompts=1", macUser+"@"+ip, fmt.Sprintf(macLetIn, strings.TrimSpace(string(key)), macUser, macPassword))
			c.Env = append(os.Environ(), "SSH_ASKPASS="+answer, "SSH_ASKPASS_REQUIRE=force", "DISPLAY=none")
			c.Stdin = self
			if said, err = c.CombinedOutput(); err == nil {
				break
			}
		}
		if stop.Err() != nil || time.Now().After(end) {
			return fmt.Errorf("%s does not let niwa in after its install: %w\n%s\nlook with: niwa shot %s", e.m, errors.Join(err, stop.Err()), tail(said, 5), e.m)
		}
	}
	return e.m.waitFor(time.Minute, "true")
}

// macLetIn gets this program on its input, and has the system keep it running as the relay.
const macLetIn = `set -e
mkdir -p ~/.ssh; echo '%[1]s' > ~/.ssh/authorized_keys; chmod 700 ~/.ssh
cat > /tmp/niwa-relay
echo %[3]s | sudo -S sh -ec '
echo "%[2]s ALL=(ALL) NOPASSWD: ALL" > /etc/sudoers.d/niwa
printf "PasswordAuthentication no\\nKbdInteractiveAuthentication no\\n" > /etc/ssh/sshd_config.d/000-niwa.conf
mkdir -p /usr/local/libexec
mv /tmp/niwa-relay /usr/local/libexec/niwa-relay
chown root:wheel /usr/local/libexec/niwa-relay; chmod 755 /usr/local/libexec/niwa-relay
cat > /Library/LaunchDaemons/niwa.relay.plist <<END
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>Label</key><string>niwa.relay</string>
<key>ProgramArguments</key><array><string>/usr/local/libexec/niwa-relay</string><string>mac-relay</string></array>
<key>RunAtLoad</key><true/><key>KeepAlive</key><true/>
</dict></plist>
END
launchctl bootstrap system /Library/LaunchDaemons/niwa.relay.plist'
`

// leased is the address that this Mac gave to the network card of a machine.
func leased(card string) (ip string) {
	b, _ := os.ReadFile("/var/db/dhcpd_leases")
	return leaseOf(string(b), card)
}

// leaseOf reads the file of the leases, which writes 0a as a. The newest lease is first.
func leaseOf(leases, card string) (ip string) {
	short := func(card string) string {
		parts := strings.Split(strings.ToLower(card), ":")
		for i, p := range parts {
			if len(p) == 2 {
				parts[i] = strings.TrimPrefix(p, "0")
			}
		}
		return strings.Join(parts, ":")
	}
	for block := range strings.SplitSeq(leases, "}") {
		at, its := "", false
		for line := range strings.Lines(block) {
			name, value, _ := strings.Cut(strings.TrimSpace(line), "=")
			switch name {
			case "ip_address":
				at = value
			case "hw_address":
				its = short(strings.TrimPrefix(value, "1,")) == short(card)
			}
		}
		if its && at != "" {
			return at
		}
	}
	return ""
}

// macImage is the installer that the user has, or the newest one of Apple. It has 25 GB, so
// it stays for the next build until niwa clean.
func macImage(stop context.Context, own string) (path string, err error) {
	if own != "" {
		return own, nil
	}
	address, err := askNewestMac()
	if err != nil {
		return "", err
	}
	path = filepath.Join(macDownloads(), filepath.Base(address))
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if err := errors.Join(os.MkdirAll(macDownloads(), 0o755), os.WriteFile(filepath.Join(macDownloads(), "url"), []byte(address), 0o644)); err != nil {
		return "", err
	}
	for tries := 0; ; tries++ {
		if err = fetch(stop, address, path+".part"); err == nil {
			return path, os.Rename(path+".part", path)
		}
		if tries == 5 || stop.Err() != nil {
			return "", fmt.Errorf("could not download %s: %w\ncheck your connection, then try again, it goes on from where it was", address, err)
		}
		time.Sleep(2 * time.Second)
	}
}

func macDownloads() string { return filepath.Join(home(), "cache", "macos") }

// fetch downloads what the file does not have yet.
func fetch(stop context.Context, address, path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	i, err := f.Stat()
	if err != nil {
		return err
	}
	ask, err := http.NewRequestWithContext(stop, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	ask.Header.Set("Range", fmt.Sprintf("bytes=%d-", i.Size()))
	answer, err := http.DefaultClient.Do(ask)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	switch answer.StatusCode {
	case http.StatusRequestedRangeNotSatisfiable: // it has all
		return nil
	case http.StatusPartialContent:
	default:
		return errors.New("the server says " + answer.Status)
	}
	_, err = io.Copy(f, answer.Body)
	return err
}

func (e mac) download() (address string, got int64) {
	b, err := os.ReadFile(filepath.Join(macDownloads(), "url"))
	if err != nil {
		return "", 0
	}
	i, err := os.Stat(filepath.Join(macDownloads(), filepath.Base(string(b))+".part"))
	if err != nil || time.Since(i.ModTime()) > time.Minute {
		return "", 0
	}
	return string(b), i.Size()
}

// askNewestMac asks in another process, because only a signed one can.
func askNewestMac() (string, error) {
	self, err := signed()
	if err != nil {
		return "", err
	}
	var said bytes.Buffer
	c := exec.Command(self, macHostCommand, "macos", "newest")
	c.Stderr = &said
	out, err := c.Output()
	if err != nil {
		return "", fmt.Errorf("%w\n%s", err, said.Bytes())
	}
	return strings.TrimSpace(string(out)), nil
}
