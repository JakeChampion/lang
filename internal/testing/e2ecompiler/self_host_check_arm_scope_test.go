package e2ecompiler

import "testing"

// An arm of a value `if` or `match` reads its own locals. A local of the same
// name outside the block does not change the type of the arm.
func TestSelfHostCheckArmLocalHidesOuterAgreesWithGo(t *testing.T) {
	before := "function g(v: i32): i32 { return v; }\nfunction main(): i32 {\n  let c = true;\n  let a = \"s\";\n  let y: i32 = 0;\n  "
	linesAgreeWithGo(t, before, "\n  return y;\n}\n", []string{
		"let x: i32 = if c { 3 } else { let a: i64 = 5000000000; a };",
		"let x: i32 = match y { 0 => 3, _ => { let a: i64 = 5000000000; a } };",
		"y = if c { 3 } else { let a: i64 = 5000000000; a };",
		"g(if c { 3 } else { let a: i64 = 5000000000; a });",
		"let x: i32 = if c { 3 } else { let b: i64 = 5000000000; b };",
		"let x: i32 = if c { 3 } else { let a: i32 = 5; a };",
		"let x: i32 = if c { 3 } else { a };",
		"let x: f64 = if c { 3 } else { let a: i64 = 5; a };",
	})
}
