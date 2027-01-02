package e2ecompiler

import "testing"

// The type of a place goes through each read, composite literal and value
// block to the generic calls in them. An integer local does not become a
// float (#21766).
func TestSelfHostCheckPlaceTypeReachesANestedCallAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\n" +
		"struct Box[T] { v: T }\n" +
		"function same[T](a: T): T { return a; }\n" +
		"function wrap[T](a: T): Box[T] { return Box { v: a }; }\n" +
		"function or_default[T](a: Option[T], b: T): T { return a.unwrap_or(b); }\n" +
		"function main(): i32 {\n  let c = true;\n  let n = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a: (f32, i32) = (same((6, 1)), 16).0;",
		"let a: (Box[f32], i32) = [[(Box { v: 6 }, 1)][0]][0];",
		"let a: i32[] = [Some([1]).unwrap_or([2])][0];",
		"let o: Option[i32[]] = None; let z: i32[] = [1]; let a: i32[] = [o.unwrap_or(z)][0];",
		"let u: u8 = 3; let k: i64 = 4; let a: i64[] = if c { [[2], [u]][0] } else { [k] };",
		"let a: Option[f32] = wrap(if c { Some(1) } else { None }).v;",
		"let a: Option[f32] = wrap([if c { Some(1) } else { None }]).v[0];",
		"let a: Option[f32] = same(if c { Some(1) } else { Some(2) });",
		"let a: (f32, i32) = if c { wrap((1, 1)).v } else { (2, 1) };",
		"let a: Option[u8] = or_default(Some(wrap(Some(1)).v), None);",
		"let a: Option[u8] = or_default(Some(wrap(Some(1)).v), Some(2));",
		"let a: Option[i64] = or_default(Some(wrap(Some(1)).v), wrap(Some(2)).v);",
		"let a: Option[u8] = Some(wrap(Some(1)).v).unwrap_or(None);",
		"let a: u8 = Some(3).unwrap_or(wrap(1).v);",
		"let a: f32 = Some(3).unwrap_or(wrap(1).v);",
		"let a: u8 = Some(if c { 7 } else { 3 }).unwrap_or(wrap(6).v);",
		"let a: u8 = Some(wrap(1).v).unwrap_or(wrap(2).v);",
		"let a: u8 = Some(3).unwrap_or(Some(wrap(6).v).unwrap_or(1));",
		"let a: u8 = [Some(wrap(8).v).unwrap_or(2)][0];",
		"let a: u8 = Some(same(2)).unwrap_or(Some(8).unwrap_or(1));",
		"let a: u8[] = wrap((same([7]), 16).0).v;",
		"let a: (i64[], i32) = wrap([same(([7], 1))][0]).v;",
		"let a: Box[u16] = wrap(Box { v: same(Box { v: 3 }) }.v).v;",
		"let a: (u8, i32) = wrap(Box { v: Some((4, 1)).unwrap_or((1, 1)) }.v).v;",
		"let a: u8 = Some(3).unwrap_or(wrap(300).v);",
		"let o: Option[i64] = Some(3); let a: u8 = o.unwrap_or(wrap(1).v);",
		"let o: Option[u8] = Some(3); let a = o.unwrap_or(wrap(1).v);",
		"let a: Option[f32] = wrap(if c { Some(n) } else { None }).v;",
		"let a: Option[f32] = wrap(Some(n)).v;",
		"let a: f32[] = (same([n]), 1).0;",
		"let a: (f32, i32) = (same((n, 1)), 1).0;",
	})
}
