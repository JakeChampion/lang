# Translation validation

Status: [reference] Four parts of the compiler are validated: strength reduction
(`reduce_strength_ex` in `compiler/ir.fern`, #5543), the removal of bounds
checks (`compiler/ssabounds.fern` and `compiler/semversion.fern`, #13514), the
machine SSA passes that keep the effects (#22789), and eight passes of the semantic
graph (#22575). "Removed bounds checks", "Machine SSA" and "Semantic graph" below
have the last three. The other sections are about strength reduction.

The e2e corpus, the fixpoint and the differential oracles find a miscompile
only when some test runs the input that triggers it. Translation validation
proves each rewrite the compiler makes equivalent to the code it replaced, for
every input, with an SMT solver, in the way LLVM's Alive2 checks InstCombine.
A counterexample is a concrete entry state on which the two versions disagree.

## How it runs

1. `FERN_DEBUG_TV_DUMP=strength` makes the compiler write every op list the pass
   rewrote to stderr, before and after (`tv_dump` in `compiler/ir.fern`). Each
   op is written with all of its fields, so two dumped ops are equal exactly
   when their lines are.
2. `internal/testing/tv` reads the dump back (`Parse`), pairs up the differing
   straight-line runs (`Split`), writes each pair's equivalence as an SMT-LIB
   bit-vector query (`Encode`), and runs the queries through Z3 (`Prove`).
   `unsat` is a proof; `sat` comes back with the solver's model
   (`Counterexample`).
3. `TestDifferential_TranslationValidationStrength` (`internal/testing/e2e`)
   compiles fernsmith programs with the dump on, proves every distinct run
   once, and fails on a counterexample, a solver timeout, or a run whose
   stack shape or value widths changed. It also fails when it proves nothing,
   so a dump that stops appearing cannot pass silently.

Z3 is a test dependency only, pinned in `mise.toml`. Nothing the compiler or a
compiled program does runs it.

```
FERN_TV_SEEDS=2048 go test -run '^TestDifferential_TranslationValidationStrength$' ./internal/testing/e2e/
go test ./internal/testing/tv/
```

## The model

The model covers the integer fragment of `docs/INTEGER-SEMANTICS.md` at 32 and
64 bits:

- constants (`const_i32`, a decimal `const_i32_text`, `const_i64`)
- `add` through `shr_u`, and the comparisons (`eq` through `ge_u`)
- `not` (`eqz`)
- `int_extend` and `int_wrap`
- `int_cast` to `i32`, `u32` and `u8`, and `u32_wrap`
- `load_local`, `store_local`, `tee_local` and `drop`

An op whose width is not 0 or 64 is outside it. Inside it, arithmetic wraps, a
shift count is masked to the width, `x / 0 == 0`, `x % 0 == x`, and
`MIN / -1 == MIN`. The 32-bit meaning is the one `wasm_ir.fern` emits, where an
i32 value is 32 bits wide. The native backends keep i32 values in 64-bit
registers, and the high half of those registers is not part of the IR's
meaning. Signedness is in the op kind (`div_u`, `lt_u`), so an op's `unsigned`
flag is not modelled.

Every other op is a **barrier**. `Split` cuts both op lists at their barriers
and requires the two barrier sequences to be identical. It then proves each
pair of differing runs between barriers equivalent as a state transformer.
The input state is an arbitrary entry stack (`s0` is its top) and an arbitrary
value in every local (`l<n>`). The claim is that both runs leave the same
stack and the same value in every local either run wrote. Each run is proved
for any input state, and the barriers are the same ops applied to the same
state, so the whole rewritten function is equivalent to the original.

A run's input takes its width from its first use; the source side is
well-typed, so that is the real width.

## What it does not check

- **A pass that changes a barrier.** `Split` reports this and does not
  validate it. Strength reduction never changes a barrier, so the oracle
  fails if it does. Passes that do change barriers (the fold's branch pruning,
  dead-code elimination) need control flow in the model first.
- **Facts from outside the run.** Each run is proved for every input state,
  so a rewrite that depends on what an earlier barrier established (for
  example const-propagation across a `block`) would be refuted even when it
  is sound. Strength reduction is local and does not depend on such facts.
- **Floats, pointer-width ops, memory and calls.** These ops are barriers.
- **A width introduced only on the after side.** If a pass makes the after
  side read an input at a width the before side never fixed, the model
  accepts the width the after side reads. The IR verifier
  (`FERN_IR_VERIFY`) is the gate for typing.

## Measurements

On 2026-10-15, 2048 fernsmith programs and the stdlib code they reach gave
940 distinct rewritten runs. All 940 were proved, in 97 s on a 4-core
container.

To check that the oracle detects a real bug, a planted rewrite of signed
`x / 2^n` to `x >> n` was added to `strength_rewrite`. This is the rewrite the
pass deliberately refuses, because `div_s` rounds toward zero and `shr_s`
rounds toward negative infinity. The oracle refuted it on seed 9 of 256, with
a model in which the dividend is negative and not a multiple of 8.

## Removed bounds checks

`FERN_DEBUG_TV_DUMP=bounds` makes the compiler write each function that has
less checks after a pass (`compiler/boundsdump.fern`). A **claim** is an access
that lost its check, or a part of it. The dump has the graph after the pass and
the claims, and not the reasons of the pass.

| Name in the dump | The pass |
| --- | --- |
| `indices` | An index with a proof that it is in range |
| `sign` | An index with a proof that it is 0 or more, which keeps the test of the length |
| `group` | One check for some accesses near each other |
| `version` | A copy of a loop with no checks, after one test before the loop |

`internal/testing/tv/bounds.go` reads the dump and writes Horn clauses for each
claim. Each block has one relation over the numbers that the claim needs: the
values of integers, the lengths of arrays and strings, and a lower and an upper
bound of the elements of an array of integers. Z3 finds an invariant for each
loop (`sat`, the claim is proved), or a path to an access out of range
(`unsat`, the claim is refuted). It can also reach its time limit, and then the
claim is undecided. Arithmetic wraps, as in `docs/INTEGER-SEMANTICS.md`.

The clauses of a claim take each access before it as in range. This is sound
when each claim of a function is proved. The first access of a run that is out
of range is a claim, because each other access has its check. Each access before
it is in range. Thus the clauses of that claim have a path to the failure.

An instruction that the model does not have gives any value of its type. This
can make a proof fail. It cannot make a false claim true.

The model has these assumptions:

- **A fact from a different function.** The passes use what each caller gives
  to a function, what a function gives back, and the lengths that a field of a
  record can have. The dump has these as `fact` lines. The prover takes them as
  true, and does not prove them at the calls.
- **The lengths of the runtime calls.** `__alloc_i32(n)` gives `n` elements or
  stops the program. A copy for one owner, and a fill of a range, keep the
  length.
- **The copy test of a loop version is the code that it is.** The prover reads
  the instructions of the test. It does not know what the pass wanted to test.

The tests are in `internal/testing/e2ecompiler`:

- `TestSelfHostRemovedBoundsChecksProved` proves each claim of the programs of
  the range proof differential. An undecided claim is a failure.
- `TestSelfHostKeptBoundsChecksNotProved` puts a claim on a check that the
  compiler keeps because the access can fail. The prover must refuse it.
- `TestSelfHostRemovedBoundsChecksOfPrograms` reads `examples/pigz` and
  `examples/rg`. A refuted claim is a failure. An undecided claim is not, and
  the log has the number. On 2026-12-27, Z3 proved 538 of 559 claims of pigz and
  973 of 995 claims of rg with a limit of one second for each try. It refuted none.

`internal/testing/tv` has tests of the clauses on small graphs. They include a
loop that is out of range only in its second turn.

## Machine SSA

`FERN_DEBUG_TV_DUMP=ssa` makes the compiler write the graph of a function before
and after each pass that changes it (`compiler/ssadump.fern`). The hook is the
one that `FERN_DEBUG_CHECK_PASSES` uses (`compiler/passcheck.fern`). Use
`-jobs 1`, because parallel processes mix their lines.

`internal/testing/tv/ssaprove.go` proves a pass that keeps the calls and the
stores. A value keeps its number across a pass. The prover finds, for each value
of the two graphs, how many low bits are equal: 64, 32, 16, 8 or 0. It starts
with 64 for each value, and lowers a level that Z3 does not prove, until no
level changes. Then each loop turn gives the levels that the next turn needs.

These parts must then be equal:

- each branch condition and each returned value
- the order of the effects (calls, stores and checks), and each operand
- the instructions that do not change, with the same operands

An operand needs only the bits that the code reads. A 32-bit store reads 32
bits, and a call reads 64. A comparison or a 32-bit index has its own count.

Z3 gets a query with the definition of a value to a small depth, and then with
larger depths. Each value below that depth is an unknown number with its level
and its interval (`internal/testing/tv/ssaspan.go`). An operation that the model
does not define is a function with no known result: equal operands give equal
results.

A load gives the bytes at its address, after the last effect that can change
them (`internal/testing/tv/ssamem.go`). That effect can be in an earlier block.
So a pass can move a load to each place that no such effect separates from the
old one. The prover uses this only for a pass that keeps the blocks and the
branches.

A checked access becomes a check and an access without one. A pass can then move
the load of the length, or share it between two checks.

Floats and lanes have a meaning too (`internal/testing/tv/ssafloat.go`):

- The arithmetic of two floats is a function with no known result, with one
  fact: a product with 2 is the sum of two equal operands.
- The model holds an `f32` as the `f64` of the same value, in a register of each
  precision. So a value keeps its number when a pass makes it single.
- An operation on two `f32` values is the `f64` operation and a round. This is
  correct because an `f64` has more than two times the digits of an `f32`.
- A lane register has two halves of 64 bits. A scalar in a float register is its
  own low half.

A pass can also change the blocks and the branches
(`internal/testing/tv/ssaflow.go`). The two graphs then start in one block that
they share. Each graph goes along a path to the next block that they share. The
prover looks at each pair of such paths:

- Z3 shows that no input takes the two paths, or
- the two paths end in the same block, or each returns the same value. They have
  no effect, and each phi of that block gets equal values.

These steps then make the two executions equal from the entry on. A pass can put
a block at the end of the one before it. The prover cuts such a block in two
again, so that the effects stay in their blocks.

The model has these assumptions:

- **The types of values from outside.** A parameter, a load and the result of a
  call are in the range of their type, as the calling convention says. The first
  graph of a function gives these ranges.
- **A value in a 32-bit test is no address.** A value that a test compares with a
  constant other than 0 is a number of 32 bits.
- **Memory has separate boxes.** A check changes nothing. A store to a fixed
  offset of a box changes only the bytes at that offset, in each box. A store of
  an element changes no length, no header and no field of a record. Each store
  to an address from arithmetic can change all memory.
- **A call changes no field of a record that is there before the call.** A value
  does not change, and the compiler uses a record again only when no other value
  holds it. A call can change each other word.
- **The bits of a NaN are not specified.** `docs/FLOAT-SEMANTICS.md` says this. So
  the model can give a NaN different bits than the processor does.
- **An access is in range.** An access with no check is in range, because
  "Removed bounds checks" proves it. A length is below 2^31. The function
  indexes only arrays and strings, so their length words are lengths.
- **The effects stop the program in the same way.** A failed check stops it. The
  code after a check can use what the check shows.

The prover compares values. It does not show that the address of a moved load is
an address that the program can read.

Z3 has a limit on its work for each query, so a slow machine gives the same
answer. A change that Z3 does not decide is not proved, and the tests fail.

The tests:

- `TestSelfHostSSAPassesProved` (`internal/testing/e2ecompiler`) proves each
  change in a sample of the conformance programs, in pigz and in the stdlib code
  that they reach. Each validated pass must have a proof.

  The test then puts faults in the graphs after each pass. A fault changes one
  operation or one constant, or a branch goes the other way. The prover must refuse at least half of the faults
  of each pass. A fault can have no effect, and the log shows each of these.
- `TestDifferential_TranslationValidationSSA` (`internal/testing/e2e`) does the
  proofs for fernsmith programs. `FERN_TV_SSA_SEEDS` sets the number of programs.
- `TestSSAPassTable` (`internal/testing/tv`) fails when a pass has no row in the
  table below.

On 2027-01-02, Z3 proved 4070 of the 4090 changes of the first test. The other
20 change a store or a call, and the model does not have them. In 512 fernsmith
programs it proved each change that the model has.

### The passes

A new pass needs a row. A pass that is not validated has the reason.

| Pass | State | Reason |
| --- | --- | --- |
| `and-identities` | validated |  |
| `bit-fields` | validated |  |
| `bool-joins` | validated |  |
| `bool-selects` | validated |  |
| `byte-pushes` | not validated | It removes a call or a store, or changes its form. |
| `byte-stores` | not validated | It removes a call or a store, or changes its form. |
| `conditional-operands` | validated |  |
| `constant-phis` | validated |  |
| `constant-switches` | not validated | It makes a new block. |
| `decided` | validated |  |
| `entry-homes` | validated |  |
| `extended-indices` | validated |  |
| `extended-reads` | validated |  |
| `f32-round-trips` | validated |  |
| `field-loads` | validated |  |
| `fold-constant-operations` | validated |  |
| `fold-extensions` | validated |  |
| `fold-identities` | validated |  |
| `fold-offsets` | validated |  |
| `forwarding-phis` | validated |  |
| `fresh-boxes` | not validated | It removes a call or a store, or changes its form. |
| `fuse-and-not` | validated |  |
| `fuse-carries` | validated |  |
| `fuse-low-bits` | validated |  |
| `fuse-rotates` | validated |  |
| `group-checks` | validated |  |
| `group-wraps` | validated |  |
| `guarded-home` | not validated | It runs after register allocation, and depends on the registers. |
| `hoist-constants` | validated |  |
| `hoist-invariants` | validated |  |
| `hoist-lengths` | validated |  |
| `hole-addresses` | not validated | It changes the blocks or the branches. |
| `hole-cells` | not validated | It changes the blocks or the branches. |
| `inert-counts` | not validated | It removes a call or a store, or changes its form. |
| `joined-compares` | validated |  |
| `known-tests` | validated |  |
| `lane-addresses` | not validated | It removes a call or a store, or changes its form. |
| `lane-counts` | not validated | It removes a call or a store, or changes its form. |
| `lane-identities` | validated |  |
| `lane-indexes` | not validated | It changes a lane load into a form that the model does not have. |
| `lane-limits` | not validated | It removes a call or a store, or changes its form. |
| `lane-shuffles` | validated |  |
| `lane-wraps` | validated |  |
| `lift` | not validated | It is the first graph, so it has no graph before it. |
| `literal-counts` | not validated | It removes a call or a store, or changes its form. |
| `literal-eqs` | not validated | It removes a call or a store, or changes its form. |
| `literal-lengths` | not validated | It removes a load of a literal, and the model does not know the bytes of a literal. |
| `loop-home` | not validated | It runs after register allocation, and depends on the registers. |
| `loop-index` | not validated | It runs after register allocation, and depends on the registers. |
| `low-wraps` | validated |  |
| `mask-selects` | validated |  |
| `merge-dominated` | validated |  |
| `merge-duplicates` | validated |  |
| `product-operands` | validated |  |
| `prune-dead` | validated |  |
| `range-branches` | validated |  |
| `range-selects` | validated |  |
| `replaced-splats` | validated |  |
| `return-calls` | validated |  |
| `select-branches` | validated |  |
| `self-compare-identities` | validated |  |
| `self-compare-phis` | validated |  |
| `self-compares` | validated |  |
| `shape-loads` | validated |  |
| `shared-lengths` | validated |  |
| `shared-static-boxes` | not validated | It removes a call or a store, or changes its form. |
| `shifted-operands` | validated |  |
| `shifted-products` | validated |  |
| `signed-conversions` | validated |  |
| `singles` | validated |  |
| `sink-loads` | validated |  |
| `slot-calls` | not validated | It removes a call or a store, or changes its form. |
| `split-spilled` | not validated | It removes a call or a store, or changes its form. |
| `split-tokens` | not validated | It makes a new block. |
| `static-boxes` | not validated | It removes a call or a store, or changes its form. |
| `stride-pointers` | not validated | It removes a call or a store, or changes its form. |
| `sum-access` | validated |  |
| `sum-access-prune` | validated |  |
| `sum-offsets` | validated |  |
| `switch-chains` | validated |  |
| `thread-forwarding` | validated |  |
| `token-keeps` | not validated | It makes a new block. |
| `trivial-phis` | validated |  |
| `without-lines` | not validated | It removes only the line numbers, which have no effect. |
| `word-pairs` | not validated | It removes a call or a store, or changes its form. |
| `word-pushes` | not validated | It removes a call or a store, or changes its form. |
| `zero-splats` | validated |  |

## CI

- `test-e2e-selfhost`: the three tests of removed bounds checks, and the test of
  the machine SSA.
- `test-e2e-differential`: 256 seeds per PR for strength reduction and 32 for the
  machine SSA, split across that lane's shards.
- `nightly-fuzz`: the whole 2048-seed window for strength reduction and 512 seeds
  for the machine SSA. The window moves forward each night.
- `test-units`: `internal/testing/tv`'s own tests. They prove every rewrite in
  the strength table, and refute the rewrites the pass must not make.

## Widening

Widen the model only when a pass needs it. `fold_const_binaries` is the
natural next pass: its constant folding is already inside the fragment, and
its branch pruning needs `if`, `br` and `brif` modelled across runs.

## Semantic graph

The passes of the semantic graph run before the lowering to the op list, so
each target gets their result. `FERN_DEBUG_TV_DUMP=sem` makes the compiler write
the graph of a function before and after each pass that changes it
(`compiler/semdump.fern`). Use `-jobs 1`. The dump also has the names of what each
function calls.

`ParseSem` (`internal/testing/tv/sem.go`) gives each change as a change of the
machine SSA, and the same prover then examines it. A value of the semantic graph
is whole: no instruction changes an array, a record or a string that is an
operand. There is one exception. Some builtins write a number into an array that
is there. So the model has four kinds of instruction:

- The result comes from the operands only. Examples are a field of a record, a
  length and a new record.
- The result also comes from the numbers in the arrays. An example is a read of
  an `i32[]`.
- An effect that can write a number into an array.
- Each other effect.

A read with a check becomes the check and a read without one. An operation on
integers becomes the operation of the machine SSA, and a cast that wraps the
result to its type. So the prover knows its number. Each value is in the range of
its type.

The prover finds the functions that can write from the calls in the dump. It has
a list of the builtins that do not write. A builtin that is not in the list
counts as a writer, so a new builtin cannot make a proof wrong.
`compiler/semwrites.fern` has the list that the compiler uses, which is the
opposite one: it names the builtins that write. The two lists are separate, and
the prover found the builtins that the list of the compiler did not have (#22948).

The model has these assumptions:

- **A write changes only numbers.** A builtin that writes into an array changes
  no length and no element that is a reference.
- **Two failures are equal.** A check, and the builtins that give a new array,
  can only fail. The prover lets two of them change places. The program then
  stops in the same way, but the report can have the line of the other one.
- **The list of the builtins that do not write is correct.** A person made it from
  the documentation and the code of each builtin.

The base of a record update is an operand of the update in the model. The
compiler can use the storage of the base again, so the base must have a
definition. `FERN_DEBUG_CHECK_PASSES=1` examines this too.

The tests are `TestSelfHostSemPassesProved` (`internal/testing/e2ecompiler`), which
uses the programs and the faults of the test above, and
`TestDifferential_TranslationValidationSem` (`internal/testing/e2e`).
`FERN_TV_SEM_SEEDS` sets the number of fernsmith programs.

On 2027-01-02, Z3 proved each change of the eight validated passes to the compiler
itself: 7020 changes. It also proved each change to all the conformance
programs for x86-64.

| Pass | State | Reason |
| --- | --- | --- |
| `cell-take` | not validated | It changes the calls that read a cell. |
| `cse` | validated |  |
| `fold-constants` | validated |  |
| `hoist` | validated |  |
| `hoist-merged` | validated |  |
| `lent-rereads` | validated |  |
| `option-split` | not validated | It changes the calls. |
| `own-views` | not validated | It removes a call, or changes its form. |
| `prune` | validated |  |
| `sink` | validated |  |
| `sink-to-uses` | validated |  |
| `split-threaded` | not validated | It changes the calls. |
| `thread` | not validated | No test of it is there. |
