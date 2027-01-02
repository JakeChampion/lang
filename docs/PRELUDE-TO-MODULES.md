# Prelude → modules migration

Status: [reference] the migration is complete (#1561); "`pub use` re-exports" and "How loading works now" describe module loading today.
All six phases landed. Issue #1561 removed the auto-injected prelude
and its package. Programs now declare
their `std/` + `core/` imports explicitly. The phased plan below is kept
as the historical migration record.

## Problem

The former prelude source file was auto-injected into every program at
checker time (`injectPrelude` in `internal/check/checker/checker.go`). It was
a ~6000-line grab-bag covering string / array / i32 methods, HTTP
parsers, JSON, sort, format, URL, log, TCP, allocators, and more.

The "magic prelude" approach has bitten us:

- **Discoverability is bad.** New users have no way to know what's
  available; the prelude is invisible from source. The only way to
  find a helper is grep the prelude file.
- **Coupling is opaque.** Any helper can collide with user names.
  A program that only needs `string.split` still pays the parse +
  type-check cost of HTTP, JSON, TCP.
- **Targets that don't support a helper still see it.** WASI doesn't
  have `tcp_serve` on every host, but the function is in scope
  anyway — only blowing up at codegen.
- **No namespacing.** Everything lives at the top level. `is_blank`,
  `is_empty`, `is_numeric` could come from any domain.

## Goal

Replace the magic prelude with two explicit module trees:

- `std/…` — high-level idiomatic helpers users write against
  (`std/string`, `std/array`, `std/i32`, `std/http`, `std/json`, …)
- `core/…` — low-level primitives stdlib modules are built on top
  of (`core/mem` for allocators, `core/io` for `__write_stdout`,
  `core/runtime` for the `__method_…` dispatch helpers we don't
  want users calling directly).

A `core/` module never imports a `std/` module. `TestCoreImportsNoStd`
in `internal/stdlib` enforces this rule.

Programs declare what they need:

```Fern
import "std/string";
import "std/array";

function main(): i32 {
    let xs: string[] = "a,b,c".split(",");
    return len(xs);
}
```

Built-in **types** (`Option`, `Result`, `IoError`, `Body`,
`Reader`, `Writer`, `Map`, `HttpRequest`, `HttpResponse`)
stay auto-available — they're language primitives, not
stdlib helpers. The user shouldn't need `import "core/option";`
to write `Option[i32]`. The synthetic-decl block in
`checker.go:Check()` keeps that responsibility.

## Constraints / non-goals

- **Don't break existing programs in this PR series.** The migration
  lands in phases. Phase 1–4 keep auto-injection on for backwards
  compat; phase 5 flips the switch.
- **Don't redesign the import syntax.** `import "path";` stays as
  is. `std/…` and `core/…` are resolved via a new prefix-aware
  resolver in modload, not a new language feature.
- **No package manager.** `std` / `core` are baked into the
  compiler binary via `//go:embed`. Third-party modules stay
  relative-path-only for now.

## Phased plan

### Phase 1 — modload `std/` + `core/` prefix resolution

Goal: `import "std/empty";` resolves to an embedded test module.
No behaviour change for existing programs.

Tasks:

1. New `internal/stdlib/` package:
   - `internal/stdlib/stdlib.go` exposes an embedded FS containing
     `std/*.fern` and `core/*.fern` (`//go:embed std core`).
   - Exported `Resolve(importPath string) ([]byte, ok bool)` —
     returns the source for `std/foo` / `core/bar` paths, or
     `(nil, false)` for paths that don't match the embedded set.
2. Wire into `internal/pkg/modload/modload.go`:
   - In `resolveImportPath`, detect a `std/` or `core/` prefix
     and route through `stdlib.Resolve` instead of `filepath.Join`.
   - Loader needs to accept embedded source bytes (not just file
     paths). Refactor `Load` so the per-module read step can come
     from either disk or the embedded FS.
3. Test fixture: `internal/stdlib/std/_test_empty.fern` with one
   trivial function; `modload_test.go` adds a case proving the
   `std/_test_empty` resolve path works end-to-end.

### Phase 2 — Auto-discover `Array.X` registrations

Retired by #12699: std/array's methods are receiver functions, and nothing is
discovered from a name.

Goal: stop hardcoding `c.info.Methods["Array.X"] = "__method_Array_X"`
in `checker.go`. Discover the mapping from the function-name
convention so modules can ship Array methods without checker
edits.

Tasks:

1. After parser/modload but before method-dispatch resolution,
   scan `prog.Funcs` for names matching `__method_Array_<name>`.
   For each, register `Array.<name>` → that function.
2. Delete the explicit `c.info.Methods["Array.X"] = …` lines in
   `checker.go`. Verify the test suite still passes (the
   registrations were idempotent; auto-discovery should produce
   identical results).

### Phase 3 — Carve out `std/i32`

Goal: prove the migration shape works on the smallest receiver
group. Existing programs keep working because the prelude
re-exports.

Tasks:

1. Create `internal/stdlib/std/i32.fern.md`. Move every
   `function (n: i32) X(): Y { ... }` from `prelude.fern` into
   this file. Roughly 40-50 helpers (abs, clamp, gcd, lcm,
   is_prime, factorial, etc.).
2. In `prelude.fern`, add `import "std/i32";` at the top.
   Prelude re-export keeps existing code (`let k: i32 = (5).abs();`)
   working unchanged.
3. Run the full e2e suite. Any failures mean cross-module
   method resolution is broken — fix in this PR before
   moving on.
4. Add an end-to-end test for a program that
   `import "std/i32";` directly and calls `.abs()` etc. (Skips
   the auto-prelude path; proves the module works standalone.)

### Phase 4 — Carve out remaining modules

Repeat the Phase 3 pattern, one PR per module:

- `std/string` — receiver methods on string (largest group, ~120
  funcs). Split into sub-modules if it gets unwieldy:
  `std/string/case` (capitalize / title_case / to_upper /
  to_lower), `std/string/parse` (parse_int / parse_bool /
  parse_int_radix), `std/string/format` (pad_start / pad_end /
  truncate / ellipsis). Decide on first split-or-not at PR time.
- `std/array` — Array.X methods + free `sort_*` functions.
- `std/option` — Option helper functions (unwrap_or, map, etc.).
  Type stays in checker.
- `std/result` — same for Result.
- `std/http` — request / response builders, header parsing,
  serialization.
- `std/json` — encode / parse.
- `std/url` — url.parse, query_parse, url.encode / decode.
- `std/format` — `format(template, args)`, `format_bytes`.
- `std/math` — pow, sqrt_floor, etc. (overlap with std/i32;
  decide on boundary: math = generic, i32 = receiver methods).
- `std/log` — log.info / warn / error.
- `core/mem` — `__alloc_u8`, `string_from_bytes`, `__memcpy`.
- `core/io` — `__write_stdout`, `read_chunk`, `read_all_stdin`.
- `core/net` — `tcp_serve` and the WASI socket plumbing.

After every PR: the prelude still works (it just re-exports
more modules), e2e suite still passes.

### Phase 5 — Remove auto-injection

Goal: programs declare imports explicitly. The prelude file
becomes empty (or is deleted entirely).

Tasks:

1. Convert every e2e test program from "implicit prelude" to
   "explicit imports". One PR per logical group of tests so
   review stays sane. Each test program prepends the imports
   it needs:
   ```Fern
   import "std/i32";
   import "std/array";
   ```
2. Update every example program in `examples/` similarly.
3. Delete `injectPrelude` from `checker.go`. Delete
   the former prelude package. Keep the synthetic-type injection
   block (Option / Result / etc.) — those stay built-in.
4. Add a checker test confirming a program that doesn't
   import `std/string` gets a clean type error on
   `"x".split(",")` rather than silently working.

### Phase 6 — Documentation + onboarding

- `docs/STDLIB.md` explains library conventions. The
  [generated reference](https://fern-lang.netlify.app/stdlib/) lists modules and public APIs.
- `docs/LANGUAGE-DIRECTION.md`: replace the "Phase B prelude"
  section with the new module strategy.
- `CLAUDE.md`: drop the prelude.fern reference; point at the
  module tree.

## Open questions (decide as we land each phase)

1. **Where do `Map[K,V]` methods live?** Map is a built-in type
   but its `set/get_or/has/delete/iter/len/keys/values` methods
   are large. Probably `std/map` (built-in type, stdlib methods).
2. **`std/string` cardinality.** ~120 helpers in one module
   makes for slow parse and an overwhelming "what does this
   module export" surface. Split or not?
3. **`std::name` vs `std/name` for stdlib references.** Current
   import syntax is `import "path";` with `/`-separated paths.
   `::` would mean a syntax change. Defer to a later PR if
   we want it.
4. **What goes in `core/`?** Working rule: anything a normal
   user shouldn't reach for (allocators, raw memcpy, dispatch
   helpers). If `__alloc_u8` shows up in user code it's
   probably wrong.

## Tracking

- [x] Phase 1 — modload `std/` resolver
- [x] Phase 2 — auto-discover Array.X
- [x] Phase 3 — `std/i32` proof-of-shape (single method, then bulk).
      Receiver-method dispatch became module-scoped; the checker
      now consults each call site's import closure (see
      `MethodSources` in `internal/check/checker/checker.go`).
