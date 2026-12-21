---
title: Store protocol
summary: The JSON-RPC contract between blanc and an external store.
section: stores
order: 1
---

# blanc store protocol (version 2)

blanc keeps its lists, items and statuses in a *store*. SQLite is built in. Any other store can be a separate program, written in any language, that speaks this protocol over standard input and output. blanc starts the program, sends it requests and reads its replies. Nothing has to be recompiled.

The messages are JSON-RPC 2.0. This document is the whole contract; the Go reference implementation is `cmd/blanc-store-sqlite`.

## Finding and starting a backend

`blanc --backend NAME` (or `backend = "NAME"` in `config.toml`, or `BLANC_BACKEND=NAME`) selects a backend. Built-in names (`sqlite`) win. Any other name is resolved to a program:

1. `store.NAME.command` in `config.toml` (or `--store-opt command=PATH`, or `BLANC_STORE_COMMAND`) names the program. A bare name is looked up on `PATH`.
2. Otherwise `blanc-store-NAME` is looked up on `PATH`. NAME must then be a bare name: a name that contains `/` or `\` or is `.` or `..` is rejected as invalid, so it can never point at a program by path.

The program is started with no arguments, the host's environment and working directory, and its standard input and output connected to blanc. Every other store option (`[store.NAME]` keys, `BLANC_STORE_<KEY>`, `--store-opt key=value`) is delivered in the `initialize` request, never in arguments or environment variables, so secrets do not show in the process list. The options `command`, `max_restarts` and `request_timeout` are consumed by blanc itself (see [Restarts and timeouts](#restarts-cancellation-and-timeouts)) and are not forwarded.

A project-level `.blanc/config.toml` cannot set any option of a backend that is not built in, `command` included; only the user config file, environment and flags can.

## Framing

- UTF-8 text. One JSON object per line, terminated by `\n`. JSON string escaping guarantees an encoded object contains no raw newline. Lines have no length limit.
- Host to backend: standard input. Backend to host: standard output. **Write nothing else to standard output.**
- Standard error is free-form. blanc forwards each line to its log at info level and keeps the last ten lines to explain a crash. It is never parsed.
- The host sends requests and notifications. The backend sends responses and `changes.event` notifications. A request from the backend is ignored.
- A notification (a message without an `id`) never gets a reply, not even an error. Ignore notifications you do not know, without replying.
- Requests may be sent concurrently (pipelined). A backend may answer in any order and should handle requests concurrently, except `changes.subscribe` and `changes.watch`, which take effect before anything sent after them (see [Change feed](#change-feed)). Match replies by `id`.
- `id` is an integer chosen by the host. Echo it exactly. A response whose request could not be parsed uses `"id": null`.

## Lifecycle

1. The host starts the program.
2. The host sends `initialize` and waits up to 10 seconds for the reply. If the reply is late, has an error, or has a different `protocol_version`, the host kills the program and fails to open the store.
3. Normal requests follow. Before `initialize` succeeds, answer every other request with error code `-32002`.
4. To stop, the host sends `shutdown`, closes the backend's standard input and waits up to 3 seconds. After that it kills the process. A backend should reply to `shutdown`, flush, and exit when standard input reaches end of file, whichever happens first.
5. If the backend exits at any other time, blanc restarts it (see [Restarts and timeouts](#restarts-cancellation-and-timeouts)). Calls that cannot be recovered fail with `backend exited (exit status N): last output: ...`.

### Protocol version

This is version 2. The host sends `protocol_version: 2` in `initialize`, and a backend replies with the version it speaks. A backend that does not speak the requested version answers `initialize` with error `-32000`, kind `invalid` and a message such as `protocol version 1 is not supported; this store speaks version 2`. blanc shows that message and does not open the store. A reply with a different `protocol_version` fails the same way. There are no optional methods: a backend implements every method below.

## Types

Timestamps are RFC 3339 strings in UTC with up to nanosecond precision (`2026-03-04T05:06:07.123456Z`). A backend must keep at least microsecond precision. Compare times as instants, not as text: the fraction varies in width (`05:06:07Z`, `05:06:07.5Z`), so text order is not time order. A backend that compares the strings it stores must store every time at one fixed width, for example with nine fractional digits. Identifiers of lists and items are 64-bit integers assigned by the backend. They are never `0`, and never reused: a new list or item never gets the id of one that existed before, even one that was deleted, so a client can tell a late change about a deleted record from a new record. In SQLite, declare the key `INTEGER PRIMARY KEY AUTOINCREMENT`.

```text
List        {id, name, assignee, archived, auto_archive, auto_delete, meta, created_by, updated_by, created_at, updated_at, archived_at, activity_at}
ListSummary List fields plus {open, active, closed}      // item counts by status category
Item        {id, list_id, title, notes, status, assignee, rank, meta, created_by, updated_by, created_at, updated_at}
ItemInput   {title, notes, status, assignee, meta, created_by, updated_by, created_at, updated_at}
ItemUpdate  {id, expected_updated_at, title, notes, status, assignee, meta, created_by, updated_by, updated_at, list_id?, placement?}
Placement   {position, anchor_id?}                        // position: "top" | "bottom" | "before" | "after"
Status      {key, name, category, builtin, position}      // category: "open" | "active" | "closed"
Filter      {statuses?: [string], assignee?: string, text?: string}
ListScope   {list_ids: [int]} or {all_lists: true, include_archived?: bool}
ListItems   {list_id, items: [Item]}
Change      {entity, op, list_id, ref, previous_list_id?, list?, item?, status?}
Scope       {all_lists: bool, list_ids: [int]}            // the scope of changes.watch
Sweep       {now, by, archive_idle_before?, delete_archived_before?}
ArchivedList {before: List, after: List}                  // a list a sweep archived
Retention   {archive_after_days: int | null, delete_after_days: int | null}
```

A field marked `?` may be left out. `rank` is read-only: the backend picks it (see [Ranks](#ranks)) and a client never sends one. In a `List`, `auto_archive` and `auto_delete` are `true` when left out of a write, and `archived_at` (a timestamp, or `null` while the list is not archived) and `activity_at` are kept by the backend, which ignores them in a write (see [Retention](#retention)).

## Methods

`P` is `params`, `R` is `result`. Methods that take no parameters may omit `params` or send `{}`. A request that returns nothing is answered with `"result": null`. Notifications (messages without an `id`) never get a reply, not even an error.

| Method | Params | Result |
| --- | --- | --- |
| `initialize` | `{protocol_version: 2, client: {name, version}, options: {string: string}, builtin_statuses: [Status]}` | `{protocol_version: 2, name, capabilities: {changes: bool}}` |
| `shutdown` | none | `null` |
| `lists.create` | `{list}` (`id` is 0) | `{list}` with `id` assigned |
| `lists.get` | `{id}` | `{list}` |
| `lists.find_by_name` | `{name}` | `{list}` |
| `lists.all` | none | `{lists: [List]}` |
| `lists.summaries` | none | `{lists: [ListSummary]}` |
| `lists.update` | `{list, expected_updated_at}` | `{list}` as stored |
| `lists.delete` | `{id}` | `null` |
| `lists.sweep` | `Sweep` | `{archived: [ArchivedList], deleted: [List]}` |
| `items.get` | `{ids: [int]}` | `{items: [Item]}` |
| `items.by_lists` | `{scope: ListScope, filter?: Filter}` | `{lists: [ListItems]}` |
| `items.create` | `{list_id, placement?: Placement, items: [ItemInput]}` | `{items: [Item], respaced: [Item]}` |
| `items.update` | `{updates: [ItemUpdate]}` | `{items: [Item], respaced: [Item]}` |
| `items.delete` | `{ids: [int]}` | `null` |
| `statuses.create` | `{status}` | `{status}` as stored |
| `statuses.get` | `{key}` | `{status}` |
| `statuses.all` | none | `{statuses: [Status]}` |
| `statuses.delete` | `{key}` | `null` |
| `retention.get` | none | `Retention` |
| `retention.set` | `{archive_after_days?: int, delete_after_days?: int}` | `Retention` as stored |
| `changes.subscribe` | `{subscription_id}` | `{subscription_id}` |
| `changes.watch` | `{subscription_id, scope}` | `null` (the host sends it as a notification, so no reply) |
| `changes.unsubscribe` | `{subscription_id}` | `null` |
| `changes.event` (backend to host notification) | `{subscription_id, change}` | none |
| `$/cancel` (host to backend notification) | `{id}` | none |

### Reading items

`items.get` returns the items whose ids it was given, in the order each id first appears. An id that names no item is left out, without an error, and an id given twice returns its item once. An empty `ids` is `invalid`.

`items.by_lists` returns the items of several lists at once:

- With `{"list_ids": [...]}` it returns one entry per distinct id, in the order each id first appears. An id that names no list gets an entry with no items, never `not_found`. Archived lists are returned like any other.
- With `{"all_lists": true}` it returns one entry for every list that is not archived, ordered by list id, including lists with no items. With `"include_archived": true` archived lists are included too.
- A scope with `all_lists: true` and a non-empty `list_ids`, or with neither, is `invalid`. An empty `list_ids` is the same as leaving it out, and so is `all_lists: false`. `include_archived` has no effect with `list_ids`.
- Within an entry, items are ordered by `(rank, id)` and only items that match `filter` are returned; an entry whose items all fail the filter is still returned, with no items.

The protocol sets no limit on the number of ids in `items.get`, `items.by_lists` and the batch writes. A backend that cannot serve a request because of a limit of its own, such as the size of a request or of a transaction, answers `invalid` with a message that names the limit. A backend backed by SQL should not bind one parameter per id, because many databases cap the number of parameters. Pass the ids as one JSON array instead, for example `WHERE list_id IN (SELECT value FROM json_each(?))` in SQLite.

### Writing items

`items.create`, `items.update` and `items.delete` take a batch of entries. Each batch is **all or nothing**: the backend applies it in one transaction, and if anything fails, nothing is applied (see [Errors](#errors)). The backend works in two steps:

1. It checks the request as a whole. The request is `invalid` when the batch is empty, when one item id appears twice in an `items.update` or `items.delete`, when an entry of `items.update` has no `expected_updated_at`, or when a placement fits no list: an unknown position, `before` or `after` without an anchor, `top` or `bottom` with one, or an item that is its own anchor. The error names the first entry that fails a check, so for a repeated id it names the second of the two. A placement of `items.create`, and an empty batch, belong to the whole request and name no entry.
2. It applies the entries in order, each one on the state the entries before it left. The request fails with the error of the first entry that fails, such as an unknown item, an unknown status, an anchor that is not in the target list, or a stale `expected_updated_at`.

A request that fails both steps therefore names an entry that fails step 1, even when an earlier entry would have failed step 2.

The `expected_updated_at` of an entry is checked against the item as it stood before the batch. A change that an earlier entry of the same batch made to the item, such as respacing it (see [Ranks](#ranks)), is not a concurrent change. An item's `updated_at` never goes backwards, even within a batch: when an entry writes an item that an earlier entry of the same batch respaced, the stored `updated_at` is the later of the entry's `updated_at` and the respaced `updated_at` plus one microsecond.

**`items.create`** adds the items of `items` to the list `list_id`, in the given order, at `placement` (`bottom` when left out). The new items sit next to each other in that order, with nothing between them. The backend assigns each item its `id` and `rank` and stores the other fields as given. The result has the new items in the given order.

**`items.update`** changes existing items. Each `ItemUpdate` names an item by `id` and carries `expected_updated_at` (see [Stale writes](#what-a-backend-must-guarantee)) and the item's fields `title`, `notes`, `status`, `assignee`, `meta`, `created_by`, `updated_by` and `updated_at`. These replace the stored values, so an update carries every one of them, changed or not. `created_at` never changes. An update also moves the item:

- `placement` without `list_id`, or with the item's own `list_id`, moves the item within its list.
- `list_id` naming another list moves the item to that list, at `placement`, or to the bottom when `placement` is left out.
- Without `placement` and without a new `list_id`, the item keeps its rank.

The result has the stored items, in the order of `updates`.

The result of `items.create` and `items.update` has one item for each entry, and the result of `items.by_lists` one entry for each distinct list id asked for. blanc reports a reply that has fewer as a backend error.

**`items.delete`** deletes the items with the given ids. An id that names no item is `not_found`.

Both `items.create` and `items.update` also return `respaced`: the items that were already in a list and whose rank the backend changed to make room (see [Ranks](#ranks)), each once. It is `[]` when there were none, which is almost always. `items` and `respaced` both hold each record as it stands when the batch commits, so an item that one entry writes and another respaces is in both, with the same record.

## Retention

blanc archives lists that have been idle for a while and deletes lists that have been archived for a while. The rules, and the periods they use, belong to blanc. A backend keeps two times on each list and runs the sweep blanc sends it, and nothing more: it has no timer of its own and never archives or deletes a list unless asked.

### The times on a list

- **`archived_at`** is when the list was archived. A write that turns `archived` from `false` to `true` sets it to the write's `updated_at`; a write that turns it back to `false` sets it to `null`; any other write leaves it as it is. A list created archived gets its `updated_at`.
- **`activity_at`** is the list's last activity. `lists.create` sets it to `created_at`. After that it is raised, and never lowered:
  - to the list's `updated_at` on every `lists.update`, and on every list a sweep archives;
  - to an item's `updated_at` when an item in the list is created or updated, respacing included. An item moved to another list raises both lists;
  - to the backend's current time when an item in the list is deleted, since `items.delete` carries no time.

  "Raised to T" means set to T only when T is later than the stored value. Raising `activity_at` is not a change of the list: it sends no change event by itself and leaves `updated_at` alone. A list record that a later change event or read carries shows the current value.

`lists.summaries` returns both times too, since its entries are lists.

### Sweeps

**`lists.sweep`** applies blanc's cut-offs in one atomic step: one transaction, with nothing else written between its reads and its writes.

1. With `delete_archived_before`, it deletes every list with `archived: true`, `auto_delete: true` and an `archived_at` earlier than `delete_archived_before`, with its items, as `lists.delete` does.
2. Then, with `archive_idle_before`, it archives every list with `archived: false`, `auto_archive: true` and an `activity_at` earlier than `archive_idle_before`. Each one gets `archived: true`, `archived_at` and `updated_at` set to `now`, and `updated_by` set to `by`; its `activity_at` is raised to `now`.

A cut-off that is left out turns its rule off, so a sweep with neither changes nothing. `now` and `by` are required (`invalid` without them).

The result holds the records of the lists the sweep changed, read in the sweep's own transaction, each array in id order and `[]` when there are none:

- `archived`: for each list archived, `before`, the list as it was, and `after`, the list as stored, the same record a read that follows returns;
- `deleted`: each list deleted, as it was just before.

blanc builds the events it gives hooks and plugins from this result, so the records must be the ones the sweep's transaction read and wrote.

Each list a sweep archives is an ordinary `list` `updated` change, and each list it deletes an ordinary `list` `deleted` change, with its items as `lists.delete` reports them, so every client sees what the sweep did.

### Retention settings

The backend keeps two numbers for blanc, shared by every client of the store: `archive_after_days` and `delete_after_days`. **`retention.get`** returns them, each `null` until it is first set. **`retention.set`** replaces each one that is present and keeps the other, then returns both as stored. A negative number is `invalid`, and then nothing is stored. Any other non-negative integer is stored as it is: what a number means, `0` included, and which defaults apply while one is `null`, is up to blanc.

## Ranks

The items of a list are kept in a manual order. Each item has a `rank`, and a list is ordered by `(rank, id)`. The backend owns the ranks: a client says where an item goes with a `Placement`, and the backend works out the rank.

A `Placement` is `{"position": "top"}`, `{"position": "bottom"}`, `{"position": "before", "anchor_id": ID}` or `{"position": "after", "anchor_id": ID}`. `before` and `after` need `anchor_id`, the id of another item of the target list; `top` and `bottom` take none. Since ids are never 0, `anchor_id: 0` is the same as leaving it out. Anything else is `invalid`: an unknown position, a missing anchor, an anchor on `top` or `bottom`, an anchor that is not in the target list, and the item being moved as its own anchor.

### The algorithm

Every backend picks ranks the same way, with the reference algorithm in blanc's [`internal/rank`](https://github.com/zion-off/blanc/tree/main/internal/rank) package. A backend in another language ports it and checks the port against the test vectors in [`internal/rank/testdata/vectors.json`](https://github.com/zion-off/blanc/blob/main/internal/rank/testdata/vectors.json). The README next to the file describes its format. A port that passes every vector picks the same ranks as blanc's own stores.

The package has three functions:

- `Between(lower, upper)` returns a key that sorts strictly between two keys, `""` meaning no bound on that side.
- `Spread(lower, upper, n)` returns `n` keys in increasing order strictly between two keys.
- `Place(siblings, placement, n)` returns the ranks for `n` items put into a list, and any ranks it had to change.

To place items, the backend does this inside the transaction of the write:

1. Read the items of the target list in `(rank, id)` order, leaving out the item being moved, if any. These are the siblings.
2. Call `Place(siblings, placement, n)`, where `n` is the number of items placed: the length of `items` for `items.create`, and 1 for an entry of `items.update`.
3. Store the returned ranks on the placed items, in order.
4. Store each returned rewrite (an id and a new rank) on that sibling. This happens only when the items on both sides of the place share a rank: `Place` then gives the run of items with that rank distinct ranks in their current order, so the list keeps its order. A rewritten item gets the new rank and an `updated_at` one microsecond later than the larger of its stored `updated_at` and the `updated_at` of the entry that placed the items (the first item of `items` for `items.create`). Its other fields, `updated_by` included, stay as they are. Report it in `respaced` and as an `item` `updated` change. An item is respaced at most once per batch: a respaced run gets distinct ranks, and no later placement in the batch can tie them again.

`Place` fails when the anchor is missing or the placement is invalid; answer those with `invalid`. It also fails when a rank it reads is not a valid key, or the siblings are out of order; answer those with `internal`. `Place` reads only the ranks on either side of the place, or on either side of a tied run across the place, and it replaces the tied ranks themselves. So a corrupt rank inside such a tie gets a fresh one, a corrupt rank elsewhere in the list does not matter, and moving a corrupt item elsewhere gives it a valid rank. A backend never stores `""` as a rank; `Place` would read it as an open end.

Two writes to the same list must not both read the siblings before either of them writes its ranks, or they can pick the same rank. Use a transaction that rules this out, such as a serializable one, or a lock on the list. Ties can still come from data written some other way; `Place` breaks them when an item goes next to one.

### Keys

A rank is a string over the characters `0-9A-Za-z`, compared **bytewise**: binary or `C` collation, not locale or case-insensitive collation. With a bytewise comparison `Zz` sorts before `a0`. In PostgreSQL use `COLLATE "C"`; in MySQL use `utf8mb4_bin`. A key has an integer part and an optional fraction. The first character gives the length of the integer part: `a` to `z` mean 2 to 27 characters, and `Z` down to `A` mean 2 to 27 characters for keys below `a0`. The fraction never ends in `0`. `A00000000000000000000000000` is reserved and is never a key. The first item of an empty list gets `a0`, the next one at the bottom `a1`, and so on.

## What a backend must guarantee

These rules are what blanc's services assume. They are checked by the contract suite (see below).

- **Case-insensitive** means Unicode simple case folding, the comparison of Go's `strings.EqualFold`: each character also matches the other members of its case-folding group, so `Work` and `work`, `Über` and `über`, and `σ`, `ς` and `Σ` are equal, while `ß` and `SS` are not. SQLite's `NOCASE` collation and `LIKE` fold only ASCII letters, so they are not enough.
- **Lists.** `name` is unique **case-insensitively**: `Work` and `work`, or `Über` and `über`, conflict (`already_exists`, also on `lists.update`). `lists.find_by_name` matches case-insensitively. `lists.all` and `lists.summaries` are ordered by `id`. `lists.update` stores `archived` and `lists.get`, `lists.all` and `lists.summaries` return it; archived lists are still returned by `lists.all` and `lists.summaries`, and the front ends decide what to show. `lists.update` replaces `name`, `assignee`, `archived`, `auto_archive`, `auto_delete`, `meta`, `updated_by` and `updated_at`, never changes `created_by` or `created_at`, keeps `archived_at` and `activity_at` as [Retention](#retention) says, and returns the list as stored. `lists.delete` also deletes the list's items.
- **Summaries.** `lists.summaries` returns every list, including empty ones, with `open`, `active` and `closed` set to the number of its items whose status has that category.
- **Items.** `items.create` fails with `invalid` if the list or the status of an item does not exist. An entry of `items.update` fails with `not_found` for an unknown id, and with `invalid` for an unknown status or a `list_id` that names no list. `created_by` changes when `blanc item edit --created-by` reassigns the creator of an item, so a backend must store the `created_by` it receives.
- **Filters.** `filter.statuses` matches any of the given status keys. `filter.assignee` matches items whose assignee equals it, ignoring case. `filter.text` matches items whose title or notes contain the text as a substring, ignoring case. An absent filter, or an absent field of it, matches everything.
- **Authorship and metadata.** `created_by` and `updated_by` are non-empty single-line strings and `meta` is an object of string keys to string values; `meta` is always an object, `{}` when empty, never `null`. A store keeps whatever the write sends and returns it from every read, including `lists.summaries`. blanc has already validated the values (lengths, characters, at most 32 keys), and a store may check them again. The host merges a change to one metadata key with the stored record before it writes, so a store only ever replaces the whole `meta` object. A store returns `user` for both authors and `{}` for `meta` on records it already had before these fields existed, and never returns an empty author.
- **Stale writes.** `lists.update` and every entry of `items.update` carry `expected_updated_at`, the `updated_at` the host read before it changed the record. The field is required; a request or entry without it fails with `invalid`. The backend checks and writes in one atomic step: it replaces the record only if the stored `updated_at` still equals `expected_updated_at` (compared at microsecond precision). Otherwise it changes nothing and fails with `conflict` when the record exists, or `not_found` when it does not. `conflict` means only that: a backend never answers `conflict` because other writers are busy, but waits or retries until it can write. blanc then reads the record again and reapplies its change once. The `updated_at` blanc sends always moves forward by at least one microsecond, so every write changes the value a later write is checked against. `lists.delete` and `items.delete` carry no `expected_updated_at`.
- **Statuses.** `statuses.create` ignores `builtin` and `position`: the stored status has `builtin: false` and `position` one greater than the highest existing position, and the result is the status as stored. A duplicate `key` is `already_exists`. `statuses.all` is ordered by `(position, key)`. `statuses.delete` fails with `in_use` while any item has the status, and with `not_found` for an unknown key.
- **Built-in statuses.** `builtin_statuses` in `initialize` is the list of built-in statuses; a backend has no list of its own. On `initialize`, make sure every status in it exists: insert missing ones with `builtin: true` and the given `position`, and leave existing ones alone. Doing this on every start must be safe when several blanc processes start at once. The contract suite checks starts against a store that already has them, not several first starts of a new one.
- **Ranks.** Follow [Ranks](#ranks).
- **Retention.** Keep `archived_at` and `activity_at`, run sweeps and keep the retention settings as [Retention](#retention) says.
- **Errors.** Use the error kinds below so blanc can react to them.

## Errors

A failed request gets a JSON-RPC `error`. Domain failures use code `-32000` and put a machine-readable `kind` in `data`. `message` is shown to the user as written, so make it a short lowercase sentence such as `list "work" not found`.

| `data.kind` | Meaning |
| --- | --- |
| `not_found` | the list, item, status or subscription does not exist |
| `already_exists` | a unique name or key is taken |
| `invalid` | the request is understood but not acceptable (unknown status, unknown list, bad placement, bad value, a request beyond a limit of the backend) |
| `in_use` | the entity cannot be removed because something refers to it |
| `conflict` | `lists.update` or an entry of `items.update` was sent with an `expected_updated_at` that no longer matches, because the record changed since the host read it; never for a busy store |
| `internal` | anything else (I/O failure, bug); blanc reports it as a backend error |

When an entry of `items.create`, `items.update` or `items.delete` fails, `data` also says which: `index` is its position in the batch, counted from 0, and `id` is the item it names (left out for `items.create`, whose entries have no id). A failure that belongs to the whole request, such as an unknown `list_id` or a bad `placement` in `items.create`, or an empty batch, has neither.

```json
{"code": -32000, "message": "item 12 changed since it was read", "data": {"kind": "conflict", "index": 1, "id": 12}}
```

Protocol faults use the standard codes: `-32700` parse error (reply with `"id": null`), `-32600` invalid request (for example a second `initialize`), `-32601` method not found, `-32602` invalid params, and `-32002` not initialized. `-32800` means the request was cancelled (see below).

## Restarts, cancellation and timeouts

These are things the host does around the protocol. Only cancellation needs anything from a backend, and even that is optional.

### Restarts

When the backend process exits without being asked to (a crash, a kill, running out of memory), blanc starts it again, runs `initialize` again with the same options, and carries on. Attempts wait 100 ms, then 200 ms, 400 ms and so on up to 3 s between tries. `max_restarts` (default `5`; set it with `store.NAME.max_restarts`, `BLANC_STORE_MAX_RESTARTS` or `--store-opt max_restarts=N`) is the number of consecutive failed attempts blanc makes before giving up; `0` turns restarts off. Each attempt is logged as a warning with the attempt number, the wait and the exit status.

What callers see:

- A request that was **in flight** when the backend died fails with an error that wraps `ErrBackendRestarted` ("backend restarted while lists.create was in flight, so it may or may not have been applied"). blanc never repeats such a mutation by itself, because it cannot know whether the backend applied it before dying.
- Read requests (`lists.get`, `lists.find_by_name`, `lists.all`, `lists.summaries`, `items.get`, `items.by_lists`, `statuses.get`, `statuses.all`, `retention.get`) are repeated once, transparently, after the restart.
- Requests made **while** the backend is restarting wait for it, for as long as their own deadline allows.
- Change subscriptions are set up again with their last `scope`, and each subscriber gets a `resync` change so it reloads.
- After the last attempt fails, every request fails at once with the permanent `backend exited` error and subscriptions close.
- A backend that exits after `shutdown` is not restarted.

A backend therefore must not depend on state in memory that is not rebuilt by `initialize`: after a restart it sees a fresh `initialize` and no subscriptions.

### Cancellation

When a caller gives up on a request (its context ends or the request times out) blanc sends the notification `{"jsonrpc":"2.0","method":"$/cancel","params":{"id":<the request id>}}` and ignores whatever answer arrives later. A backend should stop working on that request as soon as it can and may answer it with error code `-32800` or not answer at all. Cancellation is best effort: a backend that does not implement it is still valid, as long as it ignores the notification as the framing rules require. A `$/cancel` for an unknown or finished request is ignored.

### Request timeout

`request_timeout` (default `30s`; a Go duration such as `500ms` or `2m`; `0` disables it) bounds every request whose caller has no earlier deadline. When it expires blanc sends `$/cancel` and fails the call with an error naming the method and the time ("lists.all timed out after 30s"). The handshake has its own separate 10 s limit.

## Change feed

Backends that can report changes set `capabilities.changes` to `true`. blanc uses the feed so a running interactive view updates when another process changes the data.

1. The host sends `changes.subscribe` with a `subscription_id` it chose (so no event can arrive before the host knows the id). Duplicate ids are `already_exists`. The host does not wait for the answer: the `changes.watch` and the requests it sends next can arrive before you answer. Start the subscription before you handle anything sent after it on the same connection, so the watch applies to it and every change committed after those requests is delivered. If you refuse the subscription, the host ends it.
2. The backend sends one `changes.event` notification for each change committed **after** the subscription started, in commit order.
3. The host sends `changes.watch` with a `scope` at any time. Apply watches one at a time, in the order they arrive: each replaces the previous scope, so applying two out of order leaves the older scope in force. A watch takes effect before the backend serves any request the host sends after it on the same connection, so a client that watches and then reads misses no change made in between. The scope decides which **item** events are delivered: those whose `list_id` or `previous_list_id` is in `scope.list_ids`, or all of them when `scope.all_lists` is true. A new subscription starts with an empty scope. Events about lists and statuses are always delivered. Filter on the backend; that is the point of the scope on a remote store.
4. `changes.unsubscribe` ends the subscription.

A `Change` has:

| Field | Value |
| --- | --- |
| `entity` | `list`, `item` or `status` |
| `op` | `created`, `updated`, `deleted` or `resync` |
| `list_id` | the list concerned: the item's list, or the list itself; `0` for statuses |
| `ref` | the id as a decimal string, or the status key |
| `list`, `item`, `status` | for `created` and `updated`, the record as stored right after the change, under the field named by `entity` |
| `previous_list_id` | for an item moved to another list, the list it left |

A `deleted` change carries only `entity`, `op`, `list_id` and `ref`. Each record carries its `updated_at`, and a record's `updated_at` never goes backwards, so a client may treat a record whose `updated_at` is not newer than the copy it holds as not news.

Every record a write creates, changes or deletes gets its own change: a batch of three items is three changes, and an item respaced by a placement (see [Ranks](#ranks)) is an `updated` change too. A move to another list is one `updated` change, with `list_id` set to the new list and `previous_list_id` to the old one, delivered to a subscriber that watches either list. `lists.delete` reports the list as `deleted`; a backend may also report each of its items as `deleted`, and a client treats a deleted list as gone with its items either way. Changes made by the subscribing blanc itself are delivered too.

The changes of a batch arrive after it commits, with no set order between the changes of different records. The changes of one record always arrive in the order they were committed.

A backend that dropped events (for example after an overflow, or when a subscriber fell too far behind) sends `{"op": "resync"}` with the other fields empty; blanc then reloads everything.

```json
{"entity": "item", "op": "updated", "list_id": 2, "ref": "7", "previous_list_id": 1, "item": {"id": 7, "list_id": 2, "title": "Write the report", "notes": "", "status": "todo", "assignee": "", "rank": "a3", "meta": {}, "created_by": "user", "updated_by": "user", "created_at": "2026-03-04T05:06:08Z", "updated_at": "2026-03-04T05:09:00Z"}}
{"entity": "item", "op": "deleted", "list_id": 2, "ref": "7"}
{"entity": "status", "op": "created", "list_id": 0, "ref": "review", "status": {"key": "review", "name": "Review", "category": "active", "builtin": false, "position": 5}}
{"entity": "", "op": "resync", "list_id": 0, "ref": ""}
```

## Example session

The host starts a store, creates a list with two items and adds a third between them. A second process is subscribed to the list. Then the host moves the third item to the top and sends a batch that fails because one item changed in the meantime, so nothing in that batch is applied.

```text
→ {"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocol_version":2,"client":{"name":"blanc","version":"1.0.0"},"options":{"dsn":"postgres://..."},"builtin_statuses":[{"key":"todo","name":"To do","category":"open","builtin":true,"position":0}]}}
← {"jsonrpc":"2.0","id":1,"result":{"protocol_version":2,"name":"postgres","capabilities":{"changes":true}}}
→ {"jsonrpc":"2.0","id":2,"method":"lists.create","params":{"list":{"id":0,"name":"Work","assignee":"","archived":false,"auto_archive":true,"auto_delete":true,"meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:07Z","updated_at":"2026-03-04T05:06:07Z"}}}
← {"jsonrpc":"2.0","id":2,"result":{"list":{"id":1,"name":"Work","assignee":"","archived":false,"auto_archive":true,"auto_delete":true,"meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:07Z","updated_at":"2026-03-04T05:06:07Z","archived_at":null,"activity_at":"2026-03-04T05:06:07Z"}}}
→ {"jsonrpc":"2.0","id":3,"method":"items.create","params":{"list_id":1,"placement":{"position":"bottom"},"items":[{"title":"Draft","notes":"","status":"todo","assignee":"","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:08Z","updated_at":"2026-03-04T05:06:08Z"},{"title":"Review","notes":"","status":"todo","assignee":"","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:08Z","updated_at":"2026-03-04T05:06:08Z"}]}}
← {"jsonrpc":"2.0","id":3,"result":{"items":[{"id":1,"list_id":1,"title":"Draft","notes":"","status":"todo","assignee":"","rank":"a0","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:08Z","updated_at":"2026-03-04T05:06:08Z"},{"id":2,"list_id":1,"title":"Review","notes":"","status":"todo","assignee":"","rank":"a1","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:08Z","updated_at":"2026-03-04T05:06:08Z"}],"respaced":[]}}
→ {"jsonrpc":"2.0","id":4,"method":"items.create","params":{"list_id":1,"placement":{"position":"after","anchor_id":1},"items":[{"title":"Edit","notes":"","status":"todo","assignee":"","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:09Z","updated_at":"2026-03-04T05:06:09Z"}]}}
← {"jsonrpc":"2.0","id":4,"result":{"items":[{"id":3,"list_id":1,"title":"Edit","notes":"","status":"todo","assignee":"","rank":"a0V","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:09Z","updated_at":"2026-03-04T05:06:09Z"}],"respaced":[]}}
→ {"jsonrpc":"2.0","id":5,"method":"items.by_lists","params":{"scope":{"list_ids":[1,99]},"filter":{}}}
← {"jsonrpc":"2.0","id":5,"result":{"lists":[{"list_id":1,"items":[{"id":1,"list_id":1,"title":"Draft","notes":"","status":"todo","assignee":"","rank":"a0","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:08Z","updated_at":"2026-03-04T05:06:08Z"},{"id":3,"list_id":1,"title":"Edit","notes":"","status":"todo","assignee":"","rank":"a0V","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:09Z","updated_at":"2026-03-04T05:06:09Z"},{"id":2,"list_id":1,"title":"Review","notes":"","status":"todo","assignee":"","rank":"a1","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:08Z","updated_at":"2026-03-04T05:06:08Z"}]},{"list_id":99,"items":[]}]}}
→ {"jsonrpc":"2.0","id":6,"method":"items.update","params":{"updates":[{"id":3,"expected_updated_at":"2026-03-04T05:06:09Z","title":"Edit","notes":"","status":"todo","assignee":"","meta":{},"created_by":"user","updated_by":"user","updated_at":"2026-03-04T05:06:10Z","placement":{"position":"top"}}]}}
← {"jsonrpc":"2.0","id":6,"result":{"items":[{"id":3,"list_id":1,"title":"Edit","notes":"","status":"todo","assignee":"","rank":"Zz","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:09Z","updated_at":"2026-03-04T05:06:10Z"}],"respaced":[]}}
→ {"jsonrpc":"2.0","id":7,"method":"items.update","params":{"updates":[{"id":1,"expected_updated_at":"2026-03-04T05:06:08Z","title":"Draft","notes":"","status":"done","assignee":"","meta":{},"created_by":"user","updated_by":"user","updated_at":"2026-03-04T05:06:11Z"},{"id":2,"expected_updated_at":"2026-03-04T05:06:00Z","title":"Review","notes":"","status":"done","assignee":"","meta":{},"created_by":"user","updated_by":"user","updated_at":"2026-03-04T05:06:11Z"}]}}
← {"jsonrpc":"2.0","id":7,"error":{"code":-32000,"message":"item 2 changed since it was read","data":{"kind":"conflict","index":1,"id":2}}}
→ {"jsonrpc":"2.0","id":8,"method":"items.get","params":{"ids":[2,42]}}
← {"jsonrpc":"2.0","id":8,"result":{"items":[{"id":2,"list_id":1,"title":"Review","notes":"","status":"todo","assignee":"","rank":"a1","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:08Z","updated_at":"2026-03-04T05:06:08Z"}]}}
→ {"jsonrpc":"2.0","id":9,"method":"items.delete","params":{"ids":[2]}}
← {"jsonrpc":"2.0","id":9,"result":null}
→ {"jsonrpc":"2.0","id":10,"method":"shutdown"}
← {"jsonrpc":"2.0","id":10,"result":null}
```

Item 1 is still `todo` after request 7, because the batch failed as a whole. Meanwhile a second process, which subscribed before request 2 and watches list 1 (`changes.watch` with `{"all_lists":false,"list_ids":[1]}`), receives one event for each change, each with the record as stored:

```text
← {"jsonrpc":"2.0","method":"changes.event","params":{"subscription_id":"sub-1","change":{"entity":"list","op":"created","list_id":1,"ref":"1","list":{"id":1,"name":"Work","assignee":"","archived":false,"auto_archive":true,"auto_delete":true,"meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:07Z","updated_at":"2026-03-04T05:06:07Z","archived_at":null,"activity_at":"2026-03-04T05:06:07Z"}}}}
← {"jsonrpc":"2.0","method":"changes.event","params":{"subscription_id":"sub-1","change":{"entity":"item","op":"created","list_id":1,"ref":"1","item":{"id":1,"list_id":1,"title":"Draft","notes":"","status":"todo","assignee":"","rank":"a0","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:08Z","updated_at":"2026-03-04T05:06:08Z"}}}}
← {"jsonrpc":"2.0","method":"changes.event","params":{"subscription_id":"sub-1","change":{"entity":"item","op":"created","list_id":1,"ref":"2","item":{"id":2,"list_id":1,"title":"Review","notes":"","status":"todo","assignee":"","rank":"a1","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:08Z","updated_at":"2026-03-04T05:06:08Z"}}}}
← {"jsonrpc":"2.0","method":"changes.event","params":{"subscription_id":"sub-1","change":{"entity":"item","op":"created","list_id":1,"ref":"3","item":{"id":3,"list_id":1,"title":"Edit","notes":"","status":"todo","assignee":"","rank":"a0V","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:09Z","updated_at":"2026-03-04T05:06:09Z"}}}}
← {"jsonrpc":"2.0","method":"changes.event","params":{"subscription_id":"sub-1","change":{"entity":"item","op":"updated","list_id":1,"ref":"3","item":{"id":3,"list_id":1,"title":"Edit","notes":"","status":"todo","assignee":"","rank":"Zz","meta":{},"created_by":"user","updated_by":"user","created_at":"2026-03-04T05:06:09Z","updated_at":"2026-03-04T05:06:10Z"}}}}
← {"jsonrpc":"2.0","method":"changes.event","params":{"subscription_id":"sub-1","change":{"entity":"item","op":"deleted","list_id":1,"ref":"2"}}}
```

## Minimal Python 3 backend (sketch)

A backend without a change feed reports `"changes": false`; blanc then runs without live updates. This sketch keeps everything in memory and implements only a few `lists.*` methods, `items.by_lists` and the retention methods to show the shape. It has no items, so its summaries count zero and every list it returns from `items.by_lists` is empty. It is not complete and is not tested by this repository.

```python
#!/usr/bin/env python3
import json
import sys
from datetime import datetime

