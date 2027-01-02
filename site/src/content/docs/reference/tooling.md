---
title: Tooling
description: Compiler flags, targets, formatter, linter, testing and coverage, debugging, language server, editor extension.
sidebar:
  order: 6
---

## Compiler — `fern`

```bash
fern [-target TARGET] [-o OUTPUT] [-run] FILE.fern [-- ARGS...]
fern -check FILE.fern            # type-check only
fern -interp FILE.fern           # run through the interpreter, no binary
fern -fmt [-w | -d | -o OUT] PATH...
fern -lint PATH...
fern -repl
```

`fern` is one binary that formats, lints, type-checks, interprets,
compiles, and manages packages. It is Fern's compiler, written in Fern, with
the standard library inside it: it assembles, links, and (for Darwin)
code-signs in-process, so no external toolchain is needed.

These pages write every flag with one dash, and that is the canonical
spelling. `fern` also accepts two dashes, takes a value as `-target
x86-64-linux` or `-target=x86-64-linux`, and takes `=true` or `=false` on
any flag that has no value: `-cover=false`, `-g=true`.

### Targets

| Target | Output |
| --- | --- |
| `arm64-linux` | Static ELF. ARMv8.2-A with the crypto extensions. |
| `arm64-android` | Static position-independent ELF for Android. |
| `arm64-darwin` | Static, signed Mach-O for Apple Silicon (latest macOS). |
| `x86-64-linux` | Static ELF. x86-64-v3 with AES-NI and the SHA extensions (Intel Ice Lake, AMD Zen). |
| `x86-64-android` | Static position-independent ELF for Android emulators and x86-64 devices. |
| `wasm32-wasi` | WASI Preview 2 component; run with `wasmtime run`. |
| `wasm32-wasi-http` | `wasi:http/incoming-handler` component; run with `wasmtime serve`. |
| `arm64-freestanding`, `x86-64-freestanding` | Assembly for an embedder to link, entered through the `-export` functions. No OS underneath, so no host capabilities at all. |
| `arm64-kernel` | ELF kernel image that a boot loader or a VMM loads at `-ram BASE`. No host and no syscalls. |

Binaries are static and do no CPU feature detection at run time, so the
baseline is a requirement, not a fast path. `fern -targets`
lists every target with the capabilities its host provides — a program
that calls something its target lacks (`subprocess` on wasm, say) fails
to compile with E066 instead of failing at run time.

### Build flags

