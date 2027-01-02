# The reads of each arm share one record

2027-01-02. `semsink.grown_between`. It closes the first item that
`2027-01-01-d-an-update-on-one-arm-keeps-the-list-unique.md` left.

## The shape

```fern
let to = c.e.a[i] + c.v;
let swap = c.e.a;
if to == i {
  to = -1;
  swap = c.e.a;
} else {
  swap = c.e.a.with(i, to);
}
Walk { ...c, e: E { ...c.e, a: swap, n: to } }
```

Each arm reads `c.e` again. The pass looked for the update only below the first
read of `c.e`, and the update is below the read in the arm. Thus the reads
stayed apart, and `with` copied the list.

The pass now looks at all the reads of the slot that the first read dominates.
When an update is on a path to a later read, each of them uses the first read.

## What did not work

- Only the read in the arm of the update, and the read after the branch, used
  the first read. The other arm then read the record again. That read was a
  second holder, and 1000 updates allocated 1512 boxes, not 512.
- The read of the list in each arm stayed apart. The list then had two holders
  in one slot of one record, and the count was also 1512.

## What stays

A program that reads the record out of an array still copies the list, when the
array takes the record after the branch: `let swap = rows[k].a`, and then
`rows.with(k, Row { ...rows[k], a: swap })`. There is no copy when each arm
stores the record.

## Witnessed

The case `arm-read` of `TestSelfHostHeldPayloadBesideMovedRoot` runs on x86-64,
arm64 and WASI. 1000 updates allocate 0 boxes. They allocated 512 before.
