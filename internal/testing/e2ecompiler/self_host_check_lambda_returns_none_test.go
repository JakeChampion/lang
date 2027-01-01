package e2ecompiler

import "testing"

// A lambda that returns only `None` gives no type to a type parameter. The
// destination of the call gives it, and without one the call has an E040.
func TestSelfHostCheckLambdaReturnsNoneAgreesWithGo(t *testing.T) {
	before := `import "std/option";
function none(): bool { false }
function owt[T](f: () => T, a: Option[T]): T { a.unwrap_or_else(f) }
function main(): i32 {
  `
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		`let q: Option[i32] = Some(3).and_then((x: i32) => None);`,
		`let q: Option[string] = Some(3).and_then((x: i32) => None);`,
		`let q: Option[i32] = None.or_else(() => None);`,
		`let q: Option[i32] = None.and_then((x: i32) => None);`,
		`let q: Option[i32] = None.and_then((x: i32) => { None });`,
		`let q: Option[i32] = Some(3).and_then((x: i32) => { if x > 5 { return None; } None });`,
		`let q = None.or_else(() => None);`,
		`let q = None.or_else(() => None).unwrap_or(3);`,
		`let q = None.or_else(() => None).is_some();`,
		`let q = None.and_then((x: i32) => None).unwrap_or(3);`,
		`let q = Some(3).and_then((x: i32) => None);`,
		`let q = Some(3).and_then((x: i32) => None).unwrap_or(4);`,
		`let q = Some(3).and_then((x: i32) => None).is_none();`,
		`let q = Some(3).or_else(() => None);`,
		`let q = Some(3).or_else(() => None).unwrap_or(4);`,
		`let q = Some(3).and_then((x: i32) => if x > 5 { Some(1) } else { None }).unwrap_or(4);`,
		`let q = Some(3).and_then((x: i32): Option[i32] => None).unwrap_or(4);`,
		`let q = Some(3).map((x: i32) => None);`,
		`let q: Option[Option[i32]] = Some(3).map((x: i32) => None);`,
		`let q = owt(() => None, None);`,
		`let q = owt(() => None, Some(Some(3)));`,
		`let q: Option[i32] = owt(() => None, None);`,
		`let q: bool = Some(3).and_then((x: i32) => None);`,
		`let q: Option[i32][] = [Some(3).and_then((x: i32) => None)];`,
		`let q: (Option[i32], i32) = (Some(3).and_then((x: i32) => None), 1);`,
		`let z: Option[i32] = None; let q = z.and_then((x: i32) => None).unwrap_or(z.unwrap_or(1));`,
		`let q = owt(() => None, None).unwrap_or(1);`,
		`let q = None.or_else(() => Some(3));`,
		`let q = None.or_else(() => { if none() { return Some(3); } None });`,
		`let q: string = None.or_else(() => None).unwrap_or("a");`,
		`let q = None.or_else(() => None).unwrap_or_else(() => 3);`,
	})
}
