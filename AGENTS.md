# Agent guide

For any AI agent that works on this repo. `CLAUDE.md` is a symlink to this file,
so edit this one. Personal notes go in `AGENTS.local.md` or `CLAUDE.local.md`,
which git ignores.

niwa is a Go CLI that tests tools on disposable Linux machines. It uses Lima to
create, start, and stop a machine. It runs commands over SSH, and sends keys and
clicks to QMP, the control socket of QEMU.

## Where to look

| Question | File |
| --- | --- |
| How a user tests a tool | `docs/test-a-tool.md` |
| How to add a machine | `docs/add-a-machine.md` |
| Every key, header, variable, and path | `docs/reference.md` |
| Why macOS and Windows do not work yet | `docs/macos-and-windows.md` |

A change to a command updates `usage.txt`, and `docs/reference.md` when it names
that command, in the same commit.

## Try a change

`oku sync && oku allow` installs Go, Lima, and QEMU. `oku.toml` lists them for
work on this repo, and `niwa-main.toml` lists them for users. Change both
together.

`usage.txt` and `machines/` are compiled into the binary, so build after you edit
one.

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

`examples/` holds the end-to-end checks. Run `niwa check` in `examples/oku`
after any change, and in `examples/neru` after a change to input, desktops, or
saved states. They need the oku source and a Linux build of Neru, and each
`niwa.toml` says where it looks. The first check on a stopped machine includes
its boot, so measure speed on a running one.

## What the code does not show

- **Run machine scripts over SSH, not as Lima provision scripts.** Lima reports a
  machine as ready when a provision script fails.
- **Turn machines off through QMP.** `limactl stop` presses the power button,
  which KDE can ignore, and then waits for minutes.
- **Rebuild the machines after a QEMU update.** A saved machine loads only in the
  QEMU build that saved it.
- **Set the clock after a reset.** The clock restarts at the time of the save.
- **Retry the first click after a login.** The desktop can lose it.
- **Wait before you touch GNOME's overview.** If you close it during the
  login animation, GNOME ignores all input until the next login.
- **Choose a Debian image named `generic`.** The kernel of `genericcloud` has no
  graphics drivers.
- **Wait for a program to exit before a save.** Neru saved while it exited
  could not start again after a reset.