- [x] Phase 4 — remaining modules carved out. The phase recorded this layout.
      The [generated reference](https://fern-lang.netlify.app/stdlib/) shows the current modules:
      - `std/` (20): `i32`, `i64`, `u32`, `u64`, `string`, `array`,
        `log`, `sort`, `csv`, `format`, `http`, `io`, `path`,
        `base64`, `hex`, `url`, `json`, `math`, `float`, `tcp`.
      - `core/` (3): `int`, `map`, `no_prelude`.
      - The former prelude source file became a bare import
        block — every helper / receiver method / runtime
        function lives in a module.
- [x] Phase 5 — drop auto-injection. **Done** — `injectPrelude`
      and the prelude package are gone (#1561).
      programs declare their `std/` + `core/` imports
      explicitly. Foundation that landed first:
      `import "core/no_prelude";` was the opt-out sentinel (#498, later retired). `modload.LoadStdlibFlat` /
      `LoadStdlibFlatSkipping` (both deleted since) routed the auto-prelude through
      modload's rewriter in flat-namespace mode — qualified
      imports inside stdlib bodies (`int.foo(...)`) rewrite
      to bare-named decls on the auto-prelude path AND to
      mangled `int__foo` decls on the no-prelude path
      depending on which copy of the target module survives.
      Stdlib-to-stdlib import cycles are now allowed
      (`std/i32` ↔ `std/string`); the back-edge's `imports`
      pointer is patched up in a second pass once both
      modules are in `loaded` (#510). The checker's
      `methodVisibleHere` treats any cross-stdlib method
      call as universally visible (#509), so stdlib bodies
      don't need to enumerate every method-source import
      under no-prelude — only the explicit `import`
      declarations matter for which modules `modload`
      loads. Every stdlib module's cross-module
      free-function calls are qualified (#505 → #508) and
      every stdlib module that dispatches methods from
      another stdlib module now declares the corresponding
      `import` (#511 → #513). modload exempts the Map
      runtime helpers (`map_new_impl`, `__map_*_impl`,
      `__mapiter_*_impl`) from prefix mangling so codegen's
      hardcoded rewrites resolve cleanly under both load
      paths (#520). End-to-end coverage on arm64 / x86-64 /
      wasm32 lands as the `Test*NoPreludeStdlibImports`
      suites (#514 / #515). Every `examples/*.fern` and
      `examples/wasm/*.fern` program migrated to declare
      explicit imports (#517 / #518 / #519 / #520 / #521 /
      #522). The internal/testing/e2e test programs were then migrated
      the same way (add `import "core/no_prelude";` + one
      `import "std/X";` per module touched; free-function calls
      qualified to `module.fn`, bare receiver methods unchanged)
      across batches #1547 / #1549 / #1550 / #1551 / #1554 /
      #1555, and the switch was flipped in #1561. The flip also
      surfaced and fixed: a modload type-mangling gap (tuple /
      slice / generic-arg positions didn't get the `<mod>__`
      prefix); three stdlib modules missing dependency imports
      the prelude had masked (`std/time` → `std/string`,
      `std/test` → `std/f64`, `std/fuzz` → `std/test` +
      qualified `math.random_int`); and the in-memory compile
      paths (stdin / REPL / playground / the wasm bundle) which
      now load through the new `modload.LoadSource`. A checker
      test pins that an unimported `.split` is a clean type
      error rather than silently resolving.
- [x] Phase 6 — docs (`docs/STDLIB.md`).

## `pub use` re-exports

With explicit imports, a library that wants to present a curated public
surface — or a project that wants a small facade/prelude module — can
**re-export** symbols from other modules with `pub use`:

```fern
// facade.fern — a curated public API assembled from focused modules
pub use "./helpers".{add5, clamp};
pub use "core/int".{int_to_string};
```

A consumer then imports the facade and uses the re-exported names through
the facade's qualifier; they resolve to the *original* module's
definition (no copy is made):

```fern
import "./facade";
function main(): i32 { return facade.add5(10); }   // → helpers__add5(10)
```

Semantics:

- Only **public** symbols can be re-exported (re-exporting a private name
  errors: `module "helpers" does not export "secret"`).
- A re-exported name becomes part of the re-exporting module's public
  surface, so it can be re-exported again (transitive chains resolve to
  the ultimate original).
- This is the intended fix for the stdlib's `__`-helper leak: a module can
  keep its internals out of its public qualifier and re-export only the
  curated names. `pub(package)` shares internal declarations within the tree
  governed by the nearest `fern.toml`, or within one directory without a manifest.
  The standard library is one package. See [pub(package)](PUB-PACKAGE.md).

**Types and traits** re-export the same way — a re-exported `struct` /
`enum` / `trait` resolves through the facade in every type position
(annotation, struct literal, `match` on a re-exported enum, `impl`, and
`dyn facade.Trait`):

```fern
// facade.fern
pub use "./shapes".{Point, Shape, Area};
// consumer
import "./facade";
function dynArea(a: dyn facade.Area): i32 { return a.area(); }   // → shapes__Area
let p: facade.Point = facade.Point { x: 6, y: 7 };               // → shapes__Point
```

A re-exported enum brings its variants. When `shapes.Shape` has a variant
`Circle(i32)`, `facade.Circle(3)` constructs it and `facade.Circle(r) => ...`
matches it, also through a facade of the facade.

Implementation (`internal/pkg/modload/modload.go`): `pub use` targets are
loaded like imports; after mangle prefixes are assigned,
`resolveReexports` builds two per-module tables — `reexports` (values:
function / const) and `reexportTypes` (types: struct / enum / trait), each
name → original mangled name — and adds the names to the module's public
set. The rewriter resolves a consumer's `facade.name` to the original flat
name: the value path through `rewriteExpr`, the type path through
`rewriteStructNameAt` / `rewriteTraitNameAt` (the latter also covers
`dyn facade.Trait`). Parsed by `parsePubUse` into `ast.PubUse`.

**Self-host parity** (#3136 part 2): the self-hosted compiler resolves
`pub use` too. `compiler/parser.fern` parses `pub use
"path".{names…};` into a re-export `Import` (`is_reexport` + the
`reexport_names`), so the on-disk module loaders (`modloader.fern`,
`fern.fern`) pull the target module into the graph like any import.
`compiler/flatten.fern`'s `build_reexports` then walks every
imported module's `pub use` directives into a parallel-array re-export
table (`facade__name` → `origin__name`), threaded through `RewriteCtx`;
`lookup_reexport` redirects a consumer's `facade.name` at the same two
points the native rewriter does — qualified value refs in `rewrite_expr`
and qualified type refs in `rewrite_type_name` (chained re-exports are
followed to the end). Covered end-to-end by the self-host IR e2e gates
`TestSelfHostPubUseModloadX86_64` (x86-64) and
`TestWasmSelfHostPubUseReexport` (wasm), mirroring the native
`internal/testing/e2e/pub_use_test.go`.

## How loading works now (post-Phase 5 summary)

There is no prelude injector anymore. No stdlib module is visible to a program
until the program imports it. The builtins are still visible with no import:
the output functions (`print`, `write`, `eprint` and `putchar`), `exit`, the
pure functions of `compiler/builtinsigs.fern`, the reserved struct names in `is_reserved_struct_name`
(`compiler/parser.fern`), and the `__` intrinsics.

A builtin that `stdlib_only_wrapper` (`compiler/checker.fern`) names is the
exception: the entropy builtins and the clock builtins (`now_ns`,
`now_unix_ms`, `monotonic_ns`, `clock_resolution`, `clock_set`, `sleep_ms`,
`sleep_ns`), the `signal_*` builtins, the local-socket builtins (`unix_listen`,
`unix_connect`, `vsock_connect`), the `udp_*` builtins, the `tcp_*` builtins,
the user and group
builtins (`getuid`, `setuid`, `getgroups` and more), the terminal builtins
(`isatty`, `window_size`, `termios_get`, `pty_open` and more), the system
builtins (`hostname`, `uname_field`, `cpu_count`, `prctl_query`, `sysctl`), the
directory builtins (`getcwd`, `chdir`, `chroot`), the file mode builtins
(`umask`, `chmod`, `chmod_at`, `chown_at`, `access`), the extended attribute
builtins (`getxattr`, `setxattr` and their forms), the file system builtins
(`statfs`, `mounts`, `sync`, `rename_noreplace`, `rename_exchange`, `mknod`,
`create_dir`, `create_dir_all`, `remove_dir`, `rename`, `stat`, `lstat`,
`temp_dir`, `remove_file`, `remove_dir_all`, `read_dir` and its other forms,
`create_link`, `create_symlink`, `read_link`, `read_link_bytes`, `clone_file`,
`truncate`, `write_file_exec`, `map_file_unchecked`, `open_dir`,
`read_file`, `read_file_bytes`, `write_file`, `write_file_bytes`,
`open_reader`, `open_writer`, `open_appender`, `open_exclusive`,
`open_reader_with`, `open_writer_with`), the
secret page builtins (`secret_map`, `secret_lock`, `secret_unmap`), the
file times builtin
(`set_file_times`), the configuration builtin (`config_get`), the kernel TLS
builtin (`tcp_ktls`), the standard stream builtins (`stdin`, `stdout`,
`stderr`), the builtins that wait for a source (`poll`, `timer_fd`,
`tcp_pollable`, `wasm_poll`, `wasm_block`, `wasm_timer_pollable`,
`wasm_pollable_drop`, `reactor_new`, `reactor_ctl`, `reactor_wait`), the io_uring
builtins (`ring_new`, `ring_ctl`, `ring_wait`, `ring_recv`, `ring_send_zc`), and
the process builtins (`args`, `env`, `process_alive`,
`set_process_group`, `priority`, `set_priority`, `rlimit_nofile`,
`disable_core_dumps`, `reader_from_fd`, `set_args`, `pipe`, `subprocess`, `environ`,
`proc_fork`, `proc_exec_as`, and the `proc_waitpid` and
`proc_wait_any` forms). A program that calls one gets E097, which names the stdlib function to call. #14400 moves the other
effectful builtins behind modules the same way. Then `import` is the only way to reach the host.

`modload` loads each imported `std/` / `core/` module (and its transitive
imports), mangles non-entry decls to `<mod>__name`, and rewrites qualified call
sites. `ast.Program.LoadedStdlibPaths` records what was loaded, so a module
pulled in twice (directly + transitively) dedupes rather than redeclaring its
methods.

**`core/map`'s runtime helpers are the other exception.** `map_new_impl`,
`__map_*` and `__mapiter_*` keep their bare names in the bundle under BOTH
compilers — `modload.isRuntimeHelperName` and `flatten.is_runtime_helper_name`
— because the Map surface is declared as concrete `_impl` functions (the
language has no generic method on a generic struct) and every backend routes
`map_new` / `__method_Map_get` onto them through one alias table,
`ir.CodegenAliases`, which can only name a function one way. The self-host
mangled them to `map____map_*` until #9608, which is why it could not reach
`core/map` at all. The two predicates are pinned against each other by
`internal/pkg/modload`'s parity test; native exempts `__method_*` as well and the
self-host deliberately does not, which that test states.

A qualified reference to one (`map.__map_pow2_ceil`) resolves under NEITHER
compiler: both mangle a qualified reference without consulting the exemption,
so the name they build does not exist. A runtime helper is reached by its bare
name or not at all.

**Enum variant names are the exception to the mangling**, and the checker
scopes them instead. `enum Kind { Text }` keeps a bare `Text` in the merged
program, so the checker resolves a bare variant reference only among the enums
the referring module can name — `ModuleImports` (the import closure, `pub use`
targets included) is the test, applied by `visibleVariants` in
`internal/check/checker/checker.go`. Two such enums make the reference ambiguous
(E036) and it must be qualified; an enum in a module outside that closure is
not a candidate at all. A destination type that names one of the enums selects
it. With no destination type, an enum that the referring module declares comes
before the enums of the modules that it reaches (`nearestVariants`), so a new
import in a library cannot make a bare variant of a program ambiguous. Two enums
of the referring module stay ambiguous. Built-in enums carry no `SourceModule` and count
everywhere. Without this a `Kind { Text }` anywhere in the program made every
module's bare `Text` ambiguous, including stdlib source the author cannot edit
(#6951).

The self-host compiler mangles variant names like everything else, so it
carries the closure instead: `flatten` stamps each imported enum with the
modules whose closure reaches it (`EnumDecl.visible_from`), and the checker
counts a bare reference's candidates from the module of the function it is in
(#12467).

**Two modules can declare the same inherent method on one type** (#13866).
A call resolves to the nearest module that declares the method and that the
caller sees:

1. The caller's own module.
2. A direct import of the caller.
3. The rest of the caller's import closure.

Two declarations at the same distance make the call ambiguous (E074). The
caller's own method or a directly imported method takes precedence over a
stdlib method that the caller reaches only transitively. Thus a new stdlib
method does not break a user program that declares the same name. One module
that declares a method twice on one type is still E006. A second declaration of
`iter` on `Map` is also E006 in any module, because `for` loops over a map use it.

- The Go checker gives each later module's declaration a numbered mangled name
  (`InherentMethods`). `visibleInherent` selects one of them at the call.
- The self-host compiler renames each later declaration to `<module>.<name>` in
  `flatten.disambiguate_methods`. The checker selects one with
  `nearest_inherent`. `annotate` writes the selected name into the call, and
  the later passes find the declaration by that exact name.

The qualified spelling depends on where the enum lives. An enum of the
referring module and a built-in enum are qualified by the enum (`Kind.Text`,
`IoError.Other(p, m, n)`). An imported module's enum is qualified by the MODULE
(`net.Other(3)`, `net.Interrupted`, and `net.Other(n) =>` in a pattern, nested
or not), the same form the union alternatives already took: `mod.Variant`
resolves in modload (`qualifiedVariant`) to the variant with the mangled enum
as its `EnumName`, and in a pattern to the module path the checker verifies
against the enum's `SourceModule`. The enum name itself is not a qualifier a
consumer can write (`net.NetError.Other` is refused), because a `mod.Type`
reference is a type, not a namespace. A public function of the same name wins
over the variant, as it does for a bare name. The self-host reaches the same
spellings through its mangled variant names (`net.Other` mangles to
`net__Other`, which is the variant's bundled name), so the compiler and the
oracle both accept them (#10430).

The self-host bundler (`compiler/flatten.fern`) does mangle an
imported module's variants (`Full` → `g3__Full`) and rewrites bare references to
them, so only the ENTRY's variants stay bare. It rewrites a bare reference only
to a variant of a module in the referring module's import closure
(`flatten.variant_scope`), the same closure the Go checker tests, so a module
that reaches an enum through another module's function may match on its variants
bare while one the program loads for an unrelated module's sake (std/net's
`Other` beside IoError's) does not capture the name. Its checker therefore needs one
rule rather than the closure: an import cannot name the entry, so a function an
import declares (`FuncDecl.module` non-empty) reads a variant index without the
entry's enums and union aliases (`UnionTable.lib_head`). Without it a program's
`enum Reply { Ok, … }` captured `return Ok(v)` inside `std/json` (#10120).

That dedupe also closed an older bug: an explicit `import "std/foo";` of a
module that transitively imports another (e.g. `std/json` → `core/int`) sent
bare-name method dispatch (`(n).to_string()`) through the mangled
`int__int_to_string` name and crashed the interpreter with "cast from
interp.Array to i32 not supported". It is fixed and guarded by
`TestInterpScriptInteropIntToStringViaMangling`
(`internal/testing/e2e/interp_script_test.go`), which exercises the explicit-import,
transitive-import, and qualified-call shapes. Extend it if you touch the
mangling / alias path.

In-memory source (stdin, REPL, the wasm playground bundle) loads through
`modload.LoadSource`, not bare `parser.Parse`, so those paths resolve stdlib
imports the same way the file-based driver does.
