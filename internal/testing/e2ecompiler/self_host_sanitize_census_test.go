package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Two raw blocks leak, of 60 and 100 bytes. A raw block has no shape.
const censusRawLeakSrc = `function main(): i32 {
  unsafe {
      let a: usize = __alloc(60);
      let b: usize = __alloc(60);
      let c: usize = __alloc(100);
      __free(a, 60);
      if (b == c) { return 9; }
      return 42;
  }
}
`

// A raw block of 16 bytes leaks with the header word of a Chain$Link box at
// the place where a box of a -sanitize build has it. TAG is the word that
// make writes, which the test reads from the asm first.
const censusShapeLeakSrc = `enum Chain { Link(i32, Chain), End }
@noinline function make(n: i32): Chain { return Link(n, Link(n + 1, End)); }
@noinline function sum(c: Chain): i32 { return match (c) { Link(v, rest) => v + sum(rest), End => 0 }; }
function main(): i32 {
  let c = make(args().len() + 2);
  unsafe {
    let q: usize = __alloc(16);
    __store_i32(q + 12, TAG);
  }
  return sum(c) - 7;
}
`

// Two Chain$Link boxes, one Pt box and one raw block leak. The count of the
// first element of each array gets one more reference, which nothing drops.
const censusBoxLeakSrc = `enum Chain { Link(i32, Chain), End }
struct Pt { x: i32, y: i32 }
@noinline function make(n: i32): Chain { return Link(n, Link(n + 1, End)); }
@noinline function sum(c: Chain): i32 { return match (c) { Link(v, rest) => v + sum(rest), End => 0 }; }
@noinline function pt(n: i32): Pt { return Pt { x: n, y: n + 1 }; }
function main(): i32 {
  let cs: Chain[] = [make(args().len() + 2)];
  let ps: Pt[] = [pt(args().len() + 3), pt(5)];
  unsafe {
    __fern_rc_inc(__load_ptr(cs as usize + 8));
    __fern_rc_inc(__load_ptr(ps as usize + 8));
    let q: usize = __alloc(60);
  }
  return sum(cs[0]) + ps[0].x - 11;
}
`

// An E$A box becomes an E$B box in place, and a second E$A box becomes a
// tuple in place. Each of the two leaks.
const censusReuseLeakSrc = `enum E { A(i32, i32), B(i32, i32) }
@noinline function mk(n: i32): E { return A(n, n + 1); }
@noinline function flip(e: E): E { return match (e) { A(x, y) => B(y, x), B(x, y) => A(y, x) }; }
@noinline function tup(e: E): (i32, i32, i32) { return match (e) { A(x, y) => (x, y, 1), B(x, y) => (y, x, 2) }; }
function main(): i32 {
  let es: E[] = [flip(mk(args().len() + 3))];
  let ts: (i32, i32, i32)[] = [tup(mk(args().len() + 5))];
  unsafe {
    __fern_rc_inc(__load_ptr(es as usize + 8));
    __fern_rc_inc(__load_ptr(ts as usize + 8));
  }
  let (a, b, c) = ts[0];
  return match (es[0]) { A(x, y) => 1, B(x, y) => x - y - 1 } + a + b + c - 14;
}
`

var shapeWordRe = regexp.MustCompile(`movl \$(\d+), -4\(%r\w+\)`)

// Under -sanitize the census names each shape that leaked, with its number
// of blocks and bytes. A block whose header is no shape of the program
// counts as a block with no shape. A clean run prints no census line.
func TestSelfHostSanitizeCensusNamesTheShape(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	src := filepath.Join(t.TempDir(), "probe.fern")
	if err := os.WriteFile(src, []byte(strings.Replace(censusShapeLeakSrc, "TAG", "1", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	asm, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	m := shapeWordRe.FindStringSubmatch(tailCallBody(t, string(asm), "make"))
	if m == nil {
		t.Fatalf("make writes no header word:\n%s", tailCallBody(t, string(asm), "make"))
	}
	cases := []struct {
		name, src string
		want      []string
	}{
		{"raw", censusRawLeakSrc, []string{"fern-sanitizer: leak 168 bytes in 2 blocks", "fern-sanitizer:  2 blocks with no shape, 168 bytes"}},
		{"shape", strings.Replace(censusShapeLeakSrc, "TAG", m[1], 1), []string{"fern-sanitizer: leak 16 bytes in 1 blocks", "fern-sanitizer:  1 Chain$Link, 16 bytes"}},
		{"no-shape", strings.Replace(censusShapeLeakSrc, "TAG", "1", 1), []string{"fern-sanitizer:  1 blocks with no shape, 16 bytes"}},
		{"box", censusBoxLeakSrc, []string{"fern-sanitizer: leak 160 bytes in 4 blocks", "fern-sanitizer:  1 blocks with no shape, 64 bytes", "fern-sanitizer:  2 Chain$Link, 64 bytes", "fern-sanitizer:  1 Pt, 32 bytes"}},
		{"reuse", censusReuseLeakSrc, []string{"fern-sanitizer: leak 64 bytes in 2 blocks", "fern-sanitizer:  1 blocks with no shape, 40 bytes", "fern-sanitizer:  1 E$B, 24 bytes"}},
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		for _, c := range cases {
			t.Run(target+"/"+c.name, func(t *testing.T) {
				r := quarantineBuild(t, cli, qemu, target, c.src, []string{"-sanitize"})
				for _, want := range c.want {
					if !strings.Contains(r.stderr, want) {
						t.Errorf("stderr has no %q:\n%s", want, r.stderr)
					}
				}
				if strings.Contains(r.stderr, "E$A") {
					t.Errorf("the census names the shape that a box had before its reuse:\n%s", r.stderr)
				}
			})
		}
		t.Run(target+"/clean", func(t *testing.T) {
			r := quarantineBuild(t, cli, qemu, target, strings.Replace(censusShapeLeakSrc, "    let q: usize = __alloc(16);\n    __store_i32(q + 12, TAG);\n", "", 1), []string{"-sanitize"})
			if r.code != 0 || strings.Contains(r.stderr, "fern-sanitizer") {
				t.Errorf("exit %d, want a clean run\n%s", r.code, r.stderr)
			}
		})
	}
}
