package checker

import "testing"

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

// A float part of a tuple or enum branch that reads an integer literal local
// is an f64.
func TestFloatBranchPartReadsAnIntegerLocalAsAFloat(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"tuple literal part", "function main(): i32 { let n = 2; let p = if (true) { (n, 1) } else { (2.5, 2) }; let z: f32 = p.0; return 0; }\n", "E003"},
		{"tuple local part", "function main(): i32 { let t = (1, 2); let j = if (true) { t } else { (3.5, 4) }; let z: f32 = j.0; return 0; }\n", "E003"},
		{"payload", "function main(): i32 { let v = 2; let o = if (true) { Some(v) } else { Some(2.5) }; let z: Option[f32] = o; return 0; }\n", "E003"},
		{"local stays an integer", "function main(): i32 { let t = (1, 2); let j = if (true) { t } else { (3.5, 4) }; let a: u8 = t.0; let z: f64 = j.0; return 0; }\n", ""},
		{"float literal parts stay open", "function main(): i32 { let p = if (true) { (0.5, 1) } else { (2.5, 2) }; let z: f32 = p.0; return 0; }\n", ""},
		{"enum local payload", "function main(): i32 { let o = Some(2); let j = if (true) { o } else { Some(2.5) }; let z: Option[f32] = j; return 0; }\n", "E003"},
		{"enum local tuple payload", "function main(): i32 { let o = Some((1, 2)); let j = if (true) { o } else { Some((0.5, 3)) }; let z: Option[(f32, i32)] = j; return 0; }\n", "E003"},
		{"user enum local payload", "enum Two[A, B] { Both(A, B), Neither }\nfunction main(): i32 { let p = Two.Both(3, 4); let j = match (2) { 1 => Two.Both(0.5, 1), _ => p }; let z: Two[f32, i32] = j; return 0; }\n", "E003"},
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
