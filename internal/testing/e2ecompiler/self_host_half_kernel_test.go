package e2ecompiler

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/oracle/interp"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// halfKernelProg prints the results of __half_of and __half_rows. The lines
// "of" have the halves of single-precision numbers at and beside each
// rounding boundary. The lines "rows" have the bits of each product. The
// counts of rows, outputs and numbers cover each block of the kernels and
// what is left after it. Kind 0 has numbers near 1, kind 1 has halves with
// any bits that are finite, and kind 2 has sums that become infinite. The
// last line passes views that do not start at the start of an array.
const halfKernelProg = `function next(x: u32): u32 {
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

function show_of(x: [f32]): void {
  let h: u8[] = __half_of(x);
  let out: string = "of";
  let i: i32 = 0;
  while (i < h.len() / 2) {
    out = out + " " + hex(h[2 * i] as i32 | h[2 * i + 1] as i32 << 8, 4);
    i = i + 1;
  }
  print(out);
}

// Each half h with the sign s, and the numbers at and beside the middle
// between it and the next half.
function of_line(start: i32, count: i32): void {
  let x: f32[] = [];
  let k: i32 = start;
  while (k < start + count) {
    let sign: i32 = if (k % 2 == 0) { 0 } else { 0 - 2147483647 - 1 };
    let b: i32 = k * 37 % 31744 * 8192 + 939524096;
    x = x.append(f32_from_bits(sign | b));
    x = x.append(f32_from_bits(sign | b + 4095));
    x = x.append(f32_from_bits(sign | b + 4096));
    x = x.append(f32_from_bits(sign | b + 4097));
    x = x.append(f32_from_bits(sign | (850045865 + k * 1048583) % 947912704));
    k = k + 1;
  }
  show_of(x[0:x.len()]);
}

function halves(count: i32, kind: i32, seed: u32): u8[] {
  let x: u32 = seed;
  let out: u8[] = [];
  let i: i32 = 0;
  while (i < count) {
    x = next(x);
    let v: i32 = (x >> 8u32) as i32;
    let h: i32 = v & 33791 | (13 + (v >> 16) % 3) * 1024;
    if (kind == 1) {
      h = v & 33791 | (v >> 16) % 31 * 1024;
    }
    if (kind == 2) {
      h = v & 33791 | (22 + (v >> 16) % 3) * 1024;
    }
    out = out.append((h & 255) as u8);
    out = out.append((h >> 8) as u8);
    i = i + 1;
  }
  return out;
}

function show_rows(tag: string, t: f32[]): void {
  let out: string = tag + " " + t.len().to_string();
  for v in t {
    out = out + " " + (if (v != v) { "nan" } else { hex(f32_bits(v), 8) });
  }
  print(out);
}

function rows_line(rows: i32, outs: i32, n: i32, kind: i32): void {
  let x: u8[] = halves(rows * n, kind, (n * 7 + kind) as u32);
  let w: u8[] = halves(outs * n, kind, (n * 11 + kind) as u32);
  show_rows("rows " + rows.to_string() + " " + outs.to_string() + " " + n.to_string() + " " + kind.to_string(), __half_rows(x, w, rows, outs));
}

function main(): i32 {
  let k: i32 = 0;
  while (k < 40) {
    of_line(k * 25, 25 - k % 3);
    k = k + 1;
  }
  let edges: f32[] = [0.0, 65504.0, 65519.99, 65520.0, 1.0e10, 0.0000000298023224, 0.00000002980232594, 0.0, 0.0, 0.0, 0.0];
  edges = edges.with(7, f32_from_bits(2139095040));
  edges = edges.with(8, f32_from_bits(0 - 8388608));
  edges = edges.with(9, f32_from_bits(2145730560));
  edges = edges.with(10, f32_from_bits(1));
  show_of(edges);
  let none: f32[] = [];
  show_of(none);
  let kind: i32 = 0;
  while (kind < 3) {
    for n in [1, 15, 16, 17, 48, 70] {
      for rows in [1, 4, 6] {
        for outs in [1, 2, 5, 11] {
          rows_line(rows, outs, n, kind);
        }
      }
    }
    kind = kind + 1;
  }
  let big: u8[] = halves(200, 0, 99u32);
  show_rows("view", __half_rows(big[2:98], big[100:292], 2, 4));
  return 0;
}
`

func halfOfWant(b *strings.Builder, x []float32) {
	b.WriteString("of")
	h := interp.HalfOf(x)
	for i := 0; i < len(h); i += 2 {
		fmt.Fprintf(b, " %04x", binary.LittleEndian.Uint16(h[i:]))
	}
	b.WriteString("\n")
}

func halfCase(count, kind int, seed uint32) []byte {
	x := seed
	var out []byte
	for range count {
		x = x*1664525 + 1013904223
		v := int(x >> 8)
		h := v&33791 | (13+(v>>16)%3)*1024
		switch kind {
		case 1:
			h = v&33791 | (v>>16)%31*1024
		case 2:
			h = v&33791 | (22+(v>>16)%3)*1024
		}
		out = binary.LittleEndian.AppendUint16(out, uint16(h))
	}
	return out
}

