---
title: Concepts
summary: Lists, items, statuses, assignees and ordering.
section: using-blanc
order: 0
---

# Concepts

## Lists

A list is an independent to-do list. It has a name and an optional assignee.

- Names are unique, ignoring case: `Work` and `work` conflict.
- A name cannot be only digits, because a number given to a command means a list id.
- Anywhere a command takes a `LIST`, an id or a name works. Only plain digits are an id; `+1` or `-3` is looked up as a name.
- Deleting a list deletes its items.

## Retention

Lists you stop using clean themselves up. blanc archives a list after 7 days without activity, and deletes it after 30 more days in the archive. Activity is any change to the list or to one of its items, including deleting an item, so a list you still work in stays out of the archive.

- The archive clock starts when a list is archived, by you or by blanc. Unarchiving a list stops it and counts as activity, so the list gets another 7 days.
- Only archived lists are deleted. A list you never archive and keep using is never deleted.
- An archived list is still deleted when its time in the archive is up, even if you keep working in it. Unarchive it, or turn its `--auto-delete` switch off, to keep it.
- To keep one list, turn its switches off: `blanc list edit Work --auto-archive off` keeps it out of the archive, and `--auto-delete off` keeps it in the archive for good. New lists have both on.
- `blanc retention` shows the settings and `blanc retention set --archive-after 14 --delete-after 90` changes them. `0` turns a rule off.
- The settings live in the store, so every machine and agent using it follows the same ones.
- blanc applies them when it opens the store, beside the work you asked for, if it hasn't on this machine in the last hour. Commands that start at the same moment may each apply them; that does no harm, since a list that is due is archived or deleted only once. The interactive view and `blanc watch` apply them every hour while they stay open. Each list archived or deleted this way shows up as an ordinary change, so open views, hooks and plugins see it. A command waits at most 2 seconds for this once its own work is done. If the store answers later, it may still archive or delete the lists: open views see that, but hooks and plugins don't hear of it. Plugin checks aren't asked about these changes; a list's switches are how you protect it.
- `blanc retention set`, `blanc list edit` and `blanc list unarchive` don't apply the settings, so the change you make with them is in place before blanc next applies them.
- To recover lists from an old copy of a store, turn both rules off in the copy before anything else: `blanc --store-opt path=old.db retention set --archive-after 0 --delete-after 0`. Any other command may apply the settings as it opens the store.

## Items

An item belongs to exactly one list. It has a title, optional notes, a status and an optional assignee. Item ids are numbers that are unique across all lists, so `blanc item done 12` needs no list.

## Statuses

Every item has a status. blanc ships five built-in statuses, and you can add more.

| Key | Category |
| --- | --- |
| `todo` | open |
| `in-progress` | active |
| `blocked` | active |
| `done` | closed |
| `cancelled` | closed |

blanc cares about the category, not the key:

- `open` is work that has not started.
- `active` is work in progress.
- `closed` is finished work.

Counts, `blanc item reopen` and the colors in the interactive view all go by category, except that `blocked` and `in-review` have colors of their own. A custom status in the `closed` category counts as finished, just like `done`. Built-in statuses cannot be removed. A custom status cannot be removed while any item uses it.

A status key is lower-case letters, digits and dashes, starts with a letter and is at most 32 characters.

## Assignees

Lists and items can have an assignee. It is a free-form name, not an account. Filter by it with `blanc item ls LIST --assignee sam`. Setting an empty value clears it.

## Order

Items are kept in a manual order. `blanc item mv` and the interactive view change it. The order is stored as a short text key for each item (a fractional index), so moving an item usually rewrites only that item. The store picks the key when it saves the item, so two processes adding items at the same moment never give two items the same key. If two items ever do share a key, they show in the order they were added, and the next time an item goes next to them the store gives them distinct keys first.

## Changes and live updates

The store records every change to a list, item or status. Two terminals and a script running at the same time all see each other's changes, and the interactive view listens only to the lists on screen. When two of them change the same list or item at once, neither undoes the other: blanc notices that the record changed after it read it, reads it again and reapplies its own change. If the record keeps changing, blanc stops with a conflict error and leaves that record as it was. A command that changes several items, such as `blanc item done 1 2` or `blanc item add` reading titles from standard input, changes all of them or none: if one item cannot be changed, nothing changes and the error names that item. See [Data stores](/data-stores) for how this works with other stores.

blanc has no accounts or permissions. Anyone who can open the store can change any list.
