# Add a machine

A Linux machine is one script. The name of the file is the name of the machine.
niwa runs the script as root on a new image. You can keep the script in the repo of
your tool, so you do not have to change niwa.

## Add a machine to your tool

1. Name a folder for the scripts in `niwa.toml`.

	```toml
	recipes = "machines"
	```

2. Create `machines/hello-rocky.sh`.

	```sh
	# Rocky Linux 10 with what hello needs.
	# image: rocky-10
	# parts: linux
	dnf install -y -q jq
	```

	The first line is the description that `niwa machines` prints. The
	[script headers](reference.md#script-headers) set the rest. `# parts:` can name
	the parts that niwa has, and scripts in your own `machines/parts` folder.

	The user of the machine is `lab`. Your script can write to `/home/lab` as root,
	because niwa gives all files there to `lab` afterwards.

3. Build the machine.

	```sh
	niwa create hello-rocky
	```

All your tools share their machines, so start the name with the name of your tool.
niwa refuses a script that has the name of one of its own machines.

When a script fails, `niwa create` prints the end of its output. Fix the script and
repeat step 3. After you change the script of a finished machine, run
`niwa create --again hello-rocky`.

## Add a machine with a desktop

Start from the script of a similar machine in niwa's
[`machines`](../machines) folder: `kde.sh` for a full desktop, `labwc.sh` for a
small Wayland compositor, or `i3.sh` for an X11 window manager. The script must
do these things:

1. Add the header `# desktop: yes`, so that niwa waits for the desktop, and the
   part `desktop`.
2. Log the user `lab` in without a password prompt.
3. Turn off the lock screen and any welcome window.
4. Run `niwa-session` once the desktop is up. On a desktop that reads
   `/etc/xdg/autostart`, add `autostart` to `# parts:` instead.
5. Write `/etc/niwa/screen`, which sets the size and scale of a monitor. Its
   arguments are the width, the height, the scale, and the name of the monitor,
   which is `Virtual-1` or `Virtual-2`. The parts `wayland` and `x11` have one that
   works for most compositors and window managers. Its last step is `/etc/niwa/place`,
   which puts the second monitor right of the first. For a size that the monitor does
   not list, `/etc/niwa/timings WIDTH HEIGHT` prints the timings.

When you test two monitors, `niwa click` can land on the wrong one, because some
desktops tie the mouse to a single monitor. Then write `/etc/niwa/point`, which moves
the pointer to the monitor with the number that it gets. `cosmic.sh` has one.

These parts do most of that work:

| Part | What it does |
| --- | --- |
| `linux` | What every machine needs |
| `fedora`, `debian`, `opensuse` | The package manager. `debian` is for Ubuntu too. |
| `desktop` | The second monitor, and a browser without a welcome page |
| `desktop-fedora`, `desktop-debian`, `desktop-opensuse` | Browsers, fonts, and libraries |
| `tty` | Logs in on the console and starts the desktop that `/etc/niwa/desktop` names |
| `wayland`, `x11` | Sets up the session of a compositor or a window manager |
| `sway` | The configuration of Sway |
| `terra` | The Terra package repository, for Fedora |
| `autostart` | Runs `niwa-session` on a full desktop |
| `no-pointer` | The pointer theme `niwa`, which is transparent. For a compositor that draws the pointer into screenshots |

If the desktop needs a command at each login, write it to `/etc/niwa/start` and
make that file executable. `niwa-session` runs it.

If `niwa create` says that the desktop never came up, run `niwa delete` and `niwa create`
instead of `--again`, which brings the old machine back. Then run `niwa shot` with the
name of the machine to see the screen.

## Add a machine to niwa

To give a machine to every user of niwa, put the script in the `machines` folder of
the niwa repo. The scripts are compiled into niwa, so build it again with
`go build -o bin/niwa .` after each change.
