package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// probe keeps a and b after the loop, and the join xs only reads its value.
const joinBorrowProg = `@noinline function build(n: i32, m: i32): i32[] {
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

// A join of two arrays that the frame keeps borrows them
// (ssaunits.borrows_join): the arms of the loop count nothing, and probe
// changes a count only to release a and b after the loop.
func TestSelfHostJoinOfKeptArraysBorrows(t *testing.T) {
	h := selfHostCLIForHost(t)
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "join.fern")
	if err := os.WriteFile(src, []byte(joinBorrowProg), 0o644); err != nil {
		t.Fatal(err)
	}
	counts := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`(?m)^\s+(addl|subl) \$1, -8\(`),
		"arm64-linux":  regexp.MustCompile(`(?m)^\s+stur w\d+, \[x\d+, #-8\]`),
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
		if got := len(counts[target].FindAllString(body, -1)); got != 2 {
			t.Errorf("%s: probe changes a count %d times, want 2 (the release of a and of b):\n%s", target, got, body)
		}
	}
	// The even turns read k and the odd turns read 2k: 20 + 50, plus the
	// two lengths of 10.
	const want = 90
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, joinBorrowProg, target, "FERN_LEAKCHECK=1", "FERN_SANITIZE=1")
		if code != want {
			t.Fatalf("%s: exit %d, want %d\n%s", target, code, want, stderr)
		}
		allocs, frees, live := parseLeakcheck(t, "join-borrow", stderr)
		if allocs != frees || live != 0 {
			t.Errorf("%s: allocs=%d frees=%d live_bytes=%d, want a balanced census", target, allocs, frees, live)
		}
	}
}
