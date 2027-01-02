# The sanitizer build (`-sanitize` / `FERN_SANITIZE=1`)

Status: [reference] the `-sanitize` / `FERN_SANITIZE=1` build as it works today.

Fern's heap memory-safety detectors used to be three separately-named
environment variables. Each was sound; together they were unusable, because
using one meant already knowing which bug you had. `-sanitize` is the single
opt-in surface over all of them — the thing you reach for *before* you know.

```sh
fern -target x86-64-linux -sanitize -g -o prog prog.fern && ./prog
# or, for a driver you don't invoke directly:
FERN_SANITIZE=1 go test ./internal/testing/e2e/ -run TestWhatever
```

Both spellings do the same thing. The flag is read at **compile** time — it
changes the code the backend emits — so it goes on the build, not on the run.

## What it turns on

| Check | Fires when | Output |
| --- | --- | --- |
| rc over-release (double free) | a `dec` sees a refcount already `<= 0` | `fern-sanitizer: rc over-release (double free)` + backtrace, exit 124 |
| use-after-free | an `inc`/`dec` touches a quarantined block | `fern-sanitizer: use-after-free (touched a quarantined block)` + backtrace, exit 124 |
| heap-buffer-overflow | a release finds that the redzone after a block was written | `fern-sanitizer: heap-buffer-overflow (a block was written past its end)` + backtrace, exit 124 |
| heap-buffer-overflow, between two blocks | a release, an allocation or the census finds that the link record after a redzone was written | `fern-sanitizer: heap-buffer-overflow (the words between two blocks were written)` + backtrace, exit 124 |
| raw read after free | a raw load, a vector load, an atomic load or a read of an array element reads a word of a block in the quarantine | `fern-sanitizer: use-after-free (a released block was read)` + backtrace, exit 124 |
| raw write after free | a raw store, a vector store, a write of an array element or an atomic store, add or compare-and-swap writes a word of a block in the quarantine | `fern-sanitizer: write-after-free (a quarantined block was written)` + backtrace, exit 124 |
| uninitialized read | a raw load, a vector load, an atomic load or a read of an array element reads a word of a block from `__alloc` or `__alloc_u8_uninit` that no write reached, or a copy of such a word | `fern-sanitizer: uninitialized read (a raw block was read before it was written)` + backtrace, exit 124 |
| misaligned atomic | an `__atomic_*` builtin gets an address that is not a multiple of 8 | `fern-sanitizer: misaligned atomic (an atomic access of an address that is not a multiple of 8)` + backtrace, exit 124 |
| second context | a context that does not own the heap allocates or releases a block | `fern-sanitizer: second context (a thread or stack that does not own the heap used it)` + backtrace, exit 124 |
| leak census | `main` returns with live bytes outstanding | `leakcheck: …` summary + `fern-sanitizer: leak <K> bytes in <N> blocks`, then one line for each shape that leaked |

A run that the `exit()` builtin ends prints the census, marked ` from=exit`,
but no leak verdict. The frames above the call are never unwound, so the
program cannot free what they hold.

Only the atomics have an alignment check. An ordinary `__load_*` or
`__store_*` is valid at any address on each hosted target, so a misaligned
one gets no report (`TestSelfHostSanitizeAcceptsMisalignedRawAccess`).

**A clean run prints no `fern-sanitizer:` line at all.** That is the whole
pass condition — you do not have to read the census numbers to know whether
the program was clean. Exit code and stdout are untouched on a clean run, so
a sanitized binary drops into an existing harness unchanged.

The two fatal checks route through `__fern_report`, the same abort path the
bounds and arena checks use, so each names its cause on stderr and prints the
frame-pointer backtrace under it. Build with `-g` and the addresses resolve to
functions and lines through `addr2line`. The first frame of a report about a
raw access, a misaligned atomic or a raw release is the access itself
(`TestSelfHostSanitizeReportNamesTheLine`). Under gdb, `break __fern_report` stops
with the offending frame still on the stack — the old bare-`ud2` recipe's
answer, without needing gdb to get it. (`-backtrace=false` suppresses the walk
for size-critical builds — see `ARRAY-BOUNDS.md`. Turning it off under
`-sanitize` leaves each finding named but unlocated, which is the opposite of
what this mode is for.)

