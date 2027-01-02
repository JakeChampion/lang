package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const joinedCompareShapes = `import "std/process";

@noinline function both(a: i64, b: i64): bool { a < b && b > 300 }
@noinline function either(a: i64, b: i64): bool { a < 300 || b == 7 }
@noinline function wide(a: i64, b: i64): bool { a < 300 && b > 400 }
@noinline function shared(a: i64, b: i64): bool { let p = a < b; let q = b > 3; (p && q) == p }
@noinline function branch(own to: i32[], xs: i32[], a: i32, b: i32): i32[] { for i in a..b { to = to.append(xs[i]); } to }
function main(): i32 {
  let n = process.arguments().len() as i64;
  if both(n, 2) || !either(n, 2) || wide(n, 2) || shared(n, 2) { return 1; }
  return if branch([1], [2, 3], 0, n as i32 + 1).len() == 3 { 0 } else { 2 };
}
`

// One ccmp joins two compares. An immediate of more than 5 bits goes in the
// cmp, so the order of the two can change.
func TestSelfHostArm64JoinedCompareShapes(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(joinedCompareShapes), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	test := regexp.MustCompile(`(?m)^\s+(cmp|ccmp|cset|and|orr|b\.\w+|cbn?z)\s.*$`)
	for fn, want := range map[string]string{
		"both":   `cmp x9, #300; ccmp x0, x9, #0, gt; cset x0, lt`,
		"either": `cmp x0, #300; ccmp x9, #7, #4, ge; cset x0, eq`,
	} {
		var got []string
		for _, line := range test.FindAllString(tailCallBody(t, string(raw), fn), -1) {
			got = append(got, strings.TrimSpace(line))
		}
		if strings.Join(got, "; ") != want {
			t.Errorf("%s: got %q, want %q", fn, got, want)
		}
	}
	// The range check of an append is a branch on the flags of a ccmp.
	body := tailCallBody(t, string(raw), "branch")
	if !regexp.MustCompile(`ccmp .*\n\s+b\.\w+ `).MatchString(body) || strings.Contains(body, "cset") {
		t.Errorf("branch does not test the flags of a ccmp:\n%s", body)
	}
	// No immediate fits, and a compare has a second reader.
	for _, fn := range []string{"wide", "shared"} {
		if body := tailCallBody(t, string(raw), fn); strings.Contains(body, "ccmp") {
			t.Errorf("%s has a ccmp:\n%s", fn, body)
		}
	}
	if stderr, code := cli.exitOfFile(t, src, "arm64-linux", nil); code != 0 {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

// Each pair of compares gives the same result as Go.
func TestSelfHostArm64JoinedCompares(t *testing.T) {
	type side struct {
		text string
		eval func(a, b int64) bool
	}
	sides := []side{
		{"a == b", func(a, b int64) bool { return a == b }},
		{"a != b", func(a, b int64) bool { return a != b }},
		{"a < b", func(a, b int64) bool { return a < b }},
		{"a <= b", func(a, b int64) bool { return a <= b }},
		{"a > b", func(a, b int64) bool { return a > b }},
		{"a >= b", func(a, b int64) bool { return a >= b }},
		{"a as u64 < b as u64", func(a, b int64) bool { return uint64(a) < uint64(b) }},
		{"a as u64 <= b as u64", func(a, b int64) bool { return uint64(a) <= uint64(b) }},
		{"a as u64 > b as u64", func(a, b int64) bool { return uint64(a) > uint64(b) }},
		{"a as u64 >= b as u64", func(a, b int64) bool { return uint64(a) >= uint64(b) }},
		{"a == 31", func(a, b int64) bool { return a == 31 }},
		{"b < 32", func(a, b int64) bool { return b < 32 }},
		{"5 <= b", func(a, b int64) bool { return 5 <= b }},
		{"a >= 0", func(a, b int64) bool { return a >= 0 }},
	}
	values := []int64{0, 1, 5, 31, 32, 4096, -1, -5, 1 << 62, -1 << 63}
	var src, calls strings.Builder
	src.WriteString("import \"std/process\";\n")
	want := uint64(0)
	n := 0
	for _, x := range sides {
		for _, y := range sides {
			if x.text == y.text {
				continue
			}
			for _, op := range []string{"&&", "||"} {
				fmt.Fprintf(&src, "@noinline function v%d(a: i64, b: i64): bool { (%s) %s (%s) }\n", n, x.text, op, y.text)
				fmt.Fprintf(&calls, "      h = h * 31 + if v%d(a, b) { 1 } else { 0 };\n", n)
				n++
			}
		}
	}
	for _, a := range values {
		for _, b := range values {
			for _, x := range sides {
				for _, y := range sides {
					if x.text == y.text {
						continue
					}
					for _, r := range []bool{x.eval(a, b) && y.eval(a, b), x.eval(a, b) || y.eval(a, b)} {
						want *= 31
						if r {
							want++
						}
					}
				}
			}
		}
	}
	list := strings.Trim(strings.ReplaceAll(fmt.Sprint(values), " ", ", "), "[]")
	fmt.Fprintf(&src, "function main(): i32 {\n  let h: u64 = 0;\n  let values: i64[] = [%s];\n  for a in values {\n    for b in values {\n%s    }\n  }\n  if h == %d { 0 } else { 1 }\n}\n", list, calls.String(), want)

	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cli.emit(t, path, "arm64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(raw), " ccmp "); got < n {
		t.Errorf("%d ccmp for %d joins", got, n)
	}
	if stderr, code := cli.exitOfFile(t, path, "arm64-linux", nil); code != 0 {
		t.Errorf("exit %d: %s", code, stderr)
	}
}
