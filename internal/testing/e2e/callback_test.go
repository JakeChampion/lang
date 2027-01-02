package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// libc's qsort calls the Fern comparator through the address that the
// @callback declaration returns.
const qsortCallbackSrc = `@import("libc.so.6", "qsort")
function c_qsort(base: usize, n: usize, size: usize, cmp: usize): ();

@callback("descending")
function descending_entry(): usize;

function descending(a: usize, b: usize): i32 {
  unsafe {
    return __load_i32(b) - __load_i32(a);
  }
}

pub function sorted(): i32 {
  unsafe {
    let buf: usize = __alloc(16);
    __store_i32(buf, 3);
    __store_i32(buf + 4, 9);
    __store_i32(buf + 8, 1);
    __store_i32(buf + 12, 5);
    c_qsort(buf, 4, 4, descending_entry());
    let v: i32 = __load_i32(buf) * 1000 + __load_i32(buf + 4) * 100 + __load_i32(buf + 8) * 10 + __load_i32(buf + 12);
    __free(buf, 16);
    return v;
  }
}

function main(): i32 {
  return 0;
}
`

const qsortCallbackLoader = `#include <dlfcn.h>
#include <stdio.h>
int main(int c, char** v) {
  void* h = dlopen(v[1], RTLD_NOW); if (!h) { fprintf(stderr, "%s\n", dlerror()); return 100; }
  int (*sorted)(void) = (int(*)(void)) dlsym(h, "sorted");
  if (!sorted) return 101;
  if (dlsym(h, "descending")) return 102;
  int got = sorted();
  if (got != 9531) { fprintf(stderr, "sorted = %d\n", got); return 1; }
  return 42;
}
`

func TestCallbackQsort(t *testing.T) {
	type leg struct {
		target, cc, runner string
		env                []string
	}
	var legs []leg
	if gcc, err := exec.LookPath("gcc"); err == nil && runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		legs = append(legs, leg{"x86-64-linux", gcc, "", nil})
	}
	if runtime.GOOS == "linux" {
		gcc, qemu := e2eharness.Arm64Tooling(t)
		var env []string
		if qemu != "" {
			env = []string{"QEMU_LD_PREFIX=/usr/aarch64-linux-gnu"}
		}
		legs = append(legs, leg{"arm64-linux", gcc, qemu, env})
	}
	if len(legs) == 0 {
		t.Skip("no C toolchain for a Linux shared object on this host")
	}
	for _, l := range legs {
		t.Run(l.target, func(t *testing.T) {
			if strings.HasPrefix(l.target, "arm64") {
				e2eharness.Arm64CLibc(t, l.cc)
			}
			so, out := buildImportLib(t, l.target, qsortCallbackSrc, "sorted")
			if so == "" {
				t.Fatalf("build: %s", out)
			}
			dir := t.TempDir()
			cpath := filepath.Join(dir, "load.c")
			if err := os.WriteFile(cpath, []byte(qsortCallbackLoader), 0o644); err != nil {
				t.Fatal(err)
			}
			ld := filepath.Join(dir, "load")
			if o, err := exec.Command(l.cc, cpath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
				t.Fatalf("%s loader: %v\n%s", l.cc, err, o)
			}
			cmd := exec.Command(ld, so)
			if l.runner != "" {
				cmd = exec.Command(l.runner, ld, so)
			}
			cmd.Env = append(os.Environ(), l.env...)
			o, _ := cmd.CombinedOutput()
			if code := cmd.ProcessState.ExitCode(); code != 42 {
				t.Fatalf("qsort did not sort through the Fern comparator: exit %d\n%s", code, o)
			}
		})
	}
}

