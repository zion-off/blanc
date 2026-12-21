---
title: Domain model
summary: Entities, validation, events and fractional ordering.
section: developing
order: 1
---

# Domain model

The `internal/domain` package does no I/O and depends on nothing but the `rank` package. Every rule about what a list, item or status may be lives here, so every front end and every store applies the same rules.

## Entities

| Type | Fields |
| --- | --- |
| `List` | `ID`, `Name`, `Assignee`, `Archived`, `AutoArchive`, `AutoDelete`, `Authorship`, `CreatedAt`, `UpdatedAt`, `ArchivedAt`, `ActivityAt` |
| `Item` | `ID`, `ListID`, `Title`, `Notes`, `Status`, `Assignee`, `Rank`, `Authorship`, `CreatedAt`, `UpdatedAt` |
| `ItemInput` | `Title`, `Notes`, `Status`, `Assignee`, `Authorship`, `CreatedAt`, `UpdatedAt` (an item to create; `Item.Input` gives it) |
| `Status` | `Key`, `Name`, `Category`, `Builtin`, `Position` |
| `Authorship` | `Meta`, `CreatedBy`, `UpdatedBy` (embedded in `List`, `Item` and `ItemInput`) |

A new list has `AutoArchive` and `AutoDelete` on. `ArchivedAt` and `ActivityAt` are kept by the store, which ignores the values a write sends. `Sweep` holds the cut-offs of one retention sweep and `SweepResult` the lists it archived, as they were and as stored after, and the lists it deleted, as they were; `RetentionSettings` are the retention periods a store keeps, and `RetentionPatch` a change to them. The retention rules themselves belong to the app layer, which turns the periods into the cut-offs of a sweep.

Constructors such as `NewList`, `NewItem` and `NewStatus` validate their input and return a value or an error. Text must be valid UTF-8. A repository only ever stores values that passed validation.

A list reference names a list by its id when it is all digits, and by its name otherwise. List names compare case-insensitively, with Unicode simple case folding. `ListRefID`, `SameListName` and `List.MatchesRef` hold these rules, so the command line and the view resolve a reference the same way.

A new list or item has `UpdatedAt` equal to `CreatedAt`. Every change after that (`Apply`, `SetArchived`, `MoveTo`) moves `UpdatedAt` forward by at least one microsecond, even when the clock stands still or steps back, and keeps it at microsecond precision. A store saves an update only if the stored `UpdatedAt` is still the one the caller read, so a service never overwrites a change it did not see. A service writes the record its caller holds without reading it first; on a conflict it reads the record again and reapplies its change once.

### Authors

An `Author` is a single-line label of at most 100 characters without control characters. It names whoever made a change: `user` for a person, or something an agent or plugin chooses, such as `claude:abc`. `Author` is an opaque type, so `ParseAuthor` is the only way to make one; its zero value means no author, and a service replaces it with `user`.

Every change takes an author. `NewItem` and `NewList` store it as `CreatedBy` and `UpdatedBy`. `Apply`, `SetArchived` and `MoveTo` store it as `UpdatedBy`. Only `Item.Apply` with `ItemPatch.Creator` changes `CreatedBy`, and it refuses an empty author; a list never changes its `CreatedBy`. The author is chosen per process: `--author` or `BLANC_AUTHOR` for the command line, and always the configured user name for the interactive view. The user name is the `user` setting of the config file and defaults to `user`.

### Metadata

`Meta` is a map of string keys to string values on lists and items, for data that belongs to a record but is not part of blanc, such as the id of an agent session or the address of a pull request. A key is 1 to 64 characters of lowercase letters, digits, `.`, `_` and `-`, starting with a letter or digit. A value is at most 1,024 characters on one line without control characters. A record holds at most 32 keys.

Metadata changes one key at a time. An `ItemPatch` or `ListPatch` carries a `MetaPatch` with keys to set and keys to remove. `Meta.With` returns a new map without changing the old one, returns the receiver when the patch is empty, and rejects a key that the patch both sets and removes. Two writers that change different keys therefore do not overwrite each other, because a service reads the record again and reapplies its patch on a conflict. By convention a plugin prefixes its keys with its own name, such as `claude.session`. blanc does not enforce the prefix.

### Statuses and categories

