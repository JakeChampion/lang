# Typed IR and verifier audit

Status: [reference] audit record for [SEC-010](https://github.com/JakeChampion/lang/issues/13512), [SEC-011](https://github.com/JakeChampion/lang/issues/13513), and [SEC-012](https://github.com/JakeChampion/lang/issues/13514).
Parent: [security epic](https://github.com/JakeChampion/lang/issues/13502).

The record reads the compiler as it stands and names each check, each gap, and the evidence behind each claim.
The section "Changes in this record" has the changes that the audit made.

## The representations

The compiler carries a function body through three representations.

| Layer | Source | What a value carries |
|---|---|---|
| Semantic graph | `compiler/semsource.fern`, `compiler/ssasem.fern` | An SSA id with an exact `typeinfo.Type`, a parameter mode (`own` is counted, any other reference is borrowed, a scalar is a value), and an anchor to the arguments its result lives on |
| Ownership plan | `compiler/ssaunits.fern`, `compiler/ssarc.fern` | The retains, releases, moves, and reuse tokens the plan inserts, with each unit's owner on every path |
| Op stream | `compiler/ir.fern` | A kind tag, an immediate, a width, a signedness bit, and a string. `irverifyclass` gives the class of each operand and result, and `ireffects` the effects of each op |

The op stream is what every backend reads.
Its `Op` record has no type field. The kind, the width and the signedness bit of an op give the class of each operand and of the result (`irverifyclass.shape_of`).
The classes are a word, a 64-bit integer, a float and a lane value.
A pointer and an i32 have one class, because wasm32 has one type for the two.
The class of a local comes from the slot lists of the lowered body, which the wasm backend also reads to declare its locals.
Raw memory access is four kinds, `raw_load8`, `raw_store8`, `raw_load_ptr`, and `raw_store_ptr`, each with a width.
A call is `call_direct` with a callee name and an argument count, `call_indirect`, or `call_closure_direct`.
The atomic ops are `atomic_load`, `atomic_store`, `atomic_swap`, `atomic_add`, `atomic_and`, `atomic_or` and `atomic_cas`, each on one word at an address.
The text of the op has the width and the order (`compiler/atomics.fern`).
`atomic_fence` has an order and no word.
The runtime itself uses no atomic op, because it has one context per heap (`docs/RC-DESIGN.md`, section 2.1).
A trap is not an op of its own. It is a part of the op that makes the check, or a call to a runtime helper.
An array or string access traps unless its immediate holds the mark of a proof (`ir.in_bounds`).
That mark is the one provenance fact on an op: a pass over the typed graph showed that the index is in bounds.

`ireffects.effects_of` gives the effects of an op as a set: reads memory, writes memory, allocates, traps, has an order with another context or a device, changes a count, or calls.
An op with no rule has every effect. A call has every effect, except the count helpers `__fern_rc_is_unique` and `__fern_rc_inc`.

The semantic graph is where ownership and effects are explicit.
`ssasem.analyze` re-verifies every produced graph before it leaves the producer: the schema, then each operation's operand types and result type, through one `*_error` check per operation family (`parameter_error`, `copy_error`, `array_projection_error`, `record_construction_error`, `variant_test_error`, `dyn_narrowing_error`, `closure_error`, `call_value_error`, and the rest).
A producer mistake is an explicit refusal of the whole function, never a partial graph.

## The verifiers

Each verifier runs on the op stream of every function before a backend emits it, from `irverifygate.verify_or_refuse`.
A problem exits 70 and names the function, the op index, and the rule.

| Verifier | Checks | Negative tests |
|---|---|---|
| `irverify.verify_fn` | A frame that holds the parameters; a local index inside the frame; balanced `block`, `loop`, `if`, `else`, and `end`; an `else` only on an `if`, once; a branch depth with a target; a `call_direct` with a callee name, a non-negative count, and a count equal to the callee's parameter count; a non-negative count on `call_indirect` and `call_closure_direct`; on a `call_indirect` with a signature tag, a signature word, a tag of the form `w`, width letters, `_` and a result letter, and one letter for each operand the call passes | `main` and `gate_checks` in `compiler/drivers/irverify_run.fern` |
| `irverifystack.verify_stack_fn` | Every op finds its operands on the stack, and each operand has the class that the op reads: a store to a local, a return, the arguments and the result of a `call_direct` in the unit, the arguments, the code pointer and the result of a `call_indirect` with a tag, a raw or atomic access, a box or array access, arithmetic, a conversion, a branch condition and each lane op; a void scope leaves the stack where it found it; the then-arm and else-arm agree; the function does not fall off its end holding slots; unreachable code after a branch is not counted | `stack_checks`, `class_checks` and `typed_class_checks` in the same driver |
| `ireffects.optimize_ops` | Runs on each call of the op-list passes (`ir.optimize_ops`), before the other verifiers. The passes keep the writes, allocations, traps, ordered accesses, count changes and calls of each basic block, in their order, or they leave out the whole block. They never leave out the first block | `compiler/drivers/ireffects_run.fern` (`TestSelfHostIREffects`) |
| `irverifyrc.verify_rc_fn` | A reuse site's uniqueness gate, allocation token, and decline release name one donor; no call retains, releases, or moves the donor, or a local that copies it, through an argument on the reuse path between the gate and the reuse call; no donor box is claimed by two sites reachable from each other without a rebind. Where the donor's own local holds the token up to the reuse call, or is the token argument of the call, each path into the call must bring the box from the unique arm of a gate on that local, or bring null, with no count change after the gate. A reuse call whose token is the literal 0 claims no box. A path from the function entry brings null when the donor is not a parameter, because a local starts at zero. A resume that loads the donor from the task frame continues the path at each suspend that saves the donor to the same word with the same state, and the ops from that save to the suspend's return must not change the donor's count | `rc_checks`, `rc_held_checks` and `rc_resume_checks` in the same driver |
| `ssadeps.verify`, `ssasem` schema check, `ssaunits.verify_planned` | The SSA graph is well formed; the record and enum schemas agree; the plan's tokens are held on every path into a block or on none | `TestSelfHostSSAPhysicalRCRejects`, `TestSelfHostSSADependencyVerification*` |
| `rccertify.certify` | The emitted retains and releases balance per path, read back from the ops with no knowledge of the plan; exit 70 on a finding | `TestSelfHostRcCertify*`, the physical-RC driver |

The stack verifier skips a function that holds an op outside its arity table, and the compile-path gate counts the skip.
The corpus sweep in `TestSelfHostIRVerifyProvidedCorpusClean` holds that count at zero for the typed lowering's bodies.
On the compiler's own 9905 functions the count is zero.

## What the verifiers do not check

| Gap | Why | Consequence |
|---|---|---|
| A pointer against an i32, and an i32 against a narrower integer | One class holds them all | An op that reads an i32 as an address is accepted. The semantic graph is the gate for these types |
| The operands of an op with no rule | `irverifyclass.forms_of` has no entry for a kernel or host op, such as `write_file`, or for the fields of a `struct_make` | The stack verifier checks the number of the operands and not their classes. The result has no known class until a store to a local gives it one |
| A `call_direct` to a callee outside the unit | The index holds the unit's own declarations and the bodies that the lowering makes, such as a release function | A runtime helper or another unit's function is not checked at this gate, for its count or for its classes. Most runtime helpers are assembly that each backend writes, with no declaration to read. `asm_modload_run -verifyprovided` resolves callees over the whole import closure |
| The callee of a `call_indirect` | The value is known only at run time | The verifier checks the operands and the result against the tag of the call, and not the tag against the callee. Wasm checks the type at the call and traps. Under `-harden` a native call compares the signature word with the callee's stub (`docs/security/CFI.md`). Without `-harden` a native call has no check |
| Alignment of a raw load or store | The width is on the op and the address is a value | An ordinary `__load_*` or `__store_*` is valid at any address. A `__mem_*`, `__mmio_*` or atomic access must be aligned to its width, and that is the caller's obligation under `docs/security/UNSAFE-INVENTORY.md` |
| The place of a read | A pass moves the length of a string out of a loop, so a read has no fixed place in the effect check | A pass that moves a read across a write to the same memory is not found here. The differentials of the next section compare the results of such programs |
| Whether a block that a pass leaves out can run | The effect check has no value for a condition | A pass that leaves out a whole arm that can run is not found here. The first block is always held |
| The proof behind an in-bounds mark | The op holds the result of the proof and not the proof | `docs/TRANSLATION-VALIDATION.md` tells how a test checks the proofs of the graph passes. The effect check refuses an op-list pass that adds a mark |
| The provenance of a raw address | An address is a word | The bounds, the lifetime and the owner of a raw address are the caller's obligation (`docs/security/UNSAFE-INVENTORY.md`). `-sanitize` finds some violations at run time (`docs/SANITIZER.md`) |
| Dominance | Control flow is structured | Scope nesting and branch depth are the whole CFG rule |
| A reuse site whose gate the verifier does not find | The walk back from a carried reuse follows one fact of the form `local == const` from the then-arm of an `if`, so it does not take a path that the resume state of a function that can suspend makes impossible | The reuse site is skipped and counted. On an x86-64 compile of the compiler's own sources 0 of 3923 sites are skipped |

## Differential and translation validation

`internal/testing/tv` proves each rewrite of the strength-reduction pass with Z3, over every input state, between barriers.
Floats, pointer-width ops, memory, and calls are barriers, so the oracle covers integer arithmetic and not memory.
`TestDifferential_TranslationValidationStrength` runs it over the fernsmith programs of a seed window.

The same directory proves with Z3 that each bounds check that the compiler removes cannot fail ("Removed bounds checks" in `docs/TRANSLATION-VALIDATION.md`).
The facts that a proof takes from other functions are assumptions there.

`internal/testing/fernsmith` generates programs from a seed and shrinks a failing seed.
`TestDifferential_SelfHostX86_64` compares the self-host compiler with the Go interpreter on exit codes and output.
Half of the seeds run with a random pass configuration from `selfHostPassSwitches`: the reuse pass, inlining, array fusion, the scale and product kernels, and the range proofs can each be left out.
The range proofs are the check elimination of `compiler/ssabounds.fern` and the loop versions of `compiler/semversion.fern` (`docs/security/BOUNDS-AUDIT.md`).
That is the optimized-against-unoptimized comparison SEC-012 asks for, on exit codes and output, which includes a bounds abort's exit 134 and the checked-arithmetic results.
The lanes do not compare the trap's message or the faulting address.
`TestSelfHostConcurrentProgramsWithoutPasses` compares programs with workers in the same way, and it compares the cause line of an abort.

## Changes in this record

The IR verifier and the three pass re-checks it gates were off unless `FERN_IR_VERIFY` was set.
The test harness set `quiet` for every self-host compile, so a plain user compile ran without them.
The compiler's own self-compile measures their cost: 9905 functions, 90.9 s with every check and 93.3 s without, with byte-identical output.
They are now on unless `FERN_IR_VERIFY` is set to an off value.
`FERN_IR_VERIFY=1` adds the coverage line, `FERN_IR_VERIFY=quiet` is the default's spelling, and `FERN_IR_VERIFY=0` leaves every check out.

The arity rule accepted a `call_direct` with one argument fewer than the callee declares.
No commit message records why.
The compiler's self-compile and the self-host fixture corpus pass with the allowance removed, so the rule now requires the exact count.
The driver case that asserted the allowance now asserts the refusal.

The native leaf inliner (`ircore.splice_leaves`) put the locals of a callee into the caller without their classes.
It also set a float local and a 64-bit local to zero with an i32 constant.
The class check found it on the compiler's own sources. The inliner now records the class of each local and uses a zero of that class.
The class check and the effect check then accept each function of the compiler on x86-64 and arm64.

## Commands

```
FERN_IR_VERIFY=1 bin/fern -target x86-64-linux -embed build/embed -o OUT compiler/fern_main.fern
bin/fern -target x86-64-linux -embed build/embed -o OUT compiler/fern_main.fern
go test ./internal/testing/e2ecompiler -run 'TestSelfHostIRVerify|TestSelfHostIREffects'
FERN_SELFHOST_FIXTURES=1 go test ./internal/testing/e2e -run 'TestFernFixturesSelfHost(X86_64|Wasm|Arm64)$'
```

Host: Linux 6.18.44-fc-v165, Intel(R) Xeon(R) Processor @ 2.80GHz, Go go1.27.3, QEMU 8.2.2, wasmtime 46.0.1.
