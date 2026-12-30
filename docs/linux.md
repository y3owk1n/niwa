# Use niwa on Linux or Windows

niwa runs on Linux, and on Windows inside WSL2. Both need KVM, which lets a machine
run at almost the full speed of the processor. The machines have the same kind of
processor as your computer. The `windows` machine needs ARM64, so it does not run on an
x86-64 computer yet.

## Linux

1. Allow your user to start machines, then log out and in again.

	```sh
	sudo usermod -aG kvm $USER
	```

2. [Install niwa](../README.md#install) and build a machine.

	```sh
	niwa create fedora
	```

When niwa says that there is no `/dev/kvm`, turn on virtualization in the firmware of
the computer. In a virtual machine, turn on nested virtualization for it.

## Windows

You need Windows 11 on an x86-64 processor. Windows 10 does not give KVM to WSL2.

1. Install WSL2 with Ubuntu, in PowerShell.

	```powershell
	wsl --install
	```

2. Open Ubuntu and follow the steps for [Linux](#linux) there. To log in again, run
   `wsl --shutdown` in PowerShell, and then open Ubuntu.

Keep the repo of your tool in Ubuntu's own folders, such as `~/hello`. Files in
`/mnt/c` are slow there.

WSL2 takes half of the memory of the computer, and niwa runs machines in half of
that. To run more of them at the same time, set `memory` in
[`.wslconfig`](https://learn.microsoft.com/windows/wsl/wsl-config#wslconfig).

So far, niwa has run only on the Windows runner of GitHub, which is a virtual machine
itself. Every saved machine loaded there, but Firefox took 20 seconds to open and not 3.
If a check fails there because a window is late, give it more time, such as
`niwa find --wait 60`.

niwa cannot run as a Windows program. There, QEMU cannot save a machine while it
runs, so a reset would take as long as a boot.

## QEMU without oku

oku brings a QEMU that works. If you install QEMU yourself, take 11.2 or newer, or 9.1
or older. niwa refuses the versions between, because one saved machine in 16 does not
load again there. Debian 13, Fedora 44, and Ubuntu 26.04 have such a version.
[`qemu/build.sh`](../qemu/build.sh) builds the one that oku brings.

## See the screen

`niwa view` prints an address and a password for a VNC app, such as Remmina or
TigerVNC. With WSL2, run the app on Windows.

## CI

The Linux runners of GitHub have KVM, but only the user root can use it at first.

```yaml
- run: sudo chmod 666 /dev/kvm
- run: niwa check
```
