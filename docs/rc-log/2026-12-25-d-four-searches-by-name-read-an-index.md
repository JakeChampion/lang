# 2026-12-25 — four searches by name read an index

`checker.lu_frame_binds`, `checker.lu_owned_field_payload`,
`ircore.inline_tiny_leaves`, `ssasem.called_names`. Issue #21183.

## The shape

The subject is the program of 2026-12-25-b: one function with N statements,
and each statement calls a different function. Four places compared a name
with each name of a list, one time for each statement or each call.

- `lu_frame_binds` examined each statement before the current one to find a
  let of a name. The last-use analysis calls it for each argument of a call.
- `lu_owned_field_payload` examined each assignment of the function. Four
  other functions of the last-use analysis did the same.
- `inline_tiny_leaves` found the body of a leaf with `util.index_of_str`.
- `called_names` examined its result list before it added a name.

## The change

A frame of the last-use analysis has an index of the names that its lets
declare, with the place of each let. `lu_frame` builds it one time for each
block. `lu_frame_binds` reads the first let of the name and compares its
place with the place of the statement.

The frame of a statement is the frame of its block with a new place.
`lu_site_frames` no longer takes the statement list, because the list of the
frame is always the list of the block.

The five scans of the assignments read `LuFn.assigned`, the index that the
record had.

`inline_tiny_leaves` reads the index that it had for the test of a leaf,
`irtables.sig_reg_index`. `called_names` builds a `util.NameIndex`.

## Measurement

x86-64, the compiler built by itself. The subject by its number of callees:

| callees | before | this change |
| --: | --: | --: |
| 2,000 | 0.24 s | 0.25 s |
| 8,000 | 1.14 s | 0.98 s |
| 32,000 | 14.5 s | 5.18 s |

The phases with 32,000 callees:

| phase | before | this change |
| --- | --: | --: |
| check | 6,295 ms | 941 ms |
| plan | 3,068 ms | 1,759 ms |
| emit | 3,725 ms | 1,471 ms |

With the four changes of this day, the compile with 32,000 callees goes
from 81.5 s to 5.18 s.

`TestSelfHostDifferentCalleesCompileInLinearTime` holds the law. Its
programs have 1,500 and 6,000 callees. The larger program adds 4.6 times
the time of the smaller one. With the compiler before the four changes it
adds 10.8 times.

The compiler with this change and the compiler before it give the same
bytes for the compiler itself.
