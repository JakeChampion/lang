package checker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/diag"
)

func diagCount(err error) int {
	if err == nil {
		return 0
	}
	if es, ok := err.(diag.Errors); ok {
		return len(es)
	}
	return 1
}

func TestFailedVarInitPoisonsTheBinding(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "undefined initialiser, read once",
			src: `function main(): i32 {
    let b = nosuch();
    return b;
}`,
			want: `cannot find "nosuch" in this scope`,
		},
		{
			name: "read in every shape a value fits",
			src: `struct S { n: i32 }
function take(x: i32): i32 { return x; }
function main(): i32 {
    let b = nosuch();
    let s = S { n: b };
    let t = take(b);
    let u = b as i64;
    print(f"{b}\n");
    if (b) { return 1; }
    while (b) { }
    return b;
}`,
			want: `cannot find "nosuch" in this scope`,
		},
		{
			name: "poison transfers to the bindings that read it",
			src: `function main(): i32 {
    let b = nosuch();
    let c = b + 1;
    let d = c * 2;
    return d;
}`,
			want: `cannot find "nosuch" in this scope`,
		},
		{
			name: "captured by a local function and a lambda",
			src: `function main(): i32 {
    let b = nosuch();
    function inner(): i32 { return b; }
    let f = (x: i32) => x + b;
    return inner();
}`,
			want: `cannot find "nosuch" in this scope`,
		},
		{
			name: "un-annotated empty array",
			src: `function main(): i32 {
    let xs = [];
    return xs.len();
}`,
			want: "empty array literal needs a type annotation",
		},
		{
			name: "un-annotated empty array, passed to a generic call",
			src: `function first[T](xs: T[]): T { return xs[0]; }
function id[T](x: T): T { return x; }
function main(): i32 {
    let xs = [];
    let a = first(xs);
    let b = first(id(xs));
    let c = id(xs[0]);
    let ys = xs;
    let d = first(ys);
    let f = () => id(xs);
    return 0;
}`,
			want: "empty array literal needs a type annotation",
		},
		{
			name: "failed generic call, its local passed to a generic call",
			src: `function first[T](xs: T[]): T { return xs[0]; }
function id[T](x: T): T { return x; }
function main(): i32 {
    let q = id(nosuch);
    let r = first(q);
    return 0;
}`,
			want: `cannot find "nosuch" in this scope`,
		},
		{
			name: "undefined name value, passed to a generic call",
			src: `function id[T](x: T): T { return x; }
function main(): i32 {
    let a1 = nosuch;
    let r = id(a1);
    let s = id(a1.len());
    return 0;
}`,
			want: `cannot find "nosuch" in this scope`,
		},
		{
			name: "array literal whose elements failed to check",
			src: `function main(): i32 {
    let xs = [nosuch(), 1];
    return xs.len();
}`,
			want: `cannot find "nosuch" in this scope`,
		},
		{
			name: "failed arithmetic, then assigned and passed",
			src: `function f(s: string): i32 { return s.len(); }
function main(): i32 {
    let b = 1 + "x";
    let c: string = b;
    return f(b);
}`,
			want: `operator "+" requires matching numeric or string operands, got i32 and string`,
		},
		{
			name: "failed arithmetic, then compared and multiplied",
			src: `function main(): i32 {
    let b = 2 * "x";
    let c: i32 = b * 2;
    if (b > 3) { return c; }
    return b;
}`,
			want: `operator "*" requires an integer type`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkSource(t, tc.src)
			if err == nil {
				t.Fatalf("expected a diagnostic for:\n%s", tc.src)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("want a diagnostic containing %q, got: %v", tc.want, err)
			}
			if n := diagCount(err); n != 1 {
				t.Errorf("want exactly 1 diagnostic, got %d:\n%v", n, err)
			}
		})
	}
}

