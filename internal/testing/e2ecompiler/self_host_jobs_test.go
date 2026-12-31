package e2ecompiler

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// jobsProg is large enough for each of four processes to emit a part of it.
// The functions share strings and constant arrays across the parts. Each one
// calls the clock, which has a different runtime body on Darwin.
func jobsProg(n int) string {
	var b strings.Builder
	b.WriteString("const TABLE: i32[] = [3, 1, 4, 1, 5, 9, 2, 6];\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, `@noinline function part_%d(xs: i32[], name: string): string {
  let total = 0;
  for x in xs {
    if (x %% %d == 0) { total += x * %d; } else if (x > %d) { total -= x; } else { total ^= x; }
  }
  let out = name + ":%d:" + "shared%d";
  match (total %% 3) { 0 => { out += "zero"; }, 1 => { out += "one%d"; }, _ => { out += "other"; } }
  if (clock.monotonic_nanos() < 0i64) { out += "?"; }
  return out + TABLE[(total & 7)].to_string();
}
`, i, i%7+2, i+1, i%50, i, i%9, i)
	}
	b.WriteString("function main(): i32 {\n  let xs = [5, 12, 7, 30, 41, 18];\n  let n = 0;\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "  n += part_%d(xs, \"a\").len();\n", i)
	}
	b.WriteString("  print(n.to_string());\n  return 0;\n}\n")
	return "import \"std/clock\";\nimport \"std/string\";\n" + b.String()
}

func jobsCompile(t *testing.T, h ssaBackendHost, dir, src, name string, flags ...string) []byte {
	t.Helper()
	out := filepath.Join(dir, name)
	args := append(append([]string{}, flags...), "-o", out, src, h.stdlib)
	if combined, err := exec.Command(h.cli, args...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %v\n%s", flags, err, combined)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestSelfHostJobsKeepTheOutput compiles one program with one process and with
// more. The output does not depend on the count.
func TestSelfHostJobsKeepTheOutput(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "jobs.fern")
	if err := os.WriteFile(src, []byte(jobsProg(400)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-darwin"} {
		for _, form := range [][]string{{}, {"-g"}, {"-emit", "asm"}, {"-quick"}} {
			flags := append([]string{"-target", target}, form...)
			label := strings.Join(flags, " ")
			one := jobsCompile(t, h, dir, src, "one", append(flags, "-jobs", "1")...)
			for _, jobs := range []string{"2", "4"} {
				if many := jobsCompile(t, h, dir, src, "many", append(flags, "-jobs", jobs)...); !bytes.Equal(one, many) {
					t.Errorf("%s: -jobs %s changes the output (%d and %d bytes)", label, jobs, len(one), len(many))
				}
			}
		}
	}
	t.Run("profile", func(t *testing.T) {
		t.Setenv("FERN_PROFILE", "cpu")
		one := jobsCompile(t, h, dir, src, "one", "-target", "x86-64-linux", "-jobs", "1")
		if many := jobsCompile(t, h, dir, src, "many", "-target", "x86-64-linux", "-jobs", "4"); !bytes.Equal(one, many) {
			t.Errorf("-jobs 4 changes the output (%d and %d bytes)", len(one), len(many))
		}
	})
	for _, bad := range []string{"0", "65", "two", "-1"} {
		out, err := exec.Command(h.cli, "-jobs", bad, "-o", filepath.Join(dir, "bad"), src, h.stdlib).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "-jobs takes a number from 1 to 64") {
			t.Errorf("-jobs %s: err=%v\n%s", bad, err, out)
		}
	}
}

// badJobsProg is jobsProg with the function that `bad` returns for i before
// each part function i.
func badJobsProg(n int, bad func(i int) string) string {
	parts := strings.Split(jobsProg(n), "@noinline ")
	out := parts[0]
	for i, part := range parts[1:] {
		out += bad(i) + "@noinline " + part
	}
	return out
}

// TestSelfHostJobsKeepTheDiagnostics checks and compiles programs with errors
// with one process and with more. The text, the order and the exit status do
// not depend on the count.
func TestSelfHostJobsKeepTheDiagnostics(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	owned := func(i int) string {
		if i%60 != 0 {
			return ""
		}
		return fmt.Sprintf("function twice_%d(own xs: i32[]): i32 { let n = take(xs); return n + take(xs); }\n", i)
	}
	take := "function take(own xs: i32[]): i32 { return xs.len(); }\n"
	progs := []struct {
		name, src string
		want      []string
	}{
		{"types", badJobsProg(700, func(i int) string {
			switch i % 60 {
			case 0:
				return fmt.Sprintf("function wrong_%d(n: i32): i32 { let s: string = n; return s; }\n", i)
			case 20:
				return fmt.Sprintf("function open_%d(n: i32): i32 { if (n > 0) { return missing_%d; } }\n", i, i)
			case 40:
				return fmt.Sprintf("function unknown_%d(n: Absent%d): i32 { return 1; }\n", i, i)
			}
			return owned(i + 10)
		}) + take, []string{"E052", "E050", "wrong_0", "open_680", "Absent640"}},
		{"ownership", badJobsProg(700, owned) + take, []string{"E050", "twice_0", "twice_660"}},
		{"instance", badJobsProg(700, func(i int) string {
			if i != 350 {
				return ""
			}
			return "struct Level[T] { v: T }\nfunction deep[T](x: T, n: i32): i32 {\n  if (n == 0) { return 0; }\n  return deep(Level[T] { v: x }, n - 1);\n}\nfunction start(): i32 { return deep(1, 3); }\n"
		}), []string{"E107"}},
	}
	for _, p := range progs {
		src := filepath.Join(dir, p.name+".fern")
		if err := os.WriteFile(src, []byte(p.src), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, form := range [][]string{{"-check"}, {"-target", "x86-64-linux", "-o", filepath.Join(dir, p.name)}} {
			run := func(jobs string) (string, int) {
				cmd := exec.Command(h.cli, append(append([]string{"-jobs", jobs}, form...), src, h.stdlib)...)
				out, _ := cmd.CombinedOutput()
				return string(out), cmd.ProcessState.ExitCode()
			}
			one, status := run("1")
			for _, want := range p.want {
				if !strings.Contains(one, want) {
					t.Errorf("%s %s: the diagnostics have no %q:\n%s", p.name, form[0], want, one)
				}
			}
			if status != 1 {
				t.Errorf("%s %s: exit %d, want 1", p.name, form[0], status)
			}
			for _, jobs := range []string{"2", "4"} {
				if many, got := run(jobs); many != one || got != status {
					t.Errorf("%s %s: -jobs %s changes the diagnostics (exit %d and %d):\n%s\nwant:\n%s", p.name, form[0], jobs, status, got, many, one)
				}
			}
		}
	}
}

// TestSelfHostQuickBuild checks that a quick build runs as a normal build does
// and that it leaves the bounds checks, which a normal build proves away.
func TestSelfHostQuickBuild(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "quick.fern")
	if err := os.WriteFile(src, []byte(jobsProg(40)), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(name string) string {
		t.Helper()
		out, err := exec.Command(filepath.Join(dir, name)).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		return string(out)
	}
	target := e2eharness.HostSelfHostTarget()
	jobsCompile(t, h, dir, src, "normal", "-target", target)
	jobsCompile(t, h, dir, src, "quick", "-target", target, "-quick")
	if a, b := run("normal"), run("quick"); a != b || a == "" {
		t.Errorf("a normal build prints %q and a quick build %q", a, b)
	}
	out, err := exec.Command(h.cli, "-quick", "-size", "-o", filepath.Join(dir, "bad"), src, h.stdlib).CombinedOutput()
	if err == nil || !strings.Contains(string(out), "-size and -quick do different things") {
		t.Errorf("-quick -size: err=%v\n%s", err, out)
	}
}
