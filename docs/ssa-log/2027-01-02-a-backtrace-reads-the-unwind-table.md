# A backtrace on x86-64 reads the unwind table

Most functions on x86-64 keep no `%rbp`. The walk of a backtrace followed the
`%rbp` chain, so it did not list these functions.

## What changed

- `__fern_unwind_step` gives the caller of each frame from `.eh_frame_hdr` and
  `.eh_frame`. Code with no entry there has a frame record at `%rbp`. The
  helper is in Fern (`compiler/runtime/x86-64-linux/`) and allocates nothing.
- The helper finds the program headers through `__ehdr_start`, the address of
  the ELF header. The assembler and the system linkers both give this symbol. In
  a shared object and below a C callback, `__fern_stack_top` is the frame of
  the C entry, so the stack cannot give the headers.

The traps also changed:

- A failed check jumps to a `call` of its trap at the end of the same function
  (`emit_trap_calls`). The return address of that call is in the function that
  failed. The stubs `.l0` to `.l6`, one for each depth of the stack, are gone.
- `-size` and a split build use the `%rbp` chain, as before.

A function that ended in a tail call has no frame, so no walk can list it.

## Measured

Bytes of the image on x86-64, against main at 591085bf8:

| Program | Before | After | Change |
| --- | --: | --: | --: |
| `examples/git/git.fern` | 3,818,032 | 3,821,680 | +0.10% |
| `examples/jq/jq.fern` | 1,593,520 | 1,596,448 | +0.18% |
| `examples/hello.fern` | 5,712 | 7,920 | +2,208 bytes |

The helper is 2.2 KB. No benchmark program executes more instructions.
