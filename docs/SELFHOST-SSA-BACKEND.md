# The self-host SSA backend: `-backend ssa`

Status: [reference] landed 2026-09-16 for arm64 (`arm64-linux`, `arm64-darwin`,
`arm64-android`) and x86-64 (`x86-64-linux`), opt-in; since 2026-09-17 every
function of the compiler compiling itself goes through it; the default on
both native ISAs since 2026-09-18; **the only emitter on them since
2026-09-22**, when the stack machine's per-function driver was deleted.
Owner: compiler / self-host. This is the register-allocating SSA backend
track of #4112. Step 5 of `docs/NATIVE-RETIREMENT.md` removed the Go SSA
emitters. This is the only register path. The measurements are in `docs/ssa-log/` (the entries whose names carry
`selfhost-ssa-backend`).

## What it is

The self-hosted compiler lowers every function to the stack IR through the
typed lowering, whose last stage is `ssarc`.
On wasm the backend instruction-selects that stream onto the machine's own
stack and locals. On the native ISAs the register path in `asm_arm64_ir.fern`
and `asm_ir.fern` is the emitter — the stack machine that used to stand
beside it, pushing every value and popping every operand, is gone. For each
lowered function it:

1. lifts the ops to SSA with `ssa_lift.lift_from_ir_prod`, which admits the
   integer spine (constants, locals, the integer operators, `not`, the width
   casts), the structured control flow, every `call_direct`, and the box ops
   spelled onto the flat backends' layouts (`ssa.fern` kinds 40 to 50: a load
   and a store at an offset, the bounds-checked element read and store of a
   length-prefixed box, the bounds-checked byte of a string, the address of a
   function, a shape or a string literal, the rc-headered allocation, and
   the two ways the runtime is called), and bails on anything else, naming
   the op;
2. takes the unit's leaves inline (`ssa.inline_leaves`): a function of one
   block, or a chain of blocks each branching to the next, that calls nothing
   and returns a value in at most twelve computing instructions, unless it is
   declared `@noinline`. Its body is already reference-counted as the
   callee's, so the splice keeps every retain and release the call made;
