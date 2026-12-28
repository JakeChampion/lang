package e2ecompiler

import (
	"fmt"
	"testing"
)

// Each case has a `step` that adds a part to the text of `State`, a `start`
// value, and the expressions for the text of a state.
var stringFieldGrowCases = []struct {
	name, decls, start, text string
}{
	// The record is the result on one path and its text grows on another
	// path. The return is in a block that no path joins with the block of
	// the growth.
	{"record-that-an-early-return-gives", `
struct State { text: string, ends: i32[] }
@noinline function step(own t: State, part: string): State {
  if (part.len() == 0) { return t; }
  let all = t.text + part;
  return State { ...t, text: all, ends: t.ends.append(all.len()) };
}`, `State { text: "", ends: [] }`, `.text`},
	// The same, and the function reads the record in the blocks after the
	// growth.
	{"record-that-later-blocks-read", `
struct State { text: string, ends: i32[], kinds: i32[] }
@noinline function step(own t: State, part: string): State {
  if (part.len() == 0) { return t; }
  let all = t.text + part;
  if (t.ends.len() > 0 && t.kinds[t.ends.len() - 1] == part.len()) {
    return State { ...t, text: all, ends: t.ends.with(t.ends.len() - 1, all.len()) };
  }
  return State { ...t, text: all, ends: t.ends.append(all.len()), kinds: t.kinds.append(all.len() % 3) };
}`, `State { text: "", ends: [], kinds: [] }`, `.text`},
	// The text is in a record that the function takes out of its owner.
	{"record-in-a-record", `
struct Text { text: string, ends: i32[] }
struct State { inner: Text, count: i32 }
@noinline function step(own b: State, part: string): State {
  if (part.len() == 0) { return b; }
  let t = b.inner;
  let all = t.text + part;
  return State { ...b, inner: Text { ...t, text: all, ends: t.ends.append(all.len()) }, count: b.count + 1 };
}`, `State { inner: Text { text: "", ends: [] }, count: 0 }`, `.inner.text`},
	// A call takes the text of a record that the function takes out of its
	// owner.
	{"call-with-the-text-of-a-record-in-a-record", `
struct Text { text: string, ends: i32[] }
struct State { inner: Text, count: i32 }
@noinline function joined(own s: string, part: string): string { return s + part; }
@noinline function step(own b: State, part: string): State {
  if (part.len() == 0) { return b; }
  let t = b.inner;
  return State { ...b, inner: Text { ...t, text: joined(t.text, part) }, count: b.count + 1 };
}`, `State { inner: Text { text: "", ends: [] }, count: 0 }`, `.inner.text`},
}

// stringFieldGrowProgram adds 8 bytes to the text 2000 times. Then it adds a
// part to a state that has a second holder, which must keep its text.
func stringFieldGrowProgram(decls, start, text string) string {
	return fmt.Sprintf(`%s
function main(): i32 {
  let s = %s;
  for i in 0..2000 {
    s = step(s, "abcdefgh");
    s = step(s, "");
  }
  if (s%s.len() != 16000 || s%s.as_bytes()[15999] != 104u8) { return 1; }
  let kept = s;
  let more = step(s, "tail-of-the-text");
  if (kept%s.len() != 16000 || kept%s.as_bytes()[15999] != 104u8) { return 2; }
  if (more%s.len() != 16016 || more%s.as_bytes()[16015] != 116u8 || more%s.as_bytes()[15999] != 104u8) { return 3; }
  return 0;
}`, decls, start, text, text, text, text, text, text, text)
}

// TestSelfHostStringFieldGrowsInPlace pins that the text of a record grows in
// its buffer when the function has an early return of the record, and when
// the record is in a field of the record that the function owns. A text that
// does not grow in place gets a new buffer for each part: 2000 buffers and
// more. A text that grows in place gets a new buffer only when it is full.
func TestSelfHostStringFieldGrowsInPlace(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, c := range stringFieldGrowCases {
		for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
			t.Run(c.name+"/"+target, func(t *testing.T) {
				stderr, code := cli.exitOf(t, stringFieldGrowProgram(c.decls, c.start, c.text), target, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
				if code != 0 {
					t.Fatalf("exit %d, want 0\n%s", code, stderr)
				}
				assertBalancedCensus(t, stderr)
				if allocs, _, _ := leakSummaryOf(t, c.name, stderr); allocs > 200 {
					t.Errorf("%d allocations for 2000 parts: the text does not grow in place", allocs)
				}
			})
		}
	}
}
