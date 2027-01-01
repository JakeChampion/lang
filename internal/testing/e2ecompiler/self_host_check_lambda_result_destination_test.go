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

// An array and arithmetic give their number type to a call with a lambda
// argument, as a destination does (#22417).
func TestSelfHostCheckLambdaCallInArrayAndArithmeticAgreesWithGo(t *testing.T) {
	before := `import "std/option";
function two[T](a: Option[T], f: () => T): T { a.unwrap_or_else(f) }
function main(): i32 {
  `
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		`let q: u8[] = [two(Some(3), () => 4)];`,
		`let q: u8[] = [Some(3).unwrap_or_else(() => 4)];`,
		`let q: u8[] = [Some(3).unwrap_or(4)];`,
		`let q: u8[] = [1, two(Some(3), () => 4)];`,
		`let q: u8[][] = [[two(Some(3), () => 4)]];`,
		`let q: f32[] = [two(Some(3.5), () => 4.5)];`,
		`let q: f32[] = [two(Some(3), () => 4)];`,
		`let q: Option[u8] = Some(two(Some(3), () => 4));`,
		`let q: (u8, i32) = (two(Some(3), () => 4), 1);`,
		`let q: u8[] = [two(Some(300), () => 4)];`,
		`let q: u8[] = [two(Some(3), () => 300)];`,
		`let q: (u8, i32)[] = [two(Some((3, 1)), () => (4, 1))];`,
		`let q = [two(Some(3), () => 4)]; let r: u8 = q[0];`,
		`let n: u8 = 1; let q = [n, two(Some(3), () => 4)];`,
		`let q: u8[] = [if true { two(Some(3), () => 4) } else { 2 }];`,
		`let q: u8 = two(Some(3), () => 4);`,
		`let q: f32[] = [1.5, two(Some(3), () => 4)];`,
		`let q: u8[] = [two(Some(3), () => { 4 })];`,
		`let k = 5; let q: u8[] = [two(Some(3), () => k)];`,
		`let k: u8 = 5; let q: u8[] = [two(Some(3), () => k)];`,
		`let k: i32 = 5; let q: u8[] = [two(Some(3), () => k)];`,
		`let m = Some(3); let q: u8[] = [two(m, () => 4)];`,
		`let m: Option[i32] = Some(3); let q: u8[] = [two(m, () => 4)];`,
		`let q: u8[] = [two(None, () => 4)];`,
		`let q: u8[] = [two(Some(3), () => 4) + 1];`,
		`let q: bool[] = [two(Some(3), () => 4)];`,
		`let q: Option[u8][] = [Some(two(Some(3), () => 4))];`,
		`let q: u8 = two(Some(3), () => 4) + 1;`,
		`let q: u8[] = [Some(3).unwrap_or(4) + 1];`,
		`let q: u8[] = [if true { two(Some(3), () => 4) } else { two(None, () => 5) }];`,
		`let n: u8 = 7; let q: u8[] = [n, two(Some(3), () => 4)];`,
		`let n: i32 = 7; let q: u8[] = [n, two(Some(3), () => 4)];`,
		`let n: u8 = 7; let q: i32[] = [n, two(Some(3), () => 4)];`,
		`let n: i32 = 7; let q: i64[] = [two(Some(3), () => 4), n];`,
		`let x = 3; let q: u8[] = [x, two(Some(3), () => 4)];`,
		`let q: u8 = 1 + two(Some(3), () => 4) * 2;`,
		`let q: u8 = two(Some(3), () => 4) + two(None, () => 5);`,
		`let n: u8 = 1; let q: u8 = two(Some(3), () => 4) + n;`,
		`let n: i32 = 1; let q: u8 = two(Some(3), () => 4) + n;`,
		`let q: u8 = two(Some(3), () => 4) + 300;`,
		`let q: u8 = two(Some(300), () => 4) + 1;`,
		`let q: u8 = two(Some(3), () => 4) + 1.5;`,
		`let q: u8 = -(two(Some(3), () => 4) + 1);`,
		`let q: (u8, i32) = (two(Some(3), () => 4) + 1, 2);`,
		`let q: Option[u8] = Some(two(Some(3), () => 4) + 1);`,
		`let q: f32 = two(Some(3.5), () => 4.5) + 1.5;`,
		`let q: bool = two(Some(3), () => 4) + 1;`,
		`let q: i64 = -two(Some(3), () => 4);`,
		`let q: i64[] = [-two(Some(3), () => 4)];`,
		`let q: i64[] = [-Some(3).unwrap_or(4)];`,
		`let n: i64 = 1; let q: i64[] = [n - two(Some(3), () => 4)];`,
		`let n: i64 = 1; let m: i32 = 2; let q: i64 = n * m + two(Some(3), () => 4);`,
		`let n: f32 = 1.5; let q: f32 = two(Some(3.5), () => 4.5) + n;`,
		`let n: f64 = 1.5; let q: f32 = two(Some(3.5), () => 4.5) + n;`,
		`let n: f32 = 1.5; let q: f32 = two(Some(3), () => 4) + n;`,
		`let q: f32[] = [two(Some(3.5), () => 4.5) + 1.5];`,
		`let q: u8 = two(Some(3), () => 4) % 2;`,
		`let n: u8 = 1; let q: u8 = two(Some(3), () => 4) << n;`,
	})
}
