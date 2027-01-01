package e2e

import (
	"bytes"
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// fern -apk builds the wallpaper of tests/android/wallpaper. The manifest
// declares the service class, and not the engine class, as a wallpaper
// service. The constructor of the engine class takes the service and gives
// it to the constructor of WallpaperService.Engine. The engine class is a
// Handler.Callback, so the app can give its colours to the system. Each
// library exports the native methods of the two classes.
func TestApkWallpaper(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "papertest.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-package", "dev.fern.papertest", e2eharness.RepoPath("tests/android/wallpaper", "app.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	zr := zipOf(t, raw)
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"dev.fern.papertest.Paper", "android.permission.BIND_WALLPAPER", "android.service.wallpaper.WallpaperService", "android.service.wallpaper"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if bytes.Contains(man, utf16le("dev.fern.papertest.Engine")) {
		t.Error("the manifest names the engine class, which is not a service")
	}
	// The manifest, the uses-sdk, the application, the activity with its
	// meta-data, intent filter, action and category, and one service with
	// an intent filter, an action and a meta-data.
	if n := xmlElements(t, "AndroidManifest.xml", man); n != 12 {
		t.Errorf("the manifest has %d elements, want 12", n)
	}
	classes := readZipEntry(t, zr, "classes.dex")
	checkDex(t, classes)
	for _, s := range []string{"Ldev/fern/papertest/Paper;", "Ldev/fern/papertest/Engine;", "Landroid/service/wallpaper/WallpaperService$Engine;", "onCreateEngine", "onSurfaceCreated", "onSurfaceChanged", "onSurfaceDestroyed", "onVisibilityChanged", "onOffsetsChanged", "onComputeColors", "Landroid/app/WallpaperColors;", "Landroid/os/Handler$Callback;", "handleMessage"} {
		if !bytes.Contains(classes, []byte(s)) {
			t.Errorf("classes.dex has no string %q", s)
		}
	}
	// invoke-direct {v0, v1}: the engine and the service go to the
	// constructor of the superclass.
	found := false
	for at := 0; at+8 <= len(classes); at += 2 {
		if bytes.Equal(classes[at:at+2], []byte{0x70, 0x20}) && bytes.Equal(classes[at+4:at+8], []byte{0x10, 0x00, 0x0e, 0x00}) {
			found = true
		}
	}
	if !found {
		t.Error("classes.dex has no constructor that gives one argument to the constructor of its superclass")
	}
	want := []string{"ANativeActivity_onCreate", "Java_dev_fern_papertest_Paper_onCreateEngine", "Java_dev_fern_papertest_Paper_onDestroy",
		"Java_dev_fern_papertest_Engine_onCreate", "Java_dev_fern_papertest_Engine_onSurfaceCreated", "Java_dev_fern_papertest_Engine_onSurfaceChanged",
		"Java_dev_fern_papertest_Engine_onSurfaceDestroyed", "Java_dev_fern_papertest_Engine_onVisibilityChanged",
		"Java_dev_fern_papertest_Engine_onOffsetsChanged", "Java_dev_fern_papertest_Engine_onTouchEvent", "Java_dev_fern_papertest_Engine_onDestroy",
		"Java_dev_fern_papertest_Engine_onComputeColors", "Java_dev_fern_papertest_Engine_handleMessage"}
	for _, name := range []string{"lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		f, err := elf.NewFile(bytes.NewReader(readZipEntry(t, zr, name)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		syms, err := f.DynamicSymbols()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		have := map[string]bool{}
		needs := map[string]bool{}
		for _, s := range syms {
			if s.Section != elf.SHN_UNDEF {
				have[s.Name] = true
			} else {
				needs[s.Name] = true
			}
		}
		for _, w := range want {
			if !have[w] {
				t.Errorf("%s does not export %s", name, w)
			}
		}
		for _, w := range []string{"ANativeWindow_fromSurface", "ANativeWindow_release"} {
			if !needs[w] {
				t.Errorf("%s does not import %s", name, w)
			}
		}
	}
	verifyApkV2(t, raw)
}

// The engines of std/android/wallpaper on a fake JNI, with a thread of the
// harness in the place of the loop of the app. engine makes an object of
// the engine class with the service as the argument of its constructor,
// holds the loop with the bit of the wallpaper, and gives the engine a
// slot. Each callback of an engine sends its event with that slot and
// waits for the loop. A surface gives a window, which the engine holds
// until the loop took SurfaceDestroyed. Two engines live at one time. An
// engine that is gone frees its slot and its global reference, and the end
// of the service lets the loop go and keeps the bit of another service.
// set_colors makes the WallpaperColors of an engine and sends it to the
// Handler of the engine. The main thread keeps it, tells Android to read
// the colours, and gives it to each onComputeColors.
func TestAndroidWallpaper(t *testing.T) {
	const src = `import "std/android";
import "std/android/wallpaper";
import "std/jni";
pub function make(e: usize, service: usize): usize {
  return unsafe { wallpaper.engine(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, "dev.fern.papertest.Engine", 0 as usize) };
}
pub function on_create(e: usize, engine: usize, holder: usize): () {
  wallpaper.created(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(engine) }, unsafe { jni.object_from_raw(holder) });
}
pub function on_surface(e: usize, engine: usize, holder: usize): () {
  wallpaper.surface_created(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(engine) }, unsafe { jni.object_from_raw(holder) });
}
pub function on_size(e: usize, engine: usize, holder: usize, width: i32, height: i32): () {
  wallpaper.surface_changed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(engine) }, unsafe { jni.object_from_raw(holder) }, 1, width, height);
}
pub function on_gone(e: usize, engine: usize, holder: usize): () {
  wallpaper.surface_destroyed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(engine) }, unsafe { jni.object_from_raw(holder) });
}
pub function on_visible(e: usize, engine: usize, visible: i32): () {
  wallpaper.visibility(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(engine) }, visible as u8);
}
pub function on_offsets(e: usize, engine: usize, x_pixels: i32): () {
  wallpaper.offsets(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(engine) }, wallpaper.Offsets { x: 0.5 as f32, y: 0.25 as f32, x_step: 0.125 as f32, y_step: 1.0 as f32, x_pixels: x_pixels, y_pixels: 7 });
}
pub function on_touch(e: usize, engine: usize, motion: usize): () {
  wallpaper.touchable(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(engine) }, true);
  wallpaper.touched(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(engine) }, unsafe { jni.object_from_raw(motion) });
}
pub function on_engine_destroy(e: usize, engine: usize): () {
  wallpaper.engine_destroyed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(engine) });
}
pub function on_service_destroy(e: usize, service: usize): () {
  wallpaper.service_destroyed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) });
}
pub function paint(raw: usize, slot: i32, primary: i32, dark_text: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let c = wallpaper.Colors { primary: primary, secondary: Some(-2136294452), tertiary: None, dark_text: dark_text != 0, dark_theme: false };
  return if (wallpaper.set_colors(ctx, "dev.fern.papertest.Engine", wallpaper.Engine { slot: slot }, c)) { 1 } else { 0 };
}
pub function on_message(e: usize, engine: usize, msg: usize): i32 {
  return wallpaper.message(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(engine) }, unsafe { jni.object_from_raw(msg) }) as i32;
}
pub function on_colors(e: usize, engine: usize): usize {
  return wallpaper.colors(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(engine) });
}
`
	const android = `
int fern_windows_held;
void *ANativeWindow_fromSurface(void *env, void *surface) { fern_windows_held++; return (void *)((unsigned long)surface + 0x10000); }
void ANativeWindow_release(void *window) { fern_windows_held--; }
`
	const check = `#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <dlfcn.h>

enum { SERVICE = 0x100, LOADER = 0x200, ENGINE_CLASS = 0x300, HANDLER_CLASS = 0x310, CALLBACK_CLASS = 0x320, COLORS_CLASS = 0x330, COLOR_CLASS = 0x340,
       SERVICE_CLASS = 0x400, APPLICATION = 0x500, SURFACE = 0x700, ENGINE = 0x1000, HANDLER = 0x20000, COLOR = 0x30000, PALETTE = 0x40000, MESSAGE = 0x50000 };
struct point { int32_t id, tool; float x, y; int64_t ns; };
struct note { int32_t slot, flag, width, height; uintptr_t window; float x, y, x_step, y_step; int32_t x_pixels, y_pixels; struct point *points; };
struct message { int32_t kind; uintptr_t arg; };

enum { MOTION = 0x800 };
static int globals, next = 5000, nnames, nstrings, engines, supers, touchable, *windows_held;
static uintptr_t fern_field, made_with;
static const char *names[64];
static struct { uintptr_t id; char text[96]; } strings[512];
static int callbacks, no_colors, handlers, ncolors, palettes, hinted, sends, notified;
static uintptr_t handler_engine, sent_handler, sent_colors, computed, palette_args[4];
static uint32_t color_words[4];
static char ctor_sig[128];
static uintptr_t (*on_colors)(uintptr_t, uintptr_t);
static char seen[4096];
static uintptr_t ctx[40];
static pthread_mutex_t lock;
static int live;

static void require(int ok, const char *what) { if (!ok) { fprintf(stderr, "wallpaper: %s (globals=%d windows=%d)\nseen: %s\n", what, globals, *windows_held, seen); exit(1); } }
static uintptr_t fresh(void) { return next++; }
static const char *string_of(uintptr_t id) {
  for (int k = 0; k < nstrings; k++) if (strings[k].id == id) return strings[k].text;
  return 0;
}
static uintptr_t text(const char *s) {
  require(nstrings < 512, "the strings are full");
  uintptr_t id = fresh();
  strings[nstrings].id = id;
  strcpy(strings[nstrings++].text, s);
  return id;
}
// Set for an engine class that has no constructor from the service.
static int no_ctor;
static uintptr_t member(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  if (no_ctor && cls == ENGINE_CLASS && !strcmp(name, "<init>")) return 0;
  if (!strcmp(name, "<init>")) snprintf(ctor_sig, sizeof ctor_sig, "%s", sig);
  for (int k = 0; k < nnames; k++) if (!strcmp(names[k], name)) return k + 1;
  require(nnames < 64, "the names are full");
  names[nnames++] = strdup(name);
  return nnames;
}
static int is(uintptr_t id, const char *name) { return !strcmp(names[id - 1], name); }
static uintptr_t find_class(uintptr_t e, const char *name) {
  if (!strcmp(name, "android/os/Handler")) return HANDLER_CLASS;
  if (!strcmp(name, "android/os/Handler$Callback")) return CALLBACK_CLASS;
  if (!strcmp(name, "android/app/WallpaperColors")) return no_colors ? 0 : COLORS_CLASS;
  if (!strcmp(name, "android/graphics/Color")) return COLOR_CLASS;
  return strstr(name, "WallpaperService") ? SERVICE_CLASS : fresh();
}
static uintptr_t instance(uintptr_t e, uintptr_t obj, uintptr_t cls) { require(cls == CALLBACK_CLASS, "the engine is a Handler.Callback or not"); return callbacks; }
static uintptr_t get_class(uintptr_t e, uintptr_t obj) { return obj >= ENGINE && obj < ENGINE + 16 ? ENGINE_CLASS : fresh(); }
static uintptr_t new_object(uintptr_t e, uintptr_t cls, uintptr_t ctor, const uint64_t *args) {
  if (cls == HANDLER_CLASS) { handler_engine = args[1]; return HANDLER + handlers++; }
  if (cls == COLORS_CLASS) {
    hinted = strstr(ctor_sig, ";I)V") != 0;
    for (int k = 0; k < 4; k++) palette_args[k] = args[k];
    return PALETTE + palettes++;
  }
  require(cls == ENGINE_CLASS && is(ctor, "<init>"), "the constructor of the engine class");
  made_with = args[0];
  return ENGINE + engines++;
}
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "getClassLoader")) return LOADER;
  if (is(id, "loadClass")) { require(obj == LOADER && !strcmp(string_of(args[0]), "dev.fern.papertest.Engine"), "the engine class by its name"); return ENGINE_CLASS; }
  if (is(id, "getSurface")) return SURFACE + (obj & 15);
  if (is(id, "obtainMessage")) {
    require((int)args[0] == 1, "the command of the colours");
    sent_handler = obj;
    sent_colors = args[3];
    return MESSAGE;
  }
  return fresh();
}
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  if (is(id, "getProperty")) {
    char number[32];
    const char *key = string_of(args[0]);
    uintptr_t value = !strcmp(key, "dev.fern.android.lock") ? (uintptr_t)&lock : live ? (uintptr_t)ctx : 0;
    if (!value) return text("");
    snprintf(number, sizeof number, "%lu", (unsigned long)value);
    return text(number);
  }
  if (is(id, "valueOf")) {
    require(cls == COLOR_CLASS && ncolors < 4, "a Color of a colour word");
    color_words[ncolors] = (uint32_t)args[0];
    return COLOR + ncolors++;
  }
  return fresh();
}
// A MotionEvent of two pointers: the second finger goes down.
static uintptr_t icall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  require(obj == MOTION, "a call on the MotionEvent");
  if (is(id, "getActionMasked")) return 5;
  if (is(id, "getActionIndex")) return 1;
  if (is(id, "getPointerCount")) return 2;
  if (is(id, "getPointerId")) return 7 + (int32_t)args[0];
  if (is(id, "getToolType")) return 1 + (int32_t)args[0];
  require(0, "a method of MotionEvent that gives an int");
  return 0;
}
static int64_t jcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) { require(obj == MOTION && is(id, "getEventTime"), "getEventTime"); return 1234; }
static float fcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) { require(obj == MOTION, "a place of the MotionEvent"); return (is(id, "getX") ? 100.5f : 200.25f) + (float)args[0]; }
// Android reads the colours of an engine in its notifyColorsChanged. An
// engine also asks for touch events here.
static void vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "sendToTarget")) { require(obj == MESSAGE, "the message goes to its Handler"); sends++; return; }
  if (is(id, "setTouchEventsEnabled")) { require(args[0] == 1, "setTouchEventsEnabled(true)"); touchable++; return; }
  require(is(id, "notifyColorsChanged"), "notifyColorsChanged");
  notified++;
  computed = on_colors(e, obj);
}
static uintptr_t int_field(uintptr_t e, uintptr_t obj, uintptr_t id) { require(obj == MESSAGE, "a field of the message"); return is(id, "what") ? 1 : 0; }
static uintptr_t object_field(uintptr_t e, uintptr_t obj, uintptr_t id) { require(obj == MESSAGE && is(id, "obj"), "the object of the message"); return sent_colors; }
static uintptr_t new_local(uintptr_t e, uintptr_t ref) { return ref; }
static uintptr_t bcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) { require(is(id, "isPreview"), "isPreview"); return obj == ENGINE + 1; }
static uintptr_t nonvirtual(uintptr_t e, uintptr_t obj, uintptr_t cls, uintptr_t id, const uint64_t *args) { require(obj == SERVICE && cls == SERVICE_CLASS && is(id, "onDestroy"), "the onDestroy of WallpaperService"); supers++; return 0; }
static uintptr_t get_long(uintptr_t e, uintptr_t cls, uintptr_t field) { require(cls == ENGINE_CLASS, "the field of the engine class"); return fern_field; }
static void set_long(uintptr_t e, uintptr_t cls, uintptr_t field, uintptr_t value) { require(cls == ENGINE_CLASS, "the field of the engine class"); fern_field = value; }
static uintptr_t same(uintptr_t e, uintptr_t a, uintptr_t b) { return a == b; }
static uintptr_t new_global(uintptr_t e, uintptr_t ref) { globals++; return ref; }
static void delete_global(uintptr_t e, uintptr_t ref) { require(globals > 0, "a global reference deleted twice"); globals--; }
static uintptr_t new_string(uintptr_t e, const uint16_t *units, uintptr_t n) {
  char s[96];
  require(n < 96, "a short string");
  for (uintptr_t i = 0; i < n; i++) s[i] = (char)units[i];
  s[n] = 0;
  return text(s);
}
static int32_t utf_length(uintptr_t e, uintptr_t s) { return (int32_t)strlen(string_of(s)); }
static const char *utf_chars(uintptr_t e, uintptr_t s, uintptr_t copy) { return string_of(s); }
static void utf_release(uintptr_t e, uintptr_t s, const char *chars) {}
static int32_t push(uintptr_t e, int32_t n) { return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { return 0; }
static uintptr_t none(uintptr_t e) { return 0; }
static void release(uintptr_t e, uintptr_t ref) {}

// The loop of the app: it writes what each event carries, with the number
// of windows that the engines hold at that time, and then it replies. A
// message of kind 0 only wakes the loop, and has no note.
static void *loop(void *arg) {
  int *fds = (int *)ctx;
  struct message m;
  while (read(fds[0], &m, sizeof m) == sizeof m) {
    char one = 1;
    if (m.kind == 0) {
      strcat(seen, "wake;");
      if (write(fds[3], &one, 1) != 1) break;
      continue;
    }
    struct note *n = (struct note *)m.arg;
    char line[160];
    snprintf(line, sizeof line, "%d:%d f%d %dx%d w%lx x%d/%d/%d/%d p%d,%d h%d;", m.kind, n->slot, n->flag, n->width, n->height, (unsigned long)n->window,
             (int)(n->x * 1000), (int)(n->y * 1000), (int)(n->x_step * 1000), (int)(n->y_step * 1000), n->x_pixels, n->y_pixels, *windows_held);
    strcat(seen, line);
    for (int k = 0; m.kind == 53 && k < n->height; k++) {
      snprintf(line, sizeof line, "(%d/%d %d,%d %ld)", n->points[k].id, n->points[k].tool, (int)(n->points[k].x * 100), (int)(n->points[k].y * 100), (long)n->points[k].ns);
      strcat(seen, line);
    }
    if (write(fds[3], &one, 1) != 1) break;
  }
  return 0;
}
static void expect(const char *want, const char *what) {
  require(!strcmp(seen, want), what);
  seen[0] = 0;
}
int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  if (!lib) { fprintf(stderr, "%s\n", dlerror()); return 2; }
  void *android = dlopen("libandroid.so", RTLD_NOW);
  if (!android) { fprintf(stderr, "%s\n", dlerror()); return 2; }
  windows_held = dlsym(android, "fern_windows_held");
  uintptr_t (*make)(uintptr_t, uintptr_t) = dlsym(lib, "make");
  void (*on_create)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_create");
  void (*on_surface)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_surface");
  void (*on_size)(uintptr_t, uintptr_t, uintptr_t, int32_t, int32_t) = dlsym(lib, "on_size");
  void (*on_gone)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_gone");
  void (*on_visible)(uintptr_t, uintptr_t, int32_t) = dlsym(lib, "on_visible");
  void (*on_offsets)(uintptr_t, uintptr_t, int32_t) = dlsym(lib, "on_offsets");
  void (*on_touch)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_touch");
  void (*on_engine_destroy)(uintptr_t, uintptr_t) = dlsym(lib, "on_engine_destroy");
  void (*on_service_destroy)(uintptr_t, uintptr_t) = dlsym(lib, "on_service_destroy");
  int32_t (*paint)(uintptr_t, int32_t, int32_t, int32_t) = dlsym(lib, "paint");
  int32_t (*on_message)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_message");
  on_colors = dlsym(lib, "on_colors");
  require(windows_held && make && on_create && on_surface && on_size && on_gone && on_visible && on_offsets && on_touch && on_engine_destroy && on_service_destroy && paint && on_message && on_colors, "the entries");
  static uintptr_t table[240];
  static uintptr_t env;
  table[6] = (uintptr_t)find_class;
  table[15] = (uintptr_t)none;
  table[17] = (uintptr_t)none;
  table[19] = (uintptr_t)push;
  table[20] = (uintptr_t)pop;
  table[21] = (uintptr_t)new_global;
  table[22] = (uintptr_t)delete_global;
  table[23] = (uintptr_t)release;
  table[24] = (uintptr_t)same;
  table[25] = (uintptr_t)new_local;
  table[32] = (uintptr_t)instance;
  table[63] = (uintptr_t)vcall;
  table[94] = (uintptr_t)member;
  table[95] = (uintptr_t)object_field;
  table[100] = (uintptr_t)int_field;
  table[30] = (uintptr_t)new_object;
  table[31] = (uintptr_t)get_class;
  table[33] = (uintptr_t)member;
  table[36] = (uintptr_t)object;
  table[39] = (uintptr_t)bcall;
  table[51] = (uintptr_t)icall;
  table[54] = (uintptr_t)jcall;
  table[57] = (uintptr_t)fcall;
  table[93] = (uintptr_t)nonvirtual;
  table[113] = (uintptr_t)member;
  table[116] = (uintptr_t)static_object;
  table[144] = (uintptr_t)member;
  table[151] = (uintptr_t)get_long;
  table[160] = (uintptr_t)set_long;
  table[163] = (uintptr_t)new_string;
  table[168] = (uintptr_t)utf_length;
  table[169] = (uintptr_t)utf_chars;
  table[170] = (uintptr_t)utf_release;
  env = (uintptr_t)table;
  uintptr_t e = (uintptr_t)&env;
  int *fds = (int *)ctx, *held = (int *)ctx + 58;
  require(pipe(fds) == 0 && pipe(fds + 2) == 0, "the pipes of the loop");
  pthread_t thread;
  require(pthread_create(&thread, 0, loop, 0) == 0, "the thread of the loop");
  live = 1;
  // The media browser of the app holds the loop too.
  *held = 1;

  int base = globals;
  uintptr_t home = make(e, SERVICE);
  require(home == ENGINE && made_with == SERVICE, "engine makes an object of the class with the service");
  require(*held == 3, "engine holds the loop with the bit of the wallpaper");
  require(globals == base + 1 && seen[0] == 0, "an engine has one global reference, and no event before onCreate");

  on_create(e, home, 0x900);
  on_surface(e, home, 0x900);
  on_size(e, home, 0x900, 1080, 2400);
  on_visible(e, home, 1);
  on_offsets(e, home, -270);
  expect("46:0 f0 0x0 w0 x0/0/0/0 p0,0 h0;47:0 f0 0x0 w10700 x0/0/0/0 p0,0 h1;48:0 f0 1080x2400 w10700 x0/0/0/0 p0,0 h1;50:0 f1 0x0 w0 x0/0/0/0 p0,0 h1;51:0 f0 0x0 w0 x500/250/125/1000 p-270,7 h1;", "the events of the home engine");

  // A touch gives its action, the index of its pointer, and each pointer
  // with its place and the time of the event in nanoseconds.
  on_touch(e, home, MOTION);
  require(touchable == 1, "touchable asks Android for the touches");
  expect("53:0 f5 1x2 w0 x0/0/0/0 p0,0 h1;(7/1 10050,20025 1234000000)(8/2 10150,20125 1234000000)", "a touch of two pointers");

  // The preview of the picker: a second engine, in the next slot.
  uintptr_t preview = make(e, SERVICE);
  require(preview == ENGINE + 1 && globals == base + 2, "a second engine");
  on_create(e, preview, 0x901);
  on_surface(e, preview, 0x901);
  on_visible(e, preview, 1);
  on_visible(e, home, 0);
  expect("46:1 f1 0x0 w0 x0/0/0/0 p0,0 h1;47:1 f0 0x0 w10701 x0/0/0/0 p0,0 h2;50:1 f1 0x0 w0 x0/0/0/0 p0,0 h2;50:0 f0 0x0 w0 x0/0/0/0 p0,0 h2;", "the preview engine beside the home engine");

  // The loop takes SurfaceDestroyed while the engine holds the window.
  on_gone(e, preview, 0x901);
  require(*windows_held == 1, "the window of the preview is let go after the loop took the event");
  on_gone(e, preview, 0x901);
  on_size(e, preview, 0x901, 1, 1);
  on_engine_destroy(e, preview);
  expect("49:1 f0 0x0 w10701 x0/0/0/0 p0,0 h2;52:1 f0 0x0 w0 x0/0/0/0 p0,0 h1;", "an engine with no window sends no surface event, and then it is destroyed");
  require(globals == base + 1, "a destroyed engine has no global reference");
  on_visible(e, preview, 1);
  on_touch(e, preview, MOTION);
  expect("", "an engine that is gone sends no event");

  // A new engine takes the free slot. An engine that is destroyed with a
  // window gives SurfaceDestroyed first.
  uintptr_t again = make(e, SERVICE);
  require(again == ENGINE + 2, "a third engine");
  on_create(e, again, 0x902);
  on_surface(e, again, 0x902);
  on_engine_destroy(e, again);
  expect("46:1 f0 0x0 w0 x0/0/0/0 p0,0 h1;47:1 f0 0x0 w10702 x0/0/0/0 p0,0 h2;49:1 f0 0x0 w10702 x0/0/0/0 p0,0 h2;52:1 f0 0x0 w0 x0/0/0/0 p0,0 h1;", "a new engine in the slot of an engine that is gone");

  on_engine_destroy(e, home);
  expect("49:0 f0 0x0 w10700 x0/0/0/0 p0,0 h1;52:0 f0 0x0 w0 x0/0/0/0 p0,0 h0;", "the home engine goes");
  require(globals == base && *windows_held == 0, "no engine holds a reference or a window");

  on_service_destroy(e, SERVICE);
  require(supers == 1 && *held == 1, "the service calls the onDestroy of WallpaperService, and lets go its bit only");
  expect("wake;", "the onDestroy of the service wakes the loop, so that it reads its holders again");

  no_ctor = 1;
  require(make(e, SERVICE) == 0 && globals == base, "a class with no constructor from the service makes no engine");
  no_ctor = 0;

  // Nine engines: the ninth has no slot, and sends no event.
  uintptr_t many[9];
  for (int k = 0; k < 9; k++) many[k] = make(e, SERVICE);
  require(globals == base + 8, "eight engines have a slot");
  on_create(e, many[8], 0x903);
  on_surface(e, many[8], 0x903);
  expect("", "an engine with no slot sends no event");
  require(*windows_held == 0, "an engine with no slot holds no window");
  for (int k = 0; k < 9; k++) on_engine_destroy(e, many[k]);
  require(globals == base, "each engine is gone");

  // The context of the loop for set_colors: its JNIEnv, the Application
  // in the place of an activity, and the API level.
  ctx[4] = e;
  ctx[21] = APPLICATION;
  ctx[23] = 31;
  uintptr_t plain = make(e, SERVICE);
  require(globals == base + 1 && handlers == 0, "an engine class that is not a Handler.Callback has no Handler");
  require(paint((uintptr_t)ctx, 0, (int32_t)0xff332211, 1) == 0 && sends == 0 && palettes == 0, "an engine with no Handler takes no colours");
  require(on_colors(e, plain) == 0, "an engine with no colours gives null");
  on_engine_destroy(e, plain);

  callbacks = 1;
  uintptr_t tinted = make(e, SERVICE);
  require(globals == base + 2 && handlers == 1 && handler_engine == tinted, "an engine has a Handler that gives each message to it");
  require(on_colors(e, tinted) == 0, "an engine gives null before the app gives its colours");
  ncolors = 0;
  require(paint((uintptr_t)ctx, 0, (int32_t)0xff332211, 1) == 1, "set_colors makes the colours and sends them");
  require(sends == 1 && sent_handler == HANDLER && sent_colors == PALETTE, "the colours go to the Handler of the engine");
  require(ncolors == 2 && color_words[0] == 0xff112233 && color_words[1] == 0x80ccbbaa, "each pixel word is a colour of android.graphics.Color");
  require(palette_args[0] == COLOR && palette_args[1] == COLOR + 1 && palette_args[2] == 0 && (int)palette_args[3] == 1 && hinted, "from API level 31 the constructor takes the hints");
  require(globals == base + 2 && notified == 0, "the loop thread keeps no reference, and tells Android nothing");
  require(on_message(e, tinted, MESSAGE) == 1 && notified == 1 && computed == PALETTE, "the main thread keeps the colours, and Android reads them in notifyColorsChanged");
  require(globals == base + 3 && on_colors(e, tinted) == PALETTE, "the engine holds its colours for the next onComputeColors");

  // Below API level 31 the constructor takes no hints. New colours take
  // the place of the old ones.
  ctx[23] = 30;
  ncolors = 0;
  require(paint((uintptr_t)ctx, 0, (int32_t)0xff000000, 1) == 1 && sent_colors == PALETTE + 1 && !hinted && color_words[0] == 0xff000000, "the constructor with no hints");
  require(on_message(e, tinted, MESSAGE) == 1 && notified == 2 && computed == PALETTE + 1 && globals == base + 3, "new colours take the place of the old ones");

  // A device below API level 27 has no WallpaperColors. A slot with no
  // engine takes no colours.
  no_colors = 1;
  require(paint((uintptr_t)ctx, 0, 0, 0) == 0 && sends == 2, "no colours with no WallpaperColors class");
  no_colors = 0;
  require(paint((uintptr_t)ctx, 1, 0, 0) == 0 && paint((uintptr_t)ctx, 8, 0, 0) == 0 && paint((uintptr_t)ctx, -1, 0, 0) == 0 && sends == 2, "no colours for a slot with no engine");

  on_engine_destroy(e, tinted);
  require(globals == base, "an engine that is gone holds no Handler and no colours");
  require(on_message(e, tinted, MESSAGE) == 1 && notified == 2 && on_colors(e, tinted) == 0, "a message for an engine that is gone does nothing");
  callbacks = 0;

  // When the loop is gone, a surface still comes and goes, and the engine
  // holds no window after.
  seen[0] = 0;
  uintptr_t alone = make(e, SERVICE);
  live = 0;
  on_surface(e, alone, 0x904);
  require(*windows_held == 1, "an engine holds its window with no loop");
  on_gone(e, alone, 0x904);
  on_engine_destroy(e, alone);
  require(*windows_held == 0 && globals == base && seen[0] == 0, "an engine with no loop leaves nothing");
  return 0;
}
`
	androidMockCheck(t, src, "make,on_create,on_surface,on_size,on_gone,on_visible,on_offsets,on_touch,on_engine_destroy,on_service_destroy,paint,on_message,on_colors", check, android)
}
