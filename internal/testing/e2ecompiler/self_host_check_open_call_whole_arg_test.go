package e2ecompiler

import "testing"

// An array literal that is the whole argument of a generic call keeps the
// E040 of an open call that only literal elements stand beside (#20726).
func TestSelfHostCheckOpenCallWholeArgAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\n" +
		"function mk0[T](): T[] {\n  return [];\n}\n" +
		"function mk1[T](): Option[T] {\n  return None;\n}\n" +
		"function idt[T](a: T): T {\n  return a;\n}\n" +
		"function idv[T](a: T[]): T[] {\n  return a;\n}\n" +
		"function two[T](a: T, b: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  let u: u8 = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = idt([mk0(), [1]]);",
		"let a = idt([[1], mk0()]);",
		"let a = idt([mk1(), Some(1)]);",
		"let a = idt([[mk0(), [1]]]);",
		"let a = idt(([mk0(), [1]], 2));",
		"let a = idt(Box { v: [mk0(), [1]] });",
		"let a = idv([mk0(), [1]]);",
		"let a = idt([mk0()]);",
		// A typed element gives the open call its type.
		"let a = idt([mk0(), [u]]);",
		"let a = idt([mk1(), Some(u)]); let g: boolean = a;",
		"let a = two([[u]], [mk0(), [1]]); let g: boolean = a;",
		// A destination gives the open call its type.
		"let a: u8[][] = idt([mk0(), [1]]);",
		// Literals only stay open for a later use.
		"let a = idt([[1], [2]]); let b: u16[][] = a;",
		"let a = idt([idt(1), 2]); let b: u16[] = a;",
		"let a = two([], [300, 2]); let b: u16[] = a;",
	})
}
