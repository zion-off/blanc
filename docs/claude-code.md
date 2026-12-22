---
title: Claude Code
summary: Assign items and lists to running Claude Code sessions, or to a new one.
section: plugins
order: 0
---

# Claude Code

The Claude Code [plugin](/plugins) assigns items and lists to the Claude Code sessions running on your machine. A session that an item is assigned to receives the item as a message, and receives every later change to the item that it did not make itself. Assigning to `claude:new` starts a new session that begins with the item as its first prompt.

## Install

Install the plugin. This also adds `claude` to `plugins` in your user configuration file:

```sh
blanc plugins install claude
```

Run `blanc plugins update` to get a newer release, and `blanc plugins disable claude` to stop using the plugin. To build the plugin from source instead, run `make -C plugins/claude-code install` in a checkout of the blanc repository, then run `blanc plugins enable claude`.

The plugin only reaches sessions on the machine where blanc runs.

## Assign work to a session

Open the assignee menu with `A` on an item or `@` on a list. The menu shows each running session by name, with its status and working directory beside the name, and a `New Claude` entry. The plugin reads the sessions from the registry that Claude Code keeps in `~/.claude/sessions`, or in `$CLAUDE_CONFIG_DIR/sessions` when that variable is set. A session that has exited is not listed.

Assigning to a session writes a message to it. The session shows the message as `Message from @blanc` and reads it like a prompt. A busy session reads the message after its current step. A session that is waiting for you to answer a permission dialog reads it after you answer, and the message never answers the dialog.

A `blanc` command that a session runs is recorded as `claude:SESSION-ID` without `--author`, from the session's first command. blanc does not send a session the changes that carry its own identity. It sends the session every other change, including yours.

The plugin recognizes a session by `CLAUDE_CODE_SESSION_ID` and `CLAUDE_PID`. It accepts them only when that process is an ancestor of the command and its file in the session registry names the same session. A terminal that a session started, and that has since detached from it, still carries the variables, and its commands are recorded under your user name. Commands that you type with `!` in a session are recorded as the session.

## Start a new session

Assign an item or list to `claude:new` and the plugin starts a session in the working directory of the list. That directory is the `claude.cwd` metadata of the list, or of the list that holds the item:

```sh
blanc list edit Work --meta claude.cwd=~/workspace/app
```

If the list has no `claude.cwd`, the plugin uses `session.default_cwd` from its configuration. If neither is set, the plugin starts nothing, leaves the assignee unchanged and records the reason in `claude.delivery`. When the session has started, blanc replaces `claude:new` with `claude:SESSION-ID`.

In tmux the assignment is the first prompt of the new session. A background session receives it as a message instead.

## What a session is told

The plugin sends a message when an assigned item or list changes in one of these ways.

| Change | The message contains |
| --- | --- |
| It is assigned to the session. | The title, status and notes, and how to report changes. |
| It changes while assigned. | Each changed field with its old and new value, and who made the change. A move within a list says only that the position changed. |
| It is assigned to someone else. | That it is no longer assigned, and who took it over. |
| It is deleted. | That it was deleted, and by whom. |

The plugin sends no message about the items inside an assigned list. A session that holds a list reads its items with `blanc item ls`.

## Actions

Press `p` on an item or `P` on a list that is assigned to a session to open the actions menu.

`claude: Send message` asks for text and writes it to the session.

`claude: Open session` switches to the tmux pane of the session. If the session has exited, the action resumes it in a new window, in the directory where it ran. The plugin takes that directory from the session registry or, if the registry no longer lists the session, from the transcript of the session in `projects` of the Claude Code configuration directory. If there is no transcript, or its directory no longer exists, the plugin uses the directory configured for the record.

## Delivery status

The plugin keeps the result of its last message in the `claude.delivery` metadata of the item or list, which the inspector shows.

| Value | Meaning |
| --- | --- |
| `written` | The message reached the inbox of the session. |
| `written, the session is busy…` | The message reached the inbox, and the session reads it after its current step. |
| `failed: no such session` | No session known to Claude Code has this id. |
| `failed: the session is not running` | The session has exited. |
| `failed: …` | Another reason, such as a missing working directory. The log has the details. |

`written` is the strongest result the plugin can report, because Claude Code does not confirm that it read a message. A session in bypass-permissions mode holds a message from another program until you accept it in a dialog. A session that is configured with `crossSessionInbound` set to `refuse` discards the message without any sign. The registry does not show which sessions behave this way.

## Configuration

The plugin reads `config.toml` from `~/.config/blanc/plugins/claude-code/`, or from `$XDG_CONFIG_HOME/blanc/plugins/claude-code/`. Every key is optional. An unknown key stops the plugin with a message that names the key.

```toml
[terminal]
use = "tmux"
fallback = "background"

[terminals.tmux]
session = ""
bin = "tmux"
args = []

[session]
claude_command = "claude"
claude_args = []
default_cwd = ""
config_dir = ""

[message]
from_name = "blanc"
max_notes = 20000
```

| Key | Meaning |
| --- | --- |
| `terminal.use` | Where a new session opens, either `tmux` or `background`. |
| `terminal.fallback` | The terminal to use when the first is unavailable, for example outside tmux. An empty value means none. |
| `terminals.tmux.session` | The tmux session that receives the new window. The default is the session that blanc runs in. |
| `terminals.tmux.args` | Arguments that precede every tmux command, such as `["-L", "name"]` to use another tmux server. |
| `session.claude_command`, `session.claude_args` | The program that starts a session, and its arguments, such as `["--permission-mode", "plan"]`. |
| `session.default_cwd` | The working directory of a new session when the list has no `claude.cwd`. |
| `session.config_dir` | The Claude Code configuration directory. The default is `CLAUDE_CONFIG_DIR`, then `~/.claude`. |
| `message.from_name` | The name that a session shows after `Message from @`. |
| `message.max_notes` | The largest number of characters of notes that a message contains. |

A background session runs with `claude --bg` and has no window, so `Open session` cannot switch to it.

### Message templates

Each message is a Go `text/template` that is built into the plugin. The templates are `assigned`, `changed`, `unassigned` and `deleted`, and the first prompt of a new session uses `assigned`. To change one, create a file with the same name and the suffix `.tmpl` in a `templates` directory next to `config.toml`.

A template can use these fields: `Kind` (`item` or `list`), `ID`, `Title`, `Status`, `Notes`, `Author` (the identity of the session), `ChangedBy`, `NewAssignee` and `Changes`. Each entry of `Changes` has `Field`, `Before`, `After` and `Shown`. This is the built-in `deleted` template:

```text
{{.Kind}} {{.ID}} ("{{.Title}}") was deleted by {{.ChangedBy}}.
```

## Logs

blanc logs what the plugin writes to its standard error. Each message that the plugin sends has one line with the message id, the session, the status of the session, its Claude Code version and the size of the message. Each failure has a line with the reason.

## Versions

Claude Code does not document how another program sends a message to a session. Delivery was checked against Claude Code 2.1.352 and 2.1.353 on Linux. After you upgrade Claude Code, assign an item to a new session and check that the message arrives.
