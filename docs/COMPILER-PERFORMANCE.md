# Compiler performance

Status: [plan] measurement process and priorities, updated 2026-12-17.

Fern aims to have one of the fastest parsers and self-hosted compilers in the world.
Correct diagnostics, ownership proofs, and generated code remain requirements.
The [parser record](PARSER-PERFORMANCE.md) describes the first article-based changes.
The [profiling reference](PROFILING.md) describes the native CPU and allocation profilers.

## Phase table

`fern -phase-report` prints one row on stderr for each phase of a compile.
`scripts/phase-bench` compiles fixed workloads with it and prints each table.

| Phase | Work |
| --- | --- |
| `load` | Read and parse the entry and each module that it imports. |
| `check` | Type-check the program, with the tree shake and the native bindings before the checker. |
| `prepare` | Fold the constants, shake the tree again, and check the target and the capabilities. |
| `plan` | Plan the semantics and the ownership, and lower each body to IR. |
| `emit` | Make the assembly text from the IR: SSA, register allocation and code generation. On wasm, also make the module or the component. |
| `link` | Assemble and link the image. |
| `write` | Write the output file. |

Each row gives the wall time, the processor time, the peak RSS, and the arena growth of its phase.
The arena column does not count a block that the allocator uses again.
The report does not count allocations.
A program that reads `__heap_alloc_count()` adds a counter to each of its allocations.
In the compiler, that counter adds cost to each compile, also when the report is off.

Measured at main `8d5bb0750` on a 4-core x86-64 Linux container, with `bin/fern` built from that commit.
Each workload compiles to `x86-64-linux` with `-o`.

| Phase | `self` ms | `self` peak RSS MB | `generated` ms | `generated` peak RSS MB | `hello` ms |
| --- | --: | --: | --: | --: | --: |
| `load` | 2,811 | 401 | 99 | 79 | 0.3 |
| `check` | 12,753 | 589 | 462 | 91 | 0.5 |
| `prepare` | 4,759 | 623 | 82 | 91 | 0.1 |
| `plan` | 32,942 | 2,385 | 1,286 | 263 | 1.3 |
| `emit` | 18,501 | 2,635 | 836 | 277 | 32.4 |
| `link` | 1,366 | 2,871 | 83 | 303 | 0.9 |
| `write` | 7 | 2,871 | 1 | 303 | 0.1 |
| total | 73,139 | 2,871 | 2,848 | 303 | 36.0 |

| Workload | Lines | Lines/s | Peak RSS MB per 1000 lines |
| --- | --: | --: | --: |
| `self`: `compiler/fern.fern` and the stdlib that it imports | 386,750 | 5,287 | 7.4 |
| `generated`: 2,000 units of structs, loops and strings | 55,791 | 19,590 | 5.4 |
| `hello`: a program of 4 lines | 4 | 111 | n/a |

The compiler of that commit runs on one core, so the processor time is almost equal to the wall time.
`plan` is 45% of the self-build, and the peak RSS grows by 1.8 GB in it.
In `hello`, `emit` is 32 of the 36 ms: the fixed cost of one compile is the code of the runtime.

## Other compilers

`scripts/compile-bench` compares the time and the peak memory of a compile with GCC, Clang, Rust, Go and Zig.
It writes one program in each language, with 1,000, 10,000 and 100,000 lines.
It makes a check, a build with no optimization and a build with optimization.
The [comparison of 2027-01-02](benchmarks/compile-time-2027-01-02/README.md) has the results:

- With one job, Fern makes an optimized build faster than each of the others, at each size.
- With four jobs, Go is faster at 100,000 lines, because the `plan` phase of Fern uses one job.
- A check of 100,000 lines takes 2.3 s, which is 10 times the time of GCC.

## The cost gate

`scripts/phase-bench --cost` counts the instructions of a compile with `-jobs 1` under valgrind.
The Perf lane compares the counts with `.github/compile-cost-baseline.txt` on x86-64.

| Workload | Program |
| --- | --- |
| `hello` | A program of 4 lines: the fixed cost of one compile. |
| `generated` | 1,000 units of structs, loops and strings. |
| `frontend` | `compiler/drivers/fmtcheck_run.fern`: the lexer, the parser and the printer of the compiler. |

`frontend` takes the place of the self-compile, which takes more than 30 minutes under valgrind.

The lane fails for a move of more than 1% in the instructions of a compile.
The limit is 2% for the instructions of one phase and 3% for the peak of the heap.
The failure names the phase.
The time of each phase and the peak RSS go to `refs/notes/perf`, and no gate reads them.
The peak RSS includes the pages of the compiler image, and their number changes between runs.

`FERN_DEBUG_LAST_PHASE=plan` ends a compile after the `plan` phase.
The bench counts one compile for each phase, and the cost of a phase is the difference between two counts.
The environment and the cache of a host change the counts.
Thus the bench gives each compile a fixed environment and a warm cache.
The warm cache has the stdlib and the runtime units of each workload.

```sh
make bin/fern
scripts/phase-bench --cost report.txt
scripts/ci-check-perf .github/compile-cost-baseline.txt report.txt
```

To find the cause of a move, build the compiler with `-g` and compile the workload under callgrind.

## Growth with the size of the program

`scripts/scale-bench` finds work that grows faster than the program.
Each of its dimensions makes one part of a program large: functions, arms, fields, depth, literals, instances.
The bench compiles a program of size N and one of size 2N for x86-64, arm64 and wasm, and counts the instructions with valgrind.
It subtracts the instructions of an empty program from both counts.
A dimension fails when the larger count is more than 2.5 times the smaller one.
A dimension that is over the limit must have an issue, and its entry in `KNOWN` names the issue.
An entry that no target needs is also a failure.

The larger program then compiles without valgrind.
That compile fails when it takes more than 30 s or more than 2 GB of resident memory.

```sh
scripts/scale-bench                              # all dimensions and targets
scripts/scale-bench -d loops -t x86-64-linux     # one dimension on one target
```

To find the cause of a failure, compile the two programs under callgrind and compare the cost of each function.
A function whose cost grows by 4 when the program grows by 2 has the fault.
The bench needs a new dimension when the language gets a construct that a program can repeat.

## Repeated work in the self-build

This comparison is for the changes that remove repeated work from the `check`, `prepare`, `plan` and `emit` phases.
The base is main at `30937e06`, and the input is `compiler/fern.fern` of that commit for `x86-64-linux`.
The two compilers ran at the same time on a 4-core x86-64 Linux container, with `-jobs 1` and the certifier memo off.
The table shows one run of each compiler.

| Phase | Base CPU ms | Candidate CPU ms |
| --- | --: | --: |
| `load` | 1,870 | 1,660 |
| `check` | 8,700 | 8,000 |
| `prepare` | 5,880 | 4,190 |
| `plan` | 31,540 | 27,220 |
| `emit` | 19,260 | 18,560 |
| `link` | 1,330 | 1,360 |
| total | 68,580 | 60,990 |

