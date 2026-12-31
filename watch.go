package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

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
