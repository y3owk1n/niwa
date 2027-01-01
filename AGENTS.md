# Agent guide

For any AI agent that works on this repo. `CLAUDE.md` is a symlink to this file,
so edit this one. Personal notes go in `AGENTS.local.md` or `CLAUDE.local.md`,
which git ignores.

niwa is a Go CLI that tests tools on disposable Linux, Windows, and macOS machines. It uses
Lima to create, start, and stop a machine. It runs commands over SSH, and sends keys and
clicks to QMP, the control socket of QEMU. Lima and QEMU cannot run macOS well enough, so
there a process of niwa itself uses Apple's Virtualization framework and answers as QMP.

niwa itself knows nothing about the tools that it tests. What only one tool needs
belongs in the repo of that tool, or in its folder in `examples`.

## Where to look

| Question | File |
| --- | --- |
| How a user tests a tool | `docs/test-a-tool.md` |
| How to add a machine | `docs/add-a-machine.md` |
| Every key, header, variable, and path | `docs/reference.md` |
| How an AI uses niwa | `docs/ai.md` |
| What differs on Windows | `docs/windows.md` |
| How niwa runs on Linux and in WSL2 | `docs/linux.md` |
| What differs on macOS | `docs/macos.md` |

Each command is a function in a `cmd_` file, with its help. `main.go` puts them in order.
What differs inside Linux, Windows, and macOS is behind the interface in `guest.go`. What
runs the machine is behind the one in `engine.go`: `lima.go` for Linux and Windows, and
`mac.go` for macOS, whose process is in `vz_darwin_arm64.go`. A change to a command
updates `docs/reference.md` and `skills/niwa/SKILL.md`, when they name that command, in the
same commit. The tools of `niwa mcp` are in the `mcp` files.

## Try a change

`oku sync && oku allow` installs the tools. `oku.toml` lists them for
work on this repo, and `oku.pkg.toml` and `niwa-main.toml` list them for users.
Change all of them together.

`oku.lock` pins the files in `.oku`, comments too. After you edit one, run
`oku update qemu`, with the name of its package, or CI stops at the start.

`machines/` is compiled into the binary, so build after you edit it.

`~/.niwa` holds the user's machines, which take minutes to build. Test `create`
and `delete` in a separate home:

```sh
go vet . && go build -o bin/niwa .
export NIWA_HOME=/tmp/niwa-dev && mkdir -p $NIWA_HOME
bin/niwa create fedora
```

Keep that path short, because Lima refuses a socket path of 104 characters or
more. Afterwards run `bin/niwa delete` on each machine there, then remove the
folder.

Before you commit, run `just check` and `just e2e`. After a change to input,
desktops, monitors, or saved states, also run `niwa check` in `examples/window`
and `examples/neru` on the machines that it touches. The first
check on a stopped machine includes its boot, so measure speed on a running one.

## Release

release-please keeps a pull request open with the next version and `CHANGELOG.md`. It
reads the titles of the merged pull requests: `feat` and a breaking change, such as
`feat!`, give a new minor version, and `fix` gives a new patch version. After a merge of
that pull request, `.github/workflows/release-please.yml` tags the release and adds the
programs that `oku.pkg.toml` installs.

Do not push a version tag or edit `CHANGELOG.md` by hand. Mark a change as breaking when it
breaks a key of `niwa.toml`, a command, or an input of `action.yml`. Never delete a
`qemu-` release, because every niwa on Linux downloads it.

## What the code does not show

- **Run machine scripts over SSH, not as Lima provision scripts.** Lima reports a
  machine as ready when a provision script fails.
- **Turn machines off through QMP.** `limactl stop` presses the power button,
  which KDE can ignore, and then waits for minutes.
- **Save the machines again after a QEMU update.** A saved machine loads only in the
  QEMU build that saved it, and on the same kind of processor. `ready` boots the disk
  that a build leaves as `built`, and saves that.
- **Use QEMU 11.2 or newer.** From 9.2 to 11.1, QEMU looks for a setting of the
  graphics card at the wrong address when it saves or loads the second monitor. The
  byte that it finds decides the format, and one in 16 loads then fails with
  `Section footer error`. In 11.2 it finds a byte that is always 0.
- **Load a stopped machine with `-loadvm`.** A desktop then starts in 5 seconds, not
  30. Lima waits for its boot id in `/run/lima-boot-done`, and a saved state has an old
  one, so `markBooted` writes the new one.
- **Read the screen as PPM.** QEMU writes PNG several times slower, and the machine
  stands still meanwhile.
