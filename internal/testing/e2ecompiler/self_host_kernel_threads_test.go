package e2ecompiler

import (
	"bytes"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/oracle/interp"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// kernelThreadsProg gives __block_rows products that are large enough for
// the helper threads of the kernels. It prints the count of the results and
// one number that changes with each bit of them. The line "threads" has the
// threads of the process after the first product. A worker process gives
// the same product and the count of its own threads. The product "edge" has
// a last part that is not full, and the product "small" has too few outputs
// for the helpers. The product "nibble" goes through __nibble_rows, and the
// product "brain" goes through __bf16_rows with the same shape as "half". The two
// "half" products go through __half_rows. The first
// has rows in a group of 4 and after it, and numbers after the last full
// run. The second has one row. The lines "dots" and "sums" go through the
// kernels of the attention, where a part of the work is one head: 6 heads,
// and 3 heads, which are fewer than the threads.
const kernelThreadsProg = `import "std/filesystem";
import "std/worker";

function next(x: u32): u32 {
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

function halves(count: i32, seed: u32): u8[] {
  let x: u32 = seed;
  let out: u8[] = [];
  let i: i32 = 0;
  while (i < count) {
    x = next(x);
    let v: i32 = (x >> 8u32) as i32;
    let h: i32 = v & 33791 | (13 + (v >> 16) % 3) * 1024;
    out = out.append((h & 255) as u8);
    out = out.append((h >> 8) as u8);
    i = i + 1;
  }
  return out;
}

function floats(count: i32, seed: u32): f32[] {
  let x: u32 = seed;
  let out: f32[] = __alloc_f32(count);
  let i: i32 = 0;
  while (i < count) {
    x = next(x);
    out = out.with(i, ((x >> 8u32 & 65535u32) as i32) as f32 / 4096.0f32 - 8.0f32);
    i = i + 1;
  }
  return out;
}

// The count of the numbers of t, and one number that changes with each bit of them.
function mixed(t: f32[]): string {
  let h: i32 = 17;
  for v in t {
    h = (h ^ f32_bits(v)) * 16777619;
  }
  return t.len().to_string() + " " + hex(h, 8);
}

// Blocks of 18 bytes: a scale and the 32 values of 4 bits.
function nibbles(count: i32, seed: u32): u8[] {
  let x: u32 = seed;
  let out: u8[] = [];
  for i in 0..count {
    x = next(x);
    let v: i32 = (x >> 8u32) as i32;
    let h: i32 = v & 1023 | (13 + (v >> 16) % 3) * 1024;
    out = out.append((h & 255) as u8).append((h >> 8) as u8);
    for k in 0..16 {
      x = next(x);
      out = out.append((x >> 16u32 & 255u32) as u8);
    }
  }
  return out;
}

function threads(): string {
  for line in filesystem.read("/proc/self/status").unwrap_or("").split("\n") {
    if (line.starts_with("Threads:")) {
      return line.drop(8).trim();
    }
  }
  return "?";
}

function main(): i32 {
  let x: u8[] = blocks(2 * 240, 0, 5u32);
  let w: u8[] = blocks(300 * 240, 0, 9u32);
  print("big " + mixed(__block_rows(x, w, 2, 300)));
  print("threads " + threads());
  let child = worker.spawn((): string => mixed(__block_rows(x, w, 2, 300)) + " " + threads());
  print("child " + child.join());
  print("again " + mixed(__block_rows(x, w, 2, 300)));
  print("edge " + mixed(__block_rows(x, blocks(77 * 240, 1, 3u32), 2, 77)));
  print("small " + mixed(__block_rows(x, w[0:63 * 8160], 2, 63)));
  print("nibble " + mixed(__nibble_rows(x, nibbles(301 * 160, 23u32), 3, 301)));
  print("half " + mixed(__half_rows(halves(6 * 150, 5u32), halves(301 * 150, 9u32), 6, 301)));
  print("half one " + mixed(__half_rows(halves(512, 7u32), halves(300 * 512, 11u32), 1, 300)));
  print("brain " + mixed(__bf16_rows(floats(6 * 150, 25u32), halves(301 * 150, 9u32), 6, 301)));
  let cache: f32[] = floats(3 * 210 * 70, 13u32);
  print("dots " + mixed(__attend_dots(floats(6 * 70, 15u32), cache, 6, 210, 205)));
  print("sums " + mixed(__attend_sums(floats(6 * 205, 17u32), cache, 6, 210, 70)));
  print("dots few " + mixed(__attend_dots(floats(3 * 70, 19u32), cache, 3, 210, 210)));
  print("sums few " + mixed(__attend_sums(floats(3 * 210, 21u32), cache, 3, 210, 70)));
  return 0;
}
`

func kernelMixed(t []float32) string {
	h := int32(17)
	for _, v := range t {
		h = (h ^ int32(math.Float32bits(v))) * 16777619
	}
	return fmt.Sprintf("%d %08x", len(t), uint32(h))
}

// kernelThreadsWant gives the lines of kernelThreadsProg for a process with
// `threads` threads.
func kernelThreadsWant(threads int) string {
	x, w := blockCase(2*240, 0, 5), blockCase(300*240, 0, 9)
	big := kernelMixed(interp.BlockRows(x, w, 2, 300))
	edge := kernelMixed(interp.BlockRows(x, blockCase(77*240, 1, 3), 2, 77))
	small := kernelMixed(interp.BlockRows(x, w[:63*8160], 2, 63))
	nibble := kernelMixed(interp.NibbleRows(x, nibbleCase(301*160, 0, 23), 3, 301))
	half := kernelMixed(interp.HalfRows(halfCase(6*150, 0, 5), halfCase(301*150, 0, 9), 6, 301))
	one := kernelMixed(interp.HalfRows(halfCase(512, 0, 7), halfCase(300*512, 0, 11), 1, 300))
	brain := kernelMixed(interp.Bf16Rows(attendCase(6*150, 25), halfCase(301*150, 0, 9), 6, 301))
	cache := attendCase(3*210*70, 13)
	dots := kernelMixed(interp.AttendDots(attendCase(6*70, 15), cache, 6, 210, 205))
	sums := kernelMixed(interp.AttendSums(attendCase(6*205, 17), cache, 6, 210, 70))
	dotsFew := kernelMixed(interp.AttendDots(attendCase(3*70, 19), cache, 3, 210, 210))
	sumsFew := kernelMixed(interp.AttendSums(attendCase(3*210, 21), cache, 3, 210, 70))
	return fmt.Sprintf("big %s\nthreads %d\nchild %s %d\nagain %s\nedge %s\nsmall %s\nnibble %s\nhalf %s\nhalf one %s\nbrain %s\ndots %s\nsums %s\ndots few %s\nsums few %s\n",
		big, threads, big, threads, big, edge, small, nibble, half, one, brain, dots, sums, dotsFew, sumsFew)
}

// kernelNoCounts removes each count of threads from the lines.
func kernelNoCounts(lines string) string {
	var b strings.Builder
	for _, line := range strings.SplitAfter(lines, "\n") {
		switch {
		case strings.HasPrefix(line, "threads "):
		case strings.HasPrefix(line, "child "):
			b.WriteString(line[:strings.LastIndexByte(line, ' ')] + "\n")
		default:
			b.WriteString(line)
		}
	}
	return b.String()
}

func kernelThreadsLines(t *testing.T, cmd *exec.Cmd) string {
	t.Helper()
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\n%s", err, errb.String())
	}
	return out.String()
}

