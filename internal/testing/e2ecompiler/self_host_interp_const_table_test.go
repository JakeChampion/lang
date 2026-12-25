package e2ecompiler

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// Two million reads of a constant table of 4,096 entries finish well inside
// the budget: a read gives the value that the table has, and does not build
// the table.
func TestSelfHostInterpConstantTableReadIsConstantTime(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const entries = 4096
	var table strings.Builder
	sum := 0
	for i := 0; i < entries; i++ {
		if i > 0 {
			table.WriteString(", ")
		}
		fmt.Fprintf(&table, "%d", i*7919%1000)
	}
	const reads = 2000000
	for i := 0; i < reads; i++ {
		sum = (sum + (i%entries)*7919%1000) % 1000003
	}
	prog := fmt.Sprintf(`const TABLE: i32[] = [%s];

function main(): i32 {
  let sum: i32 = 0;
  let i: i32 = 0;
  while (i < %d) {
    sum = (sum + TABLE[i %% %d]) %% 1000003;
    i = i + 1;
  }
  print(sum);
  return 0;
}
`, table.String(), reads, entries)
	src := filepath.Join(t.TempDir(), "table_reads.fern")
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	const budget = time.Minute
	cmd := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	timer := time.AfterFunc(budget, func() { cmd.Process.Kill() })
	err := cmd.Wait()
	timer.Stop()
	elapsed := time.Since(start)
	if elapsed >= budget {
		t.Fatalf("fern -interp took longer than %v for %d reads of a constant table", budget, reads)
	}
	if want := fmt.Sprintf("%d\n", sum); err != nil || out.String() != want {
		t.Fatalf("fern -interp: %v, output %q; want %q", err, out.String(), want)
	}
	t.Logf("%d reads in %v", reads, elapsed)
}

// A constant table keeps its value when a program changes a copy of it: a
// local, a parameter that the callee owns, a struct field, and a row. The
// self-host interpreter, the Go interpreter and the x86-64 build must print
// the same.
func TestSelfHostInterpConstantTableKeepsItsValue(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := buildFernCLIBin(t)
	src := filepath.Join(t.TempDir(), "table_values.fern")
	prog := `const TABLE: i32[] = [3, 1, 4, 1, 5];
const NAMES: string[] = ["left", "right"];
const GRID: i32[][] = [[1, 2], [3, 4]];
const SCALE: i32 = 7;

struct Holder { cells: i32[] }

function changed(): i32[] {
  let t = TABLE;
  t = t.with(0, 99);
  return t;
}

function grown(): i32[] {
  let t = TABLE;
  t = t.append(9);
  return t;
}

function filled(own t: i32[]): i32[] {
  for i in 0..t.len() {
    t = t.with(i, t[i] * SCALE);
  }
  return t;
}

function total(t: i32[]): i32 {
  let sum = 0;
  for v in t {
    sum = sum + v;
  }
  return sum;
}

function main(): i32 {
  let a = changed();
  let b = grown();
  print(f"{a[0]} {TABLE[0]} {b.len()} {TABLE.len()}");
  let c = filled(TABLE);
  print(f"{total(c)} {total(TABLE)}");
  let h = Holder { cells: TABLE };
  h = Holder { cells: h.cells.with(4, 0) };
  print(f"{total(h.cells)} {total(TABLE)}");
  let g = GRID;
  g = g.with(0, g[0].with(1, 50));
  let row = GRID[1];
  row = row.with(0, 60);
  print(f"{g[0][1]} {row[0]} {GRID[0][1]} {GRID[1][0]}");
  let n = NAMES;
  n = n.with(0, "up").append("down");
  print(f"{n[0]} {n.len()} {NAMES[0]} {NAMES.len()}");
  let again = filled(changed());
  print(f"{again[0]} {TABLE[0]} {total(TABLE)}");
  return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	const want = "99 3 6 5\n98 14\n9 14\n50 60 2 3\nup 3 left 2\n693 3 14\n"
	sOut, sErr, sCode := runInterpCLI(t, runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib), "")
	oOut, oErr, oCode := runInterpCLI(t, exec.Command(oracle, "-interp", src), "")
	xOut, xErr, xCode := runInterpCLI(t, runX86_64Bin(cli.runner, cli.x86Binary(t, src)), "")
	if sOut != want || sCode != 0 || oOut != want || oCode != 0 || xOut != want || xCode != 0 {
		t.Errorf("want %q from each run\n"+
			"fern -interp:        exit %d\nstdout:\n%s\nstderr:\n%s\n"+
			"fern-oracle -interp: exit %d\nstdout:\n%s\nstderr:\n%s\n"+
			"x86-64:              exit %d\nstdout:\n%s\nstderr:\n%s",
			want, sCode, sOut, sErr, oCode, oOut, oErr, xCode, xOut, xErr)
	}
}

// The REPL takes a constant, and a later declaration of the same name gives
// the constant its new value.
func TestSelfHostREPLConstantTable(t *testing.T) {
	in := strings.Join([]string{
		"const T: i32[] = [3, 1, 4];",
		"T",
		"let u = T.with(0, 9);",
		"u",
		"T",
		"const T: i32[] = [2, 7];",
		"T",
		"u",
		"",
	}, "\n")
	want := strings.Join([]string{
		"fern REPL — Ctrl+D to exit",
		"> > [3, 1, 4]",
		"> > [9, 1, 4]",
		"> [3, 1, 4]",
		"> > [2, 7]",
		"> [9, 1, 4]",
		"> ",
		"",
	}, "\n")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-repl", e2eharness.SelfHostStdlibRoot(t))
	cmd.Stdin = strings.NewReader(in)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || string(out) != want || stderr.Len() > 0 {
		t.Errorf("%v\n--- got ---\n%s\n--- want ---\n%s\n--- stderr ---\n%s", err, out, want, stderr.String())
	}
}
