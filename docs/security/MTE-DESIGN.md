# AArch64 memory tagging

Status: steps 1 to 6 are done for [SEC-034](https://github.com/JakeChampion/lang/issues/13536).
The evidence is emulated: no physical run exists.
Parent: [security epic](https://github.com/JakeChampion/lang/issues/13502).
The allocator is described in [ALLOCATOR-AUDIT.md](ALLOCATOR-AUDIT.md) and the process report in [MITIGATION-REPORT.md](MITIGATION-REPORT.md).

## What the hardware offers

Memory tagging gives every 16-byte granule of a tagged mapping a 4-bit tag and every pointer a 4-bit tag in its top byte.
A load or store through a pointer whose tag differs from the granule's tag faults, synchronously or asynchronously as the process chooses.
Linux enables it per process through `prctl(PR_SET_TAGGED_ADDR_CTRL)` and per mapping through `PROT_MTE`.
QEMU 8.2.2 emulates it, and `std/mitigations` reports `mte` as present in the emulated processor and absent from the process.

## The design

1. Done: startup under `-harden` on arm64-linux asks for tagged addresses and synchronous faults with `prctl(PR_SET_TAGGED_ADDR_CTRL)`, with tags 1 to 15 for `irg`. It continues where the kernel refuses, as the x86-64 shadow stack request does. A shared object has no startup and does not ask. The request goes before the seccomp filter, which kills it.

2. Done: under `-harden` the first allocation asks `prctl(PR_GET_TAGGED_ADDR_CTRL)` for the mode, and maps the arena with `PROT_MTE` where the process has a tag check mode. A kernel without MTE refuses a mapping that has the bit, so the bit follows the answer. A shared object follows the mode of its host process.

3. Done: a box allocation rounds its size to a 16-byte granule, which changes the size classes from multiples of 8 to multiples of 16. It tags the granules with a fresh random tag from 1 to 15 (`irg`, `stg`), and the box pointer carries the tag.
   Under `-harden` on arm64 Linux and Android, each allocation and each free rounds the block to whole granules, so each block starts on a granule. A release build keeps its classes of whole words, so its allocation baselines do not move.

   The tag covers the whole block of the size class. An array or a string grows in place inside its class.
   Where the process has a tag check mode, each block comes from `__fern_alloc`, which is the one place that sets a tag.
   The routines that take a block from a free list with no call then go to `__fern_alloc`.

4. Done: a release sets the tag of each granule of the block to 0 (`stzg`) before the block enters a free list. A stale pointer then faults on its next access. That is the use-after-free detector the sanitizer provides today without hardware.

   Memory that no block owns thus has tag 0: a free block, and the arena above the bump pointer.
   The free lists hold untagged addresses.

   A heap rewind (`__heap_release_to`) sets the tag of the memory above the mark to 0.
   It can also put a block that has an owner back on a free list, and that block keeps its tag until its next owner.
   `__fern_alloc` thus takes a block with no tag check (`msr tco`) and then sets the new tag.
   The next owner of the block draws a new tag.
   In 1 case in 15 the tag is the tag of the earlier owner, and the stale pointer then passes.

5. Done: on arm64 Linux and Android, in each profile, each arena comparison clears the top byte of the address first.
   This covers the raw `__free`, the string and view releases, the string view copy, the leak-check census bounds and the `-sanitize` shadow checks.
   A block that a release puts on a free list is untagged.
   The raw-free bitmap of a user `__alloc` also takes the address without its tag.

6. Done: the fault handler reads `si_code`. A tag-check fault (`SEGV_MTESERR` or `SEGV_MTEAERR`) writes `fern: memory tag mismatch` and a backtrace. The process then ends by `SIGSEGV`, as after a `SIGILL` or a `SIGBUS` that the kernel raised.

## The tag follows the process, not the build

`irg`, `stg` and `stzg` are undefined on a processor without MTE.
The PAC and BTI instructions are hints, which such a processor ignores. The tag instructions are not hints.
A `-harden` program must also run on such a processor.
The first allocation thus keeps the answer of `prctl(PR_GET_TAGGED_ADDR_CTRL)` in `__fern_mte_on`.
The same answer decides the `PROT_MTE` bit of the arena.

`__fern_alloc` and each release read that word.
They run a tag instruction only where the process has a tag check mode.
This is a test of the process state, as the `PROT_MTE` bit is. It selects no faster code for a newer processor.

## Costs and open questions

- A 24-byte box takes 32 bytes under `-harden`. The size classes and the free lists of a release build do not change.
- A reference-count header lives in the same granule as the first payload bytes, so a tag covers both. That is correct for a box, and wrong for a view into the middle of another box, which must carry the owner's tag.
- A string or array view that points inside a box keeps the owner's tag, which the view construction already does for the address.
- `__load_*` and `__store_*` through a raw pointer carry whatever tag the raw address holds. A raw pointer formed by arithmetic from a tagged one keeps the tag, and one formed from an integer has none and faults.
- The Go oracle and the interpreter need no change, and wasm has no tags.
- A load of 16 bytes that starts inside a string can reach the granule of another block. The byte scan made such a load when it stayed in one page. A build that tags each block reads those last bytes one at a time.

## Verification plan

- A QEMU fault test for a use after free, a partial-granule read past a box, a retag after free, and a tag collision. Each case has a control.
- `std/mitigations` must report `mte` as present in the process.
- Physical verification needs a core with MTE, which no CI runner has today. The record stays "emulated" until one exists.

## Remaining limits

Each step of the design is implemented, and each block has its own tag.
A tag has 4 bits. An access through a stale pointer thus passes when the new owner of the block has the same tag: 1 case in 15.
An access past a block passes while it stays in the last granule of the block.
It also passes when the next block has the same tag.

A view into a box has the tag of the box.
An access through the view that leaves the view and stays in the box thus passes.
The bounds checks of safe code refuse that access before the hardware does.
These tests ran on no physical processor.

A build with `-sanitize` sets no tag, and each granule of its arena has tag 0.
The quarantine of the sanitizer reads and links the released blocks, and its detectors find the same faults.

`TestSelfHostMteRequest` checks the request in the image and the mode that the kernel reports, under QEMU.
`TestSelfHostMteArena` checks the fault of a load through a wrong tag and its report, with the load through the correct pointer as its control.
`TestSelfHostMteRequestBeforeSandbox` checks that the request comes before the seccomp filter.
`TestSelfHostMteGranuleBlocks` checks that each block under `-harden` starts on a granule, and that a freed block of 24 bytes serves a request of 32 bytes.
`TestSelfHostMteTaggedFree` checks that a raw free of a tagged pointer frees the block of the untagged address, in each profile.


`TestSelfHostMteBlockTags` checks that each raw block of a hardened program has a tag from 1 to 15.
It also checks that a program of boxes, arrays and strings gives its result through tagged addresses.

`TestSelfHostMteFaults` checks three faults, each after a control load that passes:

- a load through the pointer of a released block,
- a load of the granule after a block,
- a load through the pointer of the earlier owner of a block that has a new owner.

When the new owner draws the tag of the earlier owner, the test expects the last load to pass.

`TestSelfHostMteTaggedSanitizerRead` reads through tagged pointers under `-sanitize`.
The read of a released block reports, and the read of a live block does not.
