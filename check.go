package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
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
		total += machine(name).guest().memory()
		most += machine(name).guest().memory() * min(o.jobs, o.times*len(due[name]))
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
			gb := machine(name).guest().memory()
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
