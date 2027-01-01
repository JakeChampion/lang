package e2e

import (
	"testing"
)

// The loop thread publishes a tree of two items. The UI thread adds the view
// that holds the tree, with its delegate and provider, and the provider gives
// a node for the view and for each item. An accessibility focus, a click and
// a hover pointer make the events that the service needs, and a click comes
// to the loop thread as a message. The same tree again sends no request.
// Each call releases each local reference that it makes.
func TestAndroidAccessTree(t *testing.T) {
	src := androidSource(t)
	src += `
pub function access_ctx(activity: usize): usize { return new_context(activity); }
pub function message_fd(raw: usize): i32 { let ctx = unsafe { app_from_raw(raw) }; unsafe { return Context.c_load_message_read(ctx.raw()); } }
pub function reply_fd(raw: usize): i32 { let ctx = unsafe { app_from_raw(raw) }; unsafe { return Context.c_load_reply_write(ctx.raw()); } }
pub function ui_fd(raw: usize): i32 { let ctx = unsafe { app_from_raw(raw) }; unsafe { return Context.c_load_ui_read(ctx.raw()); } }
pub function publish(raw: usize): () {
  let ctx = unsafe { app_from_raw(raw) };
  publish_tree(ctx.raw(), [AccessItem { id: 0, x: 0, y: 0, w: 100, h: 50, text: "Clock", actions: 0 }, AccessItem { id: 1, x: 0, y: 100, w: 200, h: 80, text: "Maps", actions: ACCESS_CLICK }]);
}
pub function hover_at(raw: usize, x: i32, y: i32): () { let ctx = unsafe { app_from_raw(raw) }; hover(ctx.raw(), 9, x, y); }
pub function pump(raw: usize): i32 { let ctx = unsafe { app_from_raw(raw) }; unsafe { return on_ui_request(Context.c_load_ui_read(ctx.raw()), 1, ctx.raw()); } }
pub function provider(env: usize, thiz: usize): usize { return access_provider(unsafe { jni.env_from_raw(env) }, unsafe { jni.object_from_raw(thiz) }); }
pub function node(env: usize, thiz: usize, id: i32): usize { return access_node(unsafe { jni.env_from_raw(env) }, unsafe { jni.object_from_raw(thiz) }, id); }
pub function act(env: usize, thiz: usize, id: i32, action: i32, args: usize): i32 {
  if (access_action(unsafe { jni.env_from_raw(env) }, unsafe { jni.object_from_raw(thiz) }, id, action, args)) {
    return 1;
  }
  return 0;
}
`
	const check = accessMock + `int main(int argc, char **argv) {
  alarm(20);
  void *lib = dlopen(argv[1], RTLD_NOW);
  if (!lib) { fprintf(stderr, "%s\n", dlerror()); return 2; }
  uintptr_t (*access_ctx)(uintptr_t) = dlsym(lib, "access_ctx");
  int (*message_fd)(uintptr_t) = dlsym(lib, "message_fd");
  int (*reply_fd)(uintptr_t) = dlsym(lib, "reply_fd");
  int (*ui_fd)(uintptr_t) = dlsym(lib, "ui_fd");
  void (*publish)(uintptr_t) = dlsym(lib, "publish");
  void (*hover_at)(uintptr_t, int, int) = dlsym(lib, "hover_at");
  int (*pump)(uintptr_t) = dlsym(lib, "pump");
  uintptr_t (*provider)(uintptr_t, uintptr_t) = dlsym(lib, "provider");
  uintptr_t (*node)(uintptr_t, uintptr_t, int) = dlsym(lib, "node");
  int (*act)(uintptr_t, uintptr_t, int, int, uintptr_t) = dlsym(lib, "act");
  require(access_ctx && message_fd && reply_fd && ui_fd && publish && hover_at && pump && provider && node && act, "the entries");
  uintptr_t table[240] = {0}, activity[10] = {0};
  fill(table);
  uintptr_t functions = (uintptr_t)table;
  uintptr_t env = (uintptr_t)&functions;
  activity[2] = env;
  activity[3] = 100;
  uintptr_t ctx = access_ctx((uintptr_t)activity);
  activity[7] = ctx;

  hover_at(ctx, 5, 5);
  require(!ready(ui_fd(ctx)), "a hover pointer before a tree sends no request");
  publish(ctx);
  require(log_[0] == 0, "a tree waits for the UI thread");
  require(pump(ctx) == 1 && locals == 0 && globals == 4 && pushes == 2 && pops == 2, "the first tree adds the view");
  require(has("class android/view/View;new(100);") && has("new(-1,-1);") && has("setImportantForAccessibility(1);") && has("addContentView(") && has("loadClass('dev.fern.android.AccessDelegate');") && has("loadClass('dev.fern.android.AccessTree');") && has("setAccessibilityDelegate(") && has("sendAccessibilityEvent(2048);"), "the view, its delegate and the content change");
  require(ctx_field == ctx, "the classes hold the context");
  publish(ctx);
  require(!ready(ui_fd(ctx)), "the same tree sends no request");

  log_[0] = 0;
  uintptr_t p = provider(env, 3001);
  require(p != 0 && locals == 1, "the delegate gives the provider as a local reference");
  release(env, p);
  host_action_result = 0x100;
  require(act(env, p, -1, 42, 0) == 0 && has("performAccessibilityAction(42,0);"), "host rejects an action with no bundle");
  host_action_result = 0x101;
  require(act(env, p, -1, 43, 123) == 1 && has("performAccessibilityAction(43,123);"), "host accepts an action with its bundle");
  require(locals == 0 && globals == 4 && pushes == pops, "host actions release temporary references");
  fail_obtain = 1;
  log_[0] = 0;
  require(node(env, p, -1) == 0 && node(env, p, 1) == 0 && !has("onInitializeAccessibilityNodeInfo(") && !has("setParent("), "a failed obtain returns no node");
  require(locals == 0 && globals == 4 && pushes == pops, "a failed obtain releases its frame and class references");
  fail_obtain = 0;
  uintptr_t host = node(env, p, -1);
  require(host != 0 && has("onInitializeAccessibilityNodeInfo(") && has("addChild(") && strstr(strstr(log_, "addChild("), "addChild(") && locals == 1, "the node of the view lists the items");
  require(has(",0);") && has(",1);"), "the node of the view has a child for each id");
  release(env, host);

  log_[0] = 0;
  uintptr_t maps = node(env, p, 1);
  require(maps != 0 && locals == 1, "the node of an item");
  release(env, maps);
  require(has("setText('Maps');") && has("setClassName('android.widget.Button');") && has("setPackageName('dev.fern.paper');") && has("new(0,100,200,180);") && has("offset(10,20);") && has("addAction(16);setClickable(1);") && has("addAction(64);") && !has("setAccessibilityFocused"), "the node of a button");
  log_[0] = 0;
  uintptr_t clock = node(env, p, 0);
  release(env, clock);
  require(has("setClassName('android.widget.TextView');") && !has("addAction(16)"), "the node of text");
  require(node(env, p, 7) == 0 && locals == 0, "no node for an id that is not in the tree");

  log_[0] = 0;
  require(act(env, p, 1, 64, 0) == 1 && act(env, p, 1, 64, 0) == 0 && locals == 0, "the accessibility focus moves once");
  require(has("obtain(32768);") && has("setSource(") && has("requestSendAccessibilityEvent("), "the focus sends its event");
  log_[0] = 0;
  maps = node(env, p, 1);
  release(env, maps);
  require(has("setAccessibilityFocused(1);addAction(128);"), "the focused node can lose the focus");

  char one = 1;
  require(write(reply_fd(ctx), &one, 1) == 1, "a reply");
  require(act(env, p, 1, 16, 0) == 1 && locals == 0, "a click on a button");
  uint64_t msg[2];
  require(read(message_fd(ctx), msg, 16) == 16 && (int32_t)msg[0] == 27 && msg[1] == (1 << 8 | 16), "an Access message with the id and the action");
  require(act(env, p, 0, 16, 0) == 0 && act(env, p, 1, 32, 0) == 0 && !ready(message_fd(ctx)), "an item takes only its actions");

  log_[0] = 0;
  hover_at(ctx, 50, 150);
  require(pump(ctx) == 1 && locals == 0 && has("obtain(128);") && has("'Maps'"), "a hover pointer enters the item under it");
  log_[0] = 0;
  hover_at(ctx, 60, 160);
  require(pump(ctx) == 1 && log_[0] == 0, "a move in the same item sends no event");
  hover_at(ctx, 50, 20);
  require(pump(ctx) == 1 && has("obtain(256);") && has("obtain(128);") && has("'Clock'") && locals == 0, "a move to another item exits one and enters the other");
  log_[0] = 0;
  int previous_frames = pushes;
  fail_constructor = 1;
  uintptr_t second = access_ctx((uintptr_t)activity);
  publish(second);
  require(pump(second) == 1 && has("new(100);") && !has("addContentView("), "a null host is not installed");
  require(locals == 0 && globals == 4 && pushes == previous_frames + 1 && pops == pushes, "a failed constructor releases the frame and class");
  return 0;
}
`
	androidJNIMockCheck(t, src, "access_ctx,message_fd,reply_fd,ui_fd,publish,hover_at,pump,provider,node,act", check)
}

