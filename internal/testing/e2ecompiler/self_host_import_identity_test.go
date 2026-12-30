package e2ecompiler

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// An import names one file, whichever path leads to it, and one name in a file
// names one module.
func TestSelfHostImportIdentity(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	oracle := buildFernCLIBin(t)
	_, runner, loader := buildCheckerModloadDriverX86(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	const manifest = "[package]\nname = \"app\"\n[dependencies]\nlib = { path = \"../lib\", capabilities = [] }\n"
	const number = "pub function f(): i32 { return 1; }\n"
	const text = "pub function f(): string { return \"one\"; }\n"
	const clash = "%s:2:1: error[E086]: import \"./b/util\" has the name `util`, which import \"./a/util\" has already: give one of them a different name with `as`"
	cases := []struct {
		name    string
		files   map[string]string
		refused string // the file of the refusal
	}{
		{name: "a dependency module that two paths reach", files: map[string]string{
			"lib/fern.toml":     "[package]\nname = \"lib\"\n",
			"lib/sub/kind.fern": "pub enum Kind { A, B(i32) }\n",
			"lib/sub/user.fern": "import \"./kind\";\npub function f(k: kind.Kind): i32 { match (k) { A => { return 0; }, B(n) => { return n; } } return 1; }\n",
			"app/fern.toml":     manifest,
			"app/main.fern":     "import \"lib/sub/kind\";\nimport \"lib/sub/user\";\nfunction main(): i32 { return user.f(kind.B(7)); }\n",
		}},
		{name: "a dependency module and a local one with the same path", files: map[string]string{
			"lib/fern.toml":  "[package]\nname = \"lib\"\n",
			"lib/x.fern":     number,
			"app/lib/x.fern": text,
			"app/fern.toml":  manifest,
			"app/main.fern":  "import \"./lib/x\" as near;\nimport \"lib/x\" as far;\nfunction main(): i32 { let s: string = near.f(); return s.len() + far.f(); }\n",
		}},
		{name: "two imports of one module", files: map[string]string{
			"app/a/util.fern": number,
			"app/main.fern":   "import \"./a/util\";\nimport \"./a/util.fern\";\nfunction main(): i32 { return util.f(); }\n",
		}},
		{name: "two modules, one with an alias", files: map[string]string{
			"app/a/util.fern": number,
			"app/b/util.fern": text,
			"app/main.fern":   "import \"./a/util\";\nimport \"./b/util\" as words;\nfunction main(): i32 { return util.f() + words.f().len(); }\n",
		}},
		{name: "two modules with one name", files: map[string]string{
			"app/a/util.fern": number,
			"app/b/util.fern": text,
			"app/main.fern":   "import \"./a/util\";\nimport \"./b/util\";\nfunction main(): i32 { return util.f(); }\n",
		}, refused: "main.fern"},
		{name: "two modules with one name in an imported module", files: map[string]string{
			"app/a/util.fern": number,
			"app/b/util.fern": text,
			"app/m.fern":      "import \"./a/util\";\nimport \"./b/util\";\npub function g(): i32 { return util.f(); }\n",
			"app/main.fern":   "\n\nimport \"./m\";\nfunction main(): i32 { return m.g(); }\n",
		}, refused: "m.fern"},
	}
	for _, tc := range cases {
		root := t.TempDir()
		writeResolveProject(t, root, tc.files)
		app := filepath.Join(root, "app")
		entry := filepath.Join(app, "main.fern")
		for _, compiler := range []struct {
			name string
			args []string
		}{
			{"Go", []string{oracle, "-check", entry}},
			{"self-host", []string{cli, "-check", entry, stdlib}},
			{"module-loader", append(append([]string{}, runner...), loader, entry)},
		} {
			t.Run(tc.name+"/"+compiler.name, func(t *testing.T) {
				cmd := exec.Command(compiler.args[0], compiler.args[1:]...)
				cmd.Dir = app
				out, err := cmd.CombinedOutput()
				if tc.refused == "" {
					if err != nil {
						t.Fatalf("check: %v\n%s", err, out)
					}
					return
				}
				want := strings.Replace(clash, "%s", filepath.Join(app, tc.refused), 1)
				if err == nil || !strings.Contains(string(out), want) {
					t.Fatalf("check: %v\n%s\nwant %q", err, out, want)
				}
			})
		}
	}
}
