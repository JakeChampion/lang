package e2ecompiler

import (
	"strings"
	"testing"
)

const methodCallPlaceBefore = `import "core/map";
import "std/option";
struct P { s: string }
struct Box[T] { v: T }
struct Flag { v: bool }
struct Num { v: i64 }
trait Make { function make(s: string): Self; }
impl Make for i64 { function make(s: string): i64 { s.len() as i64 } }
impl Make for string { function make(s: string): string { s + "!" } }
function (p: P) build[T: Make](): T { T.make(p.s) }
function (p: P) opt[T: Make](): Option[T] { Some(T.make(p.s)) }
function (p: P) pair[T: Make, W](w: W): (T, W) { (T.make(p.s), w) }
function (p: P) flag(b: bool): i32 { 1 }
function (p: P) num(n: i64): i64 { n }
function free[T: Make](p: P): T { T.make(p.s) }
function id[T](a: T): T { a }
function flag(b: bool): i32 { 1 }
function num(n: i64): i64 { n }
function some_flag(b: Option[bool]): i32 { 1 }
function returned(p: P): bool { p.build() }
function main(): i32 {
  let p = P { s: "abcd" };
  let on = p.s.len() > 2;
  `

// Each @ is the place of a call whose type parameter only its place binds.
var openCallPlaces = []string{
	"let n: bool = @;",
	"let n: i64 = @;",
	"flag(@);",
	"num(@);",
	"p.flag(@);",
	"p.num(@);",
	"some_flag(Some(@));",
	"let f = Flag { v: @ };",
	"let f = Num { v: @ };",
	"let b: Box[bool] = Box { v: @ };",
	"let a: bool[] = [@];",
	"let a: bool[] = []; a = a.append(@);",
	"let a: i64[] = []; a = a.append(@);",
	"let n = true; n = @;",
	"let n: bool = if on { @ } else { true };",
	"let n: bool = { let z = 1; @ };",
	"let n: (bool, i32) = (@, 1);",
	"let n: ((i32, bool), i32)[] = [((1, @), 2)];",
	"let n: Option[Option[bool]] = Some(Some(@));",
	"let n: Result[i64, bool] = Err(@);",
	"let m: Map[string, bool] = Map { \"k\": @ };",
	"let m: Map[string, i64] = Map { \"k\": @ };",
	"let f = (q: P): bool => @;",
	"let n: bool = id(@);",
	"let n: i64 = id(@);",
	"id[bool](@);",
	"let n = @;",
	"let n = (@, 1);",
	"let n = [@];",
}

func openCallPlacesWith(call string) []string {
	var lines []string
	for _, place := range openCallPlaces {
		lines = append(lines, strings.ReplaceAll(place, "@", call))
	}
	return lines
}

// A method call takes a type parameter that no argument binds from its place,
// and its bound is checked there, as for a call of a free function (#22706).
func TestSelfHostCheckMethodCallPlaceAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, methodCallPlaceBefore, "\n  return 0;\n}\n", openCallPlacesWith("p.build()"))
}

func TestSelfHostCheckFreeCallPlaceAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, methodCallPlaceBefore, "\n  return 0;\n}\n", openCallPlacesWith("free(p)"))
}

// The type arguments of a method come in the order that it declares them.
func TestSelfHostCheckMethodTypeArgumentOrderAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, methodCallPlaceBefore, "\n  return 0;\n}\n", []string{
		"let t: (i64, string) = p.pair(\"w\");",
		"let t: (bool, string) = p.pair(\"w\");",
		"let t = p.pair[string, i32](5);",
		"let t = p.pair[i32, string](5);",
		"let t = p.pair(\"w\");",
		"some_flag(p.opt());",
		"let n: (Option[bool], i32) = (p.opt(), 1);",
		"let n: (Option[i64], i32) = (p.opt(), 1);",
	})
}
