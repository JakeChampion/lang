package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const taskFreeProgram = `import "std/clock";

function main(): i32 {
  clock.sleep_millis(1);
  clock.sleep_nanos(1000);
  return 0;
}
`

// A program that makes no task has no current task, so the task arm of
// `clock.sleep_millis` and the task runtime are not in its binary.
func TestSelfHostTaskFreeProgramLinksNoTaskRuntime(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(taskFreeProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	asm := filepath.Join(t.TempDir(), "out.s")
	cmd := runX86_64Bin(cli.runner, cli.bin, "-target", "x86-64-linux", "-emit", "asm", "-o", asm, src, cli.stdlib)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("self-host CLI: %v\n%s", err, msg)
	}
	text, err := os.ReadFile(asm)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"__fern_task_", "park_until", "in_task"} {
		if strings.Contains(string(text), name) {
			t.Errorf("the assembly of a program with no task names %s", name)
		}
	}
}
