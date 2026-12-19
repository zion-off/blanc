# blanc-plugin-claude

A [blanc](../../README.md) plugin that assigns items and lists to running Claude Code sessions, or to a new session. [Claude Code](../../docs/claude-code.md) in the docs explains how to use it and lists every setting.

## Install

```sh
blanc plugins install claude
```

This installs the latest release. To build the plugin from this directory instead:

```sh
make install
```

This builds `blanc-plugin-claude` and copies it to `~/.local/bin`. Set `PREFIX` to install elsewhere. Then add `plugins = ["claude"]` to your blanc user configuration file.

## Develop

```sh
make test
make vet
make e2e
```

`make e2e` builds blanc from this checkout and runs the plugin against it, with a stand-in for Claude Code.

To support another terminal, implement `Terminal` in `internal/terminal`, add a provider for it next to `TmuxProvider`, and list the provider in `cmd/blanc-plugin-claude/wire.go`. A terminal that can switch to a session's window also implements `Focuser`. Its options are read from `[terminals.NAME]` in the plugin configuration, and `terminal.use = "NAME"` selects it.
