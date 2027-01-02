package e2ecompiler

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The program has a source function, a method, a closure, a function value, a
// drop helper, a string literal and runtime helpers.
const sizeReportSrc = `struct Node { name: string, next: Node[] }

@noinline
function (n: Node) depth(): i32 {
  return if n.next.len() == 0 { 1 } else { 1 + n.next[0].depth() };
}

@noinline
function link(name: string, own next: Node[]): Node {
  return Node { name: name + "a literal of the report", next: next };
}

@noinline
function shown(n: i32): string {
  return "<" + n.to_string() + ">";
}

@noinline
function each(f: (i32) => string, n: i32): string {
  let out = "";
  for i in 0..n {
    out += f(i);
  }
  return out;
}

function main(): i32 {
  let n = link("b", [link("c", [])]);
  let k = n.depth();
  print(n.name + each((i: i32): string => shown(i + k), k) + each(shown, k));
  return 0;
}
`

const sizeReportKernelSrc = `@noinline
function (n: i64) scaled(): i64 {
  return n * 3i64 + 1i64;
}

function main(): i32 {
  unsafe {
    __store_i64(1048576 as usize, __load_i64(1048576 as usize).scaled());
  }
  return 0;
}
`

type sizeRow struct {
	Bytes                              int
	Kind, Origin, Module, Name, Symbol string
}

type sizeReport struct {
	Bytes  int
	Target string
	Rows   []sizeRow
}

func (r sizeReport) has(kind, origin, name string) bool {
	for _, row := range r.Rows {
		if row.Kind == kind && row.Origin == origin && strings.Contains(row.Name, name) {
			return true
		}
	}
	return false
}

// runSizeReport builds src with a report in JSON and checks that the rows add
// up to the size of the image.
func runSizeReport(t *testing.T, cli *selfHostCLI, src string, flags ...string) sizeReport {
	t.Helper()
	dir := t.TempDir()
	path, out := filepath.Join(dir, "in.fern"), filepath.Join(dir, "out")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	args := append([]string{"-size-report", "json", "-o", out}, flags...)
	cmd := runX86_64Bin(cli.runner, cli.bin, append(args, path, cli.stdlib)...)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v: %s", err, stderr.String())
	}
	var r sizeReport
	if err := json.Unmarshal([]byte(stdout.String()), &r); err != nil {
		t.Fatalf("%v in:\n%s", err, stdout.String())
	}
	image, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	sum := 0
	for _, row := range r.Rows {
		if row.Bytes <= 0 || row.Name == "" {
			t.Errorf("an empty row: %+v", row)
		}
		sum += row.Bytes
	}
	if int64(sum) != image.Size() || r.Bytes != sum {
		t.Errorf("the rows have %d bytes, the total is %d and the image has %d", sum, r.Bytes, image.Size())
	}
	return r
}

func TestSelfHostSizeReport(t *testing.T) {
	cli := buildSelfHostCLI(t)
	elf := [][]string{nil, {"-g"}, {"-sections"}, {"-pie"}, {"-harden"}, {"-shared"}}
	for _, c := range []struct {
		target, literal string
		flags           [][]string
	}{
		{"x86-64-linux", "string", elf},
		{"arm64-linux", "string", elf},
		{"x86-64-android", "string", [][]string{nil}},
		{"arm64-android", "string", [][]string{nil}},
		{"arm64-darwin", "string", [][]string{nil, {"-g"}}},
		{"wasm32-wasi", "", [][]string{nil, {"-g"}, {"-emit", "core-module"}, {"-emit", "command-module"}}},
	} {
		for _, flags := range c.flags {
			t.Run(c.target+strings.Join(flags, ""), func(t *testing.T) {
				r := runSizeReport(t, cli, sizeReportSrc, append([]string{"-target", c.target}, flags...)...)
				if r.Target != c.target {
					t.Errorf("the target is %q", r.Target)
				}
				for _, want := range [][3]string{
					{"function", "source", "shown"},
					{"function", "source", "Node.depth"},
					{"function", "closure", "main$"},
					{"function", "drop helper", "Node"},
					{"function", "runtime", "__fern_alloc"},
					{"literal", c.literal, "a literal of the report"},
					{"format", "", ""},
				} {
					if !r.has(want[0], want[1], want[2]) {
						t.Errorf("no row %q", want)
					}
				}
			})
		}
	}
	for target, ram := range map[string]string{"arm64-kernel": kernelRAM, "x86-64-kernel": "1M,64M"} {
		t.Run(target, func(t *testing.T) {
			r := runSizeReport(t, cli, sizeReportKernelSrc, "-target", target, "-ram", ram)
			if !r.has("function", "source", "scaled") {
				t.Errorf("no row of the method: %+v", r.Rows)
			}
		})
	}
}

// Without -o the report is the only output. A form that writes no image, and a
// report form that does not exist, are refused.
func TestSelfHostSizeReportText(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "in.fern")
	if err := os.WriteFile(path, []byte(sizeReportSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(flags ...string) (string, string, bool) {
		cmd := runX86_64Bin(cli.runner, cli.bin, append(flags, path, cli.stdlib)...)
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		return stdout.String(), stderr.String(), err == nil
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-darwin", "wasm32-wasi"} {
		out, stderr, ok := run("-target", target, "-size-report", "text")
		head, rest, _ := strings.Cut(out, " bytes\n")
		total, err := strconv.Atoi(strings.TrimPrefix(head, target+": "))
		if !ok || err != nil {
			t.Fatalf("%s: %v %s:\n%.400s", target, err, stderr, out)
		}
		for part, text := range strings.SplitN(rest, "\n\n", 2) {
			sum := 0
			for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
				n, err := strconv.Atoi(strings.Fields(line)[0])
				if err != nil {
					t.Fatalf("%s: line %q: %v", target, line, err)
				}
				sum += n
			}
			if sum != total {
				t.Errorf("%s: part %d has %d bytes of %d", target, part, sum, total)
			}
		}
	}
	for want, flags := range map[string][]string{
		`-size-report takes text or json (got "xml")`: {"-size-report", "xml"},
		"-emit asm writes none":                       {"-size-report", "text", "-emit", "asm"},
		"-run":                                        {"-size-report", "text", "-run"},
	} {
		if _, stderr, ok := run(flags...); ok || !strings.Contains(stderr, want) {
			t.Errorf("%v: ok %v, want %q in %q", flags, ok, want, stderr)
		}
	}
}
