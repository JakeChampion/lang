package e2e

import "testing"

// viewBlockArgumentSrc gives a builtin with a `string` parameter a block
// whose arms are views: an `if`, a `match`, and an `if` with a slice of a
// parameter.
const viewBlockArgumentSrc = `import "std/builder";
function either(first: bool, a: str, b: str): i32 {
  let h = builder.new(8);
  h.push(if (first) { a } else { b });
  let n = h.len();
  return n;
}

function one_of(k: i32, a: str, b: str, c: str): i32 {
  let h = builder.new(8);
  h.push(match (k) {
    0 => a,
    1 => b,
    _ => c,
  });
  let n = h.len();
  return n;
}

function part(whole: bool, a: str): string {
  let h = builder.new(8);
  h.push(if (whole) { a } else { slice_unchecked(a, 1, 3) });
  let out = h.take();
  return out;
}

function main(): i32 {
  let x = "four";
  let y = "sixsix";
  let z = "z";
  let n = either(true, x, y) + either(false, x, y) + one_of(0, x, y, z) + one_of(1, x, y, z) + one_of(2, x, y, z);
  if (part(true, x) != "four" || part(false, x) != "ou") {
    return 1;
  }
  return 21 + n;
}
`

func TestViewBlockArgument(t *testing.T) {
	runs := map[string]func(*testing.T, string) int{
		"interp":           runInterpExit,
		"self-host-interp": func(t *testing.T, src string) int { _, code := runSelfHostInterp(t, src); return code },
		"x86-64":           func(t *testing.T, src string) int { _, code := compileAndRunX86_64(t, src); return code },
		"arm64":            func(t *testing.T, src string) int { _, code := compileAndRunArm64(t, src); return code },
		"wasm":             compileAndRunWasmbinMain,
	}
	for name, run := range runs {
		t.Run(name, func(t *testing.T) {
			if got := run(t, viewBlockArgumentSrc); got != 42 {
				t.Fatalf("%s: got %d, want 42", name, got)
			}
		})
	}
}
