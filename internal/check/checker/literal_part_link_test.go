package checker

import "testing"

// A copy of a literal part, or a pattern name bound to one, shares the width
// of its first use with the part.
func TestLiteralPartSharesItsFirstUse(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"tuple part copy", "function main(): i32 { let t = (1, 2); let y = t.0; let z: u8 = y; let d: (i64, i32) = t; return 0; }\n", "E003"},
		{"array element copy", "function main(): i32 { let a = [1]; let y = a[0]; let z: u8 = y; let d: i64[] = a; return 0; }\n", "E003"},
		{"nested element copy", "function main(): i32 { let a = [[1, 2], [3]]; let y = a[1][0]; let z: u8 = y; let d: i64[][] = a; return 0; }\n", "E003"},
		{"tuple match name", "function main(): i32 { let t = (1, 2); let x: u8 = 2; let y = match (t) { (p, q) => p + x }; let d: (i64, i32) = t; return 0; }\n", "E003"},
		{"nested tuple match name", "function main(): i32 { let t = ((1, 2), 3); let x: u8 = 2; let y = match (t) { ((p, q), r) => p + x }; let d: ((i64, i32), i32) = t; return 0; }\n", "E003"},
		{"float tuple match name", "function main(): i32 { let t = (1.5, 2); let x: f32 = 2.0; let y = match (t) { (p, q) => p + x }; let d: (f64, i32) = t; return 0; }\n", "E003"},
		{"tuple destructure name", "function main(): i32 { let t = (1, 2); let x: u8 = 2; let (p, q) = t; let y = p + x; let d: (i64, i32) = t; return 0; }\n", "E003"},
		{"float tuple destructure name", "function main(): i32 { let t = (1.5, 2); let x: f32 = 2.0; let (p, q) = t; let y = p + x; let d: (f64, i32) = t; return 0; }\n", "E003"},
		{"part used at its own width", "function main(): i32 { let t = (1, 2); let (p, q) = t; let z: u8 = p; let d: (u8, i32) = t; return 0; }\n", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}
