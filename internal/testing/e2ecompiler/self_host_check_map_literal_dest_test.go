package e2ecompiler

import "testing"

// A destination gives its type to a map literal that is the receiver of a
// method call or an argument of a generic call (#21766).
func TestSelfHostCheckMapLiteralDestAgreesWithGo(t *testing.T) {
	before := "import \"core/map\";\nimport \"std/option\";\n" +
		"struct Box[T] { v: T }\n" +
		"function idt[T](x: T): T { return x; }\n" +
		"function main(): i32 {\n  let k: i64 = 3;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		// The destination gives the type.
		"let w: Option[u8] = Map { 1: 2 }.get(1); let g: bool = w;",
		"let w: u8[] = Map { 1: 2 }.values(); let g: bool = w;",
		"let w: u8 = Map { 1: 2 }.get(1).unwrap_or(0); let g: bool = w;",
		"let w: Map[i32, u8] = idt(Map { 1: 2 }); let g: bool = w;",
		"let w: Option[u8] = idt(Map { 1: 2 }).get(1); let g: bool = w;",
		"let w: Box[Map[i32, u8]] = Box { v: Map { 1: 2 } }; let g: bool = w;",
		// With no destination, the literals keep their default type.
		"let w = Map { 1: 2 }.get(1); let g: bool = w;",
		"let w = Map { 5000000000: 2 }.keys(); let g: bool = w;",
		// A value that the destination does not take.
		"let w: Option[u8] = Map { 1: 300 }.get(1);",
		"let w: u8[] = Map { 300: 2 }.keys();",
		"let w: Option[u8] = Map { 1: 2.5 }.get(1);",
		"let w: Option[u8] = Map { 1: \"a\" }.get(1);",
		"let w: Option[u8] = Map { 1: k }.get(1);",
		"let w: Option[u8] = Map { 1: idt(k) }.get(1);",
		"let w: Option[string] = Map { 1: 2 }.get(1);",
		"let w: Map[i32, u8] = idt(Map { 1: 300 });",
		"let w: Box[Map[i32, u8]] = Box { v: Map { 1: 300 } };",
	})
}