func TestCallbackRefusals(t *testing.T) {
	const tail = "\nfunction cmp(a: usize, b: usize): i32 { return 0; }\npub function f(): usize { return entry(); }\nfunction main(): i32 { return f() as i32; }\n"
	cases := []struct{ name, target, src, want string }{
		{"wasm", "wasm32-wasi", "@callback(\"cmp\")\nfunction entry(): usize;" + tail,
			"@callback entry: a callback needs a native target"},
		{"parameter", "x86-64-linux", "@callback(\"named\")\nfunction entry(): usize;\nfunction named(s: string): i32 { return s.len(); }" + tail,
			"@callback entry: named: parameter s is string; C code calls a function with bool, integer, usize, f32 and f64 parameters, and structs that derive ffi.CLayout"},
		{"target result", "x86-64-linux", "@callback(\"named\")\nfunction entry(): usize;\nfunction named(): string { return \"\"; }" + tail,
			"@callback entry: named: the result is string; C code takes a bool, an integer, a usize, an f32, an f64, a struct that derives ffi.CLayout, or nothing from a function"},
		{"signature", "x86-64-linux", "@callback(\"cmp\")\nfunction entry(n: i32): usize;" + tail,
			"@callback entry: the declaration takes no parameters and returns usize"},
		{"result", "x86-64-linux", "@callback(\"cmp\")\nfunction entry(): i32;" + tail,
			"@callback entry: the declaration takes no parameters and returns usize"},
		{"unknown", "x86-64-linux", "@callback(\"nope\")\nfunction entry(): usize;" + tail,
			"@callback entry: the program has no top-level function nope"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "m.fern")
			if err := os.WriteFile(path, []byte(c.src), 0o644); err != nil {
				t.Fatal(err)
			}
			args := []string{"-target", c.target}
			if c.name != "wasm" {
				args = append(args, "-shared", "-export", "f")
			}
			args = append(args, "-o", filepath.Join(dir, "out"), path, e2eharness.SelfHostStdlibRoot(t))
			cmd := exec.Command(e2eharness.SelfHostCLI(t), args...)
			cmd.Env = e2eharness.ChildEnv()
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), c.want) {
				t.Fatalf("want a refusal with %q, got %v:\n%s", c.want, err, out)
			}
		})
	}
}

// A @callback or a C @import that nothing reaches is not refused, so a
// program for the host or for WASI can import a module for Android and use
// its types.
func TestUnreachedNativeDeclarations(t *testing.T) {
	src := "@callback(\"cmp\")\nfunction entry(): usize;\n@import(\"libc.so.6\", \"getpid\")\nfunction c(): i32;\n" +
		"function cmp(a: usize, b: usize): i32 { return 0; }\npub function f(): usize { return entry() + c() as usize; }\n" +
		"function main(): i32 {\n  print(\"ok\");\n  return 0;\n}\n"
	for _, target := range []string{"x86-64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "m.fern")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", target, "-o", filepath.Join(dir, "out"), path, e2eharness.SelfHostStdlibRoot(t))
			cmd.Env = e2eharness.ChildEnv()
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("an unreached callback and import are refused: %v\n%s", err, out)
			}
			if target != "x86-64-linux" {
				return
			}
			run := exec.Command(filepath.Join(dir, "out"))
			if runner := e2eharness.X86_64Runner(t); len(runner) > 0 {
				run = exec.Command(runner[0], append(runner[1:], filepath.Join(dir, "out"))...)
			}
			out, err := run.CombinedOutput()
			if err != nil || string(out) != "ok\n" {
				t.Fatalf("run: %v, output %q", err, out)
			}
		})
	}
}

// callbackExecutableSrc gives C entries of an executable to __c_callv. The
// entries take a narrow integer with other bits in its register, ten
// integers, of which the last ones are on the stack, and floats.
const callbackExecutableSrc = `@callback("add3")
function add3_entry(): usize;

function add3(a: i32, b: usize, c: i64): i64 {
  return (a as i64) + (b as i64) + c;
}

@callback("narrow")
function narrow_entry(): usize;

function narrow(a: i32, d: u8, e: u32): i64 {
  return (a as i64) + (d as i64) + (e as i64);
}

@callback("ten")
function ten_entry(): usize;

function ten(a0: i64, a1: i64, a2: i64, a3: i64, a4: i64, a5: i64, a6: i64, a7: i64, a8: i64, a9: i64): i64 {
  return a0 + 2 * a1 + 3 * a2 + 4 * a3 + 5 * a4 + 6 * a5 + 7 * a6 + 8 * a7 + 9 * a8 + 10 * a9;
}

@callback("mix")
function mix_entry(): usize;

function mix(x: f64, k: i32, y: f64): f64 {
  return x * (k as f64) + y;
}

@callback("note")
function note_entry(): usize;

function note(n: i32): () {
  print("note " + n.to_string());
}

function callv(entry: usize, ints: [i64], floats: [f64], kind: i32): i64 {
  unsafe {
    let pi: usize = __alloc(128);
    let pf: usize = __alloc(80);
    for i in 0..ints.len() {
      __store_i64(pi + (8 * i) as usize, ints[i]);
    }
    for i in 0..floats.len() {
      __store_i64(pf + (8 * i) as usize, f64_bits(floats[i]));
    }
    let r = __c_callv(entry, pi, pf, kind + 8 * 256);
    __free(pi, 128);
    __free(pf, 80);
    return r as i64;
  }
}
`

