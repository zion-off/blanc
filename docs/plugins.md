---
title: Plugins
summary: Let another program take part in your work by owning assignees.
section: customizing
order: 3
---

# Plugins

A plugin lets another program take part in your work in blanc. The program owns a group of assignees, such as the Claude Code sessions running on your machine, and acts when work is assigned to one of them.

An enabled plugin changes three things in blanc:

- The assignee menu, opened with `A` on an item or `@` on a list, also offers the plugin's assignees.
- The plugin receives each change to an item or list that is assigned to one of its assignees, such as a new title or a new status.
- The plugin can add actions to the menu that `p` opens on an item and `P` opens on a list.

What the plugin does with an assignment or a change is up to the plugin. The names of a plugin's assignees start with the plugin's name, as in `claude:abc`.

## Enable and disable a plugin

`blanc plugins enable NAME` and `blanc plugins disable NAME` add a plugin to `plugins` in your user configuration file and remove it again. They change only that line. If the file does not exist, they create it, and if the list cannot be edited safely, for example because it holds a comment, they change nothing and tell you to edit it by hand. Disabling a plugin leaves its program installed.

You can also edit the file yourself:

```toml
plugins = ["claude"]
```

blanc runs the program `blanc-plugin-claude` from your `PATH`. The `[plugin.claude]` table can name another program and set its time limits, and [Configuration](/configuration) lists its keys. `blanc config show` lists each enabled plugin with its version.

Only the user configuration file can enable a plugin. A configuration file inside a project cannot, so a repository cannot make blanc run a program on your machine.

A plugin that fails or answers too slowly never stops the change you made. blanc writes the failure to its log, and shows the first line of the error when an action you started fails. While a plugin is still answering, its menus show a "Loading…" row, and its suggestions appear as they arrive.

## Available plugins

The [Claude Code](/claude-code) plugin assigns items and lists to the Claude Code sessions running on your machine, and starts new sessions.

## Write a plugin

A plugin is a program in any language. [Plugin protocol](/plugin-protocol) describes every call blanc makes to it.
