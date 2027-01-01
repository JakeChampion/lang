package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jakechampion/lang/internal/pkg/platforms"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func pipeSource(forks bool) string {
	child := ""
	if forks {
		child = `
    let Ok(q) = process.new_pipe() else { return 20; };
    let Ok(forked) = process.fork() else { return 21; };
    let process.InParent(pid) = forked else {
        match (q.r.dup_onto(0)) { Ok(_) => {}, Err(_) => { exit(22); } }
        let _ = process.exec("/bin/sh", ["-c", "c=$(cat); [ \"$c\" = piped ] && exit 7; exit 9"]);
        exit(23);
    };
    let _ = q.r.close();
    match (q.w.write("piped\n")) { Ok(_) => {}, Err(_) => { return 24; } }
    let _ = q.w.close();
    return match (process.wait_for(pid)) { Ok(end) => end.code(), Err(_) => 80 };`
	}
	return `import "std/process";
function main(): i32 {
    let Ok(p) = process.new_pipe() else { return 10; };
    match (p.w.write("through\n")) { Ok(_) => {}, Err(_) => { return 11; } }
    let _ = p.w.close();
    match (p.r.read_chunk(64)) {
        Ok(got) => { if (got != "through\n") { return 12; } },
        Err(_) => { return 13; },
    }
    match (p.r.read_chunk(64)) {
        Ok(got) => { if (got.len() != 0) { return 14; } },
        Err(_) => { return 15; },
    }
    let _ = p.r.close();` + child + `
    return 7;
}
`
}

func TestX86_64Pipe(t *testing.T) {
	code, out := compileRunX86_64WithSetup(t, pipeSource(true), nil)
	if code != 7 {
		t.Fatalf("exit = %d, want 7 — the code names the step (see pipeSource)\n%s", code, out)
	}
}

func TestArm64Pipe(t *testing.T) {
	out, code := compileAndRunArm64(t, pipeSource(true))
	if code != 7 {
		t.Fatalf("exit = %d, want 7 — the code names the step (see pipeSource)\n%s", code, out)
	}
}

func TestArm64DarwinPipe(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "pipe.fern")
	if err := os.WriteFile(src, []byte(pipeSource(true)), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "pipe")
	if o, err := exec.Command(bin, "-target", "arm64-darwin", "-o", out, src).CombinedOutput(); err != nil {
		t.Fatalf("arm64-darwin build failed: %v\n%s", err, o)
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	cmd := exec.Command(out)
	o, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 7 {
		t.Fatalf("exit = %d, want 7 — the code names the step (see pipeSource)\n%s", code, o)
	}
}

func TestInterpPipe(t *testing.T) {
	if code := runInterpExit(t, pipeSource(false)); code != 7 {
		t.Fatalf("exit = %d, want 7 — the code names the step (see pipeSource)", code)
	}
}

func TestPipeGatedOnProc(t *testing.T) {
	prog, err := parser.Parse("function main(): i32 { let _ = pipe(); return 0; }")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, target := range []string{"wasm32-wasi", "wasm32-wasi-http"} {
		vs := platforms.Enforce(prog, target)
		if len(vs) != 1 || vs[0].Builtin != "pipe" {
			t.Errorf("%s: violations = %+v, want one, for pipe", target, vs)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-darwin"} {
		if vs := platforms.Enforce(prog, target); len(vs) != 0 {
			t.Errorf("%s: unexpected violations: %+v", target, vs)
		}
	}
}
