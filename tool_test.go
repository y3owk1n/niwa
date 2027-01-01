package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// A mistake in niwa.toml stops niwa before it touches a machine.
func TestCheckReportsMistakes(t *testing.T) {
	for name, c := range map[string]struct{ toml, want string }{
		"no niwa.toml":  {"", "no niwa.toml"},
		"unknown key":   {`nmae = "x"`, "unknown key nmae"},
		"no name":       {`checks = "checks"`, "name is missing"},
		"unusable name": {`name = "my tool"`, "has a space"},
		"no checks":     {`name = "x"`, "names no checks folder"},
		"no machine":    {"name = \"x\"\nchecks = \"checks\"", "name a machine"},
		"no executable": {"name = \"x\"\nchecks = \"checks\"\nmachines = [\"fedora\"]", "chmod +x"},
		"no time":       {"name = \"x\"\ntimeout = 0", "above 0"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, "checks", "deep"), 0o755); err != nil {
				t.Fatal(err)
			}
			if c.toml != "" {
				if err := os.WriteFile(filepath.Join(dir, "niwa.toml"), []byte(c.toml), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(filepath.Join(dir, "checks", "deep")) // found from a folder below
			if err := run([]string{"check"}); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
		})
	}
}

// The files that init writes work as they are, and it never replaces one.
func TestInit(t *testing.T) {
	t.Setenv("NIWA_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "my tool")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := run([]string{"init"}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"check", "typo"}); err == nil || !strings.Contains(err.Error(), "the checks are: works") {
		t.Fatalf("got %v, want an error that lists the check", err)
	}
	if err := os.WriteFile("niwa.toml", []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"init"}); err == nil || !strings.Contains(err.Error(), "niwa.toml exists") {
		t.Fatalf("got %v, want an error that names the file", err)
	}
	if b, err := os.ReadFile("niwa.toml"); err != nil || string(b) != "mine" {
		t.Fatalf("init changed niwa.toml to %q, %v", b, err)
	}
}

// A name that is neither a check nor a machine stops niwa before the build.
func TestCheckReportsTypo(t *testing.T) {
	t.Setenv("NIWA_HOME", t.TempDir())
	dir := t.TempDir()
	if err := errors.Join(
		os.Mkdir(filepath.Join(dir, "checks"), 0o755),
		os.WriteFile(filepath.Join(dir, "checks", "greets"), []byte("#!/bin/sh\n"), 0o755),
		os.WriteFile(filepath.Join(dir, "niwa.toml"), []byte("name = \"x\"\nchecks = \"checks\"\nmachines = [\"fedora\"]\nbuild = \"touch built\""), 0o644),
	); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := run([]string{"check", "greet"}); err == nil || !strings.Contains(err.Error(), "the checks are: greets") {
		t.Fatalf("got %v, want an error that lists the checks", err)
	}
	if _, err := os.Stat("built"); err == nil {
		t.Fatal("the build ran before the mistake was reported")
	}
}

// A command for several machines stops at a wrong name before it touches one.
func TestCommandsReportMistakes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("NIWA_HOME", home)
	t.Setenv("PATH", "/usr/bin:/bin") // no limactl
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"unknown machine":     {[]string{"delete", "fedora", "fedoro"}, "no machine named fedoro"},
		"typo in a machine":   {[]string{"shot", "fedoro"}, "no machine named fedoro"},
		"not built":           {[]string{"run", "--wait", "60", "fedora", "ls"}, "run: niwa create fedora"},
		"no machine":          {[]string{"down"}, "usage: niwa down MACHINE..."},
		"all and a machine":   {[]string{"down", "--all", "fedora"}, "takes no machine"},
		"wait is negative":    {[]string{"find", "--wait", "-1", "fedora", "ff00ff"}, "--wait is"},
		"not a screen size":   {[]string{"screen", "fedora", "big"}, "big is not a scale"},
		"check runs no times": {[]string{"check", "--times", "0"}, "--times is"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := run(c.args); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
			if files, err := os.ReadDir(home); err != nil || len(files) > 0 {
				t.Fatalf("niwa left %v in its folder, %v", files, err)
			}
		})
	}
}

