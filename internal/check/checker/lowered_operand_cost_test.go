package checker

import (
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/pkg/modload"
)

// A node that the checker makes around an operand does not check the operand
// again. A second check at each level takes 2^40 checks here.
func TestNestedLoweredOperandsAreCheckedOnce(t *testing.T) {
	nest := func(open, x, end string) string {
		return strings.Repeat(open, 40) + x + strings.Repeat(end, 40)
	}
	const errs = `import "core/convert";
trait Shown { function (self: Self) shown(): i32; }
struct A { a: i32 }
struct B { b: i32 }
impl Shown for A { function (self: A) shown(): i32 { self.a } }
impl convert.From[A] for B { function from(e: A): B { B { b: e.a } } }
function one(x: i64): Result[i64, A] { Ok(x) }
`
	const vec = `import "core/cmp";
import "core/ops";
@derive(cmp.Eq, cmp.Ord)
struct V { x: i32 }
impl ops.Add for V { function (self: V) add(o: V): V { V { x: self.x + o.x } } }
impl ops.Neg for V { function (self: V) neg(): V { V { x: -self.x } } }
function pick[T](b: bool, v: T): T { v }
`
	for name, src := range map[string]string{
		"? through From": errs + "function f(): Result[i64, B] { Ok(" + nest("one(", "1", ")?") + ") }",
		"? to dyn":       errs + "function f(): Result[i64, dyn Shown] { Ok(" + nest("one(", "1", ")?") + ") }",
		"integer cast":   "function g(x: Option[u8]): i32 { 1 }\nfunction f(y: i32): i32 { " + nest("g(", "y", " as? u8)") + " }",
		"char cast":      "function g(x: Option[char]): i32 { 1 }\nfunction f(y: i32): i32 { " + nest("g(", "y", " as? char)") + " }",
		"checked sum":    "function g(x: Option[i32]): i32 { 1 }\nfunction f(y: i32): i32 { " + nest("g(", "y", " +? 1)") + " }",
		"operator":       vec + "function f(v: V): V { " + nest("", "v", " + v") + " }",
		"generic sum":    vec + "function f[T: ops.Add](v: T): T { " + nest("", "v", " + v") + " }",
		"negation":       vec + "function f(v: V): V { " + nest("-(", "v", ")") + " }",
		"equality":       vec + "function f(v: V): V { " + nest("pick(", "v", " == v, v)") + " }",
		"order":          vec + "function f(v: V): V { " + nest("pick(", "v", " < v, v)") + " }",
	} {
		t.Run(name, func(t *testing.T) {
			prog, _, err := modload.LoadSource(src + "\nfunction main(): i32 { 0 }")
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := Check(prog)
				done <- err
			}()
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(time.Minute):
				t.Fatal("the check of 40 levels did not end in 1 minute")
			}
		})
	}
}