func TestFailedDestructurePoisonsEveryName(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "tuple pattern, undefined initialiser",
			src: `function main(): i32 {
    let (a, b) = nosuch();
    return a + b;
}`,
			want: `cannot find "nosuch" in this scope`,
		},
		{
			name: "tuple pattern, init is not a tuple",
			src: `function main(): i32 {
    let (a, b) = 5;
    return a + b;
}`,
			want: "tuple destructure needs a tuple expression",
		},
		{
			name: "tuple pattern, arity mismatch",
			src: `function pair(): (i32, i32) { return (1, 2); }
function main(): i32 {
    let (a, b, c) = pair();
    return a + b + c;
}`,
			want: "tuple has 2 elements, but 3 names given",
		},
		{
			name: "struct pattern, undefined initialiser",
			src: `struct S { n: i32 }
function main(): i32 {
    let S { n } = nosuch();
    return n;
}`,
			want: `cannot find "nosuch" in this scope`,
		},
		{
			name: "struct pattern, unknown field",
			src: `struct S { n: i32 }
function mk(): S { return S { n: 1 }; }
function main(): i32 {
    let S { q } = mk();
    return q;
}`,
			want: `struct S has no field "q"`,
		},
		{
			name: "struct pattern names another struct",
			src: `struct S { n: i32 }
struct T { n: i32 }
function mk(): S { return S { n: 1 }; }
function main(): i32 {
    let T { n } = mk();
    return n;
}`,
			want: "struct destructure pattern names T, but the expression is S",
		},
		{
			name: "match pattern, unknown field",
			src: `struct S { n: i32 }
function f(s: S): i32 { return match (s) { S { q, .. } => q }; }
function main(): i32 { return f(S { n: 1 }); }`,
			want: `struct S has no field "q"`,
		},
		{
			name: "match pattern, unknown field with a sub-pattern",
			src: `struct S { n: i32 }
function f(s: S): i32 {
    match (s) { S { q: Some(inner), .. } => { return inner; }, _ => {} }
    return 0;
}
function main(): i32 { return f(S { n: 1 }); }`,
			want: `struct S has no field "q"`,
		},
		{
			name: "match pattern names another struct",
			src: `struct S { n: i32 }
struct T { n: i32 }
function f(s: S): i32 { return match (s) { T { n } => n }; }
function main(): i32 { return f(S { n: 1 }); }`,
			want: "struct pattern names T, but the scrutinee is S",
		},
		{
			name: "match statement pattern names another struct",
			src: `struct S { n: i32 }
struct T { n: i32 }
function f(s: S): i32 {
    match (s) { T { n } => { return n; } }
    return 0;
}
function main(): i32 { return f(S { n: 1 }); }`,
			want: "struct pattern names T, but the scrutinee is S",
		},
		{
			name: "variant pattern on a struct",
			src: `struct S { n: i32 }
function f(s: S): i32 {
    match (s) { Some(n) => { return n; } }
    return 0;
}
function main(): i32 { return f(S { n: 1 }); }`,
			want: "match on struct `S` only accepts struct patterns",
		},
		{
			name: "literal names a variant that the enum does not have",
			src: `enum Shape { Dot, Line { length: i32 } }
function main(): i32 {
    let s = Shape.Nope { n: 2 };
    return 0;
}`,
			want: `enum Shape has no variant "Nope"`,
		},
		{
			name: "literal names a variant that a built-in enum does not have",
			src: `function main(): i32 {
    let s = Option.Nope { n: 2 };
    return 0;
}`,
			want: `enum Option has no variant "Nope"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkSource(t, tc.src)
			if err == nil {
				t.Fatalf("expected a diagnostic for:\n%s", tc.src)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("want a diagnostic containing %q, got: %v", tc.want, err)
			}
			if n := diagCount(err); n != 1 {
				t.Errorf("want exactly 1 diagnostic, got %d:\n%v", n, err)
			}
		})
	}
}

func TestPoisonDoesNotSwallowIndependentErrors(t *testing.T) {
	err := checkSource(t, `function main(): i32 {
    let b = nosuch();
    let d = alsonosuch();
    let e: i32 = "hi";
    return 0;
}`)
	if err == nil {
		t.Fatal("expected diagnostics")
	}
	if n := diagCount(err); n != 3 {
		t.Fatalf("want 3 diagnostics, got %d:\n%v", n, err)
	}
	for _, w := range []string{`"nosuch"`, `"alsonosuch"`, "expected i32, got string"} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("missing %q, got: %v", w, err)
		}
	}
}

func TestPoisonedBindingStillCollidesOnRedeclaration(t *testing.T) {
	err := checkSource(t, `function main(): i32 {
    let b = nosuch();
    let b: i32 = 1;
    return b;
}`)
	if err == nil {
		t.Fatal("expected diagnostics")
	}
	if !strings.Contains(err.Error(), `variable "b" already declared in this scope`) {
		t.Errorf("want E013 for the redeclaration, got: %v", err)
	}
}

// A refused pattern or literal keeps the diagnostics of the code beside it.
func TestRefusedPatternAndLiteralKeepIndependentErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want []string
	}{
		{
			name: "body of an arm that the struct refuses",
			src: `struct S { n: i32 }
struct T { n: i32 }
function f(s: S): i32 { return match (s) { T { n } => n + nosuch }; }
function main(): i32 { return f(S { n: 1 }); }`,
			want: []string{"struct pattern names T, but the scrutinee is S", `cannot find "nosuch" in this scope`},
		},
		{
			name: "guard of an arm that the struct refuses",
			src: `struct S { n: i32 }
struct T { n: i32 }
function f(s: S): i32 { return match (s) { T { n } when nosuch => 1, _ => 2 }; }
function main(): i32 { return f(S { n: 1 }); }`,
			want: []string{"struct pattern names T, but the scrutinee is S", `cannot find "nosuch" in this scope`},
		},
		{
			name: "values of a literal that names no struct",
			src: `function main(): i32 {
    let s = Nope { n: nosuch };
    return 0;
}`,
			want: []string{`cannot find struct "Nope" in this scope`, `cannot find "nosuch" in this scope`},
		},
		{
			name: "values of a literal that names no variant",
			src: `enum Shape { Dot }
function main(): i32 {
    let s = Shape.Nope { n: nosuch };
    return 0;
}`,
			want: []string{`enum Shape has no variant "Nope"`, `cannot find "nosuch" in this scope`},
		},
		{
			name: "literal with a fault has the type of its struct",
			src: `struct Line { n: i32 }
struct Other { m: i32 }
function main(): i32 {
    let s: Other = Line { length: 2 };
    return 0;
}`,
			want: []string{`variable "s": expected Other, got Line`, `struct Line has no field "length"`, `missing field "n" in this Line literal`},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkSource(t, tc.src)
			if err == nil {
				t.Fatalf("expected diagnostics for:\n%s", tc.src)
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("want a diagnostic containing %q, got: %v", want, err)
				}
			}
			if n := diagCount(err); n != len(tc.want) {
				t.Errorf("want %d diagnostics, got %d:\n%v", len(tc.want), n, err)
			}
		})
	}
}

func TestUntypedBindingWithNoErrorKeepsItsE040(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want int
	}{
		{
			name: "payload of an open None",
			body: `    let o = None;
    match (o) { Some(x) => { print(id(x)); }, _ => {} }
    match (o) { Some(x) => { let y = id(x); print(y); }, _ => {} }`,
			want: 2,
		},
		{
			name: "payload of an open None in a nested pattern",
			body: `    let o = Some(None);
    match (o) { Some(Some(x)) => { print(id(x)); }, _ => {} }`,
			want: 1,
		},
		{
			name: "match on that payload",
			body: `    let o = None;
    match (o) { Some(x) => { match (x) { Some(y) => { print(id(y)); }, _ => {} } }, _ => {} }
    let r = match (o) { Some(x) => match (x) { Some(y) => id(y), _ => 0 }, _ => 1 };`,
			want: 2,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "function id[T](x: T): T { return x; }\nfunction main(): i32 {\n" + tc.body + "\n    return 0;\n}"
			err := checkSource(t, src)
			if n := strings.Count(fmt.Sprint(err), "could not infer type parameter T for id"); n != tc.want || diagCount(err) != tc.want {
				t.Errorf("want %d E040 diagnostics and no other, got: %v", tc.want, err)
			}
		})
	}
}

// Each element of a tuple literal is checked, so each unknown name in it has
// its own E001 (#20753).
func TestEachUnknownNameInATupleHasAnError(t *testing.T) {
	for _, tc := range []struct {
		body  string
		codes string
	}{
		{`let q: boolean = (zz, zz);`, "E001,E001"},
		{`let q = (zz, yy);`, "E001,E001"},
		{`let q: (boolean, boolean) = (zz, zz);`, "E001,E001"},
		{`let q = (zz, 1 + true);`, "E001,E009"},
	} {
		err := checkSource(t, `function main(): i32 { `+tc.body+` return 0; }`)
		if got := errCodes(err); got != tc.codes {
			t.Errorf("%s: want %s, got: %v", tc.body, tc.codes, err)
		}
	}
}
