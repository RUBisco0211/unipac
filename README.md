<p align="center">
    <img src="./assets/icon.png" width="128" height="128" alt="UniPac">
</p>

# UniPac

[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/unipac)

UniPac is a desktop package manager: one place to inspect and act on packages
installed through different package managers, without learning each manager's
command line. Inspired by
[Devolutions/UniGetUI](https://github.com/Devolutions/UniGetUI).

The window is native Go, drawn by [MyGo](https://github.com/egoist/mygo). One
binary, no webview, no JavaScript.

![screenshot](./assets/screenshot.png)

## Features

- Finds the package managers on your Mac, and disables what a manager cannot do,
  with the reason on its page.
- Lists installed and outdated packages, kept in a local cache so the window
  opens filled.
- Searches across managers and marks what you already have, and what has a newer
  version.
- Installs any version a manager lists, from a dialog that opens on the newest
  and filters as you type.
- Every install, update and uninstall is a task: watch its console, cancel it,
  retry it, or open it again from its notification.
- Updates itself from signed releases, downloading only what changed.

## Package managers

- Homebrew
- Bun
- npm
- pnpm
- pip
- pipx
- Cargo
- Go
- Mac App Store (`mas`)
- uv tool

Support is uneven: Homebrew, Bun, npm, and Mac App Store are the most complete;
pnpm, pip, pipx, Cargo, Go, and uv tool are narrower. Each manager's page says
what it can and cannot do.

## Install

On macOS, one line installs the latest version in `/Applications`, or in
`~/Applications` when `/Applications` is not writable:

```sh
curl -fsSL https://github.com/RUBisco0211/unipac/releases/latest/download/install.sh | sh
```

The script verifies the archive before it installs anything, and
`curl -fsSL …/install.sh | sh -s -- --uninstall` removes the app, keeping your
settings.

From the disk image, Gatekeeper asks once, because the build is not notarized:
allow it in System Settings › Privacy & Security, or run

```sh
xattr -dr com.apple.quarantine /Applications/UniPac.app
```

Only that first launch needs it: the updates UniPac installs carry no quarantine
flag.

## Updates

An installed copy asks the release feed for a newer version ten seconds after
launch, then once a day, and offers to install it. **Check for Updates…** in the
app menu or in Settings › About asks at once. An update downloads only what
changed since the version you run when the release has a delta, and the whole
app otherwise; the new version runs after a restart, or at the next launch. The
two switches beside the button decide whether UniPac checks in the background
and whether it installs what it finds without asking.

## Build from source

Go 1.27.3 or newer, building with `CGO_ENABLED=0`. From the repository root:

```sh
go get -tool github.com/egoist/mygo/cmd/mygo
go tool mygo dev    # run with live reload
go tool mygo build  # build for this machine
```

Repository rules and the checks a change must pass are in
[AGENTS.md](AGENTS.md).

## Known limitations

- Not production ready: some actions need permissions the app cannot ask for.
- Opening the window and refreshing depend on the managers' commands answering.
- npm is the only manager whose version list UniPac reads, and several managers
  (pip, pipx, uv tool, pnpm, Cargo, and Go) do not provide search.
- Releases are macOS arm64 only.

## License

MIT
