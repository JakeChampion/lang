package e2e

import "testing"

// The overlay of std/android/overlay on a fake JNI, with the harness in the
// place of the loop of the app. onServiceConnected adds a window that shows
// nothing, takes no touch and covers the system bars, holds the loop, and
// sends Ready with a global reference to the view. show and close go to the
// main thread as messages of a Handler. A colour shows the view, an alpha
// of 0 hides it, and close removes it. onDestroy sends Gone and lets the
// loop go. No call leaves a reference.
func TestAndroidOverlay(t *testing.T) {
	const src = `import "std/android";
import "std/android/handler";
import "std/android/overlay";
import "std/jni";
pub function on_connected(e: usize, service: usize): () {
  unsafe { overlay.connected(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, 0 as usize); }
}
pub function on_destroy(e: usize, service: usize): () {
  overlay.destroyed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) });
}
pub function on_message(e: usize, msg: usize): i32 {
  return overlay.handled(unsafe { jni.env_from_raw(e) }, jni.null(), unsafe { jni.object_from_raw(msg) }) as i32;
}
// The handler of the overlay of the event, or 0 for no overlay.
pub function on_event(raw: usize, kind: i32, arg: usize): usize {
  let ctx = unsafe { android.app_from_raw(raw) };
  return match (overlay.event(ctx, android.Posted(kind, arg))) {
    Some(overlay.Ready(o)) => o.commands.held.raw(),
    Some(overlay.Gone) => 1 as usize,
    None => 0 as usize,
  };
}
function of(view: usize, held: usize): overlay.Overlay {
  return overlay.Overlay { view: unsafe { jni.global_from_raw(view) }, commands: handler.Handler { held: unsafe { jni.global_from_raw(held) } } };
}
pub function paint(raw: usize, view: usize, held: usize, color: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return if (overlay.show(ctx, of(view, held), color)) { 1 } else { 0 };
}
pub function shut(raw: usize, view: usize, held: usize): () {
  let ctx = unsafe { android.app_from_raw(raw) };
  overlay.close(ctx, of(view, held));
}
`
	const check = `#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <dlfcn.h>

enum { SERVICE = 0x100, APP = 0x200, VIEW = 0x300, WINDOWS = 0x400, PARAMS = 0x500, HANDLER = 0x600, MESSAGE = 0x700, WEAK = 0x10000 };
struct message { int32_t kind; uintptr_t arg; };

static int frames, globals, live, pending, nnames, nstrings, fail_add;
static const char *names[96];
static struct { uintptr_t id; char text[96]; } strings[256];
static char seen[256], calls[1024];
static int what, arg1;
static uintptr_t obj_, next = 5000, ctx[40];
static pthread_mutex_t lock;

static void require(int ok, const char *why) { if (!ok) { fprintf(stderr, "overlay: %s (frames=%d globals=%d)\nseen: %s\ncalls: %s\n", why, frames, globals, seen, calls); exit(1); } }
static void say(const char *s) { require(strlen(calls) + strlen(s) + 1 < sizeof calls, "the calls are full"); strcat(calls, s); }
static const char *string_of(uintptr_t id) { for (int k = 0; k < nstrings; k++) if (strings[k].id == id) return strings[k].text; return 0; }
static uintptr_t text(const char *s) { require(nstrings < 256, "the strings are full"); strings[nstrings].id = next++; strcpy(strings[nstrings].text, s); return strings[nstrings++].id; }
static uintptr_t member(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  if (!strcmp(name, "<init>")) name = !strcmp(sig, "(IIIII)V") ? "newParams" : !strcmp(sig, "(Landroid/content/Context;)V") ? "newView" : "newHandler";
  for (int k = 0; k < nnames; k++) if (!strcmp(names[k], name)) return k + 1;
  require(nnames < 96, "the names are full");
  names[nnames++] = strdup(name);
  return nnames;
}
static int is(uintptr_t id, const char *name) { return !strcmp(names[id - 1], name); }
static uintptr_t find_class(uintptr_t e, const char *name) { return next++; }
static uintptr_t create(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *a) {
  char line[96];
  if (is(id, "newView")) { require(a[0] == SERVICE, "the view has the service as its Context"); return VIEW; }
  if (is(id, "newParams")) {
    sprintf(line, "params(%d,%d,%d,%x,%d);", (int)(int32_t)a[0], (int)(int32_t)a[1], (int)(int32_t)a[2], (unsigned)a[3], (int)(int32_t)a[4]);
    say(line);
    return PARAMS;
  }
  return HANDLER;
}
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *a) {
  if (is(id, "getSystemService")) { require(obj == SERVICE && !strcmp(string_of(a[0]), "window"), "the WindowManager of the service"); return WINDOWS; }
  if (is(id, "getContext")) { require(obj == VIEW, "the Context of the view"); return SERVICE; }
  if (is(id, "loadClass")) { require(!strcmp(string_of(a[0]), "dev.fern.android.Overlay"), "the class of the callback"); return next++; }
  if (is(id, "obtainMessage")) { require(obj == HANDLER, "a message of the handler"); what = (int)a[0]; arg1 = (int)(int32_t)a[1]; obj_ = a[3]; return MESSAGE; }
  return next++;
}
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *a) {
  if (is(id, "getProperty")) {
    char n[32];
    const char *key = string_of(a[0]);
    uintptr_t v = !strcmp(key, "dev.fern.android.lock") ? (uintptr_t)&lock : !strcmp(key, "dev.fern.android.ended") ? 0 : live ? (uintptr_t)ctx : 0;
    if (!v) return text("");
    snprintf(n, sizeof n, "%lu", (unsigned long)v);
    return text(n);
  }
  return next++;
}
static uintptr_t vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *a) {
  char line[96];
  if (is(id, "sendToTarget")) { require(obj == MESSAGE, "the message goes"); say("send;"); return 0; }
  if (is(id, "addView")) { require(obj == WINDOWS && a[0] == VIEW && a[1] == PARAMS, "addView of the view"); if (fail_add) { pending = 1; return 0; } say("add;"); return 0; }
  if (is(id, "removeView")) { require(obj == WINDOWS && a[0] == VIEW, "removeView of the view"); say("remove;"); return 0; }
  if (is(id, "setFitInsetsTypes")) { require(obj == PARAMS, "the insets of the window"); sprintf(line, "fit(%d);", (int)a[0]); say(line); return 0; }
  require(obj == VIEW, "a call of the view");
  sprintf(line, is(id, "setVisibility") ? "%s(%d);" : "%s(%x);", names[id - 1], (unsigned)(uint32_t)a[0]);
  say(line);
  return 0;
}
static uintptr_t nonvirtual(uintptr_t e, uintptr_t obj, uintptr_t cls, uintptr_t id, const uint64_t *a) { require(obj == SERVICE && is(id, "onDestroy"), "the onDestroy of Service"); say("super;"); return 0; }
static uintptr_t get_object(uintptr_t e, uintptr_t obj, uintptr_t id) { require(obj == MESSAGE && is(id, "obj"), "the object of the message"); return obj_; }
static int32_t get_int(uintptr_t e, uintptr_t obj, uintptr_t id) { require(obj == MESSAGE, "a field of the message"); return is(id, "what") ? what : arg1; }
static void set_int(uintptr_t e, uintptr_t obj, uintptr_t id, int32_t v) { char line[64]; require(obj == PARAMS && is(id, "layoutInDisplayCutoutMode"), "the cutout mode"); sprintf(line, "cutout(%d);", v); say(line); }
static uintptr_t new_global(uintptr_t e, uintptr_t ref) { globals++; return ref; }
static void delete_global(uintptr_t e, uintptr_t ref) { require(globals > 0, "a global reference deleted twice"); globals--; }
static uintptr_t new_weak(uintptr_t e, uintptr_t ref) { return ref | WEAK; }
static uint8_t is_same(uintptr_t e, uintptr_t a, uintptr_t b) { return a == b; }
static uintptr_t new_string(uintptr_t e, const uint16_t *u, uintptr_t n) { char s[96]; require(n < 96, "a short string"); for (uintptr_t i = 0; i < n; i++) s[i] = (char)u[i]; s[n] = 0; return text(s); }
static int32_t utf_length(uintptr_t e, uintptr_t s) { return (int32_t)strlen(string_of(s) ? string_of(s) : ""); }
static const char *utf_chars(uintptr_t e, uintptr_t s, uintptr_t copy) { return string_of(s) ? string_of(s) : ""; }
static int32_t push(uintptr_t e, int32_t n) { frames++; return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { frames--; return 0; }
static uintptr_t exception(uintptr_t e) { return pending ? 0x900 : 0; }
static void clear(uintptr_t e) { pending = 0; }
static uintptr_t class_of(uintptr_t e, uintptr_t o) { return next++; }
static void nothing(void) {}

static void *loop(void *arg) {
  int *fds = (int *)ctx;
  struct message m;
  while (read(fds[0], &m, sizeof m) == sizeof m) {
    sprintf(seen + strlen(seen), "%d:%lx;", m.kind, (unsigned long)m.arg);
    char one = 1;
    if (write(fds[3], &one, 1) != 1) break;
  }
  return 0;
}
static void expect(char *got, const char *want, const char *why) { if (strcmp(got, want)) fprintf(stderr, "want: %s\n", want); require(!strcmp(got, want), why); got[0] = 0; }

int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  if (!lib) { fprintf(stderr, "%s\n", dlerror()); return 2; }
  void (*on_connected)(uintptr_t, uintptr_t) = dlsym(lib, "on_connected");
  void (*on_destroy)(uintptr_t, uintptr_t) = dlsym(lib, "on_destroy");
  int32_t (*on_message)(uintptr_t, uintptr_t) = dlsym(lib, "on_message");
  uintptr_t (*on_event)(uintptr_t, int32_t, uintptr_t) = dlsym(lib, "on_event");
  int32_t (*paint)(uintptr_t, uintptr_t, uintptr_t, int32_t) = dlsym(lib, "paint");
  void (*shut)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "shut");
  require(on_connected && on_destroy && on_message && on_event && paint && shut, "the entries");
  static uintptr_t table[240];
  for (int k = 0; k < 240; k++) table[k] = (uintptr_t)nothing;
  table[6] = (uintptr_t)find_class; table[15] = (uintptr_t)exception; table[17] = (uintptr_t)clear;
  table[19] = (uintptr_t)push; table[20] = (uintptr_t)pop; table[21] = (uintptr_t)new_global; table[22] = (uintptr_t)delete_global;
  table[24] = (uintptr_t)is_same; table[30] = (uintptr_t)create; table[31] = (uintptr_t)class_of; table[33] = (uintptr_t)member;
  table[36] = (uintptr_t)object; table[63] = (uintptr_t)vcall; table[93] = (uintptr_t)nonvirtual; table[94] = (uintptr_t)member;
  table[95] = (uintptr_t)get_object; table[100] = (uintptr_t)get_int; table[109] = (uintptr_t)set_int;
  table[113] = (uintptr_t)member; table[116] = (uintptr_t)static_object; table[163] = (uintptr_t)new_string;
  table[168] = (uintptr_t)utf_length; table[169] = (uintptr_t)utf_chars; table[226] = (uintptr_t)new_weak;
  uintptr_t env = (uintptr_t)table, e = (uintptr_t)&env, c = (uintptr_t)ctx, activity[10] = {[3] = APP};
  int *fds = (int *)ctx, *held = (int *)ctx + 58;
  ctx[2] = (uintptr_t)activity;
  ctx[4] = e;
  require(pipe(fds) == 0 && pipe(fds + 2) == 0, "the pipes of the loop");
  pthread_t thread;
  require(pthread_create(&thread, 0, loop, 0) == 0, "the thread of the loop");
  live = 1;

  // The type 2032 with the flags of no focus, no touch, the whole screen,
  // no limits and the GPU.
  const char *window = "setVisibility(8);params(-1,-1,2032,1000318,-3);fit(0);cutout(3);add;";
  on_connected(e, SERVICE);
  expect(calls, window, "the window of the service");
  expect(seen, "100:300;", "onServiceConnected sends Ready with the view");
  require(*held == 64 && globals == 1 && frames == 0, "the service holds the loop and one reference to the view");

  require(on_event(c, 100, VIEW) == HANDLER && globals == 2 && frames == 0, "Ready has the view and a handler");
  require(on_event(c, 99, VIEW) == 0 && on_event(c, 101, 0) == 1 && globals == 2, "the other events");
  calls[0] = 0;

  require(paint(c, VIEW, HANDLER, (int32_t)0x99102030) == 1, "show sends a command");
  expect(calls, "send;", "show does no work on the loop thread");
  require(on_message(e, MESSAGE) == 1, "the callback took the message");
  expect(calls, "setBackgroundColor(99102030);setVisibility(0);", "a colour shows the view");
  require(paint(c, VIEW, HANDLER, 0x00ffffff) == 1 && on_message(e, MESSAGE) == 1, "show with no alpha");
  expect(calls, "send;setVisibility(8);", "an alpha of 0 hides the view");
  shut(c, VIEW, HANDLER);
  require(on_message(e, MESSAGE) == 1 && globals == 0 && frames == 0, "close leaves no reference");
  expect(calls, "send;remove;", "close removes the view");

  on_destroy(e, SERVICE);
  require(*held == 0 && globals == 0, "onDestroy lets the loop go");
  expect(calls, "super;", "onDestroy calls the onDestroy of Service");
  expect(seen, "101:0;0:0;", "onDestroy sends Gone and wakes the loop");

  // Android refuses the window: no event goes and no reference stays.
  fail_add = 1;
  on_connected(e, SERVICE);
  require(seen[0] == 0 && globals == 0 && frames == 0 && !pending, "a refused window leaves nothing");
  fail_add = 0;
  calls[0] = 0;

  // A loop that does not take the event: the window goes at once.
  int kept = fds[1];
  fds[1] = -1;
  on_connected(e, SERVICE);
  require(strstr(calls, "add;remove;") != 0 && globals == 0 && frames == 0, "a window that no loop takes goes");
  fds[1] = kept;
  return 0;
}
`
	androidJNIMockCheck(t, src, "on_connected,on_destroy,on_message,on_event,paint,shut", check)
}
