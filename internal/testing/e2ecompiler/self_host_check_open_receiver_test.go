package e2ecompiler

import "testing"

// A method call on a constructor that leaves a type argument open. Only the
// payload, an argument or the place of the call gives it.
func TestSelfHostCheckOpenConstructorReceiverAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, "import \"std/option\";\nimport \"std/result\";\nfunction f(on: bool): Result[i32, string] {\n  ", "\n  Ok(0)\n}\nfunction main(): i32 { 0 }\n", []string{
		"let r = Ok(3); let b = r.is_ok(); let q: Result[i32, string] = r;",
		"let b = Ok(3).map((a: i32): i32 => a + 1).is_ok();",
		"let b = (if on { Ok(3) } else { Ok(4) }).is_ok();",
		"let b = (if on { Ok(3) } else { Err(\"x\") }).is_ok();",
		"let b = { let k: i32 = 3; Ok(k) }.is_ok();",
		"let o: Option[i32] = Ok(3).ok();",
		"let o: Option[string] = Ok(3).err();",
		"let o: Option[i32] = Err(\"x\").ok();",
		"let o: Option[string] = (if on { Ok(3) } else { Ok(4) }).err();",
		"let n: i32 = Err(\"x\").unwrap_or(3);",
		"return Ok(3).or(Ok(4));",
	})
}

// The E043 of an unknown method names a method of a generic type, whose
// receiver has type arguments.
func TestSelfHostCheckMethodSuggestionOnGenericReceiverAgreesWithGo(t *testing.T) {
	before := `import "std/option";
enum Duo[A, B] { First(A), Second(B) }
function (d: Duo[A, B]) one(): bool { true }
function (d: Duo[i32, B]) lonely(): bool { true }
function main(): i32 {
  let d: Duo[i32, i32] = First(1);
  let o = Some(1);
  let r: Result[i32, string] = Ok(1);
  `
	linesAgreeWithGo(t, before, "\n  0\n}\n", []string{
		"d.onee();",
		"d.lonelyy();",
		"d.qqqqq();",
		"o.is_somee();",
		"o.qqqqq();",
		"r.is_ok();",
		"[o].is_some();",
	})
}
