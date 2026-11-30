package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostCheckLetElsePatternPosition(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	decls := "enum S { Rect { w: i32, h: i32 }, Sq { w: i32 }, Circle(i32) }\n"
	cases := []struct{ name, let string }{
		{"positional-arity", "let Circle(x, y) = a else { return 1; };"},
		{"record-on-positional", "let Circle { r } = a else { return 1; };"},
		{"record-unknown-field", "let Rect { w, z } = a else { return 1; };"},
		{"qualified-record-unknown-field", "let S.Rect { q, .. } = a else { return 1; };"},
		{"second-alternative", "let Rect { w, .. } | Sq { w, z } = a else { return 1; };"},
		{"after-at-binding", "let all @ Circle { r } = a else { return 1; };"},
	}
	lead := regexp.MustCompile(`(?m)^[^\s:]+:(\d+):(\d+): error\[E015\]`)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "prog.fern")
			src := decls + "function f(a: S): i32 {\n    " + tc.let + "\n    return 0;\n}\nfunction main(): i32 { return 0; }\n"
			if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			goOut, _ := exec.Command(oracle, "-check", p).CombinedOutput()
			shOut, _ := exec.Command(cli, "-check", p, root).CombinedOutput()
			want := lead.FindStringSubmatch(string(goOut))
			if want == nil {
				t.Fatalf("the Go checker drew no positioned E015\n%s", goOut)
			}
			got := lead.FindStringSubmatch(string(shOut))
			if got == nil || got[1] != want[1] || got[2] != want[2] {
				t.Errorf("self-host E015 not at the Go checker's %s:%s\n--- Go ---\n%s--- self-host ---\n%s", want[1], want[2], goOut, shOut)
			}
		})
	}
}
