# A census of each mode finds no leak

2026-12-21. x86-64. No code changes. This entry records a leak census of
the compiler and of the example programs at main `da2a4ac0`. It extends
`2026-11-18-a`, which measured three compiles.

## Measured

The compiler was built with `FERN_LEAKCHECK=1` and the embedded assets.
Each row below ran that compiler one time. Each census is balanced: the
frees equal the allocations, and no byte is live.

| run | allocations |
|---|---:|
| `compiler/fern_main.fern` for x86-64 (the compiler) | 410,716,893 |
| `-apk` of `examples/android/counter/app.fern` | 117,591,105 |
| `-target arm64-android -shared` of `examples/android/native/app.fern` | 8,402,506 |
| `bench/perceus/fern/run_rbtree.fern` for x86-64 | 1,231,183 |
| the same for arm64-linux | 1,228,356 |
| the same for arm64-darwin | 1,231,911 |
| the same for wasm32-wasi | 1,195,626 |
| the same with no `-o` (assembly on standard output) | 1,154,751 |
| `-check`, `-effects`, `-capabilities`, `-interp` of the same | 2,155,369, 2,373,208, 638,354, 1,897,274 |
| `-check` of a program with two type errors | 1,311,796 |
| `-check` of a program with a syntax error | 644 |
| a build of the program with two type errors | 682,927 |
| `-fmt` and `-lint` of `compiler/lint.fern` | 154,378 and 29,513 |
| `-doc`, `-tangle`, `-weave`, `-doctest` of `std/ansi.fern.md` | 4,619, 2,269, 1,909, 1,726,970 |
| `-explain E043` and `-targets` | 521 and 309 |

The compile of the compiler took 94 seconds. On 2026-11-18 it made
429,660,001 allocations.

Then the same compiler built the first source file of each of the 2,758
directories of `conformance/cases` for x86-64. 1,882 builds gave a program
and 876 gave diagnostics, which is correct for a negative fixture. Each of
the 2,758 censuses is balanced. Together they made 1,834,527,233
allocations.

The last sweep measured programs, not the compiler. The release compiler
built each program under `examples`, `bench` and `tests/probes` with
`FERN_LEAKCHECK=1`, but not the Android apps. Each program then ran with no
arguments and an empty standard input, for 20 seconds at most. 240
programs printed a census, and each census is balanced. Together they
made 78,065,279 allocations. The other 13 are
these:

- Nine do not build as an x86-64-linux executable: five Android audio
  benches, three macOS programs, and one module with no `main`.
- `examples/cli/yes.fern` and `examples/lucky_commit/lucky_commit.fern` do
  not end.
- `bench/audio/mp3_decode.fern` stops with an index fault when it gets no
  file name.

## What this does not show

- A mode that the table does not name: `-lsp`, `-repl`, `-app`, the kernel
  targets, the package commands.
- A program path that needs an argument, a file or a socket.
- The arm64 and wasm runtimes. `TestSelfHostStdTestHardenArm64` and the
  wasm census tests hold those.

No row of `conformance-leak-census.txt` is a leak of the compiler today.
Each non-zero row is the pool of the task runtime, or a program that stops
through `exit(134)`.

## To repeat

```
./scripts/fern-embed-stage build/embed
FERN_LEAKCHECK=1 bin/fern-selfhost -target x86-64-linux -embed build/embed \
  -o fern-lk compiler/fern_main.fern internal/stdlib
./fern-lk -target x86-64-linux -o out.bin FILE
FERN_LEAKCHECK=1 bin/fern -target x86-64-linux -o prog.bin FILE && ./prog.bin
```

The census line `leakcheck: allocs=... frees=... live_bytes=...` is on
standard error.