- **Keep the pointer out of the screen.** A desktop that draws it there covers the text
  that a check reads. The kernel hides the pointer of the graphics card from desktops
  that do not know virtual machines. `AQ_NO_ATOMIC` helps Hyprland, the part `no-pointer`
  helps COSMIC and niri, and `hidePointer` helps Windows.
- **Give Mesa no threads in a desktop.** Wayfire and Debian's Sway do not wait for
  them. The kernel then copies a buffer that is not drawn yet, and the screen of QEMU
  stays one change behind. `LP_NUM_THREADS=0` in `parts/tty.sh` prevents it.
- **Set the clock after a reset.** The clock restarts at the time of the save.
- **Leave no job of the system to a reset.** The new time starts every job that was due
  since the save. A day after its build, Windows kept four processors busy for 16
  seconds after each reset. `reset` stops the timers of Linux, and `quietWindows` turns
  the jobs of Windows off.
- **Keep the saved state of Windows small.** A reset loads all of it. Windows fills its
  free memory with files, so `quietWindows` empties that cache. A reset then takes 4
  seconds and not 10.
- **Change `finished` with `finish`.** Each machine is then saved again at its next
  start, without a new build.
- **Retry the first click after a login.** The desktop can lose it.
- **Wait before you touch GNOME's overview.** If you close it during the
  login animation, GNOME ignores all input until the next login.
- **Choose a Debian image named `generic`.** The kernel of `genericcloud` has no
  graphics drivers. `debian-13` in Lima is a `genericcloud` image.
- **Clear launch tokens from the session.** Sway and Hyprland give one to
  `niwa-session`. Every app that inherits it opens on the first monitor.
- **niri must not know that it has no GPU.** It refuses Mesa's software renderer, so
  `niri.sh` changes the name that Mesa gives it, and removes the node for 3D.
- **Give no machine a GPU.** QEMU 11.2 cannot save a machine that has one, so every
  reset would boot it.
- **Hyprland and Wayfire return to their config when a monitor comes or goes.** So
  their `/etc/niwa/screen` writes the config.
- **Windows has one card for each monitor.** Its main monitor is the card in the
  highest PCI slot.
- **Turn off the USB interrupts only for the Windows install.** With them on, the
  installer took an hour. With them off, QEMU 11.2 crashes when it loads a saved
  state.
- **Pause a machine before a save.** QEMU 11.2 forgets a graphics command that it gets
  just before a save. The desktop then freezes after each load, when it wants to draw.
- **Restart QEMU after a save.** After a save, QEMU 11.2 on a Mac leaves the
  firmware's flash chip writable. A machine then hangs when it changes a firmware
  setting, as `bcdedit` does on Windows.
- **Do not boot Windows after `niwa down`.** Its disk lost power, and one such
  boot hung. `reset` starts it from a saved state instead.
- **Never leave Windows without a working display driver.** It then hangs at the
  boot spinner.
- **Run Windows desktop commands through port 2222.** Lima's own SSH server runs
  them outside the desktop, where they cannot open a window.
- **Start every such command with `windowsSession`.** Without it, each command
  opens a terminal window for a moment, which takes the focus.
- **Keep the output of a check out of a shared SSH connection.** The connection for
  Windows commands outlives the command. If its proxy holds the output open, niwa
  waits for it and fails the check.
- **Start a Windows app from a script for `cscript`.** PowerShell takes twice as long
  after a reset, which every check pays.
- **Wait for a program to exit before a save.** Neru saved while it exited
  could not start again after a reset.
- **macOS 27 draws only in a window that is on the screen.** macOS 26 also drew in a hidden
  one. So the process of a macOS machine shows 4 by 4 pixels of it, under all other windows.
- **Do not use the private API of Apple for a screenshot or VNC.** The screenshot crashed
  the machine in our test, and its VNC server listens on every network.
- **A saved state of macOS loads only with the same devices.** After a change in
  `configure`, change `macShape`, and each machine is saved again.
- **Load a saved state of macOS with the size that its monitor had.** With another one, macOS
  sees a new monitor, and at times cannot tell which space is in front. With the right one,
  Apple's framework refuses each new size. `niwa screen` then saves the machine as it is, and
  loads it with another monitor.
- **A saved state of macOS does not load on a locked Mac.** The file stays readable, but
  macOS holds back the key to it. The screen and the input still work.
- **Turn the first-day jobs of macOS off.** A new macOS downloads gigabytes and looks
  through its files for hours. In a saved state, that starts again after every reset.
- **Leave the file cache of macOS in its saved state.** `purge` made the state larger and
  the first start of Safari twice as slow. On Windows, the opposite is true.
- **Tell the recovery system of macOS its language.** A new machine asks for one otherwise,
  in the language of the region. `unprotect` sets it in the firmware first.
