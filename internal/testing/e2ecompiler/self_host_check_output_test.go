package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// TestSelfHostCheckOutputAgreesWithGo compares the full output of the two
// command-line checkers, with positions, messages and the count of each
// diagnostic. The codes driver cannot load an imported module and reports
// each code one time. want is the code that the Go checker must give. An
// empty want means no diagnostic.
func TestSelfHostCheckOutputAgreesWithGo(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	compare := func(body string) string {
		return "import \"core/cmp\";\nfunction main(): i32 {\n" + body + "  return 0;\n}\n"
	}
	ranged := func(body string) string {
		return "import \"core/iter\";\nfunction f(x: i32): i32 { return x; }\nfunction main(): i32 {\n  let a = [1, 2, 3];\n" + body + "  return 0;\n}\n"
	}
	cases := []struct{ name, src, want string }{
		{"eq-int-literal-array-float-literal-array", compare("  let a = [1] == [1.5];\n"), "E041"},
		{"eq-float-literal-array-int-literal-array", compare("  let a = [1.5] != [1];\n"), "E041"},
		{"eq-int-literal-payload-float-literal-payload", compare("  let a = [Some(1)] == [Some(1.5)];\n"), "E041"},
		{"eq-int-literal-tuple-part-float-literal-part", compare("  let a = (1, 2) == (1.5, 2);\n"), "E041"},
		{"eq-int-literal-array-local-float-literal-array", compare("  let a = [1];\n  let b = a == [1.5];\n"), "E041"},
		{"eq-int-literal-array-typed-float-part", compare("  let x: f64 = 2.0;\n  let a = [1] == [x];\n"), ""},
		{"eq-joined-float-arrays", compare("  let a = [1.5, 2] == [1, 2.5];\n"), ""},
		{"range-index", ranged("  let b = a[0..2];\n"), "E034"},
		{"range-inclusive-index", ranged("  let b = a[1..=2];\n"), "E034"},
		{"range-argument", ranged("  let b = f(0..2);\n"), "E038"},
		{"range-destination", ranged("  let b: i32 = 0..2;\n"), "E003"},
		{"range-operand", ranged("  let b = (0..2) + 1;\n"), "E009"},
		{"wide-literal-at-u64-destination", "function main(): i32 { let a: u64 = 18446744073709551615; let b: u64 = 18446744073709551616; return 0; }\n", "E047"},
		{"wide-literal-in-a-sum", "function main(): i32 { let a = 18446744073709551616 + 1; return 0; }\n", "E047"},
		{"wide-literal-in-an-array", "function main(): i32 { let a = [18446744073709551616]; return 0; }\n", "E047"},
		{"wide-literal-const", "const C = 18446744073709551616;\nfunction main(): i32 { return 0; }\n", "E047"},
		{"wide-literal-pattern", "function main(): i32 { match (1) { 18446744073709551616 => { return 1; }, _ => { return 0; } } }\n", "E047"},
		{"wide-literal-typed-const", "const X: u64 = 18446744073709551616;\nfunction main(): i32 { return 0; }\n", "E047"},
		{"wide-literal-return-and-argument", "function f(x: u64): u64 { return 18446744073709551616; }\nfunction main(): i32 { let a = f(18446744073709551616); return 0; }\n", "E047"},
		{"wide-literals-at-three-destinations", "function main(): i32 { let a: i64 = -9223372036854775809; let b = 99999999999999999999999; let c: f64 = 99999999999999999999999; return 0; }\n", "E047"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "prog.fern")
			if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			goOut, _ := exec.Command(oracle, "-check", p).CombinedOutput()
			shOut, _ := exec.Command(cli, "-check", p, root).CombinedOutput()
			if tc.want == "" && len(goOut) > 0 {
				t.Fatalf("the Go checker drew a diagnostic\n%s", goOut)
			}
			if tc.want != "" && !strings.Contains(string(goOut), "error["+tc.want+"]") {
				t.Fatalf("the Go checker drew no %s\n%s", tc.want, goOut)
			}
			if string(shOut) != string(goOut) {
				t.Errorf("the two checkers report differently\n--- Go ---\n%s--- self-host ---\n%s", goOut, shOut)
			}
		})
	}
}
