# A part of the output frees its buffers

2027-01-01. The census of this date, entry a, did not measure a compile with
more than one job. Such a compile leaked.

## Cause

The emitter divides a large module into parts. `part_state` opens raw buffers
for each part: one for the text, one for the words of a binary, and three for
the memo of `rccertify`. `part_of` and `rcmemo.branch_of` read the buffers, and
freed only the one for the text.

Before 84050c3de, only a worker process called `emit_part`, and the leak ended
with that process. Since that commit, the parent process also takes parts.
Its heap kept the buffers until the end of the compile.

## Measured

The compiler was built with `FERN_SANITIZE=1`. It compiled
`drivers/checker_check_run.fern` on a container with four cores.

| output | blocks live before | bytes live before | bytes live after |
|---|---:|---:|---:|
| x86-64 assembly | 24 | 18,048 | 0 |
| x86-64 binary | 24 | 3,159,360 | 0 |
| arm64 binary | 32 | 5,269,760 | 0 |

The counts change from run to run, because each process takes the next free
part. With `-jobs 1` there was no leak.

`TestSelfHostCompilerFreesWhatItAllocatesX86_64` now compiles this program to
assembly and to a binary, both with `-jobs 4`.
