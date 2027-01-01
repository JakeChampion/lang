package e2e

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func fsMetaSource(prefix string, withChmod, withNoFollow bool) string {
	p := func(name string) string {
		if prefix == "" {
			return name
		}
		return filepath.Join(prefix, name)
	}
	src := fmt.Sprintf(`import "std/filemode";
import "std/filesystem";
import "std/filetime";
function main(): i32 {
    // A rename moves the entry: the bytes arrive under the new name and the
    // old one stops resolving. Nothing is copied.
    match (filesystem.write(%[1]q, "one\n")) { Ok(_) => {}, Err(_) => { return 1; } }
    match (filesystem.replace(%[1]q, %[2]q)) { Ok(_) => {}, Err(_) => { return 2; } }
    match (filesystem.read(%[2]q)) { Ok(s) => { if (s != "one\n") { return 3; } }, Err(_) => { return 4; } }
    match (filesystem.read(%[1]q)) { Ok(_) => { return 5; }, Err(_) => {} }
    // A missing source is an error rather than a created destination.
    match (filesystem.replace(%[3]q, %[4]q)) { Ok(_) => { return 6; }, Err(_) => {} }
    // An existing destination is REPLACED, not refused: that is what makes
    // mv over an existing file one step rather than two.
    match (filesystem.write(%[4]q, "two\n")) { Ok(_) => {}, Err(_) => { return 7; } }
    match (filesystem.replace(%[4]q, %[2]q)) { Ok(_) => {}, Err(_) => { return 8; } }
    match (filesystem.read(%[2]q)) { Ok(s) => { if (s != "two\n") { return 9; } }, Err(_) => { return 10; } }
    match (filesystem.read(%[4]q)) { Ok(_) => { return 11; }, Err(_) => {} }

    // set_file_times writes both timestamps, seconds and nanoseconds, and
    // stat reads back exactly what went in.
    match (filetime.set_with(%[2]q, 1000000000, 123456789, 2000000000, 987654321, 0)) { Ok(_) => {}, Err(_) => { return 12; } }
    match (filesystem.metadata(%[2]q)) {
        Ok(st) => {
            if (st.atime != 1000000000) { return 13; }
            if (st.atime_nsec != 123456789) { return 14; }
            if (st.mtime != 2000000000) { return 15; }
            if (st.mtime_nsec != 987654321) { return 16; }
        },
        Err(_) => { return 17; }
    }
    // Omit the access time (bit 1): the modification time moves and the
    // access time keeps the value the call before it wrote, even though this
    // call passed a different one.
    match (filetime.set_with(%[2]q, 7, 7, 1500000000, 250000000, 2)) { Ok(_) => {}, Err(_) => { return 18; } }
    match (filesystem.metadata(%[2]q)) {
        Ok(st) => {
            if (st.atime != 1000000000) { return 19; }
            if (st.atime_nsec != 123456789) { return 20; }
            if (st.mtime != 1500000000) { return 21; }
            if (st.mtime_nsec != 250000000) { return 22; }
        },
        Err(_) => { return 23; }
    }
    // …and the mirror, omitting the modification time (bit 2).
    match (filetime.set_with(%[2]q, 1750000000, 500000000, 9, 9, 4)) { Ok(_) => {}, Err(_) => { return 24; } }
    match (filesystem.metadata(%[2]q)) {
        Ok(st) => {
            if (st.atime != 1750000000) { return 25; }
            if (st.atime_nsec != 500000000) { return 26; }
            if (st.mtime != 1500000000) { return 27; }
            if (st.mtime_nsec != 250000000) { return 28; }
        },
        Err(_) => { return 29; }
    }
    match (filetime.set_with(%[3]q, 0, 0, 0, 0, 0)) { Ok(_) => { return 30; }, Err(_) => {} }
`, p("a.txt"), p("b.txt"), p("missing.txt"), p("c.txt"))

	if withChmod {
		src += fmt.Sprintf(`    // chmod sets the bits verbatim — the umask filters a creation, and
    // this is not one — and it can only be read back through stat.
    match (filemode.set(%[1]q, 493)) { Ok(_) => {}, Err(_) => { return 31; } }
    match (filesystem.metadata(%[1]q)) { Ok(st) => { if ((st.mode & 4095) != 493) { return 32; } }, Err(_) => { return 33; } }
    match (filemode.set(%[1]q, 384)) { Ok(_) => {}, Err(_) => { return 34; } }
    match (filesystem.metadata(%[1]q)) { Ok(st) => { if ((st.mode & 4095) != 384) { return 35; } }, Err(_) => { return 36; } }
    match (filemode.set(%[2]q, 420)) { Ok(_) => { return 37; }, Err(_) => {} }
`, p("b.txt"), p("missing.txt"))
	}
	if withNoFollow {
		src += fmt.Sprintf(`    // Bit 0 writes the SYMLINK's own timestamps. Both halves matter: the
    // link moves and the file it names does not.
    match (filesystem.symlink("b.txt", %[1]q)) { Ok(_) => {}, Err(_) => { return 38; } }
    // lstat has to describe the LINK, or the check below is vacuous: both
    // paths would name the same file and the flag would prove nothing.
    match (filesystem.link_metadata(%[1]q)) { Ok(st) => { if (st.is_file) { return 44; } }, Err(_) => { return 45; } }
    match (filetime.set_with(%[1]q, 100000000, 0, 200000000, 0, 1)) { Ok(_) => {}, Err(_) => { return 39; } }
    match (filesystem.link_metadata(%[1]q)) { Ok(st) => { if (st.mtime != 200000000) { return 40; } }, Err(_) => { return 41; } }
    match (filesystem.metadata(%[2]q)) { Ok(st) => { if (st.mtime != 1500000000) { return 42; } }, Err(_) => { return 43; } }
`, p("link"), p("b.txt"))
	}
	src += fmt.Sprintf(`    // Bits 3 and 4 write the kernel's own clock reading (UTIME_NOW) into
    // the half they name; the value passed for that half is not read, and
    // an omit bit on the other half still holds it.
    match (filetime.set_with(%[1]q, 5, 5, 5, 5, 8 | 4)) { Ok(_) => {}, Err(_) => { return 46; } }
    match (filesystem.metadata(%[1]q)) { Ok(st) => { if (st.atime <= 1750000000) { return 47; } if (st.mtime != 1500000000) { return 48; } }, Err(_) => { return 49; } }
    match (filetime.set_with(%[1]q, 5, 5, 5, 5, 16 | 2)) { Ok(_) => {}, Err(_) => { return 50; } }
    match (filesystem.metadata(%[1]q)) { Ok(st) => { if (st.mtime <= 1750000000) { return 51; } if (st.atime <= 1750000000) { return 52; } }, Err(_) => { return 53; } }
    return 0;
}
`, p("b.txt"))
	return src
}

