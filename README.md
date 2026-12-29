# niwa

niwa runs your tool on disposable Linux desktops from a Mac, and checks that the
tool works there. Each desktop is a [Lima](https://lima-vm.io) virtual machine,
which niwa calls a machine. niwa builds a machine once and saves it while it
runs. Before each check, niwa resets the machine to that saved state. A reset
takes one to two seconds.

## Requirements

- A Mac with Apple silicon
- Go 1.27 or later
- 1 GB of disk for Lima and QEMU, and 1 to 9 GB for each machine
- 4 GB of memory for each machine that runs

## Start a machine

1. Build niwa and add it to your `PATH`.

	```sh
	go build -o bin/niwa .
	export PATH=$PWD/bin:$PATH
	```

2. Download Lima and QEMU into `~/.niwa`.

	```sh
	niwa setup
	```

3. Build the plain Fedora machine and run a command on it.

	```sh
	niwa create fedora
	niwa run fedora cat /etc/fedora-release
	```

	The command prints `Fedora release 44 (Forty Four)`.

4. Stop the machine.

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
| macOS | [Not supported yet](docs/macos-and-windows.md) |
| Windows | [Not supported yet](docs/macos-and-windows.md) |

The machines run ARM64 Linux and draw without a GPU.

## Documentation

- [Test a tool](docs/test-a-tool.md) shows how to write checks for your own tool.
- [Add a machine](docs/add-a-machine.md) shows how to add another Linux system.
- [Reference](docs/reference.md) lists every key, variable, and path.
- [macOS and Windows](docs/macos-and-windows.md) explains why niwa does not
  support them yet.
