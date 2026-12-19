# blanc

The control pane for you and your agents.

You and your agents work from the same lists. You use the terminal UI and your agents use the command line. When an agent moves a task to review, the card on your screen changes at the same moment.

blanc has no AI built in. Any agent that can run a shell command can use it, and so can your scripts.

## The terminal UI

Run `blanc` and each list opens as a card. Drag an item to reorder it, or onto another card to move it to that list. Double-click an item to rename it. The keys follow Vim, and `?` shows all of them. Press `z` to fill the screen with one list, with the selected item's details beside it.

Cards update as soon as any item on them changes, without polling.

Each terminal shows its own set of lists, so you can keep `blanc --lists Backlog` in one window and all your lists in another.

## Hand work to an agent

Create a list, add a status for work that needs your review, and assign a task.

```sh
blanc list add Backlog
blanc status add in-review --name "In review" --category active
blanc item add Backlog "Fix the flaky login test" --assignee claude
```

An assignee is a name, so you give work to `claude` the same way you give it to `sam`. The agent reads the same list you see and updates its tasks as it goes.

```sh
blanc item ls Backlog --assignee claude --json
blanc item set-status 1 in-progress
blanc item edit 1 --notes "Opened PR #41"
blanc item set-status 1 in-review
```

Every command that prints data takes `--json`, and piped output keeps a fixed column order. A command that would ask for confirmation exits with an error instead of waiting when no one is at the keyboard.

## Hooks

Hooks run a command when something changes. This one sends a notification when a task moves to review.

```toml
# ~/.config/blanc/config.toml
[[hook]]
event = "item.status_changed"
status = "in-review"
run = "notify-send 'Ready for review' \"$BLANC_ITEM_TITLE\""
```

A hook can also start an agent as soon as you assign it a task. These two pass every new or changed item to a script.

```toml
[[hook]]
event = "item.created"
run = "blanc-dispatch"

[[hook]]
event = "item.updated"
run = "blanc-dispatch"
```

The script reads the event as JSON and starts an agent on new work assigned to `claude`.

```sh
#!/bin/sh
set -e
event=$(cat)
[ "$(printf '%s' "$event" | jq -r .item.assignee)" = claude ] || exit 0
[ "$(printf '%s' "$event" | jq -r .item.status)" = todo ] || exit 0
id=$(printf '%s' "$event" | jq -r .item.id)
blanc item set-status "$id" in-progress
nohup env -u BLANC_IN_HOOK run-agent "$id" >/dev/null 2>&1 &
```

Replace `run-agent` with the command that starts your agent. The script marks the item in progress first, so later changes to the task don't start a second agent. It runs the agent in the background because blanc waits for its hooks to finish. It also clears `BLANC_IN_HOOK`, so the agent's own changes still run your other hooks.

A hook runs in the process that made the change. To follow every change, wherever it comes from, keep `blanc watch --json` running.

## Work at the same time

Any number of people and agents can change the same lists at once. If an agent changes an item while you're editing it, blanc rereads the item and applies your change on top, so neither of you undoes the other.

blanc has no accounts or permissions. Anyone who can open the store can change any list.

## Extend blanc

Add your own statuses, such as `in-review` or `needs-human`. Each one is open, active or closed, and that category decides what counts as finished.

Lists live in SQLite by default. Any other store is a separate program, written in any language, that speaks JSON-RPC over standard input and output. `blanc-store-check` runs it through the same tests as the built-in store. With a short SSH wrapper, your laptop can use lists stored on a server.

A plugin connects assignees to something outside blanc, such as a Claude Code session. It is a program in any language. blanc offers its assignees when you assign a task, sends it the changes to the tasks assigned to them, and adds its actions to the menus of those tasks and to the command line. The plugin can also refuse a change before blanc saves it. See [Plugins](docs/plugins.md).

The terminal UI and the command line are two front ends on one core. A third, such as a tool server that agents call directly, would get the same rules, hooks and live updates without reimplementing them. [Extending blanc](docs/extending.md) shows how.

## Install

blanc runs on Linux and macOS. The script installs the latest release under `~/.local`. Run it again to update.

```sh
curl -fsSL https://raw.githubusercontent.com/zion-off/blanc/main/install.sh | sh
```

To build from source instead, you need Go 1.26 or newer and `make`:

```sh
make install
```

This installs `blanc`, its store tools and the man page under `~/.local`. Set `PREFIX` to install somewhere else.

## Learn more

Read the [documentation](https://zion-off.github.io/blanc/) online, or start with one of these pages.

- [Quick start](docs/quick-start.md)
- [Interactive view](docs/interactive-view.md)
- [Command line](docs/command-line.md)
- [Hooks](docs/hooks.md)
- [Plugins](docs/plugins.md)
- [Plugin protocol](docs/plugin-protocol.md)
- [Claude Code](docs/claude-code.md)
- [Writing a store](docs/writing-a-store.md)

To work on blanc itself, see [Contributing](docs/contributing.md).