// clean leaves the machines alone, and everything while another niwa works.
func TestClean(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("NIWA_HOME", home)
	keep := []string{"lima/windows/disk", "lima/windows/iso", "lima/half/disk", "lima/half/iso"}
	drop := []string{"cache/fedora-44/a.rpm", "failed/x/fedora/greets/app.log", "shots/gnome.png"}
	for _, f := range append([]string{"lima/windows/win-done-installation"}, append(keep, drop...)...) {
		f = filepath.Join(home, f)
		if err := errors.Join(os.MkdirAll(filepath.Dir(f), 0o755), os.WriteFile(f, make([]byte, 2<<20), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	there := func(files []string, want bool) {
		t.Helper()
		for _, f := range files {
			if _, err := os.Stat(filepath.Join(home, f)); (err == nil) != want {
				t.Errorf("%s: there is %v, want %v", f, err == nil, want)
			}
		}
	}
	unlock, err := machine("fedora").lock()
	if err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"clean"}); err == nil || !strings.Contains(err.Error(), "another niwa uses fedora") {
		t.Fatalf("got %v, want an error that names the busy machine", err)
	}
	there(drop, true)
	unlock()
	if err := run([]string{"clean"}); err != nil {
		t.Fatal(err)
	}
	there(drop, false)
	there(keep, true)
	for f, want := range map[string]int64{"lima/windows/disk": 2 << 20, "lima/windows/iso": 1 << 20, "lima/half/iso": 2 << 20} {
		if i, err := os.Stat(filepath.Join(home, f)); err != nil || i.Size() != want {
			t.Errorf("%s: got %v, %v, want %d bytes", f, i, err, want)
		}
	}
}

// A build that replaces a machine can be cut off. The next command that uses the
// machine then finds the old one, or the new one when that was finished.
func TestCutOffRebuild(t *testing.T) {
	for name, c := range map[string]struct {
		files []string
		want  string
	}{
		"before the new one": {[]string{"replaced/fedora/disk"}, "replaced/fedora/disk"},
		"while it is built":  {[]string{"replaced/fedora/disk", "lima/fedora/disk"}, "replaced/fedora/disk"},
		"after it was built": {[]string{"replaced/fedora/disk", "lima/fedora/disk", "lima/fedora/niwa-signature"}, "lima/fedora/disk"},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("NIWA_HOME", home)
			t.Setenv("PATH", "/usr/bin:/bin") // no limactl
			for _, f := range append(c.files, "lima/_config/user") {
				path := filepath.Join(home, f)
				if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(f), 0o644)); err != nil {
					t.Fatal(err)
				}
			}
			if err := run([]string{"down", "fedora"}); err != nil {
				t.Fatal(err)
			}
			if b, err := os.ReadFile(filepath.Join(home, "lima/fedora/disk")); err != nil || string(b) != c.want {
				t.Fatalf("the machine has the disk %q, %v, want %q", b, err, c.want)
			}
			if _, err := os.Stat(filepath.Join(home, "replaced/fedora")); err == nil {
				t.Fatal("the other machine still takes space")
			}
		})
	}
}

// limactlFake puts a limactl on the PATH that knows the running machines, without saved
// states, and returns the file where it lists what it was asked. It builds nothing.
func limactlFake(t *testing.T, home string, running ...string) (log string) {
	t.Helper()
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	script := "#!/bin/sh\necho \"$*\" >> " + quote(log) + "\ncase $1 in snapshot|stop) exit;; list) ;; *) exit 1;; esac\ncase \"$*\" in\n"
	names := ""
	for _, m := range running {
		script += "*' " + m + "') echo Running; exit;;\n"
		names += "echo '" + m + "\tRunning'\n"
		dir := filepath.Join(home, "lima", m)
		if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, "lima.yaml"), nil, 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "limactl"), []byte(script+"esac\n"+names), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	return log
}

