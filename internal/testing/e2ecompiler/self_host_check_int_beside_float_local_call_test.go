package e2ecompiler

import "testing"

// An integer literal beside a call that takes a float literal local has the type
// of that local. A call that takes only float literals gives it none.
func TestSelfHostCheckIntegerBesideACallOfAFloatLocalAgreesWithGo(t *testing.T) {
	before := `import "std/option";
struct W[T] { v: T }
function (w: W[T]) or(f: () => T): T { w.v }
function two[T](a: Option[T], f: () => T): T { a.unwrap_or_else(f) }
function main(): i32 {
  `
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		`let m = Some(3.5); let q = m.unwrap_or(4.5) + 1;`,
		`let m = Some(3.5); let q = 1 + m.unwrap_or(4.5);`,
		`let m = Some(3.5); let q = m.unwrap_or(4.5); let r = q + 1;`,
		`let m = Some(3.5); let q: f32 = m.unwrap_or(4.5) + 1;`,
		`let m = Some(3.5); let q: f64 = m.unwrap_or(4.5) + 1;`,
		`let m: Option[f64] = Some(3.5); let q = m.unwrap_or(4.5) + 1;`,
		`let m: Option[f32] = Some(3.5); let q = m.unwrap_or(4.5) + 1;`,
		`let m = Some(3.5); let q = m.unwrap_or(4.5) == 1;`,
		`let m = Some(3.5); let q = m.unwrap_or(4) + 1;`,
		`let m = Some(3.5); let q = m.unwrap_or(4.5) + 1 + 2;`,
		`let m = Some(3.5); let q = [m.unwrap_or(4.5) + 1];`,
		`let m = [3.5]; let q = m[0] + 1;`,
		`let m = W { v: 3.5 }; let q = m.v + 1;`,
		`let q = Some(3.5).unwrap_or(4.5) + 1;`,
		`let q = Some(3.5).unwrap_or(4) + 1;`,
		`let m = Some(3.5); let q = m.unwrap_or(4.5) + 1.5;`,
		`let z: f64 = 2.5; let m = Some(3.5); let q = m.unwrap_or(z) + 1;`,
		`let m = Some(3.5); let n = 1; let q = m.unwrap_or(4.5) + n;`,
		`let q = two(Some(3.5), () => 4.5) + 1;`,
		`let m = Some(3.5); let q = two(m, () => 4.5) + 1;`,
		`let m = 3.5; let q = Some(m).unwrap_or(4.5) + 1;`,
		`let m = 3.5; let q = two(Some(m), () => 4.5) + 1;`,
		`let m = Some(3.5); let q = Some(3.5).unwrap_or(m.unwrap_or(1.5)) + 1;`,
		`let m = Some(3.5); let q = m.or_else(() => Some(4.5)).unwrap_or(4.5) + 1;`,
		`let m = W { v: 3.5 }; let q = m.or(() => 4.5) + 1;`,
		`let m = Some(3.5); let q = m.unwrap_or(4.5) < 1;`,
		`let m = Some(3.5); let q = m.unwrap_or(4.5) % 2;`,
		`let m = Some(3.5); let q = (m.unwrap_or(4.5) + 1) * 2; let r: f32 = q;`,
		`let m = Some(3.5); let q = m.unwrap_or(4.5) + 1; let r: Option[f32] = m;`,
		`let m = Some(3.5); let q = -m.unwrap_or(4.5) + 1;`,
		`let m = 3.5; let q = m == 1;`,
		`let m = 3.5; let q = 1 == m;`,
		`let m = Some(3.5); let q = 1 == m.unwrap_or(4.5);`,
		`let m = Some(3.5); let q = m.unwrap_or(4.5) != 1;`,
		`let m = Some(3.5); let q = m.unwrap_or(4.5) == 5000000000;`,
		`let m = Some(3.5); let q = m.unwrap_or(4.5) + 5000000000;`,
		`let q = Some(3.5).unwrap_or(4.5) == 1;`,
		`let m = Some(3.5); let q = m == Some(1);`,
		`let m = Some(3.5); let q = Some(3.5).unwrap_or(m.unwrap_or(1.5)); let r = q + 1;`,
		`let z: f64 = 1.5; let q = Some(3.5).unwrap_or(z) + 1;`,
		`let m = Some(3.5); let q = Some(3.5).unwrap_or(m.unwrap_or(1.5)) + 1.5;`,
		`let m = Some(3.5); let n = 1; let q = m.unwrap_or(4.5) == n;`,
		`let m = 3.5; let n = 1; let q = m == n;`,
		`let m = Some(3.5); let q = m.unwrap_or(4.5) + 1; let r: f32 = q;`,
		`let m = Some(3.5); let q = m.unwrap_or(4.5) + 1; let r: i32 = q;`,
		`let m = Some(3.5); let q: i32 = m.unwrap_or(4.5) + 1;`,
		`let m = Some(3.5); let z: f32 = 1.0; let q = z == m.unwrap_or(4.5) + 1;`,
		`let m = Some(3); let q = m.unwrap_or(4) + 1.5;`,
	})
}
