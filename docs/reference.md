# Reference

`niwa help` lists the commands. This page covers what the commands read, write,
and assume.

## Commands

| Command | Detail |
| --- | --- |
| `niwa check` | Runs up to three machines at the same time, and the checks on one machine in alphabetical order. An argument that is not the name of a check is the name of a machine. Builds a missing machine. Exits with 1 when a check fails. |
| `niwa up` | Builds a missing machine, as `niwa check` does. |
| `niwa push` | Copies `files` again. It does not run `build`. |
| `niwa down` | Turns the machine off at once. Only saved states remain. |
| `niwa run` | Exits with the exit code of the command. |
| `niwa app` | Writes the output of the program to `/tmp/app.log` on the machine, or to `C:\Users\lab\app.log` on Windows. |
| `niwa type` | Types the characters of a US keyboard. |
| `niwa key` | Takes `escape`, `enter`, `space`, `tab`, `shift`, `ctrl`, `alt`, `super`, letters, digits, and the other [QEMU key names](https://www.qemu.org/docs/master/interop/qemu-qmp-ref.html). |
| `niwa shot` | Saves to `MACHINE.png` when you name no file. The name must end in `.png`. |

`create`, `up`, `down`, `delete`, and `check` wait while another niwa process
uses the same machine.

## `niwa.toml`

niwa reads the nearest `niwa.toml` in the current folder or above it. An unknown
key is an error.

| Key | Meaning |
| --- | --- |
| `name` | The name of the tool, without spaces, slashes, or quotes. Required. |
| `build` | Bash commands that run on the Mac, in the folder of `niwa.toml`. |
| `files` | Files and folders to copy to `/opt/NAME` on the machine, or to `C:\opt\NAME` on Windows. Environment variables are expanded. |
| `prepare` | An executable that runs once on each machine. niwa saves the result. |
| `checks` | A folder. Each executable in it is a check. |
| `machines` | The machines that `niwa check` uses when you name none. |

## Checks and `prepare`

Both run on the Mac, in the folder of `niwa.toml`, with `niwa` on `PATH`. The
first argument is the name of the machine. Exit code 0 means success. niwa
prints the output only on failure.

## On the machine

- Commands run as the user `lab`, in `/tmp` on Linux and in `C:\Users\lab` on
  Windows. `sudo` needs no password.
- Every folder in `/opt`, or in `C:\opt` on Windows, is on `PATH`.
- On a desktop machine, commands have the environment of the desktop session.

## Script headers

A Linux script in `machines/` starts with comments that niwa reads. The Windows
script does not use them.

| Header | Meaning |
| --- | --- |
| `# image:` | A Lima image, such as `fedora-44`, or the URL of a disk image. The [Lima templates](https://github.com/lima-vm/lima/tree/v2.3.2/templates/_images) list the names. |
| `# parts:` | Scripts from `machines/parts/` to run first, separated by spaces. |
| `# desktop: yes` | Wait up to 90 seconds for the desktop before saving the machine. |

## Environment variables

| Variable | Meaning |
| --- | --- |
| `NIWA_HOME` | The folder for the machines. The default is `~/.niwa`. |
| `NIWA_WINDOWS_ISO` | The Windows installer that `niwa create windows` uses. |
| `NIWA_DEBIAN_MIRROR` | The Debian server that `niwa create hyprland` uses, such as `http://mirror.sg.gs/debian`. |

## Files

| Path | Content |
| --- | --- |
| `~/.niwa/lima` | The machines and their saved states |
| `~/.niwa/locks` | One lock file for each machine |
| `~/Library/Caches/lima` | The images that Lima downloaded |
