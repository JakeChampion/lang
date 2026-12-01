# The drop of an enum searches the tag

2026-12-01. Each target. The change is in `ssarc.drop_variant_fields`,
`ssarc.drop_variant_chain` and the new op `ir.op_variant_below`. Refs #17115.

## The shape

`interp.Value` is a union of 20 records, and 14 of them hold a counted field.
Its drop helper tested each of the 14 in turn: `variant_is VString`, then
`variant_is VArr`, and so on. The drop of a `VInt` ran 14 compares and 14
branches and released no field. #17115 measured 28 of the 50 instructions of
each drop in those tests.

## The change

The helper does a binary search on the tag. Each member that has an arm is
a bound of the search. The member that follows it in the order of the tags
is a bound too. A box with a tag from one bound up to the next bound takes
the arm of the first one. Thus the search has no equality test at its end.

`variant_below name` pops a box and pushes 1 when the tag of the box is
below the tag of the shape `name`. On x86-64 and arm64 the lift makes a load
of the tag, the shape tag and an unsigned compare. The lift of `variant_is`
is the same with an equality compare. On wasm the op is `i32.load`, the
`tid` global and `i32.lt_u`.

The search applies to an enum and to a `type A | B` union. The drop helper
uses it, and so does the loop of the chain drop of a type that holds itself.

## The measurement

Callgrind on x86-64, `fern -interp` built with `-g`, on a loop of 300,000
turns that reads an `i32[]` and does four binary operations.

| | main `c840eb50` | this change |
| --- | ---: | ---: |
| Total instructions | 2,034,653,848 | 1,972,409,874 |
| `__sem_drop_interp__Value`, self | 253,500,605 | 191,100,521 |

The total is 3.1% lower, and the drop helper is 24.6% lower.

## The order of the tags

The tag of a shape is the index of its first declaration in the struct
table. The lowering reads that index with `irtables.shape_index`, and
`ssarc.Helpers` now holds the table for that.

The emitter builds its own table. Each `variant_below` op keeps the index
that the lowering read. `ircore.require_variant_order` stops the compile
when the two tables do not give the shapes of the ops of a function the same
order. Each bound of a search is the shape of one of its `variant_below`
ops, so the check covers each decision of the search.

## Limits

- A type with four or fewer members that hold a counted field keeps the
  chain of `variant_is` tests. The search is not shorter there.
- A member with no shape in the struct table, such as `string` in a union,
  keeps the chain for its type.
- A `match` on an enum still tests each variant in turn. The table of #17115
  (`TERM_SWITCH`) is not part of this change.
- On arm64 each order test first puts the tag of the shape in a register,
  with two instructions.
