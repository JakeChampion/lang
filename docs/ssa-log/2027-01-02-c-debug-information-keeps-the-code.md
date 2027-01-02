# Debug information keeps the code

`-g` changed the code of some functions (#23048). In `jq`, 121 of 701
functions were not the same. A profile or a debugger thus read a program that is
not the one that a user runs.

## Causes

- **A loop that fills an array.** `semzerofill` kept the loop when a variable
  of a debugger had a value in it. Now the pass drops the rows of that variable,
  as `semunroll` does. Most of the differences came from this one: the size of a
  body decides what the inliner does.

- **A sum and an index.** x86-64 computes `x + y - 1` with one `leal`, but not
  with `-g`. Now it does. The labels of the instructions that it replaces come
  after it. Thus the range of the sum is empty, and a debugger shows no value.

- **A store after its load.** The emitter drops a store that puts a register back
  in the slot that it came from. A `.loc` row or a label between them hid the
  load. `asmcore.write_note` writes such text. A row of a backtrace had the same
  effect on a plain build.

- **A late frame.** A function can return before it makes its frame. `-g`
  prevented this, because a parameter is in the register of its argument before
  the frame and in its home after it. Now the range of such a parameter has a
  row for each place (`asmcore.DbgHomes`).

- **The types of a newtype.** `-g` keeps the schema of each source type. Each
  one got a drop function that no code calls. A mark on the schema now prevents
  that (`semrecords.Record.source`).

## The check

`TestSelfHostDebugPreservesLargePrograms` compares the images of `jq` and
`api`. The table of lines is larger with `-g`, so the test permits a different
address of a datum and nothing else. `-emit asm` has no rows of variables. A test
of its text does not find the last two causes.
