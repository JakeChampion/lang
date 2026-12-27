package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/oracle/interp"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// attendKernelProg prints the bits of each result of __attend_dots and of
// __attend_sums. The numbers of a head cover the runs of 16 of the kernels and
// what is left after them. The heads cover a cache with one head for each
// query head and a cache that query heads share. The large case has enough
// work for the helper threads. The last lines pass views that do not start at
// the start of an array.
const attendKernelProg = `function next(x: u32): u32 {
  return x * 1664525u32 + 1013904223u32;
}

function hex(v: i32, digits: i32): string {
  let d: string[] = ["0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "a", "b", "c", "d", "e", "f"];
  let out: string = "";
  let i: i32 = digits - 1;
  while (i >= 0) {
    out = out + d[v >> (4 * i) & 15];
    i = i - 1;
  }
  return out;
}

function floats(count: i32, seed: u32): f32[] {
  let x: u32 = seed;
  let out: f32[] = [];
  let i: i32 = 0;
  while (i < count) {
    x = next(x);
    out = out.append(((x >> 8u32 & 65535u32) as i32) as f32 / 4096.0f32 - 8.0f32);
    i = i + 1;
  }
  return out;
}

function show(tag: string, t: f32[]): void {
  let out: string = tag + " " + t.len().to_string();
  for v in t {
    out = out + " " + hex(f32_bits(v), 8);
  }
  print(out);
}

function lines(heads: i32, kv: i32, span: i32, count: i32, dim: i32): void {
  let tag: string = heads.to_string() + " " + kv.to_string() + " " + span.to_string() + " " + count.to_string() + " " + dim.to_string();
  let cache: f32[] = floats(kv * span * dim, (dim * 7 + span) as u32);
  show("dots " + tag, __attend_dots(floats(heads * dim, (dim * 11 + heads) as u32), cache, heads, span, count));
  show("sums " + tag, __attend_sums(floats(heads * count, (dim * 13 + count) as u32), cache, heads, span, dim));
}

function main(): i32 {
  for dim in [1, 3, 16, 17, 35, 64, 80] {
    lines(1, 1, 1, 1, dim);
    lines(4, 2, 5, 3, dim);
    lines(6, 2, 9, 9, dim);
    lines(3, 3, 40, 33, dim);
  }
  lines(16, 8, 130, 129, 64);
  let big: f32[] = floats(400, 99u32);
  show("dots view", __attend_dots(big[3:43], big[50:290], 2, 6, 5));
  show("sums view", __attend_sums(big[7:17], big[50:290], 2, 6, 20));
  return 0;
}
`

func attendCase(count int, seed uint32) []float32 {
	x := seed
	out := make([]float32, 0, count)
	for range count {
		x = x*1664525 + 1013904223
		out = append(out, float32(int(x>>8&65535))/4096-8)
	}
	return out
}

func attendLines(b *strings.Builder, heads, kv, span, count, dim int) {
	tag := fmt.Sprintf("%d %d %d %d %d", heads, kv, span, count, dim)
	cache := attendCase(kv*span*dim, uint32(dim*7+span))
	halfRowsWant(b, "dots "+tag, interp.AttendDots(attendCase(heads*dim, uint32(dim*11+heads)), cache, heads, span, count))
	halfRowsWant(b, "sums "+tag, interp.AttendSums(attendCase(heads*count, uint32(dim*13+count)), cache, heads, span, dim))
}

func attendKernelWant() string {
	var b strings.Builder
	for _, dim := range []int{1, 3, 16, 17, 35, 64, 80} {
		attendLines(&b, 1, 1, 1, 1, dim)
		attendLines(&b, 4, 2, 5, 3, dim)
		attendLines(&b, 6, 2, 9, 9, dim)
		attendLines(&b, 3, 3, 40, 33, dim)
	}
	attendLines(&b, 16, 8, 130, 129, 64)
	big := attendCase(400, 99)
	halfRowsWant(&b, "dots view", interp.AttendDots(big[3:43], big[50:290], 2, 6, 5))
	halfRowsWant(&b, "sums view", interp.AttendSums(big[7:17], big[50:290], 2, 6, 20))
	return b.String()
}

