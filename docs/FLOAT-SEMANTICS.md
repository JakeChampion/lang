# Floating-point semantics

Status: [policy] decided float semantics. Resolves IMPROVEMENTS.md #16.

## Summary

The basic operations on `f32` and `f64` obey IEEE 754 on each target. Only the
bits of a NaN are not specified:

| Behaviour                                  | Portable? |
|--------------------------------------------|-----------|
| `a + b`, `a - b`, `a * b`, `a / b`         | ✅        |
| `sqrt`, `mul_add`, `-a`, `abs`, `trunc`, `floor`, `ceil` | ✅ |
| Conversions between `f32`, `f64` and each integer type | ✅ |
| Comparisons (`<`, `<=`, `==`, etc.)        | ✅        |
| Float-to-int truncation (in-range value)   | ✅        |
| Float-to-int truncation of NaN / out-of-range (saturating) | ✅ |
| Sign of a zero operand and of a zero result | ✅       |
| Subnormal operands and results (kept, not changed to zero) | ✅ |
| Default rounding (round-to-nearest-even)   | ✅        |
| NaN production (any op that should produce NaN) | ✅   |
| Inf production (any op that should overflow / divide by zero) | ✅ |
| **NaN bit-pattern** (which exact qNaN)     | ❌        |
| **Non-default rounding modes** (no API to switch — `RNE` only) | n/a |

### The check of these rules

`internal/testing/e2ecompiler/testdata/ieee754/reference.py` calculates each
operation in exact rational arithmetic, and shares no code with Fern.
`programs.py` writes Fern programs that compare each result with the reference,
bit for bit. The inputs include zeros of each sign, subnormals, the largest
finite value, halfway cases and the limits of each integer type.

`TestSelfHostFloatIEEE754` runs the programs on x86-64, arm64 and WebAssembly.
`TestSelfHostInterpFloatIEEE754` runs them in the two interpreters. There are
five kinds of program:

- `code`: each operation on values that the compiler does not know.
- `constants`: each operation on literals, which the compiler can fold.
- `patterns`: expressions that an optimizer can rewrite, such as `x * 2.0`.
- `loops`: loops over arrays, which can use the lanes of a vector.
- `lanes`: the methods of `f32x4` and `f64x2` in `std/simd`. Each lane must give
  the bits that the scalar operation gives.

`TestSelfHostFloatUnary` checks each operation on `f32` that has one operand:
the square root, the sign, the roundings, and the conversions to and from
`f64`, `f16` and the integer types. It also checks the operations of `f32x4`.
Its reference uses integer arithmetic only. A pull request tests a sample of
the inputs, and `nightly-fuzz.yml` tests all 2^32.

### `round` on a tie

`round` gives the nearest whole number, and a tie goes away from zero:
`2.5.round()` is 3 and `(-2.5).round()` is -3. This is the rule for `f32`,
`f64`, `f32x4` and `f64x2`. It is not the rule of the arithmetic, where a tie
goes to the even number.

### Division by zero in a `const`

A `const` initializer folds a float `/` by zero to the same result the
expression gives as code: `1.0 / 0.0` is +Inf, `-1.0 / 0.0` is −Inf and
`0.0 / 0.0` is NaN. Only an integer `/` or `%` by zero is a compile error
(`E093`, `docs/INTEGER-SEMANTICS.md`).

### Float-to-int conversion is saturating

`f as i32` / `i64` / `u32` / `u64` / `u8` (and the f32 sources)
**saturate**, identically on every backend. The conversion runs at 32 or
64 bits — the destination's own width, or 32 where the destination is
narrower than that — and takes the DESTINATION's signedness:

- `NaN` → `0`
- a value above the conversion's max → that max (`INT_MAX`, or the
  all-ones `UINT_MAX` for the unsigned types)
- a value below the conversion's min → that min (`INT_MIN`, or `0`
  for the unsigned types)
- everything in range → truncated toward zero, as before

A destination narrower than the conversion is then narrowed to its own
width, and that narrowing is a MASK, not a second clamp. So `300.7 as u8`
is 44 — the low byte of an in-range 300, not u8's own maximum of 255 —
while `-1.0 as u8` is 0, because the clamp has already happened and the
mask has nothing left to take.

