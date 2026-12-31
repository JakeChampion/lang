package constfold

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/pkg/modload"
)

// The variant in the const of the import is no read of the entry const, so the
// folder can put each const of the import before the entry const that reads one.
func TestVariantDoesNotOrderAnImportedConstAfterTheEntry(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "main.fern")
	for name, src := range map[string]string{
		"marks.fern": "pub enum Mark { Pop, Push }\nconst MARKS: Mark[] = [Push, Pop];\npub const TOP: i32 = 4;\npub function first(): Mark { return MARKS[0]; }\n",
		"main.fern":  "import \"./marks\";\nconst Pop: i32 = marks.TOP + 1;\nfunction main(): i32 { print(Pop.to_string()); return match marks.first() { marks.Push => 0, _ => 1 }; }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prog, _, err := modload.Load(main)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := Fold(prog, nil); err != nil {
		t.Fatalf("fold: %v", err)
	}
	if _, err := checker.Check(prog); err != nil {
		t.Errorf("check: %v", err)
	}
}
