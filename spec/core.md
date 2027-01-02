# Fern Core — the instruction set

Status: normative index, gated by `TestSelfHostCoreSpecMatchesTheIR` in
`internal/testing/e2ecompiler`.

`grammar.ebnf` says what a Fern program looks like. `diagnostics.md`
says which programs are refused. `semantics.md` indexes the handful of
promises the policy docs make about the ones that are accepted. None of
them says what a Fern program *is*.

That definition, when it is written, will not be written over the
surface language. It will be written over **Fern Core** — and Fern Core
already exists: the stack IR in `compiler/ir.fern` is the target-agnostic
form every backend consumes (the SSA lift on x86-64 and arm64, `wasm_ir.fern`
on wasm), and the surface language is defined by lowering into it.
`docs/SPECIFICATION-RESEARCH.md` §Layer 3 lays out the three pieces that
need to follow, in order: the op set, its typing rules, and a small-step
semantics over a store.

**This file is the first of the three, and only the first.** It
enumerates the instructions and says what each one does to the operand
stack. It says nothing about what any of them *means*.

## Why the op set is worth writing down on its own

Because it is the part that is already true and is otherwise unreadable.
The instruction set exists as an id registry (`kind_name` / `kind_id`) and
a set of id-keyed classifiers in `compiler/ir.fern`, and a reader who wants
to know what `call_indirect` expects on the stack has to reconstruct it from
those and from three emitters. That is the same position the syntax was in
before `grammar.ebnf`: a description of *a* program, not of the language.

It is also the part a specification cannot start without. A typing rule
is a rule about an op, and a reduction rule reduces one — so the op set
is the vocabulary both are written in, and an op set with a hole in it
produces a semantics with a hole in it that nothing can detect.

## The stack model

Three uniformities of the lowering make the model a count of slots rather
than a typed stack:

- **Every value is one slot**, on every target. A string is a single box
  pointer on the register backends and a single i32 block pointer on wasm.
- **Every scope is void.** The lowering opens `block`, `loop` and `if` with
  block type 0 only; a value-producing `if` routes its result through a
  local, so a scope leaves the stack at the height it found it and a branch
  carries nothing.
- **Every function has exactly one result**, `()` ones included.

Every op that is an expression pushes exactly one slot — statement-position
ops push a dummy the caller drops. The exceptions are the ops that consume a
value outright (`store_local`, `drop`, `arr_set`, `struct_set`, `tuple_set`),
the `line` marker, and structured control flow.

The table deliberately says nothing about operand *kind*. Whether a slot
holds an integer or a float is a property of the op that produced it, and
the composite reads (`struct_get`, `tuple_get`, `arr_get`, `opt_payload`)
carry a width but not a class. `compiler/irverifystack.fern` makes the same
decision in code.

Scopes and branches follow wasm: `block` is a forward target, `loop` a
backward one, `if` runs its then-arm when the popped value is non-zero, and
`br` / `brif` address scopes by relative depth, 0 innermost.

## The instructions

One row for each op kind, in the order of the names. `Pops` is the number
of slots the op consumes: `n` means the count
is the op's `i32_imm` (`arr_make`, `struct_make`, `tuple_make`,
`call_direct`), `n+1` that it is the immediate plus the funcref on top
(`call_indirect`), and `—` that the stack model does not cover the op, so
the verifier stops tracking the function at it rather than guess. `Pushes`
is the number of slots it leaves.