PROTOCOL_VERSION = 2
lists = {}
next_id = 1
retention = {"archive_after_days": None, "delete_after_days": None}
INITIALIZED = False


class RpcError(Exception):
    def __init__(self, kind, message, code=-32000):
        self.kind, self.message, self.code = kind, message, code


def lists_create(p):
    global next_id
    if any(l["name"].lower() == p["list"]["name"].lower() for l in lists.values()):
        raise RpcError("already_exists", 'list "%s" already exists' % p["list"]["name"])
    created = dict(p["list"], id=next_id, archived_at=None, activity_at=p["list"]["created_at"])
    created.setdefault("auto_archive", True)
    created.setdefault("auto_delete", True)
    if created["archived"]:
        created["archived_at"] = created["updated_at"]
    lists[next_id] = created
    next_id += 1
    return {"list": created}


def lists_get(p):
    if p["id"] not in lists:
        raise RpcError("not_found", 'list "%d" not found' % p["id"])
    return {"list": lists[p["id"]]}


def lists_all(_):
    return {"lists": [lists[i] for i in sorted(lists)]}


def lists_summaries(_):
    return {"lists": [dict(lists[i], open=0, active=0, closed=0) for i in sorted(lists)]}


def items_by_lists(p):
    scope = p.get("scope") or {}
    if scope.get("all_lists") and scope.get("list_ids"):
        raise RpcError("invalid", "a scope takes list_ids or all_lists, not both")
    if scope.get("all_lists"):
        ids = [i for i in sorted(lists) if scope.get("include_archived") or not lists[i]["archived"]]
    elif scope.get("list_ids"):
        ids = list(dict.fromkeys(scope["list_ids"]))
    else:
        raise RpcError("invalid", "a scope needs list_ids or all_lists")
    return {"lists": [{"list_id": i, "items": []} for i in ids]}


