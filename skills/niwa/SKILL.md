---
name: niwa
description: Run and test any program on disposable Linux, Windows, and macOS desktops with the niwa command. Use when a program has to run on another system than this one, when a bug shows on only one distro or desktop, or when a project has a niwa.toml.
---

# Test with niwa

A machine is a virtual desktop on this computer. A reset undoes everything, so install,
delete, and break what you like on it. It takes about a second on Linux, and up to 12
seconds on Windows and macOS.

When you have the tools of `niwa mcp`, use them for the steps below. They return the screen
as a picture. The commands here are for a shell.

## 1. Start a machine

```sh
niwa list             # built and running machines
niwa machines         # every machine that niwa can build
niwa start fedora     # builds a missing one first, which takes minutes
```

Take a machine without a desktop (`fedora`, `debian`, `ubuntu`, `opensuse`) for a command
line tool. Each machine that runs needs 4 GB of memory, and `windows` and `macos` 8 GB. Ask
the user before you build one of those two. `windows` takes about an hour and a manual
download, and `macos` a download of 25 GB and a Mac with macOS 27.

## 2. Run the program

```sh
niwa push fedora ./tool                # to /opt/files, or to /opt/NAME in a project
niwa run fedora tool --help            # returns the output and the exit code
niwa run fedora sh -c 'tool | wc -l'   # pipes and variables need a shell there
niwa run windows powershell -Command 'tool | Measure-Object -Line'
```

Pushed programs are on `PATH`. Build them for the processor of this computer and the system
of the machine. For Go on a Mac, that is `CGO_ENABLED=0 GOOS=linux GOARCH=arm64`.

## 3. Use the desktop

Act, look, then act again.

```sh
niwa app --wait 20 gnome gnome-text-editor    # returns when the window shows
niwa open --wait 20 gnome https://example.com # a page, or a pushed file, in a browser
niwa read gnome                               # each text as X Y WIDTH HEIGHT TEXT
niwa click gnome --text "Open" --wait 5
niwa click gnome 640 400 double
niwa type gnome "some text"
niwa key gnome ctrl+s
niwa shot gnome shot.png --wait 5
niwa log gnome                                # the output of the last niwa app
```

- Click by `--text`, or take the pixel from `niwa read` or `niwa find`. A pixel that you
  estimate from a picture misses when you see the picture smaller than its file.
- `--text` and `niwa read` recognise letters in a screenshot, and can misread small or
  unusual ones. Look for what `niwa read` prints, or for a colour with `niwa find gnome ff00ff`.
- `niwa monitors gnome 2` adds a second monitor, and `--monitor 2` uses it. `macos` has one.
- On `macos`, shortcuts use `super`, which is the Command key. Run
  `niwa run macos niwa-allow /opt/NAME/App.app` before you start an app that controls other
  apps or records the screen. It takes the path of a program too.
- `niwa screen gnome 1.5` sets the scale. Desktop apps often break there.
- `niwa reset gnome` gives you a clean machine.

## 4. Write a check

A check keeps the test for later, and runs it on every machine. `niwa init` writes a
`niwa.toml` and a check that passes. Change both.

```toml
name = "tool"
build = "CGO_ENABLED=0 GOOS=linux go build -o build/tool ."  # runs on this computer
files = ["build/tool"]                                       # to /opt/tool before each check
checks = "checks"
machines = ["fedora", "ubuntu", "gnome"]
```

Each executable file in `checks` is a check. It runs on this computer with the name of the
machine as `$1`. Exit code 0 passes, any other fails, and 77 skips a machine that the check
does not fit. Print the reason first, because niwa shows it.

```sh
#!/bin/bash
set -euo pipefail
niwa app --wait 20 "$1" tool
niwa click "$1" --text "Save" --wait 5
niwa find "$1" --text "Saved" --wait 5 >/dev/null || { echo "it was not saved"; exit 1; }
```

```sh
niwa check                # all checks on all machines
niwa check saves gnome    # one check on one machine
niwa check --failed       # what failed the last time
niwa check --json         # the results as JSON, also for niwa list and niwa machines
```

Each check starts on a clean machine. Wait with `--wait`, which ends as soon as it can,
where you would use `sleep`.

## 5. Find out why a check fails

niwa prints the output of the check and the paths of what it kept. Read `steps.txt` first.
It lists each niwa command, with a picture of the screen from just before it. The machine
stays as the check left it, so look at it with the commands of step 3.

`niwa help COMMAND` explains a command.

## Completion

Done when `niwa check` exits with 0 on every machine that the user named, or, without a
check, when the output or screenshot that you report comes from a run after your last change.
Then run `niwa down MACHINE` for each machine that you started. Leave the others on, because
someone else can be using them.
