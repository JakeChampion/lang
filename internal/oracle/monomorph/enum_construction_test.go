package monomorph_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestEnumConstructionContractsAfterMonomorph(t *testing.T) {
	prog, err := parser.Parse(`struct Box[T] { value: T }
enum Wrapped[T] { Full(Box[T]), Empty }
function wrap[T](x: T): Option[T] { return Some(x); }
function empty[T](x: T): Wrapped[T] { return Empty; }
function main(): i32 {
    let a = wrap(1i64);
    let b = wrap("hello");
    let c = empty(2i64);
    let d: Wrapped[string] = Full(Box { value: "hi" });
    return 0;
}`)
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
	reachable := make(map[ast.Expr]bool)
	ast.WalkProgram(prog, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok {
			reachable[e] = true
		}
		return true
	})
	var options []string
	wrapped := 0
	for expr, construction := range info.EnumConstructions {
		if !reachable[expr] {
			t.Fatalf("contract retained a removed generic body: %T", expr)
		}
		decl := info.Enums[construction.Type.Name]
		if decl == nil || len(decl.TypeParams) != len(construction.Type.Args) {
			t.Fatalf("incomplete constructor type: %+v", construction)
		}
		switch {
		case construction.Type.Name == "Option":
			options = append(options, construction.Type.String())
		case strings.HasPrefix(construction.Type.Name, "Wrapped__"):
			wrapped++
		default:
			t.Fatalf("unexpected construction: %+v", construction)
		}
	}
	slices.Sort(options)
	if !slices.Equal(options, []string{"Option[i64]", "Option[string]"}) || wrapped != 2 {
		t.Fatalf("options=%v, cloned enum constructions=%d", options, wrapped)
	}
}

func TestQualifiedVariantOfAClonedEnum(t *testing.T) {
	prog, err := parser.Parse(`enum Tree[T] { Hollow, Leaf(T), Fork(Tree[T], Tree[T]) }
function tree[T](vs: T[], lo: i32, hi: i32): Tree[T] {
    if (hi <= lo) { return Tree.Hollow; }
    if (hi - lo == 1) { return Tree.Leaf(vs[lo]); }
    let mid = lo + (hi - lo) / 2;
    return Fork(tree(vs, lo, mid), tree(vs, mid, hi));
}
function main(): i32 {
    let a = tree([1, 2, 3], 0, 3);
    let b = tree(["x"], 0, 0);
    return 0;
}`)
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
	clones := 0
	for _, construction := range info.EnumConstructions {
		decl := info.Enums[construction.Type.Name]
		if decl != nil && construction.VariantIndex == 0 && strings.HasPrefix(construction.Type.Name, "Tree__") {
			clones++
		}
	}
	if clones != 2 {
		t.Fatalf("Tree.Hollow constructions of a clone = %d, want 2", clones)
	}
}

// A variant pattern that names a cloned enum takes its clone from the
// scrutinee. In the recheck the name of the generic enum names no enum (#20481).
func TestQualifiedVariantPatternOfAClonedEnum(t *testing.T) {
	const decls = "enum Two[A, B] { Nil, Has(Option[A], B) }\n" +
		"function (o: Two[A, B]) right(d: B): B { return match (o) { Two.Has(_, y) => y, Two.Nil => d }; }\n" +
		"function (o: Two[A, B]) left(d: A): A { return match (o) { Two.Has(Some(x), _) => x, _ => d }; }\n"
	for _, body := range []string{
		`let n: u8 = 2; let o: Two[string, u8] = Two.Has(None, n); print(o.right(0));`,
		`let o = Two.Has(Some("s"), 2); print(o.left("t")); print(o.right(0));`,
		`let o = Two.Has(None, 2); print(o.left("s")); let q: u8 = o.right(0); print(q);`,
		`let n: u8 = 2; let o: Two[string, u8] = Two.Has(None, n); print(match (o) { Two.Has(_, y) => y, Two.Nil => 0 });`,
		`let n: u8 = 2; let o: Two[string, u8] = Two.Has(None, n); if let Two.Has(Some(s), _) = o { print(s); }`,
	} {
		prog, _, err := modload.LoadSource(decls + "function main(): void { " + body + " }\n")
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
