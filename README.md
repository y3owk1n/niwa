# niwa

niwa runs your tool on disposable Linux and Windows desktops from a Mac, and
checks that the tool works there. Each desktop is a
[Lima](https://lima-vm.io) virtual machine, which niwa calls a machine. niwa
builds a machine once and saves it while it runs. Before each check, niwa resets
the machine to that saved state. A reset takes about two seconds.

## Requirements

- A Mac with Apple silicon
- [Lima](https://lima-vm.io) 2.3 and QEMU 11, which oku installs with niwa
- 1 GB of disk for Lima and QEMU, 1 to 9 GB for each Linux machine, and 25 GB
  for Windows
- 4 GB of memory for each Linux machine that runs, and 8 GB for Windows

## Install

```sh
oku add github:y3owk1n/niwa#niwa-main
```

[oku](https://github.com/y3owk1n/oku) builds the newest commit and installs Lima
and QEMU for niwa only. They do not appear on your `PATH`.

To build niwa yourself, run `oku sync && oku allow` in this repo, and then
`go build -o bin/niwa .`. Without oku, install Go 1.27, Lima, and QEMU first.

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
command takes about two minutes. The second one saves a screenshot as
`gnome.png`.

## Supported systems

| System | State |
| --- | --- |
| Fedora 44 without a desktop (`fedora`) | Works |
| GNOME on Fedora 44 (`gnome`) | Works |
| KDE Plasma on Fedora 44 (`kde`) | Works |
| Hyprland on Debian unstable (`hyprland`) | Works |
| Windows 11 (`windows`) | Works, after you [download the installer](docs/windows.md) |
| macOS | [Not supported yet](docs/macos.md) |

The machines are ARM64 and draw without a GPU.

## Examples

- [`examples/hello`](examples/hello) tests a small command line tool.
- [`examples/oku`](examples/oku) tests a package manager. Set `OKU_SRC` to a clone
  of [oku](https://github.com/y3owk1n/oku).
- [`examples/neru`](examples/neru) tests a desktop app with keys and clicks. Set
  `NERU_BIN` to an ARM64 Linux build of [Neru](https://github.com/y3owk1n/neru),
  or `NERU_EXE` to an ARM64 Windows build.

## Documentation

- [Test a tool](docs/test-a-tool.md) shows how to write checks for your own tool.
- [Add a machine](docs/add-a-machine.md) shows how to add another Linux system.
- [Test on Windows](docs/windows.md) shows how to build the Windows machine, and
  what differs from Linux.
- [Reference](docs/reference.md) lists every key, variable, and path.
- [macOS](docs/macos.md) explains why niwa does not support it yet.

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) shows how to build niwa and test a change.
Before you run niwa on code from someone else, read [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
