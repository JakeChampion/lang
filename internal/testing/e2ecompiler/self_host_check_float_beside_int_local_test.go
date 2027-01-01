package e2ecompiler

import "testing"

// A local of integer literals does not become a float beside a float argument.
// A float call takes its width through an operator with an integer literal.
func TestSelfHostCheckFloatBesideAnIntegerLocalAgreesWithGo(t *testing.T) {
	before := `import "std/option";
struct W[T] { v: T }
function (w: W[T]) or(d: T): T { w.v }
function two[T](a: Option[T], f: () => T): T { a.unwrap_or_else(f) }
function none(): bool { false }
function main(): i32 {
  `
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		`let m = Some(3); let z: f32 = 2.5; let q = m.unwrap_or(z);`,
		`let m = Some(3); let z: f32 = 2.5; m.unwrap_or(z);`,
		`let m = Some(3); let z: f32 = 2.5; if none() { let q = m.unwrap_or(z); }`,
		`let m = 3; let z: f32 = 2.5; let q = Some(m).unwrap_or(z);`,
		`let m = Some(3); let z = 4.5; let q = m.unwrap_or_else(() => z);`,
		`let m = Some(3); let z: f64 = 4.5; let q = m.unwrap_or_else(() => z);`,
		`let m = Some(3); let f = () => 4.5; let q = m.unwrap_or_else(f);`,
		`let w = W { v: 3 }; let z: f32 = 2.5; let q = w.or(z);`,
		`let w = W { v: 3 }; let q = w.or(2.5);`,
		`let w = W { v: 3 }; let b: i32 = w.v; let q = w.or(2.5);`,
		`let m = Some(3); let q = two(m, () => 4.5);`,
		`let m = Some(3); let q = two(m, () => 4.5); let r: i32 = 1;`,
		`let m = Some(3); let q = two(m, () => if none() { 4.5 } else { 2 });`,
		`let m = Some(3); let z: u8 = 2; let q = m.unwrap_or(z); let r: Option[u8] = m;`,
		`let w = W { v: 3 }; let z: i64 = 2; let q = w.or(z); let r: W[i64] = w;`,
		`let w = W { v: 3.5 }; let z: f32 = 2.5; let q = w.or(z); let r: W[f32] = w;`,
		`let q = W { v: 3 }.or(2.5);`,
		`let q: f32 = two(Some(3.5), () => 4.5) / 2;`,
		`let q: f32 = two(Some(3.5), () => 4.5) + 1;`,
		`let q: f32 = 1 + two(Some(3.5), () => 4.5);`,
		`let q: f32 = 2 * two(Some(3.5), () => 4.5) / 2;`,
		`let q: f32 = 1 + 2 + two(Some(3.5), () => 4.5);`,
		`let q: f32[] = [two(Some(3.5), () => 4.5) / 2];`,
		`let q: i32 = two(Some(3.5), () => 4.5) / 2;`,
	})
}
