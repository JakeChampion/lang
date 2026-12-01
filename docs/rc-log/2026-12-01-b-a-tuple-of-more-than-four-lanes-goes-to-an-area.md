# A tuple that needs more than four lanes goes to an area

2026-12-01. Each target. The change is in `semscalarreturn.area_split` and
in the `wide` mark of `sempair.Pairing`. Refs #16964.

## The shape

The entry of 2026-12-01 (a) splits each record of scalars of a tuple
result. It stops when the lanes are full. A record that does not fit stays
a reference lane:

```fern
struct Pt { x: i32, y: i32 }
struct Bits { at: i32, bit: i32, bad: boolean }

@noinline
function five(i: i32): (Pt, Pt, i32) {
  return (Pt { x: i, y: i + 1 }, Pt { x: i + 2, y: i + 3 }, i * 2);
}

@noinline
function bits(i: i32): (Bits, u64, u64) {
  return (Bits { at: i, bit: i + 1, bad: i % 2 == 0 }, i as u64 + 5u64, 7u64);
}
```

Each call made one box, for the record that the lanes do not take.

## The cause

A result has four lanes. `splittable_elements` marks a record only while
its fields fit in them. The area of the caller's frame
(`docs/RESULT-AREA.md`) has no such limit. But `area_eligible` accepted a
tuple only when the lanes refused it, and it kept each element whole.

## The change

`semscalarreturn.area_tuple_parts` gives the parts of a tuple for an area.
It marks each record of scalars, with no limit, and `split_elements`
applies its guards to each marked record. `area_callee` and `area_caller`
use these parts. Thus a tuple that went to an area before this change also
splits its records now.

`semscalarreturn.area_split` says that the area takes apart more records
than the lanes do. `sempair.pairable` sets `wide` for such a callee, and
the callee then goes to the area before the lanes are tried.

The guards read the body of the callee. Thus the choice is for one callee,
not for one type:

- A callee that fails the guards keeps the lanes. The area gives it no
  gain, and the lanes are registers.
- A function that a closure names keeps the lanes. Each function of one
  closure type must return the same way.
- A callee that calls itself or suspends keeps the lanes or the pair
  words, because it cannot have an area.

`semlower.physical_contracts` identified an area callee by its type. It
now tests for the result that became void first, with
`semscalarreturn.area_split_type` as the type rule.

## Measured

Allocations of 1,000 calls in a loop, x86-64, `-O`. Each loop prints the
same values with both compilers.

| Probe | main `c840eb50` | the change |
|---|--:|--:|
| `(Pt, Pt, i32)` | 1,000 | 0 |
| `(Bits, u64, u64)` | 1,000 | 0 |
| `(Five, i32)`, a record of five fields | 1,000 | 0 |
| `(Pt, Bits, string)` | 1,000 | 0 |
| `(Bits, Pt, Pt)`, the first record a parameter | 1,000 | 0 |
| `(Bits, u64, u64)`, the record an update of a parameter | 0 | 0 |

The last row fails the guards, and it stays in the lanes.

`TestSelfHostPairReturn/tuple-wide` holds the change on the three targets.
Its loop makes 0 allocations.

## Next lead

Step 5 of `docs/RESULT-AREA.md`: a caller that keeps the value whole or
gives it on.
