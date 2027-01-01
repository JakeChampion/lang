# The freestanding core — where the OS boundary runs

Status: [policy] the standing rule for classifying a builtin as core or host.

Epic: #6506. This doc records **which builtins need a host and which do not**, why
each judgement call went the way it did, and the standing rule for classifying a new
one. The classification lives in `internal/pkg/platforms/enforce.go` as two tables —
`gatedBuiltins` and `coreBuiltins` — and a completeness test fails when a builtin is in
neither.

## Why there is a boundary at all

Every target Fern ships today is hosted: raw `svc` / `syscall` traps, a `_start` that
reads argc/argv/envp off a Linux process stack, and a heap the runtime `mmap`s for
itself. A target without a kernel can satisfy none of that, and reach beyond hosted
Linux/Darwin/WASI is the point of the epic.

`internal/pkg/platforms` already had the enforcement machinery — per-target
`Descriptor.Capabilities`, checked post-tree-shake as E066, on the principle (from Roc,
via `docs/NICHE-LANGUAGE-RESEARCH.md`) that *what a target doesn't provide should not be
expressible in a program compiled for it*. It had simply never been pointed at the OS.
The gate judges the program as built for its target: `target_os()` and
`target_arch()` are the target's name by then, and an `if` on them keeps only the
arm the target takes (both constfolds), so an arm that reaches what one target
lacks compiles for the other — std/fetch dials on every target but wasi-http,
where it sends through the host.

## The rule

> **A builtin is core if a correct implementation needs nothing but the CPU and the
> program's own memory. Everything else is gated.**

Two clarifications that decide most cases:

- **An allocator is not a host.** `map_new` needs memory, not a kernel. Whoever seeds
  the heap region decides where the bytes come from — see #6511, where the 512 MiB
  `mmap` reservation becomes an embedder-supplied region. Allocation is core.
- **Authority lives on the constructor, not the consumer.** `poll` waits on tokens
  someone else built — a socket's from `tcp_pollable`, a timer's from `timer_fd` —
  so it is gated for what the wait itself needs, a clock for its timeout, and not
  again for each token's authority.

When a new builtin is genuinely ambiguous, gate it. A capability that turns out to be
universal costs one line per descriptor; a host dependency that slips into the core
costs a silent failure on the first target that lacks it.

## The classification

### Gated

| capability | builtins | why |
| --- | --- | --- |
| `log` | `print`, `eprint` | somewhere to put a line of diagnostics |
| `stdout` | `stdout`, `stderr`, `write`, `putchar` | an actual stdout stream |
| `stdin` | `stdin` | a blocking input stream |
| `now` | `now_unix_ms`, `now_ns`, `monotonic_ns`, `clock_resolution`, `clock_set`, `sleep_ms`, `sleep_ns`, `poll` | a clock, and wakeups driven by one |
| `pollfd` | `timer_fd` | file descriptors a readiness primitive can wait on |
| `pollable` | `wasm_timer_pollable`, `wasm_pollable_drop`, `wasm_block`, `wasm_poll` | wasi:io pollables, the handles a wasi wait blocks on. Granted by the two wasi profiles alone; std/async reaches them under a `target_os()` branch |
| `env` | `env` | envp, captured at process start |
| `config` | `config_get` | deploy-time configuration: the environment where the target has one, wasi:config/store on the proxy world |
| `args` | `args` | argv, which exists only because something exec'd you |
| `random` | `random_bytes`, `random_i32` | entropy: a syscall or a host import, never computed |
| `fs` | `read_file`, `write_file`, `open_reader`, … | a filesystem |
| `fsmode` | `write_file_exec`, `access`, `chmod`, `chmod_at`, `umask` | permission bits on a filesystem entry, and the mask a creation keeps them through |
| `fsinfo` | `statfs`, `mounts` | a filesystem with a size and a name-length limit, and the table of mounted ones, rather than files on one |
| `fsrename` | `rename_noreplace`, `rename_exchange` | a rename the kernel conditions in one step: refuse an existing destination, or swap the two names |
| `fsdir` | `open_dir` | a directory held open as a handle whose methods name entries relative to it (openat, fstatat, unlinkat), so a walk is not bounded by PATH_MAX |
| `xattr` | `getxattr`, `lgetxattr`, `setxattr`, `lsetxattr` | an entry's extended attributes |
| `fsnode` | `mknod` | a filesystem entry that is neither a file nor a directory: a FIFO, or a character or block device node |
| `tty` | `window_size`, `set_window_size`, `termios_get`, `termios_set`, `set_extproc` | a terminal with a size and line settings, where `isatty` only asks whether there is one |
| `userid` | `geteuid`, `getegid` | a user the process can be |
| `host` | `hostname` | a node name: uname(2) on Linux, kern.hostname on Darwin; `""` on WASI, which has none |
| `sysctl` | `sysctl` | the kernel's variables by MIB: Darwin's sysctl(3). Granted by Darwin's own profile, `hosted-darwin`, alone; Linux removed sysctl(2) |
| `signal` | `signal_ignore`, `signal_default`, `signal_catch`, `signal_catch_interrupting`, `signal_taken`, `signal_raise` | a host that can deliver a signal to a process; a no-op on WASI, which cannot |
| `cabi` | `__c_call0..4` (+ `_f32` / `_f64`) | a C calling convention to call a function pointer through |
| `tcp` | `tcp_*`, `udp_*` | a network stack |
| `namelookup` | `wasm_name_lookup` | the addresses of a host name from `wasi:sockets/ip-name-lookup`. Granted by `wasi-cli` alone, because a wasi program cannot read `/etc/hosts` or `/etc/resolv.conf`. std/dns reaches it under a `target_os()` branch |
| `unix` | `unix_listen`, `unix_connect` | Unix-domain sockets: a filesystem namespace for socket endpoints, which no WASI world has |
| `vsock` | `vsock_connect` | VSOCK stream sockets between a virtual machine and its host (`AF_VSOCK`). Granted by `hosted-linux` and `hosted-android`. std/net reaches it under a `target_os()` branch |
| `reactor` | `reactor_new`, `reactor_ctl`, `reactor_wait` | a readiness set the host keeps between waits: epoll, kqueue, or on wasm a table of wasi:io pollables |
| `uring` | `ring_new`, `ring_ctl`, `ring_wait`, `ring_recv`, `ring_send_zc` | an io_uring: Linux's submission and completion rings. Granted by `hosted-linux` alone; std/async reaches it under a `target_os()` branch |
| `ktls` | `tcp_ktls` | the kernel's TLS record layer under a socket: Linux's `tls` ULP. Granted by `hosted-linux` and `hosted-android`. std/tls/ktls reaches it under a `target_os()` branch |
| `multicast` | `udp_multicast` | membership of a multicast group: `IP_ADD_MEMBERSHIP` and `IPV6_ADD_MEMBERSHIP` on Linux, `MCAST_JOIN_GROUP` on Darwin, and their leave options. Granted by `hosted-linux`, `hosted-android` and `hosted-darwin`. WASI sockets have no multicast |
| `mmsg` | `udp_sendmmsg`, `udp_recvmmsg` | many datagrams in one system call: Linux's `sendmmsg`, with `UDP_SEGMENT` for a run of datagrams of one size to one peer, and `recvmmsg`, with `UDP_GRO` reporting the segment size of a run the kernel coalesced. Granted by `hosted-linux` and `hosted-android`; std/net reaches it under a `target_os()` branch |
| `proc` | `proc_fork`, `proc_exec`, `proc_exec_as`, `proc_new_session`, `pipe`, `pty_open`, `reader_from_fd`, `proc_waitpid`, `proc_waitpid_nohang`, `proc_waitpid_status`, `proc_wait_any`, `proc_wait_any_nohang`, `__worker_region`, `__worker_exit`, `__worker_reap`, `__worker_unmap`, `process_alive`, `signal_send`, `set_process_group` | processes |
| `rlimit` | `rlimit_nofile`, `disable_core_dumps`, `secret_map`, `secret_lock`, `secret_unmap` | a kernel that enforces ceilings on this process's resources, the locked-memory ceiling included |
| `sched` | `priority`, `set_priority` | a scheduler knob: a nice value this process competes for the CPU by |
| `subprocess` | `subprocess` | spawning a child and collecting its output; the hosted natives only |
| `arena` | `__heap_mark`, `__heap_release_to`, `__heap_adopt` | native-only cursor rewind and region adoption. The `kernel` profile grants it too, so a kernel can put the heap on frames of its own (`std/frames`) |
| `syscall` | `__syscall3` … `__syscall6` | a kernel to trap into |
| `privileged` | `__wfi`, `__hvc`, `__smc`, `__boot_info`, `__sysreg_read`, `__sysreg_write`, `__cache_clean`, `__cache_flush`, `__cache_sync_code`, `__tlb_flush`, `__tlb_flush_all`, `__breakpoint`, `__irq_mask`, `__irq_unmask`, `__irq_wait`, `__irq_pending`, `__user_run`, `__port_in8` … `__port_out32`, `__mem_load8` … `__mem_store64` | the processor at the kernel's privilege level, with firmware or I/O ports beneath it. Granted by the `kernel` profile alone |
| `atomics` | `__atomic_load_acquire`, `__atomic_store_release`, `__atomic_fetch_add`, `__atomic_cas` | a word of memory that two threads or two cores share, with acquire and release order: `ldar`, `stlr` and the LSE atomics on arm64, plain moves and locked instructions on x86-64. Granted by every native profile: the hosted ones, `kernel` and `none`. A WASI target has one thread and no shared memory |
| `mmio` | `__mmio_load8` … `__mmio_load64`, `__mmio_store8` … `__mmio_store64` | device registers: a load or store that no pass removes, merges or moves. Granted by the `kernel` profile and by the freestanding `none` profile, since a guest library inside someone else's firmware drives devices too |
| `rawmem` | `__raw_alloc`, `__raw_string`, `__raw_arr_box`, `__raw_scratch`, `__raw_environ`, `__raw_splice_pipe`, `__raw_cover`, `__raw_task_state`, `__raw_vdso`, `__raw_vg_request` | the native runtime's allocator block layout and static slots, which the register backends' runtime helpers are written on; wasm serves those helpers with hand-written WAT |

