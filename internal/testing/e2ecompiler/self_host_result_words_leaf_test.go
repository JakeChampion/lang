package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// A flat op that moves one word of a result calls nothing (ssa.flat_word):
// an area_set or area_get, and a ret_word. Thus a callee that only builds its
// result is a leaf: it saves no register. five builds its result in an area,
// with one store for each part. three returns its result in scalar lanes.
func TestSelfHostResultWordsLeaf(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(resultWordsLeafMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value)\n%s", code, stderr)
			}
		})
	}
	for _, c := range []struct {
		target string
		save   *regexp.Regexp
		store  *regexp.Regexp
	}{
		{"x86-64-linux", regexp.MustCompile(`pushq|subq \$\d+, %rsp`), regexp.MustCompile(`(?m)^    movq %r\w+, \d+\(%r\w+\)$`)},
		{"arm64-linux", regexp.MustCompile(`stp |sub sp, sp`), regexp.MustCompile(`(?m)^    str x\d+, \[x\d+, #\d+\]$`)},
	} {
		t.Run(c.target+"/leaf", func(t *testing.T) {
			asm, err := os.ReadFile(cli.emit(t, src, c.target))
			if err != nil {
				t.Fatal(err)
			}
			for _, fn := range []string{"five", "three"} {
				m := regexp.MustCompile(`(?s)\n__fn_` + fn + `:\n(.*?)\n    ret\n`).FindSubmatch(asm)
				if m == nil {
					t.Fatalf("no body of %s in the assembly", fn)
				}
				if c.save.Match(m[1]) {
					t.Errorf("%s saves registers or makes a frame, want a leaf:\n%s", fn, m[1])
				}
				if fn != "five" {
					continue
				}
				if n := len(c.store.FindAll(m[1], -1)); n != 5 {
					t.Errorf("five stores %d parts with one instruction each, want 5:\n%s", n, m[1])
				}
			}
		})
	}
}

const resultWordsLeafMain = `struct Five { a: i32, b: i32, c: i32, d: i32, e: i32 }

struct Three { a: i32, b: i32, c: i32 }

@noinline function five(i: i32): Five {
  return Five { a: i, b: i + 1, c: i + 2, d: i + 3, e: i + 4 };
}

@noinline function three(i: i32): Three {
  return Three { a: i * 3, b: i + 1, c: i - 2 };
}

@noinline function sum(i: i32): i32 {
  let r = five(i);
  let q = three(i);
  return r.a + r.b + r.c + r.d + r.e + q.a + q.b * q.c;
}

function main(): i32 {
  let t = 0;
  for i in 0..10 {
    t += sum(i);
  }
  print(t.to_string());
  if (t != 680) {
    return 1;
  }
  return 0;
}
`
