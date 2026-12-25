package e2ecompiler

import "testing"

// A float literal in a part of a struct literal argument gives the nested
// type argument a float. The integer literals of the other arguments become
// floats too.
func TestSelfHostCheckNestedOpenFloatAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\n" +
		"function hr[T](a: T, c: T): T {\n  return a;\n}\n" +
		"function one[T](a: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let q = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 2.5 } });",
		"let q = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 2.5 } }); let g: boolean = q;",
		"let q = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 2.5 } }).v; let g: boolean = q;",
		"let q = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 2.5 } }).v.v; let g: boolean = q;",
		"let q = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 2.5 } }).v.v; let w: f32 = q;",
		"let q: Box[Box[f64]] = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 2.5 } });",
		"let q = hr(Box { v: (2, 1) }, Box { v: (2.5, 1) }); let g: boolean = q;",
		"let q = hr(Box { v: (2, 1) }, Box { v: (2.5, 1) }).v.0; let g: boolean = q;",
		"let q = hr(Box { v: [2] }, Box { v: [2.5] }).v[0]; let g: boolean = q;",
		"let q = hr(Box { v: Box { v: Box { v: 2 } } }, Box { v: Box { v: Box { v: 2.5 } } }).v.v.v; let g: boolean = q;",
		// Integer arguments only keep the integer.
		"let q = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 3 } }).v.v; let g: boolean = q;",
		"let q = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 3 } }); let w: Box[Box[u8]] = q;",
		"let q = one(Box { v: Box { v: 2 } }); let w: Box[Box[u8]] = q;",
	})
}

func TestSelfHostNestedOpenFloatRuns(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, "struct Box[T] {\n  v: T,\n}\n"+
		"function hr[T](a: T, c: T): T {\n  return c;\n}\n"+
		"function main(): i32 {\n"+
		"  let q = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 2.5 } }).v.v;\n"+
		"  let r = hr(Box { v: (2.5, 1) }, Box { v: (2, 1) }).v.0;\n"+
		"  if (q != 2.5 || r != 2.0) {\n    return 1;\n  }\n"+
		"  return 0;\n}\n")
}

// selfHostExitsZeroOnEveryTarget compiles src for each target and runs it.
func selfHostExitsZeroOnEveryTarget(t *testing.T, src string) {
	t.Helper()
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			if stderr, code := cli.exitOf(t, src, target, "FERN_STRICT_IR=1", "FERN_SANITIZE=1"); code != 0 {
				t.Fatalf("exit = %d\n%s", code, stderr)
			}
		})
	}
}