The output bytes are the same, and the peak RSS does not change.
Callgrind counts fewer instructions for two smaller programs:

| Program | Base | Candidate |
| --- | --: | --: |
| 60 units of the `generated` workload | 571,238,220 | 559,414,217 |
| `compiler/drivers/lexer_check_run.fern` | 3,853,878,783 | 3,761,512,588 |

The small programs gain about 2%, and the self-build gains 11%.
Most of the removed work is in passes that read each instruction of the program again, and that cost grows with the program.

## Check in processes and one plan for each function

This comparison is for three changes: the check in more than one process, one plan for each function, and fewer walks in the certifier.
The base is main at `c0bc3ec00`, and the input is `compiler/fern.fern` of that commit for `x86-64-linux`.
The compilers ran one after the other on an idle 4-core x86-64 Linux container, with the certifier memo off.
The table shows wall times: the median of three runs for `-jobs 4`, and the mean of two runs for `-jobs 1`.

| Phase | Base, `-jobs 4` ms | Candidate, `-jobs 4` ms | Base, `-jobs 1` ms | Candidate, `-jobs 1` ms |
| --- | --: | --: | --: | --: |
| `check` | 8,973 | 5,440 | 9,156 | 8,867 |
| `plan` | 29,946 | 27,305 | 30,552 | 27,501 |
| `emit` | 8,602 | 8,404 | 19,833 | 19,307 |
| total | 56,442 | 50,130 | 68,043 | 64,144 |
| peak RSS of the parent, MB | 3,025 | 2,759 | 3,079 | 2,817 |

The output bytes are the same for each compiler and each count of processes.

The plan used the declared modes first, and then planned each changed function again with the inferred modes.
The inference reads only the graphs, so it now runs first.

A trial ran other passes of `plan` in worker processes, and it is not kept.
A worker writes reference counts, so the kernel copies the pages that the parent and the worker share.
Each of three spans had 110,000 to 170,000 page faults for each worker, and the system time went from 1.5 s to more than 5 s.
The trial showed no clear gain in wall time on a machine that also did other work.
The lowering of the functions is the one part of `plan` that uses more than one process (see "Parallel phases").

## Parallel phases

More than one process checks a large module, and on a native target more than one process makes its code.
`-jobs N` sets the largest count. The default is the count of the processors, and not more than 4.

The checker divides the functions into parts of almost equal numbers of statements.
The parent process annotates the module during the checks of the functions.

Then a worker checks the ownership rules and the instances of the generic functions, and it divides the ownership rules between more workers.
The parent runs the `prepare` phase at the same time, because those steps need the types only.
It reports nothing before the worker ends, so the diagnostics keep their order.
In the phase table, the wait for that worker is in `prepare`.
An instance that the limits refuse can have no end, so the parent then waits before `prepare`.

A worker returns only diagnostics. The parent puts them in the order of the functions, and `TestSelfHostJobsKeepTheDiagnostics` checks this.

At the end of `plan`, the functions are lowered to IR (`semlower.rows_lowered`).
Each function is lowered alone, and its IR is flat data, so a worker can send it back at a low cost.
The parent lowers a refused function again to find the reason.
A small module starts no process for this step.

The emitter divides the functions into parts of almost equal numbers of IR operations.
There are at most four parts for each process, and each process takes the next part that no process has (`worker.divide_outcomes`).
A part can take more time than its operations predict, so equal parts do not end together.
Each process has its own heap, so the reference counts stay non-atomic.

A part writes a mark in place of each label number and each table index.
The parent merges the parts in the order of the functions and puts the final numbers in.
Thus the output is byte-identical for each count, and `TestSelfHostJobsKeepTheOutput` checks this.
A small module has only one part and starts no process.

One self-build of `compiler/fern.fern` for `x86-64-linux` with `-jobs 4`, on a 4-core x86-64 Linux container with no other work and the certifier memo off.
Each number is the median of five runs (2027-01-01).

| Phase | One part for each process ms | Ownership beside `prepare`, and parts for the free process ms |
| --- | --: | --: |
| `check` | 4,800 | 3,080 |
| `prepare` | 4,310 | 3,750 |
| `plan` | 23,860 | 24,790 |
| `emit` | 7,710 | 7,400 |
| total | 43,460 | 41,980 |

About 600 ms of work moves from `prepare` to `plan`, because the second compiler ends the `prepare` phase earlier.

The next table compares main `2d29317bfb` with parallel lowering and the changes to the semantic plan below.
The input and the options are the same. Each number is the median of five runs (2027-01-01).

| Phase | Before ms | After ms |
| --- | --: | --: |
| `check` | 3,330 | 3,320 |
| `prepare` | 2,550 | 2,540 |
| `plan` | 25,470 | 23,330 |
| `emit` | 7,750 | 8,020 |
| total | 42,250 | 40,770 |

In an earlier run, the lowering step went from 2,830 ms to 1,570 ms.
The workers cost 950,000 more page faults and 1.6 s more system time in total.
The median `plan` of `compiler/drivers/checker_check_run.fern` goes from 6,280 ms to 5,737 ms. That of `compiler/drivers/lexer_check_run.fern` does not change, because it is too small for a worker.

A `fork` divides the huge pages of the parent into small pages: the parent goes from 536 MB of huge pages to 20 MB during `check`.
A trial made the huge pages again with `MADV_COLLAPSE` after the workers ended. The CPU time of `plan` did not change, so the compiler does not do this.

A trial on main `ca966e0136` divided the unit plans (`semlower.rows_planned`) between processes, as the lowering step does. The output was the same, and the time did not decrease.
The plans are about 1.6 s of the self-build. The median total of five runs was 43,076 ms before and 43,839 ms after.
One more `fork` at this point costs 770,000 page faults, 1.4 s of system time and 1.5 s of user time.
The probable cause is that the processes copy each page on which they change a reference count.

A step of `plan` must thus have much more than 1.6 s of work before its own workers are useful.

With `-jobs 4`, one process runs for 22 s of the 45 s of a self-build. Almost all of that time is in `plan`.
On the same computer, three separate compiles at the same time take as long as one, so the processors are not the limit.

`perf record -e cpu-clock` gives the time of each function, where callgrind gives its instructions. They are not the same in `plan`, because its functions wait for memory: `NameIndex.find` is 1.9% of the instructions and 3.2% of the time.

The time is almost flat: no function has more than 4% of it. So a large gain needs fewer walks of the module, not one faster function.
Two methods decrease the walks:

- A fixpoint reads each graph one time and keeps a list of what its next rounds need, with the names already resolved.
- The passes that read one function at a time run one after the other on that function, while its instructions are in the cache.

At main `2f767788fa`, these methods decrease `plan` from 25,955 ms to 24,805 ms.
The full time goes from 42,807 ms to 41,913 ms.
The values are medians of five interleaved pairs with `-jobs 4`, and one pair was slower. The output is the same.

