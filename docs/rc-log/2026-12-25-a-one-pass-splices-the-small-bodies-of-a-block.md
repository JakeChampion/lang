# 2026-12-25 — one pass splices the small bodies of a block

`seminline.splice_small`, `splice_calls`. Against 2026-12-24-a, which lets a
straight body of at most 4 instructions into a caller of each size. Issue
#21174.

## The shape

```fern
function g0(f: (i32) => i32): i32 { return f(0); }
// g1 to g99 have the same shape.

function main(): i32 {
  let t = 0;
  let k0 = 0; t = t + g0((x: i32): i32 => x + k0);
  // 599 more lines of this shape
  return t % 7;
}
```

`splice_calls` splices at most 64 calls into one caller in one round, and the
loop for tiny callees has 4 rounds. A caller with more than 256 calls of tiny
callees thus stopped at the limit. 344 of the 600 calls of the program stayed
calls, and the compiler printed that `seminline.tiny` did not settle.

The limit was necessary, because each splice had a cost that grew with the
caller. `splice_in_place` built the instruction list of the block again.
`splice_calls` counted the instructions of the caller again. `with_tables`
copied the tables of the caller.

## The change

`splice_small` runs before the loop of `splice_calls`. It takes each call of
a callee that `no_larger_than_its_call` accepts, when the callee is not a
constructor and not a shared body. Those two need an examination of the
caller, and the loop of `splice_calls` keeps them.

One pass builds the instruction list of each block. The tables of the
function stay in one record, `Small`, for the full pass. A callee adds its
contracts, records, enums, anchors, environment rows and debug rows to that
record. The contracts and the environment rows have an index, so a callee
costs its own size.

A splice of `splice_small` does not count against the 64 splices of a round.
Such a body is no larger than its call, so the count has nothing to limit.

## Measurement

x86-64, the compiler built by itself, the program above:

| | calls left in `main` | the line about rounds |
| --- | --: | --- |
| before | 344 | printed |
| this change | 0 | not printed |

The program of `TestSelfHostClosuresOfOneTypeCompileInLinearTime` with 1,600
closures compiles in 0.95 s. It took 0.97 s before.

Eight programs of `tests/stdlib` and `examples/android` compile to the same
bytes as before. The x86-64 executable of the compiler changes by 32 bytes.
