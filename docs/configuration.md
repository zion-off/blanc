---
title: Configuration
summary: Config files, precedence, themes, colors, keys and views.
section: customizing
order: 0
---

# Configuration

blanc works without any configuration. Settings come from four places. When the same setting appears in more than one, the first in this list wins:

1. Command-line flags
2. `BLANC_*` environment variables
3. The project file, `.blanc/config.toml`, found by walking up from the current directory
4. The user file, `~/.config/blanc/config.toml` (`$XDG_CONFIG_HOME/blanc/config.toml`)

`blanc config show` prints the resolved result, the files that were read, each plugin with its version and subscriptions, and warnings about anything that was ignored. It does not open the store.

## An example

```toml
user = "zion"
backend = "sqlite"
log_level = "info"
theme = "auto"
corners = "square"
plugins = ["claude"]

[store.sqlite]
path = "~/notes/blanc.db"

[keys]
move-down = ["j", "down", "ctrl+n"]

[view.default]
lists = "all"

[[hook]]
event = "item.status_changed"
status = "done"
run = "notify-send 'Done' \"$BLANC_ITEM_TITLE\""
timeout = "5s"

[plugin.claude]
timeout = "1m"
```

## Settings

| Key | Values | Environment |
| --- | --- | --- |
| `user` | Your name, recorded as the author of the changes you make and shown wherever an author is. The default is `user`. The interactive view always uses it, and so does a command without `--author` or `BLANC_AUTHOR` whose caller no plugin identifies. Only the user file can set it. | |
| `backend` | Backend name. The default is `sqlite`. | `BLANC_BACKEND` |
| `log_level` | `debug`, `info`, `warn` or `error`. The default is `info`. | `BLANC_LOG_LEVEL` |
| `log_file` | Log file path. A leading `~/` is your home directory. The default is `~/.local/state/blanc/blanc.log`. | `BLANC_LOG_FILE` |
| `theme` | `auto`, `light` or `dark`. | `BLANC_THEME` |
| `corners` | `square` or `rounded`, for chips, buttons, dialogs and the new list field. Rounded dialogs use the curved box-drawing characters. | `BLANC_CORNERS` |
| `plugins` | The plugins to run, by name, such as `["claude"]`. Only the user file can set it. See [Plugins](#plugins). | |

## Project files

A project file lets a repository carry its own settings, for example a different database for one project. It is read after the user file, so it wins over it.

A project file may set the backend, the options of the built-in SQLite store, keys, colors, the `[activity]` table and views. It cannot define hooks, `log_file` or `user`, it cannot enable plugins or set their command, and its `backend` must be a bare name without a path separator. It cannot configure any other backend: a `[store.NAME]` table for a backend that is not built in is ignored, so a repository cannot change the address, options or program you configured for an external backend. A file that arrives with a repository must not be able to run its own programs or rewrite your settings for an external backend, so those settings are ignored with a warning on standard error.

A project file can still select any backend whose program is found on `PATH`, including one you have not configured. `BLANC_STORE_*` variables and `--store-opt` flags go to whichever backend is selected, including one a project file selects, so keep a secret meant for one backend in that backend's `[store.NAME]` table in the user file.

## Store options

`[store.NAME]` holds options for the backend called NAME. For SQLite, `path` is the database file; a relative path is relative to the directory blanc runs in. For every backend, a leading `~/` in `path` is your home directory. Options can also come from `BLANC_STORE_KEY` or `--store-opt KEY=VALUE`. Options whose name contains `password`, `secret`, `token` or `key` are masked by `blanc config show`.

A backend that is not built in runs as an external program. Three options are read by blanc itself and are not passed on:

| Option | Meaning |
| --- | --- |
| `command` | The program to run, with arguments. The default is `blanc-store-NAME` found on `PATH`. |
| `request_timeout` | How long one request may take, such as `10s`. The default is `30s`; `0` disables the limit. |
| `max_restarts` | How many times a crashed program is restarted before blanc gives up. The default is `5`; `0` disables restarts. |

See [Data stores](/data-stores).

## Keys

The `[keys]` table rebinds actions of the interactive view. Each key is an action name from `blanc keys`, and the value is a key or a list of keys:

```toml
[keys]
move-down = ["j", "down", "ctrl+n"]
```

An entry for an action that is not in `blanc keys` is ignored with a warning on standard error that names the file and the key.

## Colors

`[colors.dark]` and `[colors.light]` override the colors of the two palettes. Each key is a token and each value is a color such as `#2f6fdd`, `#fff` or `#ffffff80` (with transparency). Terminals have no transparency, so translucent colors are blended with the background. An unknown token or a bad color is an error that names the file and the key.

| Token | Used for |
| --- | --- |
| `bg` | Window background |
| `card` | Card background, and the lit `Inspector` button on a light theme |
| `line` | Hairlines and dividers |
| `text` | Primary text |
| `dim` | Secondary text |
| `faint` | Disabled text |
| `accent` | Selection fill in menus and dialogs, the focus ring, the solid tab, and the selected item on 16-color terminals |
| `accent_text` | Links, quiet buttons and the controls that add things |
| `hover` | Fill of a hovered row, item or chip |
| `fill` | Fill of items, dialog fields and buttons, and of the lit `Inspector` button on a dark theme or when you set it |
| `sel_inactive` | Fill of notices, and of the selected item or a menu where the usual shade would not show on the card |
| `overlay` | Surface of dialogs, popovers and item details |
| `open` | Statuses in the open category, such as To do |
| `prog` | Statuses in the active category, such as In progress |
| `review` | The `in-review` status, whatever its category |
| `blocked` | The `blocked` status |
| `closed` | Statuses in the closed category, such as Done |
| `live` | The time since the last update on the card of a list that changed recently |
| `light_archive` | The red light of a card header, which archives the list |
| `light_hide` | The yellow light of a card header, which hides the card |
| `light_maximize` | The green light of a card header, which maximizes the card |

## Activity

The footer of each card shows how long ago the list last changed, as `Updated 3m ago`. A change to the list or to any of its items counts, and so does deleting an item. A list that changed within the last 30 minutes is live: its time is drawn in the `live` color, which is yellow on a dark theme and rust on a light one by default, and it fades to the dim color and back every two seconds, so you can see at a glance which lists agents are working on.

```toml
[activity]
show = true
live_within = "30m"
fade = true
auto_hide_after_days = 1
```

| Key | Meaning |
| --- | --- |
| `show` | `true` or `false`. The default is `true`. `false` removes the time from the cards. |
| `live_within` | How recent a change must be for the list to be live, such as `2m` or `1h`. The default is `30m`. `0s` highlights nothing. |
| `fade` | `true` or `false`. The default is `true`. `false` keeps a live list in the live color without the fade. |
| `auto_hide_after_days` | How many days a list may go without changes before its card hides itself. The default is `1`. `0` hides nothing. See [Auto-hide](/interactive-view#auto-hide). |

Change the color with `live` in `[colors.dark]` and `[colors.light]`. A project file can set `[activity]` too, `auto_hide_after_days` included. The time is left out when the card is too narrow for it, and while the card is filtered.

## Auto-scroll

A card can scroll past the finished items at the top of its list, and select the first unfinished one.

```toml
[auto_scroll]
when = "follow"
statuses = ["done", "cancelled", "in-review"]
```

| Key | Meaning |
| --- | --- |
| `when` | `open`, `follow` or `off`. The default is `open`, which scrolls each card once, when it is first shown. `follow` also scrolls again as items are finished. `off` leaves cards at the top. |
| `statuses` | The keys of the statuses to scroll past, including [custom statuses](/concepts). The default is every status in the closed category. A list you set replaces the default, and `[]` skips nothing. |

A project file can set `[auto_scroll]` too. See [Auto-scroll](/interactive-view#auto-scroll).

## Views

`[view.NAME]` defines a named view for `blanc --view NAME`. `lists` is `"all"` or a list of list names, and the optional `maximized` names the list whose card starts maximized. The view called `default` is opened by a bare `blanc`. Views are read from the user file and from project files. See [Interactive view](/interactive-view#views).

## Hooks

`[[hook]]` entries run commands when events happen. They are only read from the user file. See [Hooks](/hooks).

## Plugins

`plugins` lists the plugins to run. A plugin is a program that owns a namespace of assignees, such as `claude:abc`. blanc offers its assignees when you assign work, sends it the changes to the items and lists assigned to them, and adds its actions to the menus of those items and lists. The plugin can also refuse a change before blanc saves it.

`[plugin.NAME]` takes four keys:

| Key | Meaning |
| --- | --- |
| `command` | The name or path of the program, without arguments. The default is `blanc-plugin-NAME` found on `PATH`. |
| `timeout` | How long an event or running an action may take, such as `1m`. The default is `30s`. |
| `menu_timeout` | How long the plugin may take to fill the assignee menu or to list its actions, such as `2s`. The default is `5s`; `0s` means the default. |
| `check_timeout` | How long the plugin may take to check a change before blanc saves it, such as `2s`. The default is `5s`; `0s` means the default. |

Any other key is an error that names the file and the key. A plugin reads its own settings from its own configuration. Plugins are only read from the user file. See [Plugins](/plugins).

## Files

| File | Purpose |
| --- | --- |
| `$XDG_CONFIG_HOME/blanc/config.toml` | User configuration |
| `.blanc/config.toml` | Project configuration |
| `$XDG_DATA_HOME/blanc/blanc.db` | The SQLite database |
| `$XDG_STATE_HOME/blanc/blanc.log` | Log |
| `$XDG_STATE_HOME/blanc/tui.json` | What the interactive view remembers, such as whether you were on the board, whether the inspector is open, its width, and the lists whose auto-hide is off. blanc writes it, so changes belong in the config file |
| `$XDG_STATE_HOME/blanc/plugins.json` | What each plugin answered to `describe`, kept until its program changes |
