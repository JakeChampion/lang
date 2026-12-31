package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestSelfHostRcCertifyRawBytes pins the count of the raw bytes that a
// runtime helper allocates. `raw_alloc` gives a unit, and only `raw_string`
// takes it. A store of the address of the bytes is a word, so the helpers
// that build an argv or a path in raw memory are proved. The exec helper
// releases its path after a failed exec.
func TestSelfHostRcCertifyRawBytes(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `import "std/filesystem";
import "std/process";
function main(): i32 {
  let n = 0;
  match (filesystem.entries(".")) {
    Ok(names) => {
      n = names.len();
    },
    Err(_) => {}
  }
  let r = process.run_text("/bin/true", [], "");
  return n + r.exit_code;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=report", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("report compile: exit %d\n%s", code, out)
	}
	for _, fn := range []string{"__fern_read_dir", "__fern_subprocess", "__fern_sp_exec_at"} {
		if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census ` + fn + ` tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
			t.Errorf("%s: want every value proved and no finding:\n%s", fn, out)
		}
	}
}
