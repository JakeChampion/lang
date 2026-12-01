# Each record of a tuple result returns as its fields

2026-12-01. Each target. The change is in `semscalarreturn.parts_of` and the
structure that it returns. Refs #16964.

## The shape

A tuple result with two records of scalars split only the first record. The
second record stayed a reference lane:

```fern
struct Pt { x: i32, y: i32 }

@noinline
function two(a: i32): (Pt, Pt) {
  return (Pt { x: a, y: a + 1 }, Pt { x: a + 2, y: a + 3 });
}
```

It made one box for each call.

## The cause

`Parts` had one position for the element that splits (`at`, `split` and
`first`). `splittable_element` gave the first record of scalars only. Each
later record was a reference that travels in a lane, so the callee built its
box.

## The change

`Parts` gives the source of each lane: the element of the tuple, and the
field of that element when the element splits. `splittable_elements` marks
each record of scalars while the lanes stay at four or less. The first such
record has priority, so each tuple that split before the change has the same
lanes or fewer boxes.

The two guards of the callee apply to each marked element separately. The
callee holds no other value of the type of the record, and it builds the
record at each return. An element that fails a guard stays a reference lane,
and the other element still splits.

Only types decide which elements are marked. Thus `eligible` gives the same
answer before and after the callee is lowered.

## Measured

Allocations of 100 calls of each function in one loop, x86-64, `-O`,
`FERN_LEAKCHECK=1`. The loop prints the same values with both compilers.

| Probe | Main `1d90db73` | The change |
|---|--:|--:|
| `(Pt, Pt)`, both built | 100 | 0 |
| `(Flag, Bits)`, two record types | 100 | 0 |
| `(Flag, i32, Pt)`, a scalar between | 100 | 0 |
| `(Pt, Pt)`, each branch builds both | 100 | 0 |
| `(Flag, Bits)`, the second record a parameter | 0 | 0 |

`TestSelfHostPairReturn/tuple-record-two` holds the change on the three
targets. Its loop makes 0 allocations, where main makes 400.

The changed compiler compiles itself on x86-64, and that output reproduces
itself byte for byte.

## Next lead

A tuple whose split needs more than four lanes, such as `(Bits, u64, u64)`
or two records of three fields, keeps one box. That shape goes to the result
area of `docs/RESULT-AREA.md`.
