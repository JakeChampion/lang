package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// fern -apk gives an app with a class that extends VpnService a service
// that only the system binds: the permission BIND_VPN_SERVICE and the
// intent filter android.net.VpnService.
func TestApkVPN(t *testing.T) {
	out := filepath.Join(t.TempDir(), "vpntest.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-package", "dev.fern.vpntest", e2eharness.RepoPath("tests/android/vpn", "app.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	zr := zipOf(t, raw)
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	// The manifest, the application, the uses-sdk, the activity with its
	// meta-data, intent filter, action and category, and then the service
	// with its intent filter and action.
	if n := xmlElements(t, "AndroidManifest.xml", man); n != 11 {
		t.Errorf("the manifest has %d elements, want 11", n)
	}
	for _, s := range []string{"dev.fern.vpntest.Tunnel", "android.permission.BIND_VPN_SERVICE", "android.net.VpnService"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	dex := readZipEntry(t, zr, "classes.dex")
	for _, s := range []string{"Ldev/fern/vpntest/Tunnel;", "Landroid/net/VpnService;", "onStartCommand", "onRevoke", "onDestroy"} {
		if !bytes.Contains(dex, []byte(s)) {
			t.Errorf("the DEX file has no string %q", s)
		}
	}
}

// The VPN of std/android/vpn on a fake JNI, with the harness in the place
// of the loop of the app. prepare starts the intent of Android, and asks
// nothing when the app has the consent or has no activity. onStartCommand
// holds the loop and sends the service, onRevoke and onDestroy send their
// events, and onDestroy lets the loop go. establish gives the builder each
// part of the tunnel, and an unknown package does not end it. It gives no
// descriptor when Android gives none, or refuses a part. No reference is
// left. The packets of an interface go through with no change, and uptime_ms is
// the clock that runs while the phone sleeps.
func TestAndroidVPN(t *testing.T) {
	const src = `import "std/android";
import "std/android/vpn";
import "std/jni";
pub function on_start(e: usize, service: usize): i32 { return unsafe { vpn.started(jni.env_from_raw(e), jni.object_from_raw(service), 0 as usize) }; }
pub function on_revoke(e: usize): () { vpn.revoked(unsafe { jni.env_from_raw(e) }); }
pub function on_destroy(e: usize): () { vpn.destroyed(unsafe { jni.env_from_raw(e) }); }
pub function on_result(e: usize, result: i32): () { vpn.answered(unsafe { jni.env_from_raw(e) }, result); }
pub function ask(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return match (vpn.prepare(ctx, 9)) { vpn.Given => 1, vpn.Asked => 2, vpn.Missing => 3 };
}
pub function named(raw: usize, kind: i32, arg: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return match (vpn.event(android.Posted(kind, arg))) {
    Some(vpn.Answered(yes)) => if (yes) { 1 } else { 2 },
    Some(vpn.Started(s)) => { vpn.release(ctx, s); 3 },
    Some(vpn.Revoked) => 4,
    Some(vpn.Ended) => 5,
    None => 0,
  };
}
pub function begin(raw: usize): i32 { let ctx = unsafe { android.app_from_raw(raw) }; return if (vpn.start(ctx, "dev.fern.vpntest.Tunnel")) { 1 } else { 0 }; }
pub function open(raw: usize, service: usize, only: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let s = vpn.Service { held: unsafe { jni.global_from_raw(service) } };
  let all = [vpn.Network { address: "0.0.0.0", bits: 0 }, vpn.Network { address: "::", bits: 0 }];
  let t = vpn.Tunnel { name: "Home", mtu: 1420, addresses: [vpn.Network { address: "10.0.0.2", bits: 32 }], routes: all, dns: ["10.0.0.1"], search: ["lan"], only: if (only == 1) { ["a.b"] } else { [] }, without: if (only == 1) { [] } else { ["gone", "c.d"] }, split: only == 1 };
  return vpn.establish(ctx, s, t).unwrap_or(-1);
}
pub function close(raw: usize, service: usize): () { let ctx = unsafe { android.app_from_raw(raw) }; vpn.stop(ctx, vpn.Service { held: unsafe { jni.global_from_raw(service) } }); }
// Takes a packet from the descriptor, adds one to its bytes, and gives it back. It is the
// length of the packet, 0 for no packet, and -1 after the end.
pub function echo(fd: i32, mtu: i32): i32 {
  let Some(l) = vpn.link(fd, mtu) else {
    return -2;
  };
  return match (l.take()) {
    vpn.Packet(p) => if (l.give(p.map((b: u8): u8 => b + 1u8))) { p.len() } else { -3 },
    vpn.Nothing => 0,
    vpn.Gone => -1,
  };
}
pub function too_long(fd: i32): i32 {
  let Some(l) = vpn.link(fd, 16) else {
    return -1;
  };
  return if (l.give([1u8, 2u8, 3u8, 4u8, 5u8, 6u8, 7u8, 8u8, 9u8, 10u8, 11u8, 12u8, 13u8, 14u8, 15u8, 16u8, 17u8])) { 1 } else { 0 };
}
pub function shut(fd: i32): () {
  if let Some(l) = vpn.link(fd, 1) { l.close(); }
}
pub function uptime(): i64 { return vpn.uptime_ms(); }
pub function guard(raw: usize, service: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let s = vpn.Service { held: unsafe { jni.global_from_raw(service) } };
  let set = vpn.setting(ctx, s);
  return (if (vpn.protect(ctx, s, 33)) { 1 } else { 0 }) + (if (set.always) { 2 } else { 0 }) + (if (set.lockdown) { 4 } else { 0 });
}
`
	const check = `#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <time.h>
#include <unistd.h>
#include <dlfcn.h>

enum { SERVICE = 0x100, ASK = 0x200, LOADER = 0x300, CLASS = 0x400, INTENT = 0x500, MANAGER = 0x600, LAUNCH = 0x700, PENDING = 0x800, APP = 0x900, ACTIVITY = 0xa00, BUILDER = 0xc00, FILE_OF = 0xd00 };
struct message { int32_t kind; uintptr_t arg; };

static int frames, globals, next = 5000, nnames, nstrings, pending, allowed, refuses, older, bare;
// The last message of the loop.
static struct message last;
static const char *names[64];
static struct { uintptr_t id; char text[96]; } strings[256];
static char seen[4096], calls[4096];
static uintptr_t ctx[40];
static pthread_mutex_t lock;
static int live;

static void require(int ok, const char *what) { if (!ok) { fprintf(stderr, "vpn: %s (frames=%d globals=%d)\nseen: %s\ncalls: %s\n", what, frames, globals, seen, calls); exit(1); } }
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
  if (older && (!strcmp(name, "setMetered") || !strcmp(name, "isAlwaysOn") || !strcmp(name, "isLockdownEnabled"))) return 0;
  for (int k = 0; k < nnames; k++) if (!strcmp(names[k], name)) return k + 1;
  require(nnames < 64, "the names are full");
  names[nnames++] = strdup(name);
  return nnames;
}
static int is(uintptr_t id, const char *name) { return !strcmp(names[id - 1], name); }
static uintptr_t find_class(uintptr_t e, const char *name) { return fresh(); }
static uintptr_t class_of(uintptr_t e, uintptr_t obj) { return 1; }
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "toString")) return text("refused");
  if (is(id, "getCause")) return 0;
  if (is(id, "getClassLoader")) { require(obj == ACTIVITY, "the loader of the app"); return LOADER; }
  if (is(id, "loadClass")) { require(obj == LOADER && !strcmp(string_of(args[0]), "dev.fern.vpntest.Tunnel"), "the class of the service"); return CLASS; }
  if (is(id, "startService")) { require(obj == ACTIVITY && args[0] == INTENT, "the intent of the service"); strcat(calls, "startService;"); if (refuses) { pending = 1; return 0; } return fresh(); }
  if (is(id, "getPackageManager")) { require(obj == SERVICE, "the Context of the service"); return MANAGER; }
  if (is(id, "getPackageName")) return text("dev.fern.vpntest");
  if (is(id, "getLaunchIntentForPackage")) return LAUNCH;
  require(obj == BUILDER, "a call of the builder");
  if (is(id, "establish")) return bare ? 0 : FILE_OF;
  const char *s = args ? string_of(args[0]) : 0;
  if (is(id, "setMtu")) sprintf(calls + strlen(calls), "setMtu(%d);", (int)args[0]);
  else if (is(id, "allowFamily")) sprintf(calls + strlen(calls), "allowFamily(%d);", (int)args[0]);
  else if (is(id, "setMetered")) sprintf(calls + strlen(calls), "setMetered(%d);", (int)(uint8_t)args[0]);
  else if (is(id, "setConfigureIntent")) { require(args[0] == PENDING, "the button of the settings"); strcat(calls, "settings;"); }
  else if (is(id, "addAddress") || is(id, "addRoute")) sprintf(calls + strlen(calls), "%s(%s/%d);", names[id - 1], s, (int)args[1]);
  else sprintf(calls + strlen(calls), "%s(%s);", names[id - 1], s);
  if (s && !strcmp(s, "gone")) { pending = 1; return 0; }
  if (refuses && is(id, "addRoute")) { pending = 1; return 0; }
  return BUILDER;
}
static uintptr_t made(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  if (args[0] == SERVICE) return BUILDER;
  require(args[0] == ACTIVITY && args[1] == CLASS, "an intent of the class");
  return INTENT;
}
static uint8_t bcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  require(obj == SERVICE, "a question to the service");
  if (is(id, "protect")) { require((int)args[0] == 33, "the socket"); return 1; }
  return is(id, "isAlwaysOn");
}
static int32_t icall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  require(obj == FILE_OF && is(id, "detachFd"), "the descriptor of the interface");
  return 77;
}
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  if (is(id, "prepare")) { require(args[0] == ACTIVITY || args[0] == APP, "a Context"); return allowed ? 0 : ASK; }
  if (is(id, "getActivity")) { require(args[0] == SERVICE && args[2] == LAUNCH && (uint32_t)args[3] == 0x0c000000, "a PendingIntent of the intent that does not change"); return PENDING; }
  require(is(id, "getProperty"), "no property changes");
  const char *key = string_of(args[0]);
  char number[32];
  uintptr_t value = !strcmp(key, "dev.fern.android.lock") ? (uintptr_t)&lock : !live ? 0 : !strcmp(key, "dev.fern.android.loop") ? (uintptr_t)ctx : 0;
  if (!value) return text("");
  snprintf(number, sizeof number, "%lu", (unsigned long)value);
  return text(number);
}
static uintptr_t vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "startActivityForResult")) { require(obj == ACTIVITY && args[0] == ASK && (int)args[1] == 9, "the question of Android"); strcat(calls, "ask;"); return 0; }
  require(is(id, "stopSelf") && obj == SERVICE, "stopSelf of the service");
  strcat(calls, "stopSelf;");
  return 0;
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
  int32_t (*on_start)(uintptr_t, uintptr_t) = dlsym(lib, "on_start");
  void (*on_revoke)(uintptr_t) = dlsym(lib, "on_revoke");
  void (*on_destroy)(uintptr_t) = dlsym(lib, "on_destroy");
  void (*on_result)(uintptr_t, int32_t) = dlsym(lib, "on_result");
  int32_t (*ask)(uintptr_t) = dlsym(lib, "ask");
  int32_t (*named)(uintptr_t, int32_t, uintptr_t) = dlsym(lib, "named");
  int32_t (*begin)(uintptr_t) = dlsym(lib, "begin");
  int32_t (*open_it)(uintptr_t, uintptr_t, int32_t) = dlsym(lib, "open");
  void (*close_it)(uintptr_t, uintptr_t) = dlsym(lib, "close");
  int32_t (*guard)(uintptr_t, uintptr_t) = dlsym(lib, "guard");
  int32_t (*echo)(int32_t, int32_t) = dlsym(lib, "echo");
  int32_t (*too_long)(int32_t) = dlsym(lib, "too_long");
  void (*shut)(int32_t) = dlsym(lib, "shut");
  int64_t (*uptime)(void) = dlsym(lib, "uptime");
  require(echo && too_long && shut && uptime && on_start && on_revoke && on_destroy && on_result && ask && named && begin && open_it && close_it && guard, "the entries");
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
  table[31] = (uintptr_t)class_of;
  table[30] = (uintptr_t)made;
  table[33] = (uintptr_t)member;
  table[36] = (uintptr_t)object;
  table[39] = (uintptr_t)bcall;
  table[51] = (uintptr_t)icall;
  table[63] = (uintptr_t)vcall;
  table[113] = (uintptr_t)member;
  table[116] = (uintptr_t)static_object;
  table[163] = (uintptr_t)new_string;
  table[168] = (uintptr_t)utf_length;
  table[169] = (uintptr_t)utf_chars;
  table[170] = (uintptr_t)utf_release;
  env = (uintptr_t)table;
  uintptr_t e = (uintptr_t)&env;
  // The pipes, the JNIEnv and the hold of the Context.
  int *fds = (int *)ctx, *held = (int *)ctx + 58;
  static uintptr_t activity[10] = {[3] = ACTIVITY};
  ctx[2] = (uintptr_t)activity;
  ctx[21] = APP;
  ctx[4] = e;
  require(pipe(fds) == 0 && pipe(fds + 2) == 0, "the pipes of the loop");
  pthread_t thread;
  require(pthread_create(&thread, 0, loop, 0) == 0, "the thread of the loop");
  live = 1;
  uintptr_t c = (uintptr_t)ctx;

  require(ask(c) == 2, "a question to the person");
  called("ask;", "prepare starts the intent of Android");
  on_result(e, -1);
  expect("104;", "the answer goes to the loop");
  require(named(c, last.kind, last.arg) == 1, "the person allowed the VPN");
  on_result(e, 0);
  require(named(c, last.kind, last.arg) == 2, "the person refused the VPN");
  seen[0] = 0;
  ctx[2] = 0;
  require(ask(c) == 3, "no question with no activity");
  allowed = 1;
  require(ask(c) == 1 && frames == 0 && globals == 0, "the app has the consent");
  ctx[2] = (uintptr_t)activity;
  called("", "no second question");

  require(begin(c) == 1, "the service starts");
  refuses = 1;
  require(begin(c) == 0 && !pending, "Android refuses the service of an app in the background");
  refuses = 0;
  called("startService;startService;", "the intent of the service");

  require(on_start(e, SERVICE) == 1 && *held == 128 && globals == 1, "onStartCommand holds the loop and one reference, and the service is sticky");
  expect("105;", "onStartCommand sends Started");
  require(last.arg == SERVICE, "the event has the service");

  const char *parts = "setSession(Home);setMtu(1420);addAddress(10.0.0.2/32);addRoute(0.0.0.0/0);addRoute(::/0);addDnsServer(10.0.0.1);addSearchDomain(lan);";
  char want[1024];
  require(open_it(c, SERVICE, 0) == 77 && !pending, "the descriptor of the interface");
  sprintf(want, "%saddDisallowedApplication(gone);addDisallowedApplication(c.d);setMetered(0);settings;", parts);
  called(want, "a tunnel for each app but two, one of which the phone does not have");
  older = 1;
  require(open_it(c, SERVICE, 1) == 77, "an interface below API level 29");
  sprintf(want, "%sallowFamily(2);allowFamily(10);addAllowedApplication(a.b);settings;", parts);
  called(want, "a tunnel for one app, with both families outside it");
  require(guard(c, SERVICE) == 1, "protect, and no settings below API level 29");
  older = 0;
  require(guard(c, SERVICE) == 3, "a VPN that is always on, with no lockdown");
  bare = 1;
  require(open_it(c, SERVICE, 0) == -1, "no interface without the consent");
  bare = 0, refuses = 1;
  require(open_it(c, SERVICE, 0) == -1 && !pending, "no interface with a wrong route");
  refuses = 0, calls[0] = 0;
  require(frames == 0 && globals == 1, "establish leaves no reference");

  on_revoke(e);
  expect("106;", "onRevoke sends Revoked");
  require(named(c, 106, 0) == 4, "the event of onRevoke");
  close_it(c, SERVICE);
  called("stopSelf;", "stop ends the service");
  require(named(c, 105, SERVICE) == 3 && globals == 0, "release deletes the reference");
  require(named(c, 107, 0) == 5 && named(c, 103, 0) == 0 && named(c, 108, 0) == 0, "the events of the module only");

  *held |= 1;
  on_destroy(e);
  require(*held == 1 && globals == 0 && frames == 0, "onDestroy lets go the bit of the VPN only");
  expect("107;0;", "onDestroy sends Ended, and wakes the loop");

  // A pair of datagram sockets in the place of the interface.
  int pair[2];
  require(socketpair(AF_UNIX, SOCK_DGRAM | SOCK_NONBLOCK, 0, pair) == 0, "the interface");
  require(echo(pair[1], 1420) == 0, "no packet waits");
  for (int n = 1400; n <= 1420; n++) {
    uint8_t out[1420], in[1500];
    for (int k = 0; k < n; k++) out[k] = (uint8_t)(k * 7 + n);
    require(write(pair[0], out, n) == n && echo(pair[1], 1420) == n, "a packet of the phone");
    require(read(pair[0], in, sizeof in) == n, "a packet for the phone");
    for (int k = 0; k < n; k++) require(in[k] == (uint8_t)(out[k] + 1), "the bytes of the packet");
  }
  require(too_long(pair[1]) == 0 && read(pair[0], &pair, 1) < 0, "no packet that is too long");
  shut(pair[1]);
  require(echo(pair[1], 1420) == -2, "a descriptor that is closed");
  struct timespec now;
  clock_gettime(CLOCK_BOOTTIME, &now);
  int64_t ms = now.tv_sec * 1000LL + now.tv_nsec / 1000000, got = uptime();
  require(got >= ms - 1000 && got <= ms + 1000, "the time since the start");

  live = 0;
  on_revoke(e);
  on_result(e, -1);
  require(seen[0] == 0, "an event with no loop does nothing");
  return 0;
}
`
	androidJNIMockCheck(t, src, "on_start,on_revoke,on_destroy,on_result,ask,named,begin,open,close,guard,echo,too_long,shut,uptime", check)
}
