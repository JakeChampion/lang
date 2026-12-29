# 2026-12-29 — a read after a write reads its result

`semhoist.forward`, `semsource.forwarded_reads`. Issue #21613.

## The shape

```fern
function chained(own out: u8[], n: i32): u8[] {
  for k in 0..n / 4 {
    let i = 4 * k;
    out = out.with(i, level(out[i], 7)).with(i + 1, level(out[i + 1], 7)).with(i + 2, level(out[i + 2], 7));
  }
  return out;
}
```

The second `with` reads `out[i + 1]` after the first `with` took `out`. Thus
the first `with` copied the array on each pass of the loop.

`semhoist.hoist` moves such a read above the write, but only in one block and
only past instructions that cannot trap in another way. `level` has a
division. A function with a branch gives more than one block, and a call
stops the search.

## The change

After `w = with(a, i, v)`, a read of `a` at another index reads `w`. No
instruction moves. `docs/RC-DESIGN.md` section 1.1 has the conditions.

The step runs after the range proofs, so each read that `hoist` can move is
moved as before.

## Measurement

x86-64, `-O`, the function above, least of three runs.

| bytes | before | after |
| --: | --: | --: |
| 40000 | 10385 us | 34 us |
| 80000 | 42751 us | 71 us |
| 160000 | 176211 us | 143 us |

The time before grows with the square of the size.

## Witnessed

The three `TestSelfHostReadAfterWriteReadsItsResult` tests run one program
on x86-64, arm64 and WASI. It has a chain with a division, a chain with a
branch and a chain with a call. The three loops allocated 3000
arrays before and allocate none now. The test also has the shapes that must
not change:

- A read of the element that the write changed.
- An index that is the index of the write only at run time.
- A result that a second write takes on one path before the read.
- A chain on a parameter that the caller keeps. The first write copies the
  array one time.

The program is clean under `FERN_SANITIZE=1`, `FERN_IR_VERIFY=1` and
`FERN_RC_CERTIFY=report` on x86-64, and gives the same output on arm64, on
WASI and in the interpreter.

## Traps

- `FERN_DEBUG_SEM_DUMP` prints the graph before this step and before
  `hoist`. A read that the dump shows after its write can be above it in the
  graph that the plan reads.
- An `append` is not a link of the chain. A read at the old length traps on
  the array and does not trap on the result.