A trial gave `semsink` a test that skips the liveness analysis when no call borrows a field read. It did not help.

## Quick builds

`-quick` makes a compile faster and the program slower.
It keeps each pass that a correct program needs: ownership, reference counts, reuse and register allocation.
It skips two groups of work:

- The passes that only make the program faster: inlining, range proofs, array fusion, the array kernels and flat arrays.
- The IR verifier and the certifier of reference counts. They find defects of the compiler, and they do not change the output.

`FERN_IR_VERIFY` and `FERN_RC_CERTIFY` turn the second group on again.
`-quick` and `-O`, and `-quick` and `-size`, are not permitted together.

One self-build of `compiler/fern.fern` for `x86-64-linux`, on a 4-core x86-64 Linux container, with the certifier memo off:

| Phase | `-jobs 1` ms | `-jobs 4` ms | `-quick -jobs 1` ms | `-quick -jobs 4` ms |
| --- | --: | --: | --: | --: |
| `check` | 10,668 | 10,346 | 10,557 | 10,518 |
| `plan` | 36,483 | 34,806 | 16,948 | 17,134 |
| `emit` | 19,154 | 9,004 | 8,691 | 4,880 |
| `link` | 1,497 | 1,688 | 1,387 | 1,494 |
| total | 75,704 | 62,435 | 44,383 | 40,478 |
| peak RSS of the parent, MB | 2,787 | 2,740 | 2,225 | 2,203 |

## Measurements

The November 20 comparison measures the last native Go CLI and the Fern compiler on the same October compiler source. It also measures the current self-build and a shared x86 assembler workload. [Results and raw samples](benchmarks/compiler-retirement-comparison-2026-11-20/README.md)

The [receiver membership experiment](benchmarks/compiler-receiver-union-index-2026-11-10/README.md) rejects an existing-index shortcut in two receiver queries.
Eight fixed balanced pairs per workload and proof-cache mode retain every sample.
Cold checker CPU medians increase from 11.8509315 to 13.118910 seconds, or 10.7%, with seven of eight candidate pairs slower.
The other three combinations have lower medians, with substantial paired variation.
The physical timing cause remains unknown.

All 84 normal and counter commands succeed, with identical emitted programs within each workload.
Allocation counts and median peak RSS remain equal in all four combinations.
The other gains do not justify the unresolved cold checker cost.
The incomplete instruction matrix stops after rejection, with its failed partial trace intact.
The earlier instruction reduction remains a separate historical result for the rejected source.

The final source retains main `e4494347` compiler code, receiver-query regression tests, and a kernel scheduler fixture repair.
Fresh main and retained compiler images match byte for byte.
All 20 targeted suites report 150 test and subtest passes, with zero skips.
Current native and interpreter Opus controls match the full reference output.
These retained correctness controls establish no compiler speedup or external rank.

The [receiver test integration](benchmarks/compiler-receiver-main-integration-2026-11-10/README.md) retains main `bcd223ba` owned-result contracts and compiler code.
Fresh main and retained normal compiler images match byte for byte.
All 23 targeted suites report 248 test and subtest passes without skips.
The separate entropy fixture control reproduces two stale negative-length expectations and then reports 58 passes after repair.
It preserves runtime refusal and every original valid-capacity check.
These source-specific correctness controls add no compiler performance claim.

The [interpreter target-search experiment](benchmarks/compiler-interpreter-targets-2026-11-09/README.md) avoids declaration searches whose result argument evaluation does not use.
Five alternating pairs reduce CPU time by 11.18% to 20.48% on a 32-record Opus diagnostic subset.
Both binaries produce identical TAP output.
Both full-corpus controls reach their 33-minute diagnostic limit without completion.

The shortcut does not repair that timeout.
Complete cold and warm compilation controls produce identical native output, with variable timings that establish no performance change.
The candidate diagnostic profile still attributes 49.43% of exclusive samples to `call_target`.

The [function-name index experiment](benchmarks/compiler-interpreter-index-2026-11-09/README.md) shares an immutable declaration index across interpreter calls.
Five pairs reduce CPU time by 16.83% to 25.60% on the first 32-record diagnostic subset, relative to the shortcut version.
All eight targeted suites pass, including a same-count REPL replacement on three targets.
Three further pairs reduce CPU time by 60.72% to 61.93% on the larger 32-record group.

The indexed normal interpreter completes all 1,896 reference records in 527.217 seconds with exit zero.
The original Go oracle/native `opus_delimited` subtest also passes in 439.89 seconds under its unchanged 33-minute package timeout.
The index removes 22.56% of guest instructions on the first diagnostic group, relative to the shortcut version.
Exact-head CI remains the merge gate.

Main now supplies the broader `Funcs` Map index from PR #15080.
This index replaces the earlier `NameIndex` alternative.
The earlier archives retain their original code and source identities.

The [fixed timing control](benchmarks/compiler-interpreter-path-control-2026-11-10/README.md) rejects the remaining lazy argument-target shortcut.
Eight balanced pairs per proof-cache mode retain higher candidate compilation medians, with substantial paired variation.
The instruction and allocation reductions do not justify the unresolved compilation cost.
The timing cause remains unknown.
The final source retains eager lookup and the upstream Map index.

The two regression files still cover generic calls and same-count REPL replacement.
Fresh validation reports 413 test and subtest passes with zero skips.
The production rebuild matches main `c9547605` byte for byte and completes the full 1,896-record correctness control.
The lazy lookup records below remain historical comparisons of their exact rejected candidates.

The [later main integration](benchmarks/compiler-interpreter-main-sync-2026-11-10/README.md) retains the compiler and standard library from `e23f590d`.
Fresh main and retained production builds are byte-identical.
The current controls report 413 targeted test and subtest passes and 14 TLS interoperability passes, without skips.
The rebuilt normal compiler also completes all 1,896 reference records.
These correctness controls add no compiler performance claim.

The [argument prepass comparison](benchmarks/compiler-interpreter-map-shortcut-2026-11-10/README.md) tests the remaining unused-search shortcut against that Map index.
Four of five first-group pairs increase CPU time, despite fewer allocation events.
The extra argument prepass is rejected as the final implementation.

The [lazy lookup comparison](benchmarks/compiler-interpreter-lazy-targets-2026-11-10/README.md) compares main `da3282d0` with candidate `597b6e78`.
It removes 152,552,787 guest instructions, or 0.8709%, from the first 32-record diagnostic group.
This control uses one instruction sample per normal compiler executable.
The two allocation subsets remove 514,178 and 13,363,285 events, with balanced frees and zero live bytes.
All 388 targeted test and subtest results pass, with no skips.

The normal candidate completes all 1,896 records in 130.320 seconds with identical compiled-program output.
There is no paired full-corpus baseline timing.
Median peak RSS increases by 7,472 KiB on both subsets.
Identical baseline compiler bytes exhibit different RSS medians at two retained paths, which limits memory attribution.
Complete cold and warm compilation retains identical native output without an established general compiler performance gain.
Exact-head complete CI remains the merge gate.

