package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const codegenCensusSrc = `import "std/process";
@noinline function field(x: i32): i32 { x >> 5 & 1023 }
@noinline function joined(a: i64, b: i64): bool { a < b && b > 30 }
@noinline function shifted(a: i64, b: i64): i64 { a + (b >> 3) }
function main(): i32 {
  let n = process.arguments().len();
  if joined(n as i64, 40) { field(n) + shifted(n as i64, 8) as i32 } else { 0 }
}
`

// scripts/codegen-census reads the text of the emitters, so a change of the
// format of the text must not make its counts 0.
func TestCodegenCensusCountsInstructions(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(codegenCensusSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(e2eharness.RepoPath("scripts", "codegen-census"), "-c", src)
	cmd.Env = append(os.Environ(), "FERN_BIN="+e2eharness.ShippedFern(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		`x86-64-linux +total=(\d+)`, `x86-64-linux .*moves=(\d+)`, `x86-64-linux .*frame=(\d+)`,
		`arm64-linux +total=(\d+)`, `arm64-linux .*moves=(\d+)`, `arm64-linux .*frame=(\d+)`,
		`ubfx +(\d+)`, `ccmp +(\d+)`, `ldp +(\d+)`, `stp +(\d+)`, `shifted operand +(\d+)`,
	} {
		m := regexp.MustCompile(want).FindStringSubmatch(string(out))
		if m == nil {
			t.Errorf("no line for %s:\n%s", want, out)
		} else if n, _ := strconv.Atoi(m[1]); n == 0 {
			t.Errorf("the count of %s is 0:\n%s", want, out)
		}
	}
}
