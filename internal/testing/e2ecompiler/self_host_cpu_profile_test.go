package e2ecompiler

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const cpuProfileHot = `import "std/i64";
import "std/process";
@noinline function hot(seed: i64): i64 {
  let x: i64 = seed;
  let i: i32 = 0;
  while (i < 600000000) {
    x = (x * 1664525 + 1013904223) ^ (i as i64);
    i = i + 1;
  }
  return x;
}
function main(): i32 { print(hot(process.arguments().len() as i64).to_string()); return 7; }
`

func compileCPUProfile(t *testing.T, cli *selfHostCLI, src, target, mode string, flags ...string) string {
	t.Helper()
	return compileProfileWithEnv(t, cli, src, target, mode, nil, flags...)
}

func compileProfileWithEnv(t *testing.T, cli *selfHostCLI, src, target, mode string, env []string, flags ...string) string {
	t.Helper()
	dir := t.TempDir()
	input, bin := filepath.Join(dir, "main.fern"), filepath.Join(dir, "main")
	if err := os.WriteFile(input, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	args := append(append([]string{}, flags...), "-target", target, "-o", bin, input, cli.stdlib)
	cmd := runX86_64Bin(cli.runner, cli.bin, args...)
	cmd.Env = childEnv(append([]string{"FERN_PROFILE=" + mode}, env...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	return bin
}

func runCPUProfile(t *testing.T, cmd *exec.Cmd, wantExit int) (string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	timer := time.AfterFunc(45*time.Second, func() { _ = cmd.Process.Kill() })
	_ = cmd.Wait()
	timer.Stop()
	if cmd.ProcessState.ExitCode() != wantExit {
		t.Fatalf("exit %v, want %d\n%s", cmd.ProcessState, wantExit, &stderr)
	}
	return stdout.String(), stderr.String()
}

func TestSelfHostCPUProfile(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			var qemu string
			if target == "arm64-linux" {
				_, qemu = arm64Tooling(t)
			}
			run := func(bin string) *exec.Cmd {
				if target == "arm64-linux" {
					return runArm64Bin(qemu, bin)
				}
				return runX86_64Bin(cli.runner, bin)
			}
			for _, harden := range []bool{false, true} {
				if harden && target != "arm64-linux" {
					continue
				}
				flags := []string{}
				if harden {
					flags = append(flags, "-harden")
				}
				bin := compileCPUProfile(t, cli, cpuProfileHot, target, "cpu", flags...)
				stdout, stderr := runCPUProfile(t, run(bin), 7)
				if stdout != "-1611139248354046463\n" {
					t.Fatalf("stdout %q", stdout)
				}
				checkCPUProfileHot(t, stderr)
			}
			for _, tc := range []struct {
				src  string
				code int
			}{
				{`function main(): i32 { exit(9); return 0; }`, 9},
				{`import "std/process";

function main(): i32 { let xs: i32[] = [1, 2]; return xs[process.arguments().len()+4]; }`, 134},
			} {
				bin := compileCPUProfile(t, cli, tc.src, target, "cpu")
				_, stderr := runCPUProfile(t, run(bin), tc.code)
				if strings.Count(stderr, "# fern CPU profile samples=") != 1 {
					t.Fatalf("missing or repeated exit profile:\n%s", stderr)
				}
			}
		})
	}
}

// Each frame of a long chain must name its own function, not a neighbour in
// the symbol table.
func TestSelfHostCPUProfileNamesEachFrame(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const depth = 40
	var src, chain strings.Builder
	src.WriteString("import \"std/i64\";\nimport \"std/process\";\n")
	chain.WriteString("_start;__fn_main")
	for i := 0; i < depth; i++ {
		fmt.Fprintf(&src, "@noinline function link%d(seed: i64): i64 { return link%d(seed + 1) + 1; }\n", i, i+1)
		fmt.Fprintf(&chain, ";__fn_link%d", i)
	}
	fmt.Fprintf(&src, "@noinline function link%d(seed: i64): i64 {\n", depth)
	src.WriteString(`  let x: i64 = seed;
  let i: i32 = 0;
  while (i < 600000000) {
    x = (x * 1664525 + 1013904223) ^ (i as i64);
    i = i + 1;
  }
  return x;
}
function main(): i32 { print(link0(process.arguments().len() as i64).to_string()); return 7; }
`)
	fmt.Fprintf(&chain, ";__fn_link%d 1", depth)
	bin := compileCPUProfile(t, cli, src.String(), "x86-64-linux", "cpu")
	_, stderr := runCPUProfile(t, runX86_64Bin(cli.runner, bin), 7)
	rows := strings.Split(strings.TrimSpace(stderr), "\n")
	if len(rows) < 4 {
		t.Fatalf("too few samples:\n%s", stderr)
	}
	hot := 0
	for _, row := range rows[1:] {
		if row == chain.String() {
			hot++
		}
	}
	if hot*4 < (len(rows)-1)*3 {
		t.Fatalf("only %d/%d rows are the chain %q:\n%s", hot, len(rows)-1, chain.String(), stderr)
	}
}

