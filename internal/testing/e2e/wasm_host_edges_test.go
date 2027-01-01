package e2e

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWASMExitCodeCollapsesToOne(t *testing.T) {
	for _, c := range []struct{ code, want int }{{0, 0}, {1, 1}, {3, 1}, {125, 1}} {
		src := fmt.Sprintf(`function main(): i32 {
    print("before exit");
    exit(%d);
    return 0;
}`, c.code)
		stdout, stderr, ec := runCLIComponent(t, src, runOpts{})
		if ec != c.want {
			t.Errorf("exit(%d): wasmtime exit %d, want %d\nstderr:\n%s", c.code, ec, c.want, stderr)
		}
		if !strings.Contains(stdout, "before exit") {
			t.Errorf("exit(%d): stdout lost the line written before it: %q", c.code, stdout)
		}
	}
}

func TestWASMNoPreopenIsNotFound(t *testing.T) {
	src := `import "std/filesystem";
import "std/filetime";
function say(op: string, e: IoError): () {
    match (e) {
        NotFound(_) => { print(op + " NotFound"); },
        _ => { print(op + " other"); }
    }
}
function main(): i32 {
    match (filesystem.reader("f")) { Ok(_) => { print("open_reader ok"); }, Err(e) => { say("open_reader", e); } }
    match (filesystem.writer("f")) { Ok(_) => { print("open_writer ok"); }, Err(e) => { say("open_writer", e); } }
    match (filesystem.read("f")) { Ok(_) => { print("read_file ok"); }, Err(e) => { say("read_file", e); } }
    match (filesystem.write("f", "x")) { Ok(_) => { print("write_file ok"); }, Err(e) => { say("write_file", e); } }
    match (filesystem.metadata("f")) { Ok(_) => { print("stat ok"); }, Err(e) => { say("stat", e); } }
    match (filesystem.remove("f")) { Ok(_) => { print("remove_file ok"); }, Err(e) => { say("remove_file", e); } }
    match (filesystem.make_directory("d", 493)) { Ok(_) => { print("create_dir ok"); }, Err(e) => { say("create_dir", e); } }
    match (filesystem.entries(".")) { Ok(_) => { print("read_dir ok"); }, Err(e) => { say("read_dir", e); } }
    match (filesystem.remove_directory("d")) { Ok(_) => { print("remove_dir ok"); }, Err(e) => { say("remove_dir", e); } }
    match (filesystem.replace("f", "g")) { Ok(_) => { print("rename ok"); }, Err(e) => { say("rename", e); } }
    match (filesystem.link_target("f")) { Ok(_) => { print("read_link ok"); }, Err(e) => { say("read_link", e); } }
    match (filesystem.symlink("f", "g")) { Ok(_) => { print("create_symlink ok"); }, Err(e) => { say("create_symlink", e); } }
    match (filesystem.resize("f", 0 as i64)) { Ok(_) => { print("truncate ok"); }, Err(e) => { say("truncate", e); } }
    match (filesystem.make_directories("d/e")) { Ok(_) => { print("create_dir_all ok"); }, Err(e) => { say("create_dir_all", e); } }
    match (filesystem.make_temporary_directory("t")) { Ok(_) => { print("temp_dir ok"); }, Err(e) => { say("temp_dir", e); } }
    match (filesystem.remove_tree("d")) { Ok(_) => { print("remove_dir_all ok"); }, Err(e) => { say("remove_dir_all", e); } }
    match (filesystem.hard_link("f", "g")) { Ok(_) => { print("create_link ok"); }, Err(e) => { say("create_link", e); } }
    match (filetime.set_with("f", 0 as i64, 0 as i64, 0 as i64, 0 as i64, 0)) { Ok(_) => { print("set_file_times ok"); }, Err(e) => { say("set_file_times", e); } }
    match (filesystem.appender("f")) { Ok(_) => { print("open_appender ok"); }, Err(e) => { say("open_appender", e); } }
    match (filesystem.reader_with("f", 0)) { Ok(_) => { print("open_reader_with ok"); }, Err(e) => { say("open_reader_with", e); } }
    match (filesystem.writer_with("f", 1)) { Ok(_) => { print("open_writer_with ok"); }, Err(e) => { say("open_writer_with", e); } }
    return 0;
}`
	stdout, stderr, ec := runCLIComponent(t, src, runOpts{})
	if ec != 0 {
		t.Fatalf("wasmtime exit %d\nstdout:\n%s\nstderr:\n%s", ec, stdout, stderr)
	}
	for _, op := range []string{"open_reader", "open_writer", "read_file", "write_file", "stat", "remove_file", "create_dir", "read_dir",
		"remove_dir", "rename", "read_link", "create_symlink", "truncate", "create_dir_all", "temp_dir",
		"create_link", "set_file_times", "open_appender", "open_reader_with", "open_writer_with"} {
		if !strings.Contains(stdout, op+" NotFound\n") {
			t.Errorf("%s without a preopen: want NotFound, stdout:\n%s", op, stdout)
		}
	}
	if !strings.Contains(stdout, "remove_dir_all ok\n") {
		t.Errorf("remove_dir_all without a preopen: want ok, stdout:\n%s", stdout)
	}
}

func TestWASMCommandModuleWriteFileReportsFullDevice(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("/dev/full is a Linux device")
	}
	if _, err := exec.LookPath("wasmtime"); err != nil {
		t.Skip("wasmtime not on PATH")
	}
	fern := buildFernCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(`import "std/filesystem";
function main(): i32 {
    match (filesystem.write("full", "hello")) {
        Ok(_) => { print("ok"); return 1; },
        Err(e) => { print("err"); return 0; }
    }
    return 2;
}`), 0o644); err != nil {
		t.Fatal(err)
	}
	mod := filepath.Join(dir, "main.wasm")
	if out, err := exec.Command(fern, "-target", "wasm32-wasi", "-emit", "command-module", "-o", mod, src).CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	cmd := exec.Command("wasmtime", "run", "--dir", "/dev::/", mod)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	_ = cmd.Run()
	if code := cmd.ProcessState.ExitCode(); code != 0 || stdout.String() != "err\n" {
		t.Fatalf("answered %q exit %d, want %q exit 0", stdout.String(), code, "err\n")
	}
}
