package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/treeshake"
	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/pkg/platforms"
)

func syncSource(prefix string, wasm bool, chardev bool) string {
	p := func(name string) string {
		if prefix == "" {
			return name
		}
		return filepath.Join(prefix, name)
	}
	syncfsOnFile := `match (w.syncfs()) { Ok(_) => {}, Err(_) => { return 12; } }`
	chardevBlock := `
    match (filesystem.reader("/dev/zero")) {
        Ok(f) => {
            match (f.fsync())     { Ok(_) => { return 31; }, Err(_) => {} }
            match (f.fdatasync()) { Ok(_) => { return 32; }, Err(_) => {} }
            match (f.syncfs())    { Ok(_) => {}, Err(_) => { return 33; } }
            let _ = f.close();
        },
        Err(_) => { return 34; }
    }`
	closedWriter := `unsafe { let _ = w.close_unchecked(); }
            match (w.fsync())     { Ok(_) => { return 14; }, Err(_) => {} }
            match (w.fdatasync()) { Ok(_) => { return 15; }, Err(_) => {} }`
	closedReader := `unsafe { let _ = r.close_unchecked(); }
            match (r.syncfs())    { Ok(_) => { return 22; }, Err(_) => {} }`
	if !chardev {
		chardevBlock = ""
	}
	if wasm {
		syncfsOnFile = `match (w.syncfs()) { Ok(_) => { return 12; }, Err(_) => {} }`
		chardevBlock = ""
		closedWriter = `let _ = w.close();
            // a dropped preview-2 descriptor traps rather than answering EBADF`
		closedReader = `let _ = r.close();`
	}

	return fmt.Sprintf(`import "std/filesystem";
%[8]sfunction main(): i32 {
    // A Writer flushed through every method, then read back by the Go side.
    match (filesystem.writer(%[1]q)) {
        Ok(w) => {
            match (w.write("durable\n")) { Ok(_) => {}, Err(_) => { return 10; } }
            match (w.fsync())     { Ok(_) => {}, Err(_) => { return 11; } }
            %[3]s
            match (w.fdatasync()) { Ok(_) => {}, Err(_) => { return 13; } }
            %[6]s
        },
        Err(_) => { return 16; }
    }

    // The same three on a Reader: one op each, two method names, so a
    // backend that wired only the Writer half is caught here.
    match (filesystem.reader(%[1]q)) {
        Ok(r) => {
            match (r.fsync())     { Ok(_) => {}, Err(_) => { return 20; } }
            match (r.fdatasync()) { Ok(_) => {}, Err(_) => { return 21; } }
            %[7]s
        },
        Err(_) => { return 23; }
    }
%[4]s

    // The whole-machine flush. It returns nothing and cannot fail, so the
    // only thing to assert is that the program is still running afterwards —
    // a bad syscall number here is a fault, not a bad answer.
    %[2]s
    match (filesystem.write(%[5]q, "after\n")) { Ok(_) => {}, Err(_) => { return 40; } }
    return 0;
}
`, p("durable.txt"), syncCall(wasm), syncfsOnFile, chardevBlock, p("after.txt"),
		closedWriter, closedReader, syncImport(wasm))
}

func syncImport(wasm bool) string {
	if wasm {
		return ""
	}
	return "import \"std/filesystem\";\n"
}

func syncCall(wasm bool) string {
	if wasm {
		return "// The flush is E066-refused on this target; see TestWASMSyncRefused."
	}
	return "let _ = filesystem.flush();"
}

func syncCheckTree(t *testing.T, dir string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, "durable.txt"))
	if err != nil {
		t.Fatalf("read durable.txt: %v", err)
	}
	if string(got) != "durable\n" {
		t.Errorf("durable.txt = %q, want %q", got, "durable\n")
	}
	after, err := os.ReadFile(filepath.Join(dir, "after.txt"))
	if err != nil {
		t.Fatalf("read after.txt: %v — the program did not survive sync()", err)
	}
	if string(after) != "after\n" {
		t.Errorf("after.txt = %q, want %q", after, "after\n")
	}
}

func TestX86_64Sync(t *testing.T) {
	dir := t.TempDir()
	code, out := compileRunX86_64WithSetup(t, syncSource(dir, false, true), nil)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see syncSource)\n%s", code, out)
	}
	syncCheckTree(t, dir)
}

func TestArm64Sync(t *testing.T) {
	dir := t.TempDir()
	out, code := compileAndRunArm64(t, syncSource(dir, false, true))
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see syncSource)\n%s", code, out)
	}
	syncCheckTree(t, dir)
}

func TestInterpSync(t *testing.T) {
	dir := t.TempDir()
	if code := runInterpExit(t, syncSource(dir, false, runtime.GOOS == "linux")); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see syncSource)", code)
	}
	syncCheckTree(t, dir)
}

func TestWASMPreview1Sync(t *testing.T) {
	mod := buildWasmCore(t, syncSource("", true, false))
	dir := t.TempDir()
	if got := runPreview1Module(t, mod, dir); got != 0 {
		t.Fatalf("main = %d, want 0 — the code names the step (see syncSource)", got)
	}
	syncCheckTree(t, dir)
}

func TestWASMSync(t *testing.T) {
	dir := t.TempDir()
	out := runResultStdout(t, syncSource("", true, false), runOpts{workDir: dir})
	if got := parseMainResult(t, out); got != 0 {
		t.Fatalf("main = %d, want 0 — the code names the step (see syncSource)\nstdout:\n%s", got, out)
	}
	syncCheckTree(t, dir)
}

func TestWASMSyncRefused(t *testing.T) {
	prog, _, err := modload.LoadSource(`import "std/filesystem";
function main(): i32 {
    let _ = filesystem.flush();
    return 0;
}
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	info, err := checker.Check(prog)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	treeshake.Run(prog, info)
	for _, target := range []string{"wasm32-wasi", "wasm32-wasi-http"} {
		vs := platforms.Enforce(prog, target)
		if len(vs) == 0 {
			t.Errorf("%s accepted sync(); it has no machine to flush", target)
			continue
		}
		if vs[0].Builtin != "sync" || vs[0].Capability != "fssync" {
			t.Errorf("%s refused %q on %q, want sync on fssync", target, vs[0].Builtin, vs[0].Capability)
		}
	}
	for _, target := range []string{"arm64-linux", "arm64-darwin", "x86-64-linux"} {
		if vs := platforms.Enforce(prog, target); len(vs) != 0 {
			t.Errorf("%s refused sync(): %+v", target, vs)
		}
	}
}
