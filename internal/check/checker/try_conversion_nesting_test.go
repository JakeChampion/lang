package checker

import (
	"strings"
	"testing"
	"time"
)

// Each `?` here converts its error. A second check of the operand at each level
// would take 2^40 checks.
func TestNestedConvertingTryChecksEachOperandOnce(t *testing.T) {
	const depth = 40
	src := `enum Er { Bad }
enum Wide { Wrapped }
trait From[T] { function from(e: T): Self; }
impl From[Er] for Wide { function from(e: Er): Wide { return Wrapped; } }
function one(n: i64): Result[i64, Er] { return Ok(n); }
function f(): Result[i64, Wide] { let n: i64 = ` + strings.Repeat("one(", depth) + "1" + strings.Repeat(")?", depth) + `; return Ok(n); }
function main(): i32 { return 0; }
`
	done := make(chan error, 1)
	go func() { done <- checkTwice(t, src) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatalf("%d nested `?` did not check in 30 s", depth)
	}
}
