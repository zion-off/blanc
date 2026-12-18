# blanc

A control pane for people and agents who share the work.

blanc keeps work in lists that people and agents read and change together. People use the interactive view, a terminal UI where each list is a card and both the mouse and Vim keys work. Agents and scripts use the command line, which prints JSON and can stream every change as it happens. Hooks run your own commands when something changes, so blanc can start an agent when you assign it a task and tell you when the agent is done. Everyone works from the same lists, and the interactive view shows each change the moment it is made.

blanc has no AI built in and doesn't call a model. Anything that can run a shell command can plug into it. That includes coding agents such as Claude Code and Codex, and it includes a five-line shell script.

## The interactive view

Run `blanc` with no command to open the interactive view. Every list is a card, and every item is a row with its title, assignee and status. Here one agent's task is waiting for review and another agent's is in progress.

```
Backlog 0/3     Home 1/2           ＋ New list     Archived (0)    2 of 2 shown  Show all  Hide all


● ● ●  1 Backlog                                   ● ● ●  2 Home

Fix the flaky login test  @claude   In review      Book flights                            To do
Write release notes  @sam               To do      Renew passport                           Done
Bump the Go toolchain  @codex     In progress


＋ Add item                                        ＋ Add item
```

The bar across the top has a chip for each list with its done and total count, and clicking a list chip shows or hides that card. The mouse works the way it does in a graphical program. You can click a row to select it, double-click it to edit the title, drag it to reorder the list, or drag it onto another card to move it there. The keys follow Vim, and many of them take a count, as in `5j`. `x` finishes an item, `s` changes its status, `A` assigns it and `?` lists every key. `z` maximizes a card and opens an inspector beside it with the selected item's status, assignee, last update and notes.

The view shows changes from every process as they happen, without polling. When an agent runs `blanc item set-status` in another terminal, the row changes on screen. Each terminal can show its own set of lists. `blanc --lists Backlog` shows one list, `blanc --max Backlog` opens with that card maximized, and a `[view.NAME]` table in your config saves a set of lists for `blanc --view NAME`. Two terminals can show different views of the same lists at once.

