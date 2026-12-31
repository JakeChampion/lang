package constfold

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/pkg/modload"
)

func TestEntryConstDoesNotTakeAVariantOfAnImportedConst(t *testing.T) {
	const lib = "pub enum Mark { Pop, Push }\npub const LIMIT: i32 = 3;\nconst MARKS: Mark[] = [Push, Pop];\npub const TOP: i32 = 4;\npub function first(): Mark { return MARKS[0]; }\n"
	for name, entry := range map[string]string{
		"a const with the name of a variant":       "const Pop: string = \"pop\";\n",
		"that const reads a later const of import": "const Pop: i32 = lib.TOP + 1;\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			main := filepath.Join(dir, "main.fern")
			src := "import \"./lib\";\n" + entry + "function main(): i32 { print(Pop.to_string()); return match lib.first() { lib.Push => 0, _ => 1 }; }\n"
			if err := os.WriteFile(filepath.Join(dir, "lib.fern"), []byte(lib), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(main, []byte(src), 0o644); err != nil {
				t.Fatal(err)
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
		})
	}
}
