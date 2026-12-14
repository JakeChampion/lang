package checker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/constfold"
	"github.com/jakechampion/lang/internal/pkg/embed"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestAConstInitializerKeepsTheTypesOfTheConstsItReads(t *testing.T) {
	cases := []struct{ decls, want string }{
		{"const A: i64 = 3;\nconst B: i32 = A;", "const B: expected i32, got i64"},
		{"const A: i64 = 3;\nconst B: i32 = A + 1;", "const B: expected i32, got i64"},
		{"const A: i32 = 3;\nconst B: u32 = A;", "const B: expected u32, got i32"},
		{"const A: f64 = 1.5;\nconst B: f32 = A;", "const B: expected f32, got f64"},
		{"const A: u32 = 3;\nconst B: i64 = A;", ""},
		{"const A: u8 = 3;\nconst B: i32 = A * 2;", ""},
	}
	for _, tc := range cases {
		prog, err := parser.Parse(tc.decls + "\nfunction main(): i32 { return 0; }\n")
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if err := constfold.Fold(prog, nil); err != nil {
			t.Fatalf("%q: fold: %v", tc.decls, err)
		}
		_, err = Check(prog)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%q: want no error, got %v", tc.decls, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%q: want %q, got %v", tc.decls, tc.want, err)
		}
	}
}

func TestAFoldedConstInitializerResolvesItsAssets(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "all"), []byte{0, 1, 2}, 0o644); err != nil {
		t.Fatal(err)
	}
	assets, err := embed.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := parser.Parse(`const DATA: u8[] = __fern_asset_bytes("all");
const TEXT: string = __fern_asset("all");
const SAME: u8[] = DATA;
function main(): i32 { return DATA.len() + SAME.len() + TEXT.len(); }
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := constfold.Fold(prog, assets); err != nil {
		t.Fatalf("fold: %v", err)
	}
	if _, err := Check(prog); err != nil {
		t.Fatalf("want no error, got %v", err)
	}
}
