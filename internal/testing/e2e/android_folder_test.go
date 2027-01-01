package e2e

import "testing"

// std/android/folder against a mock JNI table: the pickers, their result with
// the right that the app keeps, the files of two levels of folders, the
// descriptor of one file, and each call that Android refuses. Each cursor
// closes, and no reference stays.
func TestAndroidFolder(t *testing.T) {
	const src = `import "std/android";
import "std/android/folder";
import "std/i64";
import "std/jni";
function line(f: folder.File): string { return f.id + "|" + f.name + "|" + f.mime + "|" + f.size.to_string() + "|" + f.changed.to_string(); }
pub function choose(raw: usize): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return if (folder.pick(ctx, 77)) { 1 } else { 0 }; }
pub function choose_file(raw: usize): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return if (folder.pick_file(ctx, "text/plain", 77)) { 1 } else { 0 }; }
pub function result(e: usize, activity: usize, code: i32, data: usize): () { folder.picked(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(activity) }, code, unsafe { jni.object_from_raw(data) }); }
pub function chosen(kind: i32, arg: usize): i32 {
  return match (folder.event(android.Posted(kind, arg))) {
    Some(address) => if (address == "content://tree/notes") { 1 } else { 2 },
    None => 0,
  };
}
pub function count(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let Some(all) = folder.files(ctx, "content://tree/notes") else { return -1; };
  return all.len();
}
pub function same(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let all = folder.files(ctx, "content://tree/notes").unwrap_or([]);
  return if (all.map(line).join(",") == "7|a.txt|text/plain|12|1798794000000,9|plans/b.pdf|application/pdf|0|0") { 1 } else { 0 };
}
pub function open(raw: usize): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return folder.open(ctx, "content://tree/notes", "9").unwrap_or(-1); }
pub function drop(raw: usize): () { let ctx = unsafe { android.app_from_raw(raw) }; folder.drop(ctx, "content://tree/notes"); }
`
	const check = `
#undef NDEBUG
#include <assert.h>
#include <dlfcn.h>
#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>

enum { ACTIVITY = 100, RESOLVER = 101, INTENT = 102, DATA = 103, URI = 104, LIST = 105, DOCUMENT = 106, CURSOR = 107, ARRAY = 108, FILE_OF = 109, THROWN = 110 };
struct message { int32_t kind; uintptr_t arg; };

static int frames, globals, pending, opened, closed, one, started, taken, dropped, level, row, endless;
static uintptr_t next = 1000;
static const char *fail, *null_result;
static struct { uintptr_t id; char text[96]; } strings[4096];
static int nstrings;
static uintptr_t ctx[64];
static pthread_mutex_t lock;
static struct message last;

static uintptr_t text(const char *s) {
  int k = nstrings++ % 4096;
  strings[k].id = next++;
  strcpy(strings[k].text, s);
  return strings[k].id;
}
static const char *string_of(uintptr_t id) {
  for (int k = 0; k < 4096; k++) if (strings[k].id == id) return strings[k].text;
  assert(0);
  return 0;
}
static int push(uintptr_t e, int n) { frames++; return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { assert(frames > 0); frames--; return 0; }
static uintptr_t exception(uintptr_t e) { return pending; }
static void clear(uintptr_t e) { pending = 0; }
static uintptr_t find(uintptr_t e, const char *s) { return 1; }
static uintptr_t global(uintptr_t e, uintptr_t ref) { globals++; return ref; }
static void release(uintptr_t e, uintptr_t ref) { assert(globals); globals--; }
static void local(uintptr_t e, uintptr_t ref) {}
static uintptr_t class_of(uintptr_t e, uintptr_t obj) { return 1; }
static char names[64][64];
static uintptr_t method(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  for (int k = 0; k < 64; k++) {
    if (!names[k][0]) strcpy(names[k], name);
    if (!strcmp(names[k], name)) return (uintptr_t)names[k];
  }
  assert(0);
  return 0;
}
static uintptr_t made(uintptr_t e, uintptr_t cls, const char *name, const uintptr_t *args) {
  assert(!strcmp(string_of(args[0]), one ? "android.intent.action.OPEN_DOCUMENT" : "android.intent.action.OPEN_DOCUMENT_TREE"));
  return INTENT;
}
static const struct { const char *id, *name, *mime; int64_t size, changed; } rows[2][2] = {
  {{"7", "a.txt", "text/plain", 12, 1798794000000}, {"8", "plans", "vnd.android.document/directory", 0, 0}},
  {{"9", "b.pdf", "application/pdf", 0, 0}}};
static uintptr_t invoke(uintptr_t e, uintptr_t obj, const char *name, const uintptr_t *args) {
  assert(!pending);
  if (!strcmp(name, "close")) { assert(obj == CURSOR); closed++; return 0; }
  if (fail && !strcmp(name, fail)) { pending = THROWN; return 0; }
  if (null_result && !strcmp(name, null_result)) return 0;
  if (!strcmp(name, "getCause")) return 0;
  if (!strcmp(name, "getContentResolver")) { assert(obj == ACTIVITY); return RESOLVER; }
  if (!strcmp(name, "addFlags")) { assert(obj == INTENT && (int)args[0] == 65); return INTENT; }
  if (!strcmp(name, "addCategory")) { assert(one == 1 && obj == INTENT && !strcmp(string_of(args[0]), "android.intent.category.OPENABLE")); one = 2; return INTENT; }
  if (!strcmp(name, "setType")) { assert(one == 2 && obj == INTENT && !strcmp(string_of(args[0]), "text/plain")); one = 3; return INTENT; }
  if (!strcmp(name, "startActivityForResult")) { assert(obj == ACTIVITY && args[0] == INTENT && (int)args[1] == 77); started++; return 0; }
  if (!strcmp(name, "getData")) { assert(obj == DATA); return URI; }
  if (!strcmp(name, "takePersistableUriPermission")) { assert(obj == RESOLVER && args[0] == URI && (int)args[1] == 1); taken++; return 0; }
  if (!strcmp(name, "releasePersistableUriPermission")) { assert(obj == RESOLVER && args[0] == URI && (int)args[1] == 1); dropped++; return 0; }
  if (!strcmp(name, "toString")) return text(obj == URI ? "content://tree/notes" : obj == DOCUMENT ? "content://tree/notes/9" : "refused");
  if (!strcmp(name, "query")) {
    assert(obj == RESOLVER && args[0] == LIST && args[1] == ARRAY && !args[2] && !args[3] && !args[4]);
    row = -1; opened++;
    return CURSOR;
  }
  if (!strcmp(name, "moveToNext")) { row++; return 0x100 | (endless || row < 2 - level); }
  if (!strcmp(name, "getString")) {
    if (endless) return text(args[0] == 2 ? (row % 2 ? "vnd.android.document/directory" : "text/plain") : "8");
    return text(args[0] == 0 ? rows[level][row].id : args[0] == 1 ? rows[level][row].name : rows[level][row].mime);
  }
  if (!strcmp(name, "getLong")) return endless ? 1 : args[0] == 3 ? rows[level][row].size : rows[level][row].changed;
  if (!strcmp(name, "openFileDescriptor")) { assert(args[0] == DOCUMENT); return FILE_OF; }
  if (!strcmp(name, "detachFd")) { assert(obj == FILE_OF); return 42; }
  assert(0);
  return 0;
}
static uintptr_t invoke_static(uintptr_t e, uintptr_t cls, const char *name, const uintptr_t *args) {
  if (!strcmp(name, "getProperty")) {
    char number[32];
    snprintf(number, sizeof number, "%lu", (unsigned long)(!strcmp(string_of(args[0]), "dev.fern.android.lock") ? (uintptr_t)&lock : (uintptr_t)ctx));
    return text(number);
  }
  if (fail && !strcmp(name, fail)) { pending = THROWN; return 0; }
  if (!strcmp(name, "parse")) return !strcmp(string_of(args[0]), "content://tree/notes") ? URI : DOCUMENT;
  assert(args[0] == URI);
  if (!strcmp(name, "getTreeDocumentId")) return text("root");
  if (!strcmp(name, "buildDocumentUriUsingTree")) { assert(!strcmp(string_of(args[1]), "9")); return DOCUMENT; }
  assert(!strcmp(name, "buildChildDocumentsUriUsingTree"));
  level = !strcmp(string_of(args[1]), "8");
  assert(level || !strcmp(string_of(args[1]), "root"));
  return LIST;
}
static uintptr_t string(uintptr_t e, const uint16_t *s, int n) {
  char out[96] = {0};
  assert(n < 96);
  for (int i = 0; i < n; i++) out[i] = (char)s[i];
  return text(out);
}
static uintptr_t array(uintptr_t e, int n, uintptr_t cls, uintptr_t first) { assert(n == 5); return ARRAY; }
static void put(uintptr_t e, uintptr_t a, int i, uintptr_t v) {
  static const char *columns[] = {"document_id", "_display_name", "mime_type", "_size", "last_modified"};
  assert(a == ARRAY && !strcmp(string_of(v), columns[i]));
}
static int length(uintptr_t e, uintptr_t s) { return (int)strlen(string_of(s)); }
static const char *chars(uintptr_t e, uintptr_t s, uintptr_t copy) { return string_of(s); }
static void done(uintptr_t e, uintptr_t s, const char *p) {}
static void clean(void) { assert(!frames && !globals && !pending && opened == closed); }
static void *loop(void *arg) {
  int *fds = (int *)ctx;
  struct message m;
  while (read(fds[0], &m, sizeof m) == sizeof m) {
    char one = 1;
    last = m;
    if (write(fds[3], &one, 1) != 1) break;
  }
  return 0;
}

int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  assert(lib);
  int (*choose)(uintptr_t) = dlsym(lib, "choose"), (*count)(uintptr_t) = dlsym(lib, "count"), (*choose_file)(uintptr_t) = dlsym(lib, "choose_file"), (*same)(uintptr_t) = dlsym(lib, "same"), (*open_one)(uintptr_t) = dlsym(lib, "open");
  void (*result)(uintptr_t, uintptr_t, int, uintptr_t) = dlsym(lib, "result"), (*drop)(uintptr_t) = dlsym(lib, "drop");
  int (*chosen)(int, uintptr_t) = dlsym(lib, "chosen");
  assert(choose && choose_file && count && same && open_one && result && drop && chosen);
  uintptr_t table[240] = {[6]=(uintptr_t)find, [15]=(uintptr_t)exception, [17]=(uintptr_t)clear, [19]=(uintptr_t)push,
    [20]=(uintptr_t)pop, [21]=(uintptr_t)global, [22]=(uintptr_t)release, [23]=(uintptr_t)local, [30]=(uintptr_t)made,
    [31]=(uintptr_t)class_of, [33]=(uintptr_t)method, [36]=(uintptr_t)invoke, [39]=(uintptr_t)invoke, [51]=(uintptr_t)invoke,
    [54]=(uintptr_t)invoke, [63]=(uintptr_t)invoke, [113]=(uintptr_t)method, [116]=(uintptr_t)invoke_static, [163]=(uintptr_t)string,
    [168]=(uintptr_t)length, [169]=(uintptr_t)chars, [170]=(uintptr_t)done, [172]=(uintptr_t)array, [174]=(uintptr_t)put};
  uintptr_t activity[10] = {[3]=ACTIVITY}, env = (uintptr_t)table, c = (uintptr_t)ctx, e = (uintptr_t)&env;
  int *fds = (int *)ctx;
  ctx[2] = (uintptr_t)activity;
  ctx[4] = e;
  assert(!pipe(fds) && !pipe(fds + 2));
  pthread_t thread;
  assert(!pthread_create(&thread, 0, loop, 0));

  assert(choose(c) == 1 && started == 1);
  clean();
  fail = "startActivityForResult"; assert(choose(c) == 0 && started == 1); fail = 0;
  clean();

  one = 1; assert(choose_file(c) == 1 && started == 2 && one == 3);
  one = 1; fail = "setType"; assert(choose_file(c) == 0 && started == 2); fail = 0; one = 0;
  clean();

  result(e, ACTIVITY, 0, 0);
  result(e, ACTIVITY, -1, 0);
  assert(!taken && !last.kind);
  fail = "takePersistableUriPermission"; result(e, ACTIVITY, -1, DATA); assert(!last.kind); fail = 0;
  clean();
  result(e, ACTIVITY, -1, DATA);
  assert(taken == 1 && last.kind == 103 && chosen(last.kind, last.arg) == 1 && chosen(102, 0) == 0);
  clean();

  assert(same(c) == 1 && opened == 2);
  clean();
  static const char *calls[] = {"getContentResolver", "parse", "getTreeDocumentId", "buildChildDocumentsUriUsingTree", "query", "moveToNext", "getString", "getLong"};
  for (unsigned k = 0; k < sizeof calls / sizeof *calls; k++) {
    fail = calls[k];
    assert(count(c) == -1);
    clean();
  }
  fail = 0;
  null_result = "query"; assert(count(c) == -1); clean(); null_result = 0;
  endless = 1; assert(count(c) == 1000); clean(); endless = 0;

  assert(open_one(c) == 42);
  clean();
  fail = "openFileDescriptor"; assert(open_one(c) == -1); fail = 0;
  clean();
  drop(c);
  assert(dropped == 1);
  clean();
  return 0;
}
`
	androidJNIMockCheck(t, src, "choose,choose_file,result,chosen,count,same,open,drop", check)
}
