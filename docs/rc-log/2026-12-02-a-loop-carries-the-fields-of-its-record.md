# A loop carries the fields of its record

2026-12-02. Each target. The change is in `seminline.split_constructions`.
Refs #18588.

## The shape

`aac.ics.spectrum` reads each symbol with `bits.read`. The call is not
inlined. It returns a `Reader` of two `i32` fields in its result area. The
loop gives the `Reader` to the next call, and each use reads only its
fields. But each call built a box for the `Reader`.

## The cause

Two things kept the phis of the `Reader` whole:

- The loop starts from the parameter `reader`. A read of a field through
  the phis reached the parameter, and `resolvable` refused a parameter.
  So the reads stayed on the phis.
- The result of `spectrum` keeps the `Reader` whole after the loop. That use
  marks the phis as used whole, so a split did not remove them.

## The change

- A read of a scalar field that reaches a record parameter through phis
  reads the field once at entry (`param_part`).
- `carried_records` finds a web of phis of a record with only scalar
  fields. Each whole use of the web is outside every loop, and a
  `record_new` in a loop feeds the web. `rebuilt_whole` then builds the
  record from its fields at each whole use.
- The split runs again, and `semdead.prune` removes the dead cycle of phis.
  If a phi of the web stays, the rebuild is discarded.

## Measured

x86-64, `-O`:

| Probe | main `99085445` | the change |
|---|--:|--:|
| The program of #18588, book 3 | 5,216 | 4 |
| The program of #18588, book 7 | 4 | 4 |
| `aac.decode` of the 44 vectors of `tests/stdlib/aac_vectors.fern` | 33,283 | 6,766 |

`TestSelfHostCarriedRecord` holds the change on x86-64, arm64 and wasm32.
Its loop makes 3,757 allocations on main and 1 with the change.

## The traps

- The param read alone made the program of #18588 worse: 7,215
  allocations. The reads split, but the whole use kept the phis, and the box
  of each turn lost its reuse.
- After the rebuild, the phis of the web form a cycle that only they read.
  `drop_unread` does not remove such a cycle. `semdead.prune` does.