**Integers need none of this.** They are total and never-trap by policy
(`INTEGER-SEMANTICS.md`), so unlike C there is no integer UB to sanitize. The
surface is purely the heap/rc correctness that Perceus's manual `inc`/`dec`
makes possible to get wrong.

## One context per heap

Reference counts and the free lists are not atomic. The runtime is sound only
when one context at a time runs Fern code against a heap (`RC-DESIGN.md`
section 2.1). The checker and the boundaries in that section hold the rule.
The second-context check makes a violation of the rule a finding. Without it,
a violation corrupts a count with no error.

The check runs in the census of each allocation and each release, and at
each count operation beside its poison check (`san_owner_guard`). The owner
of the heap depends on the image:

- **An executable** owns the stack mapping that `_start` makes. The check
  accepts stack pointers from the first writable byte above the guard through
  the initial stack pointer recorded in `__fern_stack_top`. A thread that a raw
  `clone` makes, or a handler on the signal stack, runs on another stack.
- **A shared object** owns the thread that holds the turn on `__fern_busy`.
  `__fern_busy_take` stores the thread pointer in `__fern_san_owner` when it
  gets the turn. The check compares the thread pointer with that word. The
  thread pointer is `%fs:0` on x86-64 and `tpidr_el0` on arm64.

A program cannot make a second context without the runtime floor. User code
has no raw syscall. It gives a Fern function to C only through a locked
export. Thus the check guards the runtime and its boundaries.

The tests use the runtime CLI (`drivers/runtime_run.fern`) to make a thread
with a raw `clone`. The thread allocates in
`TestX86_64SanitizeSecondContextReported`,
`TestArm64SanitizeSecondContextReported` and
`TestSharedLibSanitizeStrayThread`. It only adds to a count in
`TestSanitizeSecondContextThatOnlyCounts`. The sanitized legs of
`TestSharedLibBusyLock` hold the other side: threads that take turns make no
finding.

A kernel image and a freestanding library have no check. Their entry does
not make the stack mapping, and they have no busy lock. On a kernel image the
second context is an interrupt handler. The checker keeps a handler to `@norc`
code (`E102`), which touches no box, and the fatal reports of `-sanitize`
need a host to exit through. Thus a kernel image has neither the check nor a
way to report it.

## What it does NOT turn on

`FERN_DEBUG_RC_TRACE=1` — one stderr line per heap event — stays separate. It is a
tool you point at a reduced repro after the sanitizer has told you there is
something to look for, not something a standing mode can afford. Compose them
by hand when you want both.

The compiler also accepts the earlier spelling `FERN_RC_FREE_DEBUG` when
`FERN_DEBUG_RC_FREE` is unset.

The individual flags (`FERN_LEAKCHECK`, `FERN_DEBUG_RC_FREE`) still work on
their own for exactly that kind of narrow probe, and compose with `-sanitize` —
the fold-down only ever turns checks on. Each is on or off by the rule in
"Environment variables" in `site/src/content/docs/reference/tooling.md`, so
`FERN_SANITIZE=0` builds without the detectors.

## Cost

Real, and the reason this is opt-in:

- **A released block waits in a quarantine.** The quarantine is what makes
  use-after-free detectable — a recycled block would overwrite its own
  poison — so a release accounts the block and queues it instead of pushing
  it onto a freelist. The queue holds 64 MiB of released blocks, or the
  budget `-quarantine SIZE` gives (`0` for no bound). Past the budget, a
  release evicts the oldest block after a check of its poison and of its
  payload, which the release fills with poison. A block written after its
  release reports
  `fern-sanitizer: write-after-free` with exit 124. A loop that churns 200
  rows through one recycled block instead bumps 200 blocks' worth of arena,
  up to the budget. `TestSelfHostSanitizeQuarantineGrowth` pins the growth,
  144 bytes per release of a 64-byte array with its redzone and its link record, and `docs/security/QUARANTINE.md`
  records the policy.
