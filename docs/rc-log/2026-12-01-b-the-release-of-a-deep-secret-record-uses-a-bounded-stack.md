# The release of a deep `@secret` record uses a bounded stack

2026-12-01. Each target. The change is in `ssarc.late_of` and
`ssarc.wipe_helper`. Refs #18157.

## The shape

The entry before this one bounds the stack of the release of a recursive
type. A `@secret` record did not have that bound, in two shapes:

```fern
@secret
struct Key { bytes: u8[], next: Key[] }

struct Part { bytes: u8[], kids: Part[] }

@secret
struct Vault { root: Part }
```

On wasm32, the release of a `Key` or of a `Vault` of depth 200,000 stopped
with `call stack exhausted`.

## The cause

- `late_of` refused each `@secret` record, so the drop helper of `Key` had
  no count. That helper releases the `Key[]` as each drop helper does, and
  each element calls the helper again.
- The wipe helper of `Part` (`__sem_release_Part$wipe`) calls itself for
  each `Part` that it holds, and it had no count.

## The change

- `late_of` gives a `@secret` record a count and a `$late` helper, by the
  same rule as each other recursive type. The `$late` helper zeroes the
  scalars and wipes the arrays of the record as the drop helper does.
- The wipe helper counts its depth in word 0 of `__fern_drop_state`. At
  `LATE_DEPTH` it puts its box on the list with the closure
  `__sem_release_<T>$wipe$env`, and it returns. The list calls that closure
  from depth zero, and the closure calls the wipe helper. Thus each box is
  wiped, at each depth.

The wipe helper takes a reference and tests if it is the only one. So it
can put the reference on the list before it does that test. A drop helper
gets a box that its caller frees, so it puts the children on the list.

## Measured

`TestSelfHostDeepDataReleasesOnABoundedStack` has the two shapes at depth
200,000, on x86-64, arm64 and wasm32. Each census is balanced. Before the
change, the wasm32 run stopped with `call stack exhausted`.

## What stays

A closure that holds a closure, and a `dyn` value that holds a `dyn` value,
drop through no named type that the list can release. #18157 has that
shape.
