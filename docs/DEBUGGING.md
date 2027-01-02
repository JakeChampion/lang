# Debugging a Fern program

Status: [reference] shipped.

Build the program with `-g`:

```sh
fern -g -o app app.fern
```

`-g` adds DWARF data and keeps the optimizer on. gdb reads it on Linux, and LLDB
reads it on macOS and on Linux. A breakpoint takes a file and a line:

```sh
gdb -x scripts/fern_debugger.py ./app
(gdb) break app.fern:12
(gdb) run
(gdb) info locals
```

```sh
lldb -o "command script import scripts/fern_debugger.py" ./app
(lldb) breakpoint set --file app.fern --line 12
(lldb) run
(lldb) frame variable
```

## The script

`scripts/fern_debugger.py` is one file for the two debuggers. With it, a value
has the text that a program writes for it:

| Type | Text |
|---|---|
| array | `[1, 2, 3]` |
| `string` and `str` | `"text"` |
| struct | `Point { x: 1, y: 2 }` |
| tuple | `(1, "two")` |
| enum | `Dot`, `Circle(1)`, `Box { w: 2, h: 1 }` |
| `Option` and `Result` | `Some(1)`, `None`, `Ok(1)`, `Err("bad")` |
| `Map`, `OrdMap` and `PMap` | `{"ada": 36}` |
| `OrdSet` and `PSet` | `{1, 2}` |

The script shows the first 200 elements of a value and the first 8 levels.

Without the script, a debugger shows the same values as the structs that the
compiler makes. For example, an array is a struct that has the fields
`length` and `elements`.

## What a debugger can see

- **A value that the program does not hold.** The optimizer keeps a value only as
  far as its last use. After that, gdb shows `<not available>` for the value or
  for one field of it. LLDB shows a zero for a field that the program does not
  hold, and gives no message.
- **An inlined call.** The call has a frame of its own, with its parameters and
  its variables.
- **Two variables with one name.** Each one is visible in its block only.
- **The layout of a type.** One type can have more than one layout, because the
  optimizer can keep the parts of a value in registers. A layout that
  has the size of an earlier one has `$` and a number at the end of its name.

## For compiler work

| Part | Where |
|---|---|
| The rows that describe the types | `compiler/debugtypes.fern` |
| The place of each variable: its inlined call and its block | `sourcepos.DebugPlace` |
| The DWARF entries | `compiler/elf.fern` |
| The program that each debugger test uses | `internal/testing/e2eharness/testdata/debugger_values.fern` |

To add a type to the script, add a value of it to that program. Put the text
that a debugger must show in a comment after the `stop` line. Then run
`TestSelfHostGDBShowsEachType`, which uses gdb. CI runs the same program in LLDB
on macOS with `TestArm64DarwinLLDBShowsEachType`.

`scripts/debug-census` measures the lines and the variables that a debugger
cannot reach. `docs/TEST-GATES.md` has the other gates.
