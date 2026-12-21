# Rank test vectors

`vectors.json` records what the Go code in `internal/rank` answers for a set of inputs. A store written in another language ports the rank algorithm and checks the port against this file: for every case, call your function with the inputs and compare the result, or the kind of error, with the recorded one. A port that passes every case picks the same ranks as blanc's own stores.

The file is generated. Do not edit it by hand. After a change to the Go code, regenerate it:

```sh
go test ./internal/rank -run TestVectors_UpToDate -update
```

`go test ./internal/rank` fails while the file is out of date.

## Format

```text
{
  "format": 1,
  "between": [BetweenCase],
  "spread":  [SpreadCase],
  "place":   [PlaceCase]
}

BetweenCase {name, lower, upper, want?, error?}
SpreadCase  {name, lower, upper, n, want?, error?}
PlaceCase   {name, siblings: [{id, rank}], placement: {position, anchor_id?}, n, want?: {ranks, rewrites: [{id, rank}]}, error?}
```

- `format` changes when the layout of the file changes. A port should refuse a format it does not know.
- `name` is unique within its array. Use it in failure messages.
- A case has `want` when the call succeeds and `error` when it fails, never both. A `spread` case with `n` 0 has neither, because its answer `[]` is left out.
- `""` as `lower` or `upper` is an open end: no bound on that side.
- `between` is `Between(lower, upper)`: a key that sorts strictly between the two.
- `spread` is `Spread(lower, upper, n)`: `n` keys in increasing order strictly between the two. `n` 0 gives `[]`, and an empty `want` is left out.
- `place` is `Place(siblings, placement, n)`. `siblings` are the items of the list in `(rank, id)` order, without the items being placed. `placement.position` is `top`, `bottom`, `before` or `after`. `anchor_id` is left out when it is 0, which no item has. `want.ranks` are the ranks of the `n` placed items, in order. `want.rewrites` are the items of the list whose rank changes to break a tie, in list order, `[]` when none.
- `Place` reads only the ranks on either side of the place, or on either side of a tied run across the place. The tied ranks themselves are replaced, so a corrupt rank inside such a tie gets a fresh one. A store never writes `""` as a rank, but `Place` reads a sibling's `""` as an open end, like a bound of `between`. The cases whose names mention corrupt or empty ranks pin this.
- Strings compare bytewise.

`error` is one of:

| `error` | Go error | Meaning |
| --- | --- | --- |
| `invalid_key` | `rank.ErrInvalidKey` | a bound of `between` or `spread`, or a rank `Place` reads, is not a valid key |
| `order` | `rank.ErrOrder` | `lower` does not sort before `upper`, or `siblings` are not in `(rank, id)` order |
| `placement` | `rank.ErrPlacement` | `n` is below 1, the position is unknown, or `top` or `bottom` has an anchor |
| `anchor` | `rank.ErrAnchor` | `before` or `after` has no anchor, or the anchor is not one of `siblings` |

The cases named `random insertion ...` come from random insertions (`between`), and the cases named `random ...` in `place` from random lists, both with a fixed seed. They are listed in full, so a port needs no random number generator.
