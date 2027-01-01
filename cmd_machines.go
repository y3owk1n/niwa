package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func machinesCommand() *cobra.Command {
	var asJSON bool
	c := plain("machines", "List the machines that niwa can build", func() error { return listRecipes(asJSON) })
	jsonFlag(c, &asJSON)
	return c
}

func createCommand() *cobra.Command {
	var again, old, several bool
	c := locked(byName, "create MACHINE...", "Build machines, one after another", func(m machine) error {
		err := told("", "is built", func(m machine) error { return m.create(again) })(m)
		if err != nil || !several {
			return err
		}
		return m.discard() // all of them left on would fill the memory
	})
	c.PreRun = func(_ *cobra.Command, args []string) { several = len(args) > 1 }
	c.Flags().BoolVar(&again, "again", false, "delete a machine that exists first")
	c.Flags().BoolVar(&old, "outdated", false, "build all machines again whose script changed or whose build did not finish")
	named := c.RunE
	instead(c, &old, "--outdated", func(c *cobra.Command) error {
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
		return named(c, names)
	})
	c.Example = `  niwa create gnome kde
  niwa create --again gnome       # from the start
  niwa create --outdated          # all that need it, such as after an update of niwa`
	return c
}

func startCommand() *cobra.Command {
	c := locked(running, "start MACHINE...", "Start machines that are stopped, and build the missing ones", told("starting", "is ready", machine.begin))
	c.Example = `  niwa start gnome`
	return c
}

func resetCommand() *cobra.Command {
	c := locked(reserved, "reset MACHINE...", "Put machines back to their saved state", told("resetting", "is back to its saved state", func(m machine) error {
		if m.running() {
			return m.reset("base")
		}
		return m.begin()
	}))
	c.Example = `  niwa reset gnome                # takes about a second`
	return c
}

func listCommand() *cobra.Command {
	var asJSON bool
	c := plain("list", "List what is built, and what is running", func() error { return listMachines(asJSON) })
	jsonFlag(c, &asJSON)
	c.Example = `  niwa list
  niwa list --json | jq -r '.[] | select(.state == "Running") | .name'`
	return c
}

func downCommand() *cobra.Command {
	var all bool
	c := locked(ofProject, "down MACHINE...", "Stop machines, and drop what changed since they were saved", told("stopping", "is off", machine.discard))
	c.SuggestFor = []string{"stop"}
	c.Flags().BoolVar(&all, "all", false, "stop every machine that no other niwa uses")
	instead(c, &all, "--all", func(*cobra.Command) error { return downAll() })
	c.Example = `  niwa down gnome
  niwa down --all`
	return c
}

func copyCommand() *cobra.Command {
	c := command("copy MACHINE NEW", "Make a second machine from one, to use both at the same time", func(m machine, args []string) error {
		if err := m.known(); err != nil {
			return err
		}
		return told("copying "+string(m), "is a copy of "+string(m), func(to machine) error { return m.copy(to, "") })(machine(args[0]))
	})
	c.Example = `  niwa copy gnome gnome-2`
	return c
}

func deleteCommand() *cobra.Command {
	return locked(byName, "delete MACHINE...", "Delete machines", told("deleting", "is deleted", machine.delete))
}

// macHostCommands are for niwa itself, which starts them in another process.
func macHostCommands() []*cobra.Command {
	host := &cobra.Command{Use: macHostCommand, Hidden: true, Args: cobra.MinimumNArgs(2), RunE: func(_ *cobra.Command, args []string) error {
		m := machine(args[0])
		switch args[1] {
		case "install":
			return installMac(m, args[2])
		case "newest":
			address, err := newestMac()
			fmt.Println(address)
			return err
		case "identity":
			return newIdentity(m.dir())
		}
		return hostMac(m, args[1], append(args[2:], "")[0])
	}}
	relay := &cobra.Command{Use: macRelayCommand, Hidden: true, Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error { return relayMac() }}
	return []*cobra.Command{host, relay}
}
