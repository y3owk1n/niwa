// niwa runs tools on disposable machines. See README.md.
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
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
	monitor := 1
	switch cmd {
	case "click", "find", "screen", "shot":
		if i := slices.Index(args, "--monitor"); i >= 0 {
			if v := strings.Join(args[i+1:], " "); v != "1" && v != "2" {
				return errors.New("--monitor is 1 or 2, at the end")
			}
			monitor, args = int(args[i+1][0]-'0'), args[:i]
		}
	}
	need := func(n int, what string) error {
		if len(args) < n {
			return fmt.Errorf("usage: niwa %s MACHINE %s", cmd, what)
		}
		return nil
	}
	switch cmd {
	case "create", "start", "up", "down", "delete":
		unlock, err := m.lock()
		if err != nil {
			return err
		}
		defer unlock()
	}
	switch cmd {
	case "create":
		return m.create()
	case "start":
		return m.begin()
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
		return m.run(args)
	case "app":
		if err := need(1, "PROGRAM..."); err != nil {
			return err
		}
		return m.app(args)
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
		return m.click(monitor, x, y)
	case "find":
		if err := need(1, "RRGGBB"); err != nil {
			return err
		}
		return m.find(monitor, args[0])
	case "screen":
		if err := need(1, "WIDTHxHEIGHT [SCALE]"); err != nil {
			return err
		}
		return m.screen(monitor, args[0], append(args[1:], "1")[0])
	case "monitors":
		if len(args) == 0 {
			return m.listMonitors()
		}
		if args[0] != "1" && args[0] != "2" {
			return errors.New("usage: niwa monitors MACHINE [1|2]")
		}
		return m.monitors(args[0])
	case "view":
		return m.view()
	case "shot":
		file := string(m) + ".png"
		if len(args) > 0 {
			file = args[0]
		}
		if err := m.shot(monitor, file); err != nil {
			return err
		}
		fmt.Println(file)
		return nil
	}
	return fmt.Errorf("unknown command %s, see: niwa help", cmd)
}
