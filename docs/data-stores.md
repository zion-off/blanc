---
title: Data stores
summary: SQLite by default, Cloudflare D1 to sync machines, and your own.
section: customizing
order: 2
---

# Data stores

A store keeps lists, items and statuses. blanc includes SQLite and uses it by default. To share lists between machines, there is a [Cloudflare D1](#cloudflare-d1) store. Any store other than SQLite is a separate program that speaks a documented protocol, so you can add one without rebuilding blanc.

## SQLite

The database is one file, `~/.local/share/blanc/blanc.db`. Several blanc processes can use it at the same time. Change the location with `path`:

```toml
[store.sqlite]
path = "~/notes/blanc.db"
```

A leading `~/` is your home directory, and a relative path is relative to the directory blanc runs in.

For one command, use `blanc --store-opt path=/tmp/test.db list ls`.

## Cloudflare D1

[blanc-d1](https://github.com/zion-off/blanc-d1) keeps lists in a Cloudflare D1 database that you host, so every machine that uses it sees the same data. A running interactive view updates when another machine changes something, without polling.

It has two parts:

- A Cloudflare Worker, which is the only thing that reads and writes the database. The [blanc-d1 repository](https://github.com/zion-off/blanc-d1) has the Worker, its migrations and the Terraform that deploys it to your Cloudflare account.
- `blanc-store-d1`, the store program that blanc runs on each machine.

Deploy the Worker first, with a token of at least 32 characters such as the output of `openssl rand -hex 32`. Then install the store program, for Linux or macOS, on each machine:

```sh
curl -fsSL https://raw.githubusercontent.com/zion-off/blanc-d1/main/install.sh | sh
```

Select it in the user config file, with the address of your Worker and its token:

```toml
backend = "d1"

[store.d1]
url = "https://blanc-d1.example.workers.dev"
token = "..."
```

`BLANC_STORE_URL` and `BLANC_STORE_TOKEN` set the same options. The address must use `https`. Anyone who has the token can read and change every list, so keep it out of project files and shared scripts. `blanc-store-d1 update` updates the store program.

Selecting D1 does not copy the lists you already have in SQLite.

## Other stores

Select another backend by name:

```sh
blanc --backend postgres list ls
```

blanc looks for a program called `blanc-store-postgres` on `PATH`. To use a program elsewhere, name it in the user config file:

```toml
backend = "postgres"

[store.postgres]
command = "/opt/blanc/postgres-store --verbose"
dsn = "postgres://localhost/todo"
```

Store options such as `dsn` are sent to the program when it starts, over its standard input. They are never put on the command line or in the environment, so secrets do not show up in the process list. A project file cannot set any option of an external store, so set them in the user config file, in `BLANC_STORE_*` environment variables or with `--store-opt`. A project file can still select any backend found on `PATH`, and `BLANC_STORE_*` variables and `--store-opt` flags go to whichever backend is selected, so keep a secret meant for one backend in that backend's `[store.NAME]` table in the user config file.

To write your own, read [Writing a store](/writing-a-store) and the [Store protocol](/store-protocol). The program `blanc-store-sqlite` is a complete working example, and `blanc-store-check` tests any store.

## Retention

The [retention](/concepts#retention) settings are kept in the store, so every machine and agent that uses it shares them. The rule itself lives in blanc: blanc works out which lists are due and asks the store to archive and delete them in one step, so a store program needs no timer of its own. Each machine remembers when it last did this for each store in `~/.local/state/blanc/sweeps/`, one small file per store. blanc removes the file of a store it hasn't done this for in 30 days, and deleting the files yourself is safe.

## When a store program crashes

blanc starts the program again, with growing waits between attempts (100 ms up to 3 s). Meanwhile:

- A change that was in flight fails with a clear error and is not repeated, because blanc cannot know whether the store applied it.
- Reads are repeated once.
- The interactive view reloads everything once the store is back.

After `max_restarts` failed attempts in a row (5 by default), every command fails with `backend exited`. A request that takes longer than `request_timeout` (30 seconds by default) is cancelled and fails with an error that names the request.

## Live updates

The interactive view updates when another process changes the data. The store reports changes, and blanc asks only for changes to the lists on screen. A store that cannot report changes still works; press `Ctrl+R` in the view to see changes made elsewhere.

## Using a store on another machine

A store program can run anywhere, as long as blanc can talk to it over standard input and output. For a remote machine, put `ssh` in front of it with a small wrapper script on the local machine:

```sh
#!/bin/sh
exec ssh -T -o BatchMode=yes myserver blanc-store-sqlite
```

Save it as `blanc-store-myserver` somewhere on `PATH`, make it executable, then:

```sh
blanc --backend myserver list ls
```

The remote machine needs the store program installed, and the SSH login must work without a password prompt. blanc reconnects if the connection drops, and the change feed is filtered on the remote side, so only changes to visible lists cross the network. This setup relies on the same protocol as any other store. It has not been tested here against a slow or unreliable network.
