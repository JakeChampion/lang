# 2027-01-01 — a store in a branch takes the field again

`semsink.SpentMerge`. Issue #22579.

## The shape

```fern
@noinline
function step(own t: Table, i: i32): Table {
  let row = grown(facts(t, i), t.rows[i]);
  if (row.a.len() == 1) { t = Table { ...t, rows: t.rows.with(i, row) }; }
  return t;
}
```

`facts` keeps the record in its result, and `grown` consumes the element.

## The cause

`reuse` merged the branch's read of `t.rows` into the first read. It did this
because a child of the first read is spent above. The `with` then had the
first read as its source. `facts` holds the record at that read, so the plan
retained the array there. The `with` found two holders and copied.

`field_kept_apart` already had the rule for this read. `reuse` asked it only
for a child that lives out of the block.

## The change

Pull request #22664 first kept each such read apart, also without the two
conditions below. The section "Traps" gives the programs that got worse.

`SpentMerge` keeps the read apart also below a spent child, on two
conditions:

- The block of the read changes the value in place, or gives it to a call that
  consumes it.
- That block is in an arm of a branch below the first read. The other arm
  stores nothing back, so the plan can take no element before the branch.

## Measured

Instructions on x86-64, 4,000 rows:

| Shape | before | after |
| --- | ---: | ---: |
| `step`, called in a loop | 378,075,707 | 1,281,654 |
| `step` with the array one record deeper, 1,000 rows | 24,119,798 | 344,239 |
| the statements of `step` in the loop itself | 1,401,660 | 1,189,661 |

`checker.ocl_factories` has this shape. The `check` phase for 8,000 generic
functions goes from 454 ms to 313 ms.

`TestSelfHostSpentThenTakeInBranch` pins the shape on x86-64, arm64 and wasm.
It makes 3 allocations a step without the change, and 2 with it.

## Traps

Each condition has a program that gets worse without it:

- Without the second one, `element-take-through-a-reused-donor` of
  `TestSelfHostPayloadTakeIR` copies. The plan takes the element out of the
  first read, and the update block is on each path, so it always stores the
  element back.
- Without the first one, `serve` in `examples/remote/remote_host.fern` gets
  11% more instructions. Its blocks only store `Handshake.pattern` in a new
  record, so a second read gains nothing.
