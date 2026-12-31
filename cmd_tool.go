package main

import (
	"errors"
	"path/filepath"

	"github.com/spf13/cobra"
)

func checkCommand() *cobra.Command {
	var o options
	var watching bool
	c := &cobra.Command{
		Use:               "check [CHECK...] [MACHINE...]",
		Short:             "Run the tool's checks, each on a freshly reset machine",
		ValidArgsFunction: completeCheck,
		RunE: func(_ *cobra.Command, args []string) error {
			if o.times < 1 {
				return errors.New("--times is a number from 1")
			}
			if o.jobs < 1 {
				return errors.New("--jobs is a number from 1")
			}
			if watching {
				return watch(args, o)
			}
			return check(args, o)
		},
	}
	c.Flags().BoolVar(&o.failed, "failed", false, "run only what failed the last time")
	c.Flags().IntVar(&o.jobs, "jobs", 1, "how many checks of a machine run at the same time, on copies of it")
	c.Flags().IntVar(&o.times, "times", 1, "how often to run each check, to find one that fails sometimes")
	c.Flags().BoolVarP(&watching, "watch", "w", false, "run them again after each change in the project, until Ctrl+C")
	jsonFlag(c, &o.json)
	c.MarkFlagsMutuallyExclusive("watch", "json")
	c.Example = `  niwa check                      # every check on every machine of niwa.toml
  niwa check saves gnome kde      # one check on two machines
  niwa check --failed             # what failed the last time
  niwa check saves gnome --watch  # again after each change
  niwa check saves --times 10     # to find out how often it fails`
	return c
}

func upCommand() *cobra.Command {
	c := locked(reserved, "up MACHINE", "Build the tool, reset the machine, and copy the tool in", up)
	c.Example = `  niwa up gnome && niwa app gnome hello`
	return c
}

func pushCommand() *cobra.Command {
	c := onMachine("push MACHINE [FILE...]", "Copy the tool in again, or other files", func(m machine, files []string) error {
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
	})
	c.Example = `  niwa push gnome                 # the files of niwa.toml
  niwa push gnome ./tool          # any file, also without a niwa.toml`
	return c
}
