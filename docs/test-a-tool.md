# Test a tool

Add a `niwa.toml` and a folder of checks to your tool's repo. `niwa check` then
builds the tool, resets each machine, copies the tool in, and runs the checks.

[Install niwa](../README.md#install) first.

To start with a check that passes, run `niwa init` and then `niwa check` in the folder
of your tool. Then change `niwa.toml` and `checks/works` as the steps below show.

## Write the first check

These steps test a Go command line tool called `hello`, which prints `hello`. The
result is in [`examples/hello`](../examples/hello), which also builds for
Windows.

1. Create `niwa.toml` at the root of the repo. The machines have the same
   kind of processor as your computer, and this one runs Linux, so build for that.

	```toml
	name = "hello"
	build = "CGO_ENABLED=0 GOOS=linux go build -o build/hello ."
	files = ["build/hello"]
	checks = "checks"
	machines = ["fedora"]
	```

2. Create `checks/greets`. A check runs on your computer, and its first argument is the
   name of the machine.

	```sh
	#!/bin/bash
	set -euo pipefail
	out=$(niwa run "$1" hello)
	[ "$out" = hello ] || { echo "want hello, got $out"; exit 1; }
	```

3. Make the check executable. niwa ignores files that are not.

	```sh
	chmod +x checks/greets
	```

4. Run every check on every machine in `niwa.toml`.

	```sh
	niwa check
	```

	A line at the bottom of the terminal shows each check that runs. niwa prints the
	result when the check ends.

	```
	PASS  fedora           greets               1.0s
	1 passed in 1.6s
	```

To run less, name the checks, the machines, or both, as in
`niwa check greets fedora`.

After you fixed something, `niwa check --failed` runs only what failed the last time.

While you work on the tool, `niwa check greets fedora --watch` runs the check again each time
that you save a file. It builds the tool first, and goes on until Ctrl+C.

When a machine has many checks, `niwa check --jobs 3` runs three of them at the same time,
each on its own copy of the machine. After a failure on a copy, only the screenshots and
the other files stay. Run that check alone to look at the machine.

When a check does not fit a machine, print the reason and exit with 77. The result is then
`SKIP`, not `FAIL`.

```sh
[ "$NIWA_RECIPE" != windows ] || { echo "hello has no service on Windows"; exit 77; }
```

## Test a desktop app

List desktop machines, such as `machines = ["gnome", "kde"]`. Then use these
commands in a check:

- `niwa app "$1" hello` starts the app and leaves it open.
- `niwa open "$1" page.html` shows one of your `files`, or a web address, in a browser.
- `niwa push "$1" other.html` copies one more file to the machine, to open it there.
- `niwa type "$1" "some text"` types on the machine's keyboard.
- `niwa key "$1" super+q` presses keys together.
- `niwa clipboard "$1" "日本"` puts any text on the clipboard, to paste with
  `niwa key "$1" ctrl+v`, or `super+v` on macOS. Without a text, it prints what an app copied.
- `niwa click "$1" 640 400` clicks at a pixel of the screenshot. Add `right`,
  `middle`, or `double` for another click.
- `niwa move "$1" 640 400` moves the pointer there, `niwa scroll "$1" down 3` turns
  the wheel, and `niwa drag "$1" 640 400 900 400` drags.
- `niwa shot "$1" build/hello.png` saves a screenshot.
- `niwa click "$1" --text "Sign in"` clicks a text on the screen, so you need no pixel.
- `niwa find "$1" ff00ff` prints where a colour is on the screen. Give a button an
  unusual colour to find out where it is. `niwa find "$1" --text "Sign in"` does the
  same for a text, and `niwa read "$1"` prints all text on the screen.

An app needs time to open, so these commands can wait up to a number of seconds:

- `niwa app --wait 10 "$1" hello` until the app shows its window. `niwa open` can wait
  in the same way.
- `niwa find "$1" ff00ff --wait 10` until the colour is there and stands still. It also
  waits for a `--text`, and so does `niwa click`.
- `niwa shot "$1" build/hello.png --wait 10` until the whole screen stands still. It
  does that before the app opens too, so wait for the app first.
- `niwa run --wait 10 "$1" hello status` until the command succeeds.

[`examples/window`](../examples/window) clicks a button in a browser this way.

To watch a check while it runs, open the screen with `niwa view gnome`.

To test on Windows or macOS as well, read [Test on Windows](windows.md) or
[Test on macOS](macos.md).

## Test at another scale

Desktops start at 100% scale. To test at 160%, set the scale before you open your app.
Windows does not offer 160%, so take 150% or 175% there. macOS has only 100% and 200%.

```sh
niwa screen "$1" 1.6
```

The next check starts at 100% again. To run every check at that scale, put the line in
[`prepare`](#prepare-a-machine-once). A scale such as 1.6 finds tools that mix up the
pixels of the screen and the units of the desktop.

## Test with two monitors

Every machine starts with one monitor, and each check starts with one again. A macOS
machine has no second one.

1. Turn the second monitor on.

	```sh
	niwa monitors "$1" 2
	```

	The desktop sees this as a new cable. The second monitor has 1024 by 768
	pixels on Linux, and 1920 by 1080 pixels on Windows. It is always directly to the
	right of the first one.

2. To give it a different scale, set its size and scale.

	```sh
	niwa screen "$1" 1280x800 1.25 --monitor 2
	```

3. Add `--monitor 2` to `click`, `move`, `drag`, `shot`, or `find`. The pixels start
   at the top left corner of that monitor.

	```sh
	niwa click "$1" 640 400 --monitor 2
	```

4. Open a page on that monitor. niwa fails when the browser opens on the other one.

	```sh
	niwa open "$1" page.html --monitor 2
	```

Most desktops open a new window on the monitor that you clicked last. That also works for
your own app.

To compare a position that your tool reports with a pixel, use the output of
`niwa monitors "$1"`. Divide the pixel by the scale, then add the `X` or `Y` of the
monitor.

## Test two projects at the same time

Two projects can use the same machine, and you do not have to set anything up. While one
runs its checks on `kde`, or works on it by hand, the other gets a copy such as
`kde-hello`. The same goes for two checkouts of one project.

`niwa up`, `start`, and `reset` keep a machine for your project, and so does a check that
fails. It stays yours until it is off, or until no niwa command used it for an hour.

In the folder of your project, `kde` then means your copy. Your checks and commands stay
the same, and neither project sees what the other does. `niwa list` shows whose copy it
is.

- A copy takes a moment to make, and disk space only for what changes later. It needs
  memory of its own while it runs.
- niwa waits for the other checks instead when the copy does not fit in half of your
  computer's memory. It also waits on a Linux file system that cannot share space between
  files, such as ext4.
- Outside a folder with a `niwa.toml`, niwa does not know your project. Another one can
  then reset the machine that you work on.
- `niwa clean` deletes the copies that do not run.

## Build the tool inside a machine

A tool that needs a Linux compiler can build in a machine of its own. The
`build` commands can use niwa.

```sh
niwa start hello-build
tar -cf - src | niwa run hello-build tar -xf -
niwa run hello-build make -C src </dev/null
niwa run hello-build cat src/hello </dev/null > build/hello
```

[Add a machine](add-a-machine.md) shows how to define `hello-build` in your repo.
[The Neru example](../examples/neru) builds this way.

## Prepare a machine once

Some tools need a slow step first, such as a click on a permission prompt. Put
that step in an executable and name it in `niwa.toml`.

```toml
prepare = "prepare"
```

niwa runs `prepare` once on each machine and saves the result. Every later check
starts from that saved state. When you edit `prepare`, niwa runs it again.

Before `prepare` ends, quit the tool. Otherwise the saved state contains the old copy
of the tool, still running.

```sh
niwa quit "$1" hello
```

## Find out why a check fails

When a check fails, niwa prints the paths of a screenshot of each monitor, of the
output of the last `niwa app`, and of `steps.txt`. That file lists the niwa commands of
the check, with a picture of the screen before each click, key, or other change. On Linux,
`system.log` has what the system and the desktop wrote since the reset, which helps when the
desktop froze or a program crashed.

To look closer:

1. Run that check on one machine.

	```sh
	niwa check greets fedora
	```

2. Look at the machine. niwa leaves it as the check left it.

	```sh
	niwa shot gnome                    # a desktop machine's screen
	niwa log gnome                     # the output of the last niwa app
	niwa log -f gnome                  # the same, live, also during the next checks
	niwa sh fedora                     # a shell
	```

3. To start again from a clean machine that has the tool, run `niwa up fedora`.

4. When a check fails only sometimes, run it more often with
   `niwa check greets fedora --times 10`.

5. When you finish, run `niwa down --all` to free the memory.
