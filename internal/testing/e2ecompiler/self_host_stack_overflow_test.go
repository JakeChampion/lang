package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
)

func TestSelfHostStackOverflow(t *testing.T) {
	cli := buildSelfHostCLI(t)
	// The recursion keeps twelve values live across the call, so x86-64 gives
	// it a frame pointer and the walk sees every level. A leaner recursion
	// keeps %rsp fixed there and shows the handler's record alone. The base
	// case never runs, but without it semreach proves that f cannot return
	// and drops the values after the call.
	const runaway = "function f(n: i32): i32 {\n  if (n > 1) {\n    return 0;\n  }\n" +
		"  let a: i32 = n + 1;\n  let b: i32 = n + 2;\n  let c: i32 = n + 3;\n  let d: i32 = n + 4;\n" +
		"  let e: i32 = n + 5;\n  let g: i32 = n + 6;\n  let h: i32 = n + 7;\n  let i: i32 = n + 8;\n" +
		"  let j: i32 = n + 9;\n  let k: i32 = n + 10;\n  let l: i32 = n + 11;\n  let m: i32 = n + 12;\n" +
		"  let r: i32 = f(n - 1);\n  return r + a + b + c + d + e + g + h + i + j + k + l + m;\n}\n" +
		"function main(): i32 {\n  return f(1);\n}\n"
	const deep = "import \"std/i32\";\nfunction f(n: i32): i32 {\n  if (n == 0) {\n    return 0;\n  }\n  return 1 + f(n - 1);\n}\nfunction main(): i32 {\n  print(f(1000000).to_string());\n  return 0;\n}\n"
	const wild = "function main(): i32 {\n  unsafe { return __load_i32(8 as usize); }\n}\n"
	// The first frame is the record the handler builds on the alternate signal
	// stack, and the frames after it are the recursion on the application stack.
	// A report with one frame means the walk stopped at the stack boundary.
	report := regexp.MustCompile(`^fern: stack overflow\nbacktrace:\n(  0x[0-9a-f]{16}\n){2,}$`)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			t.Run("runaway-recursion", func(t *testing.T) {
				r := runStackProgram(t, cli, target, runaway)
				if r.code != 134 || !report.MatchString(r.stderr) || strings.Count(r.stderr, "\n  0x") > 64 {
					t.Errorf("exit %d, stderr %q; want 134 and a stack-overflow report with 2 to 64 frames", r.code, r.stderr)
				}
			})
			t.Run("million-deep", func(t *testing.T) {
				r := runStackProgram(t, cli, target, deep)
				if r.code != 0 || r.stdout != "1000000\n" {
					t.Errorf("exit %d, stdout %q, stderr %q; want 1000000", r.code, r.stdout, r.stderr)
				}
			})
			t.Run("other-fault", func(t *testing.T) {
				r := runStackProgram(t, cli, target, wild)
				if !r.segv || strings.Contains(r.stderr, "fern:") {
					t.Errorf("exit %d, signalled %t, stderr %q; want a bare SIGSEGV", r.code, r.segv, r.stderr)
				}
			})
		})
	}
}

