package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The arguments are the length of the array, the index, and r or w.
const laneLoadBoundsProg = `import "std/process";
import "std/simd";

@noinline function read(bytes: u8[], at: i32): i32 {
  return __u8x16_lane(simd.load_u8x16(bytes, at), 0) as i32;
}

@noinline function stamp(own bytes: u8[], at: i32): u8[] {
  return simd.with_u8x16(bytes, at, simd.splat_u8x16(9 as u8));
}

function number(text: string): i32 {
  let n = 0i64;
  let from = if (text.len() > 0 && text[0] == b'-') { 1 } else { 0 };
  for k in from..text.len() {
    n = n * 10i64 + (text[k] - b'0') as i64;
  }
  return (if (from == 1) { 0i64 - n } else { n }) as i32;
}

function main(): i32 {
  let argv = process.arguments();
  let n = number(argv[1]);
  let at = number(argv[2]);
  let bytes = __alloc_u8(n);
  for k in 0..n {
    bytes = bytes.with(k, (k + 1) as u8);
  }
  if (argv[3] == "w") {
    bytes = stamp(bytes, at);
    return bytes[at] as i32 + bytes[at + 15] as i32;
  }
  return read(bytes, at);
}
`

// The check of a lane load and of a lane store reads the length one time.
// One subtract finds an index above the length, a negative index included,
// and one compare finds an index with less than 16 bytes after it.
func TestSelfHostByteLaneBoundsCheck(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneLoadBoundsProg), 0o644); err != nil {
		t.Fatal(err)
	}
	shapes := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`movq \(%\w+\), %rdx\n\s+subq %\w+, %rdx\n\s+jb \S+\n\s+cmpq \$16, %rdx\n\s+jb \S+\n\s+movupd`),
		"arm64-linux":  regexp.MustCompile(`ldr x6, \[x\d+\]\n\s+subs x16, x6, x\d+\n\s+b\.hs 1f\n\s+b \S+\n1:\n\s+cmp x16, #16\n\s+b\.hs 1f\n`),
	}
	for target, shape := range shapes {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"read", "stamp"} {
			if body := tailCallBody(t, string(asm), name); len(shape.FindAllString(body, -1)) != 1 {
				t.Errorf("%s: %s does not have the one check:\n%s", target, name, body)
			}
		}
		for _, tc := range []struct {
			length, index int
			mode          string
			want          int
		}{
			{32, 0, "r", 1}, {32, 16, "r", 17}, {16, 0, "r", 1}, {32, 16, "w", 18}, {16, 0, "w", 18},
			{32, 17, "r", 134}, {32, 32, "r", 134}, {32, -1, "r", 134}, {32, -16, "r", 134}, {32, -2147483648, "r", 134},
			{15, 0, "r", 134}, {0, 0, "r", 134}, {32, 17, "w", 134}, {32, -1, "w", 134}, {8, 0, "w", 134},
		} {
			args := []string{fmt.Sprint(tc.length), fmt.Sprint(tc.index), tc.mode}
			if stderr, code := cli.exitOfFileArgs(t, src, target, nil, args); code != tc.want {
				t.Errorf("%s: %v: exit %d, want %d\n%s", target, args, code, tc.want, stderr)
			}
		}
	}
}

// Each function tests the length and then moves 16 bytes at constant places.
// The guard of proven covers the last place. The guard of short is one
// byte too small for it.
const laneGuardProg = `import "std/process";
import "std/simd";

@noinline function proven(own work: u8[]): u8[] {
  if (work.len() < 80) {
    return work;
  }
  let first = simd.load_u8x16(work, 0);
  for k in 0..40 {
    work = work.with(k, 1u8);
  }
  work = simd.with_u8x16(work, 64, first);
  let last = simd.load_u8x16(work, 64);
  return simd.with_u8x16(work, 16, last);
}

@noinline function short(own work: u8[]): u8[] {
  if (work.len() < 79) {
    return work;
  }
  return simd.with_u8x16(work, 64, simd.splat_u8x16(7u8));
}

function bytes(n: i32): u8[] {
  let out = __alloc_u8(n);
  for k in 0..n {
    out = out.with(k, k as u8);
  }
  return out;
}

function main(): i32 {
  let n = process.arguments().len() + 77;
  let a = proven(bytes(n + 1));
  if (n + 1 == 80 && (a[16] != 0u8 || a[31] != 15u8 || a[64] != 0u8 || a[79] != 15u8 || a[39] != 1u8)) {
    return 1;
  }
  let b = short(bytes(n));
  return b[b.len() - 1] as i32;
}
`

