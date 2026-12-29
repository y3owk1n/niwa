# Test a tool

Add a `niwa.toml` and a folder of checks to your tool's repo. `niwa check` then
builds the tool, resets each machine, copies the tool in, and runs the checks.

[Install niwa](../README.md#install) first.

## Write the first check

These steps test a Go command line tool called `hello`, which prints `hello`. The
result is in [`examples/hello`](../examples/hello), which also builds for
Windows.

1. Create `niwa.toml` at the root of the repo. The machines are ARM64, and this
   one runs Linux, so build for that.

	```toml
	name = "hello"
	build = "CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o build/hello ."
	files = ["build/hello"]
	checks = "checks"
	machines = ["fedora"]
	```

2. Create `checks/greets`. A check runs on the Mac, and its first argument is the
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

	niwa prints one line for each check on each machine.

	```
	PASS  fedora     greets               1.0s
	```

To run less, name the checks, the machines, or both, as in
`niwa check greets fedora`.

## Test a desktop app

List desktop machines, such as `machines = ["gnome", "kde"]`. Then use these
commands in a check:

- `niwa app "$1" hello` starts the app and leaves it open.
- `niwa type "$1" "some text"` types on the machine's keyboard.
- `niwa key "$1" super+q` presses keys together.
- `niwa click "$1" 640 400` clicks at a pixel of the screenshot.
- `niwa shot "$1" build/hello.png` saves a screenshot.

An app needs time to open. Repeat a query until it succeeds, as `start_neru`
does in [the Neru example](../examples/neru/lib.sh).

To test on Windows as well, read [Test on Windows](windows.md).

## Prepare a machine once

Some tools need a slow step first, such as a click on a permission prompt. Put
that step in an executable and name it in `niwa.toml`.

```toml
prepare = "prepare"
```

niwa runs `prepare` once on each machine and saves the result. Every later check
starts from that saved state. When you edit `prepare`, niwa runs it again.

Before `prepare` ends, stop the tool and wait until it exits. Otherwise the
saved state contains the old copy of the tool, still running.

```sh
niwa run "$1" sh -c 'pkill -x hello; while pgrep -x hello >/dev/null; do sleep 0.1; done'
```

## Find out why a check fails

1. Run that check on one machine.

	```sh
	niwa check greets fedora
	```

2. Look at the machine. niwa leaves it as the check left it.

	```sh
	niwa shot gnome                    # a desktop machine's screen
	niwa run gnome cat /tmp/app.log    # the output of the last niwa app
	niwa sh fedora                     # a shell
	```

3. To start again from a clean machine that has the tool, run `niwa up fedora`.

4. When you finish, run `niwa down fedora` to free the memory.