<!-- BEGIN ir_effects_run -->
| Op | Pops | Pushes |
| --- | --- | --- |
| `access` | 2 | 1 |
| `add` | 2 | 1 |
| `aes_ctr32` | 3 | 1 |
| `aes_dec_blocks` | 2 | 1 |
| `aes_expand_key` | 1 | 1 |
| `aes_gcm_open_into` | 9 | 1 |
| `aes_gcm_seal_into` | 9 | 1 |
| `alloc` | 1 | 1 |
| `alloc_u8` | 1 | 1 |
| `alloc_uninit` | 1 | 1 |
| `and` | 2 | 1 |
| `and_not` | 2 | 1 |
| `area` | 0 | 1 |
| `area_get` | 1 | 1 |
| `area_set` | 2 | 1 |
| `args` | 0 | 1 |
| `arr_get` | 2 | 1 |
| `arr_len` | 1 | 1 |
| `arr_make` | n | 1 |
| `arr_push` | 2 | 1 |
| `arr_push_f64` | 2 | 1 |
| `arr_push_i64` | 2 | 1 |
| `arr_push_owned` | 2 | 1 |
| `arr_push_owned_f64` | 2 | 1 |
| `arr_push_owned_i64` | 2 | 1 |
| `arr_push_shared_bytes` | 0 | 1 |
| `arr_push_shared_count` | 0 | 1 |
| `arr_rc` | 1 | 1 |
| `arr_reserve` | 1 | 1 |
| `arr_set` | 3 | 0 |
| `arr_slice` | 3 | 1 |
| `ascii_run` | 2 | 1 |
| `atomic_add` | 2 | 1 |
| `atomic_and` | 2 | 1 |
| `atomic_cas` | 3 | 1 |
| `atomic_fence` | 0 | 1 |
| `atomic_load` | 1 | 1 |
| `atomic_or` | 2 | 1 |
| `atomic_store` | 2 | 1 |
| `atomic_swap` | 2 | 1 |
| `attend_dots` | 5 | 1 |
| `attend_sums` | 5 | 1 |
| `bf16_rows` | 4 | 1 |
| `bitfield` | 1 | 1 |
| `block` | 0 | 0 |
| `block_rows` | 4 | 1 |
| `boot_info` | 0 | 1 |
| `br` | 0 | 0 |
| `br_table` | 1 | 0 |
| `breakpoint` | 0 | 1 |
| `brif` | 1 | 0 |
| `bsd_sum` | 2 | 1 |
| `bsd_sum_bytes` | 2 | 1 |
| `bswap` | 1 | 1 |
| `buf_clear` | 1 | 1 |
| `buf_decode_base32` | 5 | 1 |
| `buf_free` | 1 | 1 |
| `buf_len` | 1 | 1 |
| `buf_new` | 1 | 1 |
| `buf_push` | 2 | 1 |
| `buf_push_base32` | 5 | 1 |
| `buf_push_base64` | 5 | 1 |
| `buf_push_byte` | 2 | 1 |
| `buf_push_bytes_expanded` | 3 | 1 |
| `buf_push_bytes_filtered` | 3 | 1 |
| `buf_push_bytes_mapped` | 3 | 1 |
| `buf_push_bytes_range` | 4 | 1 |
| `buf_push_decimal` | 2 | 1 |
| `buf_push_expanded` | 3 | 1 |
| `buf_push_filtered` | 3 | 1 |
| `buf_push_mapped` | 3 | 1 |
| `buf_push_range` | 4 | 1 |
| `buf_push_u64` | 2 | 1 |
| `buf_take` | 1 | 1 |
| `buf_take_bytes` | 1 | 1 |
| `cache_clean` | 1 | 1 |
| `cache_flush` | 1 | 1 |
| `cache_sync_code` | 1 | 1 |
| `call_closure_direct` | — | 1 |
| `call_direct` | n | 1 |
| `call_indirect` | n+1 | 1 |
| `call_word` | 0 | 1 |
| `chacha20_poly1305_open_into` | 7 | 1 |
| `chacha20_poly1305_seal_into` | 7 | 1 |
| `chacha20_xor_into` | 5 | 1 |
| `chdir` | 1 | 1 |
| `chmod` | 2 | 1 |
| `chmod_at` | 3 | 1 |
| `chown_at` | 4 | 1 |
| `chroot` | 1 | 1 |
| `clock_resolution` | 0 | 1 |
| `clock_set` | 2 | 1 |
| `clone_file` | 2 | 1 |
| `clz` | 1 | 1 |
| `const_f64` | 0 | 1 |
| `const_func` | 0 | 1 |
| `const_i32` | 0 | 1 |
| `const_i32_text` | 0 | 1 |
| `const_i64` | 0 | 1 |
| `const_str` | 0 | 1 |
| `const_struct` | 0 | 1 |
| `count_below_u64` | 2 | 1 |
| `count_byte` | 2 | 1 |
| `count_byte_bytes` | 2 | 1 |
| `count_runs` | 3 | 1 |
| `count_runs_bytes` | 3 | 1 |
| `cpu_count` | 0 | 1 |
| `crc32_cksum` | 2 | 1 |
| `crc32_cksum_array` | 2 | 1 |
| `crc32_ieee` | 2 | 1 |
| `crc32_ieee_array` | 2 | 1 |
| `create_dir` | 2 | 1 |
| `create_dir_all` | 1 | 1 |
| `create_link` | 2 | 1 |
| `create_symlink` | 2 | 1 |
| `ct_mark` | 1 | 1 |
| `ctz` | 1 | 1 |
| `dir_access` | 3 | 1 |
| `dir_chmod` | 4 | 1 |
| `dir_chown` | 5 | 1 |
| `dir_entries` | 1 | 1 |
| `dir_open` | 2 | 1 |
| `dir_open_file` | 3 | 1 |
| `dir_stat` | 2 | 1 |
| `dir_unlink` | 2 | 1 |
| `disable_core_dumps` | 0 | 1 |
| `div_s` | 2 | 1 |
| `div_u` | 2 | 1 |
| `drop` | 1 | 0 |
| `drop_state` | 0 | 1 |
| `dyn_box` | 1 | 1 |
| `dyn_dispatch` | 0 | 1 |
| `else` | 0 | 0 |
| `end` | 0 | 0 |
| `env` | 1 | 1 |
| `environ` | 0 | 1 |
| `eprint_str` | 1 | 1 |
| `eq` | 2 | 1 |
| `exit` | 1 | 1 |
| `f32_bits` | 1 | 1 |
| `f32_from_bits` | 1 | 1 |
| `f32_round` | 1 | 1 |
| `f64_bits` | 1 | 1 |
| `f64_from_bits` | 1 | 1 |
| `f64_to_i32` | 1 | 1 |
| `f64_to_i64` | 1 | 1 |
| `fabs` | 1 | 1 |
| `fadd` | 2 | 1 |
| `fceil` | 1 | 1 |
| `fd_drop_cache` | 3 | 1 |
| `fd_dup_onto` | 2 | 1 |
| `fd_fdatasync` | 1 | 1 |
| `fd_flags` | 1 | 1 |
| `fd_fsync` | 1 | 1 |
| `fd_stat` | 1 | 1 |
| `fd_syncfs` | 1 | 1 |
| `fdiv` | 2 | 1 |
| `fence` | 0 | 1 |
| `feq` | 2 | 1 |
| `ffloor` | 1 | 1 |
| `ffma` | 3 | 1 |
| `ffma32` | 3 | 1 |
| `fge` | 2 | 1 |
| `fgt` | 2 | 1 |
| `fgt_pick` | 2 | 1 |
| `fle` | 2 | 1 |
| `flt` | 2 | 1 |
| `flt_pick` | 2 | 1 |
| `fmul` | 2 | 1 |
| `fne` | 2 | 1 |
| `fneg` | 1 | 1 |
| `free` | 2 | 1 |
| `fround` | 1 | 1 |
| `fs_abs` | 1 | 1 |
| `fs_add` | 2 | 1 |
| `fs_bits` | 1 | 1 |
| `fs_div` | 2 | 1 |
| `fs_eq` | 2 | 1 |
| `fs_fma` | 3 | 1 |
| `fs_from_bits` | 1 | 1 |
| `fs_from_int` | 1 | 1 |
| `fs_ge` | 2 | 1 |
| `fs_gt` | 2 | 1 |
| `fs_gt_pick` | 2 | 1 |
| `fs_le` | 2 | 1 |
| `fs_lt` | 2 | 1 |
| `fs_lt_pick` | 2 | 1 |
| `fs_mul` | 2 | 1 |
| `fs_narrow` | 1 | 1 |
| `fs_ne` | 2 | 1 |
| `fs_neg` | 1 | 1 |
| `fs_sqrt` | 1 | 1 |
| `fs_sub` | 2 | 1 |
| `fs_widen` | 1 | 1 |
| `fsqrt` | 1 | 1 |
| `fsub` | 2 | 1 |
| `ftrunc` | 1 | 1 |
| `ge_s` | 2 | 1 |
| `ge_u` | 2 | 1 |
| `getcwd` | 0 | 1 |
| `getegid` | 0 | 1 |
| `geteuid` | 0 | 1 |
| `getgid` | 0 | 1 |
| `getgroups` | 0 | 1 |
| `getuid` | 0 | 1 |
| `getxattr` | 2 | 1 |
| `getxattr_bytes` | 2 | 1 |
| `ghash` | 3 | 1 |
| `gt_s` | 2 | 1 |
| `gt_u` | 2 | 1 |
| `half_of` | 1 | 1 |
| `half_rows` | 4 | 1 |
| `heap_adopt` | 2 | 1 |
| `heap_alloc_count` | 0 | 1 |
| `heap_bump_bytes` | 0 | 1 |
| `heap_mark` | 0 | 1 |
| `heap_release_to` | 1 | 1 |
| `hostname` | 0 | 1 |
| `hvc` | 4 | 1 |
| `i32_to_f64` | 1 | 1 |
| `if` | 1 | 0 |
| `inner_mul_add_f64` | 6 | 1 |
| `int_cast` | 1 | 1 |
| `int_extend` | 1 | 1 |
| `int_to_f32` | 1 | 1 |
| `int_wrap` | 1 | 1 |
| `irq_mask` | 0 | 1 |
| `irq_pending` | 0 | 1 |
| `irq_unmask` | 0 | 1 |
| `irq_wait` | 0 | 1 |
| `isatty` | 1 | 1 |
| `le_s` | 2 | 1 |
| `le_u` | 2 | 1 |
| `lgetxattr` | 2 | 1 |
| `lgetxattr_bytes` | 2 | 1 |
| `line` | 0 | 0 |
| `listxattr` | 1 | 1 |
| `llistxattr` | 1 | 1 |
| `load` | 1 | 1 |
| `load_i32` | 1 | 1 |
| `load_i64` | 1 | 1 |
| `load_local` | 0 | 1 |
| `load_ptr` | 1 | 1 |
| `loop` | 0 | 0 |
| `low_bits` | 2 | 1 |
| `lsetxattr` | 3 | 1 |
| `lsetxattr_bytes` | 3 | 1 |
| `lstat` | 1 | 1 |
| `lt_s` | 2 | 1 |
| `lt_u` | 2 | 1 |
| `map_file` | 1 | 1 |
| `map_hash_seed` | 0 | 1 |
| `memchr` | 3 | 1 |
| `memchr_bytes` | 3 | 1 |
| `memcpy` | 3 | 1 |
| `memset` | 3 | 1 |
| `mismatch` | 5 | 1 |
| `mismatch_bytes` | 5 | 1 |
| `mismatch_bytes_str` | 5 | 1 |
| `mknod` | 4 | 1 |
| `mmio_load` | 1 | 1 |
| `mmio_store` | 2 | 1 |
| `monotonic_ns` | 0 | 1 |
| `mont_mul` | 3 | 1 |
| `mounts` | 0 | 1 |
| `mul` | 2 | 1 |
| `mulhi_s` | 2 | 1 |
| `mulhi_u` | 2 | 1 |
| `ne` | 2 | 1 |
| `nibble_rows` | 4 | 1 |
| `not` | 1 | 1 |
| `now_ns` | 0 | 1 |
| `now_unix_ms` | 0 | 1 |
| `open_dir` | 1 | 1 |
| `open_file` | 1 | 1 |
| `open_reader_with` | 2 | 1 |
| `open_writer_with` | 2 | 1 |
| `opt_make` | 1 | 1 |
| `opt_payload` | 1 | 1 |
| `opt_set_payload` | 2 | 0 |
| `opt_tag` | 1 | 1 |
| `or` | 2 | 1 |
| `outer_mul_f64` | 2 | 1 |
| `pipe` | 0 | 1 |
| `poll` | 2 | 1 |
| `poly1305_blocks` | 4 | 1 |
| `popcount` | 1 | 1 |
| `port_in` | 1 | 1 |
| `port_out` | 2 | 1 |
| `prctl_query` | 1 | 1 |
| `print_str` | 1 | 1 |
| `priority` | 0 | 1 |
| `proc_exec_as` | 3 | 1 |
| `proc_fork` | 0 | 1 |
| `proc_new_session` | 1 | 1 |
| `proc_wait_any` | 0 | 1 |
| `proc_wait_any_nohang` | 0 | 1 |
| `proc_waitpid_nohang` | 1 | 1 |
| `proc_waitpid_status` | 1 | 1 |
| `process_alive` | 1 | 1 |
| `ptr_width` | 0 | 1 |
| `pty_open` | 0 | 1 |
| `putchar` | 1 | 1 |
| `random_bytes` | 1 | 1 |
| `random_i32` | 0 | 1 |
| `raw_addr` | 2 | 1 |
| `raw_alloc` | 1 | 1 |
| `raw_arr_box` | 1 | 1 |
| `raw_cover` | 0 | 1 |
| `raw_environ` | 0 | 1 |
| `raw_load8` | 2 | 1 |
| `raw_load_ptr` | 2 | 1 |
| `raw_scratch` | 1 | 1 |
| `raw_splice_pipe` | 0 | 1 |
| `raw_store8` | 3 | 1 |
| `raw_store_ptr` | 3 | 1 |
| `raw_string` | 2 | 1 |
| `raw_task_state` | 0 | 1 |
| `raw_vdso` | 0 | 1 |
| `reactor_ctl` | 4 | 1 |
| `reactor_new` | 0 | 1 |
| `reactor_wait` | 3 | 1 |
| `read_chunk` | 2 | 1 |
| `read_chunk_bytes` | 2 | 1 |
| `read_dir` | 1 | 1 |
| `read_dir_all` | 1 | 1 |
| `read_dir_ino` | 1 | 1 |
| `read_dir_ino_all` | 1 | 1 |
| `read_file` | 1 | 1 |
| `read_file_bytes` | 1 | 1 |
| `read_link` | 1 | 1 |
| `reader_close` | 1 | 1 |
| `reader_copy_range` | 3 | 1 |
| `reader_from_fd` | 1 | 1 |
| `reader_seek` | 3 | 1 |
| `reader_splice` | 3 | 1 |
| `rem_s` | 2 | 1 |
| `rem_u` | 2 | 1 |
| `remove_dir` | 1 | 1 |
| `remove_dir_all` | 1 | 1 |
| `remove_file` | 1 | 1 |
| `rename` | 2 | 1 |
| `rename_exchange` | 2 | 1 |
| `rename_noreplace` | 2 | 1 |
| `ret_word` | 1 | 1 |
| `return` | 1 | 0 |
| `ring_ctl` | 4 | 1 |
| `ring_new` | 1 | 1 |
| `ring_recv` | 3 | 1 |
| `ring_send_zc` | 4 | 1 |
| `ring_wait` | 3 | 1 |
| `rlimit_nofile` | 0 | 1 |
| `rmemchr` | 3 | 1 |
| `rmemchr_bytes` | 3 | 1 |
| `rotr` | 1 | 1 |
| `scale_f64` | 2 | 1 |
| `scan_masks` | 3 | 1 |
| `scan_masks_bytes` | 3 | 1 |
| `scan_set` | 3 | 1 |
| `scan_set_bytes` | 3 | 1 |
| `scrypt_block_mix` | 5 | 1 |
| `secondary_entry` | 0 | 1 |
| `secret_lock` | 2 | 1 |
| `secret_map` | 1 | 1 |
| `secret_unmap` | 2 | 1 |
| `send_adopt` | 1 | 1 |
| `send_root` | 1 | 1 |
| `set_extproc` | 2 | 1 |
| `set_file_times` | 6 | 1 |
| `set_priority` | 1 | 1 |
| `set_process_group` | 2 | 1 |
| `set_window_size` | 3 | 1 |
| `setgid` | 1 | 1 |
| `setgroups` | 1 | 1 |
| `setuid` | 1 | 1 |
| `setxattr` | 3 | 1 |
| `setxattr_bytes` | 3 | 1 |
| `sha1_hw` | 0 | 1 |
| `sha1_hw_blocks` | 2 | 1 |
| `sha1x8_hw` | 0 | 1 |
| `sha1x8_hw_blocks` | 2 | 1 |
| `sha256_hw` | 0 | 1 |
| `sha256_hw_blocks` | 2 | 1 |
| `sha256_hw_digest_block` | 2 | 1 |
| `sha256x8_hw` | 0 | 1 |
| `sha256x8_hw_blocks` | 2 | 1 |
| `shl` | 2 | 1 |
| `shr_s` | 2 | 1 |
| `shr_u` | 2 | 1 |
| `signal_catch` | 1 | 1 |
| `signal_catch_interrupting` | 1 | 1 |
| `signal_default` | 1 | 1 |
| `signal_disposition` | 1 | 1 |
| `signal_ignore` | 1 | 1 |
| `signal_mask` | 2 | 1 |
| `signal_raise` | 1 | 1 |
| `signal_send` | 2 | 1 |
| `signal_taken` | 1 | 1 |
| `sleep_ms` | 1 | 1 |
| `sleep_ns` | 1 | 1 |
| `smc` | 4 | 1 |
| `stack_left` | 0 | 1 |
| `stat` | 1 | 1 |
| `statfs` | 1 | 1 |
| `storage_bytes` | 1 | 1 |
| `store` | — | 1 |
| `store_i32` | 2 | 1 |
| `store_i64` | 2 | 1 |
| `store_local` | 1 | 0 |
| `store_ptr` | 2 | 1 |
| `str_bytes` | 1 | 1 |
| `str_cmp` | 2 | 1 |
| `str_concat` | 2 | 1 |
| `str_data` | 1 | 1 |
| `str_eq` | 2 | 1 |
| `str_from_bytes` | 1 | 1 |
| `str_from_bytes_range` | 3 | 1 |
| `str_hash` | 2 | 1 |
| `str_index` | 2 | 1 |
| `str_len` | 1 | 1 |
| `str_lines` | 1 | 1 |
| `str_repeat` | 2 | 1 |
| `str_replace` | 3 | 1 |
| `str_slice` | 3 | 1 |
| `str_split` | 2 | 1 |
| `str_to_lower` | 1 | 1 |
| `str_to_upper` | 1 | 1 |
| `str_trim` | 1 | 1 |
| `struct_get` | 1 | 1 |
| `struct_make` | n | 1 |
| `struct_set` | 2 | 0 |
| `struct_set_shape` | 1 | 1 |
| `sub` | 2 | 1 |
| `subprocess` | 3 | 1 |
| `sum_bytes` | 1 | 1 |
| `sum_bytes_array` | 1 | 1 |
| `sync` | 0 | 1 |
| `syscall3` | 4 | 1 |
| `syscall4` | 5 | 1 |
| `syscall5` | 6 | 1 |
| `syscall6` | 7 | 1 |
| `sysctl` | 1 | 1 |
| `sysreg_read` | 0 | 1 |
| `sysreg_write` | 1 | 1 |
| `tcp_accept` | 1 | 1 |
| `tcp_accept_with` | 2 | 1 |
| `tcp_addr_into` | 3 | 1 |
| `tcp_close` | 1 | 1 |
| `tcp_connect_with` | 3 | 1 |
| `tcp_ktls` | 4 | 1 |
| `tcp_listen_with` | 4 | 1 |
| `tcp_local_port` | 1 | 1 |
| `tcp_pollable` | 1 | 1 |
| `tcp_recv_into` | 2 | 1 |
| `tcp_send_buf` | 3 | 1 |
| `tcp_send_bytes` | 2 | 1 |
| `tcp_sendfile` | 3 | 1 |
| `tcp_socket_ctl` | 3 | 1 |
| `tee_local` | 1 | 1 |
| `temp_dir` | 1 | 1 |
| `termios_get` | 1 | 1 |
| `termios_set` | 3 | 1 |
| `timer_fd` | 1 | 1 |
| `tlb_flush` | 1 | 1 |
| `tlb_flush_all` | 0 | 1 |
| `truncate` | 2 | 1 |
| `tuple_get` | 1 | 1 |
| `tuple_make` | n | 1 |
| `tuple_set` | 2 | 0 |
| `u32_wrap` | 1 | 1 |
| `udp_bind` | 2 | 1 |
| `udp_bind_shared` | 2 | 1 |
| `udp_bind_with` | 3 | 1 |
| `udp_connect` | 3 | 1 |
| `udp_multicast` | 4 | 1 |
| `udp_recvfrom` | 3 | 1 |
| `udp_recvmmsg` | 4 | 1 |
| `udp_sendmmsg` | 4 | 1 |
| `udp_sendto` | 4 | 1 |
| `udp_sendto_bytes` | 4 | 1 |
| `umask` | 1 | 1 |
| `uname_field` | 1 | 1 |
| `unix_connect` | 1 | 1 |
| `unix_listen` | 2 | 1 |
| `user_run` | 1 | 1 |
| `utf8_blocks` | 3 | 1 |
| `vabs` | 1 | 1 |
| `vadd` | 2 | 1 |
| `vand` | 2 | 1 |
| `vandnot` | 2 | 1 |
| `variant_below` | 1 | 1 |
| `variant_index` | 1 | 1 |
| `variant_is` | 1 | 1 |
| `vbitmask` | 1 | 1 |
| `vceil` | 1 | 1 |
| `vdiv` | 2 | 1 |
| `veq` | 2 | 1 |
| `vextract` | 1 | 1 |
| `vextract_bits` | 1 | 1 |
| `vfloor` | 1 | 1 |
| `vfma` | 3 | 1 |
| `vfromint` | 1 | 1 |
| `vg_request` | 1 | 1 |
| `vge` | 2 | 1 |
| `vget` | 2 | 1 |
| `vgt` | 2 | 1 |
| `viabs` | 1 | 1 |
| `viadd` | 2 | 1 |
| `viadds` | 2 | 1 |
| `viaddu` | 2 | 1 |
| `viavg` | 2 | 1 |
| `vibitmask` | 1 | 1 |
| `vieq` | 2 | 1 |
| `viextracts` | 1 | 1 |
| `viextractu` | 1 | 1 |
| `vilts` | 2 | 1 |
| `viltu` | 2 | 1 |
| `vimaxs` | 2 | 1 |
| `vimaxu` | 2 | 1 |
| `vimins` | 2 | 1 |
| `viminu` | 2 | 1 |
| `vimul` | 2 | 1 |
| `vinarrows` | 2 | 1 |
| `vinarrowu` | 2 | 1 |
| `vine` | 2 | 1 |
| `vineg` | 1 | 1 |
| `vireplace` | 2 | 1 |
| `vishl` | 2 | 1 |
| `vishrs` | 2 | 1 |
| `vishru` | 2 | 1 |
| `visplat` | 1 | 1 |
| `visub` | 2 | 1 |
| `visubs` | 2 | 1 |
| `visubu` | 2 | 1 |
| `viswizzle` | 2 | 1 |
| `viwidenhis` | 1 | 1 |
| `viwidenhiu` | 1 | 1 |
| `viwidenlos` | 1 | 1 |
| `viwidenlou` | 1 | 1 |
| `vle` | 2 | 1 |
| `vload` | 1 | 1 |
| `vload_f32` | 1 | 1 |
| `vlt` | 2 | 1 |
| `vmax` | 2 | 1 |
| `vmin` | 2 | 1 |
| `vmul` | 2 | 1 |
| `vne` | 2 | 1 |
| `vneg` | 1 | 1 |
| `vor` | 2 | 1 |
| `vpack` | 2 | 1 |
| `vpermute` | 2 | 1 |
| `vreplace` | 2 | 1 |
| `vround` | 1 | 1 |
| `vselect` | 3 | 1 |
| `vset` | 3 | 0 |
| `vsock_connect` | 2 | 1 |
| `vsplat` | 1 | 1 |
| `vsqrt` | 1 | 1 |
| `vstore` | 2 | 0 |
| `vsub` | 2 | 1 |
| `vtoint` | 1 | 1 |
| `vtrunc` | 1 | 1 |
| `vxor` | 2 | 1 |
| `wasm_block` | 1 | 1 |
| `wasm_name_lookup` | 2 | 1 |
| `wasm_poll` | 1 | 1 |
| `wasm_pollable_drop` | 1 | 1 |
| `wasm_timer_pollable` | 1 | 1 |
| `wfi` | 0 | 1 |
| `window_size` | 1 | 1 |
| `worker_exit` | 2 | 1 |
| `worker_reap` | 1 | 1 |
| `worker_region` | 1 | 1 |
| `worker_unmap` | 3 | 1 |
| `write_bytes` | 2 | 1 |
| `write_file` | 2 | 1 |
| `write_file_bytes` | 2 | 1 |
| `write_file_exec` | 2 | 1 |
| `write_some` | 2 | 1 |
| `write_some_bytes` | 2 | 1 |
| `writer_nonblocking` | 2 | 1 |
| `writer_set_times` | 6 | 1 |
| `writer_splice_forever` | 2 | 1 |
| `writer_truncate` | 2 | 1 |
| `writer_write` | 2 | 1 |
| `xor` | 2 | 1 |
<!-- END ir_effects_run -->

