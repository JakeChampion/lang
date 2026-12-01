# Secret records and closures release on a bounded stack

2026-12-01. Each target. The change is in `ssarc.late_of`,
`ssarc.holds_any` and `ssarc.wipe_helper`. Refs #18157.

## The shapes

The fix of #18144 gave the drop helper of a recursive type a count of its
depth. Three shapes did not use that path, and on wasm32 each one stopped
with `call stack exhausted` at a depth of 200,000.

```fern
@secret
struct Key { bytes: u8[], next: Key[] }

function chain(n: i32): () => i32 {
  let f: () => i32 = () => 1;
  let i = 0;
  while (i < n) {
    let g = f;
    f = () => g() + 0;
    i += 1;
  }
  return f;
}

struct Crate { inner: dyn Shape[], n: i32 }
```

## The causes

- `late_of` gave no count to the drop helper of a `@secret` record. The issue
  said that such a drop goes through the wipe helpers only. That was wrong
  for `Key`: its array of `Key` is not on the path of the walk, so each
  element goes to `__sem_release_Key`, and that helper calls `__sem_drop_Key`
  again.
- A wipe helper calls itself for each level of a type that is on the path of
  the walk, and it had no count.
- The drop of a function value and of a `dyn` value is inline. The helper for
  a box that is too deep put only a child of a named recursive type on the
  list. Thus the inline drop of a closure in an environment record went on
  to the next environment.

## The change

- The drop helper of a `@secret` record counts its depth as each other drop
  helper does.
- A wipe helper releases its box. At a depth of 256 it puts the box itself on
  the list, with the closure `__sem_release_<T>$wipe$env`.
- The helper for a box that is too deep puts each child of a function type or
  a `dyn` type on the list. Each such type that a counted helper reaches gets
  a release helper and its closure (`ssarc.field_holders`).

## The measurement

`TestSelfHostDeepDataReleasesOnABoundedStack` has the four programs at a
depth of 200,000: the `Key` record, a `@secret` record that holds a deep
enum, the chain of closures, and the `dyn` values.

| Target | Before | After |
| --- | --- | --- |
| wasm32-wasi, Wasmtime 51 | `call stack exhausted` | passes, the census is balanced |
| x86-64-linux | passes | passes, the census is balanced |