// A fake JNI that writes each call to log_, and counts the references.
const accessMock = `#include <poll.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <dlfcn.h>

static int locals, globals, next = 1000, nnames, nstrings;
static char log_[16384];
static uintptr_t ctx_field;
static char names[1024][64];
static struct { uintptr_t id; char text[64]; } strings[256];
static void require(int ok, const char *what) { if (!ok) { fprintf(stderr, "access: %s (locals=%d globals=%d)\nlog: %s\n", what, locals, globals, log_); exit(1); } }
static uintptr_t fresh(void) { locals++; return next++; }
static const char *string_of(uintptr_t id) {
  for (int k = 0; k < nstrings; k++) if (strings[k].id == id) return strings[k].text;
  return 0;
}
static void note_call(const char *name, const uint64_t *args, int n) {
  char line[256];
  int at = snprintf(line, sizeof line, "%s(", name);
  for (int k = 0; k < n; k++) {
    const char *s = string_of(args[k]);
    if (s) at += snprintf(line + at, sizeof line - at, "%s'%s'", k ? "," : "", s);
    else at += snprintf(line + at, sizeof line - at, "%s%ld", k ? "," : "", (long)(int32_t)args[k]);
  }
  snprintf(line + at, sizeof line - at, ");");
  require(strlen(log_) + strlen(line) < sizeof log_, "the log is full");
  strcat(log_, line);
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
static int arities[1024];
static uintptr_t method(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  require(nnames < 1024, "too many method ids");
  arities[nnames] = arity(sig);
  require(strlen(name) < sizeof names[0], "method name too long");
  strcpy(names[nnames++], name);
  return nnames;
}
static uintptr_t find_class(uintptr_t e, const char *name) { char line[160]; snprintf(line, sizeof line, "class %s;", name); strcat(log_, line); return fresh(); }
static uintptr_t get_class(uintptr_t e, uintptr_t obj) { return fresh(); }
static int fail_constructor, fail_obtain;
static uintptr_t new_object(uintptr_t e, uintptr_t cls, uintptr_t ctor, const uint64_t *args) { note_call("new", args, arities[ctor - 1]); return fail_constructor ? 0 : fresh(); }
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  const char *n = names[id - 1];
  note_call(n, args, arities[id - 1]);
  if (!strcmp(n, "loadClass")) {
    const char *s = string_of(args[0]);
    locals++;
    return !strcmp(s, "dev.fern.android.AccessDelegate") ? 3001 : 3002;
  }
  if (!strcmp(n, "getPackageName")) {
    uintptr_t s = fresh();
    strings[nstrings].id = s;
    strcpy(strings[nstrings++].text, "dev.fern.paper");
    return s;
  }
  return fresh();
}
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) { note_call(names[id - 1], args, arities[id - 1]); return fail_obtain ? 0 : fresh(); }
static uintptr_t vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) { note_call(names[id - 1], args, arities[id - 1]); return 0; }
static uintptr_t host_action_result;
static uintptr_t bcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) { note_call(names[id - 1], args, arities[id - 1]); return strcmp(names[id - 1], "performAccessibilityAction") == 0 ? host_action_result : 1; }
static uintptr_t new_global(uintptr_t e, uintptr_t ref) { globals++; return ref + 100000; }
static void delete_global(uintptr_t e, uintptr_t ref) { globals--; }
static uintptr_t new_local(uintptr_t e, uintptr_t ref) { locals++; return ref; }
static uintptr_t field_id(uintptr_t e, uintptr_t cls, const char *name, const char *sig) { require(!strcmp(name, "fern"), "the static field fern"); return 77; }
static uintptr_t get_long(uintptr_t e, uintptr_t cls, uintptr_t id) { return ctx_field; }
static void set_long(uintptr_t e, uintptr_t cls, uintptr_t id, int64_t v) { ctx_field = (uintptr_t)v; }
static uintptr_t new_string(uintptr_t e, const uint16_t *units, uintptr_t n) {
  uintptr_t s = fresh();
  require(n < 64 && nstrings < 256, "a short string");
  strings[nstrings].id = s;
  for (uintptr_t i = 0; i < n; i++) strings[nstrings].text[i] = (char)units[i];
  strings[nstrings++].text[n] = 0;
  return s;
}
static int utf_length(uintptr_t e, uintptr_t s) { return strlen(string_of(s)); }
static const char *utf_chars(uintptr_t e, uintptr_t s, uintptr_t copied) { return string_of(s); }
static void release_chars(uintptr_t e, uintptr_t s, const char *chars) {}
static uintptr_t new_int_array(uintptr_t e, uintptr_t n) { return fresh(); }
static void int_region(uintptr_t e, uintptr_t array, uintptr_t start, uintptr_t n, int32_t *buf) { buf[0] = 10; buf[1] = 20; }
static uintptr_t none(uintptr_t e) { return 0; }
static void release(uintptr_t e, uintptr_t ref) { if (ref) locals--; }
static int frame_base, pushes, pops;
static int push_frame(uintptr_t e, int capacity) { require(pushes == pops && capacity > 0, "new host local frame"); frame_base = locals; pushes++; return 0; }
static uintptr_t pop_frame(uintptr_t e, uintptr_t result) { require(pushes == pops + 1, "close accessibility local frame"); locals = frame_base + (result != 0); pops++; return result; }
static int ready(int fd) { struct pollfd p = { fd, POLLIN, 0 }; return poll(&p, 1, 0) == 1; }
static int has(const char *part) { return strstr(log_, part) != 0; }
static void fill(uintptr_t *table) {
  table[6] = (uintptr_t)find_class;
  table[15] = (uintptr_t)none;
  table[17] = (uintptr_t)none;
  table[19] = (uintptr_t)push_frame;
  table[20] = (uintptr_t)pop_frame;
  table[21] = (uintptr_t)new_global;
  table[22] = (uintptr_t)delete_global;
  table[23] = (uintptr_t)release;
  table[25] = (uintptr_t)new_local;
  table[30] = (uintptr_t)new_object;
  table[31] = (uintptr_t)get_class;
  table[33] = (uintptr_t)method;
  table[36] = (uintptr_t)object;
  table[39] = (uintptr_t)bcall;
  table[63] = (uintptr_t)vcall;
  table[113] = (uintptr_t)method;
  table[116] = (uintptr_t)static_object;
  table[144] = (uintptr_t)field_id;
  table[151] = (uintptr_t)get_long;
  table[160] = (uintptr_t)set_long;
  table[163] = (uintptr_t)new_string;
  table[168] = (uintptr_t)utf_length;
  table[169] = (uintptr_t)utf_chars;
  table[170] = (uintptr_t)release_chars;
  table[179] = (uintptr_t)new_int_array;
  table[203] = (uintptr_t)int_region;
}
`

