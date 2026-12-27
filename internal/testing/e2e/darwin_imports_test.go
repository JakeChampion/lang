package e2e

import (
	"debug/macho"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const (
	cgPath = "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
	cfPath = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
)

// darwinImportSrc calls a libSystem function, a CoreFoundation function and
// CoreGraphics functions. CGImageCreate takes eleven arguments: the last
// three are on the stack, where the Apple ABI packs the bool and the
// rendering intent. A weak import of a missing symbol is reached and not
// called. snprintf is variadic, and kCFBooleanTrue is a variable.
const darwinImportSrc = `@import("/usr/lib/libSystem.B.dylib", "getpid")
function c_getpid(): i32;

@import("/usr/lib/libSystem.B.dylib", "fern_no_such_symbol", weak)
function c_missing(): i32;

@import("` + cfPath + `", "CFStringCreateWithCString")
function cf_string(alloc: usize, s: usize, encoding: u32): usize;

@import("` + cfPath + `", "CFStringGetLength")
function cf_string_len(s: usize): i64;

@import("` + cfPath + `", "CFRelease")
function cf_release(p: usize): void;

@import("` + cfPath + `", "kCFBooleanTrue", data)
function cf_true(): usize;

@import("` + cfPath + `", "CFBooleanGetValue")
function cf_boolean(b: usize): u8;

@import("/usr/lib/libSystem.B.dylib", "snprintf", variadic(3))
function c_format(buf: usize, size: usize, format: usize, a: i32, b: f32, c: i64, s: usize): i32;

@import("` + cgPath + `", "CGMainDisplayID")
function cg_main_display(): u32;

@import("` + cgPath + `", "CGColorSpaceCreateDeviceRGB")
function cg_rgb(): usize;

@import("` + cgPath + `", "CGDataProviderCreateWithData")
function cg_provider(info: usize, data: usize, size: usize, release: usize): usize;

@import("` + cgPath + `", "CGImageCreate")
function cg_image(w: usize, h: usize, bpc: usize, bpp: usize, bpr: usize, space: usize, info: u32, provider: usize, decode: usize, interpolate: u8, intent: i32): usize;

@import("` + cgPath + `", "CGImageGetRenderingIntent")
function cg_image_intent(img: usize): i32;

@import("` + cgPath + `", "CGImageGetShouldInterpolate")
function cg_image_interpolates(img: usize): u8;

@import("` + cgPath + `", "CGImageGetHeight")
function cg_image_height(img: usize): usize;

function cstr(s: string): usize {
  unsafe {
    let p: usize = __alloc(s.len() + 1);
    for i in 0..s.len() {
      __store_u8(p + i as usize, s[i] as i32);
    }
    __store_u8(p + s.len() as usize, 0);
    return p;
  }
}

function main(): i32 {
  if (c_getpid() < 0) {
    return c_missing();
  }
  print(c_getpid().to_string());
  let s = cf_string(0 as usize, cstr("hello"), 0x08000100 as u32);
  print(cf_string_len(s).to_string());
  cf_release(s);
  print(cg_main_display().to_string());
  unsafe {
    let pixels: usize = __alloc(32);
    let img = cg_image(4 as usize, 2 as usize, 8 as usize, 32 as usize, 16 as usize, cg_rgb(), 1 as u32, cg_provider(0 as usize, pixels, 32 as usize, 0 as usize), 0 as usize, 1 as u8, 3);
    print(cg_image_height(img).to_string() + " " + cg_image_interpolates(img).to_string() + " " + cg_image_intent(img).to_string());
    print(cf_boolean(__load_ptr(cf_true())).to_string());
    let buf: usize = __alloc(64);
    let n = c_format(buf, 64 as usize, cstr("%d %.2f %lld %s"), -7, 2.5 as f32, 1234567890123i64, cstr("ok"));
    let text: u8[] = [];
    for i in 0..n {
      text = text.append(__load_u8(buf + i as usize) as u8);
    }
    print(string_from_bytes_unchecked(text));
  }
  return 0;
}
`

// An arm64-darwin executable loads each dylib that its C imports name, in
// the order of first use after libSystem, and binds each import from its
// own dylib. On Apple Silicon it runs.
func TestArm64DarwinCImports(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "imports.fern")
	if err := os.WriteFile(src, []byte(darwinImportSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "imports")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", "arm64-darwin", "-o", bin, src, e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("-target arm64-darwin: %v\n%s", err, out)
	}
	img, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	f, err := macho.NewFile(strings.NewReader(string(img)))
	if err != nil {
		t.Fatalf("not a Mach-O: %v", err)
	}
	libs, err := f.ImportedLibraries()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"/usr/lib/libSystem.B.dylib", cfPath, cgPath}; strings.Join(libs, ",") != strings.Join(want, ",") {
		t.Fatalf("LC_LOAD_DYLIB: got %v, want %v", libs, want)
	}
	binds, err := e2eharness.MachOBinds(img)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]e2eharness.MachOBind{
		"_getpid":                    {Ordinal: 1},
		"_fern_no_such_symbol":       {Ordinal: 1, Weak: true},
		"_CFStringCreateWithCString": {Ordinal: 2},
		"_CFRelease":                 {Ordinal: 2},
		"_kCFBooleanTrue":            {Ordinal: 2},
		"_snprintf":                  {Ordinal: 1},
		"_CGMainDisplayID":           {Ordinal: 3},
		"_CGImageCreate":             {Ordinal: 3},
	}
	for _, b := range binds {
		w, ok := want[b.Symbol]
		if !ok {
			continue
		}
		if b.Ordinal != w.Ordinal || b.Weak != w.Weak {
			t.Errorf("%s: got ordinal %d weak %v, want ordinal %d weak %v", b.Symbol, b.Ordinal, b.Weak, w.Ordinal, w.Weak)
		}
		delete(want, b.Symbol)
	}
	for sym := range want {
		t.Errorf("the bind stream does not name %s", sym)
	}

	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Logf("structural check only: %s/%s cannot run an arm64 Mach-O", runtime.GOOS, runtime.GOARCH)
		return
	}
	run := exec.Command(bin)
	out, err := run.Output()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 6 {
		t.Fatalf("want 6 lines, got %q", out)
	}
	if lines[0] != strconv.Itoa(run.Process.Pid) {
		t.Errorf("getpid: got %s, want %d", lines[0], run.Process.Pid)
	}
	if lines[1] != "5" {
		t.Errorf("CFStringGetLength: got %s, want 5", lines[1])
	}
	if _, err := strconv.ParseUint(lines[2], 10, 32); err != nil {
		t.Errorf("CGMainDisplayID: got %q, want a u32", lines[2])
	}
	if lines[3] != "2 1 3" {
		t.Errorf("CGImageCreate with packed stack arguments: got %q, want %q (height, interpolate, intent)", lines[3], "2 1 3")
	}
	if lines[4] != "1" {
		t.Errorf("CFBooleanGetValue of kCFBooleanTrue: got %s, want 1", lines[4])
	}
	if want := "-7 2.50 1234567890123 ok"; lines[5] != want {
		t.Errorf("snprintf: got %q, want %q", lines[5], want)
	}
}