func halfRowsWant(b *strings.Builder, tag string, t []float32) {
	fmt.Fprintf(b, "%s %d", tag, len(t))
	for _, v := range t {
		if v != v {
			b.WriteString(" nan")
			continue
		}
		fmt.Fprintf(b, " %08x", math.Float32bits(v))
	}
	b.WriteString("\n")
}

func halfKernelWant() string {
	var b strings.Builder
	for k := range 40 {
		var x []float32
		for i := k * 25; i < k*25+25-k%3; i++ {
			sign := uint32(i%2) << 31
			at := uint32(i*37%31744*8192 + 939524096)
			for _, bits := range []uint32{at, at + 4095, at + 4096, at + 4097, uint32((850045865 + i*1048583) % 947912704)} {
				x = append(x, math.Float32frombits(sign|bits))
			}
		}
		halfOfWant(&b, x)
	}
	bits := math.Float32frombits
	halfOfWant(&b, []float32{0, 65504, 65519.99, 65520, 1e10, 0.0000000298023224, 0.00000002980232594,
		bits(0x7f800000), bits(0xff800000), bits(2145730560), bits(1)})
	halfOfWant(&b, nil)
	for kind := range 3 {
		for _, n := range []int{1, 15, 16, 17, 48, 70} {
			for _, rows := range []int{1, 4, 6} {
				for _, outs := range []int{1, 2, 5, 11} {
					x, w := halfCase(rows*n, kind, uint32(n*7+kind)), halfCase(outs*n, kind, uint32(n*11+kind))
					halfRowsWant(&b, fmt.Sprintf("rows %d %d %d %d", rows, outs, n, kind), interp.HalfRows(x, w, rows, outs))
				}
			}
		}
	}
	long := halfCase(200, 0, 99)
	halfRowsWant(&b, "view", interp.HalfRows(long[2:98], long[100:292], 2, 4))
	return b.String()
}

// TestHalfStepModel checks the step of the Go model, which uses an f64 sum,
// against the exact sum in math/big.
func TestHalfStepModel(t *testing.T) {
	exact := func(x, w, a uint16) uint16 {
		f := func(h uint16) *big.Float { return new(big.Float).SetPrec(200).SetFloat64(interp.HalfValue(h)) }
		sum := new(big.Float).SetPrec(200).Mul(f(x), f(w))
		sum.Add(sum, f(a))
		// Precision 11 is that of a normal half. Below 2^-14, the places are
		// multiples of 2^-24.
		m := new(big.Float).SetPrec(11).SetMode(big.ToNearestEven).Set(sum)
		v, _ := m.Float64()
		if tiny, _ := new(big.Float).Abs(sum).Float64(); tiny < 0x1p-14 {
			scaled, _ := new(big.Float).SetMantExp(sum, 24).Float64()
			v = math.Ldexp(math.RoundToEven(scaled), -24)
		}
		return interp.HalfBits(v)
	}
	x := uint32(1)
	next := func() uint16 {
		x = x*1664525 + 1013904223
		return uint16(x>>16&33791 | (x>>8&255)%31<<10)
	}
	for i := range 300000 {
		p, w, a := next(), next(), next()
		if i%3 == 0 {
			// A sum near the middle between two halves.
			w = w&0x83ff | uint16(max(0, min(30, int(a>>10&31)+15-int(p>>10&31)-i%14)))<<10
		}
		got := interp.HalfBits(interp.HalfValue(p)*interp.HalfValue(w) + interp.HalfValue(a))
		if want := exact(p, w, a); got&0x7fff != want&0x7fff || got != want && want&0x7fff != 0 {
			t.Fatalf("%04x * %04x + %04x: the model gives %04x, want %04x", p, w, a, got, want)
		}
	}
}

func halfRun(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	kernelRun(t, cmd, halfKernelWant())
}

// kernelRun runs a kernel program and compares each line that it prints with
// the lines of the Go model.
func kernelRun(t *testing.T, cmd *exec.Cmd, want string) {
	t.Helper()
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	_ = cmd.Run()
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() || cmd.ProcessState.ExitCode() != 0 {
		t.Fatalf("did not exit with 0\n%s", errb.String())
	}
	gl, wl := strings.Split(out.String(), "\n"), strings.Split(want, "\n")
	for i := range wl {
		if i >= len(gl) || gl[i] != wl[i] {
			g := "(missing)"
			if i < len(gl) {
				g = gl[i]
			}
			t.Fatalf("line %d: got %q, want %q", i+1, g, wl[i])
		}
	}
	if len(gl) != len(wl) {
		t.Fatalf("output has %d lines, want %d", len(gl), len(wl))
	}
}

func halfSource(t *testing.T, prog string) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "half.fern")
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	return src
}

