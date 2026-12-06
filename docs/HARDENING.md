# Binary hardening (`-harden`)

Status: [reference] shipped. `-harden` is opt-in on the arm64-linux,
x86-64-linux, arm64-android and x86-64-android executables and shared
objects, and on the wasm32-wasi and wasm32-wasi-http outputs. The Android lane of CI runs a `-harden` build of
`examples/android/native` on the x86-64 emulator, under Android's loader
and its app seccomp filter.

`fern -harden -target arm64-linux -o OUT FILE.fern` builds an executable that
turns on three protections:

- Branch Target Identification (BTI).
- Return-address signing with pointer authentication (PAC).
- A stack canary in every framed function.

`fern -harden -target x86-64-linux -o OUT FILE.fern` turns on the stack
canary. The flag is opt-in, and off by default.

## Executable memory mappings

The in-process x86-64 Linux and arm64 Linux linkers separate executable
code from writable data by default, independently of `-harden`. The code
and unwind tables load read-execute; constant boxes, globals and BSS load
read-write. Neither load segment is both writable and executable.
The Linux x86 and arm64 images declare a non-executable stack with `PT_GNU_STACK`.
The arm64 PIE writer declares the same stack permissions.
A shared object keeps the same split and marks its dynamic tables with `PT_GNU_RELRO`, which the loader maps read-only after relocation (`docs/security/IMAGE-PERMISSIONS.md`).

The x86-64 assembler relaxes branches before the linker chooses the
4 KiB-aligned data address, then resolves both RIP-relative references and
absolute pointers against that address. Debug symbols and variable
locations use the same final addresses. This also lets Valgrind associate
the executable mapping with the binary's function symbols under `-g`.

`TestSelfHostX86WXExecutable` runs relocated data and function pointers,
checks the mappings and symbols, and requires SIGSEGV for a write into
code and for execution from data. The unwind and bootstrap gates cover
the shared writer's layout and the compiler compiling itself.

## What it does

The arm64 backend emits only these indirect branches:

- `blr` for a call through a function value, which covers closures,
  function values and the combinators that call an element function;
- the kernel's entry into a signal handler;
- the FFI shim's `blr x9` (`emit_ccall_shim1_arm64`) to a C function.

Dyn dispatch is a compare chain ending in a direct `bl`, and every tail call
is a direct `b`. Nothing emits `br`.

So `-harden` puts a `bti c` landing pad at each stub a function value holds,
and `bti jc` at `__fern_sig_catcher`, which the kernel enters. A function's
own `.k` entry carries no pad: a function value points at the stub, and the
stub branches to the entry directly (`docs/security/CFI.md`).

The FFI shim's target is C code that `-harden` does not emit. In the
in-process image no C code is linked in, so the target lies outside the pages
the kernel maps as guarded, and BTI does not check the branch. An `-emit asm`
build linked with C objects is protected only if they were built with BTI:
the linker drops the image's BTI property when any input lacks it.

It also marks the image with a `.note.gnu.property` holding
`GNU_PROPERTY_AARCH64_FEATURE_1_AND` with the BTI bit and the PAC bit. The
kernel guards the pages for BTI. The PAC bit records that each saved return
address is signed. A linker keeps a bit only when every input carries it:

- the in-process ELF writer adds a fourth program header, `PT_GNU_PROPERTY`,
  which moves `.text` 56 bytes on (`elf_wx_text_off(true)`);
- `-emit asm` text carries the section, and the linker combines it with its
  other inputs.

On a core with BTI, the kernel then maps the code as guarded pages. An
indirect branch that lands anywhere but a landing pad raises SIGILL, so an
attacker who redirects a function pointer can no longer reach the middle of
a function.

Every function the compiler emits with a frame also signs its return
address:

- `paciasp` signs x30 against the entry sp, before the frame record stores it;
- `autiasp` authenticates it on every exit, once the record is popped, ahead
  of the `ret` or the tail call's `b`;
- each flips the CFI's return-address state (`.cfi_negate_ra_state`, which
  the in-process CFI renderer encodes as DW_CFA_AARCH64_negate_ra_state).

A return address overwritten in the frame then fails authentication and
faults, instead of being followed. Leaf functions without a frame never
store x30, so they need no signature. The backtrace walk strips the
signature (`xpaclri`) before printing a saved return address.

The hand-written runtime helpers that save an `x29/x30` frame record sign
that record in the same way. They use `rt_frame_of` and `rt_unframe_of` in
`compiler/asm_arm64_ir.fern` for each frame size. The subprocess helper signs
before its explicit stack adjustment and authenticates after the restore.
The startup record in `_start` has no signature because it never returns.