Changes made in the view run your hooks like any other change. Assigning an item to `claude` with `A` starts the agent through the dispatch hook in the [Hooks](#hooks) section. `blanc keys` prints every action with its keys, and the `[keys]` table in your config rebinds them.

## Handing a task to an agent

Each item also has notes, and an assignee is a free-form name, so `claude` works as well as `sam`. Here a person adds a status for work that is waiting on review and gives a task to an agent.

```sh
blanc list add Backlog
blanc status add in-review --name "In review" --category active
blanc item add Backlog "Fix the flaky login test" --assignee claude
```

The agent asks for the work assigned to it and updates the item as it goes. Every command that prints data accepts `--json`, and `add` prints the new id when its output goes to a pipe, so the agent never has to read a formatted table.

```sh
blanc item ls Backlog --assignee claude --status todo --json
blanc item set-status 1 in-progress
blanc item edit 1 --notes "Opened PR #41"
blanc item set-status 1 in-review
```

The person sees the item change on its card each time the agent runs one of these commands.

## Hooks

A hook runs a shell command after a matching event, such as an item getting a new status or a list being archived. Hooks are how blanc reaches the rest of your tools. They live in your user config file, and each one names an event, an optional status and the command to run. This one sends a desktop notification when an item is ready for review.

```toml
# ~/.config/blanc/config.toml
[[hook]]
event = "item.status_changed"
status = "in-review"
run = "notify-send 'Ready for review' \"$BLANC_ITEM_TITLE\""
```

The command receives the event as JSON on standard input, with the whole item, list or status in it. The ids, the title and the status are also set in `BLANC_*` environment variables. Globs such as `item.*` match several events, and [Hooks](docs/hooks.md) lists every event.

A hook can also hand work to an agent. These two hooks run a script whenever an item is created or updated.

```toml
[[hook]]
event = "item.created"
run = "blanc-dispatch"

[[hook]]
event = "item.updated"
run = "blanc-dispatch"
```

```sh
#!/bin/sh
# blanc-dispatch: start an agent on new work assigned to claude
set -e
event=$(cat)
[ "$(printf '%s' "$event" | jq -r .item.assignee)" = claude ] || exit 0
[ "$(printf '%s' "$event" | jq -r .item.status)" = todo ] || exit 0
id=$(printf '%s' "$event" | jq -r .item.id)
blanc item set-status "$id" in-progress
nohup env -u BLANC_IN_HOOK run-agent "$id" >/dev/null 2>&1 &
```

`run-agent` stands for however you start your agent, for example a script that runs Claude Code with a prompt that tells it to read the item with `blanc item show`. The script marks the item `in-progress` before it starts the agent, so later changes to the item don't start a second one.

The agent runs in the background because a `blanc` command waits for its hooks to finish before it exits, and blanc kills a hook after its timeout, which is 10 seconds by default.

blanc doesn't run hooks for `blanc` commands started from inside a hook, so a hook can't trigger itself in a loop. It recognizes those commands by the `BLANC_IN_HOOK` variable, and the agent would inherit it. `env -u BLANC_IN_HOOK` clears the variable, so the agent's move to `in-review` still sends the notification above. The status check at the top of the script keeps the agent's own changes from starting it again.

## Watching changes

A hook runs in the process that made the change, using that user's config file. A change made by any other process doesn't run your hooks. To follow every change, use `blanc watch`.

`blanc watch --json` prints one line per change, for every list or for the one you name. Each line says what changed and where, as in `{"entity":"item","op":"updated","list_id":1,"ref":"1"}`, and the program then reads the current state with `blanc item show 1 --json`. An agent that keeps this stream open can start on a task as soon as anyone assigns it.

## Several processes at once

One store serves any number of processes at the same time, such as a person's interactive view in one terminal and a few agents in others. The interactive view listens for changes to the lists on screen and reloads them without polling.

If two processes change the same item at once, neither undoes the other. blanc rereads the item and applies its own change again. If the item keeps changing, the command stops with a conflict error and leaves the item as it was.

Output and exit statuses stay the same from run to run, because a program is reading them. When output goes to a pipe, tables are tab-separated with no header and a stable column order. Exit status 0 means success, 1 means failure, 2 means a usage error and 130 means the command was cancelled. A command that would ask for confirmation, such as `list rm`, exits with status 2 instead of waiting when standard input isn't a terminal, and `--yes` skips the question.

blanc has no accounts or permissions. Anyone who can open the store can change any list, and an assignee is a name that says who should do the work.

## Extending blanc

blanc ships five statuses (`todo`, `in-progress`, `blocked`, `done` and `cancelled`), and `blanc status add` creates more, such as `in-review` or `needs-human`. Each status belongs to the category `open`, `active` or `closed`, and the category decides what counts as finished.

SQLite is the built-in store. Any other store is a separate program, written in any language, that speaks JSON-RPC over standard input and output, so blanc never has to be rebuilt to use it. `blanc --backend NAME` runs `blanc-store-NAME` from `PATH`, and `blanc-store-check` tests your program against the same contract suite as the built-in store. A short SSH wrapper lets blanc use a store that runs on another machine, so a laptop and a server can work from the same lists.

The code is a small core with adapters around it. The command line and the interactive view are two front ends on the same use cases, so they can't disagree about a rule. A third front end, such as an HTTP API or a tool server that agents call directly, would reuse those use cases and keep their validation, ordering, hooks and change feed. blanc doesn't include one yet. Anything that implements `app.EventSink` receives every event after it is saved. The hook runner is one such sink, and an audit log or a webhook sender would be another. Front ends and sinks are Go code inside this repository, because blanc's packages are internal.

Settings come from four places, and the first one that sets a value is used: flags, `BLANC_*` environment variables, the project file and your user file. A project file, `.blanc/config.toml`, lets a repository use its own database, key bindings and views. It can't define hooks or name a program by path, so cloning a repository doesn't let it run code through blanc. `blanc config show` prints the resolved settings.

## Install

blanc builds from source with Go 1.26 or newer and `make`. It runs on Linux and macOS.

```sh
make install    # blanc, blanc-store-sqlite and blanc-store-check in ~/.local/bin, and the man page
man blanc
```

Set `PREFIX=/usr/local` to install somewhere else.

## Documentation

The documentation is published at [zion-off.github.io/blanc](https://zion-off.github.io/blanc/), built from the [`docs/`](docs/) folder.

- [Quick start](docs/quick-start.md) walks through the commands you will use most.
- [Command line](docs/command-line.md) lists every command, option and exit status.
- [Interactive view](docs/interactive-view.md) covers the mouse, the keys and saved views.
- [Hooks](docs/hooks.md) lists every event and what a hook command receives.
- [Data stores](docs/data-stores.md) and the [Store protocol](docs/store-protocol.md) explain how to use another store or write one.
- [Extending blanc](docs/extending.md) and [Architecture](docs/architecture.md) are for working on blanc itself.

## Development

`make test` runs the tests with the race detector. [Contributing](docs/contributing.md) lists the other targets and the rules the code follows. The code compiles for Windows, where hooks run through `cmd /C`, but the tests have only been run on Linux and macOS.
