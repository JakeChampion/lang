package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Pt keeps each i32 field in a word of its box. whole returns a box as
// words, and each i32 field becomes a word with the sign. field returns one
// field, and moved builds a box from the fields of another. The values
// include the two ends of i32.
const recordI32LoadProg = `struct Pt { x: i32, y: i32, name: string, z: i32 }

@noinline function field(xs: Pt[], i: i32): i32 {
  return xs[i].y;
}

@noinline function whole(xs: Pt[], i: i32): Pt {
  if (i < 0 || i >= xs.len()) {
    return Pt { x: 0, y: 0, name: "", z: 0 };
  }
  return xs[i];
}

@noinline function moved(p: Pt): Pt {
  return Pt { x: p.z, y: p.x + 1, name: p.name, z: p.y };
}

function main(): i32 {
  let xs: Pt[] = [];
  xs = xs.append(Pt { x: -2147483648, y: 2147483647, name: "a", z: -1 });
  xs = xs.append(Pt { x: -7, y: -300000, name: "bc", z: 5 });
  if (field(xs, 0) != 2147483647 || field(xs, 1) != -300000) {
    return 1;
  }
  let p = whole(xs, 0);
  if (p.x != -2147483648 || p.y != 2147483647 || p.z != -1 || p.name != "a") {
    return 2;
  }
  let q = moved(whole(xs, 1));
  if (q.x != 5 || q.y != -6 || q.z != -300000 || q.name != "bc") {
    return 3;
  }
  if ((q.y as i64) * 1000000000i64 != -6000000000i64) {
    return 4;
  }
  return 0;
}
`

// A read of an i32 field is one load of 32 bits with the sign, not a load of
// the word and an extension.
func TestSelfHostRecordI32FieldLoad(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(recordI32LoadProg), 0o644); err != nil {
		t.Fatal(err)
	}
	load := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`movslq \d+\(%r\w+\), %r\w+`),
		"arm64-linux":  regexp.MustCompile(`ldrsw x\d+, \[x\d+, #\d+\]`),
	}
	extend := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`movslq %\w+, %\w+`),
		"arm64-linux":  regexp.MustCompile(`sxtw `),
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			asm, err := os.ReadFile(cli.emit(t, src, target))
			if err != nil {
				t.Fatal(err)
			}
			text := string(asm)
			body := tailCallBody(t, text, "whole")
			if !load[target].MatchString(body) {
				t.Errorf("whole does not load an i32 field as 32 bits with the sign:\n%s", body)
			}
			if extend[target].MatchString(body) {
				t.Errorf("whole extends a loaded i32 field in a second instruction:\n%s", body)
			}
			for _, env := range []string{"", "FERN_LEAKCHECK=1", "FERN_SANITIZE=1"} {
				if stderr, code := cli.exitOf(t, recordI32LoadProg, target, env); code != 0 {
					t.Errorf("%s: exit %d, want 0\n%s", env, code, stderr)
				}
			}
		})
	}
	for _, env := range []string{"", "FERN_LEAKCHECK=1"} {
		if stderr, code := cli.exitOf(t, recordI32LoadProg, "wasm32-wasi", env); code != 0 {
			t.Errorf("wasm32-wasi %s: exit %d, want 0\n%s", env, code, stderr)
		}
	}
}
