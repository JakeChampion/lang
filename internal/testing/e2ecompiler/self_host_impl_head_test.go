package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The name after `impl` is a trait name with an optional qualifier and type
// arguments, not a type, so both parsers refuse each other form.
func TestSelfHostImplHeadAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	var programs []string
	for _, head := range []string{"(i32, i32) for A", "U[] for A", "own R for A", "(U) for A", "use for A", "i32 for A", "i32", "[i32] for A", "U. for A", "U[i32][] for A"} {
		programs = append(programs, "struct A { x: i32 }\nresource R;\ntrait U { function (self: Self) f(): i32; }\nimpl "+head+" { }\nfunction main(): i32 { return 0; }\n")
	}
	checkFindingsAgree(t, h, programs, 1)
}

// A type-parameter list names at least one parameter, and a fault in the head
// of a trait or an impl skips its body, so no fault in the body is reported.
func TestSelfHostTraitHeadAllFindings(t *testing.T) {
	h := selfHostCLIForHost(t)
	var programs []string
	for _, decl := range []string{
		"trait T[] { function (self: Self) g(): i32; }",
		"function f[](): i32 { return 0; }",
		"function (self: A) m[](): i32 { return 0; }",
		"impl[] U for A { function (self: A) f(): i32 { return 0; } }",
		"trait T[X Y] { function (self: Self) f(): i32; }",
		"trait T[const N: usize] { function (self: Self) f(): i32; }",
		"trait T: { function (self: Self) f(): i32; }",
		"trait { function (self: Self) f(): i32; }",
		"impl U for { function (self: A) f(): i32 { return 0; } }",
		"impl[X Y] U for A { function (self: A) f(): i32 { return 0; } }",
		"impl U] for A { function (self: A) f(): i32 { return 0; } }",
		"trait T: U[] { }",
		"trait T: U[i32][] { }",
		"trait T: (U) { }",
		"trait T: U + { }",
		"trait T: U. { }",
	} {
		programs = append(programs, "struct A { x: i32 }\ntrait U { function (self: Self) f(): i32; }\n"+decl+"\nfunction main(): i32 { return 0; }\nfunction g(): i32 { return @; }\n")
	}
	checkFindingsAgree(t, h, programs, 2)
}

const implHeadTraits = "struct A { x: i32 }\ntrait T[X, const N: i32] { function (self: Self) f(): i32; }\ntrait U { function (self: Self) f(): i32; }\n"

var implHeadCases = []struct {
	name string
	src  string
	want []string
}{
	{"no-arguments", implHeadTraits + "impl T for A { function (self: A) f(): i32 { return 0; } }\nfunction main(): i32 { return 0; }\n",
		[]string{"4:6 E021 trait T takes 2 type argument(s), 0 supplied"}},
	{"too-few-arguments", implHeadTraits + "impl T[i32] for A { function (self: A) f(): i32 { return 0; } }\nfunction main(): i32 { return 0; }\n",
		[]string{"4:6 E021 trait T takes 2 type argument(s), 1 supplied"}},
	{"too-many-arguments", implHeadTraits + "impl T[i32, 4, 5] for A { function (self: A) f(): i32 { return 0; } }\nfunction main(): i32 { return 0; }\n",
		[]string{"4:6 E021 trait T takes 2 type argument(s), 3 supplied"}},
	{"arguments-for-no-parameters", implHeadTraits + "impl U[i32] for A { function (self: A) f(): i32 { return 0; } }\nfunction main(): i32 { return 0; }\n",
		[]string{"4:6 E021 trait U takes 0 type argument(s), 1 supplied"}},
	{"integer-for-a-type", implHeadTraits + "impl T[4, 4] for A { function (self: A) f(): i32 { return 0; } }\nfunction main(): i32 { return 0; }\n",
		[]string{"4:6 E090 type parameter X takes a type, not the integer 4"}},
	{"type-for-a-const", implHeadTraits + "impl T[i32, i32] for A { function (self: A) f(): i32 { return 0; } }\nfunction main(): i32 { return 0; }\n",
		[]string{"4:6 E090 const parameter N takes an integer, not the type i32"}},
	{"unknown-trait", implHeadTraits + "impl Nope for A { }\nfunction main(): i32 { return 0; }\n",
		[]string{"4:6 E021 unknown trait \"Nope\" in impl"}},
	{"own-as-a-trait-name", implHeadTraits + "impl own for A { }\nfunction main(): i32 { return 0; }\n",
		[]string{"4:6 E021 unknown trait \"own\" in impl"}},
	{"type-parameters-before-the-trait", implHeadTraits + "impl [K] Nope for A { }\nfunction main(): i32 { return 0; }\n",
		[]string{"4:10 E021 unknown trait \"Nope\" in impl"}},
	{"right-arguments", implHeadTraits + "impl T[i32, 4] for A { function (self: A) f(): i32 { return 0; } }\nfunction main(): i32 { return 0; }\n",
		nil},
}

func TestSelfHostImplHeadAgreesWithGo(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	for _, tc := range implHeadCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			goDiags := checkDiags(t, exec.Command(oracle, "-check", p))
			shDiags := checkDiags(t, exec.Command(cli, "-check", p, root))
			want := append([]string(nil), tc.want...)
			sort.Strings(want)
			if strings.Join(want, "\n") != strings.Join(goDiags, "\n") {
				t.Errorf("Go checker diagnostics\n%s\nwant\n%s", strings.Join(goDiags, "\n"), strings.Join(want, "\n"))
			}
			if strings.Join(goDiags, "\n") != strings.Join(shDiags, "\n") {
				t.Errorf("diagnostics differ\n--- Go ---\n%s\n--- self-host ---\n%s", strings.Join(goDiags, "\n"), strings.Join(shDiags, "\n"))
			}
		})
	}
}
