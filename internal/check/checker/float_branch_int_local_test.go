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
