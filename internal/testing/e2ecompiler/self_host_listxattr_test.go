package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The list must hold each name once, with a zero byte after it. The first read
// has a buffer of 1024 bytes, and the names of the file need the second one.
const listxattrSrc = `function count(names: u8[], want: string): i32 {
  let found = 0;
  let start = 0;
  for i in 0..names.len() {
    if names[i] == 0 as u8 {
      let same = i - start == want.len();
      let j = 0;
      while same && j < want.len() {
        same = names[start + j] == want[j];
        j += 1;
      }
      if same {
        found += 1;
      }
      start = i + 1;
    }
  }
  if start != names.len() {
    return -1;
  }
  found
}

function in_list(r: Result[u8[], IoError], want: string): i32 {
  match r { Ok(names) => count(names, want), Err(_) => -2 }
}

function main(): i32 {
  if in_list(listxattr("DIR/few"), "user.one") != 1 { return 1; }
  if in_list(llistxattr("DIR/few"), "user.one") != 1 { return 2; }
  if in_list(listxattr("DIR/few"), "user.absent") != 0 { return 3; }
  if in_list(listxattr("DIR/none"), "user.one") != 0 { return 4; }
  if in_list(listxattr("DIR/many"), "user.many-00") != 1 { return 5; }
  if in_list(llistxattr("DIR/many"), "user.many-LAST") != 1 { return 6; }
  if in_list(listxattr("DIR/link"), "user.one") != 1 { return 7; }
  if in_list(llistxattr("DIR/link"), "user.one") != 0 { return 8; }
  match listxattr("DIR/missing") { Err(NotFound(p)) => { if p != "DIR/missing" { return 9; } }, _ => { return 10; } }
  match llistxattr("DIR/few\0") { Err(_) => {}, Ok(_) => { return 11; } }
  0
}
`

func listxattrSource(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := func(name string) string { return filepath.Join(dir, name) }
	for _, name := range []string{"few", "none", "many"} {
		if err := os.WriteFile(path(name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	selfHostSetUserXattr(t, path("few"), "user.one", "1")
	selfHostSetUserXattr(t, path("few"), "user.two", "2")
	const names = 30
	pad := strings.Repeat("n", 50)
	for i := 0; i < names; i++ {
		selfHostSetUserXattr(t, path("many"), fmt.Sprintf("user.%02d-%s", i, pad), "v")
	}
	selfHostSetUserXattr(t, path("many"), "user.many-00", "v")
	selfHostSetUserXattr(t, path("many"), "user.many-LAST", "v")
	if err := os.Symlink("few", path("link")); err != nil {
		t.Fatal(err)
	}
	src := path("p.fern")
	if err := os.WriteFile(src, []byte(strings.ReplaceAll(listxattrSrc, "DIR", dir)), 0o644); err != nil {
		t.Fatal(err)
	}
	return src
}

func TestSelfHostListxattr(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux attributes require a Linux host")
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, listxattrSource(t), target, nil, "FERN_STRICT_IR=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("exit = %d\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

func TestSelfHostArm64DarwinListxattr(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Apple Silicon")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	cli := buildSelfHostBinArm64Darwin(t, dir, "fern.fern", "fern")
	bin := filepath.Join(t.TempDir(), "listxattr")
	compile := exec.Command(cli, "-target", "arm64-darwin", "-o", bin, listxattrSource(t), e2eharness.SelfHostStdlibRoot(t))
	compile.Env = append(os.Environ(), "FERN_STRICT_IR=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	assertBalancedCensus(t, string(out))
}
