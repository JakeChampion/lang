package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A written type argument of a method can be a user type. An index of a
// field by a value, then a call, stays an index.
func TestSelfHostMethodTypeArgument(t *testing.T) {
	const decls = `trait Make { function make(n: i32): Self; }
struct P { v: i32 }
impl Make for P { function make(n: i32): P { return P { v: n }; } }
struct Box[T] { item: T }
struct M { fs: ((i32) => i32)[] }
function (self: M) id[T](x: T): T { return x; }
function (self: M) run[T: Make](n: i32): T { return T.make(n); }
`
	cases := []struct{ name, main string }{
		{"user-type", `function main(): i32 { let m = M { fs: [] }; let a = m.id[P](P { v: 3 }); return a.v - 3; }`},
		{"generic-user-type", `function main(): i32 { let m = M { fs: [] }; let b = m.id[Box[i32]](Box { item: 4 }); return b.item - 4; }`},
		{"result-only", `function main(): i32 { let m = M { fs: [] }; let p = m.run[P](5); return p.v - 5; }`},
		{"index-then-call", `function main(): i32 { let m = M { fs: [(x: i32): i32 => x + 1] }; let k = 0; return m.fs[k](6) - 7; }`},
	}
	cli := buildSelfHostCLI(t)
	oracle := buildLangBinForInterp(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := decls + tc.main
			path := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			for name, cmd := range map[string]*exec.Cmd{
				"Go check":         exec.Command(oracle, "-check", path),
				"self check":       runX86_64Bin(cli.runner, cli.bin, "-check", path, cli.stdlib),
				"Go interpreter":   exec.Command(oracle, "-interp", path),
				"self interpreter": runX86_64Bin(cli.runner, cli.bin, "-interp", path, cli.stdlib),
			} {
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Errorf("%s: %v\n%s", name, err, out)
				}
			}
			for _, target := range []string{"x86-64-linux", "wasm32-wasi"} {
				if stderr, code := cli.exitOf(t, source, target); code != 0 {
					t.Errorf("%s exit %d\n%s", target, code, stderr)
				}
			}
		})
	}
}
