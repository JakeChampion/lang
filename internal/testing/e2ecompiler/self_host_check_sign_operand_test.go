package e2ecompiler

import "testing"

// The operand of a sign takes the type of the place of the sign. The two
// checkers must also agree where no place gives that type, and on the type of
// a sign that an operand does not permit.
func TestSelfHostCheckSignOperandAgreesWithGo(t *testing.T) {
	before := `import "std/number_parse";
import "std/string";

struct P { n: i32 }
struct H { n: i32 }
function (h: H) make[T](items: T[]): T { items[0] }
function (h: H) bare[T](): T { h.make([]) }
function whole(a: i32): i32 { a }
function same[T](a: T): T { a }
function bare[T](): T { let xs: T[] = []; xs[0] }
function f(t: string, on: bool, e: number_parse.ParseNumberError): Result[i32, number_parse.ParseNumberError] {
  `
	linesAgreeWithGo(t, before, "\n  Ok(0)\n}\nfunction main(): i32 { 0 }\n", []string{
		"let n: i32 = -bare();",
		"let n: f64 = -(-t.parse()?);",
		"let n: i32 = ~t.parse()?;",
		"let b: bool = !bare();",
		"let b: bool = !t.parse()?;",
		"let n: i32 = -H { n: 1 }.bare();",
		"let n = whole(-t.parse()?);",
		"let p = P { n: -t.parse()? };",
		"let n: i32[] = [-t.parse()?, 4];",
		"let n: i32[] = [4, -bare()];",
		"let n: (i32, u8) = (-t.parse()?, -bare());",
		"let n: Option[i32] = Some(-bare());",
		"let n: i32 = -(if on { bare() } else { 3 });",
		"let n = 0; n = -bare();",
		"return Ok(-t.parse()?);",
		"let n = -bare();",
		"let n = -t.parse()?;",
		"let n = same(-bare());",
		"let n: i32 = -bare() + 1;",
		"let n: i32 = (-bare()) as i32;",
		"let n = [4, -bare()];",
		"let n = [-bare(), 4];",
		"let n = [[4], [-bare()]];",
		"let n = [4, t.parse()?];",
		"let n = [t.parse()?, 4];",
		"let k: i32 = 4; let n = [k, -bare()];",
		"let n = if on { 4 } else { -bare() };",
		"let n: string = -t.parse()?;",
		"let n: string = -\"a\";",
		"let n: f64 = ~1.5;",
		"let n = -\"a\"; let m: i32 = n;",
		"let n: i32 = -[1];",
		"let n: i32 = -P { n: 1 };",
		"let n = ~(-\"a\");",
		"let n: i32 = (if on { Err(e) } else { Err(e) })?;",
		"let n: i32 = (match on { true => Err(e), false => Err(e) })?;",
		"let n: i32 = (match on { true => Err(e), false => Ok(3) })?;",
	})
}