const callbackExecutableMain = `
function main(): i32 {
  let none: f64[] = [];
  print(callv(add3_entry(), [-5, 40, 7], none, 0).to_string());
  print(callv(narrow_entry(), [0x1fffffffe, 0x104, 0x100000005], none, 0).to_string());
  print(callv(ten_entry(), [1, 2, 3, 4, 5, 6, 7, 8, 9, 10], none, 0).to_string());
  print(f64_from_bits(callv(mix_entry(), [4], [1.5, 0.25], 2)).to_string());
  let r = callv(note_entry(), [12], none, 0);
  return 0;
}
`

const callbackExecutableWant = "42\n7\n385\n6.25\nnote 12\n"

func buildCallbackExecutable(t *testing.T, target, src string, flags ...string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "m.fern")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "out")
	args := append([]string{"-target", target}, flags...)
	cmd := exec.Command(e2eharness.SelfHostCLI(t), append(args, "-o", bin, path, e2eharness.SelfHostStdlibRoot(t))...)
	cmd.Env = e2eharness.ChildEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out)
	}
	return bin
}

// An executable gives a C entry of a Fern function to C code, which calls
// it on the thread of the program.
func TestCallbackExecutable(t *testing.T) {
	src := callbackExecutableSrc + callbackExecutableMain
	for _, flags := range [][]string{nil, {"-harden"}} {
		name := strings.Join(append([]string{"plain"}, flags...), "")
		t.Run("x86-64-linux/"+name, func(t *testing.T) {
			bin := buildCallbackExecutable(t, "x86-64-linux", src, flags...)
			run := exec.Command(bin)
			if runner := e2eharness.X86_64Runner(t); len(runner) > 0 {
				run = exec.Command(runner[0], append(runner[1:], bin)...)
			}
			out, err := run.CombinedOutput()
			if err != nil || string(out) != callbackExecutableWant {
				t.Fatalf("run: %v, output %q, want %q", err, out, callbackExecutableWant)
			}
		})
		t.Run("arm64-linux/"+name, func(t *testing.T) {
			_, qemu := e2eharness.Arm64Tooling(t)
			bin := buildCallbackExecutable(t, "arm64-linux", src, flags...)
			out, err := e2eharness.RunArm64Bin(qemu, bin).CombinedOutput()
			if err != nil || string(out) != callbackExecutableWant {
				t.Fatalf("run: %v, output %q, want %q", err, out, callbackExecutableWant)
			}
		})
	}
}

const callbackAbortMain = `
@callback("fetch")
function fetch_entry(): usize;

function fetch(i: i32): i32 {
  let xs: i32[] = [4, 2];
  return xs[i];
}

function main(): i32 {
  let none: f64[] = [];
  return callv(fetch_entry(), [7], none, 0) as i32;
}
`

