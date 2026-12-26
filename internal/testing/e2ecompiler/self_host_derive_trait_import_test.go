package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A derive resolves its trait through the imports of the module that has
// the derive. The import of a different module of the program does not
// make the trait visible, and the diagnostic names the file of the derive.
func TestSelfHostDeriveTraitImportCheck(t *testing.T) {
	primary := e2eharness.SelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	const derived = "@derive(QUALIFIER.Eq)\npub enum Ink { Color, Gray }\npub function same(a: Ink, b: Ink): boolean { return a == b; }\n"
	const entry = "function main(): i32 { return 0; }\n"
	for _, tc := range []struct {
		name string
		// main and ink are the two modules. An empty ink gives a program
		// of one module.
		main, ink string
		// reject names the file that the diagnostic must name, or is empty
		// for a program that the compilers accept.
		reject string
	}{
		{"missing-import", strings.Replace(derived, "QUALIFIER", "cmp", 1) + entry, "", "main.fern"},
		{"imported", "import \"core/cmp\";\n" + strings.Replace(derived, "QUALIFIER", "cmp", 1) + entry, "", ""},
		{"aliased-import", "import \"core/cmp\" as compare;\n" + strings.Replace(derived, "QUALIFIER", "compare", 1) + entry, "", ""},
		{"unimported-qualifier", "import \"core/cmp\" as compare;\n" + strings.Replace(derived, "QUALIFIER", "cmp", 1) + entry, "", "main.fern"},
		{"import-of-the-entry-module", "import \"core/cmp\";\nimport \"./ink\";\n@derive(cmp.Eq)\nenum Side { Front, Back }\n" + entry,
			strings.Replace(derived, "QUALIFIER", "cmp", 1), "ink.fern"},
		{"import-of-an-imported-module", "import \"./ink\";\n@derive(cmp.Eq)\nenum Side { Front, Back }\n" + entry,
			"import \"core/cmp\";\n" + strings.Replace(derived, "QUALIFIER", "cmp", 1), "main.fern"},
		{"each-module-imports", "import \"core/cmp\";\nimport \"./ink\";\n@derive(cmp.Eq)\nenum Side { Front, Back }\n" + entry,
			"import \"core/cmp\" as compare;\n" + strings.Replace(derived, "QUALIFIER", "compare", 1), ""},
		{"alias-of-the-entry-module", "import \"core/cmp\" as compare;\nimport \"./ink\";\n@derive(compare.Eq)\nenum Side { Front, Back }\n" + entry,
			strings.Replace(derived, "QUALIFIER", "compare", 1), "ink.fern"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.fern")
			if err := os.WriteFile(path, []byte(tc.main), 0o644); err != nil {
				t.Fatal(err)
			}
			if tc.ink != "" {
				if err := os.WriteFile(filepath.Join(dir, "ink.fern"), []byte(tc.ink), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for _, compiler := range []struct {
				name, binary string
				args         []string
			}{
				{"go", oracle, []string{"-check", path}},
				{"primary", primary, []string{"-check", path, stdlib}},
			} {
				t.Run(compiler.name, func(t *testing.T) {
					out, err := exec.Command(compiler.binary, compiler.args...).CombinedOutput()
					if (err != nil) != (tc.reject != "") {
						t.Fatalf("check returned %v, reject=%q:\n%s", err, tc.reject, out)
					}
					if tc.reject == "" {
						return
					}
					want := "): unknown trait"
					for _, line := range strings.Split(string(out), "\n") {
						if strings.Contains(line, "E021") && strings.Contains(line, want) {
							if !strings.Contains(line, tc.reject+":") {
								t.Fatalf("the diagnostic must name %s:\n%s", tc.reject, out)
							}
							return
						}
					}
					t.Fatalf("want E021 and %q:\n%s", want, out)
				})
			}
		})
	}
}
