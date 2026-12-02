package e2ecompiler

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/stdlib"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// One test for the whole standard library took 20 minutes in one worker.
// The four tests each take a quarter of the modules.
func TestSelfHostCheckAcceptsStdlibImportsPart0(t *testing.T) { checkStdlibImports(t, 0) }
func TestSelfHostCheckAcceptsStdlibImportsPart1(t *testing.T) { checkStdlibImports(t, 1) }
func TestSelfHostCheckAcceptsStdlibImportsPart2(t *testing.T) { checkStdlibImports(t, 2) }
func TestSelfHostCheckAcceptsStdlibImportsPart3(t *testing.T) { checkStdlibImports(t, 3) }

const stdlibImportParts = 4

func checkStdlibImports(t *testing.T, part int) {
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "fern.fern")
	var driver string
	var runner []string
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		driver = buildSelfHostBinArm64Darwin(t, dir, "fern.fern", "fern")
	} else {
		var gcc string
		gcc, runner = x86_64Tooling(t)
		driver = buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	}
	native := buildLangBinForInterp(t)
	root, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatal(err)
	}
	var mods []string
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || stdlib.ModuleName(p) == "" {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		mods = append(mods, stdlib.ModuleName(filepath.ToSlash(rel)))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) < 50 {
		t.Fatalf("found %d stdlib modules under %s — the walk is not reading the stdlib", len(mods), root)
	}
	sort.Strings(mods)
	for i, mod := range mods {
		if i%stdlibImportParts != part {
			continue
		}
		t.Run(mod, func(t *testing.T) {
			path := filepath.Join(dir, strings.ReplaceAll(mod, "/", "_")+".fern")
			src := "import \"" + mod + "\";\nfunction main(): i32 { return 0; }\n"
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, exit := e2eharness.CheckSourceVerdict(t, native, src); exit != 0 {
				t.Fatalf("native checker rejected the import: exit %d\n%s", exit, out)
			}
			cmd := runX86_64Bin(runner, driver)
			cmd.Args = append(cmd.Args, "-check", path, root)
			out, err := cmd.CombinedOutput()
			if err != nil || len(out) != 0 {
				t.Errorf("self-host -check: %v\n%s", err, out)
			}
		})
	}
}
