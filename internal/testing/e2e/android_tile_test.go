package e2e

import "testing"

// The Quick Settings tile of std/android/tile on a fake JNI, with the
// harness in the place of the loop of the app. Each callback of the
// service sends its event, and the callbacks that can come first hold the
// loop. onStartListening sends a global reference to the tile, and deletes
// it when the loop does not take the event. show sets the state, the label
// and the subtitle, with a Java null for "", and no subtitle below API
// level 29. release deletes the reference. onDestroy lets the loop go and
// calls the onDestroy of TileService. A callback of the service after its
// onDestroy holds no loop and starts none. open starts the activity of the
// app with a PendingIntent, and with an Intent below API level 34.
func TestAndroidTile(t *testing.T) {
	const src = `import "std/android";
import "std/android/tile";
import "std/jni";
pub function on_added(e: usize, service: usize): () {
  unsafe { tile.added(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, 0 as usize); }
}
pub function on_removed(e: usize, service: usize): () {
  unsafe { tile.removed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, 0 as usize); }
}
pub function on_listening(e: usize, service: usize): () {
  unsafe { tile.listening(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, 0 as usize); }
}
pub function on_stopped(e: usize): () {
  tile.stopped(unsafe { jni.env_from_raw(e) });
}
pub function on_click(e: usize): () {
  tile.clicked(unsafe { jni.env_from_raw(e) });
}
pub function on_destroy(e: usize, service: usize): () {
  tile.destroyed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) });
}
pub function on_open(e: usize, service: usize): i32 {
  return if (tile.open(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, "dev.fern.tiletest.NEW")) { 1 } else { 0 };
}
pub function show_named(raw: usize, held: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let look = tile.Look { state: tile.Active, label: "Palette", subtitle: "Dark" };
  return if (tile.show(ctx, tile.Tile { held: unsafe { jni.global_from_raw(held) } }, look)) { 1 } else { 0 };
}
pub function show_plain(raw: usize, held: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let look = tile.Look { state: tile.toggled(tile.Active), label: "", subtitle: "" };
  return if (tile.show(ctx, tile.Tile { held: unsafe { jni.global_from_raw(held) } }, look)) { 1 } else { 0 };
}
pub function drop(raw: usize, held: usize): () {
  let ctx = unsafe { android.app_from_raw(raw) };
  tile.release(ctx, tile.Tile { held: unsafe { jni.global_from_raw(held) } });
}
`
	const check = `#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <dlfcn.h>

enum { SERVICE = 0x100, SECOND_SERVICE = 0x200, SERVICE_CLASS = 0x400, TILE = 0x800, MANAGER = 0x900, LAUNCH = 0xa00, PENDING = 0xb00, WEAK = 0x10000 };
struct message { int32_t kind; uintptr_t arg; };

static int frames, globals, weaks, loops, next = 5000, nnames, nstrings, supers, has_tile = 1, launches = 1;
// The property of the services that Android destroyed.
static char ended[96];
// The service that the collector took, or 0.
static uintptr_t collected;
static const char *names[64];
static struct { uintptr_t id; char text[96]; } strings[256];
static char seen[4096], calls[4096];
static uintptr_t ctx[40];
static pthread_mutex_t lock;
static int live;

static void require(int ok, const char *what) { if (!ok) { fprintf(stderr, "tile: %s (frames=%d globals=%d)\nseen: %s\ncalls: %s\n", what, frames, globals, seen, calls); exit(1); } }
static uintptr_t fresh(void) { return next++; }
static const char *string_of(uintptr_t id) {
  for (int k = 0; k < nstrings; k++) if (strings[k].id == id) return strings[k].text;
  return 0;
}
static uintptr_t text(const char *s) {
  require(nstrings < 256, "the strings are full");
  uintptr_t id = fresh();
  strings[nstrings].id = id;
  strcpy(strings[nstrings++].text, s);
  return id;
}
// Set for a device below API level 29, which has no Tile.setSubtitle and
// no startActivityAndCollapse for a PendingIntent.
static int old_device;
static uintptr_t member(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  if (!strcmp(name, "startActivityAndCollapse")) name = strstr(sig, "PendingIntent") ? "startPending" : "startIntent";
  if (old_device && (!strcmp(name, "setSubtitle") || !strcmp(name, "startPending"))) return 0;
  for (int k = 0; k < nnames; k++) if (!strcmp(names[k], name)) return k + 1;
  require(nnames < 64, "the names are full");
  names[nnames++] = strdup(name);
  return nnames;
}
static int is(uintptr_t id, const char *name) { return !strcmp(names[id - 1], name); }
static uintptr_t find_class(uintptr_t e, const char *name) { return strstr(name, "TileService") ? SERVICE_CLASS : fresh(); }
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "getQsTile")) { require(obj == SERVICE || obj == SECOND_SERVICE, "getQsTile of the service"); return has_tile ? TILE : 0; }
  if (is(id, "getPackageManager")) { require(obj == SERVICE, "the Context of the service"); return MANAGER; }
  if (is(id, "getPackageName")) return text("dev.fern.tiletest");
  if (is(id, "getLaunchIntentForPackage")) { require(obj == MANAGER && !strcmp(string_of(args[0]), "dev.fern.tiletest"), "the package of the app"); return launches ? LAUNCH : 0; }
  if (is(id, "setAction")) { require(obj == LAUNCH, "the action of the intent of the app"); sprintf(calls + strlen(calls), "setAction('%s');", string_of(args[0])); return LAUNCH; }
  return fresh();
}
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  if (is(id, "getActivity")) { require(args[0] == SERVICE && args[2] == LAUNCH && (uint32_t)args[3] == 0x0c000000, "a PendingIntent of the intent that does not change"); return PENDING; }
  const char *key = string_of(args[0]);
  require(key != 0, "a property has a key");
  int of_ended = !strcmp(key, "dev.fern.android.ended");
  if (is(id, "setProperty") || is(id, "clearProperty")) {
    // The module changes only the property of the destroyed services.
    if (!of_ended) { loops++; return 0; }
    const char *value = is(id, "setProperty") ? string_of(args[1]) : "";
    require(value != 0 && strlen(value) < sizeof ended, "the property of the destroyed services has a value");
    strcpy(ended, value);
    return 0;
  }
  if (is(id, "getProperty")) {
    char number[32];
    if (of_ended) return text(ended);
    uintptr_t value = !strcmp(key, "dev.fern.android.lock") ? (uintptr_t)&lock : live ? (uintptr_t)ctx : 0;
    if (!value) return text("");
    snprintf(number, sizeof number, "%lu", (unsigned long)value);
    return text(number);
  }
  return fresh();
}
// A call of the tile: its name, and its argument as a string, as a number,
// or as null.
static uintptr_t vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  char line[160];
  if (is(id, "startPending") || is(id, "startIntent")) {
    require(obj == SERVICE && args[0] == (is(id, "startPending") ? PENDING : LAUNCH), "startActivityAndCollapse of the service");
    sprintf(calls + strlen(calls), "%s;", names[id - 1]);
    return 0;
  }
  require(obj == TILE, "a call of the tile");
  if (is(id, "updateTile")) snprintf(line, sizeof line, "updateTile();");
  else if (is(id, "setState")) snprintf(line, sizeof line, "setState(%d);", (int)(int32_t)args[0]);
  else if (!args[0]) snprintf(line, sizeof line, "%s(null);", names[id - 1]);
  else { require(string_of(args[0]) != 0, "a Java string"); snprintf(line, sizeof line, "%s('%s');", names[id - 1], string_of(args[0])); }
  strcat(calls, line);
  return 0;
}
static uintptr_t nonvirtual(uintptr_t e, uintptr_t obj, uintptr_t cls, uintptr_t id, const uint64_t *args) { require((obj == SERVICE || obj == SECOND_SERVICE) && cls == SERVICE_CLASS && is(id, "onDestroy"), "the onDestroy of TileService"); supers++; return 0; }
// A weak global reference is its object with the bit WEAK. It is the same
// object as the Java null after the collector took the object.
static uintptr_t new_weak(uintptr_t e, uintptr_t ref) { weaks++; return ref | WEAK; }
static void delete_weak(uintptr_t e, uintptr_t ref) { require(weaks > 0 && (ref & WEAK), "a weak reference deleted twice"); weaks--; }
static uintptr_t referent(uintptr_t ref) { return !(ref & WEAK) ? ref : (ref & ~(uintptr_t)WEAK) == collected ? 0 : ref & ~(uintptr_t)WEAK; }
static uint8_t is_same(uintptr_t e, uintptr_t a, uintptr_t b) { return referent(a) == referent(b); }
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
static int32_t push(uintptr_t e, int32_t n) { frames++; return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { frames--; return 0; }
static uintptr_t none(uintptr_t e) { return 0; }
static void release(uintptr_t e, uintptr_t ref) {}

// The loop of the app: it writes the kind and the argument of each event,
// and then it replies.
static void *loop(void *arg) {
  int *fds = (int *)ctx;
  struct message m;
  while (read(fds[0], &m, sizeof m) == sizeof m) {
    char line[64];
    snprintf(line, sizeof line, "%d:%lx;", m.kind, (unsigned long)m.arg);
    strcat(seen, line);
    char one = 1;
    if (write(fds[3], &one, 1) != 1) break;
  }
  return 0;
}
static void expect(const char *want, const char *what) {
  require(!strcmp(seen, want), what);
  seen[0] = 0;
}
static void called(const char *want, const char *what) {
  require(!strcmp(calls, want), what);
  calls[0] = 0;
}
int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  if (!lib) { fprintf(stderr, "%s\n", dlerror()); return 2; }
  void (*on_added)(uintptr_t, uintptr_t) = dlsym(lib, "on_added");
  void (*on_removed)(uintptr_t, uintptr_t) = dlsym(lib, "on_removed");
  void (*on_listening)(uintptr_t, uintptr_t) = dlsym(lib, "on_listening");
  void (*on_stopped)(uintptr_t) = dlsym(lib, "on_stopped");
  void (*on_click)(uintptr_t) = dlsym(lib, "on_click");
  void (*on_destroy)(uintptr_t, uintptr_t) = dlsym(lib, "on_destroy");
  int32_t (*on_open)(uintptr_t, uintptr_t) = dlsym(lib, "on_open");
  int32_t (*show_named)(uintptr_t, uintptr_t) = dlsym(lib, "show_named");
  int32_t (*show_plain)(uintptr_t, uintptr_t) = dlsym(lib, "show_plain");
  void (*drop)(uintptr_t, uintptr_t) = dlsym(lib, "drop");
  require(on_added && on_removed && on_listening && on_stopped && on_click && on_destroy && on_open && show_named && show_plain && drop, "the entries");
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
  table[24] = (uintptr_t)is_same;
  table[33] = (uintptr_t)member;
  table[36] = (uintptr_t)object;
  table[63] = (uintptr_t)vcall;
  table[93] = (uintptr_t)nonvirtual;
  table[113] = (uintptr_t)member;
  table[116] = (uintptr_t)static_object;
  table[163] = (uintptr_t)new_string;
  table[168] = (uintptr_t)utf_length;
  table[169] = (uintptr_t)utf_chars;
  table[170] = (uintptr_t)utf_release;
  table[226] = (uintptr_t)new_weak;
  table[227] = (uintptr_t)delete_weak;
  env = (uintptr_t)table;
  uintptr_t e = (uintptr_t)&env;
  // The pipes, the JNIEnv and the hold of the Context.
  int *fds = (int *)ctx, *held = (int *)ctx + 58;
  ctx[4] = e;
  require(pipe(fds) == 0 && pipe(fds + 2) == 0, "the pipes of the loop");
  pthread_t thread;
  require(pthread_create(&thread, 0, loop, 0) == 0, "the thread of the loop");
  live = 1;
  uintptr_t c = (uintptr_t)ctx;

  on_added(e, SERVICE);
  require(*held == 4, "onTileAdded holds the loop");
  expect("54:0;", "onTileAdded sends Added");
  *held = 0;
  on_removed(e, SERVICE);
  require(*held == 4, "onTileRemoved holds the loop");
  expect("55:0;", "onTileRemoved sends Removed");

  *held = 0;
  on_listening(e, SERVICE);
  require(*held == 4 && globals == 1 && frames == 0, "onStartListening holds the loop and one reference to the tile");
  expect("56:800;", "onStartListening sends Listening with the tile");
  on_click(e);
  expect("58:0;", "onClick sends Clicked");

  require(show_named(c, TILE) == 1 && globals == 1 && frames == 0, "show keeps the tile");
  called("setState(2);setLabel('Palette');setSubtitle('Dark');updateTile();", "a tile that is on, with a label and a subtitle");
  require(show_plain(c, TILE) == 1, "show a second time");
  called("setState(1);setLabel(null);setSubtitle(null);updateTile();", "a tile that is off, with the label of the app and no subtitle");
  old_device = 1;
  require(show_named(c, TILE) == 1, "show below API level 29");
  called("setState(2);setLabel('Palette');updateTile();", "no subtitle below API level 29");
  old_device = 0;

  on_stopped(e);
  expect("57:0;", "onStopListening sends Stopped");
  drop(c, TILE);
  require(globals == 0, "release deletes the reference to the tile");

  *held |= 1;
  on_destroy(e, SERVICE);
  require(*held == 1 && supers == 1 && globals == 0, "onDestroy lets go the bit of the tile only, and calls the onDestroy of TileService");
  expect("0:0;", "onDestroy wakes the loop, so that it reads its holders again");
  require(weaks == 1, "onDestroy keeps one weak reference to the service");

  // Android can call a callback of the service after its onDestroy. No
  // second onDestroy follows, so the callback holds no loop. Added and
  // Removed go to the live loop. Listening does not: no Stopped follows.
  on_removed(e, SERVICE);
  require(*held == 1, "onTileRemoved after onDestroy holds no loop");
  expect("55:0;", "onTileRemoved after onDestroy sends Removed");
  on_added(e, SERVICE);
  require(*held == 1, "onTileAdded after onDestroy holds no loop");
  expect("54:0;", "onTileAdded after onDestroy sends Added");
  on_listening(e, SERVICE);
  require(*held == 1 && globals == 0 && frames == 0 && seen[0] == 0, "onStartListening after onDestroy holds no loop and sends no event");

  // A second service of the same class holds the loop.
  on_removed(e, SECOND_SERVICE);
  require(*held == 5, "the onTileRemoved of a second service holds the loop");
  expect("55:0;", "the onTileRemoved of a second service sends Removed");

  // A loop that does not take the event: the reference goes at once.
  int kept = fds[1];
  fds[1] = -1;
  on_listening(e, SECOND_SERVICE);
  require(globals == 0 && frames == 0 && seen[0] == 0, "a Listening event that no loop takes leaves no reference");
  fds[1] = kept;

  // A service with no tile sends no event.
  has_tile = 0;
  on_listening(e, SECOND_SERVICE);
  require(globals == 0 && frames == 0 && seen[0] == 0, "a service with no tile sends no Listening");
  has_tile = 1;

  // The onDestroy of the second service drops the record of the first
  // one, which the collector took.
  collected = SERVICE;
  on_destroy(e, SECOND_SERVICE);
  require(*held == 1 && supers == 2 && weaks == 1, "the onDestroy of the second service keeps one weak reference, and deletes the one of the first service");
  expect("0:0;", "the onDestroy of the second service wakes the loop");
  on_added(e, SECOND_SERVICE);
  require(*held == 1, "onTileAdded after the onDestroy of the second service holds no loop");
  expect("54:0;", "onTileAdded after the onDestroy of the second service sends Added");

  // open needs no loop.
  live = 0;
  require(on_open(e, SERVICE) == 1 && globals == 0 && frames == 0, "open starts the app");
  called("setAction('dev.fern.tiletest.NEW');startPending;", "open with a PendingIntent");
  old_device = 1;
  require(on_open(e, SERVICE) == 1, "open below API level 34");
  called("setAction('dev.fern.tiletest.NEW');startIntent;", "open with an Intent");
  old_device = 0;
  launches = 0;
  require(on_open(e, SERVICE) == 0 && calls[0] == 0 && globals == 0 && frames == 0, "open of an app with no activity");
  live = 1;

  // With no loop, a click and a stop do nothing, and a callback of a
  // destroyed service starts no loop.
  live = 0;
  on_click(e);
  on_stopped(e);
  on_removed(e, SECOND_SERVICE);
  on_listening(e, SECOND_SERVICE);
  require(globals == 0 && seen[0] == 0 && loops == 0, "a callback with no loop leaves nothing");
  return 0;
}
`
	androidJNIMockCheck(t, src, "on_added,on_removed,on_listening,on_stopped,on_click,on_destroy,on_open,show_named,show_plain,drop", check)
}
