# Why macOS is not supported yet

niwa needs four things from a machine: a shell, a screenshot, a keyboard and
pointer, and a fast reset. On Linux and Windows, QEMU provides the last three
from outside the machine. Lima does not run macOS on QEMU.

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
