package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const functionValueSrc = `import "std/process";

struct Op { name: string, run: (i32) => i32 }
struct Pick { rank: (i64) => i32 }
struct Held { f: (string) => i32 }

function double(n: i32): i32 { n * 2 }
function rank(n: i64): i32 { (n % 7i64) as i32 }
function size(s: string): i32 { s.len() }
function digits(s: string): i32 { s.len() * 10 }

// One function, no captures.
@noinline
function apply(ops: Op[], n: i32): i32 { let t = n; for o in ops { t = o.run(t) + o.name.len(); } t }

// One function with captures.
@noinline
function ranked(p: Pick, n: i64): i32 { (p.rank)(n) }

// Two functions.
@noinline
function measured(h: Held, s: string): i32 { (h.f)(s) }

function main(): i32 {
  let n = process.arguments().len() as i32;
  let ops: Op[] = [];
  for i in 0..3 { ops = ops.append(Op { name: "op" + i.to_string(), run: double }); }
  print(apply(ops, n + 4));
  let shift = n as i64 + 1i64;
  print(ranked(Pick { rank: (x: i64): i32 => rank(x + shift) }, 12i64));
  print(measured(Held { f: size }, "abc") + measured(Held { f: digits }, "ab"));
  0
}
`

// The user key has its own hash function, which the map runtime gets with no
// closure. The type of that function is the type of the hash of a string.
const twoMapHashesSrc = `import "core/map";
import "std/process";
import "core/cmp";
@derive(cmp.Eq)
struct Key { a: i32, b: i32 }
impl cmp.Hash for Key { function (self: Key) hash(): i32 { self.a * 31 + self.b } }
function main(): i32 {
  let n = process.arguments().len();
  let m: Map[Key, i32] = Map { };
  let s: Map[string, i32] = Map { };
  for i in 0..200 { m = m.insert(Key { a: i, b: n }, i * 2); s = s.insert("k" + i.to_string(), i); }
  let t = 0;
  for i in 0..200 { t += m.get_or(Key { a: i, b: n }, -1000) + s.get_or("k" + i.to_string(), -1000); }
  print(t); print(m.len() + s.len());
  0
}
`

// A function value that can call one function with no captures is a direct
// call. Two functions, or captures, keep the call
// through the value.
func TestSelfHostFunctionValueWithOneCallee(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(functionValueSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tg := range []struct{ target, indirect string }{
		{"x86-64-linux", `(?m)^\s+call \*`},
		{"arm64-linux", `(?m)^\s+blr `},
	} {
		t.Run(tg.target, func(t *testing.T) {
			text, err := os.ReadFile(cli.emit(t, src, tg.target))
			if err != nil {
				t.Fatal(err)
			}
			indirect := regexp.MustCompile(tg.indirect)
			for name, want := range map[string]bool{"apply": false, "ranked": true, "measured": true} {
				if b := selfHostFnBody(t, text, name); indirect.MatchString(b) != want {
					t.Errorf("%s has a call through the value: %v, want %v\n%s", name, !want, want, b)
				}
			}
		})
	}
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		for _, c := range []struct{ name, src, want string }{
			{"values", functionValueSrc, "61\n0\n23\n"},
			{"map-hashes", twoMapHashesSrc, "59700\n400\n"},
		} {
			t.Run("run/"+target+"/"+c.name, func(t *testing.T) {
				stdout, stderr := runLeakChecked(t, target, c.src)
				if stdout != c.want {
					t.Errorf("stdout is %q, want %q", stdout, c.want)
				}
				if !strings.Contains(stderr, "live_bytes=0") {
					t.Errorf("the program leaks:\n%s", stderr)
				}
			})
		}
	}
}
