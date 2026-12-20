# TUI UI

Design conventions for the interactive view and its dialogs. Code is in `internal/tui`.

## Text fields

- Every text field has a half-height row of padding above and below it (`inputFieldPadRows`, drawn by `halfPadRow` with `lowerHalfBlock` and `upperHalfBlock`) and `inputFieldPad` columns at each side. See `inputModal.field` in `modal_input.go`.
- Fields in one dialog sit directly on top of each other. The half-height padding rows already leave a gap of one row, and a blank row on top of that makes the gap too big.
- A field with a menu below it (the assignee suggestions) replaces its bottom padding with a plain fill row, so the field and the menu read as one block.
- Paint every row of a field on the field surface (`fillOnCard`). A component from `bubbles` can leave rows or padding without a background, which shows as a black block, as an empty textarea with a placeholder does. Pad each row yourself.
- A field that can stay empty shows `optional` as its placeholder.

## Labels

- A label is dim. The label of the focused field is bright and bold. There is no marker glyph in front of it.

## Buttons

- The action buttons of a dialog are right-aligned on the last row, with the main action first and Cancel after it. `buttonBar.render` takes the width of the dialog and records where each button is, so a click lands on the button that is drawn there.

## Menus and dialog size

- A menu inside a dialog pushes the content below it down, and the dialog grows to fit it. No rows are reserved for a menu that is closed.
- A dialog whose buttons can move (a menu opens, or suggestions arrive) guards them with `buttonGuard`, so a click aimed at the old position cannot press a button that moved.

## Placement

- A dialog is centered on the focused card by default. A large dialog with several fields is centered on the terminal instead, by implementing `centeredOnWindow` (the help dialog and the new item dialog).

## Color and text

- Take every color from the theme the dialog was given (`th.dialog()`), never a fixed value.
- The line under the fields shows the key hints. While a save runs, and after a refusal, the same line shows `Saving…` or the reason, and the dialog keeps what was typed.
