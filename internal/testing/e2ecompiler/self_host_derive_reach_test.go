package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

const deriveReachLib = `import "core/cmp";

@derive(cmp.Eq, cmp.Hash, cmp.Display)
pub struct Fault { n: i32, s: string }

@derive(cmp.Eq, cmp.Display)
pub enum Shade { Light, Dark(i32) }

pub function size(n: i32): Result[i32, Fault] {
  if (n < 0) {
    return Err(Fault { n: n, s: "negative" });
  }
  return Ok(n * 3);
}

pub function shade(n: i32): Shade {
  if (n > 10) {
    return Dark(n);
  }
  return Light;
}
`

const deriveReachMain = `import "./shapes";

function main(): i32 {
  let n = match (shapes.size(14)) {
    Ok(v) => v,
    Err(f) => f.n,
  };
  match (shapes.shade(n)) {
    Dark(d) => {
      return d;
    },
    Light => {
      return 0;
    }
  }
  return 1;
}
`

// An imported module's types carry derived methods that the program builds
// values of but never calls. semreach drops them like any other uncalled
// function.
func TestSelfHostSemReachDropsUncalledDerive(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "shapes.fern"), []byte(deriveReachLib), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(path, []byte(deriveReachMain), 0o644); err != nil {
		t.Fatal(err)
	}
	derived := map[string]*regexp.Regexp{
		"x86-64-linux": regexp.MustCompile(`(?m)^__fn_shapes__(Fault|Shade)__\w+:`),
		"arm64-linux":  regexp.MustCompile(`(?m)^__fn_shapes__(Fault|Shade)__\w+:`),
		"wasm32-wasi":  regexp.MustCompile(`\(func \$shapes__(Fault|Shade)\.\w+`),
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		asm := readFile(t, cli.emit(t, path, target))
		if m := derived[target].FindString(asm); m != "" {
			t.Errorf("%s: emitted the uncalled derived method %q", target, m)
		}
		if _, code := cli.exitOfFile(t, path, target, nil); code != 42 {
			t.Errorf("%s: exit %d, want 42", target, code)
		}
	}
}

const dynDerivedProg = `import "core/cmp";
import "core/map";

@derive(cmp.Eq, cmp.Hash, cmp.Display)
struct Key { a: i32, b: string }

@derive(cmp.Eq, cmp.Display)
enum Shade { Light, Dark(i32) }

struct Plain { n: i32 }

impl cmp.Display for Plain {
  function (self: Self) to_string(): string {
    return "plain";
  }
}

@noinline function width(d: dyn cmp.Display): i32 {
  return d.to_string().len();
}

@noinline function same[X: cmp.Eq](a: X, b: X): boolean {
  return a.eq(b);
}

function main(): i32 {
  let shown: dyn cmp.Display[] = [Key { a: 1, b: "q" }, Dark(7), Plain { n: 2 }];
  let total = 0;
  for d in shown {
    print(d.to_string());
    total += width(d);
  }
  let m: Map[Key, i32] = Map { Key { a: 1, b: "x" }: 10 };
  total += m.get_or(Key { a: 1, b: "x" }, 0);
  if (same(Dark(3), Dark(3)) && !same(Light, Dark(3))) {
    total += 100;
  }
  return total - 100;
}
`

// A dyn call dispatches to a derived method as it does to one that an impl
// writes, for a struct and for an enum. The derived eq and hash of a map key
// and of a generic bound stay reachable.
func TestSelfHostDynDerivedMethod(t *testing.T) {
	cli := buildSelfHostCLI(t)
	fern := buildLangBinForInterp(t)
	const want = 40
	if got := interpExitStdin(t, fern, dynDerivedProg, ""); got != want {
		t.Fatalf("the interpreter exited %d, want %d", got, want)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		stderr, code := cli.exitOf(t, dynDerivedProg, target)
		if code != want {
			t.Errorf("%s: exit %d, want %d (stderr %q)", target, code, want, stderr)
		}
	}
}

const unbuiltMemberProg = `import "std/i32";
struct Built { n: i32 }
struct Unbuilt { s: string }
enum Plain { Built(Built), Unbuilt(Unbuilt) }
enum Carried { Made(Built), Never(Unbuilt) }
@noinline function only_plain(u: Unbuilt): i32 { return u.s.len() + 1000; }
@noinline function only_carried(u: Unbuilt): i32 { return u.s.len() + 2000; }
@noinline function plain(n: i32): Plain { return Built(Built { n: n }); }
@noinline function carried(n: i32): Carried { return Made(Built { n: n }); }
function plain_value(p: Plain): i32 { match (p) { Built(b) => { return b.n; }, Unbuilt(u) => { return only_plain(u); } } }
function carried_value(c: Carried): i32 { match (c) { Made(b) => { return b.n; }, Never(u) => { return only_carried(u); } } }
@noinline function alone(n: i32): Unbuilt { return Unbuilt { s: n.to_string() }; }
function main(): i32 { return plain_value(plain(20)) + carried_value(carried(22)) + alone(7).s.len() - 1; }
`

// The program builds Unbuilt, but no construction makes it a member of Plain
// or Carried. So semreach drops the arm that reads it there, and the
// function that only that arm calls.
func TestSelfHostSemReachDropsArmOfUnbuiltMember(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(unbuiltMemberProg), 0o644); err != nil {
		t.Fatal(err)
	}
	asm := readFile(t, cli.emit(t, path, "x86-64-linux"))
	if m := regexp.MustCompile(`(?m)^__fn_only_(plain|carried):`).FindString(asm); m != "" {
		t.Errorf("emitted %q, which only the arm of an unbuilt member calls", m)
	}
	if _, code := cli.exitOfFile(t, path, "x86-64-linux", nil); code != 42 {
		t.Errorf("exit %d, want 42", code)
	}
}
