package monomorph_test

import (
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

// The first typed use of a local settles an open call nested in its value.
// Each settled call keeps its type arguments in the instances, also where
// the caller has a type parameter of the callee's name.
func TestSettledNestedOpenCallSurvivesRecheck(t *testing.T) {
	const decls = "struct Two[T] { v: T[] }\n" +
		"function of2[T](xs: T[]): Two[T] { return Two { v: xs }; }\n" +
		"function get2[T](t: Two[T]): T { return t.v[0]; }\n" +
		"function all2[T](t: Two[T]): T[] { return t.v; }\n" +
		"function id[T](x: T): T { return x; }\n" +
		"function id2[T](x: T, y: T): T { return x; }\n" +
		"function none[U](): U[] { return []; }\n"
	for _, tc := range []struct{ name, src string }{
		{"callee parameter of the caller's name",
			"function inner[T](x: T): i32 { let b = all2(of2([])); let s: string[] = b; let c = all2(of2([x])); return s.len() + c.len(); }\n" +
				"function main(): i32 { return inner(1) + inner(\"a\"); }\n"},
		{"bare parameter of an outer call", "function main(): i32 { let o = id(of2([])); let n: Two[u8] = o; return n.v.len(); }\n"},
		{"array result in a bare parameter", "function main(): i32 { let e = id(none()); let w: u8[] = e; return w.len(); }\n"},
		{"later argument", "function main(): i32 { let x: Two[u8] = of2([7]); return id2(of2([]), x).v.len(); }\n"},
		{"two held arguments", "function main(): i32 { let s = id2(of2([]), of2([])); let t: Two[i64] = s; return t.v.len(); }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := decls + tc.src
			prog, err := parser.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			info, err := checker.Check(prog)
			if err != nil {
				t.Fatalf("check: %v\n%s", err, src)
			}
			if err := monomorph.Run(prog, info); err != nil {
				t.Fatalf("monomorph: %v\n%s", err, src)
			}
		})
	}
}
