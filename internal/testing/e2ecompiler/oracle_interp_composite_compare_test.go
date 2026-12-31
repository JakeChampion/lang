package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A comparison of composite values reads the whole of each number part. A part
// that is open at the comparison takes the width that its widest literal or a
// later use gives it (#22251). 705032704 is the low 32 bits of 5000000000.
func TestOracleInterpComparesEachPartAtItsWidth(t *testing.T) {
	const head = `import "core/cmp";
@derive(cmp.Eq, cmp.Ord)
struct Box[T] { v: T }
function ident[T](a: T): T { a }
function same[T: cmp.Eq](a: T, b: T): bool { a == b }
function main(): i32 {
  let f = true;
  let u: u8 = 3;
`
	oracle := buildFernCLIBin(t)
	for _, tc := range []struct{ name, body, want string }{
		{"two calls", `print(ident((f, 705032704)) == ident((f, 5000000000)));`, "false\n"},
		{"two calls of arrays", `print(ident([705032704]) == ident([5000000000]));`, "false\n"},
		{"elements of calls", `let a = [ident((f, 705032704)), ident((f, 5000000000))]; print(a[0] == a[1]); print(a[1].1);`, "false\n5000000000\n"},
		{"arguments of one type parameter", `print(same((f, 705032704), (f, 5000000000)));`, "false\n"},
		{"calls as arguments of one type parameter", `print(same(ident((f, 705032704)), ident((f, 5000000000))));`, "false\n"},
		{"a typed part beside the wide part", `print(ident((u, 705032704)) == (3, 5000000000));`, "false\n"},
		{"a typed part on the right", `print((3, 5000000000) == ident((u, 705032704)));`, "false\n"},
		{"a tuple local", `let t = (f, 2); print(t == (true, 2)); print(t.1 + 5000000000);`, "true\n5000000002\n"},
		{"a tuple local of a call", `let t = ident((f, 2)); print(t != (true, 2)); print(t.1 + 5000000000);`, "false\n5000000002\n"},
		{"an order of a tuple local", `let t = (f, 2); print(t < (true, 3)); print(t.1 + 5000000000);`, "true\n5000000002\n"},
		{"a method of a tuple local", `let t = (f, 2); print(t.eq((true, 2))); print(t.1 + 5000000000);`, "true\n5000000002\n"},
		{"a struct local", `let t = Box { v: 2 }; print(t == Box { v: 2 }); print(t.v + 5000000000);`, "true\n5000000002\n"},
		{"a method of a wide part of a call", `print(same(ident((f, 705032704)), (f, 1)).to_string()); print(ident((705032704, f)).0.to_string()); print(ident(ident((5000000000, f))).0.to_string());`, "false\n705032704\n5000000000\n"},
		{"a struct literal beside a local that takes f32", `let t = Box { v: 2.5 }; print(Box { v: 2.5 } == t); print(t == Box { v: 2.5 }); print(t.eq(Box { v: 1.5 })); let w: Box[f32] = t; print(w.v);`, "true\ntrue\nfalse\n2.5\n"},
		{"a struct literal beside a local that takes i64", `let t = Box { v: 2 }; print(Box { v: 2 } == t); print(t == Box { v: 3 }); let w: Box[i64] = t; print(w.v);`, "true\nfalse\n2\n"},
		{"two tuple locals", `let t = (f, 2); let w = (f, 3); print(t == w); print(t.1 + 5000000000); print(w.1);`, "false\n5000000002\n3\n"},
		{"two array locals", `let t = [2]; let w = [2]; print(t == w); print(t[0] + 5000000000);`, "true\n5000000002\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(head+"  "+tc.body+"\n  0\n}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(oracle, "-interp", src).CombinedOutput()
			if err != nil || string(out) != tc.want {
				t.Fatalf("want %q, got %v:\n%s", tc.want, err, out)
			}
		})
	}
}
