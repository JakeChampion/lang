package e2ecompiler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

type remarkRow struct {
	Line     int    `json:"line"`
	Col      int    `json:"col"`
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	Remark   struct {
		Pass     string            `json:"pass"`
		Function string            `json:"function"`
		Done     bool              `json:"done"`
		Reason   string            `json:"reason"`
		Data     map[string]string `json:"data"`
	} `json:"remark"`
}

func remarkRows(t *testing.T, stderr string) []remarkRow {
	t.Helper()
	var rows []remarkRow
	for _, line := range strings.Split(strings.TrimSpace(stderr), "\n") {
		if line == "" {
			continue
		}
		var row remarkRow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("a remark is not JSON: %v\n%s", err, line)
		}
		rows = append(rows, row)
	}
	return rows
}

// Each line with a `want` comment gets the remarks that the comment names.
const remarkSource = `import "std/array";
import "std/i32";
import "std/ndarray";
import "std/option";
import "std/process";

enum Tree { Leaf, Node(Tree, i32, Tree) }

function fact(n: i32): i32 {
  if n < 2 {
    return 1;
  }
  n * fact(n - 1) // want: inline/recursive
}

@noinline
function neither(xs: i32[], i: i32): i32 {
  xs[i] // want: bounds/range-unknown
}

@noinline
function not_negative(xs: i32[], i: i32): i32 {
  if i < 0 {
    return 0;
  }
  xs[i] // want: bounds/length-unknown
}

@noinline
function below_length(xs: i32[], i: i32): i32 {
  if i >= xs.len() {
    return 0;
  }
  xs[i] // want: bounds/sign-unknown
}

@noinline
function squares(own out: i32[]): i32[] {
  for i in 0..out.len() { // want: vectors/vectorized
    out = out.with(i, i * i); // want: kernels/element-computed reuse/sole-owner
  }
  out
}

@noinline
function sevens(own out: i32[]): i32[] {
  for i in 0..out.len() {
    out = out.with(i, 7); // want: kernels/kernel
  }
  out
}

@noinline
function marks(own out: i32[], stop: i32): i32[] {
  for i in 0..out.len() {
    if i == stop {
      break;
    }
    out = out.with(i, 7); // want: kernels/loop-shape
  }
  out
}

@noinline
function smooth(own c: i32[]): i32[] {
  for i in 1..c.len() { // want: vectors/overlap
    c = c.with(i, c[i - 1] + c[i]);
  }
  c
}

@noinline
function norm(a: f64[]): f64 {
  let t = 0.0;
  for x in a { // want: vectors/float-order
    t = t + x * x;
  }
  t
}

@noinline
function until(a: i32[], stop: i32): i32 {
  let t = 0;
  for x in a { // want: vectors/branches
    if x == stop {
      return t;
    }
    t = t + x;
  }
  -1
}

@noinline
function mixed(a: i32[], k: i32): i32 {
  let t = 0;
  for x in a { // want: vectors/costly
    if x == k {
      let y = (x ^ 77) * 3 + (x >> 3) * 5;
      t += (y ^ y >> 7) * 9 + (y << 3) * (x + 5) - (y & 255) * 7;
    }
  }
  t
}

@noinline
function positive(a: i32[]): i32 {
  let t = 1;
  for x in a { // want: vectors/vectorized
    if x > 0 {
      t = t + x;
    }
  }
  for x in a { // want: vectors/order
    t = t * 3 + x;
  }
  for i in 0..a.len() { // want: vectors/effect
    t = t + 100 / (a[i] + 1);
  }
  for i in 0..a.len() { // want: vectors/check
    t = t + a[i / 2 * t];
  }
  t
}

@noinline
function triples(own c: i64[], a: i64[]): i64[] {
  for i in 0..c.len() { // want: vectors/operator
    c = c.with(i, a[i] * 3i64);
  }
  c
}

@noinline
function longer(xs: i32[], v: i32): i32 {
  let ys = xs.append(v); // want: reuse/receiver-borrowed
  xs.len() + ys.len()
}

@noinline
function grown(t: Tree, n: i32): Tree {
  Node(t, n, Leaf) // want: reuse/no-donor
}

function size(t: Tree): i32 {
  match t {
    Leaf => 0,
    Node(a, _, b) => 1 + size(a) + size(b),
  }
}

@noinline
function busy(a: i32, b: i32, c: i32, d: i32, e: i32, f: i32): i32 {
  let t = fact(a);
  let u = fact(b); // want: registers/calls
  let v = fact(c);
  let w = fact(d);
  let x = fact(e);
  let y = fact(f);
  t * a + u * b + v * c + w * d + x * e + y * f
}

@noinline
function crowded(xs: i32[], n: i32): i32 {
  let a = n * 3;
  let b = n ^ 5;
  let c = n * 7;
  let d = n ^ 9;
  let e = n * 11;
  let f = n ^ 13; // want: registers/pressure
  let g = n * 15;
  let h = n ^ 17;
  let i = n * 19;
  let j = n ^ 21;
  let k = n * 23;
  let l = n ^ 25;
  let m = n * 27;
  let o = n ^ 29;
  let p = n * 31;
  let s = 0;
  for x in xs {
    s = s * a + x ^ b;
    s = s * c + x ^ d;
    s = s * e + x ^ f;
    s = s * g + x ^ h;
    s = s * i + x ^ j;
    s = s * k + x ^ l;
    s = s * m + x ^ o;
    s = s * p + x;
  }
  s
}

@noinline
function apply(f: (i32) => i32, v: i32): i32 {
  f(v) // want: inline/callee-unknown
}

function tail(s: str): str {
  s[1:].unwrap_or(s)
}

@noinline
function total(xs: i32[]): i32 {
  let ys = xs.map((x: i32): i32 => x + 1); // want: fusion/intermediate-shared
  ys.reduce((a: i32, b: i32): i32 => a + b).unwrap_or(0) + ys.len() // want: inline/inlined
}

@noinline
function fused(xs: i32[]): i32 {
  xs.map((x: i32): i32 => x * 3).fold(0, (a: i32, b: i32): i32 => a + b) // want: fusion/fused
}

@noinline
function doubled(m: ndarray.NdArray[f64]): f64 {
  let d = m.map((x: f64): f64 => x * 2.0 + 1.0); // want: kernels/element-not-literal-scale
  d.get_unchecked([0])
}

function main(): i32 {
  let n = process.arguments().len();
  let xs = [n, 2, 3, 4];
  let t = grown(Leaf, n);
  let s = neither(xs, n) + not_negative(xs, n + 1) + below_length(xs, n * 2); // want: inline/not-allowed
  s += longer(xs, n) + total(xs) + fused(xs) + crowded(xs, n);
  s += marks(sevens(squares([n, 2, 3])), 1)[0] + size(t) + size(grown(t, 2)) + busy(n, n + 2, n + 3, n + 4, n + 5, n + 6);
  s += apply((v: i32): i32 => v * s, 3) + tail("abc").len() + tail("defg").len(); // want: inline/view
  s += smooth([n, 4, 5])[2] + norm([n as f64, 2.0]) as i32 + positive([0, 0, 0]) + mixed([0, n], 5) + until([n, 2], 3) + triples([1i64, n as i64], [3i64, n as i64])[1] as i32;
  s += doubled(ndarray.from_flat([1.0, 2.0], [2])) as i32;
  print(s.to_string());
  0
}
`

