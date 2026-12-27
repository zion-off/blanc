# blanc

[![core](https://github.com/zion-off/blanc/actions/workflows/core.yml/badge.svg)](https://github.com/zion-off/blanc/actions/workflows/core.yml)
[![Claude Code plugin](https://github.com/zion-off/blanc/actions/workflows/claude-code-plugin.yml/badge.svg)](https://github.com/zion-off/blanc/actions/workflows/claude-code-plugin.yml)

The control pane for you and your agents.

With several agent sessions open, it gets hard to tell what each one is doing, which work is waiting for your review and which session needs to hear that the plan changed. blanc keeps that work in one place, outside any session. A plugin connects assignees to agents. With the Claude Code plugin, you assign an item to a running session or a new one, edit it while the session works, and the session is told what changed.

![An item is assigned to a running Claude Code session, a requirement is added to its notes while Claude works, and Claude writes the extra test and moves the item to review.](assets/demo.gif)

## Hand work to a session

Plugins connect blanc to the agents that do the work. For Claude Code:

```sh
blanc plugins install claude
```

1. Run `blanc`, press `A` on an item and pick a session, or `New Claude` to start one.
2. The session receives the title, status and notes as a message.
3. Change the item while the session works. The session receives each change, with the old and new values.
4. The session reports back on the same item. Review it when it reaches the status you chose, such as `in-review`.

Claude Code delivery has limits:

- It reaches sessions on the machine where blanc runs.
- Claude Code does not document how to send a message to a session. Delivery was checked with Claude Code 2.1.352 and 2.1.353 on Linux, and an upgrade can break it.
- Claude Code does not confirm that a session read a message. A session in bypass-permissions mode holds it until you accept it, and a session set to refuse such messages discards it silently.

[Claude Code](docs/claude-code.md) covers setup and delivery status.

## Other agents and scripts

Anything that can run a shell command can work from the same lists.

```sh
blanc item ls Backlog --assignee codex --json
blanc item set-status 1 in-review
blanc watch --json
```

## What you can rely on

- People and agents can change the same item at once. blanc reapplies a change on top of the newer record, and stops with a conflict error if the record keeps changing.
- Lists are kept in SQLite on one machine, or in [Cloudflare D1](docs/data-stores.md#cloudflare-d1) to share them between machines. A store can also be written in any language, and `blanc-store-check` tests it for conformance.
- A plugin, also in any language, can refuse a change before it is saved.

The terminal UI updates live, and works with the mouse, including drag and drop, or with Vim keys.

## Install

blanc runs on Linux and macOS. It is pre-1.0.

```sh
curl -fsSL https://raw.githubusercontent.com/zion-off/blanc/main/install.sh | sh
```

Then run `blanc`, or follow the [Quick start](docs/quick-start.md). To build from source, see [Installation](docs/installation.md).

## Where to go next

| To | Read |
| --- | --- |
| Use blanc | [Quick start](docs/quick-start.md), [Interactive view](docs/interactive-view.md), [Claude Code](docs/claude-code.md), [Hooks](docs/hooks.md) |
| Write a plugin or a store | [Plugin protocol](docs/plugin-protocol.md), [Writing a store](docs/writing-a-store.md) |
| Work on blanc | [Contributing](docs/contributing.md), [Architecture](docs/architecture.md) |

The [documentation site](https://zion-off.github.io/blanc/) has every page.
