package e2ecompiler

import "testing"

// A match value can have more than one arm that does not agree with the arms
// before it. Each such arm has its own E031, at the same position as in the
// Go checker (#20863).
func TestSelfHostCheckEachBadArmAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\n" +
		"enum Col { Red, Green, Blue, Pink }\n" +
		"function main(): i32 {\n  let x = 1;\n  let s = \"a\";\n  let c = Col.Red;\n" +
		"  let o: Option[i32] = Some(1);\n  let t = (1, true);\n  let b = Box { v: 1 };\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = match (x) { 0 => 3 as u8, 1 => \"s\", _ => true };",
		"let a = match (x) { 0 => 3 as u8, 1 => \"s\", 2 => \"t\", _ => true };",
		"let a = match (s) { \"a\" => 3 as u8, \"b\" => \"s\", _ => true };",
		"let a = match (t) { (0, true) => 3 as u8, (1, _) => \"s\", _ => true };",
		"let a = match (c) { Col.Red => 3 as u8, Col.Green => \"s\", Col.Blue => true, Col.Pink => 1.5 };",
		"let a = match (b) { Box { v: 0 } => 3 as u8, Box { v: 1 } => \"s\", _ => true };",
		"let a = match (x) { 0 => Box { v: 1 as u8 }, 1 => Box { v: \"s\" }, _ => Box { v: true } };",
		"let a: u8 = match (x) { 0 => 3 as u8, 1 => \"s\", _ => true };",
		// An arm that agrees stands between two that do not.
		"let a = match (x) { 0 => 3 as u8, 1 => \"s\", 2 => 4 as u8, _ => true };",
		// One arm only does not agree.
		"let a = match (o) { Some(v) => 3 as u8, None => \"s\" };",
		"let a = if (x == 0) { 3 as u8 } else if (x == 1) { \"s\" } else { true };",
		// A wildcard arm that is not the last arm.
		"let a = match (x) { 0 => Box { v: 3 }, _ => Box { v: 2 as i64 }, 1 => Box { v: 1 as u8 } };",
		"let a = match (x) { _ => 3 as u8, 1 => true };",
		"let a = match (x) { 0 => 3 as u8, _ => 4 as u8, 1 => true };",
		"let a = match (s) { \"a\" => 3 as u8, _ => 4 as u8, \"b\" => true };",
		"let a = match (x) { 0 => 3 as u8, _ => 4 as u8, 1 => true, 2 => \"s\" };",
		"let a: u8 = match (x) { 0 => 3 as u8, _ => 4 as u8, 1 => true };",
	})
}
