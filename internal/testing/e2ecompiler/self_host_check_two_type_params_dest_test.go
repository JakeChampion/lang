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
