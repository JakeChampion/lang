# The record of a tuple result returns as its fields

2026-11-28. Each target. The change is in `semscalarreturn.parts_of` and
`semscalarreturn.split_first`. Refs #16964.

## The shape

A function returns a tuple whose first element is a record of scalars:

```fern
struct Bits { at: i32, bit: i32, bad: boolean }

@noinline
function take(own b: Bits): (Bits, u64) {
  return (Bits { at: b.at + 1, bit: b.bit, bad: b.bad }, 1u64);
}
```

The same function that returns `Bits` alone makes no box. The tuple form
made one box for each call.

## The cause

`semscalarreturn.eligible` took `(Bits, u64)` with `Bits` as the reference
lane of the tuple. The callee built the record in a box and returned the box
in that lane.

## The change

The first element of a tuple result can be a record of scalars. Then the
result returns as the fields of the record, then the other elements. The limit is
four lanes, as before. The callee reads each field with a `tuple_get` and a
`record_get`. The caller builds the record and the tuple again from the
lanes, and a caller that reads only the fields then makes no box.

Two guards keep the box that the caller can build to the box that the
callee does not build:

- The callee holds no other value of the type of the record. A parameter
  that the callee keeps whole, as `Bits { ...b, at: b.at + 1 }` keeps it,
  is such a value. There the plan reuses the box of the parameter, and a
  split result makes the caller build a new box for each call.
- The callee builds the record at each return, and the record is not a
  constant. A record that the callee reads from an array, or a constant
  that can be a static box, keeps the old layout.

`eligible` gives the same answer with and without the split. The split
takes only the element that the old rule takes as the reference lane.
The answer after the callee is lowered (`semlower.scalar_result`) then
agrees with the layout that `callee` and `caller` chose before.

`built_value` and `constant_value` move from `sempair` to
`semscalarreturn`, because `split_first` uses them and `sempair` imports
`semscalarreturn`.

## Measured

Allocations of 1,000 calls in a loop, x86-64, `-O`, `FERN_LEAKCHECK=1`.
The exit codes are the same on x86-64, arm64 and wasm32.

| Probe | main `7475b4cd` | the change |
|---|--:|--:|
| `take`, the shape above | 1,000 | 0 |
| a different build on each branch, joined at a phi | 1,000 | 0 |
| a parameter kept whole and updated | 1 | 1 |
| the caller keeps the element in an array | 1,009 | 1,009 |
| the element is read from an array | 12 | 12 |
| the element is a constant | 9 | 9 |
| five lanes, `(Bits, u64, u64)` | 1,000 | 1,000 |

`TestSelfHostPairReturn/tuple-record` holds the change on the three
targets. Its loop makes 0 allocations, where main makes 200.

## The traps

- A body fact cannot decide whether `eligible` is true. `eligible` also
  runs after the callee is lowered, when the body returns words. So the
  split must only change the layout of a result that is eligible without
  it.
- `-target wasm32-wasi` makes a `wasi:cli/run` component, which exits 1
  for each nonzero code. Compare wasm results through printed output.

## Next lead

Two shapes still make a box for each call. Each makes 1,000 allocations in
the loop of 1,000 calls:

- `(u64, Bits)`, where the record is not the first element.
- `(Bits, i32)`, which is a two-word result and not a scalar return.
