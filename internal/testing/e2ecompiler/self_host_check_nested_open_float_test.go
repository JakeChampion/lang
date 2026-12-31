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
		"let q = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 2.5 } }); let g: bool = q;",
		"let q = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 2.5 } }).v; let g: bool = q;",
		"let q = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 2.5 } }).v.v; let g: bool = q;",
		"let q = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 2.5 } }).v.v; let w: f32 = q;",
		"let q: Box[Box[f64]] = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 2.5 } });",
		"let q = hr(Box { v: (2, 1) }, Box { v: (2.5, 1) }); let g: bool = q;",
		"let q = hr(Box { v: (2, 1) }, Box { v: (2.5, 1) }).v.0; let g: bool = q;",
		"let q = hr(Box { v: [2] }, Box { v: [2.5] }).v[0]; let g: bool = q;",
		"let q = hr(Box { v: Box { v: Box { v: 2 } } }, Box { v: Box { v: Box { v: 2.5 } } }).v.v.v; let g: bool = q;",
		// Integer arguments only keep the integer.
		"let q = hr(Box { v: Box { v: 2 } }, Box { v: Box { v: 3 } }).v.v; let g: bool = q;",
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

// An integer literal beside a generic call takes the type of the composite
// literal that holds the arithmetic. A float call does not change it.
func TestSelfHostOperandBesideOpenCallAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\n" +
		"function one[T](a: T): T {\n  return a;\n}\n" +
		"function hr[T](a: T, c: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let q = [one(2) + 1, 2.5]; let g: bool = q;",
		"let q = [-(one(2) + 1), 2.5]; let g: bool = q;",
		"let q = [[one(2) + 1], [2.5]]; let g: bool = q;",
		"let q = hr((one(2) + 1, 1), (2.5, 1)); let g: bool = q;",
		"let q = hr(Box { v: one(2) + 1 }, Box { v: 2.5 }).v; let g: bool = q;",
		"let q = [-(one(2) + 1), 9999999999]; let g: bool = q;",
		"let q = [one(2) + 1, 3]; let g: bool = q;",
		"let q = [one(2.5) + 1, 2.5];",
		"let q = hr([one(2.5) + 1], [2.5]);",
	})
}

func TestSelfHostOperandBesideOpenCallRuns(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, "struct Box[T] {\n  v: T,\n}\n"+
		"function one[T](a: T): T {\n  return a;\n}\n"+
		"function hr[T](a: T, c: T): T {\n  return a;\n}\n"+
		"function main(): i32 {\n"+
		"  let a = [(2 + 3) * one(2) - 1, 2.5];\n"+
		"  if (a[0] != 9.0) {\n    return 1;\n  }\n"+
		"  let b = hr(Box { v: -(one(2) + 1) }, Box { v: 2.5 }).v;\n"+
		"  if (b != -3.0) {\n    return 2;\n  }\n"+
		"  let c: f32[] = [one(2) + 1, 2.5];\n"+
		"  if (c[0] != 3.0f32) {\n    return 3;\n  }\n"+
		"  let d = [-(one(2) + 1), 9999999999];\n"+
		"  if (d[0] != -3) {\n    return 4;\n  }\n"+
		"  return 0;\n}\n")
}
