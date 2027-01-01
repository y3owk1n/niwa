# Reference

`niwa help` lists the commands, and `niwa help COMMAND` explains one. This page
covers what the commands read, write, and assume.

## Commands

| Command | Detail |
| --- | --- |
| `niwa check` | Runs up to three machines at the same time, in at most half of the memory of your computer, and the checks on one machine in alphabetical order. Other machines that are on count too. When there is not enough memory, first turns off those that no niwa command used for an hour and nobody watches with `niwa view`. An argument that is not the name of a check is the name of a machine. Builds a missing machine. Exits with 1 when a check fails, and saves what it left in `~/.niwa/failed`. When not all machines can run at the same time, turns off each one that it started. `--failed` runs only the checks that failed the last time, each on the machines where it failed. `niwa clean` forgets them. `--times 5` runs each check five times, to find one that fails sometimes. `--jobs 3` runs up to three checks of a machine at the same time, on copies of it that are gone afterwards. It runs fewer when they do not fit in the memory, and only one on a macOS machine, or on a Linux file system that cannot share space between files, such as ext4. With several machines or `--times`, ends with a table of the results. `--watch` or `-w` builds the tool and runs the checks again after each change in the folder of `niwa.toml`, until Ctrl+C. In a git repo it leaves out the files that git ignores. |
| `niwa create` | Builds a machine again when its last build did not finish, or when you add `--again`. Keeps the old machine until the new one is ready, so both need space for a while, and brings it back when the build fails. Turns each one off when you name several. `--outdated` takes no name, and builds every machine again that `niwa list` marks, such as after an update of niwa. |
| `niwa copy` | Makes `NEW` from a finished machine and its saved states, such as `niwa copy windows windows-2`. For two projects on one machine, niwa [makes a copy by itself](test-a-tool.md#test-two-projects-at-the-same-time). On a Mac, and on a Linux file system such as Btrfs, a copy takes space only for what changes later. A machine that runs stands still meanwhile. A copy is not built again, so delete it and copy again. A copy of a macOS machine boots at its first start, which takes a few minutes. |
| `niwa list` | Prints the name, the state, and the space that `niwa delete` would free. Says when a machine should be built again, because its script changed or its build did not finish, and when another niwa builds it right now. Names the project that a copy is for. |
| `niwa start` | Starts from the saved state. That loads only with the QEMU and the kind of processor that saved it. After a change of one, and after some updates of niwa or macOS, niwa boots the machine and saves it again, which takes about a minute, or a few on Windows and macOS, and runs `prepare` again. It does nothing to a machine that already runs, and it needs no `niwa.toml`. |
| `niwa reset` | Goes back to the state from the end of `niwa create`, without your tool. `niwa up` resets and copies the tool in. Starts a machine that is off, as `niwa start` does. |
| `niwa init` | Writes `niwa.toml` and `checks/works` in the current folder. When one of them exists, writes nothing and fails. |
| `niwa up` | Builds a missing machine, as `niwa check` does. Prints the name of the machine, or of the copy that your project got. |
| `niwa push` | Copies `files` again. It does not run `build`. With names of files or folders, copies only those, to the same folder on the machine. That also works without a `niwa.toml`. The folder is then `/opt/files`, or `C:\opt\files` on Windows, and it is on `PATH`. |
| `niwa down` | Turns the machine off at once. Only saved states remain. `--all` turns off every machine that no other niwa uses. |
| `niwa clean` | Deletes the packages and images that were downloaded for a build, what an older niwa left of the installer in a Windows machine, `~/.niwa/failed`, and `~/.niwa/shots`. Also deletes the copies that niwa made for a project, unless they run. All other machines and their saved states stay. Prints how much more space is free. That can be less than the size of the files, because a copy on a Mac can share its space with the original. The next build downloads again. Your own Lima machines share the images. |
| `niwa run` | Exits with the exit code of the command. That is 255 when the connection breaks, and niwa then says so. `--wait 10`, before the name of the machine, repeats the command for 10 seconds until it succeeds. The command then gets no input, and niwa prints only its last output. |
| `niwa app` | Writes the output of the program to `/tmp/app.log` on the machine, or to `C:\Users\lab\app.log` on Windows. With `--wait 10`, before the name of the machine, waits up to 10 seconds until more than 1% of a monitor changes and then stands still for a moment. Fails and prints the end of that output when nothing does, and as soon as the program ends with an exit code other than 0. On macOS, it also takes an app, such as `Hello.app`. |
| `niwa open` | Opens a web address or a file in Firefox, in Edge on Windows, or in Safari on macOS. A path such as `pages/form.html` starts at the folder on the machine where `niwa push` copies to. Fails when the machine has no such file. The output of the browser is not kept. With `--wait 10`, waits as `niwa app` does. With `--monitor 2`, clicks the middle of that monitor first, and fails when the page does not show there within `--wait` or 20 seconds. |
| `niwa log` | Prints what the last `niwa app` wrote so far. With `--follow` or `-f`, goes on until Ctrl+C. It then also prints what the next app writes, and what an app writes after a reset, a stop, or a start of the machine. |
| `niwa quit` | Takes the name of the program without its folder, such as `firefox`. On Windows, adds `.exe` when the name has no ending. Ends every process with that name, also those of other users. On Linux the program has ten seconds to exit, and on macOS five, then niwa kills it. On Windows niwa kills it at once. Does nothing when the program does not run. |
| `niwa type` | Types the characters of a US keyboard. For any other text, use `niwa clipboard`, and paste it with `niwa key MACHINE ctrl+v`, or `super+v` on macOS. |
| `niwa clipboard` | Without a text, prints the text on the clipboard. Fails when there is none. |
| `niwa key` | Takes `escape`, `enter`, `space`, `tab`, `shift`, `ctrl`, `alt`, `super`, letters, digits, and the other [QEMU key names](https://www.qemu.org/docs/master/interop/qemu-qmp-ref.html). |
| `niwa click` | Clicks with the left button, unless `right`, `middle`, or `double` follows the pixel. With `--text "Sign in"` instead of the pixel, clicks the middle of that text. Fails when the text is there several times, and prints a pixel for each. `--wait 10` waits for the text as `niwa find` does. |
| `niwa drag` | Holds the left button, and moves in ten steps. |
| `niwa scroll` | Turns the wheel by one step when you name no number. |
| `niwa shot` | Prints the path of the screenshot. When you name no file, saves it in `~/.niwa/shots`, under the name of the machine and the time. A name must end in `.png`, and starts at the current folder. With `--wait 10`, first waits up to 10 seconds until nothing changes for half a second. The screen also stands still before a program opens, so start the program with `niwa app --wait 10`. A cursor that blinks counts as a change, and niwa then saves the screenshot and fails. |
| `niwa find` | Prints the smallest box around every pixel that has exactly this colour. With `--text "Sign in"` instead of a colour, prints a box for each place with that text. Fails when there is none, and says which text is there instead. With `--wait 10`, tries for 10 seconds until the box is there and stands still.<br>The text is one or more whole words in one line. Capitals, spaces, and punctuation make no difference. A line that is only this text wins over a longer one, so `Allow` finds the button and not a question with that word. niwa reads the screenshot on your computer with [yomi](https://github.com/y3owk1n/yomi), in most languages, and can misread small or unusual text. |
| `niwa read` | Prints one line for each line of text. Reads as `niwa find --text` does, and can misread the same. A part of the screen without text, such as an icon, can come out as odd letters. |
| `niwa view` | Opens the first monitor in the Screen Sharing app of a Mac, or a macOS machine in a window of its own. On Linux, prints its VNC address and password, and opens the app that the desktop has for such addresses, if any. |
| `niwa monitors` | Returns when the desktop uses the new number of monitors. GNOME takes about four seconds to give one up. Without a number, prints `X Y WIDTH HEIGHT SCALE` of each monitor. Fails on a machine without a desktop, for a second monitor on macOS, and when the desktop gives no answer within five seconds. The first four are in the units of the desktop. The scale is the number of screenshot pixels in one unit, so it is always 1 on X11 and Windows, which count in pixels. |
| `niwa screen` | Takes a size such as `1920x1200`, a scale such as `1.5`, or both. A size alone sets the scale to 1, and a scale alone keeps the size. Each check starts again with 1920 by 1200 pixels, or 1280 by 800 on GNOME, and a scale of 1, unless `prepare` set another. GNOME and COSMIC take only the sizes that the monitor lists, and print them when you ask for another. KDE takes a width that is a multiple of 8. GNOME has only a few scales for each size. It takes one that is close, such as 1.667 for 1.6, and fails when there is none. X11 has no scale of its own, so there only programs that start later draw larger. Windows takes only the sizes and scales that its settings offer, and starts with 1920 by 1080. macOS takes the scales 1 and 2, and starts with 1280 by 800. |
| `niwa mcp` | Runs a server for the [Model Context Protocol](https://modelcontextprotocol.io) on its input and output, until the input ends. An AI app starts it, see [Let an AI use niwa](ai.md). It reads the `niwa.toml` of the folder that it starts in, unless a call names another project. It shrinks screenshots to at most 1568 pixels on a side and 1.15 million in all, and turns the places that the AI names back into pixels of the screen. A command that takes longer than 45 seconds goes on as a job that the AI can wait for or end. The jobs that still run end with the server. |
| `niwa guide` | Prints the text of [`skills/niwa/SKILL.md`](../skills/niwa/SKILL.md), without its header. |

`click`, `move`, `drag`, `shot`, `find`, `read`, and `screen` use the first monitor, unless
you add `--monitor 2`. They fail when that monitor is off. Only `screen`
with a size works then on some desktops, which keep the size until the monitor is on.

`create`, `start`, `reset`, `down`, and `delete` take several machines. Together with `up` and
`check`, they wait while another niwa process uses the same machine. When that is
another project, `up`, `start`, `reset`, and `check` [get a copy](test-a-tool.md#test-two-projects-at-the-same-time)
instead.

`create`, `copy`, and `delete` take the exact name of a machine. For all other commands,
the name means the copy of the project in the current folder, if it has one.

## Output

In a terminal, niwa uses colours and shows a line for each thing that runs, with the time so
far. Anywhere else, such as a pipe or a CI log, it prints plain lines.

A build numbers its steps, such as `2/4 setting up linux`. While it downloads an image, it
says how much is done, how fast it goes, and how long it still takes. In a log, a step that
takes long says so after 30 seconds, and then every minute. When the download of an image or
of `apt-get` breaks off, niwa tries it two more times.

Ctrl+C ends a build and turns its machine off. With `--again`, the old machine comes back.

Results go to stdout. Everything else goes to stderr, such as progress, errors, and what
`start`, `reset`, `down`, `create`, and `delete` did.

For a script, `niwa list --json`, `niwa machines --json`, and `niwa check --json` print JSON.
Times are in seconds. `check` then prints its lines to stderr, and one object to stdout when
all checks are done. A result has the `output` of a check that did not pass, and `evidence` is
the folder with the screenshots of one that failed.

```json
{
  "passed": 0,
  "failed": 1,
  "skipped": 0,
  "seconds": 4.2,
  "results": [
    {
      "machine": "gnome",
      "check": "saves",
      "result": "FAIL",
      "seconds": 3.1,
      "output": "it was not saved\nsee /home/me/.niwa/failed/hello/gnome/saves/monitor-1.png",
      "evidence": "/home/me/.niwa/failed/hello/gnome/saves"
    }
  ]
}
```

## `niwa.toml`

niwa reads the nearest `niwa.toml` in the current folder or above it. An unknown
key is an error.

| Key | Meaning |
| --- | --- |
| `name` | The name of the tool, without spaces, slashes, or quotes. Required. |
| `build` | Bash commands that run on your computer, in the folder of `niwa.toml`, with `niwa` on `PATH`. |
| `files` | Files and folders to copy to `/opt/NAME` on the machine, or to `C:\opt\NAME` on Windows. Environment variables are expanded. |
| `prepare` | An executable that runs once on each machine. niwa saves the result. |
| `checks` | A folder. Each executable in it is a check. |
| `timeout` | The seconds that `prepare` or one check can take before niwa stops it. The default is 600. |
| `recipes` | A folder with [machines of your own](add-a-machine.md). |
| `machines` | The machines that `niwa check` uses when you name none. |

## Checks and `prepare`

Both run on your computer, in the folder of `niwa.toml`, with `niwa` on `PATH`. The
first argument is the name of the machine. `NIWA_RECIPE` has the name of its recipe.
On a copy such as `windows-2`, that is `windows`. A copy that niwa made for your
project keeps the first argument too. Exit code 0 means success. A check
that does not fit the machine exits with 77. niwa then prints `SKIP`, and does not count
it as a failure. niwa prints the output only when a check does not pass. Outside a terminal,
niwa also prints a `RUN` line to stderr when a check starts. The results go to stdout, and
then the number of each result goes to stderr.

When a check ends or takes longer than `timeout`, niwa also ends every program that it
started on your computer. Ctrl+C ends the checks that run, and niwa prints the results so
far. Press it again to end niwa at once.

When a check fails, `steps.txt` lists the niwa commands that it ran, with the time and
the error of each. Next to it are pictures of the screen from just before each command
that changes the screen, for the last 40 of them. The text that a check types is in
there too.

## On the machine

- Commands run as the user `lab`, in `/tmp` on Linux and macOS, and in `C:\Users\lab` on
  Windows. `sudo` needs no password.
- Every folder in `/opt`, or in `C:\opt` on Windows, is on `PATH`.
- On a Linux desktop, `firefox` is a browser that opens without a welcome page.
- On a desktop machine, commands have the environment of the desktop session.
- On macOS, `niwa-allow PROGRAM` gives a program or an app the
  [permissions](macos.md#allow-a-program-to-control-the-computer) to control the computer,
  see the keys, and record the screen.

## Script headers

A machine script starts with comments that niwa reads. The scripts of Windows and macOS use only
`# desktop: yes`.

| Header | Meaning |
| --- | --- |
| `# image:` | A Lima image, such as `fedora-44`, or the URL of a disk image. The [Lima templates](https://github.com/lima-vm/lima/tree/v2.3.2/templates/_images) list the names. |
| `# image-amd64:` | The image for a computer with an x86-64 processor, when `# image:` is the URL of an ARM64 one. |
| `# parts:` | Scripts from the `parts` folder to run first, separated by spaces. |
| `# cache:` | In a part, the folder where the package manager keeps its downloads. After the part, niwa fills it with the packages from earlier builds of the same image. |
| `# desktop: yes` | Wait up to 90 seconds for the desktop before saving the machine. |

## Environment variables

| Variable | Meaning |
| --- | --- |
| `NIWA_HOME` | The folder for the machines. The default is `~/.niwa`. |
| `NO_COLOR` | Any value turns the colours off. |
| `FORCE_COLOR` | Any value turns the colours on outside a terminal, such as in a CI log. |
| `NIWA_WINDOWS_ISO` | The Windows installer that `niwa create windows` uses. |
| `NIWA_MACOS_IPSW` | The macOS installer that `niwa create macos` uses. Without it, niwa downloads the newest one for your Mac from Apple. |
| `NIWA_DEBIAN_MIRROR` | The server for the Debian machines, such as `http://mirror.sg.gs/debian`. Security updates come from the same address with `-security` at the end, or from Debian when that has none. |
| `NIWA_UBUNTU_MIRROR` | The server for the Ubuntu machines, such as `http://mirror.sg.gs/ubuntu-ports`, or `http://mirror.sg.gs/ubuntu` for x86-64. |
| `NIWA_OPENSUSE_MIRROR` | The server for the openSUSE machines, such as `http://downloadcontent.opensuse.org`. |

`niwa create` passes every variable whose name starts with `NIWA_` to the machine
script.

## Files

| Path | Content |
| --- | --- |
| `~/.niwa/lima` | The Linux and Windows machines and their saved states |
| `~/.niwa/mac` | The same for macOS |
| `~/.niwa/mac-host` | The copy of niwa that runs macOS machines. Apple's framework wants a signature for it, which niwa makes on your Mac. |
| `~/.niwa/cache/macos` | The macOS installer, for the next build |
| `~/.niwa/replaced` | A machine that `niwa create --again` is about to replace |
| `~/.niwa/locks` | One lock file for each machine |
| `~/.niwa/cache/IMAGE` | The packages that builds downloaded, for the next build of the same image. niwa deletes each one after 30 days, and you can delete all of them. |
| `~/.niwa/failed/NAME/MACHINE/CHECK` | A screenshot of each monitor, the output of the last `niwa app`, the system's log on Linux, and the steps with their pictures, from the last time that this check failed |
| `~/.niwa/shots` | The screenshots of `niwa shot` that you gave no name |
| `~/Library/Caches/lima`, or `~/.cache/lima` on Linux | The images that Lima downloaded |
