package main

import (
	"errors"
	"fmt"
)

func listMachines(asJSON bool) error {
	names, state, err := status()
	if err != nil {
		return err
	}
	list := make([]listed, 0, len(names))
	old := 0
	for _, m := range names {
		l := listed{Name: string(m), State: state[m], Bytes: diskUse(m.dir()), Note: m.outdated()}
		if done, err := m.built(); err == nil && !done {
			l.Note = "its build did not finish"
			if unlock, err := m.tryLock(); err == nil {
				unlock()
			} else if errors.Is(err, errBusy) {
				l.Note, l.Building = "another niwa builds it", true
			}
		}
		dir, name := m.owner()
		switch {
		case l.Note == "" || l.Building:
		case dir != "" && m.outdated() != "" && machine(name).outdated() == "":
			l.Note = "old, niwa replaces it when the project uses it"
		default:
			l.Fix = m.rebuild()
			if m.kind() == string(m) {
				old++
			}
		}
		if k := m.kind(); k != string(m) {
			l.CopyOf = k
		}
		if dir != "" {
			l.CopyOf, l.Project = name, dir
		}
		list = append(list, l)
	}
	if asJSON {
		return printJSON(list)
	}
	if len(list) == 0 {
		say("", "no machine is built yet, build one with: niwa create fedora")
	}
	wide := columns(names)
	if toOut.live && len(list) > 0 {
		fmt.Println(toOut.paint(dim, fmt.Sprintf("%-*s %-8s %8s", wide, "NAME", "STATE", "DISK")))
	}
	for _, l := range list {
		fmt.Println(l.line(wide))
	}
	if old > 1 {
		say("", "build all of these again with: niwa create --outdated")
	}
	return nil
}

// A listed machine is what niwa list --json prints for each one.
type listed struct {
	Name     string `json:"name"`
	State    string `json:"state"` // Running or Stopped
	Bytes    int64  `json:"bytes"`
	CopyOf   string `json:"copy_of,omitempty"`
	Project  string `json:"project,omitempty"` // the folder that the copy is for
	Building bool   `json:"building,omitempty"`
	Note     string `json:"note,omitempty"`
	Fix      string `json:"fix,omitempty"` // a command
}

func (l listed) line(wide int) string {
	copied, note := "", ""
	if l.CopyOf != "" {
		copied = "  copy of " + l.CopyOf
	}
	if l.Project != "" {
		copied += " for " + l.Project
	}
	if l.Note != "" {
		note = "  " + l.Note
	}
	if l.Fix != "" {
		note += ", run: " + l.Fix
	}
	colour := dim
	if l.State == "Running" {
		colour = green
	}
	return fmt.Sprintf("%s %s %5.1f GB%s%s", toOut.paint(bold, fmt.Sprintf("%-*s", wide, l.Name)),
		toOut.paint(colour, fmt.Sprintf("%-8s", l.State)), float64(l.Bytes)/1e9, toOut.paint(dim, copied), toOut.paint(yellow, note))
}

// downAll stops every machine that runs, except those that a niwa works on.
func downAll() error {
	names, state, err := status()
	for _, m := range names {
		if state[m] != "Running" {
			continue
		}
		unlock, busy := m.tryLock()
		if errors.Is(busy, errBusy) {
			fmt.Printf("%s stays on, another niwa uses it\n", m)
			continue
		}
		if busy != nil {
			err = errors.Join(err, busy)
			continue
		}
		err = errors.Join(err, m.discard())
		unlock()
	}
	return err
}
