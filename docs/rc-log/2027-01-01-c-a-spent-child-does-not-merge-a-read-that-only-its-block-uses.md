# A spent child does not merge a read that only its block uses

2027-01-01. Issue #22579. A store into an array field copied the array on each
call, although the function owned the record.

```fern
let row = grown(facts(t, i), t.rows[i]);
if row.a.len() == 1 { t = Table { ...t, rows: t.rows.with(i, row) }; }
```

## Cause

`semsink.reuse` merged the read of `t.rows` in the branch into the read before
the branch, because `grown` consumes an element of the first read. The `with`
then needed a unit of the first read. The plan retained the array at that read,
so the array had two holders at the `with`.

`earlier_read` has two reasons to merge: a child that is live out of the block
of the repeat, and a child that is spent above it. Only the first one asked
`field_kept_apart`. Now the two ask it.

## Measured

| program | before | after |
|---|---:|---:|
| the issue, 4,000 rows, instructions on x86-64 | 378.1 M | 1.3 M |
| the test, 200 steps, allocations | 600 | 400 |
| `-check` of 2,000 generic functions, instructions | 2,835 M | 2,714 M |

The allocations are the same on x86-64 and arm64. The third program reaches
`checker.ocl_factories`, which had this shape. The compiler is 4 KB smaller.

`TestSelfHostRereadSpentRowBeforeStore` pins the allocations. It also stores a
row of a list that has a second holder, and that list keeps its rows.
