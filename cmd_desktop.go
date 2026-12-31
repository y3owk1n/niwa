package main

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func runCommand() *cobra.Command {
	var wait time.Duration
	c := onMachine("run MACHINE COMMAND...", "Run a command in the desktop session", func(m machine, args []string) error {
		if wait > 0 {
			return m.runUntil(args, wait)
		}
		return m.run(args)
	})
	verbatim(c)
	waitFlag(c, &wait, "the command succeeds, and to show only its last output")
	c.Example = `  niwa run fedora cat /etc/os-release
  niwa run fedora sh -c 'ps aux | grep hello'
  niwa run windows powershell -Command 'Get-Process | Select-Object -First 5'
  niwa run --wait 10 gnome hello status`
	return c
}

func appCommand() *cobra.Command {
	var wait time.Duration
	c := onMachine("app MACHINE PROGRAM...", "Start a program in the desktop session and leave it running", func(m machine, args []string) error {
		start := func() error { return m.guest().app(args) }
		if wait == 0 {
			return start()
		}
		_, err := m.appears(wait, start, m.appFailed, 1, 2)
		if err == nil {
			return nil
		}
		if log := tail(m.appLog(), 10); log != "" {
			err = fmt.Errorf("%w\n%s", err, log)
		}
		return err
	})
	verbatim(c)
	waitFlag(c, &wait, "the program shows something on the screen")
	c.Example = `  niwa app gnome hello --some-flag
  niwa app --wait 10 gnome gnome-text-editor`
	return c
}

func openCommand() *cobra.Command {
	var monitor int
	var wait time.Duration
	var c *cobra.Command
	c = onMachine("open MACHINE PAGE", "Open a web page, or a file of the tool, in a browser", func(m machine, args []string) error {
		if c.Flags().Changed("monitor") {
			return m.opensOn(monitor, wait, func() error { return m.open(args[0], monitor) })
		}
		return m.opens(wait, func() error { return m.open(args[0], 0) })
	})
	monitorFlag(c, &monitor)
	c.Flags().Lookup("monitor").Usage = "open it on this monitor, 1 or 2, and wait for it there"
	c.Flags().Lookup("monitor").DefValue = "0"
	waitFlag(c, &wait, "the browser shows something on the screen")
	c.Example = `  niwa open gnome https://example.com --wait 10
  niwa open gnome page.html --monitor 2`
	return c
}

func logCommand() *cobra.Command {
	var follow bool
	c := onMachine("log MACHINE", "Print what the last niwa app wrote", func(m machine, _ []string) error {
		if follow {
			return m.follow()
		}
		return m.printLog()
	})
	c.Flags().BoolVarP(&follow, "follow", "f", false, "print what comes, also from the next app, until Ctrl+C")
	c.Example = `  niwa log -f gnome`
	return c
}

func quitCommand() *cobra.Command {
	c := onMachine("quit MACHINE PROGRAM", "End a program, and wait until it is gone", func(m machine, args []string) error { return m.quit(args[0]) })
	c.Example = `  niwa quit gnome firefox`
	return c
}

func shCommand() *cobra.Command {
	return onMachine("sh MACHINE", "Open a shell in the desktop session", func(m machine, _ []string) error { return m.shell() })
}

func typeCommand() *cobra.Command {
	c := onMachine("type MACHINE TEXT...", "Type on the machine's keyboard", func(m machine, args []string) error {
		return m.typeText(strings.Join(args, " "))
	})
	verbatim(c)
	c.Example = `  niwa type gnome "some text"`
	return c
}

func clipboardCommand() *cobra.Command {
	c := onMachine("clipboard MACHINE [TEXT]", "Print the clipboard, or put a text on it", func(m machine, args []string) error {
		if len(args) == 0 {
			return m.guest().clipboard()
		}
		return m.guest().setClipboard(args[0])
	})
	verbatim(c)
	c.Example = `  niwa clipboard gnome            # prints it
  niwa clipboard gnome "日本" && niwa key gnome ctrl+v`
	return c
}

func keyCommand() *cobra.Command {
	c := onMachine("key MACHINE KEY[+KEY]", "Press a key, such as escape or super+q", func(m machine, args []string) error {
		return m.key(args[0])
	})
	verbatim(c)
	c.Example = `  niwa key gnome enter
  niwa key gnome ctrl+shift+t`
	return c
}

func clickCommand() *cobra.Command {
	var monitor int
	var text string
	var wait time.Duration
	c := onMachine("click MACHINE X Y [right|middle|double]", "Click a pixel of a screenshot, or a text", func(m machine, args []string) error {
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
			return m.clickText(monitor, text, kind, wait)
		}
		return m.click(monitor, at[0], at[1], kind)
	})
	monitorFlag(c, &monitor)
	textFlag(c, &text, 2)
	waitFlag(c, &wait, "the text is there and stands still")
	c.Example = `  niwa click gnome 640 400
  niwa click gnome 640 400 right
  niwa click gnome --text "Sign in" --wait 10`
	return c
}

