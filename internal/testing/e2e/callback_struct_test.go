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

// structCallbackC calls the entries of `table` with structs by value. The
// result is 0, or the number of the first call that is wrong. tail is the C
// side of an import: the arguments after two rects have no vector register
// on arm64.
const structCallbackC = `#include <stdint.h>
typedef struct { float w, h; } Size;
typedef struct { double x, y, w, h; } Rect;
typedef struct { int64_t a; double b; } Mix;
typedef struct { int64_t a, b, c; } Big;
typedef struct { float x, y, z; } Tri;
typedef struct { int32_t a; float b; } Pack;

double tail(Rect a, Rect b, Tri t, float f, Size s) {
  return a.x + 2 * b.h + 3 * t.x + 4 * t.y + 5 * t.z + 6 * f + 7 * s.w + 8 * s.h;
}

int check(void **table) {
  Size (*scale)(Size, float) = table[0];
  Rect (*inset)(Rect, double) = table[1];
  Mix (*mix)(Mix, int32_t) = table[2];
  Big (*shift)(Big, int32_t) = table[3];
  Tri (*turn)(Tri) = table[4];
  Pack (*bump)(Pack) = table[5];
  double (*floats)(Rect, Rect, Rect, Tri, float, Size, int32_t, uint8_t) = table[6];
  int64_t (*ints)(int64_t, int64_t, int64_t, int64_t, int64_t, int64_t, int64_t, Mix, int32_t, Big, int16_t) = table[7];
  void (*note)(Pack, int64_t *) = table[8];
  Size s = scale((Size){1.5f, 2}, 4);
  if (s.w != 6 || s.h != 8) return 1;
  Rect r = inset((Rect){1, 2, 3, 4}, 0.5);
  if (r.x != 1.5 || r.y != 2.5 || r.w != 2 || r.h != 3) return 2;
  Mix m = mix((Mix){-7, 2.5}, 3);
  if (m.a != -4 || m.b != 7.5) return 3;
  Big b = shift((Big){1, 2, 3}, -5);
  if (b.a != -4 || b.b != -3 || b.c != -2) return 4;
  Tri t = turn((Tri){1, 2, 3});
  if (t.x != 3 || t.y != 1 || t.z != 2) return 5;
  Pack p = bump((Pack){-9, 0.25f});
  if (p.a != -8 || p.b != 0.5f) return 6;
  if (floats((Rect){1, 0, 0, 0}, (Rect){0, 0, 0, 1}, (Rect){1, 2, 3, 4}, (Tri){5, 6, 7}, 8, (Size){9, 10}, -11, 12) != 1 + 1 + 4321 + 765 + 8 + 109 - 11 + 12) return 7;
  if (ints(1, 2, 3, 4, 5, 6, 7, (Mix){8, 0.5}, -9, (Big){10, 20, 30}, -2) != 28 + 8 + 5 - 9 + 60 - 2) return 8;
  int64_t got = 0;
  note((Pack){40, 2}, &got);
  if (got != 42) return 9;
  return 0;
}
`

// structCallbackSrc has the targets of the entries, and `fill`, which writes
// the address of each entry in the table of check.
const structCallbackSrc = `import "std/ffi";

@derive(ffi.CLayout)
struct Size { w: f32, h: f32 }

@derive(ffi.CLayout)
struct Rect { x: f64, y: f64, w: f64, h: f64 }

@derive(ffi.CLayout)
struct Mix { a: i64, b: f64 }

@derive(ffi.CLayout)
struct Big { a: i64, b: i64, c: i64 }

@derive(ffi.CLayout)
struct Tri { x: f32, y: f32, z: f32 }

@derive(ffi.CLayout)
struct Pack { a: i32, b: f32 }

@callback("scale")
function scale_entry(): usize;

function scale(s: Size, k: f32): Size {
  return Size { w: s.w * k, h: s.h * k };
}

@callback("inset")
function inset_entry(): usize;

function inset(r: Rect, d: f64): Rect {
  return Rect { x: r.x + d, y: r.y + d, w: r.w - 2.0 * d, h: r.h - 2.0 * d };
}

@callback("mix")
function mix_entry(): usize;

function mix(m: Mix, n: i32): Mix {
  return Mix { a: m.a + n as i64, b: m.b * n as f64 };
}

@callback("shift")
function shift_entry(): usize;

function shift(b: Big, n: i32): Big {
  let d = n as i64;
  return Big { a: b.a + d, b: b.b + d, c: b.c + d };
}

@callback("turn")
function turn_entry(): usize;

function turn(t: Tri): Tri {
  return Tri { x: t.z, y: t.x, z: t.y };
}

@callback("bump")
function bump_entry(): usize;

function bump(p: Pack): Pack {
  return Pack { a: p.a + 1, b: p.b * 2.0f32 };
}

@callback("floats")
function floats_entry(): usize;

function floats(a: Rect, b: Rect, c: Rect, t: Tri, f: f32, s: Size, n: i32, m: u8): f64 {
  let rect = c.x + 10.0 * c.y + 100.0 * c.w + 1000.0 * c.h;
  let tri = (t.x + 10.0f32 * t.y + 100.0f32 * t.z) as f64;
  return a.x + b.h + rect + tri + f as f64 + (s.w + 10.0f32 * s.h) as f64 + n as f64 + m as f64;
}

@callback("ints")
function ints_entry(): usize;

function ints(a: i64, b: i64, c: i64, d: i64, e: i64, f: i64, g: i64, m: Mix, x: i32, big: Big, y: i16): i64 {
  return a + b + c + d + e + f + g + m.a + (m.b * 10.0) as i64 + x as i64 + big.a + big.b + big.c + y as i64;
}

@callback("note")
function note_entry(): usize;

function note(p: Pack, out: usize): void {
  unsafe {
    __store_i64(out, p.a as i64 + p.b as i64);
  }
}

pub function fill(table: usize): void {
  let entries = [scale_entry(), inset_entry(), mix_entry(), shift_entry(), turn_entry(), bump_entry(), floats_entry(), ints_entry(), note_entry()];
  unsafe {
    for i in 0..entries.len() {
      __store_ptr(table + (8 * i) as usize, entries[i]);
    }
  }
}
`

