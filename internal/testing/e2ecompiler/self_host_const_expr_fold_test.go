package e2ecompiler

import (
	"os/exec"
	"strings"
	"testing"
)

var constExprFoldCases = []struct {
	name string
	main string
}{
	{"nested-i32", `function main(): i32 { return 1 + 2 * 3; }`},
	{"nested-deeper", `function main(): i32 { return (1 + 2) * (3 + 4) - 4; }`},
	{"i32-wraps-at-32-bits", `function main(): i32 { let x: i32 = 2147483647 + 1; if (x < 0) { return 11; } return 1; }`},
	{"u8-masks", `function main(): i32 { let a: u8 = 255 as u8; let b: u8 = a + (1 as u8); return (b as i32) + 5; }`},
	{"u8-mul-masks", `function main(): i32 { let a: u8 = 16 as u8; let b: u8 = a * (17 as u8); return (b as i32) + 3; }`},
	{"u32-max-survives", `function main(): i32 { let x: u32 = 4294967295 as u32; let y: u32 = x + (1 as u32); return (y as i32) + 7; }`},
	{"u32-wraps-at-32-bits", `function main(): i32 { let x: u32 = 4294967290 as u32; let y: u32 = x + (10 as u32); return (y as i32) + 13; }`},
	{"u32-positive-folds", `function main(): i32 { let x: u32 = (3 + 4) as u32; return (x as i32) * 2; }`},
	{"i64-extend-refused", `function main(): i32 { let a: i64 = (1 + 2 * 3) as i64; return (a as i32) + 1; }`},
	{"u64-extend-refused", `function main(): i32 { let a: u64 = (1 + 2 * 3) as u64; return (a as i32) + 2; }`},
	{"i64-narrow-refused", `function main(): i32 { let a: i64 = 9 as i64; let b: i32 = a as i32; return b + 3; }`},
	{"shl-folds", `function main(): i32 { return (1 << 3) + (2 << 2); }`},
	{"and-negative-mask", `function main(): i32 { let a: i32 = -2147483647; let b: i32 = -2; if ((a & b) == -2147483648) { return 7; } return 1; }`},
	{"or-high-bit", `function main(): i32 { let a: i32 = -2147483648; let b: i32 = 1; if ((a | b) == -2147483647) { return 7; } return 1; }`},
	{"xor-high-bit", `function main(): i32 { let a: i32 = -2147483647; let b: i32 = -2147483648; return (a ^ b) + 6; }`},
	{"usize-round-up", `function four(): usize { 4 } function up(n: usize, al: usize): usize { (n + al - 1) / al * al } function main(): i32 { return up(four() + 1, 8) as i32 + up(9, four()) as i32; }`},
	{"usize-compares", `function four(): usize { 4 } function main(): i32 { let x: usize = 1; if four() > x { x = four(); } return x as i32 + 3; }`},
	{"u32-below-zero", `function main(): i32 { let a: u32 = 3; let b: u32 = 5; let c = a - b; if c > a { return (c / 1000000000) as i32 + 7; } return 1; }`},
	{"u64-high-bit", `function main(): i32 { let a: u64 = 1; let b: u64 = 2; let c = a - b; if c > b && c / b == 9223372036854775807 && c % 10 == 5 { return 7; } return 1; }`},
	{"u32-above-i32", `function main(): i32 { let a: u32 = 4000000000; let b: u32 = 2; if a > b && a / b == 2000000000 && a * b == 3705032704 { return 7; } return 1; }`},
	{"u32-product-past-i32", `function main(): i32 { let a: u32 = 2000000000; let b: u32 = 2; let c = a * b; if c > a && c / b == a { return 7; } return 1; }`},
	{"i64-negative-division", `function main(): i32 { let a: i64 = -7; let b: i64 = 2; if a / b == -3 && a % b == -1 && a < b && 7i64 / -2i64 == -3i64 { return 7; } return 1; }`},
	{"i64-past-i32", `function main(): i32 { let a: i64 = 2147483647; let b: i64 = 3; if a + b == 2147483650 && a * b / b == a && a - b - a == -3 { return 7; } return 1; }`},
	{"i32-division", `function main(): i32 { let a = 17; let b = 5; let c = -17; return a / b * 10 + a % b + c / b + c % b; }`},
	{"division-by-zero", `function main(): i32 { let a = 7; let z = 0; let w: usize = 7; let y: usize = 0; return a / z + (w / y) as i32 + 9; }`},
	{"not-boundaries", `function main(): i32 { let a: i32 = -2147483648; let b: i32 = 2147483647; if (~a == b && ~b == a && ~0 == -1 && ~-1 == 0) { return 7; } return 1; }`},
}