// list tells a build that goes on from one that was cut off.
func TestListBuild(t *testing.T) {
	home := t.TempDir()
	t.Setenv("NIWA_HOME", home)
	limactlFake(t, home, "debian", "fedora")
	unlock, err := machine("debian").lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	var list []struct {
		Name, State, Fix string
		Building         bool
	}
	if err := json.Unmarshal([]byte(output(t, "list", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || !list[0].Building || list[1].Fix != "niwa create --again fedora" {
		t.Errorf("the JSON says %+v", list)
	}
	out := output(t, "list")
	for name, want := range map[string]string{"debian": "another niwa builds it", "fedora": "niwa create --again fedora"} {
		if !regexp.MustCompile("(?m)^" + name + " .*" + want + "$").MatchString(out) {
			t.Errorf("want %q for %s in:\n%s", want, name, out)
		}
	}
}

// The name of a machine means the copy that niwa made for the project of the folder.
// clean deletes such a copy, and no other machine.
func TestOwnCopy(t *testing.T) {
	home, mine, other := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("NIWA_HOME", home)
	t.Setenv("HOME", home)
	log := limactlFake(t, home, "fedora")
	dir := filepath.Join(home, "lima", "fedora-x")
	real, err := filepath.EvalSymlinks(mine)
	if err := errors.Join(err, os.MkdirAll(dir, 0o755),
		os.WriteFile(filepath.Join(dir, "lima.yaml"), nil, 0o644),
		os.WriteFile(filepath.Join(dir, "niwa-owner"), []byte(real+"\nfedora"), 0o644),
		os.WriteFile(filepath.Join(mine, "niwa.toml"), []byte(`name = "x"`), 0o644),
		os.WriteFile(filepath.Join(other, "niwa.toml"), []byte(`name = "x"`), 0o644),
	); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ folder, command, want string }{
		{mine, "down", "fedora-x"},
		{other, "down", "fedora"},
		{other, "clean", "delete --force fedora-x"},
	} {
		if err := os.WriteFile(log, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Chdir(c.folder)
		args := []string{c.command}
		if c.command == "down" {
			args = append(args, "fedora")
		}
		_ = run(args) // the fake deletes nothing
		b, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile("(?m)"+c.want+"$").Match(b) || c.want != "fedora" && regexp.MustCompile("(?m) fedora$").Match(b) {
			t.Errorf("%s in %s: want %q in:\n%s", c.command, c.folder, c.want, b)
		}
	}
}

// check turns off machines that nobody used for an hour when it needs their memory,
// and no other ones.
func TestCheckFreesMemory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("NIWA_HOME", home)
	memory, err := hostMemory()
	if err != nil {
		t.Fatal(err)
	}
	running := []string{"recent", "locked"}
	for i := range int(memory>>33/4) + 1 { // more than fit
		running = append(running, fmt.Sprintf("old-%d", i))
	}
	log := limactlFake(t, home, running...)
	for _, m := range running {
		unlock, err := machine(m).lock()
		if err != nil {
			t.Fatal(err)
		}
		if m == "locked" {
			defer unlock()
		} else {
			unlock()
		}
		if m != "recent" {
			was := time.Now().Add(-2 * time.Hour)
			if err := os.Chtimes(filepath.Join(home, "locks", m), was, was); err != nil {
				t.Fatal(err)
			}
		}
	}
	dir := t.TempDir()
	if err := errors.Join(
		os.Mkdir(filepath.Join(dir, "checks"), 0o755),
		os.WriteFile(filepath.Join(dir, "checks", "greets"), []byte("#!/bin/sh\n"), 0o755),
		os.WriteFile(filepath.Join(dir, "niwa.toml"), []byte("name = \"x\"\nchecks = \"checks\"\nmachines = [\"fedora\"]"), 0o644),
	); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	_ = run([]string{"check"}) // the fake cannot build fedora
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for m, off := range map[string]bool{"old-0": true, "recent": false, "locked": false} {
		if strings.Contains(string(b), "stop --force "+m+"\n") != off {
			t.Errorf("%s: want turned off %v, limactl got:\n%s", m, off, b)
		}
	}
}

// A download that breaks off is tried again, and its error shows once and not for each check.
func TestCheckRepeatsDownload(t *testing.T) {
	if hostReady() != nil {
		t.Skip("this computer cannot run machines")
	}
	t.Setenv("NIWA_HOME", t.TempDir())
	version := qemuVersion
	defer func() { qemuVersion = version }()
	qemuVersion = func() (string, error) { return "QEMU emulator version 11.2.0", nil }
	bin, dir := t.TempDir(), t.TempDir()
	log := filepath.Join(dir, "log")
	limactl := "#!/bin/sh\ncase $* in *' start '*) ;; *) exit;; esac\necho start >> " + quote(log) + `
echo 'time="x" level=fatal msg="failed to download ` + "`http://x/image`" + `: unexpected EOF"'; exit 1`
	files := map[string]string{
		filepath.Join(bin, "limactl"):   limactl,
		filepath.Join(dir, "checks/a"):  "#!/bin/sh\n",
		filepath.Join(dir, "checks/b"):  "#!/bin/sh\n",
		filepath.Join(dir, "niwa.toml"): "name = \"x\"\nchecks = \"checks\"\nmachines = [\"fedora\"]",
	}
	if err := os.Mkdir(filepath.Join(dir, "checks"), 0o755); err != nil {
		t.Fatal(err)
	}
	for file, text := range files {
		if err := os.WriteFile(file, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Chdir(dir)
	out, err := attempt(t, "check")
	if err == nil || strings.Count(out, "FAIL") != 2 || strings.Count(out, "could not download") != 1 {
		t.Errorf("want two failed checks and one reason, got %v:\n%s", err, out)
	}
	if b, _ := os.ReadFile(log); strings.Count(string(b), "start") != 3 {
		t.Errorf("want 3 tries, got:\n%s", b)
	}
}

// output is what a command prints. The command has to succeed.
func output(t *testing.T, args ...string) string {
	t.Helper()
	out, err := attempt(t, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func attempt(t *testing.T, args ...string) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	was := os.Stdout
	os.Stdout = w
	failed := run(args)
	os.Stdout = was
	_ = w.Close()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b), failed
}

// Windows cannot do two things that Linux can, and niwa says so before it
// touches the machine.
func TestWindowsReportsMistakes(t *testing.T) {
	t.Setenv("NIWA_HOME", t.TempDir())
	t.Setenv("NIWA_WINDOWS_ISO", "")
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"no installer":          {[]string{"create", "windows"}, "NIWA_WINDOWS_ISO"},
		"line break in command": {[]string{"run", "windows", "powershell", "a\nb"}, "line break"},
		"option of the command": {[]string{"run", "windows", "powershell", "-NoLogo", "a\nb"}, "line break"}, // not niwa's
	} {
		t.Run(name, func(t *testing.T) {
			if err := run(c.args); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
		})
	}
}

// What a macOS machine cannot do has an error, and a wrong installer stops niwa before it
// makes the machine.
func TestMacReportsMistakes(t *testing.T) {
	t.Setenv("NIWA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	t.Setenv("NIWA_MACOS_IPSW", "missing.ipsw")
	if err := run([]string{"create", "macos"}); err == nil || !strings.Contains(err.Error(), "NIWA_MACOS_IPSW") {
		t.Fatalf("got %v, want an error about the installer", err)
	}
	if err := machine("macos").guest().setMonitors("2"); err == nil || !strings.Contains(err.Error(), "one monitor") {
		t.Fatalf("got %v, want an error about the monitor", err)
	}
	if machine("macos").exists() {
		t.Fatal("the failed build left a machine")
	}
}

// The address of a new macOS machine is in a file of the system, which leaves zeros out.
func TestLease(t *testing.T) {
	const leases = "{\n\tname=a\n\tip_address=192.168.64.7\n\thw_address=1,a:b:c:d:e:f\n}\n{\n\tip_address=192.168.64.3\n\thw_address=1,82:0:4c:59:ec:9\n}\n"
	for card, want := range map[string]string{"82:00:4c:59:ec:09": "192.168.64.3", "0A:0B:0C:0D:0E:0F": "192.168.64.7", "82:00:4c:59:ec:99": ""} {
		if got := leaseOf(leases, card); got != want {
			t.Errorf("%s has %q, want %q", card, got, want)
		}
	}
}

// A tool can bring its own machines, but not replace one of niwa's, because all
// tools share them.
func TestToolMachines(t *testing.T) {
	t.Setenv("NIWA_HOME", t.TempDir())
	for name, c := range map[string]struct{ file, want string }{
		"its own machine": {"mine.sh", "version of QEMU"}, // it was found, and QEMU is asked if it can run it
		"a name niwa has": {"gnome.sh", "rename it"},
		"no such machine": {"other.sh", "no machine named mine"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", "/usr/bin:/bin") // no limactl
			write := func(file, text string) {
				file = filepath.Join(dir, file)
				if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte(text), 0o644)); err != nil {
					t.Fatal(err)
				}
			}
			write("niwa.toml", "name = \"x\"\nrecipes = \"machines\"")
			write("machines/"+c.file, "# Mine.\n# image: debian-13\n# parts: linux\n")
			t.Chdir(dir)
			machine := "mine"
			if c.want == "rename it" {
				machine = "gnome"
			}
			if err := run([]string{"create", machine}); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
		})
	}
}

// An AI names pixels of the smaller picture that it got, and niwa has to click the same
// place on the screen.
func TestActionPlaces(t *testing.T) {
	screen := picture{w: 3840, h: 2160}
	w, h := fit(screen.w, screen.h)
	for name, c := range map[string]struct {
		do   action
		want string
	}{
		"middle":       {action{Do: "click", X: w / 2, Y: h / 2}, "click --monitor 2 kde 1920 1081"},
		"double click": {action{Do: "double_click"}, "click --monitor 2 kde 1 1 double"},
		"off screen":   {action{Do: "click", X: w}, "is not on the screenshot"},
		"drag off":     {action{Do: "drag", ToY: h}, "is not on the screenshot"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := c.do.commands("kde", 2, screen)
			if err != nil {
				got = [][]string{{err.Error()}}
			}
			if line := strings.Join(got[0], " "); !strings.Contains(line, c.want) {
				t.Fatalf("got %q, want %q", line, c.want)
			}
		})
	}
}
