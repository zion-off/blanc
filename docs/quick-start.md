---
title: Quick start
summary: Create a list, add items and finish them in five minutes.
section: getting-started
order: 2
---

# Quick start

This walks through the commands you will use most. Run them in any terminal after [installing](/installation) blanc.

## Create a list and add items

```sh
blanc list add Work
blanc item add Work "Write the report" --status in-progress
blanc item add Work "Call Sam" --assignee sam
```

`Work` is a list name. Anywhere a command takes a list, a name or an id works. Items have ids that are unique across all lists.

Add many items at once by piping one title per line:

```sh
blanc list add Home
printf 'Book flights\nRenew passport\n' | blanc item add Home -
```

## Look at the list

```sh
blanc item ls Work
```

On a terminal the output is aligned in columns. When the output is piped, it becomes tab-separated with no header, which is easy to process with `cut` or `awk`. For structured data, add `--json`:

```sh
blanc item ls Work --status todo --json | jq '.[].title'
```

## Change things

```sh
blanc item done 1                 # finish an item
blanc item set-status 2 blocked   # any status
blanc item mv 4 --top             # put an item first
blanc item mv 4 --list Work       # move it to another list
blanc item edit 2 --notes "Waiting for the invoice"
```

## Add your own status

```sh
blanc status add in-review --name "In review" --category active
blanc item set-status 1 in-review
```

The category (`open`, `active` or `closed`) tells blanc what the status means. It decides what counts as finished and what `blanc item reopen` does.

## Open the interactive view

```sh
blanc
```

You see every list as a card. Click an item, press `j` and `k` to move, `x` to finish an item and `?` for the full list of keys. Press `q` to leave. The [Interactive view](/interactive-view) page covers it in full.

## Watch changes from another terminal

Leave this running in one terminal:

```sh
blanc watch
```

Then change something in another terminal, in a script, or in the interactive view. Each change appears as one line.
