---
title: Plugin protocol
summary: How blanc talks to a plugin program.
section: plugins
order: 1
---

# Plugin protocol

A *plugin* is a program that teaches blanc about something outside it, such as a Claude Code session. A plugin **owns a namespace of assignees**. blanc asks it which assignees exist, asks it before saving a change it checks, tells it when an item or list assigned to one of them changes, offers its actions in menus, and asks it whether the process that makes a change is one of its own. The plugin decides what each of those means.

blanc knows nothing about what an assignee is. A plugin knows nothing about how blanc stores, orders, filters or draws anything. A plugin changes items the way any agent does, by running the `blanc` command, so the protocol has no calls back into blanc.

## Enabling a plugin

```toml
plugins = ["claude"]

[plugin.claude]
command = "blanc-plugin-claude"
timeout = "30s"
menu_timeout = "5s"
check_timeout = "5s"
```

A name is resolved to a program the way a store is: `plugin.NAME.command` if set, otherwise `blanc-plugin-NAME` on `PATH`. A name is lowercase letters, digits and `-`, starts with a letter, and is not `user` or `plugin`. `command`, `timeout`, `menu_timeout` and `check_timeout` are the only keys under `[plugin.NAME]`. `timeout` bounds `event` and `run`, `menu_timeout` bounds `suggest` and `actions`, and `check_timeout` bounds `check`. `identify` always has 2 s. The blanc config registers a plugin and nothing more: a plugin that has settings of its own reads them from its own configuration, and a plugin decides for itself which events it wants (see `describe`).

Plugins come from the user config file only. A project `.blanc/config.toml` cannot enable one or set its command, because a repository must not be able to run programs on your machine: blanc ignores its `plugins` list and `[plugin.NAME]` tables with a warning.

## The namespace

The plugin `claude` owns every assignee of the form `claude:ID`. The text before the first `:` is the owner's name. An assignee with no `:` belongs to no plugin.

The plugin never writes or parses the prefix:

- In suggestions it returns only the `id` (`abc`). blanc stores `claude:abc`.
- In events, actions and menus it is handed `assignee_id`, the id it owns without the prefix (`abc`). The records it is sent keep the full assignee (`claude:abc`).

A plugin therefore cannot offer an assignee in another plugin's namespace.

## Calls

blanc runs the program once per call, with a verb as its first argument, JSON on standard input and JSON on standard output. Standard error is free-form: blanc logs it, and shows its first line when a user-facing call fails. Exit `0` with no output means "nothing to say"; a plugin that does not care about a verb simply exits `0`. A non-zero exit, a timeout, or output that is not valid JSON, continues after the result, has a field of the wrong type or exceeds 1 MiB is a failure, and blanc logs it. A failed call never fails or blocks the command that caused it, except in two cases. `blanc item actions`, `blanc item run` and the same commands for lists wait for the plugin, and when the call fails they exit with status 1 and show the plugin's error. A command that saves a change waits for the plugins that check it, up to their `check_timeout`, and a failed check lets the change save.

blanc reads the output until the plugin exits, and stops 100 ms later. A process the plugin leaves running should redirect its standard output and standard error (`cmd >/dev/null 2>&1 &`), or blanc stops reading what it writes. A process that must outlive a call should start its own session (`setsid`): a call that reaches its deadline, or a menu call whose menu is closed or that is still running when blanc quits, is killed with its process group, and a child still holding the output open is killed with it, even when the call itself succeeded.

Every call's JSON has `protocol_version` (`1`), except `describe`, which has no input.

| Verb | When blanc runs it | Standard input | Standard output |
| --- | --- | --- | --- |
| `describe` | blanc needs to know what the plugin is, which events it wants and which changes it checks, and the cached answer is missing or out of date. | nothing | `{protocol_version?, version?, subscribe?: [event name], check?: [event name]}` |
| `suggest` | The user opens the assignee menu. Asked of every plugin. | `{subject, query}` | `{suggestions: [{id, label?, detail?}]}` |
| `event` | An item or list changes and the plugin owns its assignee before or after, or an event the plugin subscribed to happens. | `Event` | nothing |
| `check` | A change is about to be saved, and the plugin lists one of its event names under `check`. | `Event` | `{refuse?}` |
| `identify` | A change is about to be saved without `--author` or `BLANC_AUTHOR`, and the plugin declares `identify`. | `{protocol_version}` | `{id?}` |
| `actions` | The user opens the actions menu on something the plugin owns, or runs `blanc item actions` or `blanc list actions`. | `{subject}` | `{actions: [{id, label, input?: {prompt, default?}}]}` |
| `run ACTION` | The user picks one of the plugin's actions, or runs `blanc item run` or `blanc list run`. | `{subject, input?}` | `{message?}` |