func moveCommand() *cobra.Command {
	var monitor int
	c := onMachine("move MACHINE X Y", "Move the pointer to a pixel", func(m machine, args []string) error {
		at, err := pixels(args)
		if err != nil {
			return err
		}
		return m.move(monitor, at[0], at[1])
	})
	monitorFlag(c, &monitor)
	c.Example = `  niwa move gnome 640 400`
	return c
}

func dragCommand() *cobra.Command {
	var monitor int
	c := onMachine("drag MACHINE X Y TO_X TO_Y", "Drag with the left button from one pixel to another", func(m machine, args []string) error {
		at, err := pixels(args)
		if err != nil {
			return err
		}
		return m.drag(monitor, at[0], at[1], at[2], at[3])
	})
	monitorFlag(c, &monitor)
	c.Example = `  niwa drag gnome 640 400 900 400`
	return c
}

func scrollCommand() *cobra.Command {
	c := onMachine("scroll MACHINE up|down [STEPS]", "Turn the mouse wheel where the pointer is", func(m machine, args []string) error {
		steps, err := pixels(append(args[1:], "1")[:1])
		if err != nil {
			return err
		}
		if args[0] != "up" && args[0] != "down" {
			return fmt.Errorf("%s is not a direction, use up or down", args[0])
		}
		return m.scroll(args[0], steps[0])
	})
	c.Example = `  niwa scroll gnome down 3`
	return c
}

func shotCommand() *cobra.Command {
	var monitor int
	var wait time.Duration
	c := onMachine("shot MACHINE [FILE.png]", "Save a screenshot", func(m machine, args []string) error {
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
			moving = m.still(monitor, wait)
		}
		if err := m.shot(monitor, file); err != nil {
			return err
		}
		fmt.Println(file)
		return moving
	})
	monitorFlag(c, &monitor)
	waitFlag(c, &wait, "nothing on the screen changes for half a second")
	c.Example = `  niwa shot gnome                 # to ~/.niwa/shots, which niwa clean empties
  niwa shot gnome before.png
  niwa shot gnome --monitor 2 --wait 5`
	return c
}

func findCommand() *cobra.Command {
	var monitor int
	var text string
	var wait time.Duration
	c := onMachine("find MACHINE RRGGBB", "Print where a colour or a text is on the screen, as X Y WIDTH HEIGHT", func(m machine, args []string) error {
		var found []image.Rectangle
		var err error
		if text != "" {
			found, err = m.findText(monitor, text, wait)
		} else {
			found, err = m.findColour(monitor, args[0], wait)
		}
		var out strings.Builder
		for _, at := range found {
			fmt.Fprintln(&out, at.Min.X, at.Min.Y, at.Dx(), at.Dy())
		}
		fmt.Print(out.String())
		return err
	})
	monitorFlag(c, &monitor)
	textFlag(c, &text, 1)
	waitFlag(c, &wait, "it is there and stands still")
	c.Example = `  niwa find gnome ff00ff --wait 10
  niwa find gnome --text "Sign in"`
	return c
}

func readCommand() *cobra.Command {
	var monitor int
	c := onMachine("read MACHINE", "Print the text on the screen, as X Y WIDTH HEIGHT TEXT", func(m machine, _ []string) error { return m.read(monitor) })
	monitorFlag(c, &monitor)
	return c
}

func viewCommand() *cobra.Command {
	return onMachine("view MACHINE", "Watch and use the screen from this computer", func(m machine, _ []string) error { return m.view() })
}

func monitorsCommand() *cobra.Command {
	c := onMachine("monitors MACHINE [1|2]", "Use one monitor or two, or list them", func(m machine, args []string) error {
		if len(args) == 0 {
			return m.listMonitors()
		}
		if args[0] != "1" && args[0] != "2" {
			return fmt.Errorf("%s is not a number of monitors, use 1 or 2", args[0])
		}
		return m.guest().setMonitors(args[0])
	})
	c.Example = `  niwa monitors gnome 2           # plugs the second one in
  niwa monitors gnome             # lists them`
	return c
}

func screenCommand() *cobra.Command {
	var monitor int
	c := onMachine("screen MACHINE WIDTHxHEIGHT|SCALE [SCALE]", "Set the size and scale of a monitor", func(m machine, args []string) error {
		return m.screen(monitor, args)
	})
	monitorFlag(c, &monitor)
	c.Example = `  niwa screen gnome 1920x1080
  niwa screen gnome 1.5
  niwa screen gnome 1280x800 1.25 --monitor 2`
	return c
}
