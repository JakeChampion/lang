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

// nibbleKernelProg prints the bits of each result of __nibble_rows. A block
// of x is a scale in half precision and 32 signed bytes. A block of w is a
// scale and 16 bytes for 32 values of 4 bits. The counts of blocks cover each
// group of 4 blocks of the kernels and what is left after it. The bytes have
// each value. The line "view" passes views that do not start at the start
// of an array, and the line "many" is large enough for the helper threads.
const nibbleKernelProg = `function next(x: u32): u32 {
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

function nibbles(count: i32, kind: i32, seed: u32): u8[] {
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
    while (k < 16) {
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
  let w: u8[] = nibbles(outs * n, kind, (n * 11 + kind) as u32);
  show_rows("rows " + rows.to_string() + " " + outs.to_string() + " " + n.to_string() + " " + kind.to_string(), __nibble_rows(x, w, rows, outs));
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
  // The byte -128 of x in each place and the least value of w, -8, with the scale 1.
  let low: u8[] = [0u8, 60u8];
  let least: u8[] = [0u8, 60u8];
  let k: i32 = 0;
  while (k < 32) {
    low = low.append(128u8);
    if (k < 16) {
      least = least.append(0u8);
    }
    k = k + 1;
  }
  show_rows("low", __nibble_rows(low, least, 1, 1));
  let big: u8[] = blocks(12, 0, 99u32);
  let small: u8[] = nibbles(20, 0, 98u32);
  show_rows("view", __nibble_rows(big[34:170], small[36:180], 2, 4));
  show_rows("many", __nibble_rows(blocks(2 * 240, 0, 5u32), nibbles(300 * 240, 0, 9u32), 2, 300));
  // The widest row that the native kernels change to bytes one time, and a row that is wider.
  for n in [960, 961] {
    show_rows("wide", __nibble_rows(blocks(3 * n, 0, 7u32), nibbles(3 * n, 0, 8u32), 3, 3));
  }
  return 0;
}
`

func nibbleCase(count, kind int, seed uint32) []byte {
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
		for range 16 {
			x = x*1664525 + 1013904223
			out = append(out, byte(x>>16))
		}
	}
	return out
}

func nibbleKernelWant() string {
	var b strings.Builder
	for kind := range 2 {
		for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 31} {
			for _, rows := range []int{1, 3} {
				for _, outs := range []int{1, 2, 5} {
					x, w := blockCase(rows*n, kind, uint32(n*7+kind)), nibbleCase(outs*n, kind, uint32(n*11+kind))
					halfRowsWant(&b, fmt.Sprintf("rows %d %d %d %d", rows, outs, n, kind), interp.NibbleRows(x, w, rows, outs))
				}
			}
		}
	}
	low, least := []byte{0, 60}, []byte{0, 60}
	for k := range 32 {
		low = append(low, 128)
		if k < 16 {
			least = append(least, 0)
		}
	}
	halfRowsWant(&b, "low", interp.NibbleRows(low, least, 1, 1))
	long, short := blockCase(12, 0, 99), nibbleCase(20, 0, 98)
	halfRowsWant(&b, "view", interp.NibbleRows(long[34:170], short[36:180], 2, 4))
	halfRowsWant(&b, "many", interp.NibbleRows(blockCase(2*240, 0, 5), nibbleCase(300*240, 0, 9), 2, 300))
	for _, n := range []int{960, 961} {
		halfRowsWant(&b, "wide", interp.NibbleRows(blockCase(3*n, 0, 7), nibbleCase(3*n, 0, 8), 3, 3))
	}
	return b.String()
}

// TestNibbleRowsModel checks the Go model against sums that are exact:
// values and scales whose products and sums an f32 holds with no rounding.
func TestNibbleRowsModel(t *testing.T) {
	// The scales 1, 2 and 0.5. The bytes of x count up, and the values of w
	// go through each of the 16 values.
	var x, w []byte
	want := 0.0
	for b, scales := range [][2]uint16{{0x3c00, 0x4000}, {0x3800, 0x3c00}, {0x4000, 0x4000}, {0x3c00, 0x3c00}, {0x3800, 0x3800}} {
		x = append(x, byte(scales[0]), byte(scales[0]>>8))
		w = append(w, byte(scales[1]), byte(scales[1]>>8))
		value := func(k int) int { return (3*k+b)%16 - 8 }
		whole := 0
		for k := range 32 {
			x = append(x, byte(int8(k-16+b)))
			whole += (k - 16 + b) * value(k)
		}
		for k := range 16 {
			w = append(w, byte(value(k)+8|(value(16+k)+8)<<4))
		}
		want += float64(whole) * interp.HalfValue(scales[0]) * interp.HalfValue(scales[1])
	}
	got := interp.NibbleRows(x, w, 1, 1)
	if len(got) != 1 || float64(got[0]) != want {
		t.Fatalf("the model gives %v, want %v", got, want)
	}
	if interp.NibbleRows(x[:33], w[:18], 1, 1) != nil || interp.NibbleRows(x, w[:89], 1, 1) != nil || interp.NibbleRows(x, x, 1, 1) != nil || interp.NibbleRows(x, w, 0, 1) != nil {
		t.Fatal("the model accepts lengths that do not agree")
	}
}

func nibbleRun(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	kernelRun(t, cmd, nibbleKernelWant())
}

