package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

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
			if err := m.engine().drop(old); err != nil {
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
// the same time. Each check starts from a freshly reset machine. With failed, it runs
// only what failed the last time. With jobs, copies of a machine share its checks.
func check(args []string, o options) error {
	t, err := loadTool()
	if err != nil {
		return err
	}
	c := &checking{t: t, options: o, results: []result{}}
	if err := c.choose(args); err != nil {
		return err
	}
	if len(c.machines) == 0 {
		if o.json {
			return printJSON(report{Results: c.results})
		}
		fmt.Println("nothing failed the last time")
		return nil
	}
	for _, name := range c.machines {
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
	return c.all()
}

// checking is one run of niwa check.
type checking struct {
	t *tool
	options
	machines, names []string
	due             map[string][]string // the checks of each machine

	stop            context.Context
	room            *room
	crowded         bool // not all machines can run at the same time
	wide, wideCheck int  // the columns of its lines
	bar             *wait
	saving          sync.Mutex // the same check can fail on two copies at once

	mu      sync.Mutex
	results []result
}

// choose reads which checks to run on which machines.
func (c *checking) choose(args []string) error {
	all, err := c.t.checks()
	if err != nil {
		return err
	}
	var machines []string
	for _, a := range args {
		if slices.Contains(all, a) {
			c.names = append(c.names, a)
		} else {
			machines = append(machines, a)
		}
	}
	if len(c.names) == 0 {
		c.names = all
	}
	if len(machines) == 0 {
		machines = c.t.Machines
	}
	if len(machines) == 0 {
		return errors.New("name a machine, or list some under machines in niwa.toml")
	}
	if len(all) == 0 {
		return fmt.Errorf("%s has no executable file, make each check one with: chmod +x", filepath.Join(c.t.dir, c.t.Checks))
	}
	c.due = map[string][]string{}
	for _, name := range machines {
		if err := machine(name).known(); err != nil {
			if near := closest(name, all); near != "" {
				err = fmt.Errorf("no check named %s, did you mean %s?", name, near)
			}
			return fmt.Errorf("%w\nthe checks are: %s", err, strings.Join(all, ", "))
		}
		for _, check := range c.names {
			if _, err := os.Stat(c.t.failure(machine(name), check)); err == nil || !c.failed {
				c.due[name] = append(c.due[name], check)
			}
		}
		if c.due[name] != nil {
			c.machines = append(c.machines, name)
		}
	}
	return nil
}

// all runs what is due, and says how it went.
func (c *checking) all() error {
	begin := time.Now()
	if err := c.share(); err != nil {
		return err
	}
	stop, done := untilStopped()
	defer done()
	c.stop = stop
	if slices.ContainsFunc(c.machines, func(name string) bool { return machine(name).isMac() }) {
		defer keepAwake()()
	}
	runs := 0
	for _, checks := range c.due {
		runs += len(checks) * c.times
	}
	noun := "check"
	if runs != 1 {
		noun = "checks"
	}
	bar, end := busy("", fmt.Sprintf("%d %s", runs, noun))
	defer end()
	c.bar, c.wide, c.wideCheck = bar, columns(c.machines), max(18, columns(c.names))
	var wg sync.WaitGroup
	for _, name := range c.machines {
		wg.Go(func() { c.on(name) })
	}
	wg.Wait()
	end()
	return c.sum(time.Since(begin))
}

// share makes room in memory for the machines.
func (c *checking) share() error {
	c.room = newRoom()
	total, most := 0, 0
	var mine []string
	for _, name := range c.machines {
		gb := machine(name).guest().memory()
		total += gb
		most += gb * min(c.jobs, c.times*len(c.due[name]))
		mine = append(mine, string(own(name)))
	}
	if err := c.room.share(most, mine); err != nil {
		return err
	}
	c.crowded = len(c.machines) > 3 || total > c.room.size // share takes what other machines use
	return nil
}

// on runs the checks of a machine.
func (c *checking) on(name string) {
	gb := machine(name).guest().memory()
	defer c.room.enter(gb)()
	if c.stop.Err() != nil {
		return
	}
	keep := false // somebody may want to look at what the last check left
	m, unlock, broken := c.t.take(machine(name), &keep)
	if broken == nil {
		defer unlock()
		// All of them left on would fill the memory.
		if c.crowded && !m.running() {
			defer func() { _ = m.discard() }()
		}
	}
	queue := make(chan string, c.times*len(c.due[name]))
	for _, check := range slices.Repeat(c.due[name], c.times) {
		queue <- check
	}
	close(queue)
	var copies sync.WaitGroup
	defer copies.Wait()
	number, tag := 1, ""
	for check := range queue {
		if c.stop.Err() != nil {
			return
		}
		start := time.Now()
		if tag == "" && broken == nil {
			tag, broken = c.t.prepare(c.stop, m)
		}
		for broken == nil && number < c.jobs && len(queue) > 0 {
			leave := c.room.tryEnter(gb)
			if leave == nil {
				break
			}
			number++
			extra, drop, err := c.t.jobCopy(m, number)
			if err != nil {
				leave()
				say(name, "its checks run one after another, no copy for them: %v", err)
				number = c.jobs
				break
			}
			copies.Go(func() {
				defer leave()
				defer drop()
				for check := range queue {
					if c.stop.Err() != nil {
						return
					}
					c.one(extra, tag, nil, name, check, time.Now())
				}
			})
		}
		keep = c.one(m, tag, broken, name, check, start)
		if broken != nil { // its text can be long
			broken = errNotRun
		}
	}
}

var errNotRun = errors.New("it did not run, for the same reason")

// one runs a check, and tells whether it failed. On a broken machine it fails at once.
func (c *checking) one(m machine, tag string, broken error, name, check string, start time.Time) bool {
	if broken == nil && !toErr.live {
		say("", "RUN   %-*s %s", c.wide, name, check)
	}
	_, done := busy(string(m)+" "+check, fmt.Sprintf("%-*s %-*s", c.wide, name, c.wideCheck, check))
	defer done()
	out, err, ran, reset := "", broken, false, time.Now()
	if err == nil {
		err = c.t.fresh(m, tag)
	}
	steps, begun := "", time.Now()
	if err == nil {
		steps, err = os.MkdirTemp("", "niwa-steps")
		defer os.RemoveAll(steps)
	}
	if err == nil {
		ran = true
		out, err = c.t.script(c.stop, m, filepath.Join(c.t.dir, c.t.Checks, check), stepsFolder+"="+steps)
	}
	if c.stop.Err() != nil { // the check has no result
		return true
	}
	c.saving.Lock()
	defer c.saving.Unlock()
	r := result{Machine: name, Check: check, Result: pass, Output: out}
	left := c.t.failure(machine(name), check)
	exit := (*exec.ExitError)(nil)
	if ran && errors.As(err, &exit) && exit.ExitCode() == skipped {
		r.Result, err = skip, nil
	}
	if err != nil {
		err = errors.Join(err, os.RemoveAll(left), os.MkdirAll(left, 0o755))
	} else if !c.failedBefore(name, check) { // with --times, a pass does not undo a failure
		err = os.RemoveAll(left)
	}
	if err != nil {
		r.Result, r.Evidence = fail, left
		if !ran || !errors.As(err, &exit) {
			r.Output += "\n" + err.Error()
		} else if out == "" {
			r.Output = "it printed nothing, and ended with " + exit.Error()
		}
		if ran {
			r.Output += c.t.evidence(m, left, reset)
			if file := story(steps, left, begun); file != "" {
				r.Output += "\nsee " + file
			}
		}
	}
	r.Output = strings.TrimSpace(r.Output)
	if r.Seconds = tenths(time.Since(start).Seconds()); r.Result == pass {
		r.Output = ""
	}
	done()
	c.add(r)
	return r.Result == fail
}

// failure is the folder with what a failed check left. It is there until the check
// passes, so it also tells what failed the last time.
func (t *tool) failure(m machine, check string) string {
	return filepath.Join(home(), "failed", t.Name, string(m), check)
}

// evidence saves what a failed check left on the machine, because the next check
// resets it. It returns the lines that name the files.
func (t *tool) evidence(m machine, dir string, reset time.Time) (lines string) {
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
	for _, log := range []struct {
		name string
		text []byte
	}{{"app.log", m.appLog()}, {"system.log", m.systemLog(reset)}} {
		file := filepath.Join(dir, log.name)
		if len(log.text) > 0 && os.WriteFile(file, log.text, 0o644) == nil {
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
