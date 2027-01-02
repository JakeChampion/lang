package grammar

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestEditorQueriesFitTheGrammar(t *testing.T) {
	run := treeSitter(t)
	if out, err := exec.Command("../../../scripts/editor-queries", "--check").CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
	sample := filepath.Join(t.TempDir(), "sample.fern")
	if err := os.WriteFile(sample, []byte("function main(): i32 {\n  0\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	checked := 0
	err := filepath.WalkDir("../../../editors", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == "node_modules" || d.Name() == "fern-markdown" {
			return filepath.SkipDir
		}
		if filepath.Ext(path) != ".scm" {
			return nil
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		checked++
		if out, err := run(treeSitterDir, "query", "--quiet", abs, sample); err != nil {
			t.Errorf("%s: %v\n%s", path, err, out)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 10 {
		t.Errorf("checked %d query files, want each one in editors/", checked)
	}
}
