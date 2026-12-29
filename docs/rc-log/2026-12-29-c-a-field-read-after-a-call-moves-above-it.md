# 2026-12-29 — a field read after a call moves above it

`semsink.moves_above_spend`. Refs #21664.

## The shape

```fern
let v = define(s, i);
s = note(v.s, s.names[i % 64], v.id);
```

`define` takes `s` and gives back a new state. Only `s.names` is necessary
after the call. The read was below the call, so the plan held all of `s`
across it. `define` then found `s` shared, and copied each list that it
changes.

The compiler builds its graphs with this shape. `semsource.merge_env` calls
`define` for each phi, and then reads `s.names`. Thus the list of the values
of a function was copied one time for each join.

## The change

A record does not change, so a read of a field gives the same value above the
call. `moves_above_spend` moves the read. `s` then dies at the call, and the
plan holds only `names`.

`docs/RC-DESIGN.md` has the conditions. Liveness is necessary only when a
block has a candidate.

## Measurement

x86-64.

| | before | after |
| :-- | --: | --: |
| allocations, 1000 passes of the loop above | 3000 | 0 |
| compile of 4000 `defer` statements | 0.83 s | 0.47 s |
| compile of a match with 4000 integer arms | 0.62 s | 0.51 s |

A part of the `defer` row comes from `semsource.escaping_bindings`, which now
counts the uses of a name with an index.

Six of the 2834 conformance programs get different code. Four are smaller, and
the other two keep their size. The compile time of the compiler does not
change.

## Witnessed

The `field-after-call` rows of `TestSelfHostHeldPayloadBesideMovedRoot` run the
loop on x86-64, arm64 and WASI. The compiler verifies all of its functions
with `FERN_IR_VERIFY=1`.

## Traps

- With an explicit `own` parameter, the checker refuses this shape (E051).
  Only a parameter with an inferred count has it.

## Next lead

`semthread.thread` forwards a chain of joins one at a time. Each step makes the
list of the predecessors again, so the cost grows with the square of the
number of arms.
