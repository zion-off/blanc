---
title: Command line
summary: Every command and option, for scripts and quick edits.
section: using-blanc
order: 2
---

# Command line

`blanc COMMAND [ARGUMENT]...` does one job and exits. `blanc --help` lists every command, and `blanc help COMMAND` shows one. The same text is in the man page, `man blanc`.

Options may be given before or after the operands. Use `--` to end option parsing.

## Output

- On a terminal, tables are aligned in columns with upper-case headers.
- When standard output is not a terminal, tables are tab-separated, have no header and keep a stable column order.
- When piped, `item show`, `config show` and `retention` print one `name<TAB>value` line per field. A backslash, tab, carriage return or newline in a value is written as `\\`, `\t`, `\r` or `\n`.
- Commands that print data accept `--json`, with snake_case keys and RFC 3339 timestamps.
- Commands that change data print a one-line confirmation on a terminal and nothing when piped. `add` commands are the exception: when piped they print the new id (or key) on its own line.

## Exit status

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | Failure: something was not found, already exists or is in use, or the store could not be used |
| 2 | Usage error: unknown command or option, missing argument, invalid value, or a confirmation or an action's input was needed but standard input is not a terminal |
| 3 | Refused: a plugin refused the change, and nothing was saved |
| 130 | Cancelled with Ctrl+C, or a confirmation was declined |

## Lists

