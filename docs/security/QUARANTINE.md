# Quarantine, placement, and guard pages

Status: implemented for [SEC-024](https://github.com/JakeChampion/lang/issues/13526) under the policy the owner chose on 2026-10-28.
Parent: [security epic](https://github.com/JakeChampion/lang/issues/13502).
The allocator is recorded in [ALLOCATOR-AUDIT.md](ALLOCATOR-AUDIT.md) and the sanitizer in `docs/SANITIZER.md`.

## The policy

The owner chose all three options, with these numbers:

| Mechanism | Build | Number |
|---|---|---|
| Bounded quarantine | `-sanitize` | a byte budget, 64 MiB unless `-quarantine SIZE` gives another, `0` for no bound |
| Randomized placement | `-harden` | a free list hands out one of its first eight blocks |
| Encoded links | `-harden` | a free block's link is keyed by the canary and the block's page, and a bad link aborts |
| Sampled guard pages | `-harden` on Linux | every 64th large block the bump hands out gets a page after it that the process cannot touch |

The release build is unchanged. Its allocator recycles a released block at once, hands out the head of a free list, and maps no guard page.
The leak census, the allocation lane and the perf lane pin that behaviour, and this change moves none of their rows.

## The quarantine

Under `-sanitize` a released block does not return to a free list at once.
Its count word becomes the poison value, and every count operation runs through a helper that checks the poison.
A touch reports `fern-sanitizer: use-after-free` with exit 124, as before.

The block then joins a FIFO that is threaded through the released blocks themselves.
Word 2 of the block links the next block.
The count word keeps its poison.
The other of words 0 and 1 holds the block's size in words.
A block with no count word, such as the bytes of a string, gets the poison in word 0 when it enters.

Every word after the link, the payload, gets the poison pattern, the poison word twice.
Three counters hold the head, the tail and the bytes in the queue.

A release that takes the queue past its budget evicts the oldest block until the queue fits.
Before the evicted block returns to its free list, the helper reads its poison word and every payload word again.
A block whose poison is gone was written after its release, and the eviction reports `fern-sanitizer: write-after-free (a quarantined block was written)` with exit 124.
A raw read through a dangling pointer gets the poison pattern, not the bytes the block held.
The read reports `fern-sanitizer: use-after-free (a released block was read)` with exit 124 first: the release marks the words of the block in the shadow map, and the eviction clears them ([SANITIZER-AUDIT.md](SANITIZER-AUDIT.md)).
At exit the leak report runs the same check over every block still in the queue, so `-quarantine 0` reports a write after free too.
The shadow map gives the same report at a raw store or an atomic write to a block in the queue. A `__memcpy` or a `__memset` into the block reports at the call. The eviction and exit checks find the writes that have no store check: the vector stores and the kernel.

A large block, 512 KiB and up, returns to the large free list through the same path.
A raw block below three words cannot carry the link. It stays out of the queue, as every released block did before.

`-quarantine SIZE` sets the budget from 1M to 16G with a K, M or G suffix.
`-quarantine 0` removes the bound.
The flag needs `-sanitize`, and the build manifest carries the budget as `quarantine=`.

The accounting for the leak census happens at the release, as before.
An eviction moves a block the census has already counted as freed.

## Randomized placement

Under `-harden` the startup reads 16 bytes from `getrandom`: eight for the stack canary and eight for the placement seed.
A read of fewer bytes is the same startup failure as a short canary read.

Every take from a small or large free list goes through `__fern_freelist_take`.
It steps a xorshift generator over the seed, walks up to seven links from the list head, and unlinks the block it lands on.
The cost is one generator step and at most eight loads per allocation that a free list serves.
A bump allocation pays nothing.

The link inside a free block is encoded with the process canary and the block's page. A write through a dangling pointer cannot steer the list.
A decoded link must be zero, or aligned and inside the arena, or the take aborts with `fern: corrupt free list link`.
The record is the metadata section of [ALLOCATOR-AUDIT.md](ALLOCATOR-AUDIT.md).

## Sampled guard pages

Under `-harden` on Linux the bump counts the large blocks it hands out, 512 KiB and up.
Every 64th block starts on a page boundary and ends on one, because every large class is a multiple of 128 KiB.
The bump skips the page after the block and makes it `PROT_NONE` with `mprotect`.
A read or write one byte past the block faults.
A failed `mprotect` leaves the block without its guard, and the bump moves on.

The arm64 Darwin target does not map guard pages.
Its `-harden` keeps the canary, the indirect-call check, the signed return addresses and the landing pads.

## Measured

`TestSelfHostSanitizeQuarantineGrowth` releases one 64-byte array 100000 times and prints the bump of the arena.

| Build | x86-64-linux | arm64-linux under QEMU |
|---|---|---|
| release | 120 bytes, one block recycled | 120 bytes |
| `-sanitize`, the 64 MiB default | 14505752 bytes, 144 per release and the skipped bytes | 14505752 bytes |
| `-sanitize -quarantine 0` | 14505752 bytes | 14505752 bytes |
| `-sanitize -quarantine 1M` | 1056376 bytes, the budget plus one block | 1056376 bytes |

A released block holds its box of 88 bytes. It also holds its redzone of 16 bytes and its link record of 40 bytes.

`TestSelfHostQuarantinePolicy` runs on both targets:

- `write-after-free`: a raw block is released and then written by a vector store. The next 40000 releases under `-quarantine 1M` evict it, and the run exits 124 with the report. The release build prints `survived`.
- `payload-write-after-free`: the same, with the write at byte 40 of the block, in its payload. The run exits 124 with the report, and the release build prints `survived`.
- `bulk-after-free`: a `__memcpy` and a `__memset` into a released block, and a `__memcpy` out of one. The run exits 124 with the report before the program prints. The same calls on a live block run clean.
- `write-after-free-at-the-store`: a raw store of each width to a released block. The stores include the first word, the last byte, an index that is not a constant and a scaled index. The run exits 124 with the report before the program prints. The release build prints `survived`.
- `write-after-free-at-exit`: a raw block is released and written by a vector store, and the program exits with the block still in the queue. Under `-sanitize` and under `-sanitize -quarantine 0` the run exits 124 with the report. The release build prints `survived`.
- `payload-read-after-free`: a raw block holds 7 at byte 40 and is released, and the program reads that byte back. Under `-sanitize` it reads 206, the low byte of the poison pattern. The release build reads 7.
- `placement`: 16 blocks of one class are released and taken again 32 times. The release build takes the last released block first on all 32 rounds. The `-harden` build did so on 4 rounds on x86-64 and 2 on arm64 in one run, and the test requires fewer than 32.
- `guard-page`: 70 one-MiB raw blocks come from the bump. Under `-harden` a read one byte past the 64th block faults, and the same read past the 63rd and the 65th does not. The release build reads past the 64th.
- `string-blocks`: 64 rounds of a split, a join and a grown string release every string shape under `-sanitize`, `-sanitize -quarantine 1M` and `-harden`. The census balances, 1218 allocations and 1218 frees.
- `large-growth`: an i32 array and a u8 array grow past the large tier under `-sanitize`, `-harden` and the release build. The push-owned helpers return the grown array and release the old block, and the census balances.
- `large-churn`: 200 one-MiB strings are built and released under `-sanitize -quarantine 4M`. The arena grows by 5242960 bytes and the census balances, 204 allocations and 204 frees.

`TestSelfHostQuarantineFlag` pins the refusals: `-quarantine` without `-sanitize`, and a size below 1M, above 16G or that is not a size.

## Remaining limits

- A use after free older than the budget is a silent reuse again. The budget is the trade.
- A write that puts the poison pattern back is not seen. A block below three words carries no payload and stays out of the queue.
- The fill and the check cost one store and one load per payload word of each released block.
- The placement window is eight. A heap spray that fills a class with more than eight blocks still gets predictable reuse past the window.
- The guard sample is one block in 64. A write past the end of the other 63 lands in the next block.
- `-heap-limit` bounds the arena, so a quarantined program under a limit exits 125 when the quarantine fills the arena ([ERASURE-AND-QUOTAS.md](ERASURE-AND-QUOTAS.md)). The guard pages count against the arena as well.
