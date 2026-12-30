package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const ownSpreadDecls = `struct Box { items: i32[] }
function (own b: Box) add(x: i32): Box { return Box { items: b.items.append(x) }; }
struct Run { box: Box, left: i32 }
function (own r: Run) step(n: i32): Run { return Run { box: r.box.add(n), left: r.left - 1 }; }
function (own r: Run) joined(own q: Run): Run { return Run { box: r.box.add(q.box.items.len()), left: q.left }; }
function (own r: Run) counted(): (Run, i32) { return (r, 5); }
function step_of(own r: Run, n: i32): Run { return r.step(n); }
function pick(r: Run, n: i32): Run { return if n > 3 { r } else { Run { box: Box { items: [] }, left: n } }; }
function make(): Run { return Run { box: Box { items: [1] }, left: 10 }; }
`

// A spread whose fields read its base is an own receiver when the base has
// its last use there. The result of a call is not a view of a local that the
// call takes.
func TestSelfHostOwnSpreadReceiver(t *testing.T) {
	const prog = ownSpreadDecls + `function alias(own r: Run): Run { let s = r; return Run { ...s, left: s.left - 2 }.step(3); }
function unpacked(own r: Run): Run { let (s, n) = r.counted(); return Run { ...s, left: s.left - n }.step(3); }
function assigned(own r: Run): Run { let (s, n) = r.counted(); s = Run { ...s, left: s.left - n }.step(3); return s.step(4); }
function looped(own r: Run): Run { let s = r; for i in 0..3 { s = Run { ...s, left: s.left - i }.step(i); } return s; }
function given(): i32 { let s = make(); let q = step_of(pick(s, s.left), 2); return score(q); }
function lent(): i32 { let s = make(); let q = pick(s, s.left).step(2); return score(q); }
function score(r: Run): i32 { return r.box.items.len() * 16 + r.left; }
function main(): i32 {
  if score(alias(make())) != 39 { return 1; }
  if score(unpacked(make())) != 36 { return 2; }
  if score(assigned(make())) != 51 { return 3; }
  if score(looped(make())) != 68 { return 4; }
  if given() != 41 { return 5; }
  if lent() != 41 { return 6; }
  return 13;
}
`
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, prog, target, "FERN_LEAKCHECK=1")
			if code != 13 {
				t.Fatalf("exit %d, want 13 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// The checker refuses such a receiver when a run reads or moves the base
// again, and when the base is borrowed.
func TestSelfHostOwnSpreadReceiverRefused(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for name, tc := range map[string]struct {
		body string
		want int
	}{
		"read-after":        {`function go(own r: Run): Run { let s = r; let t = Run { ...s, left: s.left - 2 }.step(3); return Run { ...t, left: s.box.items.len() }; }`, 1},
		"moved-in-the-call": {`function go(own r: Run): Run { let s = r; return Run { ...s, left: s.left - 2 }.joined(s); }`, 2},
		"borrowed":          {`function go(r: Run): Run { let s = r; return Run { ...s, left: s.left - 2 }.step(3); }`, 1},
		"loop":              {`function go(own r: Run): Run { let s = r; let t = make(); for i in 0..3 { t = Run { ...s, left: s.left - i }.step(i); } return t; }`, 1},
		"view-after":        {`function go(own r: Run): Run { let s = r; let v = s.box; let q = step_of(pick(s, s.left), 1); return Run { ...q, left: v.items.len() }; }`, 1},
		"lent-view-after":   {`function go(own r: Run): Run { let s = r; let v = pick(s, 5); let q = step_of(pick(s, s.left), 1); return Run { ...q, left: v.left }; }`, 1},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(path, []byte(ownSpreadDecls+tc.body+"\nfunction main(): i32 { return go(make()).left; }\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := runX86_64Bin(cli.runner, cli.bin, "-check", path, cli.stdlib).CombinedOutput()
			if got := strings.Count(string(out), "error[E051]"); got != tc.want || err == nil {
				t.Errorf("want %d E051, got %d (%v)\n%s", tc.want, got, err, out)
			}
		})
	}
}
