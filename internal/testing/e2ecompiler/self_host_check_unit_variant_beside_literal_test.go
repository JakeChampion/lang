package e2ecompiler

import "testing"

// A unit variant such as `None` binds no type parameter. Beside a variant
// with a literal payload, the destination of the call gives the literal its
// type (#20726).
func TestSelfHostCheckUnitVariantBesideLiteralAgreesWithGo(t *testing.T) {
	before := "struct Bx[T] {\n  v: T,\n}\n" +
		"enum Tri[T] {\n  Empty,\n  One(T),\n}\n" +
		"function two[T](a: T, b: T): T {\n  return b;\n}\n" +
		"function pr[T](a: T, b: T): (T, T) {\n  return (a, b);\n}\n" +
		"function three[T](a: T, b: T, c: T): T {\n  return b;\n}\n" +
		"function main(): i32 {\n  let u: u8 = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a: Option[u8] = two(None, Some(1));",
		"let a: Option[u8] = two(Some(1), None);",
		"let a: Option[f32] = two(None, Some(1.5));",
		"let a: Tri[u8] = two(Empty, One(1));",
		"let a: Option[u8] = three(None, Some(1), Some(2));",
		"let a: (Option[u8], Option[u8]) = pr(None, Some(1));",
		"let a: Option[Option[u8]] = two(None, Some(Some(1)));",
		"let a: Option[(u8, f32)] = two(None, Some((1, 1.5)));",
		"let a: Option[u8][] = [two(None, Some(1))];",
		"let a: Bx[Option[u8]] = Bx { v: two(None, Some(1)) };",
		// A later use is the destination.
		"let a = two(None, Some(1)); let b: Option[u8] = a;",
		"let a = two(Some(1), None); let b: Option[u8] = a; let g: boolean = a;",
		"let a = two(None, Some(1)); let b = [a, Some(u)]; let g: boolean = a;",
		// The literal does not fit, or a typed payload decides.
		"let a: Option[u8] = two(None, Some(300));",
		"let a: Option[u8] = two(None, Some(1.5));",
		"let a: Option[u8] = two(None, Some(u));",
		"let a: Option[u16] = two(None, Some(u));",
		"let a: Option[u8] = two(None, None);",
		"let a = two(None, Some(1)); let g: boolean = a;",
	})
}
