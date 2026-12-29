// niwa runs tools on disposable machines. See README.md.
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

//go:embed usage.txt
var usage string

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
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	cmd, args := args[0], args[1:]
	switch cmd {
	case "setup":
		return setup()
	case "machines":
		return listRecipes()
	case "list":
		return listMachines()
	case "check":
		return check(args)
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	}
	if len(args) == 0 {
		return fmt.Errorf("%s needs a machine, see: niwa help", cmd)
	}
	m, args := machine(args[0]), args[1:]
	need := func(n int, what string) error {
		if len(args) < n {
			return fmt.Errorf("usage: niwa %s MACHINE %s", cmd, what)
		}
		return nil
	}
	switch cmd {
	case "create", "up", "down", "delete":
		unlock, err := m.lock()
		if err != nil {
			return err
		}
		defer unlock()
	}
	switch cmd {
	case "create":
		return m.create()
	case "up":
		return up(m)
	case "down":
		return m.discard()
	case "delete":
		return m.lima("delete", "--force", string(m))
	case "push":
		t, err := loadTool()
		if err != nil {
			return err
		}
		return t.push(m)
	case "run":
		if err := need(1, "COMMAND..."); err != nil {
			return err
		}
		return m.ssh(inSession(args), os.Stdin, os.Stdout, os.Stderr)
	case "app":
		if err := need(1, "PROGRAM..."); err != nil {
			return err
		}
		return m.ssh(inSession([]string{"sh", "-c", `setsid "$@" > /tmp/app.log 2>&1 < /dev/null &`, "sh"}, args...), nil, os.Stdout, os.Stderr)
	case "sh":
		return m.shell()
	case "type":
		if err := need(1, "TEXT"); err != nil {
			return err
		}
		return m.typeText(strings.Join(args, " "))
	case "key":
		if err := need(1, "KEY[+KEY]"); err != nil {
			return err
		}
		return m.key(args[0])
	case "click":
		var x, y int
		if _, err := fmt.Sscan(strings.Join(args, " "), &x, &y); err != nil {
			return errors.New("usage: niwa click MACHINE X Y")
		}
		return m.click(x, y)
	case "shot":
		file := string(m) + ".png"
		if len(args) > 0 {
			file = args[0]
		}
		if err := m.shot(file); err != nil {
			return err
		}
		fmt.Println(file)
		return nil
	}
	return fmt.Errorf("unknown command %s, see: niwa help", cmd)
}
