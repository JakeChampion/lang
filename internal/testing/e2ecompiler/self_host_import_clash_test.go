package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// Two imports of a file cannot give one name to two modules.
func TestSelfHostImportClashX86_64(t *testing.T) {
	clash := "error[E086]: import \"./b/util\" takes the name \"util\", which import \"./a/util\" has"
	cases := []struct {
		name, main, mid, want string
	}{
		{"in the entry", "import \"./a/util\";\nimport \"./b/util\";\nfunction main(): i32 { return util.f(); }\n", "", "main.fern:2:1: " + clash},
		{"in a module", "import \"./mid\";\nfunction main(): i32 { return mid.f(); }\n", "import \"./a/util\";\nimport \"./b/util\";\npub function f(): i32 { return util.f(); }\n", "mid.fern:2:1: " + clash},
		{"with an alias", "import \"./a/util\" as x;\nimport \"./b/util\" as x;\nfunction main(): i32 { return x.f(); }\n", "", "takes the name \"x\""},
		{"two names", "import \"./a/util\";\nimport \"./b/util\" as other;\nfunction main(): i32 { return util.f() + other.f(); }\n", "", ""},
		{"one module twice", "import \"./a/util\";\nimport \"./a/../a/util\";\nfunction main(): i32 { return util.f(); }\n", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, src := range map[string]string{
				"a/util.fern": "pub function f(): i32 { return 1; }\n",
				"b/util.fern": "pub function f(): i32 { return 2; }\n",
				"mid.fern":    tc.mid,
				"main.fern":   tc.main,
			} {
				path := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(e2eharness.SelfHostCLI(t), "-check", filepath.Join(dir, "main.fern"), e2eharness.SelfHostStdlibRoot(t))
			out, _ := cmd.CombinedOutput()
			code := cmd.ProcessState.ExitCode()
			if tc.want == "" {
				if code != 0 {
					t.Fatalf("-check exit = %d, want 0\n%s", code, out)
				}
				return
			}
			if code == 0 || !strings.Contains(string(out), tc.want) {
				t.Fatalf("-check exit = %d, want a refusal containing %q\n%s", code, tc.want, out)
			}
		})
	}
}
