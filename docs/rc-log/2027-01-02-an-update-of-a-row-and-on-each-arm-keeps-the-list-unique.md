# An update of a row, and an update on each arm, keep the list unique

2027-01-02. `ssaunits.lent_array_restored`, `semsink.raise_arm_reads`. Issue
#22950.

## A row of a borrowed grid

```fern
function put(grid: i32[][], k: i32, i: i32): i32[][] {
  grid.with(k, grid[k].with(i, i))
}
```

The plan took an element out of an array only when the function owned the
array. Without `own`, the grid kept its count of the row, and the inner `with`
copied the row.

A function that writes a borrowed array can find it unique, because a caller
that still reads the array holds it during the call. The plan now takes the
element also out of a borrowed parameter, when the same block stores a value
back at the same index. The test at the take does not change: a shared array
gives nothing away.

## A read on each arm

```fern
let a = if i % 2 == 0 { c.e.a.with(i, 1) } else { c.e.a.with(i, 7) };
W { ...c, e: E { ...c.e, a: a } }
```

Each arm reads `c.e`, and the block after the branch reads it again. No read
was above the last one, so the merge of 2027-01-01 found nothing. The sink
pass now makes one read above the branch first.

The sink pass also divided such a merge again when the record had a second
counted field, such as a string. It now keeps the read when a block between
the two reads updates a list of the record. That block can be one arm.

## Measurement

x86-64, instructions, for `n` updates of a list of `n` numbers.

| program | n | before | after |
| :-- | --: | --: | --: |
| one row of a borrowed grid | 4000 | 65.3 M | 0.31 M |
| a row that is a record | 4000 | 65.6 M | 0.38 M |
| each arm | 4000 | 65.3 M | 0.33 M |
| one arm, and a string in the record | 2000 | 8.4 M | 0.14 M |

## What stays

These programs still copy the list:

- A program that updates `rows[k].a` on one arm only. The plan takes an
  element only in the block that stores it back.
- A program that updates a list in a tuple field on each arm.
- A program with an arm that can return the whole record after the update.

## Witnessed

The cases `row-update` and `each-arm-update` of
`TestSelfHostHeldPayloadBesideMovedRoot` run on x86-64, arm64 and WASI. 1000
updates allocate 0 boxes. Two conformance cases examine the other holders of
the grid, the row and the record.
