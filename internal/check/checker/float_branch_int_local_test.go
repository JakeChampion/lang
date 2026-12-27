package checker

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/parser"
)

// A float if or match with a branch that reads an integer literal local is an
// f64. The local stays an integer.
func TestFloatBranchReadsAnIntegerLocalAsAFloat(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"if is an f64", "function main(): i32 { let q = 2; let x = if (true) { q } else { 2.5 }; let z: f32 = x; return 0; }\n", "E003"},
		{"match is an f64", "function main(): i32 { let q = 2; let x = match (1) { 1 => q, _ => 2.5 }; let z: f32 = x; return 0; }\n", "E003"},
		{"local stays an integer", "function main(): i32 { let q = 2; let x = if (true) { q } else { 2.5 }; let z: f64 = x; let w: i64 = q; return 0; }\n", ""},
		{"arithmetic", "function main(): i32 { let b = 3; let x = if (true) { b / 2 } else { 2.5 }; let z: f64 = x; return 0; }\n", ""},
		{"float literal branches stay open", "function main(): i32 { let x = if (true) { 0.5 } else { 2.5 }; let z: f32 = x; return 0; }\n", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A float place does not make an if or match of integers a float. A branch
// that reads an integer literal local stays an integer there.
func TestFloatPlaceKeepsAnIntegerBranchAnInteger(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"if", "function main(): i32 { let n = 2; let f: f32 = if (true) { n } else { 0 }; return 0; }\n", "E003"},
		{"match", "function main(): i32 { let n = 2; let f: f32 = match (1) { 1 => n + 1, _ => 0 }; return 0; }\n", "E003"},
		{"payload binding", "function main(): i32 { let o = Some(2); let f: f32 = match (o) { Some(v) => v, None => 0 }; return 0; }\n", "E003"},
		{"if let binding", "function main(): i32 { let o = Some(2); let f: f32 = if let Some(v) = o { v } else { 0 }; return 0; }\n", "E003"},
		{"assignment", "function main(): i32 { let n = 2; let f: f32 = 0.5; f = if (true) { n } else { 0 }; return 0; }\n", "E003"},
		{"tuple local in an if", "function main(): i32 { let p = (1, 2); let q: (u8, f32) = if (true) { p } else { (3, 4) }; return 0; }\n", "E003"},
		{"tuple local in a match", "function main(): i32 { let o = Some(1); let p = (1, 2); let q: (u8, f32) = match (o) { Some(v) => p, None => (3, 4) }; return 0; }\n", "E003"},
		{"enum local in an if", "function main(): i32 { let p = Some(2); let q: Option[f32] = if (true) { p } else { Some(3) }; return 0; }\n", "E003"},
		{"tuple local beside a float literal part", "function main(): i32 { let o = Some(1); let p = (1, 2); let q: (u8, f32) = match (o) { Some(v) => p, None => (3, 0.5) }; return 0; }\n", ""},
		{"integer literals", "function main(): i32 { let f: f32 = if (true) { 1 } else { 0 }; return 0; }\n", ""},
		{"integer place", "function main(): i32 { let o = Some(200); let x: u8 = match (o) { Some(v) => v, None => 0 }; return 0; }\n", ""},
		{"float sibling", "function main(): i32 { let o = Some(2); let f = match (o) { Some(v) => v, None => 0.5 }; let g: f64 = f; return 0; }\n", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A value nested in a branch of a value if or match is a branch of that value
// too, so a float in a sibling branch reaches it.
func TestNestedValueIsABranchOfItsValue(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"else if chain", "function main(): i32 { let p = 5; let q = if (true) { 0.5 } else if (false) { p } else { p }; let r: u8 = p; return 0; }\n", ""},
		{"nested if", "function main(): i32 { let p = 5; let q = if (true) { 0.5 } else { if (false) { p } else { p } }; let r: u8 = p; return 0; }\n", ""},
		{"nested match", "function main(): i32 { let o = Some(1); let p = 5; let q = match (o) { Some(v) => 0.5, _ => match (o) { None => p, _ => p } }; let r: u8 = p; return 0; }\n", ""},
		{"declared float", "function main(): i32 { let p = 5; let q: f64 = if (true) { 0.5 } else { if (false) { p } else { p } }; let r: i64 = p; return 0; }\n", ""},
		{"tuple part", "function main(): i32 { let p = (5, 1); let q = if (true) { (0.5, 2) } else if (false) { p } else { p }; let r: f64 = q.0; return 0; }\n", ""},
		{"place alone", "function main(): i32 { let n = 2; let f: f32 = if (true) { 0 } else { if (true) { n } else { n } }; return 0; }\n", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A stored array keeps its element type, so a float branch or a float place
// does not make an integer literal array local a float array.
func TestIntegerArrayLocalStaysAnIntegerArray(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"float array place", "function main(): i32 { let c = false; let p = [5]; let q: f32[] = if (c) { [3] } else { p }; return 0; }\n", "E003"},
		{"wide literal branch", "function main(): i32 { let c = false; let p = [5]; let q: f32[] = if (c) { [3000000000] } else { p }; return 0; }\n", "E003"},
		{"float branch", "function main(): i32 { let c = false; let p = [5]; let q = if (c) { [3.5] } else { p }; return 0; }\n", "E031"},
		{"float branch at a float place", "function main(): i32 { let c = false; let p = [5]; let q: f64[] = if (c) { [3.5] } else { p }; return 0; }\n", "E031"},
		{"float match arm", "function main(): i32 { let c = false; let p = [5]; let q = match (c) { true => [2.5], false => p }; return 0; }\n", "E031"},
		{"nested array", "function main(): i32 { let c = false; let p = [[5]]; let q = if (c) { [[3.5]] } else { p }; return 0; }\n", "E031"},
		{"integer branch settles the local", "function main(): i32 { let c = false; let p = [5]; let q = if (c) { [3000000000] } else { p }; let r: i64[] = p; return 0; }\n", ""},
		{"float literal branches", "function main(): i32 { let c = false; let q: f32[] = if (c) { [3.5] } else { [2] }; return 0; }\n", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A join does not build an array literal again, so an integer literal local
// that it reads keeps its type beside a float. A tuple or a variant call that
// a branch gives is built again, unless it is inside an array.
func TestArrayLiteralBranchKeepsAnIntegerLocal(t *testing.T) {
	for _, test := range []struct {
		name, body, codes string
	}{
		{"if", "let a = if (true) { [x] } else { [2.5] };", "E031"},
		{"match", "let a = match (1) { 1 => [x], _ => [2.5] };", "E031"},
		{"float branch first", "let a = if (true) { [2.5] } else { [x] };", "E031"},
		{"float local", "let y = 2.5; let a = if (true) { [x] } else { [y] };", "E031"},
		{"sum", "let a = if (true) { [x + 1] } else { [2.5] };", "E031"},
		{"beside a literal", "let a = if (true) { [1, x] } else { [2.5] };", "E031"},
		{"payload", "let a = if (true) { [Some(x)] } else { [Some(2.5)] };", "E031"},
		{"tuple part", "let a = if (true) { [(x, 1)] } else { [(2.5, 1)] };", "E031"},
		{"nested array", "let a = if (true) { [[x]] } else { [[2.5]] };", "E031"},
		{"array of tuple arrays", "let a = [[(x, 1)], [(2.5, 1)]];", "E034"},
		{"array of payload arrays", "let a = [[Some(x)], [Some(2.5)]];", "E034"},
		{"tuple branch", "let a = if (true) { (x, 1) } else { (2.5, 1) };", ""},
		{"tuple elements", "let a = [(x, 1), (2.5, 1)];", "E034"},
		{"payload elements", "let a = [Some(x), Some(2.5)];", "E034"},
		{"integer branch", "let a = if (true) { [x] } else { [3000000000] };", ""},
		{"float in another part", "let a = if (true) { [(x, 1.5)] } else { [(2, 2.5)] };", ""},
	} {
		for _, prelude := range []string{"", "function id[T](v: T): T { return v; }\n"} {
			t.Run(test.name, func(t *testing.T) {
				src := prelude + "function main(): i32 { let x = 1; " + test.body + " let w: i64 = x; return 0; }\n"
				err := checkSource(t, src)
				if got := errCodes(err); got != test.codes {
					t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
				}
				if err != nil && strings.Contains(err.Error(), "%!") {
					t.Fatalf("message has a format fault: %v", err)
				}
			})
		}
	}
}

// A float part of a tuple or enum branch that reads an integer literal local
// stays open beside float literals. Its first typed use gives its width.
func TestFloatBranchPartReadsAnIntegerLocalAsAFloat(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"tuple literal part", "function main(): i32 { let n = 2; let p = if (true) { (n, 1) } else { (2.5, 2) }; let z: f32 = p.0; return 0; }\n", ""},
		{"tuple local part", "function main(): i32 { let t = (1, 2); let j = if (true) { t } else { (3.5, 4) }; let z: f32 = j.0; return 0; }\n", ""},
		{"payload", "function main(): i32 { let v = 2; let o = if (true) { Some(v) } else { Some(2.5) }; let z: Option[f32] = o; return 0; }\n", ""},
		{"local stays an integer", "function main(): i32 { let t = (1, 2); let j = if (true) { t } else { (3.5, 4) }; let a: u8 = t.0; let z: f64 = j.0; return 0; }\n", ""},
		{"float literal parts stay open", "function main(): i32 { let p = if (true) { (0.5, 1) } else { (2.5, 2) }; let z: f32 = p.0; return 0; }\n", ""},
		{"enum local payload", "function main(): i32 { let o = Some(2); let j = if (true) { o } else { Some(2.5) }; let z: Option[f32] = j; return 0; }\n", ""},
		{"enum local tuple payload", "function main(): i32 { let o = Some((1, 2)); let j = if (true) { o } else { Some((0.5, 3)) }; let z: Option[(f32, i32)] = j; return 0; }\n", ""},
		{"user enum local payload", "enum Two[A, B] { Both(A, B), Neither }\nfunction main(): i32 { let p = Two.Both(3, 4); let j = match (2) { 1 => Two.Both(0.5, 1), _ => p }; let z: Two[f32, i32] = j; return 0; }\n", ""},
		{"enum local stays an integer", "function main(): i32 { let o = Some((1, 2)); let j = if (true) { o } else { Some((0.5, 3)) }; let a: u8 = match (o) { Some(t) => t.0, None => 0 }; let z: Option[(f64, i32)] = j; return 0; }\n", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A value if or match whose branches are each a composite literal settles
// at its first use.
func TestCompositeLiteralBranchesSettleAtFirstUse(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"tuple", "function main(): i32 { let j = if (true) { (1.5, 2) } else { (0.5, 3) }; let z: (f32, i32) = j; return 0; }\n", ""},
		{"array", "function main(): i32 { let a = if (true) { [1, 2] } else { [3] }; let z: u8[] = a; return 0; }\n", ""},
		{"constructor", "function main(): i32 { let j = if (true) { Some((1, 2)) } else { None }; let z: Option[(u8, i32)] = j; return 0; }\n", ""},
		{"match on a literal", "function main(): i32 { let a = match (1) { 1 => [[1, 2]], _ => [[3]] }; let z: u8[][] = a; return 0; }\n", ""},
		{"block", "function main(): i32 { let a = { (1, 2) }; let z: (u8, u8) = a; return 0; }\n", ""},
		{"first use checks each literal", "function main(): i32 { let a = if (true) { (1, 2) } else { (300, 3) }; let z: (u8, i32) = a; return 0; }\n", "E047"},
		{"settles once", "function main(): i32 { let j = if (true) { Some(1) } else { None }; let z: Option[u8] = j; let y: Option[u16] = j; return 0; }\n", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A second check of the same tree is what monomorph does for a generic
// program, so each program is checked twice.
func TestLiteralPartsOfACompositeSettleAtFirstUse(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"int and float branches", "struct Q[T] { x: T }\nfunction main(): i32 { let p = if (true) { 1 } else { 2.5 }; let z: f32 = p; return 0; }\n", ""},
		{"int and float arms", "struct Q[T] { x: T }\nfunction main(): i32 { let p = match (2) { 1 => 1, _ => 2.5 }; let z: f32 = p; return 0; }\n", ""},
		{"constructors in an array", "function main(): i32 { let a = [Some(1), None]; let z: Option[u8][] = a; return 0; }\n", ""},
		{"constructor in a tuple", "function main(): i32 { let t = (Some(1), 2); let z: (Option[u8], i64) = t; return 0; }\n", ""},
		{"struct literals in an array", "struct P[T] { x: T }\nfunction main(): i32 { let a = [P { x: 1 }, P { x: 2 }]; let z: P[u8][] = a; return 0; }\n", ""},
		{"int and float struct branches", "struct P[T] { x: T }\nfunction main(): i32 { let p = if (true) { P { x: 1 } } else { P { x: 0.5 } }; let z: P[f32] = p; return 0; }\n", ""},
		{"int and float struct literals in an array", "struct P[T] { x: T }\nfunction main(): i32 { let a = [P { x: 1 }, P { x: 0.5 }]; let z: P[f32][] = a; return 0; }\n", ""},
		{"first use checks a struct field", "struct P[T] { x: T }\nfunction main(): i32 { let a = [P { x: 300 }, P { x: 2 }]; let z: P[u8][] = a; return 0; }\n", "E047"},
		{"constructors settle once", "function main(): i32 { let a = [Some(1), None]; let z: Option[u8][] = a; let y: Option[u16][] = a; return 0; }\n", "E003"},
		{"if let of int and float branches", "function main(): i32 { let o = Some(1); let q = if let Some(v) = o { 1 } else { 0.5 }; let z: f32 = q; return 0; }\n", ""},
		{"if let of struct branches", "struct P[T] { x: T }\nfunction main(): i32 { let o = Some(1); let p = if let Some(v) = o { P { x: 1 } } else { P { x: 0.5 } }; let w: P[f32] = p; return 0; }\n", ""},
		{"if let of tuple branches", "function main(): i32 { let o = Some(1); let t = if let Some(v) = o { (1, 1) } else { (0.5, 2) }; let y: (f32, u8) = t; return 0; }\n", ""},
		{"if let of array branches", "function main(): i32 { let o = Some(1); let a = if let Some(v) = o { [255] } else { [1, 2] }; let z: u8[] = a; return 0; }\n", ""},
		{"struct branches in arrays", "struct P[T] { x: T }\nfunction main(): i32 { let n = 3; let a: P[f32][] = if (n > 1) { [P { x: 1 }] } else { [P { x: 0.5 }] }; let q = if (n > 1) { [P { x: 1 }] } else { [P { x: 0.5 }] }; let z: P[f32][] = q; return 0; }\n", ""},
		{"struct branches in tuples", "struct P[T] { x: T }\nfunction main(): i32 { let n = 3; let t: (P[f32], i32) = if (n > 1) { (P { x: 1 }, 1) } else { (P { x: 0.5 }, 2) }; return 0; }\n", ""},
		{"struct branches with a wide integer", "struct P[T] { x: T }\nfunction main(): i32 { let n = 3; let q: P[i64][] = if (n > 1) { [P { x: 1 }] } else { [P { x: 3000000000 }] }; return 0; }\n", ""},
		{"else if let chain of int literals", "function main(): i32 { let o = Some(1); let q: f32 = if let Some(v) = o { 16777217 } else if let None = o { 1 } else { 2 }; return 0; }\n", ""},
		{"else if let chain of int and float literals", "function main(): i32 { let o = Some(1); let r = if let Some(v) = o { 16777217 } else if let None = o { 0.5 } else { 2 }; let z: f32 = r; return 0; }\n", ""},
		{"if let value in a match arm", "function main(): i32 { let o = Some(1); let q: f32 = match (o) { None => 1, Some(v) => if let Some(w) = o { 16777217 } else { 2 } }; return 0; }\n", ""},
		{"else if let chain of struct literals", "struct P[T] { x: T }\nfunction main(): i32 { let o = Some(1); let q: P[i64] = if let Some(v) = o { P { x: 1 } } else if let None = o { P { x: 3000000000 } } else { P { x: 3 } }; let r: P[f32] = if let Some(v) = o { P { x: 1 } } else if let None = o { P { x: 2 } } else { P { x: 3 } }; return 0; }\n", ""},
		{"else if let chain of struct literals checks a field", "struct P[T] { x: T }\nfunction main(): i32 { let o = Some(1); let q: P[i32] = if let Some(v) = o { P { x: 1 } } else if let None = o { P { x: 3000000000 } } else { P { x: 3 } }; return 0; }\n", "E047"},
		{"composite locals in an if let", "struct P[T] { x: T }\nfunction main(): i32 { let o = Some(1); let p = P { x: 5 }; let q: P[i64] = if let Some(v) = o { p } else { P { x: 3 } }; let t = (5, 6); let u: (i64, u8) = if let Some(v) = o { t } else { (1, 2) }; let a = [5]; let b: i64[] = if let Some(v) = o { a } else if let None = o { [1] } else { [2] }; return 0; }\n", ""},
		{"a composite local in an if let settles once", "struct P[T] { x: T }\nfunction main(): i32 { let o = Some(1); let p = P { x: 5 }; let q: P[i64] = if let Some(v) = o { p } else { P { x: 3 } }; let r: P[i32] = p; return 0; }\n", "E003"},
		{"else if let chain of a typed binding", "function main(): i32 { let o: Option[i32] = Some(1); let q: f32 = if let None = o { 1 } else if let Some(v) = o { v } else { 3 }; return 0; }\n", "E003"},
		{"constructor branches with a wide literal", "function main(): i32 { let c = true; let q = if (c) { Some(5) } else { Some(3000000000) }; let r = if (c) { Some(3000000000) } else { None }; let k = if (c) { Ok(3000000000) } else { Err(\"e\") }; return 0; }\n", ""},
		{"constructors in an array with a wide literal", "function main(): i32 { let a = [Some(5), Some(3000000000)]; return 0; }\n", ""},
		{"a declared instance checks a wide constructor branch", "function main(): i32 { let c = true; let q: Option[i32] = if (c) { Some(5) } else { Some(3000000000) }; return 0; }\n", "E047"},
		{"nested generic call", "struct W[T] { v: T }\nfunction h[T](x: T): W[T] { return W { v: x }; }\nfunction main(): i32 { let w = h(h(1)); let z: W[u8] = w; return 0; }\n", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			prog, err := parser.Parse(test.src)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			_, err = Check(prog)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
			if err != nil {
				return
			}
			if _, err := Check(prog); err != nil {
				t.Fatalf("second check: %v", err)
			}
		})
	}
}

// A place does not make a type argument of a struct literal local a float.
// The local keeps its integer type, so the branches differ.
func TestStructLiteralLocalStaysAnIntegerStruct(t *testing.T) {
	const p = "struct P[T] { x: T }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"match", "let o = Some(1); let p = P { x: 2 }; let q: P[f32] = match (o) { Some(v) => p, None => P { x: 3 } };", "E031,E003"},
		{"if", "let c = true; let p = P { x: 2 }; let q: P[f32] = if (c) { p } else { P { x: 3 } };", "E031,E003"},
		{"literal first", "let c = true; let p = P { x: 2 }; let q: P[f32] = if (c) { P { x: 3 } } else { p };", "E031,E003"},
		{"float literal branch", "let c = true; let p = P { x: 2 }; let q = if (c) { p } else { P { x: 0.5 } };", "E031"},
		{"wide literal branch", "let c = true; let p = P { x: 5 }; let q: P[f32] = if (c) { p } else { P { x: 3000000000 } }; let r: P[i64] = p;", "E031,E003"},
		{"float local", "let c = true; let p = P { x: 2.5 }; let q: P[f32] = if (c) { P { x: 3 } } else { p }; let r: P[f32] = p;", ""},
		{"integer place", "let c = true; let p = P { x: 2 }; let q: P[i64] = if (c) { P { x: 3 } } else { p }; let r: P[u8] = p;", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, p+"function main(): void { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// A struct literal branch follows the width that the struct literal local of
// the other branch settles to, and so does the local that the value fills.
func TestStructLiteralBranchFollowsItsLinkedLocal(t *testing.T) {
	const p = "struct P[T] { x: T }\n"
	for _, test := range []struct {
		name, body, codes string
	}{
		{"if", "let c = true; let p = P { x: 5 }; let q = if (c) { P { x: 3 } } else { p }; let r: P[u8] = p; let s: P[u8] = q;", ""},
		{"match", "let o = Some(1); let p = P { x: 5 }; let q = match (o) { Some(v) => P { x: 3 }, None => p }; let r: P[u8] = p; let s: P[u8] = q;", ""},
		{"literal does not fit", "let c = true; let p = P { x: 5 }; let q = if (c) { P { x: 300 } } else { p }; let r: P[u8] = p;", "E047"},
		{"value settles first", "let c = true; let p = P { x: 5 }; let q = if (c) { P { x: 3 } } else { p }; let r: P[i64] = q; let s: P[u8] = p;", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, p+"function main(): void { "+test.body+" }\n")
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

// An array element that reads an integer literal local, or a part of one,
// has the type of the local. A float element beside it does not fit. The
// branches of an if read the local as a float.
func TestArrayElementKeepsAnIntegerLocal(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"tuple local before a float literal", "function main(): i32 { let t = (1, 2); let a = [t, (2.5, 3)]; let u: u8 = t.0; return 0; }\n", "E034"},
		{"tuple local after a float literal", "function main(): i32 { let t = (1, 2); let a = [(2.5, 3), t]; let u: u8 = t.0; return 0; }\n", "E034"},
		{"tuple local beside a typed float", "function main(): i32 { let y: f64 = 2.5; let t = (1, 2); let a = [t, (y, 3)]; let u: u8 = t.0; return 0; }\n", "E034"},
		{"nested tuple local", "function main(): i32 { let t = (1, (2, 3)); let a = [t, (2.5, (3, 4.5))]; let u: u8 = t.1.1; return 0; }\n", "E034"},
		{"enum local beside a float literal", "function main(): i32 { let o = Some(1); let a = [o, Some(2.5)]; let u: u8 = match (o) { Some(v) => v, None => 0 }; return 0; }\n", "E034"},
		{"enum local beside a typed float", "function main(): i32 { let y: f64 = 2.5; let o = Some(1); let a = [Some(y), o]; let u: u8 = match (o) { Some(v) => v, None => 0 }; return 0; }\n", "E034"},
		{"error local with an open type", "function main(): i32 { let o = Err(1); let a = [o, Err(2.5)]; return 0; }\n", "E034"},
		{"open value before the local", "function main(): i32 { let o = Some(1); let a = [None, o, Some(2.5)]; return 0; }\n", "E034"},
		{"integer literals beside a float literal", "function main(): i32 { let a = [(5, 1), (2.5, 3)]; let b = [Some(1), None, Some(2.5)]; let y: f32 = a[0].0; let z: Option[f32][] = b; return 0; }\n", ""},
		{"array local", "function main(): i32 { let x = [1, 2]; let a = [x, [2.5]]; return 0; }\n", "E034"},
		{"array local after a float", "function main(): i32 { let y: f64 = 2.5; let x = [1, 2]; let a = [[y], x]; return 0; }\n", "E034"},
		{"struct local", "struct Box[T] { v: T }\nfunction main(): i32 { let x = Box { v: 1 }; let a = [x, Box { v: 2.5 }]; return 0; }\n", "E034"},
		{"tuple local with an array part", "function main(): i32 { let m = (1, [2]); let a = [m, (1, [2.5])]; return 0; }\n", "E034"},
		{"if branch tuple local beside a float literal", "function main(): i32 { let t = (1, 2); let j = if (true) { t } else { (2.5, 3) }; return 0; }\n", ""},
		{"if branch enum local beside a float literal", "function main(): i32 { let o = Some(1); let j = if (true) { o } else { Some(2.5) }; return 0; }\n", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}

func TestJoinOfAPartOfALiteralLocal(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"array element of a tuple array local", "function main(): i32 { let p = [(1, 2)]; let q = [p[0], (2.5, 3)]; let u: u8 = p[0].0; return 0; }\n", "E034"},
		{"if branch element of a tuple array local", "function main(): i32 { let p = [(1, 2)]; let q = if (true) { p[0] } else { (2.5, 3) }; let u: u8 = p[0].0; let z: f64 = q.0; return 0; }\n", ""},
		{"array part of a tuple local", "function main(): i32 { let t = ((1, 2), 3); let q = [t.0, (2.5, 3)]; let u: u8 = t.0.0; return 0; }\n", "E034"},
		{"match branch part of a tuple local", "function main(): i32 { let t = ((1, 2), 3); let q = match (1) { 1 => t.0, _ => (2.5, 3) }; let u: u8 = t.0.0; return 0; }\n", ""},
		{"array field of a struct local", "struct Box[T] { v: T }\nfunction main(): i32 { let b = Box { v: (1, 2) }; let q = [b.v, (2.5, 3)]; let u: u8 = b.v.0; return 0; }\n", "E034"},
		{"array element beside a typed float", "function main(): i32 { let y: f64 = 2.5; let p = [(1, 2)]; let q = [p[0], (y, 3)]; let u: u8 = p[0].0; return 0; }\n", "E034"},
		{"if branch field beside a typed float", "struct Box[T] { v: T }\nfunction main(): i32 { let y: f64 = 2.5; let b = Box { v: (1, 2) }; let q = if (true) { b.v } else { (y, 3) }; let u: u8 = b.v.0; return 0; }\n", ""},
		{"array element of an enum array local", "function main(): i32 { let p = [Some(1)]; let q = [p[0], Some(2.5)]; let u: u8 = match (p[0]) { Some(v) => v, None => 0 }; return 0; }\n", "E034"},
		{"enum element beside a typed float", "function main(): i32 { let y: f64 = 2.5; let p = [Some(1)]; let q = [p[0], Some(y)]; let u: u8 = match (p[0]) { Some(v) => v, None => 0 }; return 0; }\n", "E034"},
		{"if branch enum element beside a typed float", "function main(): i32 { let y: f64 = 2.5; let p = [Some(1)]; let q = if (true) { p[0] } else { Some(y) }; let u: u8 = match (p[0]) { Some(v) => v, None => 0 }; return 0; }\n", ""},
		{"scalar local in a tuple beside a typed float", "function main(): i32 { let y: f64 = 2.5; let x = 4; let q = if (true) { (x, 1) } else { (y, 2) }; let u: u8 = x; return 0; }\n", ""},
		{"scalar local in a constructor beside a typed float", "function main(): i32 { let y: f64 = 2.5; let x = 4; let q = [Some(x), Some(y)]; let u: u8 = x; return 0; }\n", "E034"},
		{"scalar local beside a typed float", "function main(): i32 { let y: f64 = 2.5; let x = 4; let q = [x, y]; return 0; }\n", "E034"},
		{"array element of an array array local", "function main(): i32 { let p = [[1]]; let q = [p[0], [2.5]]; return 0; }\n", "E034"},
		{"array literal of a tuple local", "function main(): i32 { let t = (1, 2); let q = [[t], [(2.5, 3)]]; return 0; }\n", "E034"},
		{"array literal of an array local", "function main(): i32 { let x = [1, 2]; let q = [[x], [[2.5]]]; return 0; }\n", "E034"},
		{"if branch array literal of an array local", "function main(): i32 { let x = [1, 2]; let q = if (true) { [x] } else { [[2.5]] }; return 0; }\n", "E031"},
		{"match branch array literal of a tuple local", "function main(): i32 { let t = (1, 2); let q = match (1) { 1 => [(2.5, 3)], _ => [t] }; return 0; }\n", "E031"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkTwice(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}