The [updated lazy lookup comparison](benchmarks/compiler-interpreter-lazy-main-2026-11-10/README.md) uses main `c9547605` and candidate `c05b5ce8`.
It removes 152,552,927 guest instructions, or 0.8709%, from the first diagnostic group.
The two subsets retain allocation reductions of 514,178 and 13,363,285 events, with balanced frees and zero live bytes.
All 413 targeted test and subtest results pass without skips.
The separate TLS integration control reports 14 passes and zero skips.

The normal candidate completes all 1,896 records in 147.092 seconds with identical compiled-program output.
There is no paired full-corpus baseline timing.
Subset median peak RSS is equal within each pair.
CPU changes include positive and negative values.
Complete cold and warm compilation medians are slower for the candidate, with more CPU time in every cold pair.

A separate complete-compilation count pair records 18,663,497,232 versus 18,663,497,396 guest instructions.
This difference does not establish the timing cause.
The archive retains every sample, the failed tool preflight, source identities, and raw controls.
These results establish no general compiler speedup or external rank.

The [fresh main comparison](benchmarks/compiler-interpreter-index-main-2026-11-09/README.md) compares main `4a044282` with merged source `6f6bddfc`.
The original oracle/native Opus subtest passes in 634.93 seconds under the unchanged package timeout.
Ten targeted suites report 387 passes and zero skips.
The combined shortcut and index remove 648,690 allocation events on the first group and 20,027,874 on the second group.
All allocation controls balance their frees and report zero live bytes.
The separate cold and warm compilation controls retain identical native output and establish no compiler timing gain.

The [later CI controls](benchmarks/compiler-interpreter-ci-2026-11-10/README.md) include two complete interpreter shards.
The current Opus shard passes all 72 selected subtests in 814.060 seconds under the unchanged 33-minute package budget.
The complete source gate also passes.
The archive records an inherited ARM64 assembly-size decrease and the separately owned Plex ownership diagnostic.

The [HTTP baseline controls](benchmarks/compiler-interpreter-http-ci-2026-11-10/README.md) retain 24 exact CI row updates after main `da3282d0`.
Nine target and profile pairs produce identical assembly between main and candidate `597b6e78`.
Eight native pairs also produce identical executables.
The archive retains the higher costs, two diagnostic-size differences from CI, and a failed controller assumption about hardened instruction counts.
These inherited HTTP costs establish no interpreter gain.

The [upstream qualification](benchmarks/compiler-interpreter-index-upstream-2026-11-10/README.md) compares main `f9904974` with candidate `206df7ee` after the callback repair.
Five alternating pairs reduce CPU time by 17.89% to 43.64% on the first interpreter subset.
Three pairs reduce CPU time by 81.08% to 83.87% on the second subset.
All outputs agree, and the allocation controls free every allocation with zero live bytes.

Median peak RSS increases by 7,472 KiB on both subsets.
The full candidate completes all 1,896 records in 364.440 seconds with identical compiled-program output.
This full control has no paired baseline timing.
Complete cold and warm compilation produces identical native output without a consistent timing gain.
The archive retains the higher memory costs and every sample.
Exact-head CI remains the merge gate.

| Workload | Main measurements | Required controls |
| --- | --- | --- |
| Tokenize and parse | Source bytes per second, allocations, peak memory | Real source corpus and malformed input |
| Cold compilation | Wall time, CPU time, peak memory, allocation count | No prior proof or module cache |
| Warm compilation | Same measurements as cold compilation | Separate caches for each compiler |
| Edit and rebuild | Latency after a local edit and an imported API change | Explicit dependency invalidation |
| Generated programs | Execution time, instructions, allocations, binary size | Same source, output, target, and optimization policy |
| Bootstrap | Compiler build time and peak memory | Qualified producer and complete fixpoint |

The current harness measures cold and warm proof caches.
It does not yet measure incremental module compilation or edit latency.
Parser microbenchmarks and full compilation answer different questions.
Neither result alone establishes a rank against other compilers.

Use the same host and fixed input for each pair.
Alternate the compiler order and retain every sample.
Record source revisions, compiler hashes, producer, target, flags, and cache policy.

Build production measurements without `-g` because debug variables can prevent scalar replacement.
Enable the profiler through `FERN_PROFILE` only when the producer builds the profiling executable.
Keep ownership certification enabled in cold and warm comparisons.
Disable only its memo with `FERN_RC_CERTIFY_MEMO=0` for the cold comparison.

Use exact allocation counts or instruction counts when wall time varies on a shared host.
Allocation profiles identify candidates but contain sampling error.
Retain separate results for ARM64, x86-64, and WebAssembly.
Use real ARM64 hardware for timing claims, rather than emulator wall time.

An external comparison must describe the work that each compiler performs.
Record diagnostics, optimization level, dependencies, cache state, and generated-code quality.
Publish results for each workload rather than a single score across different language semantics.

## Edits in the language server

An edit in the body of one function gets a quick check before the full one ([the language server](LSP-INTEGRATION-PLAN.md)).
The table has the time from the change to the findings of the quick check.
Each row has an edit that adds a type error to one of 31 random functions, and the edit that removes it (x86-64, 4 processors, 2027-01-02).
The server finishes a full check before the next function.
The first document has only 13 functions that the script can select.

| Document | Lines | Quick check, median | 90% | Most | Full check |
| --- | ---: | ---: | ---: | ---: | ---: |
| `internal/testing/e2ecompiler/testdata/lsp/live.fern` | 215 | 9 ms | 11 ms | 15 ms | 0.1 s |
| `examples/android/files/files.fern` | 5,154 | 126 ms | 180 ms | 444 ms | 5 s |
| `compiler/semsource.fern` | 12,571 | 78 ms | 100 ms | 162 ms | 10 s |
| `compiler/checker.fern` | 74,024 | 42 ms | 57 ms | 82 ms | 4 s |

The quick check reads the bodies of the changed functions and the facts of the other ones.
Its time thus comes from the size of the whole program, and not from the functions that the changed one reaches.
`files.fern` imports more modules than `checker.fern`, and the quick check puts the declarations of all modules together for each edit.
A change of many functions without a full check between them takes longer, because the quick check reads all of them.
With 31 changed functions, `files.fern` takes 270 ms.

### Edits of a declaration

An edit of a declaration also gets a quick check, which parses the new text and merges the modules first.

| Document | Quick check, median | 90% | Most | Full check |
| --- | ---: | ---: | ---: | ---: |
| `internal/testing/e2ecompiler/testdata/lsp/live.fern` | 0.06 s | 0.13 s | 0.17 s | 0.3 s |
| `examples/android/files/files.fern` | 1.6 s | 2.9 s | 3.3 s | 5 s |
| `compiler/semsource.fern` | 2.4 s | 5.4 s | 5.7 s | 10 s |
| `compiler/checker.fern` | 1.5 s | 2.9 s | 4.0 s | 4 s |

