package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPollEmptySetInterpWasm(t *testing.T) {
	bin := buildFernCLI(t)
	const src = `import "std/poll";
function main(): i32 {
    let fds: i32[] = [];
    return poll.wait(fds, 0);
}`

	t.Run("interp", func(t *testing.T) {
		cmd := exec.Command(bin, "-interp", "-")
		cmd.Stdin = strings.NewReader(src)
		_ = cmd.Run()
		if code := cmd.ProcessState.ExitCode(); code != 255 {
			t.Errorf("interp poll.wait([], 0) exit = %d, want 255 (-1)", code)
		}
	})

	t.Run("wasm-compiles", func(t *testing.T) {
		dir := t.TempDir()
		srcPath := filepath.Join(dir, "poll.fern")
		if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "poll.wasm")
		if o, err := exec.Command(bin, "-target", "wasm32-wasi", "-o", out, srcPath).CombinedOutput(); err != nil {
			t.Fatalf("wasm build of a poll-using program failed: %v\n%s", err, o)
		}
	})
}
