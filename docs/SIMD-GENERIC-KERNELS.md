# SIMD generic kernels: `Lanes`, `Dual`, `DoubleDouble` and the lane types

Status: [plan] — accepted 2026-10-21. Slices land in order; each one's
state is in §7. This document revises `ATLAS-PLATFORM-PLAN.md` §1.2 (the case
against a portable vector type) in §4, and records two language decisions
taken for it: associated constants ship now (§3.1); const generics follow the
lane type as their own project (§3.2).

## 1. What this buys

One numeric kernel, written once against a small trait, that the compiler
turns into:

- scalar code on `f64` and `f32`;
- two-lane or four-lane SIMD on `f64x2` / `f32x4`, which every target
  guarantees (NEON, AVX2's lower half, wasm `v128`);
- its own first derivative, by calling it on `Dual[T]` instead of `T`
  (forward-mode automatic differentiation);
- a result carrying about 106 bits of precision, by calling it on
  `DoubleDouble[T]` (compensated arithmetic).

The prior art is Thermite (Rust): a `SimdElement`-style trait hierarchy, a
`Dual` type, a double-double type, and a vectorised special-function library,
all generic over one trait. Two of its mechanisms do not transfer and are
deliberately not copied:

- **Runtime instruction-set dispatch.** Thermite picks SSE2 / AVX2 / NEON at
  run time. Fern's targets declare their baselines (`CLAUDE.md` ▸ Targets):
  AVX2 on x86-64, Advanced SIMD on arm64, `v128` on wasm, with no cpuid check
  anywhere. A lane type here is selected at compile time by the target, and
  runtime dispatch stays off the table.
- **`Vec<const N: usize, T>`.** Fern has no const generics. The lane count is
  carried by concrete types behind one trait, with an associated constant
  naming it (§3).

## 2. What already exists

| Need | State |
| --- | --- |
| Nominal traits, `impl Trait for Type`, monomorphised bounded generics | shipped (`TRAITS.md`) |
| Parametric impls with bounds (`impl[I: Iterator[T], T] Iterator[T] for Filtered[I, T]`) | shipped (`core/iter.fern`) |
| Associated types, supertraits | shipped (`ASSOCIATED-TYPES.md`) |
| Operator overloading on structs: `+ - * / %` and unary `-` desugar to `add` / `sub` / `mul` / `div` / `rem` / `neg` by name | shipped (#2706) |
| `Add` / `Sub` / `Mul` / `Div` / `Neg` / `Zero` / `One` and the `Num` supertrait, implemented for every built-in number | shipped (`core/ops`) |
| `exp`, `log`, `sin`, `cos`, `tan`, `atan2`, `expm1`, `log1p`, `cbrt`, `pow`, … on `f64` in pure Fern, bit-identical on every backend | shipped (`std/f64`), concrete in `f64` |
| SIMD in the compiler | fused whole-loop kernels only: `__memchr`, `__count_byte`, `__ascii_run`, `__inner_mul_add_f64`, … (`ATLAS-PLATFORM-PLAN.md` §3) |
| A SIMD value type | none |
| Associated constants on traits | none before this plan |
| Const generics | none |

So the trait layer, the operator layer and the scalar math are in place, and
the library half of the plan (§5) needs no compiler change beyond §3.1. The
compiler half (§6) is the lane type.

## 3. Language decisions

### 3.1 Associated constants (ships in this series)

```fern
trait Lanes: ops.Num + ops.Neg {
    type Elem;
    const LANES: i32;
    function splat(x: Self::Elem): Self;
    …
}
impl Lanes for f64 {
    type Elem = f64;
    const LANES: i32 = 1;
    …
}
function chunk[T: Lanes](n: i32): i32 { return n / T.LANES; }
```

- A trait declares `const NAME: Type;` (abstract) or `const NAME: Type =
  expr;` (a default every impl may omit). An impl binds `const NAME: Type =
  expr;`. The impl must bind every abstract constant, may not bind one the
  trait does not declare, and the type must match the trait's with `Self`
  substituted. Those are the associated-type rules, applied to a value.
- A constant is read as **`Base.NAME`** in expression position: `Self.NAME`
  inside an impl or a trait default, `T.NAME` through a bound, `f64.NAME`
  on a concrete type. `Base.NAME` with no argument list is the read.
  `Base.f(…)` is the associated call.
- Implementation, in the compiler and the Go front end: an associated constant is a nullary
  associated function marked `const`. The self-host already desugars a
  module-level `const` that way (`parser.fern` ▸ `parse_const_decl`), so the
  conformance check, the `T.f()` dispatch through a bound, the monomorphiser
  and the interpreter all already handle the shape; the parser adds the
  `const` forms in trait and impl bodies and the `Base.NAME` read, the
  checker refuses a `const` bound by a `function` or vice versa, and the
  formatter prints the written forms back. After monomorphisation the read is
  a call to a one-literal body, which the inliner folds.
- A constant's type is any scalar; a string or array constant is not refused,
  but a lane count is what the plan needs.

### 3.2 Const generics (follow-on, after the lane type)

Decided 2026-10-21: const generics are wanted, as the project **after** the
lane type lands, with `Vec[N, T]` as their first consumer. They are not built
first because they are a type-system project of their own in the compiler and the Go front end
(a value-kinded parameter, inference from a lane type's width, instance
naming in `ssasem.instance_name`, array sizing), and the portable 128-bit tier
has exactly two float lane types, which a trait over concrete types carries
without them. When they land, `f64x2` and `f32x4` become spellings of
`Vec[2, f64]` and `Vec[4, f32]`; the `Lanes` surface does not change. The
design and its slices are in `docs/CONST-GENERICS.md`.

### 3.3 The portable width is 128 bits

Every target guarantees a 128-bit vector register file. The lane types are
therefore `f64x2` and `f32x4`, with `i32x4` / `i64x2` / `u8x16` as later
additions through the same machinery. x86-64's AVX2 gives 256 bits; an
`f64x4` is either an x86-only type or a pair of `f64x2` on the other targets,
and it is not in this plan. Thermite's "widest native vector" alias has no
target-conditional type to resolve against here and is not copied.

### 3.4 The precision policy is a type

Thermite tunes each special function with a `Policy` (precision versus speed,
whether to handle every edge case). Fern has no associated constants with
default values on type parameters and no const generics, so a policy is a
**second type parameter** bounded by a small trait whose members are
associated constants: `exp[T: Lanes, P: Policy](x: T): T` with `P.PRECISE:
boolean` and friends. `std/simd` ships `Precise` and `Fast`.

## 4. Revising `ATLAS-PLATFORM-PLAN.md` §1.2

§1.2 ruled a first-class vector type "the expensive design" because both
native backends were stack machines over 8-byte operand slots: every f64
entered and left the vector register file inside one op, so a 128-bit value
had nowhere to live. That was true when written. It is no longer the shape
of the native emitters:

- the SSA backend is the only emitter on the native ISAs
  (`SELFHOST-SSA-BACKEND.md`). It allocates registers over pools, keeps an
  f64 in its float register across ops, phis and selects, and moves f64
  parameters into float registers at the `.r` entry;
- the register file a 128-bit lane type lives in **is** that float register
  file: xmm on x86-64, V on arm64. No third register class is needed.

What a lane type still costs, and the plan pays:

| Piece | Where |
| --- | --- |
| A scalar type of width 128 (`TypeLanes { elem, count }`) with no refcount | `typeinfo.fern`, `checker.fern`, the Go checker and oracle |
| IR ops: `vsplat`, `vadd`, `vsub`, `vmul`, `vdiv`, `vfma`, `vsqrt`, `vmin`, `vmax`, `vabs`, `vneg`, `vfloor`, `vcmp_*` to a lane mask, `vselect`, `vload`, `vstore`, `vget`, `vset`, `vextract`, `vreduce_add` | `ir.fern`, target-agnostic |
| 16-byte spill slot and reload in `ssa.regalloc_linear` | `ssa.fern` |
| Call ABI: a lane argument or result in a vector register (`q0`–`q7` / `xmm0`–`xmm7`) on the `.r` entry, the stack entry pushing two words | both native lifts |
| wasm: `v128` locals, `f64x2.*` / `f32x4.*` | `wasm_ir.fern` |
| Interpreter: the oracle's and `interp.fern`'s value for a lane, so the differentials run | `internal/oracle/interp`, `interp.fern` |
| Capabilities: each new builtin classified in the four tables | `platforms.fern`, `caps.fern`, and the two Go packages |
| Rule 5 of the kernel contract stays: every op has a scalar reference and a differential against it | tests |

What does **not** change: the fused-intrinsic contract for whole-loop kernels
(`memchr` and its family) is unaffected, and remains the right shape for a
kernel whose vector never crosses an IR value boundary. The lane type is the
widening §1.2 said it leaves available.

## 5. `std/simd`

One module, `internal/stdlib/std/simd.fern.md`, importing `core/ops` and
`std/f64`.

```fern
pub trait Lanes: ops.Num + ops.Neg {
    type Elem;
    const LANES: i32;
    function splat(x: Self::Elem): Self;        // every lane = x
    function (self: Self) lane(i: i32): Self::Elem;
    function (self: Self) mul_add(b: Self, c: Self): Self;   // self * b + c, the type's own roundings
    function (self: Self) sqrt(): Self;
    function (self: Self) abs(): Self;
    function (self: Self) floor(): Self;
    function (self: Self) min(o: Self): Self;
    function (self: Self) max(o: Self): Self;
    function (self: Self) lt(o: Self): Self::Mask;
    function (self: Self) ne(o: Self): Self::Mask;      // 1 for a NaN operand; `eq` is a helper built on it
    function select(mask: Self::Mask, a: Self, b: Self): Self;
    function (self: Self) to_bits(): Self::Bits;   // for exponent manipulation in exp / log
    function from_bits(b: Self::Bits): Self;
}
```

As built (slice 3): there is no `Elem`, `Mask` or `Bits` associated type. A
constant enters a kernel as an f64 (`T.splat(2.0)`), which an `f32` or a
narrower lane converts; a float literal cannot adapt to a projection the
call site has not yet bound, so `splat(x: Self::Elem)` could not take `2.0`.
A comparison yields a mask in the type itself (one lane 1.0 or 0.0) and
`select` reads it, so a branch in a scalar kernel (`if (x > limit)`) becomes
a `select` in the generic one, which is what makes the same body serve both.
The bit-level primitives the vector kernels need (`to_bits`, lane-wise
shifts) arrive with the lane type in slice 5, where there is a type to test
them on; until then `ldexp` and `round` cover the argument reductions.

`mul_add` on `f64x2` and on `f32x4` rounds `self * b + c` one time in each
lane, as `__fma_f64` and `__fma_f32` do. It lowers to the fused IR form
`vfma`: `vfmadd` on x86-64, `fmla` on arm64, and a call of the software form
`$__fern_fma_f64` or `$__fern_fma_f32` for each lane on wasm. `mul_add` on
`f64` is a call of `__fma_f64`, and on `f32` a call of `__fma_f32`, so each
also rounds one time. Thus `horner` on a lane type gives the bits of `horner`
on its scalar type in each lane.

- **Scalar impls**: `impl Lanes for f64` and `impl Lanes for f32`, one lane,
  delegating to `std/f64`. Every generic kernel runs today through these.
- **`Dual[T: Lanes]`** `{ v: T, d: T }`: `impl[T: Lanes] ops.Add for
  Dual[T]` and the rest, so `a * b + c` on duals is plain source, and
  `impl[T: Lanes] Lanes for Dual[T]` so a kernel takes a dual. A `Dual` of
  an `f64x2` differentiates two points at once.
- **`DoubleDouble[T: Lanes]`** `{ hi: T, lo: T }`: Dekker's two-sum and
  two-product by `SPLIT`, so no fused multiply-add is needed. About 106 bits
  on `f64`.
- **`Math`**: `exp`, `log`, `sin`, `cos`, `tan`, `tanh`, `atan`, `expm1`,
  `log1p` and `pow`, a trait each type implements for itself. The scalars
  adopt `std/f64`'s methods (an impl adopts a method the type already has,
  so `impl Math for f64 {}` is the whole binding); `Dual` applies the chain
  rule to the inner type's functions; `DoubleDouble` reduces the argument
  and sums a series at its own precision, seeded by the inner type's own
  result where a Newton step doubles it (log, atan, sqrt).
- **`f64x2` and `f32x4`** (slice 5a): `impl Lanes` and the `core/ops`
  operator traits, so a generic kernel takes a lane type as its type
  argument. Both get `Math` from one `impl Math for Vec[N, T]`
  (`CONST-GENERICS.md` CG3c).

On a lane type, `lt` and `ne` turn the all-ones bit masks of the builtins
into the masks of the contract (1.0 and 0.0). `select` reads a lane that is not
0.0 as true. `ldexp` and each function of `Math` apply the scalar function
to each lane, so each lane gives the scalar's answer. The vector kernels
ported from `std/f64` need integer lane operations (`to_bits`, the
lane-wise shifts), which the lane types do not have yet. A lane value
cannot be a field, so `Dual[f64x2]` and `DoubleDouble[f64x2]` are E085.

**Performance, measured.** A `Dual` or `DoubleDouble` op builds a record per
operation. `docs/benchmarks/simd-evaluators-2026-10-21/` runs one kernel
(fourteen `Lanes` operations and one `exp` per element) over 20,000 doubles
on x86-64: the scalar takes 20 ns per element with no allocation, the dual
324 ns with 21 allocations, the double-double 3,610 ns with 323. The answers
are right; the records are materialised, because `seminline` splices a leaf
built from literals and not one built from its parameters' fields, so
nothing reads a `Dual { … }` construction apart. The fix is in the compiler
(#12931), not at the call site, and takes both evaluators to the arithmetic's
own cost (about 3x and 20x the scalar).

Gates: `tests/stdlib/simd_test.fern` runs through `std/test`. A Go gate in
`internal/testing/e2e/test_runner_test.go` and a self-host interpreter gate in
`internal/testing/e2ecompiler` run it. Its sweep case holds every `Math`
function on `DoubleDouble` and every `Dual` derivative to `std/f64` over a
range of arguments. Its NaN case holds `eq` and the double-double `lt` to
IEEE. The e2e compiled legs run it on x86-64 and wasm.

## 6. The lane type

The pieces are the table in §4, built in this order so each is gated as it
lands: the type and the interpreters first (so a program using `f64x2` runs
under `-interp` and the differential exists), then the IR ops and the wasm
lowering, then the two native lifts, then `impl Lanes for f64x2` and
`impl Lanes for f32x4` in `std/simd`.

`internal/testing/e2ecompiler` is the primary gate for the lifts; the fixpoint
is secondary, since it is blind to a stable miscompile (`TEST-GATES.md`).

What the survey behind slices 2 and 3 established about the cost, file by
file, so the slice starts from facts rather than from §4's table:

- **The x86-64 SSA emitter already has the register class.** `ssa.float_values`
  marks the f64 values that take a float home; the class is `%xmm3`–`%xmm15`
  (`asm_ir.ssa_fbase`, thirteen registers, all caller-saved), `%xmm0`–`%xmm2`
  are scratch, and `ssa_fread` / `ssa_fput` / `ssa_fsrc` move a value between
  its home, a scratch and its slot. A lane value is the same class with three
  differences: it never has an integer home (an f64 may, as its bit pattern),
  its slot is 16 bytes and aligned where `ssa_slot_disp` hands out 8-byte
  slots, and its moves are `movapd` where f64's are `movq`. arm64's
  `asm_arm64_ir.ssa_fhome` is the same shape over `d` registers, with `q`
  registers for the lanes.
- **Calls.** A direct call moves arguments into the pool through
  `ssa_parallel_moves` and the `.r` entry reads f64 parameters from float
  registers; a call through a function value takes the `.k` entry, which
  receives every argument in an integer register and moves f64s across. A
  lane argument has no integer register to arrive in, so a function value
  with a lane parameter needs its own entry or a refusal naming it.
- **Memory.** Every array element and struct field is 1, 4 or 8 bytes wide;
  a lane value in a field or an element is a 16-byte width the layout code
  does not have. The first slice keeps lanes out of fields and elements and
  reaches memory through `__f64x2_load(xs, i)` and `__f64x2_with(xs, i, v)`,
  which answers the array with the lanes written at `i`. That is how a SIMD
  kernel reads and writes an `f64[]` anyway. `__f64x2_load_view(xs, i)` and
  `__f32x4_load_view(xs, i)` read a view, `[f64]` or `[f32]`: an array or a
  part of an array, with no copy.
  The integer lane types have two pairs of forms. `load`, `load_view` and
  `with` move 16 bytes of a `u8[]`, at an index in bytes. `load_elems` and
  `with_elems` move the elements of an array of the type of a lane, at an
  index in elements: `u16[]`, `i16[]`, `u32[]`, `i32[]`, `u64[]` or `i64[]`.
  `u8x16` has only the first pair, because its lanes are bytes. `i8x16` has
  only the first pair also: an `i8[]` does not hold one byte for each element.
- **wasm** is the stack machine over `i64` locals with `v128` used only inside
  the byte kernels; a lane value needs a `v128` local class of its own, so it
  is not the cheap backend §4 took it for.
- **The front ends.** `f64x2` and `f32x4` are type keywords in both lexers; a
  `TypeLanes` variant joins `typeinfo.Type` and every exhaustive match over it
  (27 arms in `checker.fern`, about 15 across the lowering); the Go side is
  `ast.LanesType` beside `FloatType` (70 arms in `checker.go`). The thirteen
  operations `Lanes` needs beyond the operators (`splat`, `of`, `lane`,
  `mul_add`, `sqrt`, `abs`, `floor`, `round`, `min`, `max`, `lt`, `ne`,
  `select`) and the two memory ops (`load`, `with`) are `__f64x2_*` /
  `__f32x4_*` builtins: each is a signature in both checkers, an arm in both
  interpreters and one or more IR ops. A `__` builtin is outside the four
  capability tables. `ldexp` needs the bit-level lane operations, so it
  arrives with them in slice 5.
- **The interpreters** take a `VLanes` / `Lanes` value kind with the element
  width and the lane values; `tyarg_of_value` names it `f64x2`.

`__f64x2_bitmask(v)` and `__f32x4_bitmask(v)` return an `i32` with one sign bit per lane.
Bit zero comes from lane zero. Comparison masks therefore give compact sets of matching lanes.
The operation preserves the sign of zero and NaN. It allocates no storage and has a FIP contract.
The native backends extract lane signs. WASI uses `i64x2.bitmask` or `i32x4.bitmask`.

The slice is a register-class project across the two native emitters, the
wasm emitter, two front ends and two interpreters, with the Atlas §1.2
estimate (two weeks before the SSA backend existed) as its floor. It is
sequenced after this PR rather than started at its tail: a lane type whose
backends refuse it, or one that spills a 128-bit value into an 8-byte slot,
is worse than none.

So the slice lands bottom-up, in three PRs, and the type itself is the last
of them. No PR leaves a type on main that a backend refuses.

- **4a, the instruction vocabulary.** Each assembler learns the forms the
  lane ops need. Nothing emits them yet. On x86-64 the new forms are `cmppd`
  and `cmpps` (the predicate in the imm8), `roundpd` and `roundps`, and the
  FMA3 `vfmadd213pd` and `vfmadd213ps`, which carry VEX.W. The compares and
  the roundings are the legacy SSE spellings and the fused multiply-add is
  the VEX spelling, and the lane type emits each as named here. The packed
  arithmetic, `andpd`, `unpcklpd`, `pextrq` and `movupd` were already
  encodable. On arm64 the new forms are `fmla` and `fmls`, the seven `frint*`
  roundings and `bsl`, `bit` and `bif`. The `.2d` arithmetic, `fcmeq`, `dup`
  and the `q` loads were already there.
- **4a on wasm.** `watbin` learns the f64x2 and f32x4 arithmetic, compares,
  roundings, lane reads and writes, the `v128` bitwise ops and `bitselect`.
  The native gates are the GNU as differentials
  (`TestSelfHostX86TableRowsMatchGas`, `TestSelfHostX86FormsMatchGas`,
  `TestSelfHostArm64AsmEncodingMatchesGas`). The wasm gate is
  `TestSelfHostWatbinSimdLanes`, a module that computes with every new op
  and exits 0 only on the spec's answers.
- **4b, the IR ops and the register class.** The `v*` ops of §4 join
  `ir.fern`. Both SSA emitters get a 16-byte spill slot and the lane moves,
  and the wasm emitter a `v128` local class. Each backend emits every op,
  gated by IR-level programs on all three targets.
- **4c, the type.** `f64x2` / `f32x4` in both lexers and checkers, the
  `__f64x2_*` / `__f32x4_*` builtins through the contracts and the lowering,
  and both interpreters. The rules:
  - `+ - * /` and unary `-` take two values of one lane type. A comparison
    is E041: `lt` and `ne` give a mask, and `select` reads it.
  - `mul_add` rounds one time in each lane, on every engine.
  - `lane(v, i)` takes an integer literal below the lane count (E038).
  - `load` is one array read whose result is the lane value of the group
    of elements from the index, and `with` is one `with` that writes the
    group, so the array keeps the ownership a `with` gives it. Each checks
    every index of the group (§6, slice 5c).
  - A lane value lives only in a local, a parameter or a result (E085). A
    function value and a lambda carry none, since an indirect call has no
    vector register for one.
  - A direct call passes lane parameter p in the float class's location p
    (`%xmm3` up on x86-64, `q<p>` on arm64) and returns a lane result in
    `%xmm3` / `q0`. A lane value that a call crosses never takes a
    callee-saved float register, because AAPCS64 saves only the low 64 bits
    of `v8`-`v15`. A lane value that no call crosses can take one.

### Array fusion (slice 5b)

`xs.map(k)` over an `f64[]` or an `f32[]` runs `k` on whole groups of lanes
when `k` is a lane kernel. The monomorphiser finds the call where it folds an
array method (`lane_map_key` in `compiler/parser.fern`). A lane kernel is a
generic function `[T: …](x: T): T`. Each bound of `T` is a trait the lane
type implements, as the entry module spells it (`MFns.lane_bounds`). The
kernel and each generic function it calls must be fusable (`lane_fusable`):

- They read no `lane` and no `LANES`, because a lane value and a scalar
  differ only there.
- They have no effect, because a fused map calls the kernel once for each
  group and not once for each element. So they call only generic functions
  and methods of the element and lane types that the standard library
  declares. Thus a call of `print` or of a function that is not generic
  keeps the map element by element. A method that the program declares on
  one of those types also does.

The call becomes `__lanes_map__<k>__<element>(xs)`, which the worklist builds
(`lane_map_decl`). It runs `k` at `f64x2` / `f32x4` over each whole group
through `load` and `with`, then `k` at the element type over the rest. Each
element is read before it is written, so a uniquely owned `xs` is written
in place. The answer is the scalar map's answer, so the interpreters do not
fuse. `TestSelfHostLaneMapFusion` pins which maps of the conformance case
`lanes_map_fusion` are fused.

### Lane memory (slice 5c)

A lane `load` is the IR op `vget` and a lane `with` is `vset`. Each checks
the first and the last index of its group against the length, then moves
the group in one access. For an `f64[]` that is one `movupd`, `ldr q` or
`v128.load`. The ownership test of the `with` stays: one for each group.

An `f32[]` keeps each element in 4 bytes, so its group is also one access
(`movupd`, `ldr q` or `v128.load`) at a stride of 4.

The benchmark is 200 maps of a 1,000,000-element `f64[]` with a degree-4
polynomial by `mul_add`, on x86-64. The best of five runs on one machine is
0.60 s fused with 5c and 0.81 s fused with one access per lane. The same
kernel through a lambda takes 1.0 s.

The fused loop still does four things for each group that a hand-written
loop does once. It builds each `splat` constant again, because the IR hoist
(`ir.hoist_loop_invariants`) moves only a string's length and data, and
integer arithmetic of two invariant operands. It checks indexes that the loop guard already
proved, because `ssabounds` proves only the first index of a group. It
spills the result across the slow path of the `with`, and it tests the
array for a second holder. A hoist in the IR and a bounds proof for the
whole group are the next steps.

## 7. Slices

| # | Slice | State |
| --- | --- | --- |
| 1 | This brief | done (#12924) |
| 2 | Associated constants, compiler and Go front end | done (#12924) |
| 3 | `std/simd`: `Lanes`, `Math`, scalar impls, `Dual`, `DoubleDouble`, benchmark | done (#12924) |
| 4a | Lane types: the instruction vocabulary on x86-64, arm64 and wasm | done (#12945) |
| 4b | Lane types: IR ops, the 128-bit register class and spill slot, emission on every backend | done (#12961) |
| 4c | Lane types: `f64x2` / `f32x4` in both front ends, the builtins, the lowering and its call ABI, both interpreters | done (#13004) |
| 5a | A lane type as a method receiver and a type argument; `impl Lanes` / `impl Math` and the `std/num` traits for `f64x2` / `f32x4` | done (#13026, #13040) |
| 5b | Array fusion: `xs.map(k)` runs a lane kernel on whole groups of lanes | done (#13040) |
| 5c | Lane memory: one 16-byte load and one 16-byte store per group | done (#13026) |
| 6 | Const generics; `Vec[N, T]` | follow-on project, `docs/CONST-GENERICS.md` |
| 7a | Integer lanes: the instruction vocabulary on x86-64, arm64 and wasm (§8) | done (#14731) |
| 7b | Integer lanes: the IR ops, and emission for lanes of 8 bits on every backend | done (#14731) |
| 7c | Integer lanes: the element kind of a lane type, and `u8x16` in both front ends, the builtins and both interpreters | done (#14731) |
| 7d | Integer lanes: `std/simd` functions for `u8x16` | done (#14731) |
| 7e | Integer lanes: the shifts, the multiply, and code for lanes of 16 and 32 bits on each backend | done (#14731) |
| 7g | Integer lanes: the types `i8x16`, `u16x8`, `i16x8`, `u32x4` and `i32x4` in both front ends, the shifts, the multiply and the signed operations | done (#14731) |
| 7h | Integer lanes: `std/simd` functions for the types of slice 7g | done (#14731) |
| 7i | Integer lanes: the ops that widen and narrow, and the swizzle, from the IR to `std/simd` | done (#14731) |
| 7j | Integer lanes of 64 bits: the types `u64x2` and `i64x2`, from the front ends to `std/simd` | done |
| 7k | The numbers of `i32x4` lanes as `f32x4` lanes and the reverse, from the IR to `std/simd` | done (#21482) |
| 7f | Integer lanes: the byte kernels of the stdlib and of `std/android/draw` on `u8x16`, each with a measured comparison | next (#14731) |
| — | Splice record-returning leaves so `Dual` / `DoubleDouble` stop allocating per operation (#12931) | follow-on, `seminline` |

## 8. Integer lanes

#14731 adds the lane types `u8x16`, `i8x16`, `u16x8`, `i16x8`, `u32x4` and
`i32x4`. The work lands bottom-up, as the float lanes did in slice 4. No
slice leaves a type on main that a backend refuses.

`u8x16` is the first type, because pixels and byte scans are the first
consumers. The other shapes follow with the same steps.

A lane type records only the width of a lane today. `f32x4` and `i32x4`
have the same width, so slice 7b gives a lane type an element kind: float,
signed integer or unsigned integer.

Slice 7a is the instruction vocabulary. Nothing emits these forms yet.

- **x86-64.** The VEX forms `vpaddb`, `vpmaxub`, `vpaddsb`, `vpsubsb`,
  `vpavgb`, `vpminsb`, `vpmaxsb` and `vpcmpgtb`. The forms `vpsubb`,
  `vpaddusb`, `vpsubusb`, `vpminub`, `vpcmpeqb`, the bitwise forms and
  `vpshufb` were already encodable.
- **arm64.** `sqadd`, `uqadd`, `sqsub`, `uqsub`, `srhadd` and `urhadd`. The
  integer `add`, `sub`, `mul`, the compares, `smax`, `smin`, `umax`, `umin`
  and the shifts by a register were already there.
- **wasm.** `watbin` learns the operations of `i8x16`, `i16x8` and `i32x4`.
  These are the arithmetic, the saturating arithmetic, the ten compares, and
  `min` and `max` of each sign. They also include `avgr_u`, `abs`, `neg`,
  `popcnt`, `all_true`, `bitmask`, the shifts, and the lane reads and writes.
  The last group changes the shape: `swizzle`, the two `narrow` forms, the
  four `extend` forms and `dot_i16x8_s`.

The gates are the ones of slice 4a: the GNU as differentials for the native
assemblers, and `TestSelfHostWatbinSimdLanes` for wasm.

Slice 7b is the IR. The 22 ops from `viadd` to `vireplace` are the ops on
integer lanes, and `spec/core.md` gives the meaning of each one. An op has
the width of a lane, and a name with a sign where the sign changes the
result. The bitwise ops, `vselect`, `vload` and `vstore` are the same ops
as for the float lanes.

Each backend has code for lanes of 8 bits. Another width is a refusal that
names the op, so slice 7d adds a width with no change to the IR.

- **x86-64.** The binary ops are the VEX forms of slice 7a, which write a
  third register. The unsigned less-than is the complement of
  `max(a, b) == a`. A splat is `movd` and one `vpbroadcast`. A select is
  `vand`, `vandn` and `vor`, and it copies no operand.
- **arm64.** Each op is one instruction, except the mask. The mask keeps
  one bit of each lane and adds the lanes of each half with `addv`.
- **wasm.** Each op is one `i8x16` instruction.

A signed lane read fills its register with the sign, because a native
backend compares an `i32` in the full register.

The gate is `TestSelfHostLaneIR`. Its driver builds the ops by hand and runs
them on each backend, with the answers of the wasm specification.

Slice 7c is the type. A lane type has the kind of its element: float,
signed integer or unsigned integer. `u8x16` is a keyword, and it has 16
lanes of `u8`.

| Form | Meaning |
| --- | --- |
| `a + b`, `a - b` | add and subtract, which wrap |
| `__u8x16_add_sat`, `__u8x16_sub_sat` | add and subtract, which stop at 255 and at 0 |
| `__u8x16_min`, `__u8x16_max`, `__u8x16_avg` | the minimum, the maximum, and the average rounded up |
| `__u8x16_eq`, `__u8x16_ne`, `__u8x16_lt` | compares, which give a lane of ones or of zeros |
| `__u8x16_and`, `__u8x16_or`, `__u8x16_xor` | the bitwise operations |
| `__u8x16_select(a, b, m)` | the bits of `a` where `m` has a one, and the bits of `b` where it has a zero |
| `__u8x16_splat(x)`, `__u8x16_of(x0, ..., x15)` | a value from one byte, or from 16 bytes |
| `__u8x16_lane(v, k)` | lane `k`, where `k` is an integer literal from 0 to 15 |
| `__u8x16_bitmask(v)` | an `i32` with the top bit of lane `k` in bit `k` |
| `__u8x16_load(xs, i)`, `__u8x16_with(xs, i, v)` | 16 bytes of a `u8[]` from index `i` |
| `__u8x16_load_view(xs, i)` | 16 bytes of a `[u8]` from index `i`: an array, a part of an array, or the bytes of a string |

The operators `*` and `/` and the unary `-` are E009 for `u8x16`. The
other rules are the rules of the float lanes. A compare operator is E041.
A lane index that is not a literal in range is E038. A lane value lives
only in a local, a parameter or a result (E085).

`Vec[16, u8]` is not a spelling of `u8x16` yet. The generic kernels of
`std/simd` are over the float lanes, and their traits do not fit a byte.

The builtins lower to the IR ops of slice 7b. A load and a store use the
group of 16 bytes that the packed float lanes already have. The gates are
the conformance cases `lanes_u8x16_ops` and `diag_e009_lane_integer`, which
run on both interpreters and on each backend.

Slice 7d gives `std/simd` a function for each builtin of `u8x16`, such as
`simd.add_sat_u8x16` and `simd.load_u8x16`. A program calls these, and the
builtins stay the names of the compiler. The stdlib test compares each
operation with its scalar form on each lane.

Slice 7e widens the IR and the backends. The IR gets `vimul`, `vishl`,
`vishrs` and `vishru`. Each backend has code for lanes of 8, 16 and 32
bits. The three backends refuse the same ops, so a program has one
behaviour on each target: the saturating ops and the average have no
form for lanes of 32 bits, and the multiply has no form for lanes of 8
bits.

Slice 7g gives lanes of 8 bits their shifts. x86-64 has no shift
instruction for bytes. Its code is the shift of the lanes of 16 bits and
a mask, and the signed shift then gives each byte its sign. A shift count
is modulo the lane width on each backend.

Slice 7g also adds the other five types. Each one is a keyword.

| Type | Lanes | Element of `splat`, `of` and `lane` |
| --- | --- | --- |
| `u8x16` | 16 | `u8` |
| `i8x16` | 16 | `i32` |
| `u16x8` | 8 | `i32` |
| `i16x8` | 8 | `i32` |
| `u32x4` | 4 | `u32` |
| `i32x4` | 4 | `i32` |

The three lanes with matching scalar types also have `Vec` spellings.
`Vec[16, u8]` is `u8x16`, `Vec[4, i32]` is `i32x4`, and `Vec[4, u32]`
is `u32x4`. A kernel or trait implementation can keep the lane count
generic, for example `Vec[N, u8]`. The existing `Vec[N, T]` kernels with
an unconstrained element retain their floating-point operations.

Fern has no scalar type of 8 bits with a sign, and none of 16 bits. The
element of those lane types is `i32`. `splat` and `of` keep the low bits of
each number. `lane` gives the number of a signed lane with its sign. It
gives the number of an unsigned lane with no sign.

The builtins of a type `T` have the names `__T_verb`. This table gives the
forms that slice 7g adds to the table of slice 7c. It also gives the types
that have each form.

| Form | Types | Meaning |
| --- | --- | --- |
| `a * b` | lanes of 16 and 32 bits | the multiply, which wraps |
| `-a`, `__T_abs(a)` | the signed types | the negative and the absolute value, which wrap |
| `__T_shl(a, n)`, `__T_shr(a, n)` | each type | a shift of each lane by `n` bits, where `n` is an `i32` modulo the lane width. `shr` of a signed type keeps the sign |
| `__T_add_sat`, `__T_sub_sat` | lanes of 8 and 16 bits | add and subtract, which stop at the limits of the lane |
| `__T_avg` | `u8x16` and `u16x8` | the average rounded up |
| `__T_min`, `__T_max`, `__T_lt` | each type | these compare a signed type with its sign |
| `__T_load(xs, i)`, `__T_with(xs, i, v)` | each type | 16 bytes of a `u8[]` from index `i`, with the low byte of a lane first |

The operator `/` is E009 for each integer lane type. The operator `*` is
E009 for lanes of 8 bits, and the unary `-` is E009 for an unsigned type.
A builtin that a type does not have, such as `__i32x4_add_sat`, is E001.

The operations of #14731 that widen, narrow and shuffle are in slice 7i.

The gates are the conformance cases `lanes_integer_ops`,
`diag_e009_lane_integer` and `diag_e038_lane_index`.

Slice 7h gives `std/simd` a function for each builtin of the five types,
such as `simd.add_sat_i16x8` and `simd.shr_u32x4`. `u8x16` gets
`simd.shl_u8x16` and `simd.shr_u8x16`. The stdlib test has one scalar form
of each operation, on numbers of 64 bits. It compares each lane of each
type with that form. Its inputs have equal lanes, the largest number and
the smallest number of each lane width.

Slice 7i adds the ops that change the shape of integer lanes. The IR gets
seven ops. The width of an op is the width of a lane of its first value.

| IR op | Builtin | Meaning |
| --- | --- | --- |
| `viwidenlos`, `viwidenlou` | `__T_widen_lo(a)` | the first half of the lanes, each at two times the width |
| `viwidenhis`, `viwidenhiu` | `__T_widen_hi(a)` | the last half of the lanes, each at two times the width |
| `vinarrows` | `__T_narrow(a, b)` of a signed type | the lanes of `a` and then of `b` at half the width, each held to the limits of the signed narrow lane |
| `vinarrowu` | `__T_narrow_u(a, b)` of a signed type | the same, with each lane held to the limits of the unsigned narrow lane |
| `viswizzle` | `__u8x16_swizzle(a, i)` | byte `i[k]` of `a` in lane `k`, or 0 for an index above 15 |

Lanes of 8, 16 and 32 bits have the two widens. Lanes of 16 and 32 bits have
the narrows. `__T_narrow` of an unsigned type has no IR op of its own. The
lowering holds each lane to the largest number of the narrow lane with
`viminu`, and that number has no sign bit, so `vinarrowu` gives the result.

A value gets no hold when its lanes cannot be above that number. Such a
value is the result of a widen. A shift, an `and` or a `min` with a
constant that keeps each lane small gives one also.

- **x86-64.** A widen is an unpack of the lanes with a second register.
  That register is zero, or the sign of each lane from a compare with
  zero. A narrow is one pack instruction. The swizzle is `vpshufb`, after
  a saturating add of 0x70 to each index: `vpshufb` gives 0 only for an
  index with its top bit. An index that is below 16 in each lane gets no
  add. A narrow of two values whose wide lanes are each below 16 is such
  an index. The assembler learns `vpunpcklbw`, `vpunpckhbw`,
  `vpunpcklwd`, `vpunpckhwd`, `vpacksswb`, `vpackssdw` and `vpackusdw`.
- **arm64.** A widen is `sshll` or `ushll` with a shift of 0, and the form
  with `2` for the last half. A narrow is `sqxtn` and `sqxtn2`, or `sqxtun`
  and `sqxtun2`. The swizzle is `tbl`. The assembler learns the four
  narrow instructions.
- **wasm.** Each op is one instruction: `extend_low`, `extend_high`,
  `narrow` and `swizzle`.

A shuffle by constants is a swizzle with indexes from `__u8x16_of`. A
shuffle of two values is `simd.shuffle_u8x16(a, b, indexes)`: the indexes
from 16 to 31 read `b`. It is two swizzles and an `or`, and it has no
builtin of its own.

`std/simd` has a function for each builtin, such as `simd.widen_lo_u8x16`,
`simd.narrow_u_i16x8` and `simd.swizzle_u8x16`.

`__f32x4_from_bits(a)` takes a `u32x4`, and `__f64x2_from_bits(a)` takes a
`u64x2`. The result is the float lane value with the same 128 bits. `__f32x4_to_bits` and
`__f64x2_to_bits` go the other way. They have
no IR op: the lowering gives the operand as the result. With a widen and a
shift, a kernel reads 16-bit floats (BF16) as `f32x4`. `std/simd` has
`simd.from_bits_f32x4` and `simd.from_bits_f64x2`, and the same two names with
`to_bits`.

Slice 7k converts the numbers. `__f32x4_from_i32(a)` takes an `i32x4` and
gives the float nearest to each lane, with the IR op `vfromint`.
`__f32x4_to_i32(a)` takes an `f32x4` and gives the number toward zero of
each lane, with the IR op `vtoint`. A float outside the range of `i32` gives
the nearest limit, and a lane that is not a number gives 0, as the scalar
conversion does. arm64 has `scvtf` and `fcvtzs`, and wasm has
`f32x4.convert_i32x4_s` and `i32x4.trunc_sat_f32x4_s`. On x86-64,
`cvttps2dq` gives the least number for each such lane, so the backend adds
three instructions before it and three after it. `std/simd` has
`simd.from_i32_f32x4` and `simd.to_i32_f32x4`.

The gates are `TestSelfHostLaneIR` for the ops on each backend, the GNU as
differentials for the new instructions, the conformance case
`lanes_integer_shapes`, and two cases of the stdlib test that compare each
lane with a scalar form.

Slice 7j adds the types `u64x2` and `i64x2`. Each one is a keyword. The
element of `u64x2` is `u64`, and the element of `i64x2` is `i64`.
`Vec[2, u64]` is `u64x2`, and `Vec[2, i64]` is `i64x2`.

These types have the forms of slice 7c and the shifts. `i64x2` also has the
unary `-`.

They have no `min`, `max`, `abs`, operator `*`, arithmetic that
saturates, `avg`, widen, narrow or swizzle. Below AVX-512, x86-64 has no
instruction for these. wasm has no minimum and no maximum of lanes of 64
bits. A call to one of these builtins is E001, and the operator `*` is
E009.

The IR ops of slice 7b take the width 64, with seven exceptions. These are
the ops that saturate, `viavg`, the minimums, the maximums, `viabs` and
`vimul`. The IR verifier refuses them at the width 64. Each backend refuses
them too.

- **x86-64.** The add, the subtract, the compares and the shifts by a
  count that fills with zeros are one instruction each. The unsigned
  less-than changes the top bit of each lane with `vpxor`, and then
  compares with `vpcmpgtq`. The mask is `movmskpd`.

  The signed shift to the right has no instruction below AVX-512. With
  `m` the sign of each lane from `vpcmpgtq`, the shift is
  `((a ^ m) >> n) ^ m`, where `>>` is `vpsrlq`. The assembler learns
  `vpsubq`, `vpcmpeqq`, and `vpsllq` and `vpsrlq` with the count in a
  register.

- **arm64.** Each op is one `.2d` instruction, except the mask. The mask
  moves the top bit of each lane to bit 0 with `ushr #63`, and then joins
  the two bits with `orr`.
- **wasm.** Each op is one `i64x2` instruction, except the unsigned
  less-than. That op changes the top bit of each lane with `v128.xor`, and
  then compares with `i64x2.lt_s`. `watbin` learns the operations of
  `i64x2`.

`std/simd` has a function for each builtin, such as `simd.lt_u64x2` and
`simd.shr_i64x2`.

The gates are `TestSelfHostLaneIR`, `TestSelfHostWatbinSimdLanes` and the
GNU as differentials. The conformance cases `lanes_long_ops`,
`diag_e001_lane_long`, `diag_e009_lane_integer` and `diag_e038_lane_index`
are also gates. Three cases of the stdlib test compare each lane with a
scalar form.
