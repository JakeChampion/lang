# 2026-12-28 — a dyn call finds an enum by the same table

`ssarc.dyn_site`, `ssarc.dyn_tags`.

## The shape

The table of a dyn call had the struct arms only. The chain after it tested the
tag of each variant of each enum in turn.

## The change

The table also has one entry for each variant of an enum. The entries of one
enum go to one arm, so the call of the method occurs one time in the code.

Three cases stay as they were:

- An enum with no field stays in the chain. A dyn box holds its value as a word.
- A primitive stays in the chain.
- When the tags are too far apart for a table, the search has the struct arms
  only, and the chain has the enum arms.

## Measurement

x86-64, user time, 100,000,000 calls in a fixed order of the values.

| enums | variants of each | before | after |
| --: | --: | --: | --: |
| 1 | 4 | 0.23 s | 0.24 s |
| 1 | 32 | 0.55 s | 0.09 s |
| 8 | 4 | 0.67 s | 0.24 s |
| 8 | 16 | 1.51 s | 0.23 s |

`TestSelfHostDynCallFindsEachEnum` and `TestSelfHostDynCallHasOneTable` hold
the behavior.
