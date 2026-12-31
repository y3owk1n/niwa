// niwa runs tools on disposable machines. See README.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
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
		say("niwa", "%v", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	root := commands()
	root.SetArgs(args)
	step := newStep(args)
	root.PersistentPreRun = step.look
	err := root.Execute()
	step.end(err)
	return err
}

// version is set by the builds of releases and of oku.
var version string

// ownVersion is the version of this program. Other builds have what Go noted.
func ownVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && version == "" {
		return info.Main.Version
	}
	return version
}

func commands() *cobra.Command {
	cobra.EnableCommandSorting = false // the order below is the order of use
	root := &cobra.Command{
		Use:           "niwa",
		Short:         "Test a tool on disposable Linux and Windows desktops",
		Version:       ownVersion(),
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
	var monitor, wait, times, jobs int
	var again, old, all, failed, asJSON, watching bool
	var text string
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
	// waiting adds --wait to a command.
	waiting := func(c *cobra.Command, until string) *cobra.Command {
		c.Flags().IntVar(&wait, "wait", 0, "seconds to wait until "+until)
		do := c.RunE
		c.RunE = func(c *cobra.Command, args []string) error {
			if wait < 0 {
				return errors.New("--wait is a number of seconds")
			}
			return do(c, args)
		}
		return c
	}
	// byText adds --text to a command. It takes the place of the first arguments
	// after the machine.
	byText := func(c *cobra.Command, places int) *cobra.Command {
		c.Flags().StringVar(&text, "text", "", "look for this text on the screen instead")
		count := c.Args
		c.Args = func(c *cobra.Command, args []string) error {
			if c.Flags().Changed("text") {
				if letters(text) == "" {
					return errors.New("--text needs a letter or a digit")
				}
				args = append(slices.Clone(args), make([]string, places)...)
			}
			if err := count(c, args); err != nil {
				return fmt.Errorf("%w\nor with --text TEXT after MACHINE", err)
			}
			return nil
		}
		return c
	}
	// inJSON adds --json to a command.
	inJSON := func(c *cobra.Command) *cobra.Command {
		c.Flags().BoolVar(&asJSON, "json", false, "print JSON, for a script")
		return c
	}
	limit := func() time.Duration { return time.Duration(wait) * time.Second }

	several := false
	create := locked(byName, "create MACHINE...", "Build machines, one after another", func(m machine) error {
		err := told("", "is built", func(m machine) error { return m.create(again) })(m)
		if err != nil || !several {
			return err
		}
		return m.discard() // all of them left on would fill the memory
	})
	create.PreRun = func(_ *cobra.Command, args []string) { several = len(args) > 1 }
	create.Flags().BoolVar(&again, "again", false, "delete a machine that exists first")
	create.Flags().BoolVar(&old, "outdated", false, "build all machines again whose script changed or whose build did not finish")
	createArgs, createNamed := create.Args, create.RunE
	create.Args = func(c *cobra.Command, args []string) error {
		if !old {
			return createArgs(c, args)
		}
		if len(args) > 0 {
			return errors.New("--outdated takes no machine")
		}
		return nil
	}
	create.RunE = func(c *cobra.Command, args []string) error {
		if !old {
			return createNamed(c, args)
		}
		names, err := outdated()
		if err != nil {
			return err
		}
		if len(names) == 0 {
			fmt.Println(toOut.paint(green, "every machine is up to date"))
			return nil
		}
		say("", "building again: %s", strings.Join(names, ", "))
		again, several = true, len(names) > 1
		return createNamed(c, names)
	}
	down := locked(ofProject, "down MACHINE...", "Stop machines, and drop what changed since they were saved", told("stopping", "is off", machine.discard))
	down.SuggestFor = []string{"stop"}
	down.Flags().BoolVar(&all, "all", false, "stop every machine that no other niwa uses")
	named, downNamed := down.Args, down.RunE
	down.Args = func(c *cobra.Command, args []string) error {
		if !all {
			return named(c, args)
		}
		if len(args) > 0 {
			return errors.New("--all takes no machine")
		}
		return nil
	}
	down.RunE = func(c *cobra.Command, args []string) error {
		if all {
			return downAll()
		}
		return downNamed(c, args)
	}
	checks := &cobra.Command{
		Use:               "check [CHECK...] [MACHINE...]",
		Short:             "Run the tool's checks, each on a freshly reset machine",
		ValidArgsFunction: completeCheck,
		RunE: func(_ *cobra.Command, args []string) error {
			if times < 1 {
				return errors.New("--times is a number from 1")
			}
			if jobs < 1 {
				return errors.New("--jobs is a number from 1")
			}
			do := check
			if watching {
				do = watch
			}
			return do(args, options{times: times, jobs: jobs, failed: failed, json: asJSON})
		},
	}
	checks.Flags().BoolVar(&failed, "failed", false, "run only what failed the last time")
	checks.Flags().IntVar(&jobs, "jobs", 1, "how many checks of a machine run at the same time, on copies of it")
	checks.Flags().IntVar(&times, "times", 1, "how often to run each check, to find one that fails sometimes")

	var openPage *cobra.Command
	openPage = waiting(onMonitor(onMachine("open MACHINE PAGE", "Open a web page, or a file of the tool, in a browser", func(m machine, args []string) error {
		if openPage.Flags().Changed("monitor") {
			return m.opensOn(monitor, limit(), func() error { return m.open(args[0], monitor) })
		}
		return m.opens(limit(), func() error { return m.open(args[0], 0) })
	})), "the browser shows something on the screen")
	openPage.Flags().Lookup("monitor").Usage = "open it on this monitor, 1 or 2, and wait for it there"
	openPage.Flags().Lookup("monitor").DefValue = "0"
	var follow bool
	log := onMachine("log MACHINE", "Print what the last niwa app wrote", func(m machine, _ []string) error {
		if follow {
			return m.follow()
		}
		if err := m.on(); err != nil {
			return err
		}
		app, _, log, err := m.guest().logSince(context.Background(), "", 0)
		if err != nil {
			return err
		}
		if app == "" {
			say("", "no app started on %s since its reset, start one with: niwa app %s PROGRAM", m, m)
		} else if len(log) == 0 {
			say("", "the last app on %s printed nothing", m)
		}
		_, err = os.Stdout.Write(log)
		return err
	})
	log.Flags().BoolVarP(&follow, "follow", "f", false, "print what comes, also from the next app, until Ctrl+C")

	checks.Flags().BoolVarP(&watching, "watch", "w", false, "run them again after each change in the project, until Ctrl+C")
	inJSON(checks).MarkFlagsMutuallyExclusive("watch", "json")

	group("Machines",
		inJSON(&cobra.Command{Use: "machines", Short: "List the machines that niwa can build", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error { return listRecipes(asJSON) }}),
		create,
		locked(running, "start MACHINE...", "Start machines that are stopped, and build the missing ones", told("starting", "is ready", machine.begin)),
		locked(reserved, "reset MACHINE...", "Put machines back to their saved state", told("resetting", "is back to its saved state", func(m machine) error {
			if m.running() {
				return m.reset("base")
			}
			return m.begin()
		})),
		inJSON(&cobra.Command{Use: "list", Short: "List what is built, and what is running", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error { return listMachines(asJSON) }}),
		down,
		command("copy MACHINE NEW", "Make a second machine from one, to use both at the same time", func(m machine, args []string) error {
			if err := m.known(); err != nil {
				return err
			}
			return told("copying "+string(m), "is a copy of "+string(m), func(to machine) error { return m.copy(to, "") })(machine(args[0]))
		}),
		locked(byName, "delete MACHINE...", "Delete machines", told("deleting", "is deleted", machine.delete)),
		&cobra.Command{Use: "clean", Short: "Free disk space, and keep your machines", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error { return clean() }},
	)
	group("Your tool",
		&cobra.Command{Use: "init", Short: "Write a niwa.toml and a first check in this folder", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error { return initTool() }},
		checks,
		locked(reserved, "up MACHINE", "Build the tool, reset the machine, and copy the tool in", up),
		onMachine("push MACHINE [FILE...]", "Copy the tool in again, or other files", func(m machine, files []string) error {
			if len(files) == 0 {
				t, err := loadTool()
				if err != nil {
					return err
				}
				return t.push(m)
			}
			t, err := anyTool()
			if err != nil {
				return err
			}
			for i := range files {
				if files[i], err = filepath.Abs(files[i]); err != nil {
					return err
				}
			}
			return t.copyIn(m, files)
		}),
	)
	group("The desktop",
		waiting(verbatim(onMachine("run MACHINE COMMAND...", "Run a command in the desktop session", func(m machine, args []string) error {
			if wait > 0 {
				return m.runUntil(args, limit())
			}
			return m.run(args)
		})), "the command succeeds, and to show only its last output"),
		waiting(verbatim(onMachine("app MACHINE PROGRAM...", "Start a program in the desktop session and leave it running", func(m machine, args []string) error {
			start := func() error { return m.guest().app(args) }
			if limit() == 0 {
				return start()
			}
			_, err := m.appears(limit(), start, m.appFailed, 1, 2)
			if err == nil {
				return nil
			}
			if log := tail(m.appLog(), 10); log != "" {
				err = fmt.Errorf("%w\n%s", err, log)
			}
			return err
		})), "the program shows something on the screen"),
		openPage,
		log,
		onMachine("quit MACHINE PROGRAM", "End a program, and wait until it is gone", func(m machine, args []string) error { return m.quit(args[0]) }),
		onMachine("sh MACHINE", "Open a shell in the desktop session", func(m machine, _ []string) error { return m.shell() }),
		verbatim(onMachine("type MACHINE TEXT...", "Type on the machine's keyboard", func(m machine, args []string) error {
			return m.typeText(strings.Join(args, " "))
		})),
		verbatim(onMachine("clipboard MACHINE [TEXT]", "Print the clipboard, or put a text on it", func(m machine, args []string) error {
			if len(args) == 0 {
				return m.guest().clipboard()
			}
			return m.guest().setClipboard(args[0])
		})),
		verbatim(onMachine("key MACHINE KEY[+KEY]", "Press a key, such as escape or super+q", func(m machine, args []string) error {
			return m.key(args[0])
		})),
		waiting(byText(onMonitor(onMachine("click MACHINE X Y [right|middle|double]", "Click a pixel of a screenshot, or a text", func(m machine, args []string) error {
			at := []int{0, 0}
			if text == "" {
				if wait > 0 {
					return errors.New("--wait needs --text")
				}
				var err error
				if at, err = pixels(args[:2]); err != nil {
					return err
				}
				args = args[2:]
			}
			kind := append(args, "left")[0]
			if !slices.Contains([]string{"left", "right", "middle", "double"}, kind) {
				return fmt.Errorf("%s is not a click, use right, middle, or double", kind)
			}
			if text != "" {
				return m.clickText(monitor, text, kind, limit())
			}
			return m.click(monitor, at[0], at[1], kind)
		})), 2), "the text is there and stands still"),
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
		waiting(onMonitor(onMachine("shot MACHINE [FILE.png]", "Save a screenshot", func(m machine, args []string) error {
			file := filepath.Join(home(), "shots", string(m)+time.Now().Format("-2006-01-02-150405.000")+".png")
			if len(args) > 0 {
				file = args[0]
			} else if err := m.on(); err != nil {
				return err
			} else if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				return err
			}
			var moving error
			if wait > 0 {
				moving = m.still(monitor, limit())
			}
			if err := m.shot(monitor, file); err != nil {
				return err
			}
			fmt.Println(file)
			return moving
		})), "nothing on the screen changes for half a second"),
		waiting(byText(onMonitor(onMachine("find MACHINE RRGGBB", "Print where a colour or a text is on the screen, as X Y WIDTH HEIGHT", func(m machine, args []string) error {
			var found []image.Rectangle
			var err error
			if text != "" {
				found, err = m.findText(monitor, text, limit())
			} else {
				found, err = m.findColour(monitor, args[0], limit())
			}
			var out strings.Builder
			for _, at := range found {
				fmt.Fprintln(&out, at.Min.X, at.Min.Y, at.Dx(), at.Dy())
			}
			fmt.Print(out.String())
			return err
		})), 1), "it is there and stands still"),
		onMonitor(onMachine("read MACHINE", "Print the text on the screen, as X Y WIDTH HEIGHT TEXT", func(m machine, _ []string) error { return m.read(monitor) })),
		onMachine("view MACHINE", "Watch and use the screen from this computer", func(m machine, _ []string) error { return m.view() }),
		onMachine("monitors MACHINE [1|2]", "Use one monitor or two, or list them", func(m machine, args []string) error {
			if len(args) == 0 {
				return m.listMonitors()
			}
			if args[0] != "1" && args[0] != "2" {
				return fmt.Errorf("%s is not a number of monitors, use 1 or 2", args[0])
			}
			return m.guest().setMonitors(args[0])
		}),
		onMonitor(onMachine("screen MACHINE WIDTHxHEIGHT|SCALE [SCALE]", "Set the size and scale of a monitor", func(m machine, args []string) error {
			return m.screen(monitor, args)
		})),
	)
	group("For an AI",
		&cobra.Command{Use: "mcp", Short: "Let an AI app use niwa, over the Model Context Protocol", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error { return serveMCP() }},
		&cobra.Command{Use: "guide", Short: "Print how to test with niwa, for an AI that has a shell", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error {
			fmt.Print(agentGuide())
			return nil
		}},
	)
	for _, c := range root.Commands() {
		c.Example = examples[c.Name()]
	}
	usage := root.UsageTemplate()
	for _, title := range []string{"Usage:", "Examples:", "{{.Title}}", "Additional Commands:", "Global Flags:", "\nFlags:"} {
		text := strings.TrimSpace(title)
		usage = strings.ReplaceAll(usage, title, strings.Replace(title, text, toOut.paint(bold, text), 1))
	}
	root.SetUsageTemplate(usage)
	return root
}

