# AArch64 memory tagging

Status: steps 1, 2 and 6 are done for [SEC-034](https://github.com/JakeChampion/lang/issues/13536).
Step 5 is done, step 3 is done for the granule size, and the rest of steps 3 and 4 is a design.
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
3. A box allocation rounds its size to a 16-byte granule, which changes the size classes from multiples of 8 to multiples of 16. It tags the granules with a fresh random tag (`irg`, `st2g`), and the box pointer carries the tag.
   Done for the granule size under `-harden` on arm64 Linux and Android: each allocation and each free rounds the block to whole granules, so each block starts on a granule. A release build keeps its classes of whole words, so its allocation baselines do not move.
4. A release retags the block with a different tag before it enters a free list, so a stale pointer faults on its next access. That is the use-after-free detector the sanitizer provides today without hardware.
5. Done: on arm64 Linux and Android, in each profile, each arena comparison clears the top byte of the address first.
   This covers the raw `__free`, the string and view releases, the string view copy, the leak-check census bounds and the `-sanitize` shadow checks.
   A block that a release puts on a free list is untagged.
6. Done: the fault handler reads `si_code`. A tag-check fault (`SEGV_MTESERR` or `SEGV_MTEAERR`) writes `fern: memory tag mismatch` and a backtrace. The process then ends by `SIGSEGV`, as after a `SIGILL` or a `SIGBUS` that the kernel raised.

## Costs and open questions

- A 24-byte box takes 32 bytes under `-harden`. The size classes and the free lists of a release build do not change.
- A reference-count header lives in the same granule as the first payload bytes, so a tag covers both. That is correct for a box, and wrong for a view into the middle of another box, which must carry the owner's tag.
- A string or array view that points inside a box keeps the owner's tag, which the view construction already does for the address.
- `__load_*` and `__store_*` through a raw pointer carry whatever tag the raw address holds. A raw pointer formed by arithmetic from a tagged one keeps the tag, and one formed from an integer has none and faults.
- The Go oracle and the interpreter need no change, and wasm has no tags.

## Verification plan

- A QEMU fault test for a use after free, a partial-granule read past a box, a retag after free, and a tag collision. Each case has a control.
- `std/mitigations` must report `mte` as present in the process.
- Physical verification needs a core with MTE, which no CI runner has today. The record stays "emulated" until one exists.

## Remaining limits

The startup request, the tagged arena and the fault report are implemented.
The granule size of each block and the tag strip of each arena comparison are also implemented.
Every granule of the arena and every pointer into it has tag 0. A use after free and a read past a box thus pass the check.
A load or a store through a pointer with a different tag faults. This is the only access that the mode refuses today.

The next step gives each box a tag.

`TestSelfHostMteRequest` checks the request in the image and the mode that the kernel reports, under QEMU.
`TestSelfHostMteArena` checks the fault of a load through a wrong tag and its report, with the load through the correct pointer as its control.
`TestSelfHostMteRequestBeforeSandbox` checks that the request comes before the seccomp filter.
`TestSelfHostMteGranuleBlocks` checks that each block under `-harden` starts on a granule, and that a freed block of 24 bytes serves a request of 32 bytes.
`TestSelfHostMteTaggedFree` checks that a raw free of a tagged pointer frees the block of the untagged address, in each profile.

`TestSelfHostMteTaggedSanitizerRead` reads through tagged pointers under `-sanitize`.
The read of a released block reports, and the read of a live block does not.
