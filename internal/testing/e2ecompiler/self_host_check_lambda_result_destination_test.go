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

// A literal that an i32 cannot hold also follows the type that the call
// settles, and so does a literal beside a local in the other argument.
func TestSelfHostCheckWideLambdaResultAgreesWithGo(t *testing.T) {
	before := `import "std/array";
import "std/option";
struct W[T] { v: T }
function (w: W[T]) or(f: () => T): T { if true { w.v } else { f() } }
function two[T](a: Option[T], f: () => T): T { a.unwrap_or_else(f) }
function id[T](x: T): T { x }
function main(): i32 {
  let x: i32 = 3;
  let y: u8 = 3; let z: f32 = 3.5;
  `
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		`let q = two(Some(3), () => 5000000000);`,
		`let q: i64 = two(Some(3), () => 5000000000);`,
		`let q: u64 = two(Some(3), () => 5000000000);`,
		`let q: u8 = two(Some(3), () => 5000000000);`,
		`let q: i32 = two(Some(3), () => 5000000000);`,
		`let q: f32 = two(Some(3), () => 5000000000);`,
		`let q: f64 = two(Some(3.5), () => 5000000000);`,
		`let q = two(Some(3.5), () => 5000000000);`,
		`let q = two(Some(z), () => 5000000000);`,
		`let q: u64 = two(Some(3), () => 5000000000) + 1;`,
		`let q: u64[] = [two(Some(3), () => 5000000000)];`,
		`let q = two(Some(3), () => 5000000000) + 1;`,
		`let q = [two(Some(3), () => 5000000000)];`,
		`let q = [1, two(Some(3), () => 5000000000)];`,
		`let q: u64 = Some(3).unwrap_or_else(() => 5000000000);`,
		`let q = Some(3).unwrap_or_else(() => 5000000000);`,
		`let q = Some(x).unwrap_or_else(() => 5000000000);`,
		`let q: u64 = two(Some(5000000000), () => 4);`,
		`let q = two(Some(5000000000), () => 4);`,
		`let m = Some(3); let q = two(m, () => 5000000000);`,
		`let m = Some(3); let q: u64 = two(m, () => 5000000000);`,
		`let q = two(Some(3), () => 5000000000); let r: i64 = q;`,
		`let q = two(Some(3), () => 5000000000); let r = q;`,
		`let f = () => 5000000000; let q = two(Some(3), f);`,
		`let f = () => 5000000000; let q: u64 = f();`,
		`let q = two(Some(3), () => -5000000000);`,
		`let q: u64 = two(Some(3), () => -5000000000);`,
		`let q = two(Some(3), () => if x > 1 { 4 } else { 5000000000 });`,
		`let q: u64 = two(Some(3), () => if x > 1 { 4 } else { 5000000000 });`,
		`let q = two(None, () => 5000000000);`,
		`let q: u64 = two(None, () => 5000000000);`,
		`let q = id(two(Some(3), () => 5000000000));`,
		`let q: u64 = id(two(Some(3), () => 5000000000));`,
		`let q = W { v: 3 }.or(() => 5000000000);`,
		`let q: u64 = W { v: 3 }.or(() => 5000000000);`,
		`print(two(Some(3), () => 5000000000));`,
		`print(two(Some(3), () => 5000000000).to_string());`,
		`let q = two(Some(3), () => 5000000000) > 4;`,
		`let q = (two(Some(3), () => 5000000000), 1);`,
		`let q: (u64, i32) = (two(Some(3), () => 5000000000), 1);`,
		`let m = Some(3); let q = two(m, () => 4);`,
		`let m = Some(3); let q: u8 = two(m, () => 4);`,
		`let m = Some(3); let q = two(m, () => 4); let r: Option[u8] = m;`,
		`let m = Some(3); let q = two(m, () => 4); let r: u8 = q;`,
		`let m = Some(3); let q = m.unwrap_or_else(() => 5000000000);`,
		`let m = Some(3); let q: u64 = m.unwrap_or_else(() => 5000000000);`,
		`let m = 3; let q = two(Some(m), () => 5000000000);`,
		`let m = 3; let q: u64 = two(Some(m), () => 5000000000);`,
		`let g = (f: () => u64): u64 => f(); let q = g(() => 5000000000);`,
		`let g = (f: () => i32): i32 => f(); let q = g(() => 5000000000);`,
		`let q = (() => 5000000000)();`,
		`let q: u64 = (() => 5000000000)();`,
		`let q = Some(3).map((v: i32) => 5000000000);`,
		`let q: Option[u64] = Some(3).map((v: i32) => 5000000000);`,
		`let q = Some(3).map((v: i32) => 5000000000).unwrap_or(4);`,
		`let q: Option[u8] = Some(3).map((v: i32) => 5);`,
		`let q: Option[u8] = Some(3).map((v: i32) => 500);`,
		`let q: Option[f32] = Some(3).map((v: i32) => 5);`,
		`let m = Some(3); let q: Option[u64] = m.map((v: i32) => 5000000000);`,
		`let q = [1, 2].map((v: i32) => 5000000000);`,
		`let q: u64[] = [1, 2].map((v: i32) => 5000000000);`,
		`let q = [1, 2].fold(0, (a: i64, b: i32) => 5000000000);`,
		`let q: u64 = [1, 2].fold(0, (a: u64, b: i32) => 5000000000);`,
		`let q = two(Some((3, 1)), () => (5000000000, 1));`,
		`let q: (u64, i32) = two(Some((3, 1)), () => (5000000000, 1));`,
		`let m = (3, 1); let q = two(Some(m.0), () => 5000000000);`,
		`let m = [3]; let q = two(Some(m[0]), () => 5000000000);`,
		`let m = [3]; let q = two(Some(m[0]), () => 4); let r: u8[] = m;`,
		`let m = W { v: 3 }; let q = m.or(() => 5000000000);`,
		`let m = W { v: 3 }; let q = two(Some(m.v), () => 4); let r: u8 = m.v;`,
		`let m = Some(3.5); let q = two(m, () => 4.5); let r: f32 = q;`,
		`let m = Some(3.5); let q = two(m, () => 4.5); let r: Option[f32] = m;`,
		`let m = Some(3); let q = two(m, () => 4); let r: Option[u8] = m; let s: u8 = q;`,
		`let m = Some(3); let q = two(m, () => 4) + y;`,
		`let m = Some(3); let q = two(m, () => 4) + 1; let r: u8 = q;`,
		`let m = Some(3); let q = two(m, () => 4); let s = two(m, () => 5000000000);`,
		`let m = Some(3); let q: u8 = two(m, () => 4); let s: i32 = two(m, () => 4);`,
	})
}

