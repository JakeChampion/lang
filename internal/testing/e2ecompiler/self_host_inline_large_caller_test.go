package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// inlineLargeCallerProgram has a caller with more instructions than the
// inliner permits a caller to get. `put` is no larger than the call to it.
// `mixed` is larger than its call.
func inlineLargeCallerProgram() string {
	var b strings.Builder
	b.WriteString("function put(own xs: i32[], at: i32, v: i32): i32[] { return xs.with(at, v); }\n")
	b.WriteString("function mixed(x: i64): i32 {\n")
	b.WriteString("    let a = x * 31i64 + (x >> 3i64);\n")
	b.WriteString("    let c = a * 17i64 + (a >> 5i64) + x;\n")
	b.WriteString("    let d = c * 13i64 + (c >> 7i64) + a;\n")
	b.WriteString("    return ((d ^ c ^ a) & 255i64) as i32;\n")
	b.WriteString("}\n")
	b.WriteString("@noinline function sum(own xs: i32[], seed: i32): i32 {\n")
	b.WriteString("    let acc: i32 = seed;\n")
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&b, "    acc = acc * 31 + (acc >> %d) + %d;\n", i%13+1, i)
	}
	b.WriteString("    let t: i32 = acc & 15;\n")
	b.WriteString("    let i: i32 = 0;\n")
	b.WriteString("    while (i < xs.len()) { xs = put(xs, i, t); t = t + mixed(i as i64); i = i + 1; }\n")
	b.WriteString("    return (t + xs[3]) & 127;\n")
	b.WriteString("}\n")
	b.WriteString("function main(): i32 { return sum(__alloc_i32(10), 1); }\n")
	return b.String()
}

// A body that is no larger than the call to it goes into a caller of each
// size. A larger body does not go into a caller that is at the size limit.
func TestSelfHostInlineIntoLargeCaller(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "large.fern")
	if err := os.WriteFile(src, []byte(inlineLargeCallerProgram()), 0o644); err != nil {
		t.Fatal(err)
	}
	call := map[string]string{"x86-64-linux": "call __fn_", "arm64-linux": "bl __fn_"}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		out := filepath.Join(dir, target+".s")
		if combined, err := exec.Command(h.cli, "-O", "-target", target, "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		body := condBranchBody(t, string(asm), "sum")
		if strings.Contains(body, call[target]+"put") {
			t.Errorf("%s: sum still calls put", target)
		}
		if !strings.Contains(body, call[target]+"mixed") {
			t.Errorf("%s: sum inlined mixed, which makes a caller at the size limit larger", target)
		}
	}
	oracle := exec.Command(h.native, "-interp", src)
	_ = oracle.Run()
	want := oracle.ProcessState.ExitCode()
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		if combined, err := exec.Command(h.cli, "-O", "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		run := exec.Command(bin)
		if len(tg.runner) > 0 {
			run = exec.Command(tg.runner[0], append(tg.runner[1:], bin)...)
		}
		_ = run.Run()
		if got := run.ProcessState.ExitCode(); got != want {
			t.Errorf("%s: exit %d, want %d (the interpreter's)", tg.target, got, want)
		}
	}
}

// inlineManyTinyCallsProgram has a caller with more calls of tiny callees
// than the rounds for tiny callees splice when each call counts against the
// limit of a round. Each callee takes a closure, so only those rounds
// splice it.
func inlineManyTinyCallsProgram() string {
	var b strings.Builder
	for j := 0; j < 100; j++ {
		fmt.Fprintf(&b, "function g%d(f: (i32) => i32): i32 { return f(%d); }\n", j, j)
	}
	b.WriteString("function main(): i32 {\n  let t = 0;\n")
	for i := 0; i < 600; i++ {
		fmt.Fprintf(&b, "  let k%d = %d; t = t + g%d((x: i32): i32 => x + k%d);\n", i, i, i%100, i)
	}
	b.WriteString("  return t % 7;\n}\n")
	return b.String()
}

// Each call of a body that is no larger than the call becomes the body, for
// each number of calls in one caller. The compiler gives no line about
// rounds that did not settle.
func TestSelfHostInlineManyCallsOfTinyCallees(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "many.fern")
	if err := os.WriteFile(src, []byte(inlineManyTinyCallsProgram()), 0o644); err != nil {
		t.Fatal(err)
	}
	call := map[string]string{"x86-64-linux": "call __fn_g", "arm64-linux": "bl __fn_g"}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		out := filepath.Join(dir, target+".s")
		combined, err := exec.Command(h.cli, "-O", "-target", target, "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		if strings.Contains(string(combined), "before it settled") {
			t.Errorf("%s: the inliner stopped before it settled:\n%s", target, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(asm), call[target]); n > 0 {
			t.Errorf("%s: %d calls of a tiny callee are left", target, n)
		}
	}
	oracle := exec.Command(h.native, "-interp", src)
	_ = oracle.Run()
	want := oracle.ProcessState.ExitCode()
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		if combined, err := exec.Command(h.cli, "-O", "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		run := exec.Command(bin)
		if len(tg.runner) > 0 {
			run = exec.Command(tg.runner[0], append(tg.runner[1:], bin)...)
		}
		_ = run.Run()
		if got := run.ProcessState.ExitCode(); got != want {
			t.Errorf("%s: exit %d, want %d (the interpreter's)", tg.target, got, want)
		}
	}
}

// Each call of a constructor that is no larger than the call becomes the
// body, for each number of calls in one caller. The compiler gives no line
// about rounds that did not settle.
func TestSelfHostInlineManyCallsOfTinyConstructor(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "many.fern")
	var b strings.Builder
	b.WriteString("function make(k: i32): string[] {\n  return [\"a\"];\n}\n")
	b.WriteString("function main(): i32 {\n  let t = 0;\n")
	for i := 0; i < 2500; i++ {
		fmt.Fprintf(&b, "  let x%d = make(%d);\n  t = t + x%d.len();\n", i, i, i)
	}
	b.WriteString("  return t % 7;\n}\n")
	if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	call := map[string]string{"x86-64-linux": "call __fn_make", "arm64-linux": "bl __fn_make"}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		out := filepath.Join(dir, target+".s")
		combined, err := exec.Command(h.cli, "-O", "-target", target, "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		if strings.Contains(string(combined), "before it settled") {
			t.Errorf("%s: the inliner stopped before it settled:\n%s", target, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(asm), call[target]); n > 0 {
			t.Errorf("%s: %d calls of the constructor are left", target, n)
		}
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		if combined, err := exec.Command(h.cli, "-O", "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		run := exec.Command(bin)
		if len(tg.runner) > 0 {
			run = exec.Command(tg.runner[0], append(tg.runner[1:], bin)...)
		}
		_ = run.Run()
		if got := run.ProcessState.ExitCode(); got != 2500%7 {
			t.Errorf("%s: exit %d, want %d", tg.target, got, 2500%7)
		}
	}
}
