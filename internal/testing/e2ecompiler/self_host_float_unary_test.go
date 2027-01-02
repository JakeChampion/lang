package e2ecompiler

import (
	"fmt"
	"math"
	"math/bits"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// unaryOp is an operation with one operand of 32 bits. value is its bits in
// Fern, for the operand `x` or the bits `b`. want gives the same bits with
// integer arithmetic only.
type unaryOp struct {
	name, value string
	want        func(uint32) uint64
	lanes       bool
}

const (
	nan32 = 0x7fc00000
	nan64 = 0x7ff8000000000000
	sign  = 1 << 31
	inf32 = 0x7f800000
)

func isNaN32(b uint32) bool { return b&^sign > inf32 }

// split32 gives the number m*2^e that the bits of a finite f32 hold.
func split32(b uint32) (m uint64, e int) {
	m, e = uint64(b&0x7fffff), int(b>>23&0xff)
	if e == 0 {
		return m, -149
	}
	return m | 1<<23, e - 150
}

// roundBits gives m*2^e rounded to the nearest number with p bits, half to
// even, as the bits of a format whose lowest exponent is low. Bits of m that
// do not fit are in sticky.
func roundBits(m uint64, e int, sticky bool, p, low, infinite int) uint64 {
	if m == 0 {
		return 0
	}
	cut := max(bits.Len64(m)-p, low-e)
	if cut > 64 {
		return 0
	}
	if cut > 0 {
		rest, half := m&(uint64(1)<<cut-1), uint64(1)<<(cut-1)
		m >>= cut
		if rest > half || rest == half && (sticky || m&1 == 1) {
			m++
		}
	} else {
		m <<= -cut
	}
	e += cut
	// A carry out of m is the next exponent, and the bits add up to it.
	out := uint64(e-low)<<(p-1) + m
	return min(out, uint64(infinite)<<(p-1))
}

func sqrtWant(b uint32) uint64 {
	switch {
	case b&^sign == 0 || b == inf32:
		return uint64(b)
	case b > inf32:
		return nan32
	}
	m, e := split32(b)
	// m has 61 or 62 bits and e is even, so the root has all the bits of an f32.
	shift := 62 - bits.Len64(m)
	shift -= (e - shift) & 1
	m <<= shift
	e -= shift
	r := uint64(1) << ((bits.Len64(m) + 1) / 2)
	for {
		n := (r + m/r) / 2
		if n >= r {
			break
		}
		r = n
	}
	return roundBits(r, e/2, r*r != m, 24, -149, 255)
}

// wholeWant gives the whole number that up selects from the two beside x. up
// has the number of halves in the part of x after the point, where 1 is less
// than a half, 2 is a half and 3 is more.
func wholeWant(up func(negative bool, halves int) bool) func(uint32) uint64 {
	return func(b uint32) uint64 {
		if isNaN32(b) {
			return nan32
		}
		m, e := split32(b)
		if b&^sign == inf32 || e >= 0 || m == 0 {
			return uint64(b)
		}
		whole, halves := uint64(0), 1
		if e >= -24 {
			rest, half := m&(1<<-e-1), uint64(1)<<(-e-1)
			whole = m >> -e
			switch {
			case rest == 0:
				return uint64(b)
			case rest == half:
				halves = 2
			case rest > half:
				halves = 3
			}
		}
		if up(b >= sign, halves) {
			whole++
		}
		return uint64(b&sign) | roundBits(whole, 0, false, 24, -149, 255)
	}
}

func f64Want(b uint32) uint64 {
	s := uint64(b&sign) << 32
	switch {
	case isNaN32(b):
		return nan64
	case b&^sign == inf32:
		return s | 0x7ff0000000000000
	}
	m, e := split32(b)
	return s | roundBits(m, e, false, 53, -1074, 2047)
}

// intWant gives the whole number toward zero of an f32, held to the limits of
// the type. NaN gives 0.
func intWant(width int, signed bool) func(uint32) uint64 {
	return func(b uint32) uint64 {
		mask := uint64(math.MaxUint64) >> (64 - width)
		high, low := mask, uint64(0)
		if signed {
			high, low = mask>>1, mask>>1+1
		}
		if isNaN32(b) {
			return 0
		}
		m, e := split32(b)
		n, over := m, b&^sign == inf32
		if !over && e > 0 {
			over = bits.Len64(m)+e > 64
			n = m << e
		} else if e < 0 {
			n = m >> min(-e, 63)
		}
		if b >= sign {
			if over || n > low {
				return low
			}
			return -n & mask
		}
		if over || n > high {
			return high
		}
		return n
	}
}

func fromIntWant(signed bool) func(uint32) uint64 {
	return func(b uint32) uint64 {
		if signed && b >= sign {
			return sign | roundBits(uint64(-b), 0, false, 24, -149, 255)
		}
		return roundBits(uint64(b), 0, false, 24, -149, 255)
	}
}

func fromHalfWant(b uint32) uint64 {
	s, m, e := uint64(b&0x8000)<<16, uint64(b&0x3ff), int(b>>10&31)
	switch {
	case e == 31 && m != 0:
		return nan32
	case e == 31:
		return s | inf32
	case e == 0:
		return s | roundBits(m, -24, false, 24, -149, 255)
	}
	return s | roundBits(m|1<<10, e-25, false, 24, -149, 255)
}

func halfWant(b uint32) uint64 {
	s := uint64(b & sign >> 16)
	switch {
	case isNaN32(b):
		return 0x7e00
	case b&^sign == inf32:
		return s | 0x7c00
	}
	m, e := split32(b)
	return s | roundBits(m, e, false, 11, -24, 31)
}

func clearSign(b uint32) uint64 {
	if isNaN32(b) {
		return nan32
	}
	return uint64(b &^ sign)
}

func flipSign(b uint32) uint64 {
	if isNaN32(b) {
		return nan32
	}
	return uint64(b ^ sign)
}

var (
	floorWant = wholeWant(func(negative bool, _ int) bool { return negative })
	roundWant = wholeWant(func(_ bool, halves int) bool { return halves >= 2 })
)

var unaryOps = []unaryOp{
	{"sqrt", "bits(x.sqrt())", sqrtWant, false},
	{"abs", "bits(x.abs())", clearSign, false},
	{"neg", "bits(-x)", flipSign, false},
	{"floor", "bits(x.floor())", floorWant, false},
	{"ceil", "bits(x.ceil())", wholeWant(func(negative bool, _ int) bool { return !negative }), false},
	{"trunc", "bits(x.trunc())", wholeWant(func(bool, int) bool { return false }), false},
	{"round", "bits(x.round())", roundWant, false},
	{"to_f64", "bits64(x as f64)", f64Want, false},
	{"to_i32", "x as i32 as u32 as u64", intWant(32, true), false},
	{"to_u32", "x as u32 as u64", intWant(32, false), false},
	{"to_i64", "x as i64 as u64", intWant(64, true), false},
	{"to_u64", "x as u64", intWant(64, false), false},
	{"from_i32", "bits(b as i32 as f32)", fromIntWant(true), false},
	{"from_u32", "bits(b as f32)", fromIntWant(false), false},
	{"from_f16", "bits(tensor.half_value((b & 65535u32) as i32))", func(b uint32) uint64 { return fromHalfWant(b & 0xffff) }, false},
	{"lanes_sqrt", "x.sqrt()", sqrtWant, true},
	{"lanes_abs", "x.abs()", clearSign, true},
	{"lanes_neg", "-x", flipSign, true},
	{"lanes_floor", "x.floor()", floorWant, true},
	{"lanes_round", "x.round()", roundWant, true},
	{"to_f16", "", halfWant, false},
}

const unaryProgram = `import "std/f32";
import "std/i32";
import "std/process";
import "std/result";
import "std/simd";
import "std/ai/tensor";
import "std/string";

// The bits of a result, with the same bits for each NaN.
function bits(x: f32): u64 {
  if x != x { 2143289344u64 } else { f32_bits(x) as u32 as u64 }
}

function bits64(x: f64): u64 {
  if x != x { 9221120237041090560u64 } else { f64_bits(x) as u64 }
}

LOOPS
@noinline
function hash_to_f16(first: u32, step: u32, count: i32): u64 {
  let h = 0u64;
  let b = first;
  let left = count;
  while left > 0 {
    let n = left.min(4096);
    let x: f32[] = [];
    for _ in 0..n {
      x = x.append(f32_from_bits(b as i32));
      b = b + step;
    }
    let halves = __half_of(x[0:n]);
    for i in 0..n {
      let v = halves[2 * i] as u64 | halves[2 * i + 1] as u64 << 8u64;
      h = h * 1099511628211u64 + (if (v & 32767u64) > 31744u64 { 32256u64 } else { v });
    }
    left = left - n;
  }
  h
}

// The arguments are an operation, the bits of the first input, the step
// between two inputs, the number of inputs in a block and the number of
// blocks. The program prints one hash of the results for each block.
function main(): i32 {
  let args = process.arguments();
  let number = (i: i32): u32 => args[i].parse[u32]().unwrap_or(0u32);
  let first = number(2);
  let (step, count) = (number(3), number(4) as i32);
  for _ in 0..number(5) as i32 {
    let h = match args[1] {
ARMS
      _ => 0u64,
    };
    print(h.to_string());
    first = first + step * count as u32;
  }
  0
}
`

const unaryLoop = `@noinline
function hash_NAME(first: u32, step: u32, count: i32): u64 {
  let h = 0u64;
  let b = first;
  for _ in 0..count {
    let x = f32_from_bits(b as i32);
    h = h * 1099511628211u64 + (VALUE);
    b = b + step;
  }
  h
}

`

const unaryLanesLoop = `@noinline
function hash_NAME(first: u32, step: u32, count: i32): u64 {
  let h = 0u64;
  let b = first;
  for _ in 0..count / 4 {
    let x = simd.from_bits_f32x4(__u32x4_of(b, b + step, b + 2u32 * step, b + 3u32 * step));
    let r = VALUE;
    h = h * 1099511628211u64 + bits(__f32x4_lane(r, 0));
    h = h * 1099511628211u64 + bits(__f32x4_lane(r, 1));
    h = h * 1099511628211u64 + bits(__f32x4_lane(r, 2));
    h = h * 1099511628211u64 + bits(__f32x4_lane(r, 3));
    b = b + 4u32 * step;
  }
  h
}

`

func writeUnaryProgram(t *testing.T) string {
	t.Helper()
	var loops, arms strings.Builder
	for _, op := range unaryOps {
		loop := unaryLoop
		if op.lanes {
			loop = unaryLanesLoop
		}
		if op.value != "" {
			loops.WriteString(strings.NewReplacer("NAME", op.name, "VALUE", op.value).Replace(loop))
		}
		fmt.Fprintf(&arms, "      %q => hash_%s(first, step, count),\n", op.name, op.name)
	}
	src := strings.NewReplacer("LOOPS\n", loops.String(), "ARMS\n", arms.String()).Replace(unaryProgram)
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// unaryRange is a sequence of inputs, in blocks that have one hash each.
type unaryRange struct {
	first, step   uint32
	count, blocks int
}

func (op unaryOp) hash(r unaryRange, block int) uint64 {
	h, b := uint64(0), r.first+r.step*uint32(block*r.count)
	for range r.count {
		h = h*1099511628211 + op.want(b)
		b += r.step
	}
	return h
}

// onEachCPU calls do for 0 to n-1.
func onEachCPU(n int, do func(int)) {
	next := make(chan int)
	var workers sync.WaitGroup
	for range runtime.NumCPU() {
		workers.Go(func() {
			for i := range next {
				do(i)
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	workers.Wait()
}

func (op unaryOp) hashes(r unaryRange) []uint64 {
	out := make([]uint64, r.blocks)
	onEachCPU(r.blocks, func(block int) { out[block] = op.hash(r, block) })
	return out
}

// unaryFault compares the hashes of a program with want. For a block that is
// different, it finds a group of four inputs with a wrong result.
func unaryFault(t *testing.T, op unaryOp, r unaryRange, want []uint64, run func(args ...string) *exec.Cmd) string {
	t.Helper()
	ask := func(r unaryRange) []string {
		runs := min(r.blocks, 16)
		size := r.blocks / runs
		lines, faults := make([][]string, runs), make([]string, runs)
		onEachCPU(runs, func(i int) {
			first := r.first + r.step*uint32(i*size*r.count)
			out, err := run(op.name, fmt.Sprint(first), fmt.Sprint(r.step), fmt.Sprint(r.count), fmt.Sprint(size)).CombinedOutput()
			lines[i] = strings.Fields(string(out))
			if err != nil || len(lines[i]) != size {
				faults[i] = fmt.Sprintf("%v\n%s", err, out)
			}
		})
		if fault := strings.Join(faults, ""); fault != "" {
			t.Fatal(fault)
		}
		return slices.Concat(lines...)
	}
	for block, got := range ask(r) {
		if got == fmt.Sprint(want[block]) {
			continue
		}
		part := unaryRange{r.first + r.step*uint32(block*r.count), r.step, r.count, 1}
		for part.count > 4 {
			part.count /= 2
			if ask(part)[0] == fmt.Sprint(op.hash(part, 0)) {
				part.first += part.step * uint32(part.count)
			}
		}
		return fmt.Sprintf("a wrong result for one of the 4 inputs from %#08x with step %d", part.first, part.step)
	}
	return ""
}

// TestSelfHostFloatUnary compares each f32 operation with one operand, for
// inputs of 32 bits. FERN_FLOAT_ALL=1 tests all 2^32 inputs.
func TestSelfHostFloatUnary(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := writeUnaryProgram(t)
	// The smallest subnormal numbers, and inputs over the whole range.
	ranges := []unaryRange{{step: 1, count: 1 << 12, blocks: 1}, {step: 65521, count: 1 << 12, blocks: 16}}
	if os.Getenv("FERN_FLOAT_ALL") == "1" {
		ranges = []unaryRange{{step: 1, count: 1 << 24, blocks: 1 << 8}}
	}
	want := map[string][][]uint64{}
	check := func(t *testing.T, run func(args ...string) *exec.Cmd) {
		for _, op := range unaryOps {
			if want[op.name] == nil {
				for _, r := range ranges {
					want[op.name] = append(want[op.name], op.hashes(r))
				}
			}
			t.Run(op.name, func(t *testing.T) {
				for i, r := range ranges {
					if fault := unaryFault(t, op, r, want[op.name][i], run); fault != "" {
						t.Error(fault)
					}
				}
			})
		}
	}
	t.Run("x86-64-linux", func(t *testing.T) {
		bin := cli.x86Binary(t, src)
		check(t, func(args ...string) *exec.Cmd { return runX86_64Bin(cli.runner, bin, args...) })
	})
	t.Run("arm64-linux", func(t *testing.T) {
		qemu, bin := e2eharness.Arm64Runner(t), cli.arm64Binary(t, src)
		check(t, func(args ...string) *exec.Cmd { return e2eharness.RunArm64Bin(qemu, bin, args...) })
	})
	t.Run("wasm32-wasi", func(t *testing.T) {
		wasmtime, bin := e2eharness.Wasmtime(t), cli.wasmComponent(t, src)
		check(t, func(args ...string) *exec.Cmd {
			return exec.Command(wasmtime, append([]string{"run", bin}, args...)...)
		})
	})
}

func TestSelfHostFloatUnaryFindsFault(t *testing.T) {
	cli := buildSelfHostCLI(t)
	bin := cli.x86Binary(t, writeUnaryProgram(t))
	op, r := unaryOps[0], unaryRange{first: 0x3f800000, step: 3, count: 1 << 12, blocks: 2}
	wrong := r.first + r.step*(1<<12+1001)
	exact := op.want
	op.want = func(b uint32) uint64 {
		if b == wrong {
			return exact(b) + 1
		}
		return exact(b)
	}
	got := unaryFault(t, op, r, op.hashes(r), func(args ...string) *exec.Cmd { return runX86_64Bin(cli.runner, bin, args...) })
	if want := fmt.Sprintf("a wrong result for one of the 4 inputs from %#08x with step 3", wrong-3); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