func checkCPUProfileHot(t *testing.T, output string) {
	t.Helper()
	header := regexp.MustCompile(`^# fern CPU profile samples=([0-9]+) dropped=([0-9]+)\n`).FindStringSubmatch(output)
	if header == nil {
		t.Fatalf("missing profile header: %s", output)
	}
	n, _ := strconv.Atoi(header[1])
	if n < 3 {
		t.Fatalf("only %d samples; expected the long CPU loop to be sampled", n)
	}
	rows := strings.Split(strings.TrimSpace(output[len(header[0]):]), "\n")
	if len(rows) != n {
		t.Fatalf("header counts %d samples, got %d rows", n, len(rows))
	}
	hot := 0
	for _, row := range rows {
		if !strings.HasSuffix(row, " 1") {
			t.Errorf("invalid collapsed row %q", row)
		}
		if strings.Contains(row, "_start;__fn_main;__fn_hot 1") {
			hot++
		}
		if strings.Contains(row, "_start;_start;") {
			t.Errorf("duplicate root frame: %s", row)
		}
	}
	if hot*4 < n*3 {
		t.Fatalf("hot function is only %d/%d samples:\n%s", hot, n, output)
	}
}

func TestSelfHostCPUProfileOff(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		const src = `import "std/process";

function main(): i32 { let xs: i32[] = [1, 2, 3]; print("off"); return xs[process.arguments().len()]; }`
		a := compileCPUProfile(t, cli, src, target, "")
		b := compileCPUProfile(t, cli, src, target, "0")
		x, err := os.ReadFile(a)
		if err != nil {
			t.Fatal(err)
		}
		y, err := os.ReadFile(b)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(x, y) {
			t.Errorf("%s: explicitly disabled profiling changes executable", target)
		}
		if bytes.Contains(x, []byte("fern CPU profile")) {
			t.Errorf("%s: off binary contains profiler runtime", target)
		}
	}
}

func TestSelfHostCPUProfileRefusals(t *testing.T) {
	cli := buildSelfHostCLI(t)
	t.Setenv("FERN_PROFILE_FILE", "")
	input := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(input, []byte(`function main(): i32 { return 0; }`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target, mode, want string
		flags              []string
	}{
		{"wasm32-wasi", "cpu", "native Linux executable", nil},
		{"arm64-android", "cpu", "native Linux executable", nil},
		{"x86-64-linux", "cpu", "native Linux executable", []string{"-shared"}},
		{"x86-64-linux", "other", "FERN_PROFILE", nil},
		{"x86-64-linux", "cpu-pprof", "FERN_PROFILE_FILE", nil},
		{"x86-64-linux", "alloc-pprof", "FERN_PROFILE_FILE", nil},
	} {
		args := append(append([]string{}, tc.flags...), "-target", tc.target, "-o", filepath.Join(t.TempDir(), "out"), input, cli.stdlib)
		cmd := runX86_64Bin(cli.runner, cli.bin, args...)
		cmd.Env = childEnv("FERN_PROFILE=" + tc.mode)
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), tc.want) {
			t.Errorf("%s/%s: %v %s", tc.target, tc.mode, err, out)
		}
	}
}

func TestSelfHostCPUProfileCapacity(t *testing.T) {
	cli := buildRuntimeCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			getpid, gettid, tgkill := "39", "186", "234"
			var qemu string
			if target == "arm64-linux" {
				_, qemu = arm64Tooling(t)
				getpid, gettid, tgkill = "172", "178", "131"
			}
			src := `function main(): i32 {
  unsafe {
    let pid: i64 = __syscall3(` + getpid + `, 0, 0, 0);
    let tid: i64 = __syscall3(` + gettid + `, 0, 0, 0);
    let i: i32 = 0;
    while (i < 9000) {
      if (__syscall3(` + tgkill + `, pid, tid, 27) != (0 as i64)) { return 11; }
      i = i + 1;
    }
    return 7;
  }
}`
			bin := compileCPUProfile(t, cli, src, target, "cpu")
			cmd := runX86_64Bin(cli.runner, bin)
			if target == "arm64-linux" {
				cmd = runArm64Bin(qemu, bin)
			}
			_, stderr := runCPUProfile(t, cmd, 7)
			header := regexp.MustCompile(`^# fern CPU profile samples=8192 dropped=([0-9]+)\n`).FindStringSubmatch(stderr)
			if header == nil {
				t.Fatalf("wrong capacity header: %.200s", stderr)
			}
			dropped, _ := strconv.Atoi(header[1])
			if dropped < 808 {
				t.Errorf("only %d drops for 9000 signals and 8192 slots", dropped)
			}
			if rows := strings.Count(stderr[len(header[0]):], "\n"); rows != 8192 {
				t.Errorf("%d rows, want 8192", rows)
			}
		})
	}
}

