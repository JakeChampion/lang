package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The attribute changes no code: a @norc function compiles and runs like any
// other function.
const norcGoodSrc = `@norc
function mix(x: i32, y: i32): i32 {
  let t = 0;
  let i = 0;
  while (i < y) {
    t += x;
    i += 1;
  }
  return t;
}

@norc
function peek(p: usize): i32 {
  unsafe {
    __fence();
    return __load_i32(p);
  }
}

// A float in raw memory: the bit casts and the float primitives touch no
// heap. The sample 0.75 with a gain of 4.0 and an offset of 1.0 gives 4.0,
// whose square root is 2.0.
@norc
function shaped(p: usize, gain: f32): i32 {
  unsafe {
    let x: f32 = f32_from_bits(__load_i32(p));
    let y: f32 = __fma_f32(x, gain, 1.0f32);
    __store_i32(p, f32_bits(y));
    let root: f64 = __sqrt_f64(__abs_f64(0.0 - (y as f64)));
    let whole: f64 = __floor_f64(root + 0.5) + __ceil_f64(root - 0.5) + __round_f64(root) + __trunc_f64(root + 0.5);
    return (__fma_f64(whole, 0.5, f64_from_bits(f64_bits(root))) as i32) + (f32_from_bits(__load_i32(p)) as i32);
  }
}

// An if that gives a value makes no closure.
@norc
function clipped(x: i32): i32 {
  let top = if (x > 9) { 9 } else { x };
  return if (top < -9) { -9 } else if (top == 0) { 1 } else { top };
}

const PLAIN: i32 = 0;

// A for over a range is a counter, and a match on a scalar with literal arms
// is a chain of compares. An arm can name a constant. Two words 5 and 6 give
// 11, and the second loop adds 1 and 2.
@norc
function counted(p: usize, n: i32): i32 {
  let t = 0;
  for i in 0..n {
    unsafe { t += __load_i32(p + i as usize * 4); }
  }
  for i in 1..=2 {
    t += i;
  }
  return t;
}

@norc
function wave(kind: i32, t: i32): i32 {
  let scale = match (kind) { 0 => 1, 1 => 2, _ => 0 };
  match (kind) {
    PLAIN => { return t; },
    n @ 2..5 => { return scale + n; },
    _ => { return scale * t; }
  }
}

// A method of a scalar can have the mark, and a @norc function can call it.
// A number is a receiver with the type of its suffix, or the type that a
// number with no suffix has. 6 gives 3, then 4, and the two numbers give 3
// and 2.
@norc
function (n: i32) half(): i32 {
  return n / 2;
}

@norc
function (n: i64) half(): i32 {
  return 2;
}

@norc
function (x: f32) next(): f32 {
  return x + 1.0f32;
}

@norc
function halved(n: i32): i32 {
  return (n.half() as f32).next() as i32 + 6.half() + 5000000000.half();
}

struct Mixer { base: i32 }

// A method named like a @norc function is not under the rule: the attribute
// marks the free function, which the mark's position tells apart.
function (m: Mixer) mix(y: i32): i32 {
  let parts: i32[] = [m.base, y];
  return parts[0] * parts[1];
}

function main(): i32 {
  unsafe {
    let p: usize = __alloc(8);
    __store_i32(p, 2);
    let r = mix(20, peek(p)) + peek(p);
    __store_i32(p, f32_bits(0.75f32));
    if (shaped(p, 4.0f32) != 10) {
      return 1;
    }
    if (clipped(40) + clipped(-40) * 10 + clipped(0) * 100 + clipped(5) * 1000 != 5019) {
      return 2;
    }
    __store_i32(p, 5);
    __store_i32(p + 4, 6);
    if (counted(p, 2) != 14) {
      return 3;
    }
    if (wave(0, 7) + wave(1, 7) * 10 + wave(3, 7) * 1000 + wave(9, 7) * 100000 != 3147) {
      return 4;
    }
    if (halved(6) != 9) {
      return 5;
    }
    __free(p, 8);
    let m = Mixer { base: 21 };
    return r + m.mix(2) - 42;
  }
}
`