// TestAttendModel checks the Go model against sums that are exact: numbers
// whose products and sums an f32 holds with no rounding.
func TestAttendModel(t *testing.T) {
	// Two query heads share one head of a cache with 3 places of 20 numbers.
	const heads, span, count, dim = 2, 3, 2, 20
	q := make([]float32, heads*dim)
	for i := range q {
		q[i] = float32(i%7 - 3)
	}
	k := make([]float32, span*dim)
	for i := range k {
		k[i] = float32(i%5) / 2
	}
	dots := interp.AttendDots(q, k, heads, span, count)
	if len(dots) != heads*count {
		t.Fatalf("the model gives %d sums, want %d", len(dots), heads*count)
	}
	for h := range heads {
		for n := range count {
			want := 0.0
			for i := range dim {
				want += float64(q[h*dim+i]) * float64(k[n*dim+i])
			}
			if got := float64(dots[h*count+n]); got != want {
				t.Errorf("the sum of head %d and key %d is %v, want %v", h, n, got, want)
			}
		}
	}
	w := []float32{1, 2, 0.5, 4}
	sums := interp.AttendSums(w, k, heads, span, dim)
	if len(sums) != heads*dim {
		t.Fatalf("the model gives %d numbers, want %d", len(sums), heads*dim)
	}
	for h := range heads {
		for i := range dim {
			want := float64(w[h*count])*float64(k[i]) + float64(w[h*count+1])*float64(k[dim+i])
			if got := float64(sums[h*dim+i]); got != want {
				t.Errorf("number %d of head %d is %v, want %v", i, h, got, want)
			}
		}
	}
	if interp.AttendDots(q[:39], k, heads, span, count) != nil || interp.AttendDots(q, k[:59], heads, span, count) != nil ||
		interp.AttendDots(q, k, heads, span, span+1) != nil || interp.AttendDots(q, k, 0, span, count) != nil ||
		interp.AttendSums(w[:3], k, heads, span, dim) != nil || interp.AttendSums(w, k, heads, span, dim+1) != nil {
		t.Fatal("the model accepts lengths that do not agree")
	}
}

func attendRun(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	kernelRun(t, cmd, attendKernelWant())
}

func TestSelfHostAttendKernelX86_64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, attendKernelProg)
	t.Run("in-process", func(t *testing.T) {
		bin := filepath.Join(t.TempDir(), "prog")
		if out, err := cli.compileCmd("x86-64-linux", bin, src).CombinedOutput(); err != nil {
			t.Fatalf("compile: %v\n%s", err, out)
		}
		attendRun(t, runX86_64Bin(cli.runner, bin))
	})
	t.Run("gas", func(t *testing.T) {
		attendRun(t, runX86_64Bin(cli.runner, cli.x86Binary(t, src)))
	})
}

func TestSelfHostAttendKernelArm64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, attendKernelProg)
	t.Run("in-process", func(t *testing.T) {
		qemu := e2eharness.Arm64Runner(t)
		attendRun(t, e2eharness.RunArm64Bin(qemu, cli.arm64Binary(t, src)))
	})
	t.Run("gas", func(t *testing.T) {
		armgcc, qemu := arm64Tooling(t)
		asm, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
		if err != nil {
			t.Fatal(err)
		}
		attendRun(t, runArm64Bin(qemu, buildBinArm64(t, armgcc, t.TempDir(), "prog", string(asm))))
	})
}

func TestSelfHostAttendKernelWasm(t *testing.T) {
	cli := buildSelfHostCLI(t)
	attendRun(t, exec.Command(e2eharness.Wasmtime(t), "run", cli.wasmComponent(t, halfSource(t, attendKernelProg), "FERN_STRICT_IR=1")))
}

func TestSelfHostInterpAttendKernel(t *testing.T) {
	t.Run("go", func(t *testing.T) {
		got, exit := e2eharness.InterpVerdict(t, buildLangBinForInterp(t), halfSource(t, attendKernelProg))
		if exit != 0 {
			t.Fatalf("exited %d\n%s", exit, got)
		}
		if want := attendKernelWant(); string(got) != want {
			t.Fatalf("Go interpreter output differs from the model:\n%s\nwant:\n%s", got, want)
		}
	})
	t.Run("self-host", func(t *testing.T) {
		dir := t.TempDir()
		copySelfHostDriver(t, dir, "drivers/interp_run.fern")
		gcc, runner := x86_64Tooling(t)
		cmd := runX86_64Bin(runner, buildSelfHostBin(t, gcc, dir, "drivers/interp_run.fern", "interp_run"))
		cmd.Stdin = strings.NewReader(attendKernelProg)
		attendRun(t, cmd)
	})
}

// TestSelfHostAttendKernelCensus runs the kernel program under the leak
// census on each target. The arrays that the kernels make are freed.
func TestSelfHostAttendKernelCensus(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, attendKernelProg)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			if target == "wasm32-wasi" {
				chacha20CensusBalances(t, exec.Command(e2eharness.Wasmtime(t), "run", cli.wasmComponent(t, src, "FERN_LEAKCHECK=1")))
				return
			}
			bin := filepath.Join(t.TempDir(), "prog")
			cmd := cli.compileCmd(target, bin, src)
			cmd.Env = append(os.Environ(), "FERN_LEAKCHECK=1")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("compile: %v\n%s", err, out)
			}
			if err := os.Chmod(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			if target == "arm64-linux" {
				chacha20CensusBalances(t, e2eharness.RunArm64Bin(e2eharness.Arm64Runner(t), bin))
				return
			}
			chacha20CensusBalances(t, runX86_64Bin(cli.runner, bin))
		})
	}
}

