package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The parser stores a literal's bits once. An integer literal that the
// parser or the checker settles to a float must get its bits at that point.
var interpFloatLiteralCases = []struct {
	name string
	src  string
}{
	{"decimal", "function main(): i32 {\n  let x: f64 = 0.1 + 0.2;\n  if (x == 0.3 || x < 0.3) { return 1; }\n  if (1.6666666666666602e-01 * 3.0 < 0.49) { return 2; }\n  return 7;\n}\n"},
	{"integer-settled-to-f64", "function half(x: f64): f64 { return x / 2.0; }\nfunction main(): i32 {\n  let x: f64 = 3;\n  if (x != 3.0 || half(5) != 2.5) { return 1; }\n  return 7;\n}\n"},
	{"integer-settled-to-f32", "function main(): i32 {\n  let x: f32 = 2;\n  let y: f32 = 0.1;\n  if (x + y < 2.09 || x + y > 2.11) { return 1; }\n  return 7;\n}\n"},
	{"negative-and-exponent", "function main(): i32 {\n  let x: f64 = -2.5e-3;\n  if (x * 1000.0 != -2.5) { return 1; }\n  return 7;\n}\n"},
	{"integer-radix-and-sign", "function main(): i32 {\n  let h = 0x2A;\n  let b = 0b101;\n  let n = -17;\n  if (h != 42 || b != 5 || n + 17 != 0 || 0XfF != 255) { return 1; }\n  return 7;\n}\n"},
	{"integer-widths", "function main(): i32 {\n  let big: i64 = 5000000000;\n  let u = 200u8;\n  let w = 0x7fffffffffffffffi64;\n  if (big / 1000000000i64 != 5i64 || u as i32 != 200 || w - 0x7ffffffffffffffei64 != 1i64) { return 1; }\n  return 7;\n}\n"},
	{"integer-const-fold", "const K: i32 = 6 * 7;\nfunction main(): i32 {\n  let a = [1, 2, 3];\n  if (K != 42 || a[2 - 1] != 2 || 1000000 * 3 != 3000000) { return 1; }\n  return 7;\n}\n"},
	{"tuple-value-block-widths", "function pick(c: boolean): (f32, (f64, i64)) {\n  return if (c) { (2, (3, 4)) } else { (6, (7, 8)) };\n}\nfunction main(): i32 {\n  let a = pick(true);\n  let b = pick(false);\n  if ((a.0 as f64) + 0.5 != 2.5 || a.1.0 + 0.5 != 3.5 || a.1.1 != 4i64) { return 1; }\n  if ((b.0 as f64) + 0.5 != 6.5 || b.1.0 + 0.5 != 7.5 || b.1.1 != 8i64) { return 2; }\n  return 7;\n}\n"},
	{"generic-call-literal-beside-float", "function first[T](a: T, b: T): T { return a; }\nfunction main(): i32 {\n  if (first(2, 2.5) / 4.0 != 0.5) { return 1; }\n  let f = first(2, 2.5f32);\n  if (f / 4.0f32 != 0.5f32) { return 2; }\n  return 7;\n}\n"},
	{"nested-struct-literal-beside-float", "struct Box[T] {\n  v: T,\n}\nstruct W[T] {\n  b: Box[T],\n  c: T,\n}\nfunction main(): i32 {\n  let t = W { b: Box { v: 2 }, c: 2.5 };\n  if (t.b.v / 4.0 != 0.5) { return 1; }\n  let u = W { b: Box { v: 2 }, c: 2.5f32 };\n  if (u.b.v / 4.0f32 != 0.5f32) { return 2; }\n  let y = W { b: Box { v: 2 }, c: 2.5 }.b.v;\n  let half = y / 4.0;\n  if (half != 0.5) { return 3; }\n  let i = W { b: Box { v: 2 }, c: 3 };\n  if (i.b.v + i.c != 5) { return 4; }\n  return 7;\n}\n"},
	{"nested-struct-literal-argument-beside-float", "struct Box[T] {\n  v: T,\n}\nstruct W[T] {\n  b: Box[T],\n  c: T,\n}\nfunction part[T](b: Box[T], c: T): T { return b.v; }\nfunction whole[T](w: W[T]): T { return w.b.v; }\nfunction main(): i32 {\n  let p = part(Box { v: 2 }, 2.5);\n  let hp = p / 4.0;\n  if (hp != 0.5) { return 1; }\n  let q = part(Box { v: 2 }, 2.5f32);\n  let hq = q / 4.0f32;\n  if (hq != 0.5f32) { return 2; }\n  let w = whole(W { b: Box { v: 2 }, c: 2.5 });\n  let hw = w / 4.0;\n  if (hw != 0.5) { return 3; }\n  if (part(Box { v: 2 }, 3) != 2) { return 4; }\n  return 7;\n}\n"},
	{"tuple-value-block-nonnumeric", "function pick(c: boolean): (string, boolean) {\n  return match (c) { true => (\"yes\", true), false => (\"no\", false) };\n}\nfunction main(): i32 {\n  let a = pick(true);\n  let b = pick(false);\n  if (a.0 != \"yes\" || !a.1 || b.0 != \"no\" || b.1) { return 1; }\n  return 7;\n}\n"},
}

