# Number parsers and integer formats

Status: [reference] Typed numeric conversion and integer formats.

Import `std/number_parse`. It has two methods of `str`:

```fern
import "std/number_parse";

let count = text.parse[i32]()?;
let mask = text.parse_radix[u8](16)?;
```

An owned string borrows automatically.
The parsers do not trim whitespace or accept digit separators.

| Method | Types |
|---|---|
| `text.parse[T]()` | Each type with `number_parse.Number`: `i16`, `i32`, `i64`, `u8`, `u16`, `u32`, `u64`, `usize`, `f32` and `f64` |
| `text.parse_radix[T](radix)` | Each type with `number_parse.Integer`: the same integer types |

A destination of type `Result[T, number_parse.ParseNumberError]` also gives `T`, so `text.parse()` is sufficient there.
A program can declare `number_parse.Number` for its own type.

The return type is `Result[T, number_parse.ParseNumberError]`.
The error implements `std/error.Error` and `core/cmp.Display`.

| Error | Meaning |
|---|---|
| `EmptyInput` | The input contains no bytes. |
| `InvalidDigit(offset)` | A byte is invalid, or a required digit is missing at the end offset. |
| `OutOfRange` | The finite value exceeds the result type's range. |
| `InvalidRadix(radix)` | The radix is outside 2 through 36. |

Integer parsers accept an initial plus sign.
Signed parsers also accept a minus sign. Unsigned parsers reject a minus sign. They also reject negative zero.

Radix digits are ASCII and case-insensitive. Prefixes such as `0x` are rejected.
The `usize` range follows the target: 32 bits on WASI and 64 bits on native targets.

Float parsers accept decimal digits, a decimal point, and an optional decimal exponent.
They return the nearest representable value with ties to even.
The f32 parser checks the exact decimal at exact midpoints between adjacent binary32 values.
Negative zero and negative underflow keep their sign.

Case-insensitive `NaN`, `inf`, and `infinity` accept either sign.
Finite overflow reports an error. Explicit infinity succeeds.

With `std/string`, `s.is_int()` is true exactly when `s.parse[i32]()` succeeds.
The `s.is_float()` predicate follows `s.parse[f64]()` in the same way.
Both predicates include the parser's range checks.

Every integer width provides `to_string_radix`, `to_hex`, `to_binary`, and `to_oct`.
The radix formatter accepts 2 through 36 and returns an empty string for an invalid radix.
Digits are lowercase. A negative value has an initial minus sign and magnitude digits.

The `to_string_padded(width)` formatter includes the sign in the width and inserts zeroes after it.
The `to_string_with_sep(separator)` formatter groups decimal digits in threes from the right.
It preserves all bytes of a Unicode separator.
