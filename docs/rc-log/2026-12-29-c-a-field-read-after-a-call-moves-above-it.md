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

## The joins of many arms

A match with N arms makes a chain of N joins. `semthread.forward_empty_joins`
forwarded the chain one join at a time, and each step made the operands again.
It now finds all the joins of a round first, and then makes each remaining
join one time.

A join can also have N predecessors. These places did work for each
predecessor that grew with N:

- `ssa.dominance` starts at the last predecessor, which is the deepest one.
- `ssalive.graph_error_at` marks the predecessors, and compares the count of
  the edges.
- `ssa.refreshed_preds` and `ssa.position_preds` compare a new edge with the
  last one only.
- `ssarc.depth` finds an open label by the rank of its block.
- `ssa.edge_moves`, `ssa.same_edge_values`, `ssaunits`, `ssarc.edge`,
  `ssaalloccheck` and `rccertify` do not look for the edge when the join has
  no phi.

A match on integers is also an `else if` chain. `checker.lu_stmts` had a frame
for each `else if`, and copied the list of the frames each time.
`checker.lu_if` keeps only the innermost of these frames. The other ones
declare nothing and have no later statement.

The output is the same, byte for byte. This table has the time of one compile
on x86-64, with all the changes.

| | before | after |
| :-- | --: | --: |
| a match with 8000 integer arms | 2.21 s | 0.60 s |
| a function with 8000 defers | 3.80 s | 1.26 s |
| a match with 4000 string arms | 0.98 s | 0.59 s |

`TestSelfHostConstantArmsAndDefersCompileInLinearTime` keeps the first two.

## The live rows

`ssalive` had a bit in the row of each block for each operand of a phi. A
value that only the edge out of its own block reads is live nowhere but at the
end of that block. It now has no bit. `Flow.leaving` has these values for each
block, and `live_out_ids` merges them in the order of the values.

The instructions to compile two chains of 4000 `&&` go from 3101 M to 2330 M.
The growth from 1000 to 4000 is now 4.05 times. This repairs #21686.

## A block that binds nothing

`semsource.leave` copied the list of the names in scope at the end of each
block. It now does this only when the block made a binding. A function with
8000 defers compiles in 0.65 s and not in 1.26 s, and the growth from 2000 is
5.0 times. `semsource.merge_env` still compares each name at each join, and
that is the largest part of the growth that stays.