var interpCachedLiterals = []string{"1.0", "1.6666666666666602e-01", "41", "0x2A", "0b101"}

func cachedLiteralProbe(literal string) string {
	return "function main(): i32 {\n  return " + literal + ";\n}\n"
}

func TestSelfHostInterpFloatLiteral(t *testing.T) {
	native := runtime.GOOS == "darwin" && runtime.GOARCH == "arm64"

	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/interp_run.fern", "drivers/interp_float_cache_run.fern")

	var driverBin string
	var cacheBin string
	var runner []string
	if native {
		driverBin = buildSelfHostBinArm64Darwin(t, dir, "drivers/interp_run.fern", "interp_run")
		cacheBin = buildSelfHostBinArm64Darwin(t, dir, "drivers/interp_float_cache_run.fern", "interp_float_cache_run")
	} else {
		gcc, r := x86_64Tooling(t)
		runner = r
		driverBin = buildSelfHostBin(t, gcc, dir, "drivers/interp_run.fern", "interp_run")
		cacheBin = buildSelfHostBin(t, gcc, dir, "drivers/interp_float_cache_run.fern", "interp_float_cache_run")
	}
	interpBin := buildLangBinForInterp(t)

	for _, tc := range interpFloatLiteralCases {
		t.Run(tc.name, func(t *testing.T) {
			want := interpExit(t, interpBin, tc.src)
			if want != 7 {
				t.Fatalf("native interp oracle exited %d, want 7 — the case itself is wrong, not the self-host engine", want)
			}
			if got := runDriverExit(t, runner, driverBin, []byte(tc.src)); got != want {
				t.Errorf("self-host interp exited %d, want %d (native interp oracle)", got, want)
			}
		})
	}

	// Different text must not replace the bits that the parser cached.
	// A control interpreter that parses the text again returns zero here.
	for _, literal := range interpCachedLiterals {
		t.Run("cached-bits/"+literal, func(t *testing.T) {
			if got := runDriverExit(t, runner, cacheBin, []byte(cachedLiteralProbe(literal))); got != 7 {
				t.Fatalf("cached-bit probe exited %d, want 7", got)
			}
		})
	}

	// Keep the repeated-evaluation workload without a wall-clock gate.
	loop := func(lit string) {
		src := fmt.Sprintf("function main(): i32 {\n  let s: f64 = 0.0;\n  let i = 0;\n  while (i < 20000) { s = s + %s; i = i + 1; }\n  if (s <= 0.0) { return 1; }\n  return 7;\n}\n", lit)
		if got := runDriverExit(t, runner, driverBin, []byte(src)); got != 7 {
			t.Fatalf("loop over %s exited %d, want 7", lit, got)
		}
	}
	loop("1.0")
	loop("1.6666666666666602e-01")

	t.Run("reparse-control", func(t *testing.T) {
		// Change only the temporary interpreter copy. The same probe must fail.
		path := filepath.Join(dir, "interp.fern")
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		const cached = "v_float(f64_from_bits(n.bits))"
		if strings.Count(string(src), cached) != 1 {
			t.Fatal("expected one cached float evaluation in the interpreter")
		}
		const cachedInt = "box_i64(n.bits)"
		if strings.Count(string(src), cachedInt) != 1 {
			t.Fatal("expected one cached integer evaluation in the interpreter")
		}
		const cachedI32 = "v_int(n.bits as i32)"
		if strings.Count(string(src), cachedI32) != 1 {
			t.Fatal("expected one cached i32 evaluation in the interpreter")
		}
		control := strings.Replace(string(src), cached, "v_float(f64_from_bits(util.parse_f64_bits(n.text)))", 1)
		control = strings.Replace(control, cachedInt, "box_i64(util.lit_to_i64(n.text))", 1)
		control = strings.Replace(control, cachedI32, "v_int(util.lit_to_i64(n.text) as i32)", 1)
		if err := os.WriteFile(path, []byte(control), 0o644); err != nil {
			t.Fatal(err)
		}
		var controlBin string
		if native {
			controlBin = buildSelfHostBinArm64Darwin(t, dir, "drivers/interp_float_cache_run.fern", "interp_float_reparse_control")
		} else {
			gcc, _ := x86_64Tooling(t)
			controlBin = buildSelfHostBin(t, gcc, dir, "drivers/interp_float_cache_run.fern", "interp_float_reparse_control")
		}
		for _, literal := range interpCachedLiterals {
			if got := runDriverExit(t, runner, controlBin, []byte(cachedLiteralProbe(literal))); got != 3 {
				t.Fatalf("reparse control for %s exited %d, want cached-bit mismatch 3", literal, got)
			}
		}
	})
}
