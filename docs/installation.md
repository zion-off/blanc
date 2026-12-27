---
title: Installation
summary: Install blanc and its man page from a release or from source.
section: getting-started
order: 1
---

# Installation

blanc runs on Linux and macOS, on amd64 and arm64. You can install a release with a script, or build it from source. The code compiles for Windows, where hooks run through `cmd /C`, but nobody has run the tests there.

## Install a release

```sh
curl -fsSL https://raw.githubusercontent.com/zion-off/blanc/main/install.sh | sh
```

The script installs the latest release of `blanc`, `blanc-store-sqlite`, `blanc-store-check` and the man page under `~/.local`. It checks the download against the checksums published with the release before it installs anything, and it needs `curl` or `wget` and the standard Unix tools.

The script does not install the [Cloudflare D1 store](/data-stores#cloudflare-d1), which has its own installer.

When the `gh` CLI is signed in to github.com, or has a token in `GH_TOKEN` or `GITHUB_TOKEN`, the script reads and downloads the release with it. Otherwise, or when `gh` fails, it downloads from `github.com` without authentication, which does not count against the hourly limit of the GitHub API.

Run the same command again to update, or run `blanc update`, which runs the install script for the prefix of the blanc you are running. When the latest release is already installed, it says so and changes nothing.

Options go after `sh -s --`:

```sh
curl -fsSL https://raw.githubusercontent.com/zion-off/blanc/main/install.sh | sh -s -- --prefix /usr/local
```

| Option | Does |
| --- | --- |
| `--prefix DIR` | Installs under `DIR` instead of `~/.local`. |
| `--release VERSION` | Installs that release instead of the latest. |
| `--quiet` | Prints only warnings and errors. |

Run `sh install.sh --help` for the full list, including the environment variables.

## Build from source

Building needs Go 1.26 or newer and `make`. From a checkout of the repository:

```sh
make install
```

This builds three programs and installs them, together with the man page:

| Program | Purpose |
| --- | --- |
| `blanc` | The interactive view and the command line. |
| `blanc-store-sqlite` | The SQLite store as a separate program. It is a working example for people who write their own store. |
| `blanc-store-check` | A conformance checker for stores written by other people. |

Everything goes under `~/.local` by default: programs in `~/.local/bin` and the man page in `~/.local/share/man/man1`. Make sure `~/.local/bin` is on your `PATH`. To install somewhere else, set `PREFIX`:

```sh
make install PREFIX=/usr/local
```

## Check the installation

```sh
blanc --version
blanc --help
man blanc
```

## Where blanc keeps its files

| What | Default location |
| --- | --- |
| Database | `~/.local/share/blanc/blanc.db` |
| Log | `~/.local/state/blanc/blanc.log` |
| Interactive view settings, such as the inspector width | `~/.local/state/blanc/tui.json` |
| User configuration | `~/.config/blanc/config.toml` |

The locations follow `XDG_DATA_HOME`, `XDG_STATE_HOME` and `XDG_CONFIG_HOME`. See [Configuration](/configuration) for the project-level file.

## Uninstall

From a checkout of the repository:

```sh
make uninstall
```

This removes the programs and the man page. Without a checkout, delete the files the installer printed: `blanc`, `blanc-store-sqlite` and `blanc-store-check` from `~/.local/bin`, `blanc.1` from `~/.local/share/man/man1`. Your database and configuration are left alone.
