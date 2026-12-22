---
title: Hooks
summary: Run a shell command when something changes.
section: customizing
order: 1
---

# Hooks

A hook runs a shell command after a matching event. A typical use is a desktop notification when an item is marked done.

```toml
[[hook]]
event = "item.status_changed"
status = "done"
run = "notify-send 'Done' \"$BLANC_ITEM_TITLE\""
timeout = "5s"
```

Hooks are defined in the user config file, `~/.config/blanc/config.toml`. A project file cannot define them, because a repository must not be able to run programs on your machine.

A hook sees every change. A program that owns a set of assignees, such as the sessions of an agent, is a [plugin](/plugins) instead: it receives the changes to the items and lists assigned to them, offers them in the assignee menu and adds its own actions.

## Fields

| Key | Meaning |
| --- | --- |
| `event` | The event name. Wildcards work: `item.*` matches every item event. |
| `status` | Optional. Limits the hook to items or statuses with this status. |
| `run` | The shell command. |
| `timeout` | A duration such as `5s`. The default is `10s`. |

## Events

| Event | When |
| --- | --- |
| `list.created`, `list.updated`, `list.deleted` | A list changes. |
| `list.archived`, `list.unarchived` | A list is archived or restored. |
| `item.created`, `item.updated`, `item.deleted` | An item changes. `item.updated` is the generic event, and it also covers assignment. |
| `item.status_changed` | An item gets a different status. |
| `item.moved` | An item moves inside its list or to another list. |
| `status.created`, `status.deleted` | A custom status is added or removed. |

## What the command receives

The command runs through `sh -c` (`cmd /C` on Windows). The event is written to its standard input as JSON, and these environment variables are set:

| Variable | Value |
| --- | --- |
| `BLANC_EVENT` | The event name. |
| `BLANC_LIST_ID` | The list id, when there is one. |
| `BLANC_ITEM_ID` | The item id, when there is one. |
| `BLANC_ITEM_TITLE` | The item title. |
| `BLANC_ITEM_STATUS` | The item status. |
| `BLANC_ITEM_PREVIOUS_STATUS` | The previous status, for `item.status_changed`. |
| `BLANC_STATUS_KEY` | The status key, for status events. |
| `BLANC_EVENT_AUTHOR` | Who made the change: `user`, the author given with `--author` or `BLANC_AUTHOR`, the caller a plugin identified, or `blanc:retention` for a list that [retention](/concepts#retention) archived or deleted. |
| `BLANC_IN_HOOK` | Set to `1` inside a hook. |

The JSON on standard input has the keys `event`, `time`, `author`, and one of `list`, `item` or `status`. A list or item also has `created_by`, `updated_by` and `meta`, the object of metadata keys, which is `{}` when there are none. The payload has `previous_status` and `previous_list_id` when they apply.

```json
{"event":"item.status_changed","time":"2026-03-04T05:06:07Z","author":"user",
 "item":{"id":12,"list_id":1,"title":"Write the report","status":"done",
         "meta":{},"created_by":"user","updated_by":"user", ...},
 "previous_status":"in-progress"}
```

## Start an agent on new work

A hook can start an agent as soon as you assign it a task. These two hooks pass every new or changed item to a script.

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

## Behavior to know about

- A hook runs in the process that made the change. A change made with `blanc item done 12` runs its hooks in that command. A change made in the interactive view runs them there. A hook does not run because *another* process changed the data.
- Hooks are delivered at most once and in no guaranteed order.
- At most eight hooks run at the same time; the rest wait for a free slot and still run, and a hook's timeout starts when it starts running, not while it waits. When blanc is interrupted, for example with Ctrl-C, the hooks that are still waiting are skipped and logged, and the running ones finish or time out as usual.
- A hook that fails or times out is logged, and nothing else happens. It never blocks or fails the command that caused it. A timed-out hook is killed with its whole process group, or its whole process tree on Windows.
- Hooks do not run inside other hooks. `BLANC_IN_HOOK` is set, and a blanc command started by a hook does not trigger hooks again. Nor does it apply the [retention](/concepts#retention) settings, which other blanc commands do. The lists that retention archives or deletes reach your hooks as `list.archived` and `list.deleted` events, unless the store finishes the sweep after the command stops waiting for it (see [Retention](/concepts#retention)).

Use `blanc config show` to see how many hooks are loaded and which events they listen to. Hook commands are not printed.
