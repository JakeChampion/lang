package checker

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/diag"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func errCodes(err error) string {
	es, _ := err.(diag.Errors)
	var codes []string
	for _, e := range es {
		if ce, ok := e.(*Error); ok {
			codes = append(codes, ce.ErrCode)
		}
	}
	return strings.Join(codes, ",")
}

func TestLiteralLocalTakesOneType(t *testing.T) {
	cases := []struct {
		name string
		body string
		code string
	}{
		{"widens to i64", "let x = 5; let y: i64 = x;", ""},
		{"narrows to u8", "let x = 5; let y: u8 = x;", ""},
		{"shift count", "let x = 5; let z: u64 = 1 as u64 << x;", ""},
		{"operand of a wider op", "let x = 5; let y: i64 = x + (1 as i64);", ""},
		{"assigned a typed value", "let x = 0; let n: i64 = 7i64; x = n; let y: i64 = x;", ""},
		{"through another literal local", "let x = 5; let y = x + 1; let z: u64 = y;", ""},
		{"range loop variable", "for i in 0..64 { let b: i64 = (1 as u64 << i) as i64; }", ""},
		{"cast does not decide", "let x = 5; let f: f64 = x as f64; let y: i64 = x;", ""},
		{"no use fixes a width", "let x = 5; let y = x * 2; return y;", ""},
		{"interpolated before the wider use", "let x = 2000000000; let y = x + x; let s = f\"{y}\"; let z: i64 = x; let w: i64 = y;", ""},
		{"interpolated after the wider use", "let x = 2000000000; let y = x + x; let z: i64 = x; let s = f\"{y}\"; let w: i64 = y;", ""},
		{"method call before the wider use", "let x = 5; let s = x.to_string(); let z: i64 = x;", ""},
		{"print of a match value before the narrower use", "let k = 1; let x = 6; print(match (k) { 1 => x, _ => 7 }); let z: u8 = x;", ""},
		{"print of an if value before the narrower use", "let k = 1; let x = 6; print(if (k == 1) { x } else { 7 }); let z: u8 = x;", ""},
		{"method call on a match value before the narrower use", "let k = 1; let x = 6; let s = match (k) { 1 => x, _ => x }.to_string(); let z: u8 = x;", ""},
		{"compared with a settled local", "let hi = 255; let i = 250; let b: u8 = i; if (i != hi) {} let c: u8 = hi;", ""},
		{"equal with a settled local on the left", "let hi = 255; let i = 250; let b: u8 = i; if (hi == i) {} let c: u8 = hi;", ""},
		{"ordered with a settled local", "let hi = 255; let i = 250; let b: u8 = i; if (hi < i) {} let c: u8 = hi;", ""},
		{"compared before either settles", "let hi = 255; let i = 250; if (i != hi) {} let b: u8 = i; let c: u8 = hi;", ""},
		{"arithmetic with a settled local", "let hi = 255; let i = 250; let b: u8 = i; let d = hi - i; let e: u8 = d; let c: u8 = hi;", ""},
		{"assigned a settled local", "let hi = 255; let i = 250; let b: u8 = i; hi = i; let c: u8 = hi;", ""},
		{"compared local takes the other's width", "let hi = 255; let i = 250; let b: u8 = i; if (i != hi) {} let c: i32 = hi;", ""},
		{"compared local out of range", "let hi = 300; let i = 250; let b: u8 = i; if (i != hi) {}", "E047"},

		{"two widths", "let x = 5; let a: i32 = x; let b: i64 = x;", ""},
		{"two widths through a second local", "let x = 5; let y = x; let a: i64 = x; let b: i32 = y;", "E003"},
		{"float is not an integer width", "let x = 5; let f: f64 = x;", "E003"},
		{"element of a literal array", "let a = 1; let xs = [a, 2]; let ys: i64[] = xs; let u: i64 = a;", ""},
		{"two widths through a literal array", "let a = 1; let xs = [a, 2]; let ys: i64[] = xs; let u: u8 = a;", "E003"},
		{"two widths through an append result", "let a = 1; let xs = [a, 2]; let ys = xs.append(3); let zs: i64[] = ys; let u: u8 = a;", "E003"},
		{"two widths through a with result", "let a = 1; let xs = [a, 2]; let ys = xs.with(1, 3); let zs: i64[] = ys; let u: u8 = a;", "E003"},
		{"two widths through an assigned append", "let a = 1; let xs = [a, 2]; let ys = [3]; ys = xs.append(4); let zs: i64[] = ys; let u: u8 = a;", "E003"},
		{"two widths through an operand in a literal array", "let a = 1; let xs = [a + 1, 2]; let ys: i64[] = xs; let u: u8 = a;", "E003"},
		{"two widths through an append argument", "let b = 1; let zs = [1, 2]; let ws = zs.append(b); let ys: i64[] = ws; let v: u8 = b;", "E003"},
		{"two widths through a with argument", "let b = 1; let zs = [1, 2]; let ws = zs.with(0, b); let ys: i64[] = ws; let v: u8 = b;", "E003"},
		{"two widths through an assigned append argument", "let b = 1; let zs = [1, 2]; zs = zs.append(b); let ys: i64[] = zs; let v: u8 = b;", "E003"},
		{"two widths through an operand in an append argument", "let b = 1; let zs = [1, 2]; let ws = zs.append(b + 1); let ys: i64[] = ws; let v: u8 = b;", "E003"},
		{"append argument takes the width of the array", "let b = 1; let zs = [1, 2]; let ws = zs.append(b); let ys: i64[] = ws; let v: i64 = b;", ""},
		{"two widths through an append on an array literal", "let b = 1; let zs = [1, 2].append(b); let ys: i64[] = zs; let v: u8 = b;", "E003"},
		{"two widths through a with on an array literal", "let b = 1; let zs = [1, 2].with(0, b); let ys: i64[] = zs; let v: u8 = b;", "E003"},
		{"two widths through an element of an appended array literal", "let b = 1; let zs = [b, 2].append(3).append(4); let ys: i64[] = zs; let v: u8 = b;", "E003"},
		{"append on an array literal takes the width of its use", "let zs = [1, 2].append(3); let ys: i64[] = zs;", ""},
		{"two widths through an append in a typed destination", "let b = 1; let zs: i64[] = [1, 2].append(b); let v: u8 = b;", "E003"},
		{"two widths through an element of an append in a typed destination", "let b = 1; let zs: i64[] = [b, 2].with(1, 3); let v: u8 = b;", "E003"},
		{"append in a typed destination gives its argument the width", "let b = 1; let zs: i64[] = [1, 2].append(b); let v: i64 = b;", ""},
		{"append on an array literal takes the width of a typed argument", "let x: i64 = 7i64; let zs = [1, 2].append(x); let ys: i64[] = zs;", ""},
		{"append result gives the array its width", "let xs = [1, 2]; let ys = xs.append(3); let zs: i64[] = ys; let ws: i64[] = xs;", ""},
		{"a typed append result gives its literal array local the width", "let zs = [1, 2]; let ws: i64[] = zs.append(4); let n: i32 = zs[0];", "E003"},
		{"a typed chain of appends gives its literal array local the width", "let zs = [1, 2]; let ws: i64[] = zs.append(4).with(0, 5); let n: i32 = zs[0];", "E003"},
		{"a wide literal in an append gives the array literal i64", "let zs = [1, 2].append(5000000000); let n: i32 = zs[0];", "E003"},
		{"a wide literal in a with gives the array literal i64", "let zs = [1, 2].with(0, 5000000000); let n: i64 = zs[1];", ""},
		{"a wide literal in an append gives the literal array local i64", "let zs = [1, 2]; let ws = zs.append(5000000000); let n: i32 = zs[0];", "E003"},
		{"an integer local in an append on a float array literal", "let b = 1; let zs = [1.5, 2.5].append(b);", "E038"},
		{"an append on an empty array literal with no type", "let ys = [].append(2);", "E020"},
		{"an append on an empty array literal in a typed destination", "let ys: i64[] = [].append(2).append(3);", ""},
		{"an integer local in a float array literal", "let b = 1; let zs = [1.5, 2.5, b];", "E034"},
		{"an integer local before a float in an array literal", "let b = 1; let zs = [b, 1.5];", "E034"},
		{"an integer local in an array literal in a float destination", "let b = 1; let zs: f64[] = [1, b];", "E034"},
		{"an integer local in a nested float array literal", "let b = 1; let zs = [[1.5], [b]];", "E034"},
		{"an integer local in a nested array literal in a float destination", "let b = 1; let zs: f64[][] = [[1.5], [b]];", "E034"},
		{"an array literal of integer locals in a float destination", "let b = 1; let zs: f64[] = [b, b + 1];", "E003"},
		{"a nested array literal of integer locals in a float destination", "let b = 1; let zs: f64[][] = [[b]];", "E003"},
		{"an integer local before a literal in a float destination", "let b = 1; let zs: f64[] = [b, 1];", "E003,E034"},
		{"an integer literal in an append on a float array literal", "let zs = [1.5, 2.5].append(1); let ws = [1.5, 2.5].with(0, 1 + 2);", ""},
		{"an integer literal in an append on a float array local", "let ys = [1.5, 2.5]; let xs = ys.append(1); let q: f32[] = ys;", ""},
		{"a float destination of an append on an array literal", "let zs: f32[] = [1.5, 2.5].append(3); let ws: f64[] = [1, 2].append(1.5);", ""},
		{"a float argument of an append on a float array literal", "let x: f32 = 2.5f32; let zs = [1.5, 2].append(x); let ws: f32[] = zs;", ""},
		{"a float literal in an append on an integer array literal", "let zs = [1, 2].append(1.5);", "E038"},
		{"a method on an empty array literal", "let n = [].len();", "E020"},
		{"a method after an append on an empty array literal", "let n = [].append(2).len();", "E020"},
		{"an empty array literal in a tuple", "let p = (1, []);", "E020"},
		{"an empty array literal in an array literal", "let p = [[]];", "E020"},
		{"an empty array literal in a nested tuple", "let p = (1, ([], 2));", "E020"},
		{"an empty array literal in a tuple destructure", "let (a, b) = (1, []); let x: i32[] = b;", "E020"},
		{"an empty array literal in a nested tuple destructure", "let (a, (b, c)) = (1, ([], 2));", "E020"},
		{"a tuple destructure of a typed array", "let (a, b) = (1, [[], [2]]); let r: (i32, i32[]) = (1, []); let (c, d) = r;", ""},
		{"an empty array literal beside a typed array", "let p = [[], [1]]; let q = ([1], 2); let r: (i32, i32[]) = (1, []);", ""},
		{"an empty array column that a later row fills", "let p = [([], []), ([1], []), ([], [2])]; let q = [[[]], [[1]]];", ""},
		{"an empty array literal beside an element with an error", "let p = [[], missing()]; let q = [([], 0), (missing(), 1)]; let r = [Some([]), missing()][0];", "E001,E001,E001"},
		{"an empty array literal in a tuple with an error", "let p = ([], missing()); let (a, b) = ([], missing());", "E001,E020,E001,E020"},
		{"an empty array column that no row fills", "let p = [([], [1]), ([], [2])];", "E020"},
		{"an element of another shape adds no E020", "let p = [([], 0), ([1], 1, 2)]; let q = [([], 0), (1, 2)];", "E034,E034"},
		{"an empty array literal in each branch", "let p = if args().len() > 0 { [] } else { [] };", "E020"},
		{"an empty array literal as a lambda result", "let p = () => [];", "E020"},
		{"a dropped empty array literal", "[];", "E020"},
		{"an empty array literal in each match arm", "let p = match args().len() > 0 { true => [], false => [] };", "E020"},
		{"an empty array literal as a match subject part", "match Some([]) { Some(_) => {}, None => {} }", "E020"},
		{"a dropped append on an empty array literal", "[].append(1);", "E055"},
		{"an element of an empty array literal", "let x: i32 = [][0];", "E020"},
		{"a tuple part beside an empty array literal", "let n = ([], 1).1;", "E020"},
		{"a tuple part that is an empty array literal in a typed destination", "let p: i32[] = ([], 1).0;", ""},
		{"value fixed by the literal", "let x = 300; let b: u8 = x;", "E047"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 {\n"+c.body+"\nreturn 0;\n}\n")
			if c.code == "" {
				if err != nil {
					t.Fatalf("rejected, want accepted: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("accepted, want %s", c.code)
			}
			if got := errCodes(err); got != c.code {
				t.Fatalf("got %s (%v), want %s", got, err, c.code)
			}
		})
	}
}

// A typed parameter gives an append on an array literal its element type, and
// the literal local in the argument has that type.
func TestLiteralLocalInAnAppendArgumentOfACall(t *testing.T) {
	const head = "function s64(xs: i64[]): i64 { return xs[0]; }\nfunction main(): i32 {\n"
	err := checkSource(t, head+"let b = 1; s64([1, 2].append(b)); let v: u8 = b;\nreturn 0;\n}\n")
	if err == nil || !strings.Contains(err.Error(), `variable "v": expected u8, got i64`) {
		t.Fatalf("got %v, want E003 for v", err)
	}
	if err := checkSource(t, head+"let x: i64 = 7i64; s64([1, 2].append(x));\nreturn 0;\n}\n"); err != nil {
		t.Fatal(err)
	}
}

// A typed parameter gives an append on a literal array local its element
// type, and the local takes that type.
func TestLiteralArrayLocalInAnAppendArgumentOfACall(t *testing.T) {
	const head = "function s64(xs: i64[]): i64 { return xs[0]; }\nfunction main(): i32 {\n"
	if err := checkSource(t, head+"let zs = [1, 2]; let m: i64 = s64(zs.append(4));\nreturn 0;\n}\n"); err != nil {
		t.Fatal(err)
	}
	err := checkSource(t, head+"let zs = [1, 2]; s64(zs.append(4).append(5)); let n: i32 = zs[0];\nreturn 0;\n}\n")
	if err == nil || !strings.Contains(err.Error(), `variable "n": expected i32, got i64`) {
		t.Fatalf("got %v, want E003 for n", err)
	}
}

// An append on an empty array literal with no type is one E020, with no
// diagnostic for the call.
func TestAppendOnAnEmptyArrayLiteralIsOneDiagnostic(t *testing.T) {
	err := checkSource(t, "function main(): i32 {\nlet ys = [].append(2);\nreturn 0;\n}\n")
	if err == nil || strings.Contains(err.Error(), "E043") || strings.Contains(err.Error(), "E038") {
		t.Fatalf("got %v, want E020 only", err)
	}
}

// A typed value of an array literal settles each integer literal in it,
// before or after the value. The literal must fit that type (#20603). A value
// `if` or `match` of literals is a literal (#20634). A typed destination
// settles the literals, and the typed values and the parts of a tuple literal
// widen to it.
func TestArrayLiteralTypedValueSettlesAWideIntegerLiteral(t *testing.T) {
	const head = "function main(): i32 {\nlet i: i32 = 1; let u: u32 = 2; let w: u64 = 3;\n"
	cases := []struct {
		name string
		body string
		want string
	}{
		{"an i32 value before the literal", "let ms = [i, 5000000000];", "literal 5000000000 does not fit in i32"},
		{"an i32 value after the literal", "let ms = [5000000000, i];", "literal 5000000000 does not fit in i32"},
		{"a u64 value after the literal", "let ms = [5000000000, w]; let k: u64 = ms[0];", ""},
		{"a u64 payload after the literal", "let ms = [Some(5000000000), Some(w)]; let k: Option[u64] = ms[0];", ""},
		{"a u32 payload after the literal", "let ms = [Some(5000000000), Some(u)];", "literal 5000000000 does not fit in u32"},
		{"a u32 payload before the literal", "let ms = [Some(u), Some(5000000000)];", "literal 5000000000 does not fit in u32"},
		{"an i32 tuple part after the literal", "let ms = [(5000000000, 1), (i, 2)];", "literal 5000000000 does not fit in i32"},
		{"an i32 tuple part before the literal", "let ms = [(i, 1), (5000000000, 2)];", "literal 5000000000 does not fit in i32"},
		{"an inner i32 value after the literal", "let ms = [[5000000000], [i]];", "literal 5000000000 does not fit in i32"},
		{"an inner i32 value before the literal", "let ms = [[i], [5000000000]];", "literal 5000000000 does not fit in i32"},
		{"three levels", "let ms = [[[i]], [[5000000000]]];", "literal 5000000000 does not fit in i32"},
		{"a literal before the literal", "let ms = [1, 5000000000, i];", "literal 5000000000 does not fit in i32"},
		{"a literal that fits between them", "let ms = [i, 1, 5000000000];", "literal 5000000000 does not fit in i32"},
		{"a negative literal after a u32 value", "let ms = [u, -5000000000];", "literal -5000000000 does not fit in u32: unsigned types have no negative values"},
		{"a negative literal before a u32 value", "let ms = [-5000000000, u];", "literal -5000000000 does not fit in u32: unsigned types have no negative values"},
		{"a u64 value keeps its type", "let ms = [w, 5000000000]; let k: u64 = ms[1];", ""},
		{"a literal that fits in u32 keeps u32", "let ms = [u, 4000000000]; let k: u32 = ms[1];", ""},
		{"a literal that fits keeps i32", "let ms = [i, 5]; let k: i32 = ms[1];", ""},
		{"literals alone take i64", "let ms = [1, 5000000000]; let k: i64 = ms[0];", ""},
		{"inner literals alone take i64", "let ms = [[1], [5000000000]]; let k: i64 = ms[0][0];", ""},
		{"a typed destination before the literal", "let ms: i64[] = [i, 5000000000];", ""},
		{"a typed destination after the literal", "let ms: i64[] = [5000000000, i];", ""},
		{"an assigned typed destination", "let ms: i64[] = []; ms = [5000000000, i];", ""},
		{"a nested typed destination", "let ms: i64[][] = [[5000000000], [i]];", ""},
		{"the destination element type is i64", "let ms: i64[] = [i, 5000000000]; let k: i32 = ms[0];", "expected i32, got i64"},
		{"the nested destination element type is i64", "let ms: i64[][] = [[i], [5000000000]]; let k: i32 = ms[0][0];", "expected i32, got i64"},
		{"a destination tuple part before the literal", "let ms: (i64, i32)[] = [(i, 1), (5000000000, 2)];", ""},
		{"a destination tuple part after the literal", "let ms: (i64, i32)[] = [(5000000000, 2), (i, 1)];", ""},
		{"a nested destination tuple part", "let ms: (i64, i32)[][] = [[(i, 1)], [(5000000000, 2)]];", ""},
		{"the destination tuple part is i64", "let ms: (i64, i32)[] = [(i, 1), (5000000000, 2)]; let k: i32 = ms[0].0;", "expected i32, got i64"},
		{"a typed tuple value keeps its type", "let t: (i32, i32) = (i, 2); let ms: (i64, i32)[] = [(5, 1), t];", "expected (i64, i32)[], got (i32, i32)[]"},
		{"a typed value after a value if of literals", "let b: u8 = 2; let ms = [if (i > 0) { 300 } else { 1 }, b];", "literal 300 does not fit in u8"},
		{"a typed value before a value if of literals", "let b: u8 = 2; let ms = [b, if (i > 0) { 300 } else { 1 }];", "literal 300 does not fit in u8"},
		{"a typed value before a value match of literals", "let b: u8 = 2; let ms = [b, match (i) { 0 => 300, _ => 1 }];", "literal 300 does not fit in u8"},
		{"a value if of literals takes the typed value", "let b: u8 = 2; let ms = [b, if (i > 0) { 3 } else { 1 }]; let k: u8 = ms[1];", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkSource(t, head+c.body+"\nreturn 0;\n}\n")
			if c.want == "" {
				if err != nil {
					t.Fatalf("rejected, want accepted: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
		})
	}
}

// A bad element after a typed value that settled the literals before it has
// the only diagnostic. The array adds no E003 at its destination (#20592).
func TestBadElementAfterASettledLiteralHasTheOnlyDiagnostic(t *testing.T) {
	for _, body := range []string{
		"let a: f64[] = [5, x, s];",
		"let a: u8[] = [5, x, s];",
	} {
		err := checkSource(t, "function f(x: i32, s: string): () { "+body+" }\nfunction main(): i32 { return 0; }\n")
		if err == nil || !strings.Contains(err.Error(), "array element: expected i32, got string") || strings.Contains(err.Error(), `variable "a"`) {
			t.Errorf("%s: want only the E034 of the element, got: %v", body, err)
		}
	}
}

// The diagnostics of an array literal with a typed destination, typed values,
// literals and a bad element (#20624). A typed element settles the literals
// beside it. Without one, the destination settles them. An integer literal
// local first in a float destination keeps an integer type.
func TestArrayDestinationWithABadElement(t *testing.T) {
	cases := []struct {
		body string
		want []string
		not  []string
	}{
		{"let a: f64[][] = [[5], xs, s];", []string{"array element: expected i32[], got string"}, []string{`variable "a"`, "expected f64[]"}},
		{"let a: f64[][] = [[5], xs];", []string{`variable "a": expected f64[][], got i32[][]`}, []string{"array element"}},
		{"let a: f64[] = [5, s];", []string{"array element: expected f64, got string"}, []string{"expected i32"}},
		{"let a: u64[] = [5, 6, s];", []string{"array element: expected u64, got string"}, []string{"expected i32"}},
		{"let a: (f64, i32)[] = [(5, x), s];", []string{"array element: expected (f64, i32), got string"}, nil},
		{"let h = 1; let a: f64[] = [h, 2.5, s];", []string{"array element: expected i32, got f64", "array element: expected i32, got string"}, []string{`variable "a"`, "expected f64"}},
		{"let h = 1; let a: f64[] = [2.5, h, s];", []string{"array element: expected f64, got i32", "array element: expected f64, got string"}, []string{`variable "a"`}},
		{"let d = 1; let a: u64[] = [d, x, s];", []string{"array element: expected i32, got string"}, []string{`variable "a"`}},
		{"let d = 1; let z: i32 = d; let a: u64[] = [d, x, s];", []string{`variable "a": expected u64[], got i32[]`, "array element: expected i32, got string"}, nil},
		{"let d = 1; let a: u64[] = [d, x, s]; let z: i64 = d;", []string{"array element: expected i32, got string"}, []string{`variable "a"`, `variable "z"`, "already inferred"}},
		{"let d = 1; let a: i64[] = [d, x, s]; let w: string = d;", []string{"array element: expected i32, got string", `variable "w": expected string, got i32`}, nil},
		{"let d = 1; let a: u64[] = [d, s, x]; let w: string = d;", []string{"array element: expected u64, got string", `variable "w": expected string, got i32`}, []string{`variable "a"`}},
		{"let y: i64 = 2; let a: i32[] = [x, y, s];", []string{`variable "a": expected i32[], got i64[]`, "array element: expected i64, got string"}, nil},
		{"let h = 1; let a: f64[] = [h, x];", []string{`variable "a": expected f64[], got i32[]`}, []string{"array element"}},
		{"let h = 1; let a: f64[] = [x, h];", []string{`variable "a": expected f64[], got i32[]`}, []string{"array element"}},
	}
	for _, c := range cases {
		err := checkSource(t, "function f(x: i32, xs: i32[], s: string): () { "+c.body+" }\nfunction main(): i32 { return 0; }\n")
		if err == nil {
			t.Errorf("%s: accepted", c.body)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: want %q, got: %v", c.body, w, err)
			}
		}
		for _, n := range c.not {
			if strings.Contains(err.Error(), n) {
				t.Errorf("%s: want no %q, got: %v", c.body, n, err)
			}
		}
	}
}

// A typed destination of a nested part of a literal local gives that part
// its type. A tuple literal in an array literal takes a typed destination.
func TestLiteralCompositeTakesTheTypeOfANestedPart(t *testing.T) {
	const head = "function main(): i32 {\nlet i: i32 = 1;\n"
	cases := []struct {
		name string
		body string
		want string
	}{
		{"an element of an inner array", "let a = [[1], [2]]; let k: u8 = a[0][0]; let z: string = a;", "got u8[][]"},
		{"three levels", "let a = [[[1]], [[2]]]; let k: i64 = a[1][0][0]; let z: string = a;", "got i64[][][]"},
		{"a tuple part of an element", "let a = [(1, 2), (3, 4)]; let k: u8 = a[0].1; let z: string = a;", "got (i32, u8)[]"},
		{"an array in a tuple", "let t = (1, [2, 3]); let k: u8 = t.1[0]; let z: string = t;", "got (i32, u8[])"},
		{"a tuple in a tuple", "let t = ((1, 2), 3); let k: u8 = t.0.1; let z: string = t;", "got ((i32, u8), i32)"},
		{"a literal that does not fit", "let a = [[200], [300]]; let k: u8 = a[0][0];", "literal 300 does not fit in u8"},
		{"a flat array", "let a = [1, 2]; let k: u8 = a[0]; let z: string = a;", "got u8[]"},
		{"a tuple destination", "let a: (i32, i64)[] = [(i, i)];", ""},
		{"a nested tuple destination", "let a: (i64, (i32, i64[]))[] = [(i, (i, [i]))];", ""},
		{"a tuple local keeps its type", "let t = (i, i); let a: (i32, i64)[] = [t];", "expected (i32, i64)[], got (i32, i32)[]"},
		{"a narrower tuple destination", "let a: (i32, u8)[] = [(i, i)];", "expected (i32, u8)[], got (i32, i32)[]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkSource(t, head+c.body+"\nreturn 0;\n}\n")
			if c.want == "" {
				if err != nil {
					t.Fatalf("rejected, want accepted: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
		})
	}
}

// The inner literals of a nested array literal take the wider element type.
// An inner array that is not a literal keeps its type.
func TestNestedArrayLiteralsTakeTheWiderElementType(t *testing.T) {
	const head = "function main(): i32 {\nlet i: i32 = 1; let j: i64 = 5000000000; let xs: i32[] = [i];\n"
	cases := []struct {
		name string
		body string
		want string
	}{
		{"two inner literals", "let ns = [[i], [j]]; let k: i64 = ns[0][0];", ""},
		{"a typed destination", "let ms: i64[][] = [[j], [i]];", ""},
		{"three levels", "let ds = [[[i]], [[j, i]], [[i], [j]]]; let k: i64 = ds[0][0][0];", ""},
		{"a wider literal after two narrower ones", "let ns = [[i], [i], [j]];", ""},
		{"an array local before the wider literal", "let ns = [xs, [j]];", "expected i32[], got i64[]"},
		{"an array local after the wider literal", "let ns = [[j], xs];", "expected i64[], got i32[]"},
		{"an array local between two literals", "let ns = [[i], xs, [j]];", "expected i32[], got i64[]"},
		{"an array local in an inner literal", "let ns = [[[i]], [xs], [[j]]];", "expected i32[][], got i64[][]"},
		{"inner literals of another kind", "let ns = [[i], [\"a\"]];", "expected i32[], got string[]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkSource(t, head+c.body+"\nreturn 0;\n}\n")
			if c.want == "" {
				if err != nil {
					t.Fatalf("rejected, want accepted: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "array element: "+c.want) {
				t.Fatalf("got %v, want an array element error with %q", err, c.want)
			}
		})
	}
}

// The local retains its i32 storage and wrapping arithmetic. The later i64
// use converts the stored result instead of changing its storage width.
func TestLiteralLocalUseWidensWithoutChangingStorage(t *testing.T) {
	err := checkSource(t, `function main(): i32 {
    let x = 2147483647;
    x = x + 1;
    let a: i32 = x;
    let b: i64 = x;
    if (b > 0i64) { return 1; }
    if (a < 0) { return 2; }
    return 3;
}
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestLiteralLocalSettlesEveryRead(t *testing.T) {
	prog, err := parser.Parse(`function main(): i32 {
    let t: i64 = 0 as i64;
    for i in 0..64 {
        let bits: i64 = (1 as u64 << i) as i64;
        t = t + bits;
    }
    let k = 1;
    let m = k + 2;
    return m;
}
`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := Check(prog)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]ast.NumberType{
		"i":            {Width: 64, Signed: false},
		"__range_hi_1": {Width: 64, Signed: false},
		"k":            {Width: 32, Signed: true},
		"m":            {Width: 32, Signed: true},
	}
	for v, ty := range info.VarTypes {
		w, ok := want[v.Name]
		if !ok {
			continue
		}
		if !ast.Equal(ty, w) || !ast.Equal(v.Type, w) {
			t.Errorf("%s: VarTypes %s, decl %s, want %s", v.Name, ty, v.Type, w)
		}
		delete(want, v.Name)
	}
	for name := range want {
		t.Errorf("no local %s", name)
	}
	ast.WalkProgram(prog, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.NumberLit:
			if x.Width == 0 && !x.IsFloat {
				t.Errorf("%v: literal %d left unsettled", x.P, x.Value)
			}
		case *ast.Binary:
			if x.IntWidth == 0 && !x.IsFloat {
				t.Errorf("%v: %q left without a width", x.P, x.Op)
			}
		}
		return true
	})
}

// The check of an array literal is linear in its element count. Large tables
// of floats and integers in the stdlib depend on this.
func TestArrayLiteralCheckIsLinear(t *testing.T) {
	if testing.Short() {
		t.Skip("times large array literals")
	}
	program := func(n int, elem string) string {
		var b strings.Builder
		b.WriteString("function main(): i32 {\nlet xs = [")
		for i := 0; i < n; i++ {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(elem)
		}
		b.WriteString("];\nreturn 0;\n}\n")
		return b.String()
	}
	elapsed := func(src string) time.Duration {
		runtime.GC()
		start := time.Now()
		if err := checkSource(t, src); err != nil {
			t.Fatal(err)
		}
		return time.Since(start)
	}
	for _, elem := range []string{"1.5", "7", "[1.5, 2.5]"} {
		// Below about 20000 elements the check data stays in cache, and the
		// ratio of a linear check reaches 8.6.
		smallSrc, largeSrc := program(20000, elem), program(80000, elem)
		// The fastest of five runs of each size, taken in turn, so that a slow
		// spell of a busy machine falls on both sizes.
		var small, large time.Duration
		for run := 0; run < 5; run++ {
			if d := elapsed(smallSrc); run == 0 || d < small {
				small = d
			}
			if d := elapsed(largeSrc); run == 0 || d < large {
				large = d
			}
		}
		if large > 8*small {
			t.Errorf("elements %s: 20000 took %v and 80000 took %v; four times the elements must take less than eight times as long", elem, small, large)
		}
	}
}