func fsMetaCheckTree(t *testing.T, dir string, withChmod bool) {
	t.Helper()
	for _, gone := range []string{"a.txt", "c.txt", "missing.txt"} {
		if _, err := os.Lstat(filepath.Join(dir, gone)); !os.IsNotExist(err) {
			t.Errorf("%s exists after the renames (lstat err = %v)", gone, err)
		}
	}
	fi, err := os.Lstat(filepath.Join(dir, "b.txt"))
	if err != nil {
		t.Fatalf("lstat b.txt: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "b.txt"))
	if err != nil {
		t.Fatalf("read b.txt: %v", err)
	}
	if string(got) != "two\n" {
		t.Errorf("b.txt = %q, want %q — a rename copied rather than moved, or moved the wrong operand", got, "two\n")
	}
	if withChmod {
		if perm := fi.Mode().Perm(); perm != 0o600 {
			t.Errorf("b.txt mode = %o, want 600", perm)
		}
	}
}

func TestX86_64FsMetaPrimitives(t *testing.T) {
	dir := t.TempDir()
	code, _ := compileRunX86_64WithSetup(t, fsMetaSource(dir, true, true), nil)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see fsMetaSource)", code)
	}
	fsMetaCheckTree(t, dir, true)
}

func TestArm64FsMetaPrimitives(t *testing.T) {
	dir := t.TempDir()
	out, code := compileAndRunArm64(t, fsMetaSource(dir, true, true))
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see fsMetaSource)\n%s", code, out)
	}
	fsMetaCheckTree(t, dir, true)
}

func TestInterpFsMetaPrimitives(t *testing.T) {
	dir := t.TempDir()
	noFollow := runtime.GOOS == "linux" || runtime.GOOS == "darwin"
	if code := runInterpExit(t, fsMetaSource(dir, true, noFollow)); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see fsMetaSource)", code)
	}
	fsMetaCheckTree(t, dir, true)
}

func runPreview1Module(t *testing.T, modPath, workDir string) int {
	t.Helper()
	return runPreview1ModuleStdin(t, modPath, workDir, nil)
}

func runPreview1ModuleStdin(t *testing.T, modPath, workDir string, stdin *os.File) int {
	t.Helper()
	cmd := exec.Command("wasmtime", "run", "--dir="+workDir+"::/", "--invoke", "main", modPath)
	if stdin != nil {
		cmd.Stdin = stdin
	}
	var so, se bytes.Buffer
	cmd.Stdout = &so
	cmd.Stderr = &se
	_ = cmd.Run()
	if rejected, why := wasmRejected(se.String()); rejected {
		t.Fatalf("wasmtime REJECTED the preview-1 module (%s)\nstderr:\n%s", why, se.String())
	}
	if code := cmd.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("wasmtime exit %d\nstdout:\n%s\nstderr:\n%s", code, so.String(), se.String())
	}
	for _, ln := range strings.Split(so.String(), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if i := strings.LastIndex(ln, " "); i >= 0 {
			ln = ln[i+1:]
		}
		if n, err := strconv.Atoi(ln); err == nil {
			return n
		}
	}
	t.Fatalf("could not parse main's return from wasmtime output:\n%s\nstderr:\n%s", so.String(), se.String())
	return 0
}

func TestWASMPreview1FsMetaPrimitives(t *testing.T) {
	mod := buildWasmCore(t, fsMetaSource("", false, true))
	dir := t.TempDir()
	if got := runPreview1Module(t, mod, dir); got != 0 {
		t.Fatalf("main = %d, want 0 — the code names the step (see fsMetaSource)", got)
	}
	fsMetaCheckTree(t, dir, false)
}

func TestWASMFsMetaPrimitives(t *testing.T) {
	dir := t.TempDir()
	out := runResultStdout(t, fsMetaSource("", false, true), runOpts{workDir: dir})
	if got := parseMainResult(t, out); got != 0 {
		t.Fatalf("main = %d, want 0 — the code names the step (see fsMetaSource)\nstdout:\n%s", got, out)
	}
	fsMetaCheckTree(t, dir, false)
}
