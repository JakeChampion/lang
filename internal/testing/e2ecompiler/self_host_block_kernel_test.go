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

// blockKernelProg prints the bits of each result of __block_rows. A block is
// a scale in half precision and 32 signed bytes. The counts of blocks cover
// each group of 4 blocks of the kernels and what is left after it. Kind 0 has
// scales near 1, and kind 1 has scales with any bits that are finite. The
// bytes have each value. The last line passes views that do not start at the
// start of an array.
const blockKernelProg = `function next(x: u32): u32 {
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

function blocks(count: i32, kind: i32, seed: u32): u8[] {
  let x: u32 = seed;
  let out: u8[] = [];
  let i: i32 = 0;
  while (i < count) {
    x = next(x);
    let v: i32 = (x >> 8u32) as i32;
    let h: i32 = v & 1023 | (13 + (v >> 16) % 3) * 1024;
    if (kind == 1) {
      h = v & 33791 | (v >> 16) % 31 * 1024;
    }
    out = out.append((h & 255) as u8);
    out = out.append((h >> 8) as u8);
    let k: i32 = 0;
    while (k < 32) {
      x = next(x);
      out = out.append((x >> 16u32 & 255u32) as u8);
      k = k + 1;
    }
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
  let x: u8[] = blocks(rows * n, kind, (n * 7 + kind) as u32);
  let w: u8[] = blocks(outs * n, kind, (n * 11 + kind) as u32);
  show_rows("rows " + rows.to_string() + " " + outs.to_string() + " " + n.to_string() + " " + kind.to_string(), __block_rows(x, w, rows, outs));
}

function main(): i32 {
  let kind: i32 = 0;
  while (kind < 2) {
    for n in [1, 2, 3, 4, 5, 6, 7, 8, 9, 31] {
      for rows in [1, 3] {
        for outs in [1, 2, 5] {
          rows_line(rows, outs, n, kind);
        }
      }
    }
    kind = kind + 1;
  }
  // The byte -128 in each place, with the scale 1.
  let low: u8[] = [0u8, 60u8];
  let k: i32 = 0;
  while (k < 32) {
    low = low.append(128u8);
    k = k + 1;
  }
  show_rows("low", __block_rows(low, low, 1, 1));
  let big: u8[] = blocks(12, 0, 99u32);
  show_rows("view", __block_rows(big[34:170], big[136:408], 2, 4));
  return 0;
}
`

func blockCase(count, kind int, seed uint32) []byte {
	x := seed
	var out []byte
	for range count {
		x = x*1664525 + 1013904223
		v := int(x >> 8)
		h := v&1023 | (13+(v>>16)%3)*1024
		if kind == 1 {
			h = v&33791 | (v>>16)%31*1024
		}
		out = append(out, byte(h), byte(h>>8))
		for range 32 {
			x = x*1664525 + 1013904223
			out = append(out, byte(x>>16))
		}
	}
	return out
}

func blockKernelWant() string {
	var b strings.Builder
	for kind := range 2 {
		for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 31} {
			for _, rows := range []int{1, 3} {
				for _, outs := range []int{1, 2, 5} {
					x, w := blockCase(rows*n, kind, uint32(n*7+kind)), blockCase(outs*n, kind, uint32(n*11+kind))
					halfRowsWant(&b, fmt.Sprintf("rows %d %d %d %d", rows, outs, n, kind), interp.BlockRows(x, w, rows, outs))
				}
			}
		}
	}
	low := []byte{0, 60}
	for range 32 {
		low = append(low, 128)
	}
	halfRowsWant(&b, "low", interp.BlockRows(low, low, 1, 1))
	long := blockCase(12, 0, 99)
	halfRowsWant(&b, "view", interp.BlockRows(long[34:170], long[136:408], 2, 4))
	return b.String()
}

// TestBlockRowsModel checks the Go model against sums that are exact: bytes
// and scales whose products and sums an f32 holds with no rounding.
func TestBlockRowsModel(t *testing.T) {
	block := func(scale uint16, at func(k int) int8) []byte {
		out := []byte{byte(scale), byte(scale >> 8)}
		for k := range 32 {
			out = append(out, byte(at(k)))
		}
		return out
	}
	// The scales 1, 2 and 0.5, and bytes that count up and down.
	var x, w []byte
	want := 0.0
	for b, scales := range [][2]uint16{{0x3c00, 0x4000}, {0x3800, 0x3c00}, {0x4000, 0x4000}, {0x3c00, 0x3c00}, {0x3800, 0x3800}} {
		x = append(x, block(scales[0], func(k int) int8 { return int8(k - 16 + b) })...)
		w = append(w, block(scales[1], func(k int) int8 { return int8(3*k - 40 - b) })...)
		whole := 0
		for k := range 32 {
			whole += (k - 16 + b) * (3*k - 40 - b)
		}
		want += float64(whole) * interp.HalfValue(scales[0]) * interp.HalfValue(scales[1])
	}
	got := interp.BlockRows(x, w, 1, 1)
	if len(got) != 1 || float64(got[0]) != want {
		t.Fatalf("the model gives %v, want %v", got, want)
	}
	if interp.BlockRows(x[:33], w[:33], 1, 1) != nil || interp.BlockRows(x, w[:34], 1, 1) != nil || interp.BlockRows(x, w, 0, 1) != nil {
		t.Fatal("the model accepts lengths that do not agree")
	}
}