func TestSelfHostHalfKernelX86_64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, halfKernelProg)
	t.Run("in-process", func(t *testing.T) {
		bin := filepath.Join(t.TempDir(), "prog")
		if out, err := cli.compileCmd("x86-64-linux", bin, src).CombinedOutput(); err != nil {
			t.Fatalf("compile: %v\n%s", err, out)
		}
		halfRun(t, runX86_64Bin(cli.runner, bin))
	})
	t.Run("gas", func(t *testing.T) {
		halfRun(t, runX86_64Bin(cli.runner, cli.x86Binary(t, src)))
	})
}

func TestSelfHostHalfKernelArm64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, halfKernelProg)
	t.Run("in-process", func(t *testing.T) {
		qemu := e2eharness.Arm64Runner(t)
		halfRun(t, e2eharness.RunArm64Bin(qemu, cli.arm64Binary(t, src)))
	})
	t.Run("gas", func(t *testing.T) {
		armgcc, qemu := arm64Tooling(t)
		asm, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
		if err != nil {
			t.Fatal(err)
		}
		halfRun(t, runArm64Bin(qemu, buildBinArm64(t, armgcc, t.TempDir(), "prog", string(asm))))
	})
}

func TestSelfHostHalfKernelWasm(t *testing.T) {
	cli := buildSelfHostCLI(t)
	halfRun(t, exec.Command(e2eharness.Wasmtime(t), "run", cli.wasmComponent(t, halfSource(t, halfKernelProg), "FERN_STRICT_IR=1")))
}

func TestSelfHostInterpHalfKernel(t *testing.T) {
	t.Run("go", func(t *testing.T) {
		got, exit := e2eharness.InterpVerdict(t, buildLangBinForInterp(t), halfSource(t, halfKernelProg))
		if exit != 0 {
			t.Fatalf("exited %d\n%s", exit, got)
		}
		if want := halfKernelWant(); string(got) != want {
			t.Fatalf("Go interpreter output differs from the model:\n%s\nwant:\n%s", got, want)
		}
	})
	t.Run("self-host", func(t *testing.T) {
		dir := t.TempDir()
		copySelfHostDriver(t, dir, "drivers/interp_run.fern")
		gcc, runner := x86_64Tooling(t)
		cmd := runX86_64Bin(runner, buildSelfHostBin(t, gcc, dir, "drivers/interp_run.fern", "interp_run"))
		cmd.Stdin = strings.NewReader(halfKernelProg)
		halfRun(t, cmd)
	})
}

// TestSelfHostHalfKernelCensus runs the kernel program under the leak census
// on each target. The arrays that the kernels make are freed.
func TestSelfHostHalfKernelCensus(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := halfSource(t, halfKernelProg)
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

// halfKernelMisuses each stop the program before the kernel reads past a
// matrix: no rows, no outputs, no numbers, a count of bytes that rows of
// halves do not fill, and a w with rows of another length.
var halfKernelMisuses = []string{
	"__half_rows(v[0:8], v[0:8], 0, 1)",
	"__half_rows(v[0:8], v[0:8], 1, 0)",
	"__half_rows(v[0:8], v[0:8], 0 - 1, 1)",
	"__half_rows(v[0:8], v[0:8], 1, 0 - 1)",
	"__half_rows(v[0:0], v[0:0], 1, 1)",
	"__half_rows(v[0:7], v[0:7], 1, 1)",
	"__half_rows(v[0:8], v[0:8], 3, 1)",
	"__half_rows(v[0:8], v[0:6], 1, 1)",
	"__half_rows(v[0:8], v[0:8], 1, 2)",
}

func halfKernelMisuseProg(call string) string {
	return `function main(): i32 {
  let v: u8[] = [1, 2, 3, 4, 5, 6, 7, 8];
  let out: f32[] = ` + call + `;
  print("survived");
  return out.len() - out.len();
}
`
}

func TestSelfHostHalfKernelMisuse(t *testing.T) {
	cli := buildSelfHostCLI(t)
	valid := halfKernelMisuseProg("__half_rows(v[0:8], v[0:8], 2, 2)")
	stops := func(t *testing.T, run func(src string) *exec.Cmd) {
		t.Helper()
		if out, err := run(halfSource(t, valid)).CombinedOutput(); err != nil || !strings.Contains(string(out), "survived") {
			t.Fatalf("the correct call failed: %v\n%s", err, out)
		}
		for _, call := range halfKernelMisuses {
			out, _ := run(halfSource(t, halfKernelMisuseProg(call))).CombinedOutput()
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
		for _, call := range halfKernelMisuses {
			prog := halfKernelMisuseProg(call)
			if got := interpExitStdin(t, oracle, prog, ""); got == 0 {
				t.Errorf("Go interpreter: %s returned instead of stopping the program", call)
			}
			if got := runDriverExit(t, runner, driver, []byte(prog)); got == 0 {
				t.Errorf("self-host interpreter: %s returned instead of stopping the program", call)
			}
		}
	})
}
