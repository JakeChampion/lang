package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const closedHandleSource = `import "std/filesystem";
import "std/io";

function main(): i32 {
    match (filesystem.write("closed.txt", "hello\n")) { Ok(_) => {}, Err(_) => { return 1; } }
    match (filesystem.reader("closed.txt")) {
        Err(_) => { return 2; },
        Ok(r) => {
            unsafe { match (r.close_unchecked()) { Err(_) => { return 3; }, Ok(_) => {} } }
            match (io.read_line(r)) { Ok(_) => { return 4; }, Err(_) => {} }
            match (r.read_chunk(4)) { Ok(_) => { return 5; }, Err(_) => {} }
            match (r.read_chunk_bytes(4)) { Ok(_) => { return 6; }, Err(_) => {} }
            match (r.stat()) { Ok(_) => { return 7; }, Err(_) => {} }
            match (r.seek(0 as i64, 0)) { Ok(_) => { return 8; }, Err(_) => {} }
            match (r.flags()) { Ok(_) => { return 9; }, Err(_) => {} }
            match (r.fsync()) { Ok(_) => { return 10; }, Err(_) => {} }
            match (r.fdatasync()) { Ok(_) => { return 11; }, Err(_) => {} }
            match (r.close()) { Ok(_) => { return 12; }, Err(_) => {} }
        }
    }
    let bs: u8[] = [120 as u8];
    match (filesystem.writer("closed.txt")) {
        Err(_) => { return 20; },
        Ok(w) => {
            unsafe { match (w.close_unchecked()) { Err(_) => { return 21; }, Ok(_) => {} } }
            match (w.write("x")) { Ok(_) => { return 22; }, Err(_) => {} }
            match (w.write_some("x")) { Ok(_) => { return 23; }, Err(_) => {} }
            match (w.write_bytes(bs)) { Ok(_) => { return 24; }, Err(_) => {} }
            match (w.write_some_bytes(bs)) { Ok(_) => { return 25; }, Err(_) => {} }
            match (w.truncate(0 as i64)) { Ok(_) => { return 26; }, Err(_) => {} }
            match (w.stat()) { Ok(_) => { return 27; }, Err(_) => {} }
            match (w.seek(0 as i64, 0)) { Ok(_) => { return 28; }, Err(_) => {} }
            match (w.flags()) { Ok(_) => { return 29; }, Err(_) => {} }
            match (w.fsync()) { Ok(_) => { return 30; }, Err(_) => {} }
            match (w.fdatasync()) { Ok(_) => { return 31; }, Err(_) => {} }
            match (w.close()) { Ok(_) => { return 32; }, Err(_) => {} }
        }
    }
    // open_writer truncated the file, and nothing written after close landed.
    match (filesystem.read("closed.txt")) {
        Err(_) => { return 40; },
        Ok(s) => { if (s != "") { return 41; } }
    }
    return 0;
}
`

const removeDirAllFileSource = `import "std/filesystem";
function main(): i32 {
    match (filesystem.write("plain.txt", "x")) { Ok(_) => {}, Err(_) => { return 1; } }
    match (filesystem.remove_tree("plain.txt")) { Ok(_) => {}, Err(_) => { return 2; } }
    match (filesystem.metadata("plain.txt")) { Ok(_) => { return 3; }, Err(_) => {} }
    match (filesystem.make_directories("d")) { Ok(_) => {}, Err(_) => { return 4; } }
    match (filesystem.write("d/inner.txt", "y")) { Ok(_) => {}, Err(_) => { return 5; } }
    match (filesystem.remove_tree("d/inner.txt")) { Ok(_) => {}, Err(_) => { return 6; } }
    match (filesystem.metadata("d/inner.txt")) { Ok(_) => { return 7; }, Err(_) => {} }
    match (filesystem.metadata("d")) { Ok(st) => { if (!st.is_dir) { return 8; } }, Err(_) => { return 9; } }
    match (filesystem.remove_tree("d")) { Ok(_) => {}, Err(_) => { return 10; } }
    match (filesystem.metadata("d")) { Ok(_) => { return 11; }, Err(_) => {} }
    return 0;
}
`

