# A record at any element of a tuple returns as its fields

2026-11-29. Each target. The change is in `semscalarreturn.parts_of` and
`semscalarreturn.split_element`. Refs #16964.

## The shape

The entry of 2026-11-28 split a record of scalars that is the first element
of a tuple result. Two shapes stayed open:

```fern
struct Bits { at: i32, bit: i32, bad: boolean }

@noinline
function second(own b: Bits): (u64, Bits) {
  return (1u64, Bits { at: b.at + 1, bit: b.bit, bad: b.bad });
}

@noinline
function narrow(own b: Bits): (Bits, i32) {
  return (Bits { at: b.at + 1, bit: b.bit, bad: b.bad }, 1);
}
```

Each made one box for each call.

## The cause

`parts_of` gave a tuple of two narrow words to the pair return of
`sempair`. The pair return keeps the record in a box. `eligible` refused a
reference in a lane after the first, so `(u64, Bits)` went to the pair
return also.

## The change

`splittable_element` finds the element of a tuple that is a record of
scalars. Each other element must be a scalar, and the lanes must fit in four
words. Such a tuple now goes to the scalar return. The record can be at any
position, and the other elements can have any width. `eligible` accepts the
reference lane of that element.

`split_element` then splits the record with the guards of the first
element: the callee holds no other value of the type of the record, and it
builds the record at each return. The lanes are the elements before the
record, the fields of the record, and the elements after it.

Only types choose the tuple, so `eligible` gives the same answer before and
after the callee is lowered. When the guards do not hold, the tuple returns
the record as a reference lane. That is two words for `(Bits, i32)`, as the
pair return was.

## Measured

Allocations of 1,000 calls in a loop, x86-64, `-O`, `FERN_LEAKCHECK=1`.
Each loop prints the same values with both compilers, on x86-64 and arm64.

| Probe | main `e7ebe48e` | the change |
|---|--:|--:|
| `second`, `(u64, Bits)` | 1,000 | 1 |
| `narrow`, `(Bits, i32)` | 1,000 | 0 |
| `(boolean, Bits)`, a different build on each branch | 1,000 | 0 |
| `(u8, Bits)` | 1,000 | 1 |
| `(i32, Bits)`, a parameter kept whole and updated | 0 | 0 |
| `(Bits, i32)`, the element is read from an array | 0 | 0 |
| `(u64, Bits)`, the element is a constant | 0 | 0 |
| the caller keeps the element in an array | 1,009 | 1,008 |

The one allocation of `second` and of `(u8, Bits)` is the same for 1,000
calls and for 2,000. It is not a box for each call.

`TestSelfHostPairReturn/tuple-record-any` holds the change on the three
targets. Its loop makes 0 allocations.

## Next lead

A tuple with a record and another reference, such as `(string, Bits)`,
still returns the record in a box. Two reference lanes and a split in the
same tuple are not tried.