def instant(ts):
    # Times compare as instants. Python keeps microseconds, which a backend must.
    whole, _, fraction = ts.rstrip("Z").partition(".")
    return datetime.fromisoformat(whole + "." + (fraction + "000000")[:6])


def lists_sweep(p):
    now, by = p.get("now"), p.get("by")
    if not now or not by:
        raise RpcError("invalid", "a sweep needs now and by")
    archived, deleted = [], []
    delete_before, idle_before = p.get("delete_archived_before"), p.get("archive_idle_before")
    for i in sorted(lists):
        l = lists[i]
        if delete_before and l["archived"] and l["auto_delete"] and instant(l["archived_at"]) < instant(delete_before):
            deleted.append(lists.pop(i))
        elif idle_before and not l["archived"] and l["auto_archive"] and instant(l["activity_at"]) < instant(idle_before):
            activity = max(l["activity_at"], now, key=instant)
            lists[i] = dict(l, archived=True, archived_at=now, updated_at=now, updated_by=by, activity_at=activity)
            archived.append({"before": l, "after": lists[i]})
    return {"archived": archived, "deleted": deleted}


def retention_get(_):
    return dict(retention)


def retention_set(p):
    present = {k: p[k] for k in retention if p.get(k) is not None}
    if any(days < 0 for days in present.values()):
        raise RpcError("invalid", "retention days must not be negative")
    retention.update(present)
    return dict(retention)


