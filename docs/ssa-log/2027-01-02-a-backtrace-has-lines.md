# A backtrace has lines

A line of a backtrace had the name of a function and no source line. To get
the line, a user had to build again with `-g` and use `addr2line`.

## What changed

- A build with a backtrace keeps the source position of each instruction
  (`semsource.LineRows`). Before, only `-g` kept it.
- An expression has its own position when its line is not the line of the
  statement. Before, a body that is one expression had no position. `-g` gains the
  same rows.

## The table

- The emitters start a row before a call when its line is not the line of the
  last row (`asmcore.call_line`). The rows of the slow paths come after the
  body, in the order of the code.
- Each line with a check has its own call of the trap (`asmcore.trap_key`).
- `ircore.frame_lines` writes the rows as a table. A row is three bytes for
  most calls. The assemblers know `.short a - b` for it.
- `__fern_frame_line` reads the table one byte at a time, because a report
  about a misaligned load must not do one.

## Measured

Bytes of the image, against the parent commit:

| Program | Target | Before | After | Change |
| --- | --- | --: | --: | --: |
| `examples/git/git.fern` | x86-64-linux | 3,837,360 | 3,888,608 | +1.34% |
| `examples/git/git.fern` | arm64-linux | 3,815,752 | 3,857,448 | +1.09% |
| `examples/jq/jq.fern` | x86-64-linux | 1,603,952 | 1,625,056 | +1.32% |
| `examples/jq/jq.fern` | arm64-linux | 1,643,256 | 1,658,904 | +0.95% |
| `examples/hello.fern` | x86-64-linux | 7,600 | 9,088 | +19.58% |
| `examples/hello.fern` | arm64-linux | 6,712 | 7,832 | +16.69% |

The reader and the paths add about 1.2 KB to each program.
The user time of the compiler for `git.fern` increases by about 1% to 3%. Its
peak memory increases from 459 MiB to 481 MiB.

On x86-64, a script compared the return address of each call in the two
programs with the DWARF of a `-g` build. In `git.fern`, 36,257 of 38,423 calls have the
line of the DWARF. One has the line before it. The other calls have no line,
and they are in code that the compiler generates.
