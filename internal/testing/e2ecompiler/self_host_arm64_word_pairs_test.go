package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const wordPairsProgram = `struct Knot { a: i64, b: i64, c: i64, d: i64, next: Link }
enum Link { End, More(Knot) }

@noinline function make(a: i64, b: i64, c: i64, d: i64, next: Link): Link {
  return More(Knot { a: a, b: b, c: c, d: d, next: next });
}

@noinline function total(l: Link): i64 {
  return match l {
    End => 0,
    More(c) => c.a + c.b * 10 + c.c * 100 + c.d * 1000 + total(c.next) * 3,
  };
}

// A later load can take the register of the box.
@noinline function walk(l: Link): i64 {
  let at = l;
  let sum: i64 = 0;
  while true {
    match at {
      End => { return sum; },
      More(c) => {
        sum = sum * 7 + c.d - c.c * c.b + c.a;
        at = c.next;
      },
    }
  }
}

@noinline function swapped(c: Knot): Knot {
  return Knot { a: c.b, b: c.a, c: 0, d: c.c, next: End };
}

function main(): i32 {
  let l: Link = End;
  for i in 0..5 {
    let k = i as i64;
    l = make(k, k + 1, k * 2, 9 - k, l);
  }
  print(total(l).to_string());
  print(walk(l).to_string());
  let s = swapped(Knot { a: 1, b: 2, c: 3, d: 4, next: l });
  print((s.a * 1000 + s.b * 100 + s.c * 10 + s.d).to_string());
  return 0;
}
`

// Two adjacent words of a box go to and from registers in one instruction.
func TestSelfHostArm64WordPairs(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte("import \"std/i64\";\n"+wordPairsProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	for fn, op := range map[string]string{"make": "stp", "total": "ldp"} {
		body := tailCallBody(t, string(raw), fn)
		if !regexp.MustCompile(`(?m)^\s+` + op + ` x\d+, x\d+, \[x(?:[013-9]|1\d|2[0-8]), #\d+\]$`).MatchString(body) {
			t.Errorf("%s has no %s of two words of a box:\n%s", fn, op, body)
		}
	}
	type cell struct{ a, b, c, d int }
	sum, total := 0, 0
	for i := 0; i < 5; i++ {
		c := cell{i, i + 1, i * 2, 9 - i}
		total = c.a + c.b*10 + c.c*100 + c.d*1000 + total*3
	}
	for i := 4; i >= 0; i-- {
		c := cell{i, i + 1, i * 2, 9 - i}
		sum = sum*7 + c.d - c.c*c.b + c.a
	}
	want := strconv.Itoa(total) + "\n" + strconv.Itoa(sum) + "\n2103"
	_, qemu := arm64Tooling(t)
	out, err := runArm64Bin(qemu, cli.arm64Binary(t, src)).CombinedOutput()
	if got := strings.TrimSpace(string(out)); err != nil || got != want {
		t.Fatalf("%v: got %q, want %q", err, got, want)
	}
}
