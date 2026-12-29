package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The worker releases more than the quarantine holds, and then it copies its
// result into the region. The names are shared, so the copy keeps a table of
// them, and the growth of the table evicts blocks. An evicted block of the
// arena of the worker must not go into the result: the parent cannot read it.
const quarantineWorkerSrc = `import "std/worker";

function shared_names(churn: i32): string[] {
  let total = 0;
  for i in 0..churn {
    let block: string[] = [i.to_string(), "b"];
    total += block.len();
  }
  let names: string[] = [];
  for i in 0..20000 {
    let name = "name " + (i + total - total).to_string();
    names = names.append(name);
    names = names.append(name);
  }
  return names;
}

function main(): i32 {
  let names = worker.spawn((): string[] => shared_names(200000)).join();
  for i in 0..names.len() {
    if (names[i] != "name " + (i / 2).to_string()) {
      print("wrong at " + i.to_string());
      return 1;
    }
  }
  print("ok");
  return 0;
}
`

func TestSelfHostSanitizeWorkerResultPastQuarantine(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			src, bin := filepath.Join(dir, "main.fern"), filepath.Join(dir, "main")
			if err := os.WriteFile(src, []byte(quarantineWorkerSrc), 0o644); err != nil {
				t.Fatal(err)
			}
			compile := runX86_64Bin(cli.runner, cli.bin, "-sanitize", "-quarantine", "1M", "-target", target, "-o", bin, src, cli.stdlib)
			compile.Env = childEnv()
			if out, err := compile.CombinedOutput(); err != nil {
				t.Fatalf("compile: %v\n%s", err, out)
			}
			run := runX86_64Bin(cli.runner, bin)
			if target == "arm64-linux" {
				run = runArm64Bin(qemu, bin)
			}
			out, err := run.CombinedOutput()
			if err != nil || !strings.HasPrefix(string(out), "ok\n") {
				t.Fatalf("the program failed: %v\n%s", err, out)
			}
			assertBalancedCensus(t, string(out))
		})
	}
}