// The report of a check that fails in a callback ends with exit code 134. The
// stack top of the walk is then the frame of the C entry.
func TestCallbackAbortBacktrace(t *testing.T) {
	src := callbackExecutableSrc + callbackAbortMain
	for _, flags := range [][]string{nil, {"-pie"}} {
		t.Run(strings.Join(append([]string{"plain"}, flags...), ""), func(t *testing.T) {
			bin := buildCallbackExecutable(t, "x86-64-linux", src, flags...)
			run := exec.Command(bin)
			if runner := e2eharness.X86_64Runner(t); len(runner) > 0 {
				run = exec.Command(runner[0], append(runner[1:], bin)...)
			}
			out, _ := run.CombinedOutput()
			if code := run.ProcessState.ExitCode(); code != 134 {
				t.Fatalf("exit %d, want 134\n%s", code, out)
			}
			if !strings.HasPrefix(string(out), "fern: array index out of range\nbacktrace:\n") || !strings.Contains(string(out), " fetch at m.fern:") {
				t.Fatalf("the report does not name fetch and its line:\n%s", out)
			}
		})
	}
}

// callbackDarwinMain adds the cases that need Darwin. qsort of libSystem
// calls the Fern comparator. The entry `packed` takes two i32 arguments on
// the stack, which the Apple ABI puts in one 8-byte word. The entry `halves`
// takes two 16-bit arguments and a bool in one word, below undefined bytes.
const callbackDarwinMain = `
@import("/usr/lib/libSystem.B.dylib", "qsort")
function c_qsort(base: usize, n: usize, size: usize, cmp: usize): ();

@callback("descending")
function descending_entry(): usize;

function descending(a: usize, b: usize): i32 {
  unsafe {
    return __load_i32(b) - __load_i32(a);
  }
}

@callback("packed")
function packed_entry(): usize;

function packed(a0: i64, a1: i64, a2: i64, a3: i64, a4: i64, a5: i64, a6: i64, a7: i64, s0: i32, s1: i32, s2: i64): i64 {
  return a7 + (s0 as i64) * 10 + (s1 as i64) * 100 + s2 * 1000;
}

@callback("halves")
function halves_entry(): usize;

function halves(a0: i64, a1: i64, a2: i64, a3: i64, a4: i64, a5: i64, a6: i64, a7: i64, s0: i16, s1: u16, s2: bool, s3: i32): i64 {
  return a7 + (s0 as i64) * 10 + (s1 as i64) * 100 + (if s2 { 10000000 } else { 0 }) + (s3 as i64) * 100000000;
}

function main(): i32 {
  let none: f64[] = [];
  print(callv(add3_entry(), [-5, 40, 7], none, 0).to_string());
  print(callv(narrow_entry(), [0x1fffffffe, 0x104, 0x100000005], none, 0).to_string());
  print(callv(ten_entry(), [1, 2, 3, 4, 5, 6, 7, 8, 9, 10], none, 0).to_string());
  print(f64_from_bits(callv(mix_entry(), [4], [1.5, 0.25], 2)).to_string());
  let r = callv(note_entry(), [12], none, 0);
  print(callv(packed_entry(), [0, 0, 0, 0, 0, 0, 0, 1, 0x300000002, 4], none, 0).to_string());
  print(callv(halves_entry(), [0, 0, 0, 0, 0, 0, 0, 1, 0x123456018001fffe, 5], none, 0).to_string());
  unsafe {
    let buf: usize = __alloc(16);
    __store_i32(buf, 3);
    __store_i32(buf + 4, 9);
    __store_i32(buf + 8, 1);
    __store_i32(buf + 12, 5);
    c_qsort(buf, 4 as usize, 4 as usize, descending_entry());
    print((__load_i32(buf) * 1000 + __load_i32(buf + 4) * 100 + __load_i32(buf + 8) * 10 + __load_i32(buf + 12)).to_string());
    __free(buf, 16);
  }
  return 0;
}
`

// An arm64-darwin executable gives a C entry to qsort of libSystem. On Apple
// Silicon it runs.
func TestArm64DarwinCallbacks(t *testing.T) {
	bin := buildCallbackExecutable(t, "arm64-darwin", callbackExecutableSrc+callbackDarwinMain)
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Logf("build check only: %s/%s cannot run an arm64 Mach-O", runtime.GOOS, runtime.GOARCH)
		return
	}
	out, err := exec.Command(bin).CombinedOutput()
	want := callbackExecutableWant + "4321\n513276881\n9531\n"
	if err != nil || string(out) != want {
		t.Fatalf("run: %v, output %q, want %q", err, out, want)
	}
}