| Flag | Default | Meaning |
| --- | --- | --- |
| `-target` | `arm64-linux` | Target to compile for; see the table above. |
| `-o` | none | Output path. Without it a native target prints its assembly to stdout; a wasm target requires `-o` unless `-emit asm` asks for its WAT. |
| `-run` | off | Build to a temporary binary and run it, passing on its exit code. Runs directly when the target's ISA is the host's, under `wasmtime run` for `wasm32-wasi` (a component reports only 0 or 1; `-emit command-module` keeps the full code), otherwise under `-qemu`. |
| `-qemu` | `qemu-aarch64` | User-mode emulator for `-run` on a foreign ISA. For `-target x86-64-linux` the default becomes `qemu-x86_64`. |
| `-O` | off | Release build: drop every `assert()` after type-checking, without evaluating its condition. `-check` and `-interp` always keep asserts. |
| `-g` | off | Emit a symbol table and DWARF so debuggers, `nm`, backtraces and profilers can name functions and source lines. The DWARF also names each function that the compiler put in its caller, so `addr2line -i`, GDB and `perf` show its frame, and a backtrace has a line for it. A WebAssembly module gets the name of each function and the source lines, but no variables. `WASMTIME_BACKTRACE_DETAILS=1` makes wasmtime print the lines of a trap. |
| `-remap-path-prefix FROM=TO` | none | With `-g`: write `TO` for the `FROM` prefix of the compile directory and each source path, so the image does not depend on where it was built. `FROM` matches whole path components. Repeat the flag for more prefixes; the last match wins. |
| `-sections` | off | `-target` for Linux and Android executables: add a section header table that gives the range of the code as `.text`, so that `objdump -d` reads the image. The code and the data do not change. A `-g` image has the table without this flag. |
| `-size` | off | Build for size over speed, and leave the backtrace walk out unless `-backtrace` asks for it. `FERN_SIZE=1` makes it the default. |
| `-harden` | off | `arm64-linux` and `x86-64-linux` executables: stack canaries. ARM64 also uses BTI landing pads and signed return addresses. An ARM64 Linux executable also gives each block a memory tag where the kernel offers MTE. `wasm32-wasi` and `wasm32-wasi-http`: a zero fill of each released block. |
| `-backtrace` | on | Print a backtrace with names and lines under a fatal abort's cause line. `-backtrace=false` leaves the walk out of the binary. |
| `-sanitize` | off | Debug build with the heap checks on; see [Debugging](#debugging). |
| `-cover` | off | Instrument for line and branch coverage; see [Coverage](#coverage). |
| `-phase-report` | off | Print a table on stderr with one row for each phase of the compile: `load`, `check`, `prepare`, `plan`, `emit`, `link`, `write`, then `total`. A row gives the wall time, the processor time, the peak resident memory at the end of the phase, and the growth of the heap. The last line gives the source lines, the lines for each second, and the MB of peak memory for each 1000 lines. On a host with no `/proc`, the processor time and the peak memory are `-`. With `-check`, the rows are `load`, `check` and `total`. |
| `-crash-report` | off | Compile in a child process. When the compiler stops with a trap, a signal or no memory, write a report and exit 70. See [Internal errors](#internal-errors). |
| `-quick` | off | A quick compile for a debug build. It skips the passes that only make the program faster, and the checks that the compiler makes on its own output. The program does the same work and is as safe, but it is slower. Not with `-O` or `-size`. `FERN_QUICK=1` makes it the default. |
| `-jobs N` | processors, 4 at most | The largest number of processes that check the program and make the code of a native target, from 1 to 64. The output does not depend on it. |
| `-remarks PASSES` | none | Tell on stderr what the passes did at each place, and why not. `PASSES` is `all` or a list of `inline`, `bounds`, `reuse`, `registers`, `kernels` and `fusion`, with commas. The output file does not change. See [Optimization remarks](#optimization-remarks). |
| `-size-report FORM` | none | Print the bytes of each function, each literal and each part of the file format, with the largest first. The bytes add up to the size of the image. `FORM` is `text` or `json`. With `-o`, the compiler also writes the image. Not with `-run` or `-emit asm`. |
| `-stack-report` | off | Print the largest stack that the program can use, and write no output. Each root has a part: the start of the program, each exported function and each interrupt handler. A part has the bytes of the root and its deepest path of calls. For the native targets only. |
| `-stack-limit SIZE` | none | With `-stack-report`: exit 1 when a root needs more than `SIZE` bytes or has no bound. |
| `-stack-bounds FILE` | none | With `-stack-report`: the bounds of the recursions. Each line has the largest number of calls at one time and the names of the functions that call each other. A `#` starts a comment. |
| `-embed DIR` | none | Compile the files under `DIR` into the binary; see [Assets](#embedding-assets). |
| `-shared` | off | Emit a shared object (`.so`) instead of an executable; with `-export f,g` naming the functions to export. |
| `-emit` | target's own | `asm` stops at the generated assembly (GAS on the native targets, WAT on wasm). On wasm, `core-module` gives a raw core module and `command-module` a WASI preview-1 command module. |
| `-backend` | target's own | Code generator. `ssa`, the register allocator, is the only one on the native ISAs. |
| `-color` | `auto` | Colour diagnostics: `auto`, `always`, or `never`. `NO_COLOR` turns `auto` off. |
| `-ascii` | auto | Draw diagnostics with ASCII only. Chosen automatically when the locale is not UTF-8. |
| `-q` | off | Print one line per diagnostic, without source context, notes, fixes or colour. |
| `-fix` | off | With `-check`, write the safe fixes into the files of the package, then check again. With `-lint`, write those of the findings into each file. See [Fixes](#fixes). |
| `-diag-format` | `full` | `full`, `terse` or `json`. `terse` is the same as `-q`. `json` prints one JSON object on a line for each diagnostic; see [Diagnostics as JSON](#diagnostics-as-json). `-q` and `-diag-format` cannot be given together. |

### Environment variables

Every on/off `FERN_*` variable reads its value the same way: unset, empty,
`0`, `false` and `off` (in any case) are off, and anything else is on. A
variable that also names a mode, such as `FERN_PROFILE`, is off for the same
values. A directory variable set to the empty string counts as unset. The
compiler variables are read when compiling, so they go on the build, not on
the run.

| Variable | Meaning |
| --- | --- |
| `FERN_SIZE` | The default for `-size`. |
| `FERN_QUICK` | The default for `-quick`. |
| `FERN_BACKTRACE` | The default for `-backtrace`; on while unset, so `FERN_BACKTRACE=0` leaves the walk out. |
| `FERN_SANITIZE` | The same as `-sanitize`. |
| `FERN_LEAKCHECK` | The leak census of `-sanitize` on its own. |
| `FERN_DEBUG_RC_FREE` | Enable the freed-block quarantine on its own. The compiler accepts `FERN_RC_FREE_DEBUG` when this variable is unset. |
| `FERN_COVER` | The same as `-cover`. |
| `FERN_DEBUG_ARRAY_REPORT` | Print the `-array-report` report on stderr during an ordinary compile. |
| `FERN_PROFILE` | `cpu`, `alloc`, `cpu-pprof` or `alloc-pprof`: build a self-profiling executable. `FERN_PROFILE_FILE` names the pprof output. |
| `FERN_DIAG_FORMAT` | The default for `-diag-format`: `terse` or `json`. Any other value is ignored. |
| `FERN_CACHE_DIR` | Where `fern` keeps its cache, in place of the user cache directory. |
| `FERN_KTLS`, `FERN_IO_URING` | Read at run time by a program using `std/fetch` or `std/serve`; see [protocols](../../http/protocols/). |

The compiler accepts the following switches for debugging register allocation,
semantic passes and compiler verification. Each switch also accepts its older
spelling without `DEBUG_`.
When both names are set, the debug-prefixed value takes precedence, including
an empty value.

| Variable | Meaning |
| --- | --- |
| `FERN_DEBUG_SSA_ALLOC` | Dump register allocation for the named native function, or for every function with `*`. |
| `FERN_DEBUG_SSA_DENY` | Exclude registers selected by the numeric mask from native register allocation. |
| `FERN_DEBUG_NO_SHA_EXT` | On x86-64, run SHA-256 and SHA-1 on the rounds of std/crypto and not on the SHA extensions. The constant-time gate uses it, because valgrind cannot decode the SHA extensions. |
| `FERN_DEBUG_SEM_INLINE` | Set to zero or an empty value to disable semantic inlining. The pass runs by default. |
| `FERN_DEBUG_NO_SEM_REACH`, `FERN_DEBUG_NO_SCALE_KERNEL`, `FERN_DEBUG_NO_PRODUCT_KERNEL`, `FERN_DEBUG_NO_ARRAY_FUSION` | Disable the named pass when enabled. |
| `FERN_DEBUG_NO_LEND` | Return each counted result with a count. With it unset, a function whose result is a part of a borrowed parameter returns it with no count. |
| `FERN_DEBUG_NO_FLAT_ARRAYS` | Keep each element of an array of a record of integer fields in a box of its own, and not as slots in the buffer of the array. |
| `FERN_DEBUG_NO_FRAME_BOXES` | Keep each box that no other value holds on the heap, and not in the frame of its function. |
| `FERN_DEBUG_FLAT_ARRAYS` | Print each record whose arrays keep their elements in boxes, and the instruction that keeps them there. |
| `FERN_DEBUG_NO_RANGE_PROOFS` | Keep each bounds check that the compiler can prove unnecessary. The word loads, loop versions and quotient rewrites that use the same proofs are also off. |
| `FERN_DEBUG_SELFHOST_NO_REUSE` | Disable allocation reuse in the self-host compiler's generated code. |
| `FERN_DEBUG_HIGH_HEAP` | Request a high heap address on ARM64 Linux for pointer-width testing. |
| `FERN_DEBUG_IR_VERIFY` | Verify IR by default. Use `quiet` to verify without printing a report, `1` to print it, or `0` to disable verification. |
| `FERN_DEBUG_RC_CERTIFY` | Select the reference-count certifier mode. Accepts the same values as `FERN_RC_CERTIFY`, including `report` and `mutate`. |
| `FERN_DEBUG_RC_CERTIFY_MEMO` | Select the certifier memo directory, or use `0` to disable the memo. |
| `FERN_DEBUG_STRICT_IR` | Refuse operations the selected IR lowering cannot handle. |
| `FERN_DEBUG_STRICT_IMPORTS` | Refuse unresolved imports in compiler test drivers without a module loader. |

The semantic census driver also accepts `FERN_DEBUG_CENSUS_LIST` to list
functions with a given refusal reason. It falls back to `FERN_CENSUS_LIST`.

### Internal errors

An internal error is a fault of the compiler and not of the program. The
compiler then writes a report, prints its path, and exits with code 70:

```text
fern: internal error: no instruction selection for IR op lane_add on the arm64 backend
fern: the report is in /tmp/fern-internal-error-3a8add1aa524e486/report.txt
fern: it holds your source, so read it before you send it
```

The report has the cause, the pass, the version of the compiler, the arguments
and the `FERN_*` variables. It also has the source file, and each file that it
imports with a relative path. `TMPDIR` names the directory for the report.

A trap in the compiler exits with code 134, and a compile with no more memory
exits with 125. Both stop before the compiler can write a report. To get one,
run the same command again with `-crash-report`.

### Diagnostics as JSON

`-diag-format json` prints each diagnostic of the checker, the parser and
`-lint` as one JSON object on one line of stderr:

```json
{"file":"bad.fern","line":3,"col":10,"length":1,"severity":"error","code":"E001","message":"cannot find \"y\" in this scope","related":[]}
```

| Field | Meaning |
| --- | --- |
| `file` | The path of the source file. Empty when the diagnostic has no position. |
| `line`, `col` | The position, counted from 1. `line` is 0 when the diagnostic has no position. |
| `length` | The number of columns that the diagnostic marks. 0 when it marks one point. |
| `severity` | `error`, `warning`, or `remark` for a remark of `-remarks`. |
| `code` | The diagnostic code, such as `E001`, or the name of the lint rule. |
| `message` | The text of the diagnostic. |
| `related` | The notes of the diagnostic. Each one has `file`, `line`, `col`, `length` and `message`. |
| `fix` | The change that repairs the cause, when the compiler knows one. It has a `title`, `safe`, and the list `edits`. Each edit has `file`, `line`, `col`, `length` and `text`: the `length` bytes at the position become `text`. |
| `remark` | Only for a remark of `-remarks`: the `pass`, the `function`, `done`, the `reason` and the `data` of the decision. |

The exit code is the same as in the other formats. `-lint` does not print
its summary line in this format. Some messages are not diagnostics
of a source file, such as an unknown flag or a file that cannot be read.
Each of these stays a plain `fern:` line.

### Optimization remarks

`-remarks` tells why the compiler did not make a place faster:

```text
app.fern:26:5: remark[bounds/length-unknown]: the bounds check of this read stays: the index is not negative, but no test before it compares it with the length
      xs[i]
        ^
```

| Pass | What it tells |
| --- | --- |
| `inline` | Each call that the body of its function replaces, and each call that stays. |
| `bounds` | Each access that still tests its index. |
| `reuse` | Whether an array or a value changes in place, or the compiler makes a new one. |
| `registers` | Each value that stays in memory because no register is free. Not on wasm. |
| `kernels` | Each loop and array operation that a vector kernel does, or does not do. |
| `fusion` | Each chain of array operations that becomes one loop, or does not. |

The remarks are about code after the optimizations, so give `-O` too. The
code in the brackets is the pass and the reason. In an editor, the code action
"show the optimization remarks" shows them on their lines.

### Fixes

A diagnostic that knows its solution has a fix. The fix is a `help:` line in
the full format, the `fix` object in the JSON format, and a quick fix in an
editor. `-check -fix` writes the safe fixes into the files of the package,
checks the program again, and prints the diagnostics that stay:

```bash
fern -check -fix src/main.fern
fern -lint -fix src/
```

A fix is safe when it has only one possible meaning. These are safe:

- The `import` of a standard module that declares a method or a trait.
- A conversion to a number type that holds each value of the first type.
- `.to_owned()` on a view that goes to an owned `string`.
- `Some(…)` or `Ok(…)` around a value of the payload type.
- The Fern name of a type from another language, such as `i32` for `int`.

The other fixes need a decision, so `-fix` does not write them:

- The closest name for a wrong one.
- A missing arm of a `match`.
- A conversion that can lose a part of the value.
- `own` on a parameter.

`-fix` changes no file
of a dependency. It adds no import to a literate document.

### Program arguments

Driver flags go before `FILE`; everything after it goes to the program,
which reads it with `process.arguments()` from `std/process`. Put a `--` first when the program's own
arguments start with `-`:

```bash
fern -interp grep.fern -- -i pattern notes.txt
fern -target x86-64-linux -run grep.fern -- -i pattern notes.txt
```

Both engines see the same `process.arguments()[1:]`. A flag written after `FILE`
without the `--` is an error rather than being passed to the program
silently.

### Other modes

| Command | What it does |
| --- | --- |
| `fern -check FILE` | Type-check `FILE` and its imports. Silent on success; otherwise prints every diagnostic, ordered by file and position, and exits 1. `-` reads stdin. Given a package directory it checks the package; given a workspace root it checks every member. |
| `fern -interp FILE` | Run through the interpreter: no codegen, no binary. `main()`'s return value is the exit code. `-` reads stdin. |
| `fern -repl` | Interactive session; see [REPL](#repl). |
| `fern -explain E030` | Print the long-form explanation of an error code. A bare `fern -explain` lists the codes, and an unknown code prints the list too. |
| `fern -targets` | List the targets and their capabilities. |
| `fern -capabilities FILE` | Report which of `net`, `fs`, `env`, `subprocess`, `time`, `random` each package can reach, with an example call chain. |
| `fern -effects FILE` | The same report per function instead of per package. |
| `fern -array-report FILE` | Compile `FILE` for the target and print the array decisions the compiler made: each `std/array` chain's fusion verdict and the map storage and ndarray kernel decisions, each with the reason that decided it. Writes no output, so it takes neither `-o` nor `-run`. |
| `fern -doc FILE` | A Markdown reference page from a module's doc comments; `-o OUTDIR DIR` writes one page per module. |
| `fern -dex OUT FILE...` | Write one DEX file from Java class files and JAR files, with no D8 and no JDK. An Android app takes it through `-apk-dex`. Lambdas and other `invokedynamic` forms are refused for now. |
| `fern -version` | Print the commit this binary was built from and the target it was built for. |

The package commands (`-add`, `-fetch`, `-resolve`, `-vendor`) are on the
[Packages](../packages/) page. `fern` with no arguments prints a usage
summary.

## Formatter

`fern -fmt` rewrites a file to the canonical style: two-space
indent, one statement per line, trailing newline at EOF. Comments
survive the round trip in their original position.

```bash
fern -fmt foo.fern              # print the formatted file
fern -fmt -w foo.fern           # rewrite in place
fern -fmt -d foo.fern           # show the diff; exits 1 if the file would change
fern -fmt -o out.fern foo.fern  # write to another file
fern -fmt -w src/               # every .fern and .fern.md file under src/
fern -fmt - < foo.fern          # stdin to stdout, as an editor pipes a buffer
```

`fern -fmt -d` exits 0 when no file would change and 1 when one would. It
exits 2 when a file cannot be read or does not parse, so a script can tell
that result from a difference.

The formatter is idempotent: formatting its own output changes nothing.
On a literate `.fern.md` file it formats the code inside each chunk and
leaves the prose alone.

## Linter

`fern -lint` reports code that compiles but costs the next reader more
than it should. It works on the parse tree only, so a file with a type
error still lints, and a whole directory costs one parse per file.

```bash
fern -lint src/                 # every .fern file under src/
fern -lint - < foo.fern         # a buffer on stdin
fern -lint-rules                # the rules, their default severity and options
fern -lint -lint-set cyclomatic-complexity=deny \
           -lint-opt cyclomatic-complexity.max=15 src/
fern -target x86-64-linux -cover -o prog src/main.fern
./prog 2> cov.txt                # the -cover run's report, on stderr
fern -lint -lint-cover cov.txt src/   # change-risk: complexity against the lines that run hit
```

The findings go to stderr, as the diagnostics of the checker do. `-q`
prints one line for each finding.

`change-risk` scores each function `complexity^2 * (1 - coverage)^3 +
complexity` from a saved `-cover` run (see [Coverage](#coverage)) and
reports those over 30: the complex code nothing tests. It runs only when
`-lint-cover` names a run, and configuring it without one is an error. The
run names each file as the compile was given it, so compile and lint from
the same directory.

A finding at `warn` prints and exits 0; one at `deny` exits 1, as does a file
that does not parse or, as a literate document, does not tangle. A directory
walk skips a chunk library, a document with no root chunk. Set
severities and options for a whole package in its `fern.toml`:

```toml
[lint]
cyclomatic-complexity = "deny"

[lint.options]
cyclomatic-complexity.max = 15
```

`-lint-set` and `-lint-opt` on the command line win over the manifest. A
`// fern-lint: allow cyclomatic-complexity` comment on the line above a
function exempts that one function.

## Running tests

Fern's pure-Fern test runner lives in [`std/test`](../../stdlib/test/).
Tests are ordinary `.fern` files — run them with `-interp`, or compile
and run them:

```bash
fern -interp my_test.fern                        # interpreter
fern -target x86-64-linux -run my_test.fern      # compile + run
```

Output is [TAP-13](https://testanything.org/). Exit code is `0`
when every case passes and `1` on any failure, so any TAP-aware CI
runner (`prove`, `tape`, `tap-junit`) works without further config.

See the [Testing tutorial](../../tutorial/testing/) for the
authoring shape and assertion catalogue.

### Coverage

`-cover` builds a binary that counts every executed line and both arms
of every `if`, `while`, `&&` and `||`, then writes the counts to stderr
when it exits. `fern -cover-report` reads that output back:

```bash
fern -target x86-64-linux -cover -o my_test my_test.fern
./my_test 2> cover.txt
fern -cover-report cover.txt              # per-file line and branch totals, uncovered lines
fern -cover-report -lcov cover.txt > lcov.info
```

Lines without the `fern-cover:` prefix are ignored, so saving the
program's whole stderr is fine, and `-` reads stdin. Coverage is
available on the native x86-64 and arm64 targets; asking for it on wasm
is an error rather than an uninstrumented build.

## Debugging

A fatal abort — an out-of-range index, an exhausted arena — names its
cause on stderr and prints a backtrace under it. Each line of the backtrace
has the address, the function, and the file and the line of the call:

```text
fern: array index out of range
backtrace:
  0x0000000000401234 shop.Basket.price at shop.fern:12
  0x0000000000401290 main at main.fern:31
```

A path starts at the directory of the file that you compile.
`-remap-path-prefix` sets a different start. `-size` leaves the names and the
lines out.

A program built with `-g` also has a line for each call that the compiler put in
its caller, with `(inlined)` at the end.

GDB and LLDB stop a `-g` program at a source line and show its variables. Load
[`fern_debugger.py`](https://github.com/jakechampion/lang/blob/main/scripts/fern_debugger.py)
to show a map, a set, an option or an array as Fern text:

```sh
fern -g -o app app.fern
gdb -x fern_debugger.py ./app
lldb -o "command script import fern_debugger.py" ./app
```

`-sanitize` turns on the heap checks together. Each of these findings is a
`fern-sanitizer:` line plus a backtrace:

- A double free: a reference count released too many times.
- A use-after-free.
- A second context: an allocation, a release or a count operation by a
  thread that does not own the heap.

At exit, the sanitizer prints a leak census. A clean run prints no
`fern-sanitizer:` line, and its output and exit code are unchanged.

A heap belongs to one context. In an executable that context is the stack
that the program starts on. In a shared object it is the thread that holds
the turn on the lock of the object.

```bash
fern -target x86-64-linux -sanitize -g -o prog prog.fern && ./prog
```

The sanitizer never reuses freed memory, so it is for debugging, not for
shipping. All four checks run on the native x86-64 and arm64 targets.
Wasm has the same checks, except the second-context check: a wasm module
has one thread.

## Embedding assets

`-embed DIR` compiles every file under `DIR` into the binary. `NAME` is
a file's path relative to `DIR` with `/` separators. Like `filesystem.read` and
`filesystem.read_bytes`, each asset builtin has a text form and a bytes form:

| Builtin | Yields |
| --- | --- |
| `__fern_asset("NAME")` | the file as a `string`; a file that is not valid UTF-8 is a compile error |
| `__fern_asset_bytes("NAME")` | the file as a `u8[]` |
| `__fern_assets()` | every file as a `(name, text)` pair, sorted by name; any file that is not valid UTF-8 is a compile error |
| `__fern_assets_bytes()` | every file as a `(name, bytes)` pair, sorted by name |

```fern fragment
const PAGE: string = __fern_asset("html/index.html");
const ICON: u8[] = __fern_asset_bytes("img/favicon.png");

function main(): i32 {
    print(PAGE);
    for a in __fern_assets_bytes() {
        print(a.0);   // html/index.html, img/favicon.png, …
    }
    0
}
```

```bash
fern -embed ./assets -target x86-64-linux -o site site.fern
```

Each call becomes an ordinary literal, so reading an asset costs nothing
at run time.

## Shared libraries

`-shared` emits a position-independent `.so` whose dynamic symbol table
exports the functions named by `-export` (default `main`). It loads with
`dlopen`, or `System.loadLibrary` on Android:

```fern
pub function add(a: i32, b: i32): i32 {
    a + b
}
```

```bash
fern -target x86-64-linux -shared -export add -o libadd.so add.fern
```

`-shared` needs `-o` and an ELF target: `x86-64-linux`, `arm64-linux`,
`x86-64-android` or `arm64-android`.

A shared object can call a C function of a system library. Name the library
and the symbol with `@import` on a function with no body:

```fern
@import("liblog.so", "__android_log_write")
function log_write(prio: i32, tag: usize, msg: usize): i32;
```

The object then loads the library at load time. A C import takes up to 14
`bool`, integer or `usize` parameters and up to 8 `f32` or `f64` parameters. It
returns a `bool`, an integer, a `usize`, an `f32`, an `f64` or nothing. A parameter or
the result can also be a struct by value, as shown below. With `weak`,
as in `@import("libandroid.so", "ATrace_setCounter", weak)`, the object
loads also where the library has no such symbol. Do not call the function
there. An executable of an ELF target cannot import, because its static
image has no dynamic loader.

An `arm64-darwin` executable can import, because dyld loads it. Name a dylib
or a framework by its absolute install name:

```fern
@import("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", "CGMainDisplayID")
function main_display(): u32;
```

The executable loads each library that its imports name. A package that
declares a C import needs the `privileged` capability, because the C function
can do anything.

With `data`, the symbol is a variable of the library. The declaration takes
no parameters and returns the address of the variable:

```fern
@import("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", "kCFBooleanTrue", data)
function boolean_true(): usize;
```

To call a variadic C function, give `variadic(n)`, where `n` is the count of
the parameters before the variadic ones. Declare one import for each set of
argument types that you pass. Each declaration names the same symbol:

```fern
@import("libc.so.6", "snprintf", variadic(3))
function format_int(buf: usize, size: usize, format: usize, value: i64): i32;

@import("libc.so.6", "snprintf", variadic(3))
function format_float(buf: usize, size: usize, format: usize, value: f64): i32;
```

A variadic argument is a `bool`, an integer, a `usize`, an `f32` or an `f64`. The
call promotes an `f32` to a C `double`. On `arm64-darwin`, the Apple ABI puts each
variadic argument on the stack, so a declaration without `variadic(n)` does
not call the function correctly there.

A C function often takes the address of a struct. `@derive(ffi.CLayout)` from
[`std/ffi`](../../stdlib/ffi/) gives a struct the offsets and the size of the
same struct in C:

```fern
import "std/ffi";

@derive(ffi.CLayout)
struct Rect { left: i32, top: i32, right: i32, bottom: i32 }

function width(p: usize): i32 {
  let r = unsafe { Rect.c_load(p) };
  r.right - r.left
}
```

The derive gives `Rect.c_size()`, `Rect.c_align()`, `Rect.c_load(p)` and `r.c_store(p)`.
`Rect.c_at(p, n)` is the address of the element `n` of an array of them. For each
field `f` it also gives `Rect.c_offset_f()`, `Rect.c_load_f(p)` and
`Rect.c_store_f(p, v)`. A field is `bool`, `u8`, `i16`, `u16`, `i32`,
`u32`, `i64`, `u64`, `usize`, `f32`, `f64` or a struct that derives `ffi.CLayout`. The loads and the stores are `unsafe`.

A C import also takes and returns such a struct by value:

```fern
@derive(ffi.CLayout)
struct Size { width: f32, height: f32 }

@import("libshape.so", "shape_scale")
function shape_scale(s: Size, factor: f32): Size;
```

The call follows the C convention of the target. On x86-64, a struct of 16
bytes or less travels in registers, and a larger struct travels in memory.
On arm64, a struct of one to four floats of one type takes one vector
register for each float. Each other struct of 16 bytes or less takes integer
registers. The callee gets the address of a copy of a larger struct. The
Apple ABI of `arm64-darwin` packs the stack arguments. There, an integer or
a float argument on the stack takes its own size and alignment. An import
can have any number of parameters.

`@callback` gives C code the address of a function. Put it on a function with
no body and no parameters, and name the target:

```fern
@callback("on_size")
function on_size_entry(): usize;

function on_size(s: Size, context: usize): Size {
  Size { width: s.width, height: s.width }
}
```

`on_size_entry()` returns the address. The target takes `bool`, integer, `usize`,
`f32` and `f64` parameters, and structs by value that derive `ffi.CLayout`.
It returns one of these types or nothing. A `@norc` target takes and returns
scalars only.

`@jni("dev.fern.demo.Native", "static long add(long, int)")` on a function
binds it to a Java native method. The compiler checks each Fern type against
the width of its Java type, and exports the function under its JNI symbol.
The first parameter, the `JNIEnv*`, is a `jni.Env` of `std/jni` or a
`usize`. A struct with one `usize` field, such as a type of the Java
bindings, can stand for a reference to a Java object.
The compiler builds such a struct from the value that the JVM gives. For an
`opaque` struct of another module, such as `Context`, it calls the `unsafe`
function of that module with the name of the type in snake case and
`_from_raw`, such as `context_from_raw`. It reads a result with `raw`.
`-jni-java DIR` writes the Java class of each bound class under `DIR`.

Two functions can bind two methods of one class that have the same name and
different parameter types. The JNI symbol of each one then has the parameter
types, as the JNI specification writes them for an overloaded native method.

The class argument can be a class head:
`name[(type, ...)] [extends class] [implements interface, ...]`. The types
after the name are the parameters of the constructor, which gives each one
to the constructor of the superclass. For example,
`"dev.fern.demo.Board(android.content.Context) extends android.view.View"`.
When the superclass is an inner class, put `outer` before the first type,
which is its outer instance:
`"dev.fern.demo.Paper(outer android.service.wallpaper.WallpaperService) extends android.service.wallpaper.WallpaperService$Engine"`.

On the Android targets, each line that a program writes to stderr also goes
to logcat at priority W. An abort report goes to logcat at priority F. The
tag is `fern`, so `adb logcat -s fern` shows them.

## Agent Skill

[`skills/fern/SKILL.md`](https://github.com/JakeChampion/lang/blob/main/skills/fern/SKILL.md)
is an [Agent Skill](https://agentskills.io) for an AI model that writes Fern
programs. It gives the check, run and test loop, the differences from
TypeScript and Rust that models get wrong, and the first diagnostics with
the fix for each. Copy the `skills/fern` folder into the skills folder of
your tool. The repository compiles and runs each example of the skill in
its tests.

## Language server — `fern -lsp`

Speaks LSP over stdin/stdout. Spawn `fern -lsp` from any editor with a
generic LSP client; it is part of the `fern` binary, so there is nothing
else to install. `-target T` checks documents against that target's
capabilities, as `fern -check -target T` does.

Features:

- **Diagnostics** — parser + type-check errors, routed per-file in
  multi-module programs.
- **Hover** — types for variables, parameters, fields, methods,
  cross-module references.
- **Goto-definition** — across files in workspace mode.
- **Type definition and implementation** — from a value to its type, and
  from a trait or a method of a trait to each `impl`.
- **Call hierarchy** — the callers of a function and the functions that it
  calls.
- **Completion** — locals, params, top-level decls, variants,
  keywords. Triggered on `.` and Ctrl/Cmd-Space.
- **Signature help** — function signatures with active-parameter
  highlighting.
- **Inlay hints** — inferred types for `let x = …`.
- **Document symbols** — outline view (Cmd-Shift-O in VS Code).
- **Workspace symbols** — a declaration in any Fern file of the workspace, by
  a part of its name (Cmd-T in VS Code).
- **Document highlight** — the other places of the name at the cursor.
- **Folding** — functions, blocks, comments and imports.
- **Semantic tokens** — type-aware syntax highlighting.
- **Find references + rename** — in the document and each module that it
  imports, for method calls, struct fields, enum variants and traits too.
- **Quick fixes** — a diagnostic that carries a suggested edit offers
  it as a code action.
- **Organize imports** — sorts the imports and removes the ones that are
  there twice.
- **Format on save, or a selection** — runs the formatter via
  `textDocument/formatting` and `textDocument/rangeFormatting`.

Literate `.fern.md` documents get diagnostics on the document's own
lines, plus hover, goto-definition, references, completion and signature
help inside their code chunks.

## VS Code extension

Lives at `editors/vscode/`. Install with:

```bash
cd editors/vscode
npm ci
npm run compile
npx vsce package
code --install-extension fern-vscode-0.1.0.vsix
```

| Setting | Default | Meaning |
| --- | --- | --- |
| `fern.serverPath` | `fern` | Path to the `fern` binary; looked up on `$PATH` when unqualified. |
| `fern.serverArgs` | `["-lsp"]` | Arguments passed to the server. |
| `fern.trace.server` | `off` | Log LSP traffic: `messages` or `verbose`. |

The **Fern: Restart Server** command restarts the server, which is useful
after rebuilding `fern`.

## Neovim, Helix, Zed and Emacs

The directory [`editors`](https://github.com/JakeChampion/lang/tree/main/editors)
has a configuration for each of these editors, and its README gives the steps.
Each one starts `fern -lsp`. Colours, folds and indentation come from a
[tree-sitter](https://tree-sitter.github.io) grammar, `editors/tree-sitter-fern`,
which other editors and tools can also use.

## REPL

```bash
$ fern -repl
> let x = 7;
> x * 2
14
> function sq(n: i32): i32 { return n * n; }
> sq(x)
49
```

State persists across lines. Each line is one input: an expression
prints its value, a statement runs silently, and a function declaration
is registered for later lines. A function has to fit on one line.

## Literate programming

Fern supports Knuth-style literate programming: a `.fern.md` document
interleaves prose and code in named chunks, and the toolchain extracts
(*tangles*) the compilable source or renders (*weaves*) a cross-referenced
document.

```bash
fern -tangle -o prog.fern prog.fern.md             # extract Fern source
fern -tangle -chunk 'the main loop' prog.fern.md   # print one chunk
fern -weave -html -o prog.html prog.fern.md        # render the document
fern -doctest prog.fern.md                         # run its ```fern test examples
```

Flags go before the document, as with every other mode.

A `.fern.md` works anywhere a `.fern` file does. `fern -target
x86-64-linux -o prog prog.fern.md`, `-run`, `-check`, `-interp` and
`-fmt` all take one directly: the document is tangled in memory, and
diagnostics point at the document's own lines. A single-root `.fern.md`
can also be `import`ed as a library from ordinary `.fern` code, and a
document of `file=` blocks compiles as the modules it tangles to.

A ```` ```fern test ```` block is a runnable example: `fern -doctest`
tangles each one into its own program, compiles and runs it, and reports
TAP. An example passes when `main` returns 0.

The chunk grammar, multi-file `file=` directives, and the provenance
model are documented in [`docs/LITERATE.md`][lit]; runnable examples live
under [`examples/literate/`][ex].

[lit]: https://github.com/JakeChampion/lang/blob/main/docs/LITERATE.md
[ex]: https://github.com/JakeChampion/lang/tree/main/examples/literate
