# A census of the parallel compiles and the stdlib suites finds no leak

2027-01-01. No change to the compiler. This entry records a leak census at
main `e2c949285`. Entry a of this date did not measure a compile with more
than one job. Entry b repaired a leak in such a compile. After that, more
than one process also lowers the functions, and `-lsp` checks in a worker.

## Measured: the compiler

The compiler was built with `FERN_LEAKCHECK=1`. Each run used `-jobs 4` on
four cores, and compiled `drivers/checker_check_run.fern`. In each run, the
frees equal the allocations.

| run | allocations |
|---|---:|
| `-check` | 43,534,702 |
| x86-64 assembly | 98,261,188 |
| x86-64 binary | 91,188,766 |
| x86-64 binary, `-g` | 100,005,003 |
| x86-64 binary, `-O` | 91,472,600 |
| arm64 binary | 98,353,451 |
| arm64 binary, `-harden` | 92,918,026 |
| arm64 Darwin binary | 123,871,782 |
| wasm component | 104,665,823 |
| x86-64 binary of `compiler/fern.fern` | 360,381,931 |
| `-check` of `compiler/fern.fern` | 130,703,797 |

These runs are balanced also:

- a small program for the two kernel targets, the two freestanding targets
  and `x86-64-android`
- `-cover` of `tests/stdlib/barcode_test.fern`
- five sessions of `-lsp`, with 1 to 12 changes of the text while a check runs

## Measured: the standard library

`tests/stdlib` has 665 suites. 654 of them build for x86-64 Linux, and ran
with `FERN_LEAKCHECK=1`. The census of each suite has no live byte.

`process` and `supervisor` also print a census with `from=exit` and live
blocks. These lines come from child processes that stop with `exit`, so they
do not show a leak.

## What this does not show

- The 11 suites `android_*_mock`. They import functions of Android, and only
  the scripts that give them a mock library can build them.
- A process that lowers or emits a part. Its memory ends with it, and it
  prints no census.
- A run of the suites on arm64 or wasm with the census.
