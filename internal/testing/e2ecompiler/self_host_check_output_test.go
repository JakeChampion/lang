package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

var fixHelpLine = regexp.MustCompile("(?m)^    help: .*\n")

// TestSelfHostCheckOutputAgreesWithGo compares the full output of the two
// command-line checkers, with positions, messages and the count of each
// diagnostic. The codes driver cannot load an imported module and reports
// each code one time. want is the code that the Go checker must give. An
// empty want means no diagnostic. The Go checker offers no fix, so the help
// line of a fix takes no part. TestSelfHostCodeFixes has the fixes.
func TestSelfHostCheckOutputAgreesWithGo(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	compare := func(body string) string {
		return "import \"core/cmp\";\nfunction main(): i32 {\n" + body + "  return 0;\n}\n"
	}
	ranged := func(body string) string {
		return "import \"core/iter\";\nfunction f(x: i32): i32 { return x; }\nfunction main(): i32 {\n  let a = [1, 2, 3];\n" + body + "  return 0;\n}\n"
	}
	body := func(b string) string {
		return "function sq(x: f64): f64 { return x * x; }\nfunction main(): i32 {\n" + b + "  return 0;\n}\n"
	}
	structs := func(b string) string {
		return "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n" + b + "  return 0;\n}\n"
	}
	cases := []struct{ name, src, want string }{
		{"eq-int-literal-array-float-literal-array", compare("  let a = [1] == [1.5];\n"), "E041"},
		{"eq-float-literal-array-int-literal-array", compare("  let a = [1.5] != [1];\n"), "E041"},
		{"eq-int-literal-payload-float-literal-payload", compare("  let a = [Some(1)] == [Some(1.5)];\n"), "E041"},
		{"eq-int-literal-tuple-part-float-literal-part", compare("  let a = (1, 2) == (1.5, 2);\n"), "E041"},
		{"eq-int-literal-array-local-float-literal-array", compare("  let a = [1];\n  let b = a == [1.5];\n"), "E041"},
		{"eq-int-literal-array-typed-float-part", compare("  let x: f64 = 2.0;\n  let a = [1] == [x];\n"), ""},
		{"eq-joined-float-arrays", compare("  let a = [1.5, 2] == [1, 2.5];\n"), ""},
		{"range-index", ranged("  let b = a[0..2];\n"), "E034"},
		{"range-inclusive-index", ranged("  let b = a[1..=2];\n"), "E034"},
		{"range-argument", ranged("  let b = f(0..2);\n"), "E038"},
		{"range-destination", ranged("  let b: i32 = 0..2;\n"), "E003"},
		{"range-operand", ranged("  let b = (0..2) + 1;\n"), "E009"},
		{"wide-literal-at-u64-destination", "function main(): i32 { let a: u64 = 18446744073709551615; let b: u64 = 18446744073709551616; return 0; }\n", "E047"},
		{"wide-literal-in-a-sum", "function main(): i32 { let a = 18446744073709551616 + 1; return 0; }\n", "E047"},
		{"wide-literal-in-an-array", "function main(): i32 { let a = [18446744073709551616]; return 0; }\n", "E047"},
		{"wide-literal-const", "const C = 18446744073709551616;\nfunction main(): i32 { return 0; }\n", "E047"},
		{"wide-literal-pattern", "function main(): i32 { match (1) { 18446744073709551616 => { return 1; }, _ => { return 0; } } }\n", "E047"},
		{"wide-literal-typed-const", "const X: u64 = 18446744073709551616;\nfunction main(): i32 { return 0; }\n", "E047"},
		{"wide-literal-return-and-argument", "function f(x: u64): u64 { return 18446744073709551616; }\nfunction main(): i32 { let a = f(18446744073709551616); return 0; }\n", "E047"},
		{"wide-literal-then-float-literal", body("  let a = [3000000000, 1.5];\n"), ""},
		{"wide-literal-then-float-literal-local", body("  let y = 1.5;\n  let a = [3000000000, y];\n"), ""},
		{"wide-literal-then-typed-float", body("  let y: f32 = 1.5;\n  let a = [3000000000, y];\n  let c: f32 = a[0];\n"), ""},
		{"wide-literal-and-float-in-nested-arrays", body("  let a = [[3000000000], [1.5]];\n"), ""},
		{"wide-literal-and-float-in-tuple-parts", body("  let a = [(3000000000, 1), (1.5, 2)];\n"), ""},
		{"wide-literal-beside-float-in-a-tuple", body("  let a = (3000000000, 2.5);\n  let b = [(3000000000, 2.5)];\n"), ""},
		{"wide-literal-and-float-follow-first-use", body("  let a = [3000000000, 2.5];\n  let b: f32[] = a;\n"), ""},
		{"wide-literal-and-float-local-in-if-arms", body("  let y = 1.5;\n  let a = if (true) { (3000000000, 1) } else { (y, 2) };\n"), ""},
		{"wide-literal-and-u64-in-if-arms", body("  let z: u64 = 1;\n  let a = if (true) { (3000000000, 1) } else { (z, 2) };\n"), ""},
		{"wide-literal-array-at-later-u64", body("  let a = [3000000000, 1];\n  let b: u64[] = a;\n"), "E003"},
		{"wide-literal-if-arm-at-later-u64", body("  let a = if (true) { (3000000000, 1) } else { (1, 2) };\n  let b: u64 = a.0;\n"), "E003"},
		{"int-literal-then-typed-float", body("  let y: f64 = 1.5;\n  let a = [1, -2, 1 + 2, y];\n"), ""},
		{"int-literal-then-float-call", body("  let a = [1, sq(2.0)];\n"), ""},
		{"int-literal-tuple-local-joins-typed-float", body("  let y: f64 = 1.5;\n  let a = (1, 2);\n  let b = [(y, 3), a];\n"), "E034"},
		{"int-literal-tuple-local-if-joins-typed-float", body("  let y: f64 = 1.5;\n  let a = (1, 2);\n  let b = if (true) { a } else { (y, 3) };\n"), ""},
		{"int-literal-array-local-joins-typed-float", body("  let a = [1, 2];\n  let y: f64 = 1.5;\n  let b = [a, [y]];\n"), "E034"},
		{"int-literal-array-local-joins-float-literal", body("  let a = [1, 2];\n  let b = [[2.5], a];\n"), "E034"},
		{"int-literal-tuple-local-joins-float-literal", body("  let a = (1, 2);\n  let b = [a, (2.5, 3)];\n  let c: (i32, i32) = a;\n"), "E034"},
		{"int-literal-tuple-local-keeps-its-type", body("  let a = (1, 2);\n  let b = [(2.5, 3), a];\n  let c: (f64, i32) = a;\n"), "E003"},
		{"int-literal-tuple-local-with-array-joins-float", body("  let a = (1, [2]);\n  let b = [a, (1, [2.5])];\n"), "E034"},
		{"int-literal-enum-local-joins-float-literal", body("  let a = Some(1);\n  let b = [a, Some(2.5)];\n"), "E034"},
		{"int-literal-enum-local-joins-typed-float", body("  let y: f64 = 1.5;\n  let a = Some(1);\n  let b = [Some(y), a];\n  let c: Option[f64] = a;\n"), "E003"},
		{"int-literal-struct-local-joins-float-literal", "struct Box[T] { v: T }\nfunction main(): i32 {\n  let a = Box { v: 1 };\n  let b = [a, Box { v: 2.5 }];\n  return 0;\n}\n", "E034"},
		{"print-of-an-unbounded-type-parameter", "function show[T](v: T): () { print(v); }\nfunction main(): i32 {\n  show(1);\n  return 0;\n}\n", "E038"},
		{"interpolated-unbounded-type-parameter", "function show[T](v: T): string { return f\"{v}\"; }\nfunction main(): i32 {\n  print(show(1));\n  return 0;\n}\n", "E038"},
		{"bool-payload-beside-float-field", "struct Box[T] { v: T }\nstruct W[T] { b: Box[T], c: T }\nfunction idt[T](v: T): T { return v; }\nfunction mk[T](v: T): Box[T] { return Box { v: v }; }\nfunction wc[T](w: W[T]): T { return w.c; }\nfunction main(): i32 {\n  let t = W { b: idt(Box { v: true }), c: 2.5 };\n  return 0;\n}\n", "E043"},
		{"number-of-an-open-call-field-at-a-bool", "struct Box[T] { v: T }\nstruct W[T] { b: Box[T], c: T }\nfunction idt[T](v: T): T { return v; }\nfunction mk[T](v: T): Box[T] { return Box { v: v }; }\nfunction wc[T](w: W[T]): T { return w.c; }\nfunction main(): i32 {\n  let x = wc(W { b: mk(2), c: 2.5 });\n  let g: bool = x;\n  return 0;\n}\n", "E003"},
		{"int-literal-local-beside-float-field", "struct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let x = 1;\n  let t = Two { a: x, b: 2.5 };\n  return 0;\n}\n", "E043"},
		{"int-literal-local-beside-float-field-of-a-later-width", "struct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let x = 1;\n  let t = Two { a: x, b: 2.5 };\n  let f: f32 = t.b;\n  return 0;\n}\n", "E043"},
		{"int-literal-local-beside-float-field-of-two-later-widths", "struct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let x = 1;\n  let t = Two { a: x, b: 2.5 };\n  let f: f32 = t.b;\n  let g: f64 = t.b;\n  return 0;\n}\n", "E043"},
		{"int-literal-local-beside-float-field-settled-later", "struct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let x = 1;\n  let t = Two { a: x, b: 2.5 };\n  let f: f32 = t.b;\n  let z: u8 = x;\n  return 0;\n}\n", "E043"},
		{"int-literal-local-in-array-if-joins-float-array", body("  let x = 1;\n  let a = if (true) { [x] } else { [2.5] };\n"), "E031"},
		{"float-array-if-joins-int-literal-local-in-array", body("  let x = 1;\n  let a = if (true) { [2.5] } else { [x] };\n"), "E031"},
		{"int-literal-local-sum-in-array-if-joins-float-array", body("  let x = 1;\n  let a = if (true) { [x + 1] } else { [2.5] };\n"), "E031"},
		{"int-literal-local-beside-literal-in-array-if", body("  let x = 1;\n  let a = if (true) { [1, x] } else { [2.5] };\n"), "E031"},
		{"int-literal-local-payload-in-array-if", body("  let x = 1;\n  let a = if (true) { [Some(x)] } else { [Some(2.5)] };\n"), "E031"},
		{"int-literal-local-tuple-in-array-if", body("  let x = 1;\n  let a = if (true) { [(x, 1)] } else { [(2.5, 1)] };\n"), "E031"},
		{"int-literal-local-in-nested-array-if", body("  let x = 1;\n  let a = if (true) { [[x]] } else { [[2.5]] };\n"), "E031"},
		{"int-literal-local-tuple-array-joins-float-tuple-array", body("  let x = 1;\n  let a = [[(x, 1)], [(2.5, 1)]];\n"), "E034"},
		{"int-literal-local-payload-array-joins-float-payload-array", body("  let x = 1;\n  let a = [[Some(x)], [Some(2.5)]];\n"), "E034"},
		{"int-literal-tuple-array-if-joins-float-tuple-array", body("  let a = if (true) { [(1, 2), (3, 4)] } else { [(2.5, 2)] };\n  let w: (f32, u8)[] = a;\n"), ""},
		{"int-literal-tuple-array-match-joins-float-tuple-array", body("  let a = match (1) { 1 => [(1, 2)], _ => [(2.5, 2)] };\n"), ""},
		{"typed-tuple-array-if-joins-float-tuple-array", body("  let z: u8 = 1;\n  let a = if (true) { [(1, 2), (z, 3)] } else { [(2.5, 2)] };\n"), "E031"},
		{"array-if-of-int-literal-local-settled-later", body("  let x = 1;\n  let a = if (true) { [x] } else { [3] }; let z: u8[] = a;\n"), ""},
		{"array-if-of-int-literal-local-in-each-branch-settled-later", body("  let x = 1;\n  let a = if (true) { [x] } else { [x] }; let z: u8[] = a;\n"), ""},
		{"array-if-of-int-literal-local-beside-a-literal-settled-later", body("  let x = 1;\n  let a = if (true) { [x, 2] } else { [3] }; let z: u8[] = a;\n"), ""},
		{"array-match-of-int-literal-local-settled-later", body("  let x = 1;\n  let a = match (2) { 1 => [x], _ => [3] }; let z: u8[] = a;\n"), ""},
		{"tuple-array-if-of-int-literal-local-settled-later", body("  let x = 1;\n  let a = if (true) { [(x, 1)] } else { [(3, 1)] }; let z: (u8, i32)[] = a;\n"), ""},
		{"payload-array-if-of-int-literal-local-settled-later", body("  let x = 1;\n  let a = if (true) { [Some(x)] } else { [Some(3)] }; let z: Option[u8][] = a;\n"), ""},
		{"array-tuple-if-of-int-literal-local-settled-later", body("  let x = 1;\n  let a = if (true) { ([x], 1) } else { ([3], 1) }; let z: (u8[], i32) = a;\n"), ""},
		{"nested-array-if-of-int-literal-local-settled-later", body("  let x = 1;\n  let a = if (true) { [[x]] } else { [[3]] }; let z: u8[][] = a;\n"), ""},
		{"array-if-of-int-literal-local-settled-later-wide-literal", body("  let x = 1;\n  let a = if (true) { [x] } else { [300] }; let z: u8[] = a;\n"), "E047"},
		{"struct-literal-if-of-int-literal-local-settled-later", structs("  let x = 1;\n  let a = if (true) { Box { v: x } } else { Box { v: 3 } }; let z: Box[u8] = a;\n"), ""},
		{"struct-literal-if-of-int-literal-local-in-each-branch-settled-later", structs("  let x = 1;\n  let a = if (true) { Box { v: x } } else { Box { v: x } }; let z: Box[u8] = a;\n"), ""},
		{"struct-literal-if-of-int-literal-local-in-the-second-branch-settled-later", structs("  let x = 1;\n  let a = if (true) { Box { v: 3 } } else { Box { v: x } }; let z: Box[u8] = a;\n"), ""},
		{"struct-literal-match-of-int-literal-local-settled-later", structs("  let x = 1;\n  let a = match (1) { 1 => Box { v: x }, _ => Box { v: 3 } }; let z: Box[u8] = a;\n"), ""},
		{"struct-literal-if-settles-int-literal-local-read-later", structs("  let x = 1;\n  let a = if (true) { Box { v: x } } else { Box { v: 3 } }; let w: u8 = x;\n"), ""},
		{"tuple-of-struct-literal-if-of-int-literal-local-settled-later", structs("  let x = 1;\n  let a = if (true) { (Box { v: x }, 1) } else { (Box { v: 3 }, 1) }; let z: (Box[u8], i32) = a;\n"), ""},
		{"two-field-struct-literal-if-of-int-literal-local-settled-later", structs("  let x = 1;\n  let a = if (true) { Two { a: x, b: 1 } } else { Two { a: 3, b: 4 } }; let z: Two[u8] = a;\n"), ""},
		{"array-of-struct-literal-if-of-int-literal-local-settled-later", structs("  let x = 1;\n  let a = if (true) { [Box { v: x }] } else { [Box { v: 3 }] }; let z: Box[u8][] = a;\n"), ""},
		{"struct-literal-if-of-int-literal-local-settled-later-wide-literal", structs("  let x = 1;\n  let a = if (true) { Box { v: x } } else { Box { v: 300 } }; let z: Box[u8] = a;\n"), "E047"},
		{"int-literal-tuple-local-if-joins-float-literal", body("  let a = (1, 2);\n  let b = if (true) { a } else { (2.5, 3) };\n"), ""},
		{"int-literal-enum-local-if-joins-float-literal", body("  let a = Some(1);\n  let b = if (true) { a } else { Some(2.5) };\n"), ""},
		{"int-literal-local-beside-typed-float", body("  let y: f64 = 1.5;\n  let x = 1;\n  let b = [x, y];\n"), "E034"},
		{"int-literal-tuple-element-joins-float-literal", body("  let p = [(1, 2)];\n  let b = [p[0], (2.5, 3)];\n  let u: u8 = p[0].0;\n"), "E034"},
		{"int-literal-tuple-element-if-joins-float-literal", body("  let p = [(1, 2)];\n  let b = if (true) { p[0] } else { (2.5, 3) };\n  let u: u8 = p[0].0;\n"), ""},
		{"int-literal-tuple-part-match-joins-typed-float", body("  let y: f64 = 1.5;\n  let t = ((1, 2), 3);\n  let b = match (1) { 1 => t.0, _ => (y, 3) };\n  let u: u8 = t.0.0;\n"), ""},
		{"int-literal-tuple-field-joins-typed-float", "struct Box[T] { v: T }\nfunction main(): i32 {\n  let y: f64 = 1.5;\n  let a = Box { v: (1, 2) };\n  let b = [a.v, (y, 3)];\n  let u: u8 = a.v.0;\n  return 0;\n}\n", "E034"},
		{"int-literal-enum-element-joins-typed-float", body("  let y: f64 = 1.5;\n  let p = [Some(1)];\n  let b = [p[0], Some(y)];\n  let u: u8 = match (p[0]) { Some(v) => v, None => 0 };\n"), "E034"},
		{"int-literal-local-in-variant-joins-typed-float", body("  let y: f64 = 1.5;\n  let x = 4;\n  let b = [Some(x), Some(y)];\n  let u: u8 = x;\n"), "E034"},
		{"int-literal-local-in-variant-after-typed-float", body("  let y: f64 = 1.5;\n  let x = 4;\n  let b = [Some(y), Some(x)];\n  let u: u8 = x;\n"), "E034"},
		{"int-literal-local-in-variant-widened-later", body("  let y: f64 = 1.5;\n  let x = 4;\n  let b = [Some(x), Some(y)];\n  let w = [x, 7000000000];\n"), "E034"},
		{"int-literal-local-in-tuple-if-joins-typed-float", body("  let y: f64 = 1.5;\n  let x = 4;\n  let b = if (true) { (x, 1) } else { (y, 2) };\n  let u: u8 = x;\n"), ""},
		{"int-literal-array-element-joins-float-literal", body("  let p = [[1]];\n  let b = [p[0], [2.5]];\n"), "E034"},
		{"int-literal-tuple-local-in-array-joins-float", body("  let t = (1, 2);\n  let b = [[t], [(2.5, 3)]];\n"), "E034"},
		{"int-literal-tuple-local-in-array-match-joins-float", body("  let t = (1, 2);\n  let b = match (1) { 1 => [(2.5, 3)], _ => [t] };\n"), "E031"},
		{"float-array-element-at-u8", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let a: u8 = [5, 3.5][1];\n  return 0;\n}\n", "E003"},
		{"float-tuple-part-at-u8", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let b: u8 = (1, 2.5).1;\n  return 0;\n}\n", "E003"},
		{"float-tuple-in-array-at-u8-pair", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let c: (u8, u8) = [(1, 2.5)][0];\n  return 0;\n}\n", "E003"},
		{"int-array-element-beside-float-at-i32", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let d: i32 = [5, 3.5][0];\n  return 0;\n}\n", "E003"},
		{"float-struct-field-at-u8", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let e: u8 = Box { v: 2.5 }.v;\n  return 0;\n}\n", "E003"},
		{"float-struct-field-in-array-at-u8", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let f: u8 = [Box { v: 2.5 }][0].v;\n  return 0;\n}\n", "E003"},
		{"int-field-beside-float-field-at-u8", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let g: u8 = Two { a: 1, b: 2.5 }.a;\n  return 0;\n}\n", "E003"},
		{"int-field-before-float-field-joins-f64", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let t = Two { a: 1, b: 2.5 };\n  let x: f64 = t.a;\n  return 0;\n}\n", ""},
		{"float-field-before-int-field-joins-f64", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let t = Two { a: 2.5, b: 1 };\n  let k: u8 = t.b;\n  return 0;\n}\n", "E003"},
		{"int-literal-field-beside-string-field", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let t = Two { a: 1, b: \"x\" };\n  return 0;\n}\n", "E043"},
		{"typed-int-field-beside-float-field", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let u: u8 = 3;\n  let t = Two { a: 2.5, b: u };\n  return 0;\n}\n", "E043"},
		{"typed-field-before-int-literal-local", "struct Two[T] { a: T, b: T }\nstruct Pair[T, U] { a: T, b: U }\nfunction main(): i32 {\n  let x = 1;\n  let z: u8 = 2;\n  let t = Two { a: z, b: x };\n  return 0;\n}\n", ""},
		{"int-literal-local-before-typed-field", "struct Two[T] { a: T, b: T }\nstruct Pair[T, U] { a: T, b: U }\nfunction main(): i32 {\n  let x = 1;\n  let z: u8 = 2;\n  let t = Two { a: x, b: z };\n  let q: u8 = t.a;\n  return 0;\n}\n", ""},
		{"int-literal-local-read-of-typed-struct", "struct Two[T] { a: T, b: T }\nstruct Pair[T, U] { a: T, b: U }\nfunction main(): i32 {\n  let x = 1;\n  let z: u8 = 2;\n  let b: u8 = Two { a: z, b: x }.b;\n  return 0;\n}\n", ""},
		{"int-literal-local-beside-float-literal", "struct Two[T] { a: T, b: T }\nstruct Pair[T, U] { a: T, b: U }\nfunction main(): i32 {\n  let x = 1;\n  let t = Two { a: x, b: 2.5 };\n  return 0;\n}\n", "E043"},
		{"int-literal-local-beside-float-local", "struct Two[T] { a: T, b: T }\nstruct Pair[T, U] { a: T, b: U }\nfunction main(): i32 {\n  let x = 1;\n  let y = 2.5;\n  let t = Two { a: x, b: y };\n  return 0;\n}\n", "E043"},
		{"int-literal-local-beside-typed-float", "struct Two[T] { a: T, b: T }\nstruct Pair[T, U] { a: T, b: U }\nfunction main(): i32 {\n  let x = 1;\n  let z: f32 = 1.5;\n  let t = Two { a: x, b: z };\n  return 0;\n}\n", "E043"},
		{"wide-int-literal-local-beside-u8-field", "struct Two[T] { a: T, b: T }\nstruct Pair[T, U] { a: T, b: U }\nfunction main(): i32 {\n  let x = 300;\n  let z: u8 = 2;\n  let t = Two { a: z, b: x };\n  return 0;\n}\n", "E047"},
		{"int-literal-local-beside-int-literal", "struct Two[T] { a: T, b: T }\nstruct Pair[T, U] { a: T, b: U }\nfunction main(): i32 {\n  let x = 1;\n  let t = Two { a: x, b: 2 };\n  let q: u16 = t.a;\n  return 0;\n}\n", ""},
		{"int-literal-local-in-array-read", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 3;\n  let n: u8 = [9, k][1];\n  return 0;\n}\n", ""},
		{"int-literal-local-in-tuple-read", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 3;\n  let n: u8 = (9, k).1;\n  return 0;\n}\n", ""},
		{"int-literal-local-in-struct-field-read", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 3;\n  let n: u8 = Box { v: k }.v;\n  return 0;\n}\n", ""},
		{"int-literal-local-beside-literal-field-read", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 3;\n  let n: u8 = Two { a: 9, b: k }.b;\n  return 0;\n}\n", ""},
		{"int-literal-local-in-field-of-element-read", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 3;\n  let n: u8 = [Box { v: k }][0].v;\n  return 0;\n}\n", ""},
		{"int-literal-local-in-nested-array-read", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 3;\n  let n: u8 = [[k, 1], [2, 3]][0][0];\n  return 0;\n}\n", ""},
		{"int-literal-local-read-at-local-index", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 3;\n  let i = 1;\n  let n: u8 = [9, k][i];\n  return 0;\n}\n", ""},
		{"int-literal-local-read-as-operand", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 3;\n  let n: u8 = [9, k][1] + 1;\n  return 0;\n}\n", ""},
		{"wide-int-literal-local-in-array-read", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 300;\n  let n: u8 = [9, k][1];\n  return 0;\n}\n", "E047"},
		{"int-literal-local-read-after-wider-use", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 3;\n  let m: i64 = k;\n  let n: u8 = [9, k][1];\n  return 0;\n}\n", "E003"},
		{"int-literal-local-read-before-wider-use", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 3;\n  let n: u8 = [9, k][1];\n  let m: i64 = k;\n  return 0;\n}\n", ""},
		{"open-sibling-field-settles-with-read", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 3;\n  let y = 2;\n  let n: u8 = Two { a: y, b: k }.b;\n  let m: i64 = y;\n  return 0;\n}\n", ""},
		{"int-literal-local-read-at-float", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 3;\n  let n: f64 = [9, k][1];\n  return 0;\n}\n", "E003"},
		{"float-literal-local-read-at-u8", "struct Box[T] { v: T }\nstruct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let k = 2.5;\n  let n: u8 = [9, k][1];\n  return 0;\n}\n", "E003"},
		{"int-literal-local-sum-beside-float-field", "struct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let x = 1;\n  let t = Two { a: x + 1, b: 2.5 };\n  return 0;\n}\n", "E043"},
		{"int-literal-local-product-beside-float-field", "struct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let x = 1;\n  let t = Two { a: x * 2, b: 2.5 };\n  return 0;\n}\n", "E043"},
		{"wide-literals-at-three-destinations", "function main(): i32 { let a: i64 = -9223372036854775809; let b = 99999999999999999999999; let c: f64 = 99999999999999999999999; return 0; }\n", "E047"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "prog.fern")
			if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			goOut, _ := exec.Command(oracle, "-check", p).CombinedOutput()
			shOut, _ := exec.Command(cli, "-check", p, root).CombinedOutput()
			if tc.want == "" && len(goOut) > 0 {
				t.Fatalf("the Go checker drew a diagnostic\n%s", goOut)
			}
			if tc.want != "" && !strings.Contains(string(goOut), "error["+tc.want+"]") {
				t.Fatalf("the Go checker drew no %s\n%s", tc.want, goOut)
			}
			shOut = fixHelpLine.ReplaceAll(shOut, nil)
			if string(shOut) != string(goOut) {
				t.Errorf("the two checkers report differently\n--- Go ---\n%s--- self-host ---\n%s", goOut, shOut)
			}
		})
	}
}
