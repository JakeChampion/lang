# Native compiler security baseline

Status: audit for SEC-001, dated 2026-10-26.
Parent: [security epic #13502](https://github.com/JakeChampion/lang/issues/13502).
Source baseline: `0e2176c40c6e61e522cfa3ef204e4a4f0555933b`.

## Scope and trust boundaries

The security program covers Linux ELF64 on x86-64 and AArch64.
The input contract comes from `native_compiler_security_codex_handoff.zip`.
Its 50 tasks describe acceptance requirements, not the current implementation.

The active compiler lives in `compiler/` and uses Fern source.
`compiler/fern_main.fern` provides the CLI.
`compiler/fern.fern` provides the compiler driver.
The Go code in `internal/` provides the parser, checker, interpreter, and test oracle.
The repository retired the Go native backends.
New compiler features must start in the self-host compiler.

The source pipeline crosses these trust boundaries:

1. Source text enters module resolution, package validation, and the parser.
2. The checker constructs typed semantic information and ownership facts.
3. IR passes transform those facts into executable operations.
4. SSA and machine backends assign registers and construct instructions.
5. The assemblers and ELF writer construct the executable image.
6. Startup and runtime helpers cross the Linux syscall boundary.

Relevant source anchors include `compiler/checker.fern`, `compiler/semsource.fern`, and `compiler/ownership.fern`.
IR checks live in `compiler/irverify.fern`, `compiler/irverifyrc.fern`, and `compiler/irverifystack.fern`.
`compiler/irverifygate.fern` combines those checks.
The native emitters include `compiler/asm_ir.fern` and `compiler/asm_arm64_ir.fern`.

`compiler/x86_native.fern`, `compiler/arm64_native.fern`, and `compiler/elf.fern` construct native images.
Runtime helpers use both Fern function bodies and assembly text.
`compiler/asmcore.fern` contains shared runtime definitions.

Package archives, manifests, lockfiles, and bootstrap assets form separate input boundaries.
Hash checks pin the archive bytes. A signed index and its serial cover resolution, and `PACKAGE-INTEGRITY.md` lists the limits.
The ELF writer does not establish a general hostile ELF object reader.
SEC-026 must first enumerate the binary inputs that the toolchain accepts.

## Threat model

The adversary can supply source, dependencies, package archives, program input, and files that tools parse.
Raw memory code, FFI code, and runtime defects can corrupt memory.
Compiler defects can invalidate source-level checks.
Optimization must preserve traps, ownership, and defined arithmetic.
Kernel compromise and physical attacks are outside this initial program.

The trusted base includes stage0, the compiler, its runtime, the kernel, and the selected CPU baseline.
Build tools and the CI environment also affect artifact integrity.
Self-host consistency cannot exclude a stable compiler defect or a compromised bootstrap.

## Current contract and limits

Fern uses Perceus reference counts and ownership modes.
This program must audit those rules against the requested safety guarantees.
It must not assume Rust ownership semantics.
The runtime uses non-atomic reference counts.
Unrestricted shared-heap threads require a separate memory model decision.

Ordinary integer operations are total and use the current width-specific rules.
Checked operators return optional results.
See [integer semantics](../INTEGER-SEMANTICS.md).
This security program preserves those rules.
A trap-on-overflow default requires a separate language proposal.

Arrays and slices carry bounds checks with defined abort behavior.
See [array bounds](../ARRAY-BOUNDS.md).
Raw memory intrinsics can bypass these protections or corrupt their metadata.
Their availability does not establish an explicit safe/unsafe boundary.
SEC-003 must document that boundary before an incompatible implementation.

The native linkers already separate executable code from writable data.
The x86 image declares a non-executable stack.
SEC-028 covers all image variants, runtime fault tests, and RELRO applicability.
Static W^X does not prove PIE or ASLR.

`-harden` emits AArch64 PAC and BTI instructions and ELF properties.
Current QEMU tests inspect those properties and exercise fault behavior.
They do not prove physical CPU support, kernel activation, or production enforcement.
The shared object and the Android image carry no property note.
See [HARDENING.md](../HARDENING.md).

`-sanitize` provides RC over-release, quarantine-based UAF checks, and leak reports.
Its shadow map finds a read or a write of a block in the quarantine, and a read of an unwritten word of a raw block, on x86-64, arm64 and wasm.
It does not provide race coverage. Its alignment check covers only the atomics of the native targets.
See [sanitizer limits](../SANITIZER.md).

Package capability checks restrict call-graph reachability.
They do not replace kernel isolation.
Current seccomp tests do not establish complete namespace, quota, or build-script isolation.

## Platform contract

| Target | Current baseline | Security evidence limit |
|---|---|---|
| Linux x86-64 | x86-64-v3 plus AES-NI and the SHA extensions | Native tests can establish process behavior on this host only |
| Linux AArch64 | ARMv8.2-A plus crypto extensions and LSE | QEMU establishes emulated behavior only |
| Other shipped targets | Darwin, WASI, Android, and freestanding variants | Preserve their current contracts outside this program |

The CPU baselines come from `CLAUDE.md`.
A change to either baseline requires a project decision.
Physical CET, PAC, BTI, and MTE verification remains unavailable in this session.
Every report must separate compiled, supported, requested, enabled, and verified states.

## Validation protocol

The pinned toolchain comes from `mise.toml` and `mise.lock`.
`scripts/toolchain-env` installs it and emits shell exports.
`make build` builds the self-host compiler and the CLI from the pinned stage0.
`make distcheck` compares later bootstrap stages.
`make test` runs the Go suites.

Targeted suites must precede broad test runs.

The current lane selection and test limits live in [TEST-GATES.md](../TEST-GATES.md).
The security harness must reuse those suites.
It must refuse missing prerequisites and empty selectors.
Negative tests require a deterministic error or the specified trap.
A skipped test supplies no acceptance evidence.

## Baseline evidence

Host: Linux `6.18.55`, x86-64, AMD EPYC 9V74.

Toolchain: Go `1.27.3` from the repository lockfile.

Stage0: `stage0-20261028-9193717`.

Stage0 SHA-256: `199cdd36374c8254741c2a525ae3ae2ccea2d106cb67a9ec85f568df5569f2a2`.

| Command | Result |
|---|---|
| `make build` | Passed. Stage1 compiled a program and `coreutils/tr`. Both smoke programs ran. |
| `go test ./compiler ./internal/pkg/caps ./internal/pkg/platforms ./internal/testing/sourcelint` | Passed all four packages. |

The source audit alone closes no security issue.
Each implementation PR must add its exact commands, expected results, actual results, and CI link.
Hardware claims also require physical CPU, kernel, process activation, and fault evidence.

The targeted verifier and W^X suite also passed:

```sh
go test ./internal/testing/e2ecompiler -run '^(TestSelfHostX86WXExecutable|TestSelfHostIRVerifyGateRefuses|TestSelfHostIRVerifyGateChecks)$' -count=1 -v
```

The verifier rejected malformed IR and accepted valid control cases.
The x86 suite confirmed separate code and data, NX stack, and protection fault behavior.
These results cover the source baseline, not the full 50-task contract.

## Decisions and first tasks

SEC-001 records this baseline and the complete task assessment.
SEC-002 maps current tests to the requested matrix and supplies a strict harness.
SEC-003 preserves current arithmetic and proposes an explicit raw-memory boundary.
The unsafe syntax and migration policy require review before an incompatible implementation.
Thread transfer is decided: share-nothing workers, with no shared heap (2026-10-29, [WORKERS.md](../WORKERS.md)). SEC-049 has the speculation policy.

## Task assessment

The table measures each full handoff acceptance contract.
`partial` means relevant implementation exists but acceptance evidence remains incomplete.
`absent` means this audit found no implementation of the requested facility.
`blocked` means a language or platform decision prevents implementation.
`implemented` means that the acceptance contract holds on main with the limits that the record of the row names. The review of each such row is on its issue.

| ID | Issue | State | Source anchors | Acceptance gap |
|---|---|---|---|---|
| SEC-001 | [#13503](https://github.com/JakeChampion/lang/issues/13503) | implemented | `docs/COMPILER-ARCHITECTURE-2026.md`, `docs/TEST-GATES.md`, `CLAUDE.md` | This document is the record: it has the trust boundaries and one row for each of the 50 tasks. |
| SEC-002 | [#13504](https://github.com/JakeChampion/lang/issues/13504) | implemented | `scripts/security-smoke`, `scripts/test_security_smoke.py`, `.github/workflows/test-e2e-x86_64.yml`, `.github/workflows/release.yml` | `scripts/security-smoke` runs the smoke matrix on x86-64 and arm64 and stops on a prerequisite that is not there. The x86-64 e2e workflow and the release workflow run it. `FERN_REQUIRE_ARM64_TOOLING` makes the arm64 tests fail where they would skip. |
| SEC-003 | [#13505](https://github.com/JakeChampion/lang/issues/13505) | implemented | `compiler/checker.fern`, `internal/check/checker/checker.go`, `docs/security/UNSAFE-INVENTORY.md` | Both checkers refuse a raw builtin outside an unsafe block as `E095`, and the standard library and `coreutils` carry the blocks. The runtime helper sources are the raw floor itself. The record is [UNSAFE-INVENTORY.md](UNSAFE-INVENTORY.md). |
| SEC-004 | [#13506](https://github.com/JakeChampion/lang/issues/13506) | implemented | `compiler/ownership.fern`, `compiler/checker.fern`, `compiler/rccertify.fern` | The probes of the audit are refused or pinned as accepted, and the claim `ML-11` pins a `for` loop over an `own` parameter. A literal, a result of a call or a result of a built-in update that holds a borrowed handle does not pass to an `own` parameter (`E051`). The record is [OWNERSHIP-AUDIT.md](OWNERSHIP-AUDIT.md). |
| SEC-005 | [#13507](https://github.com/JakeChampion/lang/issues/13507) | implemented | `compiler/ssabounds.fern`, `compiler/ssabytes.fern`, `docs/ARRAY-BOUNDS.md` | The audit of each array and slice path is done, and `TestSelfHostBoundsGuardSweep` compares each compiled target, with range proofs on and off, with the interpreter, which checks each access. The record is [BOUNDS-AUDIT.md](BOUNDS-AUDIT.md). |
| SEC-006 | [#13508](https://github.com/JakeChampion/lang/issues/13508) | implemented | `compiler/checker.fern`, `spec/semantics.md` | The claims `DI-01` to `DI-14` pin the initializer rule, the scope of a branch and of a loop, the required fields, the enum payloads and the checked read of an optional value on every engine. A function that can end without a value is `E052`, and a match that leaves a value out is `E030`. Raw memory is behind the unsafe boundary of SEC-003. The rules are in `docs/INITIALIZATION.md`. |
| SEC-007 | [#13509](https://github.com/JakeChampion/lang/issues/13509) | implemented | `docs/INTEGER-SEMANTICS.md`, `compiler/irtables.fern` | The claims `IS-01` to `IS-19` pin overflow, division, shifts and conversions on every engine. The rules are in `docs/INTEGER-SEMANTICS.md`. |
| SEC-008 | [#13510](https://github.com/JakeChampion/lang/issues/13510) | implemented | `compiler/ownership.fern`, `docs/MUST-CONSUME.md`, `internal/testing/e2e/termios_ownership_test.go` | A built-in handle cannot be forged (`E099`). A use after the close of a handle is `E050`, also through a holder that an assignment filled ([#17537](https://github.com/JakeChampion/lang/issues/17537)). A second close, and a close through a holder that does not own the handle, are `E051`. The audit is [HANDLE-AUDIT.md](HANDLE-AUDIT.md). |
| SEC-009 | [#13511](https://github.com/JakeChampion/lang/issues/13511) | implemented | `docs/MULTICORE-RESEARCH.md`, `docs/RC-DESIGN.md` | Share-nothing workers are the decided model (2026-10-29): a heap per worker, a copy at spawn, send and join, and non-atomic counts. The `send` parameter mode pins the boundary in both checkers (`E100`), `std/worker` ships spawn and join, and on native Linux a worker is a process with a heap of its own that returns its result through a shared region by the step-2 design in [WORKERS.md](../WORKERS.md). The interpreters, wasm and Darwin run a worker on a scheduler, inline by default, and `std/sim` is a scheduler whose seed picks the interleaving (step 3). No thread shares a heap, so the model has no atomic count and no data race in safe code. Threads are not shipped, and the owner closed this row on the worker model (2026-12-24). |
| SEC-010 | [#13512](https://github.com/JakeChampion/lang/issues/13512) | implemented | `compiler/ir.fern`, `compiler/irverifyclass.fern`, `compiler/ireffects.fern`, `compiler/ssasem.fern` | The typed graph holds the exact types, the ownership and the count plan. The op stream has a class for each operand, result, local and call signature, and a set of effects for each op: reads, writes, allocations, traps, ordered accesses, count changes and calls. A verifier checks the classes of each function before a backend emits it, and the op-list passes must keep the effects. An unchecked access holds the mark of its proof. A runtime helper has no signature at the gate, and a raw address has no provenance. The audit is [IR-AUDIT.md](IR-AUDIT.md). |
| SEC-011 | [#13513](https://github.com/JakeChampion/lang/issues/13513) | implemented | `compiler/irverify.fern`, `compiler/irverifygate.fern`, `compiler/irverifyrc.fern` | The structure, stack and reuse verifiers run on the ops of each function before a backend emits it, and a problem stops the compile. The verifier counts each function and each reuse site that it skips, and a corpus sweep holds the count of functions at zero. The audit is [IR-AUDIT.md](IR-AUDIT.md). |
| SEC-012 | [#13514](https://github.com/JakeChampion/lang/issues/13514) | implemented | `internal/testing/tv`, `internal/testing/fernsmith`, `compiler/irverifygate.fern` | Z3 proves the strength reductions and the removed bounds checks ([TRANSLATION-VALIDATION.md](../TRANSLATION-VALIDATION.md)). Differentials compare builds with and without the passes on integers, bounds and workers, and compare `-harden` builds on each target. The facts that a bounds proof takes from other functions are assumptions of the prover. The audit is [IR-AUDIT.md](IR-AUDIT.md). |
| SEC-013 | [#13515](https://github.com/JakeChampion/lang/issues/13515) | implemented | `compiler/asm_ir.fern`, `compiler/x86_native.fern`, `compiler/ssa.fern` | Fern code calls Fern code on its own convention, and the System V convention applies at the C boundary and the system call. Tests pin the spills, the callee saves, the stack alignment, the unwind data and each foreign call shim. The audit is [ABI-AUDIT.md](ABI-AUDIT.md). |
| SEC-014 | [#13516](https://github.com/JakeChampion/lang/issues/13516) | implemented | `compiler/asm_arm64_ir.fern`, `compiler/arm64_native.fern`, `compiler/ssa.fern` | The same rules hold with AAPCS64 at the C boundary. A C program under QEMU calls back into C through each shim arity, with callees that check the stack alignment and clobber each caller-saved register. The audit is [ABI-AUDIT.md](ABI-AUDIT.md). |
| SEC-015 | [#13517](https://github.com/JakeChampion/lang/issues/13517) | implemented | `compiler/asm_ir.fern`, `compiler/asm_arm64_ir.fern`, `internal/testing/e2ecompiler/self_host_stack_overflow_test.go` | Stack mapping, guard and signal setup failures stop the program. Frames above one page probe every page. `-harden` adds a stack canary. The record is [STACK-GUARD.md](STACK-GUARD.md). |
| SEC-016 | [#13518](https://github.com/JakeChampion/lang/issues/13518) | implemented | `compiler/asmcore.fern`, `compiler/asm_ir.fern`, `compiler/asm_arm64_ir.fern`, `internal/testing/e2ecompiler/self_host_cfi_test.go` | Under `-harden` a function value points at a stub in the text segment, and every indirect call checks for that stub's pad. A typed call also checks the signature hash ahead of the pad. Forged targets abort. The record is [CFI.md](CFI.md). |
| SEC-017 | [#13519](https://github.com/JakeChampion/lang/issues/13519) | implemented | `compiler/irtables.fern`, `compiler/ssacapacityvalue.fern`, `compiler/ssabounds.fern` | Wrapped index and slice arithmetic is pinned as `AB-10` to `AB-14`. The box allocator refuses a payload above 2^31 - 8 bytes. The audit is [ARITHMETIC-AUDIT.md](ARITHMETIC-AUDIT.md). |
| SEC-018 | [#13520](https://github.com/JakeChampion/lang/issues/13520) | implemented | `compiler/asm_ir.fern`, `compiler/asm_arm64_ir.fern`, `compiler/asmcore.fern` | The startup reads the arguments, the environment and the auxiliary vector with no libc. Tests pin the system call numbers of each target, the errno of a failed call, and the read and write loops under an interrupt, a short count and no progress. The audit is [STARTUP-IO-AUDIT.md](STARTUP-IO-AUDIT.md). |
| SEC-019 | [#13521](https://github.com/JakeChampion/lang/issues/13521) | implemented | `compiler/asmcore.fern`, `internal/stdlib/std/mitigations.fern.md`, `internal/testing/e2e/mitigations_test.go` | Entropy completion is pinned in [ENTROPY.md](ENTROPY.md). `std/mitigations` reports each mitigation's processor, kernel and process state through `prctl_query`. The record is [MITIGATION-REPORT.md](MITIGATION-REPORT.md). |
| SEC-020 | [#13522](https://github.com/JakeChampion/lang/issues/13522) | implemented | `docs/MULTICORE-RESEARCH.md`, `compiler/asmcore.fern` | No thread shares the heap. On native Linux a worker is a process. Join copies its result into the parent heap and removes its shared region. Every other engine runs a worker inline, so no per-worker state exists there. No thread exists, so there is no thread-local state and no thread teardown to pin. The owner closed this row on the worker model (2026-12-24). |
| SEC-021 | [#13523](https://github.com/JakeChampion/lang/issues/13523) | implemented | `compiler/aborts.fern`, `compiler/asmcore.fern`, `docs/ARRAY-BOUNDS.md` | The fatal paths allocate nothing, and the fault handler runs on an alternate signal stack. The backtrace walk is bounded in a shared object and in an overflow report. The audit is [CRASH-REPORT-AUDIT.md](CRASH-REPORT-AUDIT.md). |
| SEC-022 | [#13524](https://github.com/JakeChampion/lang/issues/13524) | implemented | `compiler/asmcore.fern`, `compiler/ssacapacitymachine.fern`, `docs/RC-DESIGN.md` | A size that wraps, a bump that wraps and an arena that is full abort with a cause, and a map failure stops the program. A release outside the arena aborts. The arena is not unmapped. The audit is [ALLOCATOR-AUDIT.md](ALLOCATOR-AUDIT.md). |
| SEC-023 | [#13525](https://github.com/JakeChampion/lang/issues/13525) | implemented | `compiler/asm_ir.fern`, `compiler/asm_arm64_ir.fern`, `compiler/wasm_ir.fern`, `docs/SANITIZER.md` | Each size class has its own free list. A raw free outside the arena aborts. A second raw free of a block aborts in every profile and on every target, with any number of frees between the two, through the raw-free bitmap. A typed second release is counted. Under `-harden` the free list links are encoded with the process canary and checked on every take, so a forged link aborts. Limits: the release build keeps plain links (decided 2026-11-15), and clears the link word of a raw block that it hands out. A box header is in its block, so a raw store can write it. Safe code cannot reach a header. The record is the metadata section of [ALLOCATOR-AUDIT.md](ALLOCATOR-AUDIT.md). |
| SEC-024 | [#13526](https://github.com/JakeChampion/lang/issues/13526) | implemented | `compiler/asm_ir.fern`, `compiler/asm_arm64_ir.fern`, `docs/SANITIZER.md` | The `-sanitize` quarantine holds a 64 MiB budget (`-quarantine SIZE`), fills the payload of each released block with poison, and evicts the oldest block after a check of every word. A write after free is reported. Under `-harden` a free list hands out one of its first eight blocks and every 64th large block gets a guard page. The record is [QUARANTINE.md](QUARANTINE.md). |
| SEC-025 | [#13527](https://github.com/JakeChampion/lang/issues/13527) | implemented | `compiler/asmcore.fern`, `internal/stdlib/std/crypto.fern.md`, `compiler/fern.fern` | Fresh typed boxes are zero-filled. Raw blocks are not, except under `-harden`, which zeroes each block at its release and the range that `__heap_release_to` rewinds. `crypto.erase` zeroes an owned array of bytes or numeric words before its release, the drop of a `@secret` record zeroes the numeric arrays and the strings that it holds alone and its scalar fields, also inside a nested record, tuple, enum value, union value or element of an array of boxes that it holds alone, `-heap-limit` bounds the arena or the wasm linear memory, and `-cpu-limit` bounds the processor time of a Linux or Android executable. The record is [ERASURE-AND-QUOTAS.md](ERASURE-AND-QUOTAS.md). |
| SEC-026 | [#13528](https://github.com/JakeChampion/lang/issues/13528) | implemented | `compiler/elf.fern`, `compiler/x86_native.fern`, `compiler/arm64_native.fern`, `internal/stdlib/std/elf.fern.md`, `internal/testing/e2ecompiler/self_host_fuzz_stdelf_test.go` | The compiler reads no ELF input. `std/elf` reads an ELF64 image for the loader of `std/user_process`: it refuses a table or a segment beyond the image, and a load segment with more bytes in the file than in memory. `FuzzSelfHostStdELF` compares it with a second reader of the format rules. `layout_fault` refuses load segments that share memory or wrap the address space, and an entry outside the file bytes of an executable segment, and the loader calls it. The reader reads no section, symbol or relocation. The record is [ELF-INPUTS.md](ELF-INPUTS.md). |
| SEC-027 | [#13529](https://github.com/JakeChampion/lang/issues/13529) | implemented | `compiler/elf.fern`, `compiler/x86_native.fern`, `compiler/arm64_native.fern` | `-pie` builds a self-relocating `ET_DYN` image on both Linux targets, and two runs map it at different bases on x86-64 and on a physical arm64 host. The record is [PIE.md](PIE.md). |
| SEC-028 | [#13530](https://github.com/JakeChampion/lang/issues/13530) | implemented | `compiler/elf.fern`, `compiler/fern.fern`, `compiler/asmcore.fern`, `internal/testing/e2ecompiler/self_host_image_permissions_test.go`, `internal/testing/e2e/shared_layout_test.go` | Every executable variant and both shared objects keep code and data apart with a non-executable stack. The shared objects carry `PT_GNU_RELRO` over the dynamic tables. The Linux executables carry it over the constant boxes, aggregates and address tables, which the startup maps read-only after the relocation. The record is [IMAGE-PERMISSIONS.md](IMAGE-PERMISSIONS.md). |
| SEC-029 | [#13531](https://github.com/JakeChampion/lang/issues/13531) | implemented | `compiler/elf.fern`, `compiler/asm_arm64_ir.fern`, `docs/HARDENING.md` | No thread-local storage, no PLT and no veneers exist. Both targets carry unwind tables under `PT_GNU_EH_FRAME`, and the arm64 `-harden` executables and shared objects, Linux and Android, the BTI property. The record is [LINK-METADATA-AUDIT.md](LINK-METADATA-AUDIT.md). |
| SEC-030 | [#13532](https://github.com/JakeChampion/lang/issues/13532) | implemented | `compiler/asm_ir.fern`, `internal/testing/e2ecompiler/self_host_shadow_stack_test.go` | A hardened x86-64 program asks the kernel for the shadow stack and locks it on, and continues where the kernel refuses. The fault test runs where the feature exists. No CI runner and no host of this project has the feature, so no physical run of the fault exists. The owner closed this row with that limit (2026-12-24). The record is [SHADOW-STACK.md](SHADOW-STACK.md). |
| SEC-031 | [#13533](https://github.com/JakeChampion/lang/issues/13533) | implemented | `compiler/asm_ir.fern`, `compiler/x86_native.fern`, `docs/security/SHADOW-STACK.md` | Every indirect-call target of a hardened image starts with `endbr64`. Linux enforces no user-space IBT, the image carries no property note, and `std/mitigations` reports the state from the kernel. |
| SEC-032 | [#13534](https://github.com/JakeChampion/lang/issues/13534) | implemented | `compiler/asm_arm64_ir.fern`, `internal/testing/e2ecompiler/self_host_harden_test.go` | Every framed function and every hand-written runtime frame signs and authenticates its return address, and the fault controls passed natively on one host. The unwind rows record the signed state after each signature and each authentication. The property note carries the PAC bit. The record is [PAC-BTI.md](PAC-BTI.md). |
| SEC-033 | [#13535](https://github.com/JakeChampion/lang/issues/13535) | implemented | `compiler/asm_arm64_ir.fern`, `compiler/elf.fern`, `internal/testing/e2ecompiler/self_host_harden_test.go` | The landing pads sit on the stubs of address-taken functions only, the same set the indirect-call check accepts. A hardened shared object puts a pad on each export entry and carries the note. The arm64-android executable and shared object carry the note under `-harden`. The BTI fault controls of an executable and of a shared object passed natively on one host. No CI runner enforces BTI, and enforcement on an Android device is not recorded. |
| SEC-034 | [#13536](https://github.com/JakeChampion/lang/issues/13536) | implemented | `compiler/asmcore.fern`, `compiler/asm_arm64_ir.fern`, `docs/HARDENING.md` | A `-harden` arm64-linux program asks for synchronous tag checks at startup and maps its arena with `PROT_MTE` (`TestSelfHostMteRequest` and `TestSelfHostMteArena`, under QEMU). Each block has its own tag, and a release clears it (`TestSelfHostMteBlockTags` and `TestSelfHostMteFaults`, under QEMU). The design and its limits are [MTE-DESIGN.md](MTE-DESIGN.md). No CI runner has the hardware, so no physical run exists. The owner closed this row with that limit (2026-12-24). |
| SEC-035 | [#13537](https://github.com/JakeChampion/lang/issues/13537) | implemented | `internal/stdlib/std/format.fern.md`, `internal/stdlib/std/json.fern.md`, `tests/stdlib/parse_limits_test.fern` | UTF-8, length, number, depth and format bounds are pinned, and a format width saturates at one million. `json.parse_with_depth`, `json.parse_document_with_depth` and `peg.parse_with_depth` take a lower depth limit. The record is [STRING-PARSING-AUDIT.md](STRING-PARSING-AUDIT.md). |
| SEC-036 | [#13538](https://github.com/JakeChampion/lang/issues/13538) | implemented | `internal/stdlib/std/io.fern.md`, `compiler/runtime/x86-64-linux/__fern_open_res.fern`, `compiler/runtime/x86-64-linux/__fern_dir_open_file.fern`, `compiler/runtime/x86-64-linux/__fern_temp_dir.fern` | Temporary names carry kernel entropy under an absolute `TMPDIR` or `/tmp`, every file open is close-on-exec, `io.temp_file` creates a 0600 file exclusively, and a `Dir` handle opens a file under it with `openat` and no follow. `io.temp_file_in` creates the same file as an entry of a `Dir` handle, and bit 1024 of the open flag word gives a created file mode 0600. The record is [FILESYSTEM-AUDIT.md](FILESYSTEM-AUDIT.md). |
| SEC-037 | [#13539](https://github.com/JakeChampion/lang/issues/13539) | implemented | `internal/stdlib/std/crypto`, `tests/stdlib/*_test.fern`, `internal/testing/e2ecompiler/self_host_ct_gate_test.go` | Every primitive implements a published standard with its vectors and negative cases, the random source is the kernel, verdicts are declassified under a memcheck gate, `crypto.erase` wipes, the primitives zero the key material they copy, and the three key types with secret arrays have `erase()`. The Wycheproof suites cover AES-GCM, ChaCha20-Poly1305, X25519, Ed25519 and ECDSA P-256. The record is [CRYPTO-AUDIT.md](CRYPTO-AUDIT.md). |
| SEC-038 | [#13540](https://github.com/JakeChampion/lang/issues/13540) | implemented | `internal/pkg/caps`, `compiler/caps.fern`, `internal/testing/e2ecompiler/self_host_caps_test.go` | Compile-time per-package grants with attenuation and `E070`, no build-time code, and the seccomp sandbox at run time. The vocabulary is coarse and static. The record is [CAPABILITIES-AND-SANDBOX.md](CAPABILITIES-AND-SANDBOX.md). |
| SEC-039 | [#13541](https://github.com/JakeChampion/lang/issues/13541) | implemented | `compiler/asm_ir.fern`, `internal/testing/e2e/seccomp_test.go`, `internal/testing/e2e/seccomp_nnp_test.go` | The seccomp allowlist and `no_new_privs` are pinned, including a blocked setuid escalation. The filter checks nine arguments of eight calls: an executable mapping, a socket domain, an `ioctl` request, a `setsockopt` level and option, a `prctl` option, a `fcntl` command, the `openat` flags and the `clone` flags are held to the runtime's values, so a sandboxed process cannot make a namespace, take a file lock, bind a socket to a device or open with `O_PATH`. Paths stay open. There is no namespace or mount isolation, and nothing drops privilege at startup. The record is [SANDBOX-AUDIT.md](SANDBOX-AUDIT.md). |
| SEC-040 | [#13542](https://github.com/JakeChampion/lang/issues/13542) | implemented | `internal/testing/e2ecompiler/self_host_fuzz_boundaries_test.go`, `internal/testing/e2ecompiler/self_host_fuzz_pkg_test.go`, `internal/testing/e2ecompiler/self_host_fuzz_literate_test.go`, `internal/testing/e2ecompiler/self_host_fuzz_stdparse_test.go`, `internal/testing/e2ecompiler/self_host_fuzz_stdtls_test.go`, `internal/testing/e2ecompiler/self_host_fuzz_stddecode_test.go`, `internal/testing/e2ecompiler/self_host_fuzz_stdwire_test.go`, `internal/testing/e2ecompiler/self_host_fuzz_stdelf_test.go`, `internal/testing/e2ecompiler/self_host_fuzz_stdfiles_test.go`, `internal/testing/e2ecompiler/self_host_fuzz_stdarchive_test.go`, `internal/testing/e2ecompiler/self_host_fuzz_cover_test.go`, `internal/testing/e2ecompiler/self_host_fuzz_image_test.go`, `compiler/drivers/irverify_fuzz_run.fern`, `compiler/drivers/asm_fuzz_run.fern`, `compiler/drivers/pkg_fuzz_run.fern`, `compiler/drivers/literate_fuzz_run.fern`, `tests/fuzz/stdparse.fern`, `.github/workflows/fuzz-diff.yml` | Forty-six targets feed hostile bytes to the build manifest reader, the IR verifiers, both assemblers and through them the linker and the ELF writer, the package layer's manifest, lock, index and archive readers, the literate tangle and weave, and the stdlib's HTTP/1, HTTP/2, HPACK, QPACK, QUIC packet and frame, TLS record, handshake and X.509, JSON and URL parsers, the DEFLATE, gzip, zlib, zstd, Brotli, bzip2, LZ4, LZW, xz and lzma decoders, the ZIP reader, the DNS, protobuf and JPEG readers, and the ELF64, cpio, class file, device tree, TrueType, TZif and CSV readers under time and memory budgets, with seeds and a per-PR smoke run. Every target also runs under a loop that steers by the coverage of a `-cover` build. That loop runs on x86-64 only. The record is [FUZZING-AUDIT.md](FUZZING-AUDIT.md). |
| SEC-041 | [#13543](https://github.com/JakeChampion/lang/issues/13543) | implemented | `docs/SANITIZER.md`, `internal/testing/e2e/sanitizer_test.go`, `internal/testing/e2ecompiler/self_host_quarantine_policy_test.go` | Over-release, use after free and leaks are detected on the reference-counted path with a backtrace. A raw block carries a 16-byte redzone that its free checks, and a link record whose check finds a write before the start of the next block. A misaligned atomic reports under `-sanitize` on a hosted target. A shadow map reports a raw read of a block in the quarantine, and a raw store to such a block at the store. A raw read of a word that no write reached reports. With `-g` the first frame of a raw report resolves to the line of the access. A misaligned ordinary raw access is valid, so it gets no report. The record is [SANITIZER-AUDIT.md](SANITIZER-AUDIT.md). |
| SEC-042 | [#13544](https://github.com/JakeChampion/lang/issues/13544) | implemented | `docs/MULTICORE-RESEARCH.md`, `docs/SANITIZER.md`, `compiler/ownership.fern` | The built-in `close` of a `Reader`, `Writer` or `Dir` consumes its receiver (decided 2026-10-29), so a use after close is refused at compile time. Both checkers carry the rules it needs (`RH-06` to `RH-32`), and the standard library and coreutils close every handle through an owned value. `Socket` is a built-in handle that `tcp_close` consumes, and it does not convert to or from an `i32`. A lifetime violation in safe code is `E050` or `E051` at compile time, with a source span. In `unsafe` code the detectors of SEC-041 report it at run time, with the limits of that row. No thread shares a heap (SEC-009), so a race mode has no subject: the `send` mode pins the worker boundary (`E100`), and the second-context check of `-sanitize` reports a second context on one heap. `docs/SANITIZER.md` has the combinations of `-sanitize` with the other switches. |
| SEC-043 | [#13545](https://github.com/JakeChampion/lang/issues/13545) | implemented | `bootstrap/bootstrap.sh`, `docs/BOOTSTRAP.md`, `internal/testing/e2ecompiler/self_host_reproducible_test.go` | Images are byte-identical across source roots, directories, locales and environments on every target that writes one. A `-g` image carries the compile directory and source paths unless `-remap-path-prefix` maps them. The record is [REPRODUCIBILITY.md](REPRODUCIBILITY.md). |
| SEC-044 | [#13546](https://github.com/JakeChampion/lang/issues/13546) | implemented | `compiler/fern.fern`, `compiler/fern_toml.fern`, `cmd/fern/resolve.go`, `internal/pkg/manifest` | Both loaders refuse a lock below the manifest's demand. Altered archives, escaping entries and malformed hashes were already refused. A manifest that names `index_key` makes `fern -resolve` verify the Ed25519 signature in `index.toml.sig` before it reads the index. `fern -resolve` records the index serial in `fern.lock` and refuses an index below it. The record is [PACKAGE-INTEGRITY.md](PACKAGE-INTEGRITY.md). |
| SEC-045 | [#13547](https://github.com/JakeChampion/lang/issues/13547) | implemented | `bootstrap/stage0.lock`, `bootstrap/bootstrap.sh`, `internal/testing/bootstrap/bootstrap_test.go` | The pin's hash is verified before the stage0 runs, an altered asset is refused, and the three-stage fixpoint holds on three hosts. The interpreter runs the compiler's source but too slowly for diverse double compilation. The record is [BOOTSTRAP-AUDIT.md](BOOTSTRAP-AUDIT.md). |
| SEC-046 | [#13548](https://github.com/JakeChampion/lang/issues/13548) | implemented | `compiler/fern.fern`, `compiler/asmcore.fern`, `internal/stdlib/std/mitigations.fern.md`, `internal/testing/e2ecompiler/self_host_profile_test.go` | `-profile` selects safe, hardened, diagnostic or minimal and fails closed, every native executable carries a build manifest, and `mitigations.manifest()` reports compiled, supported, requested, enabled and verified per feature. The record is [PROFILES.md](PROFILES.md). |
| SEC-047 | [#13549](https://github.com/JakeChampion/lang/issues/13549) | implemented | `docs/security/ADVERSARIAL-SUITE.md`, `internal/testing/sourcelint/adversarial_index_test.go` | The index names every attack-shaped test with its outcome and hosts, and a gate fails on a name the tree does not hold. The record is [ADVERSARIAL-SUITE.md](ADVERSARIAL-SUITE.md). |
| SEC-048 | [#13550](https://github.com/JakeChampion/lang/issues/13550) | implemented | `scripts/profile-costs`, `.github/profile-costs-baseline.txt`, `.github/workflows/perf.yml` | The perf lane measures emitted size, image size and retired instructions per profile on both native targets against a baseline. The record is [PROFILE-COSTS.md](PROFILE-COSTS.md). |
| SEC-049 | [#13551](https://github.com/JakeChampion/lang/issues/13551) | implemented | `docs/HARDENING.md`, `docs/security/GUARANTEES.md` | Speculation is outside the threat model, and a hardware claim needs its fault test on a physical host (decided 2026-10-29). The policy is in [GUARANTEES.md](GUARANTEES.md). |
| SEC-050 | [#13552](https://github.com/JakeChampion/lang/issues/13552) | implemented | `SECURITY.md`, `docs/security/GUARANTEES.md`, `docs/security/RELEASE-CHECKLIST.md`, `internal/testing/sourcelint/adversarial_index_test.go` | The policy names the reporting channel, the guarantees name their tests and hosts, the checklist names the release gates, and a gate fails on a claim that names no test or lane. |
