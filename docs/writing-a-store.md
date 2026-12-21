---
title: Writing a store
summary: Add a backend in Go or as an external program.
section: stores
order: 0
---

# Writing a store

There are two ways to add a data store.

| | In-tree adapter | External program |
| --- | --- | --- |
| Language | Go | Anything |
| Rebuild blanc | Yes | No |
| Interface | The ports in `internal/app/ports.go` | The [store protocol](/store-protocol) over standard input and output |
| Test with | `storetest.Run` | `blanc-store-check` |

Prefer an external program unless the store has to be part of the `blanc` binary. SQLite is built in. It is also available as the external program `blanc-store-sqlite`, which is the best example to read.

## An external program

1. Read the [store protocol](/store-protocol). It is the whole contract.
2. Implement every method in the table, in any language. The Python sketch in the protocol shows the shape of the main loop.
3. Port the rank algorithm in `internal/rank`, which places items in a list, and check your port against the test vectors in `internal/rank/testdata` (see [Ranks](/store-protocol#ranks)).
4. Put the program on `PATH` as `blanc-store-NAME`, or point `store.NAME.command` at it.
5. Test it:

```sh
blanc-store-check ./blanc-store-yours
blanc-store-check --option dsn=postgres://localhost/test ./blanc-store-yours
```

The checker starts your program the way blanc does, once per connection, and runs every case of the contract suite through it. A passing run means that your store keeps the rules the cases check, which are the rules blanc's services rely on (see [What the suite checks](#what-the-suite-checks)). It is the same suite that tests the built-in adapters.

If your store keeps data on disk, follow the `scratch_dir` convention described in the protocol, so that every test case starts empty.

Inside this repository, the `internal/store/external/server` package implements the server side of the protocol, and `cmd/blanc-store-sqlite` is a short program on top of it. Go does not allow another module to import blanc's `internal` packages, so a store in its own module, even one written in Go, implements the protocol itself and is tested with `blanc-store-check`.

## An in-tree adapter

An adapter implements `app.Store`:

- `ListRepository`, `StatusRepository`: CRUD, plus `FindByName` and `Summaries`. `Update` on a list and `Create` on a status return the record as stored.
- `ItemRepository`: the item methods of the protocol. Items are read by id and by lists with a `domain.ItemFilter`, and written in batches that apply all or nothing. A failed entry is a `*domain.BatchError` naming its index and id. Writes that place items work out the ranks with `domain.Placement.Plan` in the same transaction.
- `RetentionRepository`: `Get` and `Set` keep the retention settings, and `Sweep` runs a `domain.Sweep` in one transaction and returns the lists it archived and deleted as that transaction read and wrote them, as `lists.sweep` does. A list's `ArchivedAt` and `ActivityAt` are the store's to keep, in every write that touches the list or its items (see [Retention](/store-protocol#retention)).
- `ChangeFeed`: `Subscribe` returns a `Subscription` with a `Changes()` channel, `Watch(scope)` and `Close()`. Each `domain.Change` carries the stored record.

Before it applies a request, a store runs the check for it from `internal/domain`: `ValidateItemsGet`, `ValidateItemsCreate`, `ValidateItemsUpdate`, `ValidateItemsDelete`, `ValidateListUpdate`, `ValidateSweep` or `ValidateRetentionPatch`, and `ListScope.Validate` for `ByLists`. Then every store rejects the same requests and names the same entry.

Register it with the registry in `internal/bootstrap`:

```go
registry.Register(mystore.Name, mystore.Factory(dirs))
```

A factory receives a `store.Spec`, which holds the store options and the built-in statuses the store must have, and a logger, and returns an `app.Store`.

Run the contract suite from your package tests:

```go
func TestContract(t *testing.T) {
    storetest.Run(t, func(t *testing.T, builtins []domain.Status) storetest.Harness {
        path := filepath.Join(t.TempDir(), "test.db")
        connect := func(t *testing.T) app.Store {
            st, err := mystore.Open(context.Background(), path, builtins, slog.Default())
            if err != nil {
                t.Fatal(err)
            }
            t.Cleanup(func() { st.Close() })
            return st
        }
        return storetest.Harness{Connect: connect}
    })
}
```

The outer function creates an empty store for one case, with the built-in statuses the case asks for. `Connect` opens a connection to it; the feed cases call it twice to check that two connections to one store see each other's changes. They write from the second connection only after a request on the subscribing connection has answered, since a store orders requests only within one connection. A harness can also set `WriteRanks`, which writes ranks straight into the store so that cases such as `ties` can set up ranks no write produces, and `Probe`, which starts a store program once more and speaks to it one message at a time. Cases that need one of them are skipped without it.

## What the suite checks

| Case | Covers |
| --- | --- |
| `lists` | Unique names ignoring case, lookup, the archived flag, `lists.update` returning the stored list and keeping `created_at`, summaries, deletion that removes items |
| `items` | Creation, ordering by `(rank, id)` with bytewise ranks, updates that keep the rank, filters by status and assignee |
| `statuses` | Built-in statuses, custom statuses and the stored status `statuses.create` returns, `in_use` and `not_found` errors |
| `feed` | Change delivery in commit order, scope filtering, two connections to one store |
| `moves` | Moving an item to the bottom of another list, reported as one change that names both lists to a subscriber of the old one |
| `search` | Case-insensitive text search across titles and notes |
| `folding` | Unicode case folding in list names, lookup by name, the assignee filter and text search, with `ß` and `SS` not equal |
| `conflicts` | Updates checked against the `updated_at` the caller read: `conflict` when it is stale, `not_found` when the record is gone, two connections to one store |
| `item-rules` | `invalid` for an unknown status on create, `not_found` for an unknown id on update, `created_at` kept on update, the stored item returned |
| `list-order` | `lists.all` ordered by `id` |
| `missing-status` | `not_found` when deleting an unknown status |
| `move-target` | A subscriber of the destination list hears about a move |
| `duplicate-subscription` | Concurrent `changes.subscribe` calls with one id: exactly one succeeds, the rest are `already_exists` (only through the protocol, so in-tree Go stores skip it) |
| `builtin-reseed` | Several processes starting at once against an existing store keep its statuses and items |
| `builtin-statuses` | A new store has exactly the built-in statuses of `initialize` and none of its own, ordered by position and then key |
| `authorship` | Authors and metadata stored as sent and returned by every read |
| `by-lists` | `items.by_lists` with `list_ids` (order of first appearance, duplicates once, unknown and empty lists with no items, archived lists included) and `all_lists` (order by id, archived lists only on request), filters, and `invalid` scopes |
| `items-get` | `items.get` in the order asked, missing ids left out, duplicates once, `invalid` for no ids |
| `create-batch` | Several items created in order, all or nothing, the index of a failed entry, `invalid` for an unknown list or no items |
| `update-batch` | Results in order, moves within and between lists, all or nothing, the index and id of a failed entry, a repeated id, entries that see the ones before them |
| `delete-batch` | All or nothing, `not_found` naming the entry, a repeated id, no ids |
| `placement` | The ranks of `rank.Place` for creates and moves at every position, within a list and to another list, and `invalid` for bad anchors, an anchor in the list a moved item leaves, and an item placed next to itself |
| `ties` | Respacing tied ranks, the `respaced` result and its `updated_at`, and a change for each respaced item (needs `WriteRanks`) |
| `feed-records` | Each change carries the record as stored, a delete carries none, a batch reports every record, a move names the old list |
| `version` | `initialize` with another protocol version fails with `invalid` (needs `Probe`) |
| `protocol` | The framing and lifecycle faults and their codes, and no reply to a notification (needs `Probe`) |
| `many-ids` | `items.get` and `items.by_lists` with 40,000 ids and batch writes of 500 entries, served, or refused as a whole with `invalid` |
| `concurrent-placement` | Items placed at the top of one list from three connections at once: every write succeeds and no two items share a rank |
| `fresh-ids` | A new list or item never gets the id of a deleted one, on the same connection or a new one |
| `feed-rules` | A new subscription hears no items, list and status changes reach any scope, a subscriber hears its own changes, a move is exactly one change, a deleted list is reported |
| `watch-order` | A subscription and a watch apply before the requests sent after them on the same connection, though blanc does not wait for the answer to `changes.subscribe` |
| `batch-checks` | A batch is checked as a whole first, naming its first malformed entry, and then applied, naming the first entry that fails; through the protocol also an entry with no `expected_updated_at`, `items.create` without a placement and `all_lists` with an empty `list_ids` |
| `respaced-in-batch` | An entry that edits an item an earlier entry respaced: checked against the item as it was before the batch, its `updated_at` never going backwards, the same record in `items` and `respaced` (needs `WriteRanks`) |
| `activity` | `activity_at` set to `created_at`, raised by list updates and by creating, updating, moving (both lists) and deleting items, never lowered, and no change for a raise alone; times compare as instants, even within one second |
| `archived-at` | `archived_at` set by archiving, kept while the list stays archived, cleared by unarchiving, and ignored when a write sends it |
| `retention-switches` | `auto_archive` and `auto_delete` on when left out and stored as sent, in every read, summaries and change events included |
| `sweep-archive` | A sweep archives only idle lists that are not archived and have `auto_archive`, stamps them with `now` and `by`, and returns each in id order as it was and as a following read returns it; a cut-off later in the same second counts |
| `sweep-delete` | A sweep deletes only archived lists with `auto_delete` archived before the cut-off, with their items, and returns each in id order as it was just before |
| `sweep-cutoffs` | A cut-off left out turns its rule off, and a sweep without `now` or `by` is `invalid` |
| `sweep-feed` | Each list a sweep archives or deletes reaches subscribers as a change |
| `sweep-concurrent` | Sweeps from two connections at once archive or delete each list exactly once, and each list is in the result of the sweep that changed it |
| `retention-settings` | `retention.get` is `null` until set, `retention.set` replaces only the values sent and stores `0`, and a negative value is `invalid` and stores nothing |
| `corrupt-ranks` | A placement beside a rank that is not a valid key fails with `internal`, the item can still be moved away, a tie of such ranks gets fresh ones, and an empty rank counts as an open end (needs `WriteRanks`) |
