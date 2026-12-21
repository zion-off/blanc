# blanc

The control pane for you and your agents.

![The blanc terminal UI. An item is assigned to a running Claude Code session, which fixes the task and moves the item to review.](assets/demo.gif)

You keep your lists of work in blanc and assign an item to a person or an agent the same way. Agents read and update their items with commands. You work in the terminal UI.

## Agents update blanc with the command line

Any agent that can run a shell command can use blanc. It lists the items assigned to it, then reports as it works:

```sh
blanc item ls Backlog --assignee claude --json
blanc item set-status 1 in-progress
blanc item edit 1 --notes "Opened PR #41"
blanc item set-status 1 in-review
```

[Command line](docs/command-line.md) covers every command.

## Claude Code

The Claude Code plugin assigns items to the sessions running on your machine, or to a new one. A session receives its item as a message, and reports back with the commands above.

```sh
blanc plugins install claude
```

Then press `A` on an item and pick a session. [Claude Code](docs/claude-code.md) covers the rest.

## Hooks

Hooks run a command when something changes, such as notifying you when a task moves to review. [Hooks](docs/hooks.md) lists the events and shows a script that starts an agent on new work.

## Install

blanc runs on Linux and macOS.

```sh
curl -fsSL https://raw.githubusercontent.com/zion-off/blanc/main/install.sh | sh
```

Then run `blanc`, or follow the [Quick start](docs/quick-start.md). To build from source, see [Installation](docs/installation.md).

## Learn more

Read the [documentation](https://zion-off.github.io/blanc/) online, or start with one of these pages.

- [Quick start](docs/quick-start.md)
- [Interactive view](docs/interactive-view.md)
- [Command line](docs/command-line.md)
- [Claude Code](docs/claude-code.md)
- [Hooks](docs/hooks.md)
- [Plugins](docs/plugins.md)

To work on blanc itself, see [Contributing](docs/contributing.md).
