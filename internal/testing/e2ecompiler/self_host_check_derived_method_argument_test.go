package e2ecompiler

import "testing"

// The receiver of a derived method and its argument have one type (#22342).
func TestSelfHostCheckDerivedMethodArgumentAgreesWithGo(t *testing.T) {
	before := "import \"core/cmp\";\n@derive(cmp.Eq)\nstruct Box[T] {\n  v: T,\n}\n" +
		"@derive(cmp.Eq)\nenum Maybe[T] {\n  Nothing,\n  Just(T),\n}\n" +
		"function main(): i32 {\n  let q: i64 = 7;\n  let u: u8 = 7;\n  let f: f32 = 0.5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = Box { v: 2 }; let b = Box { v: 3 }; let r = a.eq(b); let w = a.v + 5000000000;",
		"let a = Box { v: 2 }; let b = Box { v: 3 }; let r = a.eq(b); let w = b.v + 5000000000;",
		"let a = Box { v: 2 }; let b = Box { v: 300 }; let r = a.eq(b); let w = a.v + u;",
		"let a = Box { v: 2 }; let r = a.eq(Box { v: q }); let w: i32 = a.v;",
		"let a = Box { v: 2 }; let r = a.eq(Box { v: 5000000000 });",
		"let a = Box { v: q }; let r = a.eq(Box { v: 2 });",
		"let a = Box { v: u }; let r = a.eq(Box { v: 300 });",
		"let a = Box { v: \"x\" }; let r = a.eq(Box { v: 2 });",
		"let a = Box { v: q }; let r = a.eq(Box { v: f });",
		"let r = Box { v: 2 }.eq(Box { v: q });",
		"let a = Just(2); let r = a.eq(Just(q)); let w: i32 = a.eq(Nothing);",
		"let a = Just(2); let b = Just(3); let r = a.eq(b);",
	})
}

// A generic call of a struct literal takes the type of an open local beside it
// (#22346).
func TestSelfHostCheckStructCallBesideOpenLocalAgreesWithGo(t *testing.T) {
	before := "import \"core/cmp\";\n@derive(cmp.Eq)\nstruct Box[T] {\n  v: T,\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function same[T: cmp.Eq](a: Box[T], b: Box[T]): bool {\n  return a == b;\n}\n" +
		"function main(): i32 {\n  let q: i64 = 7;\n  let u: u8 = 7;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = Box { v: 2 }; let r = a == ident(Box { v: 3 }); let w = a.v + 5000000000;",
		"let a = Box { v: 2 }; let r = a == ident(Box { v: 300 }); let w = a.v + u;",
		"let a = Box { v: 2 }; let r = ident(Box { v: 300 }) == a; let w = a.v + u;",
		"let a = Box { v: 2 }; let r = same(a, ident(Box { v: 3 })); let w = a.v + q;",
		"let a = Box { v: 2 }; let r = same(ident(Box { v: 300 }), a); let w = a.v + u;",
		"let a = Box { v: 2 }; let r = a.eq(ident(Box { v: 300 })); let w = a.v + u;",
		"let a = Box { v: 2 }; let r = a == ident(Box { v: q }); let w: i32 = a.v;",
		"let a = Box { v: 2 }; let r = a == ident(Box { v: 3 }); let w: i32 = a.v;",
	})
}

// A derived method on a receiver with an open type parameter gets E040, as a
// written method does. The body of the derived method of a recursive type gets
// no diagnostic (#22342).
func TestSelfHostCheckDerivedMethodOnOpenReceiverAgreesWithGo(t *testing.T) {
	before := "import \"core/cmp\";\n@derive(cmp.Eq, cmp.Debug, cmp.Ord)\nenum Tree[T] {\n  Node(Tree[T], T),\n  Leaf,\n}\n" +
		"function main(): i32 {\n  let q: i64 = 7;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let r = Leaf.to_debug();",
		"let a = Leaf; let r = a.to_debug();",
		"let a = Leaf; let r = a.eq(Leaf);",
		"let a = Leaf; let r = a.cmp(Leaf);",
		"let a: Tree[i32] = Leaf; let r = a.to_debug();",
		"let a = Node(Leaf, q); let r = a.to_debug();",
		"let a = Leaf; let r = a.eq(Node(Leaf, q));",
	})
}
