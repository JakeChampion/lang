package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// Two open composite locals that take one type do not hide a difference that
// the program gives them: the two checkers refuse each of these programs with
// the same first code (#22251).
func TestSelfHostCheckOpenPlacesOfDifferentTypesAgreesWithGo(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	const head = "import \"core/cmp\";\nfunction same[T: cmp.Eq](a: T, b: T): bool { a == b }\nfunction main(): i32 {\n  let f = true;\n  "
	code := regexp.MustCompile(`error\[(E\d+)\]`)
	for _, tc := range []struct{ name, body, want string }{
		{"a float part beside an integer part", `let t = (f, 2); let w = (f, 2.5); print(t == w);`, "E041"},
		{"an integer part beside a float part", `let t = (f, 2.5); let w = (f, 2); print(t == w);`, "E041"},
		{"a part that has a type", `let y: i32 = 2; let t = (f, y); let w = (f, 3); print(t == w); print(w.1 + 5000000000);`, "E047"},
		{"a literal beside a smaller type", `let z: u8 = 2; let t = (f, 300); print(t == (true, z));`, "E047"},
		{"a local that has a type before the comparison", `let y: i64 = 2; let t = (f, 2); let r: i32 = t.1; print(t == (true, y)); print(r);`, "E041"},
		{"a float local beside an integer part", `let z: f64 = 2.0; let t = (f, 2); print(t == (true, z));`, "E041"},
		{"two parts that have types", `let y: i32 = 2; let z: i64 = 3; let t = (f, y); let w = (f, z); print(same(t, w));`, "E038"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "prog.fern")
			if err := os.WriteFile(p, []byte(head+tc.body+"\n  0\n}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			goOut, _ := exec.Command(oracle, "-check", p).CombinedOutput()
			shOut, _ := exec.Command(cli, "-check", p, root).CombinedOutput()
			first := func(out []byte) string {
				if m := code.FindSubmatch(out); m != nil {
					return string(m[1])
				}
				return ""
			}
			if first(goOut) != first(shOut) || first(shOut) != tc.want {
				t.Errorf("want both to refuse it with %q\n--- Go ---\n%s--- self-host ---\n%s", tc.want, goOut, shOut)
			}
		})
	}
}

// A read of an open call is an open part, and it takes its type only where a
// literal there can take it: the two checkers refuse each of these programs
// with the same first code (#22275).
func TestSelfHostCheckOpenCallReadsAgreesWithGo(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	const head = "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction ident[T](a: T): T { a }\nfunction first[T](a: T, b: T): T { a }\nfunction main(): i32 {\n  let q: i64 = 7;\n  let n: i32 = 4;\n  let u: u8 = 3;\n  "
	code := regexp.MustCompile(`error\[(E\d+)\]`)
	for _, tc := range []struct{ name, body, want string }{
		{"a read of a typed part", `let a = (ident((n, 1)).0, 3); print(a.0 + 5000000000);`, "E047"},
		{"a literal that the destination cannot hold", `let a = (ident((300, 1)).0, 3); let b: (u8, i32) = a; print(b.0);`, "E047"},
		{"a literal that the other argument cannot hold", `print(first(ident((300, 1)), (u, 1)).0);`, "E047"},
		{"two typed arguments", `print(first((n, 1), ident((q, 1))).0);`, "E038"},
		{"a float beside a typed integer", `print(first((q, 1), ident((2.5, 1))).0);`, "E038"},
		{"a struct field of a typed part", `let a = Box { v: ident((n, 1)).0 }; print(a.v + 5000000000);`, "E047"},
		{"a literal that the other field cannot hold", `let a = Two { a: ident(300), b: u }; print(a.a);`, "E047"},
		{"a float call beside a typed field", `let a = Two { a: ident(2.5), b: q }; print(a.a);`, "E043"},
		{"a typed call beside a typed field", `let a = Two { a: ident(n), b: q }; print(a.a);`, "E043"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "prog.fern")
			if err := os.WriteFile(p, []byte(head+tc.body+"\n  0\n}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			goOut, _ := exec.Command(oracle, "-check", p).CombinedOutput()
			shOut, _ := exec.Command(cli, "-check", p, root).CombinedOutput()
			first := func(out []byte) string {
				if m := code.FindSubmatch(out); m != nil {
					return string(m[1])
				}
				return ""
			}
			if first(goOut) != first(shOut) || first(shOut) != tc.want {
				t.Errorf("want both to refuse it with %q\n--- Go ---\n%s--- self-host ---\n%s", tc.want, goOut, shOut)
			}
		})
	}
}
