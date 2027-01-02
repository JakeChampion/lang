# Reference counting in the self-host compiler

Status: [reference] how the self-host compiler's reference counting works today.

How a Fern function's reference counting is decided and emitted, written for
a reader who knows Perceus but not this code. Each section names the module,
its one job, what it may assume of the stage before it, and the tests that pin
it. History lives in `docs/rc-log/` (one entry per change) and in
`docs/RC-PERCEUS-SELF-HOST-PORT.md`; this page states what is true now, and a
change that makes a section wrong rewrites it in the same diff.

## 1. The pipeline

A function body passes through five stages. Each reads only what the previous
one produced, and nothing lifts an ownership fact from a later stage back into
an earlier one.

| stage | module | in | out |
|---|---|---|---|
| semantic graph | `semsource.fern` (produces), `ssasem.fern` (checks) | typed AST | `ssasem.Func`: an SSA graph of typed semantic operations, no counts |
| ownership inference | `ownership.fern` | every produced graph of the module | per function, which reference parameters it consumes |
| unit plan | `ssaunits.fern` | the graph, the parameter modes | `ssaunits.Plan`: per step, the units acquired, moved and dropped, and the takes, holds, steals, sole boxes and grow rows |
| plan replay | `ssaunits.verify` | the graph and the plan | accepts the plan or names the step that spends a unit it does not hold |
| physical lowering | `ssarc.fern` | the graph, the modes, the plan | stack IR with retains, releases, reuse tokens, takes, steals and grow brackets |
| certifier | `rccertify.fern` (through `irverifygate.fern`, memo in `rcmemo.fern`) | the lowered ops, lifted back to SSA | a clean report, or a refusal naming the unit that is leaked or over-spent |

The parameter modes are the enum `passing.Mode` (`passing.fern`): `Value`,
`Borrow` or `Counted`. Every stage and the certifier use this type, so a number
is not a mode. The dumps and the census print a mode as the digit 1, 2 or 3.

Before inlining, `semunroll.fern` replaces a counted loop with straight-line
code. The blocks from the header to the test, and the blocks of the body, must
each run straight through. A branch on a constant counts as a jump. The loop
must have an `i32` induction variable with a constant start, step and bound.
The test compares the variable, or the variable plus a constant, as the loop
that a range gives does. The loop must run at most 16 times, and the copies
must have at most 64 instructions. The body must read the induction variable
for more than its step and its test, because each copy reads it as a
constant. A loop whose variable overflows stays a loop. A read after the loop
takes the last value of each phi directly, so an owned value is not copied.

The seminline pass (`seminline.fern`) rewrites graphs before the plan: it
inlines leaves, splits reads of known constructions into their parts, and
runs tail recursion modulo cons. A spliced callee's field read of a
parameter the caller passed narrowed out of a struct-union becomes a payload
read of the union (`scrutinee_reads`), the form the source lowering gives a
member binding's field read. It splices a function or an impl method
declared `@inline` at every call, as it splices a function called once. The function must not be
recursive and must have at most 400 instructions.
It uses the same view restrictions as a function with one call.
It can forward a view to another function.
It cannot return a view, accept a record with a view, or rebind a string view in a loop
(`seminline.forced_spliceable`).

A function called once from a
function that calls itself, directly or through other functions, is spliced
only when it has at most 100 instructions: each level of the recursion pays
for the frame of the spliced body (`seminline.called_from_cycle`,
`TestSelfHostInlineOnceInCycle`). It also splices, at every call, a
private function of at most 40 instructions and no loop with an enum parameter
that it only takes apart, directly or through a phi or a copy
(`seminline.unpacker`).
Each caller then takes the value apart, so the function that made the value
can return it in words (`sempair`). Such a function is spliced only after no
callee of its own is still to be spliced into it (`calls_spliceable`). A copy
made sooner keeps those calls whole in its callers, and a value it builds can
then be boxed. After all of these splices, it splices a function of at most 4
instructions and no loop into every caller, under the same condition
(`seminline.grown_tiny`). These splices come last, so that their copies do not
use the caller budget that a larger splice needs. A straight body of at most 4
instructions is not held to the caller budget in any round, because it does
not make its caller larger. It is a graph-to-graph pass. The stages
below never see what it removed.

