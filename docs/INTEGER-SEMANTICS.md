# Integer semantics

Status: [policy] decided integer semantics.

Fern's integer types (`u8`, `i16`/`u16`, `i32`/`u32`, `i64`/`u64`, and the
target-width `usize`) have **fully portable, never-trapping**
semantics: every integer operation produces the same result on every
backend (`interp`, `arm64`, `arm64-darwin`, `x86_64`, `wasm`) for the
same inputs, and none of them can crash or trap the process. The one
type whose width is the target's is `usize`: it is the same on every
backend of the same pointer width, and its rules are below.

This is the deliberate counterpart to `docs/FLOAT-SEMANTICS.md`: where
the float edges are under-specified, the integer edges are pinned.

## Lossless numeric conversions

An implicit numeric conversion must preserve every source value.
The fixed integer conversions are `i32` to `i64`, `u8` to
`u16`/`i16`/`u32`/`u64`/`i32`/`i64`, `u16` to `u32`/`u64`/`i32`/`i64`, `i16`
to `i32`/`i64`, and `u32` to `u64`/`i64`.
The float conversion is `f32` to `f64`.
Other conversions require an explicit `as` cast.

These rules apply to assignments, arguments, returns, constructor payloads,
struct fields, array literal elements, and operators.
A conversion from a signed integer extends the sign.
A conversion from an unsigned integer fills the added bits with zero.
A mixed integer operation uses the smallest type that holds both operand ranges.
For example, `u8 + i16` uses `i16`, `u8 + i32` uses `i32`, and `u32 + i32` uses `i64`.
There is no lossless common integer type for `u64` and `i32`.

An expression first computes at its own type.
A wider destination then converts that result.
For example, an `i32` addition still wraps at 32 bits before its result converts to `i64`.
Stored arrays and other containers retain their element types.
A new array literal can convert each element before storage.

A cast converts in the same way.
A literal expression computes as `i32`, or as `i64` when one of its literals does not fit `i32`.
Thus `(65536 * 65536) as u64` is 0, and `(300 + 1) as u8` is 45.

## Wrapping arithmetic

