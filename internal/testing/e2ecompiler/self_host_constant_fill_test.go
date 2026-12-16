package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const constantFillProgram = `
@noinline function minus_i32(n: i32): i32[] {
  let out: i32[] = [];
  for _ in 0..n { out = out.append(-1); }
  return out;
}
@noinline function seven_u32(n: i32): u32[] {
  let out: u32[] = [];
  for _ in 0..n { out = out.append(7u32); }
  return out;
}
@noinline function wide_i64(n: i32): i64[] {
  let out: i64[] = [];
  for _ in 0..n { out = out.append(-81985529216486896i64); }
  return out;
}
@noinline function high_u64(n: i32): u64[] {
  let out: u64[] = [];
  for _ in 0..n { out = out.append(18364758544493064720u64); }
  return out;
}
@noinline function byte_u8(n: i32): u8[] {
  let out: u8[] = [];
  for _ in 0..n { out = out.append(171u8); }
  return out;
}
@noinline function half_u16(n: i32): u16[] {
  let out: u16[] = [];
  for _ in 0..n { out = out.append(40961u16); }
  return out;
}
@noinline function letter(n: i32): char[] {
  let out: char[] = [];
  for _ in 0..n { out = out.append('x'); }
  return out;
}
@noinline function both(n: i32): (i32[], u32[]) {
  let a: i32[] = [];
  for _ in 0..n { a = a.append(5); }
  let b: u32[] = [];
  for _ in 0..n { b = b.append(9u32); }
  return (a, b);
}
@noinline function parameter(n: i32, v: i32): i32[] {
  let out: i32[] = [];
  for _ in 0..n { out = out.append(v); }
  return out;
}
@noinline function bytes_of(n: i32, v: u8): u8[] {
  let out: u8[] = [];
  for _ in 0..n { out = out.append(v); }
  return out;
}
@noinline function computed(n: i32, v: i64): i64[] {
  let w = v * 3i64 + 1i64;
  let out: i64[] = [];
  for _ in 0..n { out = out.append(w); }
  return out;
}
@noinline function made_inside(n: i32, v: i32): i32[] {
  let out: i32[] = [];
  for _ in 0..n { out = out.append(v * 2); }
  return out;
}
@noinline function read_inside(n: i32): i32[] {
  let out: i32[] = [];
  for _ in 0..n { out = out.append(out.len() + 3); }
  return out;
}
function sevens(n: i32): i32[] {
  let out: i32[] = [];
  for _ in 0..n { out = out.append(7); }
  return out;
}
function letters(n: i32): char[] {
  let out: char[] = [];
  for _ in 0..n { out = out.append('a'); }
  return out;
}
@noinline function inlined_pair(n: i32): i32 {
  let a = sevens(n);
  let b = letters(n);
  return a.len() + b.len() + a[n - 1] + if (b[n - 1] == 'a') { 1 } else { 0 };
}
function main(): i32 {
  let before = __heap_alloc_count();
  let a = minus_i32(3000);
  print(__heap_alloc_count() - before);
  let empty_before = __heap_alloc_count();
  if (minus_i32(0).len() != 0 || minus_i32(-7).len() != 0 || byte_u8(0).len() != 0 || wide_i64(-3).len() != 0) { return 1; }
  if (__heap_alloc_count() != empty_before) { return 2; }
  let b = seven_u32(3000); let c = wide_i64(3001); let d = high_u64(3002);
  let e = byte_u8(3003); let g = half_u16(3005); let h = letter(17);
  if (a.len() != 3000 || b.len() != 3000 || c.len() != 3001 || d.len() != 3002 || e.len() != 3003 || g.len() != 3005 || h.len() != 17) { return 3; }
  for i in 0..3000 {
    if (a[i] != -1 || b[i] != 7u32 || c[i] != -81985529216486896i64 || d[i] != 18364758544493064720u64) { return 4; }
    if (e[i] != 171u8 || g[i] != 40961u16) { return 5; }
  }
  if (c[3000] != -81985529216486896i64 || d[3001] != 18364758544493064720u64 || e[3002] != 171u8 || g[3004] != 40961u16) { return 6; }
  for x in h { if (x != 'x') { return 7; } }
  let held = a;
  a = a.with(8, 3).append(2);
  if (held.len() != 3000 || held[8] != -1 || a.len() != 3001 || a[8] != 3 || a[3000] != 2 || a[2999] != -1) { return 8; }
  let (five, nine) = both(33);
  if (five.len() != 33 || nine.len() != 33) { return 9; }
  for i in 0..33 { if (five[i] != 5 || nine[i] != 9u32) { return 10; } }
  let p = parameter(40, 11);
  let r = read_inside(40);
  let u = bytes_of(41, 200u8);
  let w = computed(42, -5i64);
  let m = made_inside(43, 6);
  if (u.len() != 41 || w.len() != 42 || m.len() != 43 || bytes_of(0, 1u8).len() != 0) { return 11; }
  for i in 0..40 { if (p[i] != 11 || r[i] != i + 3 || u[i] != 200u8 || w[i] != -14i64 || m[i] != 12) { return 11; } }
  if (inlined_pair(20) != 48) { return 12; }
  print("constant fill controls passed");
  return 0;
}
`

func TestSelfHostConstantFill(t *testing.T) {
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			for _, disabled := range []string{"0", "1"} {
				t.Run("disabled="+disabled, func(t *testing.T) {
					bin := e2eharness.CompileSelfHostSource(t, target, constantFillProgram, []string{"FERN_SANITIZE=1", "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1", "FERN_NO_ARRAY_FUSION=" + disabled})
					out, err := runScaleTarget(t, target, bin).CombinedOutput()
					if err != nil {
						t.Fatalf("constant fill: %v\n%s", err, out)
					}
					if disabled == "0" && !strings.HasPrefix(string(out), "1\n") {
						t.Fatalf("a constant fill needs one allocation:\n%s", out)
					}
					if !strings.Contains(string(out), "constant fill controls passed") {
						t.Fatalf("missing control marker:\n%s", out)
					}
					assertBalancedCensus(t, string(out))
				})
			}
		})
	}
}

func TestSelfHostConstantFillReport(t *testing.T) {
	c := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(constantFillProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runX86_64Bin(c.runner, c.bin, "-array-report", src, c.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("report: %v\n%s", err, out)
	}
	report := string(out)
	for _, fn := range []string{"minus_i32", "seven_u32", "wide_i64", "high_u64", "byte_u8", "half_u16", "letter", "both", "sevens", "letters", "parameter", "bytes_of", "computed"} {
		section := reportSection(report, fn+": counted append capacity")
		if !strings.Contains(section, "reason=scalar-filled storage=filled") {
			t.Errorf("%s is not scalar-filled:\n%s", fn, report)
		}
	}
	for _, fn := range []string{"made_inside", "read_inside"} {
		if strings.Contains(reportSection(report, fn+": counted append capacity"), "scalar-filled") {
			t.Errorf("%s must not be scalar-filled:\n%s", fn, report)
		}
	}
}

// The lines of `report` from `header` to the next line that does not start
// with a space.
func reportSection(report, header string) string {
	at := strings.Index(report, header)
	if at < 0 {
		return ""
	}
	lines := strings.Split(report[at:], "\n")
	end := 1
	for end < len(lines) && strings.HasPrefix(lines[end], " ") {
		end++
	}
	return strings.Join(lines[:end], "\n")
}