- Every `inc`/`dec` takes the out-of-line helper (the inline rc fast path is
  bypassed, since it is the helper that carries the poison check).
- **Each block carries a redzone.** `__fern_alloc` takes the size class of
  the request and two words more. It fills the two words after the end of the
  class with the poison pattern. Above 256 words a class is larger than its
  request, and the words of the class past the request get the pattern too.
  The release finds the class again from the size it frees, in
  `__fern_quar_push`, and reads the words past that size. A word that lost the
  pattern reports `fern-sanitizer: heap-buffer-overflow` with exit 124
  (`TestSanitizeTypedBoxOverflowReported`, and the `redzone` cases of
  `TestSelfHostQuarantinePolicy`).
- **Each block carries a link record after its redzone.** The record links
  the block into the list of live blocks. It has five words on the native
  targets and 16 bytes on wasm. One of them is a check word: the words of the
  record xor to the poison word. The words before the start of a block are
  the record of the block before it. Thus a write before the start of a block
  breaks the check. Three events make the check: the release of the block
  that owns the record, the next allocation when that block is the newest,
  and the census at exit. A record that fails reports
  `fern-sanitizer: heap-buffer-overflow (the words between two blocks were written)`
  with exit 124 (the `before-the-start` case of
  `TestSelfHostQuarantinePolicy`, and `TestWasmSanitizeReportsWriteBeforeBlock`).
- **The size at the release decides the redzone.** A string grows in place
  up to the end of its class, and its size grows with it. Perceus reuse takes
  only a box of the same size. Thus the words past the size at the release
  still hold the pattern. The leak census counts the request alone.
- **A shadow map marks the words of each released block** (x86-64 and arm64).
  It has one byte for each word of the arena and is the last part of the arena
  mapping: 2 GiB of address space for the default arena of 16 GiB. The kernel
  backs a page of the map only when a release writes into it. A release into
  the quarantine sets the bytes of its block, and an eviction clears them. Each
  raw load calls `__fern_san_rd` first, which reads the byte of its address. A
  set byte reports `fern-sanitizer: use-after-free (a released block was read)`
  with exit 124 (the `read-after-free` case of `TestSelfHostQuarantinePolicy`).
  Each raw store calls `__fern_san_wr` first. A set byte reports
  `fern-sanitizer: write-after-free (a quarantined block was written)` at the
  store (the `write-after-free-at-the-store` case). A read and a write of an
  array element make the same two checks after the bounds check. A vector access
  of an array makes the check of a vector access. A release overwrites the
  length of the array. An index that is out of range thus first checks that the
  array is not released. An access after the release of the array reports a use
  after free, not an index out of range (the `element-after-free` case, and
  `TestWasmSanitizeReportsElementAfterFree`). An index in range makes only the
  check of the element. The index of a string has no check. A `__memcpy` or a
  `__memset` first checks each word of its destination in the same way, and a
  `__memcpy` checks each word of its source with the read check (the
  `bulk-after-free` case). Each `__atomic_*` builtin checks its word on
  x86-64 and arm64: the acquire load with the read check, and the other three
  with the write check (the `atomic-after-free` case). A write by the
  kernel is found at the eviction or at exit. A read
  or a write of a block that the quarantine evicted is not found.
