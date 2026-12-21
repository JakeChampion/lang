# A matched `get` of a map reads the slot

2026-12-21. Each target. The change is in `semoption`, `ssarc` and
`core/map`. Fixes #20967.

## The shape

```
if let Some(n) = m.get(77i64) {
  total += n;
}
```

`m.get(k)` was one semantic operation, `map_get`, with an `Option` result.
The lowering changed it to a call of a kernel of `core/map`
(`__map_get_impl`, `__map_get_cell_impl`, `__map_get_cell_f64_impl` and the
keyed forms). The kernel built `Some(value)` as a box. The call appears
after the splice stage, so no pass could remove the box. Each `get` that
found its key made one allocation and one free.

A `get` that found no key made none, because `None` is a static box. A map
of records, arrays or strings made none, because the `Option` of such a
value is the value or null (`ssasem.niche_option`).

## The change

`semoption.split` already changes an `Option` of a scalar to a flag and a
payload. Each origin must be in the body, and each use must be a test, a
payload read, a copy or a phi. A `map_get` is now such an origin. The split
changes it to four instructions:

```
slot    = map_slot m k          the address of the value slot, or 0
zero    = const 0
flag    = slot != zero
payload = map_slot_get m slot   the value in the slot, or the zero of the type
```

- `map_slot` is one call of `__map_slot_impl` or `__map_slot_keyed_impl`.
  The kernel does the same lookup as `__map_has_impl`.
- `map_slot_get` is not a call. The lowering tests the address and loads the
  slot. It then changes the word of the slot to the value, as `get_or` does
  (`ssarc.routed_from_slot`).
- The payload read is at the `get`. A write to the map after the `get` does
  not change the payload, and it does not keep the map shared.

A `get` whose `Option` a function returns, stores or passes stays a
`map_get` and builds its box.

## The guards

- `TestSelfHostMapGetScalarOption` compiles one program for x86-64, arm64
  and wasm32. The program counts the allocations of 100 rounds of `if let`,
  `match`, `unwrap_or`, `is_some`, `is_none`, `?` and a phi with `None`.
- The values are `i32`, `i64`, `u64`, `u8`, `boolean`, `f64` and `f32`. The
  keys are `i32`, `i64`, a string and a record.
- A stored zero and no entry give different results. A write between the
  `get` and the match keeps the value of the `get`. The leak census must
  balance.
- With the compiler of main the test stops at its first count on each
  target.
- `TestSelfHostSSAKindRegistry` holds the two new kind names.

## Measured

x86-64 Linux, 4 cores, shared machine, load average near 2.

| program | main | change |
|---|---|---|
| the reproducer of #20967, 1000 calls that find the key | 1000 allocations | 0 |
| 10,000,000 calls of `Map[i64, i32].get`, 1024 entries | 126 to 154 ms, 10,000,000 allocations | 73 to 82 ms, 0 |
| 10,000,000 calls of `Map[string, i32].get`, 16 entries | 123 to 135 ms, 10,000,000 allocations | 84 to 111 ms, 0 |

Each time is the range of 5 runs.

## What stays a box

- A `get` of a map whose value is an enum of unit variants, a tuple, an
  `Option` or a map still makes a box when it finds its key. The payload of
  such an `Option` is not a scalar, and its `Option` is not the value or
  null. #20971 holds the measured counts.
- A wide key on wasm32 is a cell of 8 bytes that the lookup makes and frees.
  `contains` makes the same cell, and the test compares `get` with it.