// A minus before a call with a lambda argument, and a literal local beside
// one, take the number type of the destination.
func TestSelfHostCheckLambdaCallBesideLiteralLocalAgreesWithGo(t *testing.T) {
	before := `import "std/option";
struct W[T] { v: T }
function two[T](a: Option[T], f: () => T): T { a.unwrap_or_else(f) }
function id[T](x: T): T { x }
function main(): i32 {
  let x: i32 = 3;
  let y: u8 = 3;
  `
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		`let q: u8 = -two(Some(3), () => 4);`,
		`let q: u8[] = [-two(Some(3), () => 4)];`,
		`let q: u8[] = [-Some(3).unwrap_or(4)];`,
		`let q: u8[] = [-id(3)];`,
		`let q: u8[] = [1, -two(Some(3), () => 4)];`,
		`let q: u8[] = [-(two(Some(3), () => 4) + 1)];`,
		`let q: i16[] = [-two(Some(3), () => 4)];`,
		`let q: f32[] = [-two(Some(3.5), () => 4.5)];`,
		`let q: (u8, i32) = (-two(Some(3), () => 4), 1);`,
		`let k = 2; let q: u8 = two(Some(3), () => 4) + k;`,
		`let k = 2; let q: u8 = k + two(Some(3), () => 4);`,
		`let k = 2; let q: u8 = id(3) + k;`,
		`let k = 2; let q: u8 = Some(3).unwrap_or(4) + k;`,
		`let k = 2; let q: u8[] = [two(Some(3), () => 4) + k];`,
		`let k = 2; let q: u8 = two(Some(3), () => 4) * k + 1;`,
		`let k = 2; let q: u8 = two(Some(3), () => 4) + k; let r: u8 = k;`,
		`let k = 2; let q: u8 = two(Some(3), () => 4) + k; let r: i32 = k;`,
		`let k = 2; let r: i32 = k; let q: u8 = two(Some(3), () => 4) + k;`,
		`let k = 2; let q: i64 = two(Some(3), () => 4) + k;`,
		`let k = 2; let q: f32 = two(Some(3.5), () => 4.5) + k;`,
		`let k = 2.5; let q: f32 = two(Some(3.5), () => 4.5) + k;`,
		`let k = 2; let q: u8 = two(Some(3), () => 4) + k * 2;`,
		`let k = 2; let q: u8 = two(Some(3), () => 4) + id(k);`,
		`let t = (1, 2); let q: u8 = two(Some(3), () => 4) + t.0;`,
		`let k = 2; let j = 3; let q: u8 = two(Some(k), () => j) + k;`,
		`let k = 2; let q: u8 = two(Some(k), () => 4) + 1;`,
		`let k = 2; let q = two(Some(3), () => 4) + k;`,
		`let k = 2; let q = two(Some(3), () => 4) + k; let r: u8 = q;`,
		`let k = 300; let q: u8 = two(Some(3), () => 4) + k;`,
		`let k = 5000000000; let q: u64 = two(Some(3), () => 4) + k;`,
		`let k = 5000000000; let q: i32 = two(Some(3), () => 4) + k;`,
		`let k = 2; let q: f32 = two(Some(3), () => 4) + k;`,
		`let k = 2.5; let q: u8 = two(Some(3), () => 4) + k;`,
		`let k = 2; let q: bool = two(Some(3), () => 4) + k;`,
		`let k = 2; let q: u8 = -(two(Some(3), () => 4) + k);`,
		`let k = 2; let q: u8 = k - two(Some(k), () => k);`,
		`let k = 2; let b: i64 = k; let q: u8 = two(Some(3), () => 4) + k;`,
		`let k = 2; let b: u8 = k; let q: u8 = two(Some(3), () => 4) + k;`,
		`let k = [2]; let q: u8 = two(Some(3), () => 4) + k[0];`,
		`let k = W { v: 2 }; let q: u8 = two(Some(3), () => 4) + k.v;`,
		`let k = 2; let q: u8 = two(Some(3), () => 4) + k + y;`,
		`let k = 2; let q: u8 = two(Some(3), () => 4) + k + x;`,
		`let k = two(Some(3), () => 4); let q: u8 = two(Some(3), () => 4) + k;`,
		`let q: u8 = -two(Some(x), () => 4);`,
		`let q: u8 = - -two(Some(3), () => 4);`,
		`let q: u8 = -two(Some(300), () => 4);`,
		`let q: bool = -two(Some(3), () => 4);`,
		`let q: u8 = -id(two(Some(3), () => 4));`,
		`let q: Option[u8] = Some(-two(Some(3), () => 4));`,
		`let q: u8 = if x > 1 { -two(Some(3), () => 4) } else { 1 };`,
		`let q: u8 = (() => 4)() + 1; let k = 2; let r: u8 = k + (() => 4)();`,
		`let q: f32 = -id(3);`,
		`let q: f32 = -Some(3).unwrap_or(4);`,
		`let q: f32 = -(3);`,
		`let q: f32 = two(Some(3), () => 4);`,
		`let q: u8 = id(id(two(Some(3), () => 4))) + 1;`,
		`let q: u8[] = [-id(two(Some(3), () => 4)), 1];`,
	})
}

