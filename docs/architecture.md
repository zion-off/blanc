---
title: Architecture
summary: How the parts of blanc fit together and what happens when a command runs.
section: developing
order: 0
---

# Architecture

blanc is a small core with adapters around it. The core holds the rules (what a list or an item is) and the use cases (add an item, move it, finish it). It knows nothing about terminals, files or databases. Everything that talks to the outside world is an adapter that plugs into the core.

## The big picture

An arrow means "depends on". Everything points toward the core, and nothing in the core points out.

```mermaid
flowchart TD
    CLI["Command line"] --> Services
    TUI["Interactive view"] --> Services
    Services["Use cases<br/>Lists, Items, Statuses"] --> Ports
    Services --> Domain
    Ports["Ports<br/>repositories, change feed, event sink,<br/>suggestion source, action provider,<br/>change checker"] --> Domain
    Domain["Domain<br/>entities, rules, events"]
    SQLite["SQLite store"] --> Ports
    External["External store client"] --> Ports
    Hooks["Hook runner"] --> Ports
    Plugins["Plugin runner"] --> Ports

    class CLI,TUI front
    class Services,Ports,Domain core
    class SQLite,External,Hooks,Plugins adapter
```

Both front ends call the same use cases, so the command line and the interactive view cannot disagree about a rule. The interactive view does not run `blanc` as a subprocess.

A store implements the repository ports. The core never imports a store, which is why a new store needs no change to anything else. The hook runner is an adapter too: it implements the event sink port and receives every domain event.

The plugin runner is another. It implements the event sink, the suggestion source, the action provider and the change checker, and runs a plugin program once for each call. The core never learns that a suggestion, an action or a refusal came from a separate program. The [Plugin protocol](/plugin-protocol) page has the details.

## How the pieces are wired

One package, `bootstrap`, knows about all of them. It reads the configuration, picks a store, starts hooks and plugins, and builds the use cases.

```mermaid
flowchart LR
    Flags["Flags"] --> Config
    Env["Environment"] --> Config
    Project[".blanc/config.toml"] --> Config
    User["User config.toml"] --> Config
    Config --> Bootstrap

    Bootstrap --> Registry["Store registry"]
    Registry --> Builtin["SQLite<br/>(in process)"]
    Registry --> Program["External program<br/>(blanc-store-NAME)"]
    Bootstrap --> Runner["Hook runner"]
    Bootstrap --> Plugins["Plugin runner"]
    Bootstrap --> Services["Use cases"]
    Runner -. "event sink" .-> Services
    Plugins -. "event sink, suggestions, actions, checks" .-> Services

    class Flags,Env,Project,User front
    class Config,Bootstrap,Services core
    class Registry,Builtin,Program,Runner,Plugins adapter
```

The registry knows the built-in store by name. Any other name falls back to looking for a program called `blanc-store-NAME`. Flags win over the environment, which wins over the project file, which wins over the user file.

## What happens when you run a command

Take `blanc item done 12`. The CLI opens a session, makes one change, prints a confirmation and closes the session:

```mermaid
sequenceDiagram
    participant CLI
    participant Boot as Bootstrap
    participant Items as Items use case
    participant Plugins as Plugin runner
    participant Store
    participant Hooks as Hook runner

    CLI->>Boot: open session
    Boot->>Store: open backend
    Boot->>Hooks: start runner
    Boot-->>CLI: services
    CLI->>Items: read item 12
    Items->>Store: get item 12
    CLI->>Items: set it to done
    Items->>Items: validate
    Items->>Plugins: check the change (item.updated)
    Plugins-->>Items: no refusal
    Items->>Store: save item
    Items->>Hooks: item.status_changed
    Hooks-)Hooks: run matching commands
    Items-->>CLI: updated item
    CLI->>Boot: close session
    Boot->>Hooks: wait for running hooks
    Boot->>Store: close
```

The use case validates first, so a store only ever sees values that passed the domain rules. Then the plugins that check the change can refuse it, and a refused change is never saved. The save carries the time the item was read: if another process changed the item since, the store refuses, and the use case reads the item again, checks the change again and saves once more. The event goes out after the save succeeds. `blanc item done 12 13 14` works the same way with one read and one save for all three items, which change together or not at all. Closing the session waits for hooks that are still running.

## Live updates

Several blanc processes can share one store. The interactive view stays current without polling, and it asks only for changes to the lists it shows.

```mermaid
sequenceDiagram
    participant View as Interactive view
    participant Store
    participant Script as A script

    View->>Store: subscribe
    View->>Store: watch lists 1 and 3
    Script->>Store: add item to list 3
    Store->>Store: record the change
    Store-)View: item created in list 3, with the item
    View->>View: add the item to list 3
    Script->>Store: add item to list 7
    Note over Store,View: List 7 is not on screen,<br/>so nothing is sent
```

Each change carries the record as the store saved it, so the view updates its copy without asking the store again. After its own writes, the view shows the records each write returns, so the changes it made itself arrive with nothing new and change nothing. When it starts, it subscribes and watches every list first, then reads the lists, the statuses and the items of every list at the same time, so the reads take one round trip and no change made while it starts is lost. A view of a few lists reads the items of every list at start too, which keeps it to one round trip. Changes to lists and statuses always arrive, whatever the scope. If a store drops events, it sends a `resync` change and the view reloads everything.

The SQLite store records each change in a table with triggers, so a change made by any process is visible to the others, and it watches the database file instead of polling. External stores report changes over the protocol.

## External stores

A store that is not built in runs as a child process. blanc talks to it with JSON-RPC over standard input and output and keeps it alive.

```mermaid
flowchart LR
    Services["Use cases"] --> Client["External store client"]
    Client -- "JSON-RPC over stdin and stdout" --> Program["Store program"]
    Program --> Data[("Your database")]
    Supervisor["Supervisor"] -. "restarts with backoff" .-> Program
    Client --- Supervisor
```

If the program exits, the supervisor starts it again and replays the handshake. A write that was in flight fails and is never repeated, because blanc cannot know whether the store applied it. Reads are repeated once. After the configured number of failed attempts, every request fails with `backend exited`. The [Store protocol](/store-protocol) page has the details.

## Logging

All components log through `log/slog`, with the component name on every line. The services also put the author of the running command on every line, and log the metadata keys an update set or removed, never their values. The log level and file come from the configuration. A log line shows which backend was opened, which hook ran, and which store request failed or was restarted. The plugin runner writes one line for each call, with the plugin, the verb, the plugin's version, the duration and the outcome. At debug level it also writes each progress report a plugin prints, with the plugin, the verb and the action. For each checked change it writes one more line at debug level, with the record, how many plugins checked it, how many refused or failed, and how long the checks took. It never logs metadata values, the input it sends to a plugin or the environment a plugin runs with. Of a plugin's output it logs the progress reports, and the first 80 characters of a report it drops.