`semunroll.fold_constants` replaces an `i32` comparison, sum, difference or
product of two constants with its value, when the value does not overflow. It
replaces a comparison of two float constants with its result, and a cast of a
float constant to `f32` with an `f32` constant. It
also replaces a constant lane of a vector built from its lanes with that
operand: `__f64x2_lane(__f64x2_of(a, b), 1)` is `b`.
Four more passes run after it. `semthread.fern` sends
a branch the path to it already decided straight to the side it takes: a
branch on a constant (the done flag a nested pattern's arms test), and a
variant test an earlier test on the same value, or the same payload of one,
settled. A match whose first arm failed on a payload goes straight to the arm
that payload picks, without testing the scrutinee's variant again. It also
splits a join whose branch reads a phi of constants, which is the shape of a
match on a two-word call result. Each predecessor jumps to the arm its
constant picks, and a payload phi an arm reads becomes a value of that arm
(`docs/rc-log/2026-11-01-g-a-branch-on-a-join-of-constants-goes-to-its-arm.md`).
Before a split, the pass also leaves out a block that holds only phis, when
only the phis of the next join read them. It keeps such a block on a back edge.
After the splits, a join that returns a phi of constants is left out: each
predecessor returns its own constant (#14094). A join that reaches the branch
on its phi through empty blocks takes that branch. Thus a returned value match
gives the same graph as a match that returns in each arm.

The pass also knows the test that a float is NaN, `x != x`. One such test
decides each later test of the same value, and a float constant is not NaN.
A predecessor of a join decides a test of a phi of the join through the
operand that it gives the phi: a constant, or a value that an earlier test
bounds. The predecessor then goes straight to the arm, and the test can be in
the join itself. Thus `x.max(0.0).min(255.0)` tests `x` for NaN one time.
Where the copies of a constant meet, the block makes the constant again and
has no phi for it.

`semsink.fern` re-reads,
in a block where a projection's parent dies, the counted projections the
block uses that a dominating block read (a record, tuple or payload field,
or an array element at the same index), so the plan takes them instead of
borrowing them. It re-reads only a read that borrowed, of a parent nothing
spends while the child, or the value the block reads through it, lives, so
a re-read never holds a parent longer than the plan already does. An
ancestor of the parent counts too (`ancestor_spent_past`). It does not
re-read a value while a read off its first read lives into the block and is
not read again there (`child_kept_across`). The plan holds that old read
across the new one, and an update of it then copies. It does not re-read a
record that another block updates (`updated_elsewhere`): that block can
take the first read only when no block reads the slot again. A `length`
does not spend. A child that lives out of the block can still let a
re-read occur (`child_held_out`). This is so when a block below spends
that child, because the plan then takes it. A spliced chain needs this:
its payload lives past the block that stores the element back. A
projection that the block only measures gives the plan nothing to take.
So its parent is not read again for it (`used_through`).
`semcse.fern` then merges a block's repeated reads of one slot of one value,
which the re-reads at a block's head most often make, so the slot has one
holder for the plan to hold or take where its box is consumed. Last,
`semdead.fern` drops constructions nothing reads, and the calls to a lane
builtin that reads only its operands. `ssasem`'s guard check
treats two reads of one slot of one box (an array's at one index) as one
value, so a test of the first read settles the re-read.

Before its first re-read, `semsink.sink` merges repeated projections when
a child of the dominating read lives out of the repeat’s block and the
field rule below permits the merge. That liveness is independent of call
modes. This keeps a spliced record update from holding a second copy of
its list field across the join.

After ownership inference, `semsink.sink_past_lent` first merges a repeated
read into an earlier read of the same slot in a dominant block (`reuse`).
It merges when a read off the earlier read is spent or is live out of the
repeat's block. A call spends only the arguments that its callee's inferred
modes count. A record field read that only its own block uses stays apart
from a live read (`field_kept_apart`), unless its parent is a read. The plan
takes such a read past the live reads off its twin only for a parent that it
owns (`twin_holds`). Such a read also stays apart from a spent read, on two
conditions (`SpentMerge`). Its block changes the value in place, or gives it to
a call that consumes it. And its block is in an arm of a branch below the
earlier read. The other arm stores nothing back, so the plan can take nothing
out of the earlier read. A merge then only makes the plan hold that read up to
the change, which copies.

A merge can undo a re-read, so the re-reads of `semsink.sink` run again on
a function that `reuse` changed. The pass then re-reads a projection below a
call that only borrows its parent.

A call can consume a record, and the block can read a field of that record
after the call. `moves_above_spend` moves such reads above the call. The
record then dies at the call, and the plan holds only the fields. The pass
does this only when nothing else needs the record after the call. It holds
four counted fields at most. It does not do this for a parameter that the
caller keeps, because the callee then finds the record shared in any case.

The pass then runs `semlatehold.fern`.
That pass finds a read off a value that a later call consumes. The read is
used past the call, and the call is in a lower block. The pass reads the
value again just before the call, and the uses that the call dominates take
the new read.

Thus the first read is a borrow, and only the arm with the call holds a
count. A value that a phi takes is left as it is, because the phi needs its
count on every arm.

### 1.1 The semantic graph

`semsource` lowers each function to `ssasem.Func`: blocks of `ssa.SInst`
whose kinds are semantic (`record_get`, `tuple_new`, `append`, `with`,
`map_insert`, `call`, phis, …), one type per value, parameters as values
`0..nparams-1`. There is no retain or release in it. A value is immutable:
`append` and `with` answer a new container, and the physical question of
whether that container is the old buffer written in place is the plan's.
`truncate` consumes its receiver the same way. `ssarc` tests the box at run
time. A unique box releases its tail and keeps its storage. A shared box is
copied up to the new length, or is the empty constant when that length is
zero. `swap` has no kind of its own: `semsource` lowers it to two `array_get`
reads and two `with` writes.

A struct-union's member IS its box, so a match arm's binding is the scrutinee
narrowed (`variant_as`), and a field read of that binding is lowered as a
payload read of the scrutinee (`variant_get`), the shape a declared enum's arm
has. The narrowed value itself appears only where the arm uses the member
whole. That is what lets the plan below take a member's fields out of an owned
scrutinee and rebuild the member in the scrutinee's box.

`ssasem.analyze` derives from the graph, and never accepts as a sidecar, the
**dependencies** between values: a projection (`record_get`, `tuple_get`,
`array_get`) is anchored to the container it reads, a value that gathers views
to the storage those views read, and a call result to the arguments its
contract says it may keep (`borrow_parents`). A cell read (`cell_get`) is
anchored to its cell when every use of the read, and of each projection off
it, comes before the first write or call on the path from the read
(`cell_borrows`). The function must also have no value type that can hold
the receiver of a finalizer that can write a cell. Implicit drops can invoke
such a finalizer. The current region proof does not track those drop sites,
including edge drops. `mark_cell_writers` finds those finalizers over the
whole module. A finalizer can write a cell when its body, a function that it
calls, or a drop in either can write one. A read that passes both proofs owns
no count. Other reads own a
unit. An owned read of an array can have one use, an update (`with`,
`append`, `truncate`, `arr_swap` or `arr_concat`) that the block stores back
in the same cell.
If nothing between the read and the store can reach a cell,
`semcell.take_cells` stores an empty array in the cell after the read. The read
is then the one holder, so the update changes the array in place. If an operand
of the update has a branch, the read is in an earlier block. `lowered_reads`
first moves the read to the update, when nothing on a path between them can
reach a cell. A call that owns the value is an update too. The cell then holds
a zero value, or an empty array, during the call. A cell op can reach a cell. A
call can when the type of an argument can hold a cell, such as a function value
or a `dyn` value. The pass runs before the inliner, which splits a record
argument into its fields, and again after it.

A write copies its array while a later instruction reads that array.
`semhoist.hoist` moves such a read above the write. The read and the write
must be in one block, with no call and no division between them.

`semhoist.forward` changes a read that cannot move. After `w = with(a, i, v)`,
a read of `a` at an index that is not `i` reads `w`, because the two arrays
have the same element there. No instruction moves, so each trap stays in its
place. The two indexes are the same `i32` value plus two different small
constants, or they are two different constants. A lane access has one index
for each element of its span. A read of the length and a test of an index
read `w` for each index.

The read follows a chain of writes to the newest result that is defined
before it on each path. The pass changes the reads of `a` only when `a` then
has no use after its write. Each use of the new array that is not a read
must come after the read. Thus no write copies an array that it did not copy
before.

The closure of those chains
(`Closure.dependencies`) is what liveness is computed over (`ssalive`,
validated by `ssadeps`): a container is live wherever a value anchored to it
is. The analysis refuses a cyclic chain and a graph `ssadeps` cannot place.

A construction of a variant whose each payload is the read of that payload
from one value of the same type is that value (`ssasem.rebuilt_variants`). In
an arm that matched `ys` as `Cons(y, yt)`, `Cons(y, yt)` reads `ys`, so the
frame keeps the box where it dropped the box and filled another one.

What later stages may assume: the graph is well formed SSA over a reducible
control-flow graph, every value has a type, and the dependency chains are
transitive and acyclic.

### 1.2 Ownership inference

`ownership.transfers` answers, per function, which reference parameters the
frame **consumes**: a parameter whose unit leaves the frame (returned, built
into a container or box, stored into a cell or map, handed to a callee's
counted slot, or used as the base of a record update, which reuses its box)
is counted, and the caller hands over a unit the callee releases. A parameter
the frame only reads stays borrowed, because a retain and a release on a value
that cannot outlive the call would cancel. The frame also consumes a value that it
takes apart when it can build a record or a variant of that type later
(`ownership.reusable`). Its box can then supply the construction, and a box
that the frame does not own cannot. Thus a method
that rebuilds its receiver with one field changed updates the box in place
for a caller that gives the receiver away (`TestSelfHostOwnsARecordItCanReuse`). A construction that only runs before the
value is taken apart, or on another path, is no reason to consume it. A part
that leaves the frame consumes the parameter it was read from only while
that slot is eager (below). A part is a field, an element or a payload read,
with copies and casts between (`ownership.carry_out`). In a loop that
`ssasem.tail_recursion` made, the phi of a slot stands for the parameter of
that slot. Thus a fold that puts a part of its node into a local array
borrows the node (`rec_total` in `TestSelfHostOwnershipInference`). A caller that keeps the
parameter keeps its count, so the frame cannot take the part, and a count of
the parameter only adds a retain and a release for each call
(`TestSelfHostPartOfAKeptParameterBorrows`). A caller that keeps such a value pays a
retain, and the callee then finds each box shared and copies. It is a greatest fixpoint over the
module's produced graphs: every parameter starts consumed and is demoted when
a round finds no escaping use, so a recursive traversal that rebuilds keeps
its parameter counted and a quiet cycle does not. Each reference parameter of
a cycle is a quiet slot (`semsource.quiet_slots`), also when the result type
can hold it. A call of the cycle is then no reason to count the slot. Only an
escape outside the cycle counts it. When the rows of the module stop
changing, a second pass starts from them (`ownership.cycle_quiet`). In that
pass, a call of the cycle counts a quiet slot that an escape outside the
cycle consumes. Without it, a function of the cycle borrows its value and
gives it to a slot that consumes it. The callee then finds the box shared,
and each update copies the box
(`cycle-slot-consumed-outside-the-cycle-takes-a-count` in
`TestSelfHostOwnershipInference`). The second pass only adds counts, so it
stops. A declared `own` stays counted whatever the analysis says, since
the checker's affine discipline (E050) and call sites rely on it. A row holds the
mode each parameter ends with (`mode_bits`), not the raw escape, so a caller
handing a field to a parameter its callee can never count keeps its own
parameter borrowed.

A quiet cycle has one exception. A slot of the cycle is **eager** while each
call in the module gives it a value that dies at the call: the caller owns
the value, and does not use it again (`ownership.kept_alive`). The value is a
part of a parameter that the caller consumes and that no call of the caller
keeps alive, the result of a call, a new box, or a phi of such values. So
each function has eager slots, not only a cycle. A caller that consumes a
parameter only to give it to an eager slot does not keep that slot eager by
itself: the chain stays eager only while each call of the caller gives a
value that dies. An eager slot is consumed, so a walk such as a
fold releases each box while it reads it, and no second walk releases the
tree. One call that keeps its argument clears the slot for each caller
(`semsource.without_kept_alive`), and the walk borrows as before.

A loop that `ssasem.tail_recursion` made can be inlined in its caller, and
then no call is left. The value that enters the loop slot is then the
argument: a value with a later use clears the slot too (`enters_alive`).

The unit plan lets a loop slot borrow the value that enters it
(`ssaunits.borrows_entry`). The slot is that of a `tail_recursion` loop or
the cursor of a `while` loop. Each other argument of the slot is a part of
the slot. The value that enters has a use after each read of the slot and of
each value that borrows from the slot (the anchored table of the analysis).
No return and no other phi takes one of these values. The walk of a list that
the function keeps then counts nothing
(`TestSelfHostWalkOfAKeptListBorrows`,
`TestSelfHostWhileWalkOfAKeptListBorrows`).

A join that is not a loop slot borrows too (`ssaunits.borrows_join`). Each
value that enters it is a borrowed parameter, a string constant, a lent phi,
or a held value (or a part of one). The block of each held value strictly
dominates the join, so a join in a loop never borrows a value of an earlier
turn. Each held value has a use after each read of the join and of each
value that borrows from the join. No operation takes a unit of the join or
of a borrow of it, and no return and no other phi takes one. Then an arm
that picks an array the frame keeps counts nothing
(`TestSelfHostJoinOfKeptArraysBorrows`).
The join can read a part of a held value. That part stays in the held value
until the last read of the join. Thus no take moves it out
(`ssaunits.joined_reads`, `TestSelfHostJoinOfPayloadsKeepsThem`).
A part that itself stays alive for the join is different, for example
`r.conn` when the join picks `r.conn.inbox` or `r.conn.block`. A take of that
part makes it the value that lends, so the function can update its box in
place (`part_lends`, `TestSelfHostJoinOfPartsKeepsTheUpdateInPlace`).

A join with no held value is lent before that test (`ssaunits.phi_ownership`).
Each value that enters it is a borrowed parameter, a string constant, a
static box or a lent phi, or a part of one. A static box is immortal, so it
gives the join no unit. An accessor can return a static record or an
element of a borrowed array. Spliced into a caller, it then counts nothing
(`TestSelfHostStaticJoinLends`).

`tail_recursion` also takes a self call whose result returns through the phi
of a join, as in `a && f(x)`: the block of the call returns the result itself
(`returned_self_calls`).

The inference counts a record, a variant, an owned array, a map or a string
(`owned_shape`). When a callee gives such a parameter to a sink that consumes
it, the caller hands over its last unit. The sink then updates or adopts the
box and does not copy it. The callee releases the parameter on each other
path. A view, a cell, a handle and a closure environment stay borrowed.

A `once` closure is the one exception for an environment (#16170). A call
of a `once` function consumes the callee: the plan supplies it
(`ssaunits.call_value_supplied`), and the caller drops it after the call,
because the body still borrows the environment. So during the call the
count of the environment is the number of its holders.

The prelude of the body reads each capture with `__env_take`, and its
environment type has the flag `takes` (`semtypes.env_takes`). The
lowering of the take (`ssarc.env_take`) has two paths:

- When the environment has one reference, the slot is cleared, and the
  reference moves to the result.
- When it has more, the capture gets a new reference.

The result is owned but not fresh, because a shared capture keeps its other
holders. The drop of a taking environment loads each field without the
counted mark, so the release of a cleared slot keeps its test for 0.

A string box changes in place only where it grows. A concatenation consumes
its left operand at the last use of that operand, and the lowering then grows
the buffer in place (`ssarc.grow_or_concat`). Thus the inference counts a
string only where its unit reaches a growth: a concatenation at its last use,
a counted slot of a callee, or a phi that one of these consumes. `s + ""`
does not grow `s` (`ssasem.appends_nothing`). It shares an `s` that owns its
bytes and copies a view (`ssarc.shared_or_copied`).

A return, a container or a store that keeps a string does not consume it. It
also does not mark a string that the kept value depends on
(`ownership.carry`). Otherwise, each call that does not return the string
pays a release for no gain.

A call to the name of a builtin runs the kernel of the builtin, unless the
module shadows the name (`ssarc.string_method_site`). The kernel borrows its
operands, whatever the body with that name does. Thus such a name keeps its
declared modes (`semsource.kernel_named`).

`semsource.with_inferred_modes` rewrites the modes of every produced body and
every callee contract it carries from the same rows, so definition and call
site read one answer. What later stages may assume: a parameter's mode is
final, and a callee contract's modes match the callee's own.

Pinned by `TestSelfHostOwnershipInference`; the measurement that keeps both
halves (`docs/rc-log/2026-09-21-owned-by-default-alone-is-a-regression.md`).

### 1.3 The unit plan

A value has a unit only when its type is counted (`ssasem.counted`). An enum
whose variants hold no field is not counted, because each of its values is
the index of its variant and not an address. The plan, the physical lowering and the
certifier use the same predicate. A parameter of such a type keeps its
declared mode, and the certifier reads it as a word (`physicalbody.abis`).

`ssaunits.plan` walks the graph backwards and writes, per **step** (an
instruction, an edge, the entry, a return), which values are **supplied**
(moved into a construction, a callee's counted slot, a store, a return),
which are **dropped** there (their last use), and which supplies were
acquired by a retain because the value is still used after. A supply that
is a struct-union member widened to its union or narrowed back
(`variant_up`, `variant_as`) moves the unit of the value under it when that
value dies at the step (`identity_roots`, `supplied_unit`); the replay reads
such a move the same way. The step walk
runs over the flow with dependencies, so a borrowed projection keeps its
container alive and a container is dropped where its last anchored read ends.

Before the walk, a family of analyses decides which reads are **units of
their own** rather than borrows. They share one model: every unit has a
holder (the value the walk counts), the values anchored to it borrow its
storage, a move ends it, and a rule that lets a read become a unit of its
own has to show the holder is not needed past a point other than through
what the read took. That question is asked in two relations, both read off
`ssasem.Analysis` and `ssalive`: the **anchored** one, whether the storage
behind a value is still needed (`used_after`), and the **direct** one,
whether the value itself is still in hand (`read_after_direct`, the flow over
`a.parents` alone). Both are answered from two tables on the analysis: what
reads a value and where (`ssasem.Analysis.uses`, each operand with its block,
position and operand slot, queried by `uses_only`, `use_count` and
`read_after`), and what borrows from it, the chains read backwards
(`ssasem.Analysis.anchored`).
`needed_past_slot` is the anchored question asked about
one slot of a box: a later read of the box in the block, a value anchored to
it used after the point, or a block that can run later naming it
(`named_after`, which reads a phi's operand only on its own edge, the edge
its slot names), with a
read of another slot let through. Each rule is a query over those, with its
allowances stated at the call, and folded into the ownership table the walk
reads (`units_of`):

- **Payload take** (`payload_takes`, `slot_takeable`, `needed_past_slot`): a read
  of a reference payload out of an enum, or of a buffer, record, map or
  union out of a record field, a tuple element or an owned array element,
  when the box is the frame's unit and the frame reads it no further through
  that slot. The box can also be an array parameter that the frame borrows,
  when the same block stores a value back at the element
  (`lent_array_restored`). That store makes a grow row, so a caller that still
  reads the array brackets the call. A `with` that stores back at the element read, by the same index
  value or the same literal, is not a read of it. The takes chain: a taken
  element or payload is a unit of the frame's own, so a read of one of its
  slots may take in turn (`taken_root`), which is how an enum held in an
  array hands its payload to the callee that rebuilds it. The lowering tests
  the box's uniqueness at the read (`ssarc.steal`): unique, the slot is
  nulled (`op_opt_set_payload` for the builtin Option layout) and the read
  owns the unit; shared, the read is retained as a borrow would be. A take
  out of a box nobody else sees (`sole_box`) nulls nothing and releases the
  box as a shell (`shell_root`). The shell release goes wherever the box
  dies after the take in its block (`shell_box`), and such a box gives no
  memory to a reuse. A taken view no longer depends on its box, so the box
  can die at the take. A read of a static box borrows, because the box keeps
  its parts for ever. Pinned by `TestSelfHostPayloadTakeIR`, the
  payload rows of `TestSelfHostSSAPhysicalRC` and
  `TestSelfHostRecordPathAllocs`.
- **Tuple take** (`tuple_takes`, `takeable_root`): the untested form, for a
  tuple this frame allocated (`tuple_new`) whose other elements are only
  read: the slot is nulled with no runtime test, since no one else can see
  the box. It asks `needed_past_slot` strictly: the tuple
  must die in the block. Pinned by `TestSelfHostMapTupleElemReclaim*`.
- **Hold** (`held_elements`): a projection of a counted type that is still in
  hand where its source is consumed, or where its source dies unconsumed and
  the read (or a read anchored to it) is consumed later, is retained at the
  read and released at its own death, and its chain to the source is cut, so
  the source moves instead of being retained. A read only borrowed to its
  death stays a borrow. An argument of the call that consumes the source
  counts as in hand. A payload lent beside the root it was read from is
  therefore held, and the root moves. Without the hold, `lent_owners` pins
  the root with a retain around the call, and the callee's updates find it
  shared. A hold takes an array, record, tuple or payload read, or a member
  of a union of structs (`retainable_read`). Such a member is the box of the
  union, so its hold counts that box. The holds are found twice. The second pass counts a
  read in hand only through its own uses. It also counts the reads anchored
  to it that the first pass did not hold. Thus a list read only to reach a held
  element is not held itself. A read that is a take already has its unit and is
  not held as well. An update consumes its donor, so a read of the donor
  used past the update is held, and only that read: the donor is not a
  source that dies unconsumed there. A hold cuts a chain, so the payload
  takes are then asked again over the cut chains (`takes_past_holds`). A
  take from that ask goes in only when its source is owned or held, and a
  held struct-union counts as likely the frame's alone for it. No take goes
  in from a held source when a container the source is anchored to is live
  past the take (`anchor_live_at`): that container still counts the source
  there, so the take could never find it unique. There
  the plan can take a second read of a record field. Each read off the first
  read of that field that is still in hand is held for it (`twin_holds`).
  Pinned by `TestSelfHostKeptReadPastUpdate`, `TestSelfHostCrossBlockReuse`'s
  `read-outliving-the-attempt-takes-its-unit`, the `field-read-outlives-the-record`
  rows of `TestSelfHostSemanticAllocationCounts`, and the `update-keeps-fields`
  rows of `TestSelfHostSemanticReuseDifferential`, which pin that a field an
  update keeps is not held.
- **Steal** (`steals`): a direct call's counted slot fed by a field of a
  record this frame owns and reads no further through that field takes the
  field's unit (`ssaunits.Steal`) rather than a retained one, so the callee holds
  the buffer's only count and grows it in place. The record can also be one
  that the frame took out of a field of its owner (`taken_record_root`): the
  take leaves that record with one count only when the frame is its one
  holder. Pinned by
  `TestSelfHostTrmcConsumeIR*`, the `Emit { ...e, r: emit(e.r, op) }` rows
  in `TestSelfHostSemanticAllocationCounts`, and
  `TestSelfHostStringFieldGrowsInPlace`.
- **Sole box** (`sole_boxes`, `sole_result`): a buffer no unit but the
  frame's own ever holds, from a fresh array, a `with` whose receiver no
  borrowed parameter carries (`lent_withs`), or a fresh row, kept
  sole through passes and phis that preserve it, so a `with` on it writes in
  place without a copy guard. A read does not make a box shared
  (`only_reads`). A builtin that keeps no reference to its argument
  (`ssasem.holds_no_argument`, such as `__arr_set_len`) does not either. A
  call that keeps no reference to the array it borrows does not either.
  Pinned by `TestSelfHostSoleLoopWithX86_64`, `TestSelfHostUniqueLoop` and
  `TestSelfHostGrowSoleOccurrenceX86_64`.
- **Loan rows** (`loan_rows`, `SchemaView.loans`): per function, the array
  parameters it can keep after it returns. A function keeps a parameter that
  it returns. It also keeps a parameter that it gives to an operation other
  than a read. A parameter it lends to a call that can keep it is kept too,
  and a phi carries the box. An extern, a builtin kernel, `set_args` and an
  indirect call keep their arguments. So does a function that lends a
  parameter around a cycle of calls. The rows are a greatest fixpoint over
  the module: each flag starts set, and a pass clears it. Pinned by
  `TestSelfHostUniqueLoop` and `TestSelfHostSetArgs`.
- **Lent results** (`lend_rows`, `ssasem.Lenders`, `Plan.lent`): a function
  lends its result when each value that it returns is a part of one borrowed
  parameter, a constant, or a lent result. Such a function returns the part
  with no count. The rows are a least fixpoint over the module. Only a
  function that direct calls in the module reach can lend
  (`semlower.lend_open`). A result that sempair or semscalarreturn splits is
  always counted (`splits_result`). Each row also records the slots of the
  parameter that the result can be a part of (`Lenders.slots`).
- **Lent results in the caller**: the result of a call to a lender is a part
  of the argument (`ssasem.with_lent_parents`). Thus the plan keeps the
  argument while the frame reads the result. The plan holds the result where
  it leaves the frame. It also holds the result where the argument dies and
  the frame consumes a part of the argument. A lent result does not stop a
  take of a slot of the argument. The plan holds the result at the take when
  the result can be a part of that slot (`hold_lent_parts`). A lender whose plan holds a unit
  in its result is closed, and the rows are made again (`lends_unowned`). The
  ABI marks the result as not counted (`physicalbody.Metadata.lent`). The
  certifier reads the result of a call to a lender as a borrow, as it reads a
  load (`Abi.result_lent`). A lender stays a call: the splice of tiny
  functions skips it (`ircore.inline_tiny_leaves`). A spliced lender gives
  the certifier a join of the argument that holds no unit, and the certifier
  reads a join input as a move. `FERN_DEBUG_NO_LEND=1` turns this off. Pinned
  by `TestSelfHostLentReturns` and `TestSelfHostLentLeafStaysCall`.
- **Grow rows and brackets** (`grow_rows`, `grow_table`, `Plan.grows`): per
  callee, the borrowed parameter positions whose buffer the callee may grow or
  write in place; a caller that hands such a buffer on while it still reads it
  brackets the call (`ssarc.bracket_take` / `bracket_give`): it takes the
  buffer's unit before the call and gives it back after, so the callee's
  append finds a unique buffer. A caller whose read ends at the call hands the
  buffer unbracketed (`Step.hand_roots`). A caller can hand on a field of a
  borrowed parameter. Then, if the parameter is shared, the caller brackets
  the field. It does this only where the callee has a grow row at that
  position (`ssaunits.grows_handed`). A callee that only reads the field
  cannot write a shared buffer. A view of the buffer in another
  argument of the same call reads the buffer during the call, so that call
  brackets it (`ssaunits.lends_view_of`, `view_beside_its_array_in_a_call`). The table is a fixpoint over the
  module. A call through a function value or a dyn receiver names no body:
  its rows are every closure body's (under `indirect_callee`) or every arm's
  (under the dyn call's name), and it holds the whole box of each lent
  operand at those positions, handed parameters included
  (`dispatched_rows`, `ssarc.dispatch_bracketed`). The root of a grow can
  be a field of a borrowed parameter, so the buffer is two records deep
  (`nested_grow_top`, `Plan.grow_tops`). The frame must not need that field
  past the grow, as for a take of the field. The lowering then tests the
  count of the parameter, of the middle record and of the buffer
  (`ssarc.grow_root_unique`), and clears the slot of the middle record. The
  row of such a grow names the first field. A caller that still reads the
  parameter brackets the box of that field, so the test of the middle record
  fails and the callee copies. A frame can also give such a field to a
  callee that grows a field of its parameter (`hands`). The bracket of that
  call is then gated: it retains the middle record only when the parameter
  has more than one holder, and the buffers only when the middle record has
  (`Held.gated`, `Held.gated_records`). A grow of a field tests the count of
  its root. Thus the frame must not move, release or read the root on a path
  through the grow. A use of the root in a block that no path joins with the
  block of the grow does not stop the grow (`spent_in_another_block`). An
  early return of the record is such a use. A phi reads its argument at the
  end of the block that the argument comes from. The root of a string append
  can be a record that the frame took out of a field of its owner
  (`taken_record_root`). Pinned by
  `TestSelfHostFieldAppendInPlace*`, `TestSelfHostStringFieldGrowsInPlace`,
  `TestSelfHostGrowFieldBracketReleasesRetainedX86_64`,
  `TestSelfHostLentArrayBracket`, `TestSelfHostDispatchedBracket*`,
  `TestSelfHostNestedFieldGrowKeepsTheCallersValues` and the
  `a-grow-through-two-records-of-a-borrowed-parameter` and
  `a-record-field-handed-to-a-callee-that-grows-it` rows of
  `TestSelfHostSemanticAllocationCounts`.
- **Kept fields** (`Plan.kept`): the fields a record update keeps, so the
  construction that reuses the record's box leaves them in place.

The sink pass preserves an earlier record projection when a later record
update replaces a consumed descendant. A read of another sibling does not
force a second projection after a loop. The existing descendant-spend and
dominance checks still apply. Array updates retain their separate read guard.
A read stays for the element that is taken out of it only when the element
can be taken. It cannot be taken when the block of the update grows the
array and stores no element in it, because the array keeps the element
(`stays_in_array`). It cannot be taken when a path beside the update still reads the
record (`kept_beside`). The update then reads the list again.
The reads of one slot share the first read when a block on a path between two
of them updates a list of that record (`grown_between`). That block can be one
arm of a branch. An arm that does not update the list shares the read too, and
so does a read of a part of the record. The list then has one holder, and the
update does not copy it. `field_kept_apart` does not stop this merge: the record
is a record and not an array. A list of a record that is an element of an array
does not get this yet, when one arm updates it and the array takes the record
after the branch. When no read is above the branch, a record that each arm reads
out of the same slot gets one there before the merge (`raise_arm_reads`).

Once a plan is final, it decides where a construction builds in a dying
box, and those decisions are tables of its own (`Plan.reuse`, `Plan.links`,
made by `with_reuse` at the lowering's entry, once per function rather than
for every plan ownership inference tries):

- **Links** (`links_of`, `Plan.links`): an append or a with threaded
  through a borrowed array parameter, `b = b.append(x); return b.append(y)`,
  `xs = xs.with(0, y); return xs.with(1, x)` or either in a loop, keeps the
  plan's unit but encodes it at run time: while the result is still the
  parameter's box no unit is owed, and once it is a box of the frame's own
  the update writes it in place. A with's first write onto the parameter
  tests the box's count, so it writes in place only when the caller is done
  with the array (the grow row brackets every caller still reading it), and
  copies otherwise. A link is never a reuse donor, since its box may be the
  caller's. A link ends where its value leaves the function: a return, a
  tuple, a record, a variant or a returned pair (`__pair_set`). There the
  value takes a count only if it is still the parameter's box (`take_owed`).
  A call can give an array back as its result or in its pair (`__word_as`).
  That array is linked when the call took the linked array at its last use.
  A sized allocation and a builtin with a fresh result
  (`ssasem.fresh_result_builtin`) give a new box. That box has no link
  (`call_root`).
- **Reuse tokens** (`reuse_pairs`, `carried_pairs`, `block_keeps`,
  `Plan.reuse`): a value dying in a block, of the slot count a later
  construction in the block claims, has its drop turned into a **token**.
  This includes a value that nothing reads, which dies where it is defined:
  the element that an update writing every field replaces (#13334). The
  construction spends the token (`ReusePairs.tokens` where it is taken,
  `.builds` where it is spent, `.selfs` for a value dying at the
  construction itself). A value dying after its block's last construction
  of its own slot count may be **carried** to a construction in a later block (`Carry`): the
  blocks holding it, the constructions it is handed to, the edges leaving
  its ways that free it, and the edges on which it arrives null because the
  donor died there as a box of another count. A value the plan drops on an
  edge dies in the block the edge leaves, on that edge: its routes start at
  the edge's target, and the edge holds the box in place of the drop
  (`Carry.edge_from`, `carry_held_edge`). A construction that reads a
  field back from its donor at the same slot, a record's, a declared
  variant's or a struct-union member's, **keeps** the field in place
  (`Keeps`), and every other take
  from that donor follows the one uniqueness read the keep makes. A donor
  whose payloads a block takes and which dies in the block with no such
  construction is **classified** (a keep with no construction, `built` -1):
  its takes and its death follow one uniqueness read. A donor that
  outlives a run of two or more of its takes in a block is **tested**
  (`tested`, `Keeps.lives`): the run's takes follow one uniqueness read in
  its assigned token slot, and the run clears that slot after its last take.
  Each simultaneous keep has a separate slot (`ssatokens`, `ssakeepregion`).
  Closed intervals share slots only when their endpoints do not overlap.
  Separate blocks share the maximum slot demand, above a separate transient
  token slot. Ordinary and classified rows reject conflicting donor or field
  identities, rather than every overlapping interval. Tested rows retain
  their additional admission guards. A carried box stays in its donor local.
  A parent-field witness and its child's donor witness remain distinct.
  The independent region verifier rejects ambiguous identities and slot
  collisions before the lowering emits the plan. `FERN_SELFHOST_NO_REUSE=1`
  (`reuse_layer_disabled`) plans no token, and the program's behaviour is
  unchanged.

The plan is planned once per function and modes. `plan_analyzed` is the
entry with an analysis the caller already holds; `plan` derives it.

### 1.4 The replay

`ssaunits.verify` re-derives the units from the graph, the modes and the
plan's own tables (takes, holds, payloads) and replays every step: a unit must
be moved, dropped or returned exactly once, a borrow never spent, a take or
hold agreeing with what the replay derives. It then replays the tokens
(`verify_reuse`): a token is taken from a value the step drops and never
while the block's one slot is held, spent by the construction it was handed
to, which reads nothing of the box it builds in, a kept donor is its
construction's token, a classified donor holds the slot only where no pairing
does, and a carried token is held on every path into a block
or on none, spent where the carry says, freed where its way leaves, and held
at no return. It is independent of the walk that planned: a disagreement
names the step. It runs in every compile unless `FERN_IR_VERIFY=0`
leaves it out (the test harness sets `quiet` for every self-host compile).

### 1.5 The physical lowering

`ssarc.lower` turns the graph and its plan into the stack IR the backends
emit: SSA value ids become locals, parameter ids the ABI's positions, scratch
locals sit above `nvals`. It emits:

- **retains** before a construction or return for every acquired supply, and
  **releases** at a drop: a parent releases its children only under
  `__fern_rc_is_unique`, then its own box (`drop_value`, the per-type
  `__sem_release_<T>` helpers, and `__sem_drop_<T>` for children only); a
  value whose variant a payload read fixes (`ssaunits.known_variant`) is
  released by what that variant holds, in place, and a variant holding no
  counted field by its box alone (`drop_known`, `token_children`). A value
  that a variant test fixes as a variant with no field is a static box. Its
  release has the mark `ir.static_release`, and the native emitters write no
  code for it (`ssaunits.known_static`, `ssaunits.static_on_edge`). A
  `zero` (the null word the inliner passes for the payloads of a variant a
  path did not build) is dropped with no code at all (`null_unit`);
- **takes and steals** as a uniqueness test, a slot store of zero and the
  value in its local (`steal`); a tested run's takes read the token slot
  for that test (`tested_take`); a kept or classified donor's takes read the
  slot of their own witness, and on its unique arm leave the slot as it is: its
  death releases only the fields nothing took (`keep_release`,
  `classified_death`), and a classified donor's box goes to the release
  helper's `.u` entry with no guard in front (`ir.sole`), since nothing
  between the take and the death can have changed its count. A classified
  death drops those fields inline when there are at most two, or at most
  four and fewer than it freed (`inline_rest`). Otherwise it stores null in
  each freed slot and calls the drop helper, which tests each field. A tested
  run in a block that dominates the death can take some of those fields from
  the same record. The run then copies its uniqueness read to a local of the
  function (`ssaunits.Verdicts`), if those fields are all that the death
  leaves. Where that local is not null, the run cleared those slots, and the
  death drops nothing. The donor must be a parameter, because the certifier
  does not prove this for a box that a call or a phi makes. On the shared
  arm of a kept or a classified donor, the box of a record or a variant
  loses one count inline, with no free path (`ir.shared_dec`). Each
  instruction from the read to the death must read a field or the variant
  of the donor, change no count, or be the rebuild of the keep
  (`ssaunits.count_holds`). A release of another value there, or a call,
  can make the box unique.
- **reuse**, as the plan's tables say (`Plan.reuse`): where a token is taken,
  `__fern_rc_is_unique(d)` selects the box or null (`reuse_token`); where it
  is spent, `__fern_alloc_reuse(token, slots)` hands back the box or a fresh
  one, the replaced children are released under the token's non-null arm and
  the kept fields are left in place (`reuse_construct`). A carried token is
  taken where the donor dies (`hold_token`), passed through its way in the
  donor's own local, moved into the token slot for the construction
  (`slot_token`), or read from the local where a keep or a classified donor
  holds the slot (`token_slot_held`), and freed on
  an exit edge (`free_token`); a null edge zeroes the local. The lowering
  makes no pairing of its own. Pinned by `TestSelfHostCrossBlockReuse`,
  `TestSelfHostLoopReuseIR*`, `TestSelfHostSemanticReuseDifferential`, the
  enum reuse suites, and the token rows of `TestSelfHostSSAPhysicalRCRejects`
  (a planted table the replay refuses);
- **grow brackets** around calls the plan marked (`bracketed`);
- **string and view** handling: a view is lent, never counted, and released
  through the view's own release where a container holds it. A `[T]` of any
  element type is an untagged lent box or a descriptor, tagged with bit 1,
  that points into its source (`ssabytes`); a byte view's tagged arm may
  also be a string. Reads decode a view once, where it is defined; an
  element read takes the array read a box would, offset from the decoded
  data. The release frees a descriptor, and an untagged view whose elements
  are counted drops as the owned array (`__sem_release_$view$…`). A slice
  whose every use reads it within one instruction (`ssaunits.frame_views`)
  builds its descriptor in three frame slots (`op_str_slice_frame`,
  `op_raw_string_frame`) that the release skips; any other slice builds it
  on the heap (`__fern_str_borrow`). The frame descriptor has an immortal
  count on the register backends, so they emit no release for it
  (`ssa.drop_inert_counts`). A call that reads it is not a tail call
  (`ssa.tails_of`), because a tail call ends the frame. Each target gives both forms the string
  box `[data, len]`, which carries a data pointer (`docs/WASM-STRING-BOX.md`). On
  wasm a callee cannot address its caller's locals, so there the frame form
  is a window: `[data, len]` in eight bytes of the call's shadow-stack frame
  (`$__fern_shadow_sp`, between the free lists and the heap), handed on
  tagged 3, which the release skips as it skips any odd address
  (`TestSelfHostLentWindowConsumers`). The heap form is a counted box
  `[data, len]` whose data is in the source. The view's string-arm reads
  (`ir.view_string`) and the wasm kernels that take a string or a view
  remove the tag and read the two words. A string slice is a view on each
  target. On wasm its frame form is a window and its heap form is a borrowed
  box (`str_slice_wat`). The bytes of a string (`s.as_bytes()`) are the
  string with the tag and a count of their own. When each use reads them
  within one instruction, they are a borrow of the string: the plan does
  not own them (`ssaunits.without_lent_bytes`), and the lowering emits the
  tag with no count and no release.
- **a box in the frame**: a record, an enum variant, an environment or an
  array of a fixed length needs no heap when no other value holds its address
  (`ssaunits.frame_boxes`). Each use of it reads a part of it, calls it, or
  lends it to a function that keeps no reference to it. `LoanRows.keeps` has
  this fact for each parameter. The finalizer of a record must keep no
  reference either.

  Some boxes stay on the heap. A box that a phi carries is one, because the
  next turn of a loop can still read it. All the boxes of one function take 32
  words at most, because a recursive function has them in each of its frames.
  A function that parks builds its boxes on the heap, because its frame moves.
  A call that takes the address is not a tail call.
  `FERN_DEBUG_NO_FRAME_BOXES=1` keeps each of these boxes on the heap. A test of
  the count or the release of a box sets it (`e2eharness.HeapBoxes`).

  The lowering marks the construction (`ir.in_frame`). On the register backends
  the box is a frame area, after one word with an immortal count
  (`ssa_lift.frame_box`). On wasm it is a window of the shadow-stack frame,
  which is below the heap base. Such a box does not give its memory to a
  construction, and does not take the memory of another box.

  The drop of the box drops its parts with no test of the count. The elements
  of an array go through the helper `__sem_drop_` of the array type. Then comes
  a release for which the emitters write no code (`ir.static_release`). The
  certifier balances it like each other release.

What the lowering may assume: the plan verified; it re-derives the semantic
facts it needs from the graph rather than trusting a sidecar. It refuses the
shapes its vocabulary does not cover (a 32-bit float, a record with no schema
or with type arguments) rather than falling through.

### 1.6 The certifier

`rccertify.certify` reads the lowered ops back as SSA (`ssa_lift`) and
nothing of the plan. A branch on a comparison of two constants, or of a
value with itself, goes only to the side it takes (`irverifygate.decided`). A call of `exit` ends its path. A
path that reaches no return, because it ends at an `exit` or stays in a loop,
releases nothing. No value dies on an edge into such a part, unless a loop
there runs the edge again (`live_edges`). Thus the release itself is unproved
where the value can lack the unit (`undecided`). It accounts per path the units the frame holds: an
allocation or owned call result is a fresh unit, a counted parameter a unit
handed in, a load, a borrowed parameter or an address into a box nothing; a retain adds one; a
release, a move into a callee or container and a return each spend one.
Raw bytes from `raw_alloc` are a fresh unit. Only `raw_string` takes it, and only `free` releases it.
A store of their address is a word, as for an address into a box. A
string or aggregate literal is free, and so is a phi of literals: it holds
no unit, and a retain or a
release of it does nothing, because every retain and release skips an
immortal box. A retain or a release of null also does nothing. A phi of a
unit and zero, as the payload of an `Option` local, is `null_or(1)`: it holds
one unit where it is not null (`TestSelfHostRcCertifyZeroPhiInputIsNullOr`).
A release of it is proved. A reuse token is null where it is not its box.
Thus as a phi input it is `null_or` of the units where it is its box
(`TestSelfHostRcCertifyNullSideOfAToken`). A `null_or` value differs from a
`free_or` value in one way. Another value can be null on the same paths, as
the hole and the head of a loop of tail recursion modulo cons are. The
certifier does not link the two. Thus a death that holds a unit, or a release
without a unit, makes a `null_or` value unproved, not a finding
(`TestSelfHostRcCertifyZeroJoinedWithAHoleIsNoLeak`). On the edge where a test finds a value null, the value holds no
unit. A retain or a release of it on that path does nothing (`null_word`). A join takes the count of the other paths
(`TestSelfHostRcCertifyReleaseOfAProvedNull`). Thus a value is null after a
join only where each path found it null. A phi whose inputs are all zero is
also `null_word`. As a phi input, a `null_word` value is zero, so beside a
unit it gives `null_or`. No path takes the edge of a later
test where that value is not zero (`null_dead_on_edge`). Beside zero, a literal
also holds no unit. Thus a phi of a literal, zero and a unit is `null_or(1)`
in each order of its inputs (`literal-zero-and-box-phi-released` in
`TestSelfHostRcCertifyCases`). A phi of only literals and zero is free, not
`null_word`, because a literal is not null.
A word of a call result
holds a unit only in the variants that the contract of the callee names. On
the edge where a test of the tag rules out those variants, the word holds no
unit. A phi input that comes only past such an edge is not a box, so it does
not make the phi hold a unit (`empty_arg`). A return of the word in a variant
whose word holds no unit spends nothing (`returned_tag`). A function that
returns a word in the second pair slot returns three words. Its own returns
then read the masks of the split words, as a call that hands back a third
word does (`TestSelfHostRcCertifyThreeWordReturnReadsItsSplitMask`). On a path where the
test ruled out those variants, a store, a push or a boxing of the word hands
on no unit (`spend_moved`). A release of it there stays unproved. At a join the counts are met per value. A count met with free
is that count on some paths and free on the others: a spend of the free part
does nothing, and a unit still held on the counted part is a leak. A
uniqueness test skips an immortal box, so a literal is never unique. No path
takes the edge where `__fern_rc_is_unique` is true for a value that is free
on each path (`literal_unique_edge`). On that edge, a count met with free is
that count (`unique_on_edge`). On the zero input of a token, the box is a
literal or another holder shares it. The token takes no unit, and the box
keeps the count of its other paths. The same is true on an input where the
token is the box: a literal box hands the token no unit
(`token-of-a-literal-or-fresh-box-released` in `TestSelfHostRcCertifyCases`).
Thus both arms of the token hold a plain count. Where the token is zero, a retain or a release of the token does
nothing. Thus it changes only the count of the arm where the token is the box
(`own_token_twin`). A null constant and a borrow are not free. Any other disagreement is unproved rather
than a finding. A call that returns its operand or a fresh box
(`__fern_arr_concat`, `__map_cow_inplace`,
`rcsigs.KeptOrSame`) leaves the operand its
unit and gives the result a fresh one. On the edge where a test finds the two
are one box, the fresh unit goes. The result holds the unit that the call
took from the operand, and the operand keeps the rest. The other edge
releases that unit from the operand, so the two edges agree. Where the operand
is a literal, the result is that literal too.
Where the operand is not the box of a key, the result is not that box either.
The lowering leaves such a call unmarked where the operand may be a box that
the frame does not hold (`concat_borrowed`). The result of an unmarked call
is then a twin of the operand's box, as for a push, and it is unproved where
no key names the box (`kept_or_same_twin`). A
push (`arr_push`) also grows its array in place or returns a new box. A push
onto a box, or onto a value that a test found to be that box, gives a twin
of that box. A store of null can clear the slot that the box was read from.
Then the unit of the slot goes to the value that is the box on that path. A
load that the shell release of its box takes already holds the unit of its
slot. Thus a store of null into that slot hands it no second unit
(`shell_child`, `TestSelfHostRcCertifyVerdictDeathTakesOneUnit`). A
load and a store name one array slot when their indices have one base and
one constant offset, or are two constants that are equal (`index_key`). A
copy and an add or subtract of a constant lead to the base, so `j - 1` and
`j` are two slots. A twin holds no unit if it is the
box of the parameter, and one unit if it is a new box. A test of the twin
against the parameter decides the side on each edge, and a join meets the
two sides apart. An edge where the test selects a side that the twin does
not have carries no path. The walk does not hand on such an edge, and a
block that only such edges reach does not run in that round
(`twin_dead_on_edge`, `reached`). Two more edges carry no path. One is
the edge where `__fern_rc_is_unique` is true for a box of which the frame
holds two units or more (`shared_dead_on_edge`). The other is the edge
where a test finds that a token is its box, when the token is zero on each
edge that carries a path into its block (`token_dead_on_edge`).
A test of any value with a plain count against a parameter
also gives a twin with one side: the box of the parameter on the equal edge,
and another box on the other edge. Where a name is the box of a key on this
path, a test against that name is a test against the key (`box_named`). A retain or a release of a twin with one
side changes the count of that side. A retain of a twin with two sides adds
one unit to each side. A release takes one unit from each side when each side
holds a unit (`on_both_sides`). A parameter is its own box, so as a phi
input it is a twin of itself with one side. An op that always makes a new box
(`rcsigs.new_box_op`, for example the copy `arr_slice`) gives a box that is
not the box of a parameter. Such an op with an element width in its name, as
`arr_slice_u8`, makes a new box too. A load from the box of a parameter, or from a value
below that box, gives a box below the parameter. The heap has no cycle, so
that box is not the box of the parameter (`below_params`). A load of a field that the function
writes with another value is not below the box: the write can make a link up
to the parameter. A drop that walks its last child in a loop needs this rule.
Beside a twin of a parameter, such a phi input
holds its count on the other side only (`not_param_box`). A twin with one side meets a twin
of another key as its count. Another use that a twin cannot describe
reads the twin as one count. A reuse token is a phi whose inputs are one box,
null, or a token of that box. It gives that box a twin of the token. A phi
that is an input of itself through phis is not a token when its box does not
dominate it (`feeds_itself`). There a loop defines the box again on each
turn, so no box keeps the unit on the edge where the phi is null. On the
edge of a token input, the twins keyed on that input take the key of the phi. Where the token is the
box, the token takes the unit of the box. Where the token is null, the box
keeps its unit. A test of the token against null decides the side on each
edge. A block that defines the token again reads each twin of the token as
one count. Where the token is not null, the token and its box are one box.
There, a phi input of one name can take the unit of the other name. A move
of a unit that is held (`__fern_alloc_reuse`) acts on each side of a twin
apart. The two arms of a test can reach a join apart. There, a count that the
arms disagree on is a twin of the word that the test reads. A later test of
that word against zero decides the side on each edge. A definition of the
word again, as a loop does, reads each twin of the word as one count. On the
arm where `__fern_rc_is_unique` found another holder, a push
copies the box, or it keeps a box with a negative count in place. No retain
or release changes such a box, so there the result counts as a new box. A
call through a function value takes the contract that the lowering writes on
its op (`ir.call_units`). An operand that the function type takes as `own`
hands its unit to the callee, and a counted result holds a fresh unit. A
`once` callee keeps its unit, because the caller drops it after the call. A
call that `ssa.slot_calls` rewrites keeps the contract after `slot:`. A raw
call names no contract, so its operands and its result stay unproved. A phi takes one unit of an input that holds one. The exception is
a phi that no operation touches, that no return takes, and that feeds no phi
that is touched or returned: nothing can spend a unit of it, so its inputs
keep their units (`spent_phis`). A call through a function value that has a
contract touches only the operands whose units it takes. The slot of a loop that borrows and a join that
borrows are such phis. A load inside the arm a box was proved unique in (the children
release, a reuse token's non-null arm, a `__sem_drop_<T>` body) is the frame's
to release. A join a reuse token the function branches on decides is walked
again under each of the token's values: the function pruned to the paths
that value selects, from the token's block on, with the token and every phi
the pruning fixes as the box or null, the box's reuse as the box and its
shallow release as a shell where it was unique, seeded with the rows the
walk without an assumption settled; what both walks settle is proved, and
either walk's finding is one. Before those walks, a load in a block that the
token's block dominates can have a different origin under each value of the
token. Such a load starts as a twin of the token, with the count of its
origin under each value (`token_loads`), and the walk without an assumption
runs again. Thus a field taken under one token decides its count at the
tests of that token. A walk under one token cannot prove a loop phi that
several arms feed, each arm with its own token. The twins of each arm's
loads can. Where both walks of one token give a phi input the same plain
count, the input holds that count under each value of the token. A walk of
another token then seeds its stub edge with that count (`agreed_inputs`).
Thus a join whose inputs two tokens decide is proved, and the walks run a
second time when a seed changes (`TestSelfHostRcCertifyJoinOfTwoTokens`). A finding is a definite violation: a unit
spent that the frame does not hold, a unit it holds when it returns, or a read
of a box after its last release.

The certifier checks the reads of each box whose first unit the frame holds
(`read_box`). A load, a store, a memory copy and a call that borrows the box are
reads. An access at an address that the program computes from the address of
the box is also a read (`addressed_box`). A call that takes such an address as a
number is not a read, because the callee can use the number alone. Only the
sanitizer finds an access in that callee. A read where the frame released each
unit is a finding. A phi that
holds no unit lends the boxes of its inputs. Thus each input that such a phi
reads must hold a unit on its edge (`read_phis`). A phi that pays for
each unit that it spends holds no unit: in each block, a retain of it comes
before each spend, and the two are equal in number (`less_paid_phis`). A release of the last unit
of an input is also a finding when a read through the phi follows it
(`lent_after`). A box that the frame moves into a callee, a box or a phi is
not checked, because its new holder can keep it alive (`shares`). A value that
a token decides is checked under each value of the token (`all_spent`).

Every compile certifies every function it emits, through a memo keyed by a
128-bit digest of the function's ops, contract and callee contracts
(`rcmemo`, under the user's cache root). Thus a steady compile pays only for
lowerings it has not seen. `FERN_RC_CERTIFY=0` leaves the certifier out. A
refusal exits 70 and names the function and the unit.

A function that the
certifier cannot decide is also a refusal with exit 70. The causes are ops
that do not lift, no entry block, a liveness failure, a walk that does not
settle, or a call to a callee that has no rc signature and no ABI.

The certifier does not model a task frame. A function that suspends is
certified as its body before `suspend.transform_state` added the frame
(`irtables.Unsuspended`, `irverifygate.certify_body_or_refuse`). The frame
saves and restores words, and the retains and releases are the same. A
function with a frame and no such body is a refusal.

`FERN_RC_CERTIFY=report` turns refusals into a census line for each
function. The line gives the tracked and the unproved values and the
findings. An `at=` field names each unproved value as
`FERN_DEBUG_RC_CERTIFY_DUMP` prints it. The line also gives the most rounds a walk
took to settle, and any failure or opaque callee. A runtime unit's gate prints its census too.

`FERN_RC_CERTIFY=mutate` adds three mutants of each function that passes: its
middle release deleted, its middle retain deleted, and its middle release
done twice. The IR has no retain or release of a literal (`literal_counts`
in `compiler/ssa.fern`). The form has no retain or release of a value that a
test found null on each path to it (`drop_inert_counts`). Thus no mutant
changes a count that does nothing. The certifier ends each
obligation at exit, so a release on a path to exit is not deleted. A finding refutes a
mutant. A mutant that leaves more values unproved is weakened, and a mutant
that passes is missed.

The Perf lane pins
the unproved values and the mutant
outcomes (`scripts/certify-census`, `.github/certify-baseline.txt`). Thus
the unproved and missed counts do not move without a re-bank. The refuted and
weakened counts follow the size of `checker.fern`. `rebank-main` sets them
after the merge, unless the pull request changes the certifier. Pinned by
`TestSelfHostRcCertify*`
and the `certifier-refuses-missing-retain` row of the physical-RC driver.

## 2. The runtime contract

Every counted value is a heap box with its count word at `data-8`; the data
pointer that flows through the program points past the header.

- An **array** box has its capacity at `data-16`, its count at `data-8`, its
  length at `data+0` and element `i` at `data+(i+1)*8`
  (`__fern_arr_box`).
- An array of a record whose fields are all integers holds `k` slots for each
  element, where `k` is the number of fields (`semflat`). Slot `i*k+j` holds
  field `j` of element `i`. Each slot is an i32 when each field fits in 32 bits,
  and an i64 when a field does not. The length at `data+0` counts the slots, so
  `len()` divides it by `k`. The slots hold no counted value, so the drop of
  the array frees only its buffer.

  A record keeps this layout in each function of the program, or in none. An
  array of it inside another type, or an operation that the pass does not
  rewrite, keeps the boxes. `FERN_DEBUG_FLAT_ARRAYS` names the cause.
- On the native targets a **record**, a declared **enum variant** and a
  **tuple** have a header of one word at `data-8` (`__fern_rec_box`): the
  count in the low half and a tag in the high half. Field `i` is at
  `data+i*8`. The low 16 bits of the tag are the number of words of the box.
  The bits above them are zero for a tuple. For a record or a variant they
  are one more than the index of its shape in the declarations of the
  program (`asmcore.shape_tag`), so a `match` compares the tag with a
  constant. An array has zero in that half, and `__fn___fern_box_dec` reads
  it to tell a box from an array. In a build that counts no allocation, a
  box of 1 to 255 words has a block of n + 1 words, which the two routines
  take from and give to its free list directly. On the native targets, a
  call that knows n calls `__fern_rec_box_n` (`asmcore.sized_rec_box`). That
  routine has the address of the free list and the size of the block as
  constants, and goes to `__fern_rec_box` only when the bump leaves its
  64 KiB line. The output has a routine only for each n that a call names.
  A drop that proved such a box unique frees it through
  `__fn___fern_box_free.u` (`ir.sole_box`), which puts the block on its free
  list with no test. A build with the sanitizer, the
  quarantine, `-harden` or an allocation profile gives each box the header
  of an array and keeps the tag in the same half. A program can have 32,766
  shapes, and a record can have 65,535 fields. On wasm32 a record keeps its
  shape in its first slot.
- A value of an enum whose variants hold no field is the index of its
  variant, and not an address (`ssasem.immediate_enum`).
- A value of an **enum of structs** is the box of the struct that its variant
  holds (`semsource.carried`). Each variant of such an enum holds one struct
  with no type parameters, and no two variants hold the same struct. The
  enum has no type parameters and no `drop`, and no `dyn` type of the program
  can hold it. A `dyn` value and a `drop` find the type from the tag of the
  box. A `dyn` type can hold the enum when the enum implements each trait of
  the type. The declarations of the module give the `dyn` types before the
  first body (`semsource.declared_dyn_implementers`). A `dyn` type that only
  a body names can also hold the enum. The build then produces the module
  again, and the enum has a box of its own (`semsource.produce_with`). The
  typed lowering gives the enum the layout of a union of the structs, so
  a construction is `variant_up` and a match arm is `variant_as`.
- A **variant with no field** of an enum of boxes is a static box with an
  immortal count (`ssaunits.empty_variant`). The program has one such box for
  each shape, with a label that does not depend on the unit
  (`asmcore.const_agg_label`). Each unit that names the box emits it after a
  `.weak` line, so the link of the unit files keeps one, and the merge of the
  unit texts drops the others (`asmcore.dedupe_weak_into`). The lowering
  refuses a construction of the variant that is not this box. On the native
  targets the test of the variant compares the value with the address of the
  box and loads no tag (`ir.op_static_variant_is`). When each other value of
  the enum is one such box, the test of the variant that has fields is the
  inverse of that compare (`ssarc.variant_test`). The static box of such an
  enum has a mark (`ssa.PAIRED_BOX`), and a value that is not that box has the
  shape of the other variant. The reuse pass reads this as the proof of the
  shape of a token (`ssatokenkeep.proves_shape`). wasm32 loads the shape.
- A value of an **`Option[T]` whose `T` is a box** that is never null is the
  box of its payload, and null is `None` (`ssasem.niche_option`: a record, a
  tuple, an owned array, a map, a `string`, a `str`, an enum of boxes or an
  `Option` that is a box of two words). `semoption.niche`
  changes `Some(x)` and the read of its payload to identity ops before the
  unit plan, so the plan sees one unit. The release and the drop of the value
  are those of `T`, and they skip null. A map read of such a value gives the
  value or null (`__map_get_ref_impl`). Each other `Option` and each `Result`
  is a box of two words: the tag and the payload.
- An **`Option` of a scalar that stays in one body** is two values, a flag
  and a payload, and no box (`semoption.split`). An enum whose variants hold
  no field is such a scalar. Its origins are a
  construction, a checked operation and a `get` of a map. The `get` is one
  lookup of the address of the value slot (`map_slot`, `__map_slot_impl`),
  and the address is null when the map has no entry. The payload is the read
  of that slot at the `get` (`map_slot_get`). An `Option` that a function
  returns, stores or passes is a box, and its `get` calls a kernel that
  builds the box (`__map_get_impl`, `__map_get_cell_impl`).
- A **lend of a `string` part to a `str` part** is a retag (`str_as`) when
  the two types have one layout: a tuple, an array, an `Option` or a
  `Result`. Each instance of a generic enum has its own shape tags, so the
  lend of an instance builds a value of the other instance
  (`semsource.rebuilt`). An array of instances lends in a loop, one element
  at a time. A recursive enum lends through a helper function
  (`__sem_lend_`) that calls itself for each part of its own type.
- An **insert into a map of boxes** gets the old box from the put, with the
  unit of the map, when the map holds the key. For a new key the put gives
  null. The lowering marks the call (`rcsigs.Marked`) and releases a result
  that is not null. For other values the put gives a word.
- An **insert of a string key or a cell key** gives the key to
  `__map_insert_impl`. When the map holds the key, the insert keeps the
  stored key and releases the new one. A scalar key goes to
  `__map_put_impl`, which skips this check. The keyed put cannot release a
  struct key. Thus the lowering releases a struct key when the length of the
  map does not change.
- The certifier reads a **store of null** into a slot as a take of the load
  of that slot. When each path from the load to the store spends the load
  more times than it retains it, the null is a `None` that overwrites the
  slot (`rccertify.spent_before`). Then the load gets the unit of the slot,
  and the store takes no load if that load is the nearest load of the slot.
- On a native target the **narrow fields of a variant share one word** when
  two or more of them fit in 64 bits (`semsource.packing`). A narrow field is
  a boolean, a `u8`, an `i32`, a `u32` or such an enum. The fields of one
  byte are at the low bits, and a field of 32 bits starts at bit 0 or at
  bit 32. The word is where the first narrow field was, and each other field
  keeps its order. The schema of the variant and its declaration have the
  word as one field of 64 bits, so the count of words, the reuse, the release
  and the proofs read whole words. A record and a tuple keep one word for
  each field, and so does each box on wasm32.
- A **string** box is a data
  pointer and a length, released through `__fern_str_free`; a fused string
  carries its bytes behind the same block, and a grown one (the
  self-append's fallback, `__fern_str_grow_fresh`) records the block's
  capacity in the word ahead of its count and is freed at that capacity.
- `string_from_bytes_unchecked` consumes its byte array. A unique array
  becomes the string in its own block, with no allocation. It is a fused
  string when its capacity is its length. Otherwise it is a grown string, and
  its bytes move up one word. On wasm32 the bytes move down four bytes, and
  the block keeps its size. A shared or immortal array is copied.
- The count word is a signed 32-bit integer. A count below zero marks an
  **immortal** box (a literal, a static empty array, a `.rodata` closure
  cell): every retain, release and uniqueness test skips it, so a reuse never
  hands back read-only memory. A literal that reaches a raw write is a fresh
  heap box instead. The storage proof crosses containers, cells, parameters
  and call results (`ssarawflow.reached`, `ssaunits.write_rows`). Each literal
  evaluation gets its own box, and existing aliases observe the write.
  `__fern_rc_is_unique(p)` is 1 only for a live
  heap box with count exactly 1; null and anything below the low-address
  guard answer 0, so it is safe on a slot that may hold a scalar.
- An inline count or uniqueness test skips an odd address, which is a
  tagged view, and an address below the guard. The mark 4 (`aligned_rc`)
  says the value has no tag in bit 1. The mark 8 (`ir.boxed_count`) adds
  that it is a value of a record or of an enum of boxes. Such a value is
  never an odd address, so the emitters test only the guard
  (`ssadeps.even_values`).
- Releases free at the last count through a size-classed freelist
  (`__fern_arr_dec`, `__fern_rc_dec`); `__fern_alloc_reuse(token, slots)`
  hands a dead box of the right class back as the new allocation and files a
  mispaired one on its freelist.
- Under `FERN_SANITIZE=1` (or `-sanitize`) a freed block is poisoned with a
  marker in its count word and never recycled, an over-release and a touch of
  a poisoned block are fatal with a backtrace, and a leak census prints at
  exit; `FERN_LEAKCHECK=1` is the census alone.

The drop helpers the lowering emits per type (`__sem_release_<T>`,
`__sem_drop_<T>`) are the same code a map's column release calls on the
entries it supersedes or walks (`release_helper_name`), so one release
discipline covers values the frame holds and values a container holds.

The drop helper of an enum finds the variant of
its box before it releases the fields (`ssarc.drop_variant_fields`, and
`ssarc.drop_variant_chain` for a type that holds itself). With four or fewer
members that hold a counted field, it tests each of them in turn with
`variant_is`.

With more such members, the helper branches on a table when the tags of all
members are consecutive (`ssarc.variant_table`). The op `variant_index` gives
the place of the member in the order of the tags. A `br_table` with one entry
for each member then goes to the arm of the member. The tags of the variants
of an enum are consecutive. When each variant is the box of a struct, a struct
of a different type can have a tag between them. A `variant_index` op keeps
the shapes of all the members, and each emitter stops the compile when they
are not consecutive in its table.

When the tags are not consecutive, the helper does a binary search on the
tag with the op `variant_below` (`ssarc.variant_search`). The bounds of the search are the
members that have an arm, and the member that follows each of them in the
order of the tags (`ssarc.tag_bounds`). A box with a tag from one bound up to
the next bound takes the arm of the first one, so the search ends with no
equality test. The order of the tags is the order of the shapes in the struct
table, which `ssarc.Helpers` holds. Each `variant_below` op keeps the index
that the lowering read, and each emitter stops the compile when its own table
gives the shapes a different order (`ircore.require_variant_order`).

A `match` on an enum lowers to a chain of blocks, each of which tests the
variant of the same value. A chain with more than four tests can use a table.
For a boxed enum, the structurizer keeps the tests when the enum has six or
fewer variants. This keeps small recursive matches cheap on their common
first arms (bench/perceus_deriv.fern). Otherwise it emits tables (`ssarc.chains_of`,
`ssarc.chain_table`). Each block after the head must hold only its test and
have one predecessor. The plan must do nothing in it and on the edge into it
(`ssarc.quiet_block`). The members of the enum must have consecutive tags
(`ssarc.member_order`). When no variant of the enum holds a field, the value
is the index of its variant. The table then uses the value with no
`variant_index`.

The code depends on the number of tests, not on the number of variants. The
tested variants divide into groups (`ssarc.entry_groups`): a step of more
than eight between two tags starts a new group. A binary search finds the
group (`ssarc.chain_search`). A group with four entries or fewer tests each
one. A larger group has a table from its first tag to its last tag
(`ssarc.chain_group`). Each variant with no test, and each tag outside the
table, takes the false edge of the last test. An entry runs the steps of its
edge. A function that suspends keeps its tests,
because the state transform has no edges for a table. `irverifyrc` follows
each target of a `br_table` when it checks a reuse site.

The drop helper of a recursive type bounds the stack that a release uses
(`ssarc.late_of`). A type is recursive when the release of a value of it
can run the release of a value of it, through each container and each named
type (`ssarc.recursive`). A child that the loop of a chain drop takes uses no
call, so a list whose only link is its next node is not recursive, and a type
that holds such a list has no count for it. The helper counts its depth in word 0 of
`__fern_drop_state` (`ir.op_drop_state`). At a depth of `LATE_DEPTH` (256) it
calls `__sem_drop_<T>$late` and returns. That helper drops the children of
the box as the drop helper does, but it puts each child of a recursive type
on a list (`__sem_late_push`), and a map gets a closure that does the same
for its values (`__sem_release_<T>$late$env`). Word 1 of the drop state is
the head of the list. Each cell of the list holds a box and the closure that
releases it. The helper that goes back to depth zero releases each box of
the list (`__sem_late_run`), and a box that is again too deep goes on the
list again. Thus the stack of a release holds 256 levels at most, for each
depth of the data, on each target. The caller of a drop helper frees the box
when the helper returns, as before, so each fast path of a release is
unchanged. An enum that links its next node still takes its last child in a
loop, and that loop does not count as a level. A helper that takes each
recursive child in that loop calls no helper, so it has no count.

The drop of a function value tests which closure environment the value has.
The drop of a `dyn` value tests which type the value has. Each environment or
type that has a child to drop needs one test. A drop site makes four tests or
fewer inline. With more tests, the drop helper of the type makes them
(`ssarc.shares_tests`, `ssarc.tests_helper`), and each drop site calls it.
Thus the code grows with the count of the closures and not with its square.
The name of the helper comes from `ssasem.type_key`, which also gives the
parameters and the result that are `own`.

The uniqueness test and the free of such a value stay inline, and such a
value can hold each type. Thus the helper for a box that is too deep also
puts each child of those types on the list (`ssarc.holds_any`), with a
release helper for the type. The drop helper of a `@secret` record counts its
depth as each other drop helper does. A wipe helper
(`__sem_release_<T>$wipe`) releases its box, so at `LATE_DEPTH` it puts the
box itself on the list, with the closure `__sem_release_<T>$wipe$env`.

### 2.1 One context per heap

Counts and the allocator's freelists are not atomic, and stay that way
(#11914; `docs/MULTICORE-RESEARCH.md` C1). The guarantee that makes this sound
is that no two contexts ever run Fern code against one heap. Each boundary
where a second context exists holds it in its own way:

| Boundary | What crosses | What holds it |
|---|---|---|
| `proc_fork`, `subprocess`, the forked `serve` workers | a copy-on-write heap, then pipes, argv and exit codes | separate processes |
| `signal_catch` and its siblings | a signal number | the handler is a fixed stub that sets one flag the program polls; no builtin installs a Fern function as a handler |
| tasks, `Future` combinators, `std/sim` | values in the one heap | one thread; a task parks only at `__task_park` |
| wasm `async function` exports and imports | canonical-ABI copies | the export signature admits scalars only |
| `-shared` exports | C arguments | `__fern_busy`, a futex lock: each export entry takes it and waits while another thread holds it; a `__c_call` gives it back for the call, so a C callback entering an export on the same thread still runs, and another thread can run while this one is in C; a give that wakes a waiter keeps the turn for it, so a thread that asks again at once waits for up to 1 ms and does not take the turn back |
| `-shared` exports of a `@norc` function, such as the AAudio data callback of `std/android/audio` | scalars and raw memory | the `@norc` rule (E102): the function has only scalars. It calls only `@norc` functions, C imports of at most six integers and the raw memory intrinsics, so it touches no box and no allocator. Its entry takes no turn on `__fern_busy` and does not write `__fern_stack_top`, so it runs while another thread runs Fern code. Its call to a C import goes through a `__c_callN_unlocked` shim, which gives no turn back, because the function holds none. A call from other code to the same import keeps the `__c_callN` shim. It shares memory with that thread through the atomics; `TestSharedLibBusyLock`'s `norc` mode calls one, which also calls `clock_gettime`, while another thread holds the turn, and `TestSharedLibNoRCCallsCDirectly` checks the shim of each call on the four `-shared` targets |
| `@callback` targets of an executable that are `@norc`, such as a callback on a dispatch queue of macOS | scalars and raw memory | the `@norc` rule (E102), as in the row above. An executable has no `__fern_busy`, so each call to a C import of at most six integers moves registers only. Its entry writes no state of the runtime. `std/handover` moves words to the thread of the program through the atomics; `TestArm64DarwinForeignThread` runs one on Apple Silicon |

`TestX86_64SignalPreemption` and its arm64 sibling hold the signal row under
real preemption. They interrupt heavy count traffic with signals sent from
outside, and require the same output and the same census as a quiet run.
`TestSharedLibBusyLock` holds the `-shared` row on x86-64 and arm64. Six
threads call into the object at once, with heap traffic and same-thread
callbacks, and each result is correct. A thread that enters while another
one runs a long call waits for it.

Under `-sanitize`, the census of each allocation and each release checks the
rule. An executable checks the stack, and a shared object checks the thread
that holds the turn (`SANITIZER.md`, "One context per heap").

An abort or `exit` ends the process with `exit_group`, not `exit`, so a
report inside a host's thread takes the whole host down rather than one
thread (#12169).

After a fork, each block of the heap below the bump cursor shares its pages
with the other process. A write to a shared page copies it, 4 KiB at a time,
also inside a huge page. Thus each process that `proc_fork` gives records
that cursor in `__fern_fork_mark`. The child then moves its cursor to the next
2 MiB, at most to the end of the heap. Its fresh memory thus starts in a huge
page that it does not share. The parent keeps its cursor. A program that forks
for each request would otherwise lose up to 2 MiB of its arena each time.
`TestSelfHostWorkerFreshMemoryAfterFork` counts the faults.

A large block is a block of 512 KiB or more. When `__fern_alloc` takes a large
block below the mark from its free list, it calls `__fern_large_reclaim`.
That routine gives back the whole pages of the block after its first page
with `MADV_DONTNEED`. A write then takes a fault for a zero page, which can be
a huge page. Each process records a successful reclaim in a bitmap, with one bit
per 512 KiB of the configured arena. Large blocks start at least that far
apart. Reusing a recorded block keeps its private pages. A successful fork
clears the used prefix of the bitmap in both processes. A block outside
the bitmap in an adopted arena still gives back its pages on reuse.
`__heap_adopt` sets the mark to zero.

A program that does not fork has no such code, and macOS keeps no mark.
`TestSelfHostForkGivesBackSharedLargeBlocks` counts the faults.

A new boundary (`spawn`, an `interrupt` attribute) lands with its own check,
never as a convention.

## 3. Debugging

In the order they are usually reached for:

1. `FERN_SANITIZE=1` on the compile of the failing program: one flag over the
   over-release trap, the use-after-free quarantine and the leak census. A
   clean run prints nothing. `docs/SANITIZER.md` has the contract.
2. `FERN_IR_VERIFY=1` on the compile: the plan replay, the SSA and schema
   checks and the IR verifiers, exiting 4 at the op the lowering produced
   rather than where the machine code falls over.
3. `FERN_RC_CERTIFY=report` with `FERN_RC_CERTIFY_MEMO=0`: the certifier's
   census over every function (`FERN_RC_CERTIFY=mutate` adds the mutant
   outcomes), and `FERN_DEBUG_RC_CERTIFY_DUMP=<name>` (or a
   `<prefix>*`) to print the lifted SSA it read, under the report mode and at
   a refusal.
4. `FERN_DEBUG_SEM_DUMP=<function>`: the semantic graph as the inliner leaves it,
   before the plan.
5. `FERN_CLIFF_REPORT=1` on a run of the compiled program: how many appends
   found their array shared with room to spare and how many bytes they copied
   (`__arr_push_shared_count` / `__arr_push_shared_bytes` from Fern;
   `scripts/cliff-bench` for the compiler compiling `checker.fern`). A copy at
   a site means a second holder; `docs/LOCAL-DEV-LOOP.md` gives the gdb
   methods that name it: a breakpoint on the copy sites with the caller
   chain for an attribution by function, and a watchpoint on the box's count
   word for the holder's exact retain and release.
6. `__rc_underflow_count()` from Fern, `FERN_RC_UNDERFLOW_TRAP=1` to make the
   first over-release fatal at its dec, and `FERN_DEBUG_RC_FREE=1` for the
   quarantine alone.

Which suite proves what, and which look authoritative and are not:
`docs/TEST-GATES.md`. The fixpoint is self-referential and blind to a stable
miscompile; `internal/testing/e2ecompiler` is primary on a lowering change.

## 4. What is not here

- The reuse pairing is decided in the lowering, not the plan, so the replay
  does not see it and the certifier is the only check on it (#11909 proposes
  tokens as plan units).
- A gate knows the ABIs of its own unit only. An instance of a generic
  function gets its contract from its declaration, with the binding of the
  request that made it (`semsource.instance_contract`). A runtime unit is
  lowered when a program first needs it, after the program's gate exists, so
  the routines that a program calls there, and the helpers that `ssarc` and
  `ssabytes` generate, have rows in `rcsigs` instead.
- The certifier reads each parameter of a byte-view helper that only reads
  its views (`ssabytes.reading_helpers`) as a borrow in the helper's own body
  (`rccertify.own_abi`).
- The helpers that copy a sent value have a contract too
  (`rccertify.send_abi`). They borrow the source and the table of copied
  boxes, and they return a fresh copy. `__sem_seen_new` returns the table as a
  fresh unit, and `__sem_seen_free` takes it. The table keeps the addresses of
  the boxes as words, so the certifier does not know that a copy in it lives.
- The certifier checks the body of a suspending function, not the frame that
  `suspend.transform_state` adds to it. The transform's tests are the only
  check that a resumed frame restores each word that it saved.
- The analyses in section 1.3 are separate walks with separate soundness
  arguments; their seams are where the imprecisions sit (#11910 proposes one
  forward model they all query).
- The planner's take through a record whose slot is read once, into a field
  of the record it holds, let the compiler's own build free a shared array
  early when a local reuse of identical reads made such shapes common
  (#12135).
- Each shape the native compiler's reuse promised and the self-host port
  preserves is listed in `docs/REUSE-CONTRACT.md` and
  `docs/SELFHOST-PERCEUS-REUSE.md`; the Koka and Lean comparison is
  `docs/PERCEUS-COMPARISON.md`.
