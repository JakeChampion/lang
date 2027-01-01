package e2e

import "testing"

// The intents of std/android/intents on a fake JNI, with the harness in the
// place of the loop of the app. current gives a global reference to the
// intent of the activity in front, and None when the activity has no
// intent or the loop has no activity. take gives that intent one time, and
// marks it. Each reader gives the value of the intent, and "" or the
// default for a value that the intent does not have. onNewIntent makes the
// intent the intent of the activity and tells the loop. release deletes
// the reference. take_action and current_extra read one value and keep no
// reference, and a Java exception gives "". open gives the detached file
// descriptor of the content of a URI, and None for a URI that the resolver
// does not open, for a Java exception, and for a loop with no activity.
// browse starts an activity with a VIEW intent of the BROWSABLE category for
// a link, and gives false when no activity takes the link. start starts an
// activity with an action, data and extras of each type, and gives false
// when no activity takes the intent.
func TestAndroidIntents(t *testing.T) {
	const src = `import "std/android";
import "std/android/intents";
import "std/jni";
pub function on_new_intent(e: usize, activity: usize, intent: usize): () {
  intents.arrived(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(activity) }, unsafe { jni.object_from_raw(intent) });
}
pub function current(raw: usize): usize {
  let ctx = unsafe { android.app_from_raw(raw) };
  return match (intents.current(ctx)) {
    Some(i) => i.held.raw(),
    None => 0 as usize,
  };
}
pub function take(raw: usize): usize {
  let ctx = unsafe { android.app_from_raw(raw) };
  return match (intents.take(ctx)) {
    Some(i) => i.held.raw(),
    None => 0 as usize,
  };
}
pub function arrival(kind: i32): i32 {
  return bit(intents.event(android.Posted(kind, 0 as usize)), 1) + bit(intents.event(android.Resume), 2);
}
pub function took(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return intents.take_action(ctx).len();
}
pub function one_extra(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return intents.current_extra(ctx, "note").len();
}
function bit(ok: bool, n: i32): i32 {
  return if (ok) { n } else { 0 };
}
pub function reads(raw: usize, held: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let i = intents.Intent { held: unsafe { jni.global_from_raw(held) } };
  let got = bit(intents.action(ctx, i) == "android.intent.action.VIEW", 1) + bit(intents.data(ctx, i) == "https://example.com/a", 2) + bit(intents.mime(ctx, i) == "text/plain", 4);
  got += bit(intents.extra(ctx, i, "note") == "hello", 8) + bit(intents.extra(ctx, i, "none") == "", 16);
  got += bit(intents.extra_uri(ctx, i, "stream") == "content://x/1", 32) + bit(intents.extra_uri(ctx, i, "none") == "", 64);
  return got + bit(intents.extra_int(ctx, i, "count", -1) == 7, 128) + bit(intents.extra_int(ctx, i, "none", -1) == -1, 256);
}
pub function blanks(raw: usize, held: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let i = intents.Intent { held: unsafe { jni.global_from_raw(held) } };
  return bit(intents.action(ctx, i) == "", 1) + bit(intents.data(ctx, i) == "", 2) + bit(intents.mime(ctx, i) == "", 4);
}
pub function opened(raw: usize, which: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let uri = if (which == 0) { "content://x/1" } else if (which == 1) { "content://x/none" } else if (which == 2) { "content://x/denied" } else { "" };
  return match (intents.open(ctx, uri)) {
    Some(fd) => fd,
    None => -1,
  };
}
pub function names(raw: usize, which: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let uri = if (which == 0) { "content://x/1" } else if (which == 1) { "content://x/none" } else if (which == 2) { "content://x/denied" } else { "" };
  let (name, kind) = intents.named(ctx, uri);
  return bit(name == "notes.txt", 1) + bit(kind == "text/plain", 2) + bit(name == "", 4) + bit(kind == "", 8);
}
pub function browsed(raw: usize, which: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let uri = if (which == 0) { "https://example.com/a" } else if (which == 1) { "nobody://x" } else if (which == 2) { "not a link" } else { "" };
  return bit(intents.browse(ctx, uri), 1);
}
pub function asks(raw: usize, which: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  if (which == 0) {
    return bit(intents.start(ctx, "android.intent.action.SET_TIMER", "", [intents.Whole("length", 600), intents.Long("begin", 1798816500000i64), intents.Text("message", "Tea"), intents.Flag("skip", true)]), 1);
  }
  let uri = if (which == 1) { "tel:5550100" } else if (which == 2) { "nobody://x" } else { "not a link" };
  return bit(intents.start(ctx, if (which == 4) { "" } else { "android.intent.action.DIAL" }, uri, []), 1);
}
pub function drop(raw: usize, held: usize): () {
  let ctx = unsafe { android.app_from_raw(raw) };
  intents.release(ctx, intents.Intent { held: unsafe { jni.global_from_raw(held) } });
}
`
	const check = `#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <dlfcn.h>

enum { ASKED = 0x700, TEL = 0x701, ACTIVITY = 0x100, INTENT = 0x200, NEW_INTENT = 0x300, BLANK_INTENT = 0x400, LATE_INTENT = 0x500, THROWN = 0x800, URI = 0x900, STYLED = 0x901, RESOLVER = 0xa00, ROWS = 0xa80, PARSED = 0xb00, PARSED_NONE = 0xb01, PARSED_DENIED = 0xb02, OPENED = 0xc00, LINK = 0xd00, NO_TAKER = 0xd01, SENT = 0xe00 };
struct message { int32_t kind; uintptr_t arg; };

static char extras[128];
static int asked;
static int closed;
static int detached, started, browsable, frames, globals, next = 5000, nnames, nstrings, sets, marks, refuse, throws, pending;
static uintptr_t marked[4];
static const char *names[64];
static struct { uintptr_t id; char text[96]; } strings[512];
static char seen[4096];
static uintptr_t ctx[40], activity[10], kept = INTENT;
static pthread_mutex_t lock;
static int live;

static void require(int ok, const char *what) { if (!ok) { fprintf(stderr, "intents: %s (frames=%d globals=%d sets=%d)\nseen: %s\n", what, frames, globals, sets, seen); exit(1); } }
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
static uintptr_t member(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  for (int k = 0; k < nnames; k++) if (!strcmp(names[k], name)) return k + 1;
  require(nnames < 64, "the names are full");
  names[nnames++] = strdup(name);
  return nnames;
}
static int is(uintptr_t id, const char *name) { return !strcmp(names[id - 1], name); }
static uintptr_t find_class(uintptr_t e, const char *name) { return fresh(); }
static uintptr_t class_of(uintptr_t e, uintptr_t obj) { return fresh(); }
// The constructor of the intent that browse sends.
static uintptr_t created(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  require(is(id, "<init>"), "the constructor of an intent");
  if (!strcmp(string_of(args[0]), "android.intent.action.SET_TIMER")) { require(args[1] == 0, "the timer intent has no data"); return ASKED; }
  if (!strcmp(string_of(args[0]), "android.intent.action.DIAL")) { require(args[1] == TEL || args[1] == NO_TAKER, "the dial intent has the parsed number"); return args[1] == TEL ? ASKED : SENT + 1; }
  require(!strcmp(string_of(args[0]), "android.intent.action.VIEW"), "the new intent has the action VIEW");
  require(args[1] == LINK || args[1] == NO_TAKER, "the new intent has the parsed link");
  browsable = 0;
  return SENT + (args[1] == NO_TAKER);
}
static int an_intent(uintptr_t obj) { return obj == INTENT || obj == NEW_INTENT || obj == BLANK_INTENT || obj == LATE_INTENT; }
static int has_mark(uintptr_t obj) {
  for (int k = 0; k < marks; k++) if (marked[k] == obj) return 1;
  return 0;
}
// The members of an intent, and of the URI of its stream extra. The intent
// BLANK_INTENT has no action, no data and no type.
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (obj == THROWN) return is(id, "toString") ? text("java.lang.RuntimeException") : 0;
  if (is(id, "getIntent")) { require(obj == ACTIVITY, "getIntent of the activity"); return kept; }
  if (obj == STYLED) { require(is(id, "toString"), "toString of a text with styles"); return text("hello"); }
  if (is(id, "toString")) { require(obj == URI, "toString of the URI"); return text("content://x/1"); }
  if (is(id, "getContentResolver")) { require(obj == ACTIVITY, "getContentResolver of the activity"); return RESOLVER; }
  if (is(id, "openFileDescriptor")) {
    require(obj == RESOLVER && !strcmp(string_of(args[1]), "r"), "the resolver opens the URI for reading");
    if (args[0] == PARSED_DENIED) { pending = 1; return 0; }
    return args[0] == PARSED ? OPENED : 0;
  }
  if (obj == RESOLVER && is(id, "getType")) {
    if (args[0] == PARSED_DENIED) { pending = 1; return 0; }
    return args[0] == PARSED ? text("text/plain") : 0;
  }
  if (is(id, "query")) {
    require(obj == RESOLVER && args[1] == 0 && args[3] == 0, "the resolver gets a query for each column");
    if (args[0] == PARSED_DENIED) { pending = 1; return 0; }
    return args[0] == PARSED ? ROWS : 0;
  }
  if (obj == ROWS) { require(is(id, "getString") && args[0] == 3, "getString of the name column"); return text("notes.txt"); }
  if (is(id, "addCategory")) {
    require((obj & ~(uintptr_t)1) == SENT && !strcmp(string_of(args[0]), "android.intent.category.BROWSABLE"), "the new intent gets the category BROWSABLE");
    browsable = 1;
    return obj;
  }
  if (obj == ASKED && is(id, "putExtra")) {
    char one[48];
    if (string_of(args[1])) snprintf(one, sizeof one, "%s=%s;", string_of(args[0]), string_of(args[1]));
    else if (!strcmp(string_of(args[0]), "begin")) snprintf(one, sizeof one, "%s=%lld;", string_of(args[0]), (long long)args[1]);
    else snprintf(one, sizeof one, "%s=%d;", string_of(args[0]), (int)args[1]);
    strcat(extras, one);
    return obj;
  }
  require(an_intent(obj), "a call of an intent");
  if (is(id, "putExtra")) {
    require(!strcmp(string_of(args[0]), "dev.fern.intents.taken") && args[1] == 1, "the mark is the boolean extra dev.fern.intents.taken");
    require(marks < 4 && !has_mark(obj), "an intent gets its mark one time");
    marked[marks++] = obj;
    return obj;
  }
  if (is(id, "getCharSequenceExtra") && throws) { pending = 1; return 0; }
  if (is(id, "getCharSequenceExtra")) return !strcmp(string_of(args[0]), "note") ? STYLED : 0;
  if (is(id, "getParcelableExtra")) return !strcmp(string_of(args[0]), "stream") ? URI : 0;
  if (obj == BLANK_INTENT) return 0;
  if (is(id, "getAction")) return text("android.intent.action.VIEW");
  if (is(id, "getDataString")) return text("https://example.com/a");
  if (is(id, "getType")) return text("text/plain");
  require(0, "a member that the module does not call");
  return 0;
}
static int32_t int_call(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (obj == ROWS) { require(is(id, "getColumnIndex") && !strcmp(string_of(args[0]), "_display_name"), "the column of the name"); return 3; }
  if (is(id, "detachFd")) { require(obj == OPENED, "detachFd of the file"); detached++; return 77; }
  require(an_intent(obj) && is(id, "getIntExtra"), "getIntExtra of an intent");
  return !strcmp(string_of(args[0]), "count") ? 7 : (int32_t)args[1];
}
static uint8_t bool_call(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (obj == ROWS) { require(is(id, "moveToFirst"), "moveToFirst of the rows"); return 1; }
  require(an_intent(obj) && is(id, "getBooleanExtra"), "getBooleanExtra of an intent");
  require(!strcmp(string_of(args[0]), "dev.fern.intents.taken") && args[1] == 0, "the module reads its mark, with false for no mark");
  return has_mark(obj);
}
static uintptr_t vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (obj == ROWS) { require(is(id, "close"), "close of the rows"); closed++; return 0; }
  if (is(id, "startActivity")) {
    require(obj == ACTIVITY, "startActivity of the activity");
    if (args[0] == ASKED) { asked++; return 0; }
    if (args[0] == SENT + 1) { pending = 1; return 0; }
    require(browsable, "the activity starts the link after its category");
    require(args[0] == SENT, "startActivity gets the new intent");
    started++;
    return 0;
  }
  require(obj == ACTIVITY && is(id, "setIntent"), "setIntent of the activity");
  kept = args[0];
  sets++;
  return 0;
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
  if (is(id, "parse")) {
    const char *uri = string_of(args[0]);
    if (!strcmp(uri, "https://example.com/a")) return LINK;
    if (!strcmp(uri, "nobody://x")) return NO_TAKER;
    if (!strcmp(uri, "tel:5550100")) return TEL;
    if (!strcmp(uri, "not a link")) return 0;
    return !strcmp(uri, "content://x/1") ? PARSED : !strcmp(uri, "content://x/none") ? PARSED_NONE : PARSED_DENIED;
  }
  return fresh();
}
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
static int32_t push(uintptr_t e, int32_t n) { if (refuse) return -1; frames++; return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { frames--; return 0; }
static uintptr_t thrown(uintptr_t e) { return pending ? THROWN : 0; }
static uintptr_t cleared(uintptr_t e) { pending = 0; return 0; }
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
int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  if (!lib) { fprintf(stderr, "%s\n", dlerror()); return 2; }
  void (*on_new_intent)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_new_intent");
  uintptr_t (*current)(uintptr_t) = dlsym(lib, "current");
  int32_t (*reads)(uintptr_t, uintptr_t) = dlsym(lib, "reads");
  int32_t (*blanks)(uintptr_t, uintptr_t) = dlsym(lib, "blanks");
  void (*drop)(uintptr_t, uintptr_t) = dlsym(lib, "drop");
  uintptr_t (*take)(uintptr_t) = dlsym(lib, "take");
  int32_t (*arrival)(int32_t) = dlsym(lib, "arrival");
  int32_t (*took)(uintptr_t) = dlsym(lib, "took");
  int32_t (*one_extra)(uintptr_t) = dlsym(lib, "one_extra");
  int32_t (*opened)(uintptr_t, int32_t) = dlsym(lib, "opened");
  int32_t (*names)(uintptr_t, int32_t) = dlsym(lib, "names");
  int32_t (*browsed)(uintptr_t, int32_t) = dlsym(lib, "browsed");
  int32_t (*asks)(uintptr_t, int32_t) = dlsym(lib, "asks");
  require(on_new_intent && current && reads && blanks && drop && take && arrival && took && one_extra && opened && names && browsed && asks, "the entries");
  static uintptr_t table[240];
  static uintptr_t env;
  table[6] = (uintptr_t)find_class;
  table[15] = (uintptr_t)thrown;
  table[17] = (uintptr_t)cleared;
  table[19] = (uintptr_t)push;
  table[20] = (uintptr_t)pop;
  table[21] = (uintptr_t)new_global;
  table[22] = (uintptr_t)delete_global;
  table[23] = (uintptr_t)release;
  table[30] = (uintptr_t)created;
  table[31] = (uintptr_t)class_of;
  table[33] = (uintptr_t)member;
  table[36] = (uintptr_t)object;
  table[39] = (uintptr_t)bool_call;
  table[51] = (uintptr_t)int_call;
  table[63] = (uintptr_t)vcall;
  table[113] = (uintptr_t)member;
  table[116] = (uintptr_t)static_object;
  table[163] = (uintptr_t)new_string;
  table[168] = (uintptr_t)utf_length;
  table[169] = (uintptr_t)utf_chars;
  table[170] = (uintptr_t)utf_release;
  env = (uintptr_t)table;
  uintptr_t e = (uintptr_t)&env;
  // The pipes, the activity and the JNIEnv of the Context.
  int *fds = (int *)ctx;
  activity[3] = ACTIVITY;
  ctx[2] = (uintptr_t)activity;
  ctx[4] = e;
  require(pipe(fds) == 0 && pipe(fds + 2) == 0, "the pipes of the loop");
  pthread_t thread;
  require(pthread_create(&thread, 0, loop, 0) == 0, "the thread of the loop");
  live = 1;
  uintptr_t c = (uintptr_t)ctx;

  // The intent that started the activity. The class references of the
  // bindings are global references that each call deletes.
  require(current(c) == INTENT && globals == 1 && frames == 0, "current gives one reference to the intent of the activity");
  require(reads(c, INTENT) == 511, "each reader gives the value of the intent, and nothing for a name that the intent does not have");
  require(globals == 1 && frames == 0, "the readers keep no reference and no frame");
  drop(c, INTENT);
  require(globals == 0, "release deletes the reference to the intent");
  require(blanks(c, BLANK_INTENT) == 7, "an intent with no action, no data and no type gives three empty strings");

  // open gives the descriptor that the file gave away, one time for each
  // call.
  require(opened(c, 0) == 77 && detached == 1 && globals == 0 && frames == 0, "open gives the detached descriptor of the content, and keeps no reference");
  require(opened(c, 1) == -1 && detached == 1 && frames == 0, "a URI that the resolver does not open gives None");
  require(opened(c, 2) == -1 && !pending && detached == 1 && globals == 0 && frames == 0, "a URI whose open throws gives None, and no exception stays");
  require(opened(c, 3) == -1 && detached == 1, "an empty URI gives None");
  require(names(c, 0) == 3 && closed == 1 && globals == 0 && frames == 0, "named gives the name and the type of the content, and closes the rows");
  require(names(c, 1) == 12 && closed == 1 && frames == 0, "content with no rows and no type gives no name and no type");
  require(names(c, 2) == 12 && !pending && closed == 1 && globals == 0 && frames == 0, "a provider that throws gives no name and no type, and no exception stays");
  require(names(c, 3) == 12, "an empty URI gives no name and no type");

  // browse starts one activity for a link that an activity takes.
  require(browsed(c, 0) == 1 && started == 1 && globals == 0 && frames == 0, "browse starts an activity for the link, and keeps no reference");
  require(browsed(c, 1) == 0 && !pending && started == 1 && globals == 0 && frames == 0, "a link that no activity takes gives false, and no exception stays");
  require(browsed(c, 2) == 0 && started == 1 && frames == 0, "a link that Uri.parse does not take gives false");
  require(browsed(c, 3) == 0 && started == 1, "an empty link gives false");

  // start starts one activity for an action, with its data and extras.
  require(asks(c, 0) == 1 && asked == 1 && !strcmp(extras, "length=600;begin=1798816500000;message=Tea;skip=1;"), "start gives each extra to the intent and starts it");
  require(asks(c, 1) == 1 && asked == 2 && globals == 0 && frames == 0, "start gives the parsed data, and keeps no reference");
  require(asks(c, 2) == 0 && !pending && asked == 2 && frames == 0, "an intent that no activity takes gives false, and no exception stays");
  require(asks(c, 3) == 0 && asks(c, 4) == 0 && asked == 2, "data that Uri.parse does not take, and no action, give false");

  // take gives the intent one time. current gives it each time.
  refuse = 1;
  require(take(c) == 0 && marks == 0 && globals == 0 && frames == 0, "take gives None when it cannot mark the intent");
  refuse = 0;
  require(take(c) == INTENT && marks == 1 && globals == 1 && frames == 0, "take gives one reference to the intent, and marks the intent");
  drop(c, INTENT);
  require(take(c) == 0 && marks == 1 && globals == 0 && frames == 0, "the second take gives None, and keeps no reference");
  require(current(c) == INTENT && globals == 1, "current gives an intent that take gave");
  drop(c, INTENT);

  // onNewIntent: the activity keeps the intent, and the loop gets an event.
  on_new_intent(e, ACTIVITY, NEW_INTENT);
  require(sets == 1 && kept == NEW_INTENT, "onNewIntent makes the intent the intent of the activity");
  require(!strcmp(seen, "60:0;") && globals == 0 && frames == 0, "onNewIntent sends kind 60 with no reference");
  seen[0] = 0;
  require(arrival(60) == 1 && arrival(59) == 0, "event is true only for the event of onNewIntent");
  require(take(c) == NEW_INTENT && marks == 2 && globals == 1, "take gives the intent of onNewIntent after it");
  drop(c, NEW_INTENT);
  require(take(c) == 0 && globals == 0, "take gives the intent of onNewIntent one time");

  // The two readers of one value.
  kept = LATE_INTENT;
  require(one_extra(c) == 5 && globals == 0 && frames == 0, "current_extra gives the extra, and keeps no reference");
  throws = 1;
  require(one_extra(c) == 0 && !pending && globals == 0 && frames == 0, "an extra whose read throws is empty, and no exception stays");
  throws = 0;
  require(took(c) == 26 && marks == 3 && globals == 0 && frames == 0, "take_action gives the action, and keeps no reference");
  require(took(c) == 0 && marks == 3 && globals == 0, "take_action gives the action one time");
  kept = NEW_INTENT;

  // A loop that does not take the event: the activity keeps the intent.
  int out = fds[1];
  fds[1] = -1;
  on_new_intent(e, ACTIVITY, INTENT);
  require(sets == 2 && kept == INTENT && globals == 0 && frames == 0 && seen[0] == 0, "an intent that no loop takes leaves no reference, and the activity keeps it");
  fds[1] = out;

  // A Java null in the place of the intent does nothing.
  on_new_intent(e, ACTIVITY, 0);
  require(sets == 2 && globals == 0 && frames == 0 && seen[0] == 0, "a null intent sends nothing");

  // An activity with no intent, and a loop with no activity.
  kept = 0;
  require(current(c) == 0 && take(c) == 0 && globals == 0 && frames == 0, "an activity with no intent gives None");
  kept = INTENT;
  ctx[2] = 0;
  require(current(c) == 0 && take(c) == 0 && globals == 0 && frames == 0, "a loop with no activity gives None");
  require(opened(c, 0) == -1 && detached == 1, "open gives None for a loop with no activity");
  require(browsed(c, 0) == 0 && started == 1, "browse gives false for a loop with no activity");
  require(asks(c, 0) == 0 && asked == 2, "start gives false for a loop with no activity");

  // With no loop, onNewIntent keeps the intent and sends nothing.
  live = 0;
  on_new_intent(e, ACTIVITY, NEW_INTENT);
  require(sets == 3 && globals == 0 && frames == 0 && seen[0] == 0, "an intent with no loop leaves nothing");
  return 0;
}
`
	androidJNIMockCheck(t, src, "on_new_intent,current,take,arrival,took,one_extra,reads,blanks,opened,names,browsed,asks,drop", check)
}
