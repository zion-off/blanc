# TUI UI

Design conventions for the interactive view and its dialogs. Code is in `internal/tui`.

## Text fields

- Every text field has a half-height row of padding above and below it (`inputFieldPadRows`, drawn by `halfPadRow` with `lowerHalfBlock` and `upperHalfBlock`) and `inputFieldPad` columns at each side. See `inputModal.field` in `modal_input.go`.
- Fields in one dialog sit directly on top of each other. The half-height padding rows already leave a gap of one row, and a blank row on top of that makes the gap too big.
- A field with a menu below it (the assignee suggestions) replaces its bottom padding with a plain fill row, so the field and the menu read as one block.
- Paint every row of a field on the field surface (`fillOnCard`). A component from `bubbles` can leave rows or padding without a background, which shows as a black block, as an empty textarea with a placeholder does. Pad each row yourself.
- In the inspector, a title is edited like the notes, in a textarea that wraps and grows (`newWrappedWidget`). `enter` saves it.
- A field that can stay empty shows `optional` as its placeholder.

## Labels

- A label is dim. The label of the focused field is bright and bold. There is no marker glyph in front of it.

## Buttons

- The action buttons of a dialog are right-aligned on the last row, with the main action first and Cancel after it. `buttonBar.render` takes the width of the dialog and records where each button is, so a click lands on the button that is drawn there.

## Menus and dialog size

- A menu inside a dialog pushes the content below it down, and the dialog grows to fit it. No rows are reserved for a menu that is closed.
- A dialog whose buttons can move (a menu opens, or suggestions arrive) guards them with `buttonGuard`, so a click aimed at the old position cannot press a button that moved.

## Placement

- A dialog is centered on the focused card by default, when the card is wide enough for it. A short card does not push it to the middle of the terminal. A large dialog with several fields is centered on the terminal instead, by implementing `centeredOnWindow` (the help dialog and the new item dialog).

## Color and text

- On a light theme the list chips take `card` and, under the pointer, the selected item fill (`rebuildChips`), unless the user set `fill`.
- The three lights of a card header have their own colors (`light_archive`, `light_hide`, `light_maximize`). They are not text, so they can be brighter than the status colors, which have to stay readable as small text.
- What is behind a dialog, popover or peek is darkened (`theme.scrim`). That is what makes it stand out, so `overlay` stays a quiet surface close to `card`, and the fields of a dialog are inset on `bg` or the item fill, whichever contrasts more with `overlay` (`theme.fieldOn`). 16 colors and no color have no darker shades and are not dimmed.
- Take every color from the theme the dialog was given (`th.dialog()`), never a fixed value.
- The line under the fields shows the key hints. While a save runs, and after a refusal, the same line shows `Saving…` or the reason, and the dialog keeps what was typed.

## List cards

- A dragged card drops above or below a card of its own column, and left or right of a card in another (`dropStacked`), with the marker on that edge.
- A card is as tall as all its items (`card.height`), at least `minCardHeight` and at most `cardLimit`: `cardHeightPct` of the card area, so one list cannot push the rest of its column out of view, or all of it for a lone card. A search does not change its height.
- In list order, a card goes into the first column it fits in without scrolling, else the shortest one (`placeCard`). This gathers the blank space on the right. A tighter packing that ignores the order was rejected: list numbers and card moves must stay predictable.
- Cards keep their columns while their heights change (`packing`). Lists change while someone is reading them, so a card moves only when the cards, the window size or the columns change, or when keeping it costs `minCardHeight` of scrolling.
- While an item is dragged, every card keeps its height except the one under the item, which may grow. Otherwise the source would shrink and pull the drop target out from under the pointer.

- A run of wheel events stays with what it started on, a card or the grid (`wheelGesture`), and a pause of `wheelGestureGap` ends it. Otherwise the view jumps at the end of a list, or a list sliding under the pointer takes over a grid scroll.

## Item cards

- The items keep a quarter of a row, the gap between two of them, from the header and the footer at any scroll position. The first and last rows of the area are drawn as that inset (`cardView.inset`), in the color of the item they belong to, so no row is spent on a margin. Without color there is no inset.
- An item is a filled block inside its list card: a padding row, the title, a footer and a padding row. The padding rows are block characters (`▇` above, `▁` below), so neighbours sit a quarter of a row apart. Without color they are box borders.
- The title wraps to at most `itemMaxTitleLines` lines, fewer in a short card. The footer has the assignee on the left and the status on the right (`planRow`).
- A resting item is filled with `fillOnCard`, and dialogs and popovers sit on `overlay` over a dimmed view. Hovered and selected items take `menuSurface`, which falls back to `sel_inactive` when the shade would look like the card around it, unless the user set `hover` or `sel_inactive`. The selected title is bold. There is no bar or accent fill, and only the focused list shows its selection. On 16 colors the selected item is filled with `accent`.
- Items differ in height, so a card scrolls by lines, through `itemStack`. A frame lays out every title, so wrapped titles are cached per card (`titleCache`).
- There is no count of hidden items. A cut-off item shows that there is more, and keyboard navigation keeps `scrollMargin` lines of the neighbour in view. Clicking does not, so items do not move under the pointer.
- A peek and a popover open below their anchor, which for a peek is the whole item.

## Feed

- The list name above a title is in `accent_text`, so the two cannot be read as one.
- A card is named by a `cardID` and a list by its `int64` id. A list's card takes its list's id; a write takes a list id, so the two types do not mix. What a card draws around its items is its `cardTraits`.
- The feed is a card with its own id (`feedID`) that gathers the rows of every list's card (`syncFeed`). It is shown maximized, so it shares the card view and the inspector.
- An item is written to the list its record names (`it.ListID`), never to the card it is shown on.
- The feed takes only the actions in `feedActions`. It has no adding, reordering, dragging or card controls.

## Dragging rows

- A dragged row is lifted out of its place. Every card shows its rows without the lifted one, and the card the pointer is over shows the lifted row in the slot it would drop into (`lift.arrange`). The rows around the slot make room, so no marker is drawn beside a row.
- Nothing is saved until the pointer is released. Moving the pointer off every card puts the lifted row back where it came from, and releasing there saves nothing. The lifted row is read from its card on every frame, so a change made elsewhere shows at once, and an item that is deleted mid-drag ends the lift.
- Hit regions of a card are the rows it shows. The lifted row has a hit region of its own, so the pointer over it leaves the slot where it is.

## Peeks

- A peek is a box under a row that shows what the row cuts off: the same fields as the inspector except the metadata. It sits on the same surface as the status popover (`overlay`), starts at the left of the row, is as wide as the card (at most `peekMaxWidth` columns), and moves above the row when there is no room below. A peek and a popover share their position and padding through `anchoredBox` and the `overlay*` constants.
- The title is capped like the inspector's and the notes at `peekMaxNotes`. Both end in an ellipsis when cut, and the notes give way first on a terminal too short for the whole box. The layer is never taller than the terminal.
- Any key or a click closes a peek, and that key or click does nothing else. The wheel and the pointer keep working while it is open. A peek follows its row and shows its current values, and it closes when the row leaves the screen.