func TestSelfHostDarwinSignalContext(t *testing.T) {
	armgcc, qemu := arm64Tooling(t)
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte("function main(): i32 { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(cli.emit(t, src, "arm64-darwin"))
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(text), "__fern_segv:\n")
	end := strings.Index(string(text), "__fern_segv_trampoline:\n")
	if start < 0 || end <= start {
		t.Fatal("the Darwin output has no complete signal handler")
	}
	handler := string(text[start:end])
	handler = regexp.MustCompile(`([A-Za-z0-9_.]+)@PAGEOFF`).ReplaceAllString(handler, ":lo12:$1")
	handler = strings.ReplaceAll(handler, "@PAGE", "")
	template, err := os.ReadFile("testdata/darwin_signal_context.s")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("guard", func(t *testing.T) {
		asm := strings.ReplaceAll(string(template), "@HANDLER@", handler)
		asm = strings.ReplaceAll(asm, "@STACK_TOP@", "1342177280")
		bin := buildBinArm64(t, armgcc, t.TempDir(), "darwin_context", asm)
		if out, err := runArm64Bin(qemu, bin).CombinedOutput(); err != nil {
			t.Fatalf("Darwin signal context: %v\n%s", err, out)
		}
	})
	// A Darwin system call returns a second value in x1, so each sigaction of
	// the install routine loads its action pointer after the call before it.
	t.Run("install", func(t *testing.T) {
		start := strings.Index(string(text), "Lfern_fault_install:\n")
		end := strings.Index(string(text), "Lfern_fault_install_done:\n")
		if start < 0 || end <= start {
			t.Fatal("the Darwin output has no fault handler install routine")
		}
		// Each part but the last ends at a call.
		parts := strings.Split(string(text[start:end]), "    svc #0x80\n")
		calls := parts[:len(parts)-1]
		for i, call := range calls {
			if !strings.Contains(call, "    mov x1, sp\n") {
				t.Errorf("sigaction %d has no fresh action pointer after the call before it:\n%s", i+1, call)
			}
		}
		if len(calls) < 2 {
			t.Errorf("the install routine makes %d sigaction calls, want SIGSEGV and SIGBUS", len(calls))
		}
	})
}

type stackRun struct {
	stdout, stderr string
	code           int
	segv           bool
}

func runStackProgram(t *testing.T, cli *selfHostCLI, target, source string) stackRun {
	t.Helper()
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	var cmd *exec.Cmd
	if target == "arm64-linux" {
		_, qemu := arm64Tooling(t)
		cmd = runArm64Bin(qemu, cli.arm64Binary(t, src))
	} else {
		bin := filepath.Join(t.TempDir(), "prog")
		if msg, err := cli.compileCmd(target, bin, src).CombinedOutput(); err != nil {
			t.Fatalf("compile: %v\n%s", err, msg)
		}
		if err := os.Chmod(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		cmd = runX86_64Bin(cli.runner, bin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	_ = cmd.Run()
	r := stackRun{stdout: out.String(), stderr: errb.String(), code: cmd.ProcessState.ExitCode()}
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() && ws.Signal() == syscall.SIGSEGV {
		r.segv = true
	}
	if r.code == 139 {
		r.segv = true
	}
	return r
}

// __stack_remaining reads the bytes above the guard of the stack that the
// runtime maps. Where the runtime maps no stack, it gives the largest i64.
func TestSelfHostStackRemaining(t *testing.T) {
	cli := buildSelfHostCLI(t)
	// The stack is 1 GiB with a guard of 1 MiB, and its top is 16 bytes below the end.
	const bias = "1072693232"
	const probe = "function remaining(): i64 {\n  unsafe {\n    return __stack_remaining();\n  }\n}\n" +
		"function down(n: i32): i64 {\n  if (n == 0) {\n    return remaining();\n  }\n" +
		"  let below = down(n - 1);\n  if (remaining() <= below) {\n    return -1;\n  }\n  return below;\n}\n"
	const native = probe + "function main(): i32 {\n  let top = remaining();\n" +
		"  if (top > " + bias + " || top < " + bias + " - 4096) {\n    return 2;\n  }\n" +
		"  let low = down(10000);\n  if (low < 0) {\n    return 3;\n  }\n" +
		"  if (top - low < 160000) {\n    return 4;\n  }\n  return 0;\n}\n"
	const unmapped = probe + "function main(): i32 {\n" +
		"  if (remaining() != 9223372036854775807i64) {\n    return 2;\n  }\n  return 0;\n}\n"
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			if stderr, code := cli.exitOf(t, native, target); code != 0 {
				t.Errorf("exit %d, stderr %q; want 0", code, stderr)
			}
		})
	}
	t.Run("wasm32-wasi", func(t *testing.T) {
		if stderr, code := cli.exitOf(t, unmapped, "wasm32-wasi"); code != 0 {
			t.Errorf("exit %d, stderr %q; want 0", code, stderr)
		}
	})
	t.Run("interp", func(t *testing.T) {
		src := filepath.Join(t.TempDir(), "main.fern")
		if err := os.WriteFile(src, []byte(unmapped), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(cli.bin, "-interp", src).CombinedOutput()
		if err != nil {
			t.Errorf("-interp: %v\n%s", err, out)
		}
	})
}
