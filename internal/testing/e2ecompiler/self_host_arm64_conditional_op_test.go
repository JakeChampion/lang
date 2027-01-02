package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const conditionalOpShapes = `import "std/process";

@noinline function count(xs: i32[], lim: i32): i32 { let n = 0; for x in xs { if x > lim { n += 1; } } return n; }
@noinline function absolute(a: i64): i64 { return if a < 0 { -a } else { a }; }
@noinline function bit(a: i32, b: i32): i32 { return if a < b { 1 } else { 0 }; }
@noinline function mask(a: i64, b: i64): i64 { return if a < b { -1 } else { 0 }; }
@noinline function or_zero(a: i64, b: i64): i64 { return if a < b { b } else { 0 }; }
@noinline function or_one(a: i64, b: i64): i64 { return if a < b { 1 } else { b }; }
@noinline function inverted(a: i64, b: i64): i64 { return if a < b { a ^ -1 } else { b }; }
@noinline function next(a: i64, b: i64): i64 { return if a < b { a } else { b + 1 }; }
@noinline function shared(a: i64, b: i64): i64 { let c = a + 1; return (if a < b { c } else { b }) * c; }
@noinline function wide(y: i64, b: i64): i64 { return if y < b { ((y as i32) + 1) as i64 } else { y }; }
function main(): i32 {
  let n = process.arguments().len();
  let t = count([1, 2, 3], 1) as i64 + absolute(-3) + bit(n, n * 2) as i64 + mask(1, 2) + or_zero(1, 2);
  t += or_one(1, 2) + inverted(1, 2) + next(1, 2) + shared(1, 2) + wide(1, 2);
  return if t > 0 { 0 } else { 1 };
}
`

// A select does the increment, the inversion or the negation of one side, and
// it reads zero from the zero register.
func TestSelfHostArm64ConditionalOpShapes(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(conditionalOpShapes), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	work := regexp.MustCompile(`(?m)^\s+(cs\w+|add|sub|neg|eor|mvn|sxtw|mov)\s.*$`)
	for fn, want := range map[string]string{
		"absolute": `csneg x0, x0, x0, ge`,
		"bit":      `csinc x0, xzr, xzr, ge`,
		"mask":     `csinv x0, xzr, xzr, ge`,
		"or_zero":  `csel x0, x9, xzr, lt`,
		"or_one":   `csinc x0, x9, xzr, ge`,
		"inverted": `csinv x0, x9, x0, ge`,
		"next":     `csinc x0, x0, x9, lt`,
	} {
		got := work.FindAllString(tailCallBody(t, string(raw), fn), -1)
		if len(got) != 1 || strings.TrimSpace(got[0]) != want {
			t.Errorf("%s: got %q, want %q", fn, got, want)
		}
	}
	// A 32-bit increment keeps its cast, after the select.
	body := tailCallBody(t, string(raw), "count")
	if !regexp.MustCompile(`csinc (x\d+), .*\n\s+sxtw x\d+, w\d+\n`).MatchString(body) {
		t.Errorf("count has no csinc and sxtw:\n%s", body)
	}
	// The sum has a second reader, and the cast would change a wide value.
	for _, fn := range []string{"shared", "wide"} {
		body := tailCallBody(t, string(raw), fn)
		if strings.Contains(body, "csinc") || !strings.Contains(body, "csel") {
			t.Errorf("%s does not keep its select:\n%s", fn, body)
		}
	}
}

const equalSelectShapes = `import "std/process";

@noinline function zero(ok: bool): i32 { if ok { return 0; } return 0; }
@noinline function check(ok: bool): () { if ok { return; } return; }
@noinline function differ(ok: bool): i32 { if ok { return 1; } return 2; }
function main(): i32 {
  let n = process.arguments().len();
  check(n > 3);
  return zero(n > 1) + zero(n > 2) + differ(n > 9) + differ(n > 0) - 3;
}
`

// A select of two equal constants is the constant.
func TestSelfHostEqualSelectSidesAreAConstant(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(equalSelectShapes), 0o644); err != nil {
		t.Fatal(err)
	}
	choice := regexp.MustCompile(`(?m)^\s+(cs(el|inc|inv|neg|et\w*)|cmov\w+|set\w+|cmp|test\w*)\s`)
	for _, target := range []string{"arm64-linux", "x86-64-linux"} {
		t.Run(target, func(t *testing.T) {
			raw, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			for fn, want := range map[string]bool{"zero": false, "check": false, "differ": true} {
				body := tailCallBody(t, string(raw), fn)
				if choice.MatchString(body) != want {
					t.Errorf("%s: a select is there = %v, want %v:\n%s", fn, !want, want, body)
				}
			}
			if stderr, code := cli.exitOfFile(t, src, target, nil); code != 0 {
				t.Errorf("exit %d: %s", code, stderr)
			}
		})
	}
}

