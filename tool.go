package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"
)

// A tool is what niwa.toml describes: the project under test.
type tool struct {
	Name     string
	Build    string   // runs on this computer, in the folder of niwa.toml
	Files    []string // copied to /opt/NAME, which is on PATH
	Prepare  string   // runs once per machine, and the result is saved
	Checks   string   // folder of executables
	Timeout  int      // seconds that a check or prepare can take
	Machines []string // what check runs on when no machine is named
	Recipes  string   // folder of the tool's own machines
	dir      string
}

var errNoTool = errors.New("no niwa.toml in this folder or above it, write one with: niwa init")

// anyTool is for files that need no niwa.toml. Without one, they go to a folder of their own.
func anyTool() (*tool, error) {
	t, err := loadTool()
	if errors.Is(err, errNoTool) {
		return &tool{Name: "files"}, nil
	}
	return t, err
}

func loadTool() (*tool, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	for {
		file := filepath.Join(dir, "niwa.toml")
		if _, err := os.Stat(file); err == nil {
			t := &tool{dir: dir, Timeout: 600}
			meta, err := toml.DecodeFile(file, t)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
			if u := meta.Undecoded(); len(u) > 0 {
				return nil, fmt.Errorf("%s: unknown key %s", file, u[0])
			}
			if t.Name == "" || strings.ContainsAny(t.Name, "/ '") {
				return nil, fmt.Errorf("%s: name is missing or has a space, slash or quote", file)
			}
			if t.Timeout <= 0 {
				return nil, fmt.Errorf("%s: timeout is a number of seconds above 0", file)
			}
			return t, nil
		}
		if dir == filepath.Dir(dir) {
			return nil, errNoTool
		}
		dir = filepath.Dir(dir)
	}
}

const firstTool = `name = "%[1]s"
# Runs on this computer. The machines have the same kind of processor.
# build = "CGO_ENABLED=0 GOOS=linux go build -o build/%[1]s ."
# Copied to the machine, to a folder on its PATH.
# files = ["build/%[1]s"]
checks = "checks"
machines = ["fedora"]
`

const firstCheck = `#!/bin/bash
# Runs on this computer. $1 is the name of the machine.
set -euo pipefail
out=$(niwa run "$1" uname) # run your tool here
[ "$out" = Linux ] || { echo "want Linux, got $out"; exit 1; }
`

// initTool writes a niwa.toml and a check that passes, and replaces no file.
func initTool() error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	name := regexp.MustCompile(`[^A-Za-z0-9._-]+`).ReplaceAllString(filepath.Base(dir), "-")
	files := []struct {
		path, text string
		mode       os.FileMode
	}{
		{"niwa.toml", fmt.Sprintf(firstTool, name), 0o644},
		{"checks/works", firstCheck, 0o755},
	}
	for _, f := range files {
		if _, err := os.Lstat(f.path); err == nil {
			return fmt.Errorf("%s exists", f.path)
		}
	}
	if err := os.MkdirAll("checks", 0o755); err != nil {
		return err
	}
	for _, f := range files {
		if err := os.WriteFile(f.path, []byte(f.text), f.mode); err != nil {
			return err
		}
		fmt.Println(f.path)
	}
	say("", "run the check with: niwa check")
	return nil
}

// command runs something of the tool's on this computer, with niwa on PATH.
func (t *tool) command(ctx context.Context, name string, args ...string) (*exec.Cmd, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	c := exec.CommandContext(ctx, name, args...)
	c.Dir = t.dir
	c.Env = append(os.Environ(), "PATH="+filepath.Dir(self)+":"+os.Getenv("PATH"))
	return c, nil
}

func (t *tool) build() error {
	if t.Build == "" {
		return nil
	}
	c, err := t.command(context.Background(), "bash", "-euc", t.Build)
	if err != nil {
		return err
	}
	c.Stdout, c.Stderr = os.Stderr, os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("the build of niwa.toml failed: %w", err)
	}
	return nil
}

