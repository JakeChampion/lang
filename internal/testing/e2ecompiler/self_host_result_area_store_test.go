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
// the address into scratch registers first. In wide, a call spills values, so
// a word or the address loads from its slot into a scratch register that no
// value holds.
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
		for _, fn := range []string{"five", "named", "wide"} {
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

struct Wide { a: i64, b: i64, c: i64, d: i64, e: i64, f: i64 }

@noinline function bump(x: i64): i64 {
  return x * 3i64 + 1i64;
}

@noinline function wide(i: i64): Wide {
  let a = i + 1i64;
  let b = i * 2i64;
  let c = i + 3i64;
  let d = i * 4i64;
  let e = i + 5i64;
  let f = i * 6i64;
  let g = i + 7i64;
  let h = i * 8i64;
  let k = i + 9i64;
  let l = i * 10i64;
  let m = i + 11i64;
  let n = i * 12i64;
  let z = bump(i);
  return Wide { a: a + g + z, b: b + h + z, c: c + k, d: d + l, e: e + m, f: f + n };
}

function main(): i32 {
  let t = 0;
  let w = 0i64;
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
    let x = wide(i as i64);
    w += x.a + x.b + x.c + x.d + x.e + x.f;
  }
  return if (t == 15550 && k == 700i64 && ok == 97 && w == 271100i64) { 0 } else { 1 };
}
`
