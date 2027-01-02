# The size report

Status: [reference] shipped.

`fern -size-report text FILE.fern` prints where the bytes of an image go. It
has one row for each function, each literal and each part of the file format.
The rows cover the image with no gap, so their sum is its size.

```
$ fern -size-report text coreutils/sort.fern
x86-64-linux: 313840 bytes
    220543  function, source
     36417  function, runtime
     16490  format
     ...

     38003  function  source            main
     17509  function  source            run
     15984  format                      unwind tables
     14299  function  source            ld.Format.strtold_array
     ...
```

The first part has the sum of each kind and origin. The second part has each
row, with the largest first.

`-size-report json` prints the same rows for a program to read. An object has
`bytes`, `target` and `rows`. Each row has `bytes`, `kind`, `origin`, `module`,
`name` and `symbol`. `name` is for a person. `symbol` is the name in the image.

With `-o OUTPUT`, the compiler writes the image and the report from one build.
`-shared` needs `-o`. The report takes each target that writes an executable, a
shared object or a WebAssembly binary. The flags of the build, such as `-size`
or `-g`, apply as usual.

## The kinds

| Kind | Bytes |
| --- | --- |
| `function` | The code of a function, with the padding before the next function. |
| `literal` | A string, its header, or a table of constants in read-only data. |
| `data` | Data that the loader changes: literals with an address in a PIE, in a shared object or in a Mach-O image, and the relocation list. |
| `format` | The headers, the symbol table, the unwind tables, the debug sections, a signature and the padding between parts. |

In a WebAssembly image, a literal is one data segment, and its name is its
address and its first bytes. Each section other than the code and the data is
a `format` row. A component has the sections of each module in it.

## The origins

The origin of a function tells what made it.

| Origin | Function |
| --- | --- |
| `source` | A function of the program or of a module that it imports. |
| `generic instance` | A generic function for one set of types. |
| `clone` | A copy of a function for one known function argument. |
| `closure` | The body of a lambda or of a nested function. |
| `function value` | The wrapper that a function needs to be a value. |
| `drop helper` | The code that releases the fields of one type. |
| `release helper` | The code that decreases the count of one type and calls its drop helper. |
| `generated helper` | Another function that the lowering makes, such as one that copies a value for a worker. |
| `runtime` | A routine of the runtime, `__fern_*`. |

`module` is the module of the declaration. An instance, a clone or a closure
has the module of the function that it came from.

`compiler/sizereport.fern` makes the rows from the labels of the image writer.
A WebAssembly image has no labels. Thus the compiler builds it a second time,
with a name section, and reads the names there.

## The gate

The Perf lane builds four real programs for x86-64, ARM64 and WebAssembly:
`examples/jq`, `examples/markdown`, `examples/ulc` and `coreutils/sort`. The
lane fails when the size of an image moves by more than 1% from its row in
`.github/perf-baseline-selfhost.txt`.

If the move is not intended, make a report before and after the change and
compare the two. If the move is intended, set the row with `scripts/rebank`
and give the reason in the commit message.
