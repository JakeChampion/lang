# A split record beside a reference returns as its fields

2026-11-29. Each target. The change is in
`semscalarreturn.splittable_element`. Refs #16964.

## The shape

The entry before this one split a record of scalars at any element of a
tuple result. Each other element had to be a scalar. A tuple with a record
and a reference stayed open:

```fern
struct Bits { at: i32, bit: i32, bad: boolean }

@noinline
function tagged(s: string, own b: Bits): (string, Bits) {
  return (s, Bits { at: b.at + 1, bit: b.bit, bad: b.bad });
}
```

It made one box for each call.

## The cause

`splittable_element` refused a tuple with a second element that is not a
scalar. The pair return of `sempair` then took `(string, Bits)`, and the
pair return keeps the record in a box.

## The change

The first element can now be a reference that travels in a lane, beside the
record. The reference is the primary lane, as for any tuple whose first
element is a reference. The fields of the record are the lanes after it.

The reference must be the first element. A split of `(Pt, string)` puts
the string in a later lane. `eligible` refuses a reference there, with and
without the split. So `splittable_element` refuses it too, and the tuple
stays a pair.

When the guards of the split do not hold, the tuple returns two reference
lanes. `eligible` accepts the reference of the record at its own element.
So it gives the same answer before and after the callee is lowered.

## Measured

Allocations of 1,000 calls in a loop, x86-64, `-O`, `FERN_LEAKCHECK=1`.
Each loop prints the same values with both compilers, on x86-64, arm64 and
wasm32.

| Probe | #17846 | the change |
|---|--:|--:|
| `tagged`, `(string, Bits)` | 1,000 | 0 |
| `(string, Bits)`, a different build on each branch | 1,568 | 568 |
| `(u8[], Pt)` | 1,000 | 0 |
| `(string, Bits)`, the element is read from an array | 0 | 0 |

The 568 allocations that stay make the strings that the callee builds.

`TestSelfHostPairReturn/tuple-record-reference` holds the change on the
three targets. Its loop makes 0 allocations, where #17846 makes 300.

## Next lead

`(Pt, string)` still returns the record in a box. To split it, `eligible`
must accept a reference in a lane after the fields.
