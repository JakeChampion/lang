package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const statSlashSource = `import "std/filesystem";
import "std/errno";

function notdir(r: Result[FileStat, IoError]): bool {
  match (r) {
    Ok(_) => {
      return false;
    },
    Err(e) => {
      return errno.of(e) == errno.ENOTDIR;
    }
  }
}

function dir(r: Result[FileStat, IoError]): bool {
  match (r) {
    Ok(st) => {
      return st.is_dir;
    },
    Err(_) => {
      return false;
    }
  }
}

function main(): i32 {
  if (!notdir(filesystem.metadata("f/"))) {
    return 1;
  }
  if (!notdir(filesystem.metadata("lf/"))) {
    return 2;
  }
  if (!notdir(filesystem.link_metadata("lf/"))) {
    return 3;
  }
  if (!dir(filesystem.metadata("ld/"))) {
    return 4;
  }
  if (!dir(filesystem.link_metadata("ld/"))) {
    return 5;
  }
  if (!dir(filesystem.link_metadata("d/"))) {
    return 6;
  }
  return 0;
}
`

func statSlashTree(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f", filepath.Join(dir, "lf")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("d", filepath.Join(dir, "ld")); err != nil {
		t.Fatal(err)
	}
}

func runStatSlash(t *testing.T, argv []string, dir string) {
	t.Helper()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v (the exit code names the failing check)\n%s", err, out)
	}
}

func buildStatSlash(t *testing.T, target string) (bin, dir string) {
	t.Helper()
	fern := buildFernCLI(t)
	dir = t.TempDir()
	statSlashTree(t, dir)
	src := filepath.Join(t.TempDir(), "prog.fern")
	if err := os.WriteFile(src, []byte(statSlashSource), 0o644); err != nil {
		t.Fatal(err)
	}
	bin = filepath.Join(t.TempDir(), "prog")
	if o, err := exec.Command(fern, "-target", target, "-o", bin, src).CombinedOutput(); err != nil {
		t.Fatalf("%s build failed: %v\n%s", target, err, o)
	}
	return bin, dir
}

func TestArm64DarwinStatTrailingSlash(t *testing.T) {
	bin, dir := buildStatSlash(t, "arm64-darwin")
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	runStatSlash(t, []string{bin}, dir)
}

func TestStatTrailingSlashX86_64(t *testing.T) {
	runner := e2eharness.X86_64Runner(t)
	bin, dir := buildStatSlash(t, "x86-64-linux")
	runStatSlash(t, append(append([]string{}, runner...), bin), dir)
}

func TestStatTrailingSlashInterp(t *testing.T) {
	fern := buildLangBinForInterp(t)
	dir := t.TempDir()
	statSlashTree(t, dir)
	src := filepath.Join(t.TempDir(), "prog.fern")
	if err := os.WriteFile(src, []byte(statSlashSource), 0o644); err != nil {
		t.Fatal(err)
	}
	runStatSlash(t, []string{fern, "-interp", src}, dir)
}
