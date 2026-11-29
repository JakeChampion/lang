# A record read from a flat array returns as its fields

2026-11-29. Each target. The change is in `semsource.with_flat_records`
and `semscalarreturn.split_element`. Refs #16964.

## The shape

```fern
struct Pt { x: i32, y: i32 }

@noinline
function pn(a: Pt[], i: i32): (Pt, i32) {
  return (a[i], 3);
}
```

It made one box for each call.

## The cause

`semflat` lays out a `Pt[]` flat: each element is two `i32` slots in the
array. Thus `pn` reads the two fields and then builds a box only to return
the record.

`sempair.pair_returns` runs in `seminline.inline_leaves`, before
`flat_arrays`. So when `split_element` saw `a[i]`, the array still held
boxes. The guard "the callee holds no other value of the type of the
record" then refused the read. For an array of boxes, that refusal is correct:
the callee returns the box with one count increase.

## The change

`semsource.with_flat_records` computes the plan of `semflat` before
`inline_leaves`, with the same inputs that `flat_arrays` gives it. It marks
each record of the plan with `flat` in the record table of each function.
With `FERN_NO_FLAT_ARRAYS`, it marks none.

`split_element` accepts a read of an element of an array whose record has
`flat`. It accepts the read in the guard over the values of the record type
and at each return. A return can also join such a read and a record that the callee
builds.

`flat_arrays` still runs at its old place, with its own plan. When the two
plans do not agree, the split stays correct. Only the cost changes: the
callee reads the fields from the box, and a caller that keeps the record
whole builds a box again.

## Measured

Allocations of 1,000 calls in a loop, x86-64, `-O`, `FERN_LEAKCHECK=1`.
Each loop prints the same values with both compilers, on x86-64, arm64 and
wasm32.

| Probe | main `ccebf0e6` | the change |
|---|--:|--:|
| `(Pt, i32)` from a `Pt[]` | 1,000 | 0 |
| `(Pt, string)` and `(string, Pt)` from a `Pt[]` | 1,000 | 0 |
| `(Wide, i32)`, a record with an `i64` field | 1,000 | 0 |
| one branch reads the array, and the other builds | 1,000 | 0 |
| the caller appends the element to a `Pt[]` | 1,009 | 9 |
| the caller puts the element in a record | 2,009 | 1,009 |
| the array is a field of a record | 0 | 0 |
| `(Pt, i32)` with `FERN_NO_FLAT_ARRAYS=1` | 0 | 0 |

No program in `bench/` changes. Each one that compiles gives the same
binary with both compilers on x86-64.

`TestSelfHostPairReturn/tuple-record-flat` holds the change on the three
targets. Its loop makes 0 allocations, where main makes 300.

## Next lead

1,009 allocations stay when the caller puts the element in a `Keep`
record. They are the 1,000 boxes of `Keep` and 9 growths of the array that
holds them. No separate box of `Pt` stays, so no allocation comes from the
return.
