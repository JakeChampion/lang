# Share rigid type substitutions across a function signature

Part of #11534 under #8171.

The checker collects the type parameter names from the function, its receiver and its bounds. It maps each name to a rigid type for use inside that function. The return type, receiver and parameters all use the same ordered list. Previously, each signature position constructed its own copy. Now each function scope constructs the list once. Each signature position still resolves its type with the names visible at that position.

## Stage-2 compiler cost

Both compilers used the same source tree at `b27fe3e255cd`. The ordinary workload was `compiler/drivers/checker_check_run.fern`, the executable checker test driver. The compiler path, current directory, input paths and output path matched within each pair. Callgrind counted x86-64 instructions with verification enabled.

| Workload | Main instructions | Branch instructions | Instructions saved |
| --- | ---: | ---: | ---: |
| Full checker compile | 99,201,060,573 | 99,197,722,887 | 3,337,686 |
| Check only | 19,117,058,586 | 19,112,985,394 | 4,073,192 |
| 1 generic argument | 21,306,003 | 21,305,021 | 982 |
| 8 generic arguments | 22,046,572 | 22,036,401 | 10,171 |
| 32 generic arguments | 24,671,058 | 24,629,207 | 41,851 |
| Scalar, no arguments | 19,818,057 | 19,818,237 | -180 |
| Generic method fixture | 26,644,583 | 26,640,953 | 3,630 |
| Persistent map benchmark | 1,503,889,509 | 1,502,303,810 | 1,585,699 |
| String sort benchmark | 1,055,487,345 | 1,054,983,025 | 504,320 |

Each generated generic function declares one type parameter and accepts 1, 8 or 32 values of that type. It returns the last value. The caller checks that value. The scalar control calls a function with no type parameters or arguments.

The full compile allocated and freed 77,121,143 objects on main and 77,105,237 on the branch. Both emitted the same x86-64 binary. The branch saved 15,906 allocations.

## Output checks

Both compilers reproduced their stage-2 executables at stage 3. The branch executable grew from 22,421,840 to 22,422,096 bytes. Both compilers produced identical output on six fixed checker targets, WASI HTTP and the two `freestanding` targets.

The emit-hash reports matched on all 6,354 rows, with 4,497 identical binaries and 1,857 refusals. The report SHA-256 was `e7e954adea8ff685f713fdba4655560ee314a6241653b249226a6b7c9dfeca6c`. All 541 JSON diagnostics matched.

The focused checks compared 57 binaries and their executions on x86-64 Linux, ARM64 Linux and WASI. They also compared 39 expected refusals. The cases cover generic functions, receiver types, constant parameters, trait bounds and callbacks.

The two benchmarks also returned the expected results on all three targets. The map returned 11 and the sort returned 23. Each compiler passed 115 ownership certifier cases.

## Reproduction

Build `compiler/fern.fern` twice from the pinned stage 0 on each revision with `-target x86-64-linux`. Set `FERN_IR_VERIFY=quiet`, `FERN_RC_CERTIFY=1` and `FERN_RC_CERTIFY_MEMO=0`. Use the same compiler path for each revision. Run the stage-2 compiler on the fixed main source with these arguments.

```
-target x86-64-linux -o out compiler/drivers/checker_check_run.fern internal/stdlib
-check compiler/drivers/checker_check_run.fern internal/stdlib
```

Read the instruction count from `valgrind --tool=callgrind`. For the allocation count, build each stage-2 compiler with `FERN_LEAKCHECK=1` and repeat the full compile.

## Integration with the checker driver and WASI fixes

Main moved the checker benchmark entry point to `compiler/drivers/checker_check_run.fern` in #17983. The comparison on `b56ce6e63662` uses that entry point. Each tree matched Git for 5,905 compiler, standard library and conformance inputs.

The two stage-1 compilers measured 37,409,140 bytes in 594,113 shared-array copies on main source. They measured 37,410,248 bytes in 594,117 copies on branch source. The branch records both counts for its source.

Main refuted 5,409 planted ownership errors and weakened 218. The branch refuted 5,408 and weakened 219. Both missed 245. Only the record for `build_func_scope` differed.

On the fixed source pair, a separate trace identified the mutation that removed the middle retain. Main detected the imbalance. The branch left one value unproved. Both compilers refuted the mutations that removed or duplicated the middle release.

The integrated compilers passed all 96 focused signature comparisons. Both also passed the new bare statement head and JSON controls on three targets. They emitted identical binaries for the new scalar return test on all three targets. Both compiled the corrected `find` from #17991 for x86-64 Linux and WASI. The six WASI smoke cases matched native output and exit status for each compiler.
