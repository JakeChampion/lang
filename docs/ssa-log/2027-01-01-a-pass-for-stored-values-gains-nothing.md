# A pass for stored values gains nothing

Issue #22594 asks for a pass that gives a stored value to a later load, and that
removes a store that a later store overwrites. Commit 4927ad5102 has such a pass for the
accesses in one block. It is not in the compiler, because it costs more than it gains.

The pass gives the result that the issue asks for on its two examples of the issue: `xs.with(0, k).with(0, k + 1)` has
one store, and `xs.with(1, k)[1]` has no load.

## The numbers

Each count is from callgrind on x86-64. The first three rows are the compiler, built with
and without the change, when it compiles `bench/vision/page.fern` with one job.

| Change | Instructions | Data reads |
|---|---|---|
| The pass | +0.0004% | +0.0001% |
| The pass, and one load for two equal loads in a block | -0.0011% | -0.0183% |
| The pass, and a loop that stores to a field does not keep its field loads | +0.0004% | +0.0010% |
| The cost of the pass in a compile | +0.1648% | +0.1720% |

The third row is not a safe change. It ignores each store to a field, so it shows the most
that a better alias query can gain in `hoisted_invariants`.

The code of 85 of 263 programs in `bench` and `examples` changes, but only in a few
functions of each. The test of Brotli has 0.3% fewer data reads, and the test of the Opus
CELT frame has 0.0005% fewer. Of the 56 programs at the top level of `bench`, only
`http_hello` changes, so the gate of `scripts/perf-bench` does not see the pass.

**The probable cause.** The semantic passes remove most of these accesses before the machine
SSA. No count confirms this.

## Before a new attempt

- No measurement covers accesses in different blocks, or arm64.
- A raw `__store_i64` has the same kind of instruction as a store to a field. A pass that
  removes stores must tell them apart.
- A removed store can hold a bounds check. Its error and its line must stay the same.
- Measure a program that compiles completely. A program with no `main` stops before the
  machine SSA, and its counts do not show a change in these passes.
