package monomorph

import (
	"strings"
	"testing"
	"time"
)

// A generic function that gives itself a larger type on each call has one
// E106, on the expression that makes the first type over a limit.
func TestPolymorphicRecursionReportsTheExpressionThatMakesTheType(t *testing.T) {
	const head = "function f[T](x: T, n: i32): i32 {\n  if (n == 0) { return 0; }\n"
	const tail = "}\nfunction main(): i32 { return f(1, 3); }\n"
	cases := []struct {
		name string
		body string
		want string
	}{
		{"array argument", "  return f([x], n - 1);\n", "3:12: type nests deeper than 64 levels"},
		{"tuple argument", "  return f((x, x), n - 1);\n", "3:12: type has more than 4096 parts"},
		{"let before the call", "  let y = [x];\n  return f(y, n - 1);\n", "3:11: type nests deeper than 64 levels"},
		{"lambda before the call", "  let k = (v: T) => [v];\n  return f(k(x), n - 1);\n", "3:21: type nests deeper than 64 levels"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := runMonomorph(t, head+c.body+tail)
			if err == nil {
				t.Fatal("accepted; want E106")
			}
			if got := codesOf(err); len(got) != 1 || got[0] != "E106" {
				t.Errorf("want one E106, got %v:\n%s", got, err)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("want %q, got:\n%s", c.want, err)
			}
		})
	}
}

// Two generic functions that call each other have the same diagnostic.
func TestMutualPolymorphicRecursionReportsOneE106(t *testing.T) {
	err := runMonomorph(t, `function g[T](x: T, n: i32): i32 { return f([x], n); }
function f[T](x: T, n: i32): i32 {
  if (n == 0) { return 0; }
  let p = (x, 1);
  return g(p, n - 1);
}
function main(): i32 { return f(1, 3); }
`)
	if got := codesOf(err); len(got) != 1 || got[0] != "E106" {
		t.Fatalf("want one E106, got %v:\n%v", got, err)
	}
	if !strings.Contains(err.Error(), "1:45: type nests deeper than 64 levels") {
		t.Errorf("want the diagnostic on the array literal, got:\n%s", err)
	}
}

// A chain of struct instances keeps its E107.
func TestStructInstanceChainKeepsE107(t *testing.T) {
	err := runMonomorph(t, `struct W[T] { v: T }
function f[T](x: T, n: i32): i32 {
  if (n == 0) { return 0; }
  return f(W[T] { v: x }, n - 1);
}
function main(): i32 { return f(1, 3); }
`)
	if got := codesOf(err); len(got) != 1 || got[0] != "E107" {
		t.Fatalf("want one E107, got %v:\n%v", got, err)
	}
}

// A struct that holds its argument two times is over the size limit before
// it has 64 levels. No expression has an E106, so the function has the E107.
func TestStructInstanceChainOverTheSizeLimitHasE107(t *testing.T) {
	err := runMonomorph(t, `struct P[A, B] { a: A, b: B }
function f[T](x: T, n: i32): i32 {
  if (n == 0) { return 0; }
  return f(P[T, T] { a: x, b: x }, n - 1);
}
function main(): i32 { return f(1, 3); }
`)
	if got := codesOf(err); len(got) != 1 || got[0] != "E107" {
		t.Fatalf("want one E107, got %v:\n%v", got, err)
	}
}

// A recursive call that writes the larger type has an E106 on each place
// that has the type: the written type of the let, the empty array literal,
// and the written type argument.
func TestPolymorphicRecursionThroughAWrittenTypeHasE106(t *testing.T) {
	err := runMonomorph(t, `function f[T](x: T, n: i32): i32 {
  if (n == 0) { return 0; }
  let y: T[] = [];
  return f[T[]](y, n - 1);
}
function main(): i32 { return f(1, 3); }
`)
	if got := codesOf(err); len(got) != 3 || got[0] != "E106" || got[1] != "E106" || got[2] != "E106" {
		t.Fatalf("want three E106, got %v:\n%v", got, err)
	}
	for _, at := range []string{"3:3:", "3:16:", "4:11:"} {
		if !strings.Contains(err.Error(), at+" type nests deeper than 64 levels") {
			t.Errorf("want an E106 at %s got:\n%s", at, err)
		}
	}
}

// The name of a struct instance has no type arguments, but the limits count
// the type arguments of the instance.
func TestWrittenStructTypeInAnInstanceKeepsItsDepth(t *testing.T) {
	err := runMonomorph(t, `struct Box[T] { v: T }
function f[T](x: T, n: i32): i32 {
  if (n == 0) { return 0; }
  let y: Box[Box[T]] = Box[Box[T]] { v: Box[T] { v: x } };
  return f[Box[Box[T]]](y, n - 1);
}
function main(): i32 { return f(1, 3); }
`)
	if got := codesOf(err); len(got) == 0 || got[0] != "E106" {
		t.Fatalf("want E106, got %v:\n%v", got, err)
	}
	if !strings.Contains(err.Error(), "4:3: type nests deeper than 64 levels") {
		t.Errorf("want the diagnostic on the written type of the let, got:\n%s", err)
	}
}

// A method that gives itself a larger receiver has the E106 at the receiver
// of the last instance. The struct instance that the receiver holds has none.
func TestPolymorphicRecursionThroughAReceiverReportsTheReceiver(t *testing.T) {
	err := runMonomorph(t, `struct Box[T] { v: T }
function (b: Box[T]) f(n: i32): i32 {
  if (n == 0) { return 0; }
  return Box { v: b }.f(n - 1);
}
function main(): i32 { return Box[i32] { v: 1 }.f(3); }
`)
	if got := codesOf(err); len(got) != 1 || got[0] != "E106" {
		t.Fatalf("want one E106, got %v:\n%v", got, err)
	}
	if !strings.Contains(err.Error(), "2:11: type nests deeper than 64 levels") {
		t.Errorf("want the diagnostic on the receiver, got:\n%s", err)
	}
}

// A function that calls itself two times with two larger types has too many
// instances to make. The first refused call stops the chain.
func TestBranchingPolymorphicRecursionStops(t *testing.T) {
	start := time.Now()
	err := runMonomorph(t, `struct A[T] { v: T }
struct B[T] { v: T }
function f[T](x: T, n: i32): i32 {
  if (n == 0) { return 0; }
  return f(A[T] { v: x }, n - 1) + f(B[T] { v: x }, n - 1);
}
function main(): i32 { return f(1, 3); }
`)
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
	if got := codesOf(err); len(got) != 1 || got[0] != "E107" {
		t.Fatalf("want one E107, got %v:\n%v", got, err)
	}
}

// Two generic functions that call each other through a struct have the E107.
func TestMutualStructInstanceChainHasE107(t *testing.T) {
	err := runMonomorph(t, `struct P[A, B] { a: A, b: B }
function f[T](x: T, n: i32): i32 {
  if (n == 0) { return 0; }
  return g(P[T, T] { a: x, b: x }, n - 1);
}
function g[T](x: T, n: i32): i32 { return f(x, n); }
function main(): i32 { return g(1, 3); }
`)
	if got := codesOf(err); len(got) != 1 || got[0] != "E107" {
		t.Fatalf("want one E107, got %v:\n%v", got, err)
	}
	if !strings.Contains(err.Error(), `generic function "g" has an instance with a type argument over a type limit`) {
		t.Errorf("want the E107 of g, got:\n%s", err)
	}
}
