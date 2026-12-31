package e2ecompiler

import "testing"

// A destination gives its type to the literals of an argument whose parameter
// type names more than one type parameter (#22035).
func TestSelfHostCheckTwoTypeParamsDestAgreesWithGo(t *testing.T) {
	before := "struct Pair[A, B] { a: A, b: B }\n" +
		"function pid[A, B](p: Pair[A, B]): Pair[A, B] { return p; }\n" +
		"function swp[A, B](p: Pair[A, B]): Pair[B, A] { return Pair { a: p.b, b: p.a }; }\n" +
		"function tid[A, B](p: (A, B)): (A, B) { return p; }\n" +
		"function main(): i32 {\n  let m: i64 = 3;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		// The destination gives the type.
		"let w: (u8, i64) = tid((1, 2)); let g: bool = w;",
		"let w: (u8, i64) = tid((1, m)); let g: bool = w;",
		"let w: Pair[u8[], i64] = pid(Pair { a: [1], b: m }); let g: bool = w;",
		"let w: Pair[i64, u8[]] = swp(Pair { a: [1], b: 2 }); let g: bool = w;",
		"let w: Pair[u8[], i64] = pid(pid(Pair { a: [1], b: m })); let g: bool = w;",
		// With no destination, the literals keep their default type.
		"let w = tid((1, m)); let g: bool = w;",
		// A value that the destination does not take.
		"let w: (u8, i64) = tid((300, 2));",
		"let w: (u8, i32) = tid((1, m));",
		"let w: (u8, string) = tid((1, 2));",
		"let w: (u8, i64) = tid((1, 2.5));",
		"let w: (u8, i64) = tid((1.5, 2.5));",
		"let w: (u8, (i64, i32)) = tid((1, (2.5, 3)));",
	})
}

// The check refuses a float literal in a struct or variant literal at its
// argument, and the message names the types that the destination gives (#22084).
func TestSelfHostCheckRefusedFloatInLiteralAgreesWithGo(t *testing.T) {
	before := "struct Box[T] { v: T }\n" +
		"struct Pair[A, B] { a: A, b: B }\n" +
		"struct Wrap[A, B] { p: (A, B), n: i32 }\n" +
		"enum Two[A, B] { Both(A, B), Neither }\n" +
		"function bid[T](p: Box[T]): Box[T] { return p; }\n" +
		"function ub[T](p: Box[T]): T { return p.v; }\n" +
		"function arr[T](p: Box[T][]): T { return p[0].v; }\n" +
		"function opt[T](p: Option[T]): Option[T] { return p; }\n" +
		"function pid[A, B](p: Pair[A, B]): Pair[A, B] { return p; }\n" +
		"function pt[T](p: Pair[T, i32]): Pair[T, i32] { return p; }\n" +
		"function wid[A, B](p: Wrap[A, B]): Wrap[A, B] { return p; }\n" +
		"function tid[A, B](p: Two[A, B]): Two[A, B] { return p; }\n" +
		"function oid[A, B](p: (Option[A], B)): (Option[A], B) { return p; }\n" +
		"function same[A, B](x: (A, B), y: (A, B)): (A, B) { return y; }\n" +
		"function id[T](x: T): T { return x; }\n" +
		"function dft[T](p: Box[T], n: i32 = 3): Box[T] { return p; }\n" +
		"function main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let w: Box[u8] = bid(Box { v: 1.5 });",
		"let w: Box[u8] = bid(Box { v: -1.5 });",
		"let w: Box[u8[]] = bid(Box { v: [1.5] });",
		"let w: Box[(u8, i32)] = bid(Box { v: (1.5, 2) });",
		"let w: u8 = ub(Box { v: 1.5 });",
		"let w: u8 = arr([Box { v: 1 }, Box { v: 2.5 }]);",
		"let w: Option[u8] = opt(Some(1.5));",
		"let w: Pair[u8, i64] = pid(Pair { a: 1.5, b: 2 });",
		"let w: Pair[u8, i64] = pid(Pair { b: 2, a: 1.5 });",
		"let w: Pair[i64, u8] = pid(Pair { a: 2, b: 1.5 });",
		"let w: Pair[u8, i64] = pid(Pair { a: 1.5, b: 2.5 });",
		"let w: Pair[u8, i32] = pt(Pair { a: 1.5, b: 2 });",
		"let w: Wrap[u8, i64] = wid(Wrap { p: (1.5, 2), n: 1 });",
		"let w: Two[u8, i64] = tid(Both(1.5, 2));",
		"let w: Two[i64, u8] = tid(Both(2, 1.5));",
		"let w: (Option[u8], i64) = oid((Some(1.5), 2));",
		"let w: (u8, i64) = same((1, 2.5), (1.5, 2));",
		"let w: (u8, i64) = same((1, 2.5), (1, 2));",
		// The destination takes the float.
		"let w: Box[f32] = bid(Box { v: 1.5 }); let g: bool = w;",
		"let w: Pair[f32, i64] = pid(Pair { a: 1.5, b: 2 }); let g: bool = w;",
		"let w: Two[f32, u8] = tid(Both(1.5, 200)); let g: bool = w;",
		// A field that names no type parameter.
		"let w: Wrap[u8, i64] = wid(Wrap { p: (1, 2), n: 2.5 });",
		// A parameter type that is the type parameter refuses at the variable.
		"let w: Box[Option[u8]] = bid(Box { v: Some(1.5) });",
		"let w: Box[u8] = id(Box { v: 1.5 });",
		// A call that omits an argument with a default value.
		"let w: Box[u8] = dft(Box { v: 1.5 });",
		"let w: Box[u8] = dft(Box { v: 1 }); let g: bool = w;",
		// A literal that needs 64 bits beside a literal of another type.
		"let w: Two[u8, i64] = tid(Both(1, 5000000000)); let g: bool = w;",
	})
}