3. maps a pure operation that repeats an earlier one in its block, the same
   operation on the same operands with constants compared by value, onto the
   earlier one (`ssa.merge_duplicates`; loads, calls and integer divisions are left
   alone), so a rotate whose operand is written out twice has one operand.
   A float constant that repeats in its block is one value too, so the two
   `1.0 - t` of a bilinear mix are one subtraction.
   A float compare of a value with itself is a constant when the value is
   not a NaN: an integer that became a float, a constant, or a phi of such
   values (`ssa.fold_constant_operations`). The NaN test that `min` makes for
   `(w - 1) as f64` is then a branch on a constant, and
   `ssa.thread_forwarding` makes that branch a jump;
   makes a product of a value and a power of two a shift, with the constant
   on either side (`ssa.shifted_products`; the x86-64 emitter writes a shift
   of 1, 2 or 3 bits into another register as one `lea`);
   maps a load of a box's word 0, its shape, onto an earlier load of the same
   word that reaches it through blocks each entered from one predecessor, with
   no call, store or allocation between (`ssa.share_shape_loads`), so a
   `match`'s chain of variant tests loads the shape once;
   turns `(x >> n) | (x << (W - n))`, Fern's only spelling of a rotate, into
   one `rotr:W:n` unary on x at either width (`ssa.fuse_rotates`; a u32's
   left half is recognised through the zero extension that follows it),
   moves the constant of a `base + constant` address into the offset of
   its load or store (`ssa.fold_offsets`),
   replaces a signed 32-bit wrap by its operand where nothing reads the high
   half of its result (`ssa.drop_low_wraps`: a sum, difference, product,
   bitwise op or left shift reads only its operands' low halves, so the wrap
   after each 32-bit op stays only where the value reaches a comparison, a
   division, a right shift, a call, a store, a branch or a return; a loop
   counter's `i + 1` loses its wrap even there, when it runs only after the
   loop's own `i < n` test, since it cannot pass INT32_MAX), replaces a
   wrap, extension or narrowing cast by its operand when the operand's
   register already holds the result (`ssa.fold_extensions`: a wrap or a
   32-bit load leaves a sign-extended i32, a u32 wrap a zero-extended u32,
   a 16-bit load, a u16 cast and an `and` with a constant below 65536 leave
   0..65535, the sum of two such values is a non-negative i32,
   and a byte load, a u8 element, a string byte, a compare, a bit count and
   an `and` with a byte all leave 0..255; a phi or a select holds what all
   its operands hold, found by a fixed point that starts full), gives a
   load, or a byte store, at `add(a, b)` the address `a + b` when the
   full-width sum is read nowhere else, and gives the load a constant that
   one side adds as its offset (`ssa.fold_sum_access`: the read of a word
   of an array is `8(base,index)` in one x86-64 instruction; the x86-64
   emitter also gives the constant of an add that other reads share to
   each read, `ssa.shared_sum_offsets`, so that the sum holds no register
   across a loop), then
   drops what nothing reads (`ssa.prune_dead`), which is the rotate's shifts,
   most of the zeros the lift gives declared locals and the loop-header phis
   nothing reads (the lift gives a header a phi only for the slots the loop's
   body writes), then sends each arm of a boolean phi that only a branch
   reads to that branch's targets, on the arm's own comparison or to the side
   its constant picks (`ssa.thread_bool_joins`: a predicate spliced into its
   caller brings its `&&` or `||` as such a phi), and prunes again; then
   turns a chain of four tests or more of one i32 value against constants
   (`==` joined by `||`, or `!=` joined by `&&`) into a switch on the value
   less the least constant, when each match goes to one block and the
   constants span at most 64 values (`ssa.switch_or_chains`). Each native
   backend emits a switch of two targets and at most 64 entries as one test
   of a bit in a 64-bit mask (x86-64 `bt`, arm64 `lsr` and `tst`), not as a
   jump through a table; then
   replaces a switch where each entry only gives a constant to a return or to
   one phi (`ssa.constant_switches`). Entries of 0 and 1 are the bits of one
   word, and entries of one byte are a static array. For larger constants the
   switch stays, and the entries with the same constant go to one block; then
   maps a multiply, divide or remainder onto the same operation in a block
   that dominates it (`ssa.merge_duplicates` with `across`). A cheaper
   operation stays, because it costs less to compute again than to keep live
   across blocks. Then it sends an edge past a block that only tests a value
   against a constant when the tests above that edge decide it
   (`ssa.known_tests_threaded`). A block that the edge then enters from one
   jump alone joins that jump's block. Thus the chain of tests of a reuse
   token keeps one block on each side of each test, as `ssa.split_tokens`
   needs, and the certifier walks fewer paths. Then it
   moves each pure integer computation in a loop whose operands do not
   change in the loop to the one block that enters the loop
   (`ssa.hoisted_invariants`). A computation of constants only stays. A
   lane operation with no effect moves in the same way (`ssa.pure_lane`):
   a splat, the replace of one lane, the arithmetic and a swizzle are
   examples. A lane value of constants moves also, because it takes more
   than one instruction to make. A
   length that the loop head loads moves with a binary computation that
   reads it, when nothing in the loop can change a length. Another
   block of the loop can also load the length of an array. That load moves
   only when the array cannot be null in front of the loop
   (`ssa.never_null_at`), and only out of a loop with no loop in it. `None`
   of an option of an array is null. An array is not null after a test for
   null, or after a load through it. A load of a
   field of a record or of a tuple can move too, when the record comes from
   before the loop. The loop head must also load a word of that record at
   the same offset or further in. The head runs each time the block before
   it runs, so the moved load reads memory that the record holds. No other
   code changes a field of such a record while the loop reads it. The load
   stays when the loop stores to a field or to an address. A
   constant stays in the loop, where a target can use it as an immediate,
   and the moved computation reads a copy of it. The arm64 backend then
   moves a constant that costs an instruction in each trip
   (`ssa.hoisted_constants`): a value outside 0 to 4095, which is not the
   immediate of an add or a compare, or an operand of a multiplication,
   which takes no immediate. It moves out of a loop that makes no call that
   returns. In a loop with such a call it stays, because it then goes to a
   frame slot and each read makes it again. x86-64 takes these constants as
   immediates, and there a constant in a register costs the split of a
   spilled value around an inner loop, so x86-64 moves no integer constant.
   Each backend moves a float constant, which goes through an integer
   register on its way to a float register.
   Inner loops go first.
   A loop with a second way in keeps its instructions. A division moves
   only when its divisor is a constant other than 0 and -1. Equal
   computations that move to the same block become one value;
4. once the certifier has read that form, gives each side of a uniqueness
   test its own copy of the blocks that test the reuse token again, with
   each of those tests decided (`ssa.split_tokens`), gives each other reuse
   allocation of such a token a branch on the token, so that the side with
   the box writes neither the shape nor a word that the box already has
   (`ssatokenkeep.keeps`), turns a branch into a jump when a branch above
   it tested the same value against zero, below one side of that branch or
   at the join of its two sides (`ssasame.decided`), gives a cons-tail loop with two hole positions
   one phi for the address of its hole (`ssaholeaddr.addresses`), gives a
   cons-tail loop a cell in the frame for its result and starts its hole at
   the address of that cell, so that a fill is one store with no null test
   and a return reads the cell (`ssaholecell.cells`, `ssa.FRAME_CELL`), marks
   each
   reuse
   allocation whose token is null so that it calls the fresh entry of the
   helper with no test (`ssa.fresh_boxes`), then turns each branch whose two arms
   compute a few pure integer values and meet again, at a join's phis or at
   a return each, into straight-line code (`ssa.select_branches`): the arms'
   instructions move up into the branching block and each value they chose
   between becomes a `select`, which x86-64 emits as `cmov` and arm64 as
   `csel`, on the flags of the compare fused into it when nothing else reads
   that compare. An arm holds at most three instructions, none of which
   loads, stores, calls or divides, and the join holds at most two phis; a
   float the arms choose between stays a phi in its float register, and a
   branch whose condition a call or an inline rc primitive computes, or
   negates, stays a branch, since computing it already branches. A branch
   that compares two floats with `>` or `<` and chooses between the same two
   is the exception: the value is a pick (`fgt_pick`, `flt_pick`), which
   gives its second operand for a NaN and for equal operands. A pick is one
   `maxsd` or `minsd` on x86-64, and `fcmp` with `fcsel` on arm64. For a
   pick, the join can have other predecessors: its phi then reads the pick
   on the edge from the branching block. Thus `x.max(y)` keeps the branch on
   its NaN test and has no other branch. Only the
   branching block then enters the join, so the join folds into that block,
   and two such branches in a row become one block. A join that jumps back to
   the branching block stays a block of its own. What
   moves holds no reference-count operation, so the certifier's proof of the
   branching form holds of this one. A branch the data decides at random
   mispredicts half the time and a conditional move never does: a min over
   random bytes runs in a third of the time. The same step fuses each
   branch-free carry out of a 64-bit add, `(x & y | (x | y) & ~s) >> 63` over
   `s = x + y` or `x + y + c`, and each borrow out of a subtract into one
   `carry` (`ssa.fuse_carries`, #12558), which arm64 reads off the flags
   after `cmn`, `cmp`, `adcs` or `sbcs` and x86-64 after `add`, `sub`, `adc`
   or `sbb`. An incoming c must be 0 or 1, a shift right by 63, an and
   with 1 or another carry, for the flags to agree with the formula. P-256's
   field multiply takes 20 ns in place of 31 ns on Apple Silicon. The
   or and the sum of the two half carries `carry(x, y)` and
   `carry(x + y, c)` become the one carry of `x + y + c`. The step then
   puts the members of a carry chain next to each other in their block: a
   sum, its carry, and the add that reads that carry. `ssa.carry_roles`
   gives each member a role, and the emitters keep the carry in the flags
   from one member to the next, so a multi-word add is one `add` and then
   `adc` for each word (`adds` and `adcs` on arm64). A carry gets a
   register only when a reader outside the chain uses it (#15728). Two
   constants of one value match as one operand, and a word whose constant
   is 0 matches in its folded form `x - c` or `x + c`. The constants that a
   carry reads go to the start of the block, so the subtract of a modulus
   is one chain too (#17029). The branch-free select of constant-time
   code, `x ^ ((x ^ y) & m)` with the mask `m = 0 - (c & 1)`, becomes a
   `select` on `c & 1` (`ssa.fuse_mask_selects`, #17029): one `cmov` on
   x86-64 and one `csel` on arm64, which take the same time for each c.
   Selects on one condition that follow each other test it one time.
   On x86-64, `a * b` directly before
   `__mulhi_u64(a, b)` is one `mulxq` for both halves. The `mulxq` reads
   one factor from `%rdx` and the other from its register or its slot.
   It writes each half into its home register. A low half in a slot goes
   through `%r11` and a high half in a slot through `%rdx`. The `mulxq`
   does not change `%rax`, so a value in `%rax` stays live across it. A
   lone `__mulhi_u64` is a `mulq`, which writes `%rax`. The step
   then lets a call return from its own block when its result reaches the
   return only through joins (`ssa.return_calls`): the last operand of an
   `&&` or an `||` that the function returns is then a tail call. Last,
   a chain of byte appends in one block, where only the next append reads
   each result, becomes appends of up to four bytes (`ssa.fuse_byte_pushes`).
   A fused append checks the room one time, stores the bytes with one move
   and adds their count to the length. When the bytes are the low bytes of
   one value in order, it stores that value. The slow path is one call to
   `__fern_arr_pushn_owned_u8`, which appends the bytes one at a time.
   A chain of word appends becomes one check of the room, a store for each
   word and one store of the length (`ssa.fuse_word_pushes`). A chain has up
   to 8 words, which live until the last append. The slow path is one call to
   `__fern_arr_push_room`. The words are stores, so a float goes to the array
   from its float register;
5. allocates registers with `ssa.regalloc_linear` over two pools: the
   caller-saved registers (x0 and x9 to x15 on arm64; rax, rsi, rdi and r8
   to r10 on x86-64) and, for a value live across a call, the callee-saved
   ones (x19 to x28; rbx and r12 to r15);
6. emits the function on the conventions the stack machine established:
   the same frame record, parameters read from the caller's slots
   (`[x29, #16 + 16*i]`, `16 + 8*i(%rbp)`), the result in x0 or %rax, calls
   made by pushing the arguments and calling the same `__fn_*` and runtime
   symbols. Each op is selected from the same instruction table
   (`ir_bin_asm`, `ir_div_guarded`, the literal-divisor forms on x86-64).

A function the lift or the emitter cannot take is a **refusal** naming the
function and the op (`ircore.ssa_refuse`, exit 70), never a fall-through:
there is no other emitter. Every op the lowering produces has an arm, so
that refusal is a compiler bug report. `FERN_DEBUG_SSA_REPORT=1` prints, on
stderr, one line per function whose lift or emit took over 200 ms, with both
times and its op and slot counts. `FERN_DEBUG_SSA_ALLOC=<function>` prints that
function's register form, each block with its position and whether it is
cold, each call with its cold kind, and each value's interval, spill weight
and home (`ssa.print_alloc`). `FERN_DEBUG_SSA_ALLOC=*` prints each function of
the module. Nothing about the emitted program changes with it.
The compiler also accepts the older names `FERN_SSA_ALLOC` and
`FERN_SSA_DENY`. Each debug-prefixed name takes precedence when set,
including when its value is empty.

`FERN_DEBUG_SSA_DENY=<mask>` keeps the allocator off each register whose bit is
set, on x86-64 and on arm64. The bit of a register is its allocator index.
On x86-64 the integer registers have the indexes 0 to 13:

- 0 to 5: `rax`, `rsi`, `rdi`, `r8`, `r9`, `r10`.
- 6 to 8: `rcx`, `rdx`, `r11`.
- 9 to 13: the saved registers.

The float registers have the indexes 14 to 26. A denied register is still a
scratch register, and it still carries an argument or a result.

The mask changes the emitted program and not its behaviour. A test runs one
program with different masks and compares the results. The mask 16383 puts
each integer value in a frame slot, and 16319 leaves `rcx` as the only
integer register. An emitter that reads an operand to a scratch register
that holds a different operand shows as a different result
(`docs/ssa-log/2026-11-15-e-a-compare-from-memory-keeps-its-base.md`). `-backend ssa` names the register path explicitly and is
byte-identical to omitting the flag; `-backend flat` is refused on the native
ISAs and names wasm's one emitter.

## Why per function

Native's `-backend ssa` replaces the whole program's emitter and carries its
own copies of the runtime helpers. The self-host did not need to: the stack
IR already contains every reference-count operation as a call to a runtime
helper, and the helper bodies are emitted from the same needs table whichever
emitter marked them (`helper_call_needs`). An SSA-emitted function therefore
kept the memory model of the stack-machine function beside it, and the two
could call each other because the argument convention was the same. That is
what made the mixing sound while both emitters existed, where the semantic
lowering's mixed modules were not: there the two halves disagreed about
ownership, here they only disagreed about where a temporary lives.

The per-function granularity is what made the track measurable from its
first day: the whole examples corpus built and ran with the flag on, and a
tally said how much of each program the new emitter produced. With the stack
machine gone the granularity is still per function, and the stack ABI it
established is what every caller outside a unit's own direct calls still
uses.

## Calls: two entries per function

Pushing every argument cost about 15% of the static instructions on the
compiler compiling itself (x86-64, 38k `pushq` and 34k `addq $n, %rsp` of
481k), plus a load of each parameter back in the callee. On x86-64 a
function with parameters now has two entries:

- `__fn_<name>`, the stack-ABI entry, loads the first six arguments from the
  caller's stack into the caller-saved pool (`%rax, %rsi, %rdi, %r8, %r9,
  %r10`, in pool order) and falls through into
- `__fn_<name>.r`, the register-ABI entry, where the body starts with them
  already there. A seventh parameter onward is read from the caller's stack
  either way.

A direct call to a function the same unit emits (`reg_entries`, built by
`emit_module_funcs`) moves its first six arguments into the pool in parallel
(`ssa_parallel_moves`, which phi edges use too) and calls the `.r` entry.
With six arguments or fewer there are no pushes and no pop. Past six, the
caller pushes only the rest, where the stack entry reads them. Then it
reserves the six slots below them with no store (`ssa_stack_args`). A call through
a function value passes its arguments the same way (`ssa_call_ind`). A tail
call takes six arguments at most, and reads no view in the frame
(`ssa.tails_of`). On x86-64 the value names its callee's `.r`
entry. On arm64 it names `.k`, which takes every argument in an integer
register and moves each f64 parameter into the float register `.r` reads it
from, since a call through a function value need not know the callee's float
mask. Everything else keeps the stack entry — runtime helpers, `__c_call`, the
flat-op arms, hand-written stubs, dyn-dispatch calls, and a direct call across
per-module units — so a callee the registry does not name is still called
correctly. The pool is the
argument order because it is also where the allocator homes caller-saved
values: `ssa_arg_prefs` asks for a parameter's arrival register and an
argument's departure register. The allocator asks the result register for a
returned value, and a phi hands whatever register it asks for to the values
it merges (`ssa.return_prefs`). A call's result may keep `%rax` when its
dying first argument was there, so `s = f(s, …)` moves nothing when `s` does
not live across another call.

Measured 2026-09-23 against the same tree without it, x86-64:

| subject | before | after |
|---|---|---|
| `checker.fern`, static instructions | 479,522 | 466,435 (-2.7%) |
| of which `pushq` / `addq $n, %rsp` | 50,825 / 33,809 | 31,463 / 21,501 |
| stage-2 compiler binary | 10,863,416 B | 10,736,144 B (-1.2%) |
| stage-2 compiler compiling `ssa.fern`, Ir | 4,034 M | 3,971 M (-1.6%) |
| `bench/call_overhead.fern`, Ir | 22.0 M | 17.9 M (-18.9%) |
| `tokenize` / `sort_ints` / `enum_match` / `record_update` | | -4.5% / -4.5% / -3.1% / -1.9% |

The compiler's values mostly live across calls in callee-saved registers,
so many of its arguments become a move rather than disappearing; what goes
is the store and reload through memory, and the pop.

arm64 has the same two entries over x0 and x9..x15 (eight arguments in
registers, stack slots 16 bytes apart): `checker.fern` 459,464 -> 444,286
static instructions.

The two runtime helpers the compiler calls most, `__fern_arr_dec` (10,267
sites on `checker.fern`) and `__fern_str_free` (6,823), are hand-written
and began by loading their one argument into `%rax` / x0, so each has a
`.r` entry after that load (`ssa_reg_helper`): `checker.fern` falls to
449,708 static instructions (x86-64, -6.2% on the stack ABI), and the
stage-2 compiler to 3,912 M Ir compiling `ssa.fern` (-3.0%) and 10,444,920
bytes (-3.9%). Both also have a `.u` entry just past their floor test (and
the string's tag test), where the count is read: the inline release guard
(`ssa_rc_dec`) and the generated release helpers' heads have tested the
floor already and enter there.

An inline retain, release or uniqueness test first tests that its value is a
box: no tag bit, and not below the heap floor. The test goes when a load from
the same value comes before each count of that value, in the same block or in
a block that dominates the count (`ssadeps.boxed_values`,
`asmcore.ssa_is_boxed`). The load read the box already. A sanitizer build
keeps each test.

A `-size` build (`FERN_SIZE=1`, `asmcore.EmitState.size`) trades that
inline guard for its call: a release calls the `.r` entry, and the retain
and the uniqueness test `ssa.rc_inlined` otherwise expands call their stack
entries, on both native ISAs. A fused uniqueness test (`ssa_fuse`) stays
inline. The inliner then splices only what is called once
(`semsource.BuildOpts.size`, `seminline.inline_leaves`): no leaf and no
shared body is copied, nor one the splices make a leaf, though a body
smaller than its call still is.
`-size` also drops the backtrace walk unless `-backtrace` is given. The
net-bench hello server is 2,206,008 bytes on x86-64 by default and
1,438,928 with `-size`, 2,347,664 and 1,560,968 on arm64
(`TestSelfHostSizeMode`); the guard's half of that is 1,664,832 and
1,757,584.

The rest of the track, in order:

1. The other hand-written helper with arguments (`str_concat`), by its own
   argument order. `str_eq`, `arr_inc_elems` and `alloc_reuse` have their
   `.r` entries. `str_eq` answers unequal lengths, and a first byte that
   differs from a literal operand's, inline before calling its entry.
   `alloc_reuse` returns a token of the right size inline, and calls its
   entry only for a token of another size (`ssa.inline_reuse_call`).
2. Indirect calls, function addresses, closures and dyn dispatch move to
   the `.r` entries together — the one step that can miscompile silently,
   since both symbols exist.
3. Once nothing refers to a stack entry, the shims go.

## A variant or a pair returned in two or three words

A function whose result is an enum, an Option or a Result with at most one
payload per variant, where the payload fits a word (a pointer, or an integer
no wider than one), returns the variant's position as its result and the
payload beside it: in `%rdx` on x86-64, x1 on arm64 and the global
`$__fern_ret_word` on wasm (`ir.op_ret_pair_word(0)`,
`ir.op_call_pair_word(0)`). Neither register is in either pool, and neither
an epilogue nor a call's result store touches it, so the callee sets the word
as the last thing before it returns and the caller reads it as the first thing
after it stores the call's result. The suspend pass keeps those reads in a
site's group with the call and its store, ahead of the mode test it adds after
a call that may park (`suspend.group_end`), so a function that may suspend
returns in two or three words like any other.

A variant whose payload is a pair, or a record of two fields, where each part
fits a word, returns in three: the position, and the two parts in the two pair
words. The second is `%rcx` on x86-64, x2 on arm64 and `$__fern_ret_word1` on
wasm (`ir.op_ret_pair_word(1)`), the registers the first two scalar lanes use.
A paired call's immediate names where its words land (`ssasem.pair_capture_imm`),
and the caller reads the second word before the first. It rebuilds the payload
as a construction inside the variant's, so split takes both apart and neither
the variant nor the payload is built. The record need not be built in the
callee either: a return of a construction hands on its arguments, and any
other return reads the two fields out. On the TLS hello path this spares
`Sealed`, `Wrote`, `ServerRun`, `Absorbed` and `Deframed`, six boxes a
request.
A function whose result is a tuple of two values returns the same way when
the second fits a word: the first element is its result, which may be as
wide as any result (an i64, a u64, a float), and the second the word. A caller rebuilds the pair from the two, and split reads
its projections off the construction, so the pair is never built; a return
that is not a construction (a join of two, a parameter) is projected in the
callee. A tuple of three or four scalars returns in scalar lanes, as a record of scalars does. A record of three or four fields whose counted fields are references that are not views returns in scalar lanes too. A lane with a reference carries its count: `ir.op_ret_counted_word` spends the reference in the callee, and `ir.op_call_counted_word` gives the caller a fresh one (`TestSelfHostCountedResultLanes`). A pair of scalars whose second element is wider than a word also returns in scalar lanes. A tuple of five or more elements, and a tuple of three or four elements with a reference after its first element, goes to an area of the caller's frame (`docs/RESULT-AREA.md`), as a record of more than four fields does. A tuple with records of scalars whose fields need more than four lanes goes to an area too, where the callee builds those records at each return. A tuple of three or four elements that holds a reference returns in words in three shapes (`sempair.pair_type`). The shapes are three references, two references and one scalar, and two references and two booleans. Each other such tuple goes to an area. Wasm spells a paired function's result from its lowered body, not its declaration. `TestSelfHostPairReturn` covers the shapes on the three targets, a pair and a Result returned across a park among them, and its `split` program pins a loop of three-word returns at no allocations.

`sempair`, which `seminline` runs once nothing more is spliced, chooses the
functions: nothing outside the bodies names one and every body that names
it calls it directly, so every call to it is rewritten with it. A caller rebuilds the variant as a branch on the position joining
one construction per variant, and split reads a match on the call off those
constructions, so the variant is never built. A function is paired only when
every caller takes the value apart, by matching on it, projecting it, or
returning it from a function that is paired too. A body the splicer left
dead, spliced into every caller and named by nothing, is no caller.
`seminline.without_spliced` empties each such body before the stages that read
every use, the field layout included. One caller keeping the variant whole would
have to build the box the callee no longer builds, and where the callee built
it in the box of a node it was consuming, as `std/pvec`'s path rebuild does,
that box was free. Pairing `__pv_with_in` regardless took `pvec_with` from
995 allocations to 1.1 million, every write copying the arrays on its path,
and five times the instructions. A callee that builds every value it returns
is the exception (`sempair.always_built`). It takes no parameter of the
result's type, and no payload it returns is made of constants only. Its box is
never free. A return of a variant with no payload, such as `None`, builds no
box in the callee or in the caller, so it does not change the rule. A caller that keeps the value whole builds one box from the
words, and the callee builds no box. The other callers get the words. One
`Some(now.add(d))` in `std/fetch` kept `Duration.add` boxed for every caller,
the reactor's wait among them.

A call through a function value follows the same convention for a tuple
result. The caller cannot see the body. Thus each function that a closure of
one type names must return in the same way. `sempair.valued` selects a
function type only in a whole-program build. Each closure of the type, and
each call through a value of the type, must be in these bodies. A closure
names a wrapper (`$wrap`) or a lifted lambda, and that function is the paired
callee.

A type is not selected when a value of it can reach code outside these bodies.
Such code is a callee with no body here, a map, a dynamic value, or a
construction hole. The signature of a function that code outside can call has
the same effect. The rule for a caller that keeps the result whole applies to
the type as a unit. The type stays boxed unless each function of the type
builds each value that it returns. Thus a fold that hands its tuple back to
the function keeps the box that the function uses again.

The call keeps its kind (`ssasem.call_value`). Its immediate names the values
that take the words, as the immediate of a direct call does. The contract of
the indirect call has one bit for each pair word that holds a unit
(`ir.call_units_word`). The certifier reads the origin of a pair word from
that bit. The `value` and `value-outside` programs of `TestSelfHostPairReturn`
cover the shapes, a result kept whole, and a park inside the function value.
They also cover the values that reach a task, a map and the loop of `map`.

The same rule holds one level down. A function returns a payload in two words
only while every caller takes the payload apart as well
(`sempair.payloads_whole`): a payload a caller keeps whole, by storing it,
passing it on or returning it from a function that hands it on in one word,
leaves the function in the two-word form with the payload in its box. A
payload read out of a split call is a construction for this purpose, so a
payload carried round a loop, as `__server_drain` carries its `ServerRun`,
still splits. The certifier reads which pair word holds a unit for which
variant from the declared result type (`rccertify.Abi.split_second`,
`split_third`), and a call that captures two words reads the first word's
mask from the split form.

## A record or an Option passed as its parts

A parameter that is a record of one to four fields, or of five to eight
scalar fields, travels as its fields.
Each field is a scalar or a reference that is not a view, and not a field
that is laid out in the box of its record.

A record with a field that is a record of scalars travels as its scalars at
each depth, in eight parts at most (`semscalarreturn.param_layout`). The body
must read each nested record only apart. A read of a nested record builds it
again from its parts. The passes that remove a record that is only read then
remove that construction. At a call, a nested record built for the call hands
on its arguments, and any other nested record is read field by field
(`TestSelfHostNestedParamParts`).

An Option of a
record of scalars, or of a scalar, travels as a Some flag followed by the
payload's parts (`sempair.scalar_params`, run before the
return pairing so the two compose). The rewrite happens on the semantic
form, before any backend sees the function, so the three targets need
nothing of their own: the body simply has more parameters, and each
backend takes its parameter count and float slots from the lowered body.
The IR verifier does the same (`irtables.fn_sig_index` reads the lowered
count over the declaration's).

A parameter is passed in parts when every reference to the function is a
direct call, as for a paired return, and the body only reads it apart: a
field read, a variant test, a payload read, or handing it on to another
parameter passed in parts. A record with a reference field also stays
whole when the result of the function is a record of as many fields, because
the plan can reuse its box for the result. A reference part keeps the mode
and the `own` of the record. Inside the body each read becomes a copy of the
part, and a copy of a reference part is then replaced by the part (a payload record is rebuilt from its fields, which `split_constructions`
then takes apart again). At a call, a record or a Some built for the call
hands on its arguments and a None hands on a false flag and zeros. Any other
record is read field by field before the call. Any other Option is taken
apart on a branch on its flag: the call's block ends in a test, one arm reads
the payload, the other makes zeros, and the call moves to the join with a
phi per part. Each such Option gets its own branch before the call is
rewritten. A parameter of the caller's own that is passed in parts is
read apart the same way and the caller's own rewrite turns those reads into
its parts, so a chain of wrappers passes the parts straight through.
`TestSelfHostScalarParams` pins a `Duration`, an `Option[Duration]` and an
`Option[i64]` crossing a module boundary, a method and a trait impl reached
through a generic at no allocations on the three targets.
`TestSelfHostCountedRecordParams` pins a record with an array field. An
array part keeps the bounds facts of its field: `ssabounds.caller_facts`
gives each array parameter the length and the bound of the elements that its
callers give it.

## A struct of one integer is that integer

`struct StreamId { number: i64 }` gives a number a type of its own. At run time
its value is the number, with no box (`semnewtype`). The pass runs when the
functions of the module are complete and before a pass reads ownership. It
replaces the type in each value, contract and schema, and a construction or a
read of the struct becomes a copy. So `StreamId[]` is an `i64[]`, and
`Option[StreamId]` is an `Option[i64]`.

These structs keep their boxes, because something names them by their type: the
key of a map, a value of a `dyn` type, a member of a union, a struct that a
builtin or a function with no body here takes, a struct in the signature of an
exported function, and a struct that is `@secret` or has a finalizer.
`FERN_DEBUG_NEWTYPES=1` prints each one with the reason.

A `@norc` function can use such a struct as a scalar, so there the missing box
is a rule and not an optimization. The pass runs for these structs also with
`-quick`, and E102 refuses a `@norc` function that uses a struct with a box.

A slot of a closure environment holds 32 bits on wasm. A captured struct of 64
bits keeps its box in the environment, and the body of the closure reads the
number. The environment of a `once` closure keeps the box for each width.

With `-g`, a binding keeps the type that the program gives it
(`ssasem.DebugName`), and the function keeps a schema for that type. So a
debugger shows `StreamId`, `Option[StreamId]` and the members of each.
`TestDWARFNewtypeVars` pins this.

`FERN_DEBUG_NO_NEWTYPES=1` turns the pass off. `TestSelfHostNewtypes` pins the
values and the allocations on three targets.

## A field laid out as its parts

The same shapes as fields: a record field that is a record of one to four
scalars, or an Option of one or of a scalar, is laid out inside its record's
own box as its parts (`sempair.laid_fields`, after the parameter split and
before the return pairing). `Wait { task, set, timeout: Option[Duration] }`
becomes a box of `task, set, timeout$0, timeout$1, timeout$2`, so building it
builds no Option and no Duration. A construction takes each such operand apart
the way a call takes an argument apart, on the same driver
(`sempair.split_calls`), and a read of the field becomes one read per part.

The fields of a variant of an enum get the same layout in the box of the
variant (`sempair.variant_relays`). `Got(Id, string)` with
`struct Id { n: i64 }` is one box, as `Got(i64, string)` is. An enum whose
variants have one field at most can return in the pair words or in an area.
In such an enum, a payload gets the layout only when it stays one word.
`TestSelfHostLaidVariants` pins the variants, and an array of records of
numbers in which one field is such a record.

A field is laid out when every read of it takes it apart: a variant test, a
payload read, a field read, or handing it to a field laid out the same way.
A phi can also carry the field. Each argument of the phi is such a read, a value
that is built whole, or another such phi. It becomes one phi for each part, and
each use of it must take it apart or hand it to a field laid out the same way
(`sempair.phis_apart`). So a helper that returns one of two fields from a
`match` does not box them in the caller that it is spliced into.
That is checked across the whole program, and any read that keeps the field
whole leaves it boxed. A record is left alone when code outside these bodies
could see its layout: it reaches a callee with no body here, a map, a dynamic
value or a construction hole; or it is generic, a closure's environment,
holds a view, or has a finalizer. The new field list replaces the record's in
every function's schema and in the module's (`Built.laid`), and its struct
declaration replaces the module's own for the backends
(`irtables.replaced_decls`), which is where wasm reads each field's width.
`TestSelfHostLaidFields` pins the shapes across a module boundary on the
three targets, and `TestSelfHostLaidJoins` pins the phis.

## What the lift admits, and what declines

Everything the compiler uses. Measured on the compiler compiling itself
(`fern.fern`, arm64-linux, 2026-09-17, the build of #9570): 9,129 of 9,130
functions go through the SSA backend; the one left is `heap_bump_bytes`, an
op that arrived on main while the coverage stack was open. The whole
examples corpus builds and runs the same both ways. How each family is
emitted, in the order it was admitted:

- **The integer spine** (#9484, #9494): constants, locals, the integer
  operators, `not`, the width casts, the structured control flow, every
  `call_direct`, each with the instruction the stack machine's table gives
  it (`ir_bin_asm`, the guarded division on x86-64).
- **The box layouts** (#9498, #9503): the record and array layouts are the
  flat backend's, fixed and documented at the top of `asm_arm64_ir.fern`, so
  `struct_get` is a load at the field's slot, `arr_len` a load at 0,
  `str_len` a load at 8, `variant_is` a load of the shape word compared with
  the variant's shape address, `variant_below` the same load with an
  unsigned compare, `variant_index` the high half of the same load less
  the place of the first shape (`ir.tag_place`), a construction an allocation followed by
  stores, a string op or a push the same runtime call the flat arm makes,
  `call_indirect` a call through a scratch register, a folded aggregate the
  address of its interned box.
- **The table branch** (#17115): `br_table` lifts to the terminator
  `TERM_SWITCH`, with one edge for each entry and the default edge last.
  On x86-64 the dispatch is a bounds compare, then an indirect jump into a
  table of jumps that are each aligned to 8 bytes (`ssa_switch`). On arm64 it is the same
  compare, then `adr`, `add` and `br` into a table of branches. Hardened
  code puts `bti j` in front of each branch. An entry with phi moves goes to
  a stub that makes them. An index outside the entries takes the default
  edge. The drop helpers of an enum make the op, and so does a chain of more
  than four tests of one value against variants, integer constants or strings
  (`chain_from` in `compiler/ssarc.fern`). A match on a boxed enum needs at
  least seven variants for a table (`docs/RC-DESIGN.md`).
- **A chain of integer tests** (#22587): `chain_from` takes the `==` and `!=`
  tests of a `match` or an `if`, and stops at a block that does other work.
  `entry_groups` makes a group of keys where no step between two keys is more
  than 8. A group of more than four keys is a `br_table`. Each other key is a
  group of its own. `chain_search` finds the group by a binary search. For a
  group of one key it tests `==` and then `<`. The native backends emit one
  compare for the two tests: a block does not compare again when its only
  predecessor compared the same operands, and no code comes between
  (`asmcore.flags_reach`). WebAssembly has no flags, so it compares twice.
  Entries with the same target and no edge work share one stub, so an
  or-pattern stays a switch of two targets, which is one test of a bit.
- **A chain of string tests** (#22588): `chain_from` takes more than four
  tests of one string against literals. `text_search` reads the length one
  time and searches it as an integer. Literals of one length then have a
  search of the word of four bytes that separates them best. The words that
  no search read are the last tests. A literal of more than 16 bytes has one
  call for a full compare in their place. A switch on one byte in place of
  the word did not make a match of 32 keywords faster.
- **A literal at the start or the end of a string**: `starts_with`,
  `ends_with` and each `__mismatch(s, k, "lit", 0, n) == n` become a
  `LitEqIns` when the literal has at most 16 bytes (`ssa.literal_eqs`). It
  is a test of the length and inline compares, in place of the kernel of
  `__mismatch`. `ssa.literal_lengths` makes the length of the literal a
  constant first.
- **f64** (#9567): a float is its 8-byte IEEE pattern in an integer
  register throughout, as on the stack machine, so the literal is its bits,
  the arithmetic and NaN-aware compares a `binary` carrying the op name, the
  math and conversions a `unary` carrying the op name, the reinterprets
  nothing, the transcendentals calls to the runtime helpers.
- **The host floor** (#9569, #9570): the fs, env and clock helpers as
  stack-ABI calls with their needs; the raw syscalls and `exit` by pushing
  the operands and running the flat arm's own pop sequence (its
  `ldr x8, [sp], #16` is what `darwinize` keys the Mach-O rewrite off); the
  string box stamp, the string builder, `raw_arr_box`, `map_new`, `args` and
  `map_hash_seed` as register-ABI calls; `raw_scratch`, `raw_environ` and the
  `arr_push` counters as `sym_addr`, a static symbol's address or the word
  at it; the width loads and stores as the box load and store at offset 0.
- **An op with an arm of its own** (`flat_op`, 59): every other op with a
  known stack effect. `ir.op_pops` models the effect, and the op pushes one
  value. These are the byte kernels, the byte-buffer builder and a part of
  the OS floor. The instruction carries the index of the op, and
  `emit_flat_op` writes the arm. The arm gets a `Flat`: the instruction and
  the register of each value. `flat_in` puts the operands in the registers
  that the arm names. `flat_out` stores the result from the register that the
  arm names. `flat_const` stores a constant result. `flat_push` pushes the
  operands, for an arm that makes a call before it reads them.
  The helpers of the byte-buffer builder take the register ABI, so
  `ssa_buf_call` loads the operands into the argument registers
  (`asmcore.buf_helper` names the helper for both).
  An op that gets to `emit_flat_op` and has no arm there is a refusal
  (`ircore.flat_arm_missing`). The
  allocator counts a `flat_op` as a call, so every value live across it is
  in its frame slot and the arm's registers hold nothing. A `flat_op` that
  moves one word of a result is not a call (`ssa.flat_word`), and each has a
  register arm of its own. A `call_word` reads a word of a call's result
  from its register, and a `ret_word` writes a word of the function's
  result to its register. `ssa.result_word_masks` holds that register from
  the call to the `call_word`, and from the `ret_word` to the end of its
  block. An `area_set` or `area_get` writes or reads one word of a result
  area with one store or load (`docs/RESULT-AREA.md`). The one op this
  cannot bridge is `dyn_dispatch`, whose arm reads its arguments from the
  frame slots the lowering spilled them to.
- **`dyn_dispatch`** (kind 60): the lift carries the values of the argc
  slots the lowering stored the receiver and the arguments to, and the
  emitter runs the same compare-branch chain as the stack machine
  (`emit_dyn_dispatch_chain`) over a list of argument locations, a
  register home or a spill slot, in place of the locals. The chain's own
  scratch (rax, x0) is moved out of the way first when a value lives there.
  `ssa_lift_admits_run.fern` is the census: every registered kind is
  admitted except the three no lowering produces.

The lift's older arms for these ops lower to `build_func`'s layouts and
went with it (see "What this retires").

## The emitter today

Values live in registers from the two pools above or in frame slots
numbered over the spilled values, addressed from sp on arm64. An instruction the emitter selects itself writes into its result's
home and reads operands from theirs (`ssa_dst`, `ssa_src`): the integer
add, subtract, multiply, and, or, xor and the compares compute into the
home with only a spilled operand passing through a scratch
(`ssa_bin_in_place`; on x86-64 the operands swap, or a comparison flips,
when the right one lives in the destination, and a spilled right operand
is read from its frame slot rather than a scratch). A subtract cannot swap,
so on x86-64 it computes into %r11 and moves the result. The allocator
prevents this case: on a two-address ISA (`SpillCosts.two_address`) a
subtract gets the register of its dying right operand only when no other
register is free. A spilled operand the
scratch still holds, because the op before computed it there and stored
it, is read from the scratch (%r11, x4) instead of from the slot it was
just stored to, which would put a store-to-load forward on the dependency
chain. A compare read only
by its block's branch is consumed as flags straight from the homes, a
spilled operand on x86-64 straight from its slot (`ssa_fused_test`). A branch or a select can test a value with no compare. On x86-64, when
no register holds that value, the test compares its slot with zero
(`ssa_zero_test`). A
constant those ops alone read is an immediate operand and is never
materialised (`ssa.imm_operands`: any i32 on x86-64, 0 to 4,095 on arm64
for add, sub and the compares; a constant on the left swaps or flips the
same way, and an op whose operands are both constants keeps them in
registers). On x86-64 a shape address (`variant_is` / `struct_set_shape`'s
kind 46) read only by equality compares is an immediate too: the executable
loads at a fixed address under 2^31, so `cmpq $<shape>, %reg` takes the
address sign-extended and nothing loads it first (`ssa_shape_plan`; the
assembler patches the imm32 with the data relocations, and a shared object,
which moves with its load base, keeps the rip-relative lea). A constant a
phi merges or a block returns is an immediate too: the edge's moves load it
into the phi's home after the copies, and a return loads it into the result
register. A value defined by a phi, one of those ops or a unary takes
the register of its phi mate or of an operand of its definition when that
register is free or its holder dies at the definition, and a loop-carried
operand takes its phi's register whenever no use of the phi is reachable
from the operand's definition without passing the header
(`ssa.phi_mates`, `ssa.live_at_def`), so `sum = sum + i` computes into
`sum`'s register and the back edge moves nothing. A phi whose operand from
before it outlives it, as the loop header's phi does at each merge of an
else-if chain inside the loop, is mated with the first operand that dies by
the merge instead. The operand from the block before a phi can hold a
register that another value keeps past the phi in block order. The phi
takes that register when no value in it is live after the phi
(`ssa.chain_dead_at_def`). The free register of an operand that comes
through a block with no instruction is first: a move in that block costs a
jump also. A phi that a caller register can hold does not take a saved
register in that way. With no register free, the
value spilled is the one read least per position at which it is live, each
read weighted 8 per enclosing loop, to five loops (`ssa.cheapest_active`). A read
in a block that some turns of its loop go around weighs half
(`ssa.block_weights`). A value that sits
across a whole loop body frees more by leaving than a temporary read on the
next line, and taking that rule instead of the lowest raw weight made the
`std/crypto` digests 1.3x to 4x faster (#10615).

A result in a frame slot can compute in the register of an operand that
dies at the operation (`ssa_spilled_dst`). The store follows. For a
commutative operation, that operand can be the right one. The operands
then swap (`dying_right`). The chi step of Keccak, `x ^ (~y & z)`, has
that shape. Each of its 25 lanes then takes 3 instructions, not 4.

On x86-64 the weight gives no cost to an ALU right operand: add, subtract,
and, or and xor read it from its frame slot (`SpillCosts.fold_alu_rhs`).
That holds only when the left operand has a register. When both operands
are in slots, the emitter loads the right operand into %r11 first.

So when an allocation leaves 4 or more such reads, `ssa_allocate` allocates
again with those reads counted (`SpillCosts.spilled`, `ssa.unfolded_reads`).
It keeps the allocation with the lower spill cost. Each allocation counts
the reads by its own slots. This comparison distinguishes up to four nested loops
and discounts slot operands folded into a single-use integer branch comparison. In the theta step of Keccak, each `d` value is the
right operand of 5 reads beside lanes in slots. With the
second allocation the `d` values keep registers. The round body goes from
283 to 256 instructions, and SHA3-256 runs 9% fewer instructions.

The weight also gives no cost to the factors of a product and its high
half. `mulxq` moves one factor into `%rdx` from a register or a slot, and
reads the other factor from memory. In `__fp_mul` of std/crypto/p256, the
factors of the second operand then go to slots. The sums of the rows keep
registers, and the frame reads go from 32 to 15.

The arguments after the sixth arrive in the frame of the caller
(`SpillCosts.stack_params`). The definition of such an argument costs
nothing, because its slot is that place. An argument with no other cost
keeps no register. Each such argument takes a slot of its own after the
other slots (`ssa.assign_spill_slots`). The emitter reads the argument
where the caller put it, and the entry does not copy it
(`ssa_arg_homes`). The frame does not hold these slots.

On x86-64, a call from one Fern function to another does not keep `%rsp`
16-byte aligned. No Fern body needs that alignment: a slot of lanes uses
unaligned moves. The shim of a C call (`emit_ccall_shim1`) aligns `%rsp`
before it calls the C function. Thus a bare frame pushes only the registers
it saves, and a frame does not round its size to 16 bytes.

The live positions come from the block liveness (`ssalive.lives`), not from
the interval. An interval runs from the first position to the last in block
order. An exit block after a later loop can read a value. The interval of that
value then covers the loop, but the value is dead in the loop. With the
interval as the count, the `diff` port spilled `x` and `y` in its snake loops
(#15650). The temporaries of the other loop took their registers.

After the scan, a value with no register takes one whose values are all dead
where that value is live (`ssa.fill_register_gaps`, #16418). The pass has a
mask of the registers in use at each position, from the ranges of each value
in each block. It places the value with the most weight first. A caller
register must have no call in those ranges, and a saved register must be in
the frame already.

A phi and an operand of it in one slot have no move on their edge. The gain
of a register for one of them is thus less than its weight (`ssa.gap_gain`).
When no one value has a gain, the pass tries a phi and its mates together,
and it keeps them only when they have a gain together (`ssa.web_gain`).

A loop can use a free saved register for a copy of a value that it reads (see
the entry split below). A value that is live in that loop does not take the
register when the copy has the larger gain (`ssa.kept_for_loops`). The two
gains come from the static weights of the blocks.

A value with no gap can take a register from the values that hold it
(`ssa.take_registers`). The gain of the value must be larger than the weight
of those values together. Each of them then looks for a gap in another
register. A value with a gain below `TAKE_LEAST` takes no register.

A phi and its operands in one slot can each have no gain, because a register
for one of them adds a move. They then take one register together
(`ssa.shared_web`), and their gain together must be larger than the weight of
the values that hold it. No two of them can be live at one position. An
operand can end at the instruction that makes the next value, as the sum does
in `sum += x` (`ssa.can_share`).

A value in a frame slot has one home for its whole interval. Two splits
give it a register in a part of the function.

- When a loop reads the value and an inner loop of it does not, a frame cell
  holds the value across the inner loop (`ssa.split_spilled`, #16369). The
  emitter allocates again after this split. The split stays only when it
  saves a tenth of the spill cost. The two costs include the entry split
  below, because the function with no loop split can also have it.
- When one loop reads the value and other code reads it too, a copy at the
  end of the block before the loop loads it. The reads in the loop read the
  copy (`ssa.entry_homes`, #16418). This split does not allocate again.
  When that block ends in a test that only its branch reads, the copy goes
  before the test (`ssa.branch_tail`). The test and the branch then stay
  one compare and jump.

The entry split makes a plan for each loop that reads the value. The gain
of a plan is the weight of the reads it saves, less the weight of the copy.
The plans with the most gain take registers first. A value can take a copy
in each of two loops, but no block reads two copies of one value. A phi
keeps its read of the value.

The copy takes an integer saved register that the function saves already.
No value can hold that register from the copy to its last read, extended
to the back edge of each loop in that span. An edge move writes a phi at
the end of each block before it, so that end counts for the phi too.

A value holds its register only in the blocks where it is live
(`ssa.holds_in`). The interval of a value can run across a loop in which
the value is not live. The register is free in that loop.

The copy is then added to the allocation, and the positions after it move
by one. Calls and the scratch registers of the emitter do not touch a saved
register, so no other check is necessary. The copies with the most weight
take the free registers first.

In `bench/deflate_encode.fern`, the token loop of `std/deflate` is spliced into
`main`. The array that the loop scans lives for the whole of `main`. The
entry split gives that array a register in the loop.

The eviction spills the
values that shared the register only where their intervals still reach the
evicting value; one that ended keeps it (`ssa.still_holds`). A spilled value takes its
phi mate's frame slot by the same rule (`ssa.assign_spill_slots`), so a loop
with more carried values than registers does not copy slot to slot on its
back edge: the whole compiler's x86-64 text is 3.8% shorter for it, and a
self-host `uniq` runs 5% fewer instructions. A phi also takes its entry
operand's slot when no use of the operand is reachable from the phi, and a
free slot another phi is waiting for is passed over, so entering an inner
loop does not copy either. A value read only by its phi mate, when the
mate is already spilled, takes the mate's slot rather than a register it
would only be stored from on the edge (`ssa.sole_readers`), so a value a
loop changes on some iterations is not loaded and stored back on the others.
A spilled phi, or a two-address result, whose mate's slot is taken shares
the slot of one of its operands when no value in that slot is live where it
is defined, nor it where they are (`ssa.path_slot`): the merges of an else-if
chain inside a loop then keep each local in its loop header phi's slot,
though that phi's interval covers the whole body. A phi reads its operand
on the edge, at the predecessor's terminator, not inside the header, and
a loop-carried operand's interval ends at that edge. `ssa.thread_forwarding`
drops an empty block that holds only a branch, and each edge into it goes
past it. A phi loses its slot for a dropped predecessor. A branch whose false
target is the next block falls through into it.

When an x86-64 add, sub, and, or or xor result shares the slot of its first
operand, the emitter writes the slot in place (`ssa_bin_in_slot`). An example
is `subq $1, -144(%rbp)`, in place of a load, the operation and a store. A
32-bit form does not do this, because a write of four bytes keeps the upper
half of the slot.

`ssa.thread_forwarding` keeps a block whose target has phis, because later
passes put code on that edge. The emitter skips such a block when it is
still empty. A branch or a jump into it goes to the end of the chain
(`ssa_forward`), unless a jump can fall through into the next block.
A block that holds only phis counts as empty, because each phi move goes on
the edge into the block. An edge gets a stub only when one of its phis needs
a move (`ssa_edge_moves`).

On x86-64 the emitter does not lay out such a block when no jump lands on it
(`ssa_skipped_blocks`). The entry block and a rotated latch stay. A block that
stays between a branch and its fallthrough makes the branch jump over it.

An `add`, `sub` or `mul` whose only use is the zero-extension after it is one
32-bit instruction (`ssa.low_word_pair`). On x86-64 it is `leal`, `addl`,
`subl` or `imull`, and on arm64 it is the `w` form. Both write the upper half
as zero.

A sum `x + k` has no sign extension when a test above it bounds `x`
(`ssa.counter_step`). The test is `x < y` with a `k` of 1, or `x <= n - k`
where `n` is the length of an array.

`ssa.zero_extended_indices` makes an i32 sign extension a
zero-extension when only array indices read it. A byte view index is a
zero-extension too (`ssabytes`). No length reaches 2^31, so a negative index
still fails the unsigned bounds check. The sign test of a read that a guard
proves below the length (`ir.sign_only`) reads the low half of the index for
the same reason. The sum that makes an index is then one `leal`.

Division,
a shift by a register count and the table shared with the stack machine
still go through x0/x1 (`%rax`/`%rcx`), as does every call result; a shift
by a constant works in its result's home, which may be its dying operand's. The phis of one edge are
parallel moves between homes (`ssa_parallel_moves`): one instruction per
move, a cycle broken by parking one location in the scratch, and no move at
all for a phi whose operand already sits in its home. On the compiler
compiling itself the SSA text is 1.12x the flat text (4.71M against 4.21M
instructions, arm64); the numbers of each step are in
`docs/ssa-log/2026-09-17-selfhost-ssa-backend-whole-compiler.md`. What
remains, from that histogram:

| class | flat | ssa |
|---|---|---|
| frame loads and stores | 1,062,000 | 1,960,000 |
| register-to-register `mov` | 61,559 | 610,000 |
| of which call results moved out of x0 | | 333,000 |

Widening the caller-saved set from seven registers to eleven (x4 to x7)
changed the text by 0.07%, so the frame traffic is call-crossing values,
not register pressure. The order to take that in:

1. Done (#9579): callee-saved registers (x19 to x28; rbx, r12 to r15) as
   a second allocator pool for the intervals `spans_call` names, a
   per-function save and restore of the ones used, the slots below the save
   area. Frame loads and stores fall from 1.19M and 769k to 768k and 590k;
   the text barely moves because an operand that was loaded is now moved.
   Native's allocator work on #4112 found the spill rule that decides when a
   call-crossing value is better in a slot than in a saved register. On
   arm64, "Cold calls" below takes the part of it for calls that only some
   loop iterations run.
2. Call results into their home. The cheap half is done (#9595): a load
   into x0 of the value it already holds emits nothing, which removes the
   move back after every move out. The rest is x0 as an allocatable
   register for a value whose only reader follows the call.
3. `build_func`'s optimiser (`ssa.optimize`) is deleted: its binary arms
   read the frontend's operator symbols rather than IR kind names, and the
   subset that worked on the lifted function saved 1.2-1.9% of instructions
   for 20-22% more compile time
   (`docs/ssa-log/2026-09-17-the-optimiser-costs-more-than-it-saves.md`).

### The frame split

A function whose frame only saves registers makes that frame on the paths
that need it (`ssa.frame_split`). On x86-64 that is a function with a bare
frame. On arm64 it is a function with no slot. A profile build and a build
with the canary make the frame at the entry.

- An early block runs before the frame. It has only moves, loads, constants
  and integer operations that cannot trap, and no value of the block has a
  home that the frame saves. Each predecessor of an early block is early.
- A site is a block that is not early and has an early predecessor. Each
  predecessor of a site is early. The emitter writes the saves at the start
  of a site, so each path makes the frame one time.
- A return in an early block is a `ret` alone.
- A parameter whose home the frame saves is a late parameter. In the early
  blocks it stays in the register of its argument, and each site moves it to
  its home (`EarlyHomes`). No early block writes that register.
- The split is empty unless an early block returns. The CFI rows follow the
  text: the entry state is remembered, and each block restores it or states
  the rows of the frame.

- The edges are the edges that the emitter writes: a jump to a block that
  only passes it on goes to the end of that chain (`ssa.forward_target`).
  A chain that is too long for one walk (8 blocks) has no split.

`TestSelfHostFrameSplit` pins the shape on the two ISAs, and
`TestSelfHostSSAFrameSplit` checks the split of graphs made by hand.

### Cold calls

On arm64 and x86-64 the allocator does not count every call as a call
(`regalloc_linear_fixed` with a cold-position array). A runtime abort
(`ssa.never_returns`: `__fern_oob_abort` and the other traps) exits the
process, so it is not a call at all, and a function whose only calls are
aborts can be a leaf. `ssa.cold_positions` sorts the other call positions into
four kinds:

- An array push (`COLD_SLOW`) calls only on its slow path, to grow the array.
  A back-reference copy (`__fern_bytes_append_back`, `ssa.back_copy_call`)
  is also `COLD_SLOW`. Its inline copy runs for a unique array with room and a
  dist of 8 or more, in the registers a cold call clobbers. Every other case
  calls `__fern_bytes_append_back_slow`.
- A call in a cold block (`COLD_BRANCH`) is inside a loop, in a block that
  does not dominate the loop's latch (`ssa.cold_blocks`). Some iterations
  do not run it: an error branch, a fallback.
- An inline rc primitive (`COLD_INLINE`, `ssa.rc_inlined`) has no call cost
  outside size mode. A size build retains its call constraints.
- Every other call is a call.

An integer value live across only the first three kinds can sit in a caller
register. The emitter keeps it there. A push's slow path stores the live
caller registers to frame words and loads them back. The integer registers
take eight words on arm64 and four on x86-64. Each float register takes two
words, because it can hold a lane value. A cold-branch call does the same
around all of its code (`ssa_cold_save`).

The same rule applies to a float value and to a lane value
(`ssa.clobbers_floats`). On arm64 a call keeps only the low half of `d8` to
`d15`, so a cold call saves the lane values in those registers also.

On x86-64 the slow path of a push goes in the cold section of its function
(`EmitState.cold_begin`). The emitter writes that section after the body,
so the fast path falls through and the slow path jumps back after its call.
The section stays closed in a function with a shrink-wrapped frame, whose
CFI rows change from block to block, and in a build for size. On arm64 the
slow path stays in line: a `tbz` reaches only 32KB, and an external
assembler does not make it longer.

The frame words keep sp fixed, so the spill slots inside the call keep their
offsets. A fixed table
(`ssafixed.with_clobbers`) keeps such values off x0 to x3 and x30 on arm64,
and off rax, rsi, rdi, rcx and rdx on x86-64, which the call writes. The
table binds only values live across the position, so the call's operands and
result can still use those registers. On x86-64 the same table also holds the
per-instruction rows for rcx, rdx and r11, which bind a whole interval.

Two rules stop the saves from costing more than they save:

- A value live across a cold-branch call takes a free callee-saved register
  first. A caller register is for a loop that is short of callee-saved
  ones.
- A value takes a caller register only when a save and a load at each
  cold-branch call it spans, weighted by loop depth, cost less than its own
  weighted reads and writes (`hard_spans`). Otherwise it is treated as live
  across a call. When no callee-saved register is free and the value spans
  no call that every iteration makes, it takes a caller register anyway: the
  saves run on the cold paths, and a spill loads and stores on every one.
  x86-64 has five callee-saved registers, so its loops reach this case.

On x86-64 an inline byte kernel is a fifth kind (`KernelCall`,
`ssa_inline_kernel`): `__ascii_run`, `__memchr`, `__rmemchr`, `__count_byte`,
`__count_below_u64`, `__str_hash`, `__bsd_sum` and `__count_runs`. A kernel
calls nothing. The emitter writes the text of the kernel one time before the
allocation, and reads from it the caller registers that the kernel names
(`ssa_text_clobbers`). The fixed table keeps a value that lives across the
kernel off those registers only, and the emitter saves nothing. A kernel in
a cold block has this kind too, not `COLD_BRANCH`. A kernel
stays a call when its text names a saved register, or has an instruction
with an operand that the text does not name (`call`, `rep`, `mul`, `div`).

No value of the allocator is in `%xmm0`, `%xmm1` or `%xmm2`. A kernel that
names no other vector register keeps each float and lane value. A kernel that
names a different one, such as `__count_byte` with `%ymm3`, has the kind
`FloatKernelCall`. No float or lane value stays in a register across it.

On x86-64 the call of a runtime routine also has the kind `KernelCall` when
the routine keeps a register that a call can change. `compiler/rtkeeps.fern`
has one row for each such routine, with the registers that every entry of it
keeps. `__fern_alloc` keeps rsi and r8 to r10, and `__fern_box_dec` keeps r9
and r10. `ssa_routine_clobbers` gives the mask of the call: the other caller
registers, and the registers of its arguments. A cold call of such a routine
does not save the registers that the routine keeps.

A row is a promise of the routine:

- The emitter does not use the registers of its row in a routine that it
  compiles from Fern (`EmitState.ssa_deny` in `emit_runtime_module`).
- `TestSelfHostRuntimeRoutinesKeepTheirRegisters` reads the text of each entry
  of each routine, on each path, and compares it with the row.
- `ssatext` finds the registers that a routine keeps from its text. So
  `TestSelfHostSSATextAgrees` does not trust a row.
- The sanitizer, the heap profile, the traces and the leak check change the
  routines, so a build with one of them does not use the rows (`plain_heap`).

With `cold_calls`, a phi can be read far more than its entry operand
(`weight` more than 4 times). Such a phi takes a register even when that
operand is spilled, and loads it on the entry edge.

On the std/deflate decoder (#13074) this keeps the bit reader in registers,
and decoding is 8 to 18% faster. The bench corpus does not move outside
run-to-run noise (Apple M3 Pro, the median of 5 runs of each benchmark). On
x86-64 the decoder keeps `bitbuf` and `bitcnt` in r8 and r9, and decoding is
5 to 9% faster (Xeon 2.1 GHz, the best of 5 runs on three local files).

### Lane values

A lane op (`ir.lane_kind_names`, `docs/SIMD-GENERIC-KERNELS.md` §6) lifts
to one instruction. The kind is 10 with one operand, 9 with two, 61 with
three and 62 for the store. The op name is in `str` and the element width
(64 or 32) in `imm`. Its 128-bit result is a lane value (`ssa.lane_values`).

A parameter is a lane value when the lift marks it from the body's
`v128_slots` (`ssa_lift.lift_with_lanes`). A call result is one when the
lowering marks the call (`ir.lane_call`).

A phi that joins a lane value and a copy of one are lane values too
(`lane_carriers`). An inlined leaf's result is such a copy
(`inline_leaves`).

A lane value lives in the float class, `%xmm3`-`%xmm15` or `v16`-`v31`, and
never leaves it. AAPCS64 saves only the low 64 bits of `v8`-`v15` across a
call, so `lanes_off_saved` spills a lane value that a call crosses. A lane
value that no call crosses can stay in one of them. `float_values`
adds the lane values after it prunes the class, because no instruction
outside the class reads one.

A spilled lane value takes a pair of slots at an even index (`free_pair`).
Only lane values use a pair, and a lane value uses no other slot. So another
value takes no slot from a lane mate or a lane operand
(`assign_spill_slots`). The frame rounds the spill count up to whole pairs
when the function has a lane value.

The emitters record the pair's units per function (`ssa_lane_slots`). A
slot move of the pair is `movupd` or `ldr q` / `str q` at the pair's low
unit. A cycle in the parallel moves parks a float-class location in
`%xmm2` / `d1` rather than in `%r11` / `x4`. A register copy inside the class
is `movapd` / `mov v.16b`, all 128 bits, on both natives. A copy of a lane
value is the same move (`ssa_vcopy`).

The arms read an operand from its home or from a scratch (`%xmm1` /
`%xmm2`, `d1`-`d3`). They write the result into its home or into `%xmm0` /
`d0` for `ssa_fput`. A unary's result can share its operand's register, so
no arm writes the destination before it reads the operand. The wasm
emitter declares a `(local v128)` for each `LowerResult.v128_slots` entry.
It takes two `v128` scratch locals in a body with a lane op.

On x86-64 a conversion uses the float register of the value (`ssa_i2f`,
`ssa_f2i`). An integer converts into the float register of its result. An
exclusive OR of that register comes first. Without it, the conversion
keeps the high bits of its destination, so it waits for the value that
the register held.

A float converts to an integer from its float register. For a signed
integer, `cvttsd2si` gives the least integer for a NaN and for a float
outside the range. Only that result goes to the instructions that examine
the float (`ir_f2i_sat`). Each other float converts with one instruction,
one compare and one jump.
The constant 0.0 is an exclusive OR of its register. An unsigned integer
of 64 bits has two paths to a float, and it keeps the copy through `%r11`.

An unsigned integer of 32 bits that is below 2^31 converts to a float as a
signed integer (`ssa.signed_conversions`). The facts of `fold_extensions`
show such an integer: a byte, a u16 or a value under a small mask. On
x86-64 the signed conversion reads the register of the integer, with no
zero-extension before it.

A float operation takes the register of its left operand when that
operand has its last use there. An addition or a multiplication can take
the register of its right operand too (`ssa.float_commutes`). x86-64 then
exchanges the two operands, so the operation needs no copy.

`vget` and `vset` read and write the group of array elements from an index.
`vget` lifts as a two-operand lane op and `vset` as kind 62, like `vstore`.
Their array and index stay in the integer class. Each arm checks the first
and the last index of the group against the length. It then moves the group
from the address of its first element (`ssa_vgroup`). An f64 group is one
16-byte move, and an f32 group is two f64 pairs, narrowed or widened.

`ssa.hoisted_lane_limits` runs before the allocation on x86-64 and arm64. A
check of a group of lanes loads the length and compares it two times. When a
loop has one way in and cannot change a length, the block before the
innermost loop makes one limit for each array and each number of lanes. The limit is the
number of indexes at which the lanes fit: the length less the number of lanes
plus 1, or 0 for a shorter array. Each check in the loop is then one `BOUND`
with the limit, and the load has no check of its own. An index below 0 is
above each limit, because the compare has no sign. The pass does not run
under `-sanitize`, where the check needs the array. It also does not run in
the size mode, because one limit is more code than one check.

On arm64, `ssa.shared_lane_addresses` runs before the allocation. It finds
the unchecked `vget` loads of one block whose indexes are one root value
plus constants. Each index is in the range of its array, so the indexes
differ by the difference of their constants. The first load of a group
makes one address, and each load of the group reads at a constant offset
from it.

The mark of such a load starts with `@` and the offset. The
emitter writes the shift and the add of the address as one `add` with a
shifted operand (`ssa_shift_add_pair`). x86-64 does not run the pass,
because one `movupd` already takes the base, the index and the scale.

`ssastride.pointers` runs next, on arm64 only. It finds the address of an
unchecked lane load in a loop. The index of the load must move by a constant
in each pass. Such an index is a sum of values that the loop does not change
and a multiple of a phi of the loop head. The loop adds a constant to that
phi in each pass.

The block of the load must run one time in each pass that the loop
completes. Each path from the head of the loop to its last block has that
block, and the block is not in an inner loop. A load after a test that
leaves the loop is such a load, and so is a load after its own bounds check.

The pass gives the address a phi of its own. The block in front of the loop
makes the first address, and the instruction after the load adds the
constant step to the phi.

The step is exact. Each load reads in the range of its array, and an array
has fewer than 2 to the power 31 elements. The indexes of two passes are
thus less than 2 to the power 31 apart. They differ by the step modulo 2 to
the power 32, so they differ by the step.

The phi holds the address of the lanes of the last load of the group. When
the step is in the reach of a post-index, the emitter writes that load and
the addition after it as one load (`ssa_post_load_pair`). The loop of `dot4`
in `std/ai/tensor` has 21 instructions for 8 products, where it had 31. A
lane store keeps its address.

`TestSelfHostLaneIR` runs a program built from the IR constructors over
every op on all three targets.

A lane value crosses a call only through the register ABI. The unit's call
shapes (`asmcore.FloatAbi`) mark a lane parameter `v` and a lane result `|v`.
Parameter p arrives in the float class's location p: `%xmm3` up on x86-64,
`q<p>` on arm64. The result returns in `%xmm3` or `q0`. A call that must
pass a lane value on the stack stops the compile (`ssa_lane_refuse`). The
checkers keep lane values out of function values (E085).

A splat of zero has one form for each type and width (`ssa.zero_splats`), so
equal zeros merge. `ssa.fold_lane_shuffles` follows each 32-bit lane through
a tree of permutes. A tree that gives one lane in each place is a broadcast
of that lane. A tree that gives one half of each 64-bit lane beside a zero is
a shift by 32.

The count of a lane shift goes to a lane register. `ssa.hoisted_lane_counts`
makes that register one time in front of a loop with no call, when the count
does not change in the loop.

### Arm64 bitfields

`ssabitfield.fields` joins a chain of shifts by a constant, masks of adjacent
bits and integer casts into one `bitfield` unary. The unary becomes `ubfx`,
`sbfx`, `ubfiz`, `sbfiz` or `and`. An operation joins the chain only when the
next operation is its only reader. The pass runs after
`ssaprepare.with_selects`, and only for arm64.

### Arm64 conditional operations

`ssacondop.folded` folds an increment, an inversion or a negation on one side
of a select into the select. The select becomes `csinc`, `csinv` or `csneg`. A
side that is 0, 1 or -1 reads `xzr`, and has no constant in a register. A
32-bit cast of the folded side moves behind the select, when the other side
already has that form.

### Arm64 joined compares

One `ccmp` joins two integer compares that one `and` or `or` reads, and no
other instruction. `ssacmppair.joins` makes a select of `p && q` or `p || q`
such an operation. `ssacmppair.beside` puts the two compares directly before
it. The emitter then writes `cmp` and `ccmp`, and a `cset` or a branch on the
flags. The immediate of `ccmp` has 5 bits, so a larger one goes in the `cmp`.

A `&&` or a `||` in the condition of an `if` keeps its two branches.

### Arm64 shifted operands

An `add`, a `sub`, an `and`, an `orr` and an `eor` can shift their last operand
by a constant. `ssashiftarg.beside` puts a shift directly before the one
operation that reads it. The emitter then writes one instruction. A shift stays
alone when the other operand is a constant, and when it is the left operand of a
`sub`.

### Arm64 inserts

An `or` of a field and a word is one `bfi` or `bfxil` when the word has zeros at
the bits of the field. `ssainsert.inserts` finds these fields. The insert writes
only the bits of the field, so the result must get the register of the word. If
it does not, the field and the `or` stay two instructions.

`scripts/codegen-census -t arm64-linux` counts each of these forms.

### Arm64 pairs

Two loads, or two stores, of adjacent words of one box are one `ldp` or `stp`.
They must be adjacent instructions, and each value must be in a general
register. The first load must not write the register of the box. A store of
zero reads `xzr`. The registers that a cold call saves go to the frame, and
back, in the same way. With the sanitizer, each access stays alone.

### Single-precision chains

The lift gives an f32 value as the f64 of the same value. Each f32 result is
an f64 operation and an `f32_round`, and an element of an f32 array is an
`f32_from_bits` of its word. A sum of products of f32 values thus had two
conversions after each operation.

`ssasingle.singles` runs in `ssaprepare.with_selects`, after the certifier.
It keeps a chain of f32 values in single precision. A float register then
holds each value of the chain as an f32.

These are f32 values:

- An `f32_round`, an `f32_from_bits`, an `int_to_f32` and an `ffma32`.
- A parameter of type f32. The lowering gives the list of these parameters
  (`f32_params`), and the lift puts a mark on each one.
- A constant that an f32 holds exactly.
- A phi, a select, a negate and an absolute value of f32 values.

An `f32_round` of an f32 value changes nothing, so the pass drops it. The
pass writes these instructions in their single form:

| Instruction | Single form | Condition |
| --- | --- | --- |
| add, sub, mul, div of two f32 values | `fs_add`, `fs_sub`, `fs_mul`, `fs_div` | Its only reader is an `f32_round` or an `f32_bits`. |
| square root of an f32 value | `fs_sqrt` | The same condition. |
| compare of two f32 values | `fs_eq` to `fs_ge` | None. |
| `ffma32` | `fs_fma` | None. |
| `int_to_f32` | `fs_from_int` | A single instruction reads it. |
| negate, absolute value, phi, select | `fs_neg`, `fs_abs`, the same phi or select | One of its inputs or readers is single. |

The single operation gives the same bits as the f64 operation and the round.
An f64 has more than two times the digits of an f32, so the second rounding
changes nothing. This holds for add, sub, mul, div and the square root. An
operation with an operand that is not an f32 value stays an f64 operation. A
compare, a negate and an absolute value give the same answer in each
precision. The bits of a NaN are not part of the contract
(`docs/FLOAT-SEMANTICS.md`).

A parameter comes in a float register as an f64. One `fs_narrow` after the
parameters makes its f32, and that conversion must pay for itself. An
instruction thus starts the single copy of a parameter in two cases only:

- One of its other operands is in a register as an f32. Such an operand is
  not a parameter and not a constant.
- It is an add, sub, mul, div or square root in a loop. The loop then has no
  conversion.

A compare of two parameters, or of a parameter and a constant, stays an f64
compare. It becomes single when its parameters have their single copies for
a different instruction.

An instruction that reads an f64 needs an `fs_widen` of a single value. The
block that reads the f64 makes it, in front of the instruction, and a phi
input gets it at the end of its predecessor. There are two exceptions, where
one `fs_widen` follows the definition of the value:

- A block in a deeper loop reads the f64.
- Two or more blocks read the f64, and none is in a shallower loop.

A constant operand is an `fs_from_bits` of its f32 bits. An operand of
`ffma32` that the pass cannot prove to be an f32 value, a parameter for
example, gets one `fs_narrow` after its definition.

x86-64 emits `addss`, `subss`, `mulss`, `divss`, `sqrtss`, `ucomiss`,
`cvtsi2ss` and the `ss` forms of `vfmadd`. arm64 emits the `s` forms of
`fadd`, `fsub`, `fmul`, `fdiv`, `fsqrt`, `fcmp`, `fneg`, `fabs`, `scvtf`,
`ucvtf` and `fmadd`. A conversion of an f32 value to an integer still reads
an f64.

The wasm backend does not run on SSA. Its pass is `wasmsingle.singles`, which
runs on the stack IR before the slots are coalesced. It puts a slot that always
holds an f32 value in an f32 local when that removes conversions. An operation
is single in a loop, or when one of its operands is already an f32.
`ffma32` stays an f64 operation there. `TestSelfHostWasmF32StaysSingle` pins
the instructions.

`TestSelfHostF32SingleChain` pins the instructions. The conformance cases
`f32_single_arith` and `f32_single_forms` compare the bits of each result
with the Go interpreter. Two benchmarks measure the loops on x86-64:

| Benchmark | No pass | With the pass |
| --- | --- | --- |
| `bench/dot_f32.fern`, a sum of products | 180.7 million instructions | 82.3 million |
| `bench/max_f32.fern`, compares and a square root | 325.2 million | 211.9 million |

### The locals and the addresses of a wasm function

`wasmlocals.coalesce` gives the slots of a function their locals. A slot that
only the load after its store reads gets no local, and its value stays on the
stack. A copy gets the local of its source when the source has no later use, and
the copy goes away. A store and a load of one local become a `local.tee`.

A field access has its offset in the instruction, as `i32.load offset=16`. An
array access has the 8 bytes of the header there. Under `-sanitize`, the check of
an element needs the full address, so that access adds the header first.
`TestSelfHostWasmAccessHasItsOffset` pins these forms.

### The functions of a wasm module

The runtime of a wasm module comes in by group, and a group has functions that
the program does not call. `wasmreach.reached` reads the text of the finished
module. It starts at the exports, the table and the other items that are not
functions, and it follows each `call`. It leaves out each function that it does
not reach. All the imports stay, because the component around the module gives
each of them. `TestSelfHostWasmModulesHaveNoUnreachedFunction` does the same
search on the binary.

### The allocation check

The allocator is a search, and the emitters do not trust its result.
`ssaalloccheck.check` examines each allocation after the last change to it:
after the splits, the entry copies and the loop homes. A refused allocation
stops the compile with `SSA allocation check:`, the function and the reason.
`FERN_DEBUG_IR_VERIFY=0` turns the check off, with the other verifiers.

The check does not use the intervals of the allocator. It does a forward
dataflow over the blocks. The state has one entry for each register and for
each frame slot: the value that the location holds, or none. At a join, a
location holds a value only when each predecessor leaves that value there.

- A definition writes its home. The moves of an edge write the phis of the
  target block.
- A call that is not cold removes the values in the caller registers of the
  two classes, and a lane value in a saved float register.
- A call to a box routine (`COLD_LIGHT`) removes the same float values and
  keeps the integer registers that the routine does not change.
- A fixed register that the instruction changes holds no value at that
  position (`Rules.before`). A register that a cold call or a kernel changes
  holds no value across that position (`Rules.clobbers`).
- On x86-64, a division or a high product removes the value in `%rax`.
- Each read must find its value in its home: an operand, the operand of a
  terminator, and the operand of a phi at the end of its predecessor.

The check also refuses a home outside the machine, a home in a denied
register (`FERN_SSA_DENY`), and a home in the register class of the other
kind.

Each emitter gives the rules of its machine as plain masks for each position
(`ssa_check_allocation`). They are the masks that make the fixed-register
table, so the check does not depend on the table or on the intervals.

The check has these limits:

- It reads the rules, not the emitted text. When an emitter writes a
  register that its rules do not name, the check accepts the allocation.
  It also does not examine the saves around a cold call, or the order of the
  moves of an edge. The text check below finds these faults.
- A read on a path that does not define the value is not a fault of the
  allocation. The lift makes such a read in a block that cannot run, and the
  check ignores it.

The check costs 0.09% of the instructions of a compile on x86-64 and 0.08% on
arm64 (callgrind, `compiler/drivers/ssa_alloc_check_run.fern` as the input).

### The text check

`internal/testing/ssatext` examines the text that an emitter writes. It is a
test, so it does not run in a usual compile. With `FERN_DEBUG_SSA_NOTES=1` the
compiler puts a comment before the text of each SSA instruction
(`compiler/ssanotes.fern` has the format). The comment names the operands, the
result and the home of the result. The notes change no other line of the text.

The check reads the instructions and does a forward dataflow over them. The
state has the contents of each register and of each frame slot: SSA values,
constants, and results of instructions. It uses only the text and the notes.
It does not use the rules of the emitter. For a runtime routine, it finds the
registers that the routine changes from the text of the routine.

- An instruction must find in each location that it reads an operand of its
  note, or a result of the text of the same note.
- At the start of a block, the home of each phi must hold the operand of the
  edge.
- At a call, each argument must be in its register or its stack slot.
- At a return, the saved registers and the stack pointer must have their
  values from the entry.
- An instruction that the decoder does not know is a fault. When an emitter
  starts to use an instruction, add it to the table in `x86.go` or `arm64.go`.

The check has these limits:

- It does not examine which operation an instruction does, or the order of two
  operands of one instruction.
- It does not check the order of the arguments of a runtime routine that has
  no SSA.
- It does not know the code that `-sanitize` and `-harden` add.

To check one program, give its text to `ssatext.Require`, as
`TestSelfHostSSATextAgrees` does.

## Gates

- `internal/testing/e2ecompiler/self_host_ssa_text_test.go` does the text check
  on `coreutils/sort` and on the compiler. It also puts errors in correct text:
  two moves of an edge with their targets exchanged, a missing save, and a
  register that changes before a read. The check must find them.
  `TestFernFixturesSelfHostSSAText` does the text check on each fixture, and
  the self-host differentials do it on each seed.
- `internal/testing/e2ecompiler/self_host_ssa_lift_admits_test.go` runs
  `ssa_lift_admits_run.fern`, the lift's admission census over every
  registered IR op kind, and pins the kinds it declines: the three kinds no
  lowering produces. A new op kind reaches the register path through the
  flat-op arm unless `ir.op_pops` does not model it, and then it is a new
  line here rather than a refusal on every program that uses it.
- `internal/testing/e2ecompiler/self_host_ssa_backend_test.go` builds the CLI for
  the host, compiles each of its programs with it and with the native
  compiler for every target the host can run output for (its own ISA
  natively, the other through its qemu user emulator when present), runs
  both and compares stdout and exit status. It also pins the `-backend`
  refusals and that a second `-o` to one path replaces the executable.
- `internal/testing/e2ecompiler/self_host_ssa_loop_tail_label_test.go` reaches the
  same invariant from the SOURCE end: a self-tail-recursive function whose
  body ends in a `return`, compiled through the register path for both ISAs
  and then assembled and run. `assertNoDuplicateLocalLabels` reads the
  listing, so it catches a label written twice for ANY reason — including two
  distinct blocks or functions whose `asmcore.sanitize_label` spellings
  collide, which `repeated_block_id` cannot see. It carries over the
  read_file and frontend-bundle listings too.
- The fixture legs (`internal/testing/e2e/fixture_selfhost_test.go`) are the corpus:
  every program through the register path on both ISAs, against the
  expected output. A function the lift cannot take fails the compile there,
  naming the op.
- `internal/testing/e2ecompiler/self_host_ssa_alloc_check_test.go` runs
  `ssa_alloc_check_run.fern`. The driver gives the allocation check correct
  allocations and wrong ones. The check must accept each correct one and
  refuse each wrong one.
- `scripts/selfhost-emit-hashes` hashes what this emitter produces, since
  it is the only one.
- `ssa.repeated_block_id` is checked in each backend's `ssa_try_function`
  before emit: the emitters write one `.Lssa_<fn>_<id>:` label per entry in
  `f.blocks`, so two entries carrying one id spell one label twice and the
  assembler rejects the module without naming the pass that produced it. A
  repeat is a compiler bug, so the check exits rather than declining the
  function onto the stack machine. Every state the lift leaves a dead block
  in must therefore carry a FRESH id — the shape `br` establishes, and what
  a loop nothing leaves alive failed to (#9688).
  `internal/testing/e2ecompiler/self_host_ssa_lift_blocks_test.go` lifts those op
  streams directly.

## What this retires, and in what order

`docs/SELFHOST-SSA-DECISION.md` kept the SSA layer as analysis and slated
the `build_func` frontend for retirement, blocked on the runtime helpers
its lift-fed drivers could only obtain from `build_func`. This backend
takes its helpers from the production runtime, so nothing on the retained
path needs `build_func` any more. In order:

1. Done: coverage of every op the compiler uses, above.
2. Done: `ssa.build_func` with `-ssa`, `-ssa-scan`, `try_ssa`,
   `ssa_wasm.fern`, the `__fern_ssa_*` runtime in `ssa_x86.fern` and
   `ssa_arm64.fern`, the lift's `build_func`-layout arms, and the drivers
   and Go tests that existed only for them are gone. `ssa.fern` keeps its
   data model, optimiser and allocator; `ssa_lift.fern` keeps the
   production lift, now the only lift.
3. The allocator and emitter work above, measured against the flat backend
   on `bench` and on the compiler building itself.
4. The default flip, on the conditions native's flip is held to: the binary
   at or under flat's, compile time within a stated multiple, the corpus
   lane clean on both targets. Native's flat retirement waits on this
   (#4112, the 2026-09-16 comment). **arm64 now meets all three** — binary
   0.93x, self-build 1.04x against a 1.5x ceiling, corpus clean on both
   targets — and the numbers are in
   `docs/ssa-log/2026-09-17-arm64-meets-every-flip-condition.md`. x86-64 met
   the corpus condition and not the size one until #9683 folded the trivial
   phis, which took its output from 1.25x the stack machine's to 0.92x the
   instructions and 0.80x the linked binary; re-measured after it, every
   condition holds there too
   (`docs/ssa-log/2026-09-18-x86-64-meets-every-flip-condition.md`).
   **Taken on both native ISAs** — arm64 in #9672, x86-64 after it: omitting
   `-backend` selects the register path wherever there is one, and the stack
   machine on wasm, where there is not. Until step 7 `-backend flat` still
   named the stack machine on either native ISA, and a function the register
   path declined fell back to it on its own.
5. Every op the stack machine can emit, the register path can emit (2026-09-20,
   through its op table): the compiler compiling itself was already
   whole; the corpus sweep (the conformance cases, the coreutils, the
   benches, the CLI examples and the stdlib tests: 863 programs that
   compile, 95,072 functions) found 381 functions in 115 programs declining
   for 58 OS-floor ops, on either ISA
   (`docs/ssa-log/2026-09-20-every-op-through-the-stack-machines-arm.md`);
   `dyn_dispatch` followed the same day, and the sweep declines nothing.
6. Done: the corpus lane. The fixture legs
   (`internal/testing/e2e/fixture_selfhost_test.go`, x86-64 and arm64) compiled every
   program under `FERN_SSA_REPORT=1` and required each module's tally to
   read `0 declined`, holding the number the hand sweep measured: 866
   modules on each ISA, every one `0 declined`.
7. Done (2026-09-22): the deletion. The stack machine's per-function driver
   on both native ISAs — the prologue, the local slots, the op-index labels,
   the epilogue — and every arm of its op table for an op the lift lowers
   itself are gone, with the `-backend flat` spelling on those ISAs, the
   `FERN_SSA_ONLY` / `FERN_SSA_SKIP` bisect knobs (a declined function has
   nowhere to go), the module tally and the corpus coverage gate that read
   it (a decline is now a compile failure the legs report on their own).
   What stayed was the op table for the flat ops, and the x86-64
   literal-divisor forms, which moved onto the register path's division
   (`ssa.Imms.konst`) rather than going with the driver that reached them.
   `docs/ssa-log/2026-09-22-the-stack-machines-function-driver-is-gone.md`
   has the numbers.
8. Done (2026-12-27): the op table. Each arm took its operands from the
   machine stack and pushed its result, and the emitter then read the text of
   the arm to replace those lines. Now each arm names its registers
   (`emit_flat_op`, above).

## The other backends

The register path is the self-host's, and the self-host is what the native
compiler is converging on (`docs/NATIVE-CONVERGENCE.md`), so the order is:

- **The self-host's native ISAs first**, above. They are the compiler's own
  output and the two the flip already took.
- **wasm stays on the stack IR**, and `-backend flat` names its emitter.
  wasm IS a stack machine with locals: the
  IR's `load_local` is `local.get`, its structured control flow is wasm's,
  and there are no phis to fold and no registers to allocate — the engine
  does that from the locals. What the register path bought the native ISAs
  (0.69x and 0.92x the text) came from the trivial phis and the frame
  traffic of a machine stack, neither of which wasm has, and native's
  `wasmssa` was retired for the same reason (#9397). An optimisation wasm
  should share lands in the IR layer (`ir.fern`, #6638), where all three
  emitters read it. The engine also does the work of some passes of the
  register path. For example, `ssa.shared_lengths` gives two checked reads
  of one array one load of its length on arm64. wasm needs no such pass:
  wasmtime 50 compiles the two `i32.load` of the length in `a[i] + a[j]`
  to one load on x86-64, with no write of memory between them.
- **The Go oracle emits no code.** The Go SSA emitters were removed in
  step 5 of `docs/NATIVE-RETIREMENT.md`. The CLI routes target builds to
  the self-hosted compiler and its target-specific backend.

## The target

The backend exists to beat the stack machine on all three of these at once,
measured on the compiler building itself and on `bench`:

All three are met on BOTH targets as of 2026-09-18, after folding the
lift's trivial phis (`docs/ssa-log/2026-09-18-the-trivial-phi-was-the-whole-gap.md`).

- **Faster output.** Native's SSA build is at or under flat on every bench
  program; the self-host's must be too, and the compiler it builds must run
  the whole tree faster than the flat-built one. The compiler built with
  `-backend ssa` compiles `checker.fern` in 8.2 s against the flat-built
  compiler's 13.5 s and `irlower.fern` in 2.0 s against 4.4 s (arm64-darwin,
  best of three): **40% and 53% faster**.
- **Smaller output.** Native's SSA text is 45% of flat's over the corpus.
  The self-host's is **0.69x flat's on arm64** (2,805,064 against 4,043,922
  instructions for the compiler) and **0.92x on x86-64** (2,812,651 against
  3,043,396), from 1.12x and 1.25x. The linked compiler follows: 12.8 MB
  against 18.0 on arm64-darwin, 11.6 against 14.5 on x86-64-linux.
- **Faster compile.** The lift, prune and allocation must cost less than the
  emitted text they save the assembler: the self-host assembles its own
  output, so fewer lines is less to parse. The SSA self-build is **1.02x**
  the flat one on arm64 (110.3 s against 108.6 s); 1.5x is native's flip
  condition and the ceiling here, with parity the aim. Per module it is
  already under: `checker.fern` emits in 7.2 s through the register path
  against 7.5 s through the stack machine.

An entry in `docs/ssa-log/` carries each step's numbers against these three.