### Core

- **Allocation** — `map_new`, `cell_new`, `string_from_bytes_unchecked`,
  `string_from_bytes_range_unchecked`, and the `buf_*` builder family.
- **Pure computation** — `f32_bits`, `f32_from_bits`, `f64_bits`, `f64_from_bits`, and
  the whole math / string / array runtime that was never in either table.
  `target_os` and `target_arch` are purer still: each is a string literal by the
  time anything runs, folded from a half of the target's own name
  (see `docs/BACKEND-PARITY.md`).
- **`exit`** and **`isatty`** — see below.

## The judgement calls

**`print` vs `write`.** These are the same operation modulo a newline and they land on
opposite sides of the line, which looks wrong until you look at wasi-http: the proxy
world grants `log` and has no `wasi:cli/stdout`. `log` means *a place to put
diagnostics*, which a proxy-world host can satisfy with a logger; `stdout` means *the
stdout stream*, which it cannot. `write` names the stream. If a target ever wants
unterminated diagnostics, the answer is a `log`-side builtin, not moving `write`.

**`args` is not `env`, and neither is `config`.** argv and envp are adjacent on the
process stack and `_start` captures them together, so folding them into one
capability is tempting. wasi-http is the counterexample again: it has neither, and
its deploy-time configuration arrives through `wasi:config/store` instead — which is
why `config_get` is its own capability, answered by the environment wherever the
target has one. Three capabilities.

**`exit` is core.** It is host-shaped — a hosted process exits through the kernel — and
the case for gating it is real. It is core anyway because *every* target can define
"stop": a freestanding artifact traps, resets, or returns to its embedder. Gating it
would mean a program that cannot terminate, which is not a useful thing to be able to
express. It and `isatty`, below, are the two entries in `coreBuiltins` that are
decisions rather than observations, which is why the table's comment calls out both
as well as here.

**`isatty` is core.** Same shape as `exit`, and the same argument. It is
host-shaped — a hosted process asks the kernel, with a terminal-attribute ioctl on
native and `fd_fdstat_get` on WASI preview 1 — but *every* target can define "is
this fd a terminal", and a target with no terminal answers no. That is a correct
answer, not a stub: a component whose output the embedder captured, and a
freestanding artifact with no fd table at all, genuinely have no terminal.

