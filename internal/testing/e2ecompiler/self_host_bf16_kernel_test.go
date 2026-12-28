package e2ecompiler

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/oracle/interp"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// bf16KernelProg prints the bits of each result of __bf16_rows. The numbers
// have each sign and a random mantissa, so the sums cancel and each step
// rounds. Kind 1 has a wide range of exponents. The lengths of a row cover
// each count of numbers after the last full run of 8. The counts of rows
// and of outputs cover the groups of the kernels and what is left after
// them. The line "view" passes views that do not start at the start of an
// array, and the line "many" is large enough for the helper threads.
const bf16KernelProg = `function next(x: u32): u32 {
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

// The sign and the exponent of a number, in its high 9 bits.
function top(v: i32, kind: i32): i32 {
  let e: i32 = 120 + (v >> 9) % 15;
  if (kind == 1) {
    e = 90 + (v >> 9) % 71;
  }
  return (v >> 8 & 1) << 8 | e;
}

function floats(count: i32, kind: i32, seed: u32): f32[] {
  let x: u32 = seed;
  let out: f32[] = [];
  let i: i32 = 0;
  while (i < count) {
    x = next(x);
    let v: i32 = (x >> 8u32) as i32;
    x = next(x);
    out = out.append(f32_from_bits(top(v, kind) << 23 | (x >> 9u32) as i32));
    i = i + 1;
  }
  return out;
}

function brains(count: i32, kind: i32, seed: u32): u8[] {
  let x: u32 = seed;
  let out: u8[] = [];
  let i: i32 = 0;
  while (i < count) {
    x = next(x);
    let v: i32 = (x >> 8u32) as i32;
    x = next(x);
    let h: i32 = top(v, kind) << 7 | (x >> 25u32) as i32;
    out = out.append((h & 255) as u8);
    out = out.append((h >> 8 & 255) as u8);
    i = i + 1;
  }
  return out;
}

function show_rows(tag: string, t: f32[]): void {
  let out: string = tag + " " + t.len().to_string();
  for v in t {
    out = out + " " + hex(f32_bits(v), 8);
  }
  print(out);
}

function rows_line(rows: i32, outs: i32, n: i32, kind: i32): void {
  let x: f32[] = floats(rows * n, kind, (n * 7 + kind) as u32);
  let w: u8[] = brains(outs * n, kind, (n * 11 + kind) as u32);
  show_rows("rows " + rows.to_string() + " " + outs.to_string() + " " + n.to_string() + " " + kind.to_string(), __bf16_rows(x, w, rows, outs));
}

function main(): i32 {
  let kind: i32 = 0;
  while (kind < 2) {
    for n in [1, 2, 3, 7, 8, 9, 15, 16, 17, 31, 40] {
      for rows in [1, 3, 5] {
        for outs in [1, 2, 5, 9, 17] {
          rows_line(rows, outs, n, kind);
        }
      }
    }
    kind = kind + 1;
  }
  let big: f32[] = floats(100, 0, 99u32);
  let small: u8[] = brains(100, 0, 98u32);
  show_rows("view", __bf16_rows(big[3:45], small[6:174], 2, 4));
  show_rows("many", __bf16_rows(floats(6 * 150, 0, 5u32), brains(301 * 150, 0, 9u32), 6, 301));
  return 0;
}
`

func bf16Top(v, kind int) int {
	e := 120 + (v>>9)%15
	if kind == 1 {
		e = 90 + (v>>9)%71
	}
	return (v>>8&1)<<8 | e
}

func bf16Floats(count, kind int, seed uint32) []float32 {
	x := seed
	out := make([]float32, 0, count)
	for range count {
		x = x*1664525 + 1013904223
		v := int(x >> 8)
		x = x*1664525 + 1013904223
		out = append(out, math.Float32frombits(uint32(bf16Top(v, kind))<<23|x>>9))
	}
	return out
}

func bf16Bytes(count, kind int, seed uint32) []byte {
	x := seed
	out := make([]byte, 0, 2*count)
	for range count {
		x = x*1664525 + 1013904223
		v := int(x >> 8)
		x = x*1664525 + 1013904223
		h := bf16Top(v, kind)<<7 | int(x>>25)
		out = append(out, byte(h), byte(h>>8))
	}
	return out
}

