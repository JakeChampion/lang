# An enum field read leaves its record free

2026-12-30. A value of an enum whose variants hold no field is the index of its
variant. A read of such a field is a copy.

## The defect

`ssasem.borrow_parents` made the result of each projection a borrow of its
source, when `semtypes.needs_anchor` was true for the type of the result.
`needs_anchor` reads only the type. It cannot see that the variants of an enum
hold no field, so it was true for each enum.

The record then lived until the last use of the field. In a function with a
loop, that use is the phi of the loop, so the record died on an edge into the
loop. The planner carries a box from an edge only when each path builds a value
of that size. A function with an early return has a path that does not. The
function released its record and allocated a new one.

A record with an `i32` in place of the enum did not have this cost.

## The change

`borrows_box` is `needs_anchor` without the enums that are an index.
`borrow_parents` and `cell_borrows` ask it.

## Measured

| program | before | after |
|---|---:|---:|
| 1,000 calls of `feed` in the new test, allocations | 2,000 | 1,000 |
| `http_chunk_decoder_test`, with the state of the decoder as an enum | 1,685 | 1,371 |
| `http_chunk_decoder_test`, with the state as an `i32` | 1,371 | 1,371 |

The counts are for x86-64. The new test gives the same counts on arm64 and wasm.

## The gate

`TestSelfHostEnumFieldReadLeavesItsRecordFree` counts the allocations on the
three targets. It also reads a part from a record and from a cell. It uses the
part after the record is gone, and after the cell has a new value.