`+`, `-`, `*`, and `<<` **wrap** (two's-complement modular arithmetic)
at the operand's width. There is no overflow trap. Unary `-x` is `0 - x`,
so on an unsigned type it wraps too.

```
255u8 + 1   == 0          // wraps at 8 bits
65535u16 + 1 == 0         // wraps at 16 bits
32767i16 + 1 == -32768    // i16
100000 * 100000 == 1410065408   // i32, mod 2^32
-(5 as u32) == 4294967291 // u32, mod 2^32
```

Shift counts are masked to the operand width: a 32-bit (or sub-i32)
shift uses `count & 31`, a 64-bit shift `count & 63`. Right shift `>>`
is arithmetic (sign-propagating) for signed types and logical
(zero-filling) for unsigned types.

```
(0 - 8) >> 33 == -4       // count 33 & 31 == 1; arithmetic shift
4294967288u32 >> 2 == 1073741822   // logical
```

A shift is a mixed integer operation when its operands have different types.
The value and the count convert to their common type, and the shift computes at that type.
Thus `u32 << i32` is an `i64`, and `u8 >> i32` is an `i32`.
The count then masks to the width of the common type.
Cast the count to keep the type of the value:

```
function rotl(x: u32, s: i32): u32 {
  return (x << s as u32) | (x >> (32 - s) as u32);
}
```

For this operation, `rotate_left` of `std/u32` is the better function.

## Bitwise NOT: `~`

`~x` flips each bit of the integer `x`, and its type is the type of `x`. So
`~5` is `-6`, `~0x0fu8` is `240`, and `~0u64` is the largest `u64`. A bare
literal operand is an `i32`: write `~0u8` for a `u8`. `~` takes no boolean
(use `!`) and no float, and the checker reports E009 for each.

The typed lowering writes `~x` as `x ^ (0 - 1)` in the type of `x`. The
subtraction wraps to all ones in each integer type, so no backend has an
operator of its own for `~`. Constant initializers fold it, so
`const MASK: i32 = ~0;` is `-1`.

## `usize` is the pointer width

`usize` is an address-sized unsigned integer: **64 bits on x86-64 and
arm64, 32 bits on wasm32**. Its arithmetic follows every rule in this
document at that width — `+`, `-`, `*` and `<<` wrap modulo
2^64 or 2^32, the orderings, `>>`, `/` and `%` read it unsigned, and a
shift count masks to 63 or 31. It has no negative values: a borrow below
zero wraps to the type's maximum.

```
(0 as usize) - (1 as usize)   == 18446744073709551615   // 64-bit
                              == 4294967295             // wasm32
(4294967295 as usize) + 1     == 4294967296             // 64-bit
                              == 0                      // wasm32
```

A `usize` literal can be anything up to `u64::MAX`; on wasm32 one past
`u32::MAX` does not fit, and a build for that target gives E047 at the
literal if the program reaches it. A cast into
`usize` extends the source to 64 bits by its own signedness and wraps
that to the pointer width. A checked cast (`as? usize`) accepts only
values representable at that width. For example, `4294967296u64 as? usize`
gives `None` on wasm32 and `Some(4294967296usize)` on x86-64 and arm64.
A negative signed value gives `None` at either width.

The interpreters model the pointer width of the machine they run on, as
`target_arch()` answers with it: `internal/oracle/interp` and `fern
-interp` are 64-bit, and the playground's wasm32 build of the
interpreter is 32-bit.

The conformance cases `usize_wraps_at_64_bits` and
`usize_wraps_at_32_bits` pin both widths.

An operator joins `usize` only with a type that `usize` holds on each
target: `usize` itself, or an unsigned type of 32 bits or less. Each
other mix is E009 and needs a cast, as `u64 + i32` does. A pointer
offset is written `p + off as usize`. The conformance cases
`diag_e009_usize_mixed_with_another_integer` and
`usize_mixes_through_an_explicit_cast` pin the rule.

## Division and remainder never trap

`/` and `%` are **total** — defined for every pair of operands,
including a zero divisor and the signed `INT_MIN / -1` overflow. None
of them faults (no `SIGFPE`, no wasm trap):

| expression            | result      |
|-----------------------|-------------|
| `x / 0`               | `0`         |
| `x % 0`               | `x`         |
| `INT_MIN / -1`        | `INT_MIN`   |
| `INT_MIN % -1`        | `0`         |
| everything else       | the usual truncated quotient / remainder |

```
10 / 0   == 0
10 % 0   == 10
(-2147483648) / -1 == -2147483648    // i32 wrap, no overflow trap
(-2147483648) % -1 == 0
```

This is the "well-defined, no exceptions" contract: a Fern program
never aborts on a division edge, so callers don't need to guard
divisors. If you want a different policy (e.g. a sentinel for division
by zero), test the divisor at the source level first. A `const`
initializer is the exception: it is evaluated at compile time, and a zero
divisor there is a compile error (see "Known limitations" below).

### How it's implemented

arm64's `sdiv` / `udiv` already give exactly this (zero divisor → 0,
`INT_MIN / -1` wraps, no trap), so it's the reference. The other
backends match it:

- **interp** returns `0` / the dividend for a zero divisor; Go's `/`
  and `%` already define `INT_MIN / -1`.
- **x86-64** branch-guards `idiv` / `div` (which raise `#DE` on both a
  zero divisor and the `INT_MIN / -1` overflow) so the hardware op
  only runs on operands it can't fault on. A literal divisor needs
  neither guard and takes an unguarded sequence instead — a shift for a
  power of two, otherwise the multiply-high reciprocal at either width —
  in the compiler.
- **wasm** routes `div` / `rem` through guarded runtime helpers
  (`__fern_idiv_*` / `__fern_irem_*`) that sanitise the divisor before
  the trapping instruction and `select` the contract result.

