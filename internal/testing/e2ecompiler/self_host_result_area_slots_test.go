package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// Two result areas that do not hold parts at the same time take the same
// slots of the frame (docs/RESULT-AREA.md). Thus the frame of chain holds one
// area, not eight. An area that a later call or a later block reads keeps its
// parts.
func TestSelfHostResultAreaSlots(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(resultAreaSlotsMain), 0o644); err != nil {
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
	// One area of five words is two slots of 24 bytes. Eight are 384 bytes.
	for _, c := range []struct {
		target string
		frame  *regexp.Regexp
		most   int
	}{
		{"x86-64-linux", regexp.MustCompile(`(?s)\n__fn_chain:.*?subq \$(\d+), %rsp`), 96},
		{"arm64-linux", regexp.MustCompile(`(?s)\n__fn_chain:.*?stp x29, x30, \[sp, #-(\d+)\]!`), 144},
	} {
		t.Run(c.target+"/frame", func(t *testing.T) {
			asm, err := os.ReadFile(cli.emit(t, src, c.target))
			if err != nil {
				t.Fatal(err)
			}
			m := c.frame.FindSubmatch(asm)
			if m == nil {
				t.Fatalf("no frame of chain in the assembly")
			}
			if n, _ := strconv.Atoi(string(m[1])); n > c.most {
				t.Errorf("the frame of chain is %d bytes, want %d at most: its areas share no slots", n, c.most)
			}
		})
	}
}

const resultAreaSlotsMain = `struct Five { a: i32, b: i32, c: i32, d: i32, e: i32 }

@noinline function five(i: i32): Five {
  return Five { a: i, b: i + 1, c: i + 2, d: i + 3, e: i + 4 };
}

// Each result is read before the next call.
@noinline function chain(i: i32): i32 {
  let r1 = five(i);
  let t = r1.a + r1.e;
  let r2 = five(t);
  t += r2.b + r2.d;
  let r3 = five(t);
  t += r3.a + r3.c;
  let r4 = five(t);
  t += r4.c + r4.e;
  let r5 = five(t);
  t += r5.a + r5.b;
  let r6 = five(t);
  t += r6.d + r6.e;
  let r7 = five(t);
  t += r7.b + r7.c;
  let r8 = five(t);
  return t + r8.a + r8.e;
}

// The parts of the first result are read after the second call.
@noinline function both(i: i32): i32 {
  let p = five(i);
  let q = five(i + 100);
  if (i % 2 == 0) {
    return p.a + p.b + p.c + p.d + p.e + q.c;
  }
  return q.a + q.b + q.c + q.d + q.e + p.c;
}

// The result of one turn is read in the next turn.
@noinline function carried(n: i32): i32 {
  let prev = five(0);
  let t = 0;
  for i in 1..n {
    let cur = five(i);
    if (i % 3 == 0) {
      t += prev.e + cur.a;
    } else {
      t += prev.b + cur.d;
    }
    prev = cur;
  }
  return t + prev.c;
}

function main(): i32 {
  let t = 0;
  for i in 0..50 {
    t += chain(i) % 1000 + both(i) + carried(i);
  }
  print(t.to_string());
  if (t != 93054) {
    return 1;
  }
  return 0;
}
`
