# 2026-12-24 — a body no larger than its call is not held to the caller's budget

`seminline.splice_calls`, `splice_round`, `no_larger_than_its_call`. Against
2026-10-30-a, which splices a body of at most 4 instructions, and
2026-10-13-e, which lets a box-saving splice through at any caller size.
Issue #21154.

## The shape

`std/simd.with_u8x16` is a wrapper around one builtin:

```fern
pub function with_u8x16(own bytes: u8[], offset: i32, value: u8x16): u8[] {
  return __u8x16_with(bytes, offset, value);
}
```

`vision.Levels.mask` calls it in a loop, one time for each 16 pixels. A
scanner calls `mask` one time, so `mask` is spliced into the scanner. In the
same round, the wrapper is spliced into `mask`, but the scanner gets the body
of `mask` from before that splice. The scanner then has the call to the
wrapper in its own body.

When the entry function of the scanner is larger than `max_caller_insts`
(1,500), `splice_round` does not examine it again, and `splice_calls` refuses
each callee. The call to the wrapper stays in the loop. The rounds of
`grown_tiny` go through the same two tests, so they do not take it.

A wrapper with scalar parameters and a scalar result does not show this. A
different rule takes that shape at each caller size.

## The rule

A straight body of at most `max_tiny_insts` (4) instructions is no larger
than the call to it. The splice does not make the caller larger, so the
budget of the caller has nothing to hold. `splice_round` examines a caller of
each size when one of its ready callees has such a body, and `splice_calls`
lets that callee through. A larger callee of the same caller is still held to
the budget.

## Measurement

x86-64, instructions from callgrind. The compiler is `bin/fern` of `make
build`: `compiler/fern.fern` compiled by the compiler that the pin built.

| | Before | After |
|---|--:|--:|
| `bin/fern`, bytes | 40,004,736 | 40,001,808 |
| Compile of `tests/stdlib/qr_scan_test.fern` | 4,549,415,025 | 4,549,788,262 |
| `std/aztec/scan`, blank picture of 1280 by 720 | 9,118,288 | 6,590,634 |
| `std/aztec/scan`, page of text of 1280 by 720 | 31,330,279 | 28,930,249 |
| `tests/stdlib/datamatrix_scan_test.fern` | 3,322,582,207 | 3,322,582,207 |
| `tests/stdlib/qr_scan_test.fern` | 1,400,675,260 | 1,400,675,260 |

The two test programs have the same bytes before and after: their entry
functions are below the budget.

## Guard

`TestSelfHostInlineIntoLargeCaller` has a caller of 400 statements and a loop
that calls a wrapper with an `own` array parameter. The wrapper must not be a
call in the caller, on x86-64 and on arm64. A second callee that is larger
than its call must stay a call. Without the rule, the test fails on the
wrapper.