```text
Item     {id, list_id, title, notes, status, assignee, rank, meta, created_by, updated_by, created_at, updated_at}
List     {id, name, assignee, archived, meta, created_by, updated_by, created_at, updated_at}
Subject  {kind: "item", item: Item, assignee_id} | {kind: "list", list: List, assignee_id}
```

`assignee_id` is the id the plugin owns on that record, or empty. `query` is the text typed when blanc asked; a plugin may use it or ignore it, because blanc filters the merged suggestions again as the user types.

### Progress reports

Any call can say what it is doing while it runs. Standard output is a stream of JSON values. A value that is an object whose only key is `progress` is a *report*, and its value is one line of text:

```text
{"progress":"Looking up session abc"}
{"progress":"Sending the brief"}
{"message":"Brief sent"}
```

A plugin may print any number of reports, and at most one other value, the *result*, may follow them. Output that continues after the result is invalid. Output with reports and no result means "nothing to say", the same as no output. blanc decodes the values as they arrive, so a result can still span several lines. The 1 MiB limit covers the whole output, reports included.

Print each report on its own line and flush standard output after it. Shell `echo` flushes on its own, but many languages buffer output that goes to a pipe, and without a flush blanc sees every report at once when the plugin exits.

blanc logs every report at debug level, with the plugin, the verb and the action. It drops a report whose value is not one line of text and logs a warning that shows the value.

blanc shows the newest report where someone waits for the call. In the interactive view, the "Loading…" row of the assignee menu ends with the newest report of a plugin that is still answering, after the plugin's name (`Loading… claude: Looking up sessions`). The "Loading…" row of the actions menu ends with the newest report of the plugin it asked (`Loading… Checking session abc`). The notice that shows while an action runs shows each report after the action's label (`Start session: Sending the brief`), so two actions that run at once stay apart. A dialog, a picker, the new list field or an inspector field that saves a change shows the newest report of a plugin that checks it after "Saving…" (`Saving… claude: Looking up session abc`). Other changes, such as marking an item done, only log the reports of `check`. On the command line, `blanc item actions`, `blanc list actions`, `blanc item run` and `blanc list run`, and every command that saves a change a plugin checks, print each report on standard error as it arrives, as one line that starts with the plugin's name (`claude: Looking up session abc`). The reports of `describe` and `event` only go to the log, because nobody waits for those calls.

### Suggestions

- `id` becomes the assignee `NAME:id`. The result has to satisfy the assignee rules: one line, at most 100 characters in total, no leading or trailing space. blanc drops and logs any suggestion that does not.
- `label` is what the menu shows (default: `id`). `detail` is a short line beside it, such as `idle · ~/workspace/blanc`.
- An id has to stay meaningful after the thing behind it is gone, because an assignment outlives it.
- blanc asks once, when the menu opens. The interactive view sends an empty `query` and filters the merged list itself as the user types.
- Suggestions from all plugins are merged. blanc de-duplicates, orders and filters them, and the interactive view draws them as a typeahead menu.
- The deadline is the plugin's `menu_timeout` (5 s by default) and includes describing the plugin when its answer is not cached, which takes at most 2 s. A plugin that is late or fails adds nothing and is logged. A `menu_timeout` shorter than that can pass while the plugin is still being described: the plugin then adds nothing this time, and its `describe` keeps running, so the next menu uses the answer.
- Each plugin's suggestions reach the menu as it answers, in the order of the `plugins` list, so a slow plugin never holds up a fast one for more than 150 ms. The interactive view shows a "Loading…" row while a plugin or the store is still answering.

### Events

The payload has the keys of a [hook](/hooks) payload, plus:

```json
{"event":"item.updated","time":"2026-03-04T05:06:07Z","author":"user",
 "item":{"id":12,"list_id":1,"title":"Write the report","assignee":"claude:abc", ...},
 "before":{"item":{"id":12,"list_id":1,"title":"Write the report","assignee":"", ...}},
 "changed":["assignee"],
 "assignee_id":"abc","before_assignee_id":"",
 "protocol_version":1}
```

- `before` holds the item or list as it was, for updates, status changes, moves, archiving and unarchiving. It is absent for created and deleted events.
- `changed` lists the fields that differ: `title`, `notes`, `status`, `assignee`, `list_id`, `rank`, `created_by`, `name`, `archived`, `meta`. The plugin does not compare the records itself.
- `assignee_id` and `before_assignee_id` are the ids the plugin owns on the new and old record, or empty. Assigning to the plugin is `before_assignee_id == ""` with `assignee_id != ""`. Reassigning away from it is the reverse. Both are empty in an event the plugin receives only because it subscribed.
- There is no separate event for assigning. It is an `item.updated` or `list.updated` with `assignee` in `changed`.
- A status change publishes `item.updated` and then `item.status_changed`, both with `status` in `changed`. A plugin receives only one of them: the first one it subscribed to, or `item.updated` when it gets the change because it owns the record. blanc starts a plugin at most once for a change.

blanc sends an event to the plugin that owns the assignee on the new record and to the one that owns it on the old record. It also sends an event whose name the plugin has subscribed to, whoever owns the record. Only the assignee of the record itself counts: a change to an item is not sent to the owner of the item's list. A plugin already receives the events of a list it owns. To follow the items in that list, it subscribes to the item events it needs, such as `item.created`, and ignores those whose `list_id` is not one of its lists. It can also read the items with the `blanc` command. Anything that wants every event, such as a notifier, is a [hook](/hooks).

A plugin is not told about its own changes. An event whose author is `plugin:NAME` is not sent to the plugin `NAME`. An event whose author is the assignee of the record after the change is not sent to the plugin that owns that assignee, because that is an agent editing its own item. An agent that hands its item to someone else is still told, with `before_assignee_id` set. Other plugins that subscribed to the event still receive it.

Events are delivered like hooks: after the change is saved, in the process that made the change, at most once, and never blocking the command. A plugin receives its events one at a time, in the order they happened. Each `event` call is bounded by the plugin's `timeout` (30s by default) and is killed with its whole process group, or its whole process tree on Windows, when the time runs out. Closing blanc waits for the events that are running or still queued. When blanc is interrupted, for example with Ctrl-C, the queued ones are skipped and logged.

### Checks

`check` asks a plugin whether a change may be saved. blanc runs it before it saves a change, for each plugin whose `describe` answer lists one of the change's event names under `check`. A check only answers the question and has no side effects. A plugin does its work in `run`, or in `event` after the save.

The input has the keys of the event payload, built from the change as it would be saved:

```json
{"event":"item.updated","time":"2026-03-04T05:06:07Z","author":"claude:abc",
 "item":{"id":12,"list_id":1,"title":"Write the report","status":"done", ...},
 "before":{"item":{"id":12,"list_id":1,"title":"Write the report","status":"in-progress", ...}},
 "changed":["status"],
 "assignee_id":"abc","before_assignee_id":"abc",
 "protocol_version":1}
```

