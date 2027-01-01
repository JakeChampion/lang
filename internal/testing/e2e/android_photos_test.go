package e2e

import "testing"

// std/android/photos against a mock JNI table: the rows in parts, each
// level of access, a thumbnail, the Intents, the dialog of the trash, and
// each call that Android refuses. Each cursor closes, and no global
// reference stays.
func TestAndroidPhotos(t *testing.T) {
	const src = `import "std/android";
import "std/android/photos";
import "std/i64";
import "std/string";
function line(i: photos.Item): string { return i.uri() + "|" + i.folder() + "|" + i.name() + "|" + i.mime + "|" + i.taken.to_string() + "|" + i.width.to_string() + "x" + i.height.to_string() + "|" + i.size.to_string() + "|" + i.length.to_string(); }
function all(ctx: android.App): Option[photos.Item[]] {
  let r = photos.open(ctx)?;
  let first = photos.read(ctx, r, 2);
  let rest = photos.read(ctx, r, 2);
  photos.close(ctx, r);
  return Some(first?.concat(rest?));
}
pub function count(raw: usize): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return match all(ctx) { Some(xs) => xs.len(), None => -1 }; }
pub function same(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let want = "content://media/external/images/media/7|/sdcard/DCIM/Camera|a.jpg|image/jpeg|1798794000000|4000x3000|12345|0," +
    "content://media/external/video/media/9|/sdcard/Movies|b.mp4|video/mp4|1798700000000|1920x1080|99|61000," +
    "content://media/external/images/media/3|/sdcard|c.heic|image/heic|5000|0x0|1|0";
  return if (all(ctx).unwrap_or([]).map(line).join(",") == want) { 1 } else { 0 };
}
pub function may(raw: usize): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return match photos.access(ctx) { photos.All => 2, photos.Part => 1, photos.Nothing => 0 }; }
pub function changed(raw: usize): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return photos.generation(ctx) as i32; }
pub function small(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let Some(img) = photos.thumbnail(ctx, all(ctx).unwrap_or([])[0], 300, 200) else { return -1; };
  return if (img.width == 2 && img.height == 1 && img.pixel(0, 0) == 0x44332211 && img.pixel(1, 0) == 0x0d0c0b0a) { 1 } else { 0 };
}
function first(ctx: android.App, n: i32): photos.Item[] { return all(ctx).unwrap_or([]).take(n); }
pub function share(raw: usize, n: i32): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return if (photos.share(ctx, first(ctx, n))) { 1 } else { 0 }; }
pub function show(raw: usize): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return if (photos.show(ctx, all(ctx).unwrap_or([])[1])) { 1 } else { 0 }; }
pub function trash(raw: usize, n: i32): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return if (photos.trash(ctx, first(ctx, n))) { 1 } else { 0 }; }
`
	const check = `
#include <assert.h>
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

enum { CONTEXT = 100, NAME = 500, THROWN = 600, RESOLVER = 700, CURSOR = 720, ARRAY = 730, SIZE = 740, BITMAP = 750, INTS = 760, INTENT = 770,
  LIST = 780, PENDING = 790, SENDER = 800, CHOOSER = 810, MADE = 820, TEXTS = 1000, URIS = 5000 };

static int frames, globals, pending, granted, row, opened, closed, columns, started, asked, added;
static const char *fail, *null_result, *ready = "";
static char texts[512][160], action[64], type[64], extra[160], list[400];
static int nth;
static const char *want[] = {"_id", "media_type", "_data", "mime_type", "datetaken", "date_modified", "width", "height", "_size", "duration"};
static const int64_t numbers[][10] = {{7, 1, 0, 0, 1798794000000, 1, 4000, 3000, 12345, 0}, {9, 3, 0, 0, 1798700000000, 1, 1920, 1080, 99, 61000}, {3, 1, 0, 0, 0, 5, 0, 0, 1, 0}};
static const char *words[][2] = {{"/sdcard/DCIM/Camera/a.jpg", "image/jpeg"}, {"/sdcard/Movies/b.mp4", "video/mp4"}, {"/sdcard/c.heic", "image/heic"}};
static const char *shown;

static const char *text(uintptr_t v) { assert(v >= TEXTS && v < TEXTS + 512); return texts[v - TEXTS]; }
static const char *uri(uintptr_t v) { assert(v >= URIS && v < URIS + 512); return texts[v - URIS]; }
static int push(uintptr_t e, int n) { frames++; assert(frames == 1); return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { assert(frames > 0); frames--; return 0; }
static uintptr_t exception(uintptr_t e) { return pending; }
static void clear(uintptr_t e) { pending = 0; }
static uintptr_t find(uintptr_t e, const char *s) { return 1; }
static uintptr_t global(uintptr_t e, uintptr_t ref) { globals++; return ref; }
static void release(uintptr_t e, uintptr_t ref) { assert(globals); globals--; }
static void local(uintptr_t e, uintptr_t ref) {}
static uintptr_t class_of(uintptr_t e, uintptr_t obj) { return 1; }
static const char *methods[] = {"checkSelfPermission", "getContentResolver", "parse", "query", "moveToNext", "getString", "getLong", "close", "toString", "getCause",
  "loadThumbnail", "getWidth", "getHeight", "getPixels", "getGeneration", "putExtra", "putParcelableArrayListExtra", "setType", "setDataAndType", "addFlags",
  "createChooser", "startActivity", "createTrashRequest", "getIntentSender", "startIntentSenderForResult", "add"};
static const char *inits[] = {"(II)V", "()V", "(Ljava/lang/String;)V"};
static uintptr_t method(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  for (unsigned i = 0; i < sizeof methods / sizeof *methods; i++)
    if (!strcmp(name, methods[i])) return (uintptr_t)methods[i];
  for (unsigned i = 0; i < sizeof inits / sizeof *inits; i++)
    if (!strcmp(name, "<init>") && !strcmp(sig, inits[i])) return (uintptr_t)inits[i];
  return 1;
}
static uintptr_t make(uintptr_t e, uintptr_t cls, const char *sig, const uintptr_t *args) {
  assert(!pending);
  if (!strcmp(sig, "(II)V")) { assert(args[0] == 300 && args[1] == 200); return SIZE; }
  if (!strcmp(sig, "()V")) { list[0] = 0; return LIST; }
  assert(!strcmp(sig, "(Ljava/lang/String;)V"));
  strcpy(action, text(args[0]));
  return INTENT;
}
static uintptr_t invoke(uintptr_t e, uintptr_t obj, const char *name, const uintptr_t *args) {
  assert(!pending);
  if (!strcmp(name, "checkSelfPermission")) { assert(obj == CONTEXT); return strstr(ready, text(args[0])) ? 0 : (uint32_t)-1; }
  assert(frames);
  if (!strcmp(name, "close")) { assert(obj == CURSOR); closed++; }
  if (fail && !strcmp(name, fail)) { pending = THROWN; return 0; }
  if (null_result && !strcmp(name, null_result)) return 0;
  if (!strcmp(name, "getContentResolver")) { assert(obj == CONTEXT); return RESOLVER; }
  if (!strcmp(name, "parse")) { text(args[0]); return args[0] - TEXTS + URIS; }
  if (!strcmp(name, "query")) {
    assert(obj == RESOLVER && args[1] == ARRAY && !args[3] && columns == 10);
    assert(!strcmp(uri(args[0]), "content://media/external/file") && !strcmp(text(args[2]), "media_type=1 OR media_type=3") && !strcmp(text(args[4]), "datetaken DESC, _id DESC"));
    row = -1; opened++;
    return CURSOR;
  }
  if (!strcmp(name, "moveToNext")) { assert(obj == CURSOR && opened == closed + 1); row++; return 0x100 | (row < 3); }
  if (!strcmp(name, "getString")) { assert(obj == CURSOR && args[0] >= 2 && args[0] < 4); shown = words[row][args[0] - 2]; return NAME; }
  if (!strcmp(name, "getLong")) { assert(obj == CURSOR && args[0] < 10); return numbers[row][args[0]]; }
  if (!strcmp(name, "loadThumbnail")) { assert(obj == RESOLVER && !strcmp(uri(args[0]), "content://media/external/images/media/7") && args[1] == SIZE && !args[2]); return BITMAP; }
  if (!strcmp(name, "getWidth")) { assert(obj == BITMAP); return 2; }
  if (!strcmp(name, "getHeight")) { assert(obj == BITMAP); return 1; }
  if (!strcmp(name, "getPixels")) { assert(obj == BITMAP && args[0] == INTS && !args[1] && args[2] == 2 && !args[3] && !args[4] && args[5] == 2 && args[6] == 1); return 0; }
  if (!strcmp(name, "getGeneration")) { assert(args[0] == CONTEXT && !strcmp(text(args[1]), "external")); return 42; }
  if (!strcmp(name, "add")) { assert(obj == LIST); strcat(list, uri(args[0])); strcat(list, " "); return 0x101; }
  if (!strcmp(name, "putExtra")) { assert(obj == INTENT && !strcmp(text(args[0]), "android.intent.extra.STREAM")); strcpy(extra, uri(args[1])); return INTENT; }
  if (!strcmp(name, "putParcelableArrayListExtra")) { assert(obj == INTENT && args[1] == LIST && !strcmp(text(args[0]), "android.intent.extra.STREAM")); strcpy(extra, "list"); return INTENT; }
  if (!strcmp(name, "setType")) { assert(obj == INTENT); strcpy(type, text(args[0])); return INTENT; }
  if (!strcmp(name, "setDataAndType")) { assert(obj == INTENT); strcpy(extra, uri(args[0])); strcpy(type, text(args[1])); return INTENT; }
  if (!strcmp(name, "addFlags")) { assert(obj == INTENT && args[0] == 1); return INTENT; }
  if (!strcmp(name, "createChooser")) { assert(args[0] == INTENT && !args[1]); return CHOOSER; }
  if (!strcmp(name, "startActivity")) { assert(obj == CONTEXT && args[0] == CHOOSER); started++; return 0; }
  if (!strcmp(name, "createTrashRequest")) { assert(args[0] == RESOLVER && args[1] == LIST && (args[2] & 255) == 1); return PENDING; }
  if (!strcmp(name, "getIntentSender")) { assert(obj == PENDING); return SENDER; }
  if (!strcmp(name, "startIntentSenderForResult")) { assert(obj == CONTEXT && args[0] == SENDER && !args[2]); asked++; return 0; }
  return 0;
}
static uintptr_t string(uintptr_t e, const uint16_t *s, int n) {
  assert(n < 160);
  nth = (nth + 1) % 512;
  for (int i = 0; i < n; i++) texts[nth][i] = (char)s[i];
  texts[nth][n] = 0;
  return TEXTS + nth;
}
static uintptr_t array(uintptr_t e, int n, uintptr_t cls, uintptr_t first) { assert(n == 10); columns = 0; return ARRAY; }
static void put(uintptr_t e, uintptr_t a, int i, uintptr_t v) { assert(a == ARRAY && i < 10 && !strcmp(text(v), want[i])); columns++; }
static uintptr_t ints(uintptr_t e, int n) { assert(n == 2); return INTS; }
static void region(uintptr_t e, uintptr_t a, int at, int n, uint32_t *out) { assert(a == INTS && !at && n == 2); out[0] = 0x44112233; out[1] = 0x0d0a0b0c; }
static int length(uintptr_t e, uintptr_t s) { assert(s == NAME); return (int)strlen(shown); }
static const char *chars(uintptr_t e, uintptr_t s, uintptr_t copy) { return shown; }
static void done(uintptr_t e, uintptr_t s, const char *p) {}
static void clean(void) { assert(!frames && !globals && !pending && opened == closed); }

int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  assert(lib);
  int (*count)(uintptr_t) = dlsym(lib, "count"), (*same)(uintptr_t) = dlsym(lib, "same"), (*may)(uintptr_t) = dlsym(lib, "may");
  int (*changed)(uintptr_t) = dlsym(lib, "changed"), (*small)(uintptr_t) = dlsym(lib, "small"), (*show)(uintptr_t) = dlsym(lib, "show");
  int (*share)(uintptr_t, int) = dlsym(lib, "share"), (*trash)(uintptr_t, int) = dlsym(lib, "trash");
  assert(count && same && may && changed && small && show && share && trash);
  uintptr_t table[240] = {[6]=(uintptr_t)find, [15]=(uintptr_t)exception, [17]=(uintptr_t)clear, [19]=(uintptr_t)push,
    [20]=(uintptr_t)pop, [21]=(uintptr_t)global, [22]=(uintptr_t)release, [23]=(uintptr_t)local, [30]=(uintptr_t)make,
    [31]=(uintptr_t)class_of, [33]=(uintptr_t)method, [36]=(uintptr_t)invoke, [39]=(uintptr_t)invoke, [51]=(uintptr_t)invoke,
    [54]=(uintptr_t)invoke, [63]=(uintptr_t)invoke, [113]=(uintptr_t)method, [116]=(uintptr_t)invoke, [134]=(uintptr_t)invoke, [163]=(uintptr_t)string,
    [168]=(uintptr_t)length, [169]=(uintptr_t)chars, [170]=(uintptr_t)done, [172]=(uintptr_t)array, [174]=(uintptr_t)put, [179]=(uintptr_t)ints, [203]=(uintptr_t)region};
  uintptr_t activity[10] = {[3]=CONTEXT}, env = (uintptr_t)table, ctx[64] = {[2]=(uintptr_t)activity, [4]=(uintptr_t)&env};
  uintptr_t c = (uintptr_t)ctx;

  ctx[23] = 32;
  assert(may(c) == 0 && count(c) == -1 && !opened);
  ready = "android.permission.READ_EXTERNAL_STORAGE";
  assert(may(c) == 2);
  ctx[23] = 34;
  assert(may(c) == 0 && count(c) == -1 && !opened);
  ready = "android.permission.READ_MEDIA_VISUAL_USER_SELECTED"; assert(may(c) == 1);
  ready = "android.permission.READ_MEDIA_VIDEO"; assert(may(c) == 1);
  ready = "android.permission.READ_MEDIA_IMAGES"; assert(may(c) == 1);
  ready = "android.permission.READ_MEDIA_IMAGES android.permission.READ_MEDIA_VIDEO"; assert(may(c) == 2);
  assert(same(c) == 1 && opened == 1);
  clean();
  assert(changed(c) == 42);
  assert(small(c) == 1);
  clean();
  assert(share(c, 1) == 1 && started == 1 && !strcmp(action, "android.intent.action.SEND") && !strcmp(type, "image/jpeg") && !strcmp(extra, "content://media/external/images/media/7"));
  assert(share(c, 2) == 1 && started == 2 && !strcmp(action, "android.intent.action.SEND_MULTIPLE") && !strcmp(type, "*/*") && !strcmp(extra, "list"));
  assert(!strcmp(list, "content://media/external/images/media/7 content://media/external/video/media/9 "));
  assert(share(c, 0) == 0 && trash(c, 0) == 0 && started == 2 && !asked);
  assert(show(c) == 1 && started == 3 && !strcmp(action, "android.intent.action.VIEW") && !strcmp(type, "video/mp4") && !strcmp(extra, "content://media/external/video/media/9"));
  assert(trash(c, 3) == 1 && asked == 1);
  assert(!strcmp(list, "content://media/external/images/media/7 content://media/external/video/media/9 content://media/external/images/media/3 "));
  clean();
  static const char *reads[] = {"getContentResolver", "parse", "query", "moveToNext", "getString", "getLong"};
  for (unsigned k = 0; k < sizeof reads / sizeof *reads; k++) {
    fail = reads[k];
    assert(count(c) == -1);
    clean();
  }
  static const char *pictures[] = {"loadThumbnail", "getWidth", "getHeight", "getPixels"};
  for (unsigned k = 0; k < sizeof pictures / sizeof *pictures; k++) {
    fail = pictures[k];
    assert(small(c) == -1);
    clean();
  }
  static const char *sends[] = {"add", "putParcelableArrayListExtra", "setType", "addFlags", "createChooser", "startActivity"};
  for (unsigned k = 0; k < sizeof sends / sizeof *sends; k++) {
    fail = sends[k];
    assert(share(c, 2) == 0);
    clean();
  }
  static const char *removes[] = {"add", "createTrashRequest", "getIntentSender", "startIntentSenderForResult"};
  for (unsigned k = 0; k < sizeof removes / sizeof *removes; k++) {
    fail = removes[k];
    assert(trash(c, 1) == 0);
    clean();
  }
  fail = "getGeneration"; assert(changed(c) == -1); clean();
  fail = 0;
  null_result = "getContentResolver"; assert(count(c) == -1); clean();
  null_result = "query"; assert(count(c) == -1); clean();
  null_result = "loadThumbnail"; assert(small(c) == -1); clean();
  null_result = "createTrashRequest"; assert(trash(c, 1) == 0); clean();
  return 0;
}
`
	androidJNIMockCheck(t, src, "count,same,may,changed,small,share,show,trash", check)
}
