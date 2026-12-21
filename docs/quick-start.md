---
title: Quick start
summary: Hand an item to an agent and review its work in five minutes.
section: getting-started
order: 2
---

# Quick start

This walks through giving an item to an agent and reviewing what it did. After [installing](/installation) blanc, run `blanc` in a terminal. Keep a second terminal open for the commands an agent would run.

## Create a list and an item

Press `n`, type `Work` and press Enter. Then press `a` to add an item. Type the title `Write the report`, press `Tab` to move to the assignee, type `claude` and press Enter.

An assignee is only a name. An agent finds its work by asking for the items assigned to its name, and a [plugin](/plugins) such as [Claude Code](/claude-code) can connect the name to a running session.

## Add a status for review

Press `s` on the item and pick `New status…`. Enter the name `In review` and choose the category `Active`. The category (`open`, `active` or `closed`) tells blanc what the status means. It decides what counts as finished and what `blanc item reopen` does. Commands refer to the status by its key, which is `in-review` here.

## Work as the agent

In the second terminal, run what an agent would run:

```sh
blanc item ls Work --assignee claude --json
blanc item set-status 1 in-progress
blanc item edit 1 --notes "Opened the report draft"
blanc item set-status 1 in-review
```

Anywhere a command takes a list, a name or an id works. Item ids are unique across all lists, and `blanc item ls Work` shows the id of each item. When the output is piped, tables are tab-separated with no header, so `cut` and `awk` work on them, and `--json` gives structured data.

Back in the first terminal, the item reads `In review`. Press `I` to see its notes, and `x` to mark it done. `?` lists every key and `q` quits. [Interactive view](/interactive-view) covers them all.

## Follow changes from a script

Leave this running in a terminal:

```sh
blanc watch
```

Each change appears as one line, whether it came from the interactive view, a script or an agent. [Command line](/command-line) covers every command.
