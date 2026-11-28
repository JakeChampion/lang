# A wider frame split gains nothing

A null result, measured on main `3c3ab9be`, x86-64 Linux, with callgrind.

## The question

`ssa.frame_split` lets a function make its frame only on the paths that need
it ("The frame split" in `../SELFHOST-SSA-BACKEND.md`). On x86-64 it applies
only to a function with a bare frame: no frame slot, no view, and no cold
save. The question was whether a split for a function with frame slots can
also save instructions. The std/json work (#12105) saw that
`__json_t_string` saves 5 registers on each call, also on its fast path.

## The measurement

A temporary probe in `asm_ir` ran `ssa_frame_split` for each function with
frame slots. Each such function had no canary, tail calls on, and its
parameters in registers. The probe printed the function when the split had
an early block that returns.

- Compiling `compiler/fern_main.fern` printed 9 functions of the compiler and
  its library. Among them are `emit_hev_runtime`, `worker_region_census`,
  `scope_env` and `__fern_ring_new`.
- Under callgrind, that compiler compiled `bench/jpeg_decode.fern` in
  4,268,099,057 instructions. Of the 9 functions, only
  `asmcore.emit_shuffle_masks` ran, one time.

So a split for frames with slots saves almost no instructions.

## Why `__json_t_string` is different

The fast path of `__json_t_string` (`std/json` on main `3c3ab9be`, `-O`)
appends tokens to arrays. Each append has a call on its slow path
(`__fern_arr_push_owned`, `__fern_arr_push`). The three parameters live
across those calls, so the allocator gives them `%rbx`, `%r12` and `%r13`,
and the entry saves them. No early block of the function returns before it
uses them. A frame split cannot move that save.

The cost there is a value that crosses only cold calls but takes a register
that the callee saves. The comment of 2026-11-26 on #12105 records one
attempt: a change to the `soft` test before `cold_caller` in
`compiler/ssa.fern` let such a value take a caller-saved register. It gave
the same counts. This log does not find the fix.
