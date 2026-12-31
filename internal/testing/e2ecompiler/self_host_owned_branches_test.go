package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostOwnedExclusiveBranches(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(e2eharness.RepoPath(), "internal/check/checker/testdata/owned_branches.fern")
	for _, target := range []string{"x86-64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, path, target, nil, "FERN_STRICT_IR=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			var allocs, frees, live int64
			summary := leakSummaryLine(stderr)
			if _, err := fmtSscan(summary, &allocs, &frees, &live); err != nil {
				t.Fatalf("parse census %q: %v", summary, err)
			}
			if allocs == 0 || allocs != frees || live != 0 {
				t.Fatalf("invalid census: %s", summary)
			}
		})
	}
}

func TestSelfHostOwnedBranchErrors(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const prefix = `struct Box { data: i32[] }
function (own box: Box) close(): () {}
struct Wrap { state: Box }
function consume(own box: Box): i32 { return box.data[0]; }
function keep(own box: Box): Box { return box; }
function guard(own box: Box): bool { return box.data[0] == 0; }
enum Choice { Wrapped(Box), Empty }
struct Callable { Wrapped: (Box) => Box }
`
	for _, tc := range []struct{ name, source, code string }{
		{"post expression", `function f(own box: Box, tag: i32): i32 { let n = match (tag) { 0 => consume(box), _ => 0 }; return n + consume(box); }`, "E050"},
		{"expression order", `function f(own box: Box, tag: i32): i32 { return (match (tag) { 0 => consume(box), _ => 0 }) + box.data[0]; }`, "E050"},
		{"post conditional", `function f(own box: Box, flag: bool): i32 { let n = if (flag) { consume(box) } else { 0 }; return n + consume(box); }`, "E050"},
		{"post nested value", `function f(own box: Box, flag: bool): i32 { let n = if (flag) { if (flag) { consume(box) } else { 0 } } else { 0 }; return n + consume(box); }`, "E050"},
		{"post value block", `function f(own box: Box): i32 { let n = { consume(box) }; return n + consume(box); }`, "E050"},
		{"guard fallthrough", `function f(own box: Box, tag: i32): i32 { match (tag) { 0 when guard(box) => { return 0; }, _ => { return consume(box); } } }`, "E050"},
		{"borrowed guard", `function f(box: Box, tag: i32): i32 { match (tag) { 0 when guard(box) => { return 1; }, _ => { return 0; } } }`, "E051"},
		{"borrowed return", `function f(box: Box, flag: bool): Wrap { if (flag) { return Wrap { state: keep(box) }; } return Wrap { state: box }; }`, "E051"},
		{"borrowed payload", `function f(choice: Choice): i32 { return match (choice) { Choice.Wrapped(item) => consume(item), Choice.Empty => 0 }; }`, "E051"},
		{"shadowed constructor", `function f(box: Box): i32 { let Choice = Callable { Wrapped: (value: Box): Box => value }; return consume(Choice.Wrapped(box)); }`, "E051"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(path, []byte(prefix+tc.source+"\nfunction main(): i32 { return 0; }\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, target := range []string{"x86-64-linux", "wasm32-wasi"} {
				t.Run(target, func(t *testing.T) {
					output, err := cli.compileCmd(target, filepath.Join(t.TempDir(), "out"), path).CombinedOutput()
					if err == nil || !strings.Contains(string(output), "error["+tc.code+"]") {
						t.Fatalf("want %s, got %v: %s", tc.code, err, output)
					}
				})
			}
		})
	}
}

const ownedArmPrefix = `struct Look { names: string[] }
struct Run { out: u8[], write: (i32) => i32 }
struct Pair { run: Run, n: i32 }
function (own r: Run) step(k: i32): Run {
  let Run { out, write } = r;
  Run { out: out.append(k as u8), write: write }
}
function (own r: Run) one(l: Look, other: Run, k: i32): Run {
  match k {
    2 => {
`

const ownedArmSuffix = `
    },
    _ => r.step(k),
  }
}
function main(): i32 {
  let s = Run { out: [], write: (n: i32) => n };
  let t = Run { out: [], write: (n: i32) => n };
  let x = s.one(Look { names: ["a", "b"] }, t, 2).step(5);
  x.out.len() * 10 + x.out[0] as i32 + t.out.len()
}
`

// A pattern and an assignment in the arm of a value match borrow only what
// their values borrow.
func TestSelfHostOwnedArmBindings(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range []struct {
		name, arm string
		want      int
	}{
		{"a tuple of copies", "let (b, n) = (k, 3);\nr.step(b + n)", 25},
		{"a tuple with a borrowed part", "let (names, n) = (l.names, 1);\nr.step(names.len() + n)", 23},
		{"a record pattern", "let Pair { run, n } = Pair { run: r, n: 4 };\nrun.step(n)", 24},
		{"an assignment", "r = r.step(1);\nr.step(3)", 31},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, target := range []string{"x86-64-linux", "wasm32-wasi"} {
				stderr, code := cli.exitOf(t, ownedArmPrefix+tc.arm+ownedArmSuffix, target)
				if code != tc.want {
					t.Errorf("%s: exit %d, want %d: %s", target, code, tc.want, stderr)
				}
			}
		})
	}
	for _, tc := range []struct{ name, arm string }{
		{"a part of a tuple", "let (b, n) = (other, 1);\nb"},
		{"a part of a record", "let Pair { run, n } = Pair { run: other, n: 1 };\nrun"},
		{"an assignment of a borrowed value", "let x = r.step(1);\nx = other;\nx"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(path, []byte(ownedArmPrefix+tc.arm+ownedArmSuffix), 0o600); err != nil {
				t.Fatal(err)
			}
			output, err := cli.compileCmd("x86-64-linux", filepath.Join(t.TempDir(), "out"), path).CombinedOutput()
			if err == nil || !strings.Contains(string(output), "error[E051]") {
				t.Fatalf("want E051, got %v: %s", err, output)
			}
		})
	}
}