HANDLERS = {
    "lists.create": lists_create,
    "lists.get": lists_get,
    "lists.all": lists_all,
    "lists.summaries": lists_summaries,
    "items.by_lists": items_by_lists,
    "lists.sweep": lists_sweep,
    "retention.get": retention_get,
    "retention.set": retention_set,
}


def reply(msg_id, result=None, error=None):
    out = {"jsonrpc": "2.0", "id": msg_id}
    if error:
        out["error"] = error
    else:
        out["result"] = result
    sys.stdout.write(json.dumps(out) + "\n")
    sys.stdout.flush()


def initialize(msg_id, params):
    global INITIALIZED
    version = params.get("protocol_version")
    if version != PROTOCOL_VERSION:
        message = "protocol version %s is not supported; this store speaks version %d" % (version, PROTOCOL_VERSION)
        reply(msg_id, error={"code": -32000, "message": message, "data": {"kind": "invalid"}})
        return
    INITIALIZED = True
    reply(msg_id, {"protocol_version": PROTOCOL_VERSION, "name": "python-memory", "capabilities": {"changes": False}})


def main():
    for line in sys.stdin:
        msg = json.loads(line)
        method, msg_id = msg.get("method"), msg.get("id")
        if method == "initialize":
            initialize(msg_id, msg.get("params") or {})
        elif not INITIALIZED:
            if msg_id is not None:
                reply(msg_id, error={"code": -32002, "message": "initialize must be called first"})
        elif method == "shutdown":
            reply(msg_id, None)
            return
        elif method in HANDLERS:
            try:
                reply(msg_id, HANDLERS[method](msg.get("params") or {}))
            except RpcError as e:
                reply(msg_id, error={"code": e.code, "message": e.message, "data": {"kind": e.kind}})
        elif msg_id is not None:
            reply(msg_id, error={"code": -32601, "message": "method not found: %s" % method})


