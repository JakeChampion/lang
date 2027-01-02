package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostConstEvaluationErrors(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	for _, tc := range []struct{ name, declarations, message, code string }{
		{"division", `const A: i32 = 1 / 0;`, "division by zero", "E093"},
		{"modulo", `const A: i32 = 1 % 0;`, "modulo by zero", "E093"},
		{"earlier", `const D: i32 = 2 - 2; const A: i32 = 1 / D;`, "division by zero", "E093"},
		{"earlier-leaves-u8", `const D: u8 = 255 + 1; const A: i64 = 1 / D;`, "255 + 1 does not fit in u8", "E047"},
		{"leaves-i32", `const A: i32 = 1 / ((2147483647 + 1) * 2);`, "2147483647 + 1 does not fit in i32", "E047"},
		{"leaves-u32", `const A: u32 = 1 / (4294967295 + 1);`, "4294967295 + 1 does not fit in u32", "E047"},
		{"leaves-u64", `const A: u64 = 1 / (18446744073709551615 + 1);`, "18446744073709551615 + 1 does not fit in u64", "E047"},
		{"shift-past-width", `const A: i32 = 1 / ((1 << 32) - 1);`, "shift count 32 is not less than the 32 bits of i32", "E047"},
		{"leaves-i64", `const A: i64 = (-9223372036854775807 - 1) / -1;`, "-9223372036854775808 / -1 does not fit in i64", "E047"},
		{"unsigned-shift", `const A: u64 = 1 / ((18446744073709551615 >> 63) - 1);`, "division by zero", "E093"},
		{"dead-bool", `const A: bool = false && (1 / 0 == 0);`, "division by zero", "E093"},
		{"array", `const A: i32[] = [1, 2 / 0];`, "division by zero", "E093"},
		{"nested-array", `const A: i32[][] = [[1], [2 / 0]];`, "division by zero", "E093"},
		{"tuple", `const A: (i32, bool) = (1 / 0, true);`, "division by zero", "E093"},
		{"struct", `struct S { n: i32 } const A: S = S { n: 1 / 0 };`, "division by zero", "E093"},
		{"mixed-operands", `const A: i32 = 1 + true;`, `operator "+" requires an integer type, got bool`, "E009"},
		{"string-subtract", `const A: string = "a" - "b";`, `operator "-" requires an integer type, got string`, "E009"},
		{"bool-operator", `const A: bool = true + false;`, `operator "+" requires an integer type, got bool`, "E009"},
		{"float-operator", `const A: f64 = 1.0 % 2.0;`, `operator "%" requires an integer type, got f64`, "E009"},
		{"cast-to-zero", `const X: f64 = 5.5; const A: i32 = 10 / ((X - 5.0) as i32);`, "division by zero", "E093"},
		{"cast-of-nan", `const X: f64 = 0.0 / 0.0; const A: i32 = 1 % (X as i32);`, "modulo by zero", "E093"},
		{"cast-operand-leaves-i32", `const A: u64 = (65536 * 65536) as u64;`, "65536 * 65536 does not fit in i32", "E047"},
		{"cast-gives-the-step-type", `const Y: i32 = 200; const A: i32 = ((Y as u8) + 100) as i32;`, "200 + 100 does not fit in u8", "E047"},
		{"cast-in-an-undeclared-const", `const Y: i32 = 200; const A = (Y as u8) + 100;`, "200 + 100 does not fit in u8", "E047"},
		{"cast-literal", `const A: u8 = 300 as u8;`, "literal 300 does not fit in u8", "E047"},
		{"cast-of-a-named-literal", `const C = 256; const A: u8 = C as u8;`, "literal 256 does not fit in u8", "E047"},
		{"cast-of-a-negated-name", `const C = 1; const A: u32 = (-C) as u32;`, "literal -1 does not fit in u32", "E047"},
		{"cast-of-bool", `const A: i32 = true as i32;`, "cannot cast bool to i32", "E033"},
		{"cast-to-char", `const A: char = 65 as char;`, "expression is not a constant", "E093"},
		{"checked-cast", `const A: Option[u8] = 65 as? u8;`, "expression is not a constant", "E093"},
		{"typed-operand-at-a-wider-type", `const X: i32 = 2147483647; const A: i64 = X + 1;`, "2147483647 + 1 does not fit in i32", "E047"},
		{"typed-operand-in-a-comparison", `const X: i32 = 2147483647; const A: bool = X + 1 > 5;`, "2147483647 + 1 does not fit in i32", "E047"},
		{"leaves-i16", `const A: i16 = 32767 + 1;`, "32767 + 1 does not fit in i16", "E047"},
		{"literal-priority", `const A: i32 = 2147483648 / 0;`, "literal 2147483648 does not fit in i32", "E047"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.fern")
			if err := os.WriteFile(path, []byte(tc.declarations+"\nfunction main(): i32 { return 0; }\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, frontend := range []struct{ name, bin string }{{"self", cli}, {"Go", oracle}} {
				for _, mode := range []string{"check", "interp", "build"} {
					t.Run(frontend.name+"/"+mode, func(t *testing.T) {
						args := []string{"-" + mode}
						output := filepath.Join(dir, frontend.name+"-"+mode)
						if mode == "build" {
							args = []string{"-target", "x86-64-linux", "-o", output}
						}
						args = append(args, path, stdlib)
						out, err := exec.Command(frontend.bin, args...).CombinedOutput()
						if err == nil || !strings.Contains(string(out), tc.message) {
							t.Fatalf("expected refusal with %q, got %v\n%s", tc.message, err, out)
						}
						if !strings.Contains(string(out), "error["+tc.code+"]") {
							t.Errorf("expected diagnostic %s\n%s", tc.code, out)
						}
						if tc.code == "E009" && (strings.Contains(string(out), "error[E093]") || strings.Count(string(out), "error[E009]") != 1) {
							t.Errorf("want the type error alone, once:\n%s", out)
						}
						if _, err := os.Stat(output); !os.IsNotExist(err) {
							t.Errorf("refused program left an executable: %v", err)
						}
					})
				}
			}
		})
	}
}