const norcBadSrc = `function helper(x: i32): i32 {
  return x + 1;
}

@norc
function f(s: string, n: i32): i32 {
  let xs: i32[] = [1, 2];
  let t = "hi";
  let u = helper(n);
  for x in xs {
    u += x;
  }
  return u + xs.len();
}

@norc
function g(n: i32): i32 {
  return if (n > 0) { helper(n) } else { 2 };
}

@norc
function h(n: i32): i32 {
  match (n) {
    0 => { return 1; },
    other => { return other; }
  }
}

function (n: i32) plain(): i32 {
  return n;
}

@norc
function (n: i32) marked(): i32 {
  return n;
}

@norc
function k(n: i32): i32 {
  return n.marked() + n.plain();
}

struct Box { v: i32, w: i32 }

@norc
function (b: Box) get(): i32 {
  return 1;
}

// No call names this function.
@norc
function first[T](x: i32): i32 {
  return x;
}

function main(): i32 {
  return f("a", 1);
}
`

func TestSelfHostNoRCRuns(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "good.fern")
	if err := os.WriteFile(src, []byte(norcGoodSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Run("x86-64-linux", func(t *testing.T) {
		cmd := runX86_64Bin(cli.runner, cli.x86Binary(t, src))
		out, _ := cmd.CombinedOutput()
		if code := cmd.ProcessState.ExitCode(); code != 42 {
			t.Errorf("exit %d, want 42\n%s", code, out)
		}
	})
	t.Run("arm64-linux", func(t *testing.T) {
		qemu := e2eharness.Arm64Runner(t)
		cmd := e2eharness.RunArm64Bin(qemu, cli.arm64Binary(t, src))
		out, _ := cmd.CombinedOutput()
		if code := cmd.ProcessState.ExitCode(); code != 42 {
			t.Errorf("exit %d, want 42\n%s", code, out)
		}
	})
}

// The methods of std/f32 and std/f64 that are one intrinsic have the mark.
// 3 and -4 give 5. 2.25 gives 1.5, then 2. 1.75 gives 2, 2 and 1.
const norcStdlibMethodsSrc = `import "std/f32";
import "std/f64";

@norc
function length(x: f32, y: f32): f32 {
  return (x * x + y * y).sqrt().abs().floor();
}

@norc
function steps(x: f64): f64 {
  return x.sqrt().ceil().round().trunc().abs().floor();
}

@norc
function parts(x: f32): f32 {
  return x.ceil() + x.round() + x.trunc();
}

function main(): i32 {
  return (length(3.0f32, -4.0f32) as i32) * 6 + (steps(2.25) as i32) * 3 + (parts(1.75f32) as i32) + 1;
}
`

func TestSelfHostNoRCCallsStdlibScalarMethods(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "methods.fern")
	if err := os.WriteFile(src, []byte(norcStdlibMethodsSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Run("Go", func(t *testing.T) {
		out, err := exec.Command(e2eharness.BuildLangBinForInterp(t), "-check", src).CombinedOutput()
		if err != nil {
			t.Errorf("the Go checker refused the program: %v\n%s", err, out)
		}
	})
	t.Run("x86-64-linux", func(t *testing.T) {
		cmd := runX86_64Bin(cli.runner, cli.x86Binary(t, src))
		out, _ := cmd.CombinedOutput()
		if code := cmd.ProcessState.ExitCode(); code != 42 {
			t.Errorf("exit %d, want 42\n%s", code, out)
		}
	})
	t.Run("arm64-linux", func(t *testing.T) {
		qemu := e2eharness.Arm64Runner(t)
		cmd := e2eharness.RunArm64Bin(qemu, cli.arm64Binary(t, src))
		out, _ := cmd.CombinedOutput()
		if code := cmd.ProcessState.ExitCode(); code != 42 {
			t.Errorf("exit %d, want 42\n%s", code, out)
		}
	})
}

// A @norc function returns two to four scalars in registers, and reads and
// writes a struct at an address.
const norcResultsSrc = `import "std/ffi";

@derive(ffi.CLayout)
struct Voice { stage: u8, pitch: f32, level: f64, note: i32 }

@norc
@noinline
function low_pass(x: f32, ic1: f32, ic2: f32): (f32, f32) {
  let v = x - ic2;
  return (ic1 + v * 0.5f32, ic2 + v);
}

@norc
@noinline
function countdown(n: i32, m: i64): (i32, i64) {
  if (n > 3) {
    return countdown(n - 1, m + 1i64);
  }
  match (n) {
    1 => { return (7, m); },
    _ => {}
  }
  return (n, m);
}

const TABLE: i64[] = [10, 20, 30, 40];

@norc
@noinline
function looked_up(k: i32): i64 {
  return TABLE[k] + TABLE[k + 1] + __mulhi_u64(1u64 << 63u64, 4u64) as i64;
}

@norc
@noinline
function four(n: i32, x: f64): (i32, f64, u8, bool) {
  return (n + 1, x * 2.0, 200u8, n > 2);
}

@norc
@noinline
function (n: i32) shares(): (i32, i32, i32) {
  return (n / 2, n / 4, n / 8);
}

@norc
@noinline
function run(n: i32): i32 {
  let a = 0.0f32;
  let b = 0.0f32;
  for i in 0..n {
    let (c, d) = low_pass(1.0f32, a, b);
    a = c;
    b = d;
  }
  let (q, r) = countdown(n, 4i64);
  let (e, f, g, h) = four(n, 1.5);
  let (_, s, t) = n.shares();
  four(1, 2.0);
  return a as i32 + q + r as i32 + e + f as i32 + g as i32 + (if (h) { 1 } else { 0 }) + s + t;
}

// The voice at the place n of an array of voices.
@norc
@noinline
function glide(voices: usize, n: i32): f32 {
  unsafe {
    let v = Voice.c_at(voices, n);
    Voice.c_store_pitch(v, Voice.c_load_pitch(v) + 1.5f32);
    Voice.c_store_level(v, 2.0);
    return Voice.c_load_pitch(v) + Voice.c_load_level(v) as f32;
  }
}

function applied(f: (f32, f32, f32) => (f32, f32)): f32 {
  let (a, b) = f(1.0f32, 2.0f32, 3.0f32);
  return a + b;
}

// A caller that is not @norc can keep the tuple, and can call the function
// through a value.
function main(): i32 {
  if (run(9) != 230) {
    return 1;
  }
  if (looked_up(2) != 72i64) {
    return 4;
  }
  let whole = four(1, 2.5);
  if (whole.1 != 5.0 || applied(low_pass) != 2.0f32) {
    return 2;
  }
  unsafe {
    let p: usize = __alloc(72);
    Voice.c_store_pitch(p + 24, 2.0f32);
    let got = glide(p, 1);
    __free(p, 72);
    if (got != 5.5f32) {
      return 3;
    }
  }
  return 42;
}
`

func TestSelfHostNoRCReturnsScalarsInRegisters(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "results.fern")
	if err := os.WriteFile(src, []byte(norcResultsSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Run("Go", func(t *testing.T) {
		cmd := exec.Command(e2eharness.BuildLangBinForInterp(t), "-interp", src)
		out, _ := cmd.CombinedOutput()
		if code := cmd.ProcessState.ExitCode(); code != 42 {
			t.Errorf("exit %d, want 42\n%s", code, out)
		}
	})
	t.Run("x86-64-linux", func(t *testing.T) {
		cmd := runX86_64Bin(cli.runner, cli.x86Binary(t, src))
		out, _ := cmd.CombinedOutput()
		if code := cmd.ProcessState.ExitCode(); code != 42 {
			t.Errorf("exit %d, want 42\n%s", code, out)
		}
	})
	t.Run("arm64-linux", func(t *testing.T) {
		qemu := e2eharness.Arm64Runner(t)
		cmd := e2eharness.RunArm64Bin(qemu, cli.arm64Binary(t, src))
		out, _ := cmd.CombinedOutput()
		if code := cmd.ProcessState.ExitCode(); code != 42 {
			t.Errorf("exit %d, want 42\n%s", code, out)
		}
	})
}

const norcBadResultsSrc = `@norc
function two(x: i32): (i32, i32) {
  return (x, x + 1);
}

@norc
function kept(n: i32): i32 {
  let t = two(n);
  return n;
}

@norc
function part(n: i32): i32 {
  return two(n).0;
}

@norc
function named(n: i32): i32 {
  let t @ (a, _) = two(n);
  return a;
}

@norc
function local(n: i32): i32 {
  let (a, b) = (n, 2);
  return a + b;
}

@norc
function held(n: i32): (i32, string) {
  return (n, "a");
}

@norc
function five(n: i32): (i32, i32, i32, i32, i32) {
  return (n, 1, 2, 3, 4);
}

function main(): i32 {
  return 0;
}
`

func TestSelfHostNoRCRefusesATupleThatIsKept(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "bad.fern")
	if err := os.WriteFile(src, []byte(norcBadResultsSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	const apart = "must take the results of \"two\" apart at once, as in `let (a, b) = f();`"
	for _, checker := range []struct {
		name string
		cmd  *exec.Cmd
	}{
		{"Go", exec.Command(e2eharness.BuildLangBinForInterp(t), "-check", src)},
		{"Fern", runX86_64Bin(cli.runner, cli.bin, "-check", src, cli.stdlib)},
	} {
		out, err := checker.cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("%s accepted a @norc function that keeps a tuple", checker.name)
		}
		for _, want := range []string{
			"bad.fern:8:14: error[E102]: `@norc` function \"kept\" " + apart,
			"bad.fern:14:16: error[E102]: `@norc` function \"part\" may not use a field access",
			"bad.fern:19:23: error[E102]: `@norc` function \"named\" " + apart,
			"bad.fern:25:16: error[E102]: `@norc` function \"local\" may not use a tuple",
			"bad.fern:30:1: error[E102]: `@norc` function \"held\" returns (i32, string), which is not a scalar or a tuple of two to four scalars",
			"bad.fern:35:1: error[E102]: `@norc` function \"five\" returns (i32, i32, i32, i32, i32), which is not a scalar or a tuple of two to four scalars",
		} {
			if !strings.Contains(string(out), want) {
				t.Errorf("%s: no %q in:\n%s", checker.name, want, out)
			}
		}
	}
}

// A C caller takes one result, so -export refuses a tuple. A component export
// keeps its tuple in a box, which a @norc function cannot make.
func TestSelfHostNoRCExportHasOneResult(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "lib.fern")
	if err := os.WriteFile(src, []byte(`@norc
function two(n: i32): (i32, i32) {
  return (n, 1);
}
function one(n: i32): i32 {
  let (a, b) = two(n);
  return a + b;
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := cli.compileCmd("x86-64-linux", filepath.Join(dir, "one.so"), src, "-shared", "-export", "one").CombinedOutput(); err != nil {
		t.Errorf("export of a caller: %v\n%s", err, out)
	}
	out, err := cli.compileCmd("x86-64-linux", filepath.Join(dir, "two.so"), src, "-shared", "-export", "two").CombinedOutput()
	if want := "fern: -export two: the result is (i32, i32); C code takes"; err == nil || !strings.Contains(string(out), want) {
		t.Errorf("export of a tuple: %v\n%s", err, out)
	}
	component := filepath.Join(dir, "component.fern")
	if err := os.WriteFile(component, []byte(`@export("demo:lib/api", "two")
@norc
function two(n: i32): (i32, i32) {
  return (n, 1);
}
function main(): i32 { return 0; }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = cli.compileCmd("wasm32-wasi", filepath.Join(dir, "two.wasm"), component).CombinedOutput()
	if want := "a `@norc` function that is exported cannot return a tuple, because an export keeps its tuple in a box"; err == nil || !strings.Contains(string(out), want) {
		t.Errorf("component export of a tuple: %v\n%s", err, out)
	}
}

func TestSelfHostNoRCRefusesEachBreach(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "bad.fern")
	if err := os.WriteFile(src, []byte(norcBadSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runX86_64Bin(cli.runner, cli.bin, "-check", src, cli.stdlib).CombinedOutput()
	if err == nil {
		t.Fatal("fern -check accepted a @norc function that allocates")
	}
	for _, want := range []string{
		"bad.fern:6:12: error[E102]: `@norc` function \"f\" takes \"s\" of type string, which is not a scalar",
		"bad.fern:7:3: error[E102]: `@norc` function \"f\" declares \"xs\" of type i32[], which is not a scalar",
		"bad.fern:7:19: error[E102]: `@norc` function \"f\" may not use an array literal",
		"bad.fern:8:11: error[E102]: `@norc` function \"f\" may not use a string",
		"bad.fern:9:17: error[E102]: `@norc` function \"f\" may call only `@norc` functions, C imports of at most six integers and the raw memory intrinsics, not \"helper\"",
		"bad.fern:10:3: error[E102]: `@norc` function \"f\" may not use a `for` loop that iterates a value; use a range or `while`",
		"bad.fern:13:20: error[E102]: `@norc` function \"f\" may call a method only when it is a `@norc` method of a scalar, not \"len\"",
		"bad.fern:18:29: error[E102]: `@norc` function \"g\" may call only `@norc` functions, C imports of at most six integers and the raw memory intrinsics, not \"helper\"",
		"bad.fern:25:5: error[E102]: `@norc` function \"h\" may not use a `match` arm that is not a literal or `_`",
		"bad.fern:40:30: error[E102]: `@norc` function \"k\" may call a method only when it is a `@norc` method of a scalar, not \"plain\"",
		"bad.fern:46:1: error[E102]: `@norc` function \"get\" must be a plain function or a method of a scalar, and not generic",
		"bad.fern:52:1: error[E102]: `@norc` function \"first\" must be a plain function or a method of a scalar, and not generic",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

func TestSelfHostNoRCRefusesNonScalarReads(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const functions = "@norc\nfunction allowed(): i32 { return 1; }\n" +
		"function allocating(): i32 { let xs = [1]; return xs.len(); }\n"
	for _, tc := range []struct {
		name    string
		prelude string
		body    string
	}{
		{"shadowed callee", functions, "let allowed = allocating; return allowed();"},
		{"inferred function value", functions, "let value = allowed; return 0;"},
		{"bare function value", functions, "allowed; return 0;"},
		{"enum", "enum Kind { One, Two }\n", "One; return 0;"},
		{"constant after local scope", "const text: string = \"heap\";\n", "if (true) { let text = 1; } text; return 0;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src := tc.prelude + "@norc\nfunction bad(): i32 { " + tc.body +
				" }\nfunction main(): i32 { return 0; }\n"
			if got := goCheckerCodes(t, dir, src); len(got) != 1 || got[0] != "E102" {
				t.Fatalf("Go checker codes = %v, want [E102]", got)
			}
			path := filepath.Join(dir, "bad.fern")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := runX86_64Bin(cli.runner, cli.bin, "-check", path, cli.stdlib).CombinedOutput()
			if err == nil || !strings.Contains(string(out), "error[E102]") {
				t.Fatalf("want E102 from fern -check, got %v:\n%s", err, out)
			}
		})
	}
}

// A field of a C layout that is a struct is a heap value, so a @norc function
// reads the fields of that struct through its own layout.
func TestSelfHostNoRCNestedCLayout(t *testing.T) {
	const head = `import "std/ffi";
@derive(ffi.CLayout) struct P { x: i32 }
@derive(ffi.CLayout) struct S { b: i32, a: P }
`
	dir := t.TempDir()
	check := func(name, src string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(head+src), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(e2eharness.SelfHostCLI(t), "-check", path, e2eharness.SelfHostStdlibRoot(t))
		cmd.Env = e2eharness.ChildEnv()
		out, _ := cmd.CombinedOutput()
		return string(out)
	}
	if out := check("good.fern", `@norc function g(p: usize): i32 { unsafe { return S.c_load_b(p) + P.c_load_x(p + S.c_offset_a()); } }
function main(): i32 { return g(0 as usize); }
`); out != "" {
		t.Errorf("the scalar functions of a nested layout are refused:\n%s", out)
	}
	for _, call := range []string{"S.c_load_a(p).x", "S.c_load(p).b"} {
		out := check("bad.fern", "@norc function f(p: usize): i32 { unsafe { return "+call+"; } }\nfunction main(): i32 { return f(0 as usize); }\n")
		if !strings.Contains(out, "error[E102]") {
			t.Errorf("%s in a @norc function: got %q, want E102", call, out)
		}
	}
}

// A struct of one integer is a scalar of the rule: a parameter, a local, a
// result, a literal, a field read and a method. It has no heap box, also in a
// build that keeps the boxes of such structs in other functions.
const norcWordSrc = `struct Reg { at: usize }

struct Count { n: i64 }

@norc
@noinline
function reg(base: usize, k: i32): Reg {
  Reg { at: base + (k * 4) as usize }
}

@norc
@noinline
function (r: Reg) bump(by: i32): i32 {
  unsafe {
    let old = __load_i32(r.at);
    __store_i32(r.at, old + by);
    return old;
  }
}

@norc
@noinline
function total(base: usize): Count {
  let first: Reg = reg(base, 0);
  let second = reg(base, 1);
  let c = Count { n: (first.bump(5) + second.bump(7)) as i64 };
  c = Count { n: c.n + first.bump(0) as i64 };
  c
}

function main(): i32 {
  unsafe {
    let p = __alloc(8);
    __store_i32(p, 10);
    __store_i32(p + 4, 17);
    let before = __heap_alloc_count();
    let c = total(p);
    let made = __heap_alloc_count() - before;
    __free(p, 8);
    return c.n as i32 + made as i32;
  }
}
`

func TestSelfHostNoRCStructOfOneInteger(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		for _, env := range [][]string{nil, {"FERN_NO_NEWTYPES=1"}} {
			if out, code := cli.exitOf(t, norcWordSrc, target, env...); code != 42 {
				t.Errorf("%s %v: exit %d, want 42\n%s", target, env, code, out)
			}
		}
	}
	quick := *cli
	quick.flags = append(quick.flags[:len(quick.flags):len(quick.flags)], "-quick")
	if out, code := quick.exitOf(t, norcWordSrc, "x86-64-linux"); code != 42 {
		t.Errorf("-quick: exit %d, want 42\n%s", code, out)
	}
}

// A struct of one integer that must keep its box is not a scalar. The build
// refuses the function that uses it, and not the function that does not.
func TestSelfHostNoRCRefusesABoxedWord(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "boxed.fern")
	const prog = `struct W { at: i32 }
trait Show { function (self: Self) show(): i32; }
impl Show for W { function (self: W) show(): i32 { self.at } }
@norc
function f(w: W): i32 { w.at + 1 }
@norc
function g(n: i32): i32 { n }
function main(): i32 {
  let d: dyn Show = W { at: 1 };
  f(W { at: d.show() }) + g(1)
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	msg, err := cli.compileCmd("x86-64-linux", filepath.Join(t.TempDir(), "boxed"), src).CombinedOutput()
	const want = "boxed.fern:5:1: error[E102]: `@norc` function \"f\" uses W, which has a heap box in this program: it is a value of dyn Show"
	if err == nil || !strings.Contains(string(msg), want) || strings.Count(string(msg), "error[") != 1 {
		t.Errorf("err %v; want only %q in:\n%s", err, want, msg)
	}
}
