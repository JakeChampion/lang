package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The arguments are the function, the length of the array, the first index
// and the number of passes. Each pass moves the index by one group of lanes.
const laneLimitProg = `
import "std/process";

@noinline function reads(a: u8[], at: i32, n: i32): i32 {
  let sum = 0;
  for k in 0..n {
    sum += __u8x16_lane(__u8x16_load(a, at + k * 16), 15) as i32;
  }
  return sum;
}

@noinline function writes(own a: u8[], at: i32, n: i32): u8[] {
  let ones = __u8x16_splat(1u8);
  for k in 0..n {
    a = __u8x16_with(a, at + k * 16, ones);
  }
  return a;
}

@noinline function singles(a: f32[], at: i32, n: i32): i32 {
  let sum = __f32x4_splat(0.0f32);
  for k in 0..n {
    sum = sum + __f32x4_load(a, at + k * 4);
  }
  return __f32x4_lane(sum, 3) as i32;
}

@noinline function doubles(a: f64[], at: i32, n: i32): i32 {
  let sum = __f64x2_splat(0.0);
  for k in 0..n {
    sum = sum + __f64x2_load(a, at + k * 2);
  }
  return __f64x2_lane(sum, 1) as i32;
}

@noinline function grows(own a: u8[], at: i32, n: i32): i32 {
  let sum = 0;
  for k in 0..n {
    sum += __u8x16_lane(__u8x16_load(a, at + k), 15) as i32;
    a = a.append(sum as u8);
  }
  return sum;
}

@noinline function nested(a: u8[], b: u8[], at: i32, n: i32): i32 {
  let sum = 0;
  for j in 0..n {
    for k in 0..n {
      sum += __u8x16_lane(__u8x16_load(a, at + k), 15) as i32;
    }
    sum += __u8x16_lane(__u8x16_load(b, at + j), 0) as i32;
  }
  return sum;
}

function number(text: string): i32 {
  let n = 0i64;
  let from = if (text[0] == b'-') { 1 } else { 0 };
  for k in from..text.len() {
    n = n * 10i64 + (text[k] - b'0') as i64;
  }
  return (if (from == 1) { 0i64 - n } else { n }) as i32;
}

function main(): i32 {
  let argv = process.arguments();
  let length = number(argv[2]);
  let at = number(argv[3]);
  let n = number(argv[4]);
  let bytes = __alloc_u8(length);
  let small: f32[] = [];
  let large: f64[] = [];
  for k in 0..length {
    bytes = bytes.with(k, k as u8);
    small = small.append(k as f32);
    large = large.append(k as f64);
  }
  if (argv[1] == "reads") {
    return reads(bytes, at, n);
  }
  if (argv[1] == "writes") {
    let sum = 0;
    for b in writes(__alloc_u8(length), at, n) {
      sum += b as i32;
    }
    return sum;
  }
  if (argv[1] == "singles") {
    return singles(small, at, n);
  }
  if (argv[1] == "doubles") {
    return doubles(large, at, n);
  }
  if (argv[1] == "nested") {
    return nested(bytes, __alloc_u8(length + 1), at, n);
  }
  return grows(bytes, at, n);
}
`

// A loop that cannot change a length compares the index of its lanes with one
// limit, which the block before the loop makes. An array that is shorter than
// the lanes has the limit 0, so each index is out of range, and a loop with no
// pass does not abort. A loop that grows the array keeps the check that loads
// the length.
func TestSelfHostLaneLimitBeforeLoop(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneLimitProg), 0o644); err != nil {
		t.Fatal(err)
	}
	const abort = 134
	runs := []struct {
		name          string
		length, at, n int
		want          int
	}{
		{"reads", 48, 0, 3, 15 + 31 + 47}, {"reads", 48, 1, 2, 16 + 32}, {"reads", 16, 0, 1, 15},
		{"reads", 48, 1, 3, abort}, {"reads", 48, 33, 1, abort}, {"reads", 48, 48, 1, abort},
		{"reads", 48, -1, 1, abort}, {"reads", 48, -15, 1, abort}, {"reads", 48, -16, 2, abort},
		{"reads", 48, -2147483648, 1, abort}, {"reads", 48, 2147483647, 1, abort},
		{"reads", 15, 0, 1, abort}, {"reads", 15, -1, 1, abort}, {"reads", 0, 0, 1, abort}, {"reads", 0, 0, 0, 0},
		{"writes", 48, 0, 3, 48}, {"writes", 48, 16, 2, 32}, {"writes", 48, 17, 2, abort},
		{"writes", 48, -1, 1, abort}, {"writes", 8, 0, 1, abort}, {"writes", 8, 0, 0, 0},
		{"singles", 8, 0, 2, 3 + 7}, {"singles", 8, 4, 1, 7}, {"singles", 8, 5, 1, abort}, {"singles", 8, -3, 1, abort}, {"singles", 3, 0, 1, abort},
		{"doubles", 4, 0, 2, 1 + 3}, {"doubles", 4, 3, 1, abort}, {"doubles", 4, -1, 1, abort}, {"doubles", 1, 0, 1, abort},
		{"nested", 20, 0, 2, 2 * (15 + 16)}, {"nested", 20, 4, 1, 19}, {"nested", 20, 4, 2, abort},
		{"grows", 16, 0, 3, 15 + 15 + 30}, {"grows", 16, 1, 1, abort},
	}
	checks := map[string]string{"x86-64-linux": "cmpq $16, %rdx", "arm64-linux": "cmp x16, #16"}
	wide := map[string]string{"x86-64-linux": ", %rdx\n", "arm64-linux": "    add x16, "}
	for target, check := range checks {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]int{"reads": 0, "writes": 0, "nested": 0, "grows": 1} {
			body := tailCallBody(t, string(asm), name)
			if got := strings.Count(body, check); got != want {
				t.Errorf("%s: %s has %d checks that load the length, want %d:\n%s", target, name, got, want, body)
			}
		}
		for _, name := range []string{"singles", "doubles"} {
			body := tailCallBody(t, string(asm), name)
			if strings.Contains(body, wide[target]) || !strings.Contains(body, "__fern_oob_abort") {
				t.Errorf("%s: %s loads the length in its loop, or has lost its check:\n%s", target, name, body)
			}
		}
		for _, r := range runs {
			args := []string{r.name, fmt.Sprint(r.length), fmt.Sprint(r.at), fmt.Sprint(r.n)}
			stderr, code := cli.exitOfFileArgs(t, src, target, nil, args)
			if code != r.want || r.want == abort && !strings.Contains(stderr, "array index out of range") {
				t.Errorf("%s: %v: exit %d, want %d\n%s", target, args, code, r.want, stderr)
			}
		}
	}
}
