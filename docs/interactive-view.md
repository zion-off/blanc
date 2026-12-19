---
title: Interactive view
summary: Cards, the mouse, Vim keys and views.
section: using-blanc
order: 1
---

# Interactive view

Run `blanc` in a terminal with no command to open the interactive view. The mouse works the way it does in a graphical program, and the keys follow Vim.

## Layout

Each list is a card in a grid, and the items of a list are the rows of its card.

- A card header has three traffic lights on the left, followed by the list number (for jumping with `1` to `9`), the list name and its assignee. The lights are red to archive the list, yellow to hide the card (on a maximized card it restores the grid, like `Esc`) and green to maximize it. They are colored on the focused card and gray elsewhere until the pointer is over the header. Without color, the light under the pointer shows its action instead: `↧` archive, `−` hide and `⤢` maximize (`⤡` restore).
- A row shows the title, the assignee, and on the right the status, colored by its category, except that `blocked` and `in-review` have colors of their own. Finished items are dimmed and cancelled items are struck through.
- Cards are never squeezed below about 46 columns. When the rows of cards do not fit, the card area scrolls.
- The lists bar at the top has a chip for every list with its `done/total` count. Click a list chip to show or hide that list. `＋ New list` at the end creates a list in place. `Show all` and `Hide all` are on the right.
- The `Archived (N)` chip next to `＋ New list` opens the archived lists. An archived list leaves the bar and the grid, keeps its items, and can be restored or deleted from the `Archived` dialog. When the list chips run short of room, the bar first shortens `＋ New list` to `＋` and the chip to `↧N`, then drops the shown count, then the chip itself; `V` still opens the dialog.

### Maximize

Press `z`, or click the green light in a card header, to make one card fill the window. An inspector on the right shows the status, assignee, last update, list and notes of the selected item. Drag the border between the item list and the inspector with the mouse to resize it; the border highlights under the pointer, and the width is kept only for the session. Press `Esc`, `z` or `‹ All lists` to go back.

### Statuses

Click the status of a row, or press `s`, to open a small popover beside it. It lists every status in its color and has a `New status…` row. Move with `j` and `k`, pick with `1` to `8` or Enter, close with `Esc`. The popover stays beside its row when the view is resized or reflows, and closes when the row leaves the screen, for example when the item is deleted elsewhere.

## Mouse

| Action | Result |
| --- | --- |
| Click a card or row | Select it |
| Click a list chip | Show or hide that list |
| Double-click a row | Edit its title |
| Hover | Highlight |
| Wheel | Scroll |
| Drag a row | Reorder it; the card scrolls at its edge |
| Drag a row onto another card | Move the item to that list |
| Drop a row above the first row of a card | Put the item at the top of that list |
| Drag a card header | Reorder the cards |

## Keys

Keys follow Vim. Many accept a count (`3j`) and some are sequences (`dd`). Run `blanc keys` for the complete list, including any keys you rebound. Press `?` inside the view for the same list, and `/` in it to search by key or description.

| Keys | Action |
| --- | --- |
| `h`, `←`, `Shift+Tab` / `l`, `→`, `Tab` | Focus the previous or next card |
| `1` to `9` | Jump to a card |
| `j`, `↓` / `k`, `↑` | Select the next or previous item (`5j` moves five) |
| `gg`, `Home` / `G`, `End` | First or last item (`3gg` goes to item 3) |
| `Ctrl+d`, `Ctrl+u` | Half a page down or up |
| `x`, `Space` | Toggle done |
| `s` | Change the status, or add a new one |
| `a` | Add an item at the end |
| `o`, `O` | Add an item below or above the selected one |
| `e`, `i`, `Enter` | Edit the title |
| `N` | Edit the notes |
| `A` | Set the assignee of the item |
| `J`, `K` | Move the item down or up (`3J` moves three) |
| `m` | Move the item to another list |
| `dd`, `D` | Delete the item |
| `/` | Search the focused list; `Esc` clears the search |
| `z` | Maximize or restore the focused card |
| `c`, `u` | Hide the focused card, undo the last hide |
| `H`, `L` | Move the focused card left or right |
| `v` | Choose which lists are shown |
| `n` | New list |
| `r`, `@`, `X` | Rename, assign or delete the focused list |
| `Z` | Archive the focused list |
| `V` | Show the archived lists |
| `Ctrl+r` | Reload everything |
| `?` | Show this help |
| `q`, `Ctrl+c` | Quit |

> `blanc keys` is the authoritative list. It always matches the version you have installed.

To change a key, add it to the `[keys]` table of your [configuration](/configuration#keys).

## Views

A view decides which lists a terminal shows. Two terminals can run `blanc` at the same time with different views and stay in sync, because the data is shared.

```
blanc --lists Work,Home        # only these lists
blanc --view work              # a view named in your config
blanc --max Work               # start with the Work card maximized
```

`--lists` and `--view` cannot be used together. They apply only when no command is given.

Name views in your config file:

```toml
[view.default]
lists = "all"

[view.work]
lists = ["Work"]
maximized = "Work"
```

- A bare `blanc` opens the view named `default`, or all lists if there is none.
- `lists = "all"` follows the store: a list created elsewhere appears at once.
- An explicit list of names is fixed. A new list stays hidden and shows up dimmed in the lists bar.
- Views name lists, but blanc tracks them by id while running, so renaming a list elsewhere does not break a view. A name that does not exist is skipped with a warning.
- Focus, selection, the maximized card and scroll position belong to one terminal. They are not saved.

The terminal title is set to `blanc — <view or lists>`, so windows and tmux panes are easy to tell apart.

## Live updates

The view follows changes from other processes without polling. A view that shows all lists listens to every list. A view with an explicit set of lists listens only to those lists, so the chips of hidden lists show no counts.

## Appearance

`theme` is `auto` (follows the terminal background), `light` or `dark`. `corners` is `rounded` or `square`. Both can be set in the config file or with `BLANC_THEME` and `BLANC_CORNERS`, and every color can be overridden. See [Configuration](/configuration#colors).

`NO_COLOR` turns color off. Hover then shows an underline instead of a color.