Each row has 25 random changes of a declaration, on the same computer.
The work comes from the text and from the number of functions that name the changed declaration.

## Current profile

A production-mode compiler compiled the fixed checker and imports on Linux x86-64 with the proof cache disabled.
The baseline source revision is `d4636805f696a93b35f8461d8f29cb477d682a1c`.
The CPU profile contains 1,106 samples at 100 Hz, with no dropped samples.
These inclusive percentages describe one diagnostic run, not a benchmark result.
Nested functions can overlap, so the percentages are not additive.

| Function | Inclusive CPU samples |
| --- | ---: |
| `semlower.substitution` | 36.7% |
| `irverifygate.certify_or_refuse` | 24.1% |
| `checker.check_module_pass` | 11.6% |
| `seminline.inline_leaves` | 8.7% |

The allocation profile attributes about 47.9% of its estimated bytes to ownership certification.
Its reservoir retains 8,192 stacks and drops 789,488 selected events.
Systematic sampling and reservoir scaling limit the precision of that estimate.
The first change reuses graph positions and derives reachability from dominator results during certification.
It retains the proof rules and computes fresh results for each extracted graph.

The [fixed-input comparison](benchmarks/compiler-graphs-2026-11-07/README.md) records 45,563 fewer cold allocation events and 13,342,618 fewer warm instructions.
These are small reductions of 0.0875% and 0.0448%, respectively.
The wall-time samples do not establish a speedup.

The [inliner comparison](benchmarks/compiler-inliner-2026-11-08/README.md) adds direct mask allocation and cached value classification.
The combined changes remove 88,545 cold allocation events and 354,975,385 warm instructions from the original fixed checker comparison.
These reductions are 0.1700% and 1.1925%, respectively, with identical generated output.
The inliner comparison retains the rejected worklist trial and the direct-allocation control.
Fresh heap growth remains unchanged relative to the graph-only parent.

A new profile at `49056c6e39` contains 1,093 CPU samples and no dropped samples.
Semantic substitution accounts for 36.69% of inclusive samples, and ownership certification accounts for 20.77%.

The [liveness comparison](benchmarks/compiler-liveness-2026-11-09/README.md) reuses block positions and definition sites that the certifier already holds.
It removes 16,644 allocations and 125,065,828 cold guest instructions from the fixed checker compile.
The reductions are 0.0317% and 0.3003%, respectively.
Warm guest instructions decrease by 11,966,410, or 0.0406%.
Both comparisons retain ownership certification and produce identical output.

The [updated liveness comparison](benchmarks/compiler-liveness-main-2026-11-09/README.md) checks the same change after the merge of main `d04e79179f`.
The candidate code source is `2d7d444e94`.
It removes 16,652 cold allocation events, 125,074,176 cold guest instructions, and 11,855,020 warm guest instructions.
The reductions are 0.0317%, 0.3004%, and 0.0402%, respectively.

Allocation runs emit assembly, and instruction runs emit native executables.
The output hashes match within each comparison.
The allocation runs free all allocations and report zero live bytes.

These work counts do not establish a wall-time speedup or an external rank.
The earlier archives retain their original source identities.
Do not add reductions from different snapshots.

A [fresh warm profile](benchmarks/compiler-main-profile-2026-11-09/README.md) uses compiler source `6bca1d48f3` and the same fixed input `d04e79179f`.
It contains 1,095 CPU samples and no dropped samples.
Semantic substitution accounts for 46.67% of inclusive samples.
Its separate cache probe confirms 2,391 hits and zero misses.
The profile and metadata audit identify possible reuse of checked graph facts in semantic liveness.
No further optimization follows from this diagnostic profile alone.

The [semantic liveness comparison](benchmarks/compiler-semantic-liveness-2026-11-09/README.md) reuses maps from checked graph facts.
The baseline compiler and fixed input use `12be8f1186`, and the candidate code uses `3a296b887c`.
Cold allocation events decrease by 17,277, or 0.0327%.
Cold guest instructions decrease by 29,162,065, or 0.0697%.
Warm guest instructions decrease by 29,097,267, or 0.0980%.
The output hashes match, and the allocation runs report zero live bytes.

Five alternating pairs per cache mode also measure complete native compilation.
Median peak RSS decreases by 1,276 KiB cold and 1,020 KiB warm.
Candidate wall-time medians are slightly slower, with mixed paired differences and substantial variation.
These samples do not establish a wall-time or CPU-time speedup.
The complete stage-2 and stage-3 compiler executables match byte for byte with certification enabled and the proof cache disabled.

The [separate main comparison](benchmarks/compiler-semantic-liveness-main-2026-11-09/README.md) uses baseline `a19e87208c` and candidate `7dbc615c9c`.
The fixed input remains `12be8f1186`.
Cold allocation events decrease by 17,277, with balanced frees and zero live bytes.
Cold guest instructions decrease by 29,160,452, or 0.0697%.
Warm guest instructions decrease by 29,066,411, or 0.0979%.
Output hashes match within each comparison.

Five alternating pairs per mode retain every timing sample.
Candidate cold medians are slightly lower, and warm medians are higher.
The data establish no wall-time or CPU-time speedup.
Median peak RSS decreases by 1,280 KiB cold and 1,152 KiB warm.
The archive records the overlap of CI self-tests with the first cold baseline sample.
Stage-2 and stage-3 compiler executables match byte for byte.

The [later allocation controls](benchmarks/compiler-semantic-liveness-postmerge-2026-11-09/README.md) compare baseline `b9ba0a1a68` with candidate `20a9a0dbed`.
The fixed input remains `12be8f1186`.
Assembly compilation uses 52,703,024 versus 52,685,747 allocation events.
Native compilation uses 51,660,258 versus 51,642,981 allocation events.
Each comparison saves 17,277 events, with balanced frees, zero live bytes, and matching output hashes.

All 67 targeted test and subtest results pass in 275.227 seconds across three targets, with no skips.
These later controls establish no instruction or timing gain for their source pair.

A cold CPU profile of main `993c058426` compiles `compiler/fern.fern` with 9,852 samples, and it keeps 8,192 of them.
Semantic substitution accounts for 42.5% of the kept samples, and ownership certification accounts for 20.6%.
Most of the certification cost was the pruned walk under each value of a tested token.
The certifier built each such walk again in each pass that seeds the rows.
The token walks change builds each pruned walk one time for each token value.
Certification then falls to 17.2% of the samples.

Callgrind counts the cold compile of `compiler/drivers/checker_check_run.fern`.
Main uses 71,105,709,298 guest instructions, and the change uses 69,036,062,484.
The decrease is 2.91%.
The output matches byte for byte, and the certify census rows do not change.

