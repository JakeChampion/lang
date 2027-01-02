package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const targetOSBranchSrc = `import "core/int";
function main(): i32 {
    if (target_os() == "darwin") {
        print("darwin arm");
    } else if (target_os() != "wasi") {
        print("hosted arm");
    } else {
        print("wasi arm");
    }
    return 0;
}
`

func targetOSSource(t *testing.T) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(targetOSBranchSrc), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	return src
}

func onlyArm(t *testing.T, target, emitted, live string) {
	t.Helper()
	for _, arm := range []string{"darwin arm", "hosted arm", "wasi arm"} {
		has := strings.Contains(emitted, arm)
		if arm == live && !has {
			t.Errorf("%s: the live arm %q is missing from the emitted artifact", target, arm)
		}
		if arm != live && has {
			t.Errorf("%s: the dead arm %q survived into the emitted artifact", target, arm)
		}
	}
}

func TestTargetOSBranchKeepsOnlyTheLiveArm(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	t.Run("x86-64-linux", func(t *testing.T) {
		asm := e2eharness.EmitAsmWithSelfHost(t, cli, e2eharness.TargetX86_64Linux, targetOSSource(t))
		onlyArm(t, "x86-64-linux", asm, "hosted arm")
	})
	t.Run("arm64-darwin", func(t *testing.T) {
		asm := e2eharness.EmitAsmWithSelfHost(t, cli, e2eharness.TargetArm64Darwin, targetOSSource(t))
		onlyArm(t, "arm64-darwin", asm, "darwin arm")
	})
	t.Run("wasm32-wasi", func(t *testing.T) {
		core, err := os.ReadFile(e2eharness.CompileSelfHostFile(t, e2eharness.TargetWasm32Wasi, targetOSSource(t), nil))
		if err != nil {
			t.Fatal(err)
		}
		onlyArm(t, "wasm32-wasi", string(core), "wasi arm")
	})
}

func TestTargetOSBranchJudgedForTheTarget(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "handler.fern")
	if err := os.WriteFile(src, []byte(`import "std/filesystem";
import "std/http";
import "std/serve";
import "std/platform";
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    if (target_os() == "wasi-http") {
        return http.ok("hosted arm");
    } else {
        match (filesystem.read("/etc/hostname")) {
            Ok(text) => { return http.ok("dialled arm " + text); },
            Err(e) => { return http.ok("dialled arm"); }
        }
    }
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(bin, "-check", "-target", "wasm32-wasi-http", src).CombinedOutput(); err != nil {
		t.Fatalf("-check -target wasm32-wasi-http: %v\n%s", err, out)
	}
	out := filepath.Join(dir, "handler.wasm")
	if msg, err := exec.Command(bin, "-target", "wasm32-wasi-http", "-o", out, src).CombinedOutput(); err != nil {
		t.Fatalf("-target wasm32-wasi-http: %v\n%s", err, msg)
	}
}

// A target test on one side of a condition removes the arm that it makes
// impossible, and the program still evaluates the other side.
func TestTargetOSBesideAnotherTestKeepsOnlyTheLiveArm(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(`import "std/process";

function kid(): i32 {
  match process.fork() {
    _ => 1
  }
}

function seen(s: string): bool {
  print(s);
  true
}

function pick(n: i32): i32 {
  if n > 1 && (target_os() == "linux" && target_arch() == "none") {
    return kid();
  }
  if seen("a") && target_os() == "none" {
    return kid();
  } else if target_os() == "none" && seen("b") {
    return kid();
  } else if seen("c") || target_os() != "none" {
    print("taken");
  } else {
    return kid();
  }
  if (target_os() == "none" || seen("d")) && n > 90 {
    return 9;
  }
  4
}

function main(): i32 {
  print(pick(process.arguments().len()));
  0
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	const want = "a\nc\ntaken\nd\n4\n"
	e2eharness.CompileSelfHostFile(t, e2eharness.TargetWasm32Wasi, src, nil)
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return
	}
	out, err := exec.Command(e2eharness.CompileSelfHostFile(t, e2eharness.TargetX86_64Linux, src, nil)).CombinedOutput()
	if err != nil || string(out) != want {
		t.Errorf("the program gave %q, %v, want %q", out, err, want)
	}
}

func TestIfExpressionOnLiteralKeepsItsArms(t *testing.T) {
	src := `function main(): i32 {
    let n: i32 = if (false) { 1 } else if (true) {
        let k: i32 = 0;
        if (true) { k = 7; } else { k = 8; }
        let j: i32 = if (false) { k } else { k + 1 };
        j
    } else { 4 };
    let m: i64 = if (true) { 1000000 as i64 * 1234567 as i64 } else { 0 };
    if (n == 8 && m == 1234567000000) { return 0; }
    return 1;
}`
	if _, code := compileAndRunArm64(t, src); code != 0 {
		t.Errorf("if-expression chain on literals got %d, want 0", code)
	}
}
