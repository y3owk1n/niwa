# Security policy

## Report a vulnerability

Report a vulnerability privately through
[GitHub Security Advisories](https://github.com/y3owk1n/niwa/security/advisories/new).
Do not open a public issue for it.

Only the newest release and the newest commit of `main` get security fixes.

## What niwa protects, and what it does not

A machine keeps your tool's changes away from your computer. It is not a sandbox for
code that you do not trust:

- **A `niwa.toml` runs commands on your computer.** `build`, `prepare`, and every
  check run as your user. Read them before you run `niwa check` in a repo that is not
  yours.
- **A machine can reach your computer.** Programs on it can connect to services that
  listen only on `127.0.0.1` of your computer, through the address `192.168.5.2`.
- **A machine can reach the internet.**
- **The user on a machine is an administrator.** `sudo` needs no password.

SSH and the screen of each Linux and Windows machine listen only on `127.0.0.1` of your
computer. A macOS machine has an address in a network of your Mac, where the other macOS
machines are too. Its SSH server takes only the key of niwa there.

## Downloads

- oku checks Lima against its signed release, and each QEMU package against the
  sha256 in `.oku/qemu.toml`.
- Lima checks the Fedora image and the Windows drivers against a sha256.
- niwa does not check the Windows installer that you download.
- niwa downloads the macOS installer from Apple over HTTPS, and does not check it itself.
- niwa does not check the Debian image, because Debian replaces that image often
  under the same URL.