A second trial indexed the counted loads of each root, so that `taken_root` reads only the loads of the root of its store.
The census rows and the output do not change.
Callgrind counts 71,094,527,393 guest instructions for the same compile, which is 11,181,905 fewer than main.
The decrease is 0.016%, so the trial is not kept.

A third trial built only the head of each pruned walk for `token_loads`, up to the origin of each value.
The loop that seeds the rows finished a walk only when it needed the walk.
On the checker compile, `token_loads` builds the walks of 767 tokens, and the loop reads walks 337 times.
Callgrind counts 69,036,062,538 guest instructions on main and 68,912,928,236 with the trial, a decrease of 0.18%.
The walks that the loop does not read are small, so the trial is not kept.

A cold CPU profile of main `8f31101f0` compiles `compiler/fern_main.fern` and keeps 8,192 samples.
`semlower.substitution` has 40.8% of the samples, `asm_ir.emit_ssa_function` has 20.7%, and `checker.check_module_pass` has 15.7%.
`checker.own_diags` has 9.6%, and `own_setup` has 4.9% of it.

In `own_setup`, two fixpoints find which parameters each function lends to its result: `ow_body_lenders` and `ow_held_rows`.
Each round tests each bit that is not set, for each function of the module.
The two large modules of the self-build take 10 rounds each, over about 28,000 functions.

A trial tested again only the functions whose bodies name a function that changed in the round before.
A body reads the row of a function only through its name.
On the self-build and on 436 conformance cases, the rows and the diagnostics did not change.
The two fixpoints fell from 292 to 262 samples, but the index of names took 45 samples.
Callgrind counts 57,928,708,059 guest instructions for `compiler/drivers/checker_check_run.fern` on main and 58,022,039,008 with the trial, an increase of 0.16%.
Most of the cost is in the first round, which tests each function, so the trial is not kept.

A pruned walk of the certifier now finds the origin of a load only when `token_loads` asks for it.
Cachegrind counts 10,506,240,155 guest instructions for a cold compile of `compiler/drivers/arm64_asm_bench_run.fern` on main `16c2de4b9`.
With this change and four smaller ones it counts 9,439,767,689, a decrease of 10.2%.
For `compiler/drivers/checker_run.fern` the counts are 69,729,143,386 and 69,009,165,327, a decrease of 1.03%.
The first program has one very large function with many tested tokens, so it gains more.
The census rows, the mutant verdicts and the output do not change for either program.

The walks that `token_loads` builds now end at the last use of the box of their token (`near_uses`).
They do so when more than half of the blocks are below that use.
A function with N conditional updates of a list in a record has 2N tokens.
For half of them, the blocks up to the last use are 11.
Callgrind counts cold x86-64 compiles on main `185ec568ab`, with `-jobs 1`:

| Program | Before | After |
| --- | ---: | ---: |
| One function with 240 such updates | 18.25 G | 14.14 G |
| `compiler/drivers/arm64_asm_bench_run.fern` | 9,562,382,491 | 9,498,178,661 |
| `jxl_decode_test.fern` | 13.248 G | 13.259 G |

The token of the outer record had a use below each update, so its walks went to the end of the function.
These walks now end at the join below the reuse of the box, when the token does not dominate that join.
A reuse settles each load of the old box, so a later use of the new box cannot change the result.
One function with N updates of a record in a record, with `-jobs 1` on x86-64:

| N | `emit` before | `emit` after | heap before | heap after |
| ---: | ---: | ---: | ---: | ---: |
| 250 | 1.44 s | 0.71 s | 593 MB | 17 MB |
| 500 | 6.71 s | 3.30 s | 2,341 MB | 31 MB |

The time still grows with the square of N, because each token prunes the whole function one time.
The census rows and the mutant verdicts do not change.
For 5,121 programs of this repository, the loads that depend on a token are the same as with whole walks.
A walk that ends at the last test of the token is not correct: a reuse of the box or a join of it with null can come later, and the origin of a load depends on them.

These trials gave the same output, and they are not kept.
The first four rows compile `arm64_asm_bench_run.fern`.
Each row compares the trial with the source just before it.

| Trial | Change in instructions |
| --- | ---: |
| One walk that finds all shells after a load, before the escape walk | +6% |
| The same walk after the escape walk | +1.6% |
| An escape walk that first takes the edge nearest to a return | +2.4% |
| `ssa.range_from` tests the first range before its binary search | +0.05% |
| `ssa.inst_defs` appends a definition that is next in order | +0.06% |
| `ssa.cheapest_holders` tests the register rules before the holders, `arm64_asm_bench_run.fern` | +0.10% |
| The same change, `checker_run.fern` | about -0.2% |

### A program that imports `std/fetch` (2026-11-29)

A program of 10 lines that imports `std/fetch` merges 98 modules and 6,624 functions.
`valgrind --tool=callgrind` counts the instructions of one compile for `x86-64-linux`.
The count is the same on each run.

| Compiler | Instructions |
| --- | ---: |
| Before the changes of 2026-11-29 | 67,314,925,026 |
| With seven repeated scans removed | 55,300,036,498 |
| With a gate that reads only reached bodies | 52,178,053,348 |

The repeated scans were in the x86-64 branch relaxation, the ownership rules of the checker, and two loop passes.
Three more were in the passes that ask the tree shake which functions a body refers to.
Each scan did the work of a module for each item of the module.

The tree shake of the typed module keeps 3,142 of the 6,624 functions.
The same tree shake before the type check keeps 3,552, because it does not know the type of a receiver.
The build gate does not read the body of a standard library function that this first tree shake drops.
The compile starts again with a gate that reads each body when the second tree shake keeps such a function.
`FERN_DEBUG_GATE_ALL=1` makes the gate read each body.

`-check` and the language server use the same rule. The check of `examples/android/counter/app.fern` goes from 2.7 s to 1.8 s, and from 169 MB to 161 MB (2027-01-01).
The pass that checks the lowered bodies runs beside the last passes of the checker, as the lowering does in a build.

The program is small, but `std/fetch` reaches HTTP/2, HTTP/3, QUIC, TLS, DNS, Brotli and Zstandard.

The lowering builds 3,134 of the functions that the tree shake keeps.
The first reach pass of the lowering finds 469 of them that no root reaches.
The inliner puts 2,033 into their callers, and the pass that prunes keeps 820 of the 1,101 that remain.
The backend emits 1,492 functions, with those that the lowering makes.
The assembly has 2,761 function labels, but each function has two labels and 276 labels are runtime routines.

Later changes on the same program, each with the same output bytes:

