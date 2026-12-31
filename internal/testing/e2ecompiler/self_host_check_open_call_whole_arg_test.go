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
		"let a = idt([mk1(), Some(u)]); let g: bool = a;",
		"let a = two([[u]], [mk0(), [1]]); let g: bool = a;",
		// A destination gives the open call its type.
		"let a: u8[][] = idt([mk0(), [1]]);",
		// Literals only stay open for a later use.
		"let a = idt([[1], [2]]); let b: u16[][] = a;",
		"let a = idt([idt(1), 2]); let b: u16[] = a;",
		"let a = two([], [300, 2]); let b: u16[] = a;",
	})
}

// A later typed use of the local does not settle an open call that only
// literal elements stand beside (#20726).
func TestSelfHostCheckOpenArrayLaterUseAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\n" +
		"function text[M](s: string): Option[M] {\n  return None;\n}\n" +
		"function mk0[U](): U {\n  return mk0();\n}\n" +
		"function empty[U](): U[] {\n  return [];\n}\n" +
		"function idt[T](a: T): T {\n  return a;\n}\n" +
		"function mx[T](xs: T[]): T {\n  return xs[0];\n}\n" +
		"function two[T](a: T, b: T): T {\n  return b;\n}\n" +
		"struct El[M] {\n  tap: Option[M],\n}\n" +
		"function leaf[M](): El[M] {\n  return El { tap: None };\n}\n" +
		"function row[M](xs: El[M][]): El[M] {\n  return xs[0];\n}\n" +
		"function main(): i32 {\n  let u: u8 = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = idt([mk0(), 1]); let b: u8[] = a;",
		"let a = idt([empty(), [1]]); let b: u16[][] = a;",
		"let a = idt([mk0()]); let b: u8[] = a;",
		"let a = idt(([mk0(), 1], 2)); let b: (u8[], u8) = a;",
		"let a = idt(Some([mk0(), 1])); let b: Option[u8[]] = a;",
		"let a = idt(Box { v: [mk0(), 1] }); let b: Box[u8[]] = a;",
		"let a = Some([mk0(), 1]); let b: Option[u8[]] = a;",
		"let a = two(mk0(), [mk0(), 1]); let b: u8[] = a;",
		"let a = idt([[mk0()], [u]]); let b: u8[][] = a;",
		"let a = mx([empty(), [1]]); let b: u8[] = a;",
		"let a = idt([text(\"c\"), Some(1)]); let b: Option[u8][] = a;",
		"let a = two(text(\"c\"), Some(1)); let b: Option[u8] = a;",
		"let a = two(Some(1), text(\"c\")); let b: Option[u8] = a;",
		"let a = two(text(\"c\"), Some(300)); let b: Option[u8] = a;",
		// A later use settles an open call that is a whole argument.
		"let a = idt(mk0()); let b: u8 = a;",
		"let a = idt(Some(mk0())); let b: Option[u8] = a;",
		"let a = idt(Box { v: mk0() }); let b: Box[u8] = a;",
		"let a = idt(idt(Some(mk0()))); let b: Option[u8] = a;",
		"let a: Option[u8] = idt(idt(Some(mk0())));",
		"let a = idt((mk0(), 1)); let b: (u8, u8) = a;",
		// A later use does not settle an open call that is a part of a literal.
		"let a = idt(Box { v: mk0() }); let b: Box[u8] = a;",
		"let a = idt(Some(text(\"c\"))); let b: Option[Option[u8]] = a;",
		"let a = idt(Some(empty())); let b: Option[u8[]] = a;",
		"let a = idt(Some(None)); let b: Option[Option[u8]] = a;",
		// A typed element settles the open call.
		"let a = idt([mk0(), u]); let b: u8[] = a;",
		// A parameter with a shape gives the elements a type to take.
		"let a = row([leaf()]); let b: El[u8] = a;",
		"let a = row([row([leaf()])]); let b: El[u8] = a;",
		"let a = idt([leaf()]); let b: El[u8][] = a;",
		"let a = mx([leaf()]); let b: El[u8] = a;",
	})
}