// A length test proves a lane load and a lane store at a constant place, also
// after writes to the array. A test that is one byte too small proves nothing.
func TestSelfHostByteLaneLengthGuard(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneGuardProg), 0o644); err != nil {
		t.Fatal(err)
	}
	checks := map[string]string{"x86-64-linux": "cmpq $16, %rdx", "arm64-linux": "cmp x16, #16"}
	for target, check := range checks {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]int{"proven": 0, "short": 1} {
			body := tailCallBody(t, string(asm), name)
			if got := strings.Count(body, check); got != want {
				t.Errorf("%s: %s has %d checks, want %d:\n%s", target, name, got, want, body)
			}
		}
		// The arrays have 79 and 78 bytes, then 80 and 79.
		for args, want := range map[int]int{1: 77, 2: 134} {
			if stderr, code := cli.exitOfFileArgs(t, src, target, nil, make([]string, args-1)); code != want {
				t.Errorf("%s: %d arguments: exit %d, want %d\n%s", target, args, code, want, stderr)
			}
		}
	}
}

// guarded and chained test the index once, and then each access is in the
// array. below has a guard that is one element too large, and above has a
// guard of one element, not of the two of a lane value.
const floatLaneGuardProg = `
import "std/process";

@noinline function guarded(x: f64[], y: f32[], at: i32): f64 {
  if (at < 0 || at > x.len() - 4 || at > y.len() - 4) {
    return 0.0;
  }
  let two = __f64x2_load(x, at) + __f64x2_load(x, at + 2);
  return __f64x2_lane(two, 1) + (__f32x4_lane(__f32x4_load(y, at), 3) as f64);
}

@noinline function chained(own x: u8[], at: i32): u8[] {
  let ones = __u8x16_splat(1u8);
  while (at >= 0 && at <= x.len() - 32) {
    x = __u8x16_with(__u8x16_with(x, at, ones), at + 16, ones);
    at += 32;
  }
  return x;
}

@noinline function above(x: f64[], at: i32): f64 {
  if (at < 0 || at >= x.len()) {
    return 0.0;
  }
  return __f64x2_lane(__f64x2_load(x, at), 1);
}

@noinline function below(own x: f32[], at: i32): f32[] {
  if (at < 0 || at > x.len() - 3) {
    return x;
  }
  return __f32x4_with(x, at, __f32x4_splat(2.0f32));
}

@noinline function singles(n: i32): f32[] {
  let out: f32[] = [];
  for i in 0..n {
    out = out.append((i + 1) as f32);
  }
  return out;
}

function main(): i32 {
  let n = process.arguments().len();
  let x: f64[] = [1.0, 2.0, 3.0, 4.0, 5.0];
  let y = singles(5);
  if (guarded(x, y, 1) != 13.0 || guarded(x, y, 2) != 0.0 || guarded(x, y, -1) != 0.0) {
    return 1;
  }
  let sum = 0;
  for b in chained(__alloc_u8(100), 1) {
    sum += b as i32;
  }
  if (sum != 96 || above(x, 3) != 5.0 || below(singles(5), 1)[4] != 2.0f32) {
    return 2;
  }
  if (n == 2) {
    return above(x, 4) as i32;
  }
  if (n == 3) {
    return below(singles(5), 2)[0] as i32;
  }
  return 0;
}
`