func TestSelfHostNibbleKernelX86_64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, nibbleKernelProg)
	t.Run("in-process", func(t *testing.T) {
		bin := filepath.Join(t.TempDir(), "prog")
		if out, err := cli.compileCmd("x86-64-linux", bin, src).CombinedOutput(); err != nil {
			t.Fatalf("compile: %v\n%s", err, out)
		}
		nibbleRun(t, runX86_64Bin(cli.runner, bin))
	})
	t.Run("gas", func(t *testing.T) {
		nibbleRun(t, runX86_64Bin(cli.runner, cli.x86Binary(t, src)))
	})
}

func TestSelfHostNibbleKernelArm64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, nibbleKernelProg)
	t.Run("in-process", func(t *testing.T) {
		qemu := e2eharness.Arm64Runner(t)
		nibbleRun(t, e2eharness.RunArm64Bin(qemu, cli.arm64Binary(t, src)))
	})
	t.Run("gas", func(t *testing.T) {
		armgcc, qemu := arm64Tooling(t)
		asm, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
		if err != nil {
			t.Fatal(err)
		}
		nibbleRun(t, runArm64Bin(qemu, buildBinArm64(t, armgcc, t.TempDir(), "prog", string(asm))))
	})
}

func TestSelfHostNibbleKernelWasm(t *testing.T) {
	cli := buildSelfHostCLI(t)
	nibbleRun(t, exec.Command(e2eharness.Wasmtime(t), "run", cli.wasmComponent(t, halfSource(t, nibbleKernelProg), "FERN_STRICT_IR=1")))
}

func TestSelfHostInterpNibbleKernel(t *testing.T) {
	t.Run("go", func(t *testing.T) {
		got, exit := e2eharness.InterpVerdict(t, buildLangBinForInterp(t), halfSource(t, nibbleKernelProg))
		if exit != 0 {
			t.Fatalf("exited %d\n%s", exit, got)
		}
		if want := nibbleKernelWant(); string(got) != want {
			t.Fatalf("Go interpreter output differs from the model:\n%s\nwant:\n%s", got, want)
		}
	})
	t.Run("self-host", func(t *testing.T) {
		dir := t.TempDir()
		copySelfHostDriver(t, dir, "drivers/interp_run.fern")
		gcc, runner := x86_64Tooling(t)
		cmd := runX86_64Bin(runner, buildSelfHostBin(t, gcc, dir, "drivers/interp_run.fern", "interp_run"))
		cmd.Stdin = strings.NewReader(nibbleKernelProg)
		nibbleRun(t, cmd)
	})
}

// TestSelfHostNibbleKernelCensus runs the kernel program under the leak census
// on each target. The arrays that the kernel makes are freed.
func TestSelfHostNibbleKernelCensus(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, nibbleKernelProg)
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

// nibbleKernelMisuses each stop the program before the kernel reads past a
// matrix: no rows, no outputs, no blocks, a count of bytes that rows of
// blocks do not fill, a w with blocks of 34 bytes, and a w with rows of
// another length.
var nibbleKernelMisuses = []string{
	"__nibble_rows(v[0:68], v[0:36], 0, 1)",
	"__nibble_rows(v[0:68], v[0:36], 1, 0)",
	"__nibble_rows(v[0:68], v[0:36], 0 - 1, 1)",
	"__nibble_rows(v[0:68], v[0:36], 1, 0 - 1)",
	"__nibble_rows(v[0:0], v[0:0], 1, 1)",
	"__nibble_rows(v[0:33], v[0:18], 1, 1)",
	"__nibble_rows(v[0:35], v[0:18], 1, 1)",
	"__nibble_rows(v[0:68], v[0:36], 3, 1)",
	"__nibble_rows(v[0:68], v[0:68], 1, 1)",
	"__nibble_rows(v[0:68], v[0:18], 1, 1)",
	"__nibble_rows(v[0:68], v[0:36], 1, 2)",
	"__nibble_rows(v[0:34], v[0:34], 1, 1)",
}

func nibbleKernelMisuseProg(call string) string {
	return `function main(): i32 {
  let v: u8[] = __alloc_u8(68);
  let out: f32[] = ` + call + `;
  print("survived");
  return out.len() - out.len();
}
`
}

func TestSelfHostNibbleKernelMisuse(t *testing.T) {
	cli := buildSelfHostCLI(t)
	valid := nibbleKernelMisuseProg("__nibble_rows(v[0:68], v[0:36], 2, 2)")
	stops := func(t *testing.T, run func(src string) *exec.Cmd) {
		t.Helper()
		if out, err := run(halfSource(t, valid)).CombinedOutput(); err != nil || !strings.Contains(string(out), "survived") {
			t.Fatalf("the correct call failed: %v\n%s", err, out)
		}
		for _, call := range nibbleKernelMisuses {
			out, _ := run(halfSource(t, nibbleKernelMisuseProg(call))).CombinedOutput()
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
		for _, call := range nibbleKernelMisuses {
			prog := nibbleKernelMisuseProg(call)
			if got := interpExitStdin(t, oracle, prog, ""); got == 0 {
				t.Errorf("Go interpreter: %s returned instead of stopping the program", call)
			}
			if got := runDriverExit(t, runner, driver, []byte(prog)); got == 0 {
				t.Errorf("self-host interpreter: %s returned instead of stopping the program", call)
			}
		}
	})
}
