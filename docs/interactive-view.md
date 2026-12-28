---
title: Interactive view
summary: Cards, the mouse, Vim keys and views.
section: using-blanc
order: 1
---

# Interactive view

Run `blanc` in a terminal with no command to open the interactive view. The mouse works the way it does in a graphical program, and the keys follow Vim.

![An item is dragged from one card to another, then commands run in a shell below add and change items, and the cards update.](https://raw.githubusercontent.com/zion-off/blanc/main/assets/interactive-view.gif)

## Layout

Each list is a card in a grid, and the items of a list are smaller cards stacked inside it.

- While a dialog, popover or item details box is open, the view behind it is dimmed, except on 16-color terminals and without color.
- A card header has three traffic lights on the left, followed by the list number (for jumping with `1` to `9`), the list name and its assignee. The lights are red to archive the list, yellow to hide the card (on a maximized card it restores the grid, like `Esc`) and green to maximize it. They are colored on the focused card and gray elsewhere until the pointer is over the header. Without color, the light under the pointer shows its action instead: `↧` archive, `−` hide and `⤢` maximize (`⤡` restore).
- An item shows its title, wrapped over up to three lines, and under it the assignee on the left and the status on the right. The status is colored by its category, except that `blocked` and `in-review` have colors of their own. Finished items are dimmed and cancelled items are struck through.
- The selected item of the focused list has a lighter fill and a bold title. Moving the selection with the keyboard keeps a little of the neighbouring item in view.
- The footer of a card has `＋ Add item` on the left. On the right it shows how long ago the list last changed, such as `Updated 3m ago`. A list that changed in the last 30 minutes is live, so its time takes the `live` color and fades to grey and back. You can [change or switch this off](/configuration#activity).
- Cards in the grid are never squeezed below about 46 columns. When the rows of cards do not fit, the card area scrolls. Inside a card, the wheel scrolls the items two lines at a time.
- The bar at the top has the `▥ Board` button, which turns the [board](#board) on and off, the `Inspector` button, `Lists n/N ❯`, `＋ New list` and `Archived (N)`. `Lists` says how many of your lists are shown and opens a dialog with each list's `done/total` count, where you show and hide them. `v` opens it from the keyboard. `＋ New list` creates a list in place.
- `Archived (N)` opens the archived lists. An archived list leaves the grid, keeps its items, and can be restored or deleted from the `Archived` dialog. On a narrow terminal the labels shorten.
- The inspector is on the right of the cards and shows the selected item of the focused card. Press `t` or click `Inspector` to close and open it, and drag its border to resize it. It shows when a card of full width fits beside it, from 89 columns up. The board shares this setting, and blanc remembers it on your machine across restarts.

### Auto-hide

A card hides itself when its list has gone a day without changes. The `Lists` button counts it as hidden, and its dialog shows the card again. A maximized card doesn't hide, and no card hides while a dialog is open. They hide once you're done. Any change to a hidden list shows its card again, whether the card hid itself or you hid it, and whether the change came from you or from another process. This happens even with auto-hide off, for every list or for that one, so a list you hide by hand comes back when it changes. In a view with an explicit set of lists, this applies to the lists the view names.

Press `C` to turn auto-hide off or back on for the focused list. A list with auto-hide off stays shown however quiet it gets. blanc remembers the switch on your machine, so it lasts across restarts but is not shared with other machines. Change the number of days, or turn auto-hide off for every list, with [`auto_hide_after_days`](/configuration#activity).

### Auto-scroll

A card opens at its first unfinished item, which is selected, with the edge of the item above still in view. Scroll up to see what's finished. If the unfinished items don't fill the card, some finished ones stay in view. A list with nothing left to do opens at its end.

With [`when = "follow"`](/configuration#auto-scroll), the card also moves on as items are finished. It stops once you scroll the card or its inspector, move an item, or select another one, and starts again when you select the first unfinished item. It never moves while you have a dialog, popover, peek or editor open, while you drag, or while the card is filtered. The board doesn't auto-scroll. You can choose which statuses count as finished, or turn auto-scroll off.

### Maximize

Press `z`, or click the green light in a card header, to make one card fill the window. An inspector on the right shows the status, assignee, last update, list, notes and metadata of the selected item. Drag the border between the item list and the inspector with the mouse to resize it; the border highlights under the pointer. blanc remembers the width when you let go and uses it the next time you open the view. A terminal too narrow for the saved width gets the widest inspector that fits. Press `Esc`, `z` or `‹ All lists` to go back.

### Board

Press `f`, or click `▥ Board` at the left of the bar at the top, to see the items of the shown lists on a kanban board, with a column for each status. Each item shows the name of its list above its title, and how long ago it changed. The most recently updated item of a column is at its top.

Columns run from open statuses through active ones to closed ones. Within a category they keep the order of `blanc status ls`, so a [custom status](/concepts#statuses) comes after the built-in statuses of its category. When the columns do not all fit, the ones around the focused column are shown, and the bar says how many are on each side. Move to a column with `h` and `l`, or click those counts.

To change the status of an item, drag it to another column, or press `H` or `L` to move it one column left or right. The selection goes with it. The other keys that act on an item work too: toggle done, set the status, edit the title, notes, metadata and assignee, move it to another list, run a plugin action and delete it. Each change applies to the item's own list. A search with `/` narrows every column. Items cannot be added or reordered on the board.

The bar has two buttons, `Lists n/N ❯` and `Statuses n/N ❯`, each with how many are shown. Each opens a dialog where you show and hide them. The board and the grid show the same lists: a list you hide in one is hidden in the other, and [auto-hide](#auto-hide) applies to both. `v` opens the list dialog from the keyboard. Hiding a status affects only the board: `S` opens the status dialog, `c` hides the focused column, and `H` and `L` skip hidden columns. `u` brings back the column or list hidden last. blanc remembers the hidden columns on your machine, so they stay hidden after a restart.

The inspector is on the right, and shows the selected item of the focused column. Press `t` or `z`, or click `Inspector` in the bar, to close and open it. Drag its border to resize it. A terminal narrower than 80 columns has no room for it. Click `▥ Board` again, or press `Esc` or `f`, to go back to the view as you left it. blanc remembers on your machine whether you were on the board or the card grid, and opens there next time. A view that starts with a list maximized, such as with `--max`, opens on the card grid.

### Editing in the inspector

While the inspector is visible, the title, assignee, notes and metadata of the selected item are edited in place, without a dialog. Click a value, or press `e` (title), `A` (assignee), `N` (notes) or `M` (metadata), and the value turns into an input.

- In the title `Enter` or `Ctrl+s` saves and `Esc` cancels. A long title wraps, and the field grows with it. Line breaks in pasted text become spaces.
- In a single-line field, such as the assignee or a metadata value, `Enter` saves, `Esc` cancels, and the text scrolls sideways when it is longer than the field.
- In the notes `Enter` adds a line, `Ctrl+s` saves and `Esc` cancels. The text wraps to the width of the inspector. The editor reserves 8 rows from the moment it opens, and it grows beyond them as the text gets longer, into the free space below the fields above it, so those fields stay in view. When the text is longer than the box, it scrolls inside the box. In view mode the notes take only the rows they need. A marker on its right edge shows where you are in the text, the arrow keys follow the cursor, and the mouse wheel over the box scrolls the text without moving the cursor.
- Clicking anywhere else saves the edit. A value that did not change is not written.
- When blanc rejects a value, for example an assignee that is too long or a metadata key with capital letters, the message appears under the field in red and the input stays open with your text.
- The status is a choice from a list, so it keeps its [popover](#statuses): click it, or press `s`.

Metadata has its own `META` section below the notes. Each key is shown with an `×` that removes it, and its value below. Click a value to edit it; the key itself stays fixed, so renaming a key means removing it and adding it again. An empty value is kept. Click `+ add`, or press `M`, to add a key: type the key and press `Enter`, then type the value and press `Enter` again. `Esc` at either step drops the new row, and a key that already exists jumps to editing its value. While editing a value, `Ctrl+d` removes the key.

Scroll the wheel over the inspector when its content is taller than the window. An open editor keeps itself in view. The line of editing keys at the bottom of the inspector stays on the row of `＋ Add item` however far the inspector is scrolled, unless the window is too short to spare the rows.

Every metadata save changes one key, so editing one key never overwrites a key that another process added in the meantime.

Where there is no inspector, on the card grid or in a terminal too narrow for it, `e`, `A` and `N` open the dialogs, and `M` only tells you that metadata is edited in the maximized view.

### Adding an item

Press `a` to add an item at the end of the focused list, or `o` or `O` to add one below or above the selected item. The dialog opens in the middle of the terminal and has four fields: the title, the assignee, the status and the notes. Only the title is required. The status starts as `todo`.

- `Tab` and `Shift+Tab` move between the fields, and a click on a field focuses it.
- `Enter` adds the item from the title, the assignee and the status. In the notes `Enter` adds a line, and `Ctrl+s` adds the item from any field.
- The assignee field shows the same menu of suggestions as the [assignee dialog](#assignees). The menu pushes the fields below it down, and the dialog grows to fit it. `↓` and `↑` pick a suggestion, and `Enter` or `Tab` copies it into the field and moves on. With nothing picked, `Enter` adds the item with the text you typed.
- In the status field `←` and `→` (or `h` and `l`) choose the status, and `Space` takes the next one. Click the arrows or the name to do the same.
- The saving, refusal and `Esc` rules of [Saving](#saving) apply. A refusal keeps everything you typed.

### Statuses

Click the status of a row, or press `s`, to open a small popover beside it. It lists every status in its color and has a `New status…` row. Move with `j` and `k`, pick with `1` to `8` or Enter, close with `Esc`. The popover stays beside its row when the view is resized or reflows, and closes when the row leaves the screen, for example when the item is deleted elsewhere.

### Assignees

Press `A` to set the assignee of the selected item, or `@` for the focused list. On the card grid `A` opens a dialog; in the maximized view you edit the assignee in the inspector. In both, a menu under the field lists the assignees already in use and the ones your [plugins](/plugins) suggest, and narrows as you type. The menu starts with whoever created or last changed an item or list most recently, and assignees who never did follow. As you type, matches at the start of a name come first. Suggestions from your plugins appear as they arrive, and a dim "Loading…" row ends the menu until every source has answered. While a plugin is still answering, that row ends with its newest progress report, such as `Loading… claude: Looking up sessions`, cut to fit the menu. Press `↓` and `↑` (or `Ctrl+n` and `Ctrl+p`) to pick one, then Enter to assign it. `Tab` copies the highlighted suggestion, or the first, into the field so you can edit it. With nothing picked, Enter assigns what you typed, and an empty field clears the assignee. Click a suggestion to assign it. If suggestions arrive and a different one moves under the pointer while it rests, the first click only highlights it and the next click chooses it, so nothing is chosen by mistake. The same goes for a dialog button that may have moved.

### Plugin actions

A [plugin](/plugins) can offer actions on the items and lists assigned to it, such as opening the session behind an assignee. Press `p` on an item, or `P` on a list, to see them. If the plugin takes a moment, the menu opens with "Loading…", followed by the plugin's newest progress report, and fills when its answer arrives. Each is named after its plugin, as in `claude: Open session`. An action that needs text asks for it first. An action runs in the background while you keep using the view. While it runs, a notice at the bottom of the window says "Running “Open session”…" and stays up however long the action takes. Each progress report from the plugin replaces that text, after the action's label, as in `Open session: Sending the brief`. A notice that appears in the meantime shows for its usual 4 seconds, and then the running notice comes back. When the action ends, its result takes the place of the running notice.

### Saving

A save gives up after 10 seconds. When a [plugin](/plugins) checks changes before they are saved, a save waits up to 10 seconds plus the longest `check_timeout` among the plugins that check, so the store keeps its 10 seconds however long the check takes. Adding a status from the status menu saves twice, the status and then the item, so its deadline allows for two checks.

Dialogs that save stay open until the save ends. If the save takes longer than 150 ms, the dialog shows "Saving…" and its buttons go dim. The dialogs that add an item, edit a title or rename a list show it under the fields. The notes dialog shows it in place of its key hints. The dialogs that assign or delete show it on a line of its own above the buttons, which move down to make room. The pickers that move an item to another list or choose the category of a new status show it after the label of the picked row. The field for a new list in the bar at the top shows it after the name, which goes dim. The newest progress report of a plugin that checks the change follows the label, as in `Saving… claude: Looking up session abc`. If a plugin refuses the change, the reason shows in red in the same place, such as `claude refused: Session abc has ended`, and the dialog keeps what you typed so you can change it and try again. A picker or the new list field has no room for the reason, so it shows in an error notice, and the picker or the field stays open. `Esc`, or a click outside the dialog, cancels the save and closes the dialog, and nothing is saved. If the checks have already accepted the change and the store is writing it, the change is saved anyway, and the board shows it.

The title, assignee, notes and metadata fields of the inspector work the same way. A field stays open while it saves. After 150 ms it shows "Saving…" and the newest progress report on a line of its own below the field, or below the assignee menu when the menu is open. A refusal shows in red on that line, and the field keeps your text. `Esc` cancels the save.

Changes that need no dialog mark what they change while they save. If the save takes longer than 150 ms, the row of an item that you mark done, give a status or move goes dim, with a dim `…` before its status. A metadata key that you remove in the inspector goes dim with its value, and a dim `…` takes the place of its `×`. The header of a list that you archive goes dim, with a dim `…` after the list's name. A list that you restore goes dim in the Archived lists dialog, and a dim `…` takes the place of its Restore and Delete buttons. The mark clears when the save ends, and the board shows what was saved. If a plugin refuses the change, an error notice gives the reason and nothing changes. You can change a row again while it saves, and the mark stays until every change has saved.

An item that you move with `J`, `K` or the mouse takes its new place at once. Press `J` three times and it moves three places, even while the first move is still saving. Moves of one item that you make before the previous one has saved are saved as one; moves of different items are saved one after another. The row stays dim until its last move has saved. If a move fails, the card goes back to the order the store has.

When a plugin's check fails or times out, blanc saves the change anyway and a notice says so, such as "Saved without claude's check: timed out after 5s".

When you quit, blanc closes the screen and then waits for the changes that are still saving and the actions that are still running. If that takes longer than 150 ms, blanc says what it is waiting for on standard error, as in `blanc: waiting for 1 change to save and 1 action to finish…`.

## Mouse

| Action | Result |
| --- | --- |
| Click a card or row | Select it |
| Click `Lists n/N ❯` | Show or hide lists |
| Double-click a row | Edit its title in the inspector; without one, maximize its card with the item selected |
| Click a value in the inspector | Edit it in place |
| Hover | Highlight |
| Wheel | Scroll |
| Drag a row | Lift it out of its place while the other rows make room for it, and save its new place when you let go; the card scrolls at its edge |
| Drag a row onto another card | Move the item to that list when you let go |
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
| `I` | Show the details of the item in a box below its row: the full title, status, assignee, last update, list, authors and notes, but not the metadata. Any key or click closes it |
| `N` | Edit the notes |
| `M` | Edit the metadata of the item (maximized view) |
| `A` | Set the assignee of the item |
| `J`, `K` | Move the item down or up (`3J` moves three) |
| `m` | Move the item to another list |
| `p` | Run a plugin action on the item |
| `dd`, `D` | Delete the item |
| `/` | Search the focused list as you type; `Esc` clears the search |
| `z` | Maximize or restore the focused card |
| `f` | Show or close the [board](#board) |
| `t` | Open or close the inspector |
| `c`, `u` | Hide the focused card, undo the last hide |
| `C` | Turn [auto-hide](#auto-hide) off or on for the focused list |
| `H`, `L` | Move the focused card left or right |
| `v` | Choose which lists are shown |
| `S` | Choose which status columns the board shows |
| `n` | New list |
| `r`, `@`, `X` | Rename, assign or delete the focused list |
| `Z` | Archive the focused list |
| `V` | Show the archived lists |
| `P` | Run a plugin action on the focused list |
| `Ctrl+r` | Reload everything |
| `?` | Show this help |
| `q`, `Ctrl+c` | Quit |

> `blanc keys` is the authoritative list. It always matches the version you have installed.

To change a key, add it to the `[keys]` table of your [configuration](/configuration#keys).

## Views

A view decides which lists a terminal shows. Two terminals can run `blanc` at the same time with different views and stay in sync, because the data is shared.

```sh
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
- An explicit list of names is fixed. A new list stays hidden until you show it from the `Lists` dialog.
- Views name lists, but blanc tracks them by id while running, so renaming a list elsewhere does not break a view. A name that does not exist is skipped with a warning.
- Focus, selection, the maximized card and scroll position belong to one terminal. They are not saved.

The terminal title is set to `blanc — <view or lists>`, so windows and tmux panes are easy to tell apart.

## Live updates

The view follows changes from other processes without polling. A view that shows all lists listens to every list. A view with an explicit set of lists listens only to those lists and to any other list you show, so the counts of the other lists may be out of date.

While it is open, the view also applies the store's [retention](/concepts#retention) settings every hour: it archives the lists that have gone quiet and deletes the archived lists that have stayed in the archive long enough. Other terminals see these changes like any other.

## Appearance

`theme` is `auto` (follows the terminal background), `light` or `dark`. `corners` is `rounded` or `square`. Both can be set in the config file or with `BLANC_THEME` and `BLANC_CORNERS`, and every color can be overridden. See [Configuration](/configuration#colors).

`NO_COLOR` turns color off. Hover then shows an underline instead of a color.
