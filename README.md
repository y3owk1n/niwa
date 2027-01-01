# niwa

niwa runs your tool on disposable Linux, Windows, and macOS desktops, and checks that
the tool works there. It runs on Linux, on Macs, and on Windows with WSL2. macOS desktops
need a Mac. Each desktop is a virtual machine, which niwa calls a machine. niwa builds a
machine once and saves it while it runs. Before each check, niwa resets the machine to
that saved state. A reset takes about a second on Linux, and up to 12 seconds on Windows
and macOS.

niwa is alpha software. Until version 1.0, a new minor version such as 0.2.0 can change
how things work, and the [changelog](https://github.com/y3owk1n/niwa/releases) says what.

Your checks are scripts in any language. They can type, click, take screenshots,
find a colour or a text on the screen, and plug in a second monitor. When one fails, niwa
keeps a screenshot. A tool can also bring machines of its own.

![niwa check runs one check on Windows 11, GNOME, KDE Plasma, Hyprland, and Sway. On each desktop the pointer clicks, scrolls, and drags a box, and the check passes.](docs/demos/desktops.gif)

One command checks five desktops, up to three at the same time. This is the `mouse`
check of [`examples/window`](examples/window). The recordings on this page run at
real speed.

## What you can do with it

### Find a bug that only some systems have

This tool works on Fedora and fails on Debian and Ubuntu. One command shows it, and
shows that the fix works on all three.

![niwa check passes on Fedora and fails on Debian and Ubuntu, which put the version in quotes. After a change to the tool it passes on all three.](docs/demos/bug.gif)

### Test a real app on real desktops

[Neru](https://github.com/y3owk1n/neru) puts a label on each button, and clicks the one
whose label you type. Try it by hand first, and then let
[`examples/neru`](examples/neru) check it on every desktop.

![Labels appear on the buttons of a page in GNOME. niwa types a label, and the button says that it was clicked. A check then does the same on a fresh machine and passes.](docs/demos/app.gif)

### Break a machine, and get it back in a second

Every check starts from a saved state, so it can delete, install, and configure anything.

![rm -rf deletes the whole system of a KDE machine, and its menu shows boxes for letters. niwa up brings everything back in about a second.](docs/demos/reset.gif)

### Plug in a second monitor

![A second monitor turns on in GNOME. A browser opens on it, niwa clicks its button there, and the monitor turns off again.](docs/demos/monitors.gif)

### Use a desktop from your terminal

niwa presses keys, clicks, drags, and takes screenshots. Do it by hand, or from a script
in any language.

![niwa opens a text editor from the launcher of KDE Plasma, clicks New File by its text, types a sentence, and drags the window.](docs/demos/terminal.gif)

### Let an AI test for you

An AI app can start a desktop, copy your program in, click through it, and look at the
screen. Here a small model gets a to-do list with a bug, and finds it.

![An AI copies a page to GNOME, opens it, adds three items, and deletes the first one. The last one disappears. The AI reports the bug and the line that causes it.](docs/demos/ai.gif)

The terminal lists each call of the AI. niwa has a server for the Model Context Protocol,
and a guide for an AI that has only a shell. [Let an AI use niwa](docs/ai.md) shows how to
connect one.

## Requirements

- A Mac with Apple silicon, [Linux with KVM](docs/linux.md#linux), or
  [Windows 11 with WSL2](docs/linux.md#windows)
- [Lima](https://lima-vm.io) 2.3 and QEMU 11.2, which oku installs with niwa
- 1 GB of disk for Lima and QEMU, 1 to 10 GB for each Linux machine, 25 GB for
  Windows, and 60 GB for macOS
- 4 GB of memory for each Linux machine that runs, and 8 GB for Windows or macOS

## Install

```sh
oku add github:y3owk1n/niwa
```

[oku](https://github.com/y3owk1n/oku) installs the newest release, and Lima and QEMU for
niwa only. They do not appear on your `PATH`. Tab completes the commands and the names of
machines and checks. For the newest commit instead of a release, add
`github:y3owk1n/niwa#niwa-main`.

To build niwa yourself, run `oku sync && oku allow` in this repo, and then
`go build -o bin/niwa .`. Without oku, install Go 1.27, Lima, and QEMU first.

In GitHub Actions, use [`y3owk1n/niwa`](docs/linux.md#ci) as an action.

## Start a machine

1. Build the plain Fedora machine and run a command on it.

	```sh
	niwa create fedora
	niwa run fedora cat /etc/fedora-release
	```

	The command prints `Fedora release 44 (Forty Four)`.

2. Stop the machine.

	```sh
	niwa down fedora
	```

To see a desktop, run `niwa create gnome` and then `niwa shot gnome`. The first
command takes about two minutes. The second one saves a screenshot
and prints its path.

## Supported systems

| System | State |
| --- | --- |
| Fedora 44, Debian 13, Ubuntu 26.04, and openSUSE Tumbleweed without a desktop (`fedora`, `debian`, `ubuntu`, `opensuse`) | Works |
| GNOME, KDE Plasma, COSMIC, and Budgie on Fedora (`gnome`, `kde`, `cosmic`, `budgie`) | Works |
| Sway on Fedora, Debian, Ubuntu, and openSUSE (`sway`, `debian-sway`, `ubuntu-sway`, `opensuse-sway`) | Works |
| X11 with Openbox on the same four (`x11`, `debian-x11`, `ubuntu-x11`, `opensuse-x11`), and with i3 on Fedora (`i3`) | Works |
| Hyprland on Debian unstable (`hyprland`) | Works |
| labwc, mango, River, scroll, SwayFX, Umbriel, and Wayfire on Fedora (`labwc`, `mango`, `river`, `scroll`, `swayfx`, `umbriel`, `wayfire`) | Works |
| niri on Fedora (`niri`) | Works |
| Windows 11 (`windows`) | Works, after you [download the installer](docs/windows.md) |
| macOS 27 (`macos`) | Works on a Mac with macOS 27, with one monitor, see [Test on macOS](docs/macos.md) |

The machines have the same kind of processor as your computer, and draw without a GPU.
Every desktop but macOS can use two monitors. `niwa machines` lists the machines.

## Examples

- [`examples/hello`](examples/hello) tests a small command line tool.
- [`examples/window`](examples/window) clicks a button in a browser, with one monitor
  and with two, and drags and scrolls.
- [`examples/oku`](examples/oku) tests a package manager. Set `OKU_SRC` to a clone
  of [oku](https://github.com/y3owk1n/oku).
- [`examples/neru`](examples/neru) tests a desktop app with keys and clicks. It
  builds the Linux and Windows programs in a machine of its own, and the macOS program
  on your Mac. Set `NERU_SRC` to a clone of [Neru](https://github.com/y3owk1n/neru).

## Documentation

- [Test a tool](docs/test-a-tool.md) shows how to write checks for your own tool,
  with one monitor or two.
- [Add a machine](docs/add-a-machine.md) shows how to add another Linux system, in
  your own repo or in niwa.
- [Let an AI use niwa](docs/ai.md) shows how to connect an AI app, or an AI in a terminal.
- [Use niwa on Linux or Windows](docs/linux.md) shows how to set up KVM and WSL2, and
  how to run niwa in CI.
- [Test on Windows](docs/windows.md) shows how to build the Windows machine, and
  what differs from Linux.
- [Test on macOS](docs/macos.md) shows how to build the macOS machine, and how to give
  your tool the permissions that macOS asks for.
- [Reference](docs/reference.md) lists every key, variable, and path.

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) shows how to build niwa and test a change.
Before you run niwa on code from someone else, read [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