func TestSelfHostConstEvaluationValid(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range []struct{ name, source string }{
		{"signed-width", `const A: i32 = (2147483646 + 1) / 2; function main(): i32 { if (A == 1073741823) { return 0; } return 1; }`},
		{"unsigned-width", `const A: u32 = 4294967295 / 2; function main(): i32 { if (A == 2147483647) { return 0; } return 1; }`},
		{"earlier-width", `const A: u8 = 2 + 3; const B: i64 = 10 / A; function main(): i32 { if (B == 2) { return 0; } return 1; }`},
		{"signed-minimum", `const A: i64 = (-9223372036854775807 - 1) / 1; function main(): i32 { if (A == -9223372036854775807 - 1) { return 0; } return 1; }`},
		{"aggregate-widths", `const A: (u8, i32[]) = (254 + 1, [(2147483646 + 1) / 2]); function main(): i32 { return 0; }`},
		{"bool-string", `const S: string = "a" + "b"; const B: bool = S == "ab" && !false; function main(): i32 { if (B) { return 0; } return 1; }`},
		{"float-fold-precision", `const D: f32 = 1e-30 * 1e-30; const A: f64 = 1.0 / D; function main(): i32 { return 0; }`},
		{"float-suffix-fold-precision", `const D: f32 = 1e-50f32; const A: f64 = 1.0 / D; function main(): i32 { return 0; }`},
		{"integer-literals-settle-to-float", `const A: f64 = 1 / 2; const N: f64 = -0; const F: f32 = 5; function main(): i32 { if (A == 0.5 && 1.0 / N < 0.0 && F == 5.0) { return 0; } return 1; }`},
		{"string-order", `const B: bool = "ab" < "b" && "b" >= "b" && !("b" <= "ab"); function main(): i32 { if (B) { return 0; } return 1; }`},
		{"unsigned-comparison", `const A: u64 = 18446744073709551615; const B: bool = A > 1 && A / 2 > 1; function main(): i32 { if (B) { return 0; } return 1; }`},
		{"float32-steps", `const A: f32 = 16777216.0; const B: f32 = A + 1.0 + 1.0; const C: bool = A * 0.1 == 1677721.6; function main(): i32 { if (B == 16777216.0 && C) { return 0; } return 1; }`},
		{"mixed-widths", `const Y: u8 = 200; const T: i32 = 250; const Z: i32 = Y + T; const B: bool = Y + T == 450; function main(): i32 { if (Z == 450 && B) { return 0; } return 1; }`},
		{"cast-at-an-undeclared-const", `const C = 256; const G = 4096.0 / (C as f64); const P: (f64, u8) = (C as f64, (C - 1) as u8); function main(): i32 { if (G == 16.0 && P.0 == 256.0 && P.1 == 255) { return 0; } return 1; }`},
		{"cast-of-a-computed-const", `const C = 255 + 1; const A: u8 = C as u8; function main(): i32 { if (A == 0 && C as u8 == 0) { return 0; } return 1; }`},
		{"cast-in-a-pattern", `const Y: i32 = 7; const N = Y as u8; function main(): i32 { let m: u8 = 7; match m { N => { return 0; }, _ => { return 1; } } }`},
		{"cast-of-a-char", `const A: i32 = 'a' as i32; const B: i32 = b'z' as i32; function main(): i32 { return A + B - 219; }`},
		{"char-order", `const B: bool = 'a' < 'b' && 'z' >= 'z' && b'a' + 1 == b'b'; function main(): i32 { if (B) { return 0; } return 1; }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				t.Run(target, func(t *testing.T) {
					if stderr, code := cli.exitOf(t, tc.source, target); code != 0 {
						t.Fatalf("exit %d, want 0\n%s", code, stderr)
					}
				})
			}
		})
	}
}
