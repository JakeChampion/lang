package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelfHostAmbiguousMethodRankedByImports(t *testing.T) {
	files := map[string]string{
		"shape.fern": "pub struct P { v: i32 }\n",
		"a.fern":     "import \"./shape\";\npub trait A { function (self: Self) scale(): i32; }\nimpl A for shape.P { function (self: Self) scale(): i32 { return self.v; } }\n",
		"b.fern":     "import \"./shape\";\npub trait B { function (self: Self) scale(): i32; }\nimpl B for shape.P { function (self: Self) scale(): i32 { return self.v + 1; } }\n",
		"ab.fern":    "import \"./a\";\nimport \"./b\";\npub function both(): i32 { return 0; }\n",
	}
	cases := []e074Case{
		{"direct-import-outranks", "import \"./shape\";\nimport \"./a\";\nimport \"./ab\";\nfunction main(): i32 { let p: shape.P = shape.P { v: 3 }; return p.scale() + ab.both(); }\n", false},
		{"two-direct-imports-tie", "import \"./shape\";\nimport \"./a\";\nimport \"./b\";\nfunction main(): i32 { let p: shape.P = shape.P { v: 3 }; return p.scale(); }\n", true},
	}
	checkE074Ranking(t, files, cases)
}

// Two modules declare the inherent array method total. A direct import
// outranks a module that the program reaches only through another import, and
// two direct imports tie.
func TestSelfHostAmbiguousInherentMethodRankedByImports(t *testing.T) {
	files := map[string]string{
		"a.fern":   "pub function (xs: i32[]) total(): i32 { return xs.len(); }\n",
		"b.fern":   "pub function (xs: i32[]) total(): i32 { return 0; }\npub function base(): i32 { return 0; }\n",
		"via.fern": "import \"./b\";\npub function both(): i32 { return b.base(); }\n",
	}
	cases := []e074Case{
		{"direct-import-outranks", "import \"./a\";\nimport \"./via\";\nfunction main(): i32 { let xs: i32[] = [1, 2]; return xs.total() + via.both(); }\n", false},
		{"two-direct-imports-tie", "import \"./a\";\nimport \"./b\";\nfunction main(): i32 { let xs: i32[] = [1, 2]; return xs.total() + b.base(); }\n", true},
	}
	checkE074Ranking(t, files, cases)
}

type e074Case struct {
	name string
	main string
	want bool
}

// checkE074Ranking writes files and each case's main.fern to a directory, and
// checks that both checkers report E074 exactly when the case wants it.
func checkE074Ranking(t *testing.T, files map[string]string, cases []e074Case) {
	t.Helper()
	_, runner, driverBin := buildCheckerModloadDriverX86(t)
	fern := buildFernCLIBin(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, src := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			entry := filepath.Join(dir, "main.fern")
			if err := os.WriteFile(entry, []byte(c.main), 0o644); err != nil {
				t.Fatal(err)
			}
			goOut, _ := exec.Command(fern, "-check", entry).CombinedOutput()
			if got := strings.Contains(string(goOut), "E074"); got != c.want {
				t.Errorf("Go checker: E074 = %v, want %v\n%s", got, c.want, goOut)
			}
			shOut := checkFileModload(t, runner, driverBin, entry)
			if got := strings.Contains(shOut, "E074"); got != c.want {
				t.Errorf("self-host checker: E074 = %v, want %v\n%s", got, c.want, shOut)
			}
		})
	}
}