func bf16KernelWant() string {
	var b strings.Builder
	for kind := range 2 {
		for _, n := range []int{1, 2, 3, 7, 8, 9, 15, 16, 17, 31, 40} {
			for _, rows := range []int{1, 3, 5} {
				for _, outs := range []int{1, 2, 5, 9, 17} {
					x, w := bf16Floats(rows*n, kind, uint32(n*7+kind)), bf16Bytes(outs*n, kind, uint32(n*11+kind))
					halfRowsWant(&b, fmt.Sprintf("rows %d %d %d %d", rows, outs, n, kind), interp.Bf16Rows(x, w, rows, outs))
				}
			}
		}
	}
	long, short := bf16Floats(100, 0, 99), bf16Bytes(100, 0, 98)
	halfRowsWant(&b, "view", interp.Bf16Rows(long[3:45], short[6:174], 2, 4))
	halfRowsWant(&b, "many", interp.Bf16Rows(bf16Floats(6*150, 0, 5), bf16Bytes(301*150, 0, 9), 6, 301))
	return b.String()
}

// TestBf16RowsModel checks the Go model against sums that are exact, and
// against one step that an f32 product and an f32 sum round two times.
func TestBf16RowsModel(t *testing.T) {
	// The numbers 1 to 19 of x, and the numbers 1, 2, 0.5 and -1 of w.
	var x []float32
	var w []byte
	want := 0.0
	for k, half := range []uint16{0x3f80, 0x4000, 0x3f00, 0xbf80, 0x3f80, 0x4000, 0x3f00, 0xbf80, 0x3f80, 0x4000, 0x3f00, 0xbf80, 0x3f80, 0x4000, 0x3f00, 0xbf80, 0x3f80, 0x4000, 0x3f00} {
		x = append(x, float32(k+1))
		w = append(w, byte(half), byte(half>>8))
		want += float64(k+1) * float64(math.Float32frombits(uint32(half)<<16))
	}
	got := interp.Bf16Rows(x, w, 1, 1)
	if len(got) != 1 || float64(got[0]) != want {
		t.Fatalf("the model gives %v, want %v", got, want)
	}
	// 9 numbers: the first full run puts 1 in sum 0, and number 9 adds
	// (1 + 2^-23) * (1 + 2^-7) to it in one rounding.
	a, m := float32(1+1.0/(1<<23)), float32(1+1.0/(1<<7))
	x, w = []float32{1, 0, 0, 0, 0, 0, 0, 0, a}, []byte{0x80, 0x3f, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x81, 0x3f}
	if math.Float32frombits(0x3f810000) != m {
		t.Fatal("the BF16 number is not 1 + 2^-7")
	}
	once := float32(1 + float64(a)*float64(m))
	twice := 1 + a*m
	if once == twice {
		t.Fatal("the case does not tell one rounding from two")
	}
	if got := interp.Bf16Rows(x, w, 1, 1); len(got) != 1 || got[0] != once {
		t.Fatalf("the model gives %v, want %v with one rounding", got, once)
	}
	if interp.Bf16Rows(x, w[:16], 1, 1) != nil || interp.Bf16Rows(x, w, 2, 1) != nil || interp.Bf16Rows(x, w, 1, 2) != nil || interp.Bf16Rows(x, w, 0, 1) != nil || interp.Bf16Rows(nil, nil, 1, 1) != nil {
		t.Fatal("the model accepts lengths that do not agree")
	}
}

func bf16Run(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	kernelRun(t, cmd, bf16KernelWant())
}

func TestSelfHostBf16KernelX86_64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, bf16KernelProg)
	t.Run("in-process", func(t *testing.T) {
		bin := filepath.Join(t.TempDir(), "prog")
		if out, err := cli.compileCmd("x86-64-linux", bin, src).CombinedOutput(); err != nil {
			t.Fatalf("compile: %v\n%s", err, out)
		}
		bf16Run(t, runX86_64Bin(cli.runner, bin))
	})
	t.Run("gas", func(t *testing.T) {
		bf16Run(t, runX86_64Bin(cli.runner, cli.x86Binary(t, src)))
	})
}

