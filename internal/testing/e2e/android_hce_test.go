package e2e

import "testing"

// The Host Card Emulation service of std/android/hce on a fake JNI, with
// the harness in the place of the loop of the app. processCommandApdu holds
// the loop, sends the command with a global reference to the service, and
// gives the Java null. It deletes the reference when the loop does not
// take the event. respond gives the bytes of the response to
// sendResponseApdu and deletes the reference. release deletes it with no
// response. onDeactivated sends its reason. onDestroy lets the loop go and
// calls the onDestroy of HostApduService. A command of the service after
// its onDestroy sends no event and starts no loop.
func TestAndroidHce(t *testing.T) {
	const src = `import "std/android";
import "std/android/hce";
import "std/jni";
pub function on_command(e: usize, service: usize, apdu: usize): usize {
  return unsafe { hce.command(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, unsafe { jni.object_from_raw(apdu) }, 0 as usize) };
}
pub function on_deactivated(e: usize, reason: i32): () {
  hce.deactivated(unsafe { jni.env_from_raw(e) }, reason);
}
pub function on_destroy(e: usize, service: usize): () {
  hce.destroyed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) });
}
// Answers the command of the message with its bytes in the opposite order
// and the status 9000. It is the number of bytes of the command, or -1
// when the message is no command.
pub function answer(raw: usize, kind: i32, arg: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let Some(hce.Command(card, bytes)) = hce.event(android.Posted(kind, arg)) else {
    return -1;
  };
  let response: u8[] = [];
  for k in 0..bytes.len() {
    response = response.append(bytes[bytes.len() - 1 - k]);
  }
  if (!hce.respond(ctx, card, response.append(0x90u8).append(0u8))) {
    return -2;
  }
  return bytes.len();
}
// Lets the command of the message go with no response.
pub function drop(raw: usize, kind: i32, arg: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let Some(hce.Command(card, bytes)) = hce.event(android.Posted(kind, arg)) else {
    return -1;
  };
  hce.release(ctx, card);
  return bytes.len();
}
// 1 for LinkLoss, 2 for Deselected, and 0 when the message is neither.
pub function reason_of(kind: i32, arg: usize): i32 {
  return match (hce.event(android.Posted(kind, arg))) {
    Some(hce.Deactivated(hce.LinkLoss)) => 1,
    Some(hce.Deactivated(hce.Deselected)) => 2,
    _ => 0,
  };
}
`
	const check = `#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <dlfcn.h>

enum { SERVICE = 0x100, SECOND_SERVICE = 0x200, SERVICE_CLASS = 0x400, WEAK = 0x10000 };
struct message { int32_t kind; uintptr_t arg; };

static int frames, globals, weaks, loops, next = 5000, nnames, nstrings, narrays, supers;
// The property of the services that Android destroyed.
static char ended[96];
static const char *names[64];
static struct { uintptr_t id; char text[96]; } strings[256];
static struct { uintptr_t id; int32_t n; uint8_t bytes[300]; } arrays[32];
static char seen[4096], calls[4096];
static uintptr_t ctx[40], last;
static pthread_mutex_t lock;
static int live;

static void require(int ok, const char *what) { if (!ok) { fprintf(stderr, "hce: %s (frames=%d globals=%d)\nseen: %s\ncalls: %s\n", what, frames, globals, seen, calls); exit(1); } }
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
static int array_of(uintptr_t id) {
  for (int k = 0; k < narrays; k++) if (arrays[k].id == id) return k;
  require(0, "a Java byte[]");
  return 0;
}
static uintptr_t new_bytes(uintptr_t e, int32_t n) {
  require(narrays < 32 && n >= 0 && n <= 300, "the arrays are full");
  arrays[narrays].id = fresh();
  arrays[narrays].n = n;
  return arrays[narrays++].id;
}
static uintptr_t bytes(const uint8_t *b, int32_t n) {
  uintptr_t id = new_bytes(0, n);
  memcpy(arrays[array_of(id)].bytes, b, n);
  return id;
}
static int32_t array_length(uintptr_t e, uintptr_t a) { return arrays[array_of(a)].n; }
static void get_bytes(uintptr_t e, uintptr_t a, int32_t start, int32_t n, uint8_t *out) {
  int k = array_of(a);
  require(start >= 0 && n >= 0 && start + n <= arrays[k].n, "a region of the array");
  memcpy(out, arrays[k].bytes + start, n);
}
static void set_bytes(uintptr_t e, uintptr_t a, int32_t start, int32_t n, const uint8_t *in) {
  int k = array_of(a);
  require(start >= 0 && n >= 0 && start + n <= arrays[k].n, "a region of the array");
  memcpy(arrays[k].bytes + start, in, n);
}
static uintptr_t member(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  for (int k = 0; k < nnames; k++) if (!strcmp(names[k], name)) return k + 1;
  require(nnames < 64, "the names are full");
  names[nnames++] = strdup(name);
  return nnames;
}
static int is(uintptr_t id, const char *name) { return !strcmp(names[id - 1], name); }
static uintptr_t find_class(uintptr_t e, const char *name) { return strstr(name, "HostApduService") ? SERVICE_CLASS : fresh(); }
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
// A response of the service: the object, and the bytes as hex digits.
static uintptr_t vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  char line[700];
  require(is(id, "sendResponseApdu"), "a call of sendResponseApdu");
  int k = array_of(args[0]);
  int at = snprintf(line, sizeof line, "%lx:", (unsigned long)obj);
  for (int i = 0; i < arrays[k].n; i++) at += snprintf(line + at, sizeof line - at, "%02x", arrays[k].bytes[i]);
  strcat(line, ";");
  strcat(calls, line);
  return 0;
}
static uintptr_t nonvirtual(uintptr_t e, uintptr_t obj, uintptr_t cls, uintptr_t id, const uint64_t *args) { require((obj == SERVICE || obj == SECOND_SERVICE) && cls == SERVICE_CLASS && is(id, "onDestroy"), "the onDestroy of HostApduService"); supers++; return 0; }
static uintptr_t new_weak(uintptr_t e, uintptr_t ref) { weaks++; return ref | WEAK; }
static void delete_weak(uintptr_t e, uintptr_t ref) { require(weaks > 0 && (ref & WEAK), "a weak reference deleted twice"); weaks--; }
static uint8_t is_same(uintptr_t e, uintptr_t a, uintptr_t b) { return (a & ~(uintptr_t)WEAK) == (b & ~(uintptr_t)WEAK); }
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

// The loop of the app: it writes the kind of each event, with the text of
// a command or the argument of another event, and then it replies.
static void *loop(void *arg) {
  int *fds = (int *)ctx;
  struct message m;
  while (read(fds[0], &m, sizeof m) == sizeof m) {
    char line[700];
    if (m.kind == 82) {
      int32_t n;
      memcpy(&n, (void *)m.arg, 4);
      snprintf(line, sizeof line, "82:%.*s;", (int)n, (char *)m.arg + 4);
    } else snprintf(line, sizeof line, "%d:%lx;", m.kind, (unsigned long)m.arg);
    strcat(seen, line);
    last = m.arg;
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
  uintptr_t (*on_command)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_command");
  void (*on_deactivated)(uintptr_t, int32_t) = dlsym(lib, "on_deactivated");
  void (*on_destroy)(uintptr_t, uintptr_t) = dlsym(lib, "on_destroy");
  int32_t (*answer)(uintptr_t, int32_t, uintptr_t) = dlsym(lib, "answer");
  int32_t (*drop)(uintptr_t, int32_t, uintptr_t) = dlsym(lib, "drop");
  int32_t (*reason_of)(int32_t, uintptr_t) = dlsym(lib, "reason_of");
  require(on_command && on_deactivated && on_destroy && answer && drop && reason_of, "the entries");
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
  table[24] = (uintptr_t)is_same;
  table[33] = (uintptr_t)member;
  table[63] = (uintptr_t)vcall;
  table[93] = (uintptr_t)nonvirtual;
  table[113] = (uintptr_t)member;
  table[116] = (uintptr_t)static_object;
  table[163] = (uintptr_t)new_string;
  table[168] = (uintptr_t)utf_length;
  table[169] = (uintptr_t)utf_chars;
  table[170] = (uintptr_t)utf_release;
  table[171] = (uintptr_t)array_length;
  table[176] = (uintptr_t)new_bytes;
  table[200] = (uintptr_t)get_bytes;
  table[208] = (uintptr_t)set_bytes;
  table[226] = (uintptr_t)new_weak;
  table[227] = (uintptr_t)delete_weak;
  env = (uintptr_t)table;
  uintptr_t e = (uintptr_t)&env;
  // The pipes, the JNIEnv and the hold of the Context.
  int *fds = (int *)ctx, *held = (int *)ctx + 58;
  ctx[4] = e;
  require(pipe(fds) == 0 && pipe(fds + 2) == 0, "the pipes of the loop");
  pthread_t thread;
  require(pthread_create(&thread, 0, loop, 0) == 0, "the thread of the loop");
  live = 1;
  uintptr_t c = (uintptr_t)ctx;

  // The selection of an application, which is the first command.
  static const uint8_t select[] = { 0x00, 0xa4, 0x04, 0x00, 0x06, 0xf0, 0x46, 0x45, 0x52, 0x4e, 0x01 };
  require(on_command(e, SERVICE, bytes(select, sizeof select)) == 0, "processCommandApdu gives the Java null");
  require(*held == 16 && globals == 1 && frames == 0, "processCommandApdu holds the loop and one reference to the service");
  expect("82:256 00a4040006f04645524e01;", "processCommandApdu sends Command with the service and the bytes");
  require(answer(c, 82, last) == 11, "the loop reads the 11 bytes of the command");
  called("100:014e524546f0060004a4009000;", "respond gives the bytes of the response to the service");
  require(globals == 0 && frames == 0, "respond deletes the reference to the service");

  // A command with no data, and a command that the loop does not answer.
  static const uint8_t read[] = { 0x00, 0xb0, 0x00, 0x00 };
  *held = 0;
  require(on_command(e, SERVICE, bytes(read, sizeof read)) == 0 && *held == 16, "a second command holds the loop");
  expect("82:256 00b00000;", "a second command");
  require(drop(c, 82, last) == 4 && globals == 0 && calls[0] == 0, "release deletes the reference with no response");
  require(on_command(e, SERVICE, bytes(read, 0)) == 0, "an empty command");
  expect("82:256 ;", "an empty command sends Command with no bytes");
  require(answer(c, 82, last) == 0, "the loop reads no bytes");
  called("100:9000;", "the response to an empty command");
  require(on_command(e, SERVICE, 0) == 0 && seen[0] == 0 && globals == 0, "a Java null as the command sends no event");

  on_deactivated(e, 0);
  expect("83:0;", "onDeactivated sends Deactivated");
  require(reason_of(83, 0) == 1 && reason_of(83, 1) == 2, "the reasons are LinkLoss and Deselected");
  on_deactivated(e, 1);
  expect("83:1;", "onDeactivated sends its reason");
  require(reason_of(84, 0) == 0 && answer(c, 83, 0) == -1 && drop(c, 81, 0) == -1, "a message of another kind is no event of the module");

  // A loop that does not take the event: the reference goes at once.
  int kept = fds[1];
  fds[1] = -1;
  require(on_command(e, SERVICE, bytes(read, sizeof read)) == 0, "a command that no loop takes");
  require(globals == 0 && frames == 0 && seen[0] == 0, "a Command event that no loop takes leaves no reference");
  fds[1] = kept;

  *held |= 1;
  on_destroy(e, SERVICE);
  require(*held == 1 && supers == 1 && globals == 0, "onDestroy lets go the bit of the card only, and calls the onDestroy of HostApduService");
  expect("0:0;", "onDestroy wakes the loop, so that it reads its holders again");
  require(weaks == 1, "onDestroy keeps one weak reference to the service");

  // A command of the service after its onDestroy.
  require(on_command(e, SERVICE, bytes(read, sizeof read)) == 0, "a command after onDestroy");
  require(*held == 1 && globals == 0 && seen[0] == 0, "a command after onDestroy holds no loop and sends no event");

  // A second service of the same class holds the loop.
  require(on_command(e, SECOND_SERVICE, bytes(read, sizeof read)) == 0 && *held == 17, "the command of a second service holds the loop");
  expect("82:512 00b00000;", "the command of a second service");
  require(answer(c, 82, last) == 4, "the loop answers the second service");
  called("200:0000b0009000;", "the response goes to the second service");
  on_destroy(e, SECOND_SERVICE);
  require(*held == 1 && supers == 2, "the onDestroy of the second service lets the loop go");
  expect("0:0;", "the onDestroy of the second service wakes the loop");

  // With no loop, a deactivation does nothing, and a command of a
  // destroyed service starts no loop.
  live = 0;
  on_deactivated(e, 0);
  require(on_command(e, SECOND_SERVICE, bytes(read, sizeof read)) == 0, "a command with no loop");
  require(globals == 0 && seen[0] == 0 && loops == 0, "a callback with no loop leaves nothing");
  return 0;
}
`
	androidJNIMockCheck(t, src, "on_command,on_deactivated,on_destroy,answer,drop,reason_of", check)
}