Some helper paths push `x30` alone or with one other register around a call.
They use `rt_save_lr` and `rt_restore_lr`, which sign the push and
authenticate the pop. Inside a signed frame, `x30` already holds a signed
address. So `rt_save_lr` strips it with `xpaclri` before `paciasp` signs it.

`bti`, `paciasp`, `autiasp` and `xpaclri` are all in the hint space, so each
is a NOP on a core without the feature. The ARMv8.2-A baseline does not
change: a hardened binary runs everywhere an unhardened one does, with the
checks only where the hardware has them.

## Profiles and the build manifest

`-profile hardened` is `-harden -pie`, `-profile diagnostic` is `-sanitize
-backtrace -g`, `-profile minimal` is `-size`, and `-profile safe` is the
defaults. Every native executable and shared object carries a build manifest, which
`fern -manifest IMAGE` prints. `mitigations.manifest()` reads it at run
time and reports the compiled, supported, requested, enabled and verified
state of each mitigation (`docs/security/PROFILES.md`).

## Position-independent executables

`-pie` builds an `ET_DYN` image at base 0 for x86-64-linux and arm64-linux,
which the kernel loads at a random base. The code is position-independent
as emitted. A loop at `_start` moves the absolute words of the data
segment by the load delta before the first function runs. `-harden` and
`-g` compose with the flag, and `-shared` refuses it. `TestSelfHostPIE`
pins the headers, the output, and on x86-64 a different base across two
runs. The record is `docs/security/PIE.md`.

## Shared objects

`-harden` composes with `-shared` on both Linux targets. A shared object
has no `_start`, so the first call of an export reads the canary and seeds
the free-list pick through `__fern_harden_start`. The helper keeps the
argument registers. The busy flag admits one export call at a time, so the
read runs once.

On arm64 every export entry starts with `bti c` and `paciasp`, and its
return authenticates. The object carries `PT_GNU_PROPERTY` with the BTI
bit and the PAC bit. The dynamic loader guards its pages only when every object in the
process asks for BTI. On x86-64 every export entry starts with `endbr64`.
The shadow stack belongs to the host process, so a shared object does not
ask for it. The object carries `PT_GNU_PROPERTY` with the SHSTK bit, which
tells the dynamic loader that the host can keep its shadow stack.

`TestSelfHostHardenShared` loads each object into a C host and calls the
export twice. On arm64 the host is built with `-mbranch-protection=standard`.
A call past the pad must fault, and the same call into a copy without the
property header must run. Both copies have `nop` in place of the PAC
instructions, so the fault comes from BTI alone.

## Forward-edge control-flow integrity

Under `-harden` a function value points at a stub. The stub is `endbr64`
and a jump on x86-64, or `bti c` and a branch on arm64. The word ahead of
the stub is the signature hash of the function. Every indirect call compares
the word at its target with that pad before the call. A target without the
pad, which is any address that is not an address-taken function, prints
`fern: indirect call to an address that is not a function` and exits with
status 134.

A call through a typed function value also compares the word
ahead of the target with the hash of its own signature. A mismatch prints
`fern: indirect call to a function of another signature` and exits with
status 134. The stubs sit in the read-only text segment. The design and its
limits are in `docs/security/CFI.md`.

## The x86-64 shadow stack

After the stack switch and the canary read, a hardened x86-64-linux
program asks the kernel for the shadow stack with `arch_prctl` and locks
it on. A kernel or a processor without the feature answers `EINVAL`, and
the program continues as before. Every call and return the backend emits
is balanced, so an active shadow stack changes nothing but the fault on an
overwritten return address. The record is `docs/security/SHADOW-STACK.md`.

## Stack canaries

Both native backends store a canary in every function that owns a frame with
spill slots, frame boxes or saved registers. The word sits between the slots
and the saved registers. A write that runs past a frame box therefore reaches
the canary before it reaches a saved register or the return address. Each exit
reloads the word and compares it with the process canary before it restores
the saved registers. A mismatch branches to `__fern_canary_fail`, which
prints `fern: stack canary mismatch` and exits with status 134. The check
uses no allocation and no backtrace.

Startup reads the process canary from `getrandom` after the stack switch. A
short or failed read prints `fern: could not read the stack canary` and exits
with status 134 before `main`. Leaf functions and bare frames hold no slots,
so they carry no canary. The hand-written runtime frames carry none either.

## WebAssembly

On wasm32-wasi and wasm32-wasi-http, `-harden` makes the runtime write zero
to each released block before the block goes to its free list. The
WebAssembly runtime already gives the other protections: an indirect call
goes through a typed table, and the return addresses are not in linear
memory. The free lists keep plain links, because the module cannot read a
secret before its first allocation.

After the zero fill, a read of released storage gives a wrong value. Thus the
`-harden` runs of `docs/TEST-GATES.md` also compare the wasm outputs.
`TestSelfHostHardenScrubsReleasedBlocks` reads a released block back on
each target.

