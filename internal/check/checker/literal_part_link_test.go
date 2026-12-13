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

// A method call on a literal part, such as the `to_string` that `print`
// calls, does not settle the part. The method takes the width that the part
// settles to, as it does for a scalar literal local.
func TestLiteralPartReceiverTakesItsLaterWidth(t *testing.T) {
	for _, test := range []struct {
		name, src, codes string
	}{
		{"struct field printed", "struct P[T] { x: T }\nfunction main(): i32 { let p = P { x: 5 }; print(p.x); let r: P[i64] = p; return 0; }\n", ""},
		{"tuple part printed", "function main(): i32 { let t = (5, 1); print(t.0); let r: (i64, i32) = t; return 0; }\n", ""},
		{"tuple part method", "function main(): i32 { let t = (5, 1); let s = t.0.to_string(); let r: (i64, i32) = t; return 0; }\n", ""},
		{"array element printed", "function main(): i32 { let a = [5, 6]; print(a[0]); let r: i64[] = a; return 0; }\n", ""},
		{"float part printed", "function main(): i32 { let t = (1.5, 2); print(t.0); let r: (f32, i32) = t; return 0; }\n", ""},
		{"printed part then wide branch", "function main(): i32 { let c = true; let t = (5, 1); print(t.0); let q = if (c) { t } else { (3000000000, 1) }; return 0; }\n", ""},
		{"printed part settles once", "struct P[T] { x: T }\nfunction main(): i32 { let p = P { x: 5 }; print(p.x); let r: P[i64] = p; let w: P[u8] = p; return 0; }\n", "E003"},
		{"typed argument settles a part", "struct P[T] { x: T }\nfunction f(n: i32): i32 { return n; }\nfunction main(): i32 { let p = P { x: 5 }; f(p.x); let r: P[i64] = p; return 0; }\n", "E003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkSource(t, test.src)
			if got := errCodes(err); got != test.codes {
				t.Fatalf("want codes %q, got %q: %v", test.codes, got, err)
			}
		})
	}
}
