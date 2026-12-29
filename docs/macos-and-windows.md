# Why macOS and Windows are not supported yet

niwa needs four things from a machine: a shell, a screenshot, a keyboard and
pointer, and a fast reset. On Linux, QEMU provides the last three from outside
the machine, so the desktop needs no setup for them. Lima does not run macOS on
QEMU. It does run Windows on QEMU, but we have not tried Windows with niwa.

## macOS

Lima runs macOS through Apple's Virtualization framework. We tested macOS 26.6.2
with a development build of Lima, because Lima 2.3.2 always opens a window for a
macOS machine.

| Need | Result |
| --- | --- |
| Install without a window | Works, in about 2.5 minutes |
| Shell | Works, with System Integrity Protection on |
| Automatic login | Works |
| Screenshot | Screen Sharing connects, but the picture is black |
| Keyboard and pointer | Screen Sharing connects, but input has no effect |
| Fast reset | Lima cannot save a running macOS machine |

macOS lets Screen Sharing accept a connection, and then denies it access to the
screen. Apple's `kickstart` command reports that a person must turn Screen
Sharing on in System Settings, or a device management server must do it. One
manual step for each machine would be acceptable, but we have not tested whether
that step is enough.

Without saved states, a reset has to copy the disk and start macOS again. In our
test, macOS took about 20 seconds to reach the desktop.

## Windows

Lima runs Windows 11 for ARM on QEMU, and calls that support experimental. niwa
uses QEMU for the keyboard, the pointer, screenshots, and saved states, so that
code may work for Windows unchanged.

These parts are missing:

- **The installer.** Microsoft offers the ARM64 ISO only as a manual download.
- **A TPM.** Windows 11 requires this security chip. Lima emulates one with
  `swtpm`, and `niwa setup` does not install `swtpm`.
- **The commands inside the machine.** niwa uses `sudo`, `tar`, and `/opt`, and
  Windows needs its own version of each.
- **The desktop session.** On Windows, an SSH command runs outside the desktop, so
  `niwa app` needs another way to start a program.
