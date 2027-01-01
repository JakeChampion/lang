package e2eharness

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const TrailingSlashSource = `import "std/filesystem";
function why(e: IoError): string {
    match (e) { Other(_, m, _) => { return m; }, NotFound(_) => { return "NotFound"; }, _ => { return "other"; } }
}
function main(): i32 {
    match (filesystem.reader("lf/")) { Ok(_) => { print("open_reader ok"); }, Err(e) => { print("open_reader " + why(e)); } }
    match (filesystem.read("lf/")) { Ok(_) => { print("read_file ok"); }, Err(e) => { print("read_file " + why(e)); } }
    match (filesystem.read_bytes("lf/")) { Ok(_) => { print("read_file_bytes ok"); }, Err(e) => { print("read_file_bytes " + why(e)); } }
    match (filesystem.write("lf/", "x")) { Ok(_) => { print("write_file ok"); }, Err(e) => { print("write_file " + why(e)); } }
    match (filesystem.writer("lf/")) { Ok(_) => { print("open_writer ok"); }, Err(e) => { print("open_writer " + why(e)); } }
    match (filesystem.reader("d/")) { Ok(_) => { print("dir ok"); }, Err(e) => { print("dir " + why(e)); } }
    match (filesystem.read("f")) { Ok(s) => { print("f " + s); }, Err(e) => { print("f " + why(e)); } }
    return 0;
}
`

const trailingSlashWant = `open_reader Not a directory
read_file Not a directory
read_file_bytes Not a directory
write_file Is a directory
open_writer Is a directory
dir ok
f hello
`

func TrailingSlashTree(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f", filepath.Join(dir, "lf")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func CheckTrailingSlash(t testing.TB, run *exec.Cmd, dir string) {
	t.Helper()
	run.Dir = dir
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	if string(out) != trailingSlashWant {
		t.Fatalf("got:\n%s\nwant:\n%s", out, trailingSlashWant)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "f")); err != nil || string(b) != "hello" {
		t.Fatalf("f after the writes = %q, %v; want it untouched", b, err)
	}
}