const failedReadSource = `import "std/filesystem";
import "std/io";
function main(): i32 {
    match (io.stdin().read_chunk(8)) { Ok(_) => { return 1; }, Err(_) => {} }
    match (filesystem.write("empty.txt", "")) { Ok(_) => {}, Err(_) => { return 2; } }
    match (filesystem.reader("empty.txt")) {
        Err(_) => { return 3; },
        Ok(r) => {
            match (r.read_chunk(8)) { Ok(s) => { if (s != "") { return 4; } }, Err(_) => { return 5; } }
            match (r.read_chunk_bytes(8)) { Ok(b) => { if (b.len() != 0) { return 6; } }, Err(_) => { return 7; } }
        }
    }
    return 0;
}
`

func dirStdin(t *testing.T) *os.File {
	t.Helper()
	f, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

type parityOpts struct {
	dir          string
	stdin        *os.File
	maxResources int
}

func (o parityOpts) runDir(t *testing.T) string {
	if o.dir != "" {
		return o.dir
	}
	return t.TempDir()
}

func runParityInterp(t *testing.T, src string, o parityOpts) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "prog.fern")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(buildLangBinForInterp(t), "-interp", p)
	cmd.Dir = o.runDir(t)
	if o.stdin != nil {
		cmd.Stdin = o.stdin
	}
	if out, code := runWithPipes(t, cmd); code != 0 {
		t.Errorf("interpreter: exit = %d, want 0 (the code names the case)\n%s", code, out)
	}
}

func runParityX86_64(t *testing.T, src string, o parityOpts) {
	t.Helper()
	bin, runner := compileX86_64Bin(t, src)
	cmd := runX86_64Bin(runner, bin)
	cmd.Dir = o.runDir(t)
	if o.stdin != nil {
		cmd.Stdin = o.stdin
	}
	if out, code := runWithPipes(t, cmd); code != 0 {
		t.Errorf("x86-64: exit = %d, want 0 (the code names the case)\n%s", code, out)
	}
}

func runParityPreview1(t *testing.T, src string, o parityOpts) {
	t.Helper()
	mod := buildWasmCore(t, src)
	if code := runPreview1ModuleStdin(t, mod, o.runDir(t), o.stdin); code != 0 {
		t.Errorf("wasm preview 1: main = %d, want 0 (the code names the case)", code)
	}
}

func runParitySelfHostComponent(t *testing.T, src string, o parityOpts) {
	t.Helper()
	stdout, stderr, ec := runCLIComponent(t, src, runOpts{workDir: o.runDir(t), stdinFile: o.stdin, maxResources: o.maxResources})
	if ec != 0 {
		t.Errorf("self-host wasm component: exit %d, want 0\nstdout:\n%s\nstderr:\n%s", ec, stdout, stderr)
	}
}

func TestInterpClosedHandle(t *testing.T) { runParityInterp(t, closedHandleSource, parityOpts{}) }
func TestX86_64ClosedHandle(t *testing.T) { runParityX86_64(t, closedHandleSource, parityOpts{}) }
func TestWASMPreview1ClosedHandle(t *testing.T) {
	runParityPreview1(t, closedHandleSource, parityOpts{})
}

func TestInterpRemoveDirAllPlainFile(t *testing.T) {
	runParityInterp(t, removeDirAllFileSource, parityOpts{})
}
func TestX86_64RemoveDirAllPlainFile(t *testing.T) {
	runParityX86_64(t, removeDirAllFileSource, parityOpts{})
}
func TestWASMPreview1RemoveDirAllPlainFile(t *testing.T) {
	runParityPreview1(t, removeDirAllFileSource, parityOpts{})
}

func TestInterpReadChunkFailure(t *testing.T) {
	runParityInterp(t, failedReadSource, parityOpts{stdin: dirStdin(t)})
}
func TestX86_64ReadChunkFailure(t *testing.T) {
	runParityX86_64(t, failedReadSource, parityOpts{stdin: dirStdin(t)})
}
func TestWASMPreview1ReadChunkFailure(t *testing.T) {
	runParityPreview1(t, failedReadSource, parityOpts{stdin: dirStdin(t)})
}

func TestSelfHostWasmClosedHandle(t *testing.T) {
	runParitySelfHostComponent(t, closedHandleSource, parityOpts{})
}
func TestSelfHostWasmRemoveDirAllPlainFile(t *testing.T) {
	runParitySelfHostComponent(t, removeDirAllFileSource, parityOpts{})
}
func TestSelfHostWasmReadChunkFailure(t *testing.T) {
	runParitySelfHostComponent(t, failedReadSource, parityOpts{stdin: dirStdin(t)})
}
