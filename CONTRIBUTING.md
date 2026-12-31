# Contributing

## Set up

You need [oku](https://github.com/y3owk1n/oku), and a Mac with Apple silicon or
[Linux with KVM](docs/linux.md).

```sh
git clone https://github.com/y3owk1n/niwa
cd niwa
oku sync
oku allow
just build
```

`oku.toml` lists the tools, and `oku allow` lets your shell find them in this
folder. `just build` writes `bin/niwa`.

## Check a change

1. Run `just check`. It checks the format, runs the linter and the tests, and
   builds niwa. CI runs the same command.
2. Run `just e2e`. It builds the plain Fedora machine and tests a small tool on
   it. CI does the same on Linux, and also runs the checks of `examples/window` on
   Sway. After a change to a machine, or to the code that builds and drives one, CI
   runs them on every Linux desktop.
3. If you changed a desktop machine, run `niwa create --again` for it, and look at
   the result with `niwa shot`.

Your own machines live in `~/.niwa`. To keep a test away from them, set
`NIWA_HOME` to another folder with a short path.

## Open a pull request

- Give the pull request a [conventional commit](https://www.conventionalcommits.org)
  title, such as `fix: wait for the desktop`. The title becomes the commit, and a line of
  the changelog.
- Change one thing in each pull request.
- Update the page in `docs/` that describes what you changed.
- Say which machines you tested on.

For a new machine, follow [Add a machine](docs/add-a-machine.md). For a large
change, open an issue first.
