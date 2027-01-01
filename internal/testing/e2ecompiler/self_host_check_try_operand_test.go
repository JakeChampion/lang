package e2ecompiler

import "testing"

// The operand of a `?` and of a sign takes the type of the place around it.
// The place gives the success payload only.
func TestSelfHostCheckTryOperandTakesItsPlaceAgreesWithGo(t *testing.T) {
	before := `import "core/convert";
import "std/number_parse";
import "std/string";

struct P { n: i32 }
struct Gone { text: string }
impl convert.From[number_parse.ParseNumberError] for Gone {
  function from(e: number_parse.ParseNumberError): Gone { Gone { text: "gone" } }
}
function whole(a: i32): i32 { a }
function took(r: Result[i32, number_parse.ParseNumberError]): bool { true }
function wrap[T](a: T): Result[T, number_parse.ParseNumberError] { Ok(a) }
function fresh[T](): Result[T[], number_parse.ParseNumberError] { Ok([]) }
function both[T, E](): Result[T, E] { both() }
function none[T](): Option[T] { None }
function bare[T](): T { bare() }
function gone(t: string): Result[i32, Gone] { let n: u8 = t.parse()?; Ok(n as i32) }
function held(): Option[i32] { let n: i32 = none()?; Some(n) }
function f(t: string, on: bool): Result[i32, number_parse.ParseNumberError] {
  `
	linesAgreeWithGo(t, before, "\n  Ok(0)\n}\nfunction main(): i32 { 0 }\n", []string{
		"let n: i32 = t.parse()?;",
		"let n: f64 = -t.parse()?;",
		"let n: i32 = ~t.parse()?;",
		"let n: i32 = -bare();",
		"let b: bool = !bare();",
		"let n: string = t.parse()?;",
		"let b: bool = !t.parse()?;",
		"let n: u8 = t.parse[i32]()?;",
		"let n = t.parse()?;",
		"let n: i32 = t.parse()? + 1;",
		"let n = 0; n = t.parse()?;",
		"let p = P { n: t.parse()? };",
		"let n = whole(t.parse()?);",
		"let n = whole(-t.parse()?);",
		"let n = whole(if on { t.parse()? } else { 4 });",
		"let n: i32[] = [t.parse()?, 4];",
		"let n: (i32, u8) = (t.parse()?, t.parse()?);",
		"let n: i32 = (if on { t.parse() } else { t.parse() })?;",
		"let n: i32 = (if on { Err(number_parse.ParseNumberError.OutOfRange) } else { t.parse() })?;",
		"let n: i32 = (if on { Err(number_parse.ParseNumberError.OutOfRange) } else { Err(number_parse.ParseNumberError.OutOfRange) })?;",
		"let n: i32 = Err(number_parse.ParseNumberError.OutOfRange)?;",
		"let n: i32 = Ok(t.parse()?)?;",
		"let n: i32 = Ok(bare())?;",
		"let n: i32 = wrap(t.parse()?)?;",
		"let n: i32 = fresh()?;",
		"let n: i32[] = fresh()?;",
		"let n: i32 = both()?;",
		"let n: i32 = none()?;",
		"let n: i32 = t?;",
		"return t.parse()?;",
		"let b = took(t.parse());",
		"let r: Option[Result[i32, number_parse.ParseNumberError]] = Some(t.parse());",
	})
}

// The destination of a method call gives a type argument, which must have the
// bounds of its type parameter.
func TestSelfHostCheckMethodBoundFromDestinationAgreesWithGo(t *testing.T) {
	before := `import "std/number_parse";
import "std/string";

function took(r: Result[string, number_parse.ParseNumberError]): bool { true }
function f(t: string): Result[string, number_parse.ParseNumberError] {
  `
	linesAgreeWithGo(t, before, "\n  Ok(t)\n}\nfunction main(): i32 { 0 }\n", []string{
		"let r: Result[string, number_parse.ParseNumberError] = t.parse();",
		"let r: Result[i32, number_parse.ParseNumberError] = t.parse();",
		"let r: Result[string, number_parse.ParseNumberError][] = [t.parse()];",
		"let r: Option[Result[string, number_parse.ParseNumberError]] = Some(t.parse());",
		"return t.parse();",
		"took(t.parse());",
	})
}