// An input method publishes its keys. The items go through the Handler to
// the main thread, which makes the object that gives the nodes. A key of the
// tree has the mark of a text entry key, a place in the view and a place on
// the screen. A click comes to the loop as Acted, and a finger that explores
// the keys enters the key under it. A new view and the end of the service
// let the tree go.
func TestAndroidImeAccess(t *testing.T) {
	const src = `import "std/android";
import "std/android/ime";
import "std/android/ime/access";
import "std/jni";
const KEYS: string = "dev.fern.imetest.Keys";
pub function make(e: usize, service: usize): usize {
  return unsafe { ime.input_view(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, "dev.fern.imetest.Board", 240, 0 as usize) };
}
pub function on_destroy(e: usize, service: usize): () {
  ime.destroyed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) });
}
pub function on_message(e: usize, service: usize, msg: usize): i32 {
  return ime.message(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, unsafe { jni.object_from_raw(msg) }) as i32;
}
pub function publish(raw: usize, more: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let key = android.AccessItem { id: 0, x: 0, y: 100, w: 90, h: 80, text: "e", actions: android.ACCESS_CLICK + android.ACCESS_KEY + android.ACCESS_LONG_CLICK };
  let menu = android.AccessItem { ...key, id: 1, x: 100, text: "Menu", actions: android.ACCESS_CLICK };
  return if (access.publish(ctx, KEYS, if (more != 0) { [key, menu] } else { [key] })) { 1 } else { 0 };
}
pub function provider(e: usize, view: usize): usize { return access.provider(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(view) }); }
pub function hovered(e: usize, view: usize, motion: usize): i32 { return access.hovered(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(view) }, unsafe { jni.object_from_raw(motion) }) as i32; }
pub function node(e: usize, nodes: usize, id: i32): usize { return access.node(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(nodes) }, id); }
pub function focus(e: usize, nodes: usize, kind: i32): usize { return access.focus(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(nodes) }, kind); }
pub function act(e: usize, nodes: usize, id: i32, action: i32): i32 { return access.action(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(nodes) }, id, action, jni.null()) as i32; }
// The id and the action of an event of the loop, or -1.
pub function acted(kind: i32, arg: usize): i32 {
  return match (ime.event(android.Posted(kind, arg))) {
    Some(ev) => match (ev) {
      ime.Acted(id, action) => id * 1000 + action,
      _ => -1,
    },
    None => -1,
  };
}
`
	const check = accessMock + `
#include <pthread.h>
enum { SERVICE = 0x100, VIEW = 0x200, NODES = 0x300, HANDLER = 0x400, MESSAGE = 0x500, MOTION = 0x600 };
static uintptr_t ctx[40];
static pthread_mutex_t lock;
static int32_t sent_what, hover_action, hover_x, hover_y;
static uintptr_t sent_obj;
static uintptr_t ime_static(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  if (strcmp(names[id - 1], "getProperty")) return static_object(e, cls, id, args);
  uintptr_t s = fresh(), value = !strcmp(string_of(args[0]), "dev.fern.android.lock") ? (uintptr_t)&lock : (uintptr_t)ctx;
  strings[nstrings].id = s;
  snprintf(strings[nstrings++].text, sizeof strings[0].text, "%lu", (unsigned long)value);
  return s;
}
static uintptr_t instance(uintptr_t e, uintptr_t obj, uintptr_t cls) { return 1; }
static uintptr_t same(uintptr_t e, uintptr_t a, uintptr_t b) { return a % 100000 == b % 100000; }
static uintptr_t ime_new(uintptr_t e, uintptr_t cls, uintptr_t ctor, const uint64_t *args) {
  note_call("new", args, arities[ctor - 1]);
  locals++;
  return cls == 3002 ? (arities[ctor - 1] == 0 ? NODES : VIEW) : arities[ctor - 1] == 2 && args[1] % 100000 == SERVICE ? HANDLER : next++;
}
static uintptr_t ime_object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (strcmp(names[id - 1], "obtainMessage")) return object(e, obj, id, args);
  sent_what = (int32_t)args[0];
  sent_obj = args[3];
  return MESSAGE;
}
static uintptr_t int_field(uintptr_t e, uintptr_t obj, uintptr_t id) { return !strcmp(names[id - 1], "what") ? sent_what : 0; }
static int bases[8], depth;
static uintptr_t open_frame(uintptr_t e, int capacity) { require(depth < 8, "the depth of the frames"); bases[depth++] = locals; return 0; }
static uintptr_t close_frame(uintptr_t e, uintptr_t result) { locals = bases[--depth] + (result != 0); return result; }
static uintptr_t field(uintptr_t e, uintptr_t cls, const char *name, const char *sig) { return method(e, cls, name, "()"); }
static uintptr_t object_field(uintptr_t e, uintptr_t obj, uintptr_t id) { return sent_obj; }
static uintptr_t icall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  const char *n = names[id - 1];
  return !strcmp(n, "getActionMasked") ? hover_action : !strcmp(n, "getPointerCount") ? 1 : 0;
}
static int64_t jcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) { return 5; }
static float fcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) { return !strcmp(names[id - 1], "getX") ? hover_x : hover_y; }
static uintptr_t nonvirtual(uintptr_t e, uintptr_t obj, uintptr_t cls, uintptr_t id, const uint64_t *args) { return 0; }
int main(int argc, char **argv) {
  alarm(20);
  void *lib = dlopen(argv[1], RTLD_NOW);
  if (!lib) { fprintf(stderr, "%s\n", dlerror()); return 2; }
  uintptr_t (*make)(uintptr_t, uintptr_t) = dlsym(lib, "make");
  void (*on_destroy)(uintptr_t, uintptr_t) = dlsym(lib, "on_destroy");
  int (*on_message)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_message");
  int (*publish)(uintptr_t, int) = dlsym(lib, "publish");
  uintptr_t (*provider)(uintptr_t, uintptr_t) = dlsym(lib, "provider");
  int (*hovered)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "hovered");
  uintptr_t (*node)(uintptr_t, uintptr_t, int) = dlsym(lib, "node");
  uintptr_t (*focus)(uintptr_t, uintptr_t, int) = dlsym(lib, "focus");
  int (*act)(uintptr_t, uintptr_t, int, int) = dlsym(lib, "act");
  int (*acted)(int, uintptr_t) = dlsym(lib, "acted");
  require(make && on_destroy && on_message && publish && provider && hovered && node && focus && act && acted, "the entries");
  uintptr_t table[240] = {0};
  fill(table);
  table[19] = (uintptr_t)open_frame;
  table[20] = (uintptr_t)close_frame;
  table[24] = (uintptr_t)same;
  table[30] = (uintptr_t)ime_new;
  table[32] = (uintptr_t)instance;
  table[36] = (uintptr_t)ime_object;
  table[51] = (uintptr_t)icall;
  table[54] = (uintptr_t)jcall;
  table[57] = (uintptr_t)fcall;
  table[93] = (uintptr_t)nonvirtual;
  table[94] = (uintptr_t)field;
  table[95] = (uintptr_t)object_field;
  table[100] = (uintptr_t)int_field;
  table[116] = (uintptr_t)ime_static;
  uintptr_t functions = (uintptr_t)table, e = (uintptr_t)&functions, c = (uintptr_t)ctx;
  int *fds = (int *)ctx;
  ctx[4] = e;
  require(pipe(fds) == 0 && pipe(fds + 2) == 0, "the pipes of the loop");
  *((int *)ctx + 58) = 1;

  uintptr_t view = make(e, SERVICE);
  require(view == VIEW && globals == 3, "the view of the keys");
  require(provider(e, view) == 0 && hovered(e, view, MOTION) == 0, "a view with no items has no nodes");
  log_[0] = 0;
  require(publish(c, 0) == 1 && sent_what == 17 && !has("KeyTree"), "the items wait for the main thread");
  require(on_message(e, SERVICE, MESSAGE) == 1 && globals == 5 && has("loadClass('dev.fern.android.KeyTree');") && has("sendAccessibilityEvent(2048);"), "the first items make the object that gives the nodes");
  uintptr_t p = provider(e, view);
  require(p % 100000 == NODES, "the view gives the object");

  log_[0] = 0;
  require(node(e, p, 0) != 0 && has("setText('e');") && has("setTextEntryKey(1);") && has("addAction(16);") && has("addAction(32);"), "the node of a key");
  require(has("new(0,100,90,180);") && has("offset(10,20);"), "the place of a key");
  require(node(e, p, 1) == 0, "an item that the view does not have yet");
  log_[0] = 0;
  require(publish(c, 1) == 1 && on_message(e, SERVICE, MESSAGE) == 1 && globals == 5 && !has("KeyTree"), "the next items use the same object");
  log_[0] = 0;
  require(node(e, p, 1) != 0 && has("setText('Menu');") && !has("setTextEntryKey(") && !has("addAction(32);"), "the node of a button");

  require(focus(e, p, 2) == 0 && act(e, p, 1, 64) == 1 && focus(e, p, 2) != 0, "the service moves its focus");
  log_[0] = 0;
  hover_action = 9; hover_x = 20; hover_y = 120;
  require(hovered(e, view, MOTION) == 1 && has("obtain(128);"), "a finger enters a key");
  log_[0] = 0;
  hover_action = 7; hover_x = 120;
  require(hovered(e, view, MOTION) == 1 && has("obtain(256);") && has("obtain(128);") && has("'Menu'"), "the finger moves to the next key");
  log_[0] = 0;
  hover_action = 10;
  require(hovered(e, view, MOTION) == 1 && has("obtain(256);") && !has("obtain(128);"), "the finger goes up");

  char one[2] = { 1, 1 };
  require(write(fds[3], one, 2) == 2, "the replies of the loop");
  uint64_t msg[2];
  require(act(e, p, 0, 32) == 1 && read(fds[0], msg, 16) == 16 && acted((int32_t)msg[0], msg[1]) == 32, "a long click comes to the loop");
  require(act(e, p, 1, 16) == 1 && read(fds[0], msg, 16) == 16 && acted((int32_t)msg[0], msg[1]) == 1016, "a click comes to the loop");
  require(act(e, p, 1, 32) == 0 && act(e, p, 9, 16) == 0 && !ready(fds[0]), "an item takes only its actions");

  uintptr_t turned = make(e, SERVICE);
  require(globals == 3 && provider(e, turned) == 0 && node(e, p, 0) == 0, "a new view starts with no items");
  require(publish(c, 1) == 1 && on_message(e, SERVICE, MESSAGE) == 1 && globals == 5 && provider(e, turned) != 0, "the items of the new view");
  require(write(fds[3], one, 2) == 2, "the replies of the loop");
  on_destroy(e, SERVICE);
  require(globals == 0 && node(e, p, 0) == 0, "onDestroy lets the tree go");
  return 0;
}
`
	androidJNIMockCheck(t, src, "make,on_destroy,on_message,publish,provider,hovered,node,focus,act,acted", check)
}
