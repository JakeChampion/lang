package monomorph_test

import (
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

// An unannotated local whose generic enum has no type arguments takes them
// from its first use, so the recheck after monomorphisation sees a whole type.
func TestOpenEnumLocalTakesTheTypeOfItsUse(t *testing.T) {
	const decls = "enum Node[T] { Empty, Leaf(T), Branch(Node[T][]) }\n" +
		"struct Holder[T] { size: i32, root: Node[T] }\n"
	for _, tc := range []struct{ name, src string }{
		{"return", "function find[T](n: Node[T]): Node[T] { let e = Empty; return e; }\n" +
			"function main(): i32 { match (find(Leaf(1))) { Empty => { return 0; }, _ => { return 9; } } }\n"},
		{"array method argument", "function swap[T](kids: Node[T][]): Node[T][] { let e = Empty; return kids.with(0, e); }\n" +
			"function main(): i32 { let n: Node[i32] = Leaf(1); return swap([n]).len(); }\n"},
		{"struct spread field", "function cleared[T](h: Holder[T]): Holder[T] { let e = Empty; return Holder { ...h, root: e }; }\n" +
			"function main(): i32 { let e: Node[i32] = Leaf(2); return cleared(Holder { size: 3, root: e }).size; }\n"},
		{"cell of an option", "function fill(c: Cell[Option[i32]]): void { c.set(Some(4)); }\n" +
			"function main(): i32 { let errors = cell_new(None); fill(errors); if let Some(n) = errors.get() { return n; } return 0; }\n"},
		{"argument on the right side of its assignment", "enum List[T] { Nil, Cons(T, List[T]) }\n" +
			"function size[T](l: List[T]): i32 { match (l) { Cons(_, t) => { return 1 + size(t); }, Nil => { return 0; } } }\n" +
			"function main(): i32 { let g = Nil; g = Cons(\"a\", g); return size(g); }\n"},
		{"array of unit variants as an argument in its assignment", "function keep(kids: Node[i32][]): Node[i32][] { return kids; }\n" +
			"function main(): i32 { let kids = [Empty, Empty]; kids = keep(kids); return kids.len(); }\n"},
		{"array literal of a generic enum argument", "function count[T](kids: Node[T][]): i32 { return kids.len(); }\n" +
			"function main(): i32 { let n: Node[i32] = Leaf(1); return count([n, n]); }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := decls + tc.src
			prog, err := parser.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			info, err := checker.Check(prog)
			if err != nil {
				t.Fatalf("check: %v\n%s", err, src)
			}
			if err := monomorph.Run(prog, info); err != nil {
				t.Fatalf("monomorph: %v\n%s", err, src)
			}
		})
	}
}

// A method call on an open local that leaves a type parameter of the local
// open takes its type arguments from the use that gives the local its type
// (#20481).
func TestMethodCallThatLeavesAnOpenLocalOpenTakesItsLaterType(t *testing.T) {
	const decls = "struct Pair[A, B] { a: Option[A], b: B }\n" +
		"enum Two[A, B] { Only(B), Both(A, B) }\n" +
		"function (p: Pair[A, B]) first(d: A): A { return match (p.a) { Some(x) => x, None => d }; }\n" +
		"function (p: Pair[A, B]) second(d: B): B { return p.b; }\n" +
		"function (p: Pair[A, B]) label(s: string): string { return s; }\n" +
		"function (o: Two[A, B]) left(d: A): A { return match (o) { Both(x, _) => x, _ => d }; }\n" +
		"function (o: Two[A, B]) right(d: B): B { return match (o) { Both(_, y) => y, Only(y) => y }; }\n"
	for _, body := range []string{
		`let p = Pair { a: None, b: 2 }; let q: u8 = p.second(0); print(p.first("s")); print(q);`,
		`let p = Pair { a: None, b: 2 }; print(p.second(0)); print(p.first("s")); let q: u8 = p.b; print(q);`,
		`let p = Pair { a: None, b: 2 }; print(p.label("x")); print(p.first("s")); let q: u8 = p.b; print(q);`,
		`let m: u8 = 1; let p = Pair { a: None, b: 2 }; print(p.second(m)); print(p.first("s"));`,
		`let o = Two.Only(2); let q: u8 = o.right(0); print(o.left("s")); print(q);`,
		`let o = Two.Only(2); print(o.right(0)); print(o.left("s")); let q: u8 = o.right(1); print(q);`,
	} {
		prog, err := parser.Parse(decls + "function main(): void { " + body + " }\n")
		if err != nil {
			t.Fatal(err)
		}
		info, err := checker.Check(prog)
		if err != nil {
			t.Fatalf("%s: check: %v", body, err)
		}
		if err := monomorph.Run(prog, info); err != nil {
			t.Errorf("%s: monomorph: %v", body, err)
		}
	}
}