## Saturating arithmetic (opt-in)

`+|`, `-|`, `*|`, and `<<|` are the **saturating** counterparts of `+`,
`-`, `*`, and `<<`: instead of wrapping, they clamp to the operand
type's `[MIN, MAX]`. They are additive surface — the wrapping default
above is unchanged, and a program that never writes `|` after an
arithmetic operator behaves exactly as before.

```
2147483647 +| 1  == 2147483647       // i32 clamps high
(-2147483648) -| 1 == -2147483648    // i32 clamps low
100000 *| 100000 == 2147483647
250u8 +| 10u8    == 255              // clamps at the u8 max
10u8 -| 250u8    == 0                // unsigned clamps low at 0
1 <<| 31         == 2147483647       // i32 shift clamps high
(-2) <<| 31      == -2147483648      // ... and low
(-1) <<| 31      == -2147483648      // exactly MIN: nothing lost
200u8 <<| 1      == 255
3 <<| 32         == 2147483647       // count >= width saturates ...
0 <<| 32         == 0                // ... any non-zero value
```

`<<|` clamps exactly where `<<?` (below) answers `None`: when a shift
count is negative or at least the width, or when the shift loses bits.
A shift loses bits when the shifted-out bits are not all copies of the
sign bit, which is the same as saying `a * 2^n` falls outside `[MIN,
MAX]`. Zero never loses bits, so `0 <<| n` is `0` for every count. The
count is not masked the way `<<` masks it: `3 << 32 == 3`, but
`3 <<| 32` saturates.

The operators sit in the existing arithmetic tiers: `+|` / `-|` bind
like `+` / `-`, `*|` binds like `*`, `<<|` binds like `<<`. They are
**integer-only** — there is no string-concat form (unlike `+`), no
float form (floats already saturate to ±Inf), and no composite
operator overload. `usize` is
rejected (E009): where a usize clamps depends on the target, so the
program names the width it means by casting to `u32` or `u64` first.

Saturation never traps, so the no-exceptions contract above still
holds.

### How it's implemented

There is no saturating IR opcode. The compiler's lowering
(`irtables.sat_binary_ops`) expands each operator to a clamp over
ordinary IR ops, so every backend gets it for free. The oracle
interpreter computes the same clamp directly (`satArith` in
`internal/oracle/interp`). The checked operators (`+?`, `-?`, `*?`) use
the same overflow tests (`irtables.chk_binary_ops`).

An unsigned add or subtract uses a pre-check against MAX or zero:

```
unsigned a +| b →  a > MAX - b ? MAX : a + b
unsigned a -| b →  a < b ? 0 : a - b
```

A signed add or subtract examines the sign of the wrapped result
(`irtables.add_lost`). The result wraps only when its sign is not the sign
of the true result. The direction of the clamp is the sign of `a`:

```
signed a +| b →  ((a ^ s) & (b ^ s)) < 0 ? (a < 0 ? MIN : MAX) : s     (s = a + b)
signed a -| b →  ((a ^ b) & (a ^ s)) < 0 ? (a < 0 ? MIN : MAX) : s     (s = a - b)
```

A 64-bit multiply examines the high half of the full product
(`irtables.mul_lost`). The `mulhi_u` and `mulhi_s` IR ops give that half:
`mulq` and `imulq` on x86-64, `umulh` and `smulh` on arm64, and the
`__fern_mulhi_u64` and `__fern_mulhi_s64` runtime functions on wasm. An
unsigned product overflows when its high half is not zero. A signed
product overflows when its high half is not the sign of its low half
(`hi != lo >> 63`).

A narrower multiply (`i32`, `u32`, `u8`) has no high-half op. It divides:

```
unsigned a *| b →  a != 0 && b > MAX / a ? MAX : a * b
signed            a != 0 && (s / a != b || (a == -1 && b == MIN))   (s = a * b, wrapped)
```

