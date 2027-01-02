package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelfHostWasmIoErrorOwnsPath(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "1"), []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("contents", filepath.Join(dir, "1.link")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, call string }{
		{"open", `filesystem.reader(p)`},
		{"open with", `filesystem.reader_with(p, 0)`},
		{"write open", `filesystem.writer(p)`},
		{"write open with", `filesystem.writer_with(p, 0)`},
		{"read text", `filesystem.read(p)`},
		{"read bytes", `filesystem.read_bytes(p)`},
		{"write", `filesystem.write(p, "content")`},
		{"stat", `filesystem.metadata(p)`},
		{"lstat", `filesystem.link_metadata(p)`},
		{"unlink", `filesystem.remove(p)`},
		{"mkdir", `filesystem.make_directory(p, 493)`},
		{"mkdir all", `filesystem.make_directories(p)`},
		{"rmdir", `filesystem.remove_directory(p)`},
		{"rename", `filesystem.replace(p, p)`},
		{"read directory", `filesystem.entries(p)`},
		{"read link", `filesystem.link_target(p)`},
		{"read link success", `filesystem.link_target(p)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			suffix := "/child"
			matchBody := `Ok(_) => { return 1; },
      Err(e) => {
        match (e) {
          Other(path, _, _) => { if (path != p) { return 2; } },
          NotFound(path) => { if (path != p) { return 3; } },
          _ => { return 4; }
        }
      }`
			if tc.name == "read link success" {
				suffix = ".link"
				matchBody = `Ok(target) => { if (target != "contents") { return 6; } }, Err(_) => { return 7; }`
			}
			source := fmt.Sprintf(`import "std/filesystem";
import "std/process";
import "std/string";
function main(): i32 {
  let p: string = process.arguments().len().to_string() + %q;
  let i: i32 = 0;
  while (i < 30) {
    match (%s) {
      %s
    }
    // Reuse freed blocks before reading the retained caller's path.
    let churn: string = i.to_string() + "abcdefg";
    if (churn.len() < 8 || p != %q) { return 5; }
    i = i + 1;
  }
  return 0;
}`, suffix, tc.call, matchBody, "1"+suffix)
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Run("core", func(t *testing.T) {
				wat := cli.emit(t, src, "wasm32-wasi", "FERN_STRICT_IR=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
				cmd := exec.Command("wasmtime", "run", "--dir=.", wat)
				cmd.Dir = dir
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("run: %v\n%s", err, out)
				}
				assertBalancedCensus(t, string(out))
			})
			if tc.name == "read text" || tc.name == "read bytes" || tc.name == "write" {
				t.Run("component", func(t *testing.T) {
					componentSource := source
					if tc.name == "write" {
						componentSource = strings.Replace(source, "function main(): i32 {", `import "std/filesystem";
function main(): i32 {
  match (filesystem.read("1")) { Ok(s) => { if (s != "file") { return 9; } }, Err(_) => { return 10; } }`, 1)
					}
					componentSrc := filepath.Join(t.TempDir(), "main.fern")
					if err := os.WriteFile(componentSrc, []byte(componentSource), 0o644); err != nil {
						t.Fatal(err)
					}
					bin := cli.wasmComponent(t, componentSrc, "FERN_STRICT_IR=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
					cmd := exec.Command("wasmtime", "run", "--dir=.", bin)
					cmd.Dir = dir
					out, err := cmd.CombinedOutput()
					if err != nil {
						t.Fatalf("run component: %v\n%s", err, out)
					}
					assertBalancedCensus(t, string(out))
				})
			}
		})
	}
}
