package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Each function tests an i32 against a constant under a test that decides
// it: the same test, an implied bound, a swapped operand, a negation, the
// ends of the i32 range, and a test inside a loop. The u32 tests are not
// signed facts and must stay. In siblings, partial and joined_loop the
// deciding tests are above a join, and a value of the copied blocks is read
// after them.
const semthreadCompareFuncs = `import "std/i32";

function extra(l: i32): i32 {
    if (l < 11) { return 0; }
    if (l == 258) { return 0; }
    return 31 - (l - 3).leading_zeros() - 2;
}
@noinline function symbol(l: i32): i32 {
    if (l < 11) { return 254 + l; }
    if (l == 258) { return 285; }
    let n = extra(l);
    return 257 + 4 * n + (l - 3 >> n);
}
@noinline function implied(x: i32): i32 {
    if (x < 11) {
        if (x < 20) { return 1; }
        return 90;
    }
    if (x > 5) {
        if (x <= 10) { return 91; }
        if (x != 10) { return 2; }
        return 92;
    }
    return 93;
}
@noinline function swapped(x: i32): i32 {
    if (11 > x) {
        if (x >= 11) { return 94; }
        return 3;
    }
    if (x < 11) { return 95; }
    return 4;
}
@noinline function negated(x: i32): i32 {
    if (!(x < 3)) {
        if (x < 3) { return 96; }
        if (!(x >= 3)) { return 97; }
        return 5;
    }
    if (x > 2) { return 98; }
    return 6;
}
@noinline function equal(x: i32): i32 {
    if (x == 7) {
        if (x > 6) {
            if (x < 8) { return 7; }
        }
        return 99;
    }
    if (x != 7) {
        if (x == 7) { return 100; }
        if (x < 7) { return 8; }
        if (x > 7) { return 9; }
    }
    return 101;
}
@noinline function ends(x: i32): i32 {
    if (x > 2147483646) {
        if (x == 2147483647) { return 10; }
        return 102;
    }
    if (x < 0 - 2147483647) {
        if (x <= 0 - 2147483647) { return 11; }
        return 103;
    }
    if (x >= 2147483647) { return 104; }
    return 12;
}
@noinline function wide(x: i32): i32 {
    let u: u32 = x as u32;
    if (u < 11 as u32) {
        if (x < 11) { return 13; }
        return 14;
    }
    if (x < 0) { return 15; }
    return 16;
}
@noinline function looped(n: i32): i32 {
    let acc = 0;
    let i = 0;
    while (i < n) {
        if (i < 5) {
            if (i < 10) { acc = acc + 1; }
        } else {
            if (i < 5) { acc = acc + 1000; }
            acc = acc + 2;
        }
        i = i + 1;
    }
    return acc;
}
@noinline function siblings(l: i32, d: i32): i32 {
    let a = extra(l);
    let b = if (d > 3) { a * 2 } else { a + 1 };
    return b + extra(l) * 3;
}
@noinline function partial(l: i32, d: i32): i32 {
    let a = if (d == 4) { 1 } else if (l < 11) { 2 } else { 3 };
    let b = if (a > d) { a * d } else { a - d };
    if (l < 11) { return b + 5; }
    return b - 1;
}
@noinline function joined_loop(n: i32): i32 {
    let acc = 0;
    let i = 0;
    while (i < n) {
        let a = extra(i);
        let b = if ((acc & 1) == 0) { a + 1 } else { a + 2 };
        acc = acc + b + extra(i);
        i = i + 1;
    }
    return acc;
}
`

const semthreadCompareMain = `function main(): i32 {
    let xs: i32[] = [2147483647, 2147483646, 0 - 2147483647, 0 - 2147483647 - 1, 0 - 2147483646];
    let acc: i64 = 0i64;
    let x: i32 = 0 - 20;
    while (x < 300) {
        xs = xs.append(x);
        x = x + 1;
    }
    for v in xs {
        let s: i64 = (symbol(v) + implied(v) * 3 + swapped(v) * 5 + negated(v) * 7 + equal(v) * 11 + ends(v) * 13 + wide(v) * 17) as i64;
        acc = (acc * 31i64 + s) % 1000000007i64;
        let t: i64 = (siblings(v, v & 7) + partial(v, v & 7) * 3) as i64;
        acc = (acc * 37i64 + t) % 1000000007i64;
    }
    acc = acc + looped(12) as i64 + joined_loop(300) as i64;
    return (acc % 251i64) as i32;
}
`

