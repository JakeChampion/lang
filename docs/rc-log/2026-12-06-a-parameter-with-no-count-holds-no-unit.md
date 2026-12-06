# A parameter with no count holds no unit

2026-12-06. Each target. The change is in `ssaunits.owned_values`. Refs #19733.

## The shape

An enum of unit variants is a reference with no count
(`ssasem.counted_in`). Each of its values is a static shape. The nightly
differential found seed 215657, which the compiler refused on x86-64 and on
wasm:

```
enum Status { Active, Inactive, Pending }
function pick(fuel: i32, p0: Status, p1: i64[]): Status {
    if (fuel <= 0) { return p0; }
    let s: i64[] = [717i64, p1[0], p1[0]];
    let w: i64[] = s.with(0, p1[0]);
    if (fuel == w.len()) { return Active; }
    return p0;
}
```

```
FERN_RC_CERTIFY: pick emits unbalanced reference counting (#11908):
    pick: leaked at return of v45 (fresh call) in b2: 1 unit(s) still held
```

`pick` returns `p0`, so ownership inference gives `p0` the counted mode when
a caller passes the result of a call. `owned_values` gave a unit to each
parameter with the counted mode. It did not examine the type. Each other
producer in that function has a unit only when `ssasem.counted` holds for its
type.

The plan then had a unit of `p0` to drop on the path that returns `Active`.
The reuse pass paired that drop with `variant_new Active`. The lowering
emitted `__fern_rc_is_unique`, `__fern_rc_dec` and `__fern_alloc_reuse`, so
the static variant became a heap box. The caller reads the result as a word
with no count. Thus no frame released the box, and the certifier refused the
function.

A parameter that the source declares `own` had the same fault.

## The change

A parameter holds a unit only when its mode is counted and its type has a
count. The callers and the ABI already had this rule: `call_supplied` gives an
argument a unit only when `ssasem.counted` holds, and the ABI of `pick` calls
`p0` a value.

## The measurement

| | before | after |
| --- | --- | --- |
| compile of the two cases | exit 5 | exit 0 |
| `__fern_rc_dec` of `p0` in `pick` | 3 | 0 |
| `__fern_alloc_reuse` in `pick` | 1 | 0 |
| leak census of each case | none | `allocs=2 frees=2 live_bytes=0` |

The guard is `TestSelfHostUnitEnumParam`, on x86-64, arm64 and wasm. It
compares each case with the interpreter and reads the leak census. The stage0
`stage0-20261201-c840eb5` refuses the two cases, and the compiler with the
change accepts them.

## The trap

`pick` must have two call sites, or the inliner removes it and the fault does
not show. One call site must pass the result of a call, or inference keeps the
borrow mode.
