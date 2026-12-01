# Each record of a tuple result returns as its fields

2026-12-01. Each target. The change is in
`semscalarreturn.splittable_elements` and `semscalarreturn.split_elements`.
Refs #16964.

## The shape

The entries of 2026-11-29 split one record of scalars of a tuple result. A
second record stayed a reference lane:

```fern
struct Pt { x: i32, y: i32 }

@noinline
function two(i: i32): (Pt, Pt) {
  return (Pt { x: i, y: i + 1 }, Pt { x: i + 2, y: i + 3 });
}
```

It made one box for each call, for the second record.

## The cause

`Parts` held one split element: its index, its type and its field count.
`splittable_element` gave the first element that can split, and each
other record had to travel as a reference.

## The change

`Parts` now holds, for each part, the element that it comes from and its
field in that element. `splittable_elements` goes from the first element to the last. It marks
each record of scalars while the lanes stay at four or fewer. `split_elements` then applies the guards of the
first entry to each marked element apart. An element that fails a guard
stays a reference lane, and the other elements still split.

Thus a tuple whose first record fails a guard can now split a later
record. Before the change, such a tuple did not split.

Only types decide the marks. Each subset of the marked elements fits in
four lanes. `eligible` accepts each record that does not split as a
reference lane.

## Measured

Allocations of 1,000 calls in a loop, x86-64, `-O`. Each loop prints the
same values with both compilers.

| Probe | main `1d90db73` | the change |
|---|--:|--:|
| `(Pt, Pt)` | 1,000 | 0 |
| `(Wide, Pt)`, one field of 64 bits | 1,000 | 0 |
| `(One, i32, Pt)` | 1,000 | 0 |
| `(One, Pt, Wide)`, the last record a parameter | 1,000 | 0 |
| `(One, Pt)`, the first record a parameter | 2,000 | 1,000 |
| `(Pt, Pt, i32)`, five lanes | 1,000 | 1,000 |

The box that stays in the fifth row is the box of the argument that the
caller builds.

`TestSelfHostPairReturn/tuple-records` holds the change on the three
targets. Its loop makes 0 allocations.

## Next lead

Some tuples need more than four lanes for the split of each record, such
as `(Pt, Pt, i32)` and `(Bits, u64, u64)`. Such a tuple splits as many
records as the four lanes take.
The area return takes a tuple of three or more parts only when no element
splits.
