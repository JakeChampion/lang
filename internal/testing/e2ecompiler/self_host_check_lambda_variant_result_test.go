package e2ecompiler

import "testing"

// A lambda that returns a literal variant, such as `() => Some(4)`, takes its
// result type from the destination of the call.
func TestSelfHostCheckLambdaVariantResultAgreesWithGo(t *testing.T) {
	before := `import "std/option";
function main(): i32 {
  `
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		`let q: Option[f32] = Some(3).and_then((x: i32) => Some(4));`,
		`let q: Option[f32] = Some(3.5).and_then((x: f64) => Some(4));`,
		`let q: Option[f32] = None.and_then((x: i32) => Some(4));`,
		`let q: Option[f32] = None.or_else(() => Some(4));`,
		`let q: Option[f32] = None.or_else(() => { Some(4) });`,
		`let q: Option[f32] = None.or_else(() => Some(4.5));`,
		`let q: Option[u8] = None.or_else(() => Some(4));`,
		`let q: Option[u8] = Some(3).and_then((x: i32) => Some(4));`,
		`let q: Option[u8] = Some(3).and_then((x: i32) => Some(300));`,
		`let q: Option[u8] = None.or_else(() => Some(4.5));`,
		`let q: Option[(f32, i32)] = None.or_else(() => Some((4, 1)));`,
		`let q: Option[(f32, i32)] = Some(3).and_then((x: i32) => Some((4, 1)));`,
		`let q: Option[f32[]] = Some(3).and_then((x: i32) => Some([4]));`,
		`let q: Option[string] = Some(3).and_then((x: i32) => Some(4));`,
		`let q: Option[f32] = Some(3).and_then((x: i32) => if x > 1 { Some(4) } else { None });`,
		`let q: Option[f32] = Some(3).and_then((x: i32) => { if x > 1 { return Some(4); } Some(5) });`,
		`let q: Option[f32] = Some(3).and_then((x: i32) => None);`,
		`let q: Option[f32] = Some(3).and_then((x: i32) => Some(x));`,
		`let q = Some(3).and_then((x: i32) => Some(4)); let r: Option[f32] = q;`,
		`let q = Some(3).and_then((x: i32) => Some(4)).unwrap_or(1.5);`,
	})
}
