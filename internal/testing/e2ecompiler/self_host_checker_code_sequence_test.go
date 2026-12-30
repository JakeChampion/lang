package e2ecompiler

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

func TestSelfHostCheckerCodeSequenceX86_64(t *testing.T) {
	checkerBin, runner, _ := buildCheckerCodesBin(t)

	cases := []struct {
		name    string
		src     string
		want    string
		withMsg bool
	}{
		{"ordering-variable-result", `function main(): i32 { let x: i32 = 1 < true; return 0; }`, "E003,E009", false},
		{"ordering-return-result", `function main(): i32 { return 1 < true; }`, "E002,E009", false},
		{"ordering-const-result", `const WRONG: i32 = 1 < true; function main(): i32 { return 0; }`, "E002,E009", false},
		{"for-over-struct", "struct Box { k: i32 }\nfunction main(): i32 { let b: Box = Box { k: 1 }; for it in b { let k: i32 = it.k; } return 0; }\n", "E083(cannot iterate over a value of type Box: `for` walks an array, a string, a Map, a range, an iter.Iterator, or a value whose iter() returns one)", true},
		{"two-leaks", "@must_consume\nstruct Ticket { id: i32 }\nfunction sink(t: Ticket): Ticket { return t; }\nfunction f(): () { let a: Ticket = Ticket { id: 1 }; let b: Ticket = Ticket { id: 2 }; }\nfunction main(): i32 { return 0; }\n", "E067,E067", false},
		{"leak-in-each-of-two-fns", "@must_consume\nstruct Ticket { id: i32 }\nfunction sink(t: Ticket): Ticket { return t; }\nfunction f(): () { let a: Ticket = Ticket { id: 1 }; }\nfunction g(): () { let b: Ticket = Ticket { id: 2 }; }\nfunction main(): i32 { return 0; }\n", "E067,E067", false},
		{"nested-lambda-capture-assign", "function main(): i32 { let s: string = \"x\"; let f = (): i32 => { let g = (): i32 => { s = \"y\"; return 0; }; return g(); }; return f(); }\n", "E049", false},
		{"nested-lambda-both-assign", "function main(): i32 { let s: string = \"x\"; let f = (): i32 => { s = \"a\"; let g = (): i32 => { s = \"y\"; return 0; }; return g(); }; return f(); }\n", "E049,E049", false},
		{"sibling-lambdas-capture-assign", "function main(): i32 { let s: string = \"x\"; let f = (): i32 => { s = \"a\"; return 0; }; let g = (): i32 => { s = \"b\"; return 0; }; return f() + g(); }\n", "E049,E049", false},
		{"two-ambiguous-variant-refs", "enum A { Red, Blue }\nenum B { Red, Green }\nfunction main(): i32 { let x = Red; let y = Red; return 0; }\n", "E036,E036", false},
		{"lambda-shadows-variant-name", "enum A { Red, Blue }\nenum B { Red, Green }\nfunction main(): i32 { let f = (): i32 => { let Red: i32 = 1; return Red; }; return 0; }\n", "", false},
		{"lambda-does-not-shadow", "enum A { Red, Blue }\nenum B { Red, Green }\nfunction main(): i32 { let f = (): i32 => { let z = Red; return 0; }; return 0; }\n", "E036", false},
		{"struct-lit-unknown-and-missing", "struct P { x: i32, y: i32 }\nfunction main(): i32 { let p: P = P { x: 1, zz: 2 }; return 0; }\n", "E043,E005", false},
		{"struct-lit-nested-bad-fields", "struct In { a: i32 }\nstruct Out { x: In }\nfunction main(): i32 { let o: Out = Out { bad2: In { bad1: 1 } }; return 0; }\n", "E043,E005,E043,E005", false},
		{"struct-lit-two-siblings-missing", "struct P { x: i32, y: i32 }\nfunction main(): i32 { let a: P = P { x: 1 }; let b: P = P { x: 2 }; return 0; }\n", "E005,E005", false},
		{"two-bad-use-bindings", "function add(x: i32, y: i32): i32 { return x + y; }\nfunction main(): i32 {\n    use n <- add(1);\n    use m <- add(2);\n    return n + m;\n}\n", "E032,E038,E032,E038", false},
		{"use-inside-lambda", "function add(x: i32, y: i32): i32 { return x + y; }\nfunction main(): i32 {\n    let f = (): i32 => { use n <- add(1); return n; };\n    return f();\n}\n", "E032,E038", false},
		{"two-bad-downcasts", "trait Shape { function (self: Self) area(): i32; }\nstruct Circle { r: i32 }\nstruct Square { s: i32 }\nstruct Tri { t: i32 }\nimpl Shape for Circle { function (self: Self) area(): i32 { return self.r; } }\nfunction main(): i32 {\n    let d: dyn Shape = Circle { r: 3 };\n    match (d as? Square) { Some(sq) => { return sq.s; }, None => {} }\n    match (d as? Tri) { Some(tr) => { return tr.t; }, None => {} }\n    return 0;\n}\n", "E060,E060", false},
		{"downcast-inside-lambda", "trait Shape { function (self: Self) area(): i32; }\nstruct Circle { r: i32 }\nstruct Square { s: i32 }\nimpl Shape for Circle { function (self: Self) area(): i32 { return self.r; } }\nfunction main(): i32 {\n    let d: dyn Shape = Circle { r: 3 };\n    let f = (): i32 => {\n        match (d as? Square) { Some(sq) => { return sq.s; }, None => { return 0; } }\n    };\n    return f();\n}\n", "E060", false},
		{"dyn-local-inside-lambda", "trait Shape { function (self: Self) area(): i32; }\nstruct Circle { r: i32 }\nstruct Square { s: i32 }\nimpl Shape for Circle { function (self: Self) area(): i32 { return self.r; } }\nfunction main(): i32 {\n    let f = (): i32 => {\n        let d: dyn Shape = Circle { r: 3 };\n        match (d as? Square) { Some(sq) => { return sq.s; }, None => { return 0; } }\n    };\n    return f();\n}\n", "E060", false},
		{"structlit-base-before-fields", "trait Shape { function (self: Self) area(): i32; }\ntrait A { function (self: Self) m(): i32; }\ntrait B { function (self: Self) m(): i32; }\nstruct Circle { r: i32 }\nstruct Square { s: i32 }\nstruct S { v: i32 }\nimpl Shape for Circle { function (self: Self) area(): i32 { return self.r; } }\nimpl A for S { function (self: Self) m(): i32 { return self.v; } }\nimpl B for S { function (self: Self) m(): i32 { return self.v; } }\nstruct Box { a: i32, b: i32 }\nfunction cs(o: Option[Square]): i32 { return 0; }\nfunction boxify(n: i32): Box { return Box { a: n, b: n }; }\nfunction main(): i32 {\n    let d: dyn Shape = Circle { r: 3 };\n    let e: dyn A + B = S { v: 1 };\n    let q: Box = Box { ...boxify(e.m()), a: cs(d as? Square) };\n    return q.a;\n}\n", "E062,E060", false},
		{"ambiguous-dyn-method", "trait A { function (self: Self) m(): i32; }\ntrait B { function (self: Self) m(): i32; }\nstruct S { v: i32 }\nimpl A for S { function (self: Self) m(): i32 { return self.v; } }\nimpl B for S { function (self: Self) m(): i32 { return self.v; } }\nfunction main(): i32 {\n    let d: dyn A + B = S { v: 1 };\n    return d.m();\n}\n", "E062", false},
		{"downcast-of-dyn-parameter", "trait Shape { function (self: Self) area(): i32; }\nstruct Circle { r: i32 }\nstruct Square { s: i32 }\nimpl Shape for Circle { function (self: Self) area(): i32 { return self.r; } }\nfunction f(d: dyn Shape): i32 {\n    match (d as? Square) { Some(sq) => { return sq.s; }, None => { return 0; } }\n}\nfunction main(): i32 { return f(Circle { r: 3 }); }\n", "E060", false},
		// A name that a function declares two times has no known trait set.
		{"downcast-of-name-declared-twice", "trait Shape { function (self: Self) area(): i32; }\nstruct Circle { r: i32 }\nstruct Square { s: i32 }\nimpl Shape for Circle { function (self: Self) area(): i32 { return self.r; } }\nfunction main(): i32 {\n    if (args().len() > 5) {\n        let d: dyn Shape = Circle { r: 1 };\n        return d.area();\n    }\n    let d: dyn Shape = Circle { r: 3 };\n    match (d as? Square) { Some(sq) => { return sq.s; }, None => { return 0; } }\n}\n", "", false},
		{"downcast-of-local-with-name-of-parameter", "trait Shape { function (self: Self) area(): i32; }\nstruct Circle { r: i32 }\nstruct Square { s: i32 }\nimpl Shape for Circle { function (self: Self) area(): i32 { return self.r; } }\nfunction f(d: i32): i32 {\n    let g = (): i32 => {\n        let d: dyn Shape = Circle { r: 3 };\n        match (d as? Square) { Some(sq) => { return sq.s; }, None => { return 0; } }\n    };\n    return g() + d;\n}\nfunction main(): i32 { return f(1); }\n", "", false},
		{"e053-two-arrays", "fip function f(n: i32): i32 {\n    let a: i32[] = [1];\n    let b: i32[] = [2];\n    return n;\n}\nfunction main(): i32 { return f(1); }\n", "E053(`fip` function \"f\" may not allocate (array literal)),E053(`fip` function \"f\" may not allocate (array literal))", true},
		{"e053-lambda-body-array", "fip function f(n: i32): i32 {\n    let g = (): i32 => { let a: i32[] = [1]; return a.len(); };\n    return n;\n}\nfunction main(): i32 { return f(1); }\n", "E053(`fip` function \"f\" may not allocate (array literal))", true},
		{"e053-nested-named-fn-array", "fip function f(n: i32): i32 {\n    function inner(): i32 { let a: i32[] = [1]; return a.len(); }\n    return n + inner();\n}\nfunction main(): i32 { return f(1); }\n", "E053(`fip` function \"f\" may not allocate (array literal)),E053(`fip` function \"f\" may only call other `fip` functions, not \"inner\")", true},
		{"match-wildcard-not-last", "enum Opt { A, B }\nfunction main(): i32 {\n    let x = A;\n    match (x) {\n        _ => { return 1; },\n        Opt.B => { return 2; }\n    }\n}\n", "E026", false},
		{"match-wildcard-not-last-in-lambda", "enum Opt { A, B }\nfunction main(): i32 {\n    let f = (): i32 => {\n        let x = A;\n        match (x) {\n            _ => { return 1; },\n            Opt.B => { return 2; }\n        }\n    };\n    return f();\n}\n", "E026", false},
		{"literal-match-binder-not-last", "function main(): i32 {\n    let k: i32 = 1;\n    match (k) {\n        n => { return n; },\n        0 => { return 1; }\n    }\n}\n", "E026(binding arm `n` matches every value and must be last in the match)", true},
		{"literal-match-binder-not-last-no-literal", "function main(): i32 {\n    let k: i32 = 1;\n    match (k) {\n        n => { return n; },\n        _ => { return 1; }\n    }\n}\n", "E026(binding arm `n` matches every value and must be last in the match)", true},
		{"literal-match-guarded-binder-not-exhaustive", "function main(): i32 {\n    let k: i32 = 1;\n    match (k) {\n        0 => { return 1; },\n        n when n > 2 => { return n; }\n    }\n}\n", "E030", false},
		{"literal-match-guarded-wildcard-mid", "function main(): i32 {\n    let k: i32 = 1;\n    match (k) {\n        0 => { return 1; },\n        _ when k > 2 => { return k; },\n        _ => { return 0; }\n    }\n}\n", "", false},
		{"literal-match-binder-mid", "function main(): i32 {\n    let k: i32 = 1;\n    match (k) {\n        0 => { return 1; },\n        n when n > 2 => { return n; },\n        _ => { return 0; }\n    }\n}\n", "", false},
		{"enum-match-guarded-wildcard-mid", "enum Opt { A, B }\nfunction main(): i32 {\n    let x = A;\n    let c: bool = true;\n    match (x) {\n        _ when c => { return 1; },\n        Opt.A => { return 2; },\n        Opt.B => { return 3; }\n    }\n}\n", "", false},
		{"enum-match-guarded-wildcard-not-exhaustive", "enum Opt { A, B }\nfunction main(): i32 {\n    let x = A;\n    let c: bool = true;\n    match (x) {\n        Opt.A => { return 2; },\n        _ when c => { return 1; }\n    }\n}\n", "E030", false},
		{"match-duplicate-variant", "enum Opt { A, B }\nfunction main(): i32 {\n    let x = A;\n    match (x) {\n        Opt.A => { return 1; },\n        Opt.A => { return 2; },\n        _ => { return 3; }\n    }\n}\n", "E028", false},
		{"match-duplicate-variant-in-lambda", "enum Opt { A, B }\nfunction main(): i32 {\n    let f = (): i32 => {\n        let x = A;\n        match (x) {\n            Opt.A => { return 1; },\n            Opt.A => { return 2; },\n            _ => { return 3; }\n        }\n    };\n    return f();\n}\n", "E028", false},
		{"nested-match-arm-order", "enum Outer { P, Q }\nenum Inner { X, Y }\nfunction main(): i32 {\n    let o = P;\n    let i = X;\n    match (o) {\n        _ => {\n            match (i) {\n                Inner.X => { return 1; },\n                Inner.X => { return 2; },\n                _ => { return 3; }\n            }\n        },\n        Outer.Q => { return 4; },\n        Outer.Q => { return 5; }\n    }\n}\n", "E026(wildcard `_` arm must be last in the match),E028(variant \"X\" already covered earlier in this match),E028(variant \"Q\" already covered earlier in this match)", true},
		{"nested-array-receiver", "function (xss: T[][]) total(): i32 { return xss.len(); }\nfunction main(): i32 { let g: i32[][] = [[1]]; return g.total(); }\n", "", false},
		{"nested-slice-receiver", "function (xss: [[u8]]) total(): i32 { return xss.len(); }\nfunction main(): i32 { return 0; }\n", "", false},
		{"nested-array-receiver-on-flat-array", "function (xss: T[][]) total(): i32 { return xss.len(); }\nfunction main(): i32 { let g: i32[] = [1]; return g.total(); }\n", "E043(no method \"total\" on i32[] — \"total\" is declared for T[][])", true},
		{"array-receiver-of-another-element", "function (xs: i32[]) total(): i32 { return xs.len(); }\nfunction main(): i32 { let g: string[] = [\"a\"]; return g.total(); }\n", "E043(no method \"total\" on string[] — \"total\" is declared for i32[])", true},
		{"struct-receiver-of-another-instance", "struct Box[T] { v: T }\nfunction (b: Box[i32]) get(): i32 { return b.v; }\nfunction main(): i32 { let b = Box { v: \"s\" }; return b.get(); }\n", "E043(no method \"get\" on Box[string] — \"get\" is declared for Box[i32])", true},
		{"struct-literal-receiver-of-another-instance", "struct Box[T] { v: T }\nfunction (b: Box[i32]) get(): i32 { return b.v; }\nfunction main(): i32 { return Box { v: \"t\" }.get(); }\n", "E043(field \"v\": expected i32, got string)", true},
		{"struct-receiver-of-the-declared-instance", "struct Box[T] { v: T }\nfunction (b: Box[i32]) get(): i32 { return b.v; }\nfunction main(): i32 { let b = Box { v: 1 }; return b.get() + Box { v: 2 }.get(); }\n", "", false},
		{"struct-literal-receiver-settles", "struct Box[T] { v: T }\nfunction (b: Box[i64]) get(): i64 { return b.v; }\nfunction main(): i32 { return Box { v: 2 }.get() as i32; }\n", "", false},
		{"struct-generic-receiver-takes-each-instance", "struct Box[T] { v: T }\nfunction (b: Box[T]) size(): i32 { return 1; }\nfunction main(): i32 { return Box { v: \"s\" }.size() + Box { v: 1 }.size(); }\n", "", false},
		{"derived-method-takes-each-instance", "import \"core/cmp\";\n@derive(cmp.Display)\nenum E[A] { V(A), W }\n@derive(cmp.Display)\nstruct Box[T] { v: T }\nfunction main(): i32 { let a: E[i32] = V(1); let b: E[string] = W; let c = Box { v: 1 }; print(a.to_string()); print(b.to_string()); print(c.to_string()); return 0; }\n", "", false},
		{"enum-receiver-of-another-instance", "enum Opt2[T] { Some2(T), None2 }\nfunction (o: Opt2[i32]) get(): i32 { match (o) { Some2(v) => { return v; }, None2 => { return 0; } } }\nfunction main(): i32 { let o: Opt2[string] = Some2(\"s\"); return o.get(); }\n", "E043(no method \"get\" on Opt2[string] — \"get\" is declared for Opt2[i32])", true},
		{"enum-receiver-of-the-declared-instance", "enum Opt2[T] { Some2(T), None2 }\nfunction (o: Opt2[i32]) get(): i32 { match (o) { Some2(v) => { return v; }, None2 => { return 0; } } }\nfunction main(): i32 { let o: Opt2[i32] = Some2(3); return o.get(); }\n", "", false},
		{"string-minus-string", "function main(): i32 {\n    let s: string = \"a\" - \"b\";\n    return 0;\n}\n", "E009(operator \"-\" requires an integer type, got string)", true},
		{"const-string-minus-string", "const S: string = \"a\" - \"b\";\nfunction main(): i32 { return 0; }\n", "E009(operator \"-\" requires an integer type, got string)", true},
		{"string-minus-bool", "function main(): i32 {\n    let s: string = \"a\" - true;\n    return 0;\n}\n", "E009(operator \"-\" requires an integer type, got string),E009(operator \"-\" requires an integer type, got bool)", true},
		{"dup-var-in-block", "function main(): i32 {\n    let x: i32 = 1;\n    let x: i32 = 2;\n    return x;\n}\n", "E013", false},
		{"dup-var-in-lambda", "function main(): i32 {\n    let f = (): i32 => {\n        let x: i32 = 1;\n        let x: i32 = 2;\n        return x;\n    };\n    return f();\n}\n", "E013", false},
		{"i32-literal-overflow", "function main(): i32 {\n    let big: i32 = 99999999999;\n    return big;\n}\n", "E047", false},
		{"i32-literal-overflow-in-lambda", "function main(): i32 {\n    let f = (): i32 => {\n        let big: i32 = 99999999999;\n        return big;\n    };\n    return f();\n}\n", "E047", false},
		{"mixed-capture-and-leak", "@must_consume\nstruct Ticket { id: i32 }\nfunction sink(t: Ticket): Ticket { return t; }\nfunction main(): i32 { let s: string = \"x\"; let f = (): i32 => { s = \"y\"; return 0; }; let tk: Ticket = Ticket { id: 1 }; return f(); }\n", "E067,E049", false},
		{"bind-annotated-var-then-return", "function f(): string { let x: string = 5; return x; }\nfunction main(): i32 { return 0; }\n", "E003", false},
		{"bind-annotated-var-then-assign", "function main(): i32 { let x: string = 5; x = 7; return 0; }\n", "E003,E003", false},
		{"bind-annotated-var-then-call", "function g(a: string): i32 { return a.len(); }\nfunction main(): i32 { let x: string = 5; return g(x); }\n", "E003", false},
		{"bind-destructured-name-then-return", "function f(): string { let (a, b) = (1, \"x\"); return a; }\nfunction main(): i32 { return 0; }\n", "E002", false},
		{"bind-inferred-var-shadows-variant", "enum A { Red, Blue }\nenum B { Red, Green }\nfunction main(): i32 { let Red = 1; let y = Red; return 0; }\n", "", false},
		{"bind-inferred-slice-var-then-return", "function f(): [i32] { let xs: i32[] = [1, 2, 3]; let s = xs[0:2]; return s; }\nfunction main(): i32 { return 0; }\n", "E063", false},
		// A local over the limit of parts has one E106, at its value (#20371).
		{"e106-tuple-lets-over-the-limit", tupleLetChain(13, ""), "E106", false},
		// An empty array literal takes the E106 of its written type (#20372).
		{"e106-empty-array-field-of-a-written-type", "struct Box[T] { v: T }\nfunction main(): i32 { let b = Box[i32" + strings.Repeat("[]", 66) + "] { v: [] }; return 0; }\n", "E106", false},
		{"e106-empty-array-of-a-written-let-type", "function main(): i32 { let c: i32" + strings.Repeat("[]", 66) + " = []; return 0; }\n", "E106", false},
		{"e106-empty-array-of-a-written-type-in-an-instance", "function f[T](x: T, n: i32): i32 {\n  if (n == 0) { return 0; }\n  let y: T[] = [];\n  return f(y, n - 1);\n}\nfunction main(): i32 { return f(1, 3); }\n", "E106", false},
		// One ownership setup has the functions and their instances.
		{"ownership-error-beside-an-instance", "function keep(own ys: i32[]): i32 { return ys[0]; }\nfunction id[T](x: T): T { return x; }\nfunction f(): i32 { let xs: i32[] = [1]; let k = keep(xs); return k + xs[0] + id(2); }\nfunction main(): i32 { return f(); }\n", "E051", false},
		{"ownership-error-in-a-generic-with-an-instance", "function keep(own ys: i32[]): i32 { return ys[0]; }\nfunction two[T](own x: T, k: (own T) => i32): i32 { let a = k(x); let b = k(x); return a + b; }\nfunction main(): i32 { return two([1], keep); }\n", "E050", false},
		{"ownership-errors-in-a-generic-and-its-caller", "function keep(own ys: i32[]): i32 { return ys[0]; }\nfunction two[T](own x: T, k: (own T) => i32): i32 { let a = k(x); let b = k(x); return a + b; }\nfunction f(): i32 { let xs: i32[] = [1]; let n = keep(xs); return n + xs[0]; }\nfunction main(): i32 { return two([1], keep) + f(); }\n", "E050,E051", false},
		{"owned-values-through-instances", "function keep(own ys: i32[]): i32 { return ys[0]; }\nfunction give[T](x: T): T { let y = x; return y; }\nfunction dup[T](x: T): (T, T) { return (x, x); }\nfunction main(): i32 { let xs: i32[] = [1]; let (a, b) = dup(xs); return keep(a) + keep(b) + keep(give(xs)); }\n", "", false},
		{"e106-tuple-let-over-the-limit-read-later", tupleLetChain(11, "    let b = [a11, a11];\n    let (x, y) = (a11, 1);\n    let z = (x, 2);\n    let w = (b, 3);\n"), "E106", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cmd *exec.Cmd
			if len(runner) == 0 {
				cmd = exec.Command(checkerBin)
			} else {
				cmd = exec.Command(runner[0], append(runner[1:], checkerBin)...)
			}
			cmd.Stdin = bytes.NewReader([]byte(tc.src))
			out := runCheckerDriver(t, cmd, tc.name)

			var codes []string
			for _, d := range driverDiags(out) {
				if tc.withMsg {
					codes = append(codes, d.code+"("+d.msg+")")
					continue
				}
				codes = append(codes, d.code)
			}
			got := strings.Join(codes, ",")
			if got != tc.want {
				t.Errorf("%s: diagnostic sequence = %q, want %q\n"+
					"    A change here means emission ORDER or MULTIPLICITY moved, which no\n"+
					"    other checker gate can see. Decide whether the new sequence is right,\n"+
					"    then move this row.", tc.name, got, tc.want)
			}
		})
	}
}

// tupleLetChain is a main whose local a_n is a tuple of 2^(n+1) literals,
// each local the pair of the one before, with tail after the last one.
func tupleLetChain(n int, tail string) string {
	var b strings.Builder
	b.WriteString("function main(): i32 {\n    let a0 = (1, 2);\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "    let a%d = (a%d, a%d);\n", i, i-1, i-1)
	}
	b.WriteString(tail)
	b.WriteString("    return 0;\n}\n")
	return b.String()
}
