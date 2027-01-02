package e2ecompiler

import "testing"

const callTypeArgDecls = `struct Foo { n: i32 }
struct Box[T] { v: T }
enum Opt2[T] { N, S(T) }
trait Show { function show(self: Self): string; }
trait Mk { function mk(u: i32): i32; }
impl Mk for Foo { function mk(u: i32): i32 { u } }
function idd[T](x: T): T { x }
function two[A, B](a: A, b: B): A { a }
function rep[const N: i32](x: i32): i32 { x * N }
function repeat[const N: i32, T](x: T): T { x }
function plain(x: i32): i32 { x }
function (f: Foo) conv[U](u: U): U { u }
function (f: Foo) one(u: i32): i32 { u }
function main(): i32 {
  let g = (x: i32) => x;
  let k = 2;
  `

// A type argument that a call writes is examined as the type of a let is.
func TestSelfHostCheckCallTypeArgumentAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, callTypeArgDecls, "\n  0\n}\n", []string{
		"let a = idd[i64](3);",
		"let a = idd[(Missing, i32)]((1, 2));",
		"let a = idd[Missing[]]([]);",
		"let a = idd[int[]]([]);",
		"let a = idd[Show[]]([]);",
		"let a = idd[((Missing) => i32)[]]([]);",
		"let a = two[i32, Missing[]](1, []);",
		"let a = two[i32, Foo](1, Foo { n: 1 });",
		"let a = (y: i32) => idd[Missing[]]([]);",
		"let a = idd[Foo[i32]](3);",
		"let a = idd[Opt2[i32, i32]](N);",
		"let a = idd[Box[string]](Box { v: 3 });",
		"let a = Foo { n: 1 }.conv[(Missing, i32)]((1, 2));",
		"let a = Foo { n: 1 }.conv[Foo[i32]](3);",
		"let a = rep[3](4);",
		"let a = rep[k](4);",
		"let a = repeat[k, i32](4);",
		"let a = repeat[Missing, i32](4);",
		"let a = repeat[2, Missing[]]([]);",
	})
}

// The value of a cell takes the written type argument, or the element of the
// declared type.
func TestSelfHostCheckCellNewTypeArgumentAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, callTypeArgDecls, "\n  0\n}\n", []string{
		"let a = cell_new[Box[string]](Box { v: 3 });",
		"let a: Cell[Box[string]] = cell_new(Box { v: 3 });",
		"let a = cell_new[Box[string][]]([Box { v: 3 }]);",
		"let a = cell_new[Box[Box[string]]](Box { v: Box { v: 3 } });",
		"let a = cell_new[Opt2[string]](S(3));",
		"let a = cell_new[Box[i64]](Box { v: 3 });",
		"let a = cell_new[(Missing, i32)]((1, 2));",
		"let a = cell_new[Foo[i32]](3);",
	})
}

// A callee with no type parameter takes no type argument.
func TestSelfHostCheckTypeArgumentOfPlainCalleeAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, callTypeArgDecls, "\n  0\n}\n", []string{
		"let a = plain[i32](3);",
		"let a = plain[i32, i32](3);",
		"let a = g[i32](3);",
		"let a = Foo { n: 1 }.one[i32](3);",
		"let a = Foo.mk[i32](3);",
		"let a = [1].append[i32](3);",
		"let a = \"a\".len[i32]();",
		"let a = cell_new(3).get[i32]();",
		"let a = Some[i32](3);",
		"let a = S[i32](3);",
		"let a = Opt2.S[i32](3);",
		"let a = S[i32, i32](3);",
		"print[string](\"a\");",
		"let a = missing[i32](3);",
	})
}

// A generic call in a return or an assignment takes its type arguments from
// the place.
func TestSelfHostCheckGenericCallAtAPlaceAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, "function id[T](x: T): T { x }\n", "\nfunction main(): i32 { 0 }\n", []string{
		"function r(n: i32): i64[] { return id([n]); }",
		"function r(n: i32): i64[] { id([n]) }",
		"function r(n: i32): i64[] { id(id([n])) }",
		"function r(n: i32): i64[] { let a: i64[] = []; a = id([n]); a }",
		"function r(n: i32): string[] { return id([n]); }",
		"function r(n: i32[]): i64[] { return id(n); }",
		"function r(n: i32[]): i64[] { let a: i64[] = []; a = id(n); a }",
	})
}
