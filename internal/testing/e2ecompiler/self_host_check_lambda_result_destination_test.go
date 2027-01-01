package e2ecompiler

import "testing"

// The literals in the result of a lambda argument take the type that the call
// settles: a float of 32 bits, or the parts of a composite (#22417).
func TestSelfHostCheckLambdaResultTakesTheDestinationAgreesWithGo(t *testing.T) {
	before := `import "std/option";
struct W[T] { v: T }
function (w: W[T]) or(f: () => T): T { if true { w.v } else { f() } }
function two[T](a: Option[T], f: () => T): T { a.unwrap_or_else(f) }
function main(): i32 {
  `
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		`let q: (u8, i32) = Some((3, 1)).unwrap_or_else(() => (4, 1));`,
		`let q: (u8, i32) = two(Some((3, 1)), () => (4, 1));`,
		`let q: (u8, i32) = two(Some((3, 1)), () => (400, 1));`,
		`let q: (f32, i32) = two(Some((3.5, 1)), () => (4.5, 1));`,
		`let q: (f64, i32) = two(Some((3.5, 1)), () => (4, 1));`,
		`let q: (i64, i32) = two(Some((3, 1)), () => (5000000000, 1));`,
		`let q: u8[] = two(Some([3, 1]), () => [4]);`,
		`let q: u8[] = Some([3, 1]).unwrap_or_else(() => [4]);`,
		`let q: u8[] = Some([3, 1]).unwrap_or_else(() => []);`,
		`let q: W[u8] = two(Some(W { v: 3 }), () => W { v: 4 });`,
		`let q: Option[u8] = two(Some(Some(3)), () => Some(4));`,
		`let q: (u8, i32) = two(Some((3, 1)), () => { if true { return (4, 1); } return (5, 1); });`,
		`let q: (u8, string) = two(Some((3, "a")), () => (4, "b"));`,
		`let a: u8 = 2; let q = two(Some((a, 1)), () => (4, 1));`,
		`let a: u8 = 2; let q = Some((a, 1)).unwrap_or_else(() => (4, 1));`,
		`let q = two(Some((3, 1)), () => (4, 1));`,
		`let q = two(Some((3.5, 1)), () => (4, 1));`,
		`let q: (u8, i32) = W { v: (3, 1) }.or(() => (4, 1));`,
		`let q: f32 = Some(3.5).unwrap_or_else(() => 4.5);`,
		`let q: f32 = Some(3.5).unwrap_or_else(() => 4);`,
		`let q: f32 = Some(3).unwrap_or_else(() => 4);`,
		`let q: f32 = W { v: 3.5 }.or(() => 4.5);`,
		`let q: f32 = two(Some(3), () => 4);`,
		`let q = W { v: 3 }.or(() => 4.5);`,
		`let q = (two(Some(3.5), () => 4), 1);`,
		`let q = [two(Some(3.5), () => 4)];`,
		`let m = Some(3.5); let q = m.unwrap_or_else(() => 4);`,
		`let m = Some(3.5); let q = two(m, () => 4);`,
		`let q: (u8, bool) = two(Some((3, true)), () => (4, false));`,
		`let q: u8[] = [two(Some(3.5), () => 4.0)];`,
		`let q: u8[] = [two(Some(3.5), () => 4)];`,
		`let q: u8[] = [1, two(Some(3.5), () => 4.0)];`,
		`let q: u8[][] = [[two(Some(3.5), () => 4.0)]];`,
		`let q: i32[] = [two(Some(3.5), () => 4.0)];`,
		`let q: u8[] = [Some(3.5).unwrap_or_else(() => 4)];`,
		`let q: Option[u8] = Some(two(Some(3.5), () => 4.0));`,
		`let q: f32[] = [two(Some(3.5), () => 4)];`,
	})
}
