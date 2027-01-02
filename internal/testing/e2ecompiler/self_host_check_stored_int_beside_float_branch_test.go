package e2ecompiler

import "testing"

// A branch does not build the array or the struct of a local again, so an
// integer in it does not become a float. The value then has the type of its
// first branch.
func TestSelfHostCheckStoredIntegerBesideAFloatBranchAgreesWithGo(t *testing.T) {
	before := `import "std/option";
enum Two[A, B] { Both(A, B), Neither }
struct Box[T] { v: T }
function main(): i32 {
  let c = 2;
  let e = Some(true);
  `
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		`let p = [3]; let j = match (c) { 1 => p, _ => [0.5] }; let z: f32[] = j;`,
		`let p = [3]; let j = match (c) { 1 => [0.5], _ => p }; let z: f32[] = j;`,
		`let p = [3]; let j = match (e) { Some(_) => p, None => [0.5] }; let z: f32[] = j;`,
		`let p = [3]; let j = match (e) { Some(_) => [0.5], None => p }; let z: f32[] = j;`,
		`let p = [3]; let j = if c == 1 { p } else { [0.5] }; let z: f32[] = j;`,
		`let p = [3]; let j = if c == 1 { [0.5] } else { p }; let z: f32[] = j;`,
		`let p = Box { v: 3 }; let j = match (c) { 1 => p, _ => Box { v: 0.5 } }; let z: Box[f32] = j;`,
		`let p = Box { v: 3 }; let j = match (c) { 1 => Box { v: 0.5 }, _ => p }; let z: Box[f32] = j;`,
		`let p = Box { v: 3 }; let j = match (e) { Some(_) => p, None => Box { v: 0.5 } }; let z: Box[f32] = j;`,
		`let p = Box { v: 3 }; let j = match (e) { Some(_) => Box { v: 0.5 }, None => p }; let z: Box[f32] = j;`,
		`let p = Box { v: 3 }; let j = if c == 1 { p } else { Box { v: 0.5 } }; let z: Box[f32] = j;`,
		`let p = Box { v: 3 }; let j = if c == 1 { Box { v: 0.5 } } else { p }; let z: Box[f32] = j;`,
		`let p = Two.Both([3], 4); let j = match (c) { 1 => p, _ => Two.Both([0.5], 1) }; let z: Two[f32[], i32] = j;`,
		`let p = Two.Both([3], 4); let j = match (c) { 1 => Two.Both([0.5], 1), _ => p }; let z: Two[f32[], i32] = j;`,
		`let p = Two.Both([3], 4); let j = match (e) { Some(_) => p, None => Two.Both([0.5], 1) }; let z: Two[f32[], i32] = j;`,
		`let p = Two.Both([3], 4); let j = match (e) { Some(_) => Two.Both([0.5], 1), None => p }; let z: Two[f32[], i32] = j;`,
		`let p = Two.Both([3], 4); let j = if c == 1 { p } else { Two.Both([0.5], 1) }; let z: Two[f32[], i32] = j;`,
		`let p = Two.Both([3], 4); let j = if c == 1 { Two.Both([0.5], 1) } else { p }; let z: Two[f32[], i32] = j;`,
		`let p = Some([3]); let j = match (c) { 1 => p, _ => Some([0.5]) }; let z: Option[f32[]] = j;`,
		`let p = Some([3]); let j = match (c) { 1 => Some([0.5]), _ => p }; let z: Option[f32[]] = j;`,
		`let p = Some([3]); let j = match (e) { Some(_) => p, None => Some([0.5]) }; let z: Option[f32[]] = j;`,
		`let p = Some([3]); let j = match (e) { Some(_) => Some([0.5]), None => p }; let z: Option[f32[]] = j;`,
		`let p = Some([3]); let j = if c == 1 { p } else { Some([0.5]) }; let z: Option[f32[]] = j;`,
		`let p = Some([3]); let j = if c == 1 { Some([0.5]) } else { p }; let z: Option[f32[]] = j;`,
		`let p = ([3], 1); let j = match (c) { 1 => p, _ => ([0.5], 1) }; let z: (f32[], i32) = j;`,
		`let p = ([3], 1); let j = match (c) { 1 => ([0.5], 1), _ => p }; let z: (f32[], i32) = j;`,
		`let p = ([3], 1); let j = match (e) { Some(_) => p, None => ([0.5], 1) }; let z: (f32[], i32) = j;`,
		`let p = ([3], 1); let j = match (e) { Some(_) => ([0.5], 1), None => p }; let z: (f32[], i32) = j;`,
		`let p = ([3], 1); let j = if c == 1 { p } else { ([0.5], 1) }; let z: (f32[], i32) = j;`,
		`let p = ([3], 1); let j = if c == 1 { ([0.5], 1) } else { p }; let z: (f32[], i32) = j;`,
		`let p = Some(Box { v: 3 }); let j = match (c) { 1 => p, _ => Some(Box { v: 0.5 }) }; let z: Option[Box[f32]] = j;`,
		`let p = Some(Box { v: 3 }); let j = match (c) { 1 => Some(Box { v: 0.5 }), _ => p }; let z: Option[Box[f32]] = j;`,
		`let p = Some(Box { v: 3 }); let j = match (e) { Some(_) => p, None => Some(Box { v: 0.5 }) }; let z: Option[Box[f32]] = j;`,
		`let p = Some(Box { v: 3 }); let j = match (e) { Some(_) => Some(Box { v: 0.5 }), None => p }; let z: Option[Box[f32]] = j;`,
		`let p = Some(Box { v: 3 }); let j = if c == 1 { p } else { Some(Box { v: 0.5 }) }; let z: Option[Box[f32]] = j;`,
		`let p = Some(Box { v: 3 }); let j = if c == 1 { Some(Box { v: 0.5 }) } else { p }; let z: Option[Box[f32]] = j;`,
		`let p = [(3, 1)]; let j = match (c) { 1 => p, _ => [(0.5, 1)] }; let z: (f32, i32)[] = j;`,
		`let p = [(3, 1)]; let j = match (c) { 1 => [(0.5, 1)], _ => p }; let z: (f32, i32)[] = j;`,
		`let p = [(3, 1)]; let j = match (e) { Some(_) => p, None => [(0.5, 1)] }; let z: (f32, i32)[] = j;`,
		`let p = [(3, 1)]; let j = match (e) { Some(_) => [(0.5, 1)], None => p }; let z: (f32, i32)[] = j;`,
		`let p = [(3, 1)]; let j = if c == 1 { p } else { [(0.5, 1)] }; let z: (f32, i32)[] = j;`,
		`let p = [(3, 1)]; let j = if c == 1 { [(0.5, 1)] } else { p }; let z: (f32, i32)[] = j;`,
		`let p = (Box { v: 3 }, 1); let j = match (c) { 1 => p, _ => (Box { v: 0.5 }, 1) }; let z: (Box[f32], i32) = j;`,
		`let p = (Box { v: 3 }, 1); let j = match (c) { 1 => (Box { v: 0.5 }, 1), _ => p }; let z: (Box[f32], i32) = j;`,
		`let p = (Box { v: 3 }, 1); let j = match (e) { Some(_) => p, None => (Box { v: 0.5 }, 1) }; let z: (Box[f32], i32) = j;`,
		`let p = (Box { v: 3 }, 1); let j = match (e) { Some(_) => (Box { v: 0.5 }, 1), None => p }; let z: (Box[f32], i32) = j;`,
		`let p = (Box { v: 3 }, 1); let j = if c == 1 { p } else { (Box { v: 0.5 }, 1) }; let z: (Box[f32], i32) = j;`,
		`let p = (Box { v: 3 }, 1); let j = if c == 1 { (Box { v: 0.5 }, 1) } else { p }; let z: (Box[f32], i32) = j;`,
		`let p = Box { v: 3 }; let j: Box[f32] = if c == 1 { Box { v: 0.5 } } else { p };`,
		`let p = Box { v: 3 }; let j: Box[f32] = if c == 1 { p } else { Box { v: 0.5 } };`,
		`let p = Box { v: 3 }; let j: Box[f32] = match (c) { 1 => Box { v: 0.5 }, _ => p };`,
		`let p = Box { v: 3 }; let j: Box[f32] = match (c) { 1 => p, _ => Box { v: 0.5 } };`,
		`let p = [3]; let j: f32[] = if c == 1 { [0.5] } else { p };`,
		`let p = [3]; let j: f32[] = if c == 1 { p } else { [0.5] };`,
		`let p = [3]; let j: f32[] = match (c) { 1 => [0.5], _ => p };`,
		`let p = (Box { v: 3 }, 1); let j: (Box[f32], i32) = if c == 1 { (Box { v: 0.5 }, 1) } else { p };`,
		`let p = (3, 1); let j: (f32, i32) = if c == 1 { (0.5, 1) } else { p };`,
		`let p = [3]; let j = [[0.5], if c == 1 { p } else { [1.5] }];`,
		`let p = Some([3]); let j = if c == 1 { p } else { Some([5]) }; let z: Option[u8[]] = j;`,
		`let p = ([3], 1); let j = if c == 1 { p } else { ([5], 0.5) }; let z: (u8[], f32) = j;`,
	})
}