func TestSelfHostRemarks(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	_, stderr, code := arrayReportCLI(t, remarkSource, nil, "-O", "-target", "x86-64-linux", "-remarks", "all", "-diag-format", "json", "-o", out)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, stderr)
	}
	rows := remarkRows(t, stderr)
	got := map[int]map[string]bool{}
	for _, row := range rows {
		if row.Severity != "remark" || row.Code != row.Remark.Pass+"/"+row.Remark.Reason || row.Message == "" || row.Remark.Function == "" || row.Col < 1 {
			t.Errorf("a remark has a wrong or an empty part: %+v", row)
		}
		if got[row.Line] == nil {
			got[row.Line] = map[string]bool{}
		}
		got[row.Line][row.Code] = true
	}
	for i, line := range strings.Split(remarkSource, "\n") {
		_, want, found := strings.Cut(line, "// want: ")
		if !found {
			continue
		}
		for _, code := range strings.Fields(want) {
			if !got[i+1][code] {
				t.Errorf("line %d has no remark %s, it has %v\n%s", i+1, code, got[i+1], line)
			}
		}
	}
}

func TestSelfHostRemarksSelectPasses(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	_, stderr, code := arrayReportCLI(t, remarkSource, nil, "-O", "-target", "x86-64-linux", "-remarks", "bounds,registers", "-diag-format", "json", "-o", out)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, stderr)
	}
	passes := map[string]int{}
	for _, row := range remarkRows(t, stderr) {
		passes[row.Remark.Pass]++
	}
	if len(passes) != 2 || passes["bounds"] == 0 || passes["registers"] == 0 {
		t.Errorf("-remarks bounds,registers gave %v", passes)
	}
	_, stderr, code = arrayReportCLI(t, remarkSource, nil, "-remarks", "bounds,speed", "-o", out)
	if want := `-remarks wants names from inline, bounds, reuse, registers, kernels, fusion, vectors or all (got "speed")`; code != 2 || !strings.Contains(stderr, want) {
		t.Errorf("exit %d\n%s\nwant exit 2 and %q", code, stderr, want)
	}
}

