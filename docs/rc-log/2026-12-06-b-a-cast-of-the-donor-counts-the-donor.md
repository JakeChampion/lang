# A cast of the donor counts the donor

2026-12-06. Each target. The change is in `ssaunits.counts_donor`. Refs #19798.

## The shape

A record update that keeps a field of its donor reads the uniqueness of the
donor at the first kept field read (`ssaunits.keep_slots`). `counts_donor`
refuses that when a step between the read and the release of the donor
changes the count of the donor. A new seed window of the sanitize
differential (`DIFF_ORACLE_SEED_BASE=300256`) found seed 300579, which the
compiler refused on x86-64 and on wasm. The reduced program:

```
let a: Row = Row { id: 6i64, cells: [seed(), 6i64], open: true, kept: true };
let b: Row = a;
let cells: i64[] = b.cells;
let held: dyn Seen[] = [a, (Row { id: 9i64, cells: [1i64, 7i64], open: false, kept: true })];
let next: dyn Seen = Row { ...b, kept: false };
```

```
FERN_IR_VERIFY: main lowered to malformed IR (#6639):
    main: op 81 (call_direct): reuse site's donor local 10 goes to __fern_rc_inc at op 27,
    after the uniqueness gate at op 12 and before the reuse call
```

The refusal hid a wrong result. With `FERN_IR_VERIFY=0` the update wrote
`kept: false` into the box that `held[0]` holds.

`counts_donor` had two faults:

- It compared the value of each supply with the donor value. The array
  retains `dyn_up a`. That value is a different value and the same box.
- It did not examine the step that releases the donor. When `cells` has a
  later use, the plan retains `cells` at its read, and `a` dies at the
  `array_new` that retains it. The uniqueness read was above the retains of
  that step.

## The change

`counts_donor` follows the casts that keep the box (`same_box`) from each
supplied value to the donor. It also examines the supplies of the step that
releases the donor. The update then reads the uniqueness of the donor where
the donor dies, after the retains.

## The measurement

| | before | after |
| --- | --- | --- |
| compile of the three cases | exit 4 | exit 0 |
| the three cases with `FERN_IR_VERIFY=0` | exit 1 | exit 0 |
| leak census of the three cases | not reached | `live_bytes=0` |

The guard is `TestSelfHostUpdateOfRecordHeldAsDyn`, on x86-64, arm64 and
wasm. It compares each case with the interpreter and reads the leak census.
The stage0 `stage0-20261201-c840eb5` refuses the three cases.

## The trap

The first field of the donor must not be a constant array. A constant array
is static, the plan does not keep its read, and the fault does not show. The
unused binding `cells` is also necessary in the first case.
