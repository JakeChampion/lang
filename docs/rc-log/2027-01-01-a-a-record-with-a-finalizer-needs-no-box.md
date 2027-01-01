# A record with a finalizer needs no box

2027-01-01. Issue #22366.

A local record with `mem.Drop` was a box in each case. The passes that take a
record apart refuse a type with a finalizer, because the drop calls the
finalizer with the box.

The plan keeps its drop points. A record that the function builds and only
reads by field has no box now. Each drop calls a form of the finalizer that
takes the fields (`docs/RC-DESIGN.md` §1.5).

The issue proposed a box in the frame. That form needs the layout of a box on
each target, and a guard for tail calls. The fields as values need neither.

## Measured

Instructions of `bench/http_hello.fern` on x86-64, with `callgrind`. The
second row has `http.serialize_response` on `std/builder`.

| standard library | before | after |
|---|---:|---:|
| main | 19,832,352 | 19,832,352 |
| `serialize_response` on `std/builder` | 20,060,358 | 19,840,352 |

A function that makes one builder, appends to it and takes the text makes one
allocation less: 4,000 before and 3,000 after, for 1,000 calls. It runs 52
instructions less for each call.

## What this does not cover

- A record with a counted field, such as `compiler/interpheap.fern` `Root`.
- A record that reaches a phi. `self_host_dead_construction_test.go` has the
  row `loop-carried-finalizer-kept` for it.
- An enum with a finalizer.