`vpermute` preserves all lane bits in two 128-bit inputs.
Its immediate selects lane reversal (0), low-half interleave (1), high-half interleave (2), or 64-bit half exchange (3).
Reversal and half exchange use the first input only.
The width is 32 or 64 bits per lane.

`vextract_bits` reads the indexed lane as an unsigned integer of the same width.
Its immediate is a lane index from zero to the lane count minus one.
It preserves NaN payloads and signed zero without a float conversion.

The ops from `viadd` to `vireplace` are the ops on integer lanes.
The width of an op is the width of a lane.
`viadds`, `viaddu`, `visubs` and `visubu` saturate, and the last letter is the sign.
`viavg` is the unsigned average, rounded up.
`vieq`, `vine`, `vilts` and `viltu` give a lane of ones where the compare holds, and a lane of zeros where it does not.
`visplat` takes an `i32` and gives its low bits to each lane.
`viextracts` and `viextractu` read the indexed lane as an `i32`, with its sign or with zeros.
`vireplace` writes the low bits of an `i32` to the indexed lane.
`vibitmask` gives an `i32` with the top bit of lane `k` in bit `k`.
The bitwise ops, `vselect`, `vload` and `vstore` do not read the lanes, so they are also the ops for integer lanes.
`vimul` gives the low bits of each product. `vishl`, `vishrs` and `vishru` take the lanes and one `i32` count, and shift each lane by that count.
A backend has code for lanes of 8, 16 and 32 bits.
Each backend refuses the same ops by name: the saturating ops and `viavg` for lanes of 32 bits, and `vimul` for lanes of 8 bits.
`viwidenlos`, `viwidenlou`, `viwidenhis` and `viwidenhiu` take one value. They give the first or the last half of its lanes, each at two times the width, with the sign or with zeros.
`vinarrows` and `vinarrowu` take two values. They give the lanes of the first and then of the second at half the width. Each lane is read with its sign and held to the limits of the signed or the unsigned narrow lane.
`viswizzle` takes a value and indexes, both with lanes of 8 bits. Lane `k` of the result is the byte at index `k` of the indexes, or 0 for an index above 15.
The width of these seven ops is the width of a lane of the first value. A widen has code for lanes of 8 and 16 bits, and a narrow for lanes of 16 and 32 bits.
`vfromint` and `vtoint` take one value with lanes of 32 bits. `vfromint` gives the float nearest to each signed lane. `vtoint` gives the signed number toward zero of each float lane: a float outside the range gives the nearest limit, and a lane that is not a number gives 0.