The second signed term is necessary because division is total here.
`MIN / -1` gives `MIN`, so the round trip agrees on that pair although
the product overflows.

`<<|` post-checks too, by shifting the wrapped result back. The test
it uses, `lost`, is the same predicate `<<?` answers `None` on:

```
lost(a, b) ⇔ b < 0 || b >= width || ((a << b) >> b) != a

a <<| b →  !lost(a, b) ? a << b
         : a == 0      ? 0
         : signed && a < 0 ? MIN : MAX
```

`>>` is arithmetic for signed operands and logical for unsigned, so the
round trip restores `a` exactly when the bits shifted out, and for a
signed operand the new sign bit, were all copies of `a`'s sign. Only an
out-of-range count can make `lost` true for `a == 0`, which is why the
clamp needs the zero arm. The round trip is still computed for an
out-of-range count, where `<<` masks it, but its answer is discarded,
and no backend traps on a large shift count. Sub-i32 `u8` is the one
width where the shifted value has to be masked back into its 8 bits
before the round trip runs, since sub-i32 arithmetic otherwise stays in
a 32-bit lane.

### Known limitations

`+|` / `-|` / `*|` / `<<|` are not allowed inside a `const` initializer. Const
folding runs *before* the checker, so the only width available is the one the
declaration writes down — an UNDECLARED const's literal stays polymorphic and
settles at its use site — and a clamp bound cannot be guessed. The compiler
reports ``operator `+|` not allowed in integer constant expressions``.

A declared const's type IS available, and the initializer must stay in it.
Each step of `+`, `-`, `*`, `/`, `<<` and each negation is computed exactly.
A step whose value is outside the declared type is a compile error:
``error[E047]: const W: 255 + 1 does not fit in u8``. A shift count that is
not less than the width of the type is also E047. The same expression as
code wraps, so a `const` and a `let` differ here: the constant has no
run-time value that a reader must predict. `~` and the other bit operators
cannot leave the type. An undeclared const of literals and a `usize` const
still fold in int64 with no check.

A typed operand gives the type of a step, as it does in code: an earlier const
with a type, a literal with a suffix, or a cast. Two integer types that can mix
give their common type. The declared type applies to a step of literals only.
Thus for `const X: i32 = 2147483647;`, `const A: i64 = X + 1;` is E047. The
operands of a comparison and of a cast have their own type in the same way.

A const can cast a number with `as` to each number type. The value is the one
that the same cast gives in code, so a cast does not give E047 when the target
does not hold the value. Its operand obeys the rules above: `(65536 * 65536)
as u64` is E047 in a const, because the product is a step in `i32`. A const of
one literal with no type stays a literal where it is read. After `const C =
256;`, `C as u8` is E047, as `256 as u8` is.

A `/` or `%` whose divisor evaluates to zero in a const initializer is a
compile error, ``error[E093]: const A: division by zero in constant
expression`` (or `modulo by zero`), rather than the `0` or dividend the same
division gives as code. A float `/` by zero is not an error: it folds
to ±Inf or NaN, as `docs/FLOAT-SEMANTICS.md` describes.

## Checked arithmetic (opt-in)

`+?`, `-?`, `*?`, `/?`, `%?`, `<<?`, and `>>?` are the **checked**
counterparts of `+`, `-`, `*`, `/`, `%`, `<<`, and `>>`: they evaluate
to `Some(result)` when the exact result fits the operand type and `None`
on overflow, so overflow becomes a value the caller handles rather than
a silent wrap. `/?` and `%?` additionally return `None` on a zero
divisor and, for signed operands, on the one overflowing division
`MIN / -1`. `<<?` returns `None` when the shift loses bits, which is
when `a * 2^n` does not fit (the `lost` test under the saturating
operators above). Both shifts treat a count that is negative or at
least the width as outside their domain and answer `None`, the way `/?`
treats a zero divisor, so `0 <<? 32` is `None` even though `0 << n` is
`0` for every `n`. Also additive surface — a program that never writes
`?` after an arithmetic operator is unchanged.