| Command | Description |
| --- | --- |
| `list ls` | Show the lists with the number of open, active and closed items. Archived lists are left out; `--archived` shows only them, and `--all` shows both, with a column that says whether each list is archived. With `--json`, each list also has `auto_archive`, `auto_delete`, `archived_at` (when it was archived, or `null`) and `activity_at` (its last activity). |
| `list add NAME` | Create a list. `-a, --assignee USER` assigns it. |
| `list edit LIST` | Rename (`--name`), reassign (`-a`), switch retention (`--auto-archive on\|off`, `--auto-delete on\|off`) or change the metadata (`--meta KEY=VALUE`, `--unset-meta KEY`) of a list. An empty assignee clears it. See [Retention](#retention). |
| `list archive LIST` | Hide a list from `list ls` and from the interactive view. Its items stay and it can still be addressed by name or id. [Retention](#retention) deletes it once it has stayed archived long enough, unless its `--auto-delete` switch is off. |
| `list unarchive LIST` | Bring an archived list back. This counts as activity, so the list gets the whole idle period again. |
| `list rm LIST` | Delete a list and all its items. `-y, --yes` skips the confirmation, which is required when standard input is not a terminal. |
| `list actions LIST` | List the actions a plugin offers on the list. See [Plugin actions](#plugin-actions). |
| `list run LIST ACTION` | Run a plugin action on the list. |

## Items

| Command | Description |
| --- | --- |
| `item ls LIST` | Show the items of a list in order. |
| `item add LIST [TITLE\|-]` | Add an item at the bottom. |
| `item show ID` | Show one item with its notes. |
| `item edit ID` | Change the title, notes, status, assignee, creator or metadata. |
| `item done ID...` | Set items to done. Items that are already done are reported and left alone. |
| `item reopen ID...` | Set finished items (any status in the closed category) back to todo. Items that are already open are reported and left alone. |
| `item set-status ID STATUS` | Set the status of an item. |
| `item mv ID` | Move an item inside its list, or to another list. |
| `item rm ID...` | Delete items. A repeated id counts once. |
| `item actions ID` | List the actions a plugin offers on the item. See [Plugin actions](#plugin-actions). |
| `item run ID ACTION` | Run a plugin action on the item. |

`item done`, `item reopen` and `item rm` change all their items together or none of them. If an id names no item, or one item cannot be changed, nothing changes and the error names the item.

### `item ls`

| Option | Description |
| --- | --- |
| `-s, --status KEY` | Only items with this status. Repeat it or use a comma-separated list. |
| `-a, --assignee USER` | Only items assigned to USER. |
| `-S, --search TEXT` | Only items whose title or notes contain TEXT, ignoring case. It combines with the other filters. |

### `item add`

With `-` as the title, or with no title when standard input is not a terminal, one item is added for each non-empty line read from standard input, in order. The lines are added together or not at all: if one cannot be added, nothing is added and the error names the line, as in `title 3 of 20: ...`.

| Option | Description |
| --- | --- |
| `-n, --notes TEXT` | Notes. |
| `-s, --status KEY` | Initial status. The default is `todo`. |
| `-a, --assignee USER` | Assign the item. |
| `--meta KEY=VALUE` | Set a metadata key. May be repeated. |
| `--top` | Place at the top of the list. |
| `--before ID`, `--after ID` | Place relative to another item. |

### `item edit`

Only the options that are given change anything.

| Option | Description |
| --- | --- |
| `--title TITLE` | New title. |
| `-n, --notes TEXT` | New notes. An empty value clears them. |
| `-s, --status KEY` | New status. |
| `-a, --assignee USER` | New assignee. An empty value clears it. |
| `--created-by NAME` | Record NAME as the creator of the item. An empty value is refused. The author of the command is recorded as the last author. |
| `--meta KEY=VALUE` | Set a metadata key. May be repeated. Keys that are not named stay as they are. |
| `--unset-meta KEY` | Remove a metadata key. May be repeated. |

### `item mv`

Without `--list`, exactly one of `--top`, `--bottom`, `--before` or `--after` is required. With `--list`, the item goes to the bottom of the target list unless a placement is given.

| Option | Description |
| --- | --- |
| `--list LIST` | Move the item to LIST. A placement anchor must belong to LIST. |
| `--top`, `--bottom` | Move to the top or the bottom. |
| `--before ID`, `--after ID` | Move next to item ID. |

## Plugin actions

`item actions ID` and `list actions LIST` list the actions that the plugin owning the assignee of the item or list offers, one per line with its id and label. With `--json` they print an array of actions, each with `source`, `id`, `label` and, for an action that asks for input, `input` with `prompt` and `default`. When there are no actions, because the plugin offers none or no plugin owns the assignee, they succeed. With `--json` they print `[]`. Without it, they say so on standard error when the output is a terminal, as in `no actions for item 12`, and print nothing otherwise. When the plugin is not ready to answer, because it has not described itself within its `menu_timeout` or speaks another protocol version, they fail with the reason.

`item run ID ACTION` and `list run LIST ACTION` run the action whose id is ACTION and print the message it returns, or `{"message": …}` with `--json`. When the action returns no message, they say `ran "Open session"` on a terminal and print nothing otherwise. The plugin runs the action straight away and fails an id it does not know, with exit status 1. On a terminal without `--input`, blanc asks the plugin for its actions first, so it can ask you for the input the action wants; an unknown id then fails before anything runs.

| Option | Description |
| --- | --- |
| `--input TEXT` | Answer the action's prompt with TEXT. Without it, an action that asks for input asks on the terminal with the plugin's prompt, and an empty answer takes the default. Without a terminal on standard input, pass `--input` to an action that asks for input. The plugin decides whether an action uses it. |

While the plugin works, each progress report it prints appears on standard error as one line that starts with the plugin's name, such as `claude: Looking up session abc`. Listing is bounded by the plugin's `menu_timeout`, and running by its `timeout`. A failed action exits with status 1 and shows the plugin's error. Ctrl+C stops the plugin and exits with status 130.

## Plugin checks

A plugin can check a change before blanc saves it (see [Checks](/plugin-protocol#checks)). A command that changes data then waits for the check, and each progress report the plugin prints appears on standard error, such as `claude: Looking up session abc`.

If a plugin refuses the change, the command saves nothing, prints one line per refusal on standard error, such as `blanc: claude refused: Session abc has ended`, and exits with status 3. With `--json`, the refusal is printed as text on standard error, like every error. A command that takes several ids, such as `item done`, saves none of them when one is refused, and stops checking the others. It names the refused item, as in `blanc: item 12: claude refused: Session abc has ended`, and exits with status 3.

If a check fails or times out, the command saves the change, prints its usual output, and warns on standard error: `blanc: saved without claude's check: timed out after 5s`.

## Statuses

| Command | Description |
| --- | --- |
| `status ls` | Show the built-in and custom statuses. |
| `status add KEY` | Add a custom status. `--name NAME` sets the display name, `-c, --category open\|active\|closed` its category (default `open`). |
| `status rm KEY` | Remove a custom status that no item uses. |

## Retention

blanc archives a list after a number of days without activity and deletes it after a number of days more in the archive. See [Retention](/concepts#retention) for how it works.

| Command | Description |
| --- | --- |
| `retention` | Show the settings. A setting that was never changed shows its default, 7 and 30 days, marked `(default)`; `off` means the rule is turned off. With `--json`: `archive_after` and `delete_after`, each with `days` (`0` when off) and `default`. |
| `retention set` | Change the settings for everyone using the store. `--archive-after DAYS` archives a list after DAYS without activity, and `--delete-after DAYS` deletes an archived list after DAYS in the archive. `0` turns a rule off. Only the options you give change anything. |

`retention set`, `list edit` and `list unarchive` don't apply the settings themselves, so they never archive or delete a list with the settings or switches they are changing. Every other command that opens the store may.

## Watching

`blanc watch [LIST]` prints changes as they happen, one per line, until interrupted. The columns are entity, operation, list id and reference. Without LIST, every list is watched. Changes made by other processes, including the interactive view, are included. With `--json` it prints one JSON object per line. An item moved to another list is one change, listed under its new list; with `--json` it also has `previous_list_id`, the list it left. If the store stops sending changes, it says so on standard error and exits with status 1. While it runs, it also applies the [retention](#retention) settings every hour.

## Plugins

| Command | Description |
| --- | --- |
| `plugins` | List the plugins published in the releases of the blanc repository on GitHub, and those installed from other repositories, with the installed version, the latest release for your system, whether the plugin is enabled and where it came from. The columns are name, installed, latest, enabled, status and source. |
| `plugins install NAME[@VERSION]...` | Install the latest release of each plugin as `blanc-plugin-NAME` in `PREFIX/bin`, then enable it. `NAME` and `NAME@latest` leave a plugin alone that is already at its latest release. `NAME@VERSION`, such as `claude@0.1.0` or `claude@v0.1.0`, always installs exactly that release, which also downgrades. A GitHub path such as `owner/repo` or `owner/repo/folder` installs from another repository. |
| `plugins update [NAME]...` | Reinstall the installed plugins from their latest release, from the repository each came from. Without a name, every installed plugin. A plugin is always replaced, even when it is already at the latest release or is a newer or local build. It does not enable or disable anything. |
| `plugins enable NAME...` | Add each plugin to `plugins` in your user configuration file, creating the file if needed. Only that line changes, and comments elsewhere are kept. |
| `plugins disable NAME...` | Remove each plugin from `plugins`. The program stays installed. |

`install` takes these options besides `--prefix` and `--json`:

| Option | Description |
| --- | --- |
| `--no-enable` | Install without adding the plugin to `plugins`. |
| `--replace` | Replace a plugin that was installed from another source, or whose source is not recorded. |
| `-y, --yes` | Do not ask before installing from another repository. Without a terminal on standard input this option is required. |

`--prefix DIR` chooses where the programs are, `DIR/bin`. The default is `$BLANC_PREFIX`, then `~/.local`. Every download is checked against the checksums published with its release before anything is written. An unknown name or version stops the command before anything is installed. `enable` and `disable` edit only the `plugins` line of the user configuration file. When that line cannot be edited safely, for example because the list holds a comment, the command changes nothing and says to edit it by hand. See [Plugins](/plugins).

## Updating blanc

| Command | Description |
| --- | --- |
| `update` | Update blanc to the latest release. It fetches `install.sh` from the blanc repository and runs it for the install prefix of the running blanc, which is the directory above its `bin` directory. That updates blanc, its store tools and its man page, like running the install script again. A release that is already installed is reported and left alone. Plugins are not touched; use `plugins update`. It fails when blanc is not in a `bin` directory, or when Homebrew or Nix manages it, because those tools must update their own files. A configuration file that cannot be read does not stop the update, and logging to the log file is off for that run. The address of `install.sh` must be an `https` address, or an `http` address on this machine, and a redirect from `https` to `http` is refused. |

| Option | Description |
| --- | --- |
| `--release VERSION` | Install this release instead of the latest, which also downgrades. |

## Settings

| Command | Description |
| --- | --- |
| `config show` | Print the resolved configuration without opening the store. Each plugin is listed with its path, timeout, menu timeout, check timeout, version, subscriptions and the events it checks, or the reason it cannot run. Values of store options whose name contains password, secret, token or key are masked, and hook commands are not printed. |
| `keys` | List every action of the interactive view with its effective keys. |

## Options for every command

| Option | Description |
| --- | --- |
| `--author NAME` | Record the changes of this command as made by NAME. The default is the caller that a [plugin identifies](/plugin-protocol#identifying-the-caller), and otherwise your `user` name from the config file, or `user` when there is none. The interactive view always records your user name. |
| `--backend NAME` | Data store backend. The default is `sqlite`. |
| `--store-opt KEY=VALUE` | Backend option. May be repeated. |
| `--log-level LEVEL` | `debug`, `info`, `warn` or `error`. |
| `-v, --verbose` | Mirror debug logs to standard error. |
| `-q, --quiet` | Do not print confirmations. |
| `--json` | Print JSON, for commands that print data. Given before the command, it applies to the command. |
| `-h, --help` | Print the usage of the command. |
| `--version` | Print the version. |

Flags win over environment variables, which win over the config file.

## Environment

| Variable | Meaning |
| --- | --- |
| `BLANC_AUTHOR` | Author recorded for the changes a command makes. The default is the caller a plugin identifies, or your `user` name. `--author` wins. |
| `BLANC_BACKEND` | Backend name. The default is `sqlite`. |
| `BLANC_STORE_KEY` | Option passed to the backend, with the key in lower case. For SQLite, `BLANC_STORE_PATH` sets the database file. |
| `BLANC_LOG_LEVEL` | `debug`, `info`, `warn` or `error`. The default is `info`. |
| `BLANC_LOG_FILE` | Log file. |
| `BLANC_THEME` | `auto`, `light` or `dark`. |
| `BLANC_CORNERS` | `rounded` or `square`. |
| `BLANC_PREFIX` | Where `plugins` installs programs: the `bin` directory under it. The default is `~/.local`. `--prefix` wins. |
| `BLANC_INSTALL_URL` | Where `update` fetches `install.sh` from, over `https` or over `http` on this machine. The default is `https://raw.githubusercontent.com/zion-off/blanc/main/install.sh`. |
| `BLANC_API_URL` | GitHub API address that `plugins` reads releases from. The default is `https://api.github.com`. |
| `GITHUB_TOKEN` | Sent to the GitHub API by `plugins` to raise its rate limit and to read private repositories. Without it, `plugins` uses the token of the `gh` CLI when `gh` is installed and signed in. It is not sent to any address outside the GitHub API. |
| `NO_COLOR` | Disable color. Color is also off when `TERM` is dumb or the output is not a terminal. |

## Examples

```sh
blanc list add Work
blanc item add Work "Write the report" --status in-progress
printf 'one\ntwo\n' | blanc item add Work -

blanc item ls Work --status todo --json | jq '.[].title'
blanc item ls Work --search report

blanc item mv 12 --top
blanc item mv 12 --list Home
blanc item done 12
blanc item actions 12
blanc item run 12 send --input "Please review"
blanc watch Work

blanc retention set --archive-after 14 --delete-after 0
blanc list edit Work --auto-archive off

blanc plugins
blanc plugins install claude
blanc plugins update
blanc update
blanc plugins disable claude

blanc --store-opt path=/tmp/test.db list ls
```
