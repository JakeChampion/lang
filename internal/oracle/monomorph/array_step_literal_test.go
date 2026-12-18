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

func TestCompositePayloadBindingFollowsItsEnumLocalInRecheck(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"tuple payload", "let o = Some((2, 1)); match (o) { Some(p) => { let w: (u8, i32) = p; print(w.0); }, None => {} }"},
		{"struct payload", "let o = Some(P { a: 2 }); match (o) { Some(p) => { let w: P[u8] = p; print(w.a); }, None => {} }"},
		{"if let", "let o = Some([2]); if let Some(p) = o { let w: u8[] = p; print(w[0]); }"},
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

func TestCompositeInStructOrPayloadFollowsItsLocalInRecheck(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"array of payloads", "let a = [Some(P { a: 2 })]; let z: Option[P[u8]][] = a; print(z.len());"},
		{"nested constructor", "let o = Some(Some(P { a: 2 })); let z: Option[Option[P[u8]]] = o; print(0);"},
		{"tuple field", "let p = P { a: (2, 1) }; let z: P[(u8, i32)] = p; print(z.a.0);"},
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

func TestCompositeFieldSettlesItsStructLocalInRecheck(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"tuple field", "let p = P { a: (2, 1) }; let z: (u8, i32) = p.a; print(z.0);"},
		{"struct field", "let q = Q { p: P { a: 2 } }; let z: P[u8] = q.p; print(z.a);"},
		{"copy of a struct field", "let q = Q { p: P { a: 2 } }; let w = q.p; let z: P[u8] = w; print(z.a);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse("struct P[T] { a: T }\nstruct Q[T] { p: P[T] }\nfunction main(): void { " + tc.body + " }\n")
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

func TestTuplePartOfAPayloadOrBranchFollowsItsLocalInRecheck(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"payload pattern", "let o = Some((2, 1)); match (o) { Some((x, y)) => { let z: u8 = x; print(z); }, None => {} }"},
		{"if let pattern", "let o = Some((0.5, 1)); if let Some((x, _)) = o { let z: f32 = x; print(z); }"},
		{"value branch", "let t = (2, 1); let w = if (true) { t } else { (0, 0) }; let z: (u8, i32) = w; print(z.0);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse("function main(): void { " + tc.body + " }\n")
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

func TestRangeAndComparisonFollowTheirOpenLocalsInRecheck(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"range index", "let n = 3; for i in 0..n { let z: u8 = i; print(z); } let k: u8 = n; print(k);"},
		{"comparison", "let x = 2; let i = 0; let b = i < x; let z: u8 = i; let k: i64 = x; print(b);"},
		{"while bound", "let n = 3; let i = 0; while (i < n) { let z: u8 = i; i += 1; } let k: i64 = n; print(k);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse("function main(): void { " + tc.body + " }\n")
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

func TestLambdaFollowsItsLiteralLocalInRecheck(t *testing.T) {
	const apply = "function apply[T](g: () => T): T { return g(); }\n"
	for _, tc := range []struct{ name, src string }{
		{"float local", "function main(): void { let x = 0.1; let f = () => x; let y: f32 = x; print(f()); }\n"},
		{"call settles the local", "function main(): void { let n = 1; let f = () => n; let y: u8 = f(); let k: i64 = n; print(y); print(k); }\n"},
		{"function argument", apply + "function main(): void { let n = 1; let y: u8 = apply(() => n); let k: i64 = n; print(y); print(k); }\n"},
		{"mixed return", "function main(): void { let m: u8 = 1; let f = () => { if (m > 0) { return m; } return 3; }; let y: u8 = f(); print(y); }\n"},
		{"literal result", "function main(): void { let h = () => 7; let y: i64 = h(); print(y); }\n"},
		{"composite result", "function main(): void { let n = 1; let f = () => (n, 2); let t: (i32, i32) = f(); print(t.0); }\n"},
		{"float tree result", "function main(): void { let n = 0.5; let f = () => n * 2.0; let y: f32 = f(); print(y); }\n"},
		{"function field", "struct S { f: () => u8 }\nfunction main(): void { let n = 1; let s = S { f: () => n }; print(s.f()); }\n"},
		{"function return", "function mk(): () => u8 { let n = 1; return () => n; }\nfunction main(): void { print(mk()()); }\n"},
		{"untyped call of a struct part", "struct Box[T] { v: T }\nfunction get[T](b: Box[T]): T { return b.v; }\nfunction main(): void { let n = 1; let b = Box { v: n }; let z = get(b); let y: u8 = z; print(y); }\n"},
		{"untyped call of a tuple part", "function get[T](b: (T, i32)): T { return b.0; }\nfunction main(): void { let n = 1; let b = (n, 2); let z = get(b); print(z); let k: i64 = n; print(k); }\n"},
		{"untyped call of a tuple literal", "function get[T](b: (T, i32)): T { return b.0; }\nfunction main(): void { let n = 1; let z = get((n, 2)); let y: u8 = z; print(y); }\n"},
		{"untyped composite result of a part", "struct Box[T] { v: T }\nfunction wrap[T](b: Box[T]): Box[T] { return b; }\nfunction main(): void { let n = 1; let b = Box { v: n }; let c = wrap(b); let d: Box[u8] = c; print(d.v); }\n"},
		{"untyped literal struct part", "struct Box[T] { v: T }\nfunction wrap[T](b: Box[T]): Box[T] { return b; }\nfunction main(): void { let c = wrap(Box { v: 2 }); let d: Box[i64] = c; print(d.v); }\n"},
		{"untyped whole tuple literal", "function id[T](b: T): T { return b; }\nfunction main(): void { let c = id((2, 3)); let d: (i64, u8) = c; print(d.0); }\n"},
		{"untyped whole struct literal", "struct Box[T] { v: T }\nfunction id[T](b: T): T { return b; }\nfunction main(): void { let c = id(Box { v: 2 }); let d: Box[i64] = c; print(d.v); }\n"},
		{"typed argument after a tuple literal", "function pick[T](a: T, b: T): T { return b; }\nfunction main(): void { let t: (i64, u8) = (1, 2); let c = pick((2, 3), t); print(c.0); }\n"},
		{"lambda body local of a generic call", "function apply[T](f: () => T): T { return f(); }\nfunction main(): void { let z = apply(() => { let m = 3; return m; }); let y: u8 = z; print(y); }\n"},
		{"lambda beside a typed argument", "function pick[T](a: T, f: () => T): T { return f(); }\nfunction main(): void { let x: u8 = 1; let m = 3; let y = pick(x, () => m); print(y); }\n"},
		{"literal lambda result of a generic call", "function apply[T](f: () => T): T { return f(); }\nfunction main(): void { let z = apply(() => 3); let y: u8 = z; print(y); }\n"},
		{"literal lambda beside a typed argument", "function pick[T](a: T, f: () => T): T { return f(); }\nfunction main(): void { let x: u8 = 1; let y = pick(x, () => 3); print(y); }\n"},
		{"literal lambda result of a nested lambda call", "function apply[T](f: () => T): T { return f(); }\nfunction main(): void { let z = apply(() => apply(() => 3)); let y: u8 = z; print(y); }\n"},
		{"generic call of a literal lambda call", "function apply[T](f: () => T): T { return f(); }\nfunction id[T](x: T): T { return x; }\nfunction main(): void { let y: u8 = id(apply(() => 3)); print(y); }\n"},
		{"value branch of literals in a generic call", "function id[T](x: T): T { return x; }\nfunction main(): void { let c = true; let z = id(if (c) { 3 } else { 4 }); let y: u8 = z; print(y); }\n"},
		{"value branch beside a typed argument", "function pick[T](a: T, b: T): T { return b; }\nfunction main(): void { let c = true; let x: u8 = 1; let y = pick(x, if (c) { 3 } else { 4 }); print(y); }\n"},
		{"literal lambda of a struct result", "struct Box[T] { v: T }\nfunction make[T](f: () => T): Box[T] { return Box { v: f() }; }\nfunction main(): void { let b: Box[u8] = make(() => 3); print(b.v); }\n"},
		{"captured local of a tuple result", "function pair[T](f: () => T): (T, i32) { return (f(), 1); }\nfunction main(): void { let n = 3; let p: (u8, i32) = pair(() => n); let k: i64 = n; print(p.0); }\n"},
		{"generic call in a payload", "function id[T](x: T): T { return x; }\nfunction main(): void { let o: Option[u8] = Some(id(3)); if let Some(v) = o { print(v); } }\n"},
		{"float call result of a lambda", "function apply[T](f: () => T): T { return f(); }\nfunction id[T](x: T): T { return x; }\nfunction main(): void { let y: f32 = apply(() => id(2.5)); print(y); }\n"},
		{"negated float call result of a lambda", "function apply[T](f: () => T): T { return f(); }\nfunction id[T](x: T): T { return x; }\nfunction main(): void { let y = apply(() => -id(2.5)); let z: f32 = y; print(z); }\n"},
		{"generic call in a tuple local", "function id[T](x: T): T { return x; }\nfunction main(): void { let b = (id(250), 1); let p: (u8, i32) = b; print(p.0 + 10); }\n"},
		{"generic call in an option local", "function id[T](x: T): T { return x; }\nfunction main(): void { let b = Some(id(250)); let p: Option[u8] = b; if let Some(v) = p { print(v + 10); } }\n"},
		{"typed option argument beside a literal", "function un[T](o: Option[T], d: T): T { if let Some(v) = o { return v; } return d; }\nfunction main(): void { let o: Option[u8] = Some(250); let y = un(o, 0); print(y + 10); }\n"},
		{"typed array argument beside a literal", "function fst[T](a: T[], d: T): T { return a[0]; }\nfunction main(): void { let a: u8[] = [250]; let y = fst(a, 0); print(y + 10); }\n"},
		{"generic call in a struct field in a payload", "struct Box[T] { v: T }\nfunction id[T](x: T): T { return x; }\nfunction main(): void { let o: Option[Box[u8]] = Some(Box { v: id(3) }); if let Some(b) = o { print(b.v); } }\n"},
		{"float call in a composite call local", "struct Box[T] { v: T }\nfunction id[T](x: T): T { return x; }\nfunction mk[T](x: T): Box[T] { return Box { v: x }; }\nfunction main(): void { let v = mk(id(2.5)); let w: Box[f32] = v; print(w.v); }\n"},
		{"negated call in a composite call local", "struct Box[T] { v: T }\nfunction id[T](x: T): T { return x; }\nfunction mk[T](x: T): Box[T] { return Box { v: x }; }\nfunction main(): void { let v = mk(-id(250)); let w: Box[i16] = v; print(w.v); }\n"},
		{"typed argument before a struct literal", "struct Box[T] { v: T }\nfunction pick[T](a: T, b: T): T { return b; }\nfunction main(): void { let t: Box[i64] = Box { v: 1 }; let c = pick(t, Box { v: 2 }); print(c.v); }\n"},
		{"destructured part of a generic call", "function pair[T, U](a: T, b: U): (T, U) { return (a, b); }\nfunction main(): void { let (a, b) = pair(250, 1); let x: u8 = a; print(x + 10); print(b); }\n"},
		{"nested destructure beside a generic function", "function id[T](x: T): T { return x; }\nfunction main(): void { let (a, b) = (250, (1, 2)); let (c, d) = b; let y: u16 = d; print(y); print(c); print(id(a)); }\n"},
		{"destructure of a tuple local beside a generic function", "function id[T](x: T): T { return x; }\nfunction main(): void { let t = (1, 2); let (c, d) = t; let y: u16 = d; print(y); print(id(c)); }\n"},
		{"struct destructure of a generic call", "struct Box[T] { v: T }\nfunction mk[T](x: T): Box[T] { return Box { v: x }; }\nfunction main(): void { let Box { v } = mk(250); let x: u8 = v; print(x + 10); }\n"},
		{"struct destructure of a struct local beside a generic function", "struct Box[T] { v: T }\nfunction id[T](x: T): T { return x; }\nfunction main(): void { let t = Box { v: 250 }; let Box { v } = t; let x: u8 = v; print(id(x)); }\n"},
		{"tuple pattern on a literal scrutinee beside a generic function", "function id[T](x: T): T { return x; }\nfunction main(): void { match (250, 1) { (a, b) => { let x: u8 = a; print(id(x) + 10); print(b); } } }\n"},
		{"len of a literal array local before its element settles", "function id[T](x: T): T { return x; }\nfunction main(): void { let arr = [250, 1]; let n = arr.len(); let x: u8 = arr[0]; print(id(x) + 10); print(n); }\n"},
		{"for loop over a literal array local", "function id[T](x: T): T { return x; }\nfunction main(): void { let arr = [250, 1]; for a in arr { let x: u8 = a; print(id(x) + 10); } }\n"},
		{"method call on a literal struct local", "struct Box[T] { v: T }\nfunction (self: Box[T]) get(): T { return self.v; }\nfunction id[T](x: T): T { return x; }\nfunction main(): void { let b = Box { v: 250 }; let x: u8 = b.get(); print(id(x) + 10); }\n"},
		{"method call on a float struct local", "struct Box[T] { v: T }\nfunction (self: Box[T]) get(): T { return self.v; }\nfunction id[T](x: T): T { return x; }\nfunction main(): void { let b = Box { v: 2.5 }; let x: f32 = b.get(); print(id(x)); }\n"},
		{"method call on a literal enum local", "enum Opt[T] { Some(T), None }\nfunction (self: Opt[T]) or_else(d: T): T { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return d; } } }\nfunction id[T](x: T): T { return x; }\nfunction main(): void { let o = Opt.Some(250); let x: u8 = o.or_else(1); print(id(x) + 10); }\n"},
		{"method call on an array type argument", "struct Box[T] { v: T }\nfunction (self: Box[T]) get(): T { return self.v; }\nenum Opt[T] { Some(T), None }\nfunction (self: Opt[T]) or_else(d: T): T { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return d; } } }\nstruct W[T] { b: Box[T] }\nstruct Q[T] { w: W[T] }\nstruct P[T] { a: (T, i32) }\nstruct A[T] { a: T[] }\nfunction id[T](x: T): T { return x; }\nfunction main(): void { let b = Box { v: [250, 1] }; let x: u8[] = b.get(); print(id(x[0]) + 10); }\n"},
		{"method call on a tuple type argument", "struct Box[T] { v: T }\nfunction (self: Box[T]) get(): T { return self.v; }\nenum Opt[T] { Some(T), None }\nfunction (self: Opt[T]) or_else(d: T): T { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return d; } } }\nstruct W[T] { b: Box[T] }\nstruct Q[T] { w: W[T] }\nstruct P[T] { a: (T, i32) }\nstruct A[T] { a: T[] }\nfunction id[T](x: T): T { return x; }\nfunction main(): void { let b = Box { v: (250, 2.5) }; let t = b.get(); let x: u8 = t.0; let y: f32 = t.1; print(id(x) + 10); print(y); }\n"},
		{"method call on a struct payload of an enum receiver", "struct Box[T] { v: T }\nfunction (self: Box[T]) get(): T { return self.v; }\nenum Opt[T] { Some(T), None }\nfunction (self: Opt[T]) or_else(d: T): T { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return d; } } }\nstruct W[T] { b: Box[T] }\nstruct Q[T] { w: W[T] }\nstruct P[T] { a: (T, i32) }\nstruct A[T] { a: T[] }\nfunction id[T](x: T): T { return x; }\nfunction main(): void { let o = Opt.Some(Box { v: 250 }); let x: u8 = o.or_else(Box { v: 1 }).get(); print(id(x) + 10); }\n"},
		{"method call on a receiver through two fields", "struct Box[T] { v: T }\nfunction (self: Box[T]) get(): T { return self.v; }\nenum Opt[T] { Some(T), None }\nfunction (self: Opt[T]) or_else(d: T): T { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return d; } } }\nstruct W[T] { b: Box[T] }\nstruct Q[T] { w: W[T] }\nstruct P[T] { a: (T, i32) }\nstruct A[T] { a: T[] }\nfunction id[T](x: T): T { return x; }\nfunction main(): void { let q = Q { w: W { b: Box { v: 250 } } }; let x: u8 = q.w.b.get(); print(id(x) + 10); }\n"},
		{"for loop over tuple literals", "function id[T](x: T): T { return x; }\nfunction main(): void { for (a, b) in [(250, 1)] { let x: u8 = a; print(id(x) + 10); print(b); } }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(tc.src)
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

func TestMethodCallOnALiteralReceiverKeepsItsOwnTypeArgumentsInRecheck(t *testing.T) {
	const pre = "struct Box[T] { v: T }\n" +
		"function (self: Box[T]) has(): boolean { return true; }\n" +
		"function (self: Box[T]) pick[U](u: U): U { return u; }\n" +
		"enum Opt[T] { Some(T), None }\n" +
		"function (self: Opt[T]) pick[U](u: U): U { return u; }\n" +
		"function (xs: T[]) mapped[U](f: (T) => U): U[] { let out: U[] = []; for x in xs { out = out.append(f(x)); } return out; }\n" +
		"struct W[T] { b: Box[T] }\n"
	for _, tc := range []struct{ name, body string }{
		{"array method with its own type parameter", "let xs = [400, 500]; let ys = xs.mapped((a: i32): boolean => a > 450); print(ys.len());"},
		{"struct method that does not name T", "let b = Box { v: 250 }; let p = b.has(); let x: u8 = b.v; print(p); print(x);"},
		{"struct method with its own type parameter", "let b = Box { v: 250 }; let p = b.pick(true); let x: u8 = b.v; print(p); print(x);"},
		{"struct method on a field", "let w = W { b: Box { v: 250 } }; let p = w.b.pick(true); let x: u8 = w.b.v; print(p); print(x);"},
		{"enum method with its own type parameter", "let o = Opt.Some(2.5); let p = o.pick(true); match (o) { Opt.Some(v) => { let y: f32 = v; print(y); }, Opt.None => { } } print(p);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(pre + "function main(): void { " + tc.body + " }\n")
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

func TestMatchOnAPartOfALiteralLocalFollowsItsUseInRecheck(t *testing.T) {
	const pre = "enum Opt[T] { Some(T), None }\nstruct W[T] { o: Opt[T] }\nfunction id[T](x: T): T { return x; }\n"
	for _, tc := range []struct{ name, body string }{
		{"tuple part", "let t = (Opt.Some(250), 1); match (t.0) { Opt.Some(v) => { let x: u8 = v; print(id(x) + 10); }, Opt.None => { } }"},
		{"field", "let w = W { o: Opt.Some(250) }; match (w.o) { Opt.Some(v) => { let x: u8 = v; print(id(x) + 10); }, Opt.None => { } }"},
		{"element with a tuple pattern", "let a = [Opt.Some((250, 1))]; match (a[0]) { Opt.Some((p, q)) => { let x: u8 = p; print(id(x) + 10); print(q); }, Opt.None => { } }"},
		{"composite payload of a field", "let w = W { o: Opt.Some((250, 2.5)) }; match (w.o) { Opt.Some(pr) => { let x: u8 = pr.0; let y: f32 = pr.1; print(id(x) + 10); print(id(y)); }, Opt.None => { } }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(pre + "function main(): void { " + tc.body + " }\n")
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

// A generic call takes the type argument that a literal part of an argument
// local gets from a later use, as a method call on the local does (#20483).
func TestGenericCallFollowsTheLiteralPartOfItsArgumentInRecheck(t *testing.T) {
	const pre = "struct Pair[A, B] { a: Option[A], b: B }\n" +
		"struct Bx[T] { v: T }\n" +
		"function (p: Pair[A, B]) first(d: A): A { return match (p.a) { Some(x) => x, None => d }; }\n" +
		"function keep[A, B](p: Pair[A, B], d: A): A { return match (p.a) { Some(x) => x, None => d }; }\n" +
		"function getb[A, B](p: Pair[A, B], d: A): B { return p.b; }\n" +
		"function kb[T](b: Bx[T]): T { return b.v; }\n" +
		"function kt[A, B](t: (A, B), d: A): A { return d; }\n"
	for _, tc := range []struct{ name, body string }{
		{"open struct local", `let p = Pair { a: None, b: 2 }; print(keep(p, "s")); let q: u8 = p.b; print(q);`},
		{"typed open part", `let n: i64 = 4; let p = Pair { a: Some(n), b: 2 }; print(keep(p, 9)); let q: u8 = p.b; print(q);`},
		{"result of the literal part", `let p = Pair { a: None, b: 2 }; let r = getb(p, "s"); let q: u8 = p.b; print(q); print(r);`},
		{"two calls", `let p = Pair { a: None, b: 2 }; print(keep(p, "s")); print(keep(p, "t")); let q: u8 = p.b; print(q);`},
		{"method call first", `let p = Pair { a: None, b: 2 }; print(p.first("s")); print(keep(p, "t")); let q: u8 = p.b; print(q);`},
		{"struct literal local", `let b = Bx { v: 2 }; print(kb(b)); let q: u8 = b.v; print(q);`},
		{"tuple local", `let t = ("s", 2); print(kt(t, "x")); let q: u8 = t.1; print(q);`},
		{"float part", `let p = Pair { a: None, b: 2.5 }; print(keep(p, "s")); let q: f32 = p.b; print(q);`},
		{"float part of a printed call", `let b = Bx { v: 2.5 }; print(kb(b)); let q: f32 = b.v; print(q);`},
		{"float part of a tuple", `let t = ("s", 2.5); print(kt(t, "x")); let q: f32 = t.1; print(q);`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(pre + "function main(): void { " + tc.body + " }\n")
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
