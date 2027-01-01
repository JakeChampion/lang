package e2ecompiler

import "testing"

// The place of a chain of method calls gives its type to the literal result of
// a lambda in the chain (#22767).
func TestSelfHostCheckChainGivesItsPlaceToALambdaAgreesWithGo(t *testing.T) {
	before := `import "std/option";
struct Bx[T] { v: T }
function (b: Bx[T]) mp[U](f: (T) => U): Bx[U] { Bx { v: f(b.v) } }
function (b: Bx[T]) get(): T { b.v }
function (b: Bx[T]) alt(x: T): T { if false { x } else { b.v } }
function mo[A, B](a: A, f: (A) => B): Option[B] { Some(f(a)) }
function main(): i32 {
  `
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		`let q: u8 = Some(3).map((v: i32) => 5).unwrap_or(4);`,
		`let q: u8 = Some(3).map((v: i32) => 500).unwrap_or(4);`,
		`let q: u64 = Some(3).map((v: i32) => 5000000000).unwrap_or(4);`,
		`let q: f32 = Some(3).map((v: i32) => 5.5).unwrap_or(4.5);`,
		`let q: f32 = Some(3).map((v: i32) => 5).unwrap_or(4);`,
		`let q: u8 = Some(3).map((v: i32) => v).unwrap_or(4);`,
		`let q: u8 = Some("a").map((v: string) => 5).unwrap_or(4);`,
		`let q: (u8, i32) = Some(3).map((v: i32) => (5, 1)).unwrap_or((4, 1));`,
		`let q: (u8, i32) = Some((3, 1)).unwrap_or((4, 1));`,
		`let q: (u8, i32) = mo(3, (v: i32) => (5, 1)).unwrap_or((4, 1));`,
		`let q: u8[] = Some(3).map((v: i32) => [5]).unwrap_or([4]);`,
		`let q: Option[u8] = Some(3).map((v: i32) => (v: i32) => 5).map((g: (i32) => i32) => 5);`,
		`let q: Option[u8] = Some(3).map((v: i32) => 5).map((g: i32) => 6);`,
		`let q: u8 = Some(3).map((v: i32) => "a").map((g: string) => 6).unwrap_or(1);`,
		`let q: u8 = Bx { v: 3 }.mp((v: i32) => 5).get();`,
		`let q: u8 = Bx { v: "a" }.mp((v: string) => 5).get();`,
		`let q: (u8, i32) = Bx { v: "a" }.mp((v: string) => (5, 1)).get();`,
		`let q: u8 = Bx { v: "a" }.mp((v: string) => 5).alt(4);`,
		`let q: u8 = Bx { v: 3 }.get();`,
		`let m = Some(3); let q: u8 = m.map((v: i32) => 5).unwrap_or(4);`,
		`let r: Option[i32] = Some(3); let q: u8 = r.map((v: i32) => 5).unwrap_or(4);`,
		`let r: Option[i32] = Some(3); let q: (u8, i32) = r.map((v: i32) => (5, 1)).unwrap_or((4, 1));`,
		`let q: u8 = Some(3).map((v: i32) => 5).filter((v: u8) => v > 1).unwrap_or(4);`,
		`let q: Option[u8] = Some(3).map((v: i32) => 5).filter((v: u8) => v > 1);`,
		`let q = Some(3).map((v: i32) => 5).unwrap_or(4); let r: u8 = q;`,
		`let q: (u8, i32) = mo(3, (v: i32) => (5, 1)).map((v: (i32, i32)) => (5, 1)).unwrap_or((4, 1));`,
		`let q: (u8, i32) = mo("a", (v: string) => (5, 1)).unwrap_or((4, 1));`,
		`let q: (u8, i32) = Some("a").map((v: string) => (5, 1)).unwrap_or((4, 1));`,
		`let t: (u8, i32) = (1, 1); let q: (u8, i32) = Some(3).map((v: i32) => (5, 1)).unwrap_or(t);`,
		`let q: Option[(u8, i32)] = mo("a", (v: string) => (5, 1));`,
		`let q: Option[(u8, i32)] = mo("a", (v: string) => (500, 1));`,
		`let q: Option[u8[]] = mo("a", (v: string) => [5]);`,
		`let q: Option[Option[u8]] = mo("a", (v: string) => Some(5));`,
		`let q: Option[u8] = mo("a", (v: string) => Some(5)).unwrap_or(None);`,
		`let q: Option[(f32, i32)] = mo("a", (v: string) => (5.5, 1));`,
		`let q: (u8, i32) = Some("a").map((v: string) => (500, 1)).unwrap_or((4, 1));`,
		`let q: (u8, string) = Some("a").map((v: string) => (5, v)).unwrap_or((4, "b"));`,
		`let q: u8[] = Some("a").map((v: string) => [5, 6]).filter((v: u8[]) => v.len() > 1).unwrap_or([4]);`,
		`let q: (u8, i32) = Some("a").map((v: string) => (5, v.len())).unwrap_or((4, 1));`,
		`let b = Bx { v: 3 }; let q: u8 = b.mp((v: i32) => 5).get(); let p: u64 = b.mp((v: i32) => 5).get();`,
		`let q: u8 = (Some("a").map((v: string) => 5).unwrap_or(4)) + 1;`,
		`let r: Option[i32] = Some(3); let z = 1; let q: (u8, i32) = r.map((v: i32) => (5, 1)).unwrap_or((4, 1));`,
		`let r: Option[i32] = Some(3); let z = Some(1); let q: (u8, i32) = r.map((v: i32) => (5, 1)).unwrap_or((4, 1));`,
		`let r: Option[i32] = Some(3); let q: Option[(u8, i32)] = r.map((v: i32) => (5, 1));`,
		`let q: u8 = mo("a", (v: string) => 5).unwrap_or(4);`,
		`let t = (4, 1); let q: (u8, i32) = mo("a", (v: string) => (5, 1)).unwrap_or(t);`,
		`let b = Bx { v: 3 }; let q: u8 = b.mp((v: i32) => 5).get();`,
		`let b = Bx { v: 3 }; let q: u8 = b.mp((v: i32) => 5).get(); let p: u8 = b.mp((v: i32) => 5).get();`,
		`let b = Bx { v: 3 }; let q: Bx[u8] = b.mp((v: i32) => 5); let p: Bx[u64] = b.mp((v: i32) => 5);`,
		`let b = Bx { v: "a" }; let q: u8 = b.mp((v: string) => 5).get(); let p: u64 = b.mp((v: string) => 5).get();`,
		`let b = Bx { v: 3 }; let q: u8 = b.mp((v: i32) => 5).alt(4);`,
		`let b = Some(3); let q: u8 = b.map((v: i32) => 5).unwrap_or(4); let p: u64 = b.map((v: i32) => 5).unwrap_or(4);`,
		`let b = Bx { v: 3 }; let q: (u8, i32) = b.mp((v: i32) => (5, 1)).get();`,
		`let b: Bx[i32] = Bx { v: 3 }; let q: u8 = b.mp((v: i32) => 5).get();`,
		`let b = Bx { v: 3 }; let q: u8 = b.mp((v: u8) => 5).get();`,
		`let b = Bx { v: 3 }; let q: u8 = b.get();`,
	})
}
