package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

const readDirLargeSource = `import "std/filesystem";
function main(): i32 {
    match (filesystem.make_directories("d")) { Err(_) => { return 1; }, Ok(_) => {} }
    let al: string[] = ["a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p"];
    let pad: string = "";
    while (pad.len() < 250) { pad = pad + "x"; }
    let a: i32 = 0;
    while (a < 16) {
        let b: i32 = 0;
        while (b < 16) {
            let c: i32 = 0;
            while (c < 16) {
                match (filesystem.write("d/" + pad + al[a] + al[b] + al[c], "")) { Err(_) => { return 2; }, Ok(_) => {} }
                c = c + 1;
            }
            b = b + 1;
        }
        a = a + 1;
    }
    let n: i32 = 0;
    match (filesystem.entries("d")) { Ok(ns) => { n = ns.len(); }, Err(_) => { return 3; } }
    if (n < 4096) { return 4; }
    if (n > 4096) { return 5; }
    let m: i32 = 0;
    match (filesystem.all_entries("d")) { Ok(ns) => { m = ns.len(); }, Err(_) => { return 6; } }
    if (m != 4098) { return 7; }
    let k: i32 = 0;
    match (filesystem.entries_ino("d")) {
        Ok(es) => {
            k = es.len();
            for e in es { if (e.ino == 0) { return 9; } }
        },
        Err(_) => { return 8; }
    }
    if (k != 4096) { return 10; }
    return 0;
}
`

func readDirLargeNative(t *testing.T, target string) (bin, dir string) {
	t.Helper()
	fern := buildFernCLI(t)
	dir = t.TempDir()
	src := filepath.Join(dir, "prog.fern")
	if err := os.WriteFile(src, []byte(readDirLargeSource), 0o644); err != nil {
		t.Fatal(err)
	}
	bin = filepath.Join(dir, "prog")
	if out, err := exec.Command(fern, "-target", target, "-o", bin, src).CombinedOutput(); err != nil {
		t.Fatalf("native %s build failed: %v\n%s", target, err, out)
	}
	return bin, dir
}

func checkReadDirLarge(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	out, code := runWithPipes(t, cmd)
	if code != 0 {
		t.Errorf("exit = %d, want 0 (4 = read_dir listed fewer than it wrote; see readDirLargeSource)\n%s", code, out)
	}
}

func TestArm64NativeReadDirLarge(t *testing.T) {
	qemu := arm64QemuOrEmpty(t)
	bin, dir := readDirLargeNative(t, "arm64-linux")
	cmd := runArm64Bin(qemu, bin)
	cmd.Dir = dir
	checkReadDirLarge(t, cmd)
}

func TestX86_64NativeReadDirLarge(t *testing.T) {
	runner := x86NativeRunner(t)
	bin, dir := readDirLargeNative(t, "x86-64-linux")
	cmd := benchX86Cmd(runner, bin)
	cmd.Dir = dir
	checkReadDirLarge(t, cmd)
}

func TestArm64DarwinNativeReadDirLarge(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("runs the binary, so only on Apple Silicon")
	}
	bin, dir := readDirLargeNative(t, "arm64-darwin")
	cmd := exec.Command(bin)
	cmd.Dir = dir
	checkReadDirLarge(t, cmd)
}