- **A fresh raw block holds the poison pattern, and a read of it reports.**
  `__alloc(n)` fills the `n` bytes rounded to 8, and marks their words fresh in
  the shadow map. A raw store, a vector store, an atomic write, a `__memset` or
  a `__memcpy` into a word ends its fresh state. A load of a fresh word that
  still holds the pattern reports `fern-sanitizer: uninitialized read`
  (the `uninitialized-read` case of `TestSelfHostQuarantinePolicy`). A word that
  the kernel or C code wrote has lost the pattern, so it makes no report. The
  unit is the word: a write of one byte makes the 8 bytes written. A `__memcpy`
  makes no report itself. Before the copy, `__fern_san_copy` makes each whole
  word of the destination fresh when its source word is fresh and still holds
  the pattern. The destination of a part of a word counts as written. A copy that
  moves its bytes by a distance that is not a multiple of 4 loses the pattern, so
  its destination makes no report.
  `__alloc_u8_uninit(n)` fills its elements with the pattern and marks their
  words fresh, as `__alloc` does. The routines of the runtime that read an array,
  such as a write to a file, do not make the check. The pattern is `0x7EEDFACE7EEDFACE` on each run
  (`TestSanitizeFillsFreshRawBlocks`).

With the flag **off**, none of this exists: every check is unemitted and the
asm is byte-identical to a build from a compiler that never had the feature.
`TestSelfHostSanitizeOffEmitsNoSymbolsX86_64` and `TestSelfHostOverReleaseReportArm64`
pin the cheap proxy for that.

Wasm pays the same: its quarantine, its poison checks, its redzone, its fill
and its census.

## Target coverage

| Target | leak census | rc over-release, use-after-free, write-after-free, overflow | misaligned atomic | second context |
| --- | --- | --- | --- | --- |
| x86-64-linux | ✅ | ✅ | ✅ | ✅ |
| arm64-linux | ✅ | ✅ | ✅ | ✅ |
| arm64-darwin | ✅ | ✅ | ✅ | ✅ |
| x86-64-android, arm64-android | ✅ | ✅ | ✅ | ✅ |
| wasm32-wasi | ✅ | ✅ | — | — |
| wasm32-wasi-http | no exit, so no census | ✅ | — | — |
| x86-64-kernel, arm64-kernel | refused | refused | refused | refused |
| x86-64-freestanding, arm64-freestanding | refused | refused | refused | refused |

Each target emits the **same** message text and the same exit status. A
`fern-sanitizer:` line does not tell you which target made the binary, so
"build it with `-sanitize`" means one thing everywhere.

The Linux targets are pinned end to end by the pairs in
`internal/testing/e2e/sanitizer_test.go` (`TestX86_64Sanitize*` and
`TestArm64Sanitize*`). The same use-after-free program (`__rc_dec` on an
array, then `__fern_rc_inc` on its address) reports with exit 124 and a
backtrace on both, and the same clean program is silent with the same census.
A double `__rc_dec` reports **use-after-free**, not over-release: the first
`__rc_dec` frees and poisons the block, so the second touches the poison.

`TestArm64DarwinSanitize` (the macos lane) builds the same probes for
`arm64-darwin` and runs them on Apple Silicon. It also runs each atomic at an
address 4 bytes past a word, and an aligned control. The Android targets share
the Linux runtime, and no test runs a sanitized Android program. Each hosted
target emits the second-context check, but only the Linux tests run it, because
the probe makes its thread with a raw Linux `clone`.

The compiler takes `-sanitize` at compile time, and reads `FERN_SANITIZE=1`
in the compiler process, not in the program it makes:

```sh
bin/fern -sanitize -target x86-64-linux -o prog prog.fern
```

The compiler itself is the long-running, allocation-heavy program that the
mode is for.
The `sanitized-compiler` job of `nightly-fuzz.yml` builds the compiler with
`-sanitize`, and that compiler compiles itself with two workers.
`TestSelfHostSanitizedCompilerCompilesItself` fails when it reports, leaks, or
gives an image that differs from the image of the plain compiler.

## A kernel image: the census through the board

A target without a host has no stderr and no exit syscall. Thus the compiler
refuses a `-sanitize` or `FERN_SANITIZE=1` build of a kernel image or a
freestanding library. The refusal names the syscall that the report needs:

```
fern: -target arm64-kernel has no host, but this build needs syscall 64. A switch that writes a report, such as -sanitize, FERN_SANITIZE or FERN_LEAKCHECK, needs a host
```

