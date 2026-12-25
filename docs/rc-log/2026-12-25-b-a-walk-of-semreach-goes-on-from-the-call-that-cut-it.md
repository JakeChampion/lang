# 2026-12-25 — a walk of semreach goes on from the call that cut it

`semreach.reach`, `resumed`, `absorb_resumed`, `woken_all`. Against
2026-11-04-c, which ends a block at a call that does not return, and
2026-11-09-k.

## The shape

```fern
function h0(x: i32, y: i32): i32 { return x * 2 + y; }
// h1 to h7999 have the same shape.

function main(): i32 {
  let t = args().len();
  t = h0(t, 0) % 1000003;
  // 7,999 more lines, each with a different callee
  print(t);
  return 0;
}
```

A callee that the analysis did not walk yet has no result, and a call of it
cuts its block. The first walk of `main` thus stops at `h0`. `h0` then gets
its walk and gives a result, and `main` is in the queue again. The second
walk of `main` started at the first instruction and stopped at `h1`.

Each new callee thus cost one walk of all the instructions before its call.
`absorb` also read those instructions again. A function with N different
callees in a line cost N * N / 2 instruction visits.

## The change

`reach` keeps the walk of each function, as before. The world has one more
flag for each function, `full`. Each change that puts a function in the queue
sets the flag, but one does not. That one is the first result of a callee.

When a function comes off the queue with a walk and without the flag,
`resumed` goes on from that walk. The only change since that walk is that
some callees gave a first result. A call of such a callee had no value in
that walk, and it cut its block. Thus no instruction of that walk read a
value that is different now.

`resumed` walks each cut block from the call before its cut. The usual loop
then walks each block that a changed value or a new edge reaches.

`absorb_resumed` reads only the instructions that the walk read. It also
publishes the result of each block that returns. A change of the value that
a block returns does not make the walk visit the block again. A stale
result cuts live code in a caller.

## Measurement

x86-64, the compiler built by itself. The program above, by its number of
callees:

| callees | before | this change |
| --: | --: | --: |
| 2,000 | 0.41 s | 0.25 s |
| 8,000 | 4.67 s | 1.60 s |
| 32,000 | 81.5 s | 29.4 s |

With 4,000 callees, under Callgrind 3.22:

| compiler | Ir |
| --- | --: |
| before | 18,862,781,742 |
| this change | 6,292,825,563 (−66.6%) |

The compile is not linear yet. The searches of `ssasem.find_contract_in`
and the last-use scan of the checker also grow with the square of the
callees. They are a separate change.

The compiler with this change and the compiler before it give the same
bytes for the compiler itself. They also give the same bytes for six
programs of `tests/stdlib` and `examples/android` on x86-64, arm64 and wasm.
