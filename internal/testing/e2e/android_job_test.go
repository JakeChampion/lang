package e2e

import "testing"

// The jobs of std/android/job on a fake JNI, with the harness in the place
// of the loop of the app. onStartJob holds the loop and sends the service
// and the parameters of the job, and finish calls jobFinished with them.
// onStopJob sends Stopped. onDestroy lets the loop go. No reference is left
// after finish, after drop, and when no loop takes the event. schedule
// gives the JobScheduler the class, the number, the delay, the network and
// the restart, and is false when Android refuses the job.
func TestAndroidJob(t *testing.T) {
	const src = `import "std/android";
import "std/android/job";
import "std/jni";
pub function on_start(e: usize, service: usize, params: usize): i32 {
  return unsafe { job.started(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, unsafe { jni.object_from_raw(params) }, 0 as usize) as i32 };
}
pub function on_stop(e: usize): i32 {
  return job.stopped(unsafe { jni.env_from_raw(e) }) as i32;
}
pub function on_destroy(e: usize, service: usize): () {
  job.destroyed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) });
}
pub function take(raw: usize, kind: i32, arg: usize, finish: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return match (job.event(android.Posted(kind, arg))) {
    Some(job.Started(j)) => {
      let id = job.id(ctx, j);
      if (finish == 1) { job.finish(ctx, j); } else { job.drop(ctx, j); }
      id
    },
    Some(job.Stopped) => 2,
    None => 0,
  };
}
pub function plan(raw: usize, network: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let p = job.Plan { class: "dev.fern.jobtest.Day", id: 7, delay_ms: 3600000i64, network: network == 1, persists: network == 1 };
  return if (job.schedule(ctx, p)) { 1 } else { 0 };
}
pub function unplan(raw: usize): () { let ctx = unsafe { android.app_from_raw(raw) }; job.cancel(ctx, 7); }
`
	const check = `#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <dlfcn.h>

enum { SERVICE = 0x100, SERVICE_CLASS = 0x400, PARAMS = 0x800, APP = 0x900, SCHEDULER = 0xa00, NAME = 0xb00, BUILDER = 0xc00, INFO = 0xd00, WEAK = 0x10000 };
struct message { int32_t kind; uintptr_t arg; };

static int frames, globals, weaks, loops, next = 5000, nnames, nstrings, supers, result = 1, throws, pending;
// The last message of the loop.
static struct message last;
// The property of the services that Android destroyed.
static char ended[96];
static const char *names[64];
static struct { uintptr_t id; char text[96]; } strings[256];
static char seen[4096], calls[4096];
static uintptr_t ctx[40];
static pthread_mutex_t lock;
static int live;

static void require(int ok, const char *what) { if (!ok) { fprintf(stderr, "job: %s (frames=%d globals=%d)\nseen: %s\ncalls: %s\n", what, frames, globals, seen, calls); exit(1); } }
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
static uintptr_t member(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  for (int k = 0; k < nnames; k++) if (!strcmp(names[k], name)) return k + 1;
  require(nnames < 64, "the names are full");
  names[nnames++] = strdup(name);
  return nnames;
}
static int is(uintptr_t id, const char *name) { return !strcmp(names[id - 1], name); }
static uintptr_t find_class(uintptr_t e, const char *name) { return strstr(name, "JobService") ? SERVICE_CLASS : fresh(); }
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "getSystemService")) { require(obj == APP && !strcmp(string_of(args[0]), "jobscheduler"), "the service of the jobs"); return SCHEDULER; }
  if (is(id, "toString")) return text("refused");
  if (is(id, "getCause")) return 0;
  require(obj == BUILDER, "a call of the builder");
  if (is(id, "build")) return INFO;
  sprintf(calls + strlen(calls), "%s(%lld);", names[id - 1], is(id, "setPersisted") ? (long long)(uint8_t)args[0] : (long long)args[0]);
  return BUILDER;
}
static uintptr_t class_of(uintptr_t e, uintptr_t obj) { return 1; }
static uintptr_t made(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  if (args[0] == APP) { sprintf(calls + strlen(calls), "%s;", string_of(args[1])); return NAME; }
  require(args[1] == NAME, "a job of the class");
  sprintf(calls + strlen(calls), "job %d;", (int)args[0]);
  return BUILDER;
}
static uintptr_t icall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "getJobId")) { require(obj == PARAMS, "the number of a job"); return 7; }
  require(obj == SCHEDULER && args[0] == INFO && is(id, "schedule"), "schedule of the job");
  if (throws) { pending = 1; return 0; }
  return result;
}
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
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
static uintptr_t vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "cancel")) { require(obj == SCHEDULER, "cancel of the scheduler"); sprintf(calls + strlen(calls), "cancel(%d);", (int)args[0]); return 0; }
  require(is(id, "jobFinished") && obj == SERVICE && args[0] == PARAMS && !(uint8_t)args[1], "jobFinished of the service with the parameters of the job");
  strcat(calls, "jobFinished;");
  return 0;
}
static uintptr_t nonvirtual(uintptr_t e, uintptr_t obj, uintptr_t cls, uintptr_t id, const uint64_t *args) { require(obj == SERVICE && cls == SERVICE_CLASS && is(id, "onDestroy"), "the onDestroy of JobService"); supers++; return 0; }
// A weak global reference is its object with the bit WEAK. 
static uintptr_t new_weak(uintptr_t e, uintptr_t ref) { weaks++; return ref | WEAK; }
static void delete_weak(uintptr_t e, uintptr_t ref) { require(weaks > 0 && (ref & WEAK), "a weak reference deleted twice"); weaks--; }
static uintptr_t referent(uintptr_t ref) { return ref & ~(uintptr_t)WEAK; }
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
static uintptr_t exception(uintptr_t e) { return pending; }
static uintptr_t clear(uintptr_t e) { pending = 0; return 0; }
static void release(uintptr_t e, uintptr_t ref) {}

// The loop of the app: it writes the kind of each event, and then it
// replies.
static void *loop(void *arg) {
  int *fds = (int *)ctx;
  struct message m;
  while (read(fds[0], &m, sizeof m) == sizeof m) {
    char line[64];
    snprintf(line, sizeof line, "%d;", m.kind);
    last = m;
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
  int32_t (*on_start)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_start");
  int32_t (*on_stop)(uintptr_t) = dlsym(lib, "on_stop");
  void (*on_destroy)(uintptr_t, uintptr_t) = dlsym(lib, "on_destroy");
  int32_t (*take)(uintptr_t, int32_t, uintptr_t, int32_t) = dlsym(lib, "take");
  int32_t (*plan)(uintptr_t, int32_t) = dlsym(lib, "plan");
  void (*unplan)(uintptr_t) = dlsym(lib, "unplan");
  require(on_start && on_stop && on_destroy && take && plan && unplan, "the entries");
  static uintptr_t table[240];
  static uintptr_t env;
  table[6] = (uintptr_t)find_class;
  table[15] = (uintptr_t)exception;
  table[17] = (uintptr_t)clear;
  table[19] = (uintptr_t)push;
  table[20] = (uintptr_t)pop;
  table[21] = (uintptr_t)new_global;
  table[22] = (uintptr_t)delete_global;
  table[23] = (uintptr_t)release;
  table[24] = (uintptr_t)is_same;
  table[31] = (uintptr_t)class_of;
  table[30] = (uintptr_t)made;
  table[33] = (uintptr_t)member;
  table[36] = (uintptr_t)object;
  table[51] = (uintptr_t)icall;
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
  static uintptr_t activity[10] = {[3] = APP};
  ctx[2] = (uintptr_t)activity;
  ctx[4] = e;
  require(pipe(fds) == 0 && pipe(fds + 2) == 0, "the pipes of the loop");
  pthread_t thread;
  require(pthread_create(&thread, 0, loop, 0) == 0, "the thread of the loop");
  live = 1;
  uintptr_t c = (uintptr_t)ctx;

  require(on_start(e, SERVICE, PARAMS) == 1 && *held == 32 && globals == 2, "onStartJob holds the loop and two references");
  expect("101;", "onStartJob sends Started");
  require(take(c, last.kind, last.arg, 1) == 7 && globals == 0, "finish deletes the references");
  called("jobFinished;", "finish tells Android");
  require(on_start(e, SERVICE, PARAMS) == 1, "a second job");
  expect("101;", "the second onStartJob sends Started");
  struct message second = last;
  require(on_stop(e) == 0, "onStopJob asks for no new start");
  expect("102;", "onStopJob sends Stopped");
  require(take(c, 102, 0, 0) == 2 && take(c, 58, 0, 0) == 0, "the events of the module only");
  require(take(c, second.kind, second.arg, 0) == 7 && globals == 0, "drop deletes the references");
  called("", "drop does not call Android");

  require(plan(c, 1) == 1 && globals == 0 && frames == 0, "a job for each day");
  called("dev.fern.jobtest.Day;job 7;setMinimumLatency(3600000);setRequiredNetworkType(1);setPersisted(1);", "a job with a network that stays after a restart");
  require(plan(c, 0) == 1, "a job with no network");
  called("dev.fern.jobtest.Day;job 7;setMinimumLatency(3600000);setPersisted(0);", "a job with no network");
  result = 0;
  require(plan(c, 0) == 0, "a job that Android does not take");
  throws = 1;
  require(plan(c, 1) == 0 && !pending && globals == 0 && frames == 0, "a job without its permission");
  calls[0] = 0;
  unplan(c);
  called("cancel(7);", "cancel takes the job back");

  *held |= 1;
  on_destroy(e, SERVICE);
  require(*held == 1 && supers == 1 && globals == 0, "onDestroy lets go the bit of the job only, and calls the onDestroy of JobService");
  expect("0;", "onDestroy wakes the loop");
  require(on_start(e, SERVICE, PARAMS) == 0 && *held == 1 && globals == 0 && seen[0] == 0, "a job of a destroyed service does not start");

  live = 0;
  require(on_stop(e) == 0 && globals == 0 && seen[0] == 0, "a stop with no loop does nothing");
  return 0;
}
`
	androidJNIMockCheck(t, src, "on_start,on_stop,on_destroy,take,plan,unplan", check)
}
