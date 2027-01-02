package e2ecompiler

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const sendVariantsSrc = `import "std/worker";
enum Shape { Dot, Line(string), Group(i32[]), Both(string, i32) }
function work(e: Shape): Shape { e }
function text(s: Shape): string { match s { Dot => "dot", Line(s) => "line " + s, Group(g) => "group " + g.len().to_string(), Both(a, b) => a + b.to_string() } }
function main(): i32 {
  let all: Shape[] = [Dot, Line("a" + 1.to_string()), Group([1, 2]), Both("b" + 2.to_string(), 7)];
  for e in all { print(text(worker.spawn((): Shape => work(e)).join())); }
  let back = worker.spawn((): Shape[] => all).join();
  for e in back { print(text(e)); }
  let opts: Option[Option[string]][] = [None, Some(None), Some(Some("c" + 3.to_string()))];
  for o in worker.spawn((): Option[Option[string]][] => opts).join() {
    print(match o { None => "none", Some(None()) => "some none", Some(Some(s)) => s });
  }
  print(match worker.spawn((): Option[i64] => Some(9i64)).join() { Some(n) => n.to_string(), None => "none" });
  0
}
`

// A worker gets and returns each kind of variant: one with no field, one with
// a string, one with an array, and one with two fields. It also returns each
// kind of option.
func TestSelfHostWorkerSendsEachVariant(t *testing.T) {
	want := strings.Repeat("dot\nline a1\ngroup 2\nb27\n", 2) + "none\nsome none\nc3\n9\n"
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			stdout, stderr := runLeakChecked(t, target, sendVariantsSrc)
			if stdout != want {
				t.Errorf("stdout is %q, want %q", stdout, want)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("the program leaks:\n%s", stderr)
			}
		})
	}
}
