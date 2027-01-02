package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// `fern -check` must accept each program that the compiler takes. A program
// that it cannot type, and that has no diagnostic, gives an internal error.
func TestSelfHostCheckAcceptsTypedPrograms(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	const block = "struct P { x: i32 }\nfunction main(): i32 {\n  let t = 0;\n  let m = { "
	const pollable = "@import(\"wasi:io/poll@0.2.0\", \"pollable\")\nresource Pollable;\n" +
		"@import(\"wasi:io/poll@0.2.0\", \"[method]pollable.block\")\nfunction block(h: borrow Pollable);\n"
	for _, tc := range []struct{ name, src string }{
		{"block gives its first local", block + "let q = P { x: 5 }; t = t + 1; q };\n  return m.x + t;\n}\n"},
		{"block gives an array of structs", block + "let q = [P { x: 5 }]; t = t + q[0].x; q };\n  return m[0].x + t;\n}\n"},
		{"block gives a local after an if", block + "let q = [\"a\"]; if t > 3 { t = 1; } q };\n  return m.len() + t;\n}\n"},
		{"block stores its first local again", block + "let q = P { x: 5 }; if t > 3 { q = P { x: 7 }; } q };\n  return m.x + t;\n}\n"},
		{"block lends its first local to a lambda", block + "let q = P { x: 5 }; let f = () => q; t = f().x; q };\n  return m.x + t;\n}\n"},
		{"import with no result type", pollable + "function wait(h: borrow Pollable): i32 { block(h); return 0; }\nfunction main(): i32 { return 0; }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, err := runX86_64Bin(nil, cli, "-check", src, stdlib).CombinedOutput(); err != nil {
				t.Fatalf("check: %v\n%s", err, out)
			}
		})
	}
}
