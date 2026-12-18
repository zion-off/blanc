# blanc

A to-do list manager with a mouse-and-Vim terminal UI and a scriptable CLI, both built on the same core.

```
blanc                 open the interactive view
blanc list add Work   use the CLI
```

## Install

```
make install          # ~/.local/bin/blanc, blanc-store-sqlite and man page; PREFIX=/usr/local to change
man blanc
```

## Concepts

- **Lists** are independent to-do lists. Each has a unique name (case-insensitive, not only digits) and an optional assignee. Anywhere a command takes `LIST`, an id or a name works.
- **Items** belong to one list and have a title, notes, a status and an optional assignee. Order is stored as a fractional index, so moving an item rewrites only that item.
- **Statuses** are built in (`todo`, `in-progress`, `blocked`, `done`, `cancelled`) and can be extended with `blanc status add KEY --category open|active|closed`. The category decides what counts as finished.

## CLI

`blanc --help` lists every command. Output is aligned columns on a terminal and tab-separated when piped. `--json` is available on every command that prints data. `item add LIST -` reads one title per line from stdin. `blanc watch [LIST]` streams changes, one per line. `blanc item mv ID --list LIST` moves an item to another list, and `blanc item ls LIST -S TEXT` searches titles and notes.

Exit status: 0 success, 1 failure, 2 usage error, 130 cancelled.

## Interactive view

Each list is a card in a grid. The lists bar at the top has one chip per list with its done/total count; click a chip to show or hide that list, `＋ New list` adds one, the `Archived (N)` chip opens the archived lists, and Show all / Hide all act on every list. `z` maximizes the focused card, which then fills the screen with an inspector pane for the selected item; `Esc` or `z` restores the grid.

```
blanc                          all lists, or view.default if configured
blanc -l Work,Home             only these lists
blanc --max Work               start with Work maximized
blanc --view work              a named view from the config
```

Mouse: click, double-click to edit, hover highlights, wheel scroll, drag an item to reorder it (the card scrolls when dragging at its edge), drag an item onto another card to move it there, drag a card header to reorder cards, click a status to change it. Keys: `h`/`l` previous and next card, `1`-`9` jump to a card, `j`/`k` select an item, `x` toggle done, `s` status, `a`/`o`/`O` add, `e` edit, `N` multi-line notes, `J`/`K` reorder, `m` move to another list, `/` search the card, `c` hide a card and `u` undo, `v` choose lists, `H`/`L` move the card, `n` new list, `r` rename, `@` assign the list, `X` delete the list, `?` help. Counts and sequences work (`5j`, `gg`, `dd`). `blanc keys` lists every action with its effective keys.

The view updates live when another process (a script, another terminal) changes the data. It listens only to the lists on screen and does not poll. Two terminals can run different views at once; focus, selection and maximize state belong to each terminal. The terminal title shows the view.

## Configuration

Precedence: flags, then `BLANC_*` environment variables, then `.blanc/config.toml` found by walking up from the current directory, then `~/.config/blanc/config.toml`. `blanc config show` prints the resolved result.

```toml
backend = "sqlite"
log_level = "info"
theme = "auto"
corners = "square"

[view.default]
lists = "all"

[view.work]
lists = ["Work", "Home"]
maximized = "Work"

[colors.dark]
accent = "#2f6fdd"

[store.sqlite]
path = "~/notes/blanc.db"

[keys]
toggle-done = ["x", "space"]

[[hook]]
event = "item.status_changed"
status = "done"
run = "notify-send 'Done' \"$BLANC_ITEM_TITLE\""
timeout = "5s"
```

Hooks run a shell command after a matching event, with the event as JSON on stdin and `BLANC_EVENT`, `BLANC_LIST_ID`, `BLANC_ITEM_ID`, `BLANC_ITEM_TITLE`, `BLANC_ITEM_STATUS` in the environment. Events: `list.created|updated|deleted|archived|unarchived`, `item.created|updated|status_changed|moved|deleted`, `status.created|deleted`; globs such as `item.*` work. Hooks do not run inside other hooks.

A project file may set the backend, the options of the built-in SQLite store, keys, views, corners and colors. It cannot define hooks or `log_file`, it cannot configure any other backend, and its backend must be a bare name found on `PATH`, so a cloned repository cannot run its own code or change the address, options or program you configured for an external backend. It can still select any backend found on `PATH`, and `BLANC_STORE_*` variables and `--store-opt` flags go to whichever backend is selected, so keep a secret meant for one backend in that backend's `[store.NAME]` table in your user config. Ignored settings are reported on stderr.

`theme` is `auto` (follow the terminal background), `light` or `dark`; `BLANC_THEME` overrides it. `corners` is `rounded` or `square` (`BLANC_CORNERS`). `[colors.dark]` and `[colors.light]` override individual colors by token (`bg`, `card`, `line`, `text`, `dim`, `faint`, `accent`, `accent_text`, `hover`, `fill`, `sel_inactive`, `open`, `prog`, `review`, `blocked`, `closed`) with `#rgb`, `#rrggbb` or `#rrggbbaa`; `NO_COLOR` disables color. A view with `lists = "all"` follows lists created elsewhere; a view with explicit names does not. Bare `blanc` opens `view.default` if it exists.

Logs go to `$XDG_STATE_HOME/blanc/blanc.log` (default `~/.local/state/blanc/blanc.log`).

## Data stores

SQLite is built in and is the default. Any other store is a separate program speaking a JSON-RPC protocol over stdio; there is nothing to recompile.

```
blanc --backend postgres ...     # runs `blanc-store-postgres` from PATH
```

or `[store.postgres] command = "/path/to/program"` in the user config. Store options (`[store.NAME]`, `BLANC_STORE_<KEY>`, `--store-opt KEY=VALUE`) are sent to the program in the handshake, never on its command line. Options consumed by blanc itself and not sent to the program: `command`, `request_timeout` (default 30s, `0` disables) and `max_restarts` (default 5, `0` disables). A backend that crashes is restarted with backoff; in-flight writes fail with a clear error and are never retried, reads are retried once, and the interface reloads through a resync.

The protocol is specified in [docs/store-protocol.md](docs/store-protocol.md). `cmd/blanc-store-sqlite` is the reference implementation, and `blanc-store-check COMMAND` runs the conformance suite against any backend program, whatever language it is written in.

## Layout

```
cmd/blanc                 composition root of the CLI and TUI
cmd/blanc-store-sqlite    reference out-of-process store
internal/domain           entities, validation, events (no I/O)
internal/rank             fractional indexing
internal/app              use cases and the ports they depend on
internal/store            backend registry; sqlite adapter; external adapter and its protocol
internal/hooks            event hooks
internal/config           layered configuration
internal/cli, internal/tui  the two front ends
```

A new backend implements the repository interfaces in `internal/app/ports.go` and passes `storetest.Run` (in-tree) or `blanc-store-check` (external program).

## Development

```
make test      # go test -race ./...
make vet       # gofmt and go vet
make man-lint
make portability   # vet for macOS and Windows
```

Linux and macOS are the supported platforms. The code compiles and vets for Windows (hooks then run through `cmd /C`), but the tests have not been run there.
