package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A callee writes each word of an area result with one store from the
// register that holds the word. The stack arm of the store moved the word and
// the address into scratch registers first.
func TestSelfHostResultAreaStore(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(resultAreaStoreMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
	for target, staged := range map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`movq %\w+, %rcx\n\s+movq %rax, \d+\(%rcx\)`),
		"arm64-linux":  regexp.MustCompile(`mov x0, x\d+\n\s+str x1, \[x0, #\d+\]`),
	} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		for _, fn := range []string{"five", "named"} {
			body := condBranchBody(t, string(asm), fn)
			if m := staged.FindString(body); m != "" {
				t.Errorf("%s %s: an area store goes through scratch registers:\n%s\n\n%s", target, fn, m, body)
			}
		}
	}
}

const resultAreaStoreMain = `struct Five { a: i32, b: i32, c: i32, d: i32, e: i32 }
struct Named { n: i32, name: string, tags: string[], k: i64, ok: boolean }

@noinline function five(i: i32): Five {
  return Five { a: i, b: i + 1, c: i + 2, d: i + 3, e: i + 4 };
}

@noinline function named(i: i32, s: string, t: string[]): Named {
  return Named { n: i, name: s, tags: t, k: 7i64, ok: i > 2 };
}

function main(): i32 {
  let t = 0;
  let k = 0i64;
  let ok = 0;
  for i in 0..100 {
    let r = five(i);
    t += r.a + r.e;
    let m = named(i, "x", ["a", "b"]);
    t += m.n + m.name.len() + m.tags.len();
    k += m.k;
    if (m.ok) {
      ok += 1;
    }
  }
  return if (t == 15550 && k == 700i64 && ok == 97) { 0 } else { 1 };
}
`
