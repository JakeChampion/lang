package e2e

import "testing"

// std/android/network on a fake JNI. start registers an object of the class
// of the app, and keeps two references until stop. A refused registration
// keeps none. owner gives Android the two sides of the connection in order,
// and an error of Java is no owner. event decodes the kinds of the loop.
func TestAndroidNetwork(t *testing.T) {
	const src = `import "std/android";
import "std/android/network";

// The number of the steps that gave what they must.
pub function listen(raw: usize, step: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let Some(n) = network.start(ctx, "dev.fern.vpn.Changes") else {
    return -5;
  };
  let local = network.Side { address: [10u8, 0u8, 0u8, 2u8], port: 4000 };
  let remote = network.Side { address: [0x20u8, 1u8, 13u8, 184u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8], port: 443 };
  let out = if step == 1 { network.owner(ctx, n, 17, local, remote) } else { network.uid(ctx, "dev.fern.zebra") };
  network.stop(ctx, n);
  out
}

pub function kind(kind: i32, arg: i32): i32 {
  match network.event(android.Posted(kind, arg as usize)) {
    Some(network.Offline) => 1,
    Some(network.Wifi) => 2,
    Some(network.Mobile) => 3,
    None => 0,
  }
}
`
	const check = `
#include <assert.h>
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

enum { ACTIVITY=100, LOADER, CLASS, CALLBACK, MANAGER, PACKAGES, EXCEPTION, LOCAL_BYTES, REMOTE_BYTES, LOCAL_IP, REMOTE_IP, LOCAL_SIDE, REMOTE_SIDE };
enum { CLASS_NAME=200, SERVICE_NAME, PACKAGE_NAME };
static const char *methods[] = {"", "getClassLoader", "getPackageManager", "getSystemService", "registerDefaultNetworkCallback",
  "unregisterNetworkCallback", "getConnectionOwnerUid", "hasTransport", "getPackageUid", "newInstance", "loadClass",
  "getByAddress", "<init>", "toString", "getCause"};
enum { GET_LOADER=1, GET_PACKAGES, GET_SERVICE, REGISTER, UNREGISTER, OWNER, TRANSPORT, UID, NEW_INSTANCE, LOAD, BY_ADDRESS, CONSTRUCTOR, TO_STRING, GET_CAUSE };
static int frames, globals, registered, pending, refuse, unknown, arrays;
static uintptr_t find(uintptr_t e, const char *name) { return 1; }
static uintptr_t get_class(uintptr_t e, uintptr_t obj) { assert(obj == EXCEPTION); return 1; }
static uintptr_t method(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  for (int i=1; i<=GET_CAUSE; i++) if (!strcmp(name,methods[i])) return i;
  abort();
}
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  switch (id) {
  case GET_LOADER: assert(obj == ACTIVITY); return LOADER;
  case GET_PACKAGES: assert(obj == ACTIVITY); return PACKAGES;
  case GET_SERVICE: assert(obj == ACTIVITY && args[0] == SERVICE_NAME); return MANAGER;
  case LOAD: assert(obj == LOADER && args[0] == CLASS_NAME); return CLASS;
  case NEW_INSTANCE: assert(obj == CLASS); return CALLBACK;
  case TO_STRING: case GET_CAUSE: assert(obj == EXCEPTION); return 0;
  default: abort();
  }
}
static uintptr_t by_address(uintptr_t e, uintptr_t cls, uintptr_t id, const uintptr_t *args) {
  assert(id == BY_ADDRESS);
  return args[0] == LOCAL_BYTES ? LOCAL_IP : args[0] == REMOTE_BYTES ? REMOTE_IP : (abort(), 0);
}
static uintptr_t construct(uintptr_t e, uintptr_t cls, uintptr_t id, const uintptr_t *args) {
  assert(id == CONSTRUCTOR);
  if (args[0] == LOCAL_IP) { assert((int32_t)args[1] == 4000); return LOCAL_SIDE; }
  assert(args[0] == REMOTE_IP && (int32_t)args[1] == 443);
  return REMOTE_SIDE;
}
static int32_t integer(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  if (id == UID) {
    assert(obj == PACKAGES && args[0] == PACKAGE_NAME && !(int32_t)args[1]);
    pending = unknown;
    return unknown ? 0 : 10042;
  }
  assert(id == OWNER && obj == MANAGER && (int32_t)args[0] == 17 && args[1] == LOCAL_SIDE && args[2] == REMOTE_SIDE);
  pending = unknown;
  return unknown ? 0 : 10007;
}
static uintptr_t void_call(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  assert(obj == MANAGER && args[0] == CALLBACK);
  if (id == REGISTER) { pending = refuse; registered += !refuse; return 0; }
  assert(id == UNREGISTER);
  registered--;
  return 0;
}
static uintptr_t string(uintptr_t e, const uint16_t *s, int n) {
  char buf[80];
  assert(n >= 0 && n < (int)sizeof(buf));
  for (int i=0; i<n; i++) buf[i]=(char)s[i];
  buf[n]=0;
  if (!strcmp(buf,"dev.fern.vpn.Changes")) return CLASS_NAME;
  if (!strcmp(buf,"connectivity")) return SERVICE_NAME;
  assert(!strcmp(buf,"dev.fern.zebra"));
  return PACKAGE_NAME;
}
static uintptr_t bytes(uintptr_t e, int n) { assert(n == (arrays ? 16 : 4)); return arrays++ ? REMOTE_BYTES : LOCAL_BYTES; }
static void fill(uintptr_t e, uintptr_t a, int at, int n, const uint8_t *from) {
  assert(!at && from[0] == (a == LOCAL_BYTES ? 10 : 0x20) && from[n-1] == (a == LOCAL_BYTES ? 2 : 1));
}
static int push(uintptr_t e, int n) { frames++; return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { frames--; return 0; }
static uintptr_t global(uintptr_t e, uintptr_t ref) { globals++; return ref; }
static void release(uintptr_t e, uintptr_t ref) { if (ref) globals--; }
static void local(uintptr_t e, uintptr_t ref) {}
static uintptr_t exception(uintptr_t e) { return pending ? EXCEPTION : 0; }
static void clear(uintptr_t e) { pending=0; }

int main(int argc, char **argv) {
  void *lib=dlopen(argv[1], RTLD_NOW);
  assert(lib);
  int (*run)(uintptr_t,int)=dlsym(lib,"listen");
  int (*kind)(int,int)=dlsym(lib,"kind");
  assert(run && kind);
  uintptr_t table[240] = {[6]=(uintptr_t)find, [15]=(uintptr_t)exception, [17]=(uintptr_t)clear,
    [19]=(uintptr_t)push, [20]=(uintptr_t)pop, [21]=(uintptr_t)global, [22]=(uintptr_t)release,
    [23]=(uintptr_t)local, [30]=(uintptr_t)construct, [31]=(uintptr_t)get_class, [33]=(uintptr_t)method,
    [36]=(uintptr_t)object, [51]=(uintptr_t)integer, [63]=(uintptr_t)void_call, [113]=(uintptr_t)method,
    [116]=(uintptr_t)by_address, [163]=(uintptr_t)string, [176]=(uintptr_t)bytes, [208]=(uintptr_t)fill};
  uintptr_t activity[10] = {[3]=ACTIVITY}, env=(uintptr_t)table, ctx[40] = {[2]=(uintptr_t)activity, [4]=(uintptr_t)&env};
  for (int i=0; i<5; i++) {
    int want[] = {10042, 10007, -1, -1, -5};
    unknown = i == 2 || i == 3; refuse = i == 4; arrays = 0;
    assert(run((uintptr_t)ctx, i % 2) == want[i]);
    assert(!frames && !globals && !registered && !pending);
  }
  assert(kind(108, 0) == 2 && kind(108, 1) == 3 && kind(109, 0) == 1 && kind(107, 0) == 0);
  return 0;
}
`
	androidJNIMockCheck(t, src, "listen,kind", check)
}
