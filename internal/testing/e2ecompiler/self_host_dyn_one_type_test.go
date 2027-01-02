package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const dynOneTypeSrc = `
import "std/process";
trait Shape { function (self: Self) area(): i32; }
struct Sq { w: i32 }
impl Shape for Sq { function (self: Sq) area(): i32 { self.w * self.w } }
struct Ring { r: i32 }
impl Shape for Ring { function (self: Ring) area(): i32 { self.r * 3 } }

trait Sink { function (self: Self) put(own xs: i32[]): i32; }
struct Tail { n: i32 }
impl Sink for Tail { function (self: Tail) put(own xs: i32[]): i32 { xs.append(self.n).len() } }
struct Head { n: i32 }
impl Sink for Head { function (self: Head) put(own xs: i32[]): i32 { xs.len() + self.n } }

trait Pet { function (self: Self) legs(): i32; }
struct Cat { k: i32 }
impl Pet for Cat { function (self: Cat) legs(): i32 { self.k + 4 } }
struct Bird { k: i32 }
impl Pet for Bird { function (self: Bird) legs(): i32 { self.k + 2 } }

@noinline
function total(s: dyn Shape, k: i32): i32 { s.area() + k }
@noinline
function filled(s: dyn Sink, k: i32): i32 { s.put([k, k]) }
@noinline
function walked(p: dyn Pet, k: i32): i32 { p.legs() + k }
function birds(): bool { false }
@noinline
function ringed(k: i32): i32 { total(Ring { r: k }, k) }

function main(): i32 {
  let n = process.arguments().len();
  print(total(Sq { w: n + 4 }, 3));
  print(filled(Tail { n: n }, n));
  print(walked(Cat { k: n }, n) + walked(Bird { k: n }, n));
  if birds() { print(ringed(n)); }
  0
}
`

// A dyn value that can hold one type has no test of its type, and the call
// of its method is a direct one. Only a function that cannot run makes a
// Ring. Two types keep a test.
func TestSelfHostDynCallWithOneType(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(dynOneTypeSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tg := range []struct{ target, branch, call string }{
		{"x86-64-linux", `(?m)^\s+(cmp|test)[a-z]* `, `(?m)^\s+call `},
		{"arm64-linux", `(?m)^\s+(cmp|b\.[a-z]+|cbn?z|tbn?z) `, `(?m)^\s+bl `},
	} {
		t.Run(tg.target, func(t *testing.T) {
			text, err := os.ReadFile(cli.emit(t, src, tg.target))
			if err != nil {
				t.Fatal(err)
			}
			branches, calls := regexp.MustCompile(tg.branch), regexp.MustCompile(tg.call)
			if b := selfHostFnBody(t, text, "total"); branches.MatchString(b) || calls.MatchString(b) {
				t.Errorf("total has a test or a call:\n%s", b)
			}
			if b := selfHostFnBody(t, text, "walked"); !branches.MatchString(b) {
				t.Errorf("walked has no test of the two types:\n%s", b)
			}
			for _, gone := range []string{"Ring__area", "Head__put"} {
				if strings.Contains(string(text), gone) {
					t.Errorf("the program has %s, which no value can reach", gone)
				}
			}
		})
	}
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run("run/"+target, func(t *testing.T) {
			stdout, stderr := runLeakChecked(t, target, dynOneTypeSrc)
			if want := "28\n3\n10\n"; stdout != want {
				t.Errorf("stdout is %q, want %q", stdout, want)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("the program leaks:\n%s", stderr)
			}
		})
	}
}
