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

The checker starts your program the way blanc does, once per connection, and runs every case of the contract suite through it. A passing run means that blanc's services work with your store. It is the same suite that tests the built-in adapters.

If your store keeps data on disk, follow the `scratch_dir` convention described in the protocol, so that every test case starts empty.

Inside this repository, the `internal/store/external/server` package implements the server side of the protocol, and `cmd/blanc-store-sqlite` is a short program on top of it. Go does not allow another module to import blanc's `internal` packages, so a store in its own module, even one written in Go, implements the protocol itself and is tested with `blanc-store-check`.

## An in-tree adapter

An adapter implements `app.Store`:

- `ListRepository`, `StatusRepository`: CRUD, plus `FindByName` and `Summaries`.
- `ItemRepository`: the item methods of the protocol. Items are read by id and by lists with a `domain.ItemFilter`, and written in batches that apply all or nothing. Writes that place items call `rank.Place` in the same transaction.
- `ChangeFeed`: `Subscribe` returns a `Subscription` with a `Changes()` channel, `Watch(scope)` and `Close()`.

Register it with the registry in `internal/bootstrap`:

```go
registry.Register(mystore.Name, mystore.Factory(dirs))
```

A factory receives the store options as `store.Options` and a logger, and returns an `app.Store`.

Run the contract suite from your package tests:

```go
func TestContract(t *testing.T) {
    storetest.Run(t, func(t *testing.T) storetest.Connect {
        path := filepath.Join(t.TempDir(), "test.db")
        return func(t *testing.T) app.Store {
            st, err := mystore.Open(context.Background(), path, slog.Default())
            if err != nil {
                t.Fatal(err)
            }
            t.Cleanup(func() { st.Close() })
            return st
        }
    })
}
```

The outer function creates an empty store for one case. The inner function opens a connection to it. The `feed` case calls it twice to check that two connections to one store see each other's changes.

## What the suite checks

| Case | Covers |
| --- | --- |
| `lists` | Unique names ignoring case, lookup, the archived flag, summaries, deletion that removes items |
| `items` | Creation, ordering by `(rank, id)`, updates, filters by status, assignee and text |
| `statuses` | Built-in statuses, custom statuses, `in_use` and `not_found` errors |
| `feed` | Change delivery in commit order, scope filtering, two connections to one store |
| `moves` | Moving an item to another list and reporting one change that names both lists |
| `search` | Case-insensitive text search across titles and notes |
| `folding` | Unicode case folding in list names, lookup by name, the assignee filter and text search |
| `conflicts` | Updates checked against the `updated_at` the caller read: `conflict` when it is stale, `not_found` when the record is gone, two connections to one store |
| `item-rules` | `invalid` for an unknown status on create, `not_found` for an unknown id on update, `created_at` kept on update |
| `list-order` | `lists.all` ordered by `id` |
| `missing-status` | `not_found` when deleting an unknown status |
| `move-target` | A subscriber of the destination list hears about a move |
| `duplicate-subscription` | Concurrent `changes.subscribe` calls with one id: exactly one succeeds, the rest are `already_exists` (only through the protocol, so in-tree Go stores skip it) |
| `builtin-reseed` | Several processes starting at once against an existing store keep its statuses and items |
