# Safety contract and unsafe boundary design

Status: [plan] accepted design for [SEC-003](https://github.com/JakeChampion/lang/issues/13505).
Parent: [security epic](https://github.com/JakeChampion/lang/issues/13502).
This document separates current behavior from the accepted target requirements.
Steps 1 to 5 of the enforcement sequence are done. Step 6, the published guarantee, remains.
[The verified guarantees](security/GUARANTEES.md) list each claim that a test proves today.

## Current behavior

Fern uses typed values, reference counts, copy-on-write collections, and ownership modes.
The checker rejects specific ownership and view escapes.
It does not implement the Rust borrow model.
The normative examples live in `conformance/cases/`.

| Rule | Normative example | Current result |
|---|---|---|
| Use after consumption of an owned parameter | `diag_e050` | The checker rejects the use |
| Borrowed argument at an owned parameter | `diag_e051` | The checker rejects the call |
| Local array view returned to a caller | `diag_e063` | The checker rejects the escape |
| Local string view returned to a caller | `diag_e065` | The checker rejects the escape |
| Closure capture of a borrowed view | `diag_e082` | The checker rejects the capture |
| Raw builtin outside an unsafe block | `diag_e095_raw_builtin_outside_unsafe` | The checker rejects the call |
| Integer-to-heap-value cast outside an unsafe block | `diag_e095_pointer_cast_outside_unsafe` | The checker rejects the cast |
| View made from an address, also in an unsafe block | `diag_e033_safe_wrapper_returns_a_foreign_view` | The checker rejects the cast |
| Array index outside its length | `oob_index_read`, `oob_index_negative`, `oob_index_write` | The runtime aborts |
| Invalid array slice construction | `oob_slice_range` | The runtime aborts |
| Empty slice at the array length | `slice_at_length` | The operation succeeds |
| Ordinary integer overflow | `int_wrap` | Arithmetic wraps at the operand width |
| Checked integer arithmetic | `int_checked_ops` | Arithmetic returns `Some` or `None` |

See [the semantic index](../spec/semantics.md) for further rules and examples.
See [integer semantics](INTEGER-SEMANTICS.md) for division, shifts, and casts.
The design preserves those integer rules.
Memory safety does not require every arithmetic overflow to trap.
Allocation and address calculations require separate range checks.

Fern uses optional values instead of a general null value.
That type distinction does not prove definite initialization on every control-flow path.
SEC-006 must audit those paths and raw-memory initialization separately.

Raw memory and syscall intrinsics form a trusted implementation floor.
They can forge addresses, corrupt array lengths, bypass bounds checks, or change memory permissions.
FFI code can violate the same invariants.

Both checkers refuse these operations outside an `unsafe` block as `E095`.
The unsafe boundary shows where raw code is. It does not prove that the raw code is correct.
Therefore, the bounds, ownership and `E095` checks do not establish complete safe-code memory safety today.

The current runtime assumes non-atomic reference counts.
Async I/O does not imply shared-heap thread safety.
An interrupt, foreign thread, or raw syscall can violate that assumption.
SEC-009 and SEC-020 require a separate concurrency design.

## Target safe-code requirements

These requirements define the target contract, not a current certification.
Safe code must not forge references or expose unchecked address arithmetic.
It must not observe expired references, double releases, or uninitialized values.
It must not access memory outside a valid array or slice.
The compiler must preserve these properties after optimization.

A safe wrapper around unsafe code must establish its full contract for every permitted input.
The wrapper must validate sizes, offsets, alignment, lifetime, ownership, and error results before access.
Its returned values must satisfy ordinary language invariants.
Raw handles require explicit ownership and transfer rules.
Optional hardware defenses cannot supply a missing semantic check.

The same semantic contract must apply to minimal, safe, hardened, and diagnostic profiles.
Unsupported hardware must not disable a semantic check.
A required optional mitigation must fail explicitly when the platform cannot supply it.

## Unsafe surface

The syntax uses an `unsafe` function modifier, an `unsafe` block statement,
and an `unsafe { …; e }` value block. The value block is an expression: its
statements and its value sit inside the unsafe block.
See [the bootstrap syntax scope](security/UNSAFE-BOOTSTRAP.md).
Both checkers enforce the obligation of an `unsafe function` and of each raw
builtin as `E095`.
See [the raw builtin inventory](security/UNSAFE-INVENTORY.md).

An unsafe function declares caller obligations.
An unsafe block permits the raw operations that its local proof justifies.
An unsafe function body must still use explicit blocks around raw operations.

The initial protected operations are:

- Integer-to-pointer conversion and pointer provenance changes.
- Raw loads, stores, allocation, release, and reference-count intrinsics.
- Unchecked pointer arithmetic and foreign memory views.
- FFI calls without a validated safe wrapper.
- Arbitrary syscalls, MMIO, and page-permission changes.
- Runtime hooks that bypass handle, lifetime, or thread ownership rules.

Ordinary checked array access remains safe.
A byte-oriented operation is not unsafe solely because it ignores Unicode boundaries.
An operation requires an unsafe boundary when its caller must uphold memory or runtime invariants.
For example, `slice_unchecked` still checks its byte range.
Its name alone does not define the classification.
The inventory must use actual implementation obligations.

The unsafe marker must not suppress type checks, ordinary bounds checks, or ownership checks.
It must not imply correct behavior for invalid pointers.
Documentation must state the obligations for each unsafe operation.
A safe caller must not acquire raw access through a public re-export or an indirect call.

## Migration plan

The migration uses one coordinated incompatible compiler change.
The change must annotate the compiler, runtime helpers, and standard library before it enables refusal.
The Go oracle must apply the same classification for differential tests.
The bootstrap pin must accept the required syntax before compiler sources use it.
The implementation must preserve the no-libc native contract.

A compatibility mode that treats unmarked raw code as safe weakens the contract.
The migration does not include such a mode.
Old source with raw operations must receive a diagnostic that names the operation and its required boundary.
Current ordinary arithmetic remains unchanged.

This migration affects public raw-memory users and bootstrap order.
The bootstrap parser reserves the syntax before the coordinated enforcement change.
This intermediate stage must report the absent safe-code guarantee explicitly.
The final change must reject unmarked raw operations and preserve ordinary arithmetic.

## Enforcement sequence

1. Done: [the raw builtin inventory](security/UNSAFE-INVENTORY.md) records each raw builtin and runtime hook,
   its caller obligations, and its current source access rules.
   Compiler-generated private helpers must retain their admission checks.

2. Done: a normal bootstrap release ships the contextual parser and formatter support.
   The pin `stage0-20261028-9193717` parses unsafe blocks, and #13731 put them in the standard library that the compiler imports.
   The compiler and the standard library that it imports carry unsafe blocks, so each later pin must parse them.

3. Done: `E095` retains the unsafe effect through direct calls, methods,
   trait objects, bound type parameters, imports, and public exports.
   A function value carries no obligation, so an unsafe function never becomes one.
   A safe trait method must not acquire an unsafe implementation.
   The normative cases are `diag_e095` and its siblings, with the control `unsafe_block_accepts_obligations`.

4. Done: the standard library and `coreutils` callers carry unsafe blocks.
   The runtime helper sources are the raw floor itself, so their check path is an unsafe context.
   The compiler's own modules call no raw builtin.
   The unsafe function modifier alone does not authorize raw operations in its body.

5. Done: both checkers refuse a raw builtin outside an unsafe block as `E095`.
   The set is `UNSAFE_INTRINSICS` in `compiler/checker.fern` and `UnsafeIntrinsics` in the Go checker, pinned equal by `TestUnsafeIntrinsicsMatchSelfHost`.
   The normative cases are `diag_e095_raw_builtin_outside_unsafe` and the control `unsafe_block_accepts_raw_builtins`.
   Both checkers also refuse an `as` cast between an integer and a heap value outside an unsafe block as `E095`.
   The normative cases are `diag_e095_pointer_cast_outside_unsafe` and the control `unsafe_block_accepts_pointer_casts`.

6. Publish a safe-code guarantee only after the enforcement and runtime audits
   establish the required invariants. Until then, report the remaining gaps.

The syntax-only bootstrap does not make old raw code safe.
This sequence introduces no compatibility flag that labels that code safe.

## Required conformance additions

The implementation must include these negative cases:

- A safe function calls each protected intrinsic without an unsafe block.
- A safe function calls an unsafe function through an alias or function value.
- An import or public re-export conceals an unsafe operation.
- A safe wrapper returns a view whose foreign owner no longer exists.
  Done: no cast forges a view from an address, also inside an unsafe block.
  The refusal is `diag_e033_safe_wrapper_returns_a_foreign_view`, and the control is `secret_bytes_outlive_their_pages` (`SC-04`).
- A size calculation wraps before a raw allocation or copy. Done: `alloc_size_wrapped_product_stops` (`SC-03`).
- A resource handle escapes after close or ownership transfer.
- A thread shares non-atomic reference-counted state without a permitted transfer.

Positive controls must include valid annotated runtime helpers and safe wrappers.
The conformance matrix must cover both native architectures and the Go oracle.
Current bounds, ownership, arithmetic, and nullable-value behavior must remain unchanged.
Every rejected source must produce a stable diagnostic before executable output.

## Panic and abort policy

Current bounds failures print their defined cause and terminate with exit status 134 on native Linux.
Current checked arithmetic returns a value instead of an exception.
The design preserves both behaviors.
It introduces no unwinder and no implicit recovery from corrupted runtime state.
Signal handlers and crash reports require allocation-free failure paths under SEC-021.

## Evidence and release limits

Normative examples prove specific observations, not whole-language soundness.
Compile-fail tests cannot prove a complete alias or lifetime model.
Self-host fixpoints cannot exclude a stable miscompile.
Sanitizers cannot certify the absence of all memory errors.
Physical hardware tests cannot certify semantic safety.

The selected design preserves Perceus ownership and total integer arithmetic.
It adds an explicit unsafe boundary through the coordinated migration above.
Both checkers enforce that boundary as `E095`.
No release must describe this design as an implemented safe-code guarantee.
