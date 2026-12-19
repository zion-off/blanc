---
title: Installation
summary: Build and install blanc and its man page.
section: getting-started
order: 1
---

# Installation

blanc is a Go program that you build from source. Linux and macOS are supported. The code compiles for Windows, where hooks run through `cmd /C`, but nobody has run the tests there.

## Requirements

- Go 1.26 or newer
- `make`

## Build and install

From a checkout of the repository:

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
| User configuration | `~/.config/blanc/config.toml` |

The locations follow `XDG_DATA_HOME`, `XDG_STATE_HOME` and `XDG_CONFIG_HOME`. See [Configuration](/configuration) for the project-level file.

## Uninstall

```sh
make uninstall
```

This removes the programs and the man page. Your database and configuration are left alone.
