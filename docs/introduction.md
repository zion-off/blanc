---
title: Introduction
summary: What blanc is and how you and your agents use it.
section: getting-started
order: 0
---

# blanc

blanc is the control pane for you and your agents.

You and your agents work from the same lists. You use the interactive view, where each list is a card, and your agents use the command line. When an agent moves a task to review, the card on your screen changes at the same moment.

blanc has no AI built in. Any agent that can run a shell command can use it, and so can your scripts.

```
blanc                                                        # open the interactive view
blanc item add Backlog "Fix the flaky login test" --assignee claude
blanc item ls Backlog --assignee claude --json               # what the agent reads
blanc watch --json                                           # every change as it happens
```

## Lists and items

A list holds items. Each item has a title, notes, a status and an assignee. The assignee is a name, so you give work to `claude` the same way you give it to `sam`. Statuses show where each task stands, and you can add your own, such as `in-review` for work an agent has finished and you should check.

## The interactive view

Run `blanc` with no command and each list opens as a card. Drag an item to reorder it or onto another card to move it, double-click it to rename it, or work from the keyboard with Vim keys. Cards update as soon as any item on them changes, without polling. [Interactive view](/interactive-view) covers the mouse, every key and saved views.

## The command line

Every command that prints data takes `--json`, and piped output keeps a fixed column order. A command that would ask for confirmation exits with an error instead of waiting when no one is at the keyboard. [Command line](/command-line) covers every command and exit status.

## Hooks

Hooks run a command when something changes. A hook can start an agent when you assign it a task, or notify you when a task moves to review. A hook runs only in the process that made the change, so use `blanc watch` to follow every change from every process. [Hooks](/hooks) lists every event and what a hook receives.

## Extending blanc

Lists live in SQLite by default, and any other store is a program you can write in any language. The interactive view and the command line share one core, so a new front end gets the same rules and hooks. A [plugin](/plugin-protocol) connects assignees to something outside blanc, such as a Claude Code session, without a change to blanc. Read [Data stores](/data-stores) to use another store, or [Extending blanc](/extending) to add a command, a front end or an event sink.

## Get started

[Install blanc](/installation), then follow the [Quick start](/quick-start). [Concepts](/concepts) explains the terms the rest of these pages use.