## How it is verified

`TestSelfHostHardenArm64` checks the in-process image and the assembly form linked by gcc.
Both images must contain the BTI property note and produce the expected output.
The test checks PAC and BTI instructions in the in-process image.
A `-backtrace` abort must print plain code addresses without signature bits.

The `runtime-frames` case links the frame records listed in issue #14052 and
the subprocess record. It checks each `x29/x30` record and each push and pop
of `x30` for PAC. It also refuses a `paciasp` while `x30` is still signed.

For each helper that runs, a PAC control removes only its signature.
A further control removes the signatures of the compact pushes.
Each control must fault.

`TestSelfHostForwardEdgeCFI` builds the control under `-harden` and under
`-harden -pie` on both targets and counts the pads. It then runs three
forged builds. They point a function value at the real entry, at a function
with the same signature whose address is never taken, and at a data address.
Each must print the cause and exit 134.

`TestSelfHostShadowStack` requires the `arch_prctl` request in the
hardened x86-64 image and not in the plain one, prints the process's
thread features, and hijacks a return address through the emitted
assembly. The hijack must fault where the shadow stack is active and exit
7 where it is not.

`TestSelfHostStackCanary` builds a function with saved registers and spill
slots under `-harden` on both targets. It checks the prologue store and the
exit check in the emitted text. It runs the in-process image, and it runs a
build whose prologue overwrites the canary slot. The overwritten build must
print the mismatch cause and exit 134. The controls print their sum. A build
without `-harden` must not reference the canary.

On arm64 every canary load in the in-process image must reach the word that
the startup fills.

The test uses a compiler for the native host architecture.
It runs on the native ARM self-host shards without an x86 compiler.
It also runs with QEMU on the x86 self-host shards.
The log identifies native or QEMU execution before any fault test.
Each native fault test requires its CPU feature flag.
Unsupported features remain unverified.

Each enabled BTI test replaces its BTI instructions with NOPs and requires SIGILL.
The PAC fault test runs independently of BTI support.
It substitutes `bti c` for `paciasp` to preserve valid BTI targets.
It requires SIGSEGV or SIGILL during authentication or the subsequent return.
The same control must run correctly without authentication.
An arbitrary nonzero exit does not satisfy these fault tests.

An unsigned address passes authentication when its computed code is zero.
In QEMU, 2 of 400 runs of one control did this. So a PAC control runs up to
eight times, and it passes on the first fault. A clean exit in all eight runs fails
the control.

QEMU Linux user mode emulates PAC and BTI.
Successful QEMU fault tests establish emulated behavior only.
A claim of physical enforcement follows the rule in `docs/security/GUARANTEES.md`: the fault test on a physical host whose kernel enables the feature.
Native fault results apply to the tested process and image variants on that host.
They do not certify handwritten runtime frames or every production host.

Every `tests/stdlib/*_test.fern` program was also built with `-harden` and
run, on x86-64-linux natively and on arm64-linux under QEMU: 532 of 538
runs passed, with no SIGILL and no canary mismatch. The six other runs are
the two runner self-tests that print `not ok` lines by design and the
Darwin-only time zone test, which fail the same way without the flag.

`std/mitigations` reports the state of PAC, BTI and MTE, or of the CET
features on x86-64, for a running process. It says whether the processor
lists each one, whether the kernel enables it, and whether the process runs
with it active. It reads the kernel's own records and infers nothing from the emitted code
(`docs/security/MITIGATION-REPORT.md`).

On arm64-linux, `-harden` startup asks the kernel for synchronous MTE tag
checks, and the arena is a tagged mapping where the kernel grants them.
Each block then has a random tag from 1 to 15, and a release sets the tag of
the block back to 0. An access through the pointer of a released block faults,
and so does an access of the granule after a block
(`docs/security/MTE-DESIGN.md`).

## Not covered yet

- **Speculation barriers**: none are emitted. Speculation attacks are outside
  the threat model (`docs/security/GUARANTEES.md`), because a Fern process
  runs only the code it was compiled from.
- **arm64-darwin**: Apple's arm64e ABI, not BTI, is the mechanism there.
- **x86-64 IBT**: the kernel enforces no user-space IBT. The `endbr64`
  each stub carries is the entry it requires, the image carries no IBT
  property note, and `std/mitigations` reports the state from the
  kernel's records (`docs/security/SHADOW-STACK.md`).
- **x86-64 shadow stack fault test**: a hardened program asks the kernel
  for the shadow stack at startup, and the request is verified only on a
  host whose kernel and processor have it.
- **RELRO**: a static image with no relocations has no GOT for RELRO to
  protect. A `-pie` image relocates its data words at startup and leaves
  them in the writable segment, so a read-only segment after relocation is
  still open.