Picking the conversion's signedness by WIDTH rather than by the
destination is what made the self-host answer 255 for that negative
(#9912); `u8` is named in the list above for that reason.

This matches wasm's `trunc_sat_*` ops and arm64's `fcvtz*`; the
interpreter and x86-64 clamp explicitly to the same contract (x86's
`cvtt*2si` traps to `INT_MIN` on any invalid input, so the backend
fixes up `+overflow` / `NaN` with a compare). A conversion never
traps and never leaks a platform-specific sentinel.

"Portable" means: the result is identical across every backend
(`interp`, `arm64`, `arm64-darwin`, `x86_64`, `wasm`) for the same
source bytes and same inputs.

"Not portable" means that each target can give a different result. The bits of
a NaN are the only such result of a basic operation. For example, `0.0 / 0.0`
at run time sets the sign bit of the NaN on x86-64, and clears it on arm64:

| Target | `f64_bits` of `0.0 / 0.0` at run time |
| --- | --- |
| x86-64 | `0xfff8000000000000` |
| arm64 | `0x7ff8000000000000` |

Thus the constant folder does not fold an operation that gives a NaN.

## Why the bits of a NaN are not specified

To give the same bits on each target, the compiler must add an instruction to
each operation that can give a NaN. That makes each float operation slower, and
few programs read these bits.

Fern is in good company here: C, C++, Rust, Go, Zig all under-specify
NaN bit-patterns. Strict-IEEE Fern would be the outlier, not the
default.

## What this means in practice

Safe to write:

```
function safe_div(a: f32, b: f32): f32 { return a / b; }
function clamp(x: f32, lo: f32, hi: f32): f32 {
    if x < lo { return lo; }
    if x > hi { return hi; }
    return x;
}
```

Don't write:

```
// Reading a NaN's exact bit-pattern — non-portable
let n: i32 = f32_bits(0.0f32 / 0.0f32);
return n;   // each backend may give a different qNaN payload
```

Note that `(0.0f32 / 0.0f32) as i32` is now **portable** — a NaN
saturates to `0` on every backend (see the conversion table above).
It's reading the NaN's *bit-pattern* (via `f32_bits`) that stays
non-portable.

If you want a NaN/Inf to map to a sentinel of your own choosing
rather than the saturating default (`0` / `INT_MAX` / `INT_MIN`),
do the check at the source level with the IEEE NaN-test idiom and a
finite-range threshold:

```
function safe(x: f32): i32 {
    if x != x { return -1; }             // NaN check
    if x > 1.0 * 1.0e38f32 { return -2; }    // Inf check (large finite)
    return x as i32;
}
```

`x != x` is the canonical IEEE NaN-test idiom: every backend that
implements ordinary float comparison honours it because NaN
inequality is part of the "portable" comparison guarantee above.

The NaN-test idiom runs on every backend (the interpreter handles
`*ast.FloatLit` and the parser accepts scientific-notation literals
like `1.0e38f32`). The differential oracle still excludes f32 from
its generated programs by policy (see below), but the snippets above
are supported everywhere.

## The type of a step

An arithmetic operator with an `f32` operand and no `f64` operand computes at
`f32`. A literal beside the `f32` operand is an `f32`. An `f64` place widens the
result and does not change the step: with `a: f32`, `let b: f64 = a * 3.0;`
rounds the product to `f32` first. An `f64` operand widens the `f32` operand
beside it. A `const` initializer obeys the same rule.

## Comparison: operators are IEEE, `eq` and `cmp` are a total order

`==`, `!=`, `<`, `<=`, `>` and `>=` on `f32` / `f64` are the IEEE comparisons
everywhere, including inside a generic body bounded by `cmp.Eq` / `cmp.Ord`:
`nan == nan` is false and `1.0 < nan` is false whether the code is concrete or
generic. The `Eq` and `Ord` methods, `.eq()` and `.cmp()`, are a total order
instead (NaN equals itself and sorts above every number), which is what
`cmp.sort` and map keys use. Inlining or specialising a generic function never
changes what its operators answer (#12697).

## Printing and round-trip

The sections above cover float *arithmetic and conversion*. Float
*formatting* (`to_string`) and *parsing* (`parse[f64]`) have their own
contract, pinned here.

### `to_string` is shortest-round-trip, correctly rounded, and cross-backend-identical

`(f32).to_string()` and `(f64).to_string()` route through one shared
Fern implementation — `__float_shortest` / `__float_shortest_f32` in
`std/f64.fern` — which is compiled per target from the same source. It
does all of its work in integer arithmetic over the IEEE-754 fields
(`f64_bits` / `f32_bits`), never in the float domain, so its output is
**byte-for-byte identical across interp / x86_64 / arm64 / wasm** for
every value. This is the contract, and it is enforced by the
`float_to_string_parity` fixture (`conformance/cases/`), which
runs one program on all four backends under exact-stdout comparison —
f32's only cross-backend formatting coverage, since it is excluded from
the differential oracle (below).

The algorithm is **Dragonbox** (Junekey Jeon's refinement of Schubfach).
For every finite non-zero float it produces the **unique shortest decimal
that parses back to exactly that float**, correctly rounded
(round-to-nearest-even), with no fallback path. That is the same contract
Go's `strconv` shortest formatting has, and the two agree digit for digit:
`(3.14f32).to_string()` is `"3.14"`, `(0.1 + 0.2).to_string()` is
`"0.30000000000000004"`.

Notation is scientific when the decimal exponent of the leading digit is
`< -4` or `>= 21`, fixed-point otherwise, and the exponent is written with a
sign and no zero padding (`1e-5`, `1e+21`). The low threshold is C/Go `'g'`'s;
the high one and the exponent spelling are JavaScript's. So `1e20` prints as
`100000000000000000000` where Go's `%v` gives `1e+20`, and `0.00001` prints as
`1e-5` where Go gives `1e-05` (`internal/stdlib/std/f64.fern.md`).

Guaranteed:

- **Shortest.** No decimal with fewer significant digits parses back to
  the same float.
- **Round-trip.** `parse` ∘ `to_string` is the identity for every finite
  value. That holds for Fern's own `parse[f64]`, which is correctly
  rounded (see below), as well as for any other correct parser such as
  Go's `strconv.ParseFloat`.
- **Correctly rounded**, including the asymmetric interval at a power of
  two, where the gap below the value is half the gap above it. That case
  is the one the previous exact-bignum formatter got wrong — it tested
  candidates against the symmetric interval everywhere, so `2^-1019`
  formatted as `1.780059086805761e-307`, one ULP below the value it was
  formatting. Pinned by `TestFloatShortestPowersOfTwoF64` / `...F32`
  (`internal/testing/e2e/float_dragonbox_test.go`).

Still deliberately unspecified:

- **`Inf` / `NaN` spelling** is `"Inf"` / `"-Inf"` / `"NaN"`. Inf is
  detected via `n * 2.0 == n` (no `inf` literal), after sign extraction
  and a NaN pre-check.
- **`-0.0` prints as `"0"`**. Use `f64_bits` to read the sign of a zero.

#### Cost

Dragonbox is a table lookup plus one wide multiply per call, so it is
constant-work and allocates nothing beyond the result string. The tables
are the cost: 619 128-bit entries for f64 and 78 64-bit entries for f32,
~10 KB of static data, generated and verified against the upstream
dragonbox table by `cmd/floattablegen` (`go run ./cmd/floattablegen
internal/stdlib/std/f64.fern internal/stdlib/std/string.fern` regenerates
them and the Eisel-Lemire table). They ship as `const` u64 arrays, which
every backend lays out as static data, so a lookup is one load.

That replaced an exact-bignum digit generator which multiplied a growing
bignum once per binary exponent — 1074 limb passes for a subnormal — and
then ran up to 34 bignum comparisons to choose the digit count, allocating
an array at every step. Measured on x86-64, per conversion: **~215 µs →
~1.05 µs** on ordinary magnitudes (~205x), and ~14.5 ms → ~1.1 µs on a
subnormal-heavy mix. Allocation for 200 conversions, by
`__heap_bump_bytes()`: **66,704 → 9,840 bytes**.

`to_string_prec(prec)` is the fixed-width sibling: exactly `prec`
fractional digits, no trailing-zero trim, rounded half-away-from-zero.

### `parse[f64]` is correctly rounded

`s.parse[f64](): Result[f64, ParseNumberError]` accepts decimal input.
The optional sign can be `+` or `-`. At least one digit is required.
An exponent can follow the integer or fraction. Whitespace and digit separators are rejected.
Empty input, invalid digits, and finite overflow have distinct typed errors.
An invalid digit error carries its byte offset. An incomplete input reports its end offset.

Case-insensitive `NaN`, `inf`, and `infinity` accept either sign.
Finite underflow produces zero with the input sign. Explicit infinity remains valid.
`std/json` uses the same conversion after its JSON syntax check.
The shared decimal kernels and generated table live in `std/number_parse`.

`parse[f32]` returns the nearest binary32 value with ties to even.
A binary64 estimate supplies the common path. At a binary32 midpoint, the parser
compares the exact decimal input with that midpoint before selecting the result.
This avoids the double rounding that a direct f64-to-f32 cast can cause.
Finite binary32 overflow reports `OutOfRange`. Negative zero keeps its sign.

It returns the **nearest f64 to the exact decimal value**, ties to even —
bit-exact with `strconv.ParseFloat` for every input, however many digits
it carries. Verified against `strconv` over a corpus that includes exact
decimal midpoints between adjacent doubles (the inputs that force the
round-half-to-even rule), the classic `2.2250738585072011e-308` strtod
bug, subnormals, and 1100-digit exact midpoints.

Two paths produce that result:

- **Eisel-Lemire** (`_el_parse`) is the fast path: a 128-bit power-of-five
  lookup and one wide multiply. By the Mushtak-Lemire result it is
  *provably* exact whenever the significand fits in 64 bits — at most 19
  decimal digits — so it needs no verification step for those inputs.
  Longer inputs are truncated to 19 digits and computed twice, once with
  the truncated significand and once with it incremented; when both ends
  round to the same double, every value between them does too, and the
  answer is exact.
- **`__decimal_to_f64`** is the exact fallback, taken only when those two
  ends disagree. It seeds a float estimate and refines it against exact
  big-integer midpoint comparisons, so its result never depends on the
  estimate being close. Measured over 9.5M inputs, **0.026%** reach it —
  and it is what the fast path's correctness *doesn't* have to cover.

Cost: the fast path is ~1.3 µs per parse against ~3.2 ms for the refinement
loop alone (~2,400x), measured on x86-64 over shortest-repr inputs. The
power-of-five table is 651 128-bit entries, ~14 KB of rodata, generated and
checked against the upstream fast_float table by `cmd/floattablegen`. It is
dead-code eliminated in programs that never parse a float.

Because `to_string` is shortest-round-trip and `parse[f64]` is correctly
rounded, **`parse[f64] ∘ to_string` is the exact identity** on every
finite value — not a tolerance. Code may compare the result with `==`.

> Historical note: this section previously documented a mantissa
> saturating at 1e15 and a round-trip that held only "within a small
> relative tolerance (`≤ 0.001`)". Both described an older parser and were
> long stale; neither has been true since #5566 made `__decimal_to_f64`
> exact. The tolerance-based assertions still in the
> `float_to_string_parity` fixture are historical too — they pass, but
> they are much weaker than what the parser now guarantees.

### Default float width

**f64 is the default and primary float** (owner decision, #5363). An
unsuffixed float literal with no expected-type pressure settles to f64
(`ast.FloatType.NormalWidth`, mirrored by the interp and the IR
lowering's Width-0 → `OpConstF64` path). The type is written `f64`:
`float` is refused in type position with a diagnostic naming `f64`
(#12700), and the module is `std/f64`. f32
remains fully supported via explicit annotation (`let x: f32`), suffix
(`1.5f32`), or cast (`x as f32`); it is opt-in precision-narrowing,
never a default. Pinned by `TestFloatDefaultWidthF64`
(`internal/testing/e2e/float_semantics_test.go`) and the
`float_is_not_a_type` conformance case.

### Literal range

A float literal is range-checked at **f64** width whatever suffix it carries.
A magnitude no double can hold is rejected by the front end as `P002`, so
`1e309` and `1e400f32` are not programs; `3.5e38`, out of f32's range but well
inside f64's, is a valid literal that nothing rejects. Underflow is not a range
error at either width: `1e-400` is accepted and reads as `0.0`, matching
`strconv.ParseFloat`, which reports `ErrRange` only at the overflow end.

Both engines apply that rule. The self-host front end checks it where the token
becomes a value (`parse_primary`, native's `parsePrimary` site) and reports
the same code from the checker and from the asm front end (#6842). Gated by
`TestSelfHostFrontEndNumericLiteralCodes` (`internal/testing/e2ecompiler`) and
`TestNumericLiteralErrorsCarryCode` (`internal/syntax/parser`).

The self-host's text-preserving modes are the exception, deliberately: `-fmt`
and `ferndoc` parse with `Par.verbatim`, where the check is skipped so a
reformat returns the literal it was handed rather than deleting it. Native has
no verbatim parse, so `fern -fmt` there fails on the file instead.

## Generator + oracle implications

`internal/testing/fernsmith` has three generation profiles (see
`Profile` in `fernsmith.go`):

- `ProfileFree` — free-form generation; every float type is in the
  pool. Used by the parser-roundtrip fuzzer and the deterministic
  feature-coverage sweep. Those tests don't compare runtime
  output, so NaN-edge programs are fine.

- `ProfileRunnable` — drives the cross-backend exit-byte oracle
  (`FuzzGenerate_ExecutionAgrees` and the `TestDifferential_SelfHost*` sweeps).
  Floats are **deliberately excluded from every draw** — the type
  pool, `main`'s local pool, dynamic struct fields, and enum payload
  slots — because the oracle compares `main()`'s 1-byte return code
  across backends. A program that reads the bits of a NaN gives a mismatch.
  This isn't a workaround — it's the policy applied at the generator
  level so the oracle stays a clean signal for real codegen bugs, and
  `TestGenMainStaysFloatFree` pins it.

- `ProfilePrintable` — drives the stdout oracle
  (`TestDifferential_PrintableStdout`).
  This is where float coverage lives, and the reason it can exist is
  the observation channel, not a change to what this document
  under-specifies: a float reaches stdout only as `"T"`/`"F"` from a
  boolean comparison, or through a truncating `as i32` cast. Decimal
  rendering of a float is never compared, so NaN payloads, sign of
  zero and rounding stay off the diff while the arithmetic,
  comparison and memory codegen underneath are exercised.

  Floats appear **inside aggregates** here — `f32[]` / `f64[]`
  elements, struct fields, tuple elements and multi-slot enum
  payloads — and every printable program reads every slot of one
  such aggregate back. That is not decoration: a float element's
  WIDTH is only observable when a neighbour is there for an access
  too wide for the element to reach, which is how #7333 stayed
  invisible to a differential that ran clean for hundreds of seeds.

Float coverage belongs in the printable profile, through those
channels. Widening the runnable profile to reach floats would mean
inventing a NaN/Inf-safe return path per program; the printable
oracle already has one that costs nothing.

## Hand-written float tests

The direct float e2e tests (`TestArm64Floats`, `TestWASMFloatArithmetic`,
`TestX86_64Floats`, `TestArm64FloatBitCast`, `TestWASMFloatCasts`)
exercise the portable subset only. Adding tests that assert specific
NaN bit-patterns across backends would contradict this doc — don't.

The `float_to_string_parity` fixture
(`conformance/cases/float_to_string_parity/`) pins the printing
+ round-trip contract above: one program, run across all four backends
under exact-stdout comparison (formatting parity) plus in-program
round-trip-within-tolerance assertions. Extend its value table when the
formatter changes; keep the printed values exactly representable in f32 so
the exact-match stays deterministic (put inexact values through the
round-trip path instead).