// The decided tests change no result.
func TestSelfHostSemthreadComparesAgreeWithInterp(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "compares.fern")
	if err := os.WriteFile(src, []byte(semthreadCompareFuncs+semthreadCompareMain), 0o644); err != nil {
		t.Fatal(err)
	}
	oracle := exec.Command(h.native, "-interp", src)
	_ = oracle.Run()
	if oracle.ProcessState == nil || !oracle.ProcessState.Exited() {
		t.Fatalf("the interpreter did not exit normally: %v", oracle.ProcessState)
	}
	want := oracle.ProcessState.ExitCode()
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "compares-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, the interpreter's is %d", tg.target, got, want)
		}
	}
}

// symbol tests l < 11 and l == 258 one time each: the copies that extra
// brings in sit under the false edges of the same tests.
func TestSelfHostSemthreadDropsDecidedCompares(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "symbol.fern")
	program := semthreadCompareFuncs + "function main(): i32 { return symbol(12) + symbol(258) - symbol(3); }\n"
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := map[string][]*regexp.Regexp{
		"x86-64-linux": {regexp.MustCompile(`cmp[lq]?\s+\$11,`), regexp.MustCompile(`cmp[lq]?\s+\$258,`)},
		"arm64-linux":  {regexp.MustCompile(`cmp\s+\w+, #11\b`), regexp.MustCompile(`cmp\s+\w+, #258\b`)},
	}
	for target, compares := range tests {
		t.Run(target, func(t *testing.T) {
			asm, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			body := asmFunction(string(asm), "__fn_symbol:")
			if body == "" {
				t.Fatalf("no __fn_symbol in the listing")
			}
			for _, re := range compares {
				if n := len(re.FindAllString(body, -1)); n != 1 {
					t.Errorf("%d compares match %s, want 1:\n%s", n, re, body)
				}
			}
		})
	}
}

// siblings tests l < 11 and l == 258 one time each: each arm of the first
// extra gets its own copy of the join and the diamond below it.
func TestSelfHostSemthreadCopiesDecidedJoins(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "siblings.fern")
	program := semthreadCompareFuncs + "function main(): i32 { return siblings(12, 4) + siblings(258, 2) - siblings(3, 5); }\n"
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := map[string][]*regexp.Regexp{
		"x86-64-linux": {regexp.MustCompile(`cmp[lq]?\s+\$11,`), regexp.MustCompile(`cmp[lq]?\s+\$258,`)},
		"arm64-linux":  {regexp.MustCompile(`cmp\s+\w+, #11\b`), regexp.MustCompile(`cmp\s+\w+, #258\b`)},
	}
	for target, compares := range tests {
		t.Run(target, func(t *testing.T) {
			asm, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			body := asmFunction(string(asm), "__fn_siblings:")
			if body == "" {
				t.Fatalf("no __fn_siblings in the listing")
			}
			for _, re := range compares {
				if n := len(re.FindAllString(body, -1)); n != 1 {
					t.Errorf("%d compares match %s, want 1:\n%s", n, re, body)
				}
			}
		})
	}
}

// conditionalAssignmentsSrc has a function with n conditional assignments. The
// arm of each test decides the next one, so each join is copied.
func conditionalAssignmentsSrc(n int) string {
	var b strings.Builder
	b.WriteString("@noinline\nfunction pick(k: i32): i32 {\n  let x = k;\n")
	for i := range n {
		fmt.Fprintf(&b, "  if (k == %d) { x = x + %d; }\n", i, i%5)
	}
	b.WriteString("  return x;\n}\n")
	b.WriteString("function main(): i32 {\n  let sum = 0;\n  for k in 0..90 { sum = (sum * 31 + pick(k)) % 10007; }\n  return sum % 251;\n}\n")
	return b.String()
}

// One round copies many joins, and each read after them takes the right copy.
func TestSelfHostSemthreadCopiesManyJoinsAgreeWithInterp(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "assignments.fern")
	if err := os.WriteFile(src, []byte(conditionalAssignmentsSrc(80)), 0o644); err != nil {
		t.Fatal(err)
	}
	oracle := exec.Command(h.native, "-interp", src)
	_ = oracle.Run()
	if oracle.ProcessState == nil || !oracle.ProcessState.Exited() {
		t.Fatalf("the interpreter did not exit normally: %v", oracle.ProcessState)
	}
	want := oracle.ProcessState.ExitCode()
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "assignments-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, the interpreter's is %d", tg.target, got, want)
		}
	}
}
