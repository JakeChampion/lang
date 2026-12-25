package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A function type with more environments than a drop site tests gets one
// release helper, and each drop of a value of the type calls it. The program
// drops such values after a call that borrows them, in an array, and with two
// holders. A second function type has two environments, so its drops stay at
// the drop site.
func TestSelfHostDropOfAFunctionTypeWithManyEnvironments(t *testing.T) {
	releaseHelperProgram(t, manyEnvironmentsSrc, 119, "__sem_release_$fn$i32$i32", "__sem_release_$fn$string$i32")
}

// A `dyn` type with more concrete types than a drop site tests gets one
// release helper also. The concrete types are records and an enum.
func TestSelfHostDropOfADynTypeWithManyConcreteTypes(t *testing.T) {
	releaseHelperProgram(t, manyConcreteTypesSrc, 52, "__sem_release_$dyn$Sized", "")
}

// The code of a function that drops N values of one `dyn` type must grow with
// N, not with N times the count of the concrete types. The values come from a
// call, so that a drop site does not know the concrete type. Four times the
// types and the drop sites may give eight times the code.
func TestSelfHostDropSitesOfOneDynTypeHaveLinearCode(t *testing.T) {
	program := func(types int) string {
		var b strings.Builder
		b.WriteString("trait Sized {\n  function (self: Self) size(): i32;\n}\n")
		for i := range types {
			fmt.Fprintf(&b, "struct S%d { v: string[] }\nimpl Sized for S%d {\n  function (self: Self) size(): i32 { return self.v.len() + %d; }\n}\n", i, i, i)
		}
		b.WriteString("@noinline\nfunction take(d: dyn Sized): i32 { return d.size(); }\n")
		b.WriteString("@noinline\nfunction make(k: i32): dyn Sized {\n")
		for i := 1; i < types; i++ {
			fmt.Fprintf(&b, "  if (k == %d) { return S%d { v: args() }; }\n", i, i)
		}
		b.WriteString("  return S0 { v: args() };\n}\n")
		b.WriteString("function main(): i32 {\n  let t = 0;\n")
		for i := range types {
			fmt.Fprintf(&b, "  let d%d = make(%d); t = t + take(d%d);\n", i, i, i)
		}
		b.WriteString("  return t % 7;\n}\n")
		return b.String()
	}
	cli := buildSelfHostCLI(t)
	lines := func(types int) int {
		src := filepath.Join(t.TempDir(), "main.fern")
		if err := os.WriteFile(src, []byte(program(types)), 0o644); err != nil {
			t.Fatal(err)
		}
		text, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(text), "\n")
	}
	const types = 60
	short, long := lines(types), lines(4*types)
	t.Logf("%d types: %d lines, %d types: %d lines", types, short, 4*types, long)
	if long > 8*short {
		t.Errorf("%d types give %d lines and %d types give %d lines: the code grows faster than the count", types, short, 4*types, long)
	}
}

// releaseHelperProgram checks that the x86-64 assembly calls the helper
// `called` and has no symbol `absent`. Then it runs the program on each
// target, and on x86-64 it checks that each allocation is released.
func releaseHelperProgram(t *testing.T, source string, want int, called, absent string) {
	t.Helper()
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	asm := string(text)
	if !strings.Contains(asm, "call __fn_"+called) {
		t.Errorf("no drop calls the release helper %s", called)
	}
	if absent != "" && strings.Contains(asm, absent) {
		t.Errorf("the program has the release helper %s", absent)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			env := []string{"FERN_STRICT_IR=1"}
			if target == "x86-64-linux" {
				env = append(env, "FERN_LEAKCHECK=1")
			}
			out, code := cli.exitOfFile(t, src, target, nil, env...)
			if code != want {
				t.Fatalf("exit %d, want %d:\n%s", code, want, out)
			}
			if target == "x86-64-linux" {
				e2eharness.CheckLeakcheckBalanced(t, out)
			}
		})
	}
}

const manyEnvironmentsSrc = `struct Holder { f: (i32) => i32, n: i32 }

@noinline
function call(f: (i32) => i32, x: i32): i32 {
  return f(x);
}

// Five environments of one function type. Each one has a child to drop.
@noinline
function make(k: i32, base: string[]): (i32) => i32 {
  let a = [k, k + 1, k + 2];
  if (k == 0) {
    return (x: i32): i32 => x + a[0] + base.len();
  }
  if (k == 1) {
    return (x: i32): i32 => x * 2 + a[1];
  }
  if (k == 2) {
    let b = [a, a];
    return (x: i32): i32 => x + b.len() + b[1][2];
  }
  if (k == 3) {
    let s = base.len().to_string() + "!";
    return (x: i32): i32 => x + s.len();
  }
  return (x: i32): i32 => x - a[2];
}

// Two environments of a second function type.
@noinline
function pick(k: i32, base: string[]): (string) => i32 {
  let a = [k, 7];
  if (k == 0) {
    return (s: string): i32 => s.len() + a[1];
  }
  return (s: string): i32 => s.len() * 2 + base.len() + a[0];
}

function main(): i32 {
  let base: string[] = [];
  for i in 0..3 {
    base = base.append(i.to_string());
  }
  let t = 0;
  for k in 0..5 {
    t = t + call(make(k, base), 10);
  }
  let fs: ((i32) => i32)[] = [];
  for k in 0..5 {
    fs = fs.append(make(k, base));
  }
  for f in fs {
    t = t + f(1);
  }
  let shared = make(2, base);
  let h = Holder { f: shared, n: 1 };
  t = t + call(h.f, 3) + call(shared, 4);
  for k in 0..2 {
    let p = pick(k, base);
    t = t + p("xyz");
  }
  return t;
}
`

const manyConcreteTypesSrc = `trait Sized {
  function (self: Self) size(): i32;
}

struct Ints { v: i32[] }

struct Text { s: string }

struct Pair { a: Ints, n: i32 }

enum Either { One(i32[]), Two(string), Zero }

impl Sized for Ints {
  function (self: Self) size(): i32 {
    return self.v.len();
  }
}

impl Sized for Text {
  function (self: Self) size(): i32 {
    return self.s.len() * 2;
  }
}

impl Sized for Pair {
  function (self: Self) size(): i32 {
    return self.a.v.len() + self.n;
  }
}

impl Sized for Either {
  function (self: Self) size(): i32 {
    match (self) {
      Either.One(v) => {
        return v.len() + 10;
      },
      Either.Two(s) => {
        return s.len() + 20;
      },
      Either.Zero => {
        return 30;
      }
    }
  }
}

@noinline
function size_of(d: dyn Sized): i32 {
  return d.size();
}

// Four concrete types of one dyn type. Each one has a child to drop.
@noinline
function pick_dyn(k: i32, base: string[]): dyn Sized {
  if (k == 0) {
    return Ints { v: [k, k + 1] };
  }
  if (k == 1) {
    return Text { s: base.len().to_string() + "!" };
  }
  if (k == 2) {
    return Pair { a: Ints { v: [k, k, k] }, n: base.len() };
  }
  if (k == 3) {
    return Either.One([k]);
  }
  if (k == 4) {
    return Either.Two(base[0] + "ab");
  }
  return Either.Zero;
}

function main(): i32 {
  let base: string[] = [];
  for i in 0..3 {
    base = base.append(i.to_string());
  }
  let t = 0;
  for k in 0..6 {
    t = t + size_of(pick_dyn(k, base));
  }
  let ds: (dyn Sized)[] = [];
  for k in 0..6 {
    ds = ds.append(pick_dyn(k, base));
  }
  for d in ds {
    t = t + d.size();
  }
  return t - 100;
}
`
