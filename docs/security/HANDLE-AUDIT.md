# Resource handle audit

Status: [reference] probe record for [SEC-008](https://github.com/JakeChampion/lang/issues/13510).
Parent: [security epic](https://github.com/JakeChampion/lang/issues/13502).

Each probe is a short program with one handle pattern.
Both checkers ran each probe.
A probe that both checkers accept also ran on the Go oracle, the self-host interpreter, native x86-64, and native arm64 under QEMU.
The probes that pin a rule live in the normative corpus as `RH-01` to `RH-05`.
The rest are in this record.

## The two handle kinds

A user-defined handle is a struct with a consuming close, written `function (own h: Handle) close()`.
The call-site rule `E051` admits a consuming call only on a fresh construction, on another `own` parameter, or on a local at its last use.
That rule gives the handle an affine discipline with no runtime cost.
A second close is refused at the first close.
A read after the close, and a use after a transfer to an `own` parameter, are refused the same way.

A built-in handle is a descriptor.
`Reader`, `Writer`, and `Dir` are handle types in the typed IR (`t_handle` in `compiler/semsource.fern`).
The reference-count lowering treats them as scalars (`semtypes.is_handle` in `compiler/ssarc.fern`).
Each one exposes its descriptor as the field `fd`, and `close` consumes its receiver.

`Socket` is the built-in handle of the socket API. `tcp_listen`, `tcp_listen_with`, `tcp_accept`, `tcp_connect_with`, `udp_bind`, `udp_bind_with`, `unix_listen`, `unix_connect` and `vsock_connect` return one. The other `tcp_*` and `udp_*` builtins borrow it, and `tcp_close` consumes it.
A descriptor with no handle type, such as a reactor or a timer, closes through `__fd_close`, which only an unsafe block can call.
A failed open returns a `Socket` whose `fd` is the negative error number.
At run time a `Socket` is a 64-bit word in compiled code and in the compiler's interpreter.
The low half is the descriptor number.
The high half is the close count that the runtime held for that number when the handle was made.
The close kernel of each target increments the count of a number.
Each builtin that borrows a `Socket`, and each read of `fd`, compares the two counts.
When they differ, the builtin gets the number -1 and returns the error of a bad descriptor, and `fd` reads as -1.
Thus a copy of a handle is refused after the descriptor closes, also when a new connection has the same number (#15049).
A task that waits on a socket puts the close count in its wait: `async.counted` writes the low 24 bits of the count in the interest word of the pair, and each driver ends the wait of a pair whose number closed before it blocks. `socket_close_wakes_a_parked_task` checks that the wait does not last to its deadline.
The Go interpreter gives each socket a number that it does not use again, so it needs no count.

A `Socket` does not convert to or from an `i32`.
Only `__socket_from_fd`, in an unsafe block, makes a `Socket` from a number.
`std/serve` uses it for a listener that `LISTEN_FDS` passes in, and the compiler's interpreter uses it for a guest socket.

The standard library, the tests and the examples hold each socket as a `Socket`.
A waiter such as `async.wait_any` still takes the descriptor number, which a `Socket` gives as its `fd`.

The `std/fetch` pool owns each socket that it dials, in a table of descriptor numbers.
A test `Transport` names a connection by an `i32`, and it cannot make a `Socket`.
The compiler's interpreter keeps a guest `Socket` as the same 64-bit word, because a guest `Cell` can hold a number but not a host handle.
A `resource R` declaration is the WIT import surface only.
Its `own R` and `borrow R` types erase to `i32`, and no standard library type uses them.

## Refused by both checkers

Each row is a user-defined handle with a consuming close.
Both checkers report the same code at the same position.

| Pattern | Code | Case |
|---|---|---|
| A local closed twice | `E051` | `diag_e051_handle_closed_twice` |
| A field read after the close | `E051` | `diag_e051_handle_read_after_close` |
| A use after a transfer to an `own` parameter | `E051` | `diag_e051_handle_used_after_transfer` |
| `defer h.close()` before or after a read of `h` | `E051` | this record |
| A close of a payload matched out of a borrowed array element | `E051` | this record |
| A close of each of two fields of one local struct | `E051` | this record |
| A close of a field of a borrowed parameter | `E051` | this record |
| A close of a field of an `Option` payload from a borrowed parameter | `E051` | this record |
| A close after a closure captured the handle | `E051` | this record |

## Accepted by both checkers and sound on every engine

| Pattern | Case |
|---|---|
| A close at a local's last use, a transfer to an `own` sink, and an `own` parameter that one branch closes and the other branch stores | `handle_transfer_closes_once` |

## The consuming built-in close

Before 2026-10-29, both checkers accepted a program that used a built-in handle after its close.
The engines then disagreed.

| Probe | Go oracle | Self-host interpreter, x86-64, arm64 |
|---|---|---|
| Open A, close A, open B, read through A | the read is refused | the read returns the bytes of B |
| Open A, close A, open B, close A again, read B | the second close is refused and B stays readable | the second close succeeds and the read of B fails |

The native engines pass the descriptor to the kernel, and the kernel reused it for B.
The Go oracle refuses because its descriptor table never reuses a number.
Neither engine implements a closed state on the handle.
These two probes are the use-after-close and double-close hazards that SEC-008 names.
Safe code reaches them today through `Reader`, `Writer`, `Dir`, and every `tcp_*` descriptor.

The accepted design in `docs/SAFETY-CONTRACT.md` requires a refusal when a resource handle escapes after close or ownership transfer.
The owner chose the direct implementation on 2026-10-29: the built-in `close` consumes its receiver in both checkers.
Both probes above are now refused at compile time for `Reader`, `Writer`, and `Dir`.
A `Socket` held as a `Socket` is refused the same way.

| Pattern | Code | Case |
|---|---|---|
| A struct literal of a built-in `Reader`, `Writer`, `Dir` or `Socket`, with or without a spread | `E099` | `diag_e099` |
| A second `tcp_close` of a `Socket` | `E051` | `diag_e051_socket_closed_twice` |
| A read of a `Socket` after its `tcp_close` | `E051` | `diag_e051_socket_used_after_close` |
| A second close of a built-in `Reader` | `E050` | `diag_e050_builtin_reader_closed_twice` |
| A write to a built-in `Writer` after its close | `E051` | `diag_e051_builtin_writer_written_after_close` |
| A function that returns `Some(h)` of a borrowed `h`, its result passed to an `own` parameter | `E051` | `diag_e051_variant_result_borrows_its_payload` |
| A local initialised from a call that returns its borrowed argument, passed to an `own` parameter | `E051` | `diag_e051_local_from_borrowing_call` |
| A local initialised from a call whose result cannot hold a handle, passed to an `own` parameter | accepted | `local_from_handle_free_call_is_fresh` |
| A local read out of a borrowed structure, passed to an `own` parameter at its last use, when its type cannot hold a handle | accepted | `local_read_from_borrowed_struct_moves_at_last_use` |
| A handle read out of a borrowed structure, passed to an `own` parameter at its last use | `E051` | `diag_e051_handle_local_read_from_borrowed_struct` |
| A fresh local that an assignment gives a borrowed handle, or an alias of a borrowed parameter, passed to an `own` parameter or consumed by a method | `E051` | `diag_e051_fresh_local_reassigned_from_a_borrow` |
| An assignment `x = f(x)` that passes a borrowed parameter, a for-each binding of a borrowed array, or a local set from a borrowed name, a field of one or an element of one to an `own` parameter | `E051` | `diag_e051_self_move_of_a_borrowed_handle` |
| An assignment `x = f(x)` that passes an `own` parameter, a fresh local, a local set from a fresh call or an alias of an `own` parameter to an `own` parameter | accepted | `self_move_of_an_owned_handle` |
| A record that a function makes from its borrowed `Writer`, used after the close of the `Writer` | `E050` | `diag_e050_handle_kept_by_borrowing_call` |
| The result of a function that returns its borrowed `Reader`, read after the close of the `Reader` | `E050` | `diag_e050_handle_returned_by_borrowing_call` |
| A result that holds a handle of another kind than the borrowed argument or receiver, used after the close of the argument | accepted | `handle_lent_only_to_a_result_of_its_kind` |
| A handle moved into the literal argument of a call, and a later call that borrows the local that the first call initialized | accepted | `owner_moved_into_an_argument_lends_through_its_holder` |
| A local that borrows a handle directly, used after the handle moved into another local | `E050` | `diag_e050_direct_borrow_after_owner_moved_into_holder` |
| A map that `insert` returns, or an array that `append` returns, used after the close of the handle it holds | `E050` | `diag_e050_handle_kept_by_builtin_map_insert`, `diag_e050_handle_kept_by_builtin_array_append` |
| A loan of a sibling field after a field move, a loan used before a field move, and a destructured local or a for-each variable consumed in a loop body | accepted | `handle_field_moved_beside_other_loans` |
| A built-in method result that cannot hold a handle, used after the close, and a close after the last use of the map that holds the handle | accepted | `builtin_method_lends_only_to_a_holder_of_its_kind` |
| An array that an assignment replaces after the close of its handle, used after the assignment | accepted | `handle_holder_reassigned_after_close` |
| A holder that an assignment replaces on one branch only, used after the branches join | `E050` | `diag_e050_handle_holder_reassigned_on_one_branch` |
| A record that an assignment gives a handle, updated from itself and used after the close of the handle | `E050` | `diag_e050_record_holder_assigned_a_handle` |
| A record that an assignment on one branch gives a handle, used after the branches join and the close | `E050` | `diag_e050_record_holder_assigned_on_one_branch` |
| A record that an assignment gives a handle on a branch that returns, used on the other path after the close | accepted | `record_holder_assigned_on_a_returning_branch` |
| A local that a loop body gives the loop variable over an array of handles, used after the close | `E050` | `diag_e050_handle_kept_through_loop_variable` |
| A local that a loop body gives the loop variable, used before the close, and a loop variable of plain data kept after the close | accepted | `loop_variable_lends_only_while_its_holder_is_used` |
| A name of a destructured let that holds a handle, used after the close | `E050` | `diag_e050_handle_kept_through_destructured_let` |
| The payload that `?` gives from a Result that borrows a handle, used after the close | `E050` | `diag_e050_handle_kept_through_try` |
| The handle that a closure returns from its captures, used after the close | `E050` | `diag_e050_handle_returned_by_closure` |
| A value of a declared type that holds a handle, returned by a closure from its captures and used after the close | `E050` | `diag_e050_declared_handle_returned_by_closure`, `diag_e050_record_returned_by_closure` |
| The handle of a declared type that a closure returns, used before the close, and a field of plain data read from it after the close | accepted | `declared_handle_from_closure_used_before_the_close` |
| A value of a declared type that a closure returns, used after the close, when only a module that does not declare the type has a consuming method for it | accepted | `a_consuming_method_of_another_module_makes_no_handle` |
| A value of a declared type that a closure returns, used after the close, when an impl in the module of the type inherits a consuming trait default | `E050` | `diag_e050_inherited_consuming_default_makes_a_handle` |
| The handle of a declared type in the result of a method, used after an argument moved into an `own` parameter of the method | accepted | `a_method_result_takes_no_loan_of_its_owned_argument` |
| A value that holds a closure over a handle, made by a built-in `append`, moved through an `own` parameter, returned by a function, or in the part of a tuple result that holds it, used after the close | `E050` | `diag_e050_callback_loan_kept_through_an_own_parameter` |
| A borrowed callback, a lambda, a declared function or an `own` callback in a value passed to an `own` parameter, a use of the value before the close, and a use after the close of a part of a result that does not hold the closure | accepted | `callback_in_an_owned_value` |
| A local that holds a call result with a cell of a borrowed argument, where the cell can hold a handle, passed to an `own` parameter | `E051` | `diag_e051_call_result_holds_a_borrowed_cell_of_a_handle` |
| A call result with a function value or a cell of plain data of a borrowed argument, passed to an `own` parameter | accepted | `a_call_result_with_a_function_value_or_a_data_cell_is_owned` |
| An `own` array of a type parameter that takes a copy of its own element, as in `a = a.append(a[0])` | `E051` | `diag_e051_generic_update_puts_one_element_in_two_places` |
| A call result with a cell of plain data of a borrowed argument, as an `own` result or a nested argument to an `own` parameter | accepted | `own_call_result_holds_a_cell_of_data_of_an_argument` |
| The `own` result of a callback, used after the consume of an argument that can hold a handle of its kind | accepted | `an_owned_callback_result_takes_no_loan` |
| A destructured name, the payload of `?` and the result of a closure, used before the close, and a destructured name of plain data or of another handle used after the close | accepted | `handle_holders_used_before_the_close` |
| A record built from some names of a destructured owned record, used after another name is consumed | accepted | `destructured_parts_move_with_their_owner` |
| A local with the value `T { ...b, f: b.f.append(v) }` of an owned `b`, consumed | accepted | `an_update_literal_takes_the_field_that_it_updates` |
| The name that `if let` or `let ... else` binds from a call that borrows a handle, used after the close | `E050` | `diag_e050_handle_kept_through_if_let`, `diag_e050_handle_kept_through_let_else` |
| A local that an `if`, a `match` or a block expression gives a handle, used after the close | `E050` | `diag_e050_handle_yielded_by_if_expression`, `diag_e050_handle_yielded_by_match_expression`, `diag_e050_handle_yielded_by_block` |
| The result of a generic call or of a method that returns a borrowed handle, used after the close | `E050` | `diag_e050_handle_returned_by_generic_call`, `diag_e050_handle_returned_by_method` |
| Each of these holders, used before the close | accepted | `handle_yielders_used_before_the_close` |

The rows for `diag_e051_variant_result_borrows_its_payload` and `diag_e051_local_from_borrowing_call` close two holes that the consuming close exposed.

A declared function lends each borrowed argument to its result, and a declared method also lends its receiver.
An argument lends only when the result type can hold a handle of a kind that the argument type can hold.
A type parameter, a callback and a type with no declaration can hold every kind.
Before this rule, a function could keep a borrowed `Writer` in the record that it returned.
A write through the record after the close went to the next file that took the descriptor number.
A variant constructor carries its payload, so its result borrows what the payload borrows.
A loop variable borrows what the array that the loop reads borrows, as a match binder borrows what its scrutinee borrows.
Each name of a destructured let borrows what the field or element of its initializer that it binds borrows.
It does not borrow the whole initializer, because the pattern moves the parts out or reads them from a value that the function cannot consume.
The payload that `?` gives borrows what its Result or Option borrows.
A closure can return a handle that it captures, so a handle that a closure call returns borrows what the closure and its arguments hold.
A built-in method, such as `Map.insert` or the array `append`, has no declaration.
It lends its receiver and each argument to a result that can hold a handle of their kind.
The methods that open a file or a directory under a `Dir` are fresh.

A local that an assignment gives a value keeps the loans of each of its definitions.
This applies when its type can hold a callback or a built-in handle, and a record with a handle field is such a type.
A loan that only an assignment gives counts at a use only when the assignment is on a path to that use.
A loan that an assignment in a closure gives counts at each use, because the walk does not see when the closure runs.
An assignment that does not read the holder replaces its whole value.
When a lender was consumed before such an assignment, and the new value does not borrow from it, the holder no longer borrows from that lender.
This end holds after a join only when each branch that runs on makes it.
A loop drops it for each holder that the loop body assigns or declares.

A generic type parameter can hold a handle after substitution.
An identity function retains that borrow in its result.
An index or a for-each over a generic array also retains the element borrow.
The probes `diag_e051_generic_result_identity`, `diag_e051_generic_result_index`, and `diag_e051_generic_result_for` pin these cases.
The probe `generic_result_owned_and_handle_free` retains owned transfers and copies of data without handles.

An associated function with no arguments produces an owned result.
It has no receiver or captured environment that can lend a handle.
This rule also applies through a generic trait bound.
The case `associated_factory_result_is_owned` checks direct calls and local results.
Associated calls with borrowed arguments still require the usual ownership proof.
A local value that shadows a type parameter keeps its own callable borrow contract.

A local initialised from a plain call is fresh only when the call's result borrows nothing at that site.
That rule applies only to a result that can hold a handle.
A number, a string, or an array of them cannot hold one, so two names for such a value cannot close a handle twice.
A match on a call follows the same rule as a local initialised from that call.

A declared struct or enum whose fields cannot hold a handle cannot hold one either.
At its last use, a fresh local passes to an `own` parameter.
An unpack or an alias of a fresh local passes too.
A local read out of a borrowed structure is none of these.

A fresh local stays fresh only while each assignment to it stores an owned value.
An owned value is a fresh value, an unpack, another fresh local, a payload a match took, or a self-update of the local.
A call whose result borrows from no argument but the local itself also stores an owned value, as in `o = settle(o)`.
An assignment of a borrowed value makes the local a second name for that value, so the local cannot move after it.

That local passes too when its type cannot hold a handle, because the move costs only a retain.
A `let`, an assignment and a `return` get the same answer.
A handle read out of a borrowed structure stays refused in all three.
The callee can close a handle that the structure still holds.

An assignment `x = f(x)` that passes x to an `own` parameter of f moves the value of x, although a later statement reads x.
The assignment gives x a new value before that read.
The move is accepted when the type of x cannot hold a handle, because the move is a copy.

Some values of x do not own their handle, so the move is refused:

- a borrowed parameter.
- a for-each variable of a borrowed array.
- a local that a `let` or an assignment gives a borrowed name, a field of one or an element of one.

The move is accepted for an `own` parameter and for each other local.
This rule does not examine a local that a call result sets (#19939).
`x = f(x)?` gets the same answer: on the error path the function returns before it reads x again.

## Admitted locals

Both checkers admit a local before it passes to an `own` parameter at its last use.
A name with more than one declaration is a fresh local when each of its declarations is fresh.
An unpack still needs an owner with one declaration, because the checkers count the field reads by name.
A local set from an `own` parameter at the parameter's last use is admitted when it is declared once and outside a loop.
Each later assignment to that local must be a fresh value.
The cases are `own_arg_redeclared_fresh_local_and_owned_alias` and `diag_e051_stale_redeclaration_and_reassigned_alias`.

## The defer rule and the field-move rule

A deferred consuming call runs at the function's exit, so it is the last use of the names it consumes.
The handle stays readable after the `defer` statement, and a second consuming use anywhere in the function is refused.
The rule admits a fresh local or an `own` parameter, mentioned once in the deferred call, outside a loop, and not captured by a closure.
A deferred mention holds its path until the exit: a bare mention of `q` holds every field, and `q.g` holds `g` alone.

A field moves out of a fresh local or an `own` parameter when it is passed to an `own` parameter at the path's last use.
Nothing after the call reads that path or uses the whole, and a sibling field stays owned.
Inside a struct literal based on the same name, the superseded-field rule decides instead.
A field of a borrowed parameter or receiver does not move, because the caller still holds the whole.

A local dies at a call when no path after the call reads it again.
The checker follows the statements after the call, through the blocks that hold it.
A `return` ends the path, and a `break` continues it after the loop it leaves.
A `continue`, or the end of a loop body, comes back to every use in that loop.

A loop's head runs again each round, and so does a loop inside a value block.
A local the loop body declares is fresh each round.
Both checkers compute the same answer: the Go side in `liveAfter` and the Fern side in `lu_live_after`.

A match on a local at its last use moves the payload into the arm, and each binding is a fresh local.
A match on a field path at the path's last use does the same.
A pattern binding of an owned scrutinee owns its payload, so a field of the payload moves out at the path's last use.
A pattern binding of a borrowed scrutinee lends its payload, and no field of it moves.

A for-each over an owned array binds each element owned.
The array is a fresh local or a field path at its last use, an `own` parameter, or a fresh call.
A for-each over a borrowed array lends each element.
An element whose type cannot hold a handle is a copy, so its binding passes to an `own` parameter at its last use.
A loop deeper than the binding of an owner runs a consuming call again on the same value, so the call is refused there.

A call to a function that never returns ends the path.
A move on that path does not reach a later round of a loop.
It also does not reach a join after a branch.
A name a match arm binds is declared afresh each round of the loop that holds the match.
A call that moves a field can read other fields of the same owner in its other arguments.
The move takes only the one field.

A consuming call can select a descendant of a field of an `own` parameter.
The enclosing field must be at its last use.
The proof uses an unchanged parameter, no whole-owner read, and one read of that field.

A `let` that reads a field of a fresh local or of an `own` parameter takes the field.
No other read of that field can be in the same run.
Nothing after the `let` reads the whole owner.
A mention of the owner before the `let` must end before the `let`.
A mention on a path that returns before the `let` is not in the same run.

A call that borrows the owner ends its borrow when it returns, unless it can keep the owner.
A call can keep the owner in a result that can hold a handle.
It can also keep the owner in a slot of another argument or of the receiver.
A slot is a cell whose payload can hold a handle.
A function value and a trait object can hold such a cell, so each is a slot.
The signature of the callee decides this, and its body does not.
An argument that is a handle with no cell, such as a `Writer`, keeps nothing.

A written lambda and a deferred action can run later than the place where they are written.
A mention in a lambda ends when the lambda ran for the last time.
The proof needs one local that holds the lambda.
Each mention of that local must be the callee of a call.
No run can go from the `let` to such a call.
The result of each call must be a type that cannot hold a handle.
A deferred action in a loop body runs at the end of each round.
A mention in it ends when the `let` is after the loop.
A deferred action outside each loop runs at the exit of the function, so its mention does not end.
A loop deeper than the binding of the owner runs the `let` again on the same value.
The `let` takes nothing there.

A result that no run uses after the `let` keeps nothing.
A local that holds a result is dead by the same rule as the owner.
Thus a chain of dead results is also dead.

A local that a loan reads keeps the loan until the value of the local ends.
A call that takes a field of the local ends that value.
A `let` that reads the local at its last use gives the value to the new local.
The value then ends when the new local, or a field of it, moves.
A cell from `cell_new` holds a loan of its argument, as a variant holds a loan of its payload.
A use of a loan after the end of its value is `E050`.

| Pattern | Code | Case |
|---|---|---|
| A deferred consuming close, then a read of the handle | accepted | `handle_defer_closes_at_exit` |
| Both fields of a fresh local closed, and both fields of an `own` parameter closed | accepted | `handle_field_closes_from_local` |
| Nested fields of an `own` parameter close at the enclosing field's last use | accepted | `handle_nested_fields_close_from_owned_root` |
| A close after a deferred close of the same handle | `E051` | `diag_e051_handle_closed_after_defer` |
| A field closed twice | `E051` | `diag_e051_handle_field_closed_twice` |
| A transfer of the whole after one of its fields moved out | `E051` | `diag_e051_handle_whole_used_after_field_close` |
| A deferred consuming close inside a loop | `E051` | `diag_e051_handle_deferred_close_in_loop` |
| An `own` parameter closed after a deferred close | `E050` | `diag_e050_owned_handle_consumed_after_defer` |
| A deferred consuming close of a handle a closure captures | `E051` | `diag_e051_handle_captured_then_deferred` |
| A close in a loop before a return, before a break, before a labelled break, and a close of a loop-local each round | accepted | `handle_closes_on_loop_exit` |
| A close before a `continue` | `E051` | `diag_e051_handle_closed_before_continue` |
| A close at the end of each round of a handle declared outside the loop | `E051` | `diag_e051_handle_closed_each_round` |
| A close in a loop's head | `E051` | `diag_e051_handle_closed_in_loop_head` |
| A match on a local at its last use, and on a field path, closes the payload | accepted | `handle_payload_closes_from_local_match` |
| A field of a pattern-bound payload closed, from an `own` parameter and from an `if let` on a fresh call | accepted | `handle_payload_field_closes` |
| Each element of a fresh local array, of an `own` array parameter, and of an array field of an `own` parameter, and a field of each element, closed in a for-each | accepted | `handle_elements_close_in_for_each` |
| A match that is not the local's last use, with the payload closed | `E051` | `diag_e051_handle_matched_after_payload_closed` |
| A field of a payload bound from a borrowed scrutinee closed | `E051` | `diag_e051_handle_payload_field_of_borrowed` |
| An element of a borrowed array closed in a for-each | `E051` | `diag_e051_handle_elements_closed_from_borrowed_array` |
| An element of a borrowed array with no handle, passed to an `own` parameter in a for-each | accepted | `own_for_element_of_borrowed_array` |
| A close in a loop by a call to a function that never returns, and a read after it on another path | accepted | `handle_consumed_before_a_call_that_never_returns` |
| A payload taken in a loop from a field of an unpacked local | accepted | `handle_payload_closes_in_loop_from_unpack` |
| A field closed by a call that reads other fields of its owner | accepted | `handle_field_closes_beside_other_field_reads` |
| A field moved by a call that reads the same field in another argument | `E051` | `diag_e051_handle_field_moved_beside_same_field` |
| Each field taken by a `let` after a call borrowed the whole owner, after a branch that returns, and in each arm | accepted | `handle_fields_taken_after_whole_read` |
| A field taken by a `let`, then a read of the whole owner | `E051` | `diag_e051_field_taken_then_whole_read` |
| A field taken by a `let` while a result of a call borrows the owner | `E051` | `diag_e051_field_taken_after_live_loan` |
| A field taken by a `let` after a call that borrows the owner, when no run uses the result after the `let`, also through a chain of calls | accepted | `handle_field_taken_after_dead_result` |
| A field taken by a `let` while a second call keeps the result of a call that borrows the owner | `E051` | `diag_e051_field_taken_after_live_result_chain` |
| A field taken by a `let` while a copy of a result of a call borrows the owner, or while a lambda holds that result | `E051` | `diag_e051_field_taken_after_copied_result`, `diag_e051_field_taken_after_result_in_lambda` |
| A field taken by a `let` while an alias holds the owner | `E051` | `diag_e051_field_taken_after_alias` |
| A field taken by a `let` while an earlier `let` borrows the same field | `E051` | `diag_e051_field_taken_while_field_borrowed` |
| A field taken by a `let` after a call that can keep the owner in a cell | `E051` | `diag_e051_field_taken_after_cell_store`, `diag_e051_field_taken_after_method_cell_store` |
| A field taken by a `let` after a call that has the owner and a function value as arguments | `E051` | `diag_e051_field_taken_after_function_value_call` |
| A field taken by a `let` after a call that has the owner and a handle with no cell as arguments, or as receiver | accepted | `handle_field_taken_after_slotless_call` |
| A field taken by a `let` after the last call of a lambda that reads the owner, or after a loop whose body defers a read of the owner | accepted | `handle_field_taken_after_last_run` |
| A field taken by a `let` before a later call of a lambda that reads the owner | `E051` | `diag_e051_field_taken_before_lambda_runs` |
| A field taken by a `let` while the result of a lambda that reads the owner is live | `E051` | `diag_e051_field_taken_after_lambda_result` |
| A field taken by a `let` after a `defer` that reads the owner, outside each loop or in the same round | `E051` | `diag_e051_field_taken_before_deferred_read`, `diag_e051_field_taken_in_round_of_deferred_read` |
| A field taken by a `let` in a loop deeper than the binding of its owner | `E051` | `diag_e051_field_taken_in_loop`, `diag_e051_foreach_field_local_inner_loop` |
| A receiver that reads a part of the value that an argument of the call moves | `E051` | `diag_e051_receiver_part_of_a_moved_argument` |
| Loans that end before an alias of the owner, or a field of the owner, moves | accepted | `handle_loans_end_before_the_move` |
| A field moved by a call while a result of a call borrows the owner | `E050` | `diag_e050_field_arg_after_live_loan` |
| A field moved by a call while an alias holds the owner | `E050` | `diag_e050_field_arg_after_alias` |
| A cell read after the move of the value that `cell_new` stored | `E050` | `diag_e050_cell_holds_consumed_value` |
| A cell read after the close of a value that `set`, `replace` or a call that stores its argument put in the cell | `E050` | `diag_e050_cell_store_used_after_the_stored_value_closes`, `diag_e050_cell_store_through_a_call_used_after_the_value_closes` |
| A cell read before the close of the value that a call stored in it | accepted | `own_cell_store_read_before_the_stored_value_closes` |
| An `@` name and a name of a part that can hold a handle, in an arm that takes an owned value | `E050` | `diag_e050_at_binding_and_a_part_take_one_handle` |
| An `@` name with names of parts that hold no handle, or an `@` name in an arm of a borrowed value | accepted | `an_at_binding_of_an_owned_value_binds_parts_of_data` |
| A loan of the owner read after an alias of the owner, or a field of the alias, moves | `E050` | `diag_e050_loan_after_alias_consumed`, `diag_e050_loan_after_alias_chain_consumed`, `diag_e050_loan_after_alias_field_consumed` |
| A callback that captures the owner, called after an alias of the owner moves | `E050` | `diag_e050_callback_after_alias_consumed` |
| A field of an `own` parameter closed by a call in a match tag whose arms all leave the statement | accepted | `owned_field_moves_in_match_tag` |
| An own parameter closed each round of a loop | `E050` | `diag_e050_owned_handle_consumed_inside_loop` |

The compiler reports each code. The Go checker does not report `E050` or `E051`.

## How the code that closes handles changed

| Shape | Change | Sites |
|---|---|---|
| A helper that closes a handle it was given | the parameter is `own` | the range helpers and the snapshot pipe helpers in `std/serve`, `BufWriter.close`, and the coreutils reader, writer and output helpers |
| A close of a handle stored in an array | `swap_at` takes it out first | `__tail_drop` and `__tail_advance` in `std/serve`, du, paste, split, sort |
| A struct whose handle field closes while the struct stays in use | the update that replaces the field comes first, then the close | od, tail, split, csplit |
| A reader variable that a loop reopens | the variable takes the standard-input placeholder after its close | cut, expand, fold, unexpand, tail |

A handle an `open_*` builtin returns borrows nothing from its path argument, so it is a fresh local.
A directory or a file opened under another directory (`Dir.open_dir`, `Dir.open_reader`, `Dir.open_writer` and their forms with a flag word) is fresh the same way.

## Callback results

A callback can return a handle that it captures without consuming that handle.
A borrowed callback can therefore lend a handle to a generic call result.
Both checkers retain that borrow through local aliases and helper returns.
An own callback parameter does not transfer ownership of its captures.

A scalar callback result remains a copy.
The explicit shared-owner contract remains valid inside an unsafe block.

The `diag_e051_generic_callback_*` cases check these borrowed results.
The `generic_callback_copies_and_shared_results` case checks scalar reads and explicit shared results.

## Names and ownership

A local declaration takes effect after its initializer.
A global callee in that initializer has a separate identity from the new local with the same name.
The global call does not count as an alias of that local.
The `field_holder_shadows_callee` case checks field transfers from such a local.

## Commands

```
bin/fern -check PROBE.fern
bin/fern-oracle -check PROBE.fern
bin/fern-oracle -interp PROBE.fern
bin/fern -interp PROBE.fern
bin/fern -target x86-64-linux -o PROBE PROBE.fern
bin/fern -target arm64-linux -o PROBE PROBE.fern && qemu-aarch64 PROBE
```

Host: Linux 6.18.44-fc-v165, Intel(R) Xeon(R) Processor @ 2.80GHz, Go go1.27.3, QEMU 8.2.2, wasmtime 46.0.1.

## Empty option results

The empty `None` constructor holds no handle and is a fresh value.
A value match can move an owned source into its result when each arm yields an owned or fresh value.
That result can form a field of a literal passed to an own parameter.
A borrowed source, a source with a later read, or a local that shadows `None` does not gain ownership from this rule.

A new slot from `cell_new` retains the borrow of its payload.
A helper that returns that cell retains the borrow through local aliases.
The new slot does not turn a borrowed handle into an owned handle.
A caller can read a snapshot while the external owner remains live.
A fresh payload or an own helper input still permits an owned cell result.

A resolved builtin constructor with immutable copyable data gives a fresh owned Cell directly.
This proof does not copy a borrowed Cell or callback payload.
Local and parameter names that shadow `cell_new` keep their resolved callable contracts.

The `diag_e051_cell_constructor_*` cases and `cell_constructor_result_ownership` check these rules.

A call `slot.set(payload)` gives the borrow of its payload to the cell.
A helper that returns the cell after that call retains the borrow.
A local cell that gets a borrowed payload is not an owned value at its last use.
The rule also applies through an alias `let alias = slot`, because both names refer to one cell.
A fresh payload, an own input, or a local at its last use keeps the cell owned.
An own Cell parameter that gets a borrowed payload is borrowed.
It cannot go to an own parameter or to an `own` result.
A borrowed snapshot that the function only reads is still valid.

The `diag_e051_cell_setter_*` cases and `cell_setter_owned_payloads` check these rules.
