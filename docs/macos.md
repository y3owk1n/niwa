# Test on macOS

niwa runs macOS without a window, and drives it as it drives Linux. It needs a Mac with
Apple silicon and macOS 27 or newer, 8 GB of memory for the machine, and about 60 GB of
free disk for the build.

## Build the machine

1. Build it.

	```sh
	niwa create macos
	```

	niwa downloads the newest macOS for your Mac from Apple, which is about 25 GB. It
	then installs it, makes the user `lab`, and turns off System Integrity Protection
	inside the machine. Your own Mac stays as it is. Without the download, that takes
	about 11 minutes.

	If you already have the installer, an `.ipsw` file, niwa can use that one:

	```sh
	NIWA_MACOS_IPSW=~/Downloads/UniversalMac_27.3.1_26C91_Restore.ipsw niwa create macos
	```

2. Look at the result.

	```sh
	niwa shot macos
	```

`niwa clean` deletes the downloaded installer. The machine does not need it any more.

## Test a tool on macOS and Linux

Build the tool for both, and list both files. Give them different folders, because both
programs have the same name.

```toml
build = """
export CGO_ENABLED=0 GOARCH=arm64
GOOS=linux go build -o build/linux/hello .
GOOS=darwin go build -o build/macos/hello .
"""
files = ["build/linux", "build/macos"]
machines = ["fedora", "macos"]
```

A check then picks the folder by `$NIWA_RECIPE`, such as `/opt/hello/macos/hello`.

## Allow a program to control the computer

macOS asks a person before a program can control other apps, see the keys, or record the
screen. In the machine, `niwa-allow` gives these permissions without a question. It also
lets the program send AppleScript commands to Finder and System Events.

```sh
niwa run macos niwa-allow /opt/hello/Hello.app
niwa app macos Hello.app
```

It takes the path of an app, the path of a program, or the id of an app, such as
`com.example.hello`. The permission stays when you build the program again, and is gone
after a reset. Put it in `prepare` to have it in every check.

Without `niwa-allow`, your tool sees what a new user sees. To test that, answer the
question of macOS as a person does:

```sh
niwa click macos --text "Allow" --wait 10
```

Commands of `niwa run` have these permissions already. So a check can ask for the menus of
an app, for example:

```sh
niwa run macos osascript -e 'tell application "System Events" to tell process "Finder" to get name of menu bar items of menu bar 1'
```

## What differs from Linux

- **There is one monitor.** Apple's framework allows no second one, so
  `niwa monitors macos 2` fails.
- **The screen has 1280 by 800 pixels.** `niwa screen` changes that, and takes the scales
  1 and 2.
- **Let `prepare` change the size of the screen, if your checks do.** When `prepare` leaves
  it at 1280 by 800, macOS takes no new size in the checks. `niwa screen macos 1440x900` in
  `prepare` is enough.
- **The system can lose its active space after a reset.** A window manager that asks for
  it, such as mimi, then gets an error.
- **Shortcuts use the Command key.** It is `super` in niwa, so you paste with
  `niwa key macos super+v`.
- **`niwa open` uses Safari.**
- **`niwa app` also starts an app.** `niwa app macos Hello.app` starts the program inside
  it, so `niwa log` has its output. niwa looks for the app in the folder of your tool and
  among the apps of macOS. A path works too. `niwa quit` takes the name of the program.
- **The checks run one after another.** `--jobs` makes no copies of a macOS machine,
  because the first start of a copy takes about two minutes.
- **Two macOS machines can run at the same time.** Apple's license and framework allow no
  more, and other apps that run macOS machines count too.
- **Your Mac must not be locked when a machine starts or resets.** macOS then keeps the
  saved states encrypted. `niwa check` keeps the display on while it tests macOS, so your
  Mac does not lock itself. Everything else, such as screenshots and clicks, works on a
  locked Mac too.
- **macOS does nothing by itself.** Updates, sleep, the lock screen, and widgets on the
  desktop are off. Siri, Apple Intelligence, and the download of fonts and dictionaries
  are off too, because they would start again after every reset.
- **Typed text stays as it is.** The corrections of macOS are off, so an app gets what
  `niwa type` types. The wheel is not reversed, so `niwa scroll macos down` scrolls down.

## How niwa runs it

QEMU does not run a current macOS, and Lima cannot save a macOS machine while it runs. So
niwa uses Apple's Virtualization framework itself. Only the process that starts such a
machine can use its screen, its input, and its saved states. Each macOS machine therefore
has a process of niwa, which takes the same commands that niwa sends to QEMU. Activity
Monitor lists it with a name that starts with `niwa-`.

- **The screen.** macOS 27 draws only when its window is on your screen. niwa shows one
  that is 4 pixels wide, under all other windows. `niwa view macos` opens the whole
  screen.
- **The shell.** SSH goes through a socket between your Mac and the machine, and not over
  the network.
- **The saved states.** A reset takes 4 to 12 seconds. macOS encrypts the memory of a saved
  state for your Mac, so it loads nowhere else. After an update of macOS, niwa saves the
  machine again.
