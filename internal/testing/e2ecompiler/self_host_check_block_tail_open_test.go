package e2ecompiler

import "testing"

// The value of a block with a statement can leave a type argument open, as a
// value with no block can.
func TestSelfHostCheckBlockTailOpenTypeAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, "function f(on: bool, e: string): Result[i32, string] {\n  ", "\n  Ok(0)\n}\nfunction main(): i32 { 0 }\n", []string{
		"let n: i32 = { let k: i32 = 3; Ok(k) }?;",
		"let n = { let k: i32 = 3; Ok(k) }?;",
		"let n: i32 = { let k = e; Err(k) }?;",
		"let n = { let k = e; Err(k) }?;",
		"let n: i32 = { let k = on; None }?;",
		"let n = { let k: i32 = 3; Ok(k) }; let m: Result[i32, string] = n;",
		"let n = { let k = on; None }; let m: Option[i32] = n;",
		"let n = { let k: i32 = 3; [Ok(k)] };",
		"let n = { let k: i32 = 3; (Ok(k), 1) };",
		"let n: Result[i32, string] = { let k: i32 = 3; Err(k) };",
		"let n = { let k = on; missing };",
		"let n = { let k = missing; Ok(k) };",
		"let n = { let k = on; [] };",
		"return { let k: i32 = 3; Ok(k) };",
	})
}
