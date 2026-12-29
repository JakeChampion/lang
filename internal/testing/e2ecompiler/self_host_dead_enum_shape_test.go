package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// Only `dead`, which nothing calls, uses the instances of Slot and Pot. The
// drop helpers of the module still name the shapes of their variants.
const deadEnumShapeProg = `enum Slot[T] { Empty, Has(T, i32) }
struct Pot[T] { v: T, n: i32 }
function dead(): i32 {
  let a: Slot[((i32) => i32)[]] = Has([(x: i32): i32 => x], 2);
  let b: Slot[(() => i32, i32)] = Empty;
  let c: Pot[(() => i32)[]] = Pot { v: [(): i32 => 1], n: 2 };
  let k = match (b) { Has(_, n) => n, Empty => c.v.len() };
  return match (a) { Has(_, n) => n + k, Empty => 0 };
}
function main(): i32 {
  function unused(): i32 { return dead(); }
  let s: Slot[string] = Has("a", 5);
  return match (s) { Has(_, n) => n, Empty => 0 };
}
`

func TestSelfHostEnumShapeOfDeadFunction(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(deadEnumShapeProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			if stderr, code := cli.exitOfFileArgs(t, src, target, nil, nil); code != 5 {
				t.Errorf("exit %d, want 5\n%s", code, stderr)
			}
		})
	}
}
