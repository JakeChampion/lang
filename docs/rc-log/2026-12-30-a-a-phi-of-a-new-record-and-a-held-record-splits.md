# A phi of a new record and a held record splits

2026-12-30. Each target. The change is in `seminline.split_constructions`.
Refs #21813.

## The shape

`Lookup.color` of `std/pdf/render` gives a `Color` of four scalar fields.
The `Color` is new on two paths, and it is the field `flat` of the `Lookup`
on a third path. The function is inlined, and each caller reads only the
fields of the `Color`. But each path that builds a `Color` made a box:

```fern
@inline
function (l: Lookup) color(i: i32): Color {
  if (l.parts == 1) {
    let v = l.data[i] as i32;
    return Color { r: v, g: v, b: v, none: false };
  }
  return l.flat;
}
```

## The cause

A read of a field through a phi goes to the parts of each construction of
the phi. `resolvable` ends the walk at a construction, a phi, a zero or a
parameter. The held record `l.flat` is a `record_get`, so `resolvable`
refused the read. The read stayed on the phi, and the phi kept each
construction whole.

## The change

- `held_field` accepts a `record_get` or a `tuple_get` at the end of a
  walk, for a read of a scalar field of a record that is not a cell.
- `held_part` reads the field of the held record once. The read goes after
  the definition of the held record (`Edits.after`, `with_followers`).
- `held_splits` permits this only when a construction reaches the phi, and
  when no phi on the way has a whole use.

## Measured

x86-64, `-O`, main `2fcc68d6`:

| Probe | main | the change |
|---|--:|--:|
| `TestSelfHostHeldRecordJoin`, boxes of the loop of 200 turns | 1,498 | 0 |
| Calls of `__fern_rec_box` in a program that paints a PDF page | 806 | 789 |
| A section of 1080 by 2400 pixels of `scan_flate.pdf` at 400% | 26.8 ms | 20.5 ms |
| A section of 1080 by 2400 pixels of `scan_jpeg.pdf` at 400% | 26.9 ms | 20.7 ms |
| The size of `bin/fern` | 44,733,760 | 44,735,376 |

Each time is the least of 5 runs, with the samples of the image in
`render.Known`. The two compilers give the same bytes for each picture.
`TestSelfHostHeldRecordJoin` holds the change on x86-64, arm64 and wasm32.
The compiler that the change builds compiles itself to the same bytes.

## The traps

- Without the test for a whole use, a loop that carries a record to a whole
  use got worse. The function `again` of the test made 528 boxes in 200
  calls, and it makes 220 with the phi whole. The record of a turn goes in
  the box of the turn before, and a split of the reads loses that box. The
  entry of 2026-12-02 records the same trap for a parameter.
- A held record that only phis join gets no split. Such a split adds one
  read for each field on each path, and it removes no box.
- The read goes after the held record, not at the phi. The held record is
  then live at the read on each path.
