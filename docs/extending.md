---
title: Extending blanc
summary: Plugins, new commands, front ends and event sinks.
section: developing
order: 2
---

# Extending blanc

Most additions touch only the edges: a command goes in `internal/cli`, a front end in its own package, a store behind the `Store` port. None of them need changes to the domain or the use cases.

## A plugin

A plugin needs no change to blanc at all. It is a program in any language that owns a namespace of assignees, such as `claude:abc`. blanc offers its assignees when you assign work, sends it the changes to the items and lists assigned to them, and shows its actions in the menus of those items and lists and on the command line. The plugin can also refuse a change before blanc saves it. Enable it with `plugins = ["NAME"]` in the user config. `blanc config show` lists each plugin with its version, its subscriptions and the events it checks. See [Plugin protocol](/plugin-protocol).

## A new command

Commands live in `internal/cli`. A command is a small type that implements the `Command` interface:

```go
type Command interface {
    Spec() Spec
    Bind(fs *pflag.FlagSet)
    Run(ctx context.Context, call *Call) error
}
```

- `Spec` gives the name (for example `item done`), the argument synopsis, a one-line summary and the minimum and maximum number of arguments. Help text and usage errors come from it.
- `Bind` declares the command's own flags.
- `Run` does the work. The `Call` it receives gives access to the services, the resolved configuration, the output helpers (`WriteTable`, `WriteJSON`, `Result`) and the confirmation and notice helpers that respect `--quiet` and the terminal.

Add the command to `DefaultRegistry` in `internal/cli/registry.go`. Because the registry is built from factories, tests can build their own registry with only the commands they need.

Update `man/blanc.1` and the [command line page](/command-line) too. A test checks that the help text and the man page agree.

## A new front end

A front end is any program that builds an `app.Services` and uses it. `internal/cli` and `internal/tui` are two. To write a third, such as an HTTP server or a tool server, reuse `internal/bootstrap` to open a session:

```go
session, err := opener.Open(ctx, cfg, log)
if err != nil {
    return err
}
defer session.Close()
services := session.Services
```

Because front ends share the services, they share validation, ordering, hooks and the change feed. A new front end does not need its own copy of any rule.

## An event sink

Anything that should react to changes can implement `app.EventSink`:

```go
type EventSink interface {
    Publish(ctx context.Context, events ...domain.Event)
}
```

Each call carries the events of one change: two for a status change (`item.updated`, then `item.status_changed`), one for any other. A command that changes several items calls it once per item.

Pass it with `app.WithEventSink(sink)` when building the services. The hook runner and the plugin runner are sinks. An audit log, a metrics counter or a webhook sender would be another. A sink is called after the change succeeded, and it must not block for long. Hand slow work to another goroutine, as the hook runner does.

## A new setting

Settings are parsed in `internal/config`. Add the field to the file type, validate it there, merge it in the layer code with the correct precedence, and decide whether a project file may set it. Settings that can run programs or write files must not be accepted from project files. Then add the setting to `blanc config show` so that it is visible.

## A new store

See [Writing a store](/writing-a-store).