`FERN_LEAKCHECK=1` has one exception. A kernel image whose board supplies a
`log` provider prints the census through the provider. Its reset entry prints
the census after `main` returns, before the `exit` provider stops the machine
(`docs/FREESTANDING-CORE.md`, "A board supplies a capability").
`TestSelfHostKernelTicksOnQemu` and `TestSelfHostKernelX86TicksOnQemu` read a
balanced census off the serial console. The fatal checks of `-sanitize` have
no such exception, because their abort path is a syscall.
`TestSelfHostFreestandingRefusesHostedRuntime` pins the refusals.

## wasm: the census, the quarantine and the redzone

The wasm backend carries the **leak census** and the **fill of fresh raw
blocks**. It also makes the **rc over-release**, **use-after-free**, **raw
read after free**, **write-after-free** and **heap-buffer-overflow** reports,
with the texts of
the native runtime. It has
no second-context check, because a wasm module has one thread:

```sh
FERN_LEAKCHECK=1 fern -target wasm32-wasi -o prog.wasm prog.fern   # census
FERN_SANITIZE=1  fern -target wasm32-wasi -o prog.wasm prog.fern   # + verdict and detectors
```

The census costs two counters in two helpers, because every allocation
reaches `__fern_alloc` and every release reaches `__fern_raw_free`,
`__fern_arr_dec` or `__fern_alloc_reuse`. Both count at the same rounding, so
a block's allocation and its release cancel.

Under `-sanitize` the three releases hand the block to `__fern_quar`, a FIFO
quarantine:

- Word 0 of a released block holds the poison word `0x7EEDFACE`, word 1 its
  size and word 2 the next block. Each word after these holds the poison
  word too. A block of fewer than 16 bytes has no room for the link. It keeps
  the poison and is never used again.
- `__fern_rc_inc`, `__fern_rc_dec` and `__fern_arr_dec` report a block whose
  count is the poison word, with `fern-sanitizer: use-after-free`.
- A count that reaches zero a second time reports
  `fern-sanitizer: rc over-release`.
- A second raw release of a block is a double free (the raw-free bitmap).

A release past the budget (`-quarantine`, 64 MiB by default) evicts the
oldest block to its free list. `__fern_quar_check` first reads word 0 and
each word of the payload. A word that lost the poison reports
`fern-sanitizer: write-after-free`. At exit, `__fern_quar_scan` gives the same
check to each block that is still in the quarantine.

A bitmap marks the words of each block in the quarantine, one bit for each
word. Its directory has a slot for each MiB of memory. A slot holds a leaf of
32 KiB or zero: 16 KiB for this bitmap, then 16 KiB for the fresh words. The
runtime takes a leaf from the heap cursor the first time that it marks a word of
its MiB. `__alloc` takes the leaf before its block, so that no leaf is between a
block and the link record before it. A
release into the quarantine sets the bits of its block, and an eviction clears
them. Each raw load passes its address through `__fern_san_rd` first. A set
bit reports `fern-sanitizer: use-after-free (a released block was read)`.
A read and a write of an array element pass their address through the same two
checks.
Each raw store passes its address through `__fern_san_wr` first. A set bit
reports `fern-sanitizer: write-after-free (a quarantined block was written)`
(`TestWasmSanitizeReportsStoreAfterFree`). A
`__memcpy` or a `__memset` checks each word of its ranges first
(`TestWasmSanitizeReportsBulkAfterFree`). A
read or a write of a block that the quarantine evicted is not found.

Each block also has 16 bytes after its redzone that link it into
`__fern_san_live`: the next block, the previous block, a check word and the
shape word. The shape word is the poison word for a block with no shape. For
a box, `__fern_san_shape` puts one more than the shape id into each half of
the word, xor the poison word. `__fern_san_link_ok` makes the check of a
record: the first three words xor to the poison word, and the two halves of
the shape word agree. `__fern_quar`
checks the record of the block and takes the block off the list. After the
leak verdict, `__fern_san_live_scan` reads the record and the redzone of each
block that is still on the list.

