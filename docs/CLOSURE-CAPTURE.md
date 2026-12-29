# Closure-capture semantics — the scalar/reference asymmetry

Status: [policy] shipped and enforced (E049); this document writes down the
contract the compiler and the interpreter must honour identically.
Date: 2026-07-06, revised 2026-07-20.

**2026-07-20 correction.** This document originally described capture as
by-VALUE for scalars — a snapshot taken at closure creation. That was the
pre-#2896 model and has not been the implemented behaviour for some time:
#2896 (scalars) and #5301 (pointers) deliberately moved every compiled
backend to by-REFERENCE to match the interpreter, which defines the
semantics. Verified unanimous across `-interp`, native x86-64, the
self-host x86-64 and arm64 backends (both AST and IR paths), and the
self-host wasm IR path. The E049 half of this document was always accurate
and is unchanged; only the by-value half was stale (#5479).

## The rule in one sentence

A closure captures the variables it reads from an enclosing scope **by
reference** — outer and closure share one cell, so a mutation on either
side is visible to the other — while whether writing the captured name
back is *allowed* still depends on whether the captured type is a scalar
or a reference.

## The two cases

**Scalar captures** — `i32`, `i64`, the unsigned widths (`u8`, `u32`,
`u64`, `usize`), `f32`, `f64`, and `boolean` — are **shared**, not copied:

- mutating the capture inside the closure is legal (the stateful
  "counter closure" works), and
- that mutation **is** visible in the enclosing scope, and a later change
  to the outer variable **is** visible inside the closure.

```
function make_counter(): () => i32 {
    let n: i32 = 0;
    return (): i32 => { n = n + 1; return n; };   // OK — shared cell
}

function main(): i32 {
    let n: i32 = 1;
    let f = (): i32 => { return n; };
    n = 99;
    return f();          // 99 — one cell, so the outer write is visible
}
```

The mechanism is `closureconv.BoxMutatedCaptures`: a local that is
captured by some closure AND assigned anywhere in the function — inside
the closure or in an enclosing scope — is rewritten into a 1-element heap
cell that both sides share. Gating the box on assignment *anywhere*
(rather than only inside the closure) is what makes capture cohesively
by-reference and symmetric in both directions.

**Reference captures** — `string`, arrays, `struct`, `enum`, tuples,
maps, and trait objects (`dyn`) — share the underlying buffer with the
outer variable (capture copies the *pointer*, not the pointee). So:

- reading the reference, or mutating *through* it where the type allows,
  observes the same heap value the outer scope sees, but
- **reassigning the captured name inside the closure is `E049`**. The
  rule closes one reference-cycle vector: a closure whose environment
  holds a pointer could be made to point back at a value that points at
  the closure. The reference-counting runtime cannot collect that cycle.

```
function f(): i32 {
    let s: string = "hi";
    let g = (): i32 => { s = "bye"; return 0; };   // E049
    return g();
}
```

The fix for a reference capture is to **return the new value from the
closure** instead of writing it back.

## Loop bindings

Each turn of a `for` loop binds its own loop variable. This is true for a loop over an array and for a loop over a range. A closure that a turn makes keeps the value of that turn:

```
let fs: (() => i32)[] = [];
for i in 0..3 {
    fs = fs.append((): i32 => i);
}
// fs gives 0, 1 and 2.
```

The body cannot assign the index of a range (`E091`), so the index does not change in a turn. A variable that the body assigns is one shared cell, as the rule above says. A closure that captures such a variable reads its last value.

The compiler steps a hidden counter for a range loop whose body makes a closure. The body then starts with `let i = counter`. A loop with no closure keeps its counter as the index. The Go interpreter gives the index a new cell after each turn. `TestRangeIndexCaptureIsPerTurn` and `TestSelfHostInterpRangeIndexCaptureIsPerTurn` hold the rule.

### The enclosing scope's store is `E049` too

The capture is shared, so the *enclosing* scope writes the same box, and what
it stores is checked there too (#8440). `g = f` where `f` captures `g` would
close `box -> closure -> env -> box`:

```
function main(): i32 {
    let g: () => i32 = (): i32 => { return 1; };
    let f: () => i32 = (): i32 => { return g(); };   // f's env holds g's box
    g = f;                                           // error[E049]
    return 0;
}
```

The rule is a TYPE-REACHABILITY test on the stored value, not on the variable:
a store is refused when its value's type can transitively hold a function —
directly, through an array / slice / tuple element, a struct field, an enum
payload, a `Map` value, or opaquely behind a `dyn`, a type parameter or an
associated-type projection. A value whose type cannot name a function can never
be the closure, so the by-reference rebinds this document exists to describe
stay legal:

```
let s: string = "a";
let f = (): i32 => { return s.len(); };
s = "bb";                    // OK — a string reaches no closure
```

One right-hand side is read by value flow instead: a closure **literal**, whose
captures the checker has just computed. A literal that captures neither the
target nor anything whose type could hold a closure has no edge back to the
cell, so swapping a captured callback on a flag stays legal:

```
let g = (): (string, i32) => { return ("abcd", 4); };
if (flip) { g = (): (string, i32) => { return ("z", 1); }; }   // OK
let h = () => g().1 + 38;
```

Every other spelling — an identifier, a call result, a container holding one —
is judged by its type alone, which over-approximates in the safe direction.

Measured against every `.fern` source in the repository — `examples/` (the
self-host compiler included), the stdlib, `conformance/` and `coreutils/`,
1128 files — and against the 11,810 inline Fern programs in the Go test
sources, the rule refuses nothing that was accepted before. The blunter rule
(refuse EVERY store into a boxed pointer capture) refuses 28 of those 1128,
`compiler/fern.fern` among them, so it would break the bootstrap.

Only a `let`-declared local gets a box, so only a `let` can close a cycle. A
captured **parameter**, a `let (a, b) = …` destructuring binding and a
match-arm binding are captured BY VALUE (`collectBoxedCaptures` requires a
`let` declaration), so rebinding one leaves the closure reading the value it
snapshotted — confirmed by running each: after `g = f` the call `g()` returns
the original closure's answer instead of diverging. They are not cycle vectors
and the rule does not touch them.

## The classification is `ast.IsPointerType`

The authoritative scalar/reference split is native's
`ast.IsPointerType` (`internal/syntax/ast`): it returns `true` for `string`,
array, slice, tuple, `struct`, `enum`, function, and `dyn`-trait types,
and `false` for everything else — which is exactly the scalar set above.
Note that every numeric width, including the unsigned ones, is a scalar;
`u8`/`u32`/`u64`/`usize` are **not** references and are freely
reassignable when captured.

## Resource consumption

A repeatable callback cannot consume a captured resource.
This rule also applies when its enclosing function receives that resource through an `own` parameter.
Both checkers report E051 for the consuming use.
The immutable data copy contract stays in effect for copyable captures.

A callback can consume a fresh local resource or an `own` callback parameter.
Each call then receives a separate resource.
A directly invoked closure literal can consume its capture during that invocation.
The outer scope retains its use-after-transfer checks.

The conformance cases `diag_e051_repeatable_closure_consumes_owned_capture` and `repeatable_closure_owned_inputs` cover these rules.

A `once` lambda is not repeatable (#16170).
Its type is `once (A) => B`, and a call consumes the closure.
So its body can consume a captured resource, as a directly invoked closure literal can.
A consuming use in the body moves the capture in the outer scope too.

The callee of a call of a `once` function must be an owned value: an `own` parameter or a local at its last use.
A borrowed callee is E051, and a second call is E050.
A plain function type is assignable to a `once` function type, but the reverse is E003.
The conformance cases `a_once_closure_owns_its_captures`, `a_once_function_type_in_a_generic_position`, `diag_e051_once_call_of_a_borrowed_function`, `diag_e050_once_function_called_two_times` and `diag_e003_once_function_where_a_plain_one_is_expected` cover these rules.

A callback must finish its resource reads before the owner consumes the resource.
Both checkers report E050 for direct local callbacks and simple aliases after a captured owner moves.
An argument cannot consume a captured owner that the call still needs.
This rule also covers callback literals and their captured callback aliases.
Selected callback values retain the captures of their `if`, `match`, and block results.
A local that holds a callback, such as a record with a callback field or the task of `async.spawn`, keeps the loans of that callback.
It is E050 as a call argument after the captured owner moves.
The captured owner can be an `own` parameter or a fresh local, and the local can get its callback from a function.
The cases `diag_e050_record_callback_uses_consumed_capture`, `diag_e050_spawned_task_uses_consumed_capture`, `diag_e050_factory_holder_uses_consumed_local` and `diag_e050_task_from_function_uses_consumed_local` cover this rule.

The loans stay with the callback when its holder goes through an `own` parameter or a function result.
A factory summary takes the result of a method of a built-in type, such as `append` of an array, as a holder of the callbacks of its receiver and its arguments.
The cases `diag_e050_callback_loan_kept_through_an_own_parameter` and `callback_in_an_owned_value` cover this rule.

The callback loan is one case of a general rule.
A local that is not plain value data keeps a loan of each lender that its value reads.
The value can be a field path, an element, the result of a declared method, a wrapper literal or a match binder.
For a method result, the lenders are the receiver and the borrowed arguments.
A use of the local after the consume of a lender is E050: `"h" borrows from "p", and is used after "p" was consumed`.
The use can be a receiver, an argument, a returned value or a field read.
The consume of a field path ends only the loans that read that field.
A copy of plain value data has no lender, and a read before the consume stays valid.
A read of a plain data field of the local is a copy also.

A local that takes the lender keeps the loan alive.
`let q = p;`, a literal that holds `p`, a for-each loop over `p` and a match that takes the payloads of `p` each move the value.
The loan then ends at the consume of that local.
`q = q.step();` keeps the value in `q`.
An assignment of a different value to a consumed `q` does not.
The call that consumes the lender can read the local in another argument, because the call has not started.
`unsafe { share_unchecked(v) }` gives an alias that has no loan.
The cases `diag_e050_borrowed_local_after_consume`, `diag_e050_method_result_after_consume` and `borrowed_local_loans`, and `internal/check/checker/testdata/borrowed_local_loans_cases.json`, cover this rule.
The rule has two limits.
A loan does not follow the lender through a call result, so `let q = p.step();` ends the loans of `p`.
A consume in a loop pass does not refuse a use that comes earlier in the next pass.

A fresh local can go to an `own` parameter after a callback has finished borrowing it.
Both checkers recognize a local callback whose uses are direct calls in its declaring block before the next access to the captured owner.
For example, after `let n = g();`, the assignment `h = renew(h);` can consume and replace `h` when this was the last call to `g`.
A callback declared inside a loop can meet this rule on each iteration.

An assignment can give a consumed owner a new value.
A callback or a holder that is declared before the assignment keeps the consumed value.
A use of it after the assignment is E050.
A new definition of the callback, or a declaration after the assignment, holds the new value.
A loop body that declares its callback makes the callback again in each pass.
So that loop can consume and assign the owner in each pass.
The reassignment cases of `internal/check/checker/testdata/callback_result_loans_cases.json` cover this rule.

A second proof lets the function read the owner between the lambda and its last call.
It applies to a function body of declarations, assignments, expression statements and returns, where each lambda is the value of a `let`.
Each use of the lambda must be a direct call before the first occurrence, after the lambda, that can end a value of the owner.
These occurrences are each assignment to the owner, the last occurrence before an assignment whose value does not read the owner, and the last occurrence of the owner.
For example, after `let n = read(h); let t = g();`, the assignment `h = renew(h);` can consume and replace `h`.
The `owner read` cases of `internal/check/checker/testdata/callback_result_loans_cases.json` cover this proof.

Reads that only evaluate a condition or a block statement do not extend the returned callback's captures.
It preserves repeated reads before cleanup and immutable data copies.
The cases `diag_e050_callback_uses_consumed_capture` and `callback_capture_lifetimes` cover this guard.

The result of a call of a function value is an owned value only when the type of the function value has an `own` result.
A callback can return a value that it captured, and a function type does not name the captures.
Thus `let a = f();` with `f: () => Handle` gives a borrowed `a`, and a consume of `a` is E051.
Write `() => own Handle` for a callback that returns a new value.
A lambda says so in its own result: `let make = (): own Handle => open();`.
The E051 diagnostic names the type to write.
A result of plain value data is a copy and stays owned.
The case `diag_e051_callback_result_holds_a_capture` covers this rule.

This guard does not establish complete capture lifetimes.
Callback factories and aggregate fields need a broader loan analysis.
A factory summary follows a binding with one definition only.
Shadowed bindings, deferred callbacks, and resource field paths have the same limit.
Issue #15328 tracks that remaining work.

## Cross-compiler parity

Both the native (Go) checker and the self-host (`compiler/checker.fern`)
checker must emit `E049` on exactly the same captures. This is pinned by
the checker-codes differential (`internal/testing/e2ecompiler/self_host_checker_codes_test.go`,
the `cap-assign-*` cases), which runs both checkers on each program and
asserts identical diagnostic-code sets, and by the native checker's own
`E049` cases (`internal/check/checker/checker_test.go`). The self-host
enforcement lives in `checker.fern`'s `e049_*` pass (`e049_is_ref` is the
type-name classifier that mirrors `ast.IsPointerType`).

### Known self-host limitation

The self-host `E049` pass is a lightweight standalone walk that does not
thread the full type environment, so it infers an **unannotated**
capture's type only from an obvious pointer-shaped *literal* init
(`let s = "x"`, `= [..]`, `= P {..}`, `= (..)`). An unannotated let bound
to a pointer-shaped **non-literal** init — a call or another identifier,
e.g. `let s = mk();` where `mk` returns `string` — is conservatively
treated as scalar, so a write-back capture of it is **not** flagged even
though native (with full inference) flags it. This is a soundness-safe
under-approximation (it never over-flags), and closing it needs the
standalone pass to gain init-expression type inference — tracked
separately, not a correctness hazard for the common annotated / literal
forms.

The enclosing-scope half of `E049` (#8440) is `e049_cell_stores` in the
self-host checker. Only the self-host checker implements E049 (#16331). It
judges the DECLARED type of the variable. A declared type that reaches no
function holds no function. An unannotated `let` is typed only when its
initialiser is a closure literal, the same under-approximation as the
paragraph above.

## Related

- `E048` (field immutability) and `E056` (array-element immutability)
  are the other two halves of the immutable-data-structures surface;
  together with `E049` they make reference cycles unconstructible, which
  is what the collector-free RC runtime rests on
  (`docs/IMMUTABILITY-MIGRATION-PLAN.md`). With fields, elements and
  `Cell[T]` payloads all closed, the capture box is the only mutable heap
  slot left, so both halves of `E049` are what carries the invariant.
- `E057` is the sibling rule for `Cell[T]` payloads (a cell over a
  reference type could likewise reconstruct a cycle).
- The write-only-scalar-capture *miscompile* is tracked separately as
  `#2850` / SH-057; this document specifies the *intended* rule, which is
  unrelated to that bug.
