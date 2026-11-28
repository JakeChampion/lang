# Reuse the local declaration index in ownership analysis

Part of #11534 under #8171.

The last-use pass decides which local names can hold only fresh values. It already has a name index whose entries follow declaration order. For each entry, the pass now checks whether the index returns that position for the name. It visits each distinct name once and drops the separate list of names it used to search. The test for freshness examines every declaration and assignment for the name. A hash collision still requires an exact name match.

## Compile costs

Both stage-2 compilers read the checker and standard library from `7475b4cd6161`. Callgrind measured x86-64 instructions with verification enabled. Each pair used the same compiler path, source paths, output path and arguments.

| Workload | Main | Branch | Instructions saved |
| --- | ---: | ---: | ---: |
| Full checker | 97,418,644,801 | 97,416,896,172 | 1,748,629 |
| Check only | 15,044,897,086 | 15,043,148,368 | 1,748,718 |
| 1 owned local | 36,840,123 | 36,840,263 | -140 |
| 16 owned locals | 43,982,463 | 43,980,285 | 2,178 |
| 64 owned locals | 71,087,223 | 71,029,582 | 57,641 |
| 256 owned locals | 241,800,116 | 241,049,798 | 750,318 |
| Scalar control | 17,804,275 | 17,804,363 | -88 |
| `callback_fresh_local_last_use` | 877,816,826 | 877,815,750 | 1,076 |
| `own_arg_redeclared_fresh_local_and_owned_alias` | 194,382,302 | 194,381,995 | 307 |
| `own_local_destructured_at_last_use` | 52,507,840 | 52,507,340 | 500 |

The full compile emitted the same binary on both sides. Main allocated and freed 75,005,343 objects. The branch allocated and freed 75,003,944, a reduction of 1,399. The 256-local fixture saved 8 allocations. Both runs finished with zero live bytes. The stage-2 compiler shrank by 320 bytes.

## Reproduce the measurements

Build `compiler/fern.fern` for x86-64 Linux with the pinned stage 0. Use that executable to build the same compiler again. Set `cc` to each stage-2 compiler in turn and run these commands in the fixed source tree.

```sh
export FERN_IR_VERIFY=quiet FERN_RC_CERTIFY=1 FERN_RC_CERTIFY_MEMO=0
valgrind --tool=callgrind --callgrind-out-file=/dev/null ./cc -target x86-64-linux -o out compiler/checker.fern internal/stdlib
valgrind --tool=callgrind --callgrind-out-file=/dev/null ./cc -check compiler/checker.fern internal/stdlib
```

For the numbered fixtures, define a record `Box` with one `items: i32[]` field. Mark `take(own b: Box): i32` with `@noinline` and return `b.items[0]`.

In main, set an `i32` total to zero. Declare N distinct locals of type `Box`, each with `items: [1]`. After each declaration, add the result of `take` on that local to the total. Return the total minus N. The scalar control returns zero.

## Verification

Both compilers reproduced their stage-2 binaries at stage 3. Two runs of `scripts/selfhost-emit-hashes` matched on 6,333 target and fixture pairs. They produced 4,485 identical binaries and the same 1,848 refusals. The report SHA-256 was `c177a6d3401422b35a4c6f9a37eb3b495c3f4ed05ee7d0d93373a8e199c1d53d`. All 538 expected-error JSON diagnostics, six fixed checker binaries, the HTTP component and both `freestanding` assembly outputs matched.

The ten last-use and ownership programs passed on x86-64 Linux, ARM64 Linux and WASI. All four generated workloads passed on each target. Four negative cases gave identical errors. A direct probe checked the order of selected names for duplicates, empty names, initializers with different owners and hash collisions on all three targets. The focused Go ownership tests, both compiler lint ratchets and the formatter passed.

## Integration with main

Main `ebb6030f5ba0` includes the change to a callback that is replaced before its first use. Both compilers accepted the repaired case. Before that merge, the fixed main and branch compilers both returned E050. Both compilers passed all 333 callback-loan cases on each of the three targets. The 37 tests in `android_draw_test.fern` passed on each target.

The original 30 focused executions and four negative diagnostic comparisons passed again on the merged sources.

For each input, both stage-1 compilers counted the same shared-array bytes and copies. On the main checker they counted 58,028,848 bytes in 1,007,300 copies. On the branch checker they counted 58,032,804 bytes in 1,007,325 copies. The branch pins its measured totals. The source change added 3,956 bytes and 25 copies.

All 2,385 per-function mutation records matched between main and the branch. Both counted 739 native driver operations and 71 WASI checker operations without an ownership proof. Both refuted 5,397 mutations, weakened 230 and missed 233. Compared with the earlier main, one mutation in `ocl_facts` moved from refuted to weakened. These two counts on main differ from its pins of 5,398 and 229.

On fixed `ebb6030f5ba0` sources, stage 2 checked `compiler/checker.fern` in 15,050,507,664 instructions on main and 15,048,758,987 on the branch. The branch saved 1,748,677 instructions.

Both integrated compilers reproduced themselves at stage 3. The conformance reports matched on all 6,333 rows, with 4,485 identical binaries and 1,848 refusals. The report SHA-256 was `c177a6d3401422b35a4c6f9a37eb3b495c3f4ed05ee7d0d93373a8e199c1d53d`. The 538 error diagnostics and nine fixed target outputs also matched.
