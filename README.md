# Fern

Fern is a small, statically typed, general-purpose language that compiles to
a static native binary or to WebAssembly from the same source. It has no
runtime to boot and no garbage collector: memory is reference counted, with
the counting largely elided at compile time. A hello-world binary is a few
kilobytes and startup is the kernel's `exec` followed by your `main`.

The compiler is a single binary. It parses, type-checks, optimises,
assembles, and links in-process, so building a program needs nothing on
`PATH` but `fern` itself. The same binary formats, lints, type-checks,
interprets, resolves packages, and reports what capabilities a package
reaches.

**Documentation:** <https://fern-lang.netlify.app/>
([tutorial](https://fern-lang.netlify.app/tutorial/install/) ·
[reference](https://fern-lang.netlify.app/reference/syntax/) ·
[standard library](https://fern-lang.netlify.app/stdlib/) ·
[playground](https://fern-lang.netlify.app/playground/) ·
[why Fern](https://fern-lang.netlify.app/why/))

## A taste

```fern
import "std/string";
import "std/number_parse";

enum Shape { Circle(i32), Rect(i32, i32) }

function (s: Shape) area(): i32 {
  match s {
    Circle(r) => { return 3 * r * r; },
    Rect(w, h) => { return w * h; },
  }
}

// `?` unwraps Ok and returns a typed Err early.
function parse_pair(a: string, b: string): Result[i32, number_parse.ParseNumberError] {
  let w: i32 = a.parse[i32]()?;
  let h: i32 = b.parse[i32]()?;
  Ok(Rect(w, h).area())
}

function main(): i32 {
  let shapes: Shape[] = [Circle(2), Rect(3, 4)];
  let total: i32 = 0;
  for s in shapes {
    total = total + s.area();
  }
  print(total.to_string());               // 24
  match parse_pair("6", "7") {
    Ok(n) => { print(n.to_string()); }, // 42
    Err(_) => { print("bad input"); },
  }
  0
}
```

The language has sum types with exhaustive `match`, generics, and traits
with static dispatch. Any type can have methods, primitives included. It
also has closures, `Option` / `Result` with `?`, `defer` / `errdefer`,
saturating and checked integer operators, and modules with `pub`
visibility. There are no exceptions and no null. The [language reference](https://fern-lang.netlify.app/reference/syntax/)
has the full surface.

## Install

```sh
# Prebuilt binary from the rolling nightly release
#   https://github.com/JakeChampion/lang/releases/tag/nightly
#   fern-linux-x86_64.tar.gz / fern-linux-arm64.tar.gz / fern-darwin-arm64.tar.gz

# Or from a checkout, with no Go toolchain
make build        # -> bin/fern
```

`fern -version` prints the commit a binary was built from.

## Build and run

```sh
fern -o hello examples/hello.fern                          # the machine that runs fern
fern -target arm64-linux -o hello examples/hello.fern      # ARM64 Linux
fern -target arm64-darwin -o hello examples/hello.fern     # Apple Silicon macOS
fern -target x86-64-linux -o hello examples/hello.fern     # x86-64 Linux
fern -target wasm32-wasi -o hello.wasm examples/hello.fern # WASI component
wasmtime run hello.wasm

fern -interp examples/hello.fern     # run through the interpreter, no binary
fern -check examples/hello.fern      # type-check only
fern -fmt -w examples/hello.fern     # format in place (-d for a diff)
fern -lint examples/                 # lint a tree (fern -lint-rules lists the rules)
fern -repl                           # interactive session
```

`fern` is the self-hosted compiler, one binary with the standard library
inside it. It assembles, links and (for Darwin) code-signs in-process with no
external toolchain. With no `-target`, it builds for the machine that runs it.
`fern -targets` lists every target with the capabilities that its host
gives. `fern -explain E030` explains an error code, and `fern -h` lists
every flag.

Diagnostics include source context, related locations and applicable fixes.
Use `fern -q -check FILE.fern` or `FERN_DIAG_FORMAT=terse` for one plain line per
diagnostic, without source context, notes, fixes or colour.

### Targets

| Target | Output | Baseline |
| --- | --- | --- |
| `arm64-linux` | static ELF | ARMv8.2-A with the crypto extensions |
| `arm64-android` | static position-independent ELF | as `arm64-linux` |
| `x86-64-android` | static position-independent ELF | as `x86-64-linux` |
| `arm64-darwin` | Mach-O that links only libSystem, signed | Apple Silicon, latest macOS |
| `x86-64-linux` | static ELF | x86-64-v3 with AES-NI and the SHA extensions (Intel Ice Lake, AMD Zen) |
| `wasm32-wasi` | WASI Preview 2 component | `wasmtime run` |
| `wasm32-wasi-http` | `wasi:http/incoming-handler` component | `wasmtime serve` |
| `arm64-freestanding`, `x86-64-freestanding` | assembly for an embedder, entered through `-export` | no host capabilities |
| `arm64-kernel`, `x86-64-kernel` | ELF kernel image, loaded at `-ram BASE` | no host, no syscalls |

The CPU baselines are deliberate: a binary is static with no runtime
dispatch, so a selected instruction is a hard requirement. The
register-allocating SSA emitter is the default and only emitter on every native
target. `-backend flat` is refused there. Per-backend support and known gaps:
`docs/BACKEND-PARITY.md`.

The [ULC2 audio codec example](examples/ulc/README.md) includes a pure Fern
decoder, a compatible encoder, and WAV tools.

## More than a compiler

- **Packages.** A `fern.toml` manifest declares `path`, hash-addressed `url`,
  and workspace dependencies. `fern -add`, `-fetch`, `-resolve` (Minimum
  Version Selection into `fern.lock`), and `-vendor` manage them. Only
  `-fetch`, `-add url:` and `-resolve` download packages. A build never
  does. `docs/PACKAGES.md`.
- **Capabilities.** A manifest can grant a dependency `net`, `fs`, `env`,
  `subprocess`, `time`, or `random`. A use outside the grant is a compile
  error. `fern -capabilities` reports what each package uses and
  `fern -effects` does the same per function. `docs/PACKAGE-CAPABILITIES-BRIEF.md`.
- **Testing.** `std/test` is a TAP-13 runner written in Fern. The suites
  are in `tests/stdlib/`. `fern -cover` instruments a build for line and branch
  coverage and `fern -cover-report -lcov` writes an lcov tracefile.
- **Debugging.** `fern -sanitize` catches double frees and use-after-free, and
  prints a leak census at exit. `-g` emits a symbol table. A fatal abort prints
  a backtrace with names and lines by default. `docs/SANITIZER.md`.
- **Audio.** Native MP3, AAC-LC, Vorbis, ALAC, FLAC, and WavPack decode.
  Integer PCM WAVE and QOA have encoders and decoders.
  Opus supports SILK, hybrid, CELT, and Ogg file playback.
  Several readers reuse PCM buffers and provide exact frame seeks.
  See [audio codecs](docs/AUDIO-CODECS.md).
- **Video.** Native lossless QTRLE packet encode/decode, IVF packet reads, and
  AVC/HEVC packet conversion. The Android MediaCodec adapter provides surface
  decode for device-supported formats. See [video codecs](docs/VIDEO-CODECS.md).
- **Profiling.** On Linux, `FERN_PROFILE=cpu` and `FERN_PROFILE=alloc` include
  self-contained CPU or allocation sampling in native builds, with collapsed
  stacks at exit. The `cpu-pprof` and `alloc-pprof` modes write pprof files.
  See [profiling](docs/PROFILING.md).
- **Literate programming.** A `.fern.md` file is a Markdown document whose
  named code chunks tangle into a program. It works anywhere a `.fern` file
  does, in `-target` compiles and in imports. `fern -weave -html` turns it
  back into a cross-referenced page, and `-doctest` runs its example blocks.
  `docs/LITERATE.md`.
- **Embedding and sharing.** `-embed DIR` compiles assets into the binary.
  `-shared -export` emits a `.so` loadable with `dlopen` or Android's
  `System.loadLibrary`. `docs/EMBED.md`.
- **Editor support.** `fern -lsp`, a language server, with configurations for VS Code,
  Neovim, Helix, Zed and Emacs in `editors/`.
- **Async.** Colourless concurrency through `std/async`: tasks that park,
  and `gather`, `race` and `with_deadline` over `Future[T]`, with real
  overlapping socket I/O on every compiled target. `docs/ASYNC.md`.

## The compiler

The compiler is written in Fern and lives under `compiler/`. It compiles
itself to a byte-identical fixpoint (`make distcheck`) and builds every
program in `coreutils/`. `compiler/fern_main.fern` is the shipped `fern`.
`compiler/fern.fern` is the same command line without the embedded stdlib,
which the test suites drive. `make build` gets there from a checkout with no
Go installed: a pinned earlier release compiles the compiler
(`make bootstrap`, `docs/BOOTSTRAP.md`), which then builds `bin/fern`.

The Go code under `internal/` is the oracle, not a second compiler: a
parser, type checker and interpreter that the differential tests run every
program against, built as `bin/fern-oracle` (`cmd/fern`). It has had no
backends since 2026-10-05 (`docs/NATIVE-RETIREMENT.md`), and it learns a
language feature only after `compiler/` has it, so the differentials can
check it.

The `coreutils/` tree is GNU coreutils reimplemented in Fern, held to
byte-for-byte output parity with GNU and benchmarked against GNU and the
Rust uutils. It is the standing conformance and performance check: a
divergence has the same standing as a miscompile. `docs/COREUTILS.md`.

## How the compiler works

```
source → lexer → parser → type checker → monomorphisation → closure conversion
       → IR lowering → IR optimisation → refcount insertion and elision
       → backend (arm64 / x86-64 / wasm) → in-process assembler + linker
```

The IR is a stack-machine bytecode with structured control flow that every
backend consumes, so optimisation passes live in one place: inlining,
tail-call elimination, constant propagation and folding, strength
reduction, dead-code elimination, and fusion of `std/array` combinator
chains into single loops. Reference counting follows the Perceus approach. The compiler places the
increments and decrements, and a borrowed parameter has none. When the last
reference to an allocation goes, the compiler can use that allocation again
in place for a new one of the same shape.

```
compiler/             the compiler, written in Fern (fern_main.fern is `fern`; drivers/ holds its test drivers)
cmd/fern/             the Go oracle's CLI
internal/syntax/      the Go oracle's lexer, parser, AST, printer and diagnostics
internal/check/       its type checker and the rules it runs
internal/oracle/      its interpreter and REPL, and the passes from a checked program to them
internal/pkg/         module loading, manifests, the package store and capabilities
internal/tools/       literate tools, the launcher and the source gates
internal/tables/      generated tables: assembler vocabularies, errno text, libm data
internal/testing/     the end-to-end suites (e2e, e2ecompiler) and test support
internal/wasm/        WebAssembly and component-model encoders
internal/stdlib/      the standard library, written in Fern
examples/             example programs
tests/                Fern-side tests: stdlib/ (std/test suites), probes/ (leak probes), proposals/ (defect repros)
conformance/          the conformance corpus
bench/                benchmark programs
coreutils/            GNU coreutils in Fern
bootstrap/            the pinned stage0 and `make bootstrap`
scripts/              repo tooling: CI gates, generators, benchmarks
spec/ docs/           the language spec and design notes
site/ web/ editors/   documentation site, the browser playground (the compiler built for WASI), editor support
```

## Developing

`mise.toml` pins the tool versions, and `eval "$(scripts/toolchain-env)"`
installs them.

```sh
make build        # bin/fern, through make bootstrap: no Go needed
make bin/fern-oracle  # go build -> the Go oracle
make test         # go test ./...
make examples     # compile examples/*.fern and examples/tests/*.fern for this host
```

The end-to-end suites in `internal/testing/e2e`, `internal/testing/e2ecompiler`, and the
differential tests run programs under qemu-aarch64, natively on x86-64 and
Apple Silicon, and under wasmtime. A missing runtime makes a test skip, and
a skip is a missing dependency rather than a pass. `docs/TEST-GATES.md` tells
which suite proves what, and which suites look authoritative but are not.
`docs/LOCAL-DEV-LOOP.md` has the timings and memory budgets. Design notes,
decisions, and plans live in `docs/`.
