package e2ecompiler

import (
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const plainFuncsSource = `struct Box[T] { v: T }
struct Holder { box: Box[i32], n: i32 }
struct Point { x: i32 }
enum Tree[T] { Leaf(T), Node }
enum Item { Boxed(Box[i32]), Bare(i32) }
trait Makes { function (self: Self) made(): Box[i32]; }
impl Makes for Point { function (self: Self) made(): Box[i32] { return Box { v: self.x }; } }
function same[T](x: T): T { return x; }
function boxed(n: i32): Box[i32] { return Box { v: n }; }
function add(a: i32, b: i32): i32 { return a + b; }
function get(p: Point): i32 { return add(p.x, 1); }
function call_only(): i32 { return same(3); }
function hot_result(): i32 { let b = boxed(3); return b.v; }
function hot_field(h: Holder): i32 { return h.box.v; }
function hot_variant(i: Item): i32 { match (i) { Boxed(b) => { return b.v; }, Bare(n) => { return n; } } }
function hot_method(p: Point): i32 { return p.made().v; }
function hot_literal(): i32 { let t = Leaf(3); return 0; }
function hot_spelled(): i32 { let xs: Box[i32][] = []; return xs.len(); }
function lambda_only(): i32 { let f = (n: i32): i32 => same(n); return f(2); }
function main(): i32 { return get(Point { x: 1 }); }
`

// plainFuncsProg prints the functions of a module that monomorphization passes
// through. Each function with the prefix `hot` gets a generic type from another
// place than its own signature.
const plainFuncsProg = `import "./lexer";
import "./monoplain";
import "./parser";
import "std/process";

function main(): i32 {
  let mod = parser.parse_module(lexer.tokenize(process.arguments()[1]));
  let plain = monoplain.plain_funcs(mod);
  for i in 0..mod.funcs.len() {
    if plain.calls[i] {
      print(mod.funcs[i].name);
    } else if plain.types[i] {
      print(mod.funcs[i].name + " but for its calls");
    }
  }
  let builtin = parser.parse_module(lexer.tokenize("enum Option[T] { Some(T), None } function f(): i32 { return 1; }"));
  if monoplain.plain_funcs(builtin).types[0] {
    print("a module that declares Option has a plain function");
  }
  0
}
`

func TestSelfHostPlainFuncsSeeEachWayToAGenericType(t *testing.T) {
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "parser.fern")
	copySelfHostDriver(t, dir, "monoplain.fern")
	writeResolveProject(t, dir, map[string]string{"plain_funcs_test.fern": plainFuncsProg})
	bin := buildSelfHostBinFor(t, dir, "plain_funcs_test.fern", "plain_funcs_test", e2eharness.TargetX86_64Linux)
	cmd := mvsDriverCommand(t, e2eharness.TargetX86_64Linux, bin)
	cmd.Args = append(cmd.Args, plainFuncsSource)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("driver: %v\n%s", err, out)
	}
	if want := "add\nget\ncall_only but for its calls\nlambda_only but for its calls\nmain\n"; string(out) != want {
		t.Errorf("plain functions = %q, want %q", out, want)
	}
}
