# Results in an area of the caller's frame

Status: [plan] step 1 is in progress. Tracking issue: #16964.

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
  `Out` of four fields is new in each call, so the result needs six words.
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
replaced by its own parts. A part is a scalar or a reference that is not a
view and has no finalizer. A value with a view or a finalizer stays a box.
An enum (step 2) has its tag as part 0, and the parts of each variant after
it. Two variants share the words after the tag.

### The callee

`semresultarea.callee` gives the callee a parameter for the area, after its
other parameters. At each return of a value `v`, it writes each part `i`
of `v` with `__area_set:i` and returns no value. A reference part goes to
the area with its count, as a counted lane does.

### The caller

`semresultarea.caller` makes the area before the call with `__area_new:N`,
where `N` is the number of parts. It reads each part after the call with
`__area_get:i`, and builds the value again from the parts. A caller that
only reads fields keeps the parts: the passes that remove a record that is
only read remove the rebuilt record (`semcse`, `sempair.donors`). A
reference part read from the area is a fresh reference, with the count
that the callee gave.

### The lowering

| Name | IR op | x86-64 and arm64 | wasm32 |
|---|---|---|---|
| `__area_new:N` | `op_area(n, id)` | the address of `N` words of the frame | `N` words of the shadow-stack frame (`shadow_frame_push`) |
| `__area_set:i` | `op_area_set(i)`, counted for a reference | a store of word `i` | a store of word `i` |
| `__area_get:i` | `op_area_get(i)`, counted for a reference | a load of word `i` | a load of word `i` |

The native frame already has words for the views of a function
(`ssa_frame_words`). The area words go after them. Each call site has its own
area, so two areas never share words, and the frame holds the sum.

### The certifier

The certifier reads the counted mark, as it reads the mark of a counted lane
(`rccertify.counted_lane`):

- A counted `area_set` spends its operand.
- A counted `area_get` gives a fresh unit.

The area is not a box, so nothing releases it.

## What stays out

- A suspending callee. Its frame does not live across a park
  (`suspend.transform_state`), and its caller can resume after other tasks
  ran.
- A call through a function value. The caller does not know the callee, so
  it cannot know that the callee writes an area.
- A value with a view or a finalizer, as above.

## The steps

1. A record result of more than four parts, or with a nested record, at
   direct calls. The caller only reads the parts.
2. An enum result, with the tag in part 0. This removes the box of
   `handshake.__opened`.
3. The `Step` of `server.__read`, and the callers that keep the value whole
   or give it on.

Each step is one pull request with its own test, on x86-64, arm64 and
wasm32, under `FERN_LEAKCHECK`.
