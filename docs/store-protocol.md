---
title: Store protocol
summary: The JSON-RPC contract between blanc and an external store.
section: stores
order: 1
---

# blanc store protocol (version 1)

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
- A notification (a message without an `id`) never gets a reply, not even an error. Ignore notifications you do not know without replying; that is what lets newer hosts talk to older backends.
- Requests may be sent concurrently (pipelined). A backend may answer in any order and should handle requests concurrently. Match replies by `id`.
- `id` is an integer chosen by the host. Echo it exactly. A response whose request could not be parsed uses `"id": null`.

## Lifecycle

1. The host starts the program.
2. The host sends `initialize` and waits up to 10 seconds for the reply. If the reply is late, has an error, or has a different `protocol_version`, the host kills the program and fails to open the store.
3. Normal requests follow. Before `initialize` succeeds, answer every other request with error code `-32002`.
4. To stop, the host sends `shutdown`, closes the backend's standard input and waits up to 3 seconds. After that it kills the process. A backend should reply to `shutdown`, flush, and exit when standard input reaches end of file, whichever happens first.
5. If the backend exits at any other time, blanc restarts it (see [Restarts and timeouts](#restarts-cancellation-and-timeouts)). Calls that cannot be recovered fail with `backend exited (exit status N): last output: ...`.

## Types

Timestamps are RFC 3339 strings in UTC with up to nanosecond precision (`2026-03-04T05:06:07.123456Z`). A backend must keep at least microsecond precision. Identifiers of lists and items are 64-bit integers assigned by the backend.

```text
List        {id, name, assignee, archived, meta, created_by, updated_by, created_at, updated_at}
ListSummary List fields plus {open, active, closed}      // item counts by status category
Item        {id, list_id, title, notes, status, assignee, rank, meta, created_by, updated_by, created_at, updated_at}
Status      {key, name, category, builtin, position}      // category: "open" | "active" | "closed"
Filter      {statuses?: [string], assignee?: string, text?: string}
Change      {entity, op, list_id, ref}                    // entity: list|item|status, op: created|updated|deleted|resync
Scope       {all_lists: bool, list_ids: [int]}
```

## Methods

`P` is `params`, `R` is `result`. Methods that take no parameters may omit `params` or send `{}`. A request that returns nothing is answered with `"result": null`. Notifications (messages without an `id`) never get a reply, not even an error.

| Method | Params | Result |
| --- | --- | --- |
| `initialize` | `{protocol_version: 1, client: {name, version}, options: {string: string}, builtin_statuses: [Status]}` | `{protocol_version: 1, name, capabilities: {changes: bool}}` |
| `shutdown` | none | `null` |
| `lists.create` | `{list}` (`id` is 0) | `{list}` with `id` assigned |
| `lists.get` | `{id}` | `{list}` |
| `lists.find_by_name` | `{name}` | `{list}` |
| `lists.all` | none | `{lists: [List]}` |
| `lists.summaries` | none | `{lists: [ListSummary]}` |
| `lists.update` | `{list, expected_updated_at}` | `null` |
| `lists.delete` | `{id}` | `null` |
| `items.create` | `{item}` (`id` is 0) | `{item}` with `id` assigned |
| `items.get` | `{id}` | `{item}` |
| `items.by_list` | `{list_id, filter}` | `{items: [Item]}` |
| `items.update` | `{item, expected_updated_at}` | `null` |
| `items.delete` | `{id}` | `null` |
| `statuses.create` | `{status}` | `{status}` as stored |
| `statuses.get` | `{key}` | `{status}` |
| `statuses.all` | none | `{statuses: [Status]}` |
| `statuses.delete` | `{key}` | `null` |
| `changes.subscribe` | `{subscription_id}` | `{subscription_id}` |
| `changes.watch` | `{subscription_id, scope}` | `null` (the host sends it as a notification, so no reply) |
| `changes.unsubscribe` | `{subscription_id}` | `null` |
| `changes.event` (backend to host notification) | `{subscription_id, change}` | none |
| `$/cancel` (host to backend notification) | `{id}` | none |

### What a backend must guarantee

These rules are what blanc's services assume. They are checked by the contract suite (see below).

- **Ordering of items.** `items.by_list` returns items ordered by `(rank, id)`. `rank` is a string compared **bytewise** (binary or `C` collation, not locale or case-insensitive collation). Ranks use the characters `0-9A-Za-z`; with a bytewise comparison `Zz` sorts before `a0`. In PostgreSQL use `COLLATE "C"`; in MySQL use `utf8mb4_bin`. Store the rank exactly as given.
- **Case-insensitive** means Unicode simple case folding, the comparison of Go's `strings.EqualFold`: each character also matches the other members of its case-folding group, so `Work` and `work`, `Über` and `über`, and `σ`, `ς` and `Σ` are equal, while `ß` and `SS` are not. SQLite's `NOCASE` collation and `LIKE` fold only ASCII letters, so they are not enough.
- **Lists.** `name` is unique **case-insensitively**: `Work` and `work`, or `Über` and `über`, conflict (`already_exists`, also on `lists.update`). `lists.find_by_name` matches case-insensitively. `lists.all` and `lists.summaries` are ordered by `id`. `lists.update` stores `archived` and `lists.get`, `lists.all` and `lists.summaries` return it; archived lists are still returned by `lists.all` and `lists.summaries`, and the front ends decide what to show. `lists.delete` also deletes the list's items. `lists.update` replaces `meta` and `updated_by`, and never changes `created_by` or `created_at`.
- **Summaries.** `lists.summaries` returns every list, including empty ones, with `open`, `active` and `closed` set to the number of its items whose status has that category.
- **Items.** `items.create` fails with `invalid` if the list or the status does not exist. `items.update` fails with `not_found` for an unknown id and `invalid` for an unknown status, and replaces `list_id`, `title`, `notes`, `status`, `assignee`, `rank`, `meta`, `created_by`, `updated_by` and `updated_at` (it never changes `created_at`). `created_by` changes when `blanc item edit --created-by` reassigns the creator of an item, so a backend must store the `created_by` it receives. A changed `list_id` moves the item to another list and fails with `invalid` if that list does not exist; the backend must then report an `item` `updated` change for both the old and the new list, so subscribers of either list reload. `filter.statuses` matches any of the given status keys; `filter.assignee` matches case-insensitively; `filter.text` matches items whose title or notes contain the text as a substring, ignoring case; an absent filter matches everything.
- **Authorship and metadata.** `created_by` and `updated_by` are non-empty single-line strings and `meta` is an object of string keys to string values; `meta` is always an object, `{}` when empty, never `null`. A store keeps whatever the create request sends and returns it from every read, including `lists.summaries`. blanc has already validated the values (lengths, characters, at most 32 keys), and a store may check them again. The host merges a change to one metadata key with the stored record before it writes, so a store only ever replaces the whole `meta` object. A store returns `user` for both authors and `{}` for `meta` on records it already had before these fields existed, and never returns an empty author.
- **Stale writes.** `lists.update` and `items.update` carry `expected_updated_at`, the `updated_at` the host read before it changed the record. The field is required; a request without it fails with `invalid`. The backend checks and writes in one atomic step: it replaces the record only if the stored `updated_at` still equals `expected_updated_at` (compared at microsecond precision). Otherwise it changes nothing and fails with `conflict` when the record exists, or `not_found` when it does not. blanc then reads the record again and reapplies its change once. The `updated_at` blanc sends always moves forward by at least one microsecond, so every write changes the value a later write is checked against.
- **Statuses.** `statuses.create` ignores `builtin` and `position`: the stored status has `builtin: false` and `position` one greater than the highest existing position. A duplicate `key` is `already_exists`. `statuses.all` is ordered by `(position, key)`. `statuses.delete` fails with `in_use` while any item has the status, and with `not_found` for an unknown key.
- **Built-in statuses.** On `initialize`, make sure every status in `builtin_statuses` exists (insert missing ones with `builtin: true` and the given `position`; leave existing ones alone). Doing this on every start must be safe when several blanc processes start at once. The contract suite checks starts against a store that already has them, not several first starts of a new one.
- **Errors.** Use the error kinds below so blanc can react to them.

## Errors

A failed request gets a JSON-RPC `error`. Domain failures use code `-32000` and put a machine-readable `kind` in `data`. `message` is shown to the user as written, so make it a short lowercase sentence such as `list "work" not found`.

| `data.kind` | Meaning |
| --- | --- |
| `not_found` | the list, item, status or subscription does not exist |
| `already_exists` | a unique name or key is taken |
| `invalid` | the request is understood but not acceptable (unknown status, unknown list, bad value) |
| `in_use` | the entity cannot be removed because something refers to it |
| `conflict` | `lists.update` or `items.update` was sent with an `expected_updated_at` that no longer matches, because the record changed since the host read it |
| `internal` | anything else (I/O failure, bug); blanc reports it as a backend error |

Protocol faults use the standard codes: `-32700` parse error (reply with `"id": null`), `-32600` invalid request (for example a second `initialize`), `-32601` method not found, `-32602` invalid params, and `-32002` not initialized. `-32800` means the request was cancelled (see below).

## Restarts, cancellation and timeouts

These are things the host does around the protocol. Only cancellation needs anything from a backend, and even that is optional.

### Restarts

When the backend process exits without being asked to (a crash, a kill, running out of memory), blanc starts it again, runs `initialize` again with the same options, and carries on. Attempts wait 100 ms, then 200 ms, 400 ms and so on up to 3 s between tries. `max_restarts` (default `5`; set it with `store.NAME.max_restarts`, `BLANC_STORE_MAX_RESTARTS` or `--store-opt max_restarts=N`) is the number of consecutive failed attempts blanc makes before giving up; `0` turns restarts off. Each attempt is logged as a warning with the attempt number, the wait and the exit status.

What callers see:

- A request that was **in flight** when the backend died fails with an error that wraps `ErrBackendRestarted` ("backend restarted while lists.create was in flight, so it may or may not have been applied"). blanc never repeats such a mutation by itself, because it cannot know whether the backend applied it before dying.
- Read requests (`*.get`, `lists.find_by_name`, `*.all`, `lists.summaries`, `items.by_list`) are repeated once, transparently, after the restart.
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

Backends that can report changes set `capabilities.changes` to `true`. blanc uses the feed so a running TUI updates when another process changes the data.

1. The host sends `changes.subscribe` with a `subscription_id` it chose (so no event can arrive before the host knows the id). Duplicate ids are `already_exists`.
2. The backend sends one `changes.event` notification for each change committed **after** the subscription started, in commit order.
3. The host sends `changes.watch` with a `scope` at any time. Apply watches one at a time, in the order they arrive: each replaces the previous scope, so applying two out of order leaves the older scope in force. The scope decides which **item** events are delivered: those with `list_id` in `scope.list_ids`, or all of them when `scope.all_lists` is true. A new subscription starts with an empty scope. Events about lists and statuses are always delivered. Filter on the backend; that is the point of the scope on a remote store.
4. `changes.unsubscribe` ends the subscription.

A `Change` has `entity` (`list`, `item` or `status`), `op` (`created`, `updated` or `deleted`), `list_id` (the list concerned; `0` for statuses) and `ref` (the id as a decimal string, or the status key). Changes made by the subscribing blanc itself are delivered too. A backend that dropped events (for example after an overflow) sends `{"op": "resync"}` with the other fields empty; blanc then reloads everything.

## Example session

```text
→ {"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocol_version":1,"client":{"name":"blanc","version":"1.0.0"},"options":{"dsn":"postgres://..."},"builtin_statuses":[{"key":"todo","name":"To do","category":"open","builtin":true,"position":0}]}}
← {"jsonrpc":"2.0","id":1,"result":{"protocol_version":1,"name":"postgres","capabilities":{"changes":true}}}
→ {"jsonrpc":"2.0","id":2,"method":"lists.create","params":{"list":{"id":0,"name":"Work","assignee":"","archived":false,"created_at":"2026-03-04T05:06:07Z","updated_at":"2026-03-04T05:06:07Z"}}}
← {"jsonrpc":"2.0","id":2,"result":{"list":{"id":1,"name":"Work","assignee":"","archived":false,"created_at":"2026-03-04T05:06:07Z","updated_at":"2026-03-04T05:06:07Z"}}}
→ {"jsonrpc":"2.0","id":3,"method":"lists.get","params":{"id":99}}
← {"jsonrpc":"2.0","id":3,"error":{"code":-32000,"message":"list \"99\" not found","data":{"kind":"not_found"}}}
→ {"jsonrpc":"2.0","id":4,"method":"changes.subscribe","params":{"subscription_id":"sub-1"}}
← {"jsonrpc":"2.0","id":4,"result":{"subscription_id":"sub-1"}}
→ {"jsonrpc":"2.0","method":"changes.watch","params":{"subscription_id":"sub-1","scope":{"all_lists":false,"list_ids":[1]}}}
← {"jsonrpc":"2.0","method":"changes.event","params":{"subscription_id":"sub-1","change":{"entity":"item","op":"created","list_id":1,"ref":"7"}}}
→ {"jsonrpc":"2.0","id":5,"method":"shutdown"}
← {"jsonrpc":"2.0","id":5,"result":null}
```

## Minimal Python 3 backend (sketch)

A backend without a change feed reports `"changes": false`; blanc then runs without live updates. This sketch keeps everything in memory and implements only a few `lists.*` methods to show the shape. It has no items, so its summaries count zero. It is not complete and is not tested by this repository.

```python
#!/usr/bin/env python3
import json
import sys

lists = {}
next_id = 1
INITIALIZED = False


class RpcError(Exception):
    def __init__(self, kind, message, code=-32000):
        self.kind, self.message, self.code = kind, message, code


def lists_create(p):
    global next_id
    if any(l["name"].lower() == p["list"]["name"].lower() for l in lists.values()):
        raise RpcError("already_exists", 'list "%s" already exists' % p["list"]["name"])
    created = dict(p["list"], id=next_id)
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


HANDLERS = {
    "lists.create": lists_create,
    "lists.get": lists_get,
    "lists.all": lists_all,
    "lists.summaries": lists_summaries,
}


def reply(msg_id, result=None, error=None):
    out = {"jsonrpc": "2.0", "id": msg_id}
    if error:
        out["error"] = error
    else:
        out["result"] = result
    sys.stdout.write(json.dumps(out) + "\n")
    sys.stdout.flush()


def main():
    global INITIALIZED
    for line in sys.stdin:
        msg = json.loads(line)
        method, msg_id = msg.get("method"), msg.get("id")
        if method == "initialize":
            INITIALIZED = True
            reply(msg_id, {"protocol_version": 1, "name": "python-memory", "capabilities": {"changes": False}})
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
```

It starts `COMMAND` (with the optional `ARG`s) the way blanc does, once per connection, and runs every case from `internal/store/storetest` through it: lists, items, statuses, moving items between lists, text search, Unicode case folding, stale writes, the change feed (that case opens two connections to one store, so it exercises two processes sharing data) and the remaining rules above: item rules, list order, deleting a missing status, the destination list of a move, duplicate subscription ids, and several processes starting at once against a store that already has the built-in statuses, which must keep its statuses and items; the suite does not race the first starts of a new store. It prints one line per case as soon as it finishes:

```text
PASS lists (30ms)
FAIL items (12ms)
    contract.go:152: position 0 = "third", want id 5
2 passed, 1 failed (410ms)
```

The exit status is `0` when every case passes, `1` when a case (or the run) fails, `2` for a usage error (including a `--run` that matches nothing) and `130` when interrupted. `-v` also prints the client's and the backend's logs to standard error and the output of passing cases. `--run` takes a regular expression matched against case names (`--run '^(items|feed)$'`). `--option` passes store options to the backend exactly as `store.NAME.KEY` would, which is where connection strings go; the options `max_restarts` and `request_timeout` are consumed by the client as usual.

### The `scratch_dir` option

Every case must start from an empty store. The tool creates a new empty directory for each case and gives its path to the backend in the option **`scratch_dir`**. blanc itself never sets it. This is an optional convention, but a backend that keeps data on disk should follow it: when `scratch_dir` is present, keep all persistent data inside it (create the directory's contents as needed) unless an explicit option such as `path` says otherwise. The connections a single case opens share the same `scratch_dir`, so they see the same data; a new case gets a new directory. A backend that talks to a server (a database, say) has no files to keep there. It can use the last element of the `scratch_dir` path, which is unique per case, as the name of a schema, database or key prefix to create on demand. It must not clear existing data when it initialises: the feed case opens a second connection to a store the first one has already written to.

`blanc-store-sqlite` follows the convention: with `scratch_dir=D` and no `path`, it uses `D/blanc.db`.

### Internals worth knowing

The suite is the Go package `internal/store/storetest`, whose cases need a `*testing.T`. The tool therefore re-runs its own executable as a test runner (`testing.Main` with `-test.v=test2json`) and reads the result lines it prints. Those lines carry a marker character, so a case's own log output can never be mistaken for a result. This keeps the check independent of `go test`, isolates a backend that crashes or hangs from the tool's output, and lets the tool kill the whole run on `--timeout` (default 5 minutes) or on Ctrl+C.

A backend in this repository can also call `storetest.Run` from its own `go test`, passing a function that returns `external.Spawn(ctx, "/path/to/your-backend", external.Config{Options: ...}, log)`. Both packages are `internal`, which Go does not allow another module to import, so a backend in its own module uses `blanc-store-check`.

Without the tool, a quick smoke test is one line:

```sh
printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocol_version":1,"options":{},"builtin_statuses":[]}}' | ./blanc-store-yours
```