## How this is kept true

`TestSelfHostCoreSpecMatchesTheIR` builds `compiler/drivers/ir_effects_run.fern`
with the self-host compiler and requires the table above to be its output,
row for row. The driver sweeps every id `kind_name` names and reads the
effects from `ir.op_pops` and `ir.op_pushes` — the functions the stack half
of the IR verifier (`irverifystack.fern`) reads when it checks real lowered
programs. So a row here is tied to the same code that is checked against
compiler output, not to a second transcription that could agree with this
table and with nothing else. A new op without a row, a row for a retired op,
and a changed effect all fail; `FERN_UPDATE_GOLDEN=1` rewrites the table.

`TestSelfHostIRKindRegistry` pins the id numbering itself.

## What this does not say

Everything that matters. This file says `call_direct` pops its arguments and
pushes one slot; it does not say that a call to a release helper decrements a
count, that reaching zero frees, what freeing does to a value's fields, or in
what order, and nothing about when the callee runs. It says `arr_set` pops
three slots and says nothing about which array changes.

Those are the store semantics — Layer 3's second and third pieces — and
they are where the bugs actually are. `docs/ALLOCATION-OBSERVABLE.md` is
the only part of the store that is currently pinned at all, and it pins
one shape: that a reclaiming loop does not grow the arena without bound.

Reading this file as a definition of Fern Core would be the same mistake
as reading a wasm opcode table as a definition of WebAssembly. It is the
vocabulary. The sentences are not written yet.
