# A reference after a split record travels in its lane

2026-11-29. Each target. The change is in `semscalarreturn.eligible` and
`semscalarreturn.splittable_element`. Refs #16964.

## The shape

The entry before this one split a record of scalars beside a reference
only when the reference was the first element. A reference after the
record stayed open:

```fern
struct Pt { x: i32, y: i32 }

@noinline
function later(s: string, own p: Pt): (Pt, string) {
  return (Pt { x: p.x + 1, y: p.y }, s);
}
```

It made one box for each call.

## The cause

`eligible` refused a reference in a lane of a tuple after the first lane.
A split of `(Pt, string)` puts the string in the third lane. So
`splittable_element` refused any reference that was not the first element,
and the pair return of `sempair` kept the record in a box.

## The change

`eligible` accepts a reference in any lane of a tuple that has an element
that can split. `splittable_element` accepts each other element that is a
scalar or a reference that travels in a lane. A second record is such a
reference, so `(Pt, Bits)` splits the first record and keeps the second as
a reference lane.

Only types decide both answers. The lanes without the split are the
elements of the tuple. The lanes with the split are the same elements with
the fields of the record in place of the record. `eligible` accepts the
reference lanes of each form, so it gives the same answer before and after
the callee is lowered.

## Measured

Allocations of 1,000 calls in a loop, x86-64, `-O`, `FERN_LEAKCHECK=1`.
Each loop prints the same values with both compilers, on x86-64, arm64 and
wasm32.

| Probe | #17857 | the change |
|---|--:|--:|
| `later`, `(Pt, string)` | 1,000 | 0 |
| `(Bits, u8[])` | 1,000 | 0 |
| `(Pt, Bits)`, the second record a parameter | 1,000 | 0 |
| `(i32, Pt, string)` | 1,000 | 0 |
| `(Pt, string)`, the element is read from an array | 1,000 | 1,000 |

`TestSelfHostPairReturn/tuple-record-after` holds the change on the three
targets. Its loop makes 0 allocations, where #17857 makes 400.

## Next lead

A `Pt` that the callee reads from a `Pt[]` costs one box for each call,
with each second element: `string`, a constant string and `i32`. The
callee that reads a `Bits` from a `Bits[]` makes no box. Thus the box
probably comes from the read of the element, and not from the return.