main()
```

Save it as `blanc-store-memory` on `PATH` (executable) and run `blanc --backend memory list ls`. A real backend must implement every method in the table.

## Testing your backend

`blanc-store-check` runs blanc's conformance suite against any backend executable. It needs no Go toolchain and no `go test`:

```sh
blanc-store-check [-v] [--run REGEX] [--option KEY=VALUE]... [--timeout DURATION] COMMAND [ARG]...
blanc-store-check --list [--run REGEX]
```

It starts `COMMAND` (with the optional `ARG`s) the way blanc does, once per connection, and runs every case from `internal/store/storetest` through it. The cases check the rules above: framing and lifecycle faults, lists, items and statuses, reading items by id and by lists, batch writes, the order in which a batch is checked and the errors of its entries, placements and the ranks they produce, placements from several connections at once, requests with tens of thousands of ids, ids that are never reused, the records in change events, the scope and order rules of the change feed, moves between lists, stale writes, text search, Unicode case folding, the built-in statuses of `initialize`, duplicate subscription ids, the protocol version, the retention times on a list, sweeps and the retention settings. The `protocol` and `version` cases start your program once more and speak to it one message at a time. The feed cases open two connections to one store, so they exercise two processes sharing data. They write from the second connection only after a request on the subscribing connection, sent after its `changes.subscribe` and `changes.watch`, has answered. A pass shows that your backend keeps the rules for the requests the cases send. Three things no run can prove: writers that place items in one list at the same moment collide only by chance, so `concurrent-placement` can miss a race; two sweeps at the same moment overlap only by chance, so `sweep-concurrent` can miss a sweep that is not atomic; and a backend that refuses a large request with `invalid` because of a limit of its own still passes `many-ids`, so choose limits that the way you use blanc stays within. Several processes starting at once against a store that already has the built-in statuses must keep its statuses and items; the suite does not race the first starts of a new store.

Three cases, `ties`, `respaced-in-batch` and `corrupt-ranks`, need ranks that no write produces: items that share a rank, ranks that are not valid keys, and empty ranks. They run only where the suite can write ranks straight into the store, as in blanc's own tests, so the checker reports them as skipped.

It prints one line per case as soon as it finishes:

```text
PASS lists (30ms)
FAIL items (12ms)
    contract.go:152: list 1 is in order [2 1], want [1 2]