```
2147483647 +? 1  == None          // i32 overflows high
40 +? 2          == Some(42)       // fits
250u8 +? 10u8    == None           // u8 overflows
10u8 -? 250u8    == None           // unsigned borrow
84 /? 0          == None           // zero divisor, no trap
(-2147483648) /? -1 == None        // signed MIN / -1 overflow
85 %? 43         == Some(42)
1 <<? 32         == None           // shift count >= width
255u8 <<? 1      == None           // the top bit is shifted out
127u8 <<? 1      == Some(254)
1073741824 <<? 2 == None           // 2^32 does not fit i32
1 <<? 31         == None           // 2^31 does not fit i32 either
(-1) <<? 31      == Some(-2147483648)
256 >>? 4        == Some(16)
```

A right shift cannot overflow: `a >> n` is `a` divided by `2^n` rounded
toward negative infinity, and that always fits the type. Discarding the
low bits is what `>>` is for, so `>>?` answers `None` only for an
out-of-range count. For the same reason there is no `>>|`: with nothing
to clamp, it would differ from `>>` only on an out-of-range count, and
`>>?` already reports that case.

They sit in the same arithmetic tiers as the wrapping and saturating
operators: `+?` / `-?` bind like `+` / `-`, `*?` / `/?` / `%?` bind
like `*` / `/` / `%`, `<<?` / `>>?` bind like `<<` / `>>`. They
are **integer-only** — no string or float form, no composite overload —
and `usize` is rejected (E009), as for the saturating operators: whether
a usize overflows depends on the target. The result composes with the postfix `?`
operator, so `(a +? b)?` propagates `None` out of an `Option`-returning
function. The trailing `?` never collides with the postfix try `?`: it
only follows an arithmetic operator, never a completed operand.

Checked arithmetic never traps — `None` is a value — so the no-exceptions
contract above still holds. `+?` / `-?` / `*?` / `<<?` / `>>?` are the
operator form of the `checked_add` / `checked_sub` / `checked_mul` /
`checked_shl` / `checked_shr` stdlib methods, the way `+|` / `-|` / `*|`
are the operator form of `saturating_*`.

### How it's implemented

There is no checked IR opcode. The Go oracle's checker desugars `a +? b`
(`buildCheckedLowered`, spliced in via `Binary.CheckedLowered`) to an
`Option`-yielding block-expr — `{ let l = a; let r = b; let s = a <op> b;
if (overflowed) { None } else { Some(s) } }` — so the oracle interpreter
evaluates it through the ordinary `Option` / `if` / wrapping-arithmetic
paths. The self-host compiler, whose IR-subset has no
block-expression node, emits the same shape directly in
`irtables.chk_binary_ops`: the overflow predicate is exactly the clamp
condition `sat_binary_ops` tests (`chk_overflow`), OR'd across the two
saturation directions, and the outcome is `op_opt_none` / `op_opt_make`
instead of the clamp. The `Option` rides a default pointer slot (i32 on
wasm, 64-bit on the register backends).

The overflow predicate reads back the wrapped result rather than
comparing against literals, so the unsigned MAX — unrepresentable as a
signed literal — never has to appear:

```
unsigned a +? b  overflowed ⇔ s < a                       (carry out)
unsigned a *? b  overflowed ⇔ a != 0 && s / a != b
signed   a +? b  overflowed ⇔ (a^b) >= 0 && (s^a) < 0     (oracle desugar)
signed   a *? b  overflowed ⇔ a != 0 && (s / a != b || (a == -1 && b == MIN))
         a /? b  failed     ⇔ b == 0 || (signed && a == MIN && b == -1)
         a <<? b failed     ⇔ b >= width || (signed && b < 0) || (s >> b) != a
         a >>? b failed     ⇔ b >= width || (signed && b < 0)
```