`Category` is a string type with three values: `open`, `active` and `closed`. `ParseCategory` is the only way to turn text into one. The built-in statuses are constants (`StatusTodo`, `StatusInProgress`, `StatusBlocked`, `StatusDone`, `StatusCancelled`). A status key matches `^[a-z][a-z0-9-]*$` and is at most 32 characters.

Code that needs to know whether work is finished asks for the category of the status, never for the key `done`. This is why custom statuses work everywhere.

## Errors

Failures are typed so that front ends and adapters can react to them. `domain.Invalid(...)` builds an error for input that is understood but not acceptable. `domain.Conflict(...)` reports a write that lost a race: the record changed after the service read it. The same kinds (`not_found`, `already_exists`, `invalid`, `in_use`, `conflict`) travel over the [store protocol](/store-protocol#errors), so an external store can raise them and the CLI can map them to exit codes.

A store checks a whole request before it applies any of it, with `ValidateItemsGet`, `ValidateItemsCreate`, `ValidateItemsUpdate`, `ValidateItemsDelete`, `ValidateListUpdate`, `ValidateSweep` and `ValidateRetentionPatch`. They reject an empty batch, a repeated id, an update without the `UpdatedAt` it was read at, a placement that fits no list, a sweep without its time or author, and a negative retention period, with `invalid`. A failure names the first entry that fails, as a `*BatchError` with its index and id, so every store names the same entry for the same request.

## Events

Services publish a `domain.Event` after each successful change. The event has a name, a time, the author of the change, and the entities involved.

| Name | Constant |
| --- | --- |
| `list.created`, `list.updated`, `list.deleted` | `EventListCreated`, `EventListUpdated`, `EventListDeleted` |
| `list.archived`, `list.unarchived` | `EventListArchived`, `EventListUnarchived` |
| `item.created`, `item.updated`, `item.deleted` | `EventItemCreated`, `EventItemUpdated`, `EventItemDeleted` |
| `item.status_changed` | `EventItemStatusChanged` |
| `item.moved` | `EventItemMoved` |
| `status.created`, `status.deleted` | `EventStatusCreated`, `EventStatusDeleted` |

`item.updated` is the generic event. Changing the assignee, for example, publishes `item.updated`, not an event of its own. Events carry `PreviousStatus` and `PreviousListID` when they apply, so a consumer does not have to look them up.

Events go to an `EventSink`. The hook runner is one. Services use a discarding sink when none is given. A `Recorder` stamps every event with the time and the author, so a service never fills them in itself.

## Placement and ordering

Items are kept in a manual order with a fractional index. Each item has a `Rank`, a string over the characters `0-9A-Za-z`. Ranks are compared bytewise, and the items of a list are ordered by `(rank, id)`, the order of `CompareItems` (`rank.Compare` in the `rank` package). `RankedItems` gives items in the terms of the `rank` package.

A `Placement` (`PlaceTop`, `PlaceBottom`, `PlaceBefore(id)`, `PlaceAfter(id)`) describes where an item should go. The store turns it into a rank, in the same transaction as the write, so two writes never pick the same rank. Every store does this with `Placement.Plan`, which runs `rank.Place` on the other items of the list and returns the ranks for the new items. It gives the errors of `rank.Place` their kinds: `invalid` for a placement that does not fit the list, and an internal error for stored ranks that are corrupt or out of order. `Placement.Rank` is the same placement in the terms of the `rank` package. Usually only the placed items are written. Placing an item at the top creates a rank before the first one, and the bottom creates one after the last.

```go
plan, err := domain.PlaceAfter(12).Plan(listID, siblings, 1)
```

Two items can still share a rank when the data was written some other way. They stay in `id` order, but there is no rank between them. When an item has to go next to such a tie, `rank.Place` also gives the tied items distinct ranks in their current order, and the store writes them with the item. A store that renumbers the ranks of tied items keeps their `UpdatedBy`, because it changes no content. `rank.Place` validates only the ranks on either side of the place, or on either side of a tied run across it, and replaces the tied ranks themselves. A stored rank that is not a valid key therefore fails a placement right beside it, gets a fresh rank when it is part of such a tie, and gets one too when its item moves.

A store in another language ports the `rank` package and checks the port against the test vectors in `internal/rank/testdata`.

Because ranks are compared as bytes, a store must use a binary collation for the column that holds them. The [store protocol](/store-protocol#keys) states this rule, and the contract suite checks it.