// A mask decides several branches across a join and a loop (#14926).
const constMaskBranches = `
@noinline function kernel[const MODE: i32](n: i32): i32 {
  let positive = (MODE & 1) != 0;
  let end = if (positive) { n / 2 } else { n };
  let sum = 0;
  let i = 0;
  while (i < end) {
    if (positive) { sum += i; } else { sum -= i; }
    sum += if (positive) { 1 } else { 2 };
    i += 1;
  }
  return sum;
}
@noinline function dynamic(n: i32, positive: bool): i32 {
  let end = if (positive) { n / 2 } else { n };
  let sum = 0;
  let i = 0;
  while (i < end) {
    if (positive) { sum += i; } else { sum -= i; }
    sum += if (positive) { 1 } else { 2 };
    i += 1;
  }
  return sum;
}
function main(): i32 {
  let n = -3;
  while (n < 48) {
    if (kernel[1](n) != dynamic(n, true) || kernel[0](n) != dynamic(n, false)) { return 1; }
    n += 1;
  }
  return 0;
}
`

func TestSelfHostConstantMaskBranches(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			if stderr, code := cli.exitOf(t, constMaskBranches, target); code != 0 {
				t.Fatalf("constant and dynamic branches differ: exit %d\n%s", code, stderr)
			}
		})
	}
}

func TestSelfHostConstantMaskBranchShape(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driver := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			asm := string(runCaptureStrictIR(t, gcc, runner, driver, []byte(constMaskBranches), "-target", target))
			conditional := "cmoveq"
			if target == "arm64-linux" {
				conditional = "csel"
			}
			for _, name := range []string{"__fn_kernel__0", "__fn_kernel__1"} {
				body := asmFuncBody(t, asm, name)
				if strings.Contains(body, conditional) {
					t.Errorf("%s retains a conditional selection for a constant mask:\n%s", name, body)
				}
			}
			if !strings.Contains(asmFuncBody(t, asm, "__fn_dynamic"), conditional) {
				t.Errorf("dynamic control has no %s, so the shape check proves nothing", conditional)
			}
		})
	}
}

// A call that the compiler inlines makes each operand known. The offset of a
// field of a C layout has this form.
func TestSelfHostInlinedConstantsFoldShape(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driver := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	src := []byte(`function four(): usize { 4 }
function larger(a: usize, b: usize): usize { if a > b { a } else { b } }
function up(n: usize, al: usize): usize { (n + al - 1) / al * al }
@noinline function offset(p: usize): usize { p + up(four() + 1, larger(1, four())) }
function main(): i32 { return offset(1) as i32; }
`)
	for target, want := range map[string]string{"x86-64-linux": `(addq \$8, %r[a-z0-9]+|leaq 8\(%r[a-z0-9]+\))`, "arm64-linux": `add x[0-9]+, x[0-9]+, #8`} {
		t.Run(target, func(t *testing.T) {
			body := asmFuncBody(t, string(runCaptureStrictIR(t, gcc, runner, driver, src, "-target", target)), "__fn_offset")
			if !matchShape(body, want) {
				t.Errorf("the offset is not the constant 8:\n%s", body)
			}
			if matchShape(body, `(shr|lsr|shl|lsl|div|cmp|cmov|csel)`) {
				t.Errorf("an operation on constants stays:\n%s", body)
			}
		})
	}
}