func TestSelfHostRemarksKeepTheOutput(t *testing.T) {
	dir := t.TempDir()
	// With -g the image has the path of the source, so both builds read one file.
	source := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(source, []byte(remarkSource), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, flags := range [][]string{
		{"-target", "x86-64-linux"}, {"-target", "arm64-linux"}, {"-target", "arm64-darwin"}, {"-target", "wasm32-wasi"},
		{"-target", "x86-64-linux", "-emit", "asm"}, {"-target", "arm64-linux", "-g"}, {"-target", "wasm32-wasi", "-emit", "asm"},
	} {
		t.Run(strings.Join(flags, " "), func(t *testing.T) {
			var images [2][]byte
			for i, extra := range [][]string{nil, {"-remarks", "all", "-q"}} {
				out := filepath.Join(dir, "out")
				args := slices.Concat([]string{"-O", "-o", out, "-stdlib", e2eharness.SelfHostStdlibRoot(t)}, flags, extra, []string{source})
				if text, err := exec.Command(e2eharness.SelfHostCLI(t), args...).CombinedOutput(); err != nil {
					t.Fatalf("fern %v: %v\n%s", args, err, text)
				}
				image, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				images[i] = image
			}
			if !bytes.Equal(images[0], images[1]) {
				t.Errorf("-remarks changes the output")
			}
		})
	}
}

// The command fern.remarks shows the remarks of a program in each open module
// of it, and a second command hides them.
func TestSelfHostLSPRemarksX86_64(t *testing.T) {
	const main = `import "std/process";
import "./part";

function main(): i32 {
  part.pick([1, 2, 3], process.arguments().len())
}
`
	const part = `@noinline
pub function pick(xs: i32[], i: i32): i32 {
  xs[i]
}
`
	s := buildLSPServers(t)
	dir := t.TempDir()
	uris := []string{fileURI(filepath.Join(dir, "main.fern")), fileURI(filepath.Join(dir, "part.fern"))}
	command := func(uri string) lspMsg {
		return lspMsg{"id": 5, "method": "workspace/executeCommand", "params": lspMsg{"command": "fern.remarks", "arguments": []string{uri}}}
	}
	last := func(msgs ...lspMsg) (map[string][]string, []lspFrame) {
		frames, _ := runLSP(t, s.selfHost(), session(append([]lspMsg{lspOpen(uris[0], main), lspOpen(uris[1], part)}, msgs...)...))
		got := map[string][]string{}
		for _, p := range publishes(t, frames) {
			rows := []string{}
			for _, d := range p.Diagnostics {
				if d.Severity != 3 {
					t.Errorf("a remark has the severity %d: %+v", d.Severity, d)
				}
				rows = append(rows, fmt.Sprintf("%d %s", d.Range.Start.Line+1, d.Code))
			}
			got[p.URI] = rows
		}
		return got, frames
	}

	shown, frames := last(command(uris[0]))
	if want := []string{"3 bounds/range-unknown"}; !slices.Equal(shown[uris[1]], want) {
		t.Errorf("part.fern has the remarks %q, want %q", shown[uris[1]], want)
	}
	if want := "5 inline/not-allowed"; !slices.Contains(shown[uris[0]], want) {
		t.Errorf("main.fern has the remarks %q, want %q among them", shown[uris[0]], want)
	}
	if got := string(response(t, frames, "5").Result); got != "null" {
		t.Errorf("executeCommand = %s, want null", got)
	}

	hidden, _ := last(command(uris[0]), command(uris[0]))
	moved, _ := last(command(uris[0]), lspChange(uris[1], "\n"+part))
	for _, c := range []struct {
		name string
		got  []string
		want []string
	}{
		{"a second command", hidden[uris[1]], []string{}},
		{"a change", moved[uris[1]], []string{"4 bounds/range-unknown"}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("after %s part.fern has the remarks %q, want %q", c.name, c.got, c.want)
		}
	}

	_, frames = last(command(uris[1]))
	told := ""
	for _, f := range frames {
		if f.Method == "window/showMessage" {
			told = string(f.Params)
		}
	}
	if !strings.Contains(told, "no remarks: an executable requires a top-level") {
		t.Errorf("a module with no main shows the message %q", told)
	}

	for i, want := range []string{"show the optimization remarks", "hide the optimization remarks"} {
		msgs := []lspMsg{command(uris[0])}[:i]
		_, frames := last(append(msgs, lspMsg{"id": 2, "method": "textDocument/codeAction", "params": lspMsg{
			"textDocument": lspMsg{"uri": uris[0]}, "range": rng(0, 0, 0), "context": lspMsg{"diagnostics": []lspMsg{}, "only": []string{"source.remarks"}},
		}})...)
		var actions []struct {
			Title   string `json:"title"`
			Command struct {
				Command   string   `json:"command"`
				Arguments []string `json:"arguments"`
			} `json:"command"`
		}
		decode(t, response(t, frames, "2").Result, &actions)
		if len(actions) != 1 || actions[0].Title != want || actions[0].Command.Command != "fern.remarks" || !slices.Equal(actions[0].Command.Arguments, uris[:1]) {
			t.Errorf("the code actions are %+v, want the action %q", actions, want)
		}
	}
}
