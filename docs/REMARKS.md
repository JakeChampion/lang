# Optimization remarks

Status: [reference]

A remark tells what one pass of the compiler decided at one place, and why.
`fern -remarks PASSES FILE` prints the remarks of a build on stderr. The build
writes its output as usual, and the remarks do not change one byte of it.

```
$ fern -O -remarks bounds,inline -o app app.fern
app.fern:13:5: remark[inline/recursive]: `fact` is not inlined: it can call itself
      n * fact(n - 1)
        ^
app.fern:26:5: remark[bounds/length-unknown]: the bounds check of this read stays: …
      xs[i]
        ^
```

`PASSES` is a list with a comma between two names, or `all`:

| Pass | What it tells |
| --- | --- |
| `inline` | Each call that the body of its function replaces, and each call that stays. |
| `bounds` | Each access of an array or a string that still tests its index. |
| `reuse` | Each `append`, `with`, map and constructor: whether it writes in place, copies or allocates. |
| `registers` | Each value that the register allocator keeps in memory. A wasm module has no such values. |
| `kernels` | Each loop and each array operation that a vector kernel does, or does not do. |
| `fusion` | Each chain of array operations that becomes one loop, or does not. |
| `vectors` | Each innermost loop that does several passes at a time, or does not. |

The `kernels` remarks cover the copy, fill and move kernels and the kernels of
`std/ndarray`. The `vectors` remarks cover the loops of
[LOOP-VECTORS.md](LOOP-VECTORS.md).

## In an editor

The language server has the code action "show the optimization remarks". Use it
in the file that has `main`. The server builds the program with `-O` and shows
the remarks on their lines, in each open file of the program. A build follows
each change until "hide the optimization remarks". The sources are those of the
editor, so the files need not be saved.

## The record

`compiler/remark.fern` has the record: the pass, the function, the reason as a
code, a text, the data of the decision, whether the pass changed the program,
and the position. A `remark.Log` in the build options has the passes that the
build asks about and the remarks so far. A pass makes remarks only when
`log.wants` tells that the build asks for them.

`-remarks` shows a remark as a diagnostic of the severity `remark`, with the
code `PASS/REASON`. So `-diag-format terse` and `-diag-format json` apply. The
JSON form adds an object:

```json
"remark":{"pass":"inline","function":"main","done":false,"reason":"too-large","data":{"callee":"parse","size":"233","limit":"40","calls":"6"}}
```

`-array-report` and `FERN_DEBUG_ARRAY_REPORT=1` print the remarks of `fusion`,
`kernels` and `reuse` that are about arrays, with a count for each reason.

A remark has the position of its statement. When the compiler copies a body,
the position is the one in the source of that body, and a place has each
remark one time. `-remarks` does not show a place in the standard library.

## The reasons

`inline`:

| Reason | Meaning |
| --- | --- |
| `inlined` | The body of the function replaces the call. |
| `recursive` | The function can call itself. |
| `callee-unknown` | The call goes through a function value that is not known there. |
| `not-allowed` | The function has `@noinline`, `@fip` or `@fbip`, or a later pass reads the call. |
| `too-large` | The body has more instructions than the limit. The data has `size`, `limit` and `calls`. |
| `caller-full` | The caller would become larger than its limit. |
| `not-a-leaf` | The body has more calls than one, and it has the operation `op`, which the copied bodies cannot have. |
| `result-whole` | The caller keeps the whole result, so a copy of the body saves no allocation. |
| `view` | The function takes or returns a view, and the caller must keep its owner. |
| `raw-address` | The function reads through an address, and the owner of the memory must outlive the call. |
| `size-build` | `-size` copies no body that has more than one call. |
| `shape` | The body has an environment, a jump table, or a loop at its entry. |

`bounds`:

| Reason | Meaning |
| --- | --- |
| `range-unknown` | No test before the access bounds the index on either side. |
| `length-unknown` | The index is not negative, but it can be too large. |
| `sign-unknown` | The index is below the length, but it can be negative. |
| `lanes-unknown` | No test bounds all the elements of a vector access. |

`registers`:

| Reason | Meaning |
| --- | --- |
| `calls` | The value is live across calls, and the registers that a call keeps have other values. |
| `pressure` | More values are live than the registers can hold. |

`kernels`, for a loop that writes an array:

| Reason | Meaning |
| --- | --- |
| `kernel` | One call of a kernel does the work. |
| `loop-shape` | The loop has a second counter, a second array or a second exit. |
| `element-computed` | The loop computes each element. |
| `other-work` | The loop does more than a copy or a fill. |

`vectors`:

| Reason | Meaning |
| --- | --- |
| `vectorized` | A copy of the loop does `passes` passes at a time. |
| `branches` | A branch in the body leaves the loop. |
| `costly` | The work that a branch can skip costs more than the lanes save. |
| `check` | An access of an array in the loop tests its index. |
| `effect` | The loop has a call, a division by a value that can be 0, or another effect. |
| `float-order` | The loop makes a total of floats, and lanes change the order of the additions. |
| `order` | A pass needs a value of the pass before it. |
| `overlap` | A pass can read an element that an earlier pass writes. |
| `index`, `stride` | An index is not the counter plus a value from before the loop. |
| `test` | The loop does not count up by one to a limit from before the loop. |
| `operator`, `type` | An operator or a type has no form in lanes. |
| `read`, `write` | The array of an access changes in the loop, or its elements have no lanes. |
| `no-result` | The loop writes no array and makes no total. |
| `large` | The body has more than 64 instructions. |
| `short` | The loop has a constant number of passes, and they are too few. |

[ARRAY-ALGEBRA.md](ARRAY-ALGEBRA.md) and [REUSE-CONTRACT.md](REUSE-CONTRACT.md)
have the reasons of `fusion`, `reuse` and the `std/ndarray` kernels.

## A new remark

1. Write the remark where the pass declines, with a code and a text that tell
   what the program can change.
2. Put the numbers of the decision in the data.
3. Add a line with a `want` comment to the program of
   `internal/testing/e2ecompiler/self_host_remarks_test.go`.
