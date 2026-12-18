---
title: Introduction
summary: What blanc is and what it is good for.
section: getting-started
order: 0
---

# blanc

blanc is a to-do list manager for the terminal. You can keep as many lists as you like, and you can reach them two ways that read and write the same data.

Run `blanc` and you get an interactive view: every list is a card in a grid, and you can click, drag, or use Vim keys. Run `blanc` with a command and it does one job and exits, so you can call it from a shell script or a cron job.

```
blanc                          # open the interactive view
blanc list add Work            # use the command line
blanc item ls Work --json      # script it
```

## What it does

Each list has a unique name and can be assigned to someone. Items belong to one list and have a title, notes, a status and an optional assignee. The statuses are `todo`, `in-progress`, `blocked`, `done` and `cancelled`, and you can add your own, like `in-review` or `someday`.

You choose the order of items by hand. Moving one item changes only that item, so reordering stays cheap even in a long list.

If two terminals or a script change the same data, the interactive view shows it right away. It does not poll. Hooks let you run a shell command when something changes, such as sending a notification when an item is done.

Data goes into a SQLite file by default. Any other store is a separate program that talks to blanc over a documented protocol, so you can write one without touching blanc's code.

## Where to go next

Start with [Installation](/installation) and the [Quick start](/quick-start). [Concepts](/concepts) defines the words the rest of the docs use.

To write a data store, read [Writing a store](/writing-a-store). To work on blanc itself, read the [Architecture](/architecture).
