package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func dirLinkSource(prefix string, withUmask bool) string {
	p := func(name string) string {
		if prefix == "" {
			return name
		}
		return filepath.Join(prefix, name)
	}
	src := fmt.Sprintf(`import "std/filemode";
import "std/filesystem";
function main(): i32 {
    // create_dir makes ONE directory and reports EEXIST rather than folding
    // it away, which is the whole difference from create_dir_all.
    match (filesystem.make_directory(%[1]q, 493)) { Ok(_) => {}, Err(_) => { return 1; } }
    match (filesystem.make_directory(%[1]q, 493)) { Ok(_) => { return 2; }, Err(_) => {} }
    // A missing parent is ENOENT, not a chain of created directories.
    match (filesystem.make_directory(%[2]q, 493)) { Ok(_) => { return 3; }, Err(_) => {} }

    match (filesystem.write(%[3]q, "hello\n")) { Ok(_) => {}, Err(_) => { return 4; } }

    // A hard link: the new name reaches the same inode, so reading it back
    // sees the content written through the old one.
    match (filesystem.hard_link(%[3]q, %[4]q)) { Ok(_) => {}, Err(_) => { return 5; } }
    match (filesystem.read(%[4]q)) {
        Ok(s) => { if (s != "hello\n") { return 6; } },
        Err(_) => { return 7; }
    }
    // An existing name is EEXIST, and a missing target ENOENT.
    match (filesystem.hard_link(%[3]q, %[4]q)) { Ok(_) => { return 8; }, Err(_) => {} }
    match (filesystem.hard_link(%[5]q, %[6]q)) { Ok(_) => { return 9; }, Err(_) => {} }

    // A symlink stores its target verbatim and never resolves it, so a
    // dangling one is created without complaint and reads back as written.
    match (filesystem.symlink("dangling-target", %[7]q)) { Ok(_) => {}, Err(_) => { return 10; } }
    match (filesystem.link_target(%[7]q)) {
        Ok(target) => { if (target != "dangling-target") { return 11; } },
        Err(_) => { return 12; }
    }
    // read_link asks about the PATH, not what it points at: a regular file
    // is EINVAL rather than an empty answer.
    match (filesystem.link_target(%[3]q)) { Ok(_) => { return 13; }, Err(_) => {} }
    match (filesystem.link_target(%[5]q)) { Ok(_) => { return 14; }, Err(_) => {} }

    // remove_dir is rmdir(2): a directory with something in it is
    // ENOTEMPTY, and only the emptied one goes.
    match (filesystem.write(%[8]q, "x")) { Ok(_) => {}, Err(_) => { return 15; } }
    match (filesystem.remove_directory(%[1]q)) { Ok(_) => { return 16; }, Err(_) => {} }
    match (filesystem.remove(%[8]q)) { Ok(_) => {}, Err(_) => { return 17; } }
    match (filesystem.remove_directory(%[1]q)) { Ok(_) => {}, Err(_) => { return 18; } }
    match (filesystem.remove_directory(%[1]q)) { Ok(_) => { return 19; }, Err(_) => {} }
    // A regular file is not a directory.
    match (filesystem.remove_directory(%[3]q)) { Ok(_) => { return 20; }, Err(_) => {} }
`, p("d"), p("d/nope/deep"), p("f.txt"), p("hard.txt"), p("missing.txt"), p("from-missing.txt"), p("link"), p("d/inner.txt"))
	if withUmask {
		src += `    let prev: i32 = filemode.set_mask(18);
    if (filemode.set_mask(prev) != 18) { return 21; }
`
	}
	src += `    return 0;
}
`
	return src
}

func dirLinkCheckTree(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(dir, "d")); !os.IsNotExist(err) {
		t.Errorf("d/ still exists after remove_dir (lstat err = %v)", err)
	}
	fi, err := os.Lstat(filepath.Join(dir, "link"))
	if err != nil {
		t.Fatalf("lstat link: %v", err)
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("link is %v, want a symlink", fi.Mode())
	}
	target, err := os.Readlink(filepath.Join(dir, "link"))
	if err != nil {
		t.Fatalf("readlink: %v", err)
	}
	if target != "dangling-target" {
		t.Errorf("link -> %q, want %q", target, "dangling-target")
	}
	got, err := os.ReadFile(filepath.Join(dir, "hard.txt"))
	if err != nil {
		t.Fatalf("read hard.txt: %v", err)
	}
	if string(got) != "hello\n" {
		t.Errorf("hard.txt = %q, want %q", got, "hello\n")
	}
	if _, err := os.Lstat(filepath.Join(dir, "from-missing.txt")); !os.IsNotExist(err) {
		t.Errorf("from-missing.txt exists — a link to a missing target was created")
	}
}

func TestX86_64DirLinkPrimitives(t *testing.T) {
	dir := t.TempDir()
	code, _ := compileRunX86_64WithSetup(t, dirLinkSource(dir, true), nil)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see dirLinkSource)", code)
	}
	dirLinkCheckTree(t, dir)
}

func TestArm64DirLinkPrimitives(t *testing.T) {
	dir := t.TempDir()
	out, code := compileAndRunArm64(t, dirLinkSource(dir, true))
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see dirLinkSource)\n%s", code, out)
	}
	dirLinkCheckTree(t, dir)
}

func TestInterpDirLinkPrimitives(t *testing.T) {
	dir := t.TempDir()
	if code := runInterpExit(t, dirLinkSource(dir, true)); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see dirLinkSource)", code)
	}
	dirLinkCheckTree(t, dir)
}

func TestWASMPreview1DirLinkPrimitives(t *testing.T) {
	mod := buildWasmCore(t, dirLinkSource("", false))
	dir := t.TempDir()
	if got := runPreview1Module(t, mod, dir); got != 0 {
		t.Fatalf("main = %d, want 0 — the code names the step (see dirLinkSource)", got)
	}
	dirLinkCheckTree(t, dir)
}

func TestWASMDirLinkPrimitives(t *testing.T) {
	dir := t.TempDir()
	out := runResultStdout(t, dirLinkSource("", false), runOpts{workDir: dir})
	if got := parseMainResult(t, out); got != 0 {
		t.Fatalf("main = %d, want 0 — the code names the step (see dirLinkSource)\nstdout:\n%s", got, out)
	}
	dirLinkCheckTree(t, dir)
}
