package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The interpreter refuses a copy to a view that has too few bytes, or that
// has the bytes of a string.
func TestSelfHostInterpRefusesACopyToAView(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	for _, c := range []struct{ name, dst, want string }{
		{"short", "__alloc_u8(4)[1:3]", "length exceeds destination view bounds"},
		{"string", `"abcdef".as_bytes()[1:5]`, "the destination view has the bytes of a string"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := `function fill(dst: [u8]): () {
  unsafe {
    let p = __alloc(4);
    __memset(p, 1, 4);
    __memcpy(__bytes_data(dst), p, 3);
    __free(p, 4);
  }
}

function main(): i32 {
  fill(` + c.dst + `);
  return 0;
}
`
			path := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(cli, "-interp", path, e2eharness.SelfHostStdlibRoot(t)).CombinedOutput()
			if err == nil || !strings.Contains(string(out), c.want) {
				t.Fatalf("err=%v out=%q, want %q", err, out, c.want)
			}
		})
	}
}
