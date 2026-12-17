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

// An assignment or a typed use settles an open call local after other uses.
// Each call that read the local takes the settled type arguments in the
// instances. A type parameter of a function is a type in its body
// (#20435, #20436, #20443, #20450).
func TestOpenCallLocalSettledByALaterUseSurvivesRecheck(t *testing.T) {
	const decls = "struct Two[T] { v: T[] }\n" +
		"function of0[T](): Two[T] { return Two { v: [] }; }\n" +
		"function of2[T](xs: T[]): Two[T] { return Two { v: xs }; }\n" +
		"function get2[T](t: Two[T]): i32 { return t.v.len(); }\n" +
		"function first[T](t: Two[T]): T { return t.v[0]; }\n" +
		"function none[U](): U[] { return []; }\n"
	for _, tc := range []struct{ name, src string }{
		{"assignment", "function main(): i32 { let o = of0(); o = of2([1]); return o.v.len(); }\n"},
		{"assigned open call", "function main(): i32 { let o = of0(); o = of0(); let m: Two[u8] = o; return m.v.len(); }\n"},
		{"generic call before a typed let", "function main(): i32 { let o = of0(); let n = get2(o) + 1; let m: Two[u8] = o; return n + m.v.len(); }\n"},
		{"generic call before an assignment", "function main(): i32 { let o = of0(); let n = get2(o); o = of2([\"z\"]); return n + o.v.len(); }\n"},
		{"open result before a typed let", "function main(): i32 { let o = of0(); let n = first(o); let m: Two[u8] = o; let k: u8 = n; return 0; }\n"},
		{"return of the enclosing type parameter", "function made[V](): Two[V] { return of2(none()); }\n" +
			"function main(): i32 { let p: Two[string] = made(); return p.v.len(); }\n"},
		{"let of the enclosing type parameter", "function kept[V](): Two[V] { let p: Two[V] = of2(none()); return p; }\n" +
			"function outer[W](): Two[W] { return kept(); }\n" +
			"function main(): i32 { let p: Two[i64] = outer(); return p.v.len(); }\n"},
		{"named open call beside a typed value", "function main(): i32 { let o = of0(); let a = [o, of2([1])]; return o.v.len() + a.len(); }\n"},
		{"literal part of a typed value settled by a later let", "function main(): i32 { let a = [of0(), of2([1])]; let b: Two[u8][] = a; return b.len(); }\n"},
		{"if of a named open call settled by a later let", "function main(): i32 { let o = of0(); let a = if (true) { o } else { of2([1]) }; let b: Two[u8] = a; return b.v.len(); }\n"},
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
