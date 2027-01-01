package e2e

import "testing"

// std/android/calendar against a mock JNI table: the events of the rows, an
// app with no permission, and each call that Android refuses. The cursor closes each time.
func TestAndroidCalendar(t *testing.T) {
	const src = `import "std/android";
import "std/android/calendar";
import "std/i64";
function line(e: calendar.Event): string { return e.title + "|" + e.place + "|" + e.begin.to_string() + "|" + e.end.to_string() + "|" + e.all_day.to_string(); }
pub function count(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let Some(all) = calendar.events(ctx, 1798761600000i64, 1798848000000i64) else { return -1; };
  return all.len();
}
pub function same(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let all = calendar.events(ctx, 1798761600000i64, 1798848000000i64).unwrap_or([]);
  return if (all.map(line).join(",") == "Dentist|High Street|1798794000000|1798797600000|false,|High Street|1798761600000|1798848000000|true") { 1 } else { 0 };
}
pub function may(raw: usize): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return if (calendar.allowed(ctx)) { 1 } else { 0 }; }
`
	const check = `
#include <assert.h>
#include <dlfcn.h>
#include <stdint.h>
#include <string.h>

enum { CONTEXT = 100, STRING = 400, NAME = 500, THROWN = 600, RESOLVER = 700, URI = 710, CURSOR = 720, ARRAY = 730 };

static int frames, globals, pending, granted = 1, endless, row, opened, closed, wanted, asked;
static const char *fail, *null_result;
static const char *titles[] = {"Dentist", ""};
static const int64_t times[][3] = {{1798794000000, 1798797600000, 0}, {1798761600000, 1798848000000, 1}};
static const char *shown;

static int push(uintptr_t e, int n) { frames++; assert(frames == 1); return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { assert(frames > 0); frames--; return 0; }
static uintptr_t exception(uintptr_t e) { return pending; }
static void clear(uintptr_t e) { pending = 0; }
static uintptr_t find(uintptr_t e, const char *s) { return 1; }
static uintptr_t global(uintptr_t e, uintptr_t ref) { globals++; return ref; }
static void release(uintptr_t e, uintptr_t ref) { assert(globals); globals--; }
static void local(uintptr_t e, uintptr_t ref) {}
static uintptr_t class_of(uintptr_t e, uintptr_t obj) { return 1; }
static const char *methods[] = {"checkSelfPermission", "getContentResolver", "parse", "query", "moveToNext", "getString", "getLong", "close", "toString", "getCause"};
static uintptr_t method(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  for (unsigned i = 0; i < sizeof methods / sizeof *methods; i++)
    if (!strcmp(name, methods[i])) return (uintptr_t)methods[i];
  return 1;
}
static uintptr_t invoke(uintptr_t e, uintptr_t obj, const char *name, const uintptr_t *args) {
  assert(!pending);
  if (!strcmp(name, "checkSelfPermission")) { assert(obj == CONTEXT); return granted ? 0 : (uint32_t)-1; }
  assert(frames && granted);
  if (!strcmp(name, "close")) { assert(obj == CURSOR); closed++; }
  if (fail && !strcmp(name, fail)) { pending = THROWN; return 0; }
  if (null_result && !strcmp(name, null_result)) return 0;
  if (!strcmp(name, "getContentResolver")) { assert(obj == CONTEXT); return RESOLVER; }
  if (!strcmp(name, "parse")) { assert(args[0] == STRING); return URI; }
  if (!strcmp(name, "query")) {
    assert(obj == RESOLVER && args[0] == URI && args[1] == ARRAY && args[2] == STRING && !args[3] && args[4] == STRING);
    row = -1; opened++;
    return CURSOR;
  }
  if (!strcmp(name, "moveToNext")) { row++; return 0x100 | (endless || row < 2); }
  if (!strcmp(name, "getString")) {
    assert(obj == CURSOR && args[0] < 2);
    shown = args[0] ? "High Street" : endless ? "x" : titles[row];
    return *shown ? NAME : 0;
  }
  if (!strcmp(name, "getLong")) { assert(obj == CURSOR && args[0] >= 2 && args[0] < 5); return endless ? 7 : times[row][args[0] - 2]; }
  return 0;
}
static uintptr_t string(uintptr_t e, const uint16_t *s, int n) {
  char text[128] = {0};
  assert(n < 128);
  for (int i = 0; i < n; i++) text[i] = (char)s[i];
  static const char *columns[] = {"title", "eventLocation", "begin", "end", "allDay", "visible=1", "begin ASC"};
  for (unsigned i = 0; i < sizeof columns / sizeof *columns; i++) if (!strcmp(text, columns[i])) wanted++;
  if (!strcmp(text, "content://com.android.calendar/instances/when/1798761600000/1798848000000")) asked++;
  return STRING;
}
static uintptr_t array(uintptr_t e, int n, uintptr_t cls, uintptr_t first) { assert(n == 5); return ARRAY; }
static void put(uintptr_t e, uintptr_t a, int i, uintptr_t v) { assert(a == ARRAY && i < 5 && v == STRING); }
static int length(uintptr_t e, uintptr_t s) { assert(s == NAME); return (int)strlen(shown); }
static const char *chars(uintptr_t e, uintptr_t s, uintptr_t copy) { return shown; }
static void done(uintptr_t e, uintptr_t s, const char *p) {}
static void clean(void) { assert(!frames && !globals && !pending && opened == closed); }

int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  assert(lib);
  int (*count)(uintptr_t) = dlsym(lib, "count"), (*same)(uintptr_t) = dlsym(lib, "same"), (*may)(uintptr_t) = dlsym(lib, "may");
  assert(count && same && may);
  uintptr_t table[240] = {[6]=(uintptr_t)find, [15]=(uintptr_t)exception, [17]=(uintptr_t)clear, [19]=(uintptr_t)push,
    [20]=(uintptr_t)pop, [21]=(uintptr_t)global, [22]=(uintptr_t)release, [23]=(uintptr_t)local,
    [31]=(uintptr_t)class_of, [33]=(uintptr_t)method, [36]=(uintptr_t)invoke, [39]=(uintptr_t)invoke, [51]=(uintptr_t)invoke,
    [54]=(uintptr_t)invoke, [63]=(uintptr_t)invoke, [113]=(uintptr_t)method, [116]=(uintptr_t)invoke, [163]=(uintptr_t)string, [168]=(uintptr_t)length,
    [169]=(uintptr_t)chars, [170]=(uintptr_t)done, [172]=(uintptr_t)array, [174]=(uintptr_t)put};
  uintptr_t activity[10] = {[3]=CONTEXT}, env = (uintptr_t)table, ctx[64] = {[2]=(uintptr_t)activity, [4]=(uintptr_t)&env};

  granted = 0;
  assert(!may((uintptr_t)ctx) && count((uintptr_t)ctx) == -1 && opened == 0);
  clean();
  granted = 1;
  assert(may((uintptr_t)ctx) && same((uintptr_t)ctx) == 1 && opened == 1 && wanted == 7 && asked == 1);
  clean();
  static const char *calls[] = {"getContentResolver", "parse", "query", "moveToNext", "getString", "getLong"};
  for (unsigned k = 0; k < sizeof calls / sizeof *calls; k++) {
    fail = calls[k];
    assert(count((uintptr_t)ctx) == -1);
    clean();
  }
  fail = 0;
  null_result = "getContentResolver"; assert(count((uintptr_t)ctx) == -1); clean();
  null_result = "query"; assert(count((uintptr_t)ctx) == -1); clean();
  null_result = 0;
  endless = 1;
  assert(count((uintptr_t)ctx) == 200);
  clean();
  return 0;
}
`
	androidJNIMockCheck(t, src, "count,same,may", check)
}
