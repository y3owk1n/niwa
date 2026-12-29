// niwa runs tools on disposable machines. See README.md.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) == 0 && err == error(exit) {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "niwa:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	root := commands()
	root.SetArgs(args)
	return root.Execute()
}

func commands() *cobra.Command {
	cobra.EnableCommandSorting = false // the order below is the order of use
	root := &cobra.Command{
		Use:           "niwa",
		Short:         "Test a tool on disposable Linux and Windows desktops",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	group := func(title string, commands ...*cobra.Command) {
		root.AddGroup(&cobra.Group{ID: title, Title: title + ":"})
		for _, c := range commands {
			c.GroupID = title
		}
		root.AddCommand(commands...)
	}
	var monitor, wait int
	// onMonitor adds --monitor to a command.
	onMonitor := func(c *cobra.Command) *cobra.Command {
		c.Flags().IntVar(&monitor, "monitor", 1, "the monitor, 1 or 2")
		c.PreRunE = func(*cobra.Command, []string) error {
			if monitor != 1 && monitor != 2 {
				return errors.New("--monitor is 1 or 2")
			}
			return nil
		}
		return c
	}
	find := onMonitor(onMachine("find MACHINE RRGGBB", "Print where a colour is on the screen, as X Y WIDTH HEIGHT", func(m machine, args []string) error {
		if wait < 0 {
			return errors.New("--wait is a number of seconds")
		}
		return m.find(monitor, args[0], time.Duration(wait)*time.Second)
	}))
	find.Flags().IntVar(&wait, "wait", 0, "seconds to wait until the colour is there and stands still")

	group("Machines",
		&cobra.Command{Use: "machines", Short: "List the machines that niwa can build", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error { return listRecipes() }},
		locked("create MACHINE", "Build a machine, once", machine.create),
		locked("start MACHINE", "Start a machine that is stopped, and build it if it is missing", machine.begin),
		&cobra.Command{Use: "list", Short: "List what is built, and what is running", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error { return listMachines() }},
		locked("down MACHINE", "Stop a machine, and drop what changed since it was saved", machine.discard),
		locked("delete MACHINE", "Delete a machine", machine.delete),
	)
	group("Your tool",
		&cobra.Command{
			Use:               "check [CHECK...] [MACHINE...]",
			Short:             "Run the tool's checks, each on a freshly reset machine",
			ValidArgsFunction: completeCheck,
			RunE:              func(_ *cobra.Command, args []string) error { return check(args) },
		},
		locked("up MACHINE", "Build the tool, reset the machine, and copy the tool in", up),
		onMachine("push MACHINE", "Copy the tool in again", func(m machine, _ []string) error {
			t, err := loadTool()
			if err != nil {
				return err
			}
			return t.push(m)
		}),
	)
	group("The desktop",
		verbatim(onMachine("run MACHINE COMMAND...", "Run a command in the desktop session", machine.run)),
		verbatim(onMachine("app MACHINE PROGRAM...", "Start a program in the desktop session and leave it running", machine.app)),
		onMachine("sh MACHINE", "Open a shell in the desktop session", func(m machine, _ []string) error { return m.shell() }),
		verbatim(onMachine("type MACHINE TEXT...", "Type on the machine's keyboard", func(m machine, args []string) error {
			return m.typeText(strings.Join(args, " "))
		})),
		verbatim(onMachine("key MACHINE KEY[+KEY]", "Press a key, such as escape or super+q", func(m machine, args []string) error {
			return m.key(args[0])
		})),
		onMonitor(onMachine("click MACHINE X Y [right|middle|double]", "Click a pixel of a screenshot", func(m machine, args []string) error {
			at, err := pixels(args[:2])
			if err != nil {
				return err
			}
			kind := append(args[2:], "left")[0]
			if !slices.Contains([]string{"left", "right", "middle", "double"}, kind) {
				return fmt.Errorf("%s is not a click, use right, middle, or double", kind)
			}
			return m.click(monitor, at[0], at[1], kind)
		})),
		onMonitor(onMachine("move MACHINE X Y", "Move the pointer to a pixel", func(m machine, args []string) error {
			at, err := pixels(args)
			if err != nil {
				return err
			}
			return m.move(monitor, at[0], at[1])
		})),
		onMonitor(onMachine("drag MACHINE X Y TO_X TO_Y", "Drag with the left button from one pixel to another", func(m machine, args []string) error {
			at, err := pixels(args)
			if err != nil {
				return err
			}
			return m.drag(monitor, at[0], at[1], at[2], at[3])
		})),
		onMachine("scroll MACHINE up|down [STEPS]", "Turn the mouse wheel where the pointer is", func(m machine, args []string) error {
			steps, err := pixels(append(args[1:], "1")[:1])
			if err != nil {
				return err
			}
			if args[0] != "up" && args[0] != "down" {
				return fmt.Errorf("%s is not a direction, use up or down", args[0])
			}
			return m.scroll(args[0], steps[0])
		}),
		onMonitor(onMachine("shot MACHINE [FILE.png]", "Save a screenshot", func(m machine, args []string) error {
			file := append(args, string(m)+".png")[0]
			if err := m.shot(monitor, file); err != nil {
				return err
			}
			fmt.Println(file)
			return nil
		})),
		find,
		onMachine("view MACHINE", "Watch and use the screen from the Mac", func(m machine, _ []string) error { return m.view() }),
		onMachine("monitors MACHINE [1|2]", "Use one monitor or two, or list them", func(m machine, args []string) error {
			if len(args) == 0 {
				return m.listMonitors()
			}
			if args[0] != "1" && args[0] != "2" {
				return fmt.Errorf("%s is not a number of monitors, use 1 or 2", args[0])
			}
			return m.monitors(args[0])
		}),
		onMonitor(onMachine("screen MACHINE WIDTHxHEIGHT [SCALE]", "Set the size and scale of a monitor", func(m machine, args []string) error {
			return m.screen(monitor, args[0], append(args[1:], "1")[0])
		})),
	)
	return root
}

// onMachine is a command whose first argument is a machine. Its usage line says
// how many more it takes: [X] is optional, and X... is one or more.
func onMachine(use, short string, do func(machine, []string) error) *cobra.Command {
	words := strings.Fields(use)[1:]
	least, most := 0, len(words)
	for _, w := range words {
		if !strings.HasPrefix(w, "[") {
			least++
		}
		if strings.HasSuffix(w, "...") {
			most = 1 << 20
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
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveDefault
			}
			return completeMachines()
		},
		RunE: func(_ *cobra.Command, args []string) error { return do(machine(args[0]), args[1:]) },
	}
}

// locked is a command that keeps other niwa processes off the machine.
func locked(use, short string, do func(machine) error) *cobra.Command {
	return onMachine(use, short, func(m machine, _ []string) error {
		unlock, err := m.lock()
		if err != nil {
			return err
		}
		defer unlock()
		return do(m)
	})
}

// verbatim leaves everything after the machine alone, such as the -l of ls.
func verbatim(c *cobra.Command) *cobra.Command {
	c.Flags().SetInterspersed(false)
	return c
}

func completeMachines() ([]string, cobra.ShellCompDirective) {
	files, _ := recipeFiles()
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, recipeName(f))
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
