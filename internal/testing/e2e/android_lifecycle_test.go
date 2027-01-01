package e2e

import "testing"

// The events of the life of the process on a fake device: the real start
// and the real loop of std/android, a fake JNI, and a libandroid.so with a
// looper of poll(2). The harness is the UI thread. It calls the callbacks
// of each activity and the methods of the Memory object as Android does.
//
// The start of the first loop registers one Memory object on the
// Application, and a later start registers no second one. The loop gets
// CONFIGURATION from onConfigurationChanged of the activity in front, and
// not from an activity that is not in front. While the loop has an
// activity, the change that the Application gets gives no second event.
// While the loop runs with no activity, that change gives the event. The
// loop gets MEMORY with the level of onTrimMemory, and with TRIM_COMPLETE
// for onLowMemory. With no loop, each method does nothing. The loop also
// gives a message with a negative kind, as std/android/ime sends.
func TestAndroidLifecycleEvents(t *testing.T) {
	const src = `import "std/android";
import "std/android/launch";
import "std/jni";
import "std/option";

@import("libandroid.so", "probe_note")
function c_note(kind: i32, arg: usize, name: usize): ();

pub function ANativeActivity_onCreate(activity: usize, saved: usize, saved_size: usize): () {
  unsafe { launch.start(activity, app_main_entry()); }
}

@callback("app_main")
function app_main_entry(): usize;

struct App { ctx: android.App }

@jni("dev.fern.probe.Teller", "void tell(int, long)")
pub function probe_tell(env: jni.Env, thiz: jni.Object, kind: i32, arg: i64): () {
  let sent = android.tell(env, kind, arg as usize);
}

function note(ctx: android.App, kind: i32, arg: usize): () {
  let name = jni.cstr(android.activity_name(ctx));
  unsafe {
    c_note(kind, arg, name);
  }
  unsafe { jni.free_buffer(name); }
}

function app_main(raw: usize): usize {
  let ctx = unsafe { android.app_from_raw(raw) };
  let vm = jni.java_vm(android.env(ctx));
  note(ctx, 100, 0 as usize);
  let last = android.run(ctx, App { ctx: ctx }, (own s: App, e: android.Event): App => step(s, e), (s: App): i32 => -1);
  // The argument tells whether the thread is attached to the JVM after the loop.
  let attached = if (jni.thread_env(vm).is_some()) { 1 as usize } else { 0 as usize };
  unsafe {
    c_note(101, attached, 0 as usize);
  }
  return 0 as usize;
}

function step(own s: App, e: android.Event): App {
  if let android.Posted(kind, arg) = e {
    if (kind == android.FRONT) {
      note(s.ctx, kind, arg);
    } else {
      unsafe {
        c_note(kind, arg, 0 as usize);
      }
    }
    if (kind == android.MEMORY && arg == android.TRIM_MODERATE as usize) {
      android.keep_alive(s.ctx, false);
    }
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
    android.keep_alive(s.ctx, true);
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
    unsafe {
      c_note(5, 0 as usize, 0 as usize);
    }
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
  static const struct { int kind; const char *text; } kinds[] = {{1, "start"}, {2, "resume"}, {3, "pause"}, {4, "stop"}, {5, "destroy"}, {6, "focus"}, {7, "window+"}, {10, "window-"}, {59, "front"}, {61, "config"}, {62, "memory"}, {-2, "negative"}, {100, "loop"}, {101, "end"}};
  const char *text = "other";
  for (unsigned k = 0; k < sizeof kinds / sizeof kinds[0]; k++) if (kinds[k].kind == kind) text = kinds[k].text;
  const char *dot = name ? strrchr(name, '.') : 0;
  const char *tail = dot ? dot + 1 : name;
  char line[128];
  if (!name && (kind == 61 || kind == 62 || kind == 101)) snprintf(line, sizeof line, "%s(%lu);", text, (unsigned long)arg);
  else if (!name) snprintf(line, sizeof line, "%s;", text);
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

#define T(n) static uintptr_t trap_##n(void) { fprintf(stderr, "lifecycle: the JNI function %d is not in the mock\n", n); abort(); }
#define S(n) table[n] = (uintptr_t)trap_##n;
#define TEN(f, a) f(a##0) f(a##1) f(a##2) f(a##3) f(a##4) f(a##5) f(a##6) f(a##7) f(a##8) f(a##9)
#define ALL(f) f(0) f(1) f(2) f(3) f(4) f(5) f(6) f(7) f(8) f(9) TEN(f, 1) TEN(f, 2) TEN(f, 3) TEN(f, 4) TEN(f, 5) TEN(f, 6) TEN(f, 7) TEN(f, 8) TEN(f, 9) TEN(f, 10) TEN(f, 11) TEN(f, 12) TEN(f, 13) TEN(f, 14) TEN(f, 15) TEN(f, 16) TEN(f, 17) TEN(f, 18) TEN(f, 19) TEN(f, 20) TEN(f, 21) TEN(f, 22) TEN(f, 23)
ALL(T)

enum { NATIVE = 0xA1, SECOND = 0xA2, SECOND_AGAIN = 0xA3, NATIVE_CLASS = 0xC1, SECOND_CLASS = 0xC2, BACK = 0xB1, INSETS = 0xB2, MEMORY = 0xB3, MEMORY_OBJECT = 0xD3, APPLICATION = 0xAAA };
static pthread_mutex_t lock = PTHREAD_MUTEX_INITIALIZER;
static int frames, globals, next = 5000, nnames, nstrings, nprops, registered;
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
  fprintf(stderr, "lifecycle: %s (frames=%d globals=%d)\nlog: %s\n", what, frames, globals, seen);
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
static uintptr_t new_object(uintptr_t e, uintptr_t cls, uintptr_t ctor, const uint64_t *args) { return cls == MEMORY ? MEMORY_OBJECT : fresh(); }
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (named(id, "getName")) return text(obj == NATIVE_CLASS ? "android.app.NativeActivity" : "dev.fern.two.Second");
  if (named(id, "getApplicationContext")) return APPLICATION;
  if (named(id, "loadClass")) {
    const char *name = string_of(args[0]);
    require(name != 0, "loadClass takes a string");
    if (!strcmp(name, "dev.fern.android.Back")) return BACK;
    if (!strcmp(name, "dev.fern.android.Insets")) return INSETS;
    if (!strcmp(name, "dev.fern.android.Memory")) return MEMORY;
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
static uintptr_t vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (named(id, "registerComponentCallbacks")) {
    require(obj == APPLICATION && (uint32_t)args[0] == MEMORY_OBJECT, "the Application gets the Memory object");
    registered++;
  }
  return 0;
}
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
static __thread int attached_here;
static int32_t attach(uintptr_t v, uintptr_t *out, uintptr_t args) { attached_here = 1; *out = (uintptr_t)&env; return 0; }
static int32_t detach(uintptr_t v) { attached_here = 0; return 0; }
static int32_t get_env(uintptr_t v, uintptr_t *out, int32_t version) { *out = attached_here ? (uintptr_t)&env : 0; return attached_here ? 0 : -2; }
static int32_t get_vm(uintptr_t e, uintptr_t *out) { *out = (uintptr_t)&vm; return 0; }

struct activity { uintptr_t *callbacks; uintptr_t *vm; uintptr_t *env; uintptr_t clazz; const char *in, *ex; int32_t sdk; void *instance; void *assets; const char *obb; uintptr_t cbs[16]; };
enum { START, RESUME, SAVE, PAUSE, STOP, DESTROY, FOCUS, WINDOW_CREATED, WINDOW_RESIZED, WINDOW_REDRAW, WINDOW_DESTROYED, INPUT_CREATED, INPUT_DESTROYED, CONTENT_RECT, CONFIGURATION, LOW_MEMORY };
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
    fprintf(stderr, "lifecycle: %s\nwant: %s\n", what, want);
    require(0, "the events of the loop");
  }
  probe_log(seen, 1);
}

int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  if (!lib) { fprintf(stderr, "%s\n", dlerror()); return 2; }
  on_create = dlsym(lib, "ANativeActivity_onCreate");
  probe_log = dlsym(lib, "probe_log");
  probe_count = dlsym(lib, "probe_count");
  void (*on_trim)(uintptr_t *, uintptr_t, int32_t) = dlsym(lib, "Java_dev_fern_android_Memory_onTrimMemory");
  void (*on_low)(uintptr_t *, uintptr_t) = dlsym(lib, "Java_dev_fern_android_Memory_onLowMemory");
  void (*on_config)(uintptr_t *, uintptr_t, uintptr_t) = dlsym(lib, "Java_dev_fern_android_Memory_onConfigurationChanged");
  void (*tell)(uintptr_t *, uintptr_t, int32_t, int64_t) = dlsym(lib, "Java_dev_fern_probe_Teller_tell");
  if (!on_create || !probe_log || !probe_count || !on_trim || !on_low || !on_config) { fprintf(stderr, "lifecycle: the entries\n"); return 2; }
  ALL(S)
  table[6] = (uintptr_t)find_class;
  table[15] = (uintptr_t)none;
  table[17] = (uintptr_t)none;
  table[19] = (uintptr_t)push;
  table[20] = (uintptr_t)pop;
  table[21] = (uintptr_t)new_global;
  table[22] = (uintptr_t)delete_global;
  table[23] = (uintptr_t)release;
  table[30] = (uintptr_t)new_object;
  table[31] = (uintptr_t)get_class;
  table[33] = (uintptr_t)member;
  table[36] = (uintptr_t)object;
  table[63] = (uintptr_t)vcall;
  table[113] = (uintptr_t)member;
  table[116] = (uintptr_t)static_object;
  table[144] = (uintptr_t)member;
  table[151] = (uintptr_t)get_static_long;
  table[160] = (uintptr_t)set_static_long;
  table[163] = (uintptr_t)new_string;
  table[168] = (uintptr_t)utf_length;
  table[169] = (uintptr_t)utf_chars;
  table[170] = (uintptr_t)utf_release;
  table[228] = (uintptr_t)none;
  env = (uintptr_t)table;
  vm_table[4] = (uintptr_t)attach;
  vm_table[5] = (uintptr_t)detach;
  vm_table[6] = (uintptr_t)get_env;
  table[219] = (uintptr_t)get_vm;
  vm = (uintptr_t)vm_table;
  static struct activity a, b, c;

  // With no loop, the methods of the Memory object do nothing.
  on_trim(&env, MEMORY_OBJECT, 10);
  on_low(&env, MEMORY_OBJECT);
  on_config(&env, MEMORY_OBJECT, 0);
  require(nprops == 0 && globals == 0 && frames == 0, "a method with no loop keeps nothing");

  // The first activity starts the loop, and the Application gets the
  // Memory object.
  create(&a, NATIVE);
  expect("loop(NativeActivity);", "loop(", "the first activity starts the loop");
  void *ctx = a.instance;
  int one = globals;
  const char *hooked = property("dev.fern.android.memory");
  require(registered == 1 && hooked != 0 && !strcmp(hooked, "1") && frames == 0, "the start registers one Memory object, and the process keeps a note of it");
  require(a.cbs[CONFIGURATION] != 0 && a.cbs[LOW_MEMORY] == 0, "the activity has onConfigurationChanged, and the Memory object gives the low memory");
  call(&a, START);
  call(&a, RESUME);
  expect("start(NativeActivity);resume(NativeActivity);", 0, "the events of the first activity");

  // The activity in front gives its change of configuration. The change
  // that the Application gets gives no second event.
  call(&a, CONFIGURATION);
  expect("config(0);", 0, "the activity in front gives CONFIGURATION");
  on_config(&env, MEMORY_OBJECT, 0);
  expect("", 0, "the Application gives no CONFIGURATION while the loop has an activity");
  tell(&env, 0, -2, 0);
  expect("negative;", 0, "the loop gives a message with a negative kind");

  // The levels of onTrimMemory, and onLowMemory.
  on_trim(&env, MEMORY_OBJECT, 20);
  on_trim(&env, MEMORY_OBJECT, 10);
  on_low(&env, MEMORY_OBJECT);
  expect("memory(20);memory(10);memory(80);", 0, "the loop gets MEMORY with each level, and TRIM_COMPLETE for onLowMemory");

  // A second activity registers no second Memory object. Only the activity
  // in front gives its change of configuration.
  create(&b, SECOND);
  expect("front(Second);", 0, "the second activity takes the place in front");
  require(registered == 1 && b.instance == ctx, "one Memory object serves the process");
  call(&a, CONFIGURATION);
  expect("", 0, "an activity that is not in front gives no CONFIGURATION");
  call(&b, CONFIGURATION);
  on_trim(&env, MEMORY_OBJECT, 40);
  expect("config(0);memory(40);", 0, "the second activity gives CONFIGURATION, and the loop gets MEMORY");
  call(&b, DESTROY);
  expect("front(NativeActivity);", 0, "the first activity comes back in front");
  require(globals == one && frames == 0, "the second activity lets go its references");

  // The app keeps the loop alive, so it runs on with no activity. Then the
  // Application gives the change of configuration.
  call(&a, PAUSE);
  call(&a, STOP);
  call(&a, DESTROY);
  expect("pause(NativeActivity);stop(NativeActivity);destroy;", 0, "the loop runs on after the Destroy of its last activity");
  require(a.instance == 0 && property("dev.fern.android.loop") != 0, "the loop with no activity is the live loop");
  on_config(&env, MEMORY_OBJECT, 0);
  on_trim(&env, MEMORY_OBJECT, 5);
  expect("config(0);memory(5);", 0, "the Application gives CONFIGURATION to a loop with no activity");

  // At TRIM_MODERATE the app lets the loop go, and the loop ends.
  on_trim(&env, MEMORY_OBJECT, 60);
  expect("memory(60);destroy;end(1);", "end(", "the loop ends after its last MEMORY event, with its thread attached to the JVM");
  for (int tries = 0; tries < 500 && property("dev.fern.android.loop"); tries++) usleep(10000);
  require(property("dev.fern.android.loop") == 0 && globals == 0 && frames == 0, "no loop is live, and no global reference is left");
  on_trim(&env, MEMORY_OBJECT, 80);
  on_low(&env, MEMORY_OBJECT);
  on_config(&env, MEMORY_OBJECT, 0);
  expect("", 0, "the Memory object gives nothing after the end of the loop");

  // A new loop of the same process registers no second Memory object.
  create(&c, NATIVE);
  expect("loop(NativeActivity);", "loop(", "a new activity starts a new loop");
  require(registered == 1, "the Memory object of the process stays");
  on_trim(&env, MEMORY_OBJECT, 15);
  expect("memory(15);", 0, "the new loop gets MEMORY from the same object");
  call(&c, DESTROY);
  expect("destroy;end(1);", "end(", "the new loop ends at its Destroy, with its thread attached to the JVM");
  require(c.instance == 0 && globals == 0 && frames == 0 && probe_count(2, 0) == 0, "no global reference is left, and no activity was finished");
  return 0;
}
`
	androidMockCheck(t, src, "ANativeActivity_onCreate", check, device)
}