// An integer literal that a lambda returns beside an open float stays open, and
// so does a literal local that is the receiver of a method with a lambda.
func TestSelfHostCheckLambdaLiteralBesideOpenFloatAgreesWithGo(t *testing.T) {
	before := `import "std/option";
function two[T](a: Option[T], f: () => T): T { a.unwrap_or_else(f) }
function main(): i32 {
  `
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		`let m = Some(3); let q: u8 = m.unwrap_or_else(() => 4);`,
		`let m = Some(3.5); let q = two(m, () => 4); let r: f32 = q;`,
		`let q = two(Some(3.5), () => 4) + 1;`,
		`let q: f32 = two(Some(3.5), () => 4) / 2.0;`,
		`let q = Some(3.5).unwrap_or_else(() => 5000000000);`,
		`let q = two(Some(3.5), () => 4);`,
		`let q: f32 = two(Some(3.5), () => 4);`,
		`let m = Some(3.5); let q = two(m, () => 4);`,
		`let m = Some(3); let q = m.unwrap_or_else(() => 4);`,
		`let m = Some(3.5); let q: f32 = two(m, () => 4);`,
		`let m = Some(3.5); let q: f32 = m.unwrap_or_else(() => 4);`,
		`let m = Some(3.5); let q = m.unwrap_or_else(() => 4);`,
		`let m = Some(3.5); let q = m.unwrap_or_else(() => 4); let r: f32 = q;`,
		`let m = Some(3.5); let q = two(m, () => 4); let r: Option[f32] = m;`,
		`let q = two(Some(3.5), () => 4); let r: f32 = q;`,
		`let q = two(Some(3.5), () => 4); let r: f64 = q;`,
		`let q = two(Some(3.5), () => 4); let r: i32 = q;`,
		`let q = two(Some(3.5), () => 4) + 1.5;`,
		`let q = two(Some(3.5), () => 4) * two(Some(3.5), () => 4);`,
		`let q = Some((3.5, 1)).unwrap_or_else(() => (4, 1));`,
		`let q = Some(3.5).unwrap_or_else(() => 4);`,
		`let q: f32 = Some(3.5).unwrap_or_else(() => 4);`,
		`let m = Some(3); let q: f64 = two(m, () => 4);`,
		`let q: f64 = two(Some(3.5), () => 4) + 1;`,
		`let q = 1 + two(Some(3.5), () => 4);`,
		`let q = -two(Some(3.5), () => 4);`,
		`let q: f32 = -two(Some(3.5), () => 4);`,
		`let m = Some(3); let q = m.unwrap_or_else(() => 4); let r: u8 = q;`,
		`let m = Some(3); let q = m.unwrap_or_else(() => 4); let r: Option[u8] = m;`,
		`let m = Some(3); let q: u8 = m.unwrap_or_else(() => 300);`,
		`let m = Some(3); let q = m.unwrap_or_else(() => 4); let a: u8 = q; let b: i64 = q;`,
		`let m = Some(3); let q = m.unwrap_or_else(() => 4) + 1;`,
		`let m = Some(3); let q: u8 = m.unwrap_or_else(() => 4) + 1;`,
		`let m = Some(3); let q: u8[] = [m.unwrap_or_else(() => 4)];`,
		`let m = Some(3); let q: u8 = m.unwrap_or_else(() => 5000000000);`,
		`let m = Some(3); let q: u64 = m.unwrap_or_else(() => 5000000000);`,
		`let m = Some(3); let q = m.unwrap_or_else(() => 4).to_string();`,
		`let m: Option[i32] = Some(3); let q: u8 = m.unwrap_or_else(() => 4);`,
		`let m = Some(3.5); let q: f32 = m.unwrap_or_else(() => 5000000000);`,
		`let q: f32 = Some(3.5).unwrap_or_else(() => 5000000000);`,
		`let q: u8 = Some(3.5).unwrap_or_else(() => 4);`,
		`let q: i64 = Some(3.5).unwrap_or_else(() => 5000000000);`,
		`let q: f32 = Some(3.5).unwrap_or_else(() => 4) / 2.0;`,
		`let q = [two(Some(3.5), () => 4)]; let r: f32[] = q;`,
		`let q = (two(Some(3.5), () => 4), 1); let r: (f32, i32) = q;`,
		`let m = 3.5; let q = two(Some(m), () => 4); let r: f32 = m;`,
		`let m = 3.5; let q = two(Some(m), () => 4); let r: f32 = q;`,
		`let m = Some(3.5); let q = two(m, () => 4); let a: f32 = q; let b: f64 = q;`,
	})
}
