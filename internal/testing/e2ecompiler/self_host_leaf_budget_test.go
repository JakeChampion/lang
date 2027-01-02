package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The program has more than 20,000 ops, so the copies of `pair` and `some`
// have a budget. The later calls stay calls, and each reads its own second
// word, not the word of the last copied body.
func TestSelfHostLeafCallsPastTheBudget(t *testing.T) {
	const calls = 1500
	pairs := int32(0)
	somes := int32(0)
	var pairCalls, someCalls strings.Builder
	for i := range calls {
		fmt.Fprintf(&pairCalls, "  let (a%d, b%d) = pair(k, t);\n  t = (t * 3 + a%d) ^ b%d;\n", i, i, i, i)
		pairs = (pairs*3 + 1 + pairs) ^ (pairs + 1)
		someCalls.WriteString("  t = t * 3 + some(k)?;\n")
		somes = somes*3 + 1
	}
	prog := `import "std/process";

function pair(k: i32, j: i32): (i32, i32) { return (k + j, k * j + 1); }
function some(k: i32): Option[i32] { return if (k > 0) { Some(k) } else { None }; }
function pairs(k: i32): i32 {
  let t = 0;
` + pairCalls.String() + `  return t;
}
function somes(k: i32): Option[i32] {
  let t = 0;
` + someCalls.String() + `  return Some(t);
}
function main(): i32 {
  let k = process.arguments().len();
  if (pairs(k) != ` + fmt.Sprint(pairs) + `) { return 1; }
  return match (somes(k)) { Some(v) => if (v == ` + fmt.Sprint(somes) + `) { 0 } else { 2 }, None => 3 };
}
`
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			if stderr, code := cli.exitOfFileArgs(t, src, target, nil, nil); code != 0 {
				t.Errorf("exit %d, want 0\n%s", code, stderr)
			}
		})
	}
}
