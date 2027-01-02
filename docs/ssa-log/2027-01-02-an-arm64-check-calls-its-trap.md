# An arm64 check calls its trap

On arm64 a backtrace did not list the function that failed when that function
had no frame. The check jumped to the trap, so no return address was in the
function.

## What changed

- A failed check jumps to a `bl` of its trap at the end of the same function
  (`emit_trap_calls`). The checks of one function share one call for each kind
  of trap.
- A function with no frame makes its frame record there, before the call. The
  path without a failure does not change.
- A check is now one conditional branch that is not taken. Before, it was a
  taken branch over a jump.
- Without a backtrace, the end of the function has a jump to the trap. A
  conditional branch reaches 1 MiB only, so it cannot go to the trap directly.

## Measured

Bytes of the image on arm64, against main at f3b754c54:

| Program | Before | After | Change |
| --- | --: | --: | --: |
| `examples/git/git.fern` | 3,826,024 | 3,815,832 | -0.27% |
| `examples/jq/jq.fern` | 1,648,360 | 1,643,256 | -0.31% |
| `examples/hello.fern` | 6,712 | 6,712 | 0 |

The number of instructions that a program executes does not change.
