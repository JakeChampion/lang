package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// An index read and a closure result take their declared shape from the
// table of the module: a tuple element, a tuple in a nested array, and a
// closure that returns a tuple or an array of tuples. Each u8 part
// overflows, so a part that loses its declared width changes the sum. A
// tuple whose parts have their widths already and a nested tuple also count.
const interpShapedReadProg = `function main(): i32 {
  let ps: (u8, i64)[] = [(200u8, 1i64), (100u8, 2i64)];
  let grid: (u8, u8)[][] = [[(250u8, 10u8)], [(5u8, 6u8)]];
  let make = (x: i32): (u8, i64) => (x as u8, x as i64);
  let many = (x: u8): (u8, u8)[] => [(x, x), (x, 1u8)];
  let deep: ((u8, u64), i64)[] = [((250u8, 5u64), 7i64), ((6u8, 8u64), 9i64)];
  let widen = (x: i32): (i64, (u8, usize)) => (x as i64, (x as u8, x as usize));
  let sum = 0i64;
  for i in 0..4 {
    let p = ps[i % 2];
    sum += (p.0 + 100u8) as i64 + p.1;
    let row = grid[i % 2];
    sum += (row[0].0 + row[0].1) as i64;
    let m = make(i + 254);
    sum += (m.0 + 1u8) as i64 + m.1;
    let t = many(200u8)[1];
    sum += (t.0 + 100u8 + t.1) as i64;
    let q = deep[i % 2];
    sum += (q.0.0 + 10u8) as i64 + q.0.1 as i64 + q.1;
    let w = widen(i + 250);
    sum += w.0 + (w.1.0 + 10u8) as i64 + w.1.1 as i64;
  }
  print("sum " + sum.to_string());
  return 0;
}
`

func TestSelfHostInterpShapedRead(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(interpShapedReadProg), 0o644); err != nil {
		t.Fatal(err)
	}
	native, err := runX86_64Bin(cli.runner, cli.x86Binary(t, src)).Output()
	if err != nil {
		t.Fatalf("x86-64: %v", err)
	}
	const want = "sum 4116\n"
	if string(native) != want {
		t.Fatalf("x86-64 output:\n%s\nwant:\n%s", native, want)
	}
	out, err := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("interp: %v\n%s", err, out)
	}
	if string(out) != want {
		t.Fatalf("interp output:\n%s\nwant:\n%s", out, want)
	}
}
