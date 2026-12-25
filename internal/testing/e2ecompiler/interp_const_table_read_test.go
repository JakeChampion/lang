package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A read of a constant table in a loop costs the same as a read of a local
// that holds the table, on each interpreter. The self-host interpreter runs
// the initializer of a constant one time. The Go interpreter walks the value
// of an assignment one time.
func TestInterpConstTableReadIsNotATableBuild(t *testing.T) {
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	engines := []struct {
		name string
		args []string
	}{
		{"selfhost", []string{e2eharness.SelfHostCLI(t), "-stdlib", stdlib}},
		{"oracle", []string{buildLangBinForInterp(t)}},
	}
	const entries, reads = 8192, 200000
	var table strings.Builder
	for i := 0; i < entries; i++ {
		fmt.Fprintf(&table, "%d, ", i%251)
	}
	program := func(setup, read string) string {
		return fmt.Sprintf(`const TABLE: i32[] = [%s];

const SCALE: i32 = 3;

function main(): i32 {
  %s
  let sum = 0;
  for i in 0..%d {
    sum = sum + %s[i & %d] * SCALE;
  }
  print(sum.to_string());
  return 0;
}
`, table.String(), setup, reads, read, entries-1)
	}
	dir := t.TempDir()
	write := func(name, source string) string {
		entry := filepath.Join(dir, name+".fern")
		if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		return entry
	}
	localEntry := write("local", program("let table = TABLE;", "table"))
	constEntry := write("const", program("", "TABLE"))
	for _, engine := range engines {
		t.Run(engine.name, func(t *testing.T) {
			run := func(entry string) (string, time.Duration) {
				start := time.Now()
				out, err := exec.Command(engine.args[0], append(engine.args[1:], "-interp", entry)...).CombinedOutput()
				if err != nil {
					t.Fatalf("%s: %v\n%s", entry, err, out)
				}
				return string(out), time.Since(start)
			}
			localOut, local := run(localEntry)
			constOut, constant := run(constEntry)
			if constOut != localOut {
				t.Fatalf("the constant read printed %q, and the local read printed %q", constOut, localOut)
			}
			// With a table build for each read, the constant read takes more
			// than twenty times the local read.
			if limit := 4*local + 3*time.Second; constant > limit {
				t.Errorf("%d reads of a constant table of %d entries took %v, and the same reads of a local took %v", reads, entries, constant, local)
			}
		})
	}
}
