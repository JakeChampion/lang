package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const typeFuzzMethod = "struct O { v: i32 }\nfunction (o: O) doubled(): i32 { return o.v * 2; }\nfunction f(x: i32): i32 { return x; }\n"

// Each case is a gap that #20525, #20529, #20531, #20532, #20551, #20552,
// #20564, #20565, #20566 or #20570 found. Both checkers give the same findings,
// and want lists them.
var typeFuzzCases = []struct {
	name string
	src  string
	want []string
}{
	{"method-call-on-a-function", typeFuzzMethod + "function main(): i32 { return f.doubled(); }\n",
		[]string{"4:32 E043 field access on non-struct value of type (i32) => i32"}},
	{"method-call-on-a-function-cast", typeFuzzMethod + "function main(): i32 { let y = f.doubled() as i64; return 0; }\n",
		[]string{"4:33 E043 field access on non-struct value of type (i32) => i32"}},
	{"builtin-method-on-a-function", "function f(x: i32): i32 { return x; }\nfunction main(): i32 { print(f.len()); return 0; }\n",
		[]string{"2:31 E043 field access on non-struct value of type (i32) => i32"}},
	{"empty-array-beside-a-number", "function main(): i32 { let a = [1, []]; return a[0]; }\n",
		[]string{"1:36 E034 array element: expected i32, got []"}},
	{"number-beside-an-empty-array", "function main(): i32 { let a = [[], 1]; return 0; }\n",
		[]string{"1:37 E034 array element: expected [], got i32"}},
	{"empty-array-beside-a-struct", "struct P { v: i32 }\nfunction main(): i32 { let a = [P { v: 1 }, []]; return 0; }\n",
		[]string{"2:45 E034 array element: expected P, got []"}},
	{"wide-literal-index", "function main(): i32 { let xs = [1, 2]; return xs[4294967296]; }\n",
		[]string{"1:51 E047 literal 4294967296 does not fit in i32"}},
	{"empty-array-cast", "function main(): i32 { let n = [] as i64; return 0; }\n",
		[]string{"1:35 E033 cannot cast [] to i64: `as` converts only between numeric types"}},
	{"nested-empty-array-cast", "function main(): i32 { let n = [[]] as i64; return 0; }\n",
		[]string{"1:37 E033 cannot cast [][] to i64: `as` converts only between numeric types"}},
	{"type-argument-keeps-its-mode", "struct B[T] { v: T }\nfunction mk(b: B[string]): i32 { let m: B[str] = b; return 0; }\nfunction main(): i32 { return 0; }\n",
		[]string{"2:34 E003 variable \"m\": expected B[str], got B[string]"}},
	{"enum-argument-may-become-a-view", "enum E[T] { A(T), N }\nfunction mk(o: Option[string], e: E[string]): i32 { let p: Option[str] = o; let f: E[str] = e; return 0; }\nfunction main(): i32 { return 0; }\n", nil},
	{"map-value-keeps-its-mode", "function mk(m: Map[string, string[]]): i32 { let n: Map[string, str[]] = m; return 0; }\nfunction main(): i32 { return 0; }\n",
		[]string{"1:46 E003 variable \"n\": expected Map[string, str[]], got Map[string, string[]]"}},
	{"wide-literal-beside-a-typed-float", "function main(): i32 { let x: f64 = 2.0; let y = x * 4294967296; return 0; }\n", nil},
	{"wide-literal-beside-a-float-literal-local", "function main(): () { let x = 1.5; print(x / 4294967296); }\n", nil},
	{"empty-array-in-a-number-place", "function main(): i32 { let m: u8 = [[]]; return 0; }\n",
		[]string{"1:24 E003 variable \"m\": expected u8, got [][]"}},
	{"wide-literal-beside-a-float-literal", "function main(): i32 { let y = 4294967296 / 2.0; return 0; }\n",
		[]string{"1:43 E009 operator \"/\" requires float, got i64"}},
	{"str-field-from-json", "import \"std/json\";\n@derive(json.FromJson)\nstruct U { name: str }\nfunction main(): i32 { return 0; }\n",
		[]string{"3:1 E021 cannot @derive(json.FromJson) for U: field name has type str; FromJson decodes a field of a FromJson type, an array of one or an Option of one"}},
	{"map-literal", "function main(): i32 { let m: Map[string, i32] = Map[string, i32] { data: 0 }; m = m.insert(\"a\", 1); return m.len(); }\n",
		[]string{"1:50 E099 a Map cannot be built from a literal: call map_new to make one"}},
	{"cell-literal", "function main(): i32 { let c = Cell[i32] { value: 0 }; return 0; }\n",
		[]string{"1:32 E099 a Cell cannot be built from a literal: call cell_new to make one"}},
	{"returned-struct-literal-with-an-empty-array", "struct B[T] { v: T }\nfunction mk(): B[string[]] { return B { v: [] }; }\nfunction main(): i32 { return mk().v.len(); }\n", nil},
	{"map-key-type", "import \"core/map\";\nfunction main(): i32 { let m: Map[string, i32] = Map { \"a\": 1, 3: 2 }; return m.len(); }\n",
		[]string{"2:64 E045 map key type i32, expected string"}},
	{"map-value-type", "import \"core/map\";\nfunction main(): i32 { let m: Map[string, i32] = Map { \"a\": 1, \"b\": \"x\" }; return m.len(); }\n",
		[]string{"2:69 E045 map value type string, expected i32"}},
	{"derive-with-a-unit-field", "import \"core/cmp\";\n@derive(cmp.Display)\nstruct U { u: (), n: i32 }\nfunction main(): i32 { return 0; }\n",
		[]string{"3:1 E021 cannot @derive(cmp.Display) for U: field u of type () does not implement cmp.Display — add `impl cmp.Display for ()` (or remove the derive)"}},
	{"methods-of-unit", "trait Q { function (self: Self) q(n: i32): i32; }\nimpl Q for () { function (self: ()) q(n: i32): i32 { return n; } }\nfunction main(): i32 {\n  let u = ();\n  let a = u.foo();\n  let b = u.q();\n  return u.q(\"x\");\n}\n",
		[]string{"5:12 E043 no method \"foo\" on () (it has: q)", "6:14 E004 method \"q\" takes 1 argument but was given 0", "7:14 E038 argument 1 to \"q\": expected i32, got string"}},
	{"map-unit-value-of-a-call", "import \"core/map\";\nfunction main(): i32 { let m = map.from([(\"a\", ())]); return m.len(); }\n",
		[]string{"2:24 E045 map value type () is not supported — a set of keys is std/pset's `PSet`"}},
	{"map-wide-later-value", "import \"core/map\";\nfunction main(): i32 { let m = Map { 1: 2, 3: 4294967296 }; return m.len(); }\n",
		[]string{"2:47 E047 literal 4294967296 does not fit in i32"}},
	{"map-value-past-its-annotation", "import \"core/map\";\nfunction main(): i32 { let m: Map[string, u8] = Map { \"a\": 1, \"b\": 300 }; return m.len(); }\n",
		[]string{"2:68 E047 literal 300 does not fit in u8"}},
	{"map-wide-first-key", "import \"core/map\";\nfunction main(): i32 { let m = Map { 4294967296: 2, 3: 4 }; return m.len(); }\n",
		nil},
	{"map-int-literal-in-a-float-column", "import \"core/map\";\nfunction main(): i32 { let m: Map[i64, f64] = Map { 1: 2.0, 3: 4 }; return m.len(); }\n",
		nil},
	{"map-annotation-wider-than-the-first-entry", "import \"core/map\";\nfunction main(): i32 { let m: Map[i64, i64] = Map { 1: 2, 3: 4294967296 }; return m.len(); }\n",
		nil},
	{"map-int-literal-first-in-a-float-column", "import \"core/map\";\nfunction main(): i32 { let m: Map[i64, f64] = Map { 1: 2, 3: 4.5 }; return m.len(); }\n",
		nil},
	{"map-later-entry-past-its-place", "import \"core/map\";\nfunction main(): i32 { let m: Map[i64, i64] = Map { 1: 2, 3: 4.5 }; return m.len(); }\n",
		[]string{"2:62 E045 map value type f64, expected i64"}},
	{"map-later-entry-past-a-parameter", "import \"core/map\";\nfunction t(m: Map[i64, i64]): i32 { return m.len(); }\nfunction main(): i32 { return t(Map { 1: 2, 3: 4.5 }); }\n",
		[]string{"3:48 E045 map value type f64, expected i64"}},
	{"map-later-entry-past-a-field", "import \"core/map\";\nstruct S { m: Map[i64, i64] }\nfunction main(): i32 { let s = S { m: Map { 1: 2, 3: 4.5 } }; return s.m.len(); }\n",
		[]string{"3:54 E045 map value type f64, expected i64"}},
	{"map-later-entry-past-an-assignment", "import \"core/map\";\nfunction main(): i32 { let m: Map[i64, i64] = Map { 1: 2 }; m = Map { 1: 2, 3: 4.5 }; return m.len(); }\n",
		[]string{"2:80 E045 map value type f64, expected i64"}},
	{"map-later-entry-past-the-return-type", "import \"core/map\";\nfunction f(): Map[i64, i64] { return Map { 1: 2, 3: 4.5 }; }\nfunction main(): i32 { return f().len(); }\n",
		[]string{"2:53 E045 map value type f64, expected i64"}},
	{"map-wide-entry-of-a-field", "import \"core/map\";\nstruct S { m: Map[i64, i64] }\nfunction main(): i32 { let s = S { m: Map { 1: 2, 3: 4294967296 } }; return s.m.len(); }\n",
		nil},
	{"map-first-entry-past-its-place", "import \"core/map\";\nfunction main(): i32 { let m: Map[string, i32] = Map { \"a\": \"x\", \"b\": 1 }; return m.len(); }\n",
		[]string{"2:24 E003 variable \"m\": expected Map[string, i32], got Map[string, string]", "2:71 E045 map value type i32, expected string"}},
	{"map-local-takes-a-whole-typed-use", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { \"a\": 1, \"b\": 2 }; let k: Map[string, u8] = m; return 0; }\n",
		nil},
	{"map-local-second-use", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { \"a\": 1 }; let k: Map[string, u8] = m; let j: Map[string, i64] = m; return 0; }\n",
		[]string{"3:76 E003 variable \"j\": expected Map[string, i64], got Map[string, u8]"}},
	{"map-local-literal-past-its-use", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { \"a\": 300 }; let k: Map[string, u8] = m; return 0; }\n",
		[]string{"3:43 E047 literal 300 does not fit in u8"}},
	{"map-local-argument", "import \"core/map\";\nimport \"std/option\";\nfunction f(m: Map[i64, i64]): i64 { return m.get(1).unwrap_or(0); }\nfunction main(): i32 { let m = Map { 1: 2 }; let v = f(m); return 0; }\n",
		nil},
	{"map-local-return-value", "import \"core/map\";\nimport \"std/option\";\nfunction f(): Map[string, u8] { let m = Map { \"a\": 1 }; return m; }\nfunction main(): i32 { return 0; }\n",
		nil},
	{"map-local-float-column", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 2.5 }; let k: Map[i64, f32] = m; return 0; }\n",
		nil},
	{"map-local-get", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 2 }; let o: Option[u8] = m.get(1); return 0; }\n",
		nil},
	{"map-local-get-then-unwrap-or", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 2 }; let x: u8 = m.get(1).unwrap_or(0); return 0; }\n",
		nil},
	{"map-local-get-or", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 2 }; let x: u8 = m.get_or(1, 0); return 0; }\n",
		nil},
	{"map-local-typed-insert-value", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { \"a\": 1 }; let x: u8 = 5; m = m.insert(\"b\", x); return 0; }\n",
		nil},
	{"map-local-typed-insert-value-new-local", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { \"a\": 1 }; let x: u8 = 5; let n = m.insert(\"b\", x); return 0; }\n",
		nil},
	{"map-local-values-settle", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 2 }; let v: u8[] = m.values(); return 0; }\n",
		nil},
	{"map-local-keys-settle-at-an-argument", "import \"core/map\";\nimport \"std/option\";\nfunction g(v: u8[]): i32 { return v.len(); }\nfunction main(): i32 { let m = Map { 1: 2 }; return g(m.keys()); }\n",
		nil},
	{"map-local-values-settle-at-an-index", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 2 }; let v: u8 = m.values()[0]; return 0; }\n",
		nil},
	{"map-local-values-settle-a-wide-literal", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 300 }; let v: u8[] = m.values(); return 0; }\n",
		[]string{"3:41 E047 literal 300 does not fit in u8"}},
	{"map-local-values-do-not-become-floats", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 2 }; let v: f64[] = m.values(); return 0; }\n",
		[]string{"3:46 E003 variable \"v\": expected f64[], got i32[]"}},
	{"map-local-wide-later-value", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 2, 3: 4294967296 }; return 0; }\n",
		[]string{"3:47 E047 literal 4294967296 does not fit in i32"}},
	{"map-local-wide-later-value-settled", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 2, 3: 4294967296 }; let k: Map[i64, i64] = m; return 0; }\n",
		nil},
	{"map-local-wide-later-value-past-its-use", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 2, 3: 4294967296 }; let k: Map[i64, u8] = m; return 0; }\n",
		[]string{"3:47 E047 literal 4294967296 does not fit in u8"}},
	{"map-local-later-float-in-an-int-column", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 2, 3: 4.5 }; let k: Map[i64, f64] = m; return 0; }\n",
		[]string{"3:47 E045 map value type f64, expected i32", "3:54 E003 variable \"k\": expected Map[i64, f64], got Map[i64, i32]"}},
	{"map-float-column-takes-a-later-int-literal", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 2.5, 3: 4 }; return 0; }\n",
		nil},
	{"map-local-float-column-takes-a-later-int-literal", "import \"core/map\";\nimport \"std/option\";\nfunction main(): i32 { let m = Map { 1: 2.5, 3: 4 }; let k: Map[i64, f32] = m; return 0; }\n",
		nil},
	{"import-of-the-empty-path", "import \"\";\nfunction main(): i32 { return 0; }\n",
		[]string{"1:1 E086 cannot resolve import \"\": not found"}},
	{"string-for-a-str-payload", "enum M { T(str), U }\nfunction main(): i32 { let t: string = \"a\" + \"b\"; let m = M.T(t); return 0; }\n",
		nil},
	{"match-arm-that-returns", "function make(i: i32): Result[u8, string] { return Ok(1); }\nfunction f(i: i32): i32 { let r: u8 = match (make(i)) { Ok(v) => { return (v as i32) + 1; }, Err(_) => 0 }; return r as i32; }\nfunction main(): i32 { return f(1); }\n",
		nil},
	{"if-branch-that-returns", "function f(i: i32): i32 { let r: u8 = if (i > 0) { return i; } else { 0 }; return r as i32; }\nfunction main(): i32 { return f(1); }\n",
		nil},
	{"enum-method-with-too-few-arguments", "enum E { A, B }\nfunction (s: E) f(by: i32): i32 { return by; }\nfunction main(): i32 { let d = E.A; return d.f(); }\n",
		[]string{"3:47 E004 method \"f\" takes 1 argument but was given 0"}},
	{"enum-method-with-too-many-arguments", "enum E { A, B }\nfunction (s: E) f(by: i32): i32 { return by; }\nfunction main(): i32 { let d = E.A; return d.f(1, 2); }\n",
		[]string{"3:47 E004 method \"f\" takes 1 argument but was given 2"}},
	{"generic-enum-method-with-too-few-arguments", "enum Slot[T] { Empty, Full { value: T } }\nfunction (s: Slot[T]) get(fallback: T): T { return fallback; }\nfunction main(): i32 { let f = Slot.Full { value: 7 }; return f.get(); }\n",
		[]string{"3:68 E004 method \"get\" takes 1 argument but was given 0"}},
	{"integer-cast-to-str", "function main(): i32 { let s = 67 as str; return 0; }\n",
		[]string{"1:35 E033 cannot cast i32 to str: `as` converts only between numeric types"}},
	{"address-cast-to-str-in-unsafe", "function main(): i32 { let p: usize = 5; let s: str = unsafe { p as str }; return 0; }\n",
		[]string{"1:66 E033 cannot cast usize to str: `as` converts only between numeric types"}},
	{"str-cast-to-an-address-in-unsafe", "function main(): i32 { let a: str = \"abc\"; let q: usize = unsafe { a as usize }; return 0; }\n",
		[]string{"1:70 E033 cannot cast str to usize: `as` converts only between numeric types"}},
	{"address-cast-to-string-in-unsafe", "function main(): i32 { let p: usize = 5; let s: string = unsafe { p as string }; return 0; }\n",
		nil},
	{"literal-argument-at-a-usize-local", "function id[T](x: T): T { return x; }\nfunction main(): i32 { let y: usize = id(250); return 0; }\n",
		nil},
	{"literal-array-argument-at-a-usize-local", "function idv[T](a: T[]): T[] { return a; }\nfunction main(): i32 { let y: usize = idv([252, 1])[0]; return 0; }\n",
		nil},
	{"literal-argument-at-a-usize-field", "struct Box[T] { v: T }\nfunction id[T](x: T): T { return x; }\nfunction main(): i32 { let b: Box[usize] = Box { v: id(250) }; return 0; }\n",
		nil},
	{"literal-argument-at-a-usize-parameter", "function id[T](x: T): T { return x; }\nfunction f(a: usize): usize { return a; }\nfunction main(): i32 { let z = f(id(250)); return 0; }\n",
		nil},
	{"literal-argument-at-a-usize-store", "function id[T](x: T): T { return x; }\nfunction main(): i32 { let y: usize = 0; y = id(250); return 0; }\n",
		nil},
	{"nested-literal-argument-at-a-usize-local", "function id[T](x: T): T { return x; }\nfunction main(): i32 { let y: usize = id(id(250)); return 0; }\n",
		nil},
	{"literal-argument-in-an-if-at-a-usize-local", "function id[T](x: T): T { return x; }\nfunction main(): i32 { let y: usize = if (true) { id(250) } else { 1 }; return 0; }\n",
		nil},
	{"literal-in-a-closed-part-of-a-generic-tuple-field", "struct P[T] { p: (T, u8) }\nfunction main(): i32 { let p = P { p: (230, 1) }; return 0; }\n",
		nil},
	{"literal-in-a-closed-part-of-a-generic-tuple-payload", "enum E[T] { V((T, u8)) }\nfunction main(): i32 { let e = E.V((230, 1)); return 0; }\n",
		nil},
	{"typed-value-in-a-closed-part-of-a-generic-tuple-field", "struct P[T] { p: (T, u8) }\nfunction main(): i32 { let x: i32 = 1; let p = P { p: (230, x) }; return 0; }\n",
		[]string{"2:55 E043 field \"p\": expected (i32, u8), got (i32, i32)"}},
	{"str-to-a-string-parameter-of-an-associated-function", "trait Make { function make(s: string): Self; }\nstruct U { id: i32 }\nimpl Make for U { function make(s: string): Self { return U { id: s.len() }; } }\nfunction main(): i32 { let s: str = \"{}\"; let r = U.make(s); return r.id; }\n",
		nil},
	{"str-to-a-string-parameter-of-a-dyn-method", "trait T { function (self: Self) f(s: string): i32; }\nstruct U { id: i32 }\nimpl T for U { function (self: U) f(s: string): i32 { return s.len(); } }\nfunction main(): i32 { let s: str = \"{}\"; let u: dyn T = U { id: 1 }; return u.f(s); }\n",
		nil},
	{"str-to-a-derived-from-json", "import \"std/json\";\n@derive(json.FromJson)\nstruct U { id: i32 }\nfunction main(): i32 { let s: str = \"{}\"; let r = U.from_json(s); return 0; }\n",
		nil},
	{"str-to-an-own-string-parameter", "function g(own s: string): i32 { return s.len(); }\nfunction main(): i32 { let s: str = \"{}\"; return g(s); }\n",
		[]string{"2:52 E038 argument 1 to \"g\": expected string, got str — `str` is a borrowed view of a string; add `.to_owned()` to copy it into an owned string"}},
	{"str-to-an-own-string-method-parameter", "struct U { id: i32 }\nfunction (u: U) f(own s: string): i32 { return s.len(); }\nfunction main(): i32 { let s: str = \"{}\"; let u = U { id: 1 }; return u.f(s); }\n",
		[]string{"3:75 E038 argument 1 to \"f\": expected string, got str — `str` is a borrowed view of a string; add `.to_owned()` to copy it into an owned string"}},
	{"str-to-an-own-string-lambda-parameter", "function main(): i32 { let f = (own s: string): i32 => s.len(); let v: str = \"ab\"; return f(v); }\n",
		[]string{"1:93 E038 argument 1 to \"f\": expected string, got str — `str` is a borrowed view of a string; add `.to_owned()` to copy it into an owned string"}},
	{"str-to-an-own-string-receiver", "function (own s: string) eat(): i32 { return s.len(); }\nfunction main(): i32 { let v: str = \"ab\"; return v.eat(); }\n",
		[]string{"2:52 E043 no method \"eat\" on str — \"eat\" is declared for string"}},
	{"associated-function-argument-names-the-function", "trait Make { function make(s: string): Self; }\nstruct U { id: i32 }\nimpl Make for U { function make(s: string): Self { return U { id: s.len() }; } }\nfunction main(): i32 { let r = U.make(5); return r.id; }\n",
		[]string{"4:39 E038 argument 1 to \"make\": expected string, got i32"}},
	{"associated-function-arity-names-the-function", "trait Make { function make(s: string): Self; }\nstruct U { id: i32 }\nimpl Make for U { function make(s: string): Self { return U { id: s.len() }; } }\nfunction main(): i32 { let r = U.make(\"a\", 2); return r.id; }\n",
		[]string{"4:38 E004 associated function \"make\" takes 1 argument but was given 2"}},
	{"recursive-generic-enum-qualified-pattern", "import \"std/string\";\nenum Chain[T] { Cons(T, Chain[T]), Nil }\nfunction count(l: Chain[i32]): i32 { match (l) { Chain.Cons(v, rest) => { return v + count(rest); }, Chain.Nil => { return 0; } } }\nfunction main(): i32 { return count(Chain.Cons(3, Chain.Nil)); }\n", nil},
	{"recursive-generic-enum-string-lends-to-str", "import \"std/string\";\nenum Chain[T] { Cons(T, Chain[T]), Nil }\nfunction count(l: Chain[str]): i32 { match (l) { Chain.Cons(v, rest) => { return v.len() + count(rest); }, Chain.Nil => { return 0; } } }\nfunction main(): i32 { let l: Chain[string] = Chain.Cons(\"ab\".to_owned(), Chain.Nil); return count(l); }\n", nil},
	{"recursive-generic-enum-argument-does-not-widen", "import \"std/string\";\nenum Chain[T] { Cons(T, Chain[T]), Nil }\nfunction count(l: Chain[i64]): i32 { match (l) { Chain.Cons(v, rest) => { return 1 + count(rest); }, Chain.Nil => { return 0; } } }\nfunction main(): i32 { let l: Chain[i32] = Chain.Cons(3, Chain.Nil); return count(l); }\n",
		[]string{"4:83 E038 argument 1 to \"count\": expected Chain[i64], got Chain[i32]"}},
}

func TestSelfHostTypeFuzzAgreesWithGo(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	for _, tc := range typeFuzzCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			want := strings.Join(tc.want, "\n")
			goDiags := strings.Join(checkDiags(t, exec.Command(oracle, "-check", p)), "\n")
			shDiags := strings.Join(checkDiags(t, exec.Command(cli, "-check", p, root)), "\n")
			if goDiags != want {
				t.Errorf("Go findings:\n%s\nwant:\n%s", goDiags, want)
			}
			if shDiags != want {
				t.Errorf("self-host findings:\n%s\nwant:\n%s", shDiags, want)
			}
			if len(tc.want) == 0 {
				if out, err := exec.Command(cli, "-check", p, root).CombinedOutput(); err != nil {
					t.Errorf("self-host refuses the program: %v\n%s", err, out)
				}
			}
		})
	}
}