The signed `*?` division round-trip agrees spuriously on exactly the
`(-1, MIN)` pair (`MIN / -1 == MIN` because division is total), so that
pair is added back explicitly. `/?` / `%?` share the failure predicate
above; on the self-host IR path their division is emitted only on the
`Some` branch, where the divisor is provably non-zero (and not `MIN / -1`)
so the raw op can't trap.

The remaining overflow discipline from #5542 — the `overflowing_*`
(result, overflowed) pair — has no operator form: `std/i32`, `std/i64`,
`std/u32` and `std/u64` carry `overflowing_add` / `overflowing_sub` /
`overflowing_mul` / `overflowing_div` / `overflowing_rem` (returning
`(T, bool)`) as methods only.

Those same modules also carry the full checked family — `checked_add` /
`checked_sub` / `checked_mul` / `checked_div` / `checked_rem` /
`checked_pow` / `checked_shl` / `checked_shr`, all returning `Option[T]`
— alongside the `saturating_*` method forms. The operators above spell
the seven binary cases (`+? -? *? /? %? <<? >>?`; `checked_shl` /
`checked_shr` take an `i32` count and return exactly what `<<?` / `>>?`
return); `checked_pow` and the
unary `checked_neg` / `checked_abs` stay method-only. There is still no
aborting-on-overflow build mode, so the never-trapping contract at the
top of this document holds unconditionally.

## Conversions

An integer cast to a narrower type retains the low destination-width bits.
A cast to a wider type extends by the source's signedness: a signed source
extends its sign bit, and an unsigned source fills the added bits with zero.
The destination then interprets those bits at its own signedness.
For example, `-1i32 as u64` is `18446744073709551615u64`, while
`4294967295u32 as i64` is `4294967295i64`.

See `docs/FLOAT-SEMANTICS.md` for float and integer conversions.
These rules are portable across backends.

`x as? T` is the checked integer conversion, the `as` member of the
`?` operator family: `Some(x as T)` when `T` holds the value exactly,
`None` when it does not — out of range, or negative going to an
unsigned type.

```
200 as? u8        == Some(200)
300 as? u8        == None
(0 - 1) as? u32   == None        // negative into an unsigned type
3000000000u32 as? i32 == None
```

`x as? char` is the checked conversion from each integer type to `char`:
`Some` when `x` is a Unicode scalar value, and `None` when `x` is
negative, a surrogate (`0xD800..0xDFFF`), or above `0x10FFFF`. The
source is not narrowed first, so `4294967361i64 as? char` is `None`.

## Testing

The cross-backend differential harness
`internal/testing/e2e/numeric_property_test.go` generates random programs over
the whole integer matrix (every width × signedness × operator,
including the division edges above) and asserts the interpreter and
every codegen backend agree. `TestNumericProperty_Regressions` pins
the specific edge programs; `FuzzNumericProperty` is the deeper search.

`TestSelfHostIntegerEdgeMatrix` (`internal/testing/e2ecompiler`) is the
deterministic half. For each integer type it takes the numbers at the two
ends of the type, the numbers next to them, and the shift counts at and next
to the width. It applies each operator to each pair: the wrapping
operators, the saturating operators, the checked operators, `as` and `as?`.
The compiler's interpreter, x86-64, arm64 and wasm must print the same
results. Each result is computed two times, from operands that the compiler
cannot see and from operands that it can fold, and the two must be equal.
For `usize` arithmetic on wasm32, the matrix uses the interpreter’s `u32`
results for the same operands. Casts from `usize` use inputs that fit in
32 bits and are compared across all targets.

The conformance cases also check specific results independently of agreement
between backends. `integer_conversion_boundaries` checks sign extension,
zero extension, narrowing, and values on either side of a checked cast's
limit. `int_saturating_product_of_wide_operands` includes the regression
where multiplying two maximum `u32` values saturated to zero in the
interpreter. Its expected result is `4294967295`. The two
`usize_wraps_at_*` cases check casts *to* the pointer width against separate
expected outputs for 32-bit and 64-bit targets.
