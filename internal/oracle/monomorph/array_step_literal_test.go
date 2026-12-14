package monomorph_test

import (
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestArrayStepFollowsItsLiteralLocalInRecheck(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"append float", "let x = 0.1; let a = [x]; let b = a.append(0.2); let y: f32 = x; print(b[1]);"},
		{"append integer", "let n = 200; let a = [n]; let b = a.append(100); let y: u8 = n; print(b[1] + 100);"},
		{"with float", "let x = 0.1; let a = [x]; let b = a.with(0, 0.2); let y: f32 = x; print(b[0]);"},
		{"append on a tuple part", "let x = 0.1; let t = ([x], 2); let b = t.0.append(0.2); let y: f32 = x; print(b[1]);"},
		{"with on an array element", "let x = 0.1; let r = [[x]]; let b = r[0].with(0, 0.2); let y: f32 = x; print(b[0]);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse("function id[T](x: T): T { return x; }\nfunction main(): void { " + tc.body + " }\n")
			if err != nil {
				t.Fatal(err)
			}
			info, err := checker.Check(prog)
			if err != nil {
				t.Fatal(err)
			}
			if err := monomorph.Run(prog, info); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStructUpdateFollowsItsBaseInRecheck(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"integer base", "let n = 2; let p = P { a: n }; let q = P { ...p, a: 3 }; let y: u8 = n; print(q.a);"},
		{"float base", "let x = 0.1; let p = P { a: x }; let q = P { ...p, a: 0.2 }; let y: f32 = x; print(q.a);"},
		{"base alone", "let n = 2; let p = P { a: n }; let q = P { ...p }; let y: u8 = n; print(q.a);"},
		{"destination of the update", "let x = 0.1; let p = P { a: x }; let q = P { ...p }; let z: P[f32] = q; let y: f64 = x; print(y);"},
		{"base in a tuple local", "let n = 2; let t = (P { a: n }, 1); let q = P { ...t.0, a: 3 }; let y: u8 = n; print(q.a);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse("struct P[T] { a: T }\nfunction main(): void { " + tc.body + " }\n")
			if err != nil {
				t.Fatal(err)
			}
			info, err := checker.Check(prog)
			if err != nil {
				t.Fatal(err)
			}
			if err := monomorph.Run(prog, info); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRepeatedLiteralReadSettlesEachPartInRecheck(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"integer", "let n = 2; let t = (P { a: n }, P { a: n }); let z: (P[u8], P[u8]) = t; print(z.1.a);"},
		{"float", "let x = 0.1; let t = (P { a: x }, P { a: x }); let z: (P[f32], P[f32]) = t; print(z.1.a);"},
		{"three parts", "let n = 2; let t = (P { a: n }, P { a: n }, P { a: n }); let z: (P[u8], P[u8], P[u8]) = t; print(z.2.a);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse("struct P[T] { a: T }\nfunction main(): void { " + tc.body + " }\n")
			if err != nil {
				t.Fatal(err)
			}
			info, err := checker.Check(prog)
			if err != nil {
				t.Fatal(err)
			}
			if err := monomorph.Run(prog, info); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNestedStructLiteralFollowsItsLocalInRecheck(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"nested literal", "let q = Q { p: P { a: 2 } }; let z: Q[u8] = q; print(z.p.a);"},
		{"nested read", "let n = 2; let q = Q { p: P { a: n } }; let z: Q[u8] = q; let y: u8 = n; print(y);"},
		{"nested read settled first", "let n = 2; let q = Q { p: P { a: n } }; let y: u8 = n; print(q.p.a);"},
		{"two levels", "let r = R { q: Q { p: P { a: 2 } } }; let z: R[u8] = r; print(z.q.p.a);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse("struct P[T] { a: T }\nstruct Q[T] { p: P[T] }\nstruct R[T] { q: Q[T] }\nfunction main(): void { " + tc.body + " }\n")
			if err != nil {
				t.Fatal(err)
			}
			info, err := checker.Check(prog)
			if err != nil {
				t.Fatal(err)
			}
			if err := monomorph.Run(prog, info); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStructPayloadFollowsItsEnumLocalInRecheck(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"literal payload", "let o = Some(P { a: 2 }); let z: Option[P[u8]] = o; print(0);"},
		{"read payload", "let n = 2; let o = Some(P { a: n }); let y: u8 = n; print(y);"},
		{"float payload", "let x = 0.1; let o = Some(P { a: x }); let z: Option[P[f32]] = o; print(0);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse("struct P[T] { a: T }\nfunction main(): void { " + tc.body + " }\n")
			if err != nil {
				t.Fatal(err)
			}
			info, err := checker.Check(prog)
			if err != nil {
				t.Fatal(err)
			}
			if err := monomorph.Run(prog, info); err != nil {
				t.Fatal(err)
			}
		})
	}
}
