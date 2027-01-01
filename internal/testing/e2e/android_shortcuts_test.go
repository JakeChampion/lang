package e2e

import "testing"

func TestAndroidLauncherShortcuts(t *testing.T) {
	const src = `import "std/android";
import "std/android/shortcuts";
pub function publish(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let items = [shortcuts.Shortcut { id: "a", label: "A", action: "play" }, shortcuts.Shortcut { id: "b", label: "B", action: "open" }];
  return if (shortcuts.set(ctx, items)) { 1 } else { 0 };
}
pub function pin(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let item = shortcuts.Shortcut { id: "p", label: "Pin", action: "play" };
  return if (shortcuts.pin(ctx, item)) { 1 } else { 0 };
}
`
	const check = `
#include <assert.h>
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

static int frames, globals, added, published, accept_list = 1, accept_item = 1;
static int pin_available = 1, accept_pin = 1, pinned, pending;
static int push(uintptr_t e, int n) { frames++; assert(frames <= 2); return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { assert(frames > 0); frames--; return 0; }
static uintptr_t exception(uintptr_t e) { return pending; }
static void clear(uintptr_t e) { pending = 0; }
static uintptr_t find(uintptr_t e, const char *s) { assert(frames); return 1; }
static uintptr_t global(uintptr_t e, uintptr_t ref) { globals++; return ref; }
static void release(uintptr_t e, uintptr_t ref) { assert(globals); globals--; }
static void local(uintptr_t e, uintptr_t ref) {}
static const char *methods[] = {"<init>", "getComponentName", "setIntent", "getSystemService",
  "setComponent", "build", "setShortLabel", "setDynamicShortcuts", "add"};
static uintptr_t method(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  if (!strcmp(name, "requestPinShortcut")) {
    assert(!strcmp(sig, "(Landroid/content/pm/ShortcutInfo;Landroid/content/IntentSender;)Z"));
    if (!pin_available) { pending = 600; return 0; }
    return (uintptr_t)"requestPinShortcut";
  }
  for (int i=0; i<sizeof(methods)/sizeof(*methods); i++) if (!strcmp(methods[i],name)) return (uintptr_t)methods[i];
  abort();
}
static uintptr_t construct(uintptr_t e, uintptr_t cls, uintptr_t id, const uintptr_t *args) { return 300; }
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) { return 300; }
static uintptr_t boolean(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  if (!strcmp((const char *)id, "add")) { assert(frames == 2); added++; return 0x100 | accept_item; }
  if (!strcmp((const char *)id, "requestPinShortcut")) {
    assert(frames == 1 && obj == 300 && args[0] == 300 && args[1] == 0);
    pinned++; return 0x100 | accept_pin;
  }
  assert(!strcmp((const char *)id,"setDynamicShortcuts") && frames == 1);
  published++; return 0x100 | accept_list;
}
static uintptr_t string(uintptr_t e, const uint16_t *s, int n) { assert(frames); return 400; }
static void clean(void) { assert(!frames && !globals && !pending); }

int main(int argc, char **argv) {
  void *lib=dlopen(argv[1], RTLD_NOW);
  assert(lib);
  int (*publish)(uintptr_t)=dlsym(lib,"publish"), (*pin)(uintptr_t)=dlsym(lib,"pin");
  assert(publish && pin);
  uintptr_t table[240] = {[6]=(uintptr_t)find, [15]=(uintptr_t)exception, [17]=(uintptr_t)clear, [19]=(uintptr_t)push,
    [20]=(uintptr_t)pop, [21]=(uintptr_t)global, [22]=(uintptr_t)release, [23]=(uintptr_t)local,
    [30]=(uintptr_t)construct, [33]=(uintptr_t)method, [36]=(uintptr_t)object, [39]=(uintptr_t)boolean,
    [163]=(uintptr_t)string};
  uintptr_t activity[10] = {[3]=100}, env=(uintptr_t)table, ctx[40] = {[2]=(uintptr_t)activity, [4]=(uintptr_t)&env};
  assert(pin((uintptr_t)ctx) && pinned == 1); clean();
  accept_pin = 0;
  assert(!pin((uintptr_t)ctx) && pinned == 2); clean();
  pin_available = 0;
  assert(!pin((uintptr_t)ctx) && pinned == 2); clean();
  assert(publish((uintptr_t)ctx) && added==2 && published==1); clean();
  accept_list=0;
  assert(!publish((uintptr_t)ctx) && added==4 && published==2); clean();
  accept_item=0;
  assert(!publish((uintptr_t)ctx) && added==5 && published==2); clean();
  return 0;
}
`
	androidJNIMockCheck(t, src, "publish,pin", check)
}
