---
title: Introduction
summary: What blanc is and how you and your agents use it.
section: getting-started
order: 0
---

# blanc

blanc is the control pane for you and your agents. You keep your lists of work in it and assign an item to a person or an agent the same way. Agents read and update their items with commands, and you work in the interactive view. Any agent that can run a shell command can use blanc, and so can your scripts.

```sh
blanc item ls Backlog --assignee claude --json
blanc item edit 1 --notes "Opened PR #41"
blanc item set-status 1 in-review
```

## Lists and items

A list holds items. Each item has a title, notes, a status and an assignee. The assignee is a name, so you give work to `claude` the same way you give it to `sam`. You can add your own statuses, such as `in-review` for work an agent has finished and you should check.

## Agents update blanc with the command line

Every command that prints data takes `--json`. [Command line](/command-line) covers every command and exit status.

## Claude Code

The [Claude Code plugin](/claude-code) assigns items to the Claude Code sessions running on your machine, or to a new one. Install it with `blanc plugins install claude`.

## The interactive view

`blanc` with no command opens the interactive view, where you assign work and look it over once an agent moves it to review. [Interactive view](/interactive-view) covers every key and saved views.

## Hooks

Hooks run a command when something changes. A hook can start an agent when you assign it a task, or notify you when a task moves to review. [Hooks](/hooks) lists every event and what a hook receives.

## Extending blanc

Lists live in SQLite by default, and any other store is a program you can write in any language. A [plugin](/plugins) connects assignees to something outside blanc, such as a Claude Code session. Read [Data stores](/data-stores) to use another store, or [Extending blanc](/extending) to add a command, a front end or an event sink.

## Get started

[Install blanc](/installation), then follow the [Quick start](/quick-start). [Concepts](/concepts) explains the terms the rest of these pages use.
