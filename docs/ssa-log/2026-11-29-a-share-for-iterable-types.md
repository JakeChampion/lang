# Share the iterable type between loop annotation and binding

Part of #11534 under #8171.

For a collection loop, the annotation pass checks the iterable expression to decide whether to lower a call through the iterator protocol. It now passes that type to the code that binds the element in the loop body. Range loops still derive the element type from their bounds. A custom iterator still lowers from the original expression. The body scope retains map keys and values, tuple patterns, labels and range index facts.

## Compiler cost

Two stage-2 compilers compiled fixed source from `d9eea42b3420` on x86-64 Linux. Callgrind used the same compiler path, working directory, source arguments and output path for each pair. Verification was enabled. All paired output files were identical.

| Workload | Main instructions | Branch instructions | Instructions saved |
| --- | ---: | ---: | ---: |
| Full checker compile | 97,832,430,856 | 97,827,697,287 | 4,733,569 |
| Check only | 15,187,963,547 | 15,181,385,446 | 6,578,101 |
| Loop over squares | 40,513,523 | 40,513,223 | 300 |
| Array index benchmark | 43,327,515 | 43,326,969 | 546 |
| Iterator protocol fixture | 1,037,485,533 | 1,037,482,724 | 2,809 |
| Array, 1 loop | 41,166,771 | 41,166,513 | 258 |
| Array, 16 loops | 55,397,705 | 55,392,921 | 4,784 |
| Array, 64 loops | 114,704,029 | 114,684,893 | 19,136 |
| Call, 1 loop | 41,635,293 | 41,630,966 | 4,327 |
| Call, 16 loops | 61,808,063 | 61,739,155 | 68,908 |
| Call, 64 loops | 145,358,824 | 145,082,688 | 276,136 |
| Range, 1 loop | 41,120,101 | 41,119,819 | 282 |
| Range, 16 loops | 66,578,227 | 66,573,421 | 4,806 |
| Range, 64 loops | 154,102,352 | 154,083,620 | 18,732 |
| String, 1 loop | 41,167,155 | 41,167,310 | -155 |
| String, 16 loops | 56,559,495 | 56,561,975 | -2,480 |
| String, 64 loops | 125,681,580 | 125,691,500 | -9,920 |

The generated fixtures declare an array `items = values(seed)`. The function `values(x)` returns `[x, x + 1, x + 2]`. The four subjects are `items`, `values(seed)`, `0..3` and `"AB"`. Each loop adds its element to an integer total. Each program checks that total after 1, 16 or 64 loops.

A separate instrumented build recorded 4,894 uses of the checked iterable type and 2,055 range loops on the full checker compile. The compiled binary matched the uninstrumented build. The iterator protocol fixture recorded 13 uses, 11 protocol rewrites and 19 range loops.

## Verification

Both compilers reproduced their stage-2 executables at stage 3. The branch executable grew by 240 bytes. All 541 JSON error diagnostics and all nine fixed target outputs matched. The outputs include an HTTP component and two freestanding assembly files.

On x86-64 Linux, ARM64 Linux and WASI, 102 binary and execution comparisons passed and nine negative comparisons matched. They cover arrays, strings, maps, nested tuple patterns, iterator methods, labels, shadowed names and ranges. The targeted Go suites and the two compiler lint ratchets passed. Each compiler passed the 115 ownership certifier cases.

The emit-hash reports matched on all 6,354 rows, with 4,497 binary pairs and 1,857 refusals. Their SHA-256 was `6be4237bfd552fba86bcdb4d3cab79298bc5c67739c9990ee1cdfd6171bcbda0`.

## Reproduction

Build `compiler/fern.fern` twice from the repository's stage 0 for each revision. Use `-target x86-64-linux` and pass `internal/stdlib` after the source path. Run each resulting compiler on the same source tree at `d9eea42b3420`. Set `FERN_IR_VERIFY=quiet`, `FERN_RC_CERTIFY=1` and `FERN_RC_CERTIFY_MEMO=0`. Use `valgrind --tool=callgrind` and read the reported instruction count.

The generator sets `seed = 1`. It repeats `for item in SUBJECT { sum += item as i32; }` and subtracts the expected total from the return value. Each array or function call adds six. Each range adds three. The string adds 131.

The instrumented compilers emitted the same fixed checker. Main allocated and freed 73,929,815 objects. The branch allocated and freed 73,927,683.

## Integrated source counts

On `177d1a07f9b0` the two stage-1 compilers measured 32,773,992 shared-array bytes in 547,117 copies on main source. Both measured 32,777,668 bytes in 547,208 copies on branch source. The branch records the two measured values for its source.

Main refuted 5,378 planted ownership errors and weakened 222. The branch refuted 5,382 and weakened 223. The old body scope helper accounted for one refutation. The new range helper accounts for three. The iterable helper accounts for two refutations and one weakened result. Both compilers missed 239.

The integrated compilers passed the 111 loop comparisons. They also produced identical output for four tuple-return programs on all three targets. All twelve executions freed every object.
