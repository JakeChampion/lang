# An `Option` of a tuple, a map or an `Option` has no box

2026-12-23. Each target. The change is in `ssasem` and `semoption`. Fixes #20971.

## The shape

```
match (colors.get(k)) { Some(Green()) => { total += 1; }, Some(_) => { total += 2; }, None => {} }
if let Some(p) = pairs.get(k) { total += p.0 + p.1; }
```

A `get` that found its key made one allocation for four value types of the map.
The types are an enum of unit variants, a tuple, an `Option` and a map.
The kernel `__map_get_impl` built `Some(value)` as a box of two words.
The fix of #20967 removed that box for a scalar value only.

## The change

There are two rules, and each rule had a set of payload types that was too small.

- `ssasem.niche_option`: an `Option` whose payload is a box that is never null is that box, and null is `None`.
  `never_null` now accepts a tuple, a map, and an `Option` that is a box of two words.
  A tuple and a map are always an allocated box.
  `Some` and `None` of an `Option` that is a box of two words are boxes, so `Some(None)` is not null.
  An `Option` whose own `None` is null is not such a payload, so `Option[Option[string]]` keeps its box.
- `semoption.split`: an `Option` of a scalar that stays in one body is a flag and a payload.
  An enum whose variants hold no field is one word with no count, and it is now such a payload.
  The verifier accepts it as the type of `map_slot_get`.

The first rule does not depend on the map.
An `Option` of these types that a function returns, stores in a field or puts in an array has no box either.

The host boundary of wasm does not change.
A host import can return an `Option` of an integer, a handle, a string or an array only (`wasm_ir.extern_sum_result_supported`).

## The guards

- `TestSelfHostMapGetBoxlessOption` compiles one program for x86-64, arm64 and wasm32.
  The program counts the allocations of 100 rounds of a `get` for each of the four value types.
  It also counts the rounds of the functions that return the result.
- A stored first variant, a stored `(0, 0)`, an empty map, `Some(None)` and `Some(Some(0))` each give a result that is not the result of no entry.
- `Option[Option[string]]` and a returned `Option` of a unit enum keep their box, and they give the same values.
- The leak census must balance.
- With the compiler of main the program stops at its first count.
- `TestSelfHostOptionCreditSiteKeyX86_64` pins the allocations of two programs with an `Option` of a tuple.
  Each count goes from 52 to 51, which is the count of the same program with an `Option` of a struct.

## Measurement

The program of #20971 does 100 rounds of a `get` for each value type. The table has the allocations of those rounds on x86-64.

| value type | before | after |
| --- | --: | --: |
| enum of unit variants | 67 | 0 |
| enum with a payload | 0 | 0 |
| tuple | 50 | 0 |
| `Option[i32]` | 67 | 0 |
| array | 0 | 0 |
| map | 50 | 0 |

The compiler reproduces itself byte for byte.
The compiler built by itself is 560 bytes smaller (39,403,744 to 39,403,184).
