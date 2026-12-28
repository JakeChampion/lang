package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jakechampion/lang/internal/tools/tty"
)

func TestArm64DarwinIsatty(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "isatty.fern")
	prog := `import "std/terminal";
function main(): i32 {
  if (!terminal.is_terminal(3)) {
    return 1;
  }
  if (!terminal.is_terminal(4)) {
    return 2;
  }
  if (terminal.is_terminal(5)) {
    return 3;
  }
  return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "isatty")
	if o, err := exec.Command(bin, "-target", "arm64-darwin", "-o", out, src).CombinedOutput(); err != nil {
		t.Fatalf("native arm64-darwin build failed: %v\n%s", err, o)
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	ptmx, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open /dev/ptmx: %v", err)
	}
	defer ptmx.Close()
	master, slave, err := tty.OpenPTY()
	if err != nil {
		t.Fatalf("OpenPTY: %v", err)
	}
	defer master.Close()
	defer slave.Close()
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	cmd := exec.Command(out)
	cmd.ExtraFiles = []*os.File{ptmx, slave, null}
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("isatty disagrees with Darwin's libc: %v\n%s", err, o)
	}
}
