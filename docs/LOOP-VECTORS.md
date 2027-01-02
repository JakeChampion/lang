# Loop vectors

Status: [reference]

`compiler/semvector.fern` gives a plain counted loop vector code. It works on
the semantic graph, so each target gets it. It makes a copy of the loop that
does several passes at a time, in lanes of 128 bits. The copy goes in front of
the loop, and the loop does the last passes.

```fern
for i in 0..c.len() {
  c = c.with(i, c[i] + a[i] * k);
}
```

`fern -remarks vectors` tells for each innermost loop what occurred, and why
([REMARKS.md](REMARKS.md)). `-size` turns the pass off. `optbisect` has the
name `vector`.

## The loops that it takes

- It has no other loop in it, and only its own test leaves it. It can have
  branches.
- It counts up by one. Its limit does not change in the loop.
- It writes arrays, or it makes totals, or it does the two.
- Each index is the counter plus a value from before the loop.
- No access tests its index. `semversion` makes a copy of a loop for this: one
  test in front of it proves the indexes of all passes. When that test fails,
  the loop with the checks runs, so an index out of range aborts at the same
  pass as before.
- No instruction has an effect.
- The copy does not cost more than the shortest way through the body.

The elements can be `f64`, `f32`, `i64`, `u64`, `i32`, `u32`, `i16`, `u16` and
`u8`. The operators are `+`, `-`, `*`, `&`, `|`, `^`, the shifts by a constant,
and `/` of floats. `*` has no form for lanes of 64 or 8 bits. The casts between
the integer types are possible, but not the cast from 64 bits to fewer. The
casts between `f32` and `i32` are possible too.

## Branches

```fern
for x in a {
  if x < m {
    m = x;
  }
}
```

The copy does the work of each side of a branch. A comparison gives a mask,
which has all bits of a lane or none of them. The mask selects between the two
values where the branches join. A write behind a branch first reads the
elements that it replaces. Then it puts them back for the passes that do not
take the branch.

The smallest and the largest number of an array have the form above. The copy
uses the `min` and `max` of the lanes for them, for integers of 32 bits or
fewer. A smallest number of floats stays as it is, because `NaN` and `-0.0`
depend on the order.

A program can test an index before an access. Then the access has no check, but
it is correct only in the passes that take the branch. The copy does it in each
pass. So one more test in front of the copy proves the index of each such
access for all passes. When the test fails, the loop does the work.

The work behind a test that is false in most passes can be larger than all the
other work. The copy is then slower than the loop. The pass counts the
vector operations of the copy. It compares them with the operations of the
shortest way through the body, and it declines the loop when the copy needs
more (`costly`).

A mask of 64-bit lanes cannot select narrower lanes, so a test of an `f64`
does not select an `i32`.

## Why the result is the same

**Arrays.** An array is a value, so a loop that reads `a` and writes `c` needs
no test for an overlap of the two. A loop can also read the array that it
writes. Then it reads at the index that it writes, or above it. Such an element
has its old value in the loop too.

**Totals.** The lanes change the order of a total. The pass does this only for
integers, which wrap, and for `+`, `-`, `*`, `&`, `|` and `^`. A total of
floats keeps its order ([ARRAY-ALGEBRA.md](ARRAY-ALGEBRA.md), §3).

**Casts.** A cast to fewer bits removes the high bits before it joins two
values. The limits of a `narrow_u` then change no number.

## The form of the copy

The narrowest lane gives the number of passes in one pass of the copy: 16 for
`u8`, 2 for `f64`. A wider type in the same loop has more values. A loop with
less work than 12 vectors does two times as many passes. In such a loop, the
counter and the test cost as much as the work.

The copy runs only when it has one pass or more. So a short array costs one
compare and one branch.

The groups of lanes of one access use one index. The distance from the first
group is a constant in the address of each other group.

## Measurements

CPU time in milliseconds, the median of 9 runs on an x86-64 container (Xeon at
2.1 GHz). The machine is shared, so a number can change by 20 percent.

| Loop | Before | After | GCC `-O2`, no vectors | GCC `-O3` |
| --- | --- | --- | --- | --- |
| Total of `i32`, with `^` and `*` | 153 | 37 | 106 | 35 |
| Total of `i32` in an `i64`, with `^` | 105 | 53 | 109 | 65 |
| `c[i] + a[i] * k` of `f64`, in a matrix product | 97 | 43 | 69 | 33 |
| Total of `u8` in an `i32`, with `^` | 140 | 27 | 85 | 30 |
| Blend of two `u8` arrays through `i32` | 72 | 40 | 71 | 12 |
| Smallest `i32` | 212 | 58 | 213 | 88 |
| Total of the `i32` above a limit | 105 | 18 | 77 | 15 |
| Number of the `i32` between two limits | 114 | 35 | 150 | 20 |
| Limits of an `f32` array, in place | 150 | 47 | 147 | 128 |

GCC has only the lanes of 128 bits here. It is faster for the blend, because it
sees that 16 bits are sufficient for the products.

An array of 3 elements takes 0.5 ns more for each loop. From 8 elements, the
loop is faster than before.

## Tests

`TestSelfHostLoopVectorsAgainstTheInterpreter` makes programs of random loops.
It compares their results with the interpreter on x86-64, arm64 and wasm, for
each length from 0 to 37. The conformance cases are `loop_vectors` and
`oob_loop_vector`, and for branches `loop_vector_branches` and
`oob_loop_vector_branch`.
