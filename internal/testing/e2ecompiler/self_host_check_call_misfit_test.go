package e2ecompiler

import "testing"

// A destination can give type arguments to a generic call whose result it
// cannot hold. Each place then refuses the result.
func TestSelfHostCheckGenericCallAtAPlaceItDoesNotFitAgreesWithGo(t *testing.T) {
	before := "struct It[T] { xs: T[] }\nfunction of[T](xs: T[]): It[T] { It { xs: xs } }\n" +
		"function two[T](x: T, n: i32): (T, i32) { (x, n) }\nfunction id[T](x: T): T { x }\n" +
		"function take(n: i32): i32 { n }\n"
	linesAgreeWithGo(t, before, "\nfunction main(): i32 { 0 }\n", []string{
		"function f(): i32 { return of([1, 2]); }",
		"function f(): i32 { of([1, 2]) }",
		"function f(): i32 { let s: string = of([1, 2]); 0 }",
		"function f(): i32 { let s = \"a\"; s = of([1, 2]); 0 }",
		"function f(): i32 { take(of([1, 2])) }",
		"function f(): It[string] { return of([1, 2]); }",
		"function f(): i32[] { return of([1, 2]); }",
		"function f(): (i64, string) { return two(5, 1); }",
		"function f(): (i64, i32) { return two(5, 1); }",
		"function f(): It[i64] { return of([1, 2]); }",
		"function f(n: i32): i64[] { return id([n]); }",
		"function f(n: i32): u8[] { return id([n]); }",
	})
}