func TestSelfHostConstExprFoldX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	interpBin := buildLangBinForInterp(t)
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "drivers/asm_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_run.fern", "driver")
	for _, tc := range constExprFoldCases {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte(tc.main + "\n")
			want := interpExit(t, interpBin, string(src))
			asm := runCapture(t, gcc, runner, driverBin, src)
			if len(asm) == 0 {
				t.Fatal("self-host compiler emitted 0 bytes")
			}
			progBin := buildBin(t, gcc, dir, tc.name, string(asm))
			var cmd *exec.Cmd
			if len(runner) == 0 {
				cmd = exec.Command(progBin)
			} else {
				cmd = exec.Command(runner[0], append(runner[1:], progBin)...)
			}
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != want {
				t.Errorf("%s exited %d, want %d (interp oracle)", tc.name, code, want)
			}
		})
	}
}

func TestSelfHostConstExprFoldWasm(t *testing.T) {
	cli := buildSelfHostCLI(t)
	interpBin := buildLangBinForInterp(t)
	for _, tc := range constExprFoldCases {
		t.Run(tc.name, func(t *testing.T) {
			src := tc.main + "\n"
			want := interpExit(t, interpBin, src)
			for _, target := range []string{"wasm32-wasi"} {
				if stderr, code := cli.exitOf(t, src, target); code != want {
					t.Errorf("%s on %s exited %d, want %d (interp oracle)\n%s", tc.name, target, code, want, stderr)
				}
			}
		})
	}
}

func TestSelfHostConstExprFoldShape(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "asm_ir_run")
	src := []byte("@noinline function folded(): i32 { return (1 + 2 * 3) * (4 + 5); }\n" +
		"@noinline function opaque(x: i32): i32 { return (x + 2 * 3) * (4 + 5); }\n" +
		"function main(): i32 { return folded() - opaque(1); }\n")

	for _, tc := range []struct {
		target  string
		extra   []string
		want    string
		arith   []string
		backend string
	}{
		{
			target:  "x86-64-linux",
			want:    `movl \$63, %e[a-z0-9]+`,
			arith:   []string{`addq \$6, %r[a-z0-9]+`, `imulq \$9, %r[a-z0-9]+, %r[a-z0-9]+`},
			backend: "asm_ir.fern",
		},
		{
			target:  "arm64-linux",
			extra:   []string{"-target", "arm64-linux"},
			want:    `mov x[0-9]+, #63`,
			arith:   []string{`add x[0-9]+, x[0-9]+, #6`, `add x[0-9]+, x[0-9]+, x[0-9]+, lsl #3`},
			backend: "asm_arm64_ir.fern",
		},
	} {
		t.Run(tc.target, func(t *testing.T) {
			asm := string(runCapture(t, gcc, runner, driverBin, src, tc.extra...))
			folded := asmFuncBody(t, asm, "__fn_folded")
			opaque := asmFuncBody(t, asm, "__fn_opaque")
			if !matchShape(folded, tc.want) {
				t.Errorf("%s emitted no %q for `(1 + 2 * 3) * (4 + 5)`:\n%s", tc.backend, tc.want, folded)
			}
			for _, a := range tc.arith {
				if matchShape(folded, a) {
					t.Errorf("%s still emits %q for a wholly constant expression; the fold\n"+
						"is not seeing through the width normalise between the operands:\n%s", tc.backend, a, folded)
				}
				if !matchShape(opaque, a) {
					t.Errorf("%s emits no %q for the OPAQUE twin either, so the assertion\n"+
						"above proves nothing — update the expected mnemonic:\n%s", tc.backend, a, opaque)
				}
			}
		})
	}
}

func asmFuncBody(t *testing.T, asm, label string) string {
	t.Helper()
	start := strings.Index(asm, "\n"+label+":\n")
	if start < 0 {
		t.Fatalf("no %s: in emitted asm:\n%s", label, asm)
	}
	body := asm[start+1:]
	end := strings.Index(body, "ret\n")
	unwind := strings.Index(body, ".cfi_endproc")
	if unwind >= 0 && (end < 0 || unwind < end) {
		end = unwind
	}
	if end < 0 {
		t.Fatalf("no return or unwind boundary after %s: in emitted asm:\n%s", label, body)
	}
	return body[:end]
}
