package e2ecompiler

import "testing"

// The integer literal that a lambda returns takes the float of a literal
// receiver, such as `Some(3.5)`. The result of the call then is a typed float.
func TestSelfHostCheckLambdaBesideAFloatReceiverAgreesWithGo(t *testing.T) {
	before := `import "std/option";
enum Opt[T] { Yes(T), No }
struct W[T] { v: T }
function (w: W[T]) or(f: () => T): T { f() }
function (o: Opt[T]) un(b: T): T { b }
function (o: Opt[T]) fn(f: () => T): T { f() }
function two[T](a: Option[T], f: () => T): T { a.unwrap_or_else(f) }
function main(): i32 {
  `
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		`let q = Some(3.5).unwrap_or_else(() => 4) + 1;`,
		`let q = 1 + Some(3.5).unwrap_or_else(() => 4);`,
		`let q = Some(3.5).unwrap_or_else(() => 4) == 1;`,
		`let q = 1 < Some(3.5).unwrap_or_else(() => 4);`,
		`let q = Yes(3.5).fn(() => 4) + 1;`,
		`let q = Yes(3.5).fn(() => 4) * 2 + 1;`,
		`let q = -Yes(3.5).fn(() => 4) + 1;`,
		`let q: f32 = Yes(3.5).fn(() => 4) + 1;`,
		`let q = Yes(3.5).fn(() => 4); let r: f32 = q;`,
		`let q = Yes(3.5).fn(() => 4) + 1.5; let r: f32 = q;`,
		`let m = Yes(3.5); let q = m.fn(() => 4) + 1;`,
		`let m = Yes(3.5); let q = m.fn(() => 4) + 1; let r: f32 = q;`,
		`let z: f32 = 1; let q = Yes(3.5).fn(() => 4) + z;`,
		`let z: f32 = 1; let q = Yes(3.5).fn(() => z) + 1;`,
		`let z: f64 = 1; let q = Yes(3.5).fn(() => z) + 1;`,
		`let z: f32 = 1; let q = Yes(3.5).fn(() => z); let r: f64 = q;`,
		`let q = Yes(3.5).fn(() => 4) + 1; let r: f64 = q;`,
		`let q: i32 = Yes(3.5).fn(() => 4) + 1;`,
		`let q = Some(3.5).map((x: f64) => 4) == Some(1);`,
		`let q = Yes(3.5).un(4) + 1;`,
		`let f = (): f32 => 1; let q = Yes(3.5).fn(f) + 1;`,
		`print(Yes(3.5).fn(() => 4));`,
		`print(f"{W { v: 3.5 }.or(() => 4)}");`,
		`let q = W { v: 3.5 }.or(() => 4) / 8 + 1;`,
		`let q: f32 = W { v: 3.5 }.or(() => 4) / 8;`,
		`let z: f64 = 1; let q = Yes(3.5).fn(() => 4) + z;`,
		`let q = Yes(3.5).fn(() => 4) as f32;`,
		`let q = Yes(3).fn(() => 4) + 1.5;`,
		`let q = W { v: 3 }.or(() => 4) + 1; let r: u8 = q;`,
		`let q: u8 = W { v: 3.5 }.or(() => 4);`,
	})
}