| Change | Instructions before | Instructions after |
| --- | ---: | ---: |
| The inliner tests only changed functions for leaf growth | 57,799,837,383 | 57,040,417,907 |
| The lender pass keeps the handle kinds of each type | 57,151,086,285 | 56,480,732,182 |
| One ownership setup has the functions and their instances | 42,143,214,940 | 41,642,481,196 |
| The callback facts find the last uses only when a store asks | 42,294,859,925 | 41,351,460,482 |
| An array literal of plain values joins with less work | 41,252,240,923 | 40,904,151,771 |
| A run of small integer literals joins one time | 39,929,110,558 | 39,545,752,051 |
| A small integer literal in an array settles with no search | 39,866,625,339 | 39,673,124,939 |
| The pass over the instances takes the folded consts | 32,423,867,725 | 32,282,781,875 |
| A walk of the pairing pass finds the readers of a function one time | 33,044,279,406 | 32,806,298,693 |
| An instruction with no name gets no name lookup, and the whole values of a caller stay until the next splice | 28,448,667,583 | 28,359,571,872 |

The first row of this table is higher than the last row of the table before it.
Other changes to the standard library merged between the two measurements.

The emit processes take the next free part, so the count of the largest process can change between two runs.
Use `-jobs 1` for a comparison, which gives one process and a stable count.
The next table uses `-jobs 1`.

| Change | Program | Before | After | Difference |
| --- | --- | ---: | ---: | ---: |
| A record or an enum names its schemas one time in a module | `compiler/drivers/checker_check_run.fern` | 66,761,352,923 | 66,188,614,303 | -0.86% |
| The same change | The program that imports `std/fetch` | 45,889,301,186 | 45,842,504,296 | -0.10% |
| Two passes find a known record or enum by its id | `compiler/drivers/checker_check_run.fern` | 66,599,789,204 | 66,344,753,108 | -0.38% |
| The same change | The program that imports `std/fetch` | 45,876,218,819 | 45,872,185,281 | -0.01% |
| The check of a type for a worker or a `Cell` reads each declaration one time | `compiler/drivers/checker_check_run.fern` | 67,026,924,468 | 66,726,839,662 | -0.45% |
| The same change | The program that imports `std/fetch` | 45,019,948,659 | 45,017,640,969 | -0.01% |
| The search for live helpers reads each constant one time, and the search for an enum does not match on its key | `compiler/drivers/checker_check_run.fern` | 65,723,714,588 | 65,379,828,164 | -0.52% |
| The same change | The program that imports `std/fetch` | 44,561,430,908 | 44,457,629,048 | -0.23% |
| Four functions stop before they make a closure or walk a body when the answer is empty | `compiler/drivers/checker_check_run.fern` | 65,649,134,349 | 65,266,097,590 | -0.58% |
| The same change | The program that imports `std/fetch` | 44,493,810,934 | 44,378,741,744 | -0.26% |
| The certifier finds the reads of a load in an index, and not in a scan of the body for each store | The program that imports `std/fetch` | 44,444,502,284 | 43,833,731,793 | -1.37% |
| The same change | `compiler/drivers/checker_check_run.fern` | 66,001,904,688 | 65,992,901,065 | -0.01% |
| Two parts of the certifier and the fold of constants do not read values that cannot change the result | The program that imports `std/fetch` | 40,923,683,436 | 40,780,514,831 | -0.35% |
| The same change | `compiler/drivers/checker_check_run.fern` | 66,013,869,843 | 65,915,000,246 | -0.15% |
| The certifier keeps each list of live slots one time, and reads only the instructions that use a paid root | The program that imports `std/fetch` | 40,804,413,708 | 40,651,292,663 | -0.38% |
| The same change | `compiler/drivers/checker_check_run.fern` | 66,153,605,129 | 65,892,543,112 | -0.39% |
| The split of live ranges, the question whether an enum has no fields, and the search for the implementation of a trait do less work | `compiler/fern.fern` | 269,488,092,874 | 268,061,895,230 | -0.53% |
| The same change | The program that imports `std/fetch` | 40,986,614,848 | 40,951,994,916 | -0.08% |
| The same change | `compiler/drivers/checker_check_run.fern` | 66,787,192,328 | 66,724,886,192 | -0.09% |
| The register allocator reads the live ranges of two values together to find if they can share a register | `compiler/fern.fern` | 275,640,438,006 | 273,080,929,045 | -0.93% |
| The same change | The program that imports `std/fetch` | 41,471,671,318 | 41,392,890,469 | -0.19% |
| The same change | `compiler/drivers/checker_check_run.fern` | 69,330,770,310 | 69,168,265,379 | -0.23% |
| The search for loops makes no closure for each block, and the fold of constants finds the writes of a loop only after a constant | `compiler/fern.fern` | 274,592,480,659 | 274,344,132,101 | -0.09% |
| The same change | The program that imports `std/fetch` | 41,230,648,416 | 41,216,125,109 | -0.04% |
| The same change | `compiler/drivers/checker_check_run.fern` | 69,512,767,089 | 69,444,949,836 | -0.10% |

Negative results:

- `ow_body_lenders` and `ow_held_rows` of the checker read each function again in each round. A worklist of the functions that name a changed row gave no gain.
  The checker driver took 0.02% more instructions, and the program that imports `std/fetch` took 0.10% fewer. The first round changes 308 rows, so the second round reads almost each function.
- A removal of unreached functions at the first reach pass of the lowering made the compile slower.
  It took 53.96 billion instructions against 52.07 billion, and the binary was 31 KB larger.
- A proof cache that the jobs of one CI run share saves little. A cold cache took 68 seconds for 58 compiles of standard library tests, and a warm cache took 61 seconds.
  One job warms its own cache quickly.

- A splice round that does not change the 469 functions that no root reaches is not the same compile.
  18 functions that the inliner put into their callers stay as functions, and `x509.parse` has 19,490 lines of assembly, not 42,764.
  The functions that no root reaches change what the inliner does to the functions that stay.

The profile has no function above 2% of the compile after these changes.

The checker computes the type of each expression 8.3 times on average, in its diagnostic passes.
`check_expr` is 3.8% of the compile with each of those calls, so a table of types can save 3% at most.
The splice rounds of the inliner already skip a function whose callees did not change.

The leaf rule of the inliner rejects a function that narrows a struct-union to a member, such as `ssasem.is_i32`.
So `ssasem.is_integer` makes eight calls, and `ssasem.is_scalar` makes up to ten.
A trial counted the narrowing as a record source, and the inliner then spliced these predicates.
The fixed checker compile went from 62,566,173,517 to 62,578,493,688 instructions (+0.02%) at main `a9aff83040`.
The compiler binary grew by 43,696 bytes (+0.14%), and no bench changed.
The predicates got faster, but the compiler spliced more bodies into the program that it compiled, and that work cancelled the gain.

The three largest functions are 14% of the assembly: `x509.parse`, `handshake.__client_message` and `fetch.__decoded`.
`docs/SHARED-CLEANUP-TAILS.md` has the cause, a design, and the measurement that stopped the design.

No pass folds functions with equal code, because few of them stay.
The count compares the x86-64 bodies, with the names of local labels removed, and repeats until no more pairs are equal.
Equal copies are 1.57% of the compiler, 0.76% of `examples/jq`, 0.45% of `examples/git`, 0.43% of `examples/load` and 0.65% of `ls`.
Closures with equal captures share one drop helper. Before that, the count for `examples/jq` was 3.45%.
Most of the copies that stay in the compiler are instances of `astwalk.fold_stmt_nodes` and `astwalk.fold_expr_nodes`.

