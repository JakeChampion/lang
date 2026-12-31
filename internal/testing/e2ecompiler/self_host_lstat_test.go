package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func lstatDifferentialSource(file, linkToFile, linkToDir, dir string) string {
	return fmt.Sprintf(`import "std/filesystem";
function kind(p: string): i32 {
    match (filesystem.link_metadata(p)) {
        Ok(s) => { if (s.is_dir) { return 1; } if (s.is_file) { return 2; } return 0; },
        Err(e) => { return 9; },
    }
    return 9;
}
function skind(p: string): i32 {
    match (filesystem.metadata(p)) {
        Ok(s) => { if (s.is_dir) { return 1; } if (s.is_file) { return 2; } return 0; },
        Err(e) => { return 9; },
    }
    return 9;
}
function main(): i32 {
    if (kind(%[1]q) != 2) { return 1; }
    if (skind(%[1]q) != 2) { return 2; }
    if (kind(%[2]q) != 0) { return 3; }
    if (skind(%[2]q) != 2) { return 4; }
    if (kind(%[3]q) != 0) { return 5; }
    if (skind(%[3]q) != 1) { return 6; }
    if (kind(%[4]q) != 1) { return 7; }
    if (skind(%[4]q) != 1) { return 8; }
    if (kind(%[1]q + ".nope") != 9) { return 9; }
    if (skind(%[1]q + ".nope") != 9) { return 10; }
    return 0;
}
`, file, linkToFile, linkToDir, dir)
}

func lstatTree(t *testing.T, root string) (file, linkToFile, linkToDir, dir string) {
	t.Helper()
	dir = filepath.Join(root, "realdir")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	file = filepath.Join(root, "real.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	linkToFile = filepath.Join(root, "link_to_file")
	if err := os.Symlink(file, linkToFile); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	linkToDir = filepath.Join(root, "link_to_dir")
	if err := os.Symlink(dir, linkToDir); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	return file, linkToFile, linkToDir, dir
}

func TestSelfHostLstatMatchesNative(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("lstat differential runs only natively (stats host paths)")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	nativeBin := buildFernCLIBin(t)
	stdlib, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatalf("stdlib path: %v", err)
	}

	file, linkToFile, linkToDir, realdir := lstatTree(t, t.TempDir())
	src := filepath.Join(dir, "lstat_differential.fern")
	if err := os.WriteFile(src, []byte(lstatDifferentialSource(file, linkToFile, linkToDir, realdir)), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			out := t.TempDir()
			nativeArgs := []string{"-target", target, "-o", filepath.Join(out, "n")}
			shArgs := []string{"-target", target, "-o", filepath.Join(out, "s")}
			if target == "wasm32-wasi" {
				nativeArgs = append(nativeArgs, "-emit", "core-module")
				shArgs = append(shArgs, "-emit", "core-module")
			}
			if o, err := exec.Command(nativeBin, append(nativeArgs, src)...).CombinedOutput(); err != nil {
				t.Fatalf("native compile for %s failed: %v\n%s", target, err, o)
			}
			if o, err := exec.Command(driverBin, append(shArgs, src, stdlib)...).CombinedOutput(); err != nil {
				t.Fatalf("self-host compile for %s failed: %v\n%s", target, err, o)
			}
			if target != "x86-64-linux" {
				return
			}
			for _, r := range []struct {
				label string
				bin   string
			}{{"native", filepath.Join(out, "n")}, {"self-host", filepath.Join(out, "s")}} {
				cmd := exec.Command(r.bin)
				o, _ := cmd.CombinedOutput()
				if code := cmd.ProcessState.ExitCode(); code != 0 {
					t.Errorf("%s-compiled program exited %d, want 0 — that code names the disagreeing pair in lstatDifferentialSource\n%s", r.label, code, o)
				}
			}
		})
	}
}
