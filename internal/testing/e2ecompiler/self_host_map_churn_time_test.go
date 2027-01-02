package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The time of a remove and an insert must not depend on the number of
// entries. When deleted slots fill the table, each probe for an absent key
// reads the full table.
func TestSelfHostMapRemoveAndInsertRunInLinearTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	dir := t.TempDir()
	src, bin := filepath.Join(dir, "churn.fern"), filepath.Join(dir, "churn")
	program := `import "core/map";
import "std/process";
function main(): i32 {
  let live = (process.arguments().len() - 1) * 2000;
  let m: Map[i32, i32] = map_new(16);
  for i in 0..live {
    m = m.insert(i, i);
  }
  for k in 0..live * 100 {
    m = m.remove(k);
    m = m.insert(k + live, k);
  }
  return if (m.len() == live) { 0 } else { 1 };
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
	t.Logf("no entries: %v, 2000 entries: +%v, 8000 entries: +%v", base, short, long)
	if over {
		t.Errorf("2000 entries take %v and 8000 entries take %v: the time grows faster than the count", short, long)
	}
}
