package printer

import (
	"strings"
	"testing"
)

func TestFormatKeepsTheOrderOfADynType(t *testing.T) {
	src := `trait A {
  function (self: Self) a(): i32;
}

trait B {
  function (self: Self) b(): i32;
}

trait It {
  type X;
  type Y;
  function (self: Self) n(): i32;
}

function f(d: dyn B + A): i32 {
  return d.a();
}

function g(d: dyn It[Y = i32, X = string] + A): i32 {
  return d.n();
}
`
	got := formatSrc(t, src)
	for _, want := range []string{"d: dyn B + A)", "d: dyn It[Y = i32, X = string] + A)"} {
		if !strings.Contains(got, want) {
			t.Errorf("the output has no %q:\n%s", want, got)
		}
	}
}
