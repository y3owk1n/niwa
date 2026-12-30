# Test on Windows

niwa runs Windows 11 for ARM without a window, and drives it as it drives Linux. It
needs a computer with an ARM64 processor, such as a Mac.

## Build the machine

1. Download the ARM64 ISO of Windows 11 from
   [Microsoft](https://www.microsoft.com/software-download/windows11arm64).
   Choose **English (United States)**, because the installer stops halfway in
   other languages.

2. Build the machine from it.

	```sh
	NIWA_WINDOWS_ISO=~/Downloads/Win11_Arm64.iso niwa create windows
	```

	niwa installs Windows and logs it in, which takes about 10 minutes. The
	first time, Lima also downloads 840 MB of drivers.

3. Look at the result.

	```sh
	niwa shot windows
	```

You can delete the ISO afterwards, because Lima keeps its own copy. Download it
again before you rebuild the machine.

## Test a tool on Windows and Linux

Build the tool for both, and list both files. Windows runs `hello.exe` when a
check runs `hello`, so a check can stay the same.

```toml
build = """
export CGO_ENABLED=0 GOARCH=arm64
GOOS=linux go build -o build/hello .
GOOS=windows go build -o build/hello.exe .
"""
files = ["build/hello", "build/hello.exe"]
machines = ["fedora", "windows"]
```

## What differs from Linux

- **There is no shell unless you name one.** To use a pipe or a variable, run
  `niwa run windows cmd /c 'echo %PATH%'`, or use `powershell -Command`.
- **A command cannot contain a line break.** Put a long script in a file, and add
  that file to `files`.
- **Commands run without administrator rights.** Put `sudo` in front of a command
  that needs them. It asks for nothing.
- **You cannot replace a program that is running.** Run `niwa quit windows hello` before
  `niwa push windows`, and at the end of a `prepare` script.
- **A second app gets its own log.** When an earlier app still writes to
  `C:\Users\lab\app.log`, the next one writes to `app-NUMBER.log` in the same
  folder. `niwa log` prints the last one.
- **The screen starts with 1920 by 1080 pixels, at 100% scale.** `niwa screen` changes
  both, but only to what Windows itself offers. It offers 125%, 150%, and 175% at that
  size, and up to 350% at 3840 by 2160. A size or scale that it does not offer fails, and
  niwa prints the ones that it does.
- **Places on the desktop are in pixels.** `niwa monitors` prints a scale of 1 at every
  scale, because a program that knows about scales gets pixels too.
- **A click on the second monitor comes from a program.** On the first one, and on
  Linux, it comes from the machine's mouse. A tool can tell the two apart. `move`,
  `drag`, and the other clicks do not work on the second monitor.
- **Windows does nothing by itself.** Windows Update, the scheduled tasks of Windows,
  and the scans that Defender plans are off, because they would start again after every
  reset. OneDrive and the tips of Windows are off too, because they open over your
  tool. A task that your tool adds runs, and so do its notifications.
- **Defender asks no server.** It still scans each file that opens, but with what it
  knows itself. It would hold your program for up to 18 seconds in each check, and could
  send it to Microsoft.
