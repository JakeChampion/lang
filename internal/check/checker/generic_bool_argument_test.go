package checker

import (
	"strings"
	"testing"
)

func TestExplicitBoolArgumentNamesTheBooleanType(t *testing.T) {
	if err := checkSource(t, `function identity[T](x: T): T { return x; }
function main(): i32 {
  let a: boolean = identity[bool](true);
  let b: Option[boolean] = identity[Option[bool]](Some(a));
  return match (b) { Some(v) => 0, None => 1 };
}`); err != nil {
		t.Fatal(err)
	}
}

func TestExplicitBoolArgumentRefusesAnotherType(t *testing.T) {
	err := checkSource(t, `function identity[T](x: T): T { return x; }
function main(): i32 { let a = identity[bool](1); return 0; }`)
	if err == nil || !strings.Contains(err.Error(), "boolean") {
		t.Fatalf("want a type error that names boolean, got %v", err)
	}
}

func TestLocalNamedBoolIndexesBeforeACall(t *testing.T) {
	if err := checkSource(t, `function main(): i32 {
  let bool = 0;
  let fs = [(x: i32): i32 => x + 1];
  return fs[bool](2);
}`); err != nil {
		t.Fatal(err)
	}
}

func TestTupleInCallBracketsIsATypeArgument(t *testing.T) {
	for _, ty := range []string{"(Point, i32)", "(Point, Point)", "(bool, i32)", "(Point, bool)", "(Point, (bool, Point[]))"} {
		src := `struct Point { x: i32 }
function identity[T](x: T): T { return x; }
function pass(v: ` + ty + `): i32 { let w = identity[` + ty + `](v); return 0; }
function main(): i32 { return 0; }`
		if err := checkSource(t, src); err != nil {
			t.Errorf("%s: %v", ty, err)
		}
	}
}

func TestTupleTypeArgumentRefusesAnotherType(t *testing.T) {
	err := checkSource(t, `struct Point { x: i32 }
function identity[T](x: T): T { return x; }
function main(): i32 { let a = identity[(Point, Point)]((Point { x: 1 }, 2)); return 0; }`)
	if err == nil || !strings.Contains(err.Error(), "(Point, Point)") {
		t.Fatalf("want a type error that names (Point, Point), got %v", err)
	}
}

func TestTupleOfValuesIndexesBeforeACall(t *testing.T) {
	if err := checkSource(t, `function main(): i32 {
  let a = 0;
  let b = 1;
  let fs = [(x: i32): i32 => x + 1];
  return fs[(a, b).0](2);
}`); err != nil {
		t.Fatal(err)
	}
}
