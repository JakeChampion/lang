package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The arms of each match have different code, so no arm is a constant in a
// table of bytes. None of the arms compares.
const integerMatchProg = `import "std/process";

@noinline
function dense(x: i32, a: i32): i32 {
  match x {
    0 => a + 3, 1 => a * 3, 2 => a ^ 5, 3 => a - 9, 4 => a + x * 2, 5 => a | 8,
    6 => a & 1023, 7 => a * 5 + 1, 8 => a - x, 9 => a ^ 77, 10 => a + 1, 11 => a * 7,
    _ => 0
  }
}

@noinline
function sparse(x: i32, a: i32): i32 {
  match x {
    -2147483648 => a + 3, -900 => a * 3, 1 => a ^ 5, 100 => a - 9, 1000 => a + x * 2, 5000 => a | 8,
    7000 => a & 1023, 9000 => a * 5 + 1, 12000 => a - x, 90000 => a ^ 77, 1000000 => a + 1, 2147483647 => a * 7,
    _ => 0
  }
}

@noinline
function letters(c: i32, a: i32): i32 {
  match c { 97 | 101 | 105 | 111 | 117 => a * 3, _ => a + 1 }
}

@noinline
function three(x: i32, a: i32): i32 {
  match x { 0 => a + 3, 1 => a * 3, 2 => a ^ 5, _ => 0 }
}

@noinline
function order(x: i32, a: i32): i32 {
  if x < 7000 { return a * 3; }
  if x == 7000 { return a ^ 5; }
  if a > 100 { return a * x; }
  a + x
}

function main(): i32 {
  let n = process.arguments().len();
  return dense(n + 1, n) + sparse(n - 901, n + 1) + letters(n + 100, n + 2) + three(n, n + 3) + order(n + 6999, n);
}
`

// longestCompares gives the most compares on a path through the listing of
// one function. The function has no loop.
func longestCompares(body string) int {
	label := regexp.MustCompile(`^(\.\w+):`)
	target := regexp.MustCompile(`^\s+(j\w+|b|b\.\w+)\s+(\.\w+)$`)
	compare := regexp.MustCompile(`^\s+(cmp|test|bt|tst|subs)\w*\s`)
	lines := strings.Split(body, "\n")
	at := map[string]int{}
	for i, l := range lines {
		if m := label.FindStringSubmatch(l); m != nil {
			at[m[1]] = i
		}
	}
	longest := make([]int, len(lines)+1)
	// A branch to an earlier line needs the value of that line, so repeat
	// until nothing changes.
	for changed := true; changed; {
		changed = false
		for i := len(lines) - 1; i >= 0; i-- {
			l := lines[i]
			n := longest[i+1]
			if m := target.FindStringSubmatch(l); m != nil {
				to := longest[at[m[2]]]
				if m[1] == "jmp" || m[1] == "b" {
					n = to
				} else {
					n = max(n, to)
				}
			} else if strings.HasSuffix(strings.TrimSpace(l), "ret") || strings.Contains(l, "jmp *") || strings.Contains(l, "br x") {
				n = 0
			} else if compare.MatchString(l) {
				n++
			}
			if n != longest[i] {
				longest[i] = n
				changed = true
			}
		}
	}
	return longest[0]
}

func TestSelfHostIntegerMatchBranchesOnATable(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "integers.fern")
	if err := os.WriteFile(src, []byte(integerMatchProg), 0o644); err != nil {
		t.Fatal(err)
	}
	listing := func(target string) string {
		out := filepath.Join(dir, target+".s")
		cmd := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", out, src, h.stdlib)
		if combined, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		text, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	for target, jump := range map[string]string{"x86-64-linux": "jmp *%rdx", "arm64-linux": "br x16"} {
		asm := listing(target)
		for _, c := range []struct {
			name     string
			jumps    int
			compares int
		}{
			{"dense", 1, 1},
			{"sparse", 0, 4},
			{"letters", 0, 2},
			{"three", 0, 3},
			{"order", 0, 2},
		} {
			_, b, found := strings.Cut(asm, "\n__fn_"+c.name+":\n")
			if !found {
				t.Fatalf("%s: no function %s in the listing", target, c.name)
			}
			b, _, _ = strings.Cut(b, ".cfi_endproc")
			if n := strings.Count(b, jump); n != c.jumps {
				t.Errorf("%s: %s has %d indirect jumps, want %d:\n%s", target, c.name, n, c.jumps, b)
			}
			if n := longestCompares(b); n > c.compares {
				t.Errorf("%s: a path of %s has %d compares, want at most %d:\n%s", target, c.name, n, c.compares, b)
			}
		}
	}
	wat := listing("wasm32-wasi")
	for name, tables := range map[string]int{"dense": 1, "sparse": 0, "three": 0} {
		loc := regexp.MustCompile(`\(func \$(__fn_)?` + name + `\b`).FindStringIndex(wat)
		if loc == nil {
			t.Fatalf("wasm32-wasi: no function %s in the listing", name)
		}
		b, _, _ := strings.Cut(wat[loc[1]:], "(func ")
		if n := strings.Count(b, "br_table"); n != tables {
			t.Errorf("wasm32-wasi: %s has %d br_table, want %d:\n%s", name, n, tables, b)
		}
		if n := strings.Count(b, "lt_s"); name == "sparse" && (n == 0 || n > 7) {
			t.Errorf("wasm32-wasi: %s has %d order compares, want a search with 7 or fewer:\n%s", name, n, b)
		}
	}
	// 4 + 6 + 9 + 12 + 4
	const want = 35
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
}

const textMatchProg = `@noinline
function word(s: string, a: i32): i32 {
  match s {
    "then" => a + 1, "else" => a * 3, "while" => a ^ 5, "match" => a - 9,
    "return" => a | 8, "import" => a & 1023, "default" => a * 7, "private" => a - 1,
    _ => 0
  }
}

function main(): i32 {
  return word("match", 20) + word("private", 3) + word("those", 1) + word("defaulT", 1);
}
`

// A match on a string reads the length one time. A path through the search has
// few compares.
func TestSelfHostStringMatchSearchesTheLength(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "texts.fern")
	if err := os.WriteFile(src, []byte(textMatchProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for target, length := range map[string]string{
		"x86-64-linux": `[ ,]8\(%r([^s]|s[^p])`,
		"arm64-linux":  `\[x\d+, #8\]`,
	} {
		out := filepath.Join(dir, target+".s")
		cmd := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", out, src, h.stdlib)
		if combined, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		text, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		_, b, found := strings.Cut(string(text), "\n__fn_word:\n")
		if !found {
			t.Fatalf("%s: no function word in the listing", target)
		}
		b, _, _ = strings.Cut(b, ".cfi_endproc")
		if n := len(regexp.MustCompile(length).FindAllString(b, -1)); n != 1 {
			t.Errorf("%s: word reads the length %d times, want 1:\n%s", target, n, b)
		}
		if n := longestCompares(b); n > 6 {
			t.Errorf("%s: a path of word has %d compares, want at most 6:\n%s", target, n, b)
		}
	}
	// 11 + 2
	const want = 13
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
}