Gating it would be worse than useless. The whole point of the primitive is that
"stdout is not a terminal" is the *primary* signal a colouriser needs; refuse the
question and the only thing a program can do is assume a terminal, which is
exactly the wrong default the primitive exists to remove (#6387). A capability
that can only ever be answered "no" is not authority — it is a constant.

Note this is why the `std/` partition table below is unchanged by it: `isatty`
adds no reach, so `std/cli` stays on `env` alone.

**`window_size` is NOT, and the pair is the clearest case in this document.**
`isatty` asks whether there is a terminal; `window_size` asks a terminal about
itself. The first has a truthful answer everywhere — "no" — and the second has
none: 0x0 is not "there is no terminal", it is "the terminal is empty", and a
caller laying out columns cannot tell those apart. 80x24 is worse still, a
measurement of a terminal the component cannot see. Neither WASI preview has an
ioctl and wasi:cli's `terminal-output` resource reports no size, so `tty` is
granted by no wasm profile and E066 refuses the call.

The asymmetry is the rule this document is about, stated twice over on one
descriptor: gate the question that has no honest answer, leave core the one
whose honest answer is a constant.

**`access` is on `fsmode`, not `fs`.** `write_file_exec` SETS a permission bit
and `access` READS one — "do the mode bits permit this, for my effective ids"
is the same property from the other side, and a host with files and no
permission model can answer neither. Putting it on `fs` would make the question
askable on a target that has no bits to answer it from, which is the failure
`fsmode` exists to convert into an E066.

**`chmod` is on `fsmode`, and it is the third face of the same property.**
`write_file_exec` sets a permission bit on an entry it is CREATING, `access`
reads the bits on one that exists, and `chmod` writes them on one that exists —
the only builtin that can change the mode of something already there
(`chmod_at` is the same write with a follow flag, and sits with it). A host
with files and no permission model can do none of the three, so they belong
together; putting `chmod` on `fs` would make the write expressible on a target
with nothing to write it into. Neither WASI preview has permission bits at all,
so E066 refuses it there, and the wasm backend emits nothing for it rather than
stubbing something that would report success.

Its two companions in the same set go the other way. **`rename` and
`set_file_times` are plain `fs`**: moving a directory entry and writing a
timestamp need a filesystem and nothing beyond one. A timestamp is not a
permission bit — a host can have no notion of who may read a file and still
know when it was last written — and both previews provide the calls, which is
the observation `fsmode` exists to make about the mode word.

**`umask` is on `fsmode` too, and it is the one that is not a question.**
`access` and `write_file_exec` ask and set the bits on one entry; `umask` sets
the mask EVERY later creation is filtered through, which is the same property
one level up. A host with files and no permission model has no such mask, and
the constant that would stand in for it — 0, "every bit survives" — is the
`geteuid` failure again: an answer that is wrong rather than absent. WASI has
no `umask` in either preview, so E066 refuses it there.

**The five directory and link primitives are plain `fs`, and WASI implements
them.** `create_dir`, `remove_dir`, `create_link`, `create_symlink` and
`read_link` are `path_create_directory`, `path_remove_directory`, `path_link`,
`path_symlink` and `path_readlink` on preview 1, and the matching
`descriptor.*-at` methods on preview 2 — so they are provided there rather than
refused. Two things about that target are true and are worth stating rather
than discovering:

  - **`path_create_directory` carries no mode.** `create_dir`'s `mode`
    argument is accepted and DROPPED on wasm, so the directory gets whatever
    the host chooses. That is why `umask` is refused rather than made a no-op:
    a program that clears the mask to apply a mode verbatim would otherwise
    believe it had.
  - **Every path resolves under the first preopen.** A path that escapes it —
    an absolute one, or one that climbs out with `..` — is `ENOTCAPABLE` where
    a kernel would resolve it. That bound is the whole `fs` family's, not
    these five's, but a `ln` or `mkdir` operand is far likelier to be absolute
    than a `read_file` one.

**`clone_file` is plain `fs` too, and WASI answers it Unsupported.** Neither
preview has a copy-on-write clone, and Unsupported is the answer a kernel gives
for a filesystem that cannot clone, which every caller already has to handle
by copying the bytes. Refusing it with E066 instead would make `cp` unbuildable
for wasm over an option it can honour by falling back.

**`map_file_unchecked` is plain `fs`, and WASI reads the file.** Neither
preview can map a file. The map only changes how the bytes arrive, so the
read gives the same string, and the gate does not refuse the builtin.

**`read_dir_all` is plain `fs` beside `read_dir`, and preview 2 answers it
with less than it was asked for.** Every kernel and preview 1 report `.` and
`..` from a directory read, so dropping them is the filter `read_dir` applies
and `read_dir_all` (#9279) does not. wasi-filesystem's `read-directory` omits
them at the HOST, so a preview-2 module has none to keep and `read_dir_all`
there is `read_dir`'s list — the same shape `stat` takes on an inherited
stdio handle, where the answer is the all-zero record rather than a refusal.
Not classified out for it: the builtin's question is answerable there, just
with a listing that happens to carry no dot entries, and a target-level
refusal would take `read_dir_all` away from every program that only wants the
names. The e2e probe asserts the equivalence rather than skipping the leg, so
a host that started reporting them shows up as a failure.

**`read_dir_ino` is plain `fs` too, and answers 0 where the reader has no
inode.** It is `read_dir` with each entry's `d_ino` (#9317). Preview 1's
dirent carries one — wasmtime's identifier for the file, the same number its
`stat` reports, not the kernel's inode — and preview 2's directory-entry
carries none, so every `ino` there is 0. Zero is the documented "not
supplied" answer rather than a refusal, for the same reason as `read_dir_all`
above: the names are still the whole listing, and a caller that needs the
number falls back to `lstat` for the entries that came back without one.

**`open_dir` is `fsdir`, and the `Dir` methods are ungated** (#9074).
Authority lives on the constructor: a Dir can only come from `open_dir` or
from another Dir, so gating `d.lstat` as well would count one authority
twice. Both WASI previews are descriptor-relative underneath (`path_open`
and `path_filestat_get` take a directory fd), so this is the family that maps
most directly onto them, but neither wasm backend lowers the handle yet; a
refusal is the truthful answer until one does. A program can still call the
methods on a Dir it holds only off wasm (`du` opens one under a
`target_os()` branch the wasm build prunes): the native branch is removed before
instruction selection. If a descriptor-relative directory operation reaches
the wasm emitter, compilation stops with a diagnostic naming the operation.

**`truncate` is plain `fs`, and `mknod` is the one that is not.** Both
create or change an entry, which is why the pair is worth stating
together. A LENGTH is not a permission bit: a host can serve files, have
no mode word at all, and still know how long each one is, and both WASI
previews can set a size through a descriptor — `fd_filestat_set_size` on
preview 1, `descriptor.set-size` on preview 2. Neither has a PATH-based
form of it, which is an implementation detail of the backends rather than
a classification one: the helper opens the entry without CREATE or
TRUNCATE, sets the size, and drops the descriptor.

**`fsnode` is a fourth split off `fs`, and the absence it names is the
kind of the entry rather than anything about it.** `fs` is the files and
the directories. `fsnode` is everything else an entry can be: a FIFO, and
a character or block device node. Neither WASI preview has a call that
creates one — preview 1's `path_open` can only make a regular file and
the component model's `descriptor.open-at` the same — so the question
cannot be asked there.

It is deliberately NOT `fsmode`, even though `mknod`'s argument is a mode
word and a wrong-reason-right-answer was available there. What a wasm
host lacks here is not permission bits; it is the *kind*. And it is not
`fs`, which would make the call expressible on a target that cannot make
the entry — and the nearest stand-in is worse than the `geteuid`-answers-0
failure rather than better: a regular file where a FIFO was asked for
reads back as the wrong KIND from `stat`, so a program that opened it
would block forever on a read that a pipe would have answered.

`internal/pkg/caps` files it under plain `fs`, beside `truncate`: for a
dependency grant the question is only whether filesystem reach should be
visible, and creating an entry is filesystem reach whatever kind it is.

One thing about `mknod` is worth stating rather than discovering, and it
is not a capability matter. The major / minor pair is Fern's own, packed
into the target's `dev_t` by each backend, because the two hosted kernels
disagree about the layout: Linux SPLITS the minor around the major
(minor[7:0], major[11:0], then minor[19:8] from bit 20) and XNU does not
(a 24-bit minor under an 8-bit major). A program that computed the word
itself would be writing a number that means something different on the
other native target. The packing is lossy, and `mknodat` ignores every
bit of `dev` above 31, so a pair too wide for the fields cannot be caught
by the kernel on its own: each backend substitutes an S_IFMT no file type
uses, for which the kernel answers EINVAL.

**`rename` and `set_file_times` are WASI calls too, and one of them has a
range WASI cannot express.** They are `path_rename` and
`path_filestat_set_times` on preview 1 and `descriptor.rename-at` /
`descriptor.set-times-at` on preview 2, so they are provided rather than
refused (#9059). Three things about that target are true and are worth stating
rather than discovering:

  - **WASI timestamps are UNSIGNED nanoseconds** — preview 1's `timestamp` and
    preview 2's `datetime.seconds` alike — so a time before 1970 has no
    representation. `set_file_times` answers `EOVERFLOW` for a negative second
    count on either preview rather than letting the conversion wrap, which
    would write a date six centuries out and report success. The natives take
    the full signed range the kernel does.
  - **A rename cannot cross preopens.** Both operands resolve under the first
    one, and the destination descriptor handed to `rename-at` is that same
    preopen. A kernel's `EXDEV` has no counterpart here; the failure is
    `ENOTCAPABLE` for the operand that left.
  - **`open_reader_with` / `open_writer_with` carry their flags word across
    too**, each bit in the preview's own spelling: create, exclusive and
    directory are preview 1's CREATE, EXCL and DIRECTORY oflags and preview
    2's `create`, `exclusive` and `directory` open-flags; dsync and sync are
    preview 1's DSYNC and SYNC fdflags and preview 2's `data-integrity-sync`
    and `file-integrity-sync` descriptor-flags; nofollow clears preview 1's
    `symlink-follow` lookupflag and preview 2's path-flag of the same name.
    wasmtime (46) refuses either sync flag on an open with ENOTSUP, so on
    that host dsync and sync come back `Other(path, "Operation not
    supported", errno.ENOTSUP)` — the host's own refusal, not a dropped
    bit, and not `Unsupported`, which is the target refusing an operation
    it does not offer. The non-blocking bit is preview 1's NONBLOCK fdflag. Preview 2 has no
    spelling for it and the bit is not read there: its streams do not block
    the way a preview-1 descriptor can, and the FIFO the bit exists for
    cannot be created on either preview (`mknod` is refused, above). The
    three bits neither preview can spell — direct, noatime, noctty — are
    refused as `Unsupported` at the call, never dropped: a caller that asked
    for `O_DIRECTORY` and got a regular file would be worse off than one
    that got the error.
  - **The omit, now and nofollow flags are honoured**, each in the preview's
    own spelling: preview 1 clears an `fstflags` bit or sets its `*_NOW`
    sibling and passes `lookupflags` 0, preview 2 passes the `new-timestamp`
    variant's `no-change` or `now` arm and clears `path-flags`. So `touch -a`
    / `touch -m` / `touch -h` and a plain `touch` are expressible on a
    component, unlike `chmod`.

`chmod` is the third of that set and is refused there, by construction rather
than by a missing case: no wasi profile grants `fsmode`, so E066 names it at
check time and the backend has no case to write.

**`userid` is a capability, where `isatty` is core** — and the pair is the
clearest illustration of where that line runs. Both are host-shaped questions
about the ambient environment, and the argument for `isatty` is that a target
with no terminal can answer "no" CORRECTLY. `geteuid` has no such answer.
Neither WASI preview has a notion of a user at all, so the only constant
available is 0, which claims to be root; and preview 1 reports a file's uid and
gid as 0 for the same reason, so `test -O file` would report that every file is
owned by the caller. A wrong answer presented as a right one is exactly what
the capability system exists to turn into a compile-time refusal. `isatty`'s
"no" is a fact; `geteuid`'s "0" would be a fiction.

Note the second capability system disagrees, and correctly: `internal/pkg/caps`
leaves `geteuid` / `getegid` UNGATED, because the question it asks is different
— not "can this target answer" but "should a dependency be allowed to ask", and
reading the identity the invoker already chose grants no reach.

**`host` sits between the two.** `hostname` is gethostname(2): the kernel's
node name, which only a kernel can supply — so it is gated, not core, and a
freestanding artifact has nothing to ask. But unlike `userid` it HAS an honest
constant where there is no kernel to ask: a WASI component has no node name,
and `""` says exactly that, the way `isatty`'s "no" does. So `wasi-cli` grants
`host` and answers the empty string on both previews, where it refuses
`userid`. `wasi-http` grants neither, for the same reason it grants neither
`args` nor `env`: a proxy component has no process identity at all. It is not
`env`, either — envp is handed to the process by whoever exec'd it, while the
node name is a property of the machine, and the two part company on exactly
the proxy world. `internal/pkg/caps` files it under `env` all the same, since for a
dependency grant the question is only whether reading ambient facts about the
host should be visible, and it should.

**`signal` follows `host`'s shape exactly.** A signal is something a host
DELIVERS to a process, so setting a disposition needs one — gated, not core,
and a freestanding artifact has no process to deliver to. And like `host` it
has an honest answer where there is no host to ask: nothing in either WASI
world can deliver a signal, so ignoring one is a no-op and doing nothing is
the whole truth about it, not a stub standing in for a missing import. So
`wasi-cli` grants `signal` on both previews, and `wasi-http` does not, for the
same reason it has neither `args` nor `env`.

`internal/pkg/caps` disagrees here too, and again correctly: it leaves both
UNGATED, next to `exit`. A disposition reconfigures how THIS process reacts to
something delivered to it — it reaches nothing outside the process and confers
no authority a dependency could escalate through, which is the only question
that side asks.

There is deliberately no handler that runs Fern code. A handler runs as a
second context against non-atomic reference counts, which is the same problem
docs/BARE-METAL-PLAN.md records for interrupt handlers, so installing one is a
memory-model question rather than a capability one. `signal_catch` installs a
handler that sets one byte in a static table and returns, and `signal_taken`
reads and clears that byte in one atomic exchange, at a point the program
chooses — dd's record boundary, for its SIGUSR1 report (#9243).
`signal_catch_interrupting` installs the same handler without SA_RESTART, so
the point can also be a blocking call the signal ends with EINTR, and
`signal_raise` lets the program then die of the signal (#11698). The
dispositions are the rest of what a utility needs: `tee -i` is SIG_IGN on
SIGINT, and its `--output-error` family is SIG_IGN on SIGPIPE so a write to a
vanished reader returns EPIPE instead of killing the process.

**The catch is a runtime answer on wasi-cli, not a refusal.** A catch installs
a disposition, and like `signal_ignore` it has an honest answer in a world
that delivers nothing: `signal_catch` and `signal_catch_interrupting` return
0, `signal_taken` is always false, and `signal_raise` answers ENOTSUP, since
no signal it sends could arrive. That is not a stand-in for a missing
import — a native program whose caught signal never arrives sees exactly the
same — and it is the whole truth about a component, which no signal can reach.
Refusing it would cost the cases that only sometimes want one: `dd` catches
SIGUSR1 on every run and still builds for wasm32-wasi, where the report simply
never comes. `wasi-http` withholds `signal` altogether, so the catches are
refused there with the rest.

**`fsinfo` is a third split off `fs`, and the split is the same one
`fsmode` made.** `fs` is the files: open one, read it, link it, remove
it. `fsinfo` is the volume they sit on — how many blocks it has, how
many are left, and how long a name it will accept. A host can serve
files and have nothing to say about any of that, and both WASI previews
are exactly that host: preview 1's `path_filestat_get` is per-file, the
component model's `wasi:filesystem/types` has no volume interface, and a
preopen is a capability handle rather than a mount, so it carries no
length limit either. Zeros would claim a filesystem with no blocks and
no name length — a measurement nobody took — so E066 refuses it.

Where the limits live differs between the two hosted kernels, and that
is an implementation detail rather than a classification one: Linux's
`statfs(2)` carries `f_namelen` and Linux has no pathconf syscall at all
(PATH_MAX is the kernel's own 4096), while Darwin's `struct statfs` has
no name length and its real `pathconf(2)` answers both limits. Not
constants on Darwin: APFS and HFS+ agree on 255, a mounted FAT or SMB
volume does not, and `pathchk` is the caller that would notice.

`internal/pkg/caps` files it under plain `fs` — for a dependency grant the
question is only whether filesystem reach should be visible, and
measuring a volume is filesystem reach.

**`rlimit` is its own capability, not `proc`.** `proc` is the authority
to HAVE processes — fork one, exec into one, wait for one — and a host
can offer all three while enforcing no ceilings on any of them. What
`rlimit_nofile` needs is the second thing: a kernel keeping a per-process
budget and willing to report it.

Neither WASI preview has one, and this is the case where the absence of
an honest constant is easiest to see. "Unlimited" claims the component
may open descriptors without bound, which no host means; a plausible
1024 claims a measurement nobody took. Both are the `geteuid`-answers-0
failure, so E066 refuses it and `sort --batch-size` simply does not
build for wasm rather than capping itself against a fiction.

The package-capability side leaves it UNGATED, beside `geteuid`: the
ceiling was chosen by whoever exec'd the program, and a dependency that
learns how many descriptors it may open gains no reach it did not have.

**`sched` is its own capability for the same reason, one step further
out.** A host can schedule processes without exposing a knob for how, so
`priority` / `set_priority` need a second thing beyond `proc`: a nice
value, and a kernel willing to move it.

Neither WASI preview has one, and neither stand-in is honest in the same
way `rlimit`'s are not. Answering 0 from `priority` claims the default
nice value was measured; letting `set_priority` succeed claims a change
that did not happen — worse than the read, because a caller that renices
itself and carries on believes it took effect. E066 refuses both, so
`nice` does not build for wasm rather than running a command at a
priority it did not set.

The package-capability side leaves the pair UNGATED, beside the signal
dispositions: reading reports this process's own state, and setting
changes how this process — and, since niceness is inherited across fork
and exec, anything it starts — competes for the CPU. The consequence is
timing, and no v1 capability names timing.

**`process_alive` is `proc`, and the reason it is not `signal` is the
whole point of the pair.** It is `kill(pid, 0)` underneath — a signal
send — so filing it beside `signal_ignore` / `signal_default` looks
natural. But `signal` is GRANTED by wasi-cli, on the argument that a
world which can deliver no signal makes ignoring one an honest no-op.
There is no honest answer here. A component has no process table and no
pids, so "is process 4711 alive" is not a question with a false answer
available — it is a question that cannot be asked, which is exactly what
`proc` already means. Refusing it there is the same judgement `userid`
gets, for the same reason.

Note the package-capability side disagrees about which *dependency*
grant it needs, and correctly: `internal/pkg/caps` files it under
`subprocess`, beside fork / exec / waitpid, because the pid asked about
belongs to someone else — reaching outside this process is reach whether
or not a process is created.

**`reader_from_fd` is `proc`, not `fs`.** The builtin opens nothing. It
reads a descriptor that the parent put in the table of the process before
exec. `AGE_PASSPHRASE_FD` names such a descriptor. That table is part of
the process model, as `pipe` is: `pipe` makes the descriptors that a child
gets.

**`pty_open` and `proc_new_session` are `proc`, not `tty`.** `tty` is a
terminal that the program runs on. A pseudo-terminal is a terminal that
the program makes for a child, and `proc_new_session` makes the session
of that child. A target that cannot fork has no use for the two. The
package-capability side files them under `subprocess` for the same
reason.

A WASI component has no descriptor numbers. Its host gives it streams and
preopened directories as resource handles, and no number names one of
them. Thus E066 refuses the builtin on the two WASI targets. A
freestanding target has no parent and no table, and refuses it too.

`internal/pkg/caps` files it under `fs`, beside `open_reader`. The number
can name any descriptor of the process, not only the one that the parent
gave. That is reach into files, so a dependency needs the grant.

**`sleep_ns` is `now`, like `sleep_ms`, and wasm is where it is most exact.**
Both previews already count in nanoseconds — preview 1's `poll_oneoff`
subscription carries a nanosecond timeout, preview 2's `subscribe-duration`
takes a nanosecond duration — so the wasm helper is `sleep_ms`'s body with the
1e6 multiplier removed rather than a rounding. The target that cannot honour
the full resolution is **Darwin**, which has no nanosleep syscall: the sleep
goes through `select(2)`, whose timeval is microseconds, so the request is
rounded UP to the next microsecond. That is a resolution limit, not a
divergence — the primitive promises only that the pause is NOT SHORTER than
asked, which is also all nanosleep guarantees against an overshoot.

**`clock_set` is `now`, and wasm answers it `Unsupported` at the call** (#9166).
A wasm host has a wall clock — `now_ns` reads it, `clock_resolution` asks its
granularity — and neither preview has a call that sets one. That is the target
having the thing and not the operation, `syncfs`'s shape below rather than a
capability of its own: `clock_set` returns a `Result`, so the refusal reaches
the caller instead of a success that moved nothing, and a program that only
sometimes sets the clock, `date`, still builds there. A freestanding target
has no clock at all, so `now` refuses both at check time. `clock_resolution`
on Darwin is the microsecond: XNU has no clock_getres syscall, and the wall
clock the runtime reads is gettimeofday's.

**`pollfd`, `fsmode` and `cabi` split three builtins off the capability that
otherwise carried them** (#7947). Each is a property of the target, not a gap in a
backend, and the split is what makes the wasm refusal an E066 at check time rather
than an `unknown callee` out of the emitter:

- `timer_fd` hands back a **file descriptor** to poll. Wasm's readiness surface is
  wasi:io/poll pollables — values, not numbers in a per-process table — so the fd is
  what is missing, not the clock. `wasm_timer_pollable` is the same wakeup expressed
  the way wasm can express it, and is `pollable`, which only wasm grants: a native
  has no pollable to hand back, and a stub answering "no timer" would compile a
  wait that never wakes.
- `write_file_exec` needs a **permission bit**. Preview1's `path_open` takes no mode
  argument and the component-model filesystem has no permission bits at all, so a
  host can offer files and still not answer this (#6133). `fs` is the filesystem;
  `fsmode` is the mode word on an entry in it.
- `__c_call0..4` need a **C calling convention**. Wasm reaches an unknown callee
  through a typed table, not System V or AAPCS64. The family is enumerated in
  `gatedBuiltins` rather than matched by prefix, so the table stays the one place the
  classification lives.

The three are enumerated in both hosted profiles and granted by neither wasi
profile nor by `none`. A freestanding target could in principle honour `cabi` — a
calling convention is an ISA property, and nothing about a kernel forbids one — but
`none` grants `mmio` and `atomics` alone, for the device registers a guest library drives and the words that it shares with its firmware. Revisit
it when a freestanding embedder needs a C call.

**A handle method reports only what its target can measure, and `flags()` is
where that bit.** `r.flags()` / `w.flags()` (#9219) answer three bits about how
the handle was OPENED — 1 readable, 2 writable, 4 appending — and stop there.
O_NONBLOCK is the flag a caller reaches for next, and preview 2 has no spelling
for it at all: `descriptor.get-flags` reports read, write and the three sync
bits, so a CLEARED non-blocking bit there would be the `geteuid`-answers-0
failure again — a claim nobody measured. The three that are reported are
answerable on all three targets, though not from the same place: F_GETFL on the
natives, the `fdstat` record's rights and APPEND fdflag on preview 1, and on
preview 2 the handle's own construction plus the Writer box's append flag,
because a descriptor there has no append bit — an appending Writer is one that
was opened `append-via-stream`. That is also the method's limit: on an
INHERITED stdio handle preview 2 can report what the handle is, not what the
parent opened, the same boundary that makes `stat` answer the all-zero record
there. No capability gates it, for the reason no handle method does: the
Reader or Writer had to be obtained first, and `open_*` is where the
filesystem capability is spent.

**`isatty` on a handle is the free `isatty` with a different subject**, and it
is classified the same way: ungated on every target, boolean rather than a
Result, and false where there is nothing that could be a terminal. `r.isatty()`
/ `w.isatty()` (#9229) exist because `isatty(fd)` takes a descriptor NUMBER and
a handle from `open_*` surrenders none — so only fds 0, 1 and 2 could be asked,
which is exactly the subject a program that opened a name does not have. On the
natives and preview 1 the answer comes from the same place the free form's
does (a terminal-attribute ioctl; `fd_fdstat_get`'s filetype on preview 1); on
preview 2 it is the same constant no the free form gives, because a component
has no fd table to interrogate. "Not a terminal" is the truthful answer on a
target with no terminals, which is why neither form needs a capability and
neither is refused by E066 — unlike `window_size`, where there is no truthful
width for a terminal that does not exist.

**`write_some` reports what one write moved**, and every target can answer
that much. `w.write_some(s)` (#9231) is one `write(2)` and the count it
returned, where `w.write(s)` is the same call in a loop and can only say
whether the whole string landed — a failure there has already forgotten how
much of it did, which is the fact GNU `shred` prints. Preview 1 answers from
`fd_write`'s own `nwritten`. Preview 2 has no partial answer to relay:
`blocking-write-and-flush` takes the chunk it is handed or fails, so
`write_some` there writes at most 4096 bytes — the bound the looping helper
beside it already chunks at — and reports that length, which keeps a caller
that loops on the count making the same progress it would on a kernel. Zero
is a real answer on all three rather than an error, so a caller that treats
it as progress spins on every target equally.

**`dup_onto` is a handle method that no wasm world can perform**, and the
answer is the refusal at the CALL rather than E066. `r.dup_onto(fd)` /
`w.dup_onto(fd)` is dup3(own_fd, fd, 0) — the handle becomes reachable as that
number too and whatever the number named is closed — which is the whole of
what GNU `nohup` does, and the caller a shell would be. It is ungated for the
reason no handle method is: the Reader or Writer had to be obtained first.

Neither preview can do it, so both answer `Unsupported`, which is `syncfs`'s
shape and not `sync`'s: the method has an error channel, so a caller is TOLD
the descriptor did not move, where a whole-machine flush returning nothing has
nowhere to put a refusal and needs the compile-time gate instead. Preview 1's
`fd_renumber` looks like the lowering and is not — it closes the source, so it
MOVES a descriptor where this duplicates one, and the handle the caller still
holds would be left dangling with a drop that closes a number it no longer
owns. Preview 2 has no numbered table to renumber at all.

**`set_nonblocking` has the same shape.** `w.set_nonblocking(on)` sets or
clears `O_NONBLOCK` on the descriptor of the Writer with fcntl. A full pipe then
makes `write_some` return an error, and the writer does not wait. No wasm world
has a descriptor flag to change, so both previews return `Unsupported` from the
call. The method has no compile-time gate.

**`splice_to` is the same shape, refused at the call wherever the kernel
cannot move the bytes itself.** `r.splice_to(w, max)` is splice(2) on Linux,
through a pipe the runtime keeps when neither handle is one. XNU has no
splice, neither WASI preview has anything like it, and the interpreter's
stdio need not be a descriptor, so all of them answer `Unsupported`. The
answer carries a promise the caller builds on: nothing was taken from the
reader, so reading and writing from the same offset finishes the copy. A
target that cannot splice is therefore slower but not wrong, which is why the
method is ungated rather than a capability. `r.copy_range_to(w, max)` is copy_file_range(2)
on Linux under the same contract, and `Unsupported` on Darwin, WASI and in the
interpreter. So is `w.splice_forever(block)`, vmsplice(2) of one block into a
pipe until the writer fails, as GNU 9.12's `yes` does; `Unsupported` there
promises nothing reached the writer, so the caller writes the block itself.

**`termios_get` / `termios_set` surrender the KERNEL's words**, which is the
one place here that does not invent Fern's own numbering, and `stty -g` is
why: it prints the four flag words and the control characters in hex and its
restore form reads them back, so a normalised bit set could not reproduce the
output (#9356). The flag constants are therefore the target's, and a caller
that names one branches on `target_os()` the way GNU's stty gets them from the
C headers.

`set_window_size` is `window_size`'s other half and sits under the same
capability for a shorter reason: a target with no terminal has nothing to
resize, and a set that "succeeded" would claim a change nothing made (#9360).
It is a read-modify-write inside the runtime, because `struct winsize` carries
a pixel pair beside the two cell counts that nothing surrenders to a caller —
so nothing but the runtime can put it back.

`set_extproc(fd, on)` is XNU's TIOCEXT, the one way to change EXTPROC there:
TIOCSETA treats that bit as read only. Linux sets it through the termios
words and has no such ioctl, so it answers ENOTTY, as its terminals do.

**All five have HANDLE forms, and the `tty` gate does not reach them.**
`r.window_size()`, `r.set_window_size(rows, cols)`, `r.termios_get()`,
`r.termios_set(when, words)` and `r.set_extproc(on)` exist because a Reader surrenders no descriptor
number, so `stty -F DEVICE` could otherwise configure fds 0, 1 and 2 and
nothing it opened itself (#9363). Each carries an `IoError`, so its refusal
arrives as `Unsupported` AT THE CALL — `syncfs`'s shape rather than
`window_size`'s — and that is the only shape available: the call reaches
`internal/pkg/platforms` already rewritten to `__method_Reader_termios_get(r)`,
and `scanGatedCalls` inspects plain identifiers. Do not read the capability
row above as covering the method forms; it covers the free ones.

Gated on `tty` beside `window_size`, and refused on both wasm worlds for the
same reason: there is no truthful answer to what the settings of a terminal
that cannot exist are. Preview 1's `fd_fdstat_get` reports a filetype and
nothing about line discipline, and the component model has no terminal
interface at all. That makes it E066 rather than an `Unsupported` at the call
— `syncfs`'s shape is for a target that HAS the thing and cannot do the
operation, where this is a target with no terminal at all.

**Allocation is core, but it is not free.** `map_new` compiles the same everywhere; what
differs is where the heap came from. That difference is #6511's problem, not the
classification's. Keeping it out of the capability vocabulary is deliberate — otherwise
every target would grant `alloc` and the capability would carry no information.

## The target

`-target arm64-freestanding` / `-target x86-64-freestanding` grant no capability (#6509).
The compiler writes assembly for them:

```
fern -target arm64-freestanding -export add,total -emit asm -o lib.s lib.fern STDLIB
```

The compiler has no object writer, so the embedder assembles the output with its own
toolchain and links it. With no `-o`, the assembly goes to stdout, as for the hosted
native targets. `-o` with no `-emit asm` stops with `-target T writes assembly only;
pass -emit asm`, because there is no binary to write. `-run` stops because the target
has no host. The playground builds the same assembly, with `main` as its export.

The artifact has no `_start`. Each function in `-export` (default `main`) is a global
symbol with its own name, over the C-ABI export entry that `-shared` also uses
(`freestanding_exports` in `compiler/fern.fern`). The entry does not take the busy lock,
because only one context calls a freestanding artifact. The embedder calls
`__fern_heap_init` before the first export that allocates (see below).

A parameter or a result of an export is a `bool`, an integer, a `usize`, an `f32`, an
`f64`, or a struct that derives `ffi.CLayout`. The entry reads such a struct as the C convention of
the target passes it. The compiler refuses an export with a parameter or a result of a
different type (`entry_refusal` in `compiler/cabi.fern`).

The capability gate keeps the hosted runtime out of the artifact. As a second check, the
backend refuses a freestanding build whose output contains a syscall, and names the
syscall (`hostless_syscall_refusal` in `compiler/asmcore.fern`). A runtime switch such
as `FERN_SANITIZE` or `FERN_LEAKCHECK` writes a report, so it causes this refusal.
`internal/testing/e2ecompiler/self_host_freestanding_test.go` links the output of each
ISA into a C embedder with no libc, runs it, and checks the two trap paths below.

Two consequences worth knowing:

- **`-check` only enforces when you pass `-target` explicitly.** The flag defaults to
  `arm64-linux`, so threading it unconditionally would silently start enforcing that
  capability set against every `fern -check` — refusing `sysctl`, which only Darwin
  grants. A bare `fern -check` still means "does this type-check".
- **`log` is not universal.** `TestNoTargetMissesLogCapability` exempts the
  freestanding environment, which has no host to log to. A board module can supply
  it (see "A board supplies a capability" below).

## The entry shape

`HandlerKinds` is empty because a freestanding artifact is not entered at `main`. What
replaces it is `Descriptor.Entry`, an `EntryShape` on the environment (#6510):

| shape | who transfers control | the backend emits |
| --- | --- | --- |
| `EntryProcess` | a kernel / dyld, with a populated process stack | `_start` (`_main` on Mach-O) + the argc/argv/envp capture |
| `EntryExports` | nobody; the embedder calls exported symbols | neither |
| `EntryReset` | a boot loader or a VMM, with no stack pointer | a reset `_start` that sets the stack, clears .bss, seeds the heap and calls `main` (`arm64-kernel`, `x86-64-kernel`) |

Freestanding is `EntryExports`. The compiler reads the shape through
`platforms.entry_shape`, and its backends through `asmcore.process_entry`.
**`EntryReset` exists so the kernel posture is a second value rather than a rewrite** of everything keyed on "freestanding means exported
symbols" — Fern targets both postures (`docs/BARE-METAL-PLAN.md`). The zero value
resolves to `EntryProcess` via `OrDefault`, so a descriptor that does not set `Entry`
keeps the hosted behaviour.

### Where a hostless panic goes: to the board, and then it traps

Capability gating removes most of the hosted runtime for free: a freestanding program
*cannot call* `read_file` / `tcp_*` / `print` / the clocks, so nothing reaches their
runtime helpers and their syscalls are never emitted. (A board can supply `log`, and
then `print` writes to the board's provider. See "A board supplies a capability" below.) Three pieces do not fall out that
way, because nothing in the program has to name them:

- **`__fern_report`**, the abort reporter, emitted for every program — it writes the
  cause to stderr and `exit_group`s.
- **`exit`**, which lowers inline to the exit syscall, because `exit` is core (above)
  and so must exist everywhere.
- **`__fern_alloc`'s lazy `mmap`**, because essentially every program allocates.

On an entry shape other than `EntryProcess` all three become a trap — `ud2` on x86-64,
`brk #1` on arm64 — rather than a syscall. A board can supply the two halves of a
report (below). Then `__fern_report` passes its message to the `log` provider and its
status to the `exit` provider, and it traps after them. Without a provider, it only
traps. An abort in a provider also only traps, so a report calls each provider at most
one time. The backtrace code is not emitted. A dynamic dispatch with no matching arm
traps with no report.

A branch to `__fern_halt` follows each trap, and `__fern_halt` is a trap in
`__fern_report`. A board can step over a faulting instruction to resume
after a fault. At a trap, that step thus reaches a trap again, and not the code
after the stop.

A board can give `exit` a body with an `exit` provider (below). Then `exit(code)` calls
the provider before the trap, and a kernel's reset entry calls it with the result of
`main`. A `FERN_LEAKCHECK` build prints its census first, through the `log` provider,
so the census of a kernel image reads as it does on a host.

### The heap is handed in, not acquired

A hostless target cannot `mmap` a region, and with no MMU may have no address space to
reserve one in. So the heap becomes the embedder's (#6511): off the process path the
backend exports

```
__fern_heap_init(base, len)     // rdi/rsi on System V, x0/x1 on AAPCS64
```

which puts the raw-free bitmap at `base` and seeds `__fern_heap_ptr` (cursor),
`__fern_heap_base` (high-water reference) and `__fern_heap_end` (`base + len`) over the
rest. The bitmap takes 1/64 of `len` when the program calls `__alloc`, and nothing
otherwise (`docs/security/ALLOCATOR-AUDIT.md`). **Only the seeding moves.** The 16-byte rounding, the
RC header and the two-tier segregated freelist all work against a region regardless of
where it came from — `docs/ARENA-DECISION.md` is why there is exactly one cursor pair to
reseed. Hosted targets keep the lazy `mmap` and do *not* get this symbol; one allocator
with two ways to seed its cursor is two sources of truth.

The contract is that the embedder calls it once before anything that allocates, with a
16-byte aligned base. A program that never allocates still exports the symbol, as a
function that only returns.

**The seed of the maps.** A hosted program takes the seed of its hash tables from the
entropy of the kernel. With no host, the seed is the 32-bit word `__fern_map_seed`. The
embedder can write a value that is not zero there before the first map. Without one, each
program has the same seed. Then a person who can choose the keys can make them collide, and
the map becomes slow. Thus an embedder whose maps take keys from outside must set the word.

**Two defined failure modes, both a trap:**

- **Allocating before `__fern_heap_init`.** `__fern_heap_ptr` is still zero, which is the
  unseeded sentinel, so `__fern_alloc` stops instead of bumping a null cursor. (A region
  based at address 0 is therefore not expressible — not a real heap on any target.)
- **Exhausting the region.** The existing `.Lalloc_oom` bounds check already routes to
  `__fern_report`, which off the process path is the report above. So exhaustion is the
  same "stop" as every other hostless abort.

### A board supplies a capability

The descriptor of a freestanding target grants no capability. A board can supply some,
for example `log` through a UART (#14251). A **provider** is a function that implements a
capability. The `@provide` attribute marks it, in a module that the program imports:

```
@provide("log")
pub function uart_write(data: usize, len: i32): () {
  // Write len bytes, starting at data, to the device.
}
```

The program names its board with an import, as a TamaGo program does. The rule:

- **The E066 gate grants each capability that a provider implements**, in addition to
  the descriptor set (`platforms.provided` in `compiler/platforms.fern`,
  `platforms.Provided` in Go).
- **`log` and `exit` take providers.** A `log` provider has the signature
  `(data: usize, len: i32): ()`. It gets an address and a length, not a string, so
  the call changes no reference count. An `exit` provider has the signature
  `(code: i32): ()`. It ends the run of the machine: a qemu-virt board calls PSCI
  `SYSTEM_OFF`, and a qemu microvm board writes the `isa-debug-exit` port.
- **E101** refuses a capability that takes no provider, a provider with a different
  signature, and two providers of one capability.
- **The target's own implementation wins.** On a target that grants the capability, the
  provider is an ordinary function. One board module can thus also compile for a hosted
  test. `exit` is core, so its rule is the entry shape: a process exits through its
  kernel, and the `exit` provider serves a target whose entry is not a process
  (`platforms.provider_used`, `platforms.ProviderUsed`).

On a target that does not grant `log`, the backend writes `__fern_print_str` and
`__fern_eprint_str` as short stubs. Each stub passes the bytes and the length of the
string to the provider (`emit_log_write` in each native backend). The provider is an
entry of the build, as an `-export` function is, so the tree-shake keeps it
(`provider_entries` in `compiler/fern.fern`). The output thus has no syscall.
`internal/testing/e2ecompiler/self_host_provider_test.go` links a board with a UART at a
fixed address into a C embedder, and checks the bytes that `print` and `eprint` write.

`__fern_report` gives an abort to the same provider. The provider must not allocate,
because the abort can come from a full heap.

## The `std/` partition

The same line, at module scope (#6512). `platforms.Reach(prog)` returns the host
capabilities a program can reach, each with an example builtin — the target-independent
half of `Enforce`, sharing its scan. Applied per module, that makes "can I use this
without a host?" a **derived** property: a module whose reach is empty is core-safe.

`stdlibModuleReach` in `std_partition_test.go` is the resulting table, and
`TestStdPartitionIsDerivedNotAsserted` recomputes it from source on every run. Nothing in
it is a judgement call. It is checked in only so a module *acquiring* a host dependency
is a visible diff rather than a surprise at someone's first freestanding build; the test
fails if a module cannot be loaded, is missing from the table, or has drifted. A second
test independently runs the core-safe modules through `Enforce` against `freestanding`,
so the partition means what the compiler enforces rather than only agreeing with it by
construction.

The table classifies every module under `std/` and `core/`, nested modules included.
Today: **318 of 469 `std/` modules are core-safe.** All 12 `core/` modules are core-safe,
and `TestCoreModulesHaveNoHostReach` keeps them so. Two results worth knowing:

- **`std/test` reaches `env`, `fs`, `log` and `now`.** The HTTP assertions are in
  `std/http/testing`, which reaches the host capabilities of `std/http`. A freestanding
  target has none of the four, so it cannot run the in-language test runner.
  Do not treat "core-safe" and "testable in-language" as the same set.
- **`std/jni` is hosted on `cabi` alone.** It touches no OS surface at all; what it
  needs is a calling convention to hand a JNIEnv method pointer to.

The self-host derives the same partition from its own scan (`platforms.reach`, driven by
`compiler/drivers/platforms_reach_run.fern`), and
`TestSelfHostStdPartitionAgreesWithNative` requires the two derivations to match module
for module. That is the differential the partition most needs: the compiler and the
oracle disagreeing here means they disagree about what runs on a machine with no host, and
nearly 500 real stdlib modules exercise the capability scan far harder than the
hand-written cases do.

Note what is deliberately *not* here: importing a hosted module is not an error. E066 is
enforced post-tree-shake, so a program may import `std/io` and use only its core-safe
parts. The partition answers a question; it does not add a gate.

## Adding a builtin

Classify it in `internal/pkg/platforms/enforce.go`: a capability in `gatedBuiltins`, or
`true` in `coreBuiltins`. `TestClassificationCoversCheckerRegistry` fails if you do
neither, and fails if you do both.

If it needs a **new** capability, add the name to every descriptor that provides it in
`internal/pkg/platforms/platforms.go`. `TestGatedCapabilitiesResolvable` fails if a gate
names a capability no descriptor grants, which is the typo that would otherwise make a
builtin unreachable everywhere.

The self-host compiler carries its own copy of the classification —
`compiler/platforms.fern` (#6633), since it cannot import Go — so a new
builtin has to be classified there too. `TestSelfHostGatedBuiltinsMatch` /
`TestSelfHostCoreBuiltinsMatch` in `internal/pkg/platforms` read that file as data and fail
on any entry the two tables disagree about, which is the only way the drift shows up:
neither side can see the other's table, and the symptom is a program the compiler
builds and the oracle refuses, or the reverse. The `std/` partition differential above is the second line — it
catches a classification the two tables agree on but the two *scans* apply differently.

The capability profiles are compared too (`TestSelfHostCapabilityProfilesMatch`), in
order and with no exceptions, and `TestSelfHostListingMatches` pins the descriptions and
handler kinds, so `fern -targets` prints the same listing from both binaries. A
capability is a property of the target, never of one compiler's codegen: an entry that
encodes "my backend can't do this yet" reads as a target property forever after.

Note the **second, independent** capability system: `internal/pkg/caps` governs what a
*package* may reach (`net`, `fs`, `env`, `random`, `subprocess`, `time`, `privileged`, `mmio`) for dependency
grants, documented in `docs/PACKAGE-CAPABILITIES-BRIEF.md`. It has its own completeness
tests and its own vocabulary — `print` is ungated there on purpose, because stdio is a
channel the invoker already handed the process rather than ambient authority a
dependency escalates through. A new builtin generally needs classifying in **both**.