const structTailSrc = `
pub function tail(): i32 {
  let a = Rect { x: 1.0, y: 0.0, w: 0.0, h: 0.0 };
  let b = Rect { x: 0.0, y: 0.0, w: 0.0, h: 10.0 };
  return c_tail(a, b, Tri { x: 1.0f32, y: 2.0f32, z: 3.0f32 }, 4.0f32, Size { w: 5.0f32, h: 6.0f32 }) as i32;
}
`

const structTailWant = "154"

// C code passes a struct by value to a callback, and takes one from it, by
// the convention of each target.
func TestCallbackStructs(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("TestArm64DarwinCallbackStructs has the Darwin convention")
	}
	src := structCallbackSrc + `
@import("libstructs.so", "tail")
function c_tail(a: Rect, b: Rect, t: Tri, f: f32, s: Size): f64;
` + structTailSrc + `
function main(): i32 {
  return 0;
}
`
	const loader = `#include <dlfcn.h>
#include <stdio.h>
int main(int c, char** v) {
  void *table[9];
  if (!dlopen(v[1], RTLD_NOW | RTLD_GLOBAL)) { fprintf(stderr, "%s\n", dlerror()); return 100; }
  int (*check)(void **) = dlsym(dlopen(v[1], RTLD_NOW), "check");
  void *h = dlopen(v[2], RTLD_NOW); if (!h) { fprintf(stderr, "%s\n", dlerror()); return 101; }
  void (*fill)(void **) = dlsym(h, "fill");
  int (*tail)(void) = dlsym(h, "tail");
  fill(table);
  printf("%d %d", check(table), tail());
  return 0;
}
`
	type leg struct {
		target, cc, runner string
	}
	gcc, qemu := e2eharness.Arm64Tooling(t)
	legs := []leg{{"arm64-linux", gcc, qemu}}
	if cc, err := exec.LookPath("gcc"); err == nil && runtime.GOARCH == "amd64" {
		legs = append(legs, leg{"x86-64-linux", cc, ""})
	}
	for _, l := range legs {
		t.Run(l.target, func(t *testing.T) {
			if l.target == "arm64-linux" {
				e2eharness.Arm64CLibc(t, l.cc)
			}
			dir := t.TempDir()
			files := map[string]string{"structs.c": structCallbackC, "load.c": loader}
			for name, text := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			lib, ld := filepath.Join(dir, "libstructs.so"), filepath.Join(dir, "load")
			for _, args := range [][]string{
				{"-shared", "-fPIC", "-O2", filepath.Join(dir, "structs.c"), "-Wl,-soname,libstructs.so", "-o", lib},
				{filepath.Join(dir, "load.c"), "-ldl", "-o", ld},
			} {
				if out, err := exec.Command(l.cc, args...).CombinedOutput(); err != nil {
					t.Fatalf("%s: %v\n%s", l.cc, err, out)
				}
			}
			so, out := buildImportLib(t, l.target, src, "fill,tail")
			if so == "" {
				t.Fatalf("build: %s", out)
			}
			cmd := exec.Command(ld, lib, so)
			if l.runner != "" {
				cmd = exec.Command(l.runner, ld, lib, so)
				cmd.Env = append(os.Environ(), "QEMU_LD_PREFIX=/usr/aarch64-linux-gnu")
			}
			got, err := cmd.CombinedOutput()
			if want := "0 " + structTailWant; err != nil || string(got) != want {
				t.Fatalf("the first call that is wrong, and tail: got %q, want %q (%v)", got, want, err)
			}
		})
	}
}

// The Apple convention packs the floats of a struct on the stack. clang
// builds the C side on Apple Silicon.
func TestArm64DarwinCallbackStructs(t *testing.T) {
	native := runtime.GOOS == "darwin" && runtime.GOARCH == "arm64"
	dir := t.TempDir()
	lib := filepath.Join(dir, "libstructs.dylib")
	src := structCallbackSrc + `
@import("` + lib + `", "tail")
function c_tail(a: Rect, b: Rect, t: Tri, f: f32, s: Size): f64;

@import("` + lib + `", "check")
function c_check(table: usize): i32;
` + structTailSrc + `
function main(): i32 {
  unsafe {
    let table: usize = __alloc(72);
    fill(table);
    print(c_check(table).to_string() + " " + tail().to_string());
    __free(table, 72);
  }
  return 0;
}
`
	bin := buildCallbackExecutable(t, "arm64-darwin", src)
	if !native {
		t.Logf("build only: %s/%s cannot run an arm64 Mach-O", runtime.GOOS, runtime.GOARCH)
		return
	}
	c := filepath.Join(dir, "structs.c")
	if err := os.WriteFile(c, []byte(structCallbackC), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cc", "-O2", "-dynamiclib", c, "-install_name", lib, "-o", lib).CombinedOutput(); err != nil {
		t.Fatalf("cc: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if got, want := strings.TrimSpace(string(out)), "0 "+structTailWant; err != nil || got != want {
		t.Fatalf("the first call that is wrong, and tail: got %q, want %q (%v)", got, want, err)
	}
}
