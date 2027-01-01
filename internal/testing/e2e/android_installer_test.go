package e2e

import "testing"

// std/android/installer on a fake JNI that writes each call of Java as one
// line. The first install registers one receiver, and each install sends
// the folder. The receiver gives the APKs of the folder to one session,
// starts the screen that asks the person, and tells the loop the result. It
// does nothing for an action without the token. A folder with no APK, and
// an error of Java, abandon the session and give NoSession.
func TestAndroidInstaller(t *testing.T) {
	const src = `import "std/android";
import "std/android/installer";
import "std/filesystem";
import "std/jni";

const FOLDER: string = "parts";

pub function prepare(full: bool): bool {
  let _ = filesystem.remove_tree(FOLDER);
  let made = filesystem.make_directories(FOLDER).is_ok() && filesystem.write(FOLDER + "/note.txt", "no").is_ok();
  if !full {
    return made;
  }
  made && filesystem.write(FOLDER + "/base.apk", "base bytes").is_ok()
}

pub function begin(raw: usize): bool {
  installer.install(unsafe { android.app_from_raw(raw) }, "dev.fern.shop.Installer", FOLDER)
}

pub function on_receive(e: usize, context: usize, intent: usize): () {
  installer.received(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(context) }, unsafe { jni.object_from_raw(intent) });
}

pub function opened(raw: usize): bool {
  let ctx = unsafe { android.app_from_raw(raw) };
  installer.open(ctx, installer.package(ctx))
}

pub function outcome(kind: i32, arg: i32): i32 {
  match installer.event(android.Posted(kind, arg as usize)) {
    Some(o) => if o == installer.Installed { 1 } else if o == installer.NoSession { 2 } else if o.text().len() > 0 { 3 } else { 4 },
    None => 0,
  }
}
`
	const check = `#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <dlfcn.h>

#define REQUEST "Intent.<init>(dev.fern.android.installer.COMMIT.TOKEN)\nIntent.setPackage(dev.fern.shop)\nIntent.putExtra(folder, parts)\nContext.sendBroadcast(Intent)\n"
#define CREATED "Application.getPackageManager()\nPackageManager.getPackageInstaller()\nPackageInstaller$SessionParams.<init>(1)\nPackageInstaller.createSession(PackageInstaller$SessionParams)\n"
#define SESSION CREATED "PackageInstaller.openSession(42)\n"
#define GIVEN "PackageInstaller$Session.openWrite(base.apk, 0, 10)\nOutputStream.write(bytes, 0, 10)\n"
#define ABANDONED "PackageInstaller$Session.abandon()\nPackageInstaller$Session.close()\n"

struct message { int32_t kind; uintptr_t arg; };
struct method { char name[40], sig[240]; };

static struct method methods[64];
static char labels[8192][128];
static int nmethods, nlabels = 1, frames, globals, pending, status;
static char seen[8192], token[64], package[64], action[128], fails[40], told[256], bytes[64];
static uintptr_t ctx[40], activity[10];
static pthread_mutex_t lock;

static void require(int ok, const char *what) { if (!ok) { fprintf(stderr, "installer: %s\ntold: %s\nseen:\n%s", what, told, seen); exit(1); } }
static uintptr_t handle(const char *label) {
  require(nlabels < 8192 && strlen(label) < 128, "the labels are full");
  strcpy(labels[nlabels], label);
  return nlabels++;
}
static const char *label(uintptr_t ref) { return ref < (uintptr_t)nlabels ? ref ? labels[ref] : "null" : "?"; }
static void add(const char *s) { require(strlen(seen) + strlen(s) < sizeof seen, "the calls are full"); strcat(seen, s); }
static uintptr_t member(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  for (int k = 0; k < nmethods; k++) if (!strcmp(methods[k].name, name) && !strcmp(methods[k].sig, sig)) return k + 1;
  require(nmethods < 64, "the methods are full");
  strcpy(methods[nmethods].name, name);
  strcpy(methods[nmethods].sig, sig);
  return ++nmethods;
}
static uintptr_t find_class(uintptr_t e, const char *name) {
  const char *s = strrchr(name, '/');
  return handle(s ? s + 1 : name);
}
static uintptr_t class_of(uintptr_t e, uintptr_t obj) { return handle("class"); }
static int is(uintptr_t id, const char *name) { return !strcmp(methods[id - 1].name, name); }

// Writes one call, such as "Intent.setPackage(dev.fern.shop)".
static void note(uintptr_t obj, uintptr_t id, const uint64_t *args) {
  struct method *m = &methods[id - 1];
  char one[64];
  add(label(obj)); add("."); add(m->name); add("(");
  const char *s = m->sig + 1;
  for (int k = 0; *s != ')'; k++) {
    if (k) add(", ");
    if (*s == 'I') { snprintf(one, sizeof one, "%d", (int32_t)args[k]); add(one); s++; }
    else if (*s == 'J') { snprintf(one, sizeof one, "%lld", (long long)args[k]); add(one); s++; }
    else {
      add(label(args[k]));
      s = *s == '[' ? s + 2 : strchr(s, ';') + 1;
    }
  }
  add(")\n");
}
static void step(uintptr_t obj, uintptr_t id, const uint64_t *args) {
  note(obj, id, args);
  if (is(id, fails)) pending = 1;
}
static uintptr_t result(uintptr_t id) {
  const char *s = strrchr(methods[id - 1].sig, ')') + 1;
  char name[64];
  const char *from = strrchr(s, '/') + 1;
  snprintf(name, sizeof name, "%.*s", (int)(strchr(from, ';') - from), from);
  return handle(name);
}
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "toString")) return handle("java.io.IOException");
  if (is(id, "getCause")) return 0;
  if (is(id, "getPackageName")) return handle("dev.fern.shop");
  if (is(id, "getAction")) return handle(action);
  if (is(id, "getStringExtra")) return handle(!strcmp(label(args[0]), "folder") ? "parts" : "dev.fern.zebra");
  step(obj, id, args);
  if (is(id, "registerReceiver")) return 0;
  if (is(id, "getParcelableExtra")) return handle("Screen");
  return pending ? 0 : result(id);
}
static uintptr_t created(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  step(cls, id, args);
  return handle(label(cls));
}
static int32_t int_call(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "getIntExtra")) return status;
  step(obj, id, args);
  return 42;
}
static uintptr_t vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) { step(obj, id, args); return 0; }
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  if (is(id, "getProperty")) {
    const char *key = label(args[0]);
    char number[32];
    if (!strcmp(key, "dev.fern.android.installer.token")) return token[0] ? handle(token) : 0;
    if (!strcmp(key, "dev.fern.android.installer.package")) return package[0] ? handle(package) : 0;
    snprintf(number, sizeof number, "%lu", (unsigned long)(!strcmp(key, "dev.fern.android.lock") ? (uintptr_t)&lock : (uintptr_t)ctx));
    return handle(number);
  }
  if (is(id, "setProperty")) {
    strcpy(strstr(label(args[0]), "token") ? token : package, label(args[1]));
    return 0;
  }
  step(cls, id, args);
  return result(id);
}
static uintptr_t new_string(uintptr_t e, const uint16_t *units, uintptr_t n) {
  char s[128];
  require(n < 128, "a short string");
  for (uintptr_t i = 0; i < n; i++) s[i] = (char)units[i];
  s[n] = 0;
  return handle(s);
}
static int32_t utf_length(uintptr_t e, uintptr_t s) { return (int32_t)strlen(label(s)); }
static const char *utf_chars(uintptr_t e, uintptr_t s, uintptr_t copy) { return label(s); }
static void utf_release(uintptr_t e, uintptr_t s, const char *chars) {}
static uintptr_t array(uintptr_t e, int n) { return handle("bytes"); }
static void fill(uintptr_t e, uintptr_t a, int at, int n, const char *from) { require(!at && n < 64, "one part"); memcpy(bytes, from, n); bytes[n] = 0; }
static int32_t push(uintptr_t e, int32_t n) { frames++; return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { frames--; return 0; }
static uintptr_t thrown(uintptr_t e) { return pending ? handle("Exception") : 0; }
static uintptr_t cleared(uintptr_t e) { pending = 0; return 0; }
static void release(uintptr_t e, uintptr_t ref) {}
static uintptr_t new_global(uintptr_t e, uintptr_t ref) { globals++; return ref; }
static void delete_global(uintptr_t e, uintptr_t ref) { globals--; }

static void *loop(void *arg) {
  int *fds = (int *)ctx;
  struct message m;
  while (read(fds[0], &m, sizeof m) == sizeof m) {
    char line[64], one = 1;
    snprintf(line, sizeof line, "%d:%lu;", m.kind, (unsigned long)m.arg);
    strcat(told, line);
    if (write(fds[3], &one, 1) != 1) break;
  }
  return 0;
}

// The random token shows as TOKEN.
static void expect(const char *what, const char *calls, const char *events) {
  for (char *at; (at = strstr(seen, token)); ) { memcpy(at, "TOKEN", 5); memmove(at + 5, at + 32, strlen(at + 32) + 1); }
  if (strcmp(seen, calls)) fprintf(stderr, "want:\n%s", calls);
  require(!strcmp(seen, calls) && !strcmp(told, events) && !frames && !globals && !pending, what);
  seen[0] = told[0] = 0;
}

int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  if (!lib) { fprintf(stderr, "%s\n", dlerror()); return 2; }
  uint8_t (*prepare)(uint8_t) = dlsym(lib, "prepare");
  uint8_t (*begin)(uintptr_t) = dlsym(lib, "begin");
  void (*on_receive)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_receive");
  uint8_t (*opened)(uintptr_t) = dlsym(lib, "opened");
  int32_t (*outcome)(int32_t, int32_t) = dlsym(lib, "outcome");
  require(prepare && begin && on_receive && opened && outcome, "the entries");
  static uintptr_t table[240] = {[6]=(uintptr_t)find_class, [15]=(uintptr_t)thrown, [17]=(uintptr_t)cleared,
    [19]=(uintptr_t)push, [20]=(uintptr_t)pop, [21]=(uintptr_t)new_global, [22]=(uintptr_t)delete_global, [23]=(uintptr_t)release, [30]=(uintptr_t)created, [31]=(uintptr_t)class_of,
    [33]=(uintptr_t)member, [36]=(uintptr_t)object, [51]=(uintptr_t)int_call, [63]=(uintptr_t)vcall, [113]=(uintptr_t)member,
    [116]=(uintptr_t)static_object, [163]=(uintptr_t)new_string, [168]=(uintptr_t)utf_length, [169]=(uintptr_t)utf_chars,
    [170]=(uintptr_t)utf_release, [176]=(uintptr_t)array, [208]=(uintptr_t)fill};
  static uintptr_t env;
  env = (uintptr_t)table;
  uintptr_t e = (uintptr_t)&env, c = (uintptr_t)ctx, context = handle("Application"), intent = handle("Result");
  int *fds = (int *)ctx;
  activity[3] = handle("Activity");
  ctx[2] = (uintptr_t)activity;
  ctx[4] = e;
  require(pipe(fds) == 0 && pipe(fds + 2) == 0, "the pipes of the loop");
  pthread_t thread;
  require(pthread_create(&thread, 0, loop, 0) == 0, "the thread of the loop");

  require(prepare(1) && begin(c), "install starts");
  require(strlen(token) == 32, "the token has 16 random bytes");
  expect("the first install registers the receiver and sends the folder",
    "Activity.getApplicationContext()\nContext.getClassLoader()\nClassLoader.loadClass(dev.fern.shop.Installer)\nClass.newInstance()\n"
    "IntentFilter.<init>(dev.fern.android.installer.COMMIT.TOKEN)\nIntentFilter.addAction(dev.fern.android.installer.STATUS.TOKEN)\n"
    "HandlerThread.<init>(fern-install)\nHandlerThread.start()\nHandlerThread.getLooper()\nHandler.<init>(Looper)\n"
    "Context.registerReceiver(Object, IntentFilter, null, Handler, 4)\n" REQUEST, "");
  require(begin(c), "install starts again");
  expect("the next install only sends the folder", "Activity.getApplicationContext()\n" REQUEST, "");

  // The thread of the receiver.
  snprintf(action, sizeof action, "dev.fern.android.installer.COMMIT.%s", token);
  on_receive(e, context, intent);
  expect("the receiver gives the APK to a session", SESSION GIVEN
    "PackageInstaller$Session.fsync(OutputStream)\nOutputStream.close()\nIntent.<init>(dev.fern.android.installer.STATUS.TOKEN)\nIntent.setPackage(dev.fern.shop)\n"
    "PendingIntent.getBroadcast(Application, 42, Intent, 167772160)\nPendingIntent.getIntentSender()\nPackageInstaller$Session.commit(IntentSender)\n"
    "PackageInstaller$Session.close()\n", "");
  require(!strcmp(bytes, "base bytes"), "the session gets the bytes of the file");
  snprintf(action, sizeof action, "dev.fern.android.installer.STATUS.%s", token);
  status = -1;
  on_receive(e, context, intent);
  expect("the receiver starts the screen that asks", "Result.getParcelableExtra(android.intent.extra.INTENT)\nScreen.addFlags(268435456)\nApplication.startActivity(Screen)\n", "");
  status = 0;
  on_receive(e, context, intent);
  expect("the loop gets the result", "", "110:0;");
  require(opened(c), "the installed app starts");
  expect("open starts the app of the last result", "Activity.getApplicationContext()\nContext.getPackageManager()\n"
    "PackageManager.getLaunchIntentForPackage(dev.fern.zebra)\nIntent.addFlags(268435456)\nContext.startActivity(Intent)\n", "");

  // An action of another app.
  strcpy(action, "dev.fern.android.installer.STATUS.");
  on_receive(e, context, intent);
  on_receive(e, context, 0);
  expect("an action without the token does nothing", "", "");

  // Failures.
  snprintf(action, sizeof action, "dev.fern.android.installer.COMMIT.%s", token);
  strcpy(fails, "write");
  on_receive(e, context, intent);
  expect("an error of the copy abandons the session", SESSION GIVEN "OutputStream.close()\n" ABANDONED, "110:100;");
  strcpy(fails, "createSession");
  on_receive(e, context, intent);
  expect("Android refuses a session", CREATED, "110:100;");
  fails[0] = 0;
  require(prepare(0), "a folder with no APK");
  on_receive(e, context, intent);
  expect("a folder with no APK abandons the session", SESSION ABANDONED, "110:100;");

  require(outcome(110, 0) == 1 && outcome(110, 100) == 2 && outcome(110, 5) == 3 && outcome(110, 1) == 3 && outcome(109, 0) == 0, "event decodes the results");
  return 0;
}
`
	androidJNIMockCheck(t, src, "prepare,begin,on_receive,opened,outcome", check)
}
