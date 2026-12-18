---
title: Introduction
summary: What blanc is and how people and agents use it together.
section: getting-started
order: 0
---

# blanc

blanc is a control pane for people and agents who share the work. A person opens the interactive view and sees every list as a card. An agent works through the command line. Both read and change the same lists, and the interactive view shows each change as soon as it is made, without polling. Hooks run your own commands when something changes, so blanc can start an agent when you assign it a task and tell you when the agent is done.

blanc has no AI built in and doesn't call a model. Anything that can run a shell command can plug into it, which includes coding agents such as Claude Code and Codex as well as ordinary shell scripts.

```
blanc                                                    # open the interactive view
blanc item add Backlog "Fix the flaky login test" --assignee claude
blanc item ls Backlog --assignee claude --json           # what the agent reads
blanc watch --json                                       # every change, one line each
```

## How people and agents share the work

A list holds items. Each item has a title, notes, a status and an assignee. The assignee is a free-form name, so you give work to `claude` the same way you give it to `sam`.

Statuses tell everyone where a task stands. The built-in ones are `todo`, `in-progress`, `blocked`, `done` and `cancelled`, and you can add your own, such as `in-review` for work an agent has finished and a person should check. Each status belongs to the category `open`, `active` or `closed`, and the category decides what counts as finished.

## The interactive view

A person usually works in the interactive view, which `blanc` opens when you run it with no command. Every list is a card and every item is a row. The mouse works the way it does in a graphical program, and the keys follow Vim.

```
Backlog 0/3     Home 1/2           ＋ New list     Archived (0)    2 of 2 shown  Show all  Hide all


● ● ●  1 Backlog                                   ● ● ●  2 Home

Fix the flaky login test  @claude   In review      Book flights                            To do
Write release notes  @sam               To do      Renew passport                           Done
Bump the Go toolchain  @codex     In progress


＋ Add item                                        ＋ Add item
```

From the view a person can add, assign, reorder, move and finish items while agents work from the command line, and a card changes as soon as an agent changes one of its items. A change made in the view runs hooks like any other change, so assigning an item to an agent there can start that agent. Each terminal can show its own set of lists, and two terminals can show different views at once. [Interactive view](/interactive-view) covers the mouse, the keys and saved views.

## The command line

The command line is written for programs as much as for people. When output goes to a pipe, tables become tab-separated with a stable column order and `add` prints the new id. Every command that prints data accepts `--json`. Exit statuses are fixed, and a command that would ask for confirmation exits with an error instead of waiting when nobody is at the terminal.

## Hooks and watching

A hook runs a shell command after a matching event and passes it the event as JSON. A hook can start an agent when an item is assigned to it, or send a desktop notification when the agent moves the item to `in-review`. A hook runs in the process that made the change, and a `blanc` command started by a hook doesn't trigger hooks again. [Hooks](/hooks) lists every event and what the command receives.

`blanc watch` prints one line for each change made by any process. Use it when a program has to follow everyone's changes, since hooks only see the changes made in their own process.

Several processes can change the same lists at once. When two of them change the same item, neither undoes the other, because blanc rereads the item and applies its change again. If the item keeps changing, the command stops with a conflict error.

## Extending blanc

Data goes into a SQLite file by default. Any other store is a separate program, written in any language, that speaks a documented JSON-RPC protocol over standard input and output. `blanc-store-check` tests such a program against the same contract as the built-in store. A short SSH wrapper lets blanc use a store on another machine.

Inside, blanc is a small core with adapters around it. The command line and the interactive view are two front ends on the same use cases. Another front end, such as a tool server that agents call directly, would get the same rules, hooks and change feed without copying them. blanc doesn't include one yet.

## Where to go next

Start with [Installation](/installation) and the [Quick start](/quick-start). [Concepts](/concepts) defines the words the rest of the docs use.

To learn the keys and the mouse, read [Interactive view](/interactive-view). To drive blanc from an agent or a script, read [Command line](/command-line) and [Hooks](/hooks). To keep the data somewhere else, read [Data stores](/data-stores) and [Writing a store](/writing-a-store). To add a command, a front end or an event sink, read [Extending blanc](/extending) and the [Architecture](/architecture).
