# Inlined frames in a backtrace

A frame of a backtrace had the line of the outermost call when the failed code
was in an inlined body. The line that failed was not in the report.

## What changed

- Each inlined call with a check has its own call of the trap
  (`asmcore.trap_key`). Before, two checks that came from one line of the
  function had one call.
- With `-g`, a row of the table of lines has the inlined call that its code is
  in (`asmcore.CallSite`). The change code 254 comes before such a row.
- `ircore.with_site_row` writes a table of the inlined calls. A row has the
  call that it is in, its name, its file and its line.
- `__fern_frame_name` writes one line for each inlined call, and then the line
  of the function.

## The rows of a debugger

The DWARF row of a failed check has the line in the inlined body. GDB and
`addr2line -i` thus show the inlined calls of a check that failed.

In `scripts/debug-census`, the lines of `jq` that a debugger cannot reach go from
17.1% to 18.2%. Those 66 lines had a row at the call of the trap only. A breakpoint on
such a line did not stop in a run without an abort.

## Why the table needs `-g`

The issue permits 3% for the tables of a report in a real program. This is the
size of the image when each build has the inlined calls:

| Program | Target | No tables | Names and lines | With inlined calls |
| --- | --- | --: | --: | --: |
| `examples/git/git.fern` | x86-64-linux | 3,723,008 | +2.40% | +5.97% |
| `examples/git/git.fern` | arm64-linux | 3,756,280 | +2.23% | +5.66% |
| `examples/jq/jq.fern` | x86-64-linux | 1,529,968 | +4.68% | +7.91% |
| `examples/jq/jq.fern` | arm64-linux | 1,585,384 | +4.33% | +7.40% |

In `git.fern`, 3,147 inlined calls have a row.

## Why each build has the calls of the trap

`TestSelfHostDebugPreservesNativeCode` checks that `-g` does not change the
code. The first version gave the calls to a `-g` build only, and the test
failed. The test now compares the assembler text of an ELF program without its
rows of lines. The table is larger with `-g`, so the data after it moves.
The cost in a plain build is small:

| Program | Target | Before | After | Change |
| --- | --- | --: | --: | --: |
| `examples/git/git.fern` | x86-64-linux | 3,812,448 | 3,818,912 | +0.17% |
| `examples/git/git.fern` | arm64-linux | 3,839,896 | 3,845,384 | +0.14% |
| `examples/hello.fern` | x86-64-linux | 9,056 | 9,504 | +448 bytes |
| `examples/hello.fern` | arm64-linux | 7,832 | 8,360 | +528 bytes |
