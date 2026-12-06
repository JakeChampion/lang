# A cycle counts a slot that a caller outside consumes

2026-12-06. Each target. The change is in `ownership.cycle_quiet` and
`semsource.infer_rows`. Closes #19772.

## The shape

```
function expr(e: E, s: St): V {
    match (e) {
        Num(k) => { return V { s: emit(s, k), id: k }; },
        Call(x) => { return method(x, s); },
        ...
    }
}
function method(x: E, s: St): V {
    let probe: i32 = s.n;
    let v: V = expr(x, s);
    return V { s: v.s, id: v.id + probe };
}
```

`expr` and `method` are a cycle. The slot `s` of `method` is quiet: it goes
only to `expr`, in the cycle. The slot `s` of `expr` is consumed, because
`emit` is outside the cycle and consumes it. A caller of `expr` keeps its
state alive, so neither slot is eager.

Thus `method` borrowed `s` and gave it to the consumed slot of `expr`. Each
call retained the state. `emit` then found the array shared and copied it.
The time of the chain grew with the square of its length.

The compiler has this shape. `semsource.call` gives the `State` to
`method_call`, and `method_call` gives it to `expr`. Each `.len()` read
emits through `semsource.emit`, which copied the instruction list of the
block. `bin/fern -check` on 16000 locals took 5.86 s.

## The change

`infer_rows` runs the worklist two times. The first pass is the greatest
fixpoint as before. The second pass starts from the rows of the first pass.
In it, a call of the cycle counts a quiet slot when an escape outside the
cycle consumes the slot. The second pass only adds counts, so it stops.

## Measurements

The case `cycle-slot-consumed-outside-the-cycle-takes-a-count` of
`TestSelfHostOwnershipInference`, a chain of 300, on x86-64, arm64 and wasm:

| | allocations |
| --- | --- |
| before | 1503 |
| after | 911 |

900 of the 911 are the nodes of the chain.

The third row of `TestSelfHostLocalsCompileInLinearTime`, x86-64, user
time of `-check`:

| Locals | `bin/fern` before | `bin/fern` after | `bin/fern-selfhost` after |
| --- | --- | --- | --- |
| 4000 | not measured | 0.14 s | 0.14 s |
| 8000 | 1.4 s | 0.27 s | 0.32 s |
| 16000 | 5.86 s | 0.67 s | 0.73 s |
| 32000 | 25 s | 2.13 s | 2.39 s |

The values before for 8000 and 32000 locals are from #19772.

The test now measures the compiler that stage0 builds and the compiler that
it builds in turn (`e2eharness.ShippedFern`). Before, it measured stage 1
only, and stage 1 did not show the fault.

## The next lead

From 16000 to 32000 locals the time still grows by 3.2 times. The scan of
`slc_walk` causes it. #19770 removes that scan.
