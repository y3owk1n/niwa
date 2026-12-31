package main

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func command(use, short string, do func(machine, []string) error) *cobra.Command {
	words := strings.Fields(use)[1:]
	least, most := 0, len(words)
	for _, w := range words {
		if !strings.HasPrefix(w, "[") {
			least++
		}
		if strings.HasSuffix(strings.TrimSuffix(w, "]"), "...") {
			most = math.MaxInt
		}
	}
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args: func(c *cobra.Command, args []string) error {
			if len(args) < least || len(args) > most {
				return fmt.Errorf("usage: niwa %s", use)
			}
			return nil
		},
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			if len(args) > 0 && words[0] != "MACHINE..." {
				return nil, cobra.ShellCompDirectiveDefault
			}
			return completeMachines()
		},
		RunE: func(_ *cobra.Command, args []string) error { return do(machine(args[0]), args[1:]) },
	}
}

// onMachine is a command whose first argument is a machine. Its usage line says
// how many more it takes: [X] is optional, and X... is one or more.
func onMachine(use, short string, do func(machine, []string) error) *cobra.Command {
	return command(use, short, func(name machine, args []string) error {
		m := own(string(name))
		m.used()
		go func() { // a shell can stay open for hours
			for range time.Tick(time.Minute) {
				m.used()
			}
		}()
		return do(m, args)
	})
}

// locked is a command that keeps other niwa processes off the machines that it
// names. When one of them fails, it still goes on to the next.
func locked(lock func(machine) (machine, func(), error), use, short string, do func(machine) error) *cobra.Command {
	return command(use, short, func(m machine, more []string) error {
		all := []machine{m}
		for _, a := range more {
			all = append(all, machine(a))
		}
		for _, m := range all {
			if err := m.known(); err != nil {
				return err
			}
		}
		one := func(m machine) error {
			m, unlock, err := lock(m)
			if err != nil {
				return err
			}
			defer unlock()
			return do(m)
		}
		var failed error
		for _, m := range all {
			err := one(m)
			if failed = errors.Join(failed, err); errors.Is(err, errStopped) {
				break
			}
		}
		return failed
	})
}

// plain is a command that takes nothing.
func plain(use, short string, do func() error) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error { return do() }}
}

// verbatim leaves everything after the machine alone, such as the -l of ls.
func verbatim(c *cobra.Command) { c.Flags().SetInterspersed(false) }

// told says what happens to a machine, and how long it took.
func told(doing, done string, do func(machine) error) func(machine) error {
	return func(m machine) error {
		start := time.Now()
		if doing != "" {
			_, end := m.busy(doing)
			defer end()
		}
		if err := do(m); err != nil {
			return err
		}
		took := ""
		if t := time.Since(start); t > 100*time.Millisecond {
			took = toErr.paint(dim, " ("+elapsed(t)+")")
		}
		say("", "%s %s%s", toErr.paint(bold, string(m)), toErr.paint(green, done), took)
		return nil
	}
}

func monitorFlag(c *cobra.Command, monitor *int) {
	c.Flags().IntVar(monitor, "monitor", 1, "the monitor, 1 or 2")
	c.PreRunE = func(*cobra.Command, []string) error {
		if *monitor != 1 && *monitor != 2 {
			return errors.New("--monitor is 1 or 2")
		}
		return nil
	}
}

func waitFlag(c *cobra.Command, wait *time.Duration, until string) {
	seconds := c.Flags().Int("wait", 0, "seconds to wait until "+until)
	do := c.RunE
	c.RunE = func(c *cobra.Command, args []string) error {
		if *seconds < 0 {
			return errors.New("--wait is a number of seconds")
		}
		*wait = time.Duration(*seconds) * time.Second
		return do(c, args)
	}
}

// textFlag is for a text that takes the place of the first arguments after the machine.
func textFlag(c *cobra.Command, text *string, places int) {
	c.Flags().StringVar(text, "text", "", "look for this text on the screen instead")
	count := c.Args
	c.Args = func(c *cobra.Command, args []string) error {
		if c.Flags().Changed("text") {
			if letters(*text) == "" {
				return errors.New("--text needs a letter or a digit")
			}
			args = append(slices.Clone(args), make([]string, places)...)
		}
		if err := count(c, args); err != nil {
			return fmt.Errorf("%w\nor with --text TEXT after MACHINE", err)
		}
		return nil
	}
}

func jsonFlag(c *cobra.Command, asJSON *bool) {
	c.Flags().BoolVar(asJSON, "json", false, "print JSON, for a script")
}

// instead is for a flag that takes the place of all machines.
func instead(c *cobra.Command, set *bool, flag string, do func(*cobra.Command) error) {
	named, run := c.Args, c.RunE
	c.Args = func(c *cobra.Command, args []string) error {
		if !*set {
			return named(c, args)
		}
		if len(args) > 0 {
			return fmt.Errorf("%s takes no machine", flag)
		}
		return nil
	}
	c.RunE = func(c *cobra.Command, args []string) error {
		if *set {
			return do(c)
		}
		return run(c, args)
	}
}

func completeMachines() ([]string, cobra.ShellCompDirective) {
	files, _ := recipeFiles()
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, recipeName(f))
	}
	copies, _ := filepath.Glob(filepath.Join(home(), "lima", "*", "niwa-copy-of"))
	for _, f := range copies {
		names = append(names, filepath.Base(filepath.Dir(f)))
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

func completeCheck(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	names, directive := completeMachines()
	if t, err := loadTool(); err == nil {
		checks, _ := t.checks()
		names = append(checks, names...)
	}
	return names, directive
}

// pixels reads whole numbers from 0.
func pixels(args []string) ([]int, error) {
	all := make([]int, 0, len(args))
	for _, a := range args {
		v, err := strconv.Atoi(a)
		if err != nil || v < 0 {
			return nil, fmt.Errorf("%s is not a whole number from 0", a)
		}
		all = append(all, v)
	}
	return all, nil
}
