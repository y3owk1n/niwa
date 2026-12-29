# Add a machine

A Linux machine is one script in `machines/`. The name of the file is the name of the
machine. niwa runs the script as root on a new image.

## Add a machine without a desktop

1. Create `machines/debian.sh`.

	```sh
	# Plain Debian 13, no desktop.
	# image: debian-13
	# parts: linux
	apt-get update -qq
	apt-get install -y -qq jq
	```

	The first line is the description that `niwa machines` prints. The
	[script headers](reference.md#script-headers) set the rest.

2. Build niwa again, because the scripts are compiled into it.

	```sh
	go build -o bin/niwa .
	```

3. Build the machine.

	```sh
	niwa create debian
	```

When a script fails, `niwa create` prints the end of its output. Fix the script,
build niwa again, run `niwa delete debian`, and repeat step 3.

## Add a machine with a desktop

Start from `machines/kde.sh` for a full desktop, or from `machines/hyprland.sh`
for a compositor that starts from a terminal login. The script must do these
things:

1. Add the header `# desktop: yes`, so that niwa waits for the desktop.
2. Log the user `lab` in without a password prompt.
3. Turn off the lock screen and any welcome window.
4. Run `niwa-session` once the desktop is up. On a desktop that reads
   `/etc/xdg/autostart`, add `autostart` to `# parts:` instead.

If the desktop needs a command at each login, such as one that sets the screen
size, write it to `/etc/niwa/start` and make that file executable.
`niwa-session` runs it.

If `niwa create` says that the desktop never came up, run `niwa shot` with the
name of the machine to see the screen.
