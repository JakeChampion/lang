package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each function shifts the lanes of its argument by a constant, and var
// shifts by a count that the compiler does not know. main checks lanes of
// each result, with counts above the lane width also.
const laneShiftByConstantProg = `@noinline function shr2(v: u8x16): u8x16 { return __u8x16_shr(v, 2); }
@noinline function shl4(v: u8x16): u8x16 { return __u8x16_shl(v, 4); }
@noinline function sar3(v: i8x16): i8x16 { return __i8x16_shr(v, 3); }
@noinline function w5(v: u16x8): u16x8 { return __u16x8_shl(v, 5); }
@noinline function q7(v: i32x4): i32x4 { return __i32x4_shr(v, 7); }
@noinline function var(v: u8x16, n: i32): u8x16 { return __u8x16_shr(v, n); }
@noinline function l9(v: u64x2): u64x2 { return __u64x2_shr(v, 9); }
@noinline function sl63(v: u64x2): u64x2 { return __u64x2_shl(v, 63); }
@noinline function sa5(v: i64x2): i64x2 { return __i64x2_shr(v, 5); }
@noinline function lvar(v: i64x2, n: i32): i64x2 { return __i64x2_shr(v, n); }
function main(): i32 {
  let v = __u8x16_of(255 as u8, 1 as u8, 128 as u8, 77 as u8, 255 as u8, 1 as u8, 128 as u8, 77 as u8, 255 as u8, 1 as u8, 128 as u8, 77 as u8, 255 as u8, 1 as u8, 128 as u8, 200 as u8);
  if (__u8x16_lane(shr2(v), 0) != 63 as u8 || __u8x16_lane(shr2(v), 2) != 32 as u8 || __u8x16_lane(shr2(v), 15) != 50 as u8) { return 1; }
  if (__u8x16_lane(shl4(v), 0) != 240 as u8 || __u8x16_lane(shl4(v), 1) != 16 as u8 || __u8x16_lane(shl4(v), 3) != 208 as u8) { return 2; }
  let s = __i8x16_of(-128, 127, -1, 8, -128, 127, -1, 8, -128, 127, -1, 8, -128, 127, -1, -9);
  if (__i8x16_lane(sar3(s), 0) != -16 || __i8x16_lane(sar3(s), 1) != 15 || __i8x16_lane(sar3(s), 2) != -1 || __i8x16_lane(sar3(s), 15) != -2) { return 3; }
  let w = __u16x8_of(1, 2, 3, 4, 5, 6, 7, 65535);
  if (__u16x8_lane(w5(w), 0) != 32 || __u16x8_lane(w5(w), 7) != 65504) { return 4; }
  let q = __i32x4_of(-1024, 1024, -1, 2147483647);
  if (__i32x4_lane(q7(q), 0) != -8 || __i32x4_lane(q7(q), 1) != 8 || __i32x4_lane(q7(q), 2) != -1 || __i32x4_lane(q7(q), 3) != 16777215) { return 5; }
  if (__u8x16_lane(var(v, 2), 0) != 63 as u8 || __u8x16_lane(var(v, 10), 0) != 63 as u8) { return 6; }
  if (__u8x16_lane(__u8x16_shr(v, 10), 0) != 63 as u8 || __u8x16_lane(__u8x16_shl(v, 8), 1) != 1 as u8) { return 7; }
  let u = __u64x2_of(18446744073709551615 as u64, 512 as u64);
  if (__u64x2_lane(l9(u), 0) != 36028797018963967 as u64 || __u64x2_lane(l9(u), 1) != 1 as u64) { return 8; }
  if (__u64x2_lane(sl63(u), 0) != 9223372036854775808 as u64 || __u64x2_lane(sl63(u), 1) != 0 as u64) { return 9; }
  let sv = __i64x2_of(-1024, 1024);
  if (__i64x2_lane(sa5(sv), 0) != -32 || __i64x2_lane(sa5(sv), 1) != 32) { return 10; }
  if (__i64x2_lane(lvar(sv, 3), 0) != -128 || __i64x2_lane(lvar(sv, 67), 1) != 128) { return 11; }
  return 0;
}
`

// A lane shift by a constant has its count in the instruction, on x86-64
// and on arm64. On x86-64, lanes of 8 bits take the shift of 16 bits and
// one mask of constant bytes, which is a row of read-only data. The signed
// shift of lanes of 64 bits on x86-64 is the shift that fills with zeros,
// between two changes by the sign of each lane.
func TestSelfHostLaneShiftByConstant(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneShiftByConstantProg), 0o644); err != nil {
		t.Fatal(err)
	}
	asm, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(asm)
	for name, want := range map[string]string{
		"shr2": "vpsrlw $2, ",
		"shl4": "vpsllw $4, ",
		"w5":   "vpsllw $5, ",
		"q7":   "vpsrad $7, ",
		"l9":   "vpsrlq $9, ",
		"sl63": "vpsllq $63, ",
		"sa5":  "vpsrlq $5, ",
	} {
		body := tailCallBody(t, text, name)
		if !strings.Contains(body, want) {
			t.Errorf("%s has no %q:\n%s", name, want, body)
		}
		if strings.Contains(body, "%xmm2, %xmm") && name != "shr2" && name != "shl4" {
			t.Errorf("%s takes its count from a register:\n%s", name, body)
		}
		if byteLanes := name == "shr2" || name == "shl4"; byteLanes != strings.Contains(body, "(%rip), %xmm0, ") || strings.Contains(body, "vpbroadcastb") {
			t.Errorf("%s: only a shift of byte lanes takes a mask, and the mask is a row of read-only data:\n%s", name, body)
		}
	}
	// The count of var is in a register, so its mask is a shift of ones.
	if body := tailCallBody(t, text, "var"); !strings.Contains(body, "vpcmpeqb") {
		t.Errorf("var has no mask from a shift of ones:\n%s", body)
	}
	for _, name := range []string{"sa5", "lvar"} {
		if body := tailCallBody(t, text, name); !strings.Contains(body, "vpcmpgtq") || strings.Count(body, "vpxor") != 3 {
			t.Errorf("%s takes no sign mask, or does not change its lanes by it twice:\n%s", name, body)
		}
	}
	if body := tailCallBody(t, text, "lvar"); !strings.Contains(body, "vpsrlq %xmm2, ") {
		t.Errorf("lvar does not take its count from a register:\n%s", body)
	}
	// On arm64 each shift by a constant is one instruction.
	arm, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"shr2": "ushr v",
		"shl4": "shl v",
		"sar3": "sshr v",
		"w5":   "shl v",
		"q7":   "sshr v",
		"var":  "ushl v",
		"l9":   "ushr v",
		"sl63": "shl v",
		"sa5":  "sshr v",
		"lvar": "sshl v",
	} {
		body := tailCallBody(t, string(arm), name)
		if !strings.Contains(body, want) || name != "var" && name != "lvar" && strings.Contains(body, "dup ") {
			t.Errorf("arm64 %s has no %q, or it takes its count from a register:\n%s", name, want, body)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, laneShiftByConstantProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
	}
}
