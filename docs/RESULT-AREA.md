# Results in an area of the caller's frame

Status: [reference] steps 1 to 5 are done. Tracking issue: #16964.

## The problem

A call returns a record or an enum in a box when the value does not fit the
words of the result. The caller often reads only the fields and then drops
the box. The box costs an allocation, a write of each field, a read of each
field and a release.

The words of the result carry these shapes with no box today:

- A pair, in two words (`sempair.pair_type`).
- A record or tuple of up to four parts in the scalar lanes
  (`semscalarreturn.eligible`). A lane can carry a reference with its count
  (`ir.op_ret_counted_word`, #17763).
- A variant payload of two words, split over the pair words (`sempair.splits`).

A larger value takes a box. The TLS server has two such sites in each
request:

- `handshake.__opened` returns `Ok(Absorbed { conn: Conn, out: Out })`. The
  pair words carry `conn` and `out`, but the `Out` of four fields is new in
  each call. A result without the box of `Out` needs six words.
- `server.__read` returns a `Step` of five fields in a `Result`, with a
  nested `Session`.

## The design

The owner chose this design on #16964. The caller gives the callee the
address of an area of its frame. The callee writes the parts of the value
into the area and returns no value. The caller reads the parts from the
area.

A static buffer is not an alternative. An interrupt handler is a second
context (`docs/BARE-METAL-PLAN.md`). A handler that runs between a call and
the reads of its parts can write over a static buffer. It does not write
over a frame.

### The parts

The parts of a value are its fields, in order, with each nested record
replaced by its own fields (`semscalarreturn.area_layout`, step 3). A nested
record is replaced when each of its fields is a part, and when each return
builds it fresh (`semscalarreturn.fresh_fields`). The nesting goes one level
deep. A nested record that the callee updates in place keeps its box: the
update reuses the box, and a caller that keeps the record builds a new one.
A return of a value that is not a construction makes no field fresh.

A loop can carry a record to a return. That record is fresh when each value
that reaches it through phis is a construction. A zero is also permitted:
it fills a join on a path where the value is not used.

A part is a scalar or a reference that is not a
view and has no finalizer. A value with a view or a finalizer stays a box.
A reference part is a string, an array, a record or an enum
(`semscalarreturn.lane_reference`). An enum of unit variants has no count,
so it travels as a plain word, with no counted mark. The lanes of the result
use the same rule.

An enum (step 2) has its tag as part 0, and the parts of the payload of each
variant after it. Two variants share the words after the tag.

The parts of a payload are the parts of a record, as above, or else the
payload itself. A tuple payload has its elements as parts, with each record
of scalars replaced by its fields (`semscalarreturn.payload_layout`). It has
parts only when the area can take apart one of its records. Thus
`Result[(Pt, i32), E]` goes to an area, and `Result[(i32, i32), E]` does not.

An `Option` of a scalar in such a tuple is two parts, its flag and its
payload, when each return builds it fresh. The callee writes the flag with
`variant_is` and the payload with `variant_get`. The caller builds the
`Option` again on a branch on the flag (`sempair.branched_selects`). Then
`semoption.split` takes the `Option` apart on both sides, and no box is made.

A record with a nested record of parts goes to the area, also when it has
four parts or less (`semscalarreturn.eligible`). The lanes keep the box of
the nested record.

The parts of a tuple are its elements, in order. The fields of a record
replace that element when each field is a part (`semscalarreturn.area_fields`)
and the record passes the guards of `semscalarreturn.split_elements`
(`semscalarreturn.area_tuple_parts`). Each return of the callee builds the
record, and the callee holds no other value of its type. A string or an array
field goes to the area with its count. The lanes apply the same guards, but
they take only a record of scalars, and four parts at most.

The area takes apart an enum element of a tuple when each return builds
the element (`semscalarreturn.enum_element`). A return can also take the
element from a call whose callee returns in words and builds each box of its
result (`sempair.variant_in_words`). The element then has its tag
and the parts of the payload of each variant, as an enum result has. Thus
`(Work, Result[Frame, E])` makes no box for the `Result` (#18532). A value
of the enum must be a box, so an enum of unit variants and a niche `Option`
stay one part. The tag goes to the word after the parts before the element
(`sempair.element_shape`).

Some callers keep the element whole, or a payload that they read from it
(`sempair.elements_kept`). For the callee of such a caller, a payload that
a return does not build goes whole. Such a caller builds the payload again
from its parts, while the callee only hands on a box.

A tuple goes to the area when the area takes apart a record that the lanes
leave as a box, or an enum element (`semscalarreturn.area_split`).
`(Pt, Pt, i32)`, `(Bits, u64, u64)` and `(i32, Result[Frame, E])` are such
tuples. The guards read the body of the callee.
Thus one callee of a tuple type can have an area while another returns in
the lanes.

The callee reads each part through the fields that lead to it
(`semscalarreturn.area_part_read`). The caller builds each nested record
from its parts, and then the record (`semscalarreturn.area_part_build`). The
caller gets the record types of the callee that it does not know
(`semscalarreturn.with_records_of`).

### The callee

`semscalarreturn.area_callee` gives the callee a parameter for the area,
after its other parameters. At each return of a value `v`, it writes each part `i`
of `v` with `__area_set:i` and returns no value. A reference part goes to
the area with its count, as a counted lane does.

An enum callee (`sempair.area_enum_callee`) writes the tag and the parts of
the variant at a return of a construction. At any other return, it tests the
variant, and each variant writes its own parts. For a tuple with
an enum element, `sempair.area_tuple_callee` writes the other parts first.
It then writes the element in the same way.

### The caller

`semscalarreturn.area_caller` makes the area before the call with `__area_new:N`,
where `N` is the number of parts. It reads each part after the call with
`__area_get:i`, and builds the value again from the parts. A caller that
only reads fields keeps the parts: the passes that remove a record that is
only read remove the rebuilt record (`semcse`, `sempair.donors`). A
reference part read from the area is a fresh reference, with the count
that the callee gave.

A read of a part that is not counted has no effect other than its result.
`ir.eliminate_dead_stores` removes the read when the caller does not use the
part, together with its conversion. A counted read stays, because the caller
releases the reference.

The caller of an enum callee (`sempair.rebuild_area_enum`) reads the tag
from word 0. It then reads the parts of each variant in its own branch. For a
tuple with an enum element, `sempair.rebuild_area_tuple` reads the other
parts and the tag after the call.

The branches go to the first read of the element in the block (`element_read`).
When nothing in the block reads the element, they go to the end of the block.
Thus a record update before that read stays in the block of the call. The plan
can then take an argument of the call out of the record. When the tuple has a
different use, the function builds the tuple at the join of the branches.

The branches join one construction for each variant, as for a result in the
pair words. A match on the call reads the payload from those constructions,
so neither the enum nor the payload is built.

An enum result goes to an area only where its payloads split
(`sempair.taken_apart`). Some callees do not build each payload that they
return. A caller that keeps the payload of such a callee whole keeps the
pair words.
There the payload is one reference and is not built again.

### The lowering

| Name | IR op | x86-64 and arm64 | wasm32 |
|---|---|---|---|
| `__area_new:N` | `op_area(n)`, lifted to `ssa.FRAME_AREA` | the address of `N` words of the frame | `N` words of the shadow-stack frame (`shadow_frame_push`) |
| `__area_set:i` | `op_area_set(i)`, counted for a reference | a store of word `i` | a store of word `i` |
| `__area_get:i` | `op_area_get(i)`, counted for a reference | a load of word `i` | a load of word `i` |

The native frame already has slots of three words for the views of a
function (`ssa.view_slots`). An area takes one slot for each three of its
words, and its address is in the last slot. Each call site has its own area.
An area holds parts from the instruction that makes its address to the last
read of that address. Two areas that do not hold parts at the same time take
the same slots (`ssa.area_slots`).

Some areas share no slot. The address of such an area goes to a terminator.
Or it goes to an instruction that is not its call and not a read of a part.

A part goes through the area as a 64-bit word. The callee converts it with
`__scalar_bits`, and the caller converts it back with `__scalar_as`, as a lane
does. On wasm32 a reference is 32 bits, and the conversion widens it.

### The certifier

The certifier reads the counted mark, as it reads the mark of a counted lane
(`rccertify.counted_lane`):

- A counted `area_set` spends its operand.
- A counted `area_get` gives a fresh unit.

The area is not a box, so nothing releases it.

## What stays out

- A suspending callee. The frame of its caller does not live across a park
  (`suspend.transform_state`), and the caller can resume after other tasks
  ran. A suspending caller of a callee that does not suspend has an area. It
  reads each part before the next call that can park (`suspend.parks_in`). The
  compiler refuses a function that keeps the address of an area across a park.
- A call through a function value. The caller does not know the callee, so
  it cannot know that the callee writes an area.
- A value with a view or a finalizer, as above.
- A callee that calls itself. A tuple that goes to an area only because of
  `area_split` then returns in the lanes or the pair words, as it does when
  the callee suspends.

## What the callee and caller rewrite must keep

- The callee gets a new value number for the area, so each value after the
  parameters moves up by one. An update in place names its base in `imm`, and
  the capture of the words of a call names its first word there. Both move
  too (`semscalarreturn.area_moved`).
- A rebuilt call keeps `imm` 0, because a nonzero `imm` marks the capture of
  result words. `sempair.rebuild_calls` therefore goes on after the
  instructions that each rebuild puts in place of its call.
- The contract of an area callee gets the parameter, a value mode for it, and
  the void result (`semlower.physical_contracts`, `seminline.area_modes`).

## The steps

1. A record result of more than four parts, or with a nested record, at
   direct calls. The caller only reads the parts.
2. An enum result, with the tag in part 0, where a payload is a record of
   three or more parts (`TestSelfHostResultAreaEnum`).
3. Nested records that each return builds fresh
   (`TestSelfHostResultAreaNested`).
4. A tuple result where the split of each record needs more than four
   lanes (`TestSelfHostPairReturn/tuple-wide`).
5. The callers that keep the value whole or give it on.

   A caller that keeps a nested record builds it again from its parts, so
   the box only moves from the callee to the caller. The box of `Out` in
   `handshake.__opened` is such a box.
   `Out { ...out, data: ... }` is an update of a parameter that the callee
   does not own, so it is a new box at each call. The TLS server keeps the
   `Out` whole and gives it to the next call
   (`TestSelfHostServeAllocsCensusTLS` names the site). The box goes only
   when such a caller gives the parts on, with no box between.

   Done (`TestSelfHostResultAreaGivenOn`):

   - A caller that returns a call result as the payload of its own area
     result does not keep the result whole (`sempair.taken_apart`). The
     callee writes the parts, and the caller writes them to its own area.
   - The base of an update stays split when each caller takes the new
     record apart (`sempair.update_apart`).
   - A parameter stays whole for the reuse of its box only when the result
     is a box (`sempair.boxed_result`).

   Done (`TestSelfHostResultAreaLoop`), in the split of a parameter:

   - A record parameter with a counted part stays split at a phi or a
     construction when the result carries the record as parts and each
     caller takes it apart (`sempair.param_read_apart`). The second word of
     a pair is a box, so a pair result keeps the parameter whole
     (`sempair.returns_parts`).
   - The test of the callers follows phis, constructions and returns
     (`sempair.result_apart`).

   Where a record changes in place:

   - An update of a call result reuses its box, so the caller keeps that
     result whole, unless the record is fresh.
   - An update of a phi stays apart only when each record that reaches the
     phi is a parameter, a construction, or a field of a call result
     (`sempair.base_fresh`). A caller that keeps a whole call result builds
     a box for it.
   - A record parameter with a counted part and as many fields as the
     result keeps its box for the result (`sempair.reuses_box`). It stays
     split only when the result carries parts and a caller takes them apart.
   - A part of a split update base that changes in place with `with`,
     `append` or `truncate` stays counted (`sempair.counted_changes`).

   In the layout of the area:

   - An update of a record that travels as parts builds a fresh record, so
     the area takes it apart (`semscalarreturn.fresh_within`). A field read
     of a payload that a construction builds is fresh in the same way.
   - A payload read from a phi of split call results and variant
     constructions is taken apart (`sempair.split_payload`).

   In the test of the callers (`sempair.taken_apart`):

   - A construction that no use keeps whole keeps none of its arguments
     whole (`sempair.constructions_apart`). A payload that a caller wraps
     again in its own `Ok` is then not kept whole.
   - A callee that builds each area result keeps its area while a caller
     takes the result apart. A caller that keeps the result whole builds
     the box from the parts.
   - An enum callee can also return a constant, such as `Err(PeerAlert(0))`,
     when another return builds a value (`sempair.always_built`,
     `TestSelfHostResultAreaConstantReturn`).

   Done (`TestSelfHostResultAreaInstance`): a generic instance with an area
   result gets the parameters and the modes of its lowered body as its
   contract (`semlower.physical_contracts`).
   Without them, the certifier and each caller read an owned argument as a
   borrow.

   The TLS server makes 2.00 allocations a request, not 4.00. The two that
   stay are copies of bytes, not boxes of a result.

Each step is one pull request with its own test, on x86-64, arm64 and
wasm32, under `FERN_LEAKCHECK`.
