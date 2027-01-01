package e2e

import "testing"

// std/android/clipboard against a mock JNI table: the clip that set_text and
// set_secret make, the text that has_text and text read, what about tells of
// a clip, clear on a device
// with and with no clearPrimaryClip, and each call that Android refuses.
func TestAndroidClipboard(t *testing.T) {
	const src = `import "std/android";
import "std/android/clipboard";
import "std/option";
pub function copy(raw: usize): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return if (clipboard.set_text(ctx, "note", "hello")) { 1 } else { 0 }; }
pub function secret(raw: usize): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return if (clipboard.set_secret(ctx, "password", "hunter2")) { 1 } else { 0 }; }
pub function has(raw: usize): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return if (clipboard.has_text(ctx)) { 1 } else { 0 }; }
pub function paste(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  match (clipboard.text(ctx)) {
    Some(t) => { return if (t == "play") { 1 } else { -1 }; },
    None => { return 0; }
  }
}
pub function told(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  match (clipboard.about(ctx)) {
    Some(a) => { return (a.stamp as i32) * 2 + (if (a.secret) { 1 } else { 0 }); },
    None => { return -1; }
  }
}
pub function wipe(raw: usize): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return if (clipboard.clear(ctx)) { 1 } else { 0 }; }
`
	const check = `
#include <assert.h>
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

enum { CONTEXT = 100, STRING = 400, TEXT = 500, THROWN = 600, BUNDLE = 700, CLIP = 800, DESCRIPTION = 810,
  ITEM = 820, CHARS = 830, EXTRAS = 840, MADE = 850, MADE_DESCRIPTION = 860, MANAGER = 900 };

static int frames, globals, pending;
static int has_manager = 1, has_clip = 1, has_description = 1, has_chars = 1, items = 1, is_text = 1;
static int can_clear = 1, refuse_set, has_extras, is_secret;
static int set, marked, extras, cleared;
static char strings[1024];

static int push(uintptr_t e, int n) { frames++; assert(frames == 1); return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { assert(frames > 0); frames--; return 0; }
static uintptr_t exception(uintptr_t e) { return pending; }
static void clear(uintptr_t e) { pending = 0; }
static uintptr_t find(uintptr_t e, const char *s) { assert(frames); return 1; }
static uintptr_t global(uintptr_t e, uintptr_t ref) { globals++; return ref; }
static void release(uintptr_t e, uintptr_t ref) { assert(globals); globals--; }
static void local(uintptr_t e, uintptr_t ref) {}
static uintptr_t class_of(uintptr_t e, uintptr_t obj) { return 1; }
static uintptr_t method(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  if (!strcmp(name, "clearPrimaryClip") && !can_clear) { pending = THROWN; return 0; }
  if (!strcmp(name, "coerceToText")) assert(!strcmp(sig, "(Landroid/content/Context;)Ljava/lang/CharSequence;"));
  if (!strcmp(name, "hasMimeType")) assert(!strcmp(sig, "(Ljava/lang/String;)Z"));
  return (uintptr_t)strdup(name);
}
static uintptr_t static_method(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  assert(!strcmp(name, "newPlainText"));
  assert(!strcmp(sig, "(Ljava/lang/CharSequence;Ljava/lang/CharSequence;)Landroid/content/ClipData;"));
  return (uintptr_t)"newPlainText";
}
static uintptr_t construct(uintptr_t e, uintptr_t cls, uintptr_t id, const uintptr_t *args) { return BUNDLE; }
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  const char *name = (const char *)id;
  if (!strcmp(name, "getSystemService")) { assert(obj == CONTEXT && args[0] == STRING); return has_manager ? MANAGER : 0; }
  if (!strcmp(name, "getPrimaryClip")) { assert(obj == MANAGER); return has_clip ? CLIP : 0; }
  if (!strcmp(name, "getPrimaryClipDescription")) { assert(obj == MANAGER); return has_description ? DESCRIPTION : 0; }
  if (!strcmp(name, "getItemAt")) { assert(obj == CLIP && (int)args[0] == 0); return ITEM; }
  if (!strcmp(name, "coerceToText")) { assert(obj == ITEM && args[0] == CONTEXT); return has_chars ? CHARS : 0; }
  if (!strcmp(name, "getDescription")) { assert(obj == MADE); return MADE_DESCRIPTION; }
  if (!strcmp(name, "getExtras")) { assert(obj == DESCRIPTION); return has_extras ? EXTRAS : 0; }
  if (!strcmp(name, "toString") && obj == CHARS) return TEXT;
  return 0;
}
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uintptr_t *args) {
  assert(!strcmp((const char *)id, "newPlainText") && args[0] == STRING && args[1] == STRING);
  return MADE;
}
static uintptr_t boolean(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  if (!strcmp((const char *)id, "getBoolean")) { assert(obj == EXTRAS && args[0] == STRING); return 0x100 | is_secret; }
  assert(!strcmp((const char *)id, "hasMimeType") && obj == DESCRIPTION && args[0] == STRING);
  return 0x100 | is_text;
}
static int64_t stamp(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  assert(!strcmp((const char *)id, "getTimestamp") && obj == DESCRIPTION);
  return 21;
}
static int integer(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  assert(!strcmp((const char *)id, "getItemCount") && obj == CLIP);
  return items;
}
static void nothing(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  const char *name = (const char *)id;
  if (!strcmp(name, "setPrimaryClip")) {
    assert(obj == MANAGER && args[0] == MADE);
    if (refuse_set) { pending = THROWN; return; }
    set++;
    return;
  }
  if (!strcmp(name, "putBoolean")) { assert(obj == BUNDLE && args[0] == STRING && (args[1] & 0xff) == 1); marked++; return; }
  if (!strcmp(name, "setExtras")) { assert(obj == MADE_DESCRIPTION && args[0] == BUNDLE); extras++; return; }
  assert(!strcmp(name, "clearPrimaryClip") && obj == MANAGER);
  cleared++;
}
static uintptr_t string(uintptr_t e, const uint16_t *s, int n) {
  assert(frames);
  size_t at = strlen(strings);
  for (int i = 0; i < n && at + 2 < sizeof strings; i++) strings[at++] = (char)s[i];
  strings[at++] = ';';
  strings[at] = 0;
  return STRING;
}
static int length(uintptr_t e, uintptr_t s) { return s == TEXT ? 4 : 0; }
static const char *chars(uintptr_t e, uintptr_t s, uintptr_t copy) { return s == TEXT ? "play" : ""; }
static void done(uintptr_t e, uintptr_t s, const char *p) {}
static void clean(void) { assert(!frames && !globals && !pending); strings[0] = 0; }
static void said(const char *want) {
  if (!strstr(strings, want)) { fprintf(stderr, "no string %s in %s\n", want, strings); abort(); }
}

int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  assert(lib);
  int (*copy)(uintptr_t) = dlsym(lib, "copy"), (*secret)(uintptr_t) = dlsym(lib, "secret");
  int (*has)(uintptr_t) = dlsym(lib, "has"), (*paste)(uintptr_t) = dlsym(lib, "paste"), (*wipe)(uintptr_t) = dlsym(lib, "wipe");
  int (*told)(uintptr_t) = dlsym(lib, "told");
  assert(copy && secret && has && paste && wipe && told);
  uintptr_t table[240] = {[6]=(uintptr_t)find, [15]=(uintptr_t)exception, [17]=(uintptr_t)clear, [19]=(uintptr_t)push,
    [20]=(uintptr_t)pop, [21]=(uintptr_t)global, [22]=(uintptr_t)release, [23]=(uintptr_t)local,
    [30]=(uintptr_t)construct, [31]=(uintptr_t)class_of, [33]=(uintptr_t)method, [36]=(uintptr_t)object,
    [39]=(uintptr_t)boolean, [51]=(uintptr_t)integer, [54]=(uintptr_t)stamp, [63]=(uintptr_t)nothing, [113]=(uintptr_t)static_method,
    [116]=(uintptr_t)static_object, [163]=(uintptr_t)string, [168]=(uintptr_t)length,
    [169]=(uintptr_t)chars, [170]=(uintptr_t)done};
  uintptr_t activity[10] = {[3]=CONTEXT}, env = (uintptr_t)table, ctx[64] = {[2]=(uintptr_t)activity, [4]=(uintptr_t)&env};

  assert(copy((uintptr_t)ctx) == 1 && set == 1 && marked == 0 && extras == 0);
  said("clipboard;"); said("note;"); said("hello;");
  clean();
  assert(secret((uintptr_t)ctx) == 1 && set == 2 && marked == 1 && extras == 1);
  said("password;"); said("hunter2;"); said("android.content.extra.IS_SENSITIVE;");
  clean();
  refuse_set = 1;
  assert(copy((uintptr_t)ctx) == 0 && set == 2);
  clean();
  refuse_set = 0;

  assert(has((uintptr_t)ctx) == 1);
  said("text/*;");
  clean();
  is_text = 0;
  assert(has((uintptr_t)ctx) == 0); clean();
  is_text = 1; has_description = 0;
  assert(has((uintptr_t)ctx) == 0); clean();
  has_description = 1;

  assert(told((uintptr_t)ctx) == 42); clean();
  has_extras = 1;
  assert(told((uintptr_t)ctx) == 42); clean();
  is_secret = 1;
  assert(told((uintptr_t)ctx) == 43);
  said("android.content.extra.IS_SENSITIVE;");
  clean();
  is_text = 0;
  assert(told((uintptr_t)ctx) == -1); clean();
  is_text = 1; has_description = 0;
  assert(told((uintptr_t)ctx) == -1); clean();
  has_description = 1;

  assert(paste((uintptr_t)ctx) == 1); clean();
  has_chars = 0;
  assert(paste((uintptr_t)ctx) == 0); clean();
  has_chars = 1; items = 0;
  assert(paste((uintptr_t)ctx) == 0); clean();
  items = 1; has_clip = 0;
  assert(paste((uintptr_t)ctx) == 0); clean();
  has_clip = 1;

  assert(wipe((uintptr_t)ctx) == 1 && cleared == 1); clean();
  can_clear = 0;
  assert(wipe((uintptr_t)ctx) == 0 && cleared == 1); clean();
  can_clear = 1;

  has_manager = 0;
  assert(copy((uintptr_t)ctx) == 0 && has((uintptr_t)ctx) == 0 && paste((uintptr_t)ctx) == 0 && wipe((uintptr_t)ctx) == 0 && told((uintptr_t)ctx) == -1);
  assert(set == 2 && cleared == 1);
  clean();
  return 0;
}
`
	androidJNIMockCheck(t, src, "copy,secret,has,paste,told,wipe", check)
}