SKIP ties (0ms)
1 passed, 1 failed, 1 skipped (410ms)
```

The exit status is `0` when every case passes, `1` when a case (or the run) fails, `2` for a usage error (including a `--run` that matches nothing) and `130` when interrupted. `-v` also prints the client's and the backend's logs to standard error and the output of passing cases. `--run` takes a regular expression matched against case names (`--run '^(items|feed)$'`). `--list` prints the names of the cases `--run` selects, one per line, and exits without starting a backend; `COMMAND` is optional with it. `--option` passes store options to the backend exactly as `store.NAME.KEY` would, which is where connection strings go; the options `max_restarts` and `request_timeout` are consumed by the client as usual.

### The `scratch_dir` option

Every case must start from an empty store. The tool creates a new empty directory for each case and gives its path to the backend in the option **`scratch_dir`**. blanc itself never sets it. This is an optional convention, but a backend that keeps data on disk should follow it: when `scratch_dir` is present, keep all persistent data inside it (create the directory's contents as needed) unless an explicit option such as `path` says otherwise. The connections a single case opens share the same `scratch_dir`, so they see the same data; a new case gets a new directory. A backend that talks to a server (a database, say) has no files to keep there. It can use the last element of the `scratch_dir` path, which is unique per case, as the name of a schema, database or key prefix to create on demand. It must not clear existing data when it initialises: the feed case opens a second connection to a store the first one has already written to.

`blanc-store-sqlite` follows the convention: with `scratch_dir=D` and no `path`, it uses `D/blanc.db`.

### Internals worth knowing

The suite is the Go package `internal/store/storetest`, whose cases need a `*testing.T`. The tool therefore re-runs its own executable as a test runner (`testing.Main` with `-test.v=test2json`) and reads the result lines it prints. Those lines carry a marker character, so a case's own log output can never be mistaken for a result. This keeps the check independent of `go test`, isolates a backend that crashes or hangs from the tool's output, and lets the tool kill the whole run on `--timeout` (default 5 minutes) or on Ctrl+C.

A backend in this repository can also call `storetest.Run` from its own `go test`, with a harness like the one in [Writing a store](/writing-a-store#an-in-tree-adapter) whose `Connect` returns `external.Spawn(ctx, "/path/to/your-backend", external.Config{Options: ..., Builtins: builtins}, log)`, passing on the built-in statuses the case asks for. Both packages are `internal`, which Go does not allow another module to import, so a backend in its own module uses `blanc-store-check`.

Without the tool, a quick smoke test is one line:

```sh
printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocol_version":2,"options":{},"builtin_statuses":[]}}' | ./blanc-store-yours
```
