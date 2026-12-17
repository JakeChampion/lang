package checker

import (
	"strings"
	"testing"
)

// A typed place decides the result of a method on an open literal local,
// also when the struct name has an underscore or the struct comes from an
// import (#20337).
func TestOpenReceiverMethodOfAnyStructName(t *testing.T) {
	const decls = "struct My_Box[T] { v: T[] } function (b: My_Box[T]) get(): T { return b.v[0]; } "
	accepted := []string{
		`let f = My_Box { v: [7, 1] }; let y: u8 = f.get(); print(y);`,
		`let f = My_Box { v: [7, 1] }; let y: i64 = f.get(); print(y);`,
	}
	for _, src := range accepted {
		if err := checkSource(t, decls+"function main(): i32 { "+src+" return 0; }"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
	err := checkSource(t, decls+"function main(): i32 { let f = My_Box { v: [300, 1] }; let y: u8 = f.get(); print(y); return 0; }")
	if err == nil || !strings.Contains(err.Error(), "literal 300 does not fit in u8") {
		t.Errorf("want E047 for 300 in u8, got: %v", err)
	}
	files := map[string]string{
		"src.fern":  "pub struct Box[T] { v: T[] }\npub function (b: Box[T]) get(): T { return b.v[0]; }\npub function of2[T](xs: T[]): Box[T] { return Box { v: xs }; }\n",
		"main.fern": "import \"./src\" as src;\nfunction main(): i32 {\n  let f = src.of2([7, 1]); let y: u8 = f.get(); print(y);\n  return 0;\n}\n",
	}
	if err, _ := checkFiles(t, files, "main.fern"); err != nil {
		t.Errorf("imported struct: rejected, want accepted: %v", err)
	}
	for _, src := range []string{
		"import \"core/iter\" as iter;\nfunction main(): i32 { let it = iter.of([3, 1]); let u: u8[] = it.collect(); return u.len(); }\n",
		"import \"core/iter\" as iter;\nfunction main(): i32 { let u: u8[] = iter.of([3, 1]).collect(); return u.len(); }\n",
	} {
		if err := checkModuleSource(t, src); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
}

// A literal that does not fit i32 gives i64 to an open type argument also
// through a chain of generic calls or a field of one (#20338).
func TestWideLiteralThroughAnOpenGenericCall(t *testing.T) {
	const decls = "struct Box[T] { v: T[] } struct P[T] { b: Box[T] } " +
		"function of2[T](xs: T[]): Box[T] { return Box { v: xs }; } " +
		"function p2[T](xs: T[]): P[T] { return P { b: of2(xs) }; } " +
		"function (b: Box[T]) all(): T[] { return b.v; } function (b: Box[T]) first(): T { return b.v[0]; } "
	accepted := []string{
		`let ys = of2([5000000000, 1]).all(); let z: i64 = ys[0]; print(z);`,
		`let ys = of2([5000000000, 1]).v; let z: i64 = ys[0]; print(z);`,
		`let ys = p2([5000000000, 1]).b.v; let z: i64 = ys[0]; print(z);`,
		`let ys = of2(of2([5000000000, 1]).all()).all(); let z: i64 = ys[0]; print(z);`,
		`let (a, b) = (of2([5000000000, 1]).v, 2); let z: i64 = a[0]; print(z + b);`,
		`let (a, b) = (of2([5000000000, 1]), 2); let z: i64 = a.v[0]; print(z + b);`,
		`let n = of2([5000000000, 1]).v.len(); print(n);`,
		`let n = of2([5000000000, 1]).all().len(); print(n);`,
		`match (of2([5000000000, 1]).v.len()) { 2 => { print(2); }, _ => { print(0); } }`,
		`let n = of2([5000000000, 1]).first() + 1; let z: i64 = n; print(z);`,
		`let u: u64[] = of2([5000000000, 1]).all(); print(u[0]);`,
		`let n: u64 = of2([5000000000, 1]).first(); print(n);`,
	}
	for _, src := range accepted {
		if err := checkSource(t, decls+"function main(): i32 { "+src+" return 0; }"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
	err := checkSource(t, decls+"function main(): i32 { let ys = of2([300, 1]).all(); let u: u8[] = ys; return u.len(); }")
	if err == nil || !strings.Contains(err.Error(), "literal 300 does not fit in u8") {
		t.Errorf("want E047 for 300 in u8, got: %v", err)
	}
	if err := checkModuleSource(t, "import \"core/iter\" as iter;\nfunction main(): i32 { let ys = iter.of([5000000000, 1]).collect(); return ys.len(); }\n"); err != nil {
		t.Errorf("iter chain: rejected, want accepted: %v", err)
	}
}

// A bound on one type parameter of a receiver keeps the order of the
// receiver type arguments, so a second call of the method on a receiver of
// other key and value types still checks.
func TestBoundedReceiverKeepsItsTypeArgumentOrder(t *testing.T) {
	src := `import "core/cmp";
enum PM[K, V] { E, L(K, V) }
function (m: PM[K: cmp.Hash + cmp.Eq, V]) get(k: K): Option[V] {
  match (m) {
    PM.L(a, b) => { return Some(b); },
    PM.E => { return None; }
  }
}
function (m: PM[K, V]) put(k: K, v: V): PM[K, V] { return PM.L(k, v); }
@derive(cmp.Eq)
struct Co { id: i32 }
impl cmp.Hash for Co {
  function (self: Co) hash(): i32 { return self.id; }
}
function main(): i32 {
  let c: PM[Co, i32] = PM.E;
  let key = Co { id: 1 };
  c = c.put(key, 3);
  if (c.get(key) != c.get(key)) { return 1; }
  return 0;
}
`
	if err := checkModuleSource(t, src); err != nil {
		t.Errorf("rejected, want accepted: %v", err)
	}
}

// An argument of a method call on an open enum local gives the local its type
// arguments, as the self-host checker does. A later store then checks.
func TestOpenEnumLocalFollowsAMethodArgument(t *testing.T) {
	const head = `enum Op[T] { Nil, Has(T, i32) }
function (o: Op[T]) or(d: T): T { match (o) { Op.Has(x, _) => { return x; }, Op.Nil => { return d; } } }
function (o: Op[T]) count(): i32 { match (o) { Op.Has(_, k) => { return k; }, Op.Nil => { return 0; } } }
`
	for _, body := range []string{
		`let x: i64 = 5; let o = Op.Nil; let e: i64 = o.or(x); return o.count() + (e as i32);`,
		`let x: i64 = 5; let o = Op.Nil; if (x > 1) { o = Op.Has(x, 2); } let e: i64 = o.or(x); return o.count() + (e as i32);`,
		`let o = Op.Nil; let e = o.or(3); return o.count() + e;`,
		`let o = Op.Nil; let e = o.or(3000000000); print(e); return o.count();`,
		`let o = Op.Nil; let e: i64 = o.or(3); return o.count() + (e as i32);`,
	} {
		src := head + "function main(): i32 { " + body + " }\n"
		if err := checkModuleSource(t, src); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", body, err)
		}
	}
	for _, c := range []struct{ body, want string }{
		{`let x: i64 = 5; let o = Op.Nil; let e: i64 = o.or(x); let y: i32 = o.or(2); return o.count() + y;`, "expected i32, got i64"},
		{`let o = Op.Nil; let e = o.or(300); let f: u8 = e; print(f); return o.count();`, "expected u8, got i32"},
		{`let o = Op.Nil; let e = o.or(3); let f: u8 = e; print(f); return o.count();`, "expected u8, got i32"},
	} {
		err := checkModuleSource(t, head+"function main(): i32 { "+c.body+" }\n")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want an error containing %q, got: %v", c.body, c.want, err)
		}
	}
}

// The literal of a field or an element of an open generic call follows its
// destination or a later use (#20345).
func TestLiteralInAPlaceOfAnOpenCallFollowsItsUse(t *testing.T) {
	const decls = "struct Box[T] { v: T[] } " +
		"function of2[T](xs: T[]): Box[T] { return Box { v: xs }; } " +
		"function fst[T](xs: T[]): T { return xs[0]; } " +
		"function t8(x: u8): u8 { return x; } "
	accepted := []string{
		`let y: u8 = of2([3, 1]).v[0]; print(y);`,
		`let y = of2([3, 1]).v[0]; let m: u8 = y; print(m);`,
		`print(t8(of2([3, 1]).v[0]));`,
		`let y = fst(of2([3, 1]).v); let m: u8 = y; print(m);`,
		`let y = of2([3000000000, 1]).v[0]; let z: i64 = y; print(z);`,
		`let y = of2([3000000000, 1]).v[0]; print(y);`,
		`print(of2([3000000000, 1]).v[0]);`,
	}
	for _, src := range accepted {
		if err := checkSource(t, decls+"function main(): i32 { "+src+" return 0; }"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
	rejected := []struct{ src, want string }{
		{`let y: u8 = of2([300, 1]).v[0]; print(y);`, "literal 300 does not fit in u8"},
		{`let y = of2([300, 1]).v[0]; let m: u8 = y; print(m);`, "literal 300 does not fit in u8"},
		{`print(t8(of2([300, 1]).v[0]));`, "literal 300 does not fit in u8"},
		{`let y = fst(of2([300, 1]).v); let m: u8 = y; print(m);`, "literal 300 does not fit in u8"},
		{`let y: i32 = of2([3000000000, 1]).v[0]; print(y);`, "does not fit in i32"},
	}
	for _, c := range rejected {
		err := checkSource(t, decls+"function main(): i32 { "+c.src+" return 0; }")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want an error containing %q, got: %v", c.src, c.want, err)
		}
	}
}

// An element or a field of a generic call whose type parameter a composite
// binds as a whole follows its use (#20349).
func TestElementOfAWholeBoundCallFollowsItsUse(t *testing.T) {
	const decls = "struct Box[T] { v: T[] } " +
		"function of2[T](xs: T[]): Box[T] { return Box { v: xs }; } " +
		"function idv[T](x: T): T { return x; } " +
		"function t8(x: u8): u8 { return x; } "
	accepted := []string{
		`print(t8(idv([3, 1])[0]));`,
		`let y: u8 = idv((3, 1)).0; print(y);`,
		`print(idv([3000000000, 1])[0]);`,
		`print(idv(of2([3000000000, 1]).v)[0]);`,
	}
	for _, src := range accepted {
		if err := checkSource(t, decls+"function main(): i32 { "+src+" return 0; }"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
	for _, src := range []string{
		`let y: u8 = idv([300, 1])[0]; print(y);`,
		`print(t8(idv([300, 1])[0]));`,
		`let y = idv([300, 1])[0]; let m: u8 = y; print(m);`,
		`let y: u8 = idv((300, 1)).0; print(y);`,
		`print(t8(idv(of2([300, 1]).v)[0]));`,
	} {
		err := checkSource(t, decls+"function main(): i32 { "+src+" return 0; }")
		if err == nil || !strings.Contains(err.Error(), "literal 300 does not fit in u8") {
			t.Errorf("%s: want E047 for 300, got: %v", src, err)
		}
	}
}

// A call that reads a local that holds a struct literal with an open enum
// gives the local its type arguments, as for an open enum local. The open
// part binds no type parameter, so the order of the arguments has no effect.
// When no use gives the arguments, the struct literal has the one E040
// (#20362).
func TestCallSettlesAnOpenStructLiteralLocal(t *testing.T) {
	const decls = "struct Box[T] { v: Option[T] }\n" +
		"function tb[T](b: Box[T], d: T): T { return d; }\n" +
		"function bt[T](d: T, b: Box[T]): T { return d; }\n" +
		"function (b: Box[T]) put(x: T): Box[T] { return Box { v: Some(x) }; }\n" +
		"function (b: Box[T]) get(d: T): T { return match (b.v) { Some(x) => x, None => d }; }\n" +
		"function (b: Box[T]) size(): i32 { return 0; }\n"
	accepted := []string{
		"let b = Box { v: None }; b = b.put(1);",
		"let n: i64 = 5; let c = Box { v: None }; let k = c.get(n); let w: i64 = k;",
		"let b = Box { v: None }; b = Box { v: Some(2) }; let k: Box[u8] = b;",
		"let b = Box { v: None }; let x = tb(b, \"s\"); let y: string = x;",
		"let b = Box { v: None }; let x = bt(\"s\", b); let y: string = x;",
	}
	for _, body := range accepted {
		if err := checkSource(t, decls+"function main(): i32 { "+body+" return 0; }\n"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", body, err)
		}
	}
	for _, body := range []string{
		"let e = Box { v: None }; print(e.size());",
		"let g = Box { v: None }; g = Box { v: Some(1) };",
	} {
		err := checkSource(t, decls+"function main(): i32 { "+body+" return 0; }\n")
		if err == nil || diagCount(err) != 1 || !strings.Contains(err.Error(), "could not infer type parameter T for struct Box") {
			t.Errorf("%s: want only the E040 of the struct literal, got: %v", body, err)
		}
	}
}

// A local that holds an open call result has the E040 of that call. A
// generic call that reads the local adds no E040 of its own: the open part of
// a call result binds the type parameter, unlike an open enum part.
func TestUseOfAnOpenCallLocalAddsNoE040(t *testing.T) {
	const decls = "struct Two[T] { v: T[] }\n" +
		"function of0[T](): Two[T] { return Two { v: [] }; }\n" +
		"function get2[T](t: Two[T]): T { return t.v[0]; }\n"
	for _, body := range []string{
		"let o = of0(); let n = get2(o) + 1;",
		"let o = of0(); let n = get2(o);",
	} {
		err := checkSource(t, decls+"function main(): void { "+body+" }\n")
		const want = "4:36: could not infer type parameter T for of0"
		if err == nil || diagCount(err) != 1 || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want only %q, got: %v", body, want, err)
		}
	}
}

// A method call on an open struct literal local is a use at the type that
// its arguments give. The call then takes each literal part of the local
// from the use that fixes it (#20424).
func TestMethodCallSettlesAnOpenStructLiteralLocal(t *testing.T) {
	for _, src := range []string{
		`let p = Pair { a: None, b: 2 }; print(p.first("s")); let q: i64 = p.b; print(q);`,
		`let p = Pair { a: None, b: 2 }; print(p.first("s")); let q: u8 = p.b; print(q);`,
		`let s: string = "x"; let p = Pair { a: None, b: 2 }; print(p.first(s)); let q: i64 = p.b; print(q);`,
		`let p = Pair { a: None, b: 2 }; let r = Pair { a: None, b: 3 }; print(p.first("s")); print(r.first(true)); let q: i64 = p.b; print(q);`,
		`let p = Pair { a: None, b: 2 }; print(p.first(p.first("s"))); let q: i64 = p.b; print(q);`,
		`let p = Pair { a: None, b: 2 }; print(p.first("s")); print(p.first("t")); let q: i64 = p.b; print(q);`,
	} {
		if err := checkTwice(t, openPairDecls+"function main(): i32 { "+src+" return 0; }"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
	err := checkTwice(t, openPairDecls+`function main(): i32 { let p = Pair { a: None, b: 300 }; print(p.first("s")); let q: u8 = p.b; print(q); return 0; }`)
	if err == nil || !strings.Contains(err.Error(), "literal 300 does not fit in u8") {
		t.Errorf("want E047 for 300 in u8, got: %v", err)
	}
	const label = "function (p: Pair[A, B]) label(s: string): string { return s; } "
	err = checkTwice(t, openPairDecls+label+`function main(): i32 { let p = Pair { a: None, b: 2 }; print(p.label("x")); let q: i64 = p.b; print(q); return 0; }`)
	if err == nil || !strings.Contains(err.Error(), "could not infer type parameter A for struct Pair") {
		t.Errorf("want E040, got: %v", err)
	}
	if err != nil && strings.Contains(err.Error(), "E038") {
		t.Errorf("a use of the open local adds an E038: %v", err)
	}
}

// An open call on an open struct literal local, as `idp(p)`, follows the
// literal part of the local. A use of the call does not give the local its
// open part, so the local has its E040 and nothing else (#20483).
func TestOpenCallOnAnOpenStructLocalFollowsItsLiteralPart(t *testing.T) {
	const idp = "function idp[A, B](p: Pair[A, B]): Pair[A, B] { return p; } "
	for _, src := range []string{
		`let p = Pair { a: None, b: 2 }; let r = idp(p); print(r.first("s")); let q: u8 = p.b; print(q);`,
		`let n: i64 = 3; let p = Pair { a: None, b: 2 }; let r = idp(p); print(r.first("s")); let q: i64 = p.b + n; print(q);`,
	} {
		err := checkTwice(t, openPairDecls+idp+"function main(): i32 { "+src+" return 0; }")
		if got := errCodes(err); got != "E040" || !strings.Contains(err.Error(), "could not infer type parameter A for struct Pair") {
			t.Errorf("%s: want only the E040 of the local, got: %v", src, err)
		}
	}
}

// A method call on an open local can leave a type parameter of the local
// open. A later use can still give it, and the call gives each literal part
// of the local its type. When no use gives it, the E040 stays (#20481).
func TestMethodCallThatLeavesAnOpenLocalOpenWaitsForAUse(t *testing.T) {
	const decls = openPairDecls + "enum Two[A, B] { Nil, Has(Option[A], B) } " +
		"function (o: Two[A, B]) left(d: A): A { return match (o) { Has(Some(x), _) => x, _ => d }; } " +
		"function (o: Two[A, B]) right(d: B): B { return match (o) { Has(_, y) => y, Nil => d }; } " +
		"function (p: Pair[A, B]) second(d: B): B { return p.b; } "
	for _, src := range []string{
		`let o = Two.Has(None, 2); let q: u8 = o.right(0); print(o.left("s")); print(q);`,
		`let o = Two.Has(None, 2); print(o.right(0)); print(o.left("s"));`,
		`let p = Pair { a: None, b: 2 }; let q: u8 = p.second(0); print(p.first("s")); print(q);`,
		`let p = Pair { a: None, b: 2 }; let q: u8 = p.second(0); print(p.first("s")); let r: i64 = p.b; print(q); print(r);`,
	} {
		if err := checkTwice(t, decls+"function main(): i32 { "+src+" return 0; }"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
	for _, tc := range []struct{ src, codes, want string }{
		{`let o = Two.Has(None, 2); let q: u8 = o.right(0); print(q);`, "E040", "could not infer type parameter A for Two.right"},
		{`let o = Two.Nil; print(o.right(3));`, "E040", "could not infer type parameter A for Two.right"},
		{`let p = Pair { a: None, b: 2 }; let q: u8 = p.second(0); print(q);`, "E040", "could not infer type parameter A for struct Pair"},
		{`let p = Pair { a: None, b: 300 }; let q: u8 = p.second(0); print(p.first("s")); print(q);`, "E047", "literal 300 does not fit in u8"},
	} {
		err := checkSource(t, decls+"function main(): i32 { "+tc.src+" return 0; }")
		if got := errCodes(err); got != tc.codes || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want only %s %q, got: %v", tc.src, tc.codes, tc.want, err)
		}
	}
}

// A struct literal stored to an open local can leave the open part open. A
// later use gives it to the local and to the literal. When no use gives it,
// each literal has its E040 (#20482).
func TestStoredStructLiteralWaitsForAUseOfTheOpenLocal(t *testing.T) {
	for _, src := range []string{
		`let m: u8 = 1; let p = Pair { a: None, b: 2 }; p = Pair { a: None, b: m }; print(p.first("s")); print(p.b);`,
		`let p = Pair { a: None, b: 2 }; p = Pair { a: None, b: 3 }; print(p.first("s")); let q: u8 = p.b; print(q);`,
		`let m: u8 = 1; let p = Pair { a: None, b: 2 }; if (m > 0) { p = Pair { a: None, b: m }; } print(p.first("s")); print(p.b);`,
		`let m: u8 = 1; let p = Pair { a: None, b: 2 }; p = Pair { a: None, b: m }; let q: i64 = p.b; print(p.first("s")); print(q);`,
	} {
		if err := checkTwice(t, openPairDecls+"function main(): i32 { "+src+" return 0; }"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
	for _, tc := range []struct{ src, codes, want string }{
		{`let m: u8 = 1; let p = Pair { a: None, b: 2 }; p = Pair { a: None, b: m }; print(p.b);`, "E040,E040", "could not infer type parameter A for struct Pair"},
		{`let m: u8 = 1; let k: u16 = 1; let p = Pair { a: None, b: 2 }; p = Pair { a: None, b: m }; p = Pair { a: None, b: k }; print(p.first("s"));`, "E043", `field "b": expected u8, got u16`},
	} {
		err := checkSource(t, openPairDecls+"function main(): i32 { "+tc.src+" return 0; }")
		if got := errCodes(err); got != tc.codes || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want only %s %q, got: %v", tc.src, tc.codes, tc.want, err)
		}
	}
}

// A name that a match on an open enum local binds to an open type parameter
// gives the local that parameter at its first typed use (#20491).
func TestMatchBinderGivesAnOpenPartOfTheLocal(t *testing.T) {
	const decls = "enum Two[A, B] { Nil, Has(Option[A], B) } " +
		"function (o: Two[A, B]) right(d: B): B { return match (o) { Has(_, y) => y, Nil => d }; } " +
		"function takes(s: string): string { return s; } "
	for _, src := range []string{
		`let o = Two.Has(None, 2); let s: string = match (o) { Two.Has(Some(x), _) => x, _ => "d" }; let q: u8 = o.right(0); print(s); print(q);`,
		`let o = Two.Has(None, 2); let q: u8 = o.right(0); let s: string = match (o) { Two.Has(Some(x), _) => x, _ => "d" }; print(s); print(q);`,
		`let o = Two.Has(None, 2); match (o) { Two.Has(Some(x), _) => { let s: string = x; print(s); }, _ => {} } let q: u8 = o.right(0); print(q);`,
		`let o = Two.Has(None, 2); match (o) { Two.Has(Some(x), _) => { print(takes(x)); }, _ => {} } let q: u8 = o.right(0); print(q);`,
		`let o = Two.Nil; let s: Option[string] = match (o) { Two.Has(x, _) => x, _ => None }; let q: u8 = o.right(0); print(match (s) { Some(v) => v, None => "n" }); print(q);`,
		`let r = Err("e"); let t: u8 = match (r) { Ok(v) => v, Err(_) => 1 }; print(t); r = Ok(7);`,
		`let o = Two.Has(None, 2); let s = match (o) { Two.Has(Some(x), _) => x, _ => "d" }; let q: u8 = o.right(0); print(s); print(q);`,
	} {
		if err := checkTwice(t, decls+"function main(): i32 { "+src+" return 0; }"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
	for _, tc := range []struct{ src, codes, want string }{
		{`let o = None; let s: string = match (o) { Some(x) => x, None => "d" }; print(s); o = Some(true);`, "E003", `variable "o": expected Option[string], got Option[boolean]`},
		// An argument gives the open part its type before a later store does.
		{`let o = None; match (o) { Some(x) => { print(takes(x)); }, _ => {} } let z: Option[u8] = o;`, "E003", `variable "z": expected Option[u8], got Option[string]`},
		{`let o = Two.Nil; match (o) { Two.Has(Some(x), _) => { print(takes(x)); }, _ => {} } let z: Two[u8, u8] = o;`, "E003", `variable "z": expected Two[u8, u8], got Two[string, u8]`},
		{`let r = Err("e"); match (r) { Ok(v) => { let t: u8 = v; print(t); }, Err(e) => { print(e); } } r = Ok(300);`, "E047", "literal 300 does not fit in u8"},
		{`let o = Two.Has(None, 2); let s = match (o) { Two.Has(Some(x), _) => x, _ => 5 }; let q: u8 = o.right(0); print(s); print(q);`, "E040", "could not infer type parameter A for Two.right"},
		{`let o = None; let s = match (o) { Some(x) => x, None => "d" }; print(s); o = Some(true);`, "E003", `variable "o": expected Option[string], got Option[boolean]`},
		{`let r = Err("e"); let s = match (r) { Ok(x) => x, Err(_) => 7u8 }; print(s); r = Ok(300);`, "E047", "literal 300 does not fit in u8"},
		// The method of a literal receiver is no typed use.
		{`let o = Two.Has(None, 2); print(match (o) { Two.Has(Some(x), _) => x, _ => 5 }); let q: u8 = o.right(0); print(q);`, "E040", "could not infer type parameter A for Two.right"},
		// The second check gives no type to a literal that the first check
		// gave its default type.
		{`let r = Err("e"); match (r) { Ok(v) => { let t: u8 = v; print(t); }, Err(e) => { print(e); } } r = Ok(7); let o = Two.Has(None, 2); let k = match (o) { Two.Has(Some(x), _) => x, _ => 5 }; print(k); let q: u8 = o.right(0); print(q);`, "E040", "could not infer type parameter A for Two.right"},
		{`let r = Err("e"); match (r) { Ok(v) => { let t: u8 = v; print(t); }, Err(e) => { print(e); } } r = Ok(7); let o = Two.Has(None, 2); print(match (o) { Two.Has(Some(x), _) => x, _ => 5 }); let q: u8 = o.right(0); print(q);`, "E040", "could not infer type parameter A for Two.right"},
	} {
		err := checkSource(t, decls+"function main(): i32 { "+tc.src+" return 0; }")
		if got := errCodes(err); got != tc.codes || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want only %s %q, got: %v", tc.src, tc.codes, tc.want, err)
		}
	}
}

// A store to an enum local that holds a variant with no payload gives each
// open part the typed part of the value. A literal part waits for a later use
// (#20493).
func TestStoreGivesABareOpenLocalItsTypedParts(t *testing.T) {
	const decls = "enum Two[A, B] { Nil, Has(Option[A], B) } " +
		"function (o: Two[A, B]) right(d: B): B { return match (o) { Has(_, y) => y, Nil => d }; } "
	const locals = "let n: i64 = 5; let x: u8 = 9; "
	for _, src := range []string{
		`let o = Two.Nil; o = Two.Has(Some(n), 3); let q: u8 = o.right(0); print(q);`,
		`let o = Two.Nil; let q: u8 = o.right(0); o = Two.Has(Some(n), 3); print(q);`,
		`let o = Two.Nil; o = Two.Has(None, x); let s: Option[string] = match (o) { Two.Has(v, _) => v, _ => None }; print(o.right(1));`,
	} {
		if err := checkTwice(t, decls+"function main(): i32 { "+locals+src+" return 0; }"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
	for _, tc := range []struct{ src, codes, want string }{
		{`let o = Two.Nil; o = Two.Has(Some(n), 300); let q: u8 = o.right(0); print(q);`, "E047", "literal 300 does not fit in u8"},
		{`let o = Two.Nil; let q: u8 = o.right(0); o = Two.Has(Some(n), 300); print(q);`, "E047", "literal 300 does not fit in u8"},
		{`let o = Two.Nil; o = Two.Has(Some(n), 3); print(0);`, "E003", `variable "o": expected Two, got Two[i64, i32]`},
		{`let o = Two.Nil; o = Two.Has(Some(n), 3); let b: Two[i32, u8] = o;`, "E003", `variable "b": expected Two[i32, u8], got Two[i64, u8]`},
	} {
		err := checkSource(t, decls+"function main(): i32 { "+locals+tc.src+" return 0; }")
		if got := errCodes(err); got != tc.codes || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want only %s %q, got: %v", tc.src, tc.codes, tc.want, err)
		}
	}
}

// An empty array literal gives no element type, so it binds no type
// parameter of a struct literal. A destination gives the type (#20530).
func TestEmptyArrayFieldBindsNoStructTypeParameter(t *testing.T) {
	const decls = "struct B[T] { v: T }\n" +
		"function id[T](x: T): T { return x; }\n" +
		"function wrap[T](x: T): B[T] { return B { v: x }; }\n"
	for _, fn := range []string{
		"function mk(): B[string[]] { return B { v: [] }; }",
		"function mk(): B[string[]] { let b: B[string[]] = B { v: [] }; return b; }",
		"function mk(): B[string[]] { return id(B { v: [] }); }",
		"function mk(): B[B[u8[]]] { return wrap(B { v: [] }); }",
	} {
		if err := checkSource(t, decls+fn+"\nfunction main(): i32 { return 0; }\n"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", fn, err)
		}
	}
	for _, body := range []string{
		"let b = B { v: [] }; let c: B[string[]] = b;",
		"let b = B { v: [] }; print(b.v.len());",
		"let q = id(B { v: [] });",
		"print(B { v: [] }.v.len());",
	} {
		err := checkSource(t, decls+"function main(): i32 { "+body+" return 0; }\n")
		if err == nil || diagCount(err) != 1 || !strings.Contains(err.Error(), "could not infer type parameter T for struct B") {
			t.Errorf("%s: got %v, want one E040 for struct B", body, err)
		}
	}
}