A core module exits with 124 after a report, as a native program does. A
component has no exit status but success or failure, so it traps.
`TestWasmSanitizeReportsFreedBlocks` holds the reports, a clean run, and a
churn of 4.9 GB through the 4 GiB of wasm32.

Three more things are specific to this backend:

- **Its counters are reserved unconditionally.** They are scratch slots in the
  module's reserved low-memory window, chained off the end of it like the
  rc-underflow counter and the append-cliff pair already there. Nothing WRITES
  them with the flag off, and no census code is emitted — but the addresses
  above them shift, so a flag-off wasm module is not byte-identical to one from
  a compiler predating the census the way a flag-off native binary is.
- **The report is latched.** Wasm's exit seams NEST — the synthesised
  `_start` / `_lang_run` wrapper calls `__fern_exit`, which is also where the
  `exit()` builtin lands — so `__fern_lc_report` prints at most once per
  process rather than once per seam.
- **A module with no exit seam prints no census.** A `wasm32-wasi-http`
  handler component is invoked per request and does not exit, so its counters
  tick and nothing prints. The over-release and use-after-free reports do not
  wait for an exit, so a handler makes them.

The redzone and the fill follow the native design:

- `__fern_alloc` is a wrapper under `-sanitize`. `__fern_san_class` finds the
  size class of the request as the allocator rounds it. The wrapper asks
  `__fern_alloc_inner` for the class and 32 bytes more: the redzone and the
  link record. It fills the redzone and the bytes of the class past the
  request with the poison pattern. The census counts the request alone.
- `__fern_quar` reads the bytes of the class past the size of each release,
  and the 16 bytes after the class. It keeps the block at its whole size, so
  eviction hands the block to the free list that the allocation takes from.
- A user `__alloc` calls `__fern_raw_alloc_san`, and `__alloc_u8_uninit` calls
  `__fern_san_fill`. Each fills its bytes with `0x7EEDFACE7EEDFACE`. The first
  also sets the bits of its words in a second bitmap, which holds the fresh
  state (`TestWasmSanitizeReportsUninitializedRead`).

`TestSanitizeFillsFreshRawBlocks` and `TestSanitizeTypedBoxOverflowReported`
run on wasm32 as on the native targets. `TestWasmSanitizeReportsSlackWrite`
holds a write past the request inside its class. `TestWasmSanitizeReportsWriteAfterFree`
holds the write-after-free reports at eviction and at exit.
`TestWasmSanitizeReportsReadAfterFree` holds the raw-read report for each
width of load, and a clean run through blocks that were evicted and given
out again.

## Combinations with other switches

| Switch | With `-sanitize` |
| --- | --- |
| `-harden`, `-pie` | Compatible. The detectors and the hardening are both in the build, and the reports do not change. |
| `-size` | The backtrace is off unless `-backtrace` is also given, so a report names its cause but not its location. `-profile diagnostic` gives `-backtrace`. |
| `-backtrace=false` | A report names its cause but not its location. |
| `-shared` | Compatible. The thread that holds the busy lock owns the heap (see "One context per heap"). |
| `-quarantine SIZE` | Sets the quarantine budget. Without `-sanitize` the compiler refuses it. |
| `FERN_RC_CERTIFY` | The certifier runs first. A program that miscounts on purpose is refused at compile time (exit 70) and never reaches the detectors. `FERN_RC_CERTIFY=0` lets it compile. |
| `exit()` | The census prints, but there is no leak verdict (see "What it turns on"). |
| a kernel or freestanding target | Refused (see "A kernel image"). |
| `wasm32-wasi-http` | A warning: a request handler does not exit, so no census prints. |

## Editing notes

A helper that does an rc operation inline needs its own poison check.
`__fern_rc_inc` and `__fern_rc_dec` have the check, so a call to them is
safe. Without the check, a stale reference goes past the detector.

## Reading a finding

A leak verdict says how much and how many, and of which shape:

```
fern-sanitizer: leak 160 bytes in 4 blocks
fern-sanitizer:  1 blocks with no shape, 64 bytes
fern-sanitizer:  2 Chain$Link, 64 bytes
fern-sanitizer:  1 Pt, 32 bytes
```

