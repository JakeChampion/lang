package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Each function tests that a value is in a range that starts at zero. The
// bound of signed_bound can be negative and the bound of pick_at_most is not
// a length, so those two keep both tests.
const unsignedRangeProg = `@noinline
function pick(xs: i32[], i: i32): i32 {
  if (i >= 0 && i < xs.len()) {
    return xs[i];
  }
  return -1;
}

@noinline
function pick_at_most(xs: i32[], i: i32): i32 {
  if (0 <= i && i <= xs.len() - 1) {
    return xs[i];
  }
  return -2;
}

@noinline
function flipped(xs: i64[], i: i32): i64 {
  if (i < 0 || xs.len() <= i) {
    return -3i64;
  }
  return xs[i];
}

@noinline
function counted(xs: i32[], ys: i32[]): i32 {
  let n = 0;
  for y in ys {
    if (y >= 0 && y < xs.len()) {
      n += xs[y];
    } else {
      n -= 1;
    }
  }
  return n;
}

@noinline
function joined(xs: i32[], i: i32): i32 {
  let v = 7;
  if (i >= 0 && i < xs.len()) {
    v = xs[i] * 2;
  }
  return v + 1;
}

@noinline
function digit(c: i32): boolean {
  return c >= 0 && c < 10;
}

@noinline
function not_digit(c: i32): boolean {
  return c < 0 || c >= 10;
}

@noinline
function upto(c: i32): boolean {
  return c >= 0 && c <= 255;
}

@noinline
function signed_bound(c: i32, n: i32): boolean {
  return c >= 0 && c < n;
}

@noinline
function byte_in(s: string, i: i32): i32 {
  if (i >= 0 && i < s.len()) {
    return s[i] as i32;
  }
  return -4;
}

@noinline
function wide(c: i64): boolean {
  return c >= 0i64 && c < 1000i64;
}

@noinline
function byte_or(s: string, i: i32, j: i32): i32 {
  let first = s[j] as i32;
  if (i >= 0 && i < s.len()) {
    return first + i;
  }
  return first;
}

function show(b: boolean): string {
  return if (b) { "T" } else { "F" };
}

function main(): i32 {
  let xs: i32[] = [3, 4, 5];
  let ws: i64[] = [10i64, 20i64];
  let out = "";
  let probes: i32[] = [-2147483647 - 1, -5, -1, 0, 1, 2, 3, 4, 9, 10, 11, 255, 256, 2147483647];
  for p in probes {
    out = out + pick(xs, p).to_string() + "," + pick_at_most(xs, p).to_string() + "," + flipped(ws, p).to_string() + "," + joined(xs, p).to_string() + ",";
    out = out + show(digit(p)) + show(not_digit(p)) + show(upto(p)) + show(signed_bound(p, 3)) + show(signed_bound(p, -3)) + show(wide(p as i64)) + "," + byte_in("hey", p).to_string() + "\n";
  }
  out = out + counted(xs, probes).to_string() + " " + show(wide(-1i64)) + show(wide(999i64)) + show(wide(4294967296i64)) + "\n";
  out = out + byte_or("hey", 1, 0).to_string() + " " + byte_or("hey", -1, 2).to_string() + " " + byte_or("hey", 3, 1).to_string() + "\n";
  print(out);
  return 0;
}
`

const unsignedRangeWant = "-1,-2,-3,8,FTFFFF,-4\n-1,-2,-3,8,FTFFFF,-4\n-1,-2,-3,8,FTFFFF,-4\n3,3,10,7,TFTTFT,104\n4,4,20,9,TFTTFT,101\n5,5,-3,11,TFTTFT,121\n-1,-2,-3,8,TFTFFT,-4\n-1,-2,-3,8,TFTFFT,-4\n-1,-2,-3,8,TFTFFT,-4\n-1,-2,-3,8,FTTFFT,-4\n-1,-2,-3,8,FTTFFT,-4\n-1,-2,-3,8,FTTFFT,-4\n-1,-2,-3,8,FTFFFT,-4\n-1,-2,-3,8,FTFFFF,-4\n1 FTF\n105 121 101\n\n"

// `a >= 0 && a < n` is one unsigned compare when n is a length or a constant
// that is not negative.
func TestSelfHostUnsignedRangeTests(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "range.fern")
	if err := os.WriteFile(src, []byte(unsignedRangeProg), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`\b(cmp[lq]?|test[lq]?)\b`),
		"arm64-linux":  regexp.MustCompile(`\b(cmp|cmn|tbnz|tbz|tst)\b`),
	}
	// byte_or also keeps the bounds check of its string read.
	want := map[string]int{
		"pick": 1, "flipped": 1, "joined": 1, "digit": 1, "not_digit": 1, "upto": 1, "wide": 1, "byte_or": 2,
		"signed_bound": 2, "pick_at_most": 2,
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		out := filepath.Join(dir, target+".s")
		if combined, err := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		for fn, n := range want {
			body := fnText(t, string(asm), fn)
			if end := strings.Index(body, ".cfi_endproc"); end >= 0 {
				body = body[:end]
			}
			if got := len(tests[target].FindAllString(body, -1)); got != n {
				t.Errorf("%s: %s has %d tests, want %d", target, fn, got, n)
			}
		}
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		if combined, err := exec.Command(h.cli, "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		got, code := h.runProduced(t, tg, bin)
		if code != 0 || strings.TrimSpace(got) != strings.TrimSpace(unsignedRangeWant) {
			t.Errorf("%s: exit %d, output %q, want %q", tg.target, code, got, unsignedRangeWant)
		}
	}
}
