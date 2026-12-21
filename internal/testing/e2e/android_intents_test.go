package e2e

import "testing"

// The intents of std/android/intents on a fake JNI, with the harness in the
// place of the loop of the app. current gives a global reference to the
// intent of the activity in front, and None when the activity has no
// intent or the loop has no activity. Each reader gives the value of the
// intent, and "" or the default for a value that the intent does not have.
// onNewIntent makes the intent the intent of the activity and sends it to
// the loop, and deletes its reference when no loop takes it. release
// deletes the reference.
func TestAndroidIntents(t *testing.T) {
	const src = `import "std/android";
import "std/android/intents";
pub function on_new_intent(e: usize, activity: usize, intent: usize): void {
  intents.arrived(e, activity, intent);
}
pub function current(ctx: usize): usize {
  return match (intents.current(ctx)) {
    Some(i) => i.held,
    None => 0 as usize,
  };
}
function bit(ok: boolean, n: i32): i32 {
  return if (ok) { n } else { 0 };
}
pub function reads(ctx: usize, held: usize): i32 {
  let i = intents.Intent { held: held };
  let got = bit(intents.action(ctx, i) == "android.intent.action.VIEW", 1) + bit(intents.data(ctx, i) == "https://example.com/a", 2) + bit(intents.mime(ctx, i) == "text/plain", 4);
  got += bit(intents.extra(ctx, i, "note") == "hello", 8) + bit(intents.extra(ctx, i, "none") == "", 16);
  got += bit(intents.extra_uri(ctx, i, "stream") == "content://x/1", 32) + bit(intents.extra_uri(ctx, i, "none") == "", 64);
  return got + bit(intents.extra_int(ctx, i, "count", -1) == 7, 128) + bit(intents.extra_int(ctx, i, "none", -1) == -1, 256);
}
pub function blanks(ctx: usize, held: usize): i32 {
  let i = intents.Intent { held: held };
  return bit(intents.action(ctx, i) == "", 1) + bit(intents.data(ctx, i) == "", 2) + bit(intents.mime(ctx, i) == "", 4);
}
pub function drop(ctx: usize, held: usize): void {
  intents.release(ctx, intents.Intent { held: held });
}
`
	const check = `#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <dlfcn.h>

enum { ACTIVITY = 0x100, INTENT = 0x200, NEW_INTENT = 0x300, BLANK_INTENT = 0x400, URI = 0x900 };
struct message { int32_t kind; uintptr_t arg; };

static int frames, globals, next = 5000, nnames, nstrings, sets;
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
static int an_intent(uintptr_t obj) { return obj == INTENT || obj == NEW_INTENT || obj == BLANK_INTENT; }
// The members of an intent, and of the URI of its stream extra. The intent
// BLANK_INTENT has no action, no data and no type.
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "getIntent")) { require(obj == ACTIVITY, "getIntent of the activity"); return kept; }
  if (is(id, "toString")) { require(obj == URI, "toString of the URI"); return text("content://x/1"); }
  require(an_intent(obj), "a call of an intent");
  if (is(id, "getStringExtra")) return !strcmp(string_of(args[0]), "note") ? text("hello") : 0;
  if (is(id, "getParcelableExtra")) return !strcmp(string_of(args[0]), "stream") ? URI : 0;
  if (obj == BLANK_INTENT) return 0;
  if (is(id, "getAction")) return text("android.intent.action.VIEW");
  if (is(id, "getDataString")) return text("https://example.com/a");
  if (is(id, "getType")) return text("text/plain");
  require(0, "a member that the module does not call");
  return 0;
}
static int32_t int_call(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  require(an_intent(obj) && is(id, "getIntExtra"), "getIntExtra of an intent");
  return !strcmp(string_of(args[0]), "count") ? 7 : (int32_t)args[1];
}
static uintptr_t vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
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
int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  if (!lib) { fprintf(stderr, "%s\n", dlerror()); return 2; }
  void (*on_new_intent)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_new_intent");
  uintptr_t (*current)(uintptr_t) = dlsym(lib, "current");
  int32_t (*reads)(uintptr_t, uintptr_t) = dlsym(lib, "reads");
  int32_t (*blanks)(uintptr_t, uintptr_t) = dlsym(lib, "blanks");
  void (*drop)(uintptr_t, uintptr_t) = dlsym(lib, "drop");
  require(on_new_intent && current && reads && blanks && drop, "the entries");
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
  table[31] = (uintptr_t)class_of;
  table[33] = (uintptr_t)member;
  table[36] = (uintptr_t)object;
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

  // onNewIntent: the activity keeps the intent, and the loop gets it.
  on_new_intent(e, ACTIVITY, NEW_INTENT);
  require(sets == 1 && kept == NEW_INTENT, "onNewIntent makes the intent the intent of the activity");
  require(!strcmp(seen, "60:300;") && globals == 1 && frames == 0, "onNewIntent sends kind 60 with one reference to the intent");
  seen[0] = 0;
  require(current(c) == NEW_INTENT && globals == 2, "current gives the intent of onNewIntent after it");
  drop(c, NEW_INTENT);
  drop(c, NEW_INTENT);
  require(globals == 0, "each reference has one release");

  // A loop that does not take the event: the reference goes at once.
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
  require(current(c) == 0 && globals == 0 && frames == 0, "an activity with no intent gives None");
  kept = INTENT;
  ctx[2] = 0;
  require(current(c) == 0 && globals == 0 && frames == 0, "a loop with no activity gives None");

  // With no loop, onNewIntent keeps the intent and sends nothing.
  live = 0;
  on_new_intent(e, ACTIVITY, NEW_INTENT);
  require(sets == 3 && globals == 0 && frames == 0 && seen[0] == 0, "an intent with no loop leaves nothing");
  return 0;
}
`
	androidJNIMockCheck(t, src, "on_new_intent,current,reads,blanks,drop", check)
}
