package e2e

import "testing"

// Two activities of one app on a fake device: the real start and the real
// loop of std/android, a fake JNI, and a libandroid.so with a looper of
// poll(2). The harness is the UI thread, and it calls the callbacks of
// each activity as Android does.
//
// The first activity starts the loop. The second activity takes the place
// in front: the loop gets WindowDestroyed for the window of the first one,
// lets its input queue go, and gets FRONT. The loop gets no event of the
// activity that is not in front. A Start of that activity brings it back,
// with its input queue. The Destroy of the activity in front, while
// another one lives, brings the other one back with the window that it
// has, and gives no Destroy event. Each activity that ends lets go its
// global references, and the static field of the callback classes keeps
// the context while one activity lives. The Destroy of the last activity
// is the one Destroy event, and the loop ends.
//
// Then a Quick Settings tile starts a loop with no activity. An activity
// takes it over, and its Destroy leaves the loop to the tile. The loop
// waits with no timeout, and the onDestroy of the tile service must wake
// it, so that it gives its last Destroy event and ends.
func TestAndroidActivities(t *testing.T) {
	const src = `import "std/android";
import "std/android/launch";
import "std/android/tile";
import "std/jni";

@import("libandroid.so", "probe_note")
function c_note(kind: i32, arg: usize, name: usize): ();

pub function ANativeActivity_onCreate(activity: usize, saved: usize, saved_size: usize): () {
  unsafe { launch.start(activity, app_main_entry()); }
}

@callback("app_main")
function app_main_entry(): usize;

pub function tile_added(e: usize, service: usize): () {
  unsafe { tile.added(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, app_main_entry()); }
}

pub function tile_destroyed(e: usize, service: usize): () {
  tile.destroyed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) });
}

struct App { ctx: android.App }

function note(ctx: android.App, kind: i32, arg: usize): () {
  let name = jni.cstr(android.activity_name(ctx));
  unsafe {
    c_note(kind, arg, name);
  }
  unsafe { jni.free_buffer(name); }
}

function app_main(raw: usize): usize {
  let ctx = unsafe { android.app_from_raw(raw) };
  note(ctx, 100, 0 as usize);
  let last = android.run(ctx, App { ctx: ctx }, (own s: App, e: android.Event): App => step(s, e), (s: App): i32 => -1);
  unsafe {
    c_note(101, 0 as usize, 0 as usize);
  }
  return 0 as usize;
}

function step(own s: App, e: android.Event): App {
  if let android.Posted(kind, _) = e {
    note(s.ctx, kind, 0 as usize);
  }
  if let android.WindowCreated(w) = e {
    note(s.ctx, 7, w.raw());
  }
  if let android.WindowDestroyed(w) = e {
    note(s.ctx, 10, w.raw());
  }
  if let android.Focus(on) = e {
    note(s.ctx, 6, if (on) { 1 as usize } else { 0 as usize });
  }
  if let android.Start = e {
    note(s.ctx, 1, 0 as usize);
  }
  if let android.Resume = e {
    note(s.ctx, 2, 0 as usize);
  }
  if let android.Pause = e {
    note(s.ctx, 3, 0 as usize);
  }
  if let android.Stop = e {
    note(s.ctx, 4, 0 as usize);
  }
  if let android.Destroy = e {
    note(s.ctx, 5, 0 as usize);
  }
  return s;
}
`
	const device = `#include <poll.h>
#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef int (*looper_cb)(int fd, int events, void *data);
struct source { int fd, ident; looper_cb cb; void *data; };
struct looper { struct source s[16]; int n; };
static __thread struct looper *mine;
static pthread_mutex_t note_lock = PTHREAD_MUTEX_INITIALIZER;
static char log_[4096];
static int attached[16], detached[16], finished;

void *ALooper_prepare(int opts) {
  if (!mine) mine = calloc(1, sizeof *mine);
  return mine;
}
void *ALooper_forThread(void) {
  return ALooper_prepare(0);
}
int ALooper_removeFd(void *l, int fd) {
  struct looper *lp = l;
  for (int k = 0; k < lp->n; k++) {
    if (lp->s[k].fd == fd) {
      lp->s[k] = lp->s[--lp->n];
      return 1;
    }
  }
  return 0;
}
int ALooper_addFd(void *l, int fd, int ident, int events, looper_cb cb, void *data) {
  struct looper *lp = l;
  ALooper_removeFd(l, fd);
  if (lp->n == 16) return -1;
  lp->s[lp->n++] = (struct source){fd, ident, cb, data};
  return 1;
}
int ALooper_pollOnce(int timeout, int *fd, int *events, void **data) {
  struct looper *lp = ALooper_prepare(0);
  struct pollfd p[16];
  for (int k = 0; k < lp->n; k++) p[k] = (struct pollfd){lp->s[k].fd, POLLIN, 0};
  if (poll(p, lp->n, timeout) <= 0) return -3;
  for (int k = 0; k < lp->n; k++) {
    if (!p[k].revents) continue;
    struct source s = lp->s[k];
    if (!s.cb) return s.ident;
    if (!s.cb(s.fd, 1, s.data)) ALooper_removeFd(lp, s.fd);
    return -2;
  }
  return -3;
}
void AInputQueue_attachLooper(uintptr_t queue, void *looper, int ident, void *cb, void *data) {
  attached[queue & 15]++;
}
void AInputQueue_detachLooper(uintptr_t queue) {
  detached[queue & 15]++;
}
void ANativeActivity_finish(void *activity) {
  finished++;
}
void probe_note(int32_t kind, uintptr_t arg, const char *name) {
  static const struct { int kind; const char *text; } kinds[] = {{1, "start"}, {2, "resume"}, {3, "pause"}, {4, "stop"}, {5, "destroy"}, {6, "focus"}, {7, "window+"}, {10, "window-"}, {54, "tile+"}, {59, "front"}, {100, "loop"}, {101, "end"}};
  const char *text = "other";
  for (unsigned k = 0; k < sizeof kinds / sizeof kinds[0]; k++) if (kinds[k].kind == kind) text = kinds[k].text;
  const char *dot = name ? strrchr(name, '.') : 0;
  const char *tail = dot ? dot + 1 : name;
  char line[128];
  if (!name) snprintf(line, sizeof line, "%s;", text);
  else if (kind == 6 || kind == 7 || kind == 10) snprintf(line, sizeof line, "%s(%s,%lx);", text, tail, (unsigned long)arg);
  else snprintf(line, sizeof line, "%s(%s);", text, tail);
  pthread_mutex_lock(&note_lock);
  if (strlen(log_) + strlen(line) < sizeof log_) strcat(log_, line);
  pthread_mutex_unlock(&note_lock);
}
void probe_log(char *out, int clear) {
  pthread_mutex_lock(&note_lock);
  strcpy(out, log_);
  if (clear) log_[0] = 0;
  pthread_mutex_unlock(&note_lock);
}
int probe_count(int what, uintptr_t queue) {
  return what == 0 ? attached[queue & 15] : what == 1 ? detached[queue & 15] : finished;
}
`
	const check = `#include <dlfcn.h>
#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#define T(n) static uintptr_t trap_##n(void) { fprintf(stderr, "activities: the JNI function %d is not in the mock\n", n); abort(); }
#define S(n) table[n] = (uintptr_t)trap_##n;
#define TEN(f, a) f(a##0) f(a##1) f(a##2) f(a##3) f(a##4) f(a##5) f(a##6) f(a##7) f(a##8) f(a##9)
#define ALL(f) f(0) f(1) f(2) f(3) f(4) f(5) f(6) f(7) f(8) f(9) TEN(f, 1) TEN(f, 2) TEN(f, 3) TEN(f, 4) TEN(f, 5) TEN(f, 6) TEN(f, 7) TEN(f, 8) TEN(f, 9) TEN(f, 10) TEN(f, 11) TEN(f, 12) TEN(f, 13) TEN(f, 14) TEN(f, 15) TEN(f, 16) TEN(f, 17) TEN(f, 18) TEN(f, 19) TEN(f, 20) TEN(f, 21) TEN(f, 22) TEN(f, 23)
ALL(T)

enum { NATIVE = 0xA1, SECOND = 0xA2, SECOND_AGAIN = 0xA3, NATIVE_CLASS = 0xC1, SECOND_CLASS = 0xC2, BACK = 0xB1, INSETS = 0xB2, APPLICATION = 0xAAA };
static pthread_mutex_t lock = PTHREAD_MUTEX_INITIALIZER;
static int frames, globals, next = 5000, nnames, nstrings, nprops;
static const char *names[256];
static int arities[256];
static struct { uintptr_t id; char text[96]; } strings[1024];
static struct { char key[64], value[64]; } props[8];
static uintptr_t statics[3];
static uintptr_t table[240], env, vm_table[8], vm;
static void (*probe_log)(char *, int);
static int (*probe_count)(int, uintptr_t);

static void require(int ok, const char *what) {
  if (ok) return;
  char seen[4096];
  probe_log(seen, 0);
  fprintf(stderr, "activities: %s (frames=%d globals=%d)\nlog: %s\n", what, frames, globals, seen);
  exit(1);
}
static uintptr_t fresh(void) {
  pthread_mutex_lock(&lock);
  uintptr_t id = next++;
  pthread_mutex_unlock(&lock);
  return id;
}
static const char *string_of(uintptr_t id) {
  const char *out = 0;
  pthread_mutex_lock(&lock);
  for (int k = 0; k < nstrings && k < 1024; k++) if (strings[k].id == id) out = strings[k].text;
  pthread_mutex_unlock(&lock);
  return out;
}
static uintptr_t text(const char *s) {
  pthread_mutex_lock(&lock);
  int at = nstrings++ % 1024;
  uintptr_t id = next++;
  strings[at].id = id;
  snprintf(strings[at].text, sizeof strings[at].text, "%s", s);
  pthread_mutex_unlock(&lock);
  return id;
}
static int arity(const char *sig) {
  int n = 0;
  for (const char *p = sig + 1; *p != ')'; p++) {
    while (*p == '[') p++;
    if (*p == 'L') while (*p != ';') p++;
    n++;
  }
  return n;
}
static uintptr_t member(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  int n = sig[0] == '(' ? arity(sig) : 0;
  uintptr_t id = 0;
  pthread_mutex_lock(&lock);
  for (int k = 0; k < nnames && !id; k++) if (!strcmp(names[k], name) && arities[k] == n) id = k + 1;
  if (!id) {
    arities[nnames] = n;
    names[nnames++] = strdup(name);
    id = nnames;
  }
  pthread_mutex_unlock(&lock);
  return id;
}
static int named(uintptr_t id, const char *name) { return !strcmp(names[id - 1], name); }
static uintptr_t find_class(uintptr_t e, const char *name) { return fresh(); }
static uintptr_t get_class(uintptr_t e, uintptr_t obj) {
  if (obj == NATIVE) return NATIVE_CLASS;
  if (obj == SECOND || obj == SECOND_AGAIN) return SECOND_CLASS;
  return fresh();
}
static uintptr_t new_object(uintptr_t e, uintptr_t cls, uintptr_t ctor, const uint64_t *args) { return fresh(); }
static int supers;
static uintptr_t nonvirtual(uintptr_t e, uintptr_t obj, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  require(named(id, "onDestroy"), "the onDestroy of TileService");
  supers++;
  return 0;
}
static int32_t static_int(uintptr_t e, uintptr_t cls, uintptr_t id) { return 36; }
static int32_t java_vm(uintptr_t e, uintptr_t *out) { *out = (uintptr_t)&vm; return 0; }
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (named(id, "getName")) return text(obj == NATIVE_CLASS ? "android.app.NativeActivity" : "dev.fern.two.Second");
  if (named(id, "getApplicationContext")) return APPLICATION;
  if (named(id, "loadClass")) {
    const char *name = string_of(args[0]);
    require(name != 0, "loadClass takes a string");
    if (!strcmp(name, "dev.fern.android.Back")) return BACK;
    if (!strcmp(name, "dev.fern.android.Insets")) return INSETS;
  }
  return fresh();
}
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  const char *key = string_of(args[0]);
  require(key != 0 && strlen(key) < 64, "a property has a key");
  int at = -1;
  for (int k = 0; k < nprops; k++) if (!strcmp(props[k].key, key)) at = k;
  if (named(id, "getProperty")) return text(at < 0 ? "" : props[at].value);
  if (named(id, "clearProperty")) {
    if (at >= 0) props[at] = props[--nprops];
    return 0;
  }
  require(named(id, "setProperty"), "a static method of System");
  const char *value = string_of(args[1]);
  require(value != 0 && strlen(value) < 64, "a property has a value");
  if (at < 0) {
    require(nprops < 8, "few properties");
    at = nprops++;
    strcpy(props[at].key, key);
  }
  strcpy(props[at].value, value);
  return 0;
}
static const char *property(const char *key) {
  for (int k = 0; k < nprops; k++) if (!strcmp(props[k].key, key)) return props[k].value;
  return 0;
}
static uintptr_t vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) { return 0; }
static uintptr_t *static_cell(uintptr_t cls) { return &statics[cls == BACK ? 1 : cls == INSETS ? 2 : 0]; }
static uintptr_t get_static_long(uintptr_t e, uintptr_t cls, uintptr_t id) { return *static_cell(cls); }
static void set_static_long(uintptr_t e, uintptr_t cls, uintptr_t id, uintptr_t value) { *static_cell(cls) = value; }
static uintptr_t new_global(uintptr_t e, uintptr_t ref) {
  pthread_mutex_lock(&lock);
  globals++;
  pthread_mutex_unlock(&lock);
  return ref;
}
static void delete_global(uintptr_t e, uintptr_t ref) {
  pthread_mutex_lock(&lock);
  int had = globals--;
  pthread_mutex_unlock(&lock);
  require(had > 0, "a global reference deleted twice");
}
// A weak global reference is its object with the bit WEAK.
enum { WEAK = 0x10000 };
static uintptr_t new_weak(uintptr_t e, uintptr_t ref) { return ref | WEAK; }
static void delete_weak(uintptr_t e, uintptr_t ref) {}
static uint8_t is_same(uintptr_t e, uintptr_t a, uintptr_t b) { return (a & ~(uintptr_t)WEAK) == (b & ~(uintptr_t)WEAK); }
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
static int32_t push(uintptr_t e, int32_t n) {
  pthread_mutex_lock(&lock);
  frames++;
  pthread_mutex_unlock(&lock);
  return 0;
}
static uintptr_t pop(uintptr_t e, uintptr_t keep) {
  pthread_mutex_lock(&lock);
  frames--;
  pthread_mutex_unlock(&lock);
  return keep;
}
static uintptr_t none(uintptr_t e) { return 0; }
static void release(uintptr_t e, uintptr_t ref) {}
static int32_t attach(uintptr_t v, uintptr_t *out, uintptr_t args) { *out = (uintptr_t)&env; return 0; }
static int32_t detach(uintptr_t v) { return 0; }

struct activity { uintptr_t *callbacks; uintptr_t *vm; uintptr_t *env; uintptr_t clazz; const char *in, *ex; int32_t sdk; void *instance; void *assets; const char *obb; uintptr_t cbs[16]; };
enum { START, RESUME, SAVE, PAUSE, STOP, DESTROY, FOCUS, WINDOW_CREATED, WINDOW_RESIZED, WINDOW_REDRAW, WINDOW_DESTROYED, INPUT_CREATED, INPUT_DESTROYED };
static void (*on_create)(struct activity *, uintptr_t, uintptr_t);
static void create(struct activity *a, uintptr_t clazz) {
  memset(a, 0, sizeof *a);
  a->callbacks = a->cbs;
  a->vm = &vm;
  a->env = &env;
  a->clazz = clazz;
  a->sdk = 36;
  on_create(a, 0, 0);
}
static void call(struct activity *a, int which) { ((void (*)(struct activity *))a->cbs[which])(a); }
static void call1(struct activity *a, int which, uintptr_t arg) { ((void (*)(struct activity *, uintptr_t))a->cbs[which])(a, arg); }
// The lines that the loop wrote since the last call. With "wait", it waits
// for the line that a thread writes with no call of the UI thread.
static void expect(const char *want, const char *wait, const char *what) {
  char seen[4096];
  for (int tries = 0; tries < 500; tries++) {
    probe_log(seen, 0);
    if (!wait || strstr(seen, wait)) break;
    usleep(10000);
  }
  if (strcmp(seen, want)) {
    fprintf(stderr, "activities: %s\nwant: %s\n", what, want);
    require(0, "the events of the loop");
  }
  probe_log(seen, 1);
}

int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  if (!lib) { fprintf(stderr, "%s\n", dlerror()); return 2; }
  on_create = dlsym(lib, "ANativeActivity_onCreate");
  void (*tile_added)(uintptr_t, uintptr_t) = dlsym(lib, "tile_added");
  void (*tile_destroyed)(uintptr_t, uintptr_t) = dlsym(lib, "tile_destroyed");
  probe_log = dlsym(lib, "probe_log");
  probe_count = dlsym(lib, "probe_count");
  if (!on_create || !tile_added || !tile_destroyed || !probe_log || !probe_count) { fprintf(stderr, "activities: the entries\n"); return 2; }
  ALL(S)
  table[6] = (uintptr_t)find_class;
  table[15] = (uintptr_t)none;
  table[17] = (uintptr_t)none;
  table[19] = (uintptr_t)push;
  table[20] = (uintptr_t)pop;
  table[21] = (uintptr_t)new_global;
  table[22] = (uintptr_t)delete_global;
  table[23] = (uintptr_t)release;
  table[24] = (uintptr_t)is_same;
  table[30] = (uintptr_t)new_object;
  table[31] = (uintptr_t)get_class;
  table[33] = (uintptr_t)member;
  table[36] = (uintptr_t)object;
  table[63] = (uintptr_t)vcall;
  table[93] = (uintptr_t)nonvirtual;
  table[113] = (uintptr_t)member;
  table[116] = (uintptr_t)static_object;
  table[144] = (uintptr_t)member;
  table[150] = (uintptr_t)static_int;
  table[151] = (uintptr_t)get_static_long;
  table[160] = (uintptr_t)set_static_long;
  table[163] = (uintptr_t)new_string;
  table[168] = (uintptr_t)utf_length;
  table[169] = (uintptr_t)utf_chars;
  table[170] = (uintptr_t)utf_release;
  table[219] = (uintptr_t)java_vm;
  table[226] = (uintptr_t)new_weak;
  table[227] = (uintptr_t)delete_weak;
  table[228] = (uintptr_t)none;
  env = (uintptr_t)table;
  vm_table[4] = (uintptr_t)attach;
  vm_table[5] = (uintptr_t)detach;
  vm = (uintptr_t)vm_table;
  enum { QA = 0x61, QB = 0x62, QC = 0x63, QD = 0x64, QF = 0x65, TILE_SERVICE = 0xD1, SECOND_TILE_SERVICE = 0xD2 };
  static struct activity a, b, c, d, f;

  // The first activity starts the loop.
  create(&a, NATIVE);
  expect("loop(NativeActivity);", "loop(", "the first activity starts the loop, with no FRONT event");
  void *ctx = a.instance;
  call(&a, START);
  call(&a, RESUME);
  call1(&a, INPUT_CREATED, QA);
  call1(&a, WINDOW_CREATED, 0x51);
  call1(&a, FOCUS, 1);
  expect("start(NativeActivity);resume(NativeActivity);window+(NativeActivity,51);focus(NativeActivity,1);", 0, "the events of the first activity");
  int one = globals;
  require(ctx != 0 && one >= 3 && frames == 0 && probe_count(0, QA) == 1, "the first activity holds its Application and its two callback classes");
  require(statics[1] == (uintptr_t)ctx && statics[2] == (uintptr_t)ctx, "the callback classes hold the context");

  // A second activity takes the place in front.
  call(&a, PAUSE);
  create(&b, SECOND);
  expect("pause(NativeActivity);window-(NativeActivity,51);front(Second);", 0, "the second activity takes the place in front");
  require(b.instance == ctx && a.instance == ctx && probe_count(1, QA) == 1 && globals == one + 2 && frames == 0, "one loop serves the two activities, and lets the input queue of the first one go");
  call(&b, START);
  call(&b, RESUME);
  call1(&b, INPUT_CREATED, QB);
  call1(&b, WINDOW_CREATED, 0x52);
  expect("start(Second);resume(Second);window+(Second,52);", 0, "the events of the second activity");
  call1(&a, FOCUS, 0);
  call1(&a, WINDOW_DESTROYED, 0x51);
  call(&a, STOP);
  expect("", 0, "the loop gets no event of the activity that is not in front");
  require(probe_count(0, QB) == 1 && probe_count(1, QA) == 1, "the input queue of the activity in front");

  // The first activity comes back, and the second activity ends later.
  call(&b, PAUSE);
  call(&a, START);
  call(&a, RESUME);
  call1(&a, WINDOW_CREATED, 0x53);
  expect("pause(Second);window-(Second,52);front(NativeActivity);start(NativeActivity);resume(NativeActivity);window+(NativeActivity,53);", 0, "a Start brings the first activity back in front");
  require(probe_count(0, QA) == 2 && probe_count(1, QB) == 1, "the loop takes the input queue of the first activity again");
  call(&b, STOP);
  call1(&b, WINDOW_DESTROYED, 0x52);
  call1(&b, INPUT_DESTROYED, QB);
  call(&b, DESTROY);
  expect("", 0, "the Destroy of an activity that is not in front gives no event");
  require(b.instance == 0 && globals == one && frames == 0 && probe_count(1, QB) == 1, "the second activity lets go its references");
  require(statics[1] == (uintptr_t)ctx && statics[2] == (uintptr_t)ctx, "the callback classes keep the context while one activity lives");

  // A new second activity ends while it is in front.
  create(&c, SECOND_AGAIN);
  call(&c, START);
  call(&c, RESUME);
  call1(&c, INPUT_CREATED, QC);
  call1(&c, WINDOW_CREATED, 0x54);
  expect("window-(NativeActivity,53);front(Second);start(Second);resume(Second);window+(Second,54);", 0, "a new activity takes the place in front again");
  require(probe_count(1, QA) == 2 && globals == one + 2, "the input queue of the first activity goes again");
  call(&c, PAUSE);
  call(&c, STOP);
  call1(&c, WINDOW_DESTROYED, 0x54);
  call1(&c, INPUT_DESTROYED, QC);
  call(&c, DESTROY);
  expect("pause(Second);stop(Second);window-(Second,54);front(NativeActivity);window+(NativeActivity,53);", 0, "the Destroy of the activity in front brings the other one back with its window, and gives no Destroy event");
  require(c.instance == 0 && a.instance == ctx && globals == one && frames == 0 && probe_count(0, QA) == 3 && probe_count(1, QC) == 1, "the activity that ended lets go its references");
  require(property("dev.fern.android.loop") != 0, "the loop is the live loop");

  // The last activity ends, and so does the loop.
  call(&a, PAUSE);
  call(&a, STOP);
  call1(&a, WINDOW_DESTROYED, 0x53);
  call1(&a, INPUT_DESTROYED, QA);
  call(&a, DESTROY);
  expect("pause(NativeActivity);stop(NativeActivity);window-(NativeActivity,53);destroy(NativeActivity);end;", "end;", "the Destroy of the last activity is the last event, and the loop ends");
  require(a.instance == 0 && globals == 0 && frames == 0 && probe_count(1, QA) == 3, "no global reference and no local frame is left");
  require(statics[1] == 0 && statics[2] == 0, "the callback classes let the context go");
  require(property("dev.fern.android.loop") == 0 && probe_count(2, 0) == 0, "no loop is live, and no activity was finished");

  // A tile service starts a loop with no activity, and an activity takes it
  // over. The Destroy of the activity leaves the loop to the tile.
  tile_added((uintptr_t)&env, TILE_SERVICE);
  expect("loop();tile+();", "tile+", "the tile starts a loop with no activity");
  create(&d, NATIVE);
  call(&d, START);
  call1(&d, INPUT_CREATED, QD);
  call1(&d, WINDOW_CREATED, 0x55);
  expect("front(NativeActivity);start(NativeActivity);window+(NativeActivity,55);", 0, "the activity takes over the loop of the tile");
  call(&d, STOP);
  call1(&d, WINDOW_DESTROYED, 0x55);
  call1(&d, INPUT_DESTROYED, QD);
  call(&d, DESTROY);
  expect("stop(NativeActivity);window-(NativeActivity,55);destroy(NativeActivity);", 0, "the tile keeps the loop after the Destroy of the activity");
  require(d.instance == 0 && property("dev.fern.android.loop") != 0, "the loop of the tile is still the live loop");

  // The onDestroy of the tile service lets the loop go, and the loop ends.
  tile_destroyed((uintptr_t)&env, TILE_SERVICE);
  expect("destroy();end;", "end;", "the loop ends after the onDestroy of the tile service that held it");
  require(supers == 1 && globals == 0 && frames == 0, "the tile calls the onDestroy of TileService, and no reference is left");
  require(property("dev.fern.android.loop") == 0, "no loop is live");

  // Android can call a callback of a tile service after its onDestroy. No
  // second onDestroy follows, so the callback starts no loop.
  tile_added((uintptr_t)&env, TILE_SERVICE);
  require(property("dev.fern.android.loop") == 0, "a callback of a destroyed tile service starts no loop");

  // A second tile service starts a loop, and an activity takes it over. A
  // callback after the onDestroy of the service sends its event, but it
  // does not hold the loop. So the Destroy of the activity ends the loop.
  tile_added((uintptr_t)&env, SECOND_TILE_SERVICE);
  expect("loop();tile+();", "tile+", "a second tile service starts a loop");
  create(&f, NATIVE);
  call(&f, START);
  call1(&f, INPUT_CREATED, QF);
  call1(&f, WINDOW_CREATED, 0x56);
  expect("front(NativeActivity);start(NativeActivity);window+(NativeActivity,56);", 0, "the activity takes over the loop of the second tile service");
  tile_destroyed((uintptr_t)&env, SECOND_TILE_SERVICE);
  tile_added((uintptr_t)&env, SECOND_TILE_SERVICE);
  expect("tile+(NativeActivity);", "tile+", "a callback after the onDestroy of the service sends its event to the live loop");
  call(&f, STOP);
  call1(&f, WINDOW_DESTROYED, 0x56);
  call1(&f, INPUT_DESTROYED, QF);
  call(&f, DESTROY);
  expect("stop(NativeActivity);window-(NativeActivity,56);destroy(NativeActivity);end;", "end;", "a callback after the onDestroy of the tile service does not hold the loop, which ends with its activity");
  require(supers == 2 && globals == 0 && frames == 0 && f.instance == 0, "no reference is left after the second tile service");
  require(property("dev.fern.android.loop") == 0, "no loop is live after the second tile service");
  return 0;
}
`
	androidMockCheck(t, src, "ANativeActivity_onCreate,tile_added,tile_destroyed", check, device)
}
