package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// openCloexecSource closes the standard input and opens a file and a
// directory. The kernel gives each of them descriptor 0, and the runtime
// moves it above the standard descriptors. The program that the child runs
// must find none of the moved descriptors open.
const openCloexecSource = `import "std/filesystem";
import "std/io";
import "std/process";

function main(): i32 {
    let _ = io.stdin().close();
    let Ok(r) = filesystem.reader("/dev/null") else { return 10; };
    if (r.fd < 3) {
        return 11;
    }
    let Ok(d) = filesystem.directory("/") else { return 12; };
    let Ok(e) = d.open_reader("dev/null") else { return 13; };
    if (e.fd < 3) {
        return 14;
    }
    let Ok(forked) = process.fork() else { return 15; };
    let process.InParent(pid) = forked else {
        let _ = process.exec("/bin/sh", ["-c", "for fd in 3 4 5 6 7 8 9; do if (: <&$fd) 2>/dev/null; then exit 9; fi; done; exit 7"]);
        exit(16);
    };
    let code: i32 = match (process.wait_for(pid)) { Ok(end) => end.code(), Err(_) => 80 };
    let _ = r.close();
    let _ = e.close();
    let _ = d.close();
    return code;
}
`

func TestX86_64MovedDescriptorClosesOnExec(t *testing.T) {
	code, out := compileRunX86_64WithSetup(t, openCloexecSource, nil)
	if code != 7 {
		t.Fatalf("exit = %d, want 7 — 9 is a descriptor that stayed open across exec (see openCloexecSource)\n%s", code, out)
	}
}

func TestArm64MovedDescriptorClosesOnExec(t *testing.T) {
	out, code := compileAndRunArm64(t, openCloexecSource)
	if code != 7 {
		t.Fatalf("exit = %d, want 7 — 9 is a descriptor that stayed open across exec (see openCloexecSource)\n%s", code, out)
	}
}

func TestArm64DarwinMovedDescriptorClosesOnExec(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "cloexec.fern")
	if err := os.WriteFile(src, []byte(openCloexecSource), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "cloexec")
	if o, err := exec.Command(bin, "-target", "arm64-darwin", "-o", out, src).CombinedOutput(); err != nil {
		t.Fatalf("arm64-darwin build failed: %v\n%s", err, o)
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	cmd := exec.Command(out)
	o, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 7 {
		t.Fatalf("exit = %d, want 7 — 9 is a descriptor that stayed open across exec (see openCloexecSource)\n%s", code, o)
	}
}