// examples are for the help of each command.
var examples = map[string]string{
	"create": `  niwa create gnome kde
  niwa create --again gnome       # from the start
  niwa create --outdated          # all that need it, such as after an update of niwa`,
	"start": `  niwa start gnome`,
	"reset": `  niwa reset gnome                # takes about a second`,
	"list": `  niwa list
  niwa list --json | jq -r '.[] | select(.state == "Running") | .name'`,
	"down": `  niwa down gnome
  niwa down --all`,
	"copy": `  niwa copy gnome gnome-2`,
	"check": `  niwa check                      # every check on every machine of niwa.toml
  niwa check saves gnome kde      # one check on two machines
  niwa check --failed             # what failed the last time
  niwa check saves gnome --watch  # again after each change
  niwa check saves --times 10     # to find out how often it fails`,
	"up": `  niwa up gnome && niwa app gnome hello`,
	"push": `  niwa push gnome                 # the files of niwa.toml
  niwa push gnome ./tool          # any file, also without a niwa.toml`,
	"run": `  niwa run fedora cat /etc/os-release
  niwa run fedora sh -c 'ps aux | grep hello'
  niwa run windows powershell -Command 'Get-Process | Select-Object -First 5'
  niwa run --wait 10 gnome hello status`,
	"app": `  niwa app gnome hello --some-flag
  niwa app --wait 10 gnome gnome-text-editor`,
	"open": `  niwa open gnome https://example.com --wait 10
  niwa open gnome page.html --monitor 2`,
	"log":  `  niwa log -f gnome`,
	"quit": `  niwa quit gnome firefox`,
	"type": `  niwa type gnome "some text"`,
	"clipboard": `  niwa clipboard gnome            # prints it
  niwa clipboard gnome "日本" && niwa key gnome ctrl+v`,
	"key": `  niwa key gnome enter
  niwa key gnome ctrl+shift+t`,
	"click": `  niwa click gnome 640 400
  niwa click gnome 640 400 right
  niwa click gnome --text "Sign in" --wait 10`,
	"move":   `  niwa move gnome 640 400`,
	"drag":   `  niwa drag gnome 640 400 900 400`,
	"scroll": `  niwa scroll gnome down 3`,
	"shot": `  niwa shot gnome                 # to ~/.niwa/shots, which niwa clean empties
  niwa shot gnome before.png
  niwa shot gnome --monitor 2 --wait 5`,
	"find": `  niwa find gnome ff00ff --wait 10
  niwa find gnome --text "Sign in"`,
	"monitors": `  niwa monitors gnome 2           # plugs the second one in
  niwa monitors gnome             # lists them`,
	"screen": `  niwa screen gnome 1920x1080
  niwa screen gnome 1.5
  niwa screen gnome 1280x800 1.25 --monitor 2`,
}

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
