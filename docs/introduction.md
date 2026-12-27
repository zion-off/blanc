---
title: Introduction
summary: How work moves between you and your agents in blanc, and how blanc is put together.
section: getting-started
order: 0
---

# blanc

blanc is the control pane for you and your agents.

An agent session knows about its own work. With several sessions open, you are the one who remembers which session has which task, what is waiting for review and who has to hear about a change of plan. A markdown task file records this, but editing it sends nothing to the sessions that read it, and two writers can overwrite each other.

blanc keeps the work in a store that you, your agents and your scripts share. A [plugin](/plugins) connects assignees to agents, so that changes to an item reach whoever is working on it. The [Claude Code plugin](/claude-code) does this for Claude Code sessions, running or new, and it is the example on this page.

![An item is assigned to a running Claude Code session, a requirement is added to its notes while Claude works, and Claude writes the extra test and moves the item to review.](https://raw.githubusercontent.com/zion-off/blanc/main/assets/demo.gif)

## Set up with your agent

Install the `setup-blanc` skill:

```sh
npx zion skills install setup-blanc
```

Then run it in your agent, naming the plugin and store you want, such as `/setup-blanc claude-code d1`. With neither named, it sets up blanc with SQLite and no plugins.

## From assignment to review

```mermaid
sequenceDiagram
    participant You
    participant blanc
    participant Session as Claude Code session
    You->>blanc: Assign an item to the session
    blanc->>Session: Title, status, notes and how to report
    Session->>blanc: Set in-progress
    You->>blanc: Edit the notes
    blanc->>Session: What changed, and who changed it
    Session->>blanc: Add notes, set in-review
    You->>blanc: Review, then mark done or send it back
```

**You assign.** An item has a title, notes, a status and an assignee. Press `A` and pick a running session, or `New Claude` to start one. `in-review` is a [status you add](/quick-start).

**The session receives a message.** It holds the title, status and notes, and the name of the session. blanc records that name on the changes the session makes, so that the session is not told about them.

**Progress comes back on the item.** The session runs commands like these, and an open view updates as it does:

```sh
blanc item set-status 1 in-progress
blanc item edit 1 --notes "Opened PR #41"
blanc item set-status 1 in-review
```

**You review.** Read the notes, and open the session from the item's actions menu if you want to see how it got there. Mark the item done, or edit it, and the session is told.

Claude Code delivery works on one machine, depends on behavior that Claude Code does not document and is not confirmed by the session. [Claude Code](/claude-code) lists the versions checked and the settings that hold or discard a message.

## How it fits together

```mermaid
flowchart LR
    view[Interactive view] --> core[blanc core]
    cli[Command line] --> core
    core <--> store[(Store: SQLite, Cloudflare D1 or your own)]
    core <--> plugin[Plugins]
    plugin --> agents[Agents, such as Claude Code sessions]
```

The interactive view and the command line share one core, so both follow the same rules and run the same [hooks](/hooks).

- **Concurrent changes.** When a record changes after blanc read it, blanc reads it again and reapplies its change. If it keeps changing, blanc stops with a conflict error. See [Concepts](/concepts).
- **Stores.** SQLite is built in. The [Cloudflare D1 store](/data-stores#cloudflare-d1) shares lists between machines. You can write another in any language, and `blanc-store-check` tests it for conformance. See [Writing a store](/writing-a-store).
- **Plugins.** A plugin owns a group of assignees, receives their changes, adds actions and can refuse a change before it is saved. A plugin that fails does not block your change. See [Plugins](/plugins).

blanc has no AI built in and no accounts or permissions. Anyone who can open the store can change any list.

## Get started

[Install blanc](/installation), then follow the [Quick start](/quick-start). [Command line](/command-line) and [Interactive view](/interactive-view) cover daily use.
