package e2ecompiler

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// mergedWritesProgram has n branches in a row. Each side of a branch writes to
// the same array, so there are 2 to the power n paths to the first array.
func mergedWritesProgram(n int) string {
	var src strings.Builder
	src.WriteString("@noinline function f(own w: i32[], x: i32): i32 {\n  if (w.len() < 80) { return 1; }\n")
	for i := range n {
		fmt.Fprintf(&src, "  if ((x >> %d & 1) == 0) { w = w.with(%d, x); } else { w = w.with(%d, 1); }\n", i%31, i%64, (i+7)%64)
	}
	src.WriteString("  let s = 0;\n  for i in 0..64 { s = s + w[i]; }\n  return s & 63;\n}\n")
	src.WriteString("import \"std/process\";\n\nfunction main(): i32 { return f(__alloc_i32(80), process.arguments().len()); }\n")
	return src.String()
}

// The search for the length of an array visits each phi one time (#21595).
// The compile takes less than a second. A search through each path does not
// end before the limit.
func TestSelfHostLengthSearchVisitsEachMergeOnce(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(mergedWritesProgram(60)), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	args := cli.compileCmd("x86-64-linux", filepath.Join(dir, "main.s"), src, "-emit", "asm", "-jobs", "1").Args
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile: %v (%v)\n%s", err, ctx.Err(), out)
	}
}

// swapped and nested put a shorter array into the loop, so the length of the
// first array does not prove their reads. kept always has the first array.
const lengthMergeProg = `import "std/process";

@noinline function swapped(own a: i32[], m: i32, n: i32): i32 {
  let s = 0;
  let len = a.len();
  for i in 0..len {
    if (i == n) { a = __alloc_i32(m); } else { a = a.with(i, i); }
    s = s + a[i];
  }
  return s;
}
@noinline function nested(own a: i32[], m: i32, n: i32): i32 {
  let s = 0;
  let len = a.len();
  for r in 0..2 {
    for i in 0..len {
      if (r == n && i == 0) { a = __alloc_i32(m); } else { a = a.with(i, 1); }
      s = s + a[i];
    }
  }
  return s;
}
@noinline function kept(own a: i32[], n: i32): i32 {
  let s = 0;
  for r in 0..2 {
    for i in 0..a.len() {
      if (i == n) { a = a.with(i, 5); } else { a = a.with(i, 1); }
      s = s + a[i];
    }
  }
  return s;
}
function main(): i32 {
  let n = process.arguments().len();
  if (n == 1) { return kept(__alloc_i32(8), 3) + swapped(__alloc_i32(8), 8, 9) + nested(__alloc_i32(4), 4, 9); }
  if (n == 2) { return swapped(__alloc_i32(8), 4, 2); }
  return nested(__alloc_i32(8), 4, 1);
}
`

func TestSelfHostLengthOfMergedArrays(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(lengthMergeProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			for args, want := range []int{60, 134, 134} {
				stderr, code := cli.exitOfFileArgs(t, src, target, nil, make([]string, args))
				if code != want || (want == 134) != strings.Contains(stderr, "array index out of range") {
					t.Errorf("%d arguments: exit %d, want %d\n%s", args, code, want, stderr)
				}
			}
		})
	}
}
