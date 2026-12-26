package e2e

import "testing"

// productShiftSrc multiplies a value by a power of two, with the constant on
// each side and at each width. Each product wraps as a multiply does.
const productShiftSrc = `@noinline function left(i: i32): i32 { return 2 * i; }
@noinline function right(i: i32): i32 { return i * 8; }
@noinline function top(i: i32): i32 { return 1073741824 * i; }
@noinline function wide(i: i64): i64 { return 8 * i; }
@noinline function wide_top(i: i64): i64 { return i * 4611686018427387904; }
@noinline function byte(b: u8): u8 { return 4 * b; }
@noinline function short(i: i16): i16 { return i * 256; }
@noinline function word(b: u32): u32 { return 16 * b; }
@noinline function word_top(b: u32): u32 { return b * 2147483648; }
@noinline function long(b: u64): u64 { return 2 * b; }
@noinline function sum(a: i64, b: i64): i64 { return a + 4 * b; }
@noinline function sum32(a: i32, b: i32): i32 { return a + 4 * b; }

function main(): i32 {
  if (left(1073741825) != -2147483646 || left(-5) != -10) { return 1; }
  if (right(-5) != -40 || right(536870913) != 8) { return 2; }
  if (top(3) != -1073741824 || top(4) != 0) { return 3; }
  if (wide(-7) != -56 || wide(2305843009213693953) != 8) { return 4; }
  if (wide_top(3) != -4611686018427387904 || wide_top(4) != 0) { return 5; }
  if (byte(200) != 32) { return 6; }
  if (short(300) != 11264) { return 7; }
  if (word(268435457) != 16) { return 8; }
  if (word_top(3) != 2147483648) { return 9; }
  if (long(9223372036854775809) != 2) { return 10; }
  if (sum(1, -3) != -11) { return 11; }
  if (sum32(1, 536870912) != -2147483647 || sum32(-1, 3) != 11) { return 12; }
  return 42;
}
`

func TestProductOfPowerOfTwo(t *testing.T) {
	runs := map[string]func(*testing.T, string) int{
		"interp":           runInterpExit,
		"self-host-interp": func(t *testing.T, src string) int { _, code := runSelfHostInterp(t, src); return code },
		"x86-64":           func(t *testing.T, src string) int { _, code := compileAndRunX86_64(t, src); return code },
		"arm64":            func(t *testing.T, src string) int { _, code := compileAndRunArm64(t, src); return code },
		"wasm":             compileAndRunWasmbinMain,
	}
	for name, run := range runs {
		t.Run(name, func(t *testing.T) {
			if got := run(t, productShiftSrc); got != 42 {
				t.Fatalf("%s: got %d, want 42", name, got)
			}
		})
	}
}
