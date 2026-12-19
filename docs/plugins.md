---
title: Plugins
summary: Let another program take part in your work by owning assignees.
section: customizing
order: 3
---

# Plugins

A plugin lets another program take part in your work in blanc. The program owns a group of assignees, such as the Claude Code sessions running on your machine, and acts when work is assigned to one of them.

An enabled plugin changes four things in blanc:

- The assignee menu, opened with `A` on an item or `@` on a list, also offers the plugin's assignees.
- The plugin receives each change to an item or list that is assigned to one of its assignees, such as a new title or a new status.
- The plugin can add actions to the menu that `p` opens on an item and `P` opens on a list, and to `blanc item actions` and `blanc list actions` on the command line, where `blanc item run` and `blanc list run` run them.
- The plugin can check a change before blanc saves it, and refuse it with a reason.

What the plugin does with an assignment or a change is up to the plugin. The names of a plugin's assignees start with the plugin's name, as in `claude:abc`.

## Install a plugin

List the plugins in the blanc repository, then install one:

```sh
blanc plugins
blanc plugins install claude
```

`blanc plugins` shows each plugin with its installed version, its latest release, whether it is enabled and where it came from. `blanc plugins install NAME` downloads the latest release for your system, checks it against the checksums published with the release, installs it as `blanc-plugin-NAME` in `~/.local/bin` and enables it. If the plugin is already at its latest release, it does nothing except enable it.

Use `--prefix DIR` or `BLANC_PREFIX` to install into `DIR/bin` instead. blanc warns when that directory is not on your `PATH`, because blanc runs plugins from `PATH`. Pass `--no-enable` to install a plugin without enabling it.

### Choose a version

```sh
blanc plugins install claude@0.1.0
blanc plugins install claude@v0.1.0
blanc plugins install claude@latest
```

A version after `@`, with or without the `v`, installs exactly that release over whatever is installed, so it also downgrades and reinstalls. `@latest` is the same as no version.

### Update

```sh
blanc plugins update
blanc plugins update claude
```

`update` always replaces a plugin with its latest release, even when it is already at that release, is a newer build or is a build of your own. Without a name it updates every installed plugin. It does not change which plugins are enabled.

### Install from another repository

Pass a GitHub path to install a plugin that someone published in their own repository:

```sh
blanc plugins install zion-off/blanc-plugin-acme
blanc plugins install zion-off/mono/tools/acme@v1.2.0
```

`owner/repo` works when the repository publishes one plugin. When the plugin lives in a folder of the repository, however deep, add the folder: `owner/repo/folder`. If a repository publishes several plugins, blanc lists their folders and asks you to name one.

A plugin runs as you, on every change to an item that is assigned to it, and it receives your store settings. blanc therefore asks before it installs a plugin from another repository, and requires `--yes` when there is no terminal to ask on. It records where the plugin came from in `plugin-sources.json` in its state directory, and `blanc plugins update` takes updates from there. A plugin that came from one repository is not replaced by one from another unless you pass `--replace`.

A private repository works when blanc has a token that can read it. blanc uses `GITHUB_TOKEN` if it is set, and otherwise the token of the `gh` CLI when it is installed and signed in. The token goes only to the GitHub API, which also serves the downloads of a private repository.

The checksums catch a damaged download. They come from the same release as the plugin, so they do not show who published it.

### Publish a plugin

A plugin is published as a GitHub release for each version, one release per plugin:

- The tag is the folder that holds the plugin, then `/v` and the version, such as `tools/acme/v1.2.0`. A plugin at the top of the repository uses `v1.2.0`. Only releases that are not drafts or pre-releases are used.
- The assets are `blanc-plugin-NAME_VERSION_OS_ARCH.tar.gz` for each system, such as `blanc-plugin-acme_1.2.0_linux_amd64.tar.gz`, and one `checksums.txt` with a line `SHA256  FILENAME` for each archive. `OS` and `ARCH` are Go names (`linux`, `darwin`, `amd64`, `arm64`).
- Each archive holds a program named `blanc-plugin-NAME` anywhere inside it. The program answers `describe` with its `version`, which is how blanc tells what is installed.

The blanc repository publishes the Claude Code plugin this way, with the reusable release workflow in `.github/workflows/release.yml`.

## Enable and disable a plugin

`blanc plugins enable NAME` and `blanc plugins disable NAME` add a plugin to `plugins` in your user configuration file and remove it again. They change only that line. If the file does not exist, they create it, and if the list cannot be edited safely, for example because it holds a comment, they change nothing and tell you to edit it by hand. Disabling a plugin leaves its program installed.

You can also edit the file yourself:

```toml
plugins = ["claude"]
```

blanc runs the program `blanc-plugin-claude` from your `PATH`. The `[plugin.claude]` table can name another program and set its time limits, and [Configuration](/configuration) lists its keys. `blanc config show` lists each enabled plugin with its version.

Only the user configuration file can enable a plugin. A configuration file inside a project cannot, so a repository cannot make blanc run a program on your machine.

A plugin that fails or answers too slowly never stops the change you made. A plugin that checks changes can hold a save for up to its `check_timeout`. blanc writes a failure to its log. It shows the first line of the error when an action you started fails, and the command line tells you when a change was saved without a plugin's check. While a plugin is still answering, its menus show a "Loading…" row, and its suggestions appear as they arrive.

## Available plugins

The [Claude Code](/claude-code) plugin assigns items and lists to the Claude Code sessions running on your machine, and starts new sessions.

## Write a plugin

A plugin is a program in any language. [Plugin protocol](/plugin-protocol) describes every call blanc makes to it.
