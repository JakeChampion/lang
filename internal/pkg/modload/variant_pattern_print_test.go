package modload_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/printer"
)

// The loader keeps the path of the module in a variant pattern that names an
// imported module. The merged program has no such module, so the printer
// writes the variant bare, as it writes a variant in an expression.
func TestMergedProgramPrintsAnImportedVariantPatternBare(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"lib.fern": `pub enum Hash { A, B }
pub function a(): Hash { return A; }`,
		"main.fern": `import "./lib";
function size(h: lib.Hash): i32 {
  match (h) {
    lib.A => { return 32; },
    lib.B => { return 48; }
  }
}
function some(o: Option[lib.Hash]): i32 {
  match (o) {
    Some(lib.A) => { return 1; },
    _ => { return 0; }
  }
}
function main(): i32 { return size(lib.a()) + some(Some(lib.a())); }`,
	})
	out := printer.Format(loadProg(t, filepath.Join(dir, "main.fern")))
	if strings.Contains(out, dir) {
		t.Fatalf("merged program names a module path:\n%s", out)
	}
	for _, want := range []string{"    A => {", "    Some(A) => {"} {
		if !strings.Contains(out, want) {
			t.Errorf("merged program lacks %q:\n%s", want, out)
		}
	}
	merged := filepath.Join(t.TempDir(), "merged.fern")
	if err := os.WriteFile(merged, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	loadProg(t, merged)
}
