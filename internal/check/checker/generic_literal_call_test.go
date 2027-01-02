package checker

import (
	"strings"
	"testing"
)

// A generic call that returns its type parameter shares one width with its
// literal arguments, the literal locals among them, and a local that holds it.
func TestGenericLiteralCallSharesItsFirstUse(t *testing.T) {
	const id = "function id[T](v: T): T { return v; }\n"
	for _, test := range []struct {
		name, src, codes string
	}{
		{"local of the call", id + "function main(): i32 { let y = id(1); let z: u8 = y; return 0; }\n", ""},
		{"argument settles first", id + "function main(): i32 { let x = 1; let y = id(x); let d: u8 = x; let e: u8 = y; return 0; }\n", ""},
		{"call settles the argument", id + "function main(): i32 { let x = 300; let y = id(x); let z: u8 = y; return 0; }\n", "E047"},
		{"argument fixed twice", id + "function main(): i32 { let x = 1; let y = id(x); let w: i64 = x; let z: u8 = y; return 0; }\n", "E003"},
		{"float local", id + "function main(): i32 { let x = 0.1; let y = id(x); let z: f32 = y; let w: f32 = x; return 0; }\n", ""},
		{"float local fixed twice", id + "function main(): i32 { let x = 0.1; let y = id(x); let z: f64 = y; let w: f32 = x; return 0; }\n", "E003"},
		{"float literal", id + "function main(): i32 { let y = id(0.1); let z: f32 = y; return 0; }\n", ""},
		{"receiver leaves it open", id + "function main(): i32 { let x = 1; print(id(x).to_string()); let d: u8 = x; return 0; }\n", ""},
		{"float receiver leaves it open", id + "function main(): i32 { let m = 0.1; print(id(m).to_string()); let n: f32 = m; return 0; }\n", ""},
		{"nested call", id + "function main(): i32 { let x = 1; let y = id(id(x)); let z: u8 = y; let w: u8 = x; return 0; }\n", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A generic call that returns a struct, an enum, an array or a tuple of its
// type parameter shares one width with its literal arguments and the local
// that holds it.
func TestGenericLiteralCallPartSharesItsFirstUse(t *testing.T) {
	const fns = "struct Box[T] { v: T }\n" +
		"function boxed[T](v: T): Box[T] { return Box { v: v }; }\n" +
		"function wrap[T](v: T): Option[T] { return Some(v); }\n" +
		"function two[T](v: T): (T, T) { return (v, v); }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"struct field", "let x = 300; let b = boxed(x); let z: u16 = b.v;", ""},
		{"struct field takes its first use", "let x = 300; let b = boxed(x); let z: u8 = b.v;", "E047"},
		{"argument settles the struct", "let y = 1; let c = boxed(y); let d: u8 = y; let e: u8 = c.v;", ""},
		{"argument settles the struct first", "let y = 1; let c = boxed(y); let d: i64 = y; let e: u8 = c.v;", "E003"},
		{"float struct field", "let f = 0.1; let g = boxed(f); let h: f32 = g.v; let i: f32 = f;", ""},
		{"enum payload", "let n = 2; let o = wrap(n); let q: Option[u8] = o; let r: u8 = n;", ""},
		{"tuple parts are one group", "let t = two(1); let w: i64 = t.1; let v: u8 = t.0;", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			src := fns + "function main(): i32 { " + test.body + " return 0; }\n"
			err := checkSource(t, src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A read of a composite literal that is the argument of a generic call takes
// the destination of the call, as a plain literal argument does.
func TestGenericCallOfALiteralReadTakesTheDestination(t *testing.T) {
	const fns = "function id[T](v: T): T { return v; }\n" +
		"function two[T](a: T, b: T): T { return b; }\n" +
		"function fst[T](xs: T[]): T { return xs[0]; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"index at u8", "let v: u8 = id([5, 3][1]);", ""},
		{"tuple field at u64", "let v: u64 = id((5, 3).0);", ""},
		{"nested index", "let v: u64 = id([[7, 3]][0][0]);", ""},
		{"beside a literal", "let v: u8 = two(4, (9, 7).1);", ""},
		{"index at f32", "let v: f32 = id([1, 2][1]);", ""},
		{"tuple field at f32", "let v: f32 = id((1, 2).1);", ""},
		{"negated part at f64", "let v: f64 = two([-1, 2][0], 3);", ""},
		{"array part", "let v: u8 = fst([[5, 3]][0]);", ""},
		{"part out of range", "let v: u8 = id([5, 300][1]);", "E047"},
		{"float part at u8", "let v: u8 = id([5, 3.5][1]);", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, fns+"function main(): i32 { "+test.body+" return 0; }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// An integer literal part of a generic argument takes a float destination,
// and a read that yields a composite literal takes the destination of its
// local or its call.
func TestCompositeLiteralReadTakesItsDestination(t *testing.T) {
	const fns = "function id[T](v: T): T { return v; }\n" +
		"function fst[T](xs: T[]): T { return xs[0]; }\n" +
		"struct B[T] { v: T }\n" +
		"struct C[T] { v: T[] }\n" +
		"struct E[T, U] { v: (T, U) }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"array part read at f32", "let v: f32 = fst([[1, 2]][0]);", ""},
		{"tuple part read at f32", "let v: f32 = fst(([1, 2], 3).0);", ""},
		{"struct field part at usize", "let v: usize = fst(B { v: [5, 3] }.v);", ""},
		{"typed array read", "let p: usize[] = [[4, 1]][0];", ""},
		{"typed tuple read", "let p: (usize, i32) = [(4, 1)][0];", ""},
		{"typed struct read", "let p: B[usize] = [B { v: 4 }][0];", ""},
		{"tuple read local", "let p = [(4, 1)][0]; let q: u8 = p.1; let r: usize = p.0;", ""},
		{"struct read local", "let p = [B { v: 4 }][0]; let q: usize = p.v;", ""},
		{"struct read local of a call", "let p = id([B { v: 4 }][0]); let q: usize = p.v;", ""},
		{"read local fixed twice", "let p = [(4, 1)][0]; let q: i64 = p.0; let r: usize = p.0;", "E003"},
		{"wide read local", "let p = [(4000000000, 1)][0]; let q: i64 = p.0;", ""},
		{"wide read local at u64", "let p = [B { v: 4000000000 }, B { v: 1 }][1]; let q: u64 = p.v;", "E003"},
		{"part out of range", "let p: u8[] = [[4, 300]][0];", "E047"},
		{"array field read", "let p: u16[] = C { v: [5, 65000] }.v;", ""},
		{"array field read out of range", "let p: u8[] = C { v: [4, 300] }.v;", "E047"},
		{"element of an array field out of range", "let p: u8 = C { v: [4, 300] }.v[1];", "E047"},
		{"tuple field part out of range", "let p: u8 = E { v: (4, 300) }.v.1;", "E047"},
		{"array field read local", "let z = C { v: [5, 3] }.v; let p: u16[] = z;", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, fns+"function main(): i32 { "+test.body+" return 0; }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A wide literal in a composite argument of a generic call makes its part of
// the type argument i64. The other literal parts stay open (#20742).
func TestGenericLiteralCallWidensAWidePart(t *testing.T) {
	const first = "function first[T](xs: T[]): T { return xs[0]; }\n"
	for _, test := range []struct {
		name, src, codes string
	}{
		{"narrow use", first + "function main(): i32 { let e = first([(5000000000, 6)]); let z: (i32, i32) = e; return 0; }\n", "E003"},
		{"open part settles", first + "function main(): i32 { let e = first([(5000000000, 6)]); let z: (i64, u8) = e; return 0; }\n", ""},
		{"open part out of range", first + "function main(): i32 { let e = first([(5000000000, 6), (7, 300)]); let z: (i64, u8) = e; return 0; }\n", "E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// An open call of literals acts as its literals beside a float literal. An
// integer literal there is E009 at any destination, and so is a call of one.
func TestLiteralCallBesideAFloatIsItsLiteral(t *testing.T) {
	const fns = "function id[T](v: T): T { return v; }\n" +
		"function fst[T](xs: T[]): T { return xs[0]; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"integer literal", "let v: f32 = 1 + 0.5;", "E009"},
		{"integer call", "let v: f32 = id(1) + 0.5;", "E009"},
		{"integer call on the right", "let v: f32 = 0.5 + fst([1, 2]);", "E009"},
		{"integer call under arithmetic", "let v: f32 = (id(1) + 0.5) * 2.0;", "E009"},
		{"integer call at f64", "let v: f64 = id(1) * 2.0;", "E009"},
		{"float call beside an integer call", "let v: f32 = id(1.0) + id(1);", "E009"},
		{"integer call beside a float call", "let v: f32 = id(1) + id(1.0);", "E009"},
		{"float call beside an integer literal", "let v: f32 = id(1.0) + 1;", "E009"},
		{"float array call beside an integer literal", "let v: f32 = fst([1.5, 2.5]) + 1;", "E009"},
		{"no destination", "let v = id(1.0) + id(1);", "E009"},
		{"integer calls", "let v: f32 = id(1) + id(2);", ""},
		{"float calls", "let v: f32 = id(1.0) + id(2.0);", ""},
		{"float call beside a float literal", "let v: f32 = id(1.5) + 0.5;", ""},
		{"call of a float local", "let a = 1.5; let v: f32 = id(a) + 0.5;", ""},
		{"call beside a typed float", "let x: f32 = 0.5; let v = id(1) + x;", ""},
		{"call beside a suffixed float", "let v = id(1) + 0.5f32;", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, fns+"function main(): i32 {\n  "+test.body+"\n  return 0;\n}\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// The first use of a local that a generic call of a variant literal with an
// unbound part gives, such as `first([Ok(300)])`, settles the literal payload
// (#20760).
func TestGenericCallOfAVariantLiteralWithAnUnboundPartTakesItsFirstUse(t *testing.T) {
	const fns = "function first[T](xs: T[]): T { return xs[0]; }\n" +
		"function id[T](x: T): T { return x; }\n"
	for _, test := range []struct {
		body, codes string
	}{
		{"let a = first([Ok(300)]); let b: Result[u8, u8] = a;", "E047"},
		{"let a = first([Err(300)]); let b: Result[u8, u8] = a;", "E047"},
		{"let a = id(Ok(300)); let b: Result[u8, u8] = a;", "E047"},
		{"let a = id(Ok(-1)); let b: Result[u8, u8] = a;", "E047"},
		{"let a = first([Ok(3)]); let b: Result[u8, u8] = a;", ""},
		{"let a = id(Ok(300)); let b: Result[u16, u8] = a;", ""},
		{"let a = first([Ok(3)]); let b: Result[i64, u8] = a; let c: Result[i32, u8] = a;", "E003"},
	} {
		t.Run(test.body, func(t *testing.T) {
			err := checkSource(t, fns+"function main(): i32 { "+test.body+" return 0; }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestATypedArgumentSettlesALiteralInsideAVariant(t *testing.T) {
	const fns = "function idg2[T](xs: T[], y: T): T { return xs[0]; }\n" +
		"function h[M](x: Option[M], y: M): M { return y; }\n"
	for _, test := range []struct {
		body, codes string
	}{
		{"let a = idg2([(Some(1), 2)], (Some(1 as u8), 2));", ""},
		{"let a = idg2([(Some(300), 2)], (Some(1 as u8), 2));", "E047"},
		{"let a = idg2([[Some(1)]], [Some(1 as u8)]);", ""},
		{"let a = h(Some([Some(1)]), [Some(1 as u8)]);", ""},
		{"let a = h(Some([Some(300)]), [Some(1 as u8)]);", "E047"},
		{"let a = h(Some([1]), [1 as u8]);", ""},
		{"let a = h(Some([Ok(1)]), [Ok(1 as u8), Err(2)]);", ""},
		{"let a = h(Some([Ok(300)]), [Ok(1 as u8), Err(2)]);", "E047"},
		{"let a = idg2([[Ok(1)]], [Ok(1 as u8), Err(2)]);", ""},
	} {
		t.Run(test.body, func(t *testing.T) {
			err := checkSource(t, fns+"function main(): i32 { "+test.body+" return 0; }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// An open call of integer literals in a join with a float literal acts as an
// integer literal there: the join is a float, and it follows its destination
// or the first use of its local.
func TestLiteralCallInAFloatJoinIsItsLiteral(t *testing.T) {
	const fns = "function id[T](v: T): T { return v; }\n" +
		"function fst[T](xs: T[]): T { return xs[0]; }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"if at f32", "let v: f32 = if (true) { id(1) } else { 0.5 };", ""},
		{"if with the call last", "let v: f32 = if (true) { 0.5 } else { id(1) };", ""},
		{"match at f32", "let v: f32 = match (1) { 1 => id(1), _ => 0.5 };", ""},
		{"array call at f32", "let v: f32 = if (true) { fst([1]) } else { 0.5 };", ""},
		{"if local with a later use", "let v = if (true) { id(1) } else { 0.5 }; let w: f32 = v;", ""},
		{"array local with a later use", "let v = [id(1), 0.5]; let w: f32[] = v;", ""},
		{"integer join stays an integer", "let v = [id(1), id(2)]; let w: f32[] = v;", "E003"},
		{"tuple parts do not join", "let v = (id(1), 0.5); let w: (f32, f32) = v;", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, fns+"function main(): i32 {\n  "+test.body+"\n  return 0;\n}\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// An integer literal local keeps its integer type through a generic call. A
// float beside the call is refused in the first check, with the type names
// as written (#20905).
func TestAnIntegerLocalInAGenericCallStaysAnInteger(t *testing.T) {
	const decls = "struct Box[T] { v: T }\n" +
		"struct W[T] { b: Box[T], c: T }\n" +
		"function mk[T](v: T): Box[T] { return Box { v: v }; }\n" +
		"function gg[T](b: Box[T], c: T): () {}\n" +
		"function hr[T](a: T, b: T): T { return a; }\n"
	for _, test := range []struct {
		name, body, code, want string
	}{
		{"float argument beside the call", "let n = 2; gg(mk(n), 2.5);", "E038", `argument 2 to "gg": expected i32, got f64`},
		{"typed float argument beside the call", "let n = 2; let x: f32 = 1.5; gg(mk(n), x);", "E038", `argument 2 to "gg": expected i32, got f32`},
		{"typed float argument beside the local", "let n = 2; let x: f32 = 1.5; let p = hr(n, x);", "E038", `argument 2 to "hr": expected i32, got f32`},
		{"field of the call beside a float", "let n = 2; let p = hr(mk(n).v, 2.5);", "E038", `argument 2 to "hr": expected i32, got f64`},
		{"call of a field of the call in a field", "let n = 2; let t = W { b: mk(mk(n).v), c: 2.5 };", "E043", `field "b": expected Box[f64], got Box[i32]`},
		{"two calls at one type parameter", "let n = 2; let p = hr(mk(n), mk(2.5));", "E038", `argument 2 to "hr": expected Box[i32], got Box[f64]`},
		{"two calls, the local settles later", "let n = 2; let p = hr(mk(n), mk(2.5)); let m: u8 = n;", "E038", `argument 2 to "hr": expected Box[u8], got Box[f64]`},
		{"two calls, the float first", "let n = 2; let p = hr(mk(2.5), mk(n));", "E038", `argument 2 to "hr": expected Box[f64], got Box[i32]`},
		{"two calls, a typed float", "let n = 2; let x: f32 = 1.5; let p = hr(mk(n), mk(x));", "E038", `argument 2 to "hr": expected Box[i32], got Box[f32]`},
		{"two calls in tuples", "let n = 2; let p = hr((mk(n), 1), (mk(2.5), 1));", "E038", `argument 2 to "hr": expected (Box[i32], i32), got (Box[f64], i32)`},
		{"two calls in arrays", "let n = 2; let p = hr([mk(n)], [mk(2.5)]);", "E038", `argument 2 to "hr": expected Box[i32][], got Box[f64][]`},
		{"array elements", "let n = 2; let a = [mk(n), mk(2.5)];", "E034", `array element: expected Box[i32], got Box[f64]`},
		{"array elements, the float first", "let n = 2; let a = [mk(2.5), mk(n)];", "E034", `array element: expected Box[f64], got Box[i32]`},
		{"array elements, a typed float", "let n = 2; let x: f32 = 1.5; let a = [mk(n), mk(x)];", "E034", `array element: expected Box[i32], got Box[f32]`},
		{"nested array elements", "let n = 2; let a = [[mk(n)], [mk(2.5)]];", "E034", `array element: expected Box[i32][], got Box[f64][]`},
		{"value if", "let n = 2; let a = if (n == 2) { mk(n) } else { mk(2.5) };", "E031", `if-expression branches differ: Box[i32] vs Box[f64]`},
		{"value if, the float first", "let n = 2; let a = if (n == 2) { mk(2.5) } else { mk(n) };", "E031", `if-expression branches differ: Box[f64] vs Box[i32]`},
		{"value match", "let n = 2; let a = match (n) { 1 => mk(n), _ => mk(2.5) };", "E031", `match arms have incompatible types: Box[i32] vs Box[f64]`},
		{"value match, the float first", "let n = 2; let a = match (n) { 1 => mk(2.5), 2 => mk(1.5), _ => mk(n) };", "E031", `match arms have incompatible types: Box[f64] vs Box[i32]`},
		{"two calls of integers", "let n = 2; let p = hr(mk(n), mk(3)); let m: u8 = n;", "", ""},
		{"array elements of integers", "let n = 2; let a = [mk(n), mk(3)]; let m: u8 = n;", "", ""},
		{"value if of integers", "let n = 2; let a = if (n == 2) { mk(n) } else { mk(3) }; let m: u8 = n;", "", ""},
		{"float local in joins", "let n = 2.0; let a = [mk(n), mk(2.5)]; let b = if (n == 2.0) { mk(n) } else { mk(2.5) }; let p = hr(mk(n), mk(2.5));", "", ""},
		{"literals in joins", "let a = [mk(2), mk(2.5)]; let b = if (true) { mk(2) } else { mk(2.5) }; let p = hr(mk(2), mk(2.5));", "", ""},
		{"the local settles later", "let n = 2; gg(mk(n), 2.5); let m: u8 = n;", "E038", `argument 2 to "gg": expected u8, got f64`},
		{"array, the local settles later", "let n = 2; let a = [mk(n), mk(2.5)]; let m: u8 = n;", "E034", `array element: expected Box[u8], got Box[f64]`},
		{"typed destination", "let n = 2; let b: Box[f64] = mk(n);", "E003", `variable "b": expected Box[f64], got Box[i32]`},
		{"float field beside the call", "let n = 2; let t = W { b: mk(n), c: 2.5 };", "E043", `field "b": expected Box[f64], got Box[i32]`},
		{"typed float field beside the call", "let n = 2; let x: f32 = 1.5; let t = W { b: mk(n), c: x };", "E043", `field "b": expected Box[f32], got Box[i32]`},
		{"a tree of the local", "let n = 2; let t = W { b: mk(n + 1), c: 2.5 };", "E043", `field "b": expected Box[f64], got Box[i32]`},
		{"integer argument beside the call", "let n = 2; gg(mk(n), 3); let m: u8 = n;", "", ""},
		{"integer destination", "let n = 2; let b: Box[u8] = mk(n); let m: u8 = n;", "", ""},
		{"float local", "let n = 2.0; gg(mk(n), 2.5);", "", ""},
		{"float local in a field", "let n = 2.0; let t = W { b: mk(n), c: 2.5 }; let u: W[f32] = t;", "", ""},
		{"literal in the call", "let t = W { b: mk(2), c: 2.5 }; gg(mk(2), 2.5);", "", ""},
		{"the local settles after a struct literal", "let n = 2; let t = W { b: mk(n), c: 3 }; let m: i64 = n;", "", ""},
		{"a float literal in the call settles after a struct literal", "let t = W { b: mk(2.5), c: 2.5 }; let u: W[f32] = t;", "", ""},
		{"a float local in the call settles after a struct literal", "let x = 2.5; let t = W { b: mk(x), c: 2.5 }; let u: W[f32] = t;", "", ""},
		{"a field settles the struct literal", "let n = 2; let t = W { b: mk(n), c: 3 }; let m: i64 = t.c; let k: i64 = n;", "", ""},
		{"the struct literal and the local settle apart", "let n = 2; let t = W { b: mk(n), c: 3 }; let m: i64 = t.c; let k: u8 = n;", "E003", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, decls+"function main(): i32 { "+test.body+" return 0; }\n")
			if got := errCodes(err); got != test.code {
				t.Fatalf("want codes %q, got %q: %v", test.code, got, err)
			}
			if err != nil && !strings.Contains(err.Error(), test.want) {
				t.Fatalf("want %q, got %v", test.want, err)
			}
		})
	}
}

// A value that does not join with the values beside it has the diagnostic
// of the join only. It does not take the type of the join, so a generic call
// in it gets no second diagnostic (#21247). A value that joins still takes
// the type, with its range check.
func TestAValueThatDoesNotJoinHasOneDiagnostic(t *testing.T) {
	const decls = "struct Box[T] { v: T }\n" +
		"function mk[T](v: T): Box[T] { return Box { v: v }; }\n"
	for _, test := range []struct {
		name, body, code string
	}{
		{"array of calls", "let m: i32 = 2; let a = [mk(m), mk(2.5)];", "E034"},
		{"array of calls, a third element", "let m: i32 = 2; let a = [mk(m), mk(2.5), mk(3)];", "E034"},
		{"array of tuples of calls", "let u: u8 = 1; let a = [(mk(u), 1), (mk(2.5), 1)];", "E034"},
		{"array of tuples, a literal local", "let n = 2; let a = [(mk(n), 1), (mk(2.5), 1)];", "E034"},
		{"value if of tuples of calls", "let u: u8 = 1; let a = if (u == 1) { (mk(u), 1) } else { (mk(2.5), 1) };", "E031"},
		{"value if of tuples, a literal local", "let n = 2; let a = if (n == 2) { (mk(n), 1) } else { (mk(2.5), 1) };", "E031"},
		{"value match of calls", "let m: i32 = 2; let a = match (m) { 1 => mk(m), _ => mk(2.5) };", "E031"},
		{"a later use has the type of the first value", "let u: u8 = 1; let a = [(mk(u), 1), (mk(2.5), 1)]; let g: bool = a;", "E034,E003"},
		{"a literal call takes the type of the typed call beside it", "let u: u8 = 1; let a = [mk(u), mk(3)]; let b = [(mk(u), 1), (mk(3), 1)]; let x: f32 = 1.0; let c = [mk(x), mk(3.5)];", ""},
		{"an element that joins keeps its range check", "let u: u8 = 1; let a = [u, \"s\", 300];", "E034,E047"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, decls+"function main(): i32 { "+test.body+" return 0; }\n")
			if got := errCodes(err); got != test.code {
				t.Fatalf("want codes %q, got %q: %v", test.code, got, err)
			}
		})
	}
}

func TestATupleBranchThatDoesNotJoinKeepsItsIntegerLiteral(t *testing.T) {
	const decls = "struct Box[T] { v: T }\n" +
		"function mk[T](v: T): Box[T] { return Box { v: v }; }\n"
	for _, test := range []struct {
		name, body, want string
	}{
		{"value if", "let n = 2; let a = if (n == 2) { (mk(n), 1) } else { (mk(2.5), 2.5) };", "if-expression branches differ: (Box[i32], i32) vs (Box[f64], f64)"},
		{"value match", "let n = 2; let a = match (n) { 2 => (mk(n), 1), _ => (mk(2.5), 2.5) };", "match arms have incompatible types: (Box[i32], i32) vs (Box[f64], f64)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, decls+"function main(): i32 { "+test.body+" return 0; }\n")
			if got := errCodes(err); got != "E031" {
				t.Fatalf("want code E031, got %q: %v", got, err)
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("want %q in %v", test.want, err)
			}
		})
	}
}

func TestATupleElementThatDoesNotJoinKeepsItsIntegerLiteral(t *testing.T) {
	for _, test := range []struct{ elems, want string }{
		{"(2.5, 2.5), (u, 1)", "expected (f64, f64), got (u8, i32)"},
		{"(1, 2.5), (\"x\", 1)", "expected (i32, f64), got (string, i32)"},
		{"(2.5, (2.5, 1)), (u, (1, 1))", "expected (f64, (f64, i32)), got (u8, (i32, i32))"},
	} {
		t.Run(test.elems, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let u: u8 = 1; let a = ["+test.elems+"]; return 0; }\n")
			if got := errCodes(err); got != "E034" {
				t.Fatalf("want code E034, got %q: %v", got, err)
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("want %q in %v", test.want, err)
			}
		})
	}
}

func TestAFloatCallWithANestedIntegerLiteralCallKeepsItsWidthOpen(t *testing.T) {
	const decls = "function pr[T](x: T, y: T): T { return y; }\n" +
		"function id[T](x: T): T { return x; }\n"
	for _, test := range []struct {
		name, body, code string
	}{
		{"the nested call first", "let f = pr(id(1), 2.5); let g: f32 = f;", ""},
		{"the nested call last", "let f = pr(2.5, id(1)); let g: f32 = f;", ""},
		{"two nested calls", "let f = pr(id(1), id(2.5)); let g: f32 = f;", ""},
		{"a sign on the nested call", "let f = pr(-id(1), 2.5); let g: f32 = f;", ""},
		{"a call in the nested call", "let f = pr(id(id(1)), 2.5); let g: f32 = f;", ""},
		{"no later use", "let f = pr(id(1), 2.5); let g: f64 = f;", ""},
		{"an integer use", "let f = pr(id(1), 2.5); let g: u8 = f;", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, decls+"function main(): i32 { "+test.body+" return 0; }\n")
			if got := errCodes(err); got != test.code {
				t.Fatalf("want codes %q, got %q: %v", test.code, got, err)
			}
		})
	}
}

func TestAnArrayThatDoesNotJoinFollowsItsLiteralLocal(t *testing.T) {
	const decls = "struct Box[T] { v: T }\n" +
		"function mk[T](v: T): Box[T] { return Box { v: v }; }\n"
	for _, test := range []struct {
		name, body, want string
	}{
		{"calls", "let n = 2; let a = [mk(n), mk(2.5)]; let m: u8 = n; let g: bool = a;", "Box[u8][]"},
		{"nested arrays", "let n = 2; let a = [[mk(n)], [mk(2.5)]]; let m: u8 = n; let g: bool = a;", "Box[u8][][]"},
		{"the float first", "let n = 2; let a = [mk(2.5), mk(n)]; let m: u8 = n; let g: bool = a;", "Box[f64][]"},
		{"no later use of the local", "let n = 2; let a = [mk(n), mk(2.5)]; let g: bool = a;", "Box[i32][]"},
		{"an integer literal part of a tuple", "let n = 2; let a = [(mk(n), 1), (mk(2.5), 2.5)]; let m: u8 = n; let g: bool = a;", "(Box[u8], i32)[]"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, decls+"function main(): i32 { "+test.body+" return 0; }\n")
			// The E034 waits for the type of the local, so the order can change.
			if got := errCodes(err); got != "E034,E003" && got != "E003,E034" {
				t.Fatalf("want codes E034 and E003, got %q: %v", got, err)
			}
			if want := `variable "g": expected bool, got ` + test.want; !strings.Contains(err.Error(), want) {
				t.Fatalf("want %q in %v", want, err)
			}
		})
	}
}

// A part of a generic call whose arguments are integer literals becomes a float
// beside a float literal local. An integer local keeps it an integer.
func TestIntegerLiteralCallPartBesideAFloatLocal(t *testing.T) {
	const fns = "struct Box[T] { v: T }\n" +
		"function mk[T](v: T): Box[T] { return Box { v: v }; }\n" +
		"function id[T](v: T): T { return v; }\n" +
		"function same[T](a: T, b: T): T { return a; }\n" +
		"function main(): i32 { let f = 1.5; let k = 2; "
	for _, test := range []struct {
		name, src, codes string
	}{
		{"field", "let n = f + mk(2).v;", ""},
		{"negated field", "let n = -mk(2).v + f;", ""},
		{"element", "let n = f + id([2])[0];", ""},
		{"tuple part", "let n = f + mk((2, 1)).v.0;", ""},
		{"equality", "let n = f == mk(2).v;", ""},
		{"order", "let n = mk(2).v < f;", ""},
		{"the local stays open", "let n = f + mk(2).v; let z: f32 = f;", ""},
		{"the result stays open", "let n = f + mk(2).v; let z: f32 = n;", ""},
		{"integer local", "let n = f + mk(k).v;", "E009"},
		{"stored at the float local", "f = mk(2).v; let z: f32 = f;", ""},
		{"stored sum shares the width", "let x = 1; x = mk(1).v + id(2); let z: u8 = x;", ""},
		{"stored literal that does not fit", "let x = 1; x = mk(300).v; let z: u8 = x;", "E047"},
		{"stored wide literal", "let x = 1; x = mk(5000000000).v;", "E003"},
		{"stored wide element", "let x = 1; x = id([5000000000])[0];", "E003"},
		{"stored wide tuple part", "let x = 1; x = mk((5000000000, 1)).v.0;", "E003"},
		{"stored sum with a wide literal", "let x = 1; x = mk(1).v + mk(5000000000).v;", "E003"},
		{"printed sum leaves the local open", "print(f + id(2)); let z: f32 = f;", ""},
		{"arithmetic leaves the local open", "let n = f * (id(2) + 1); let z: f32 = f;", ""},
		{"stored local shares the width", "let x = 1; x = k; let z: u8 = x; let y: i64 = k;", ""},
		{"integer local beside a literal at a float", "let n: f32 = mk(k).v + 1;", "E003"},
		{"integer local after a typed float", "let g: f64 = 1.5; let n = same(g, k);", "E038"},
		{"part after a float literal", "let n = same(1.5, mk(k).v);", "E038"},
		{"call after a float literal", "let n = same(1.5, id(k));", "E038"},
		{"stored wide literal at an i64 local", "let x = 1; x = mk(5000000000).v; let z: i64 = x;", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, fns+test.src+" return 0; }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}
