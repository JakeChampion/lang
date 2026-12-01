package e2ecompiler

import (
	"strings"
	"testing"
)

// A closure in a match arm or its guard shares each binding that the arm
// assigns after the closure is made, in a value arm and a statement arm.
func TestSelfHostInterpMatchArmCaptures(t *testing.T) {
	const src = `import "std/i32";
enum E { A(i32), B }
function pick(e: E): i32 {
  let x = 1;
  let r = match (e) {
    E.A(n) => {
      let f = () => x + n;
      x = 10;
      f()
    },
    E.B => {
      let g = () => { x = x + 5; };
      g();
      x
    }
  };
  return r + x;
}
function main(): i32 {
  print(pick(E.A(2)).to_string());
  print(pick(E.B).to_string());
  let y = 0;
  match (E.A(4)) {
    E.A(m) when (() => m + y)() > 3 => {
      let h = () => y;
      y = m;
      print(h().to_string());
    },
    _ => { print("no"); }
  }
  return 0;
}
`
	got := strings.TrimSpace(runSelfHostInterp(t, "arm_capture.fern", src))
	if want := "22\n12\n4"; got != want {
		t.Fatalf("self-host interp printed %q, want %q", got, want)
	}
}
