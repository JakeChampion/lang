package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// probe keeps both arrays after the loop, so the join that selects one of
// them only reads it.
const borrowedJoinProg = `@noinline function build(n: i32, m: i32): i32[] {
  let out: i32[] = [];
  for k in 0..n {
    out = out.append(k * m);
  }
  return out;
}

@noinline function probe(n: i32): i32 {
  let a = build(n, 1);
  let b = build(n, 2);
  let s = 0;
  for k in 0..n {
    let xs = if ((k & 1) == 0) { a } else { b };
    s += xs[k];
  }
  return s + a.len() + b.len();
}

function main(): i32 {
  return probe(10);
}
`

// A join of two values that the frame holds past each read of the join
// borrows them. No arm retains its value for the join.
func TestSelfHostJoinOfHeldValuesBorrows(t *testing.T) {
	h := selfHostCLIForHost(t)
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "join.fern")
	if err := os.WriteFile(src, []byte(borrowedJoinProg), 0o644); err != nil {
		t.Fatal(err)
	}
	retains := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`(?m)^\s+addl \$1, -8\(`),
		"arm64-linux":  regexp.MustCompile(`(?m)^\s+add (w\d+), w\d+, #1\n\s+stur (w\d+), \[x\d+, #-8\]`),
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		text := string(asm)
		at := strings.Index(text, "\n__fn_probe.r:\n")
		if at < 0 {
			t.Fatalf("%s: no probe in the listing", target)
		}
		body := text[at:]
		if end := strings.Index(body, ".cfi_endproc"); end >= 0 {
			body = body[:end]
		}
		if !strings.Contains(body, "__fn_build") {
			t.Fatalf("%s: probe does not call build, so the arrays are not its own:\n%s", target, body)
		}
		if m := retains[target].FindString(body); m != "" {
			t.Errorf("%s: probe retains an array for the join (%q):\n%s", target, strings.TrimSpace(m), body)
		}
	}
	// The even reads give 0+2+4+6+8, the odd reads 2*(1+3+5+7+9), and the
	// lengths 20.
	const want = 20 + 50 + 20
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, borrowedJoinProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "borrowed-join", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}