func TestSelfHostBf16KernelArm64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, bf16KernelProg)
	t.Run("in-process", func(t *testing.T) {
		qemu := e2eharness.Arm64Runner(t)
		bf16Run(t, e2eharness.RunArm64Bin(qemu, cli.arm64Binary(t, src)))
	})
	t.Run("gas", func(t *testing.T) {
		armgcc, qemu := arm64Tooling(t)
		asm, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
		if err != nil {
			t.Fatal(err)
		}
		bf16Run(t, runArm64Bin(qemu, buildBinArm64(t, armgcc, t.TempDir(), "prog", string(asm))))
	})
}

func TestSelfHostBf16KernelWasm(t *testing.T) {
	cli := buildSelfHostCLI(t)
	bf16Run(t, exec.Command(e2eharness.Wasmtime(t), "run", cli.wasmComponent(t, halfSource(t, bf16KernelProg), "FERN_STRICT_IR=1")))
}

func TestSelfHostInterpBf16Kernel(t *testing.T) {
	t.Run("go", func(t *testing.T) {
		got, exit := e2eharness.InterpVerdict(t, buildLangBinForInterp(t), halfSource(t, bf16KernelProg))
		if exit != 0 {
			t.Fatalf("exited %d\n%s", exit, got)
		}
		if want := bf16KernelWant(); string(got) != want {
			t.Fatalf("Go interpreter output differs from the model:\n%s\nwant:\n%s", got, want)
		}
	})
	t.Run("self-host", func(t *testing.T) {
		dir := t.TempDir()
		copySelfHostDriver(t, dir, "drivers/interp_run.fern")
		gcc, runner := x86_64Tooling(t)
		cmd := runX86_64Bin(runner, buildSelfHostBin(t, gcc, dir, "drivers/interp_run.fern", "interp_run"))
		cmd.Stdin = strings.NewReader(bf16KernelProg)
		bf16Run(t, cmd)
	})
}

// TestSelfHostBf16KernelCensus runs the kernel program under the leak census
// on each target. The arrays that the kernel makes are freed.
func TestSelfHostBf16KernelCensus(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, bf16KernelProg)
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

// bf16KernelMisuses each stop the program before the kernel reads past a
// matrix: no rows, no outputs, no numbers, rows that the numbers of x do
// not fill, a w with half a number, and a w with rows of another length.
var bf16KernelMisuses = []string{
	"__bf16_rows(x[0:8], v[0:16], 0, 1)",
	"__bf16_rows(x[0:8], v[0:16], 1, 0)",
	"__bf16_rows(x[0:8], v[0:16], 0 - 1, 1)",
	"__bf16_rows(x[0:8], v[0:16], 1, 0 - 1)",
	"__bf16_rows(x[0:0], v[0:0], 1, 1)",
	"__bf16_rows(x[0:8], v[0:16], 3, 1)",
	"__bf16_rows(x[0:8], v[0:15], 1, 1)",
	"__bf16_rows(x[0:8], v[0:12], 1, 1)",
	"__bf16_rows(x[0:8], v[0:16], 1, 2)",
	"__bf16_rows(x[0:8], v[0:8], 1, 1)",
}

func bf16KernelMisuseProg(call string) string {
	return `function main(): i32 {
  let x: f32[] = __alloc_f32(8);
  let v: u8[] = __alloc_u8(32);
  let out: f32[] = ` + call + `;
  print("survived");
  return out.len() - out.len();
}
`
}

func TestSelfHostBf16KernelMisuse(t *testing.T) {
	cli := buildSelfHostCLI(t)
	valid := bf16KernelMisuseProg("__bf16_rows(x[0:8], v[0:32], 2, 4)")
	stops := func(t *testing.T, run func(src string) *exec.Cmd) {
		t.Helper()
		if out, err := run(halfSource(t, valid)).CombinedOutput(); err != nil || !strings.Contains(string(out), "survived") {
			t.Fatalf("the correct call failed: %v\n%s", err, out)
		}
		for _, call := range bf16KernelMisuses {
			out, _ := run(halfSource(t, bf16KernelMisuseProg(call))).CombinedOutput()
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
		for _, call := range bf16KernelMisuses {
			prog := bf16KernelMisuseProg(call)
			if got := interpExitStdin(t, oracle, prog, ""); got == 0 {
				t.Errorf("Go interpreter: %s returned instead of stopping the program", call)
			}
			if got := runDriverExit(t, runner, driver, []byte(prog)); got == 0 {
				t.Errorf("self-host interpreter: %s returned instead of stopping the program", call)
			}
		}
	})
}