func (t *tool) push(m machine) error {
	if len(t.Files) == 0 {
		return nil
	}
	paths := make([]string, 0, len(t.Files))
	for _, f := range t.Files {
		path := os.ExpandEnv(f)
		if !filepath.IsAbs(path) {
			path = filepath.Join(t.dir, path)
		}
		paths = append(paths, path)
	}
	return t.copyIn(m, paths)
}

// folder is where the files of the tool are on a machine.
func (t *tool) folder(m machine) string {
	if m.windows() {
		return `C:\opt\` + t.Name
	}
	return "/opt/" + t.Name
}

// copyIn puts files and folders in the folder of the tool on the machine.
func (t *tool) copyIn(m machine, paths []string) error {
	var pack, names []string
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("cannot copy %s to %s: %w", path, m, errors.Unwrap(err))
		}
		pack = append(pack, "-C", filepath.Dir(path), filepath.Base(path))
		names = append(names, filepath.Base(path))
	}
	// Removing the old copy first lets a running program be replaced.
	dir := t.folder(m)
	script := "sudo mkdir -p " + dir + " && cd " + dir + " && sudo rm -rf --"
	for _, n := range names {
		script += " " + quote(n)
	}
	script += " && sudo tar --no-same-owner -xf - && sudo chmod -R a+rX ."
	if m.windows() {
		script = `(mkdir "` + dir + `"`
		for _, n := range names {
			script += fmt.Sprintf(` & rmdir /s /q "%[1]s\%[2]s" & del /q "%[1]s\%[2]s"`, dir, n)
		}
		script += `) 2>nul & tar -xf - -C "` + dir + `"`
	}
	if err := m.unpack(pack, script); err != nil {
		return fmt.Errorf("cannot copy %s to %s: %w", strings.Join(names, ", "), m, err)
	}
	return nil
}

// unpack packs files with tar, and gives them to a script on the machine.
func (m machine) unpack(files []string, script string) error {
	tar := exec.Command("tar", append([]string{"--no-xattrs", "-cf", "-"}, files...)...)
	tar.Env = append(os.Environ(), "COPYFILE_DISABLE=1")
	var tarSaid, said bytes.Buffer
	tar.Stderr = &tarSaid
	out, err := tar.StdoutPipe()
	if err != nil {
		return err
	}
	if err := tar.Start(); err != nil {
		return err
	}
	if err = m.ssh(script, out, io.Discard, &said); err != nil {
		_ = out.Close() // tar would wait forever for someone to read the rest
		_ = tar.Wait()
	} else if err = tar.Wait(); err != nil {
		said = tarSaid
	}
	if text := strings.TrimSpace(said.String()); err != nil && text != "" {
		err = fmt.Errorf("%w\n%s", err, text)
	}
	return err
}

var errStopped = errors.New("stopped by ctrl+c")

// untilStopped ends at the first ctrl+c. The second one then ends niwa at once.
func untilStopped() (ctx context.Context, done func()) {
	ctx, done = signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, done)
	return ctx, done
}

// script runs one of the tool's executables on this computer, with the
// machine's name as its argument. Nothing that it started outlives it, because that
// could still click in the next check.
func (t *tool) script(stop context.Context, m machine, path string, env ...string) (string, error) {
	limit := time.Duration(t.Timeout) * time.Second
	ctx, cancel := context.WithTimeout(stop, limit)
	defer cancel()
	c, err := t.command(ctx, path, m.called())
	if err != nil {
		return "", err
	}
	c.Env = append(append(c.Env, "NIWA_RECIPE="+m.kind(), ownMachine+"="+m.called()+"="+string(m)), env...)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGTERM) }
	c.WaitDelay = time.Second // what it started can keep the output open
	out, err := c.CombinedOutput()
	if c.Process != nil {
		_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	}
	if errors.Is(err, exec.ErrWaitDelay) { // the script itself succeeded
		err = nil
	}
	if stop.Err() != nil {
		err = errStopped
	} else if ctx.Err() != nil {
		err = fmt.Errorf("stopped after %s, for more time set timeout in niwa.toml", limit)
	}
	return strings.TrimSpace(string(out)), err
}

// prepare builds a missing machine, and names the saved state that the tool's
// checks start from. The first time it runs the tool's prepare script and saves
// the result. A changed script counts as a first time.
func (t *tool) prepare(stop context.Context, m machine) (tag string, err error) {
	if err := m.ready(); err != nil {
		return "", err
	}
	if t.Prepare == "" {
		return "base", nil
	}
	path := filepath.Join(t.dir, t.Prepare)
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	tag = fmt.Sprintf("%s-%x", t.Name, sha256.Sum256(b))[:len(t.Name)+9]
	tags, err := m.tags()
	if err != nil || slices.Contains(tags, tag) {
		return tag, err
	}
	say(string(m), "running %s", t.Prepare)
	_, done := m.busy("running " + t.Prepare)
	defer done()
	if err := t.fresh(m, "base"); err != nil {
		return "", err
	}
	if out, err := t.script(stop, m, path); err != nil {
		return "", fmt.Errorf("%s failed on %s: %w\n%s", t.Prepare, m, err, out)
	}
	for _, old := range tags { // each takes about 1 GB
		if strings.HasPrefix(old, t.Name+"-") {
			if err := m.lima("snapshot", "delete", string(m), "--tag", old); err != nil {
				return "", err
			}
		}
	}
	return tag, m.save(tag)
}

// fresh resets a machine and copies the tool in.
func (t *tool) fresh(m machine, tag string) error {
	if err := m.reset(tag); err != nil {
		return err
	}
	return t.push(m)
}

func up(m machine) error {
	t, err := loadTool()
	if err != nil {
		return err
	}
	if err := t.build(); err != nil {
		return err
	}
	stop, done := untilStopped()
	defer done()
	_, ended := m.busy("resetting it and copying the tool in")
	defer ended()
	tag, err := t.prepare(stop, m)
	if err != nil {
		return err
	}
	if err := t.fresh(m, tag); err != nil {
		return err
	}
	ended()
	fmt.Println(m)
	return nil
}

// idle is how long nobody used a machine that niwa check may turn off.
const idle = time.Hour

// A room holds the machines that run at the same time. All of them together get
// half of this computer's memory, and there are never more than three.
type room struct {
	sync.Mutex
	left        sync.Cond
	size, taken int // GB
	machines    int
	waiting     int
}

func newRoom() *room {
	r := &room{size: 16}
	if bytes, err := hostMemory(); err == nil {
		r.size = int(bytes >> 30 / 2)
	}
	r.left.L = r
	return r
}

// share leaves the memory of the other running machines to them. When the need, in GB,
// then does not fit, it first turns off those that are idle, the longest one first.
func (r *room) share(need int, own []string) error {
	names, state, err := status()
	if err != nil {
		return err
	}
	names = slices.DeleteFunc(names, func(m machine) bool { return state[m] != "Running" || slices.Contains(own, string(m)) })
	last := map[machine]time.Time{}
	for _, m := range names {
		last[m] = m.lastUse()
		r.size -= m.memory()
	}
	slices.SortFunc(names, func(a, b machine) int { return last[a].Compare(last[b]) })
	var stay []string
	for _, m := range names {
		if unlock, err := m.tryLock(); err == nil {
			if need > r.size && time.Since(last[m]) > idle && m.discard() == nil {
				say(string(m), "turned off to free its memory, nobody used it for an hour")
				r.size += m.memory()
				unlock()
				continue
			}
			unlock()
		}
		stay = append(stay, string(m))
	}
	if len(own) > 1 && len(stay) > 0 && need > r.size {
		say("", "fewer machines run at the same time, because these are on too: %s", strings.Join(stay, ", "))
	}
	return nil
}

func (r *room) fits(gb int) bool { return r.machines < 3 && r.taken+gb <= r.size }

// enter waits until the machine fits. One that never fits runs alone.
func (r *room) enter(gb int) (leave func()) {
	r.Lock()
	defer r.Unlock()
	r.waiting++
	for r.machines > 0 && !r.fits(gb) {
		r.left.Wait()
	}
	r.waiting--
	return r.add(gb)
}

// tryEnter is enter for a machine that only makes the checks faster. It returns nil when
// there is no room now, or when another machine waits for it.
func (r *room) tryEnter(gb int) (leave func()) {
	r.Lock()
	defer r.Unlock()
	if r.waiting > 0 || !r.fits(gb) {
		return nil
	}
	return r.add(gb)
}

func (r *room) add(gb int) (leave func()) {
	r.machines++
	r.taken += gb
	return func() {
		r.Lock()
		defer r.Unlock()
		r.machines--
		r.taken -= gb
		r.left.Broadcast()
	}
}

// skipped is the exit code of a check that does not fit the machine. Automake and
// others use the same one.
const skipped = 77

// options are the flags of niwa check.
type options struct {
	times, jobs  int
	failed, json bool
	building     func() (built func()) // called before the build, and what it returns after it
}

// check runs every check on every machine, or the named ones. Machines run at
// the same time. Each check starts from a freshly reset machine. With again, it runs
// only what failed the last time. With jobs, copies of a machine share its checks.
func check(args []string, o options) error {
	t, err := loadTool()
	if err != nil {
		return err
	}
	all, err := t.checks()
	if err != nil {
		return err
	}
	var names, machines []string
	for _, a := range args {
		if slices.Contains(all, a) {
			names = append(names, a)
		} else {
			machines = append(machines, a)
		}
	}
	if len(names) == 0 {
		names = all
	}
	if len(machines) == 0 {
		machines = t.Machines
	}
	if len(machines) == 0 {
		return errors.New("name a machine, or list some under machines in niwa.toml")
	}
	if len(all) == 0 {
		return fmt.Errorf("%s has no executable file, make each check one with: chmod +x", filepath.Join(t.dir, t.Checks))
	}
	for _, name := range machines {
		if err := machine(name).known(); err != nil {
			if near := closest(name, all); near != "" {
				err = fmt.Errorf("no check named %s, did you mean %s?", name, near)
			}
			return fmt.Errorf("%w\nthe checks are: %s", err, strings.Join(all, ", "))
		}
	}
	due := map[string][]string{} // the checks of each machine
	for _, name := range machines {
		for _, c := range names {
			if _, err := os.Stat(t.failure(machine(name), c)); err == nil || !o.failed {
				due[name] = append(due[name], c)
			}
		}
	}
	if machines = slices.DeleteFunc(slices.Clone(machines), func(name string) bool { return due[name] == nil }); len(machines) == 0 {
		if o.json {
			return printJSON(report{Results: []result{}})
		}
		fmt.Println("nothing failed the last time")
		return nil
	}
	for _, name := range machines {
		if why := machine(name).outdated(); why != "" {
			say(name, "%s, run: %s", why, machine(name).rebuild())
		}
	}
	built := func() {}
	if o.building != nil {
		built = o.building()
	}
	err = t.build()
	if built(); err != nil {
		return err
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	failed, begin := 0, time.Now()
	verdicts := map[[2]string][]string{} // of a machine and a check
	room, total, most := newRoom(), 0, 0
	var mine []string
	for _, name := range machines {
		total += machine(name).memory()
		most += machine(name).memory() * min(o.jobs, o.times*len(due[name]))
		mine = append(mine, string(own(name)))
	}
	if err := room.share(most, mine); err != nil {
		return err
	}
	crowded := len(machines) > 3 || total > room.size
	stop, done := untilStopped()
	defer done()
	runs := 0
	for _, checks := range due {
		runs += len(checks) * o.times
	}
	wide, wideCheck := columns(machines), max(18, columns(names))
	results := []result{}
	count := func(verdict string) (n int) { // needs mu
		for _, r := range results {
			if r.Result == verdict {
				n++
			}
		}
		return n
	}
	tally := func(s style) string { // needs mu
		var parts []string
		for _, p := range [][3]string{{"FAIL", "failed", red}, {"PASS", "passed", green}, {"SKIP", "skipped", yellow}} {
			if n := count(p[0]); n > 0 {
				parts = append(parts, s.paint(p[2], fmt.Sprintf("%d %s", n, p[1])))
			}
		}
		return strings.Join(parts, ", ")
	}
	noun := "check"
	if runs != 1 {
		noun = "checks"
	}
	bar, end := busy("", fmt.Sprintf("%d %s", runs, noun))
	defer end()
	var saving sync.Mutex // the same check can fail on two copies at once
	// one runs a check, and tells whether it failed.
	one := func(m machine, tag string, broken error, name, c string, start time.Time) bool {
		if broken == nil && !toErr.live {
			say("", "RUN   %-*s %s", wide, name, c)
		}
		_, done := busy(string(m)+" "+c, fmt.Sprintf("%-*s %-*s", wide, name, wideCheck, c))
		defer done()
		err, out, skip, ran := broken, "", false, false
		if err == nil {
			err = t.fresh(m, tag)
		}
		steps, begun := "", time.Now()
		if err == nil {
			steps, err = os.MkdirTemp("", "niwa-steps")
		}
		if err == nil {
			ran = true
			out, err = t.script(stop, m, filepath.Join(t.dir, t.Checks, c), stepsFolder+"="+steps)
			if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() == skipped {
				skip, err = true, nil
			}
		}
		defer os.RemoveAll(steps)
		if stop.Err() != nil { // the check has no result
			return true
		}
		saving.Lock()
		defer saving.Unlock()
		key, left := [2]string{name, c}, t.failure(machine(name), c)
		if err != nil {
			err = errors.Join(err, os.RemoveAll(left), os.MkdirAll(left, 0o755))
		} else if !slices.Contains(verdicts[key], "FAIL") { // with --times, a pass does not undo a failure
			err = os.RemoveAll(left)
		}
		if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
			out += "\n" + err.Error()
		} else if err != nil && out == "" {
			out = "it printed nothing, and ended with " + exit.Error()
		}
		if err != nil && ran {
			out += t.evidence(m, left)
			if file := story(steps, left, begun); file != "" {
				out += "\nsee " + file
			}
		}
		mu.Lock()
		defer mu.Unlock()
		verdict := "PASS"
		if skip {
			verdict = "SKIP"
		} else if err != nil {
			verdict = "FAIL"
			failed++
			out = strings.TrimSpace(out)
		}
		verdicts[key] = append(verdicts[key], verdict)
		r := result{name, c, verdict, tenths(time.Since(start).Seconds()), "", ""}
		if verdict != "PASS" {
			r.Output = out
		}
		if verdict == "FAIL" {
			r.Evidence = left
		}
		results = append(results, r)
		done()
		to, paper := os.Stdout, toOut
		if o.json { // which has stdout for itself
			to, paper = os.Stderr, toErr
		}
		line := fmt.Sprintf("%s  %-*s %-*s %s\n", paper.paint(colourOf[verdict], verdict), wide, name, wideCheck, c, paper.paint(dim, fmt.Sprintf("%5.1fs", r.Seconds)))
		if verdict != "PASS" && out != "" {
			line += "      " + strings.ReplaceAll(out, "\n", "\n      ") + "\n"
		}
		write(to, line)
		bar.says(tally(style{}))
		return err != nil
	}
	for _, name := range machines {
		wg.Go(func() {
			gb := machine(name).memory()
			defer room.enter(gb)()
			if stop.Err() != nil {
				return
			}
			keep := false // somebody may want to look at what the last check left
			m, unlock, broken := t.take(machine(name), &keep)
			tag := ""
			if broken == nil {
				defer unlock()
				// All of them left on would fill the memory.
				if crowded && !m.running() {
					defer func() { _ = m.discard() }()
				}
			}
			queue := make(chan string, o.times*len(due[name]))
			for _, c := range slices.Repeat(due[name], o.times) {
				queue <- c
			}
			close(queue)
			var copies sync.WaitGroup
			defer copies.Wait()
			number := 1
			for c := range queue {
				if stop.Err() != nil {
					return
				}
				start := time.Now()
				if tag == "" && broken == nil {
					tag, broken = t.prepare(stop, m)
				}
				for broken == nil && number < o.jobs && len(queue) > 0 {
					leave := room.tryEnter(gb)
					if leave == nil {
						break
					}
					number++
					extra, drop, err := t.jobCopy(m, number)
					if err != nil {
						leave()
						say(name, "its checks run one after another, no copy for them: %v", err)
						number = o.jobs
						break
					}
					copies.Go(func() {
						defer leave()
						defer drop()
						for c := range queue {
							if stop.Err() != nil {
								return
							}
							one(extra, tag, nil, name, c, time.Now())
						}
					})
				}
				keep = one(m, tag, broken, name, c, start)
			}
		})
	}
	wg.Wait()
	end()
	seconds := time.Since(begin).Seconds()
	if o.json {
		if err := printJSON(report{count("PASS"), count("FAIL"), count("SKIP"), tenths(seconds), results}); err != nil {
			return err
		}
	} else if len(machines) > 1 || o.times > 1 {
		summary(machines, names, verdicts)
	}
	if stop.Err() != nil {
		if failed == 0 {
			return errStopped
		}
		return fmt.Errorf("%w, %d failed before that", errStopped, failed)
	}
	result := fmt.Sprintf("%s in %s", tally(toErr), elapsed(time.Since(begin)))
	if failed > 0 {
		return errors.New(result)
	}
	say("", "%s", result)
	return nil
}

// watch runs the checks again after each change in the project, until ctrl+c.
func watch(args []string, o options) error {
	t, err := loadTool()
	if err != nil {
		return err
	}
	var seen map[string]time.Time
	// A build can write into the project, which is no change of yours. What it writes, it
	// also wrote the last time. Any other file that changes meanwhile, you saved.
	var writes []string
	o.building = func() func() {
		before := t.sources()
		return func() {
			after := t.sources()
			last := writes
			writes, seen = changes(before, after), after
			for _, f := range writes {
				if at, old := before[f]; old && !slices.Contains(last, f) {
					seen[f] = at // so the wait below ends at once
				}
			}
		}
	}
	for {
		seen = t.sources()
		if err := check(args, o); errors.Is(err, errStopped) {
			return err
		} else if err != nil {
			say("niwa", "%v", err)
		}
		_, done := busy("", "waiting for a change in "+t.dir)
		if !toErr.live {
			say("", "waiting for a change in %s", t.dir)
		}
		changed := ""
		for ; changed == ""; time.Sleep(300 * time.Millisecond) {
			if all := changes(seen, t.sources()); all != nil {
				changed = all[0]
			}
		}
		time.Sleep(200 * time.Millisecond) // an editor can save several files
		done()
		say("", "\n%s changed", toErr.paint(bold, changed))
	}
}

// changes names the files that differ.
func changes(was, is map[string]time.Time) (names []string) {
	for f, at := range is {
		if old, ok := was[f]; !ok || !old.Equal(at) {
			names = append(names, f)
		}
	}
	for f := range was {
		if _, ok := is[f]; !ok {
			names = append(names, f)
		}
	}
	return names
}

// sources are the files of the project, and when each one changed. Those that git ignores
// are left out, because a build writes them.
func (t *tool) sources() map[string]time.Time {
	all := map[string]time.Time{}
	add := func(path string) {
		if i, err := os.Stat(path); err == nil && !i.IsDir() {
			name, _ := filepath.Rel(t.dir, path)
			all[name] = i.ModTime()
		}
	}
	git := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	git.Dir = t.dir
	if out, err := git.Output(); err == nil {
		for name := range strings.SplitSeq(strings.Trim(string(out), "\x00"), "\x00") {
			add(filepath.Join(t.dir, name))
		}
		return all
	}
	_ = filepath.WalkDir(t.dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			add(path)
		}
		return nil
	})
	return all
}

var colourOf = map[string]string{"PASS": green, "FAIL": red, "SKIP": yellow}

// A report is what niwa check --json prints.
type report struct {
	Passed  int      `json:"passed"`
	Failed  int      `json:"failed"`
	Skipped int      `json:"skipped"`
	Seconds float64  `json:"seconds"`
	Results []result `json:"results"`
}

type result struct {
	Machine  string  `json:"machine"`
	Check    string  `json:"check"`
	Result   string  `json:"result"` // PASS, FAIL, or SKIP
	Seconds  float64 `json:"seconds"`
	Output   string  `json:"output,omitempty"`
	Evidence string  `json:"evidence,omitempty"` // a folder
}

func printJSON(v any) error {
	to := json.NewEncoder(os.Stdout)
	to.SetEscapeHTML(false)
	to.SetIndent("", "  ")
	return to.Encode(v)
}

func tenths(seconds float64) float64 { return math.Round(seconds*10) / 10 }

// summary prints a table with a row for each machine and a column for each check. A
// check that ran several times shows how many of them passed.
func summary(machines, checks []string, verdicts map[[2]string][]string) {
	row := func(first string, cell func(check string) (text, colour string)) {
		line := fmt.Sprintf("%-*s", columns(machines), first)
		for _, c := range checks {
			text, colour := cell(c)
			space := strings.Repeat(" ", max(len(c), 5)-len(text))
			if colour != "" {
				text = toOut.paint(colour, text)
			}
			line += "  " + text + space
		}
		fmt.Println(strings.TrimRight(line, " "))
	}
	fmt.Println()
	row("", func(check string) (string, string) { return check, "" })
	for _, m := range machines {
		row(m, func(check string) (string, string) {
			all := verdicts[[2]string{m, check}]
			if len(all) == 0 {
				return "-", ""
			}
			if len(all) == 1 || all[0] == "SKIP" {
				return all[0], colourOf[all[0]]
			}
			passed, colour := 0, green
			for _, v := range all {
				if v == "PASS" {
					passed++
				} else {
					colour = red
				}
			}
			return fmt.Sprintf("%d/%d", passed, len(all)), colour
		})
	}
}

// failure is the folder with what a failed check left. It is there until the check
// passes, so it also tells what failed the last time.
func (t *tool) failure(m machine, check string) string {
	return filepath.Join(home(), "failed", t.Name, string(m), check)
}

// evidence saves what a failed check left on the machine, because the next check
// resets it. It returns the lines that name the files.
func (t *tool) evidence(m machine, dir string) (lines string) {
	all, err := m.askLayout()
	if err != nil && !errors.Is(err, errNoDesktop) { // QEMU still has the picture
		lines, all = "\n"+errFrozen.Error(), make([]box, 1)
	}
	for i := range all {
		file := filepath.Join(dir, fmt.Sprintf("monitor-%d.png", i+1))
		if m.shot(i+1, file) == nil {
			lines += "\nsee " + file
		}
	}
	if log := m.appLog(); len(log) > 0 {
		file := filepath.Join(dir, "app.log")
		if os.WriteFile(file, log, 0o644) == nil {
			lines += "\nsee " + file
		}
	}
	return lines
}

// checks lists the executables in the checks folder. Other files are helpers.
func (t *tool) checks() ([]string, error) {
	files, err := os.ReadDir(filepath.Join(t.dir, t.Checks))
	if t.Checks == "" || err != nil {
		return nil, errors.Join(errors.New("niwa.toml names no checks folder"), err)
	}
	var names []string
	for _, f := range files {
		if i, err := f.Info(); err == nil && !f.IsDir() && i.Mode()&0o111 != 0 {
			names = append(names, f.Name())
		}
	}
	return names, nil
}
