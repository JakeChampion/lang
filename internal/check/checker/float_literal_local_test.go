package checker

import "testing"

// A float literal local, or a float literal inside an enum, struct, tuple or
// array local, takes the width of its first use.
func TestFloatLiteralLocalSettlesAtItsFirstUse(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"scalar", "function main(): i32 { let x = 0.1; let z: f64 = x; let y: f32 = x; return 0; }\n", "E003"},
		{"scalar widens", "function main(): i32 { let x = 1.5; let y: f32 = x; let z: f64 = x; return 0; }\n", ""},
		{"scalar copy", "function main(): i32 { let a = 1.5; let y = a; let z: f64 = y; let d: f32 = a; return 0; }\n", "E003"},
		{"enum payload", "function main(): i32 { let o = Some(1.5); let c: Option[f32] = o; let d: Option[f64] = o; return 0; }\n", "E003"},
		{"enum payload beside an error type", "function main(): i32 { let r = Ok(1.5); let c: Result[f32, string] = r; let d: Result[f64, string] = r; return 0; }\n", "E003"},
		{"enum payload array", "function main(): i32 { let o = Some([1.5]); let c: Option[f32[]] = o; let d: Option[f64[]] = o; return 0; }\n", "E003"},
		{"enum payload name", "function main(): i32 { let o = Some(1.5); let x: f32 = 2.0; let y = match (o) { Some(v) => v + x, None => x }; let d: Option[f64] = o; return 0; }\n", "E003"},
		{"struct field", "struct Box[T] { v: T }\nfunction main(): i32 { let b = Box { v: 1.5 }; let c: Box[f32] = b; let d: Box[f64] = b; return 0; }\n", "E003"},
		{"struct field read", "struct Box[T] { v: T }\nfunction main(): i32 { let b = Box { v: 1.5 }; let x: f32 = 2.0; let y = b.v + x; let d: Box[f64] = b; return 0; }\n", "E003"},
		{"tuple part", "function main(): i32 { let t = (1.5, 2); let c: (f32, i32) = t; let d: (f64, i32) = t; return 0; }\n", "E003"},
		{"array element", "function main(): i32 { let a = [1.5]; let x: f32 = 2.0; let y = a[0] + x; let d: f64[] = a; return 0; }\n", "E003"},
		{"to_string leaves it open", "function main(): i32 { let x = 0.1; print(x.to_string()); let y: f32 = x; return 0; }\n", ""},
		{"f-string leaves it open", "function main(): i32 { let x = 0.1; let s = f\"{x}\"; let y: f32 = x; print(s); return 0; }\n", ""},
		{"value if arm", "function main(): i32 { let x = 0.1; let y = if (true) { x } else { 0.2 }; let z: f64 = y; let w: f32 = x; return 0; }\n", "E003"},
		{"arithmetic copy", "function main(): i32 { let x = 0.1; let y = x * 2.0; let z: f64 = y; let w: f32 = x; return 0; }\n", "E003"},
		{"array append", "function main(): i32 { let a = [0.1, 0.2]; let b = a.append(0.3); let c: f32[] = b; let d: f64[] = a; return 0; }\n", "E003"},
		{"unused payload stays f64", "function main(): i32 { let o = Some(0.1); let d: Option[f64] = o; return 0; }\n", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// An integer literal beside an operand that reads a float literal local takes
// the float type of that local, as it does beside a declared float.
func TestIntegerLiteralTakesAFloatLiteralLocal(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"right operand", "function main(): i32 { let x = 2.5; let y = x / 2; let z: f32 = y; return 0; }\n", ""},
		{"left operand", "function main(): i32 { let x = 2.5; let b = 3 > x; let w: f32 = x; return 0; }\n", ""},
		{"tree operand", "function main(): i32 { let x = 0.5; let y = (x + 1.0) * -(2 + 1); let z: f32 = y; return 0; }\n", ""},
		{"tuple part", "function main(): i32 { let t = (2.5, 1); let y = t.0 / 2; let z: f32 = t.0; return 0; }\n", ""},
		{"array element", "function main(): i32 { let a = [2.5]; let y = a[0] / 2; return 0; }\n", ""},
		{"payload", "function main(): i32 { let o = Some(2.5); let y = match (o) { Some(v) => v / 2, None => 0.0 }; return 0; }\n", ""},
		{"call operand", "function id[T](x: T): T { return x; }\nfunction main(): i32 { let y = id(2.5) / 2; return 0; }\n", "E009"},
		{"copy settles the local", "function main(): i32 { let x = 0.1; let y = x / 2; let z: f64 = y; let w: f32 = x; return 0; }\n", "E003"},
		{"integer literal local", "function main(): i32 { let x = 2.5; let n = 2; let y = x / n; return 0; }\n", "E009"},
		{"wide literal", "function main(): i32 { let x = 2.5; let y = x / 3000000000; return 0; }\n", ""},
		{"two literals", "function main(): i32 { let y = 2.5 / 2; return 0; }\n", "E009"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// print and a method call are not typed places, so an arithmetic value of a
// float literal local that they take leaves the local open.
func TestPrintOfAFloatLiteralTreeLeavesTheLocalOpen(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"product", "function main(): () { let q = 2.5; print(q * 2.0); let t: f32 = q; }\n", ""},
		{"negation", "function main(): () { let q = 2.5; print(-q); let t: f32 = q; }\n", ""},
		{"integer literal", "function main(): () { let q = 2.5; print(q + 1); let t: f32 = q; }\n", ""},
		{"two locals", "function main(): () { let q = 2.5; let r = 1.5; print(q * r); let t: f32 = q; let u: f32 = r; }\n", ""},
		{"method receiver", "function main(): () { let q = 2.5; let s = (q * 2.0).to_string(); let t: f32 = q; }\n", ""},
		{"field", "struct Box[T] { v: T }\nfunction main(): () { let s = Box { v: 2.5 }; print(s.v * 2.0); let t: Box[f32] = s; }\n", ""},
		{"integer local", "function main(): () { let n = 5; print(n + 1); let t: i64 = n; }\n", ""},
		{"typed place settles it", "function main(): () { let q = 2.5; let p: f64 = q * 2.0; let t: f32 = q; }\n", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// The instance of a generic call follows the first open literal argument of
// a type parameter. Each other argument of the parameter must fit it.
func TestGenericCallFollowsALiteralArgument(t *testing.T) {
	const g = "function g[T](a: T, b: T): T { return b; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"widens the other argument", "let a = 5; let y: i32 = 1; let r = g(a, y); let b: i64 = a;", ""},
		{"narrower other argument", "let a = 5; let y: i32 = 1; let r = g(a, y); let b: u8 = a;", "E003"},
		{"tuple part", "let p = (5, 1); let y: i32 = 1; let r = g(p.0, y); let q: (i32, i32) = p;", ""},
		{"wider tuple part", "let p = (5, 1); let y: i32 = 1; let r = g(p.0, y); let q: (i64, i32) = p;", "E003"},
		{"tree", "let a = 5; let y: i32 = 1; let r = g(a + 1, y); let b: i64 = a;", ""},
		{"second literal fits", "let a = 5; let b = 6; print(g(a, b)); let c: i64 = a; let d: u8 = b;", ""},
		{"second literal does not fit", "let a = 5; let b = 6; print(g(a, b)); let c: i32 = a; let d: i64 = b;", "E038"},
		{"result local links the literals", "let a = 5; let b = 6; let r = g(a, b); let c: i64 = a; let d: u8 = b;", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, g+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestTypedArgumentDecidesAGenericTypeArgument(t *testing.T) {
	const g = "function g[T](a: T, b: T): T { return b; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"typed argument first", "let a = 5; let y: i32 = 1; print(g(y, a)); let b: i64 = a;", ""},
		{"typed argument first, narrower use", "let a = 5; let y: i32 = 1; print(g(y, a)); let b: u8 = a;", "E003"},
		{"wider typed argument first", "let a = 5; let y: i64 = 1; print(g(y, a)); let b: i32 = a;", "E003"},
		{"typed result place", "let a = 5; let y: i32 = 1; let r: i32 = g(y, a); let b: i64 = a;", ""},
		{"typed argument second", "let a = 5; let y: i32 = 1; let r: i32 = g(a, y); let b: i64 = a;", ""},
		{"result follows the typed argument", "let a = 5; let y: i32 = 1; let r = g(a, y); let b: i16 = r;", "E003"},
		{"typed float first", "let q = 2.5; let x: f32 = 1.5; let r: f32 = g(x, q); let t: f64 = q;", ""},
		{"typed float second", "let q = 2.5; let x: f32 = 1.5; let r: f32 = g(q, x); let t: f64 = q;", ""},
		{"typed float decides the local", "let q = 2.5; let x: f32 = 1.5; print(g(x, q)); let t: f32 = q;", ""},
		{"float literal beside a typed float", "let x: f32 = 1.5; let r: f32 = g(2.5, x);", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, g+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestIntegerLiteralAssignedToAnOpenFloatLocal(t *testing.T) {
	for _, test := range []struct {
		name, body, codes string
	}{
		{"bare literal", "let x = 1.5; x = 2; print(x);", ""},
		{"literal tree", "let x = 1.5; x = (2 + 3) * 4; print(x);", ""},
		{"negative literal takes a later f32", "let x = 1.5; x = -2; let y: f32 = x;", ""},
		{"wide literal", "let x = 1.5; x = 3000000000; print(x);", ""},
		{"float after the literal", "let x = 1.5; x = 2; x = 2.5; print(x);", ""},
		{"integer literal local", "let n = 1; let x = 1.5; x = n; print(x);", "E003"},
		{"tree that reads an integer literal local", "let n = 1; let x = 1.5; x = n + 1; print(x);", "E003"},
		{"typed integer", "let n: i32 = 2; let x = 1.5; x = n; print(x);", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, "function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// An integer literal stored to a float literal part of a composite local is a
// float, as it is for a scalar local. A generic call that only literals bind
// takes the width of the first use of the local (#20490). The oracle checks a
// generic program twice, so each program is checked twice.
func TestIntegerLiteralStoredToAFloatLiteralLocal(t *testing.T) {
	const idt = "function idt[T](t: T): T { return t; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"array literal", "let x = [1.5]; x = [2]; print(x[0]);", ""},
		{"array literal takes a later f32", "let x = [1.5]; x = [2]; let y: f32[] = x;", ""},
		{"tuple literal", "let x = (1.5, 2); x = (2, 3); let y: (f32, u8) = x;", ""},
		{"payload", "let o = Some(1.5); o = Some(2); let p: Option[f32] = o;", ""},
		{"scalar call", "let x = 1.5; x = idt(2); print(x);", ""},
		{"array call", "let x = [1.5]; x = idt([2]); print(x[0]);", ""},
		{"array call takes a later f32", "let x = [1.5]; x = idt([2]); let y: f32[] = x;", ""},
		{"payload call takes a later f32", "let o = Some(1.5); o = idt(Some(2)); let p: Option[f32] = o;", ""},
		{"call in a value if", "let x = if (true) { idt([2]) } else { [2.5] }; print(x[0]);", ""},
		{"call in a value if takes a later f32", "let x = if (true) { idt([2]) } else { [2.5] }; let y: f32[] = x;", ""},
		{"integer literal local", "let x = [1.5]; let n = 2; x = [n];", "E003"},
		{"integer literal local in an array call", "let x = [1.5]; let n = 2; x = idt([n]);", "E003"},
		{"integer literal local in a sum in an array call", "let x = [1.5]; let n = 2; x = idt([n + 1]);", "E003"},
		{"integer literal local in a tuple call", "let x = (1.5, 2); let n = 2; x = idt((n, 3));", "E003"},
		{"integer literal local at an integer part of a tuple call", "let x = (1.5, 2); let n = 2; x = idt((3, n)); let y: (f32, u8) = x;", ""},
		{"float call to an integer local", "let x = [1]; x = idt([1.5]);", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkTwice(t, idt+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A float part of a local that no use settles takes its default when an
// integer literal gives it, so a generic call of that literal binds a float.
func TestUnusedFloatPartOfAnIntegerLiteralCall(t *testing.T) {
	const decls = "function idt[T](t: T): T { return t; }\nstruct Box[T] { v: T }\n"
	for _, test := range []struct {
		name, body string
	}{
		{"array", "let x = if (true) { idt([2]) } else { [2.5] };"},
		{"nested array", "let x = if (true) { idt([[2]]) } else { [[2.5]] };"},
		{"tuple", "let x = if (true) { idt((2, 3)) } else { (2.5, 3) };"},
		{"payload", "let x = if (true) { idt(Some(2)) } else { Some(2.5) };"},
		{"struct", "let x = if (true) { idt(Box { v: 2 }) } else { Box { v: 2.5 } };"},
		{"match", "let x = match (true) { true => idt([2]), _ => [2.5] };"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkTwice(t, decls+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != "" {
				t.Fatalf("want no codes, got %q: %v", got, err)
			}
		})
	}
}

func TestLiteralPatternOnAnOpenFloatLocal(t *testing.T) {
	for _, test := range []struct {
		name, body, codes string
	}{
		{"integer pattern", "let x = 2.0; let n = match (x) { 2 => 1, _ => 3 }; let y: f32 = x;", ""},
		{"integer tuple element pattern", "let t = (2.0, 1); let n = match (t) { (2, 1) => 1, _ => 3 };", ""},
		{"float pattern", "let x = 0.1; let n = match (x) { 0.1 => 1, _ => 3 }; let y: f32 = x;", ""},
		{"string pattern", "let x = 0.1; let n = match (x) { \"a\" => 1, _ => 3 };", "E035"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, "function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestCompositePartFollowsTheLiteralLocalItReads(t *testing.T) {
	const p = "struct P[T] { a: T }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"enum payload integer", "let n = 1; let v = Some(n); let y: u8 = n; let z: Option[i64] = v;", "E003"},
		{"enum payload float", "let x = 0.1; let v = Some(x); let y: f32 = x; let z: Option[f64] = v;", "E003"},
		{"struct field float", "let x = 0.1; let v = P { a: x }; let y: f32 = x; let z: P[f64] = v;", "E003"},
		{"struct field integer", "let n = 1; let v = P { a: n }; let y: u8 = n; let z: P[i64] = v;", "E003"},
		{"struct field float tree", "let x = 0.1; let v = P { a: x * 2.0 }; let y: f32 = x; let z: P[f64] = v;", "E003"},
		{"local follows the struct field", "let n = 1; let v = P { a: n }; let y: u8 = v.a; let z: i64 = n;", ""},
		{"tuple part float", "let x = 0.1; let v = (x, 1); let y: f32 = x; let z: (f64, i32) = v;", "E003"},
		{"tuple part float tree", "let x = 0.1; let v = (x + 0.0, 1); let y: f32 = x; let z: (f64, i32) = v;", "E003"},
		{"array of tuples float tree", "let x = 0.1; let v = [(x * 2.0, 1)]; let y: f32 = x; let z: (f64, i32)[] = v;", "E003"},
		{"local follows the composite", "let x = 0.1; let v = Some(x); let z: Option[f32] = v; let y: f32 = x;", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, p+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestNestedPartFollowsTheCompositeItReads(t *testing.T) {
	const p = "struct P[T] { a: T }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"tuple holds a struct local", "let n = 1; let p = P { a: n }; let t = (p, 1); let y: u8 = n; let z: (P[u8], i32) = t;", ""},
		{"tuple holds a struct local at a wider place", "let n = 1; let p = P { a: n }; let t = (p, 1); let y: u8 = n; let z: (P[i64], i32) = t;", "E003"},
		{"struct holds a tuple literal", "let n = 1; let p = P { a: (n, 2) }; let y: u8 = n; let z: P[(u8, i32)] = p;", ""},
		{"struct holds a tuple literal at a wider place", "let n = 1; let p = P { a: (n, 2) }; let z: P[(i64, i32)] = p; let y: u8 = n;", "E003"},
		{"struct holds a tuple local", "let n = 1; let t = (n, 2); let p = P { a: t }; let y: u8 = n; let z: P[(u8, i32)] = p;", ""},
		{"enum holds a tuple literal", "let n = 1; let o = Some((n, 2)); let y: u8 = n; let z: Option[(i64, i32)] = o;", "E003"},
		{"tuple holds a float tuple local", "let x = 0.1; let p = (x, 2); let t = (p, 1); let y: f32 = x; let z: ((f64, i32), i32) = t;", "E003"},
		{"branch follows the local", "let x = 0.1; let p = (x, 2); let t = if (true) { p } else { (0.2, 3) }; let y: f32 = x; let z: (f32, i32) = t;", ""},
		{"branch follows the local at a wider place", "let x = 0.1; let p = (x, 2); let t = if (true) { p } else { (0.2, 3) }; let y: f32 = x; let z: (f64, i32) = t;", "E003"},
		{"nested branch follows the local", "let x = 0.1; let p = (x, 2); let t = if (true) { (p, 1) } else { ((0.2, 3), 4) }; let y: f32 = x; let z: ((f32, i32), i32) = t;", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, p+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestOpenFloatLiteralArgumentLeadsAGenericTypeArgument(t *testing.T) {
	const g = "function g[T](a: T, b: T): T { return b; }\nfunction first[T](a: T, b: T): T { return a; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"leader settles later", "let q = 2.5; print(first(q, 1.5)); let s: f32 = q;", ""},
		{"both locals settle later", "let q = 2.5; let p = 1.5; print(g(q, p)); let r: f32 = q; let s: f32 = p;", ""},
		{"other local keeps f64", "let q = 2.5; let p = 1.5; print(g(q, p)); let r: f32 = q;", "E038"},
		{"result local links the locals", "let q = 2.5; let p = 1.5; let r = g(q, p); let s: f32 = q; let u: f32 = r;", ""},
		{"no later use", "let q = 2.5; let p = 1.5; print(g(q, p)); let r: f64 = q;", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, g+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestGenericCallFollowsItsCompositeArgument(t *testing.T) {
	const p = "struct P[T] { a: T }\nfunction id[T](a: T): T { return a; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"struct argument float", "let x = 0.1; let p = id(P { a: x }); let y: f32 = x; print(p.a);", ""},
		{"struct argument integer", "let n = 1; let p = id(P { a: n }); let y: u8 = n; print(p.a);", ""},
		{"tuple argument float", "let x = 0.1; let p = id((x, 2)); let y: f32 = x; print(p.0);", ""},
		{"local settles the argument", "let n = 1; let p = id(P { a: n }); let z: P[u8] = p; let y: u8 = n;", ""},
		{"struct argument at a wider place", "let x = 0.1; let p = id(P { a: x }); let y: f32 = x; let z: P[f64] = p;", "E003"},
		{"tuple argument at a wider place", "let n = 1; let p = id((n, 2)); let y: u8 = n; let z: (i64, i32) = p;", "E003"},
		{"typed argument stays", "let v: f64 = 0.5; let p = id(P { a: v }); let z: P[f32] = p;", "E003"},
		{"element of an array local", "let x = 0.1; let p = (x, 2); let t = [p]; let u = t[0]; let y: f32 = x; print(u.0);", ""},
		{"element of an array local at a wider place", "let x = 0.1; let p = (x, 2); let t = [p]; let u = t[0]; let y: f32 = x; let z: (f64, i32) = u;", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, p+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestArrayStepFollowsItsLiteralLocal(t *testing.T) {
	const p = "struct P[T] { a: T }\nfunction id[T](a: T): T { return a; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"append float", "let x = 0.1; let a = [x]; let b = a.append(0.2); let y: f32 = x; print(b[1]);", ""},
		{"append integer", "let n = 200; let a = [n]; let b = a.append(100); let y: u8 = n; print(b[1] + 100);", ""},
		{"with float", "let x = 0.1; let a = [x]; let b = a.with(0, 0.2); let y: f32 = x; print(b[0]);", ""},
		{"append at a wider place", "let x = 0.1; let a = [x]; let b = a.append(0.2); let y: f32 = x; let z: f64[] = b;", "E003"},
		{"append out of range", "let n = 1; let a = [n]; let b = a.append(300); let y: u8 = n;", "E047"},
		{"append on a tuple part", "let x = 0.1; let t = ([x], 2); let b = t.0.append(0.2); let y: f32 = x; print(b[1]);", ""},
		{"append on a tuple part at a wider place", "let x = 0.1; let t = ([x], 2); let b = t.0.append(0.2); let y: f32 = x; let z: f64[] = b;", "E003"},
		{"append on a tuple part out of range", "let n = 1; let t = ([n], 1); let b = t.0.append(300); let y: u8 = n;", "E047"},
		{"with on an array element", "let x = 0.1; let r = [[x]]; let b = r[0].with(0, 0.2); let y: f32 = x; print(b[0]);", ""},
		{"typed destination of a tuple part", "let x = 0.1; let t = ([x], 2); let b: f32[] = t.0; let z: f64[] = t.0;", "E003"},
		{"typed destination of an array element out of range", "let n = 300; let r = [[n]]; let b: u8[] = r[0];", "E047"},
		{"typed destination of an append on a tuple part", "let n = 1; let t = ([n], 1); let b: u8[] = t.0.append(2); let c: i64 = n; print(b[1]);", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, p+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestCastFollowsItsFloatLiteralLocal(t *testing.T) {
	for _, test := range []struct {
		name, body, codes string
	}{
		{"cast to an integer", "let x = 1.5; let y = x as i32; let z: f32 = x; print(y);", ""},
		{"cast of a float tree", "let x = 0.5; let y = (x + 1.0) as i32; let z: f32 = x; print(y);", ""},
		{"cast to a float", "let x = 1.5; let y = x as f32; let z: f64 = x; print(z);", ""},
		{"cast then a wider array", "let x = 1.5; let a = [x]; let y = x as u8; let z: f32 = x; let v: f64[] = a;", "E003"},
		{"fixed local stays", "let x = 1.5; let a = [x]; let z: f32 = x; let y = x as i32; let v: f64[] = a;", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, "function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestStructUpdateFollowsItsBase(t *testing.T) {
	const p = "struct P[T] { a: T }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"update out of range", "let n = 2; let p = P { a: n }; let q = P { ...p, a: 300 }; let y: u8 = n;", "E047"},
		{"destination of the update out of range", "let n = 2; let p = P { a: n }; let q = P { ...p, a: 300 }; let z: P[u8] = q;", "E047"},
		{"base at a wider place", "let n = 2; let p = P { a: n }; let q = P { ...p, a: 3 }; let z: P[u8] = q; let w: P[i64] = p;", "E003"},
		{"typed base stays", "let v: f64 = 0.5; let p = P { a: v }; let q = P { ...p, a: 0.2 }; let z: P[f32] = q;", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, p+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestNestedStructLiteralFollowsItsLocal(t *testing.T) {
	const p = "struct P[T] { a: T }\nstruct Q[T] { p: P[T] }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"nested literal at a narrow place", "let q = Q { p: P { a: 2 } }; let z: Q[u8] = q;", ""},
		{"nested read at a narrow place", "let n = 2; let q = Q { p: P { a: n } }; let z: Q[u8] = q; let y: u8 = n;", ""},
		{"nested read settled first", "let n = 2; let q = Q { p: P { a: n } }; let y: u8 = n; let z: Q[i32] = q;", "E003"},
		{"nested literal out of range", "let n = 300; let q = Q { p: P { a: n } }; let z: Q[u8] = q;", "E047"},
		{"nested read in a tuple", "let n = 2; let t = (Q { p: P { a: n } }, 1); let y: u8 = n; let z: (Q[i32], i32) = t;", "E003"},
		{"nested literal in a tuple out of range", "let n = 300; let t = (Q { p: P { a: n } }, 1); let z: (Q[u8], i32) = t;", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, p+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestStructPayloadFollowsItsEnumLocal(t *testing.T) {
	const p = "struct P[T] { a: T }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"literal payload at a narrow place", "let o = Some(P { a: 2 }); let z: Option[P[u8]] = o;", ""},
		{"literal payload of a result", "let o = Ok(P { a: 2 }); let z: Result[P[u8], string] = o;", ""},
		{"read payload settles its local", "let n = 2; let o = Some(P { a: n }); let y: u8 = n;", ""},
		{"read payload at a wider place", "let n = 2; let o = Some(P { a: n }); let y: u8 = n; let z: Option[P[i32]] = o;", "E003"},
		{"read payload out of range", "let n = 300; let o = Some(P { a: n }); let z: Option[P[u8]] = o;", "E047"},
		{"float payload at a wider place", "let x = 0.1; let o = Some(P { a: x }); let y: f32 = x; let z: Option[P[f64]] = o;", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, p+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestCompositePayloadBindingFollowsItsEnumLocal(t *testing.T) {
	const p = "struct P[T] { a: T }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"tuple payload", "let o = Some((2, 1)); match (o) { Some(p) => { let w: (u8, i32) = p; }, None => {} }", ""},
		{"array payload", "let o = Some([2]); match (o) { Some(p) => { let w: u8[] = p; }, None => {} }", ""},
		{"struct payload", "let o = Some(P { a: 2 }); match (o) { Some(p) => { let w: P[u8] = p; }, None => {} }", ""},
		{"if let", "let o = Some((2, 1)); if let Some(p) = o { let w: (u8, i32) = p; }", ""},
		{"float payload", "let o = Some((0.5, 1)); match (o) { Some(p) => { let w: (f32, i32) = p; }, None => {} }", ""},
		{"binding settles the local", "let o = Some((2, 1)); match (o) { Some(p) => { let w: (u8, i32) = p; }, None => {} } let z: Option[(i64, i32)] = o;", "E003"},
		{"local settles the binding", "let o = Some((2, 1)); let z: Option[(u8, i32)] = o; match (o) { Some(p) => { let w: (i64, i32) = p; }, None => {} }", "E003"},
		{"binding out of range", "let o = Some((300, 1)); match (o) { Some(p) => { let w: (u8, i32) = p; }, None => {} }", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, p+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestCompositeInStructOrPayloadFollowsItsLocal(t *testing.T) {
	const p = "struct P[T] { a: T }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"tuple field", "let p = P { a: (2, 1) }; let z: P[(u8, i32)] = p;", ""},
		{"array field", "let p = P { a: [2] }; let z: P[u8[]] = p;", ""},
		{"option field", "let p = P { a: Some(2) }; let z: P[Option[u8]] = p;", ""},
		{"nested constructor", "let o = Some(Some(P { a: 2 })); let z: Option[Option[P[u8]]] = o;", ""},
		{"array of payloads", "let a = [Some(P { a: 2 })]; let z: Option[P[u8]][] = a;", ""},
		{"read in an array field", "let n = 2; let p = P { a: [n] }; let y: u8 = n; let z: P[i32[]] = p;", "E003"},
		{"nested constructor out of range", "let o = Some(Some(P { a: 300 })); let z: Option[Option[P[u8]]] = o;", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, p+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestCompositeFieldSettlesItsStructLocal(t *testing.T) {
	const p = "struct P[T] { a: T }\nstruct Q[T] { p: P[T] }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"tuple field", "let p = P { a: (2, 1) }; let z: (u8, i32) = p.a;", ""},
		{"array field", "let p = P { a: [2] }; let z: u8[] = p.a;", ""},
		{"part of a tuple field", "let p = P { a: (2, 1) }; let z: u8 = p.a.0;", ""},
		{"struct field", "let q = Q { p: P { a: 2 } }; let z: P[u8] = q.p;", ""},
		{"copy of a tuple field", "let p = P { a: (2, 1) }; let w = p.a; let z: (u8, i32) = w;", ""},
		{"copy of a struct field", "let q = Q { p: P { a: 2 } }; let w = q.p; let z: P[u8] = w;", ""},
		{"field settles the local", "let q = Q { p: P { a: 2 } }; let z: P[u8] = q.p; let k: Q[i64] = q;", "E003"},
		{"field out of range", "let p = P { a: (300, 1) }; let z: (u8, i32) = p.a;", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, p+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestTuplePayloadPatternFollowsItsEnumLocal(t *testing.T) {
	for _, test := range []struct {
		name, body, codes string
	}{
		{"match", "let o = Some((2, 1)); match (o) { Some((x, y)) => { let z: u8 = x; }, None => {} }", ""},
		{"if let", "let o = Some((2, 1)); if let Some((x, y)) = o { let z: u8 = x; }", ""},
		{"nested tuple", "let o = Some(((2, 3), 1)); match (o) { Some(((a, b), c)) => { let z: u8 = b; }, None => {} }", ""},
		{"float part", "let o = Some((0.5, 1)); match (o) { Some((x, _)) => { let z: f32 = x; }, None => {} }", ""},
		{"pattern settles the local", "let o = Some((2, 1)); match (o) { Some((x, y)) => { let z: u8 = x; }, None => {} } let k: Option[(i64, i32)] = o;", "E003"},
		{"pattern out of range", "let o = Some((300, 1)); match (o) { Some((x, y)) => { let z: u8 = x; }, None => {} }", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, "function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestValueBranchOfATupleLocalFollowsIt(t *testing.T) {
	for _, test := range []struct {
		name, body, codes string
	}{
		{"if", "let t = (2, 1); let w = if (true) { t } else { (0, 0) }; let z: (u8, i32) = w;", ""},
		{"match on a payload", "let o = Some((2, 1)); let w = match (o) { Some(p) => p, None => (0, 0) }; let z: (u8, i32) = w;", ""},
		{"branch settles the local", "let t = (2, 1); let w = if (true) { t } else { (0, 0) }; let z: (u8, i32) = w; let k: (i64, i32) = t;", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, "function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestRangeIndexFollowsItsOpenBound(t *testing.T) {
	for _, test := range []struct {
		name, body, codes string
	}{
		{"index settles the bound", "let n = 3; for i in 0..n { let z: u8 = i; } let k: u8 = n;", ""},
		{"bound out of range", "let n = 300; for i in 0..n { let z: u8 = i; print(z); }", "E047"},
		{"low bound out of range", "let m = 300; let n = 2; for i in m..n { let z: u8 = i; }", "E047"},
		{"inclusive bound", "let n = 300; for i in 0..=n { let z: u8 = i; }", "E047"},
		{"bound settles the index", "let n = 3; let k: i64 = n; for i in 0..n { let z: u8 = i; }", "E003"},
		{"typed bound", "let n: i64 = 3; for i in 0..n { let z: u8 = i; }", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, "function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestComparisonLinksItsOpenOperands(t *testing.T) {
	for _, test := range []struct {
		name, body, codes string
	}{
		{"less than", "let x = 2; let i = 0; let b = i < x; let z: u8 = i; let k: i64 = x; print(b);", ""},
		{"equal", "let x = 2; let i = 0; let b = i == x; let z: u8 = i; let k: i64 = x; print(b);", ""},
		{"not equal", "let x = 2; let i = 0; let b = x != i; let z: u8 = i; let k: i64 = x; print(b);", ""},
		{"compound operands", "let x = 2; let i = 0; let b = i + 1 < x * 2; let z: u8 = i; let k: i64 = x; print(b);", ""},
		{"if condition", "let x = 2; let i = 0; if (i < x) { let z: u8 = i; } let k: i64 = x; print(k);", ""},
		{"range bound", "let n = 3; for i in 0..n { let z: u8 = i; } let k: i64 = n; print(k);", ""},
		{"first use settles both", "let x = 2; let i = 0; let b = i < x; let k: i64 = x; let z: u8 = i; print(b);", "E003"},
		{"linked literal out of range", "let x = 300; let i = 0; let b = i == x; let z: u8 = i; print(b);", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, "function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestLambdaFollowsItsLiteralLocal(t *testing.T) {
	const apply = "function apply[T](g: () => T): T { return g(); }\n"
	const keep = "function keep[T](x: T): T { return x; }\n"
	const wrap = "function wrap[T](g: () => T): () => T { return g; }\n"
	const pick = "function pick[T](a: T, b: () => T): T { return b(); }\n"
	for _, test := range []struct {
		name, pre, body, codes string
	}{
		{"float local settles first", "", "let x = 0.1; let f = () => x; let y: f32 = x; print(f());", ""},
		{"float call settles the local", "", "let x = 0.5; let f = () => x; let y: f32 = f(); print(y);", ""},
		{"integer local settles first", "", "let n = 1; let f = () => n; let y: u8 = n; print(f());", ""},
		{"call settles the local", "", "let n = 1; let f = () => n; let y: u8 = f(); let k: i64 = n; print(y);", ""},
		{"argument of a function parameter", apply, "let n = 1; let y: u8 = apply(() => n); let k: i64 = n; print(y);", ""},
		{"argument of a typed parameter", "", "let run = (g: () => i64): i64 => g(); let n = 1; print(run(() => n)); let k: i64 = n;", ""},
		{"local settles before the call", "", "let n = 1; let f = () => n; let k: i64 = n; let y: u8 = f();", "E003"},
		{"local out of range", "", "let n = 300; let f = () => n; let y: u8 = f();", "E047"},
		{"lambda in an array", "", "let n = 1; let fs = [() => n]; let y: u8 = fs[0]();", "E003"},
		{"two lambdas in an array", "", "let n = 1; let m = 300; let fs = [() => n, () => m]; let y: u8 = fs[1]();", "E003"},
		{"float lambda in an array", "", "let n = 0.5; let fs = [() => n]; let z: f32 = n;", "E003"},
		{"assigned lambda", "", "let n = 1; let m = 300; let f = () => n; f = () => m; let y: u8 = f();", "E003"},
		{"lambda local in a tuple", "", "let n = 1; let f = () => n; let t = (f, 2); let y: u8 = n;", "E003"},
		{"argument of a type parameter", keep, "let n = 1; let g = keep(() => n); let y: u8 = g();", "E003"},
		{"argument of a wrapping call", wrap, "let n = 1; let h = wrap(() => n); let y: u8 = h();", "E003"},
		{"float tree follows the local", "", "let n = 0.5; let f = () => n * 2.0; let y: f32 = f(); let k: f64 = n; print(y);", ""},
		{"float tree after the local settles", "", "let n = 0.5; let f = () => -n + 1.0; let k: f64 = n; let y: f32 = f();", "E003"},
		{"lambda local of the body", "", "let n = 1; let g = () => { let f = () => n; return f(); }; let y: u8 = g(); print(y);", ""},
		{"computed local of the body", "", "let n = 1; let g = () => { let m = n + 1; return m * 2; }; let y: u8 = g(); print(y);", ""},
		{"literal local of the body", "", "let g = () => { let m = 3; return m; }; let y: u8 = g(); print(y);", ""},
		{"literal local of the body out of range", "", "let g = () => { let m = 300; return m; }; let y: u8 = g(); print(y);", "E047"},
		{"lambda in a function field", "struct S { f: () => u8 }\n", "let n = 1; let s = S { f: () => n }; let k: i64 = n; print(s.f());", ""},
		{"lambda in a function field out of range", "struct S { f: () => u8 }\n", "let n = 300; let s = S { f: () => n }; print(s.f());", "E047"},
		{"lambda returned as a function type", "function mk(): () => u8 { let n = 1; return () => n; }\n", "print(mk()());", ""},
		{"lambda returned as a function type out of range", "function mk(): () => u8 { let n = 300; return () => n; }\n", "print(mk()());", "E047"},
		{"lambda argument beside a local", pick, "let n = 1; let m = 3; let y: u8 = pick(n, () => m); let k: i64 = m; print(y);", ""},
		{"lambda argument beside a local out of range", pick, "let n = 1; let m = 300; let y: u8 = pick(n, () => m); print(y);", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A lambda that returns an integer literal local has the type of that local,
// which does not become a float. A later integer use of the call settles it.
func TestLambdaKeepsItsIntegerLocal(t *testing.T) {
	const before = "enum Opt[T] { Has(T), No }\nfunction (o: Opt[T]) or(f: () => T): T { match o { Has(v) => v, No => f() } }\nfunction app[T](f: () => T): T { f() }\nfunction two[T](a: Opt[T], f: () => T): T { f() }\nfunction main(): () { "
	for _, test := range []struct {
		name, src, codes string
	}{
		{"only argument", "let n = 5; let q: f64 = app(() => n);", "E003"},
		{"beside a literal", "let n = 5; let q: f32 = two(Has(3), () => n);", "E003"},
		{"beside an integer use", "let n = 5; let q: f32 = two(Has(3), () => n); let a = [1, 2]; print(a[n]);", "E003"},
		{"literal result", "let q: f32 = two(Has(3), () => 5);", ""},
		{"integer place", "let n = 5; let q: u8 = two(Has(3), () => n);", ""},
		{"method, later use", "let n = 5; let q = Has(3).or(() => n); let p: u8 = q;", ""},
		{"method, later use of the local", "let n = 5; let q = Has(3).or(() => n); let p: u8 = n; let r: u8 = q;", ""},
		{"method, later uses that differ", "let n = 5; let q = Has(3).or(() => n); let p: u8 = q; let r: string = n;", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, before+test.src+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestLambdaMixesATypedAndALiteralReturn(t *testing.T) {
	for _, test := range []struct {
		name, body, codes string
	}{
		{"literal takes the typed width", "let m: u8 = 1; let f = () => { if (m > 0) { return m; } return 3; }; let y: u8 = f(); print(y);", ""},
		{"float literal takes the typed width", "let m: f32 = 0.5; let f = () => { if (m > 0.0) { return m; } return 0.25; }; let y: f32 = f(); print(y);", ""},
		{"wide literal beside an i64", "let m: i64 = 1; let f = () => { if (m > 0) { return 5000000000; } return m; }; print(f());", ""},
		{"literal out of range after", "let m: u8 = 1; let f = () => { if (m > 0) { return m; } return 300; }; print(f());", "E047"},
		{"literal out of range before", "let m: u8 = 1; let f = () => { if (m > 0) { return 300; } return m; }; print(f());", "E047"},
		{"literal beside a literal local", "let n = 1; let f = () => { if (n > 0) { return n; } return 300; }; let y: u8 = f(); print(y);", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, "function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestLambdaLiteralResultSettles(t *testing.T) {
	for _, test := range []struct {
		name, body, codes string
	}{
		{"integer result is i32", "let h = () => 300; let y: u8 = h(); print(y);", "E003"},
		{"float result is f64", "let h = () => 0.5; let y: f32 = h(); print(y);", "E003"},
		{"wide result is i64", "let h = () => 5000000000; let y: i64 = h(); print(y);", ""},
		{"i32 result widens", "let h = () => 7; let y: i64 = h(); let z = h() + 1; print(y + z);", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, "function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestLambdaCompositeResultSettles(t *testing.T) {
	for _, test := range []struct {
		name, body, codes string
	}{
		{"tuple of a local", "let n = 1; let f = () => (n, 2); let k: i64 = n; let t: (u8, i32) = f(); print(t.0);", "E003"},
		{"tuple of literals", "let f = () => (1, 2); let t: (u8, i32) = f(); print(t.0);", "E003"},
		{"float tuple", "let f = () => (0.5, 1); let t: (f32, i32) = f(); print(t.0);", "E003"},
		{"option of a local", "let n = 1; let f = () => Some(n); let o: Option[u8] = f();", "E003"},
		{"array of a local", "let n = 1; let f = () => [n]; let a: u8[] = f();", "E003"},
		{"default tuple", "let n = 1; let f = () => (n, 2); let t: (i32, i32) = f(); let k: i64 = n; print(t.0 + k);", ""},
		{"wide literal part", "let f = () => (5000000000, 1); let t: (i64, i32) = f(); print(t.0);", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, "function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestGenericCallFollowsAPartOfALiteralLocal(t *testing.T) {
	const box = "struct Box[T] { v: T }\nfunction get[T](b: Box[T]): T { return b.v; }\n"
	const tup = "function get[T](b: (T, i32)): T { return b.0; }\n"
	const arr = "function get[T](b: T[]): T { return b[0]; }\n"
	const first = "function first[T](b: (T, T)): T { return b.0; }\n"
	const pick = "struct Box[T] { v: T }\nfunction pick[T](a: T, b: Box[T]): T { return b.v; }\n"
	const wrap = "struct Box[T] { v: T }\nfunction wrap[T](b: Box[T]): Box[T] { return b; }\n"
	for _, test := range []struct {
		name, pre, body, codes string
	}{
		{"struct local", box, "let n = 1; let b = Box { v: n }; let y: u8 = get(b); let k: i64 = n; print(y);", ""},
		{"tuple local", tup, "let n = 1; let b = (n, 2); let y: u8 = get(b); let k: i64 = n; print(y);", ""},
		{"array local", arr, "let n = 1; let b = [n, 2]; let y: u8 = get(b); let k: i64 = n; print(y);", ""},
		{"float tuple local", tup, "let n = 0.5; let b = (n, 2); let y: f32 = get(b); let k: f64 = n; print(y);", ""},
		{"struct local out of range", box, "let n = 1; let b = Box { v: n }; let y: u8 = get(b); n = 300; print(y);", "E047"},
		{"tuple local out of range", tup, "let n = 300; let b = (n, 2); let y: u8 = get(b); print(y);", "E047"},
		{"local settles before the call", tup, "let n = 1; let b = (n, 2); let k: i64 = n; let y: u8 = get(b); print(y);", "E003"},
		{"untyped struct call", box, "let n = 1; let b = Box { v: n }; let z = get(b); let y: u8 = z; let k: i64 = n; print(y);", ""},
		{"untyped tuple call", tup, "let n = 1; let b = (n, 2); let z = get(b); let y: u8 = z; print(y);", ""},
		{"untyped tuple call out of range", tup, "let n = 300; let b = (n, 2); let z = get(b); let y: u8 = z; print(y);", "E047"},
		{"untyped call tree", arr, "let n = 1; let b = [n, 2]; let z = get(b) * 3; let y: u8 = z; let k: i64 = n; print(y);", ""},
		{"untyped float call", tup, "let n = 0.5; let b = (n, 2); let z = get(b); let y: f32 = z; let k: f64 = n; print(y);", ""},
		{"untyped composite result", wrap, "let n = 1; let b = Box { v: n }; let c = wrap(b); let d: Box[u8] = c; print(d.v);", ""},
		{"two parts", first, "let n = 1; let m = 2; let b = (n, m); let y: u8 = first(b); let k: i64 = m; print(y);", ""},
		{"two parts out of range", first, "let n = 1; let m = 300; let b = (n, m); let y: u8 = first(b); print(y);", "E047"},
		{"part beside a direct argument", pick, "let n = 1; let b = Box { v: n }; let y: u8 = pick(2, b); let k: i64 = n; print(y);", ""},
		{"direct argument out of range", pick, "let n = 1; let m = 300; let b = Box { v: n }; let y: u8 = pick(m, b); print(y);", "E047"},
		{"tuple literal argument", tup, "let n = 1; let y: u8 = get((n, 2)); let k: i64 = n; print(y);", ""},
		{"struct literal argument", box, "let n = 1; let y: u8 = get(Box { v: n }); let k: i64 = n; print(y);", ""},
		{"array literal argument", arr, "let n = 1; let y: u8 = get([n, 2]); let k: i64 = n; print(y);", ""},
		{"untyped tuple literal argument", tup, "let n = 1; let z = get((n, 2)); let y: u8 = z; let k: i64 = n; print(y);", ""},
		{"literal part", first, "let y: u8 = first((2, 3)); print(y);", ""},
		{"untyped literal part", first, "let z = first((2, 3)); let y: u8 = z; print(y);", ""},
		{"untyped literal part out of range", first, "let z = first((2, 300)); let y: u8 = z; print(y);", "E047"},
		{"literal struct part", wrap, "let d: Box[i64] = wrap(Box { v: 2 }); print(d.v);", ""},
		{"untyped literal struct part", wrap, "let c = wrap(Box { v: 2 }); let d: Box[i64] = c; print(d.v);", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestGenericCallTakesAWholeCompositeLiteral(t *testing.T) {
	const id = "struct Box[T] { v: T }\nfunction id[T](b: T): T { return b; }\nfunction take(p: (i64, u8)): i64 { return p.0; }\n"
	const pick = "function pick[T](a: T, b: T): T { return b; }\n"
	for _, test := range []struct {
		name, pre, body, codes string
	}{
		{"untyped tuple", id, "let c = id((2, 3)); let d: (i64, u8) = c; print(d.0);", ""},
		{"typed tuple", id, "let d: (i64, u8) = id((2, 3)); print(d.0);", ""},
		{"untyped array", id, "let c = id([2, 3]); let d: i64[] = c; print(d[0]);", ""},
		{"typed array", id, "let d: i64[] = id([2, 3]); print(d[0]);", ""},
		{"untyped struct", id, "let c = id(Box { v: 2 }); let d: Box[i64] = c; print(d.v);", ""},
		{"typed struct", id, "let d: Box[i64] = id(Box { v: 2 }); print(d.v);", ""},
		{"nested call", id, "let c = id(id((2, 3))); let d: (i64, u8) = c; print(d.0);", ""},
		{"typed nested call", id, "let d: (i64, u8) = id(id((2, 3))); print(d.0);", ""},
		{"call argument", id, "print(take(id((2, 3))));", ""},
		{"two literals", pick, "let c = pick((2, 3), (4, 5)); let d: (i64, u8) = c; print(d.0);", ""},
		{"untyped out of range", id, "let c = id((2, 300)); let d: (i64, u8) = c; print(d.0);", "E047"},
		{"typed out of range", id, "let d: (i64, u8) = id((2, 300)); print(d.0);", "E047"},
		{"call argument out of range", id, "print(take(id((2, 300))));", "E047"},
		{"second literal out of range", pick, "let c = pick((2, 3), (4, 300)); let d: (i64, u8) = c; print(d.0);", "E047"},
		{"two typed places", id, "let c = id((2, 3)); let d: (i64, u8) = c; let e: (i32, u8) = c; print(d.0);", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestTypedArgumentDecidesACompositeLiteral(t *testing.T) {
	const pick = "struct Box[T] { v: T }\nfunction pick[T](a: T, b: T): T { return b; }\nfunction take(p: Box[i64]): i64 { return p.v; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"tuple before", "let t: (i64, u8) = (1, 2); let c = pick((2, 3), t); print(c.0);", ""},
		{"tuple after", "let t: (i64, u8) = (1, 2); let c = pick(t, (2, 3)); print(c.0);", ""},
		{"struct before", "let t: Box[i64] = Box { v: 1 }; let c = pick(Box { v: 2 }, t); print(c.v);", ""},
		{"struct after", "let t: Box[i64] = Box { v: 1 }; let c = pick(t, Box { v: 2 }); print(c.v);", ""},
		{"array before", "let t: i64[] = [1]; let c = pick([2, 3], t); print(c[0]);", ""},
		{"float part", "let t: (f64, u8) = (1.5, 2); let c = pick((2, 3), t); print(c.0);", ""},
		{"out of range before", "let t: (i64, u8) = (1, 2); let c = pick((2, 300), t); print(c.0);", "E047"},
		{"out of range struct", "let t: Box[u8] = Box { v: 1 }; let c = pick(Box { v: 300 }, t); print(c.v);", "E047"},
		{"other shape", "let t: (i64, u8) = (1, 2); let c = pick((2, 3, 4), t); print(c.0);", "E038"},
		{"float literal at an integer", "let t: (i64, u8) = (1, 2); let c = pick((2.5, 3), t); print(c.0);", "E038"},
		{"written type arguments", "let t: Box[i64] = Box { v: 1 }; let c = pick(t, Box[i32] { v: 2 }); print(c.v);", "E038"},
		{"written type arguments before", "let t: Box[i64] = Box { v: 1 }; let c = pick(Box[i32] { v: 2 }, t); print(c.v);", "E038"},
		{"written type arguments at a parameter", "print(take(Box[i32] { v: 2 }));", "E038"},
		{"written type arguments at a local", "let b: Box[i64] = Box[i32] { v: 2 }; print(b.v);", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pick+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestLambdaResultFollowsAGenericCall(t *testing.T) {
	const pre = "function apply[T](f: () => T): T { return f(); }\nfunction pick[T](a: T, f: () => T): T { return f(); }\nfunction take(x: u8): u8 { return x; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"body local at a typed destination", "let y: u8 = apply(() => { let m = 3; return m; }); print(y);", ""},
		{"body local of an untyped local", "let z = apply(() => { let m = 3; return m; }); let y: u8 = z; print(y);", ""},
		{"body local at a parameter", "print(take(apply(() => { let m = 3; return m; })));", ""},
		{"body local through a sum", "let y: u8 = apply(() => { let m = 3; let k = m + 1; return k; }); print(y);", ""},
		{"body local in two returns", "let y: u8 = apply(() => { let m = 3; if (true) { return m; } return 4; }); print(y);", ""},
		{"body local beside a literal", "let y: u8 = pick(1, () => { let m = 3; return m; }); print(y);", ""},
		{"body local beside a typed argument", "let x: u8 = 1; let y = pick(x, () => { let m = 3; return m; }); print(y);", ""},
		{"outer local beside a typed argument", "let x: u8 = 1; let m = 3; let y = pick(x, () => m); print(y);", ""},
		{"body local out of range", "let y: u8 = apply(() => { let m = 300; return m; }); print(y);", "E047"},
		{"body local beside a typed argument out of range", "let x: u8 = 1; let y = pick(x, () => { let m = 300; return m; }); print(y);", "E047"},
		{"outer local beside a typed argument out of range", "let x: u8 = 1; let m = 300; let y = pick(x, () => m); print(y);", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestLambdaLiteralResultFollowsTheCall(t *testing.T) {
	const pre = "function apply[T](f: () => T): T { return f(); }\nfunction pick[T](a: T, f: () => T): T { return f(); }\nfunction take(x: u8): u8 { return x; }\nfunction run(f: () => u8): u8 { return f(); }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"typed destination", "let y: u8 = apply(() => 3); print(y);", ""},
		{"untyped local", "let z = apply(() => 3); let y: u8 = z; print(y);", ""},
		{"parameter", "print(take(apply(() => 4)));", ""},
		{"function-typed parameter", "print(run(() => 3));", ""},
		{"block body", "let y: u8 = apply(() => { return 3; }); print(y);", ""},
		{"two returns", "let y: u8 = apply(() => { if (true) { return 3; } return 4; }); print(y);", ""},
		{"beside a typed argument", "let x: u8 = 1; let y = pick(x, () => 3); print(y);", ""},
		{"float literal", "let y: f32 = apply(() => 2.5); print(y);", ""},
		{"wide literal", "let y: i64 = apply(() => 5000000000); print(y);", ""},
		{"untyped wide literal", "let y = apply(() => 5000000000); print(y);", ""},
		{"wide sum", "let y: i64 = apply(() => 3 + 5000000000); print(y);", ""},
		{"out of range", "let y: u8 = apply(() => 300); print(y);", "E047"},
		{"function-typed parameter out of range", "print(run(() => 300));", "E047"},
		{"beside a typed argument out of range", "let x: u8 = 1; let y = pick(x, () => 300); print(y);", "E047"},
		{"lambda value that no call takes", "let f = () => 3; let y: u8 = f(); print(y);", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestLambdaLiteralResultFollowsANestedCall(t *testing.T) {
	const pre = "function apply[T](f: () => T): T { return f(); }\nfunction id[T](x: T): T { return x; }\nfunction run(f: () => u8): u8 { return f(); }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"lambda returns a lambda call", "let y: u8 = apply(() => apply(() => 3)); print(y);", ""},
		{"untyped lambda returns a lambda call", "let z = apply(() => apply(() => 3)); let y: u8 = z; print(y);", ""},
		{"lambda returns a generic call", "let y: u8 = apply(() => id(3)); print(y);", ""},
		{"generic call of a lambda call", "let y: u8 = id(apply(() => 3)); print(y);", ""},
		{"lambda returns a sum with a call", "let y: u8 = apply(() => id(3) + 1); print(y);", ""},
		{"function-typed parameter", "print(run(() => id(3)));", ""},
		{"lambda returns a lambda call out of range", "let y: u8 = apply(() => apply(() => 300)); print(y);", "E047"},
		{"lambda returns a generic call out of range", "let y: u8 = apply(() => id(300)); print(y);", "E047"},
		{"generic call of a lambda call out of range", "let y: u8 = id(apply(() => 300)); print(y);", "E047"},
		{"function-typed parameter out of range", "print(run(() => id(300)));", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestValueBranchOfLiteralsFollowsAGenericCall(t *testing.T) {
	const pre = "function apply[T](f: () => T): T { return f(); }\nfunction id[T](x: T): T { return x; }\nfunction pick[T](a: T, b: T): T { return b; }\nfunction take(x: u8): u8 { return x; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"if at a typed destination", "let y: u8 = id(if (c) { 3 } else { 4 }); print(y);", ""},
		{"match at a typed destination", "let y: u8 = id(match (1) { 1 => 3, _ => 4 }); print(y);", ""},
		{"chained if", "let y: u8 = id(if (c) { 3 } else if (!c) { 4 } else { 5 }); print(y);", ""},
		{"untyped local", "let z = id(if (c) { 3 } else { 4 }); let y: u8 = z; print(y);", ""},
		{"parameter", "print(take(id(if (c) { 3 } else { 4 })));", ""},
		{"beside a typed argument", "let x: u8 = 1; let y: u8 = pick(x, if (c) { 3 } else { 4 }); print(y);", ""},
		{"branch reads a literal local", "let n = 3; let y: u8 = id(if (c) { n } else { 4 }); print(y);", ""},
		{"value block in a sum", "let y: u8 = id((if (c) { 3 } else { 4 }) + 1); print(y);", ""},
		{"lambda result", "let y: u8 = apply(() => if (c) { 3 } else { 4 }); print(y);", ""},
		{"if out of range", "let y: u8 = id(if (c) { 300 } else { 4 }); print(y);", "E047"},
		{"match out of range", "let y: u8 = id(match (1) { 1 => 3, _ => 300 }); print(y);", "E047"},
		{"beside a typed argument out of range", "let x: u8 = 1; let y = pick(x, if (c) { 300 } else { 4 }); print(y);", "E047"},
		{"lambda result out of range", "let y: u8 = apply(() => if (c) { 3 } else { 300 }); print(y);", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { let c = true; "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// The literal result of a lambda argument follows the later use of a method
// call, for a part that the receiver gives and for one that it does not give.
func TestLambdaLiteralResultFollowsAMethodResult(t *testing.T) {
	const pre = "struct Box[T] { v: T }\nfunction (b: Box[T]) or(f: () => T): T { return f(); }\nfunction (b: Box[T]) map[U](f: (T) => U): Box[U] { return Box { v: f(b.v) }; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"map to an integer", "let n = 4; let q = Box { v: true }.map((v: bool) => n); let p: Box[u8] = q; print(p.v);", ""},
		{"map to a float", "let n = 2.5; let q = Box { v: true }.map((v: bool) => n); let p: Box[f32] = q; print(p.v);", ""},
		{"map to a wide integer keeps i64", "let q = Box { v: true }.map((v: bool) => 5000000000); let p: Box[i64] = q; print(p.v);", ""},
		{"integer receiver", "let n = 4; let q = Box { v: 3 }.or(() => n); let p: u8 = q; print(p);", ""},
		{"integer receiver, use of the captured local", "let n = 4; let q = Box { v: 3 }.or(() => n); let p: u8 = n; let r: u8 = q; print(p + r);", ""},
		{"float receiver", "let n = 2.5; let q = Box { v: 3.5 }.or(() => n); let p: f32 = q; print(p);", ""},
		{"integer receiver beside a float", "let n = 2.5; let q = Box { v: 3 }.or(() => n); let p: f32 = q; print(p);", ""},
		{"receiver local", "let b = Box { v: 3 }; let n = 4; let q = b.or(() => n); let p: Box[u8] = b; print(p.v);", ""},
		{"out of range of a typed receiver", "let n = 300; let q = Box { v: 3u8 }.or(() => n); print(q);", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestLambdaLiteralResultFollowsACompositeResult(t *testing.T) {
	const pre = "struct Box[T] { v: T }\nfunction make[T](f: () => T): Box[T] { return Box { v: f() }; }\nfunction pair[T](f: () => T): (T, i32) { return (f(), 1); }\nfunction opt[T](f: () => T): Option[T] { return Some(f()); }\nfunction wrap[T](f: () => T): () => T { return f; }\nfunction (o: Option[T]) or(d: T): T { match o { Some(v) => v, None => d } }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"struct result", "let b: Box[u8] = make(() => 3); print(b.v);", ""},
		{"tuple result", "let p: (u8, i32) = pair(() => 3); print(p.0);", ""},
		{"enum result", "let o: Option[u8] = opt(() => 3); if let Some(v) = o { print(v); }", ""},
		{"captured local", "let n = 3; let b: Box[u8] = make(() => n); let k: i64 = n; print(b.v);", ""},
		{"struct local takes the type of its use", "let b = make(() => 3); let d: Box[u8] = b; print(d.v);", ""},
		{"struct local with no use keeps the default", "let b = make(() => 3); let d: i32 = b.v; print(d);", ""},
		{"float in a struct local", "let b = make(() => 2.5); let d: Box[f32] = b; print(d.v);", ""},
		{"captured float in a struct local", "let n = 2.5; let b = make(() => n); let d: Box[f32] = b; print(d.v);", ""},
		{"captured local in a tuple local", "let n = 3; let t = pair(() => n); let p: (u8, i32) = t; print(p.0);", ""},
		{"captured local in an enum local", "let n = 3; let o = opt(() => n); let p: Option[u8] = o; if let Some(v) = p { print(v); }", ""},
		{"a use of the captured local settles the result", "let n = 3; let b = make(() => n); let k: u8 = n; let d: Box[u8] = b; print(k); print(d.v);", ""},
		{"a use of the captured float settles the result", "let n = 2.5; let b = make(() => n); let k: f32 = n; let d: Box[f32] = b; print(k); print(d.v);", ""},
		{"two uses of a struct local differ", "let b = make(() => 3); let d: Box[u8] = b; let e: Box[i64] = b; print(d.v); print(e.v);", "E003"},
		{"struct result out of range", "let b: Box[u8] = make(() => 300); print(b.v);", "E047"},
		{"tuple result out of range", "let p: (u8, i32) = pair(() => 300); print(p.0);", "E047"},
		{"enum result out of range", "let o: Option[u8] = opt(() => 300); if let Some(v) = o { print(v); }", "E047"},
		{"captured local out of range", "let n = 300; let b: Box[u8] = make(() => n); print(b.v);", "E047"},
		{"struct local out of range", "let b = make(() => 300); let d: Box[u8] = b; print(d.v);", "E047"},
		{"function result settles", "let h = wrap(() => 300); let y: u8 = h(); print(y);", "E003"},
		{"float through a method", "let a = opt(() => 2.5).or(4.5); let b: f32 = a; print(b);", ""},
		{"captured float through a method", "let n = 2.5; let a = opt(() => n).or(4.5); let b: f32 = a; print(b);", ""},
		{"float through a method keeps the default", "let a = opt(() => 2.5).or(4.5); let b: f64 = a; print(b);", ""},
		{"two uses of a float through a method differ", "let a = opt(() => 2.5).or(4.5); let b: f32 = a; let d: f64 = a; print(b); print(d);", ""},
		{"float through a method at an integer", "let a = opt(() => 2.5).or(4.5); let b: i32 = a; print(b);", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestGenericCallInAPartFollowsTheDestination(t *testing.T) {
	const pre = "struct Box[T] { v: T }\nenum Opt[T] { Has(T), Nope }\nfunction id[T](x: T): T { return x; }\nfunction apply[T](f: () => T): T { return f(); }\nfunction take(o: Option[u8]): () { if let Some(v) = o { print(v); } }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"option payload", "let o: Option[u8] = Some(id(3)); if let Some(v) = o { print(v); }", ""},
		{"struct field", "let b: Box[u8] = Box { v: id(3) }; print(b.v);", ""},
		{"lambda call in a payload", "let o: Option[u8] = Some(apply(() => 3)); if let Some(v) = o { print(v); }", ""},
		{"qualified variant", "let o: Opt[u8] = Opt.Has(id(3)); if let Opt.Has(v) = o { print(v); }", ""},
		{"result payload", "let o: Result[u8, string] = Ok(id(3)); if let Ok(v) = o { print(v); }", ""},
		{"nested payload", "let o: Option[Option[u8]] = Some(Some(id(3))); print(1);", ""},
		{"struct in a payload", "let o: Option[Box[u8]] = Some(Box { v: id(3) }); print(1);", ""},
		{"payload at an argument", "take(Some(id(3)));", ""},
		{"payload out of range", "let o: Option[u8] = Some(id(300)); print(1);", "E047"},
		{"struct field out of range", "let b: Box[u8] = Box { v: id(300) }; print(b.v);", "E047"},
		{"nested payload out of range", "let o: Option[Option[u8]] = Some(Some(id(300))); print(1);", "E047"},
		{"payload at an argument out of range", "take(Some(id(300)));", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestTypedCompositeArgumentDecidesBesideALiteral(t *testing.T) {
	const pre = "function un[T](o: Option[T], d: T): T { if let Some(v) = o { return v; } return d; }\nfunction un2[T](d: T, o: Option[T]): T { if let Some(v) = o { return v; } return d; }\nfunction fst[T](a: T[], d: T): T { return a[0]; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"option argument", "let o: Option[u8] = Some(250); let y: u8 = un(o, 0); print(y);", ""},
		{"option argument after the literal", "let o: Option[u8] = Some(250); let y: u8 = un2(0, o); print(y);", ""},
		{"array argument", "let a: u8[] = [250]; let y: u8 = fst(a, 0); print(y);", ""},
		{"untyped result follows", "let o: Option[u8] = Some(250); let y = un(o, 0); let z: u8 = y; print(z);", ""},
		{"narrower destination", "let o: Option[i64] = Some(250); let y: u8 = un(o, 0); print(y);", "E003"},
		{"literal out of range", "let o: Option[u8] = Some(250); print(un(o, 300));", "E047"},
		{"literal out of range in an array call", "let a: u8[] = [250]; print(fst(a, 300));", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestGenericCallInACompositeLocalStaysOpen(t *testing.T) {
	const pre = "struct Box[T] { v: T }\nfunction id[T](x: T): T { return x; }\nfunction apply[T](f: () => T): T { return f(); }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"tuple", "let b = (id(3), 1); let p: (u8, i32) = b; print(p.0);", ""},
		{"struct", "let b = Box { v: id(3) }; let p: Box[u8] = b; print(p.v);", ""},
		{"array", "let b = [id(3), 4]; let p: u8[] = b; print(p[0]);", ""},
		{"option", "let b = Some(id(3)); let p: Option[u8] = b; print(1);", ""},
		{"lambda call", "let b = (apply(() => 3), 1); let p: (u8, i32) = b; print(p.0);", ""},
		{"beside a typed part", "let x: u8 = 2; let b = (id(3), x); let p: (u8, u8) = b; print(p.0);", ""},
		{"float call", "let b = (id(2.5), 1); let p: (f32, i32) = b; print(p.0);", ""},
		{"keeps the default", "let b = (id(3), 1); print(b.0);", ""},
		{"tuple out of range", "let b = (id(300), 1); let p: (u8, i32) = b; print(p.0);", "E047"},
		{"option out of range", "let b = Some(id(300)); let p: Option[u8] = b; print(1);", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestLambdaFloatCallResultFollowsTheCall(t *testing.T) {
	const pre = "function apply[T](f: () => T): T { return f(); }\nfunction id[T](x: T): T { return x; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"float call", "let y: f32 = apply(() => id(2.5)); print(y);", ""},
		{"untyped result follows", "let y = apply(() => id(2.5)); let z: f32 = y; print(z);", ""},
		{"negated call", "let y: f32 = apply(() => -id(2.5)); print(y);", ""},
		{"sum with a literal", "let y: f32 = apply(() => 1.0 + id(2.5)); print(y);", ""},
		{"default", "let y: f64 = apply(() => id(2.5)); print(y);", ""},
		{"lambda local keeps its default", "let f = () => id(2.5); let y: f32 = f(); print(y);", "E003"},
		{"integer place", "let y: u8 = apply(() => id(2.5)); print(y);", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestCallArgumentOfACompositeCallFollowsTheLocal(t *testing.T) {
	const pre = "struct Box[T] { v: T }\nfunction id[T](x: T): T { return x; }\nfunction pair[T, U](a: T, b: U): (T, U) { return (a, b); }\nfunction mk[T](x: T): Box[T] { return Box { v: x }; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"integer call", "let v = mk(id(250)); let w: Box[u8] = v; print(w.v);", ""},
		{"float call", "let v = mk(id(2.5)); let w: Box[f32] = v; print(w.v);", ""},
		{"float call read by a field", "let v = mk(id(2.5)); let y: f32 = v.v; print(y);", ""},
		{"negated float call", "let v = mk(-id(2.5)); let w: Box[f32] = v; print(w.v);", ""},
		{"float call tree", "let v = mk(id(2.5) * 2.0); let w: Box[f32] = v; print(w.v);", ""},
		{"integer call tree", "let v = mk(id(250) + 5); let w: Box[u8] = v; print(w.v);", ""},
		{"tuple of a float call", "let t = pair(id(250), id(2.5)); let w: (u8, f32) = t; print(w.0);", ""},
		{"float default", "let v = mk(id(2.5)); let w: Box[f64] = v; print(w.v);", ""},
		{"out of range", "let v = mk(id(300)); let w: Box[u8] = v; print(w.v);", "E047"},
		{"float into an integer place", "let v = mk(-id(2.5)); let w: Box[u8] = v; print(w.v);", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestDestructuredLiteralPartFollowsItsUse(t *testing.T) {
	const pre = "function id[T](x: T): T { return x; }\nfunction pair[T, U](a: T, b: U): (T, U) { return (a, b); }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"tuple literal", "let (a, b) = (250, 1); let x: u8 = a; print(x + 10); print(b);", ""},
		{"tuple literal out of range", "let (a, b) = (300, 1); let x: u8 = a; print(x);", "E047"},
		{"sum of a part out of range", "let (a, b) = (300, 1); let x: u8 = a + 0; print(x);", "E047"},
		{"generic call", "let (a, b) = pair(250, 2); let x: u8 = a; print(x + 10);", ""},
		{"generic call out of range", "let (a, b) = pair(300, 1); let x: u8 = a; print(x);", "E047"},
		{"nested generic call out of range", "let (a, b) = pair(id(300), 1); let x: u8 = a; print(x);", "E047"},
		{"float part", "let (a, b) = (2.5, 1); let x: f32 = a; print(x);", ""},
		{"float part of a generic call", "let (a, b) = pair(2.5, 1); let x: f32 = a; print(x);", ""},
		{"wide part", "let (a, b) = (5000000000, 1); print(a); let y: u8 = b; print(y);", ""},
		{"wide part of a generic call", "let (a, b) = pair(5000000000, 1); print(a); print(b);", ""},
		{"nested tuple part", "let (a, b) = (250, (1, 70000)); let x: u8 = a; let y: u16 = b.1; print(x);", "E047"},
		{"nested destructure", "let (a, b) = (250, (1, 2)); let (c, d) = b; let y: u16 = d; print(y); print(c); print(a);", ""},
		{"nested destructure out of range", "let (a, b) = (250, (1, 70000)); let (c, d) = b; let y: u16 = d; print(y);", "E047"},
		{"part kept at its first width", "let (a, b) = (250, 1); let z: u16 = a; let x: u8 = a; print(x);", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestStructDestructuredLiteralFieldFollowsItsUse(t *testing.T) {
	const pre = "struct Box[T] { v: T }\nstruct Two[T, U] { a: T, b: U }\nfunction mk[T](x: T): Box[T] { return Box { v: x }; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"struct literal", "let Box { v } = Box { v: 250 }; let x: u8 = v; print(x + 10);", ""},
		{"struct literal out of range", "let Box { v } = Box { v: 300 }; let x: u8 = v; print(x);", "E047"},
		{"generic call", "let Box { v } = mk(250); let x: u8 = v; print(x + 10);", ""},
		{"generic call out of range", "let Box { v } = mk(300); let x: u8 = v; print(x);", "E047"},
		{"two fields", "let Two { a, b } = Two { a: 250, b: 2.5 }; let x: u8 = a; let y: f32 = b; print(x + 10); print(y);", ""},
		{"float field", "let Box { v } = Box { v: 2.5 }; let y: f32 = v; print(y);", ""},
		{"wide field", "let Box { v } = Box { v: 5000000000 }; print(v);", ""},
		{"struct local", "let t = Box { v: 250 }; let Box { v } = t; let x: u8 = v; print(x + 10);", ""},
		{"struct local out of range", "let t = Box { v: 300 }; let Box { v } = t; let x: u8 = v; print(x);", "E047"},
		{"tuple field", "let Box { v } = Box { v: (250, 1) }; let (a, b) = v; let x: u8 = a; print(x + 10); print(b);", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestTuplePatternOnALiteralScrutineeFollowsItsUse(t *testing.T) {
	const pre = "function id[T](x: T): T { return x; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"tuple literal", "match (250, 1) { (a, b) => { let x: u8 = a; print(x + 10); print(b); } }", ""},
		{"tuple literal out of range", "match (300, 1) { (a, b) => { let x: u8 = a; print(x); } }", "E047"},
		{"wildcard part", "match (300, 1) { (a, _) => { let x: u8 = a; print(x); } }", "E047"},
		{"generic call", "match id((250, 1)) { (a, b) => { let x: u8 = a; print(x + 10); } }", ""},
		{"generic call out of range", "match id((300, 1)) { (a, b) => { let x: u8 = a; print(x); } }", "E047"},
		{"nested pattern out of range", "match ((300, 1), 2) { ((a, b), c) => { let x: u8 = a; print(x); } }", "E047"},
		{"float part", "match (250, 2.5) { (a, b) => { let x: u8 = a; let y: f32 = b; print(x + 10); print(y); } }", ""},
		{"wide part", "match (5000000000, 1) { (a, b) => { let y: u8 = b; print(a); print(y); } }", ""},
		{"match expression out of range", "let y = match (300, 1) { (a, b) => { let x: u8 = a; x } }; print(y);", "E047"},
		{"two arms", "match (250, 1) { (1, b) => { print(b); }, (a, b) => { let x: u8 = a; print(x + 10); } }", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestForLoopVariableOverLiteralsFollowsItsUse(t *testing.T) {
	for _, test := range []struct {
		name, body, codes string
	}{
		{"array local", "let arr = [250, 1]; for a in arr { let x: u8 = a; print(x + 10); }", ""},
		{"array literal", "for a in [250, 1] { let x: u8 = a; print(x + 10); }", ""},
		{"array literal out of range", "for a in [300] { let x: u8 = a; print(x); }", "E047"},
		{"tuple elements", "for (a, b) in [(250, 1)] { let x: u8 = a; print(x + 10); print(b); }", ""},
		{"tuple elements out of range", "for (a, b) in [(300, 1)] { let x: u8 = a; print(x); }", "E047"},
		{"float elements", "for a in [2.5, 1.5] { let x: f32 = a; print(x); }", ""},
		{"wide elements", "for a in [5000000000, 1] { print(a); }", ""},
		{"len before the element settles", "let arr = [250, 1]; let n = arr.len(); let x: u8 = arr[0]; print(x + 10); print(n);", ""},
		{"append on a struct field follows its result", "let p = P { a: [2] }; let b = p.a.append(3); let z: u8[] = b; print(z[1]);", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, "struct P[T] { a: T }\nfunction main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestMethodCallOnALiteralStructLocalFollowsItsUse(t *testing.T) {
	const pre = "struct Box[T] { v: T }\n" +
		"function (self: Box[T]) get(): T { return self.v; }\n" +
		"function (self: Box[T]) add(d: T): T { return d; }\n" +
		"function (self: Box[T]) rebox(): Box[T] { return Box { v: self.v }; }\n" +
		"function (self: Box[T]) pair[U](u: U): (T, U) { return (self.v, u); }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"typed destination", "let b = Box { v: 250 }; let x: u8 = b.get(); print(x);", ""},
		{"out of range", "let b = Box { v: 300 }; let x: u8 = b.get(); print(x);", "E047"},
		{"float field", "let b = Box { v: 2.5 }; let x: f32 = b.get(); print(x);", ""},
		{"untyped local", "let b = Box { v: 250 }; let y = b.get(); let x: u8 = y; print(x); print(b.v);", ""},
		{"argument", "let b = Box { v: 250 }; let x: u8 = b.add(3); print(x);", ""},
		{"argument out of range", "let b = Box { v: 250 }; let x: u8 = b.add(300); print(x);", "E047"},
		{"float argument", "let b = Box { v: 2.5 }; let x: f32 = b.add(1.5); print(x);", ""},
		{"arithmetic", "let b = Box { v: 250 }; let y = b.get() + 1; let x: u8 = y; print(x);", ""},
		{"composite result", "let b = Box { v: 250 }; let c = b.rebox(); let d: Box[u8] = c; print(d.v);", ""},
		{"own type parameter", "let b = Box { v: 250 }; let p = b.pair(1); let x: u8 = p.0; print(x); print(p.1);", ""},
		{"field settles first", "let b = Box { v: 250 }; let k: i64 = b.v; let x: u8 = b.get(); print(x);", "E003"},
		{"wide field", "let b = Box { v: 5000000000 }; let x = b.get(); print(x);", ""},
		{"literal receiver", "let x: u8 = Box { v: 7 }.get(); let p = Box { v: 7 }.pair(true); let k: u8 = p.0; print(x); print(k);", ""},
		{"literal receiver out of range", "let x: u8 = Box { v: 300 }.get(); print(x);", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestMethodCallOnALiteralEnumLocalFollowsItsUse(t *testing.T) {
	const pre = "enum Opt[T] { Some(T), None }\n" +
		"function (self: Opt[T]) or_else(d: T): T { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return d; } } }\n" +
		"function (self: Opt[Opt[T]]) flat(): Opt[T] { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return Opt.None; } } }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"typed destination", "let o = Opt.Some(250); let x: u8 = o.or_else(1); print(x);", ""},
		{"payload out of range", "let o = Opt.Some(300); let x: u8 = o.or_else(1); print(x);", "E047"},
		{"argument out of range", "let o = Opt.Some(250); let x: u8 = o.or_else(300); print(x);", "E047"},
		{"float payload", "let o = Opt.Some(2.5); let x: f32 = o.or_else(1.5); print(x);", ""},
		{"untyped local", "let o = Opt.Some(250); let y = o.or_else(1); let x: u8 = y; print(x);", ""},
		{"payload settles first", "let o: Opt[i64] = Opt.Some(250); let x: u8 = o.or_else(1); print(x);", "E003"},
		{"receiver argument that is not a type parameter", "let o: Opt[Opt[i32]] = Opt.Some(Opt.Some(5)); let x: i32 = o.flat().or_else(1); print(x);", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestMethodCallOnACompositeLiteralReceiverFollowsItsUse(t *testing.T) {
	const pre = "struct Box[T] { v: T }\nfunction (self: Box[T]) get(): T { return self.v; }\nenum Opt[T] { Some(T), None }\nfunction (self: Opt[T]) or_else(d: T): T { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return d; } } }\nstruct W[T] { b: Box[T] }\nstruct Q[T] { w: W[T] }\nstruct P[T] { a: (T, i32) }\nstruct A[T] { a: T[] }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"field receiver", "let w = W { b: Box { v: 250 } }; let x: u8 = w.b.get(); print(x);", ""},
		{"field receiver out of range", "let w = W { b: Box { v: 300 } }; let x: u8 = w.b.get(); print(x);", "E047"},
		{"untyped call on a field receiver", "let w = W { b: Box { v: 250 } }; let z = w.b.get(); let x: u8 = z; print(x);", ""},
		{"untyped call on a field receiver out of range", "let w = W { b: Box { v: 300 } }; let z = w.b.get(); let x: u8 = z; print(x);", "E047"},
		{"float field receiver", "let w = W { b: Box { v: 2.5 } }; let x: f32 = w.b.get(); print(x);", ""},
		{"receiver through two fields", "let q = Q { w: W { b: Box { v: 250 } } }; let x: u8 = q.w.b.get(); print(x);", ""},
		{"read through two fields out of range", "let q = Q { w: W { b: Box { v: 300 } } }; let x: u8 = q.w.b.v; print(x);", "E047"},
		{"read through a field out of range", "let w = W { b: Box { v: 300 } }; let x: u8 = w.b.v; print(x);", "E047"},
		{"read through a field then a wider read", "let w = W { b: Box { v: 250 } }; let x: u8 = w.b.v; let y: i64 = w.b.v; print(x);", ""},
		{"tuple field part", "let p = P { a: (250, 1) }; let x: u8 = p.a.0; print(x);", ""},
		{"tuple field part out of range", "let p = P { a: (300, 1) }; let x: u8 = p.a.0; print(x);", "E047"},
		{"array field element", "let p = A { a: [250] }; let x: u8 = p.a[0]; print(x);", ""},
		{"array field element out of range", "let p = A { a: [250, 300] }; let x: u8 = p.a[0]; print(x);", "E047"},
		{"array type argument", "let b = Box { v: [250, 1] }; let x: u8[] = b.get(); print(x[0]);", ""},
		{"array type argument out of range", "let b = Box { v: [300, 1] }; let x: u8[] = b.get(); print(x[0]);", "E047"},
		{"enum type argument", "let b = Box { v: Opt.Some(250) }; let x: u8 = b.get().or_else(1); print(x);", ""},
		{"enum type argument out of range", "let b = Box { v: Opt.Some(300) }; let x: u8 = b.get().or_else(1); print(x);", "E047"},
		{"tuple type argument", "let b = Box { v: (250, 2.5) }; let t = b.get(); let x: u8 = t.0; let y: f32 = t.1; print(x); print(y);", ""},
		{"tuple type argument out of range", "let b = Box { v: (300, 2.5) }; let t = b.get(); let x: u8 = t.0; print(x);", "E047"},
		{"struct payload of an enum receiver", "let o = Opt.Some(Box { v: 250 }); let x: u8 = o.or_else(Box { v: 1 }).get(); print(x);", ""},
		{"struct payload of an enum receiver out of range", "let o = Opt.Some(Box { v: 300 }); let x: u8 = o.or_else(Box { v: 1 }).get(); print(x);", "E047"},
		{"element receiver", "let bs = [Box { v: 250 }, Box { v: 1 }]; let x: u8 = bs[0].get(); print(x);", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestMatchOnAPartOfALiteralLocalFollowsItsUse(t *testing.T) {
	const pre = "enum Opt[T] { Some(T), None }\nstruct W[T] { o: Opt[T] }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"tuple part", "let t = (Opt.Some(250), 1); match (t.0) { Opt.Some(v) => { let x: u8 = v; print(x); }, Opt.None => { } }", ""},
		{"tuple part out of range", "let t = (Opt.Some(300), 1); match (t.0) { Opt.Some(v) => { let x: u8 = v; print(x); }, Opt.None => { } }", "E047"},
		{"field", "let w = W { o: Opt.Some(250) }; match (w.o) { Opt.Some(v) => { let x: u8 = v; print(x); }, Opt.None => { } }", ""},
		{"float field", "let w = W { o: Opt.Some(2.5) }; match (w.o) { Opt.Some(v) => { let x: f32 = v; print(x); }, Opt.None => { } }", ""},
		{"element", "let a = [Opt.Some(250)]; match (a[0]) { Opt.Some(v) => { let x: u8 = v; print(x); }, Opt.None => { } }", ""},
		{"tuple pattern in an element", "let a = [Opt.Some((250, 1))]; match (a[0]) { Opt.Some((p, q)) => { let x: u8 = p; print(x); print(q); }, Opt.None => { } }", ""},
		{"composite payload of a field", "let w = W { o: Opt.Some((250, 2.5)) }; match (w.o) { Opt.Some(pr) => { let x: u8 = pr.0; let y: f32 = pr.1; print(x); print(y); }, Opt.None => { } }", ""},
		{"match value on a field", "let w = W { o: Opt.Some(250) }; let x: u8 = match (w.o) { Opt.Some(v) => v, Opt.None => 0 }; print(x);", ""},
		{"match value on a tuple part out of range", "let t = (Opt.Some(300), 1); let x: u8 = match (t.0) { Opt.Some(v) => v, Opt.None => 0 }; print(x);", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// An integer local at a float place outside a branch stays an integer, so
// the place gives E003 or E038. A value branch reads it as a float (#20061).
func TestIntegerLocalAtAFloatPlaceStaysAnInteger(t *testing.T) {
	const pre = "function idt[T](t: T): T { return t; }\nfunction take(o: Option[f64]): () { }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"payload", "let z = 2; let o: Option[f64] = Some(z);", "E003"},
		{"payload argument", "let z = 2; take(Some(z));", "E038"},
		{"error payload", "let z = 2; let r: Result[f64, string] = Ok(z);", "E003"},
		{"tuple element", "let z = 2; let t: (f64, i32) = (z, 1);", "E003"},
		{"sum in a tuple element", "let z = 2; let t: (f64, i32) = (z + 1, 1);", "E003"},
		{"sum", "let z = 2; let a: f64 = z + 1;", "E003"},
		{"negated payload", "let z = 2; let o: Option[f64] = Some(-z);", "E003"},
		{"payload through a generic call", "let z = 2; let o: Option[f64] = idt(Some(z));", "E003"},
		{"payload argument through a generic call", "let z = 2; take(idt(Some(z)));", "E038"},
		{"store of a payload through a generic call", "let o = Some(1.5); let z = 2; o = idt(Some(z));", "E003"},
		{"later typed use is not refused", "let z = 2; let o: Option[f64] = Some(z); let w: u8 = z;", "E003"},
		{"literal payload through a generic call", "let o: Option[f64] = idt(Some(2)); let t: (f64, i32) = idt((2, 3));", ""},
		{"tuple branch", "let n = 2; let p = if (true) { (n, 1) } else { (2.5, 2) }; print(p.0);", ""},
		{"payload branch", "let v = 2; let o = if (true) { Some(v) } else { Some(2.5) };", ""},
		{"array element", "let z = 2; let a: (f64, i32)[] = [(z, 1)];", "E003"},
		{"array element beside an integer", "let z = 2; let a: (f64, i32)[] = [(z, 1), (2, 2)];", "E003"},
		{"array element beside a float", "let z = 2; let a: (f64, i32)[] = [(z, 1), (2.5, 2)];", "E034,E003"},
		{"tuple branch at a float place", "let z = 2; let t: (f64, i32) = if (true) { (z, 1) } else { (2, 2) };", "E003"},
		{"payload branch at a float place", "let z = 2; let o: Option[f64] = if (true) { Some(z) } else { Some(2) };", "E003"},
		{"tuple branch beside a float at a float place", "let z = 2; let t: (f64, f64) = if (true) { (z, 1) } else { (2.5, 2) };", ""},
		{"payload branch beside a float at a float place", "let z = 2; let o: Option[f64] = if (true) { Some(z) } else { Some(2.5) };", ""},
		{"array element beside a float in a join of literals", "let z = 2; let a = [(z, 1), (2.5, 2)]; let b: (f32, i32)[] = a;", "E034,E003"},
		{"if join of literals takes its width at a typed use", "let z = 2; let a = if (true) { (z, 1) } else { (2.5, 2) }; let b: (f32, i32) = a;", ""},
		{"payload array element beside a float", "let z = 2; let a: Option[f64][] = [Some(z), Some(0.5)];", "E034"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkTwice(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestIntegerLiteralPayloadTakesAFloatEnumArray(t *testing.T) {
	for _, test := range []struct {
		name, body, codes string
	}{
		{"payload", "let a: Option[f64][] = [Some(1)];", ""},
		{"error payload", "let a: Result[f32, string][] = [Ok(3), Err(\"no\"), Ok(-2)];", ""},
		{"tuple payload", "let a: Option[(f64, i32)][] = [Some((1, 2)), None];", ""},
		{"beside an integer local", "let z = 2; let a: Option[f64][] = [Some(z), Some(1)];", "E034"},
		{"too wide for its integer type", "let a: Option[u8][] = [Some(300)];", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, "function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A typed argument settles the literal parts of an array argument at the same
// type parameter, before or after it (#20724).
func TestPartlyTypedArgumentBesideAnArrayOfLiterals(t *testing.T) {
	const pre = "struct P[A, B] { a: A, b: B }\nfunction idg2[T](xs: T[], y: T): T { return xs[0]; }\nfunction rev[T](y: T, xs: T[]): T { return y; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"struct after", "let a = idg2([P { a: 3, b: 4 }], P { a: 1 as u8, b: 2 }); print(a.a);", ""},
		{"struct after, wide literal", "let a = idg2([P { a: 300, b: 4 }], P { a: 1 as u8, b: 2 }); print(a.a);", "E047"},
		{"struct after, typed clash", "let a = idg2([P { a: 3, b: 4 as u16 }], P { a: 1 as u8, b: 2 as i64 }); print(a.a);", "E043"},
		{"variant before", "let a = rev(Ok(1 as u8), [Ok(250), Err(5)]); print(1);", ""},
		{"variant before, wide literal", "let a = rev(Ok(1 as u8), [Ok(300), Err(5)]); print(1);", "E047"},
		{"variant before, typed clash", "let a = rev(Ok(1 as u8), [Ok(2 as u16)]); print(1);", "E038"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, pre+"function main(): () { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A wide integer literal in a composite local beside a float literal is an
// i64, as it is with no float beside it. The float part still takes the
// width of its first use.
func TestWideLiteralBesideFloatInCompositeLocal(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"tuple", "function main(): i32 { let a = (3000000000, 2.5); return 0; }\n", ""},
		{"tuple float first", "function main(): i32 { let a = (2.5, 3000000000); return 0; }\n", ""},
		{"array of tuples", "function main(): i32 { let a = [(3000000000, 2.5)]; return 0; }\n", ""},
		{"enum payload", "function main(): i32 { let a = Some((3000000000, 2.5)); return 0; }\n", ""},
		{"nested tuple", "function main(): i32 { let a = (1, (3000000000, 2.5)); return 0; }\n", ""},
		{"float part follows its first use", "function main(): i32 { let a = (3000000000, 2.5); let b: (i64, f32) = a; return 0; }\n", ""},
		{"wide part is i64", "function main(): i32 { let a = (3000000000, 2.5); let b: (u64, f64) = a; return 0; }\n", "E003"},
		{"above the u64 range", "function main(): i32 { let a = (18446744073709551616, 1.5); return 0; }\n", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}