The link record after the redzone of each block puts the block into a list,
and its release takes it out. At the verdict, each block still in the list
counts under its shape, with the bytes of its request.

On the native targets the shape id is in the header word of the box
(`asmcore.shape_tag`). A header that does not hold a shape of the program,
with its number of words, counts as a block with no shape: an array, a
string, a tuple or a raw block. On wasm the first word of a record and the
length of an array are the same word, so the shape id is in the link record.
Each constructor of a box writes it there, and a box that is used again in
place loses it until its new constructor runs. The names come from a table
that only a `-sanitize` build carries.
`TestSelfHostSanitizeCensusNamesTheShape` holds the lines on x86-64 and
arm64, and `TestWasmSanitizeCensusNamesTheShape` on wasm.

The verdict does not say where a block was made. Pair it with
`FERN_DEBUG_RC_TRACE=1` on the same build to get one `rctrace a …` line per
allocation carrying its call site AND the frame above it; the allocs that
never match an `f` line by pointer are the leak, attributed to the code that
made them. Read the second frame whenever the first names a runtime helper or
a function large enough to have been inlined into — `ir.Inline` runs twice in
every backend battery, and the site field names where code ENDED UP, not who
wrote it. See `TEST-GATES.md` for the pairing recipe and its caveats.

A native worker emits `rctrace u …` only after a successful region removal.
Its first two fields give the region address and byte length. The census
retires allocations inside that range and preserves every allocation outside it.

The first frame of a raw memory report is the line of the access. A count
report starts at the innermost call that has a frame. The count helpers and the
inline count checks have none, so the operation can be in the function that the
first frame calls. That function is the one whose `dec` was wrong, or the
holder whose reference outlived the count.

## What this does not catch

- **Cycles.** The checker rejects the constructs that could close a
  reference cycle (E048, E057, `docs/CYCLE-COLLECTION-ANALYSIS.md`). A cycle
  is thus a compiler bug, and the census names the shapes of its blocks but
  not which of them make the cycle.
- **Some uninitialized reads.** The check covers words of an `__alloc` block
  and of an `__alloc_u8_uninit` array. It does not see an unwritten byte in a
  word that has a written byte. A `__memcpy` that moves its bytes by a distance
  that is not a multiple of 4 loses the pattern. A typed box is not
  filled: the language writes each field and each element before a read.
- **A write through a stale reference that has no store check.** A write by
  the kernel into a released block has no check
  at the store. The eviction or the exit scan finds the write.
- **A write inside the rounding of a string or an array, or far past a block.** The
  allocator puts the poison in the word that holds the end of each request. A
  raw `__free(p, n)` checks the bytes of that word past `n`, so a raw write in
  the rounding of the request is seen (the `first-rounding-byte` and
  `last-rounding-byte` cases of `TestSelfHostQuarantinePolicy`, and
  `TestWasmSanitizeReportsRoundingWrite`). Other releases know only a number
  of words, so a write in the rounding of a string or an array is not seen. A
  write that lands in the link record after the redzone, from either side,
  is reported as a write between two blocks. A write that lands in the
  next block is seen only when that block's own release or count reports it.
  A block that is never released gets one check: after a leak verdict, the
  census reads the two redzone words after the class of each live block
  (the `redzone-of-a-leaked-block` case of `TestSelfHostQuarantinePolicy`).
  The words of the class past the request are not checked there, because a
  string grows into them. Wasm makes the same check
  (`TestWasmSanitizeReportsLeakedBlockRedzone`).

- **A second context on the same thread or stack.** A raw `clone` with the
  stack of its parent, or a thread pointer that a raw `clone` copies into a
  shared object, looks like the owner.

Note also that the over-release guard sits **ahead** of the free on the `dec`
path, so a refcount that drifts low is usually reported as a double free
before it can become a dangling reference. That ordering is deliberate — it is
the earlier and more precise of the two diagnoses.
