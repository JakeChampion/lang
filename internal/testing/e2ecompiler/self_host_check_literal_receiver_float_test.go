package e2ecompiler

import "testing"

// A float literal and an integer literal that bind one type parameter make it
// a float: in a receiver, in a part of a composite, or in the result of a
// lambda. An integer destination then refuses the value with one error (#22380).
func TestSelfHostCheckLiteralReceiverBesideFloatAgreesWithGo(t *testing.T) {
	before := `import "std/option";
struct W[T] { v: T }
function (w: W[T]) or(f: () => T): T { if true { w.v } else { f() } }
function (w: W[T]) or_value(f: T): T { if true { w.v } else { f } }
function two[T](a: Option[T], f: () => T): T { a.unwrap_or_else(f) }
function id[T](x: T): T { x }
function main(): i32 {
  let x: i32 = 3;
  let z: f32 = 3.5;
  `
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		`let q: u8 = Some(3).unwrap_or_else(() => 4);`,
		`let q: u8 = W { v: 3 }.or(() => 4);`,
		`let q: u8 = Some(3).unwrap_or_else(() => 4.5);`,
		`let q: u8 = Some(3.5).unwrap_or_else(() => 4);`,
		`let q: u8 = W { v: 3.5 }.or(() => 4);`,
		`let q: u8 = two(Some(3.5), () => 4);`,
		`let q: f64 = Some(3.5).unwrap_or_else(() => 4);`,
		`let q: f32 = two(Some(3.5), () => 4);`,
		`let q: f32 = two(Some(z), () => 4);`,
		`let q = Some(3.5).unwrap_or_else(() => 4);`,
		`let q = two(Some(3.5), () => 4);`,
		`let q = two(Some(3.5), () => -4);`,
		`let q = two(Some(3.5), () => "s");`,
		`let q = id(two(Some(3.5), () => 4));`,
		`let q = if x > 2 { two(Some(3.5), () => 4) } else { 2.5 };`,
		`let q: u8 = Some((3.5, 1)).unwrap_or((4, 1)).0;`,
		`let q: (u8, i32) = Some((3.5, 1)).unwrap_or((4, 1));`,
		`let q = Some((3.5, x)).unwrap_or((4, 1));`,
		`let q: f32 = Some((3.5, 1)).unwrap_or((4, 1)).0;`,
		`let q: u8 = Some([3.5]).unwrap_or([4])[0];`,
		`let q: u8[] = Some([3.5]).unwrap_or([4]);`,
		`let q = Some([3.5]).unwrap_or([4]);`,
		`let q: u8 = Some(3).unwrap_or(4.5);`,
		`let q: u8 = Some(3).unwrap_or(-4.5);`,
		`let q: u8 = Some(3).unwrap_or(id(4.5));`,
		`let q: u8 = W { v: 3 }.or_value(4.5);`,
		`let q: i32 = Some(3).unwrap_or(4.5);`,
		`let q: f32 = Some(3).unwrap_or(4.5);`,
		`let q = Some(3).unwrap_or(4.5);`,
		`let q = Some(x).unwrap_or(4.5);`,
		`let q = Some(3).unwrap_or("s");`,
		`let q: u8 = Some((3.5, 1).0).unwrap_or(4);`,
		`let q: u8 = Some((3, 1).0).unwrap_or(4.5);`,
		`let q: u8 = Some([3.5][0]).unwrap_or(4.5);`,
		`let m = 4.5; let q: u8 = Some(3).unwrap_or(m);`,
		`let m = 4.5; let q = Some(3).unwrap_or(m);`,
	})
}
