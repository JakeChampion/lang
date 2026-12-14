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
