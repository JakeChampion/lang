package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelfHostOwnLastUseLocal(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_param_last_use_local", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, string(prog), target, "FERN_LEAKCHECK=1")
			if code != 33 {
				t.Fatalf("exit %d, want 33 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// Locals of the same name in sibling blocks each move at their own last use
// (#14100), and the moves leave the heap balanced.
func TestSelfHostOwnSiblingScopeNames(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_param_sibling_scope_names", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, string(prog), target, "FERN_LEAKCHECK=1")
			if code != 86 {
				t.Fatalf("exit %d, want 86 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// The fields that a destructure takes from an own parameter move into own
// method receivers (#14101), and the moves leave the heap balanced.
func TestSelfHostOwnDestructuredReceiver(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_param_destructured_receiver", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, string(prog), target, "FERN_LEAKCHECK=1")
			if code != 27 {
				t.Fatalf("exit %d, want 27 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// The fields that a destructure takes from a fresh local at its last use
// move into own parameters and receivers (#14144), and the moves leave the
// heap balanced.
func TestSelfHostOwnLocalDestructuredAtLastUse(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_local_destructured_at_last_use", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, string(prog), target, "FERN_LEAKCHECK=1")
			if code != 25 {
				t.Fatalf("exit %d, want 25 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// An alias that takes a local at its last use moves into an own method
// receiver after a self-update of that local (#14109), and the moves leave
// the heap balanced.
func TestSelfHostOwnAliasAfterSelfUpdate(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_param_alias_after_self_update", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, string(prog), target, "FERN_LEAKCHECK=1")
			if code != 19 {
				t.Fatalf("exit %d, want 19 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// A local's initializer that replaces a field of an own parameter moves the
// field (#14111), and the moves leave the heap balanced.
func TestSelfHostOwnSupersededFieldLet(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_param_superseded_field_let", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, string(prog), target, "FERN_LEAKCHECK=1")
			if code != 24 {
				t.Fatalf("exit %d, want 24 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// A literal inside a call argument moves the field it replaces, on three
// targets, with a balanced census.
func TestSelfHostOwnSupersededFieldArgument(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_param_superseded_field_argument", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, string(prog), target, "FERN_LEAKCHECK=1")
			if code != 25 {
				t.Fatalf("exit %d, want 25 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// A literal moves the field it replaces into a call that is an argument of
// another call (#14357), on three targets, with a balanced census.
func TestSelfHostOwnSupersededFieldNested(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_param_superseded_field_nested", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, string(prog), target, "FERN_LEAKCHECK=1")
			if code != 61 {
				t.Fatalf("exit %d, want 61 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
			if _, code := cli.exitOf(t, supersededFieldNestedAllocSrc, target); code != 0 {
				t.Errorf("64 nested moves made %d allocations, want fewer than 16: the field was copied", code)
			}
		})
	}
}

// A copy of the field at each step would make at least 64 allocations. A move
// appends in place, so the buffer only grows.
const supersededFieldNestedAllocSrc = `struct Res { v: i32[] }

struct Box { r: Res, n: i32 }

@noinline
function grow(own r: Res, k: i32): Res {
  return Res { v: r.v.append(k) };
}

@noinline
function twice(own r: Res): Res {
  return Res { v: r.v.append(r.v.len()) };
}

@noinline
function again(own b: Box, k: i32): Box {
  b = Box { ...b, n: b.n + 1, r: twice(grow(b.r, k)) };
  return b;
}

function main(): i32 {
  let b: Box = Box { r: Res { v: [1, 2] }, n: 0 };
  let before = __heap_alloc_count();
  for k in 0..64 {
    b = again(b, k);
  }
  let n = __heap_alloc_count() - before;
  if (n < 16 && b.r.v.len() == 130) {
    return 0;
  }
  return n as i32;
}
`

// A local that every branch rebinds moves into the call that takes it, and a
// break with no read after the loop leaves it, with a balanced census.
func TestSelfHostOwnLocalReboundOnEveryBranch(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_local_rebound_on_every_branch", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, string(prog), target, "FERN_LEAKCHECK=1")
			if code != 33 {
				t.Fatalf("exit %d, want 33 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// A field move in one branch, beside a sibling branch that mentions the
// field, with a balanced census (#14126).
func TestSelfHostOwnFieldMoveInOneBranch(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_field_move_in_one_branch", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, string(prog), target, "FERN_LEAKCHECK=1")
			if code != 63 {
				t.Fatalf("exit %d, want 63 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// A struct literal with no base that an assignment stores takes a local at
// its last use, and the local that gets it moves into a call (#21357), with
// a balanced census.
func TestSelfHostOwnLiteralAssignedTakesLocal(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_literal_assigned_takes_local_at_last_use", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, string(prog), target, "FERN_LEAKCHECK=1")
			if code != 74 {
				t.Fatalf("exit %d, want 74 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// A local that gives a part away and then gets a new value on each path
// keeps no use of the old value (#21357): the part is owned, the local moves
// into a call, and the census is balanced.
func TestSelfHostOwnLocalRebuiltFromItsOwnParts(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_local_rebuilt_from_its_own_parts", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, string(prog), target, "FERN_LEAKCHECK=1")
			if code != 22 {
				t.Fatalf("exit %d, want 22 (99 is an rc underflow)\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

const ownLastUseReassignSrc = `struct W { d: i32[], n: i32 }
@noinline function eat(own w: W): i32 { return w.n + w.d.len(); }
@noinline function mkw(n: i32): W { return W { d: [n], n: n }; }
@noinline function reassign_param(w0: W): i32 { let w: W = mkw(7); w = w0; let r: i32 = eat(w); return r; }
@noinline function branch_param(w0: W, c: i32): i32 { let w: W = mkw(7); if (c > 1) { w = w0; } else { w = mkw(c); } let r: i32 = eat(w); return r; }
function main(): i32 {
    let total: i32 = 0;
    let i: i32 = 0;
    while (i < 3) { let w: W = mkw(i); total = total + reassign_param(w) + branch_param(w, i) + w.n; i = i + 1; }
    if (__rc_underflow_count() != 0) { return 99; }
    return total % 100;
}
`

const ownLastUseLoopLocalSrc = `struct W { d: i32[], n: i32 }
@noinline function eat(own w: W): i32 { return w.n + w.d.len(); }
@noinline function mkw(n: i32): W { return W { d: [n, n], n: n }; }
@noinline function pw(n: i32): (W, i32) { return (mkw(n), n); }
function main(): i32 {
    let total: i32 = 0;
    let i: i32 = 0;
    while (i < 4) {
        let w: W = mkw(i);
        let (x, k) = pw(i + 1);
        total = total + eat(w) + eat(x) + k;
        i = i + 1;
    }
    if (__rc_underflow_count() != 0) { return 99; }
    return total;
}
`

func TestSelfHostOwnLastUseLocalSanitized(t *testing.T) {
	prog, err := os.ReadFile(filepath.Join(langSrcAbs(t, "conformance"), "cases", "own_param_last_use_local", "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	cli := buildSelfHostCLI(t)
	for _, c := range []struct {
		name, src string
		want      int
	}{
		{"conformance", string(prog), 33},
		{"reassigned", ownLastUseReassignSrc, 15},
		{"loop-local", ownLastUseLoopLocalSrc, 42},
	} {
		t.Run(c.name, func(t *testing.T) {
			stderr, code := cli.exitOf(t, c.src, "x86-64-linux", "FERN_SANITIZE=1")
			if code != c.want || forArrStructSanitizerFault(stderr, true) {
				t.Fatalf("exit %d, want %d (99 is an rc underflow), and no sanitizer report\n%s", code, c.want, stderr)
			}
			stderr, code = cli.exitOf(t, c.src, "x86-64-linux", "FERN_LEAKCHECK=1")
			if code != c.want {
				t.Fatalf("leakcheck: exit %d, want %d\n%s", code, c.want, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}