// TestSelfHostKernelThreadsX86_64 checks the helper threads of the matrix
// kernels and of the kernels of the attention on Linux. A process has one thread for each processor that it can
// use, to the limit of 4. A process with one processor starts no helper.
// Each count of threads gives the bits of the Go model, in the process and
// in a process that a fork made.
func TestSelfHostKernelThreadsX86_64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	bin := filepath.Join(t.TempDir(), "prog")
	if out, err := cli.compileCmd("x86-64-linux", bin, halfSource(t, kernelThreadsProg)).CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	if runtime.GOARCH != "amd64" {
		// An emulator has threads of its own, so the counts are not known.
		if got, want := kernelNoCounts(kernelThreadsLines(t, runX86_64Bin(cli.runner, bin))), kernelNoCounts(kernelThreadsWant(0)); got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
		return
	}
	taskset, err := exec.LookPath("taskset")
	if err != nil {
		t.Fatalf("the test needs taskset of util-linux: %v", err)
	}
	for _, cores := range []int{1, 2, 4} {
		if cores > runtime.NumCPU() {
			continue
		}
		t.Run(fmt.Sprintf("%d", cores), func(t *testing.T) {
			// 50 runs find an order of the threads that one run does not.
			for range 50 {
				cmd := exec.Command(taskset, "-c", fmt.Sprintf("0-%d", cores-1), bin)
				if got, want := kernelThreadsLines(t, cmd), kernelThreadsWant(cores); got != want {
					t.Fatalf("got:\n%s\nwant:\n%s", got, want)
				}
			}
		})
	}
}

// The arm64 kernel has the same helper threads. The emulator has threads of
// its own, so the test compares the products only.
func TestSelfHostKernelThreadsArm64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	qemu := e2eharness.Arm64Runner(t)
	bin := cli.arm64Binary(t, halfSource(t, kernelThreadsProg))
	want := kernelNoCounts(kernelThreadsWant(0))
	for range 10 {
		if got := kernelNoCounts(kernelThreadsLines(t, e2eharness.RunArm64Bin(qemu, bin))); got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
	}
}