func TestSelfHostCPUProfileSamplerHasNoCalls(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm := compileCPUProfile(t, cli, `function main(): i32 { return 0; }`, target, "cpu", "-emit", "asm")
		data, err := os.ReadFile(asm)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		label := "__fn___fern_profile_sample.r:\n"
		start := strings.Index(text, label)
		if start < 0 {
			t.Fatalf("%s: no sample routine", target)
		}
		body := text[start+len(label):]
		if end := strings.Index(body, "\n__fn_"); end >= 0 {
			body = body[:end]
		}
		for _, line := range strings.Split(body, "\n") {
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			switch fields[0] {
			case "call", "callq", "bl", "blr", "syscall", "svc":
				t.Errorf("%s: sampler invokes another routine: %s", target, line)
			}
		}
	}
}

func TestSelfHostCPUProfileRetainsLateSamples(t *testing.T) {
	cli := buildRuntimeCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		getpid, gettid, tgkill := "39", "186", "234"
		var qemu string
		if target == "arm64-linux" {
			_, qemu = arm64Tooling(t)
			getpid, gettid, tgkill = "172", "178", "131"
		}
		body := `(pid: i64, tid: i64): () {
  let i: i32 = 0;
  while (i < 10000) { __syscall3(` + tgkill + `, pid, tid, 27); i = i + 1; }
}
`
		src := "@noinline function early" + body + "@noinline function late" + body + `
function main(): i32 {
  unsafe {
    let pid: i64 = __syscall3(` + getpid + `, 0, 0, 0);
    let tid: i64 = __syscall3(` + gettid + `, 0, 0, 0);
    early(pid, tid);
    late(pid, tid);
    return 7;
  }
}`
		bin := compileCPUProfile(t, cli, src, target, "cpu")
		cmd := runX86_64Bin(cli.runner, bin)
		if target == "arm64-linux" {
			cmd = runArm64Bin(qemu, bin)
		}
		_, stderr := runCPUProfile(t, cmd, 7)
		for _, name := range []string{"__fn_early", "__fn_late"} {
			if n := strings.Count(stderr, name); n < 2500 || n > 5700 {
				t.Errorf("%s: %s has %d/8192 retained samples", target, name, n)
			}
		}
	}
}

func TestSelfHostCPUProfileArm64UsesLSE(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, kind := range []string{"cpu", "alloc"} {
		asm := compileCPUProfile(t, cli, `function main(): i32 { return 0; }`, "arm64-linux", kind, "-emit", "asm")
		data, err := os.ReadFile(asm)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for _, mnem := range []string{"ldaxr", "stlxr"} {
			if strings.Contains(text, "\t"+mnem+" ") || strings.Contains(text, " "+mnem+" ") {
				t.Errorf("%s profile: the runtime still has an exclusive %s", kind, mnem)
			}
		}
		if !strings.Contains(text, "casal ") {
			t.Errorf("%s profile: no casal in the runtime", kind)
		}
		if gcc := e2eharness.Arm64Assembler(t); gcc != "" {
			buildBinArm64(t, gcc, t.TempDir(), "prof-"+kind, text)
		}
	}
}

func TestSelfHostProfileCompactFrameARM64(t *testing.T) {
	const src = `@noinline function fib(n: i32): i32 {
  if (n < 2) { return n; }
  return fib(n - 1) + fib(n - 2);
}
function main(): i32 { return fib(8); }`
	cli := buildSelfHostCLI(t)
	for _, mode := range []string{"cpu", "alloc"} {
		t.Run(mode, func(t *testing.T) {
			path := compileCPUProfile(t, cli, src, "arm64-linux", mode, "-emit", "asm")
			asm, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			fn := functionListing(string(asm), "__fn_fib")
			frame := regexp.MustCompile(`stp x29, x30, \[sp, #-([0-9]+)\]!`).FindStringSubmatch(fn)
			if len(frame) != 2 || frame[1] == "16" || !strings.Contains(fn, "ldp x29, x30, [sp], #"+frame[1]+"\n") ||
				strings.Contains(fn, "mov sp, x29") || strings.Contains(fn, "sub sp, sp") {
				t.Fatalf("expected a single frame allocation and release:\n%s", fn)
			}
		})
	}
}