// A guard proves the lane values of 2 or 4 floats, and each write of a chain
// in a loop. A guard with too few elements proves nothing.
func TestSelfHostFloatLaneGuard(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(floatLaneGuardProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		for name, checked := range map[string]bool{"guarded": false, "chained": false, "above": true, "below": true} {
			body := tailCallBody(t, string(asm), name)
			if strings.Contains(body, "__fern_oob_abort") != checked {
				t.Errorf("%s: %s: a check is there: %v, want %v:\n%s", target, name, !checked, checked, body)
			}
		}
		for extra, want := range map[int]int{0: 0, 1: 134, 2: 134} {
			if stderr, code := cli.exitOfFileArgs(t, src, target, nil, make([]string, extra)); code != want {
				t.Errorf("%s: %d arguments: exit %d, want %d\n%s", target, extra, code, want, stderr)
			}
		}
	}
}

// Each function tests the length of one array. The array of joins passes 40
// joins, the array of nested passes a join in two loops, and each has the
// length of the array that the test reads. The array of either can have the
// length of an array with no test.
const joinedLengthProg = `import "std/process";
import "std/simd";

@noinline function joins(own work: u8[], n: i32): u8[] {
  if (work.len() < 80) {
    return work;
  }
JOINS  return simd.with_u8x16(work, 64, simd.splat_u8x16(7u8));
}

@noinline function nested(own work: u8[], n: i32): u8[] {
  if (work.len() < 80) {
    return work;
  }
  for i in 0..n {
    if (i % 2 == 0) {
      work = work.with(i, 1u8);
    }
    for j in 0..n {
      if (j % 3 == 0) {
        work = work.with(j, 2u8);
      }
    }
  }
  return simd.with_u8x16(work, 64, simd.splat_u8x16(7u8));
}

@noinline function either(own work: u8[], own other: u8[], n: i32): u8[] {
  if (work.len() < 80) {
    return work;
  }
  if (n > 1) {
    work = other;
  }
  for i in 0..n {
    work = work.with(i, 1u8);
  }
  return simd.with_u8x16(work, 64, simd.splat_u8x16(7u8));
}

function main(): i32 {
  let n = process.arguments().len();
  let a = joins(__alloc_u8(80), n);
  let b = nested(__alloc_u8(80), n + 1);
  let c = either(__alloc_u8(80), __alloc_u8(70), n);
  return (a[79] + b[79] + c[c.len() - 1]) as i32;
}
`

// The proof of a lane store finds the array of a length test through joins
// and loops. A join of two arrays with one test keeps the check.
func TestSelfHostByteLaneLengthGuardThroughJoins(t *testing.T) {
	var joins strings.Builder
	for i := range 40 {
		fmt.Fprintf(&joins, "  if (n > %d) { work = work.with(%d, 1u8); }\n", i, i)
	}
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(strings.Replace(joinedLengthProg, "JOINS", joins.String(), 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	checks := map[string]string{"x86-64-linux": "cmpq $16, %rdx", "arm64-linux": "cmp x16, #16"}
	for target, check := range checks {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]int{"joins": 0, "nested": 0, "either": 1} {
			body := tailCallBody(t, string(asm), name)
			if got := strings.Count(body, check); got != want {
				t.Errorf("%s: %s has %d checks, want %d:\n%s", target, name, got, want, body)
			}
		}
		// With two arguments the store of either is past the end of other.
		for args, want := range map[int]int{1: 21, 2: 134} {
			if stderr, code := cli.exitOfFileArgs(t, src, target, nil, make([]string, args-1)); code != want {
				t.Errorf("%s: %d arguments: exit %d, want %d\n%s", target, args, code, want, stderr)
			}
		}
	}
}

// An array whose size comes from the array of the last iteration has no
// known length, and the search for its length must end.
func TestSelfHostArraySizedByItself(t *testing.T) {
	const prog = `import "std/process";

function main(): i32 {
  let x: i32[] = __alloc_i32(4);
  for i in 0..process.arguments().len() + 4 {
    x = __alloc_i32(x.len());
    x = x.with(2, i);
  }
  return x[2] * 10 + x.len();
}
`
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		if stderr, code := cli.exitOfFileArgs(t, src, target, nil, nil); code != 44 {
			t.Errorf("%s: exit %d, want 44\n%s", target, code, stderr)
		}
	}
}
