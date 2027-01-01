# Ownership and view escape audit

Status: [reference] probe record for [SEC-004](https://github.com/JakeChampion/lang/issues/13506).
Parent: [security epic](https://github.com/JakeChampion/lang/issues/13502).

Each probe is a short program with one suspect pattern.
The first audit ran each probe through both checkers.
A probe that both checkers accept also ran natively under `-sanitize -g` with a heap array.
Since [#16331](https://github.com/JakeChampion/lang/issues/16331), only the self-host checker reports the ownership codes `E050` and `E051`.
The Go checker does not implement the ownership rules, and the conformance cases are the second check.
The probes live in the normative corpus where a rule was missing, and in this record otherwise.

## Refused by both checkers

| Pattern | Code |
|---|---|
| An owned parameter used after a consuming call in one branch of a loop | `E050` |
| Two consuming calls of one owned parameter in one expression | `E050` |
| An owned parameter stored in a struct literal, then consumed | `E050` |
| One owned parameter passed to two owned parameters of one call | `E050` |
| An owned parameter consumed inside a `for` body | `E050` |
| An owned receiver method called twice in a loop | `E050` |
| An owned parameter consumed, then returned on a later path | `E050` |
| An owned parameter moved into a struct argument, then used | `E050` |
| An owned parameter consumed in a match arm that does not diverge, then used | `E050` |
| A local array passed to an owned parameter | `E051` |
| A struct field moved out through a consuming call | `E051` |
| An array element moved out through a consuming call | `E051` |
| A slice of a local array returned | `E063` |
| A view of an array that is then updated | `E043` |

## Repaired in the self-host checker

A closure body that consumes a captured owned parameter moves it for the enclosing function.
The Go oracle refused a later use with `E050`.
The self-host checker discarded the closure's moves and accepted the use.
The ownership walk now propagates the closure body's moves and restores only the closure's own parameters.
The normative case is `diag_e050_closure_consumes_captured_owned`.

## Iteration over an owned parameter

A `for` loop over an `own` parameter borrows the parameter and does not consume it.
The function can use the parameter after the loop.
[MODE-LATTICE.md](../MODE-LATTICE.md) states the rule, and claim `ML-11` in [semantics.md](../../spec/semantics.md) pins it with the case `own_param_iterated_then_used`.

The first audit found that the two checkers did not agree on this pattern.
The Go oracle refused the later use with `E050`.
The self-host walk accepted it.
The rule follows the self-host walk for three reasons:

- Parameters borrow by default, and a loop reads its source.
- A `for` over a borrowed array also borrows the array (`RH-39`).
- The lowering keeps the value alive through the loop.

The case reads and appends to a scalar array after the loop.
It also appends to a struct array in an outer loop and a match.
It runs natively under `-sanitize -g` with balanced allocations.
A consuming call of the parameter inside the loop body stays refused with `E050` (`RH-32`).

## Accepted by both checkers, sound at run time

| Pattern | Observation |
|---|---|
| A `str` view of a borrowed string parameter returned inside a struct, with the argument a temporary | The view keeps its storage alive. The bytes survive eight same-size allocations. |
| A `str` view taken, then the owner reassigned | Same. The old storage stays alive for the view. |
| A closure returns a `str` view of its own local string | Same. The view keeps the local's storage alive. |
| A deferred action reads an owned parameter that a consuming call took before the return | The lowering keeps the value alive until its real last use. The sanitizer reports balanced allocations and no quarantined touch. |
| A closure captures an owned parameter, the function consumes it, then calls the closure | Same. The capture holds a reference, so the consuming call does not release the storage. |

The first three follow the view rule in [STR-VIEW-CONTRACT.md](../STR-VIEW-CONTRACT.md): a view keeps its storage alive.
The last two are permissive at the checker and sound in the lowering.
A stricter checker rule for them is a language decision, not a defect.

## Probes of 2026-11-28

The self-host checker ran these probes after #16331.

| Pattern | Result |
|---|---|
| A local alias of an owned parameter, then the parameter consumed, then the alias read | `E050` at the consume |
| A view of a borrowed array captured by a returned closure | `E082` |
| An owned parameter consumed inside the body of a `for` loop over it | `E050` |
| An owned parameter read after a `for` loop over it | Accepted, sound under `-sanitize -g` |
| An owned parameter appended to after a `for` loop over it | Accepted, sound under `-sanitize -g` |
| An owned struct array appended to after an inner loop, inside an outer loop and a match | Accepted, sound under `-sanitize -g` |

## Probes of 2026-12-02

| Pattern | Result |
|---|---|
| An owned parameter in an array literal beside a consuming call | `E050` |
| An owned parameter consumed in the condition of a value `if`, a match arm, or the right side of a logical operator, then used | `E050` |
| A nested closure that consumes a captured owned parameter, then a later use | `E050` |
| An owned parameter moved into a tuple or a record variant, then consumed | `E050` |
| An owned parameter moved into a positional variant (`E.A(xs)`, `Some(xs)`), then consumed | Was accepted. Now `E050` |
| A deferred call that consumes an owned parameter that the return reads | Accepted, sound: the deferred call runs after the return value |

A positional variant construction moved nothing in the ownership walk.
The walk treated it as a call with borrowed arguments.
It now walks the arguments as it walks the parts of a tuple.
The normative case is `diag_e050_variant_payload_moves_owned`.

## Probes of 2026-12-02, second round

| Pattern | Result |
|---|---|
| An owned parameter moved by a pipe, by a value `match`, or by a struct spread, then used | `E050` |
| An owned parameter passed twice to `own` parameters of one call | `E050` |
| An owned parameter consumed in a `while` body | `E050` |
| A handle moved into a tuple, an `Option`, a `Result`, a variant or a struct, then closed | `E050` |
| A slice of a local array returned in `Some`, `Ok`, a variant, an array literal, or through a generic identity function | `E063` |
| A closure that consumes its captured owned parameter, called twice | Accepted, sound: each call takes a new reference to the capture |
| A slice of a local array returned in a variant whose name another enum also declares | Was refused only by the late backstop, at the function. Now `E063` at the return |

The view walk found the payload type of a variant by its bare name.
An enum declared earlier can have a variant with the same name. The walk then read the payload type of that variant.
A `[T]` payload then looked owned, and a `str` payload got the `E063` text.
The walk now looks the variant up in the enum that the return type names.
The normative case is `diag_e063_variant_name_shared_by_two_enums`.

## Probes of 2026-12-02, third round

| Pattern | Result |
|---|---|
| An owned parameter moved by an assignment to a local, then consumed | `E050` |
| An owned parameter consumed in a `while` condition, a compound assignment, a value `if`, an `if let` scrutinee or a `let else` scrutinee, then used | `E050` |
| An owned parameter consumed before a labelled `break`, then used after the loop | `E050` |
| An owned parameter assigned to a local in each turn of a loop | `E050` |
| A closure that returns its captured owned parameter, then the parameter consumed | `E050` |
| An owned parameter given a new value after a consume, then consumed again | Accepted, sound |
| An owned parameter stored by a built-in `append` or `with`, then used | Was accepted. Now `E050` |

A built-in `append` or `with` borrowed its new element in the ownership walk.
An array literal moves its elements.
The lattice also admits `append` or `with` on an owned array with an owned element as an owned value.
Thus `close_all(ws.append(w))` closed a `Writer`, and a later `w.close()` closed it again.
The walk now moves the element of a built-in `append` or `with`, as for an array literal.
The normative case is `diag_e050_array_update_moves_owned`.

## Probes of 2026-12-07

| Pattern | Result |
|---|---|
| An owned parameter moved by a named argument, an f-string, an index, a guard of a match arm, an `assert`, a cast or a negation, then used | `E050` |
| An owned parameter consumed on one path of an `if`, a `match`, a loop with `break`, or a loop with `continue`, then used | `E050` |
| An owned parameter given a new value on each path that consumes it, then consumed | Accepted, sound |
| A handle moved into a field, a tuple or a closure, then closed through each name | `E050` or `E051` |
| A record, tuple, `Option` or `Result` that owns a handle, with the payload closed and the whole consumed | `E050` or `E051` |
| An array or a map of handles and a copy from `append`, `with`, `truncate`, `insert` or `remove`, with each closed | `E050` |
| A `[T]` view of an array in a local, a record, a tuple, a variant, an `Option`, an array or a map, read after a call consumes the array | Accepted, sound under `-sanitize -g` with a heap array: the view keeps the storage alive |
| A `[T]` view of a local array, read after the array gets a new value | Accepted, sound under `-sanitize -g` |
| A `[T]` view stored in an outer block, returned from a closure, or captured by a closure | `E063` or `E082` |
| A method with `own self` called two times on one owned parameter of a concrete type or of a `dyn` type | `E050` |
| A method with `own self` from a trait bound, called two times on an owned parameter of that type parameter | Was accepted until a call gave the function a type. Now `E050` |
| A method with `own self` from a trait bound, called on a borrowed parameter of that type parameter | Was accepted until a call gave the function a type. Now `E051` |

A named argument moves its value in parameter order, as [EVALUATION-ORDER.md](../EVALUATION-ORDER.md) states.
Thus `g(a = xs, n = xs.len())` is valid when `n` is declared before `a`.

The ownership walk found the receiver mode of a method by the name of the receiver type.
A receiver of a type parameter has no such name, so the walk treated the call as a borrow.
The walk refused the function only after a call gave the type parameter a concrete type.
A generic function with no caller in the program, such as a library function, was thus accepted.
The walk now reads the receiver mode from the traits that bound the type parameter.
The normative case is `diag_e050_bound_method_consumes_owned`.

## Probes of 2026-12-08

| Pattern | Result |
|---|---|
| An owned parameter passed two times to a function value, a function field, an array of functions, or a function result with an `own` parameter | `E050` |
| An owned parameter consumed by two deferred calls, or by a nested function that is called two times | `E050` or `E051` |
| An owned parameter consumed in an inner loop that a `break` ends, inside an outer loop | `E050` |
| An owned parameter given a new value on one path of a loop body only, then consumed | `E050` |
| A match binder, an `if let` binder or a tuple binder consumed, then the scrutinee consumed | `E050` |
| A loop variable of an owned array of handles passed to an `own` parameter | `E051` |
| A borrowed handle in a struct literal, a variant or an `Option`, then the holder passed to an `own` parameter | `E051` |
| A borrowed handle in an array or a tuple literal that is the argument of an `own` parameter | Was accepted. Now `E051` |
| A borrowed handle in an array literal, then the local passed to an `own` parameter | Was accepted. Now `E051` |
| An element of a local array in an array literal that is the argument of an `own` parameter | Was accepted. Now `E051` |
| A local from a built-in `append`, `with` or `truncate`, or from a map `insert` or `remove`, that holds a borrowed handle, passed to an `own` parameter | Was accepted. Now `E051` |
| A built-in update of an `own` binding with a borrowed value, or with an element of the binding itself | Was accepted. Now `E051` |
| A borrowed handle as the value of a map `insert` that is the argument of an `own` parameter | Was accepted. Now `E051` |

The ownership walk treated each array, tuple and map literal as an owned value.
A struct literal and a variant are owned only when each part that can hold a handle is owned.
Thus `close_all([w])` with a borrowed `w` closed a `Writer` that the caller kept.
The walk now applies the rule for a struct literal to each literal.

The last-use analysis had the same defect for a local.
An array literal was always a fresh value.
A local is now fresh only when each part of its literal that can hold a handle is fresh.
A local is admitted as owned when each such part is owned.
An owned part is a fresh value, an unpack, or an owned name at its last use that no loop reads again.
The variable of a `for` loop is such a name when the loop takes its array.

An element of an array or a tuple literal in the argument of an `own` parameter is now a move site.
Thus `close_all([w])` takes a local `w` at its last use, as `keep(Box { w: w })` does.

The rules apply only to a type that can hold a handle.
A literal of plain data stays an owned value, because each holder has its own reference.
The normative case is `diag_e051_literal_holds_a_borrowed_handle`.
The case `own_literal_takes_local_at_last_use` runs the valid forms.

The result of a built-in update holds what its receiver holds, and each new value.
The updates are `append`, `with`, `truncate` and `swap` on an array, and `insert` and `remove` on a map.
The last-use analysis treated each such result as a fresh value.
Thus a local that got `ws.append(w)` with a borrowed `w` passed to an `own` parameter.

A local is now owned only when the receiver and each new value are owned (`lu_update_parts`).
The rule for a part of a literal decides each one.
An assignment `ws = ws.append(v)` replaces its receiver, so the rule examines only `v`.
A new value that reads the name again, as in `ws = ws.append(ws[0])`, is not owned.
A self-update `T { ...c, f: c.f.append(v) }` replaces the field that it reads, so the same rule applies to it.

The ownership walk has the same rule for an assignment to an `own` binding (`ow_target_update_borrows`).
It also applies the rule for an array update to a map `insert` and `remove` (`ow_update_owned`).

The rule is strict: [#19891](https://github.com/JakeChampion/lang/issues/19891) has the decision.
A value that borrows from an element cannot go back in the array, not at the same index either.
A program must take the element out with `swap_at`, change it, and put it back.
`coreutils/du.fern`, `coreutils/pr.fern` and `coreutils/tail.fern` had the refused form and now use `swap_at`.

An element of a type parameter has the same rule as each other element ([#19905](https://github.com/JakeChampion/lang/issues/19905)).
A type argument can hold a handle, so `a = a.append(a[0])` on an `own` array of a type parameter is `E051`.
The builtin `a.swap(i, j)` exchanges two elements and stores no new value.
The rule permits it on each `own` array, and the sorts of `core/cmp` use it.
`std/pvec` builds the result of `to_array` in a local, so the result borrows from the vector.

The same change admits an assignment of a variant whose arguments are owned, such as `held = Some(d)`.
Before, only a declaration admitted it.

The normative case is `diag_e051_array_update_holds_a_borrowed_handle`.
The case `own_update_takes_owned_parts` runs the valid forms.

The loan facts gave the result of an update a loan of the name of each local that it stores ([#19906](https://github.com/JakeChampion/lang/issues/19906)).
Thus `ws = ws.append(w); w = open_writer(p)?; w.close()?;` made each later read of `ws` an `E050`, although the close ends the second value.
An update now takes a local at the last read of its value (`ocl_update_takes`).
Its result has the loans of the local and no loan of its name.

The case `own_update_moves_a_replaced_local` runs the valid forms.
The case `diag_e050_update_holds_a_local_that_is_closed_later` has the forms that stay refused.

The same rule applies to each position that stores a value in an owner ([#19914](https://github.com/JakeChampion/lang/issues/19914)).
The positions are a part of a literal, an argument of a variant or of `cell_new`, and a new value of a built-in update.
A local or an `own` parameter at such a position, at the last read of its value, moves into the owner.
The last-use keys have this read (`lu_stored`), and the loan facts give the owner no loan of the name (`ocl_stored`).
The case `own_stored_value_moves_a_replaced_local` runs the valid forms.

A literal that is not the last read of a local borrows from the local.
A later position can move the local into a second owner, and the walk did not record that move ([#19913](https://github.com/JakeChampion/lang/issues/19913)).
Thus `let seen = [w]; ws = ws.append(w); close_all(ws); seen[0].write("late")?;` wrote to a closed Writer.

The walk now records the move and the owner that took the value (`ow_local_moves`, `ow_take_operands`).
A use of the first literal after the end of that owner is an `E050`.
When no name holds the second owner, the value ends with the statement.
The normative case is `diag_e050_alias_is_used_after_the_owner_of_its_local_ended`.

An owner that such a position made could not give its value to an `own` parameter ([#19921](https://github.com/JakeChampion/lang/issues/19921)).
Three tests decided which local owns its parts, and each had a different set of initializers.
Thus `let pair = (w, 1); let (k, n) = pair; shut(k);` and `shut_cell(cell_new(w));` were an `E051`.

One test now decides it (`lu_owned_alias`).
A local declared one time outside a loop owns what its initializer gave it.
The initializer is an owned name at its last use, or a destructure of one.
It can also be a literal, a variant or a `cell_new` of owned values.

A destructure at the last use of such a local takes each part (`lu_unpack_source_owned`).
A read of one part takes that part (`lu_unpack_holder`).
A `cell_new` of owned values is an owned argument, as a variant is (`ow_is_owned_expr`).
The case `own_value_moves_out_of_its_holder` runs the valid forms.
The normative case for the forms that stay refused is `diag_e051_holder_gives_its_value_only_at_its_last_use`.

The walk did not record a destructure as a move of its source.
Thus `let seen = pair; let (k, n) = pair; shut(k); seen.0.write("late")?;` wrote to a closed Writer.
The last-use keys now have the source of a destructure at its last use (`lu_alias_take`).
The walk gives the loans of the source to the names that the destructure binds.

The result of `cell.get()` had no loan of the cell.
The type tag of a cell value does not give the type of its element.
Thus the kind test found no handle in the cell.
The program `let snap = cell.get(); shut_cell(cell); snap.write("late")?;` then wrote to a closed Writer.
A cell value with no element type can now hold each kind of handle (`ow_kinds_in`).
The normative case for the two is `diag_e050_alias_is_used_after_its_holder_gave_its_value`.

The result of `cell.replace(v)` was an owned value for each cell ([#19923](https://github.com/JakeChampion/lang/issues/19923)).
The last-use analysis took the result of each built-in method as a new value.
The walk took a `replace` in a match or a for-each as an owned value.
Thus `let c = cell_new(w); let old = c.replace(v); shut(old); w.write("late")?;` wrote to a closed Writer.

A built-in method result that can hold a handle now borrows from the receiver and the arguments (`lu_builtin_borrows`).
This rule applies to `get`, `get_or` and `values` of a map.

`replace` takes the content out of its cell, so its result is owned when the cell owns the content (`lu_cell_owns`).
A local cell owns its content when the local is an owned name.
Each `set` and each `replace` must give the cell an owned value.
No run can read a name that shares the content after the call.

The key of a `replace` that a match or a for-each takes carries `!`, and the walk reads that key.

A `replace` can be the argument of an `own` parameter or an `own` receiver (`lu_taken_arg`, [#22378](https://github.com/JakeChampion/lang/issues/22378)).
The statement must then not read the content before the `replace`, and no name in the statement can share the content.
A name that the code makes after the call has the new content only, so it does not share the old content (`lu_made_after`).
This is true for the one binding of a name, when the call is not in a loop.
The case `own_cell_gives_its_content_to_replace` runs the valid forms.
The normative case for the forms that stay refused is `diag_e051_cell_gives_its_content_only_when_it_owns_it`.

Three more tests accepted a value that a live local still named.
A literal argument lent nothing, so `same([w])` and `cell_new([w])` were new values.
A literal argument now lends what its parts lend (`lu_arg_may_borrow`).

An assignment `x = a` gave `x` the value of `a` when later code read `a`.
A `set` of a cell did the same.
The two now take a name only at the last read of its value (`lu_gives_value`).
The normative case for these forms is `diag_e051_built_in_result_borrows_from_its_receiver`.

A cell that is a parameter or a field is taken to own its content.
Thus a function with a borrowed cell parameter can take the content with `replace`.
A local cell that borrowed its content could go to such a function.
Thus `let c = cell_new(w); close_slot(c); w.write("late")?;` wrote to a closed Writer.

A local cell that borrows its content now cannot leave the function (`lu_cell_escapes`).
A cell borrows when `cell_new`, `set` or `replace` gave it a value that is not given for good (`lu_content_given`).
A value is given for good when it is owned or comes from the content of the same cell.
Each read of such a cell is an `E109`, but not the receiver of `get`, `set` or `replace`.
A lambda that reads the cell is an `E109`.
A `cell_new` that no local and no result gets needs a value that is given for good.
A result has the loans of the parameters, so a cell from a call that borrows is a cell that borrows.

The case `own_cell_leaves_the_function_with_owned_content` runs the valid forms.
The normative case for the forms that stay refused is `diag_e109`.

A function can store a borrowed parameter in a cell that it got: `function store(c: Cell[Writer], w: Writer): () { c.set(w); }`.
The checker accepts that store, and the cell then borrows from the stored value ([#19923](https://github.com/JakeChampion/lang/issues/19923)).
A `set` or `replace` gives the cell the loans of the stored value.
An assignment gives its loans to a local in the same way.

The checker records for each function which arguments its body stores in which cell arguments (`ocl_store_summaries`).
A call to such a function gives the cell argument the loans of the stored argument.
A use of the cell after the close of the stored value is an `E050`.
The cases are `diag_e050_cell_store_used_after_the_stored_value_closes`, `diag_e050_cell_store_through_a_call_used_after_the_value_closes` and `own_cell_store_read_before_the_stored_value_closes`.

## Limits

These probes are scoped evidence for the current Perceus and borrow implementation.
They do not prove a complete alias or lifetime model.
The runtime observations use one allocator and one target, x86-64 Linux.
