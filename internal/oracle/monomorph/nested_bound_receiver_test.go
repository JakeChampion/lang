package monomorph_test

import (
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestNestedReceiverRetainsItsImplBound(t *testing.T) {
	const source = `trait Value { function (self: Self) get(): i32; }
struct Box[T] { value: T }
impl[T] Value for Box[T] {
    function (self: Box[T]) get(): i32 { return 7; }
}
struct Wrapper[T] { value: T }
impl[T: Value] Value for Wrapper[T] {
    function (self: Wrapper[T]) get(): i32 { return self.value.get(); }
}
function main(): i32 {
    let r = Wrapper { value: Wrapper { value: Box { value: 7 } } };
    return r.get();
}`
	prog, err := parser.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	info, err := checker.Check(prog)
	if err != nil {
		t.Fatal(err)
	}
	if err := monomorph.Run(prog, info); err != nil {
		t.Fatalf("nested generic receiver lost its bound: %v", err)
	}
}

func TestReceiverThatNestsATypeParameterSurvivesRecheck(t *testing.T) {
	const pre = "struct Box[T] { v: T }\n" +
		"function (self: Box[T]) get(): T { return self.v; }\n" +
		"function (self: Box[Box[T]]) inner(): Box[T] { return self.v; }\n" +
		"enum Opt[T] { Some(T), None }\n" +
		"function (self: Opt[T]) or_else(d: T): T { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return d; } } }\n" +
		"function (self: Opt[Opt[T]]) flat(): Opt[T] { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return Opt.None; } } }\n" +
		"struct Pair[A, B] { a: A, b: B }\n" +
		"function (self: Pair[T, i32]) first(): T { return self.a; }\n" +
		"function (self: Pair[T, i32]) with_first[U](u: U): Pair[U, i32] { return Pair { a: u, b: self.b }; }\n"
	for _, tc := range []struct{ name, body string }{
		{"struct receiver of a struct", "let b: Box[Box[i32]] = Box { v: Box { v: 5 } }; print(b.inner().get());"},
		{"enum receiver of an enum", "let o: Opt[Opt[i32]] = Opt.Some(Opt.Some(5)); print(o.flat().or_else(1));"},
		{"receiver with a written argument", "let p: Pair[string, i32] = Pair { a: \"x\", b: 1 }; print(p.first());"},
		{"own type parameter beside a written argument", "let p: Pair[string, i32] = Pair { a: \"x\", b: 1 }; print(p.with_first(true).first());"},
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

func TestLiteralReceiverOfANestedReceiverFollowsTheCallInRecheck(t *testing.T) {
	const pre = "struct Box[T] { v: T }\n" +
		"function (self: Box[Box[T]]) inner(): Box[T] { return self.v; }\n" +
		"enum Opt[T] { Some(T), None }\n" +
		"function (self: Opt[Opt[T]]) flat(): Opt[T] { match (self) { Opt.Some(v) => { return v; }, Opt.None => { return Opt.None; } } }\n" +
		"struct Pair[A, B] { a: A, b: B }\n" +
		"function (self: Pair[T, i32]) first(): T { return self.a; }\n" +
		"struct Wrap[P] { p: P }\n"
	for _, tc := range []struct{ name, body string }{
		{"receiver with a fixed argument", "let r = Pair { a: 250, b: 1 }; let x: u8 = r.first(); print(x);"},
		{"struct receiver of a struct", "let b = Box { v: Box { v: 250 } }; let x: Box[u8] = b.inner(); print(x.v);"},
		{"enum receiver of an enum", "let o = Opt.Some(Opt.Some(250)); let f: Opt[u8] = o.flat(); match (f) { Opt.Some(v) => { print(v); }, Opt.None => { } }"},
		{"field receiver", "let w = Wrap { p: Pair { a: 200, b: 1 } }; let x: u8 = w.p.first(); print(x);"},
		{"tuple element receiver", "let t = (Pair { a: 7, b: 2 }, 1); let y: i64 = t.0.first(); print(y);"},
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

func TestTypedArgumentDecidesAnOpenLiteralReceiverInRecheck(t *testing.T) {
	const pre = "struct Box[T] { v: T }\n" +
		"function (self: Box[T]) conv[U](f: (T) => U): U { return f(self.v); }\n" +
		"function (self: Box[T]) same(o: T): boolean { return true; }\n" +
		"function (xs: T[]) has(v: T): boolean { return xs.len() > 0; }\n" +
		"function (xs: T[]) mapped[U](f: (T) => U): U[] { let out: U[] = []; for x in xs { out = out.append(f(x)); } return out; }\n"
	for _, tc := range []struct{ name, body string }{
		{"typed element argument", "let xs = [250, 1]; let y: u8 = 1; print(xs.has(y)); print(xs[0] + 10);"},
		{"typed lambda parameter", "let zs = [250, 1]; let ys = zs.mapped((a: u8): u8 => a + 10); print(ys[0]); print(zs[0] + 10);"},
		{"function value", "let ws = [250, 1]; let g = (a: u8): boolean => a > 3; print(ws.mapped(g).len()); print(ws[1] + 255);"},
		{"struct with typed lambda", "let b = Box { v: 250 }; print(b.conv((x: u8): u8 => x + 10)); print(b.v + 10);"},
		{"struct with typed argument", "let c = Box { v: 250 }; let k: u8 = 3; print(c.same(k)); print(c.v + 10);"},
		{"float receiver", "let fs = [2.5, 1.5]; let h: f32 = 0.5; print(fs.has(h)); print(fs[0] / 3.0);"},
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

// A step whose result a later use settles keeps the settled instance when
// monomorph checks the program again (#20328).
func TestCompositeStepPartFollowsTheUseInRecheck(t *testing.T) {
	const pre = "enum Opt[T] { Some(T), None }\n" +
		"function count(o: Opt[u8]): i32 { match (o) { Opt.Some(v) => { return v as i32; }, Opt.None => { return 0; } } }\n" +
		"function (xs: T[]) has(v: T): boolean { return xs.len() > 0; }\n"
	for _, tc := range []struct{ name, body string }{
		{"scalar on a local", "let xs = [1]; let ys = xs.append(2); let z: u8 = ys[0]; print(xs.has(z));"},
		{"enum on a local", "let xs = [Opt.Some(1)]; let ys = xs.append(Opt.Some(2)); print(count(ys[1])); print(xs.has(ys[0]));"},
		{"tuple on a local", "let xs = [(1, 2)]; let ys = xs.append((3, 4)); let z: (u8, u8) = ys[0]; print(z.1);"},
		{"store to the local", "let xs = [Opt.Some(1)]; xs = xs.append(Opt.Some(2)); print(count(xs[0]));"},
		{"array literal", "let ys = [1].append(2); let z: u8 = ys[1]; print(ys.has(z));"},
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

// A struct literal part of an array or a tuple local keeps the type of its use
// in the second check (#20329).
func TestStructLiteralPartFollowsTheUseInRecheck(t *testing.T) {
	const pre = "struct Box[T] { v: T }\n" +
		"function bx(b: Box[u8]): i32 { return b.v as i32; }\n" +
		"function id[T](x: T): T { return x; }\n"
	for _, tc := range []struct{ name, body string }{
		{"array argument", "let xs = [Box { v: 1 }]; print(bx(xs[0]));"},
		{"tuple argument", "let t = (Box { v: 1 }, 2); print(bx(t.0));"},
		{"typed let", "let xs = [Box { v: 1 }]; let y: Box[u8] = xs[0]; print(y.v);"},
		{"generic call", "let xs = [Box { v: 1 }]; print(bx(id(xs[0])));"},
		{"append", "let xs = [Box { v: 1 }]; let ys = xs.append(Box { v: 2 }); print(bx(ys[1]));"},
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
