package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/syntax/diag"
)

func TestSelfHostReadDirInoChecker(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range []struct{ name, src, code string }{
		{"fields", `function main(): i32 {
    match (filesystem.entries_ino(".")) {
        Ok(es) => { let e: DirEntry = es[0]; let n: string = e.name; let ino: i64 = e.ino; let k: u32 = e.kind; return n.len(); },
        Err(_) => { return 1; },
    }
}`, ""},
		{"ino is i64", `function main(): i32 { match (filesystem.entries_ino(".")) { Ok(es) => { let n: i32 = es[0].ino; return n; }, Err(_) => { return 1; } } }`, "E003"},
		{"kind is u32", `function main(): i32 { match (filesystem.entries_ino(".")) { Ok(es) => { let k: string = es[0].kind; return 0; }, Err(_) => { return 1; } } }`, "E003"},
		{"entries are not names", `function main(): i32 { match (filesystem.entries_ino(".")) { Ok(es) => { let s: string[] = es; return 0; }, Err(_) => { return 1; } } }`, "E003"},
		{"path is a string", `function main(): i32 { match (filesystem.entries_ino(1)) { Ok(_) => { return 0; }, Err(_) => { return 1; } } }`, "E038"},
		{"DirEntry is reserved", "struct DirEntry { name: string }\nfunction main(): i32 { return 0; }", "E010"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "import \"std/filesystem\";\n" + tc.src
			prog, _, err := modload.LoadSource(src)
			if err != nil {
				t.Fatal(err)
			}
			_, err = checker.Check(prog)
			if tc.code == "" && err != nil || tc.code != "" && (err == nil || !strings.Contains(diag.Format("read_dir_ino.fern", src, err), tc.code)) {
				t.Fatalf("native: want code %q, got %v", tc.code, err)
			}
			path := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := runX86_64Bin(cli.runner, cli.bin, "-check", path, cli.stdlib).CombinedOutput()
			if tc.code == "" {
				if err != nil || strings.TrimSpace(string(out)) != "" {
					t.Fatalf("self-host rejected: %v\n%s", err, out)
				}
			} else if err == nil || !strings.Contains(string(out), tc.code) {
				t.Fatalf("self-host: want %s, got %v\n%s", tc.code, err, out)
			}
		})
	}
}
