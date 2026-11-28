# Reuse the assignment target type in literal inference

Part of #11534 under #8171.

The checker looks up an assignment target in the current scope to find its literal inference group. A target outside a group also supplies the expected type for the assigned value. Both operations now read the same type. Shadowed targets still use the nearest declaration. An unresolved name still supplies the unknown type for that name.

## Compile costs

Both stage-2 compilers read the same source from `4682c79183a5`. Callgrind counted x86-64 instructions with verification enabled. Each pair used the same compiler path, input paths, arguments and output path.

| Workload | Main | Branch | Instructions saved |
| --- | ---: | ---: | ---: |
| Full checker compile | 99,912,326,179 | 99,911,451,577 | 874,602 |
| Check only | 15,046,688,794 | 15,044,949,854 | 1,738,940 |
| 0 assignments, settled target | 18,301,964 | 18,301,964 | 0 |
| 1 assignment, settled target | 18,393,189 | 18,393,052 | 137 |
| 16 assignments, settled target | 19,835,378 | 19,833,186 | 2,192 |
| 128 assignments, settled target | 30,376,536 | 30,359,000 | 17,536 |
| 128 assignments, inferred target | 30,072,389 | 30,072,517 | -128 |
| 128 assignments, annotated control | 29,670,866 | 29,670,866 | 0 |
| `compound_assign_wider` | 73,748,507 | 73,744,291 | 4,216 |
| `function_reassignment_across_value_blocks` | 178,649,113 | 178,645,361 | 3,752 |
| `literal_local_read_at_two_widths` | 19,193,864 | 19,193,865 | -1 |
| `coreutils/true.fern` | 1,305,955,994 | 1,305,840,869 | 115,125 |
| `coreutils/sort.fern` | 6,107,389,706 | 6,106,802,896 | 586,810 |
| `bench/hex_encode.fern` | 913,684,962 | 913,588,554 | 96,408 |

The full compile emitted the same checker binary. Each build allocated and freed 76,451,933 objects and ended with zero live bytes. The stage-2 compiler shrank by 64 bytes.

A separate instrumented build counted entries into the branch that used to repeat the lookup. On the fixed checker compile it counted 4,190 entries. It counted 2,999 on `coreutils/sort.fern`. For both programs, the compiler produced identical binaries with and without instrumentation.

## Reproduce the comparison

Build `compiler/fern.fern` with the pinned stage 0 for x86-64 Linux. Use that compiler to build the same source again. Point `./cc` at each stage-2 executable in turn. Run these commands from the fixed main tree.

```sh
export FERN_IR_VERIFY=quiet FERN_RC_CERTIFY=1 FERN_RC_CERTIFY_MEMO=0
valgrind --tool=callgrind --callgrind-out-file=/dev/null ./cc -target x86-64-linux -o out compiler/checker.fern internal/stdlib
valgrind --tool=callgrind --callgrind-out-file=/dev/null ./cc -check compiler/checker.fern internal/stdlib
```

For the fixture, declare `let seed = 1;` and `let acc: i32 = 0;` in `main`. Repeat `acc = acc + seed;` the specified number of times. Return `acc` minus that number. For the inferred target, omit the type of `acc`. For the annotated control, give both locals the type `i32`.

## Verification

Both compilers reproduced their stage-2 binaries at stage 3. The two `scripts/selfhost-emit-hashes` reports matched on 6,333 rows. They contained 4,485 identical binary pairs and 1,848 cases that both compilers refused. The report SHA-256 was `74bafd20b1d3cb02fea3dd80ef14d222479342fc9bd66f0661039ab333484c13`.

All 538 expected-error JSON reports matched. Six fixed checker outputs, the HTTP component and the assembly for both bare-metal targets also matched. The 78 assignment and literal comparisons passed across x86-64 Linux, ARM64 Linux and WASI. The WASI file-handle case used a writable temporary directory. Twelve further executions covered a parameter, shadowed locals, an inferred target and a tuple. Both compilers gave the same E001 and E047 diagnostics for the negative controls.

## Integration with main

On `df57cc45c9c2`, both compiler builds used the same source as the first integration tested by GitHub. Both integrated stage-1 compilers counted 58,004,288 shared-array bytes in 1,007,485 copies on main source. Both counted 58,004,472 bytes in 1,007,488 copies on branch source. The first integration pinned its two measured totals.

All 2,385 per-function mutation records matched. Both compilers refuted 5,398 mutations, weakened 229 and missed 233. Each counted 747 native and 71 WASI operations without an ownership proof. Main pinned 5,397 refuted, 230 weakened and 739 native operations at this commit.

The branch includes the official baseline update on main at `15e46463b422`. On its main input, both compilers measured 58,029,156 shared-array bytes in 1,007,429 copies. On the branch input, both measured 58,029,340 bytes in 1,007,432 copies. The branch pins the two counts for its source. The updated main pins use the measurements from its earlier run on `df57cc45c9c2`.

At this commit, both compilers reported 747 native operations and 71 WASI operations without a proof of ownership. They refuted 5,398 mutations, weakened 229 and missed 233.

The paired compilers passed the audio codec suite, a generic struct method with a tuple argument, and the 128-assignment program on all three targets. Both native targets returned the expected user and group IDs.