// Each pair of sides gives the same result as Go, for each type and on values
// that wrap.
func TestSelfHostArm64ConditionalOps(t *testing.T) {
	type sideOp struct {
		text string
		eval func(a, b int64) int64
	}
	sides := []sideOp{
		{"a", func(a, b int64) int64 { return a }},
		{"b", func(a, b int64) int64 { return b }},
		{"0", func(a, b int64) int64 { return 0 }},
		{"1", func(a, b int64) int64 { return 1 }},
		{"7", func(a, b int64) int64 { return 7 }},
		{"ALL", func(a, b int64) int64 { return -1 }},
		{"a + 1", func(a, b int64) int64 { return a + 1 }},
		{"b + 1", func(a, b int64) int64 { return b + 1 }},
		{"0 - b", func(a, b int64) int64 { return -b }},
		{"a ^ ALL", func(a, b int64) int64 { return ^a }},
	}
	fit := map[string]func(int64) int64{
		"i32": func(v int64) int64 { return int64(int32(v)) },
		"u32": func(v int64) int64 { return int64(uint32(v)) },
		"i64": func(v int64) int64 { return v },
		"u64": func(v int64) int64 { return v },
	}
	all := map[string]string{"i32": "-1", "u32": "4294967295", "i64": "-1", "u64": "18446744073709551615"}
	inputs := []int64{0, 1, -1, 0x7fffffff, -0x80000000, 0x7fffffffffffffff, -0x8000000000000000, 5}
	var fns, calls, want strings.Builder
	n := 0
	for _, typ := range []string{"i32", "u32", "i64", "u64"} {
		for _, yes := range sides {
			for _, no := range sides {
				y, f := strings.ReplaceAll(yes.text, "ALL", all[typ]), strings.ReplaceAll(no.text, "ALL", all[typ])
				fmt.Fprintf(&fns, "@noinline function pick%d(a: %s, b: %s): %s { return if a == b { %s } else { %s }; }\n", n, typ, typ, typ, y, f)
				fmt.Fprintf(&calls, "  acc = 0;\n  for a in inputs { for b in inputs { acc = acc * 1000003 + (pick%d(a as %s, b as %s) as i64); } }\n  print(acc.to_string());\n", n, typ, typ)
				var acc int64
				for _, a := range inputs {
					for _, b := range inputs {
						x, z := fit[typ](a), fit[typ](b)
						v := no.eval(x, z)
						if x == z {
							v = yes.eval(x, z)
						}
						acc = acc*1000003 + fit[typ](v)
					}
				}
				fmt.Fprintf(&want, "%d\n", acc)
				n++
			}
		}
	}
	var list []string
	for _, v := range inputs {
		list = append(list, fmt.Sprintf("0x%xu64 as i64", uint64(v)))
	}
	src := filepath.Join(t.TempDir(), "main.fern")
	// The two counts of the loop share one compare, and the second reads the first.
	pair := "@noinline function pair(xs: i64[]): i32 { let n: i32 = 0; let m: i32 = 2147483600; for x in xs { if x < 3 { n += 1; m = n + 2147483640; } else { m += 1; } } return n * 31 + m; }\n"
	m, count := int32(2147483600), int32(0)
	for _, v := range inputs {
		if v < 3 {
			count++
			m = count + 2147483640
		} else {
			m++
		}
	}
	fmt.Fprintf(&want, "%d\n", count*31+m)
	program := "import \"std/i64\";\n" + fns.String() + pair + "function main(): i32 {\n  let acc: i64 = 0;\n  let inputs: i64[] = [" + strings.Join(list, ", ") + "];\n" + calls.String() + "  print((pair(inputs) as i64).to_string());\n  return 0;\n}\n"
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	out, err := runArm64Bin(qemu, cli.arm64Binary(t, src)).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	got, exp, text := strings.Split(string(out), "\n"), strings.Split(want.String(), "\n"), strings.Split(fns.String()+pair, "\n")
	if len(got) != len(exp) {
		t.Fatalf("%d lines, want %d", len(got), len(exp))
	}
	for i := range exp {
		if got[i] != exp[i] {
			t.Errorf("%s: got %s, want %s", text[i], got[i], exp[i])
		}
	}
}
