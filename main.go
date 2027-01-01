// niwa runs tools on disposable machines. See README.md.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"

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
		Short:         "Test a tool on disposable Linux, Windows, and macOS desktops",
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
	group("Machines",
		machinesCommand(), createCommand(), startCommand(), resetCommand(), listCommand(), downCommand(), copyCommand(), deleteCommand(),
		plain("clean", "Free disk space, and keep your machines", clean),
	)
	group("Your tool",
		plain("init", "Write a niwa.toml and a first check in this folder", initTool),
		checkCommand(), upCommand(), pushCommand(),
	)
	group("The desktop",
		runCommand(), appCommand(), openCommand(), logCommand(), quitCommand(), shCommand(),
		typeCommand(), clipboardCommand(), keyCommand(), clickCommand(), moveCommand(), dragCommand(), scrollCommand(),
		shotCommand(), findCommand(), readCommand(), viewCommand(), monitorsCommand(), screenCommand(),
	)
	group("For an AI",
		plain("mcp", "Let an AI app use niwa, over the Model Context Protocol", serveMCP),
		plain("guide", "Print how to test with niwa, for an AI that has a shell", func() error {
			fmt.Print(agentGuide())
			return nil
		}),
	)
	root.AddCommand(macHostCommands()...)
	usage := root.UsageTemplate()
	for _, title := range []string{"Usage:", "Examples:", "{{.Title}}", "Additional Commands:", "Global Flags:", "\nFlags:"} {
		text := strings.TrimSpace(title)
		usage = strings.ReplaceAll(usage, title, strings.Replace(title, text, toOut.paint(bold, text), 1))
	}
	root.SetUsageTemplate(usage)
	return root
}