// attendKernelMisuses each stop the program before a kernel reads past an
// array: a count that is not positive, more keys than places, a first array
// that the heads do not divide, a cache that the places do not divide, and
// heads of the cache that do not divide the query heads.
var attendKernelMisuses = []string{
	"__attend_dots(v[0:8], v[0:24], 0, 3, 2)",
	"__attend_dots(v[0:8], v[0:24], 2, 0, 2)",
	"__attend_dots(v[0:8], v[0:24], 2, 3, 0)",
	"__attend_dots(v[0:8], v[0:24], 0 - 2, 3, 2)",
	"__attend_dots(v[0:8], v[0:24], 2, 3, 4)",
	"__attend_dots(v[0:7], v[0:24], 2, 3, 2)",
	"__attend_dots(v[0:0], v[0:24], 2, 3, 2)",
	"__attend_dots(v[0:8], v[0:23], 2, 3, 2)",
	"__attend_dots(v[0:8], v[0:0], 2, 3, 2)",
	"__attend_dots(v[0:12], v[0:24], 3, 3, 2)",
	"__attend_sums(v[0:4], v[0:24], 0, 3, 4)",
	"__attend_sums(v[0:4], v[0:24], 2, 0, 4)",
	"__attend_sums(v[0:4], v[0:24], 2, 3, 0)",
	"__attend_sums(v[0:8], v[0:24], 2, 3, 4)",
	"__attend_sums(v[0:3], v[0:24], 2, 3, 4)",
	"__attend_sums(v[0:0], v[0:24], 2, 3, 4)",
	"__attend_sums(v[0:4], v[0:23], 2, 3, 4)",
	"__attend_sums(v[0:6], v[0:24], 3, 3, 4)",
}

func attendKernelMisuseProg(call string) string {
	return `function main(): i32 {
  let v: f32[] = __alloc_f32(24);
  let out: f32[] = ` + call + `;
  print("survived");
  return out.len() - out.len();
}
`
}

func TestSelfHostAttendKernelMisuse(t *testing.T) {
	cli := buildSelfHostCLI(t)
	valid := attendKernelMisuseProg("__attend_sums(__attend_dots(v[0:8], v[0:24], 2, 3, 2), v[0:24], 2, 3, 4)")
	stops := func(t *testing.T, run func(src string) *exec.Cmd) {
		t.Helper()
		if out, err := run(halfSource(t, valid)).CombinedOutput(); err != nil || !strings.Contains(string(out), "survived") {
			t.Fatalf("the correct call failed: %v\n%s", err, out)
		}
		for _, call := range attendKernelMisuses {
			out, _ := run(halfSource(t, attendKernelMisuseProg(call))).CombinedOutput()
			if strings.Contains(string(out), "survived") {
				t.Errorf("%s returned instead of stopping the program:\n%s", call, out)
			}
		}
	}
	t.Run("x86-64-linux", func(t *testing.T) {
		stops(t, func(src string) *exec.Cmd { return runX86_64Bin(cli.runner, cli.x86Binary(t, src)) })
	})
	t.Run("arm64-linux", func(t *testing.T) {
		qemu := e2eharness.Arm64Runner(t)
		stops(t, func(src string) *exec.Cmd { return e2eharness.RunArm64Bin(qemu, cli.arm64Binary(t, src)) })
	})
	t.Run("wasm32-wasi", func(t *testing.T) {
		wasmtime := e2eharness.Wasmtime(t)
		stops(t, func(src string) *exec.Cmd {
			return exec.Command(wasmtime, "run", cli.wasmComponent(t, src, "FERN_STRICT_IR=1"))
		})
	})
	t.Run("interpreters", func(t *testing.T) {
		dir := t.TempDir()
		copySelfHostDriver(t, dir, "drivers/interp_run.fern")
		gcc, runner := x86_64Tooling(t)
		driver := buildSelfHostBin(t, gcc, dir, "drivers/interp_run.fern", "interp_run")
		oracle := buildLangBinForInterp(t)
		if got := interpExitStdin(t, oracle, valid, ""); got != 0 {
			t.Errorf("Go interpreter: the correct call exited %d", got)
		}
		if got := runDriverExit(t, runner, driver, []byte(valid)); got != 0 {
			t.Errorf("self-host interpreter: the correct call exited %d", got)
		}
		for _, call := range attendKernelMisuses {
			prog := attendKernelMisuseProg(call)
			if got := interpExitStdin(t, oracle, prog, ""); got == 0 {
				t.Errorf("Go interpreter: %s returned instead of stopping the program", call)
			}
			if got := runDriverExit(t, runner, driver, []byte(prog)); got == 0 {
				t.Errorf("self-host interpreter: %s returned instead of stopping the program", call)
			}
		}
	})
}
