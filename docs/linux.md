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

niwa is a GitHub action too. It installs niwa, builds the machines, and runs `niwa check`
in the folder of `niwa.toml`.

<!-- x-release-please-start-version -->

```yaml
jobs:
  niwa:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: y3owk1n/niwa@v0.2.1
        with:
          args: sway # what niwa check gets
```

<!-- x-release-please-end -->

| Input | Meaning |
| --- | --- |
| `args` | The names of checks and machines, and options of `niwa check`. Without it, all of `niwa.toml` runs. |
| `path` | The folder of `niwa.toml`. The default is the root of the repo. |
| `cache` | The machines to keep between runs. The default is `true`, for all. `false` keeps none. With names, such as `neru-build`, jobs that check different machines share one copy. |
| `save-cache` | `false` uses what an earlier run saved, but saves nothing. The default is `true`. |
| `artifact` | The name of the artifact with the screenshots of failed checks. The default is `niwa-failed`. Give each use in one run its own. |

The action needs a Linux runner with KVM. `ubuntu-latest` has it, and runs all machines
but Windows. It keeps the built machines in the cache of the repo, and builds them again
each month. Fedora takes about 1 GB there, and Sway 2.5 GB. A repo has 10 GB, so with many
desktops set `cache` to the machine that builds your tool, or to `false`.

A pull request can use what `main` saved, but what it saves itself is only for that pull
request. When your workflow also runs on `main`, let only that save:

```yaml
          save-cache: ${{ github.ref == 'refs/heads/main' }}
```

The version of niwa is that of the action. Name a full version, as above. Dependabot can
[update it](https://docs.github.com/en/code-security/dependabot/working-with-dependabot/keeping-your-actions-up-to-date-with-dependabot)
for you.