- A new item or list has `id` `0`.
- `rank` is empty for `item.created` and `item.moved`, because blanc checks those changes before the store picks the rank. For a move, `before` keeps the old rank. The new rank is not known when the check runs.
- `assignee_id`, `before_assignee_id`, `before` and `changed` mean the same as in an event, and a status event carries `status`.
- A change is checked once, even when it publishes two events. A status change publishes `item.updated` and `item.status_changed`, so a plugin that lists either name is asked once, and `event` is `item.updated`. A change that publishes no event, such as archiving a list that is already archived, is not checked.
- A command that changes several items at once, such as `blanc item done 3 4 5`, checks each item's change on its own. If a plugin refuses one of them, blanc saves none of them and names the item that was refused.
- blanc checks a change before the store sees it. A change the store then rejects, such as a list name that is already taken, has been checked but is not saved.
- Lists that [retention](/concepts#retention) archives or deletes are not checked. The store archives and deletes every list that is due in one step, so there is no single change to ask about. The `list.archived` and `list.deleted` events still arrive, unless the store finishes the sweep after the command stops waiting for it (see [Retention](/concepts#retention)). To keep a list, turn its `auto_archive` or `auto_delete` switch off.

No output, or `{}`, accepts the change. `{"refuse":"Session abc has ended"}` refuses it: blanc saves nothing and shows the reason as `claude refused: Session abc has ended`. The reason is one line of text, and a `refuse` that is empty or longer than one line is invalid output. If the call fails, times out or prints invalid output, blanc logs a warning and saves the change, so a broken plugin cannot block edits. blanc tells the user that the change was saved without that plugin's check.

blanc asks all the plugins that check the change in parallel and collects every refusal. It asks about any record, whoever owns it. A change authored `plugin:NAME` is not checked with the plugin `NAME`. An agent's change to its own item is checked, because refusing such a change is one of the reasons to check.

Each call is bounded by the plugin's `check_timeout` (5 s by default), which includes describing the plugin when its answer is not cached. A plugin that is not described by then is not asked, because blanc does not yet know which events it checks.

A save that conflicts with another save reads the record again and checks the change again, which is safe because a check has no side effects. An accepted check does not promise the save, because another plugin can refuse the change or the store can fail. Two quick changes to the same item are both checked, and the second one is checked against the record that the first one saved.

A check runs only in the blanc process that makes the change, with the plugins in that user's config. A process without the plugin, such as one on another machine that uses the same D1 store, saves without asking. So a check binds only the processes that run the plugin, and the store itself does not enforce it.

### Identifying the caller

`identify` asks a plugin who runs the current `blanc` command, so that an agent does not have to pass `--author`. The plugin inherits the environment and working directory of the command and runs as a child of `blanc`, so it can look at its variables, files and ancestor processes.

```json
{"id":"abc"}
```

The answer records the change as `NAME:abc`. No output, or `{}`, means the caller is not one of the plugin's. An `id` follows the assignee rules, and an empty or longer one is invalid output.

blanc asks at most once per command, at its first change, and asks every plugin that declares `identify` in parallel. A command that only reads and the interactive view ask nobody. A call that fails or takes longer than 2 s claims nothing. When no plugin claims the caller, or more than one does, the change is recorded under the `user` name. blanc logs a warning for a failed or late call and for more than one claim.

Environment variables outlive the program that set them: a terminal started by an agent still carries them. A plugin that identifies a caller by a variable should also check that the process behind it is an ancestor of the command.

### Describing the plugin

`describe` is how a plugin says what it is. Every field is optional:

```json
{"protocol_version":1,"version":"0.3.1","subscribe":["list.updated","item.created"],"check":["item.updated"],"identify":true}
```

- `protocol_version` is the version of this protocol that the plugin implements, `1` when absent. A plugin that asks for a version blanc does not speak is not run: blanc logs it and `blanc config show` reports it.
- `version` is the plugin's own version, a free-form single line. blanc shows it in `blanc config show` and puts it in the log line of every call. It is for people, and blanc does not compare it with anything.
- `subscribe` lists the event names the plugin wants. Names are exact: wildcards such as `item.*` are not supported, and an unknown name is ignored. A plugin that exits `0` with no output, or does not know the verb, subscribes to nothing and receives only the events for records it owns.
- `check` lists the event names of the changes the plugin checks before they are saved (see [Checks](#checks)). Names are exact, and an unknown name is ignored, as in `subscribe`.
- `identify` is `true` when the plugin can name the caller of a command (see [Identifying the caller](#identifying-the-caller)).

The deadline is 2 s. blanc caches the answer in its state directory, keyed by the path, size and modification time of the plugin executable, and asks again only when the executable changes, so a command that changes an item does not pay for an extra process. A failed or late `describe` is logged and counts as an empty answer until the executable changes. It is not cached, so the next blanc process asks again. `blanc config show` lists the version, the subscriptions, the checked events and whether it identifies callers, for each registered plugin.

### Actions

`actions` is asked only of the plugin that owns the record's assignee, with its `menu_timeout` (5 s by default) as the deadline, which includes describing the plugin when its answer is not cached. If the plugin is still being described when that deadline passes, the listing fails with `not yet described`, and its `describe` keeps running, so the next listing uses the answer. A plugin that speaks another protocol version fails the listing with that reason. When the answer takes longer than 150 ms, the interactive view opens the menu with a "Loading…" row and fills it when the answer arrives, and closing the menu stops the call. An action whose `id`, `label` or `input.prompt` is empty or more than one line is dropped and logged. An `input` makes the front end ask for text first and pass it to `run`. `run` is asynchronous, so the front end keeps working. It is bounded by `timeout`. The first line of the `message` in the result is shown to the user as a notice, and a failure is shown as the first line of standard error, or as the timeout or exit status when the plugin wrote none. Actions from the plugin appear prefixed with its name.

## Authors

Every change has an *author*: a single-line label, at most 100 characters.

- The `blanc` command takes `--author NAME`, or `BLANC_AUTHOR` in the environment. The flag wins over the variable. Without either, it records the assignee that a plugin [identifies](#identifying-the-caller) as the caller, and otherwise the `user` name from the user config file, which is `user` when none is set.
- The interactive view always uses the `user` name from the config. Changes made by a person are therefore authored by that name, and never by an assignee or a plugin.
- An agent that no plugin identifies should pass its own identity as the author, which is the assignee value for its session, such as `--author claude:abc`.
- blanc starts every plugin with `BLANC_AUTHOR=plugin:NAME`, so the `blanc` commands a plugin runs are authored by the plugin.
- A list that [retention](/concepts#retention) archives or deletes is authored `blanc:retention`, whichever blanc process applied the settings. The name is reserved for this; don't use it as an author yourself.

The author is in the event, in the hook payload (`author`), and in the log. It is a label, not a credential: any process can claim any author.

## Metadata

Items and lists carry a `meta` map of string keys to string values, which is where a plugin keeps data that belongs to a record, such as the id of a session or the address of a pull request. A plugin prefixes its keys with its own name (`claude.session`), so keys of different plugins never clash. blanc does not enforce the prefix. A key is 1 to 64 characters of lowercase letters, digits, `.`, `_` and `-`, starting with a letter or digit. A value is a single line of at most 1024 characters, and a record has at most 32 keys. Users can read and edit every key in the inspector of the interactive view.

A plugin changes metadata with the `blanc` command: `blanc item edit 12 --meta claude.session=abc`, and `--unset-meta claude.session` to remove a key. Each key is set or removed on its own, so two writers that change different keys do not overwrite each other.

## The environment of a call

Besides the environment blanc itself had, a plugin is started with:

- `BLANC_AUTHOR=plugin:NAME`.
- The settings in effect for this process, as `BLANC_*` variables (the backend, and its options), so a `blanc` command the plugin runs uses the same store, even if the parent was started with `--backend d1`. This includes a store token, for example the one of the D1 backend, so the variables are visible to anything running as the same user. A plugin is a program the user registered in their own config, and blanc exports only the settings the child `blanc` needs. The `path` option is exported as an absolute path, because a relative one would be read from wherever the plugin runs. An option whose name is not lowercase letters, digits and `_` cannot be named in a variable: it is not exported, blanc logs a warning, and it reaches a child `blanc` only from the config file.
- `BLANC_IN_HOOK=1`, so that a `blanc` command started by a plugin does not run hooks again or apply the [retention](/concepts#retention) settings.
- `BLANC_BIN`, the path of the running `blanc` executable.

## Example

A plugin that lists two fixed assignees and prints each assignment, in shell:

```sh
#!/bin/sh
case "$1" in
suggest)
  echo '{"suggestions":[{"id":"build","label":"Build bot"},{"id":"docs"}]}'
  ;;
event)
  jq -r 'select(.assignee_id != "" and ((.event | endswith(".created")) or (.changed | index("assignee"))))
    | "assigned to \(.assignee_id): \(.item.title // .list.name)"' >&2
  ;;
esac
```

Saved as `blanc-plugin-ci` on `PATH` and enabled with `plugins = ["ci"]`, it adds `ci:build` and `ci:docs` to the assignee menu and logs a line when an item or list is assigned to either.
