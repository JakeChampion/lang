package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A local that takes a field of a fresh local moves into an own parameter
// when no run reaches a mention of the whole local after the read (#19812),
// and the moves leave the heap balanced on each path.
func TestSelfHostOwnFieldMoveAfterWholeMention(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_field_move_after_whole_mention", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, string(prog), target, "FERN_LEAKCHECK=1")
			if code != 13 {
				t.Fatalf("exit %d, want 13 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// The checker accepts a field move after a mention of the whole local that
// no run reaches after the read, and refuses it when a run can reach one.
func TestSelfHostOwnFieldMoveReachCheck(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const decls = `struct Box { items: i32[] }
struct Two { a: Box, b: Box }
function eat(own b: Box): () { let n = b.items.len(); }
function (own self: Box) send(m: i32): (Box, bool) { return (Box { items: self.items.append(m) }, true); }
function whole(own t: Two): () { eat(t.a); eat(t.b); }
function peek(t: Two): i32 { return t.a.items.len() as i32; }
function make(): Two { return Two { a: Box { items: [1] }, b: Box { items: [2, 3] } }; }
`
	for name, tc := range map[string]struct {
		body string
		want int
	}{
		"borrow-before": {`function main(): i32 {
  let t = make();
  let k = peek(t);
  let b = t.b;
  eat(b);
  return k;
}
`, 0},
		"move-in-returning-branch": {`import "std/process";

function main(): i32 {
  let t = make();
  if (process.arguments().len() > 3) { whole(t); return 9; }
  let b = t.b;
  let a = t.a;
  eat(b);
  eat(a);
  return 0;
}
`, 0},
		"field-in-returning-branch": {`import "std/process";

function main(): i32 {
  let t = make();
  if (process.arguments().len() > 3) { eat(t.a); return 9; }
  let a = t.a;
  eat(a);
  return 0;
}
`, 0},
		"loop-after-returning-branch": {`import "std/process";

function main(): i32 {
  let t = make();
  if (process.arguments().len() > 3) { whole(t); return 9; }
  let hp = t.b;
  for n in 0..3 {
    let (sent, _) = hp.send(n);
    hp = sent;
  }
  eat(hp);
  return 0;
}
`, 0},
		"borrow-after": {`function main(): i32 {
  let t = make();
  let b = t.b;
  eat(b);
  return peek(t);
}
`, 1},
		"borrow-in-loop": {`function main(): i32 {
  let t = make();
  let k = 0;
  for _ in 0..2 {
    k += peek(t);
    let b = t.b;
    eat(b);
  }
  return k;
}
`, 1},
		"field-read-twice": {`function main(): i32 {
  let t = make();
  let b = t.b;
  let c = t.b;
  eat(b);
  eat(c);
  return 0;
}
`, 2},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(path, []byte(decls+tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := runX86_64Bin(cli.runner, cli.bin, "-check", path, cli.stdlib).CombinedOutput()
			got := strings.Count(string(out), "error[E051]")
			if got != tc.want || (tc.want == 0) != (err == nil) {
				t.Errorf("want %d E051, got %d (%v)\n%s", tc.want, got, err, out)
			}
		})
	}
}
