# Memory, integer, alignment and leak sanitizers

Status: audit for [SEC-041](https://github.com/JakeChampion/lang/issues/13543).
Parent: [security epic](https://github.com/JakeChampion/lang/issues/13502).
The mode itself is described in `docs/SANITIZER.md`, the allocator in [ALLOCATOR-AUDIT.md](ALLOCATOR-AUDIT.md), and the quarantine policy in [QUARANTINE.md](QUARANTINE.md).

## What exists

`-sanitize` turns on these detectors on x86-64-linux and arm64-linux. The wasm backend has each of them but two. A wasm module has one thread for each heap, so it has no second-context check. Its atomic instructions trap at a misaligned address, so it has no atomic check. `docs/SANITIZER.md` has the backend table.

| Detector | Fires when | Report |
|---|---|---|
| reference-count over-release | a decrement sees a count at or below zero | `fern-sanitizer: rc over-release (double free)`, a backtrace, exit 124 |
| use after free | an increment or a decrement touches a quarantined block | `fern-sanitizer: use-after-free (touched a quarantined block)`, a backtrace, exit 124 |
| write after free | the eviction or the exit scan finds a word of a quarantined block without the poison | `fern-sanitizer: write-after-free (a quarantined block was written)`, a backtrace, exit 124 |
| heap buffer overflow | a release finds that the redzone after a block was written | `fern-sanitizer: heap-buffer-overflow (a block was written past its end)`, a backtrace, exit 124 |
| heap buffer overflow, between two blocks | a release, an allocation or the census at exit finds that the link record after a redzone fails its check | `fern-sanitizer: heap-buffer-overflow (the words between two blocks were written)`, a backtrace, exit 124 |
| raw read after free | a raw load, an element load, a vector load or an atomic load reads a word of a block in the quarantine | `fern-sanitizer: use-after-free (a released block was read)`, a backtrace, exit 124 |
| raw write after free | a raw store, an element store, a vector store or an atomic operation that writes accesses a word of a block in the quarantine | `fern-sanitizer: write-after-free (a quarantined block was written)`, a backtrace, exit 124 |
| uninitialized read | a raw load, an element load, a vector load or an atomic load reads a word of a raw block or an `__alloc_u8_uninit` array that no write reached | `fern-sanitizer: uninitialized read (a raw block was read before it was written)`, a backtrace, exit 124 |
| misaligned atomic | an `__atomic_*` builtin gets an address that is not a multiple of its width | `fern-sanitizer: misaligned atomic (an atomic access of an address that is not a multiple of its size)`, a backtrace, exit 124 |
| second context | a context that does not own the heap allocates, releases or counts a block | `fern-sanitizer: second context (a thread or stack that does not own the heap used it)`, a backtrace, exit 124 |
| leak census | `main` returns with live bytes | `fern-sanitizer: leak <K> bytes in <N> blocks`, then one line for each shape that leaked, on the native targets and on wasm (`TestSelfHostSanitizeCensusNamesTheShape`, `TestWasmSanitizeCensusNamesTheShape`). A run that `exit()` ends gets no verdict, because the frames above the call are never unwound. |

A clean run prints nothing, keeps its exit code and its output, and is the whole pass condition.
Each fatal report goes through `__fern_report`, the same path as a bounds or arena abort. The cause and the frame-pointer backtrace locate the fault, and `-g` resolves each address to a function and a line.
The first frame of a report about a raw access, a misaligned atomic or a raw release is the access itself (`TestSelfHostSanitizeReportNamesTheLine`, x86-64 and arm64).
Without the flag the emitted code is byte-identical to a compiler that never had the feature.

Integers need no sanitizer.
Every integer operation is total, so there is no undefined arithmetic to detect, and the wrapped-index rules are pinned separately ([ARITHMETIC-AUDIT.md](ARITHMETIC-AUDIT.md)).
A typed box is zero-filled at allocation. A read of an unwritten typed slot is a read of zero, not of a previous owner's data.

The suites that pin the detectors run on both native targets and under the sanitizer differential. They cover the clean run, the double free, the use after free, the quarantine, the leak verdict and the map handle cases. The 60 leak-check and sanitized-construction tests of `internal/testing/e2e` cover the ownership lowering.
`TestSelfHostSanitizeQuarantineGrowth` pins the cost of the quarantine, and `TestSelfHostSanitizeReportCarriesBacktrace` pins the report shape.

Alignment is checked only where the contract requires it. Each `__atomic_*` builtin must get an address that is a multiple of its width, and under `-sanitize` on a hosted target a misaligned address reports `fern-sanitizer: misaligned atomic` with exit 124 (`TestSelfHostSanitizeMisalignedAtomic`, and `TestArm64DarwinSanitize` on Apple Silicon).
An ordinary `__load_*` or `__store_*` is valid at any address on each hosted target ([UNSAFE-INVENTORY.md](UNSAFE-INVENTORY.md)), so a misaligned one is not a fault and gets no report (`TestSelfHostSanitizeAcceptsMisalignedRawAccess`). The runtime uses such loads, for example to read a directory entry name 8 bytes at a time.
The `__mem_*` and `__mmio_*` accesses must be aligned, but only a kernel or a freestanding target grants them, and the compiler refuses `-sanitize` there.

## What the detectors do not see

- A raw read or write of a block that the quarantine evicted. The eviction clears the shadow of the block, so the access is a silent access of a free block or of its next owner.
- A write far past a block or far before it. The redzone after each block is 16 bytes, and the release of the block reads it. The link record after the redzone has a check word, and its bytes are the last 40 bytes before the next block (16 on wasm). A write into the record from either side reports a write between two blocks (the `before-the-start` case of `TestSelfHostQuarantinePolicy`, and `TestWasmSanitizeReportsWriteBeforeBlock`). A write beyond the record lands in the header or the payload of another block. The next release or increment of that block then reports an over-release or nothing at all.
- A write in the class past the request of a block that is never released. The leak census at exit reads the redzone after the class of each live block, on the native targets and on wasm. It does not read the words of the class past the request, because a string grows into those words.
- An uninitialized read below the size of a word. One byte written into an 8-byte word makes the whole word written.
- An uninitialized read through a copy that moves its bytes by a distance that is not a multiple of 4. Such a copy loses the pattern.
- An atomic operation that reads and writes an unwritten word, such as `__atomic_add`. It is a write.
- A read of a string by index after its release.
- A reference cycle. The census names the shapes of its blocks, but not which of them make the cycle.

The redzone and the shadow map are the AddressSanitizer design.
Each block has 16 bytes of poison after its size class, and its release checks them. The link record after the redzone guards the bytes before the next block.
On x86-64 and arm64 the shadow map has one byte for each word of the arena. It is the last part of the arena mapping, so it takes 1/8 of the arena in address space, 2 GiB for the default arena of 16 GiB. The kernel backs a page of the map only when a release writes into it.
A release into the quarantine sets the bytes of each word of its block, and an eviction clears them. Each raw load (`LD_AT`, `LD_IDX`, `LD_SUM`, and the 16-bit and 32-bit loads) first calls `__fern_san_rd`, which reads the byte of its address. Each raw store (`ST_AT`, `ST_IDX` and `ST_BYTE`) first calls `__fern_san_wr` in the same way. The call keeps each register and the flags.
On wasm the map is a bitmap, one bit for each word. Its directory has a slot for each MiB of memory. The runtime takes a leaf of 32 KiB, which holds the released map and the fresh map, from the heap cursor the first time that it marks a word of that MiB. Each raw load of the wasm backend (the 8-bit, 16-bit, 32-bit and 64-bit loads, and the load of a pointer element) passes its address through `$__fern_san_rd` first (`TestWasmSanitizeReportsReadAfterFree`). Each raw store (the 8-bit, 32-bit and 64-bit stores, and the store of a pointer element) passes its address through `$__fern_san_wr` first (`TestWasmSanitizeReportsStoreAfterFree`).
On each target the load and the store of an array element, scalar or vector, make the same checks. The bounds check before them first calls `__fern_san_held` on the length, because a release overwrites it (the `element-after-free` case of `TestSelfHostQuarantinePolicy`, and `TestWasmSanitizeReportsElementAfterFree`).
The map has three states for each word: released, fresh and other. On wasm a second bitmap in the same leaf holds the fresh state. `__alloc` makes the words of its block fresh and fills them with the poison pattern, and `__alloc_u8_uninit` does the same for its elements. A `__memcpy` makes each whole word of its destination fresh when its source word is fresh and still holds the pattern (`__fern_san_copy`). The write check ends the fresh state of a word. The read check reports a fresh word that still holds the pattern. The second condition keeps a word that code with no check wrote, such as the kernel, out of the reports. A vector load can read past the written part of a block, so the check reads only its first word (the `uninitialized-read` case of `TestSelfHostQuarantinePolicy`, and `TestWasmSanitizeReportsUninitializedRead`). A `__memcpy` or a `__memset` checks each word of its destination with the write check, and a `__memcpy` each word of its source with the read check (`__fern_san_wr_n` and `__fern_san_rd_n`). Each `__atomic_*` builtin checks its word, on x86-64 and arm64 after its alignment check: the load with `__fern_san_rd`, and each other access with `__fern_san_wr` (the `atomic-after-free` case of `TestSelfHostQuarantinePolicy`). A vector load or store checks the words of its first, middle and last bytes, on x86-64, arm64 and wasm. A load uses the read check and a store the write check (the `vector-after-free` case, and `TestWasmSanitizeReportsVectorAfterFree`). A write by the kernel is found at the eviction and at exit, not at the write.

## Remaining limits

- The count detectors cover reference-counted misuse only. Raw memory misuse through the raw builtins is the unsafe surface of [UNSAFE-INVENTORY.md](UNSAFE-INVENTORY.md). Its detectors are the arena-bounds check of `__free` and, under `-sanitize`, three more. The first is the abort on a second `__free` of a quarantined block. The second is the redzone check at every `__free` ([ALLOCATOR-AUDIT.md](ALLOCATOR-AUDIT.md)). The third is the alignment check of each atomic.
- The quarantine holds a byte budget, 64 MiB unless `-quarantine SIZE` gives another. A use after free older than the budget is a silent reuse again ([QUARANTINE.md](QUARANTINE.md)).
- `docs/SANITIZER.md` ("Combinations with other switches") lists the switches that change a sanitized build and the targets that refuse one. A kernel image or a freestanding library has no host for a report, so the compiler refuses `-sanitize` there.
- A report about a count (an over-release, or a use after free that an increment or a decrement finds) starts its backtrace at the innermost call that has a frame. The count helpers and the inline count checks have none, so the operation can be in the function that the first frame calls. The lines of a report come from `-g` and `addr2line`, not from the report itself.