func blockRun(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	kernelRun(t, cmd, blockKernelWant())
}

func TestSelfHostBlockKernelX86_64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, blockKernelProg)
	t.Run("in-process", func(t *testing.T) {
		bin := filepath.Join(t.TempDir(), "prog")
		if out, err := cli.compileCmd("x86-64-linux", bin, src).CombinedOutput(); err != nil {
			t.Fatalf("compile: %v\n%s", err, out)
		}
		blockRun(t, runX86_64Bin(cli.runner, bin))
	})
	t.Run("gas", func(t *testing.T) {
		blockRun(t, runX86_64Bin(cli.runner, cli.x86Binary(t, src)))
	})
}

func TestSelfHostBlockKernelArm64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, blockKernelProg)
	t.Run("in-process", func(t *testing.T) {
		qemu := e2eharness.Arm64Runner(t)
		blockRun(t, e2eharness.RunArm64Bin(qemu, cli.arm64Binary(t, src)))
	})
	t.Run("gas", func(t *testing.T) {
		armgcc, qemu := arm64Tooling(t)
		asm, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
		if err != nil {
			t.Fatal(err)
		}
		blockRun(t, runArm64Bin(qemu, buildBinArm64(t, armgcc, t.TempDir(), "prog", string(asm))))
	})
}

func TestSelfHostBlockKernelWasm(t *testing.T) {
	cli := buildSelfHostCLI(t)
	blockRun(t, exec.Command(e2eharness.Wasmtime(t), "run", cli.wasmComponent(t, halfSource(t, blockKernelProg), "FERN_STRICT_IR=1")))
}

func TestSelfHostInterpBlockKernel(t *testing.T) {
	t.Run("go", func(t *testing.T) {
		got, exit := e2eharness.InterpVerdict(t, buildLangBinForInterp(t), halfSource(t, blockKernelProg))
		if exit != 0 {
			t.Fatalf("exited %d\n%s", exit, got)
		}
		if want := blockKernelWant(); string(got) != want {
			t.Fatalf("Go interpreter output differs from the model:\n%s\nwant:\n%s", got, want)
		}
	})
	t.Run("self-host", func(t *testing.T) {
		dir := t.TempDir()
		copySelfHostDriver(t, dir, "drivers/interp_run.fern")
		gcc, runner := x86_64Tooling(t)
		cmd := runX86_64Bin(runner, buildSelfHostBin(t, gcc, dir, "drivers/interp_run.fern", "interp_run"))
		cmd.Stdin = strings.NewReader(blockKernelProg)
		blockRun(t, cmd)
	})
}

// TestSelfHostBlockKernelCensus runs the kernel program under the leak census
// on each target. The arrays that the kernel makes are freed.
func TestSelfHostBlockKernelCensus(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, blockKernelProg)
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

// blockKernelMisuses each stop the program before the kernel reads past a
// matrix: no rows, no outputs, no blocks, a count of bytes that rows of
// blocks do not fill, and a w with rows of another length.
var blockKernelMisuses = []string{
	"__block_rows(v[0:68], v[0:68], 0, 1)",
	"__block_rows(v[0:68], v[0:68], 1, 0)",
	"__block_rows(v[0:68], v[0:68], 0 - 1, 1)",
	"__block_rows(v[0:68], v[0:68], 1, 0 - 1)",
	"__block_rows(v[0:0], v[0:0], 1, 1)",
	"__block_rows(v[0:33], v[0:33], 1, 1)",
	"__block_rows(v[0:35], v[0:35], 1, 1)",
	"__block_rows(v[0:68], v[0:68], 3, 1)",
	"__block_rows(v[0:68], v[0:34], 1, 1)",
	"__block_rows(v[0:68], v[0:68], 1, 2)",
}

func blockKernelMisuseProg(call string) string {
	return `function main(): i32 {
  let v: u8[] = __alloc_u8(68);
  let out: f32[] = ` + call + `;
  print("survived");
  return out.len() - out.len();
}
`
}

func TestSelfHostBlockKernelMisuse(t *testing.T) {
	cli := buildSelfHostCLI(t)
	valid := blockKernelMisuseProg("__block_rows(v[0:68], v[0:68], 2, 2)")
	stops := func(t *testing.T, run func(src string) *exec.Cmd) {
		t.Helper()
		if out, err := run(halfSource(t, valid)).CombinedOutput(); err != nil || !strings.Contains(string(out), "survived") {
			t.Fatalf("the correct call failed: %v\n%s", err, out)
		}
		for _, call := range blockKernelMisuses {
			out, _ := run(halfSource(t, blockKernelMisuseProg(call))).CombinedOutput()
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
		for _, call := range blockKernelMisuses {
			prog := blockKernelMisuseProg(call)
			if got := interpExitStdin(t, oracle, prog, ""); got == 0 {
				t.Errorf("Go interpreter: %s returned instead of stopping the program", call)
			}
			if got := runDriverExit(t, runner, driver, []byte(prog)); got == 0 {
				t.Errorf("self-host interpreter: %s returned instead of stopping the program", call)
			}
		}
	})
}