Ownership certification keeps a memo of each block in its rounds.
It copied the inputs of each block in each round and compared them with the memo.
A mark on each block whose inputs change now replaces the copy and the compare.
The fixed checker compile went from 62,567,352,552 to 62,053,642,023 instructions (-0.82%) at main `8979d4f8cf`.

### Monomorphization and the semantic plan (2027-01-01)

The base is main `dce5b31327`, and the input is `compiler/drivers/checker_run.fern` of that commit for `x86-64-linux`.
`valgrind --tool=callgrind` counts the instructions of one compile with `-jobs 1` and the certifier memo off.
Each compiler is built with `-g`. The output bytes are the same in each row.

| Change | Before | After |
| --- | --: | --: |
| Monomorphization keeps a function that no generic type reaches, and one analysis verifies each produced graph | 70,856,729,682 | 68,335,620,027 |
| The plan makes a liveness flow only when it reads it, and one match finds the schemas of a type | 68,335,620,027 | 68,099,966,776 |
| An id tells a pass that it read a schema before | 68,099,966,776 | 67,123,050,262 |
| The struct and enum passes also keep a function that only calls a generic function | 67,123,050,262 | 66,826,855,821 |

The four changes remove 5.69% of the instructions.

The layout passes also skip the entries of a schema table that they read before.
With that change, on a later main, one compile goes from 72,055,579,406 to 67,589,960,769 instructions (-6.2%).

A later series has these changes:

- A schema holds its id and the ids that it needs, and the verifier compares ids.
- The module keeps the answer that an enum has no fields.
- `ssarc` decides one time that a type is recursive.
- `seminline` reads the calls of a changed function one time, and prepares a record split only when a read resolves.
- `sempair` reads a function again only when it can matter.

Against main `fb2c600b7d`, one compile goes from 67,746,235,102 to 66,318,076,168 instructions (-2.1%).

These trials gained less than 0.3%, so the code does not have them:

| Trial | Change in instructions |
| --- | ---: |
| The same ids in `semsource.with_flat_records` | -0.14% |
| `semthread` uses the analysis of its last round again | -0.08% |
| `seminline` and `semdead` leave earlier when they have no candidate | -0.07% |
| `seminline` skips a function that cannot return a word that the caller reads | -0.05% |
| `semsink` skips `sink_rereads` when no call lends a parent value | -0.01% |

### A nest of loops (2027-01-02)

The program has one function with a nest of `for` loops over ranges.
The innermost loop has one statement.
The table gives the instructions of one compile with `-jobs 1` and `FERN_RC_CERTIFY_MEMO=0`, less those of a program with no loop.
The last column is the count at 120 levels divided by the count at 60 levels. A linear cost gives 2.

| Target | Compiler | 60 levels | 120 levels | Ratio |
| --- | --- | ---: | ---: | ---: |
| `x86-64-linux` | Before | 95 M | 316 M | 3.33 |
| `x86-64-linux` | After | 51.2 M | 123.8 M | 2.42 |
| `arm64-linux` | Before | 108 M | 393 M | 3.63 |
| `arm64-linux` | After | 52.3 M | 127.0 M | 2.43 |
| `wasm32-wasi` | Before | 77 M | 239 M | 3.12 |
| `wasm32-wasi` | After | 43.8 M | 98.2 M | 2.24 |

The repeated work was in the passes that read the body of each loop, which includes the bodies of the loops in it.
The passes now find these facts one time for a function:

- the loop around each block, and the values that are live in each loop
- the slots that each loop writes
- the order of the blocks in each loop
- the range loops that have a closure, a `continue`, a `defer` or a second binding of the counter

The passes that move a length, a constant or a computation out of a loop skip a loop that has none of them.
A slot with no value at the start of a loop gets no phi there.

The lowering still collects the writes of each loop in a walk of its body.
The register allocator still reads the range of each value.
The `loop_depth` dimension of `scripts/scale-bench` gates this cost.

### The end of a build (2027-01-02)

The last command of a process calls `exit` while the module and its IR are live (`fern.leave`), so the compiler does not release them.
An APK build compiles more than one time in one process, so each of its compiles releases its memory.
In one self-build for `x86-64-linux`, the `write` phase goes from 540 ms to 110 ms, and the output is the same.
In a `-check` of the compiler, the last releases go from 0.30 s to 0.12 s.

### The x86-64 assembler (2027-01-02)

The relaxation of branches copies the passes of GNU as. A self-build takes 388 passes.
Each pass read each marked branch again, and each read touched about 12 arrays.
One record of eight words now holds the facts of a branch or a pad.
A branch that waits for less growth before it has a limit, and no pass reads it before that.
The reads go from 8.69 million to 2.84 million, and the relaxation goes from 489 ms to 113 ms.

One self-build of `compiler/fern.fern` for `x86-64-linux` at main `dc16a551a1`, the median of three pairs:

| Phase | Before ms | After ms |
| --- | --: | --: |
| `link` | 1,518 | 1,017 |

The output is the same. Two trials gave no gain: a first pass that does not read the record of a later target, and buffers with their full size from the start.

## Priorities

1. Remove repeated graph analysis and allocation in ownership certification.
   Reuse results only while the graph remains unchanged.
   Evaluate compact bitsets and worklists for repeated dataflow propagation.

2. Reduce repeated semantic planning and function analysis in `semlower.produced_rows`.
   Measure schema views, ownership-mode inference, and selective re-lowering before changes.
   Evaluate canonical type IDs where type lookups dominate.

3. Reduce temporary arrays, boxed tuples, and repeated AST traversal across compiler passes.
   Prefer a compiler or runtime improvement when every program can benefit.

4. Evaluate compact token, AST, and IR storage with real source corpora.
   Measure SIMD scans, source slices, and phase-local allocation against their lifetime costs.

5. Measure output buffers and object emission after the earlier phases improve.

6. Evaluate deterministic module concurrency and persistent typed IR caches.
   Measure dependency invalidation, memory use, diagnostics, and cold performance before adoption.

Each change needs a focused correctness test and a fixed-input comparison.
Reject changes that weaken proofs or move costs outside the measured interval.
Retain negative results when a proposed technique does not improve the workload.
Reprofile after each material change because the next bottleneck can move.

## Comparison command

```sh
scripts/native-pair-bench BASE_COMPILER CANDIDATE_COMPILER FIXED_SOURCE_ROOT report.json --compiler-pairs 7
```

The harness uses separate temporary proof caches for the warm comparison.
Its `compiler_cold` field records the cold comparison.
Its `compiler` field retains the existing warm comparison key.
The [development loop](LOCAL-DEV-LOOP.md#native-compiler-and-x25519-comparisons) describes the complete build process.
