package checker

import "testing"

// A lambda with no written result type takes the result of the function type
// that its `let` annotates, as stamp_lambda_ret of compiler/parser.fern gives it.
func TestLetFunctionTypeGivesLambdaResult(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		code string
	}{
		{"widened value", `let f: (i32) => i64 = (x: i32) => x;`, ""},
		{"block body", `let f: (i32) => i64 = (x: i32) => { return x; };`, ""},
		{"literal", `let f: (i32) => f64 = (x: i32) => 1;`, ""},
		{"payload", `let f: (i32) => Option[i64] = (x: i32) => Some(5);`, ""},
		{"void call", `let f: (i32) => () = (x: i32) => print(x.to_string());`, ""},
		{"once", `let f: once (i32) => i64 = once (x: i32) => x;`, ""},
		{"refused value", `let f: (i32) => string = (x: i32) => x;`, "E002"},
		{"narrower result", `let f: (i32) => u8 = (x: i32) => x;`, "E002"},
		{"void result with a value", `let f: (i32) => () = (x: i32) => x;`, "E002"},
		{"once refused value", `let f: once (i32) => string = once (x: i32) => x;`, "E002"},
		{"nested lambda", `let f: (i32) => (i32) => i64 = (x: i32) => (y: i32) => y;`, ""},
		{"missing return", `let f: (i32) => i64 = (x: i32) => { print("a"); };`, "E052"},
		{"written result is kept", `let f: (i32) => i64 = (x: i32): i32 => x;`, "E003"},
		{"array element", `let fs: ((i32) => i64)[] = [(x: i32) => x];`, ""},
		{"tuple part", `let p: ((i32) => i64, i32) = ((x: i32) => x, 1);`, ""},
		{"payload of Some", `let o: Option[(i32) => i64] = Some((x: i32) => x);`, ""},
		{"nested parts", `let d: (((i32) => i64)[], Option[() => i64]) = ([(x: i32) => x], Some(() => 1));`, ""},
		{"refused array element", `let fs: ((i32) => i64)[] = [(x: i32) => "a"];`, "E002"},
		{"written result of an element is kept", `let fs: ((i32) => i64)[] = [(x: i32): i32 => x];`, "E003"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 {\n  "+tc.body+"\n  return 0;\n}\n")
			if got := firstErrCode(err); got != tc.code {
				t.Fatalf("want code %q, got %q: %v", tc.code, got, err)
			}
		})
	}
}

// Each other place with a function type gives a lambda its result type too.
func TestPlaceGivesLambdaResult(t *testing.T) {
	const decls = `struct H { k: (i32) => Option[i64] }
function call(k: (i32) => i64): i64 { return k(1); }
function none(k: () => Option[i32]): i32 { return 0; }
function unit(k: () => ()): i32 { return 0; }
function same[T](k: (T) => Option[T]): i32 { return 0; }
function second[T, U](x: U, k: (T) => Option[U]): i32 { return 0; }
function made(): () => Option[i32] { return () => None; }
`
	for _, tc := range []struct {
		name string
		body string
		code string
	}{
		{"widened argument", `let a = call((x: i32) => x);`, ""},
		{"open argument", `let a = none(() => None);`, ""},
		{"parameter binds the result", `let a = same((x: i32) => None);`, ""},
		{"field", `let h = H { k: (x: i32) => None };`, ""},
		{"assignment", `let f = made(); f = () => None;`, ""},
		{"refused argument", `let a = call((x: i32) => "s");`, "E002"},
		{"refused field", `let h = H { k: (x: i32) => 1 };`, "E002"},
		{"written result is kept", `let a = call((x: i32): i32 => x);`, "E038"},
		{"value at a unit result", `let a = unit(() => 1);`, "E038"},
		{"result that only another argument binds", `let a = second(1i64, (x: i32) => None);`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkSource(t, decls+"function main(): i32 {\n  "+tc.body+"\n  return 0;\n}\n")
			if got := firstErrCode(err); got != tc.code {
				t.Fatalf("want code %q, got %q: %v", tc.code, got, err)
			}
		})
	}
}
