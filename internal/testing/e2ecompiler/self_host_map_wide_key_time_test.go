package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A 64-bit key with two equal halves must not share its hash with the other
// keys of that form. If it does, each probe reads all the entries.
func TestSelfHostMapPackedWideKeysRunInLinearTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	dir := t.TempDir()
	src, bin := filepath.Join(dir, "packed.fern"), filepath.Join(dir, "packed")
	program := `import "core/map";
import "std/process";
function main(): i32 {
  let n = (process.arguments().len() - 1) * 20000;
  let m: Map[i64, i32] = map_new(16);
  for i in 0..n {
    let x = i as i64;
    m = m.insert(x << 32 | x, i);
  }
  return if (m.len() == n) { 0 } else { 1 };
}
`
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(cli, "-target", e2eharness.HostSelfHostTarget(), "-o", bin, src, e2eharness.SelfHostStdlibRoot(t)).CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	loads := [][]string{nil, {"x"}, {"x", "x", "x", "x"}}
	base, short, long, over := growthTimes(8, func(i int) time.Duration {
		return cpuTime(t, bin, loads[i]...)
	})
	t.Logf("no entries: %v, 20000 entries: +%v, 80000 entries: +%v", base, short, long)
	if over {
		t.Errorf("20000 entries take %v and 80000 entries take %v: the time grows faster than the count", short, long)
	}
}
