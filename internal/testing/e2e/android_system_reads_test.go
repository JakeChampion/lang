package e2e

import "testing"

// density, screen_dp, night_mode, rtl_layout and battery_saver of std/android read the
// system through the Context of the loop: the activity, or the Application
// when the loop has no activity. Each one gives its default when the Java
// call throws, and leaves no local reference and no exception.
func TestAndroidSystemReads(t *testing.T) {
	const src = `import "std/android";
pub function dpi(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return android.density(ctx);
}
pub function screen(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let (wide, high) = android.screen_dp(ctx);
  return wide * 10000 + high;
}
pub function dark(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return if (android.night_mode(ctx)) { 1 } else { 0 };
}
pub function rtl(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return if (android.rtl_layout(ctx)) { 1 } else { 0 };
}
pub function saver(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return if (android.battery_saver(ctx)) { 1 } else { 0 };
}
`
	const check = androidBindingsMock + `
enum { APPLICATION = 150, RESOURCES = 200, CONFIGURATION = 300, POWER = 400 };
static uintptr_t owner = ACTIVITY, power = POWER;
static int32_t dots = 440, mode = 0x21, direction = 1;
static int saving = 1, throws;
static uintptr_t get(uintptr_t obj, const char *name, const uintptr_t *args) {
  if (throws) { pending = 1; return 0; }
  if (!strcmp(name, "getResources")) { assert(obj == owner); return RESOURCES; }
  if (!strcmp(name, "getSystemService")) { assert(obj == owner && !strcmp(text(args[0]), "power")); return power; }
  assert(!strcmp(name, "getConfiguration") && obj == RESOURCES);
  return CONFIGURATION;
}
static int32_t field_of(uintptr_t obj, const char *name) {
  assert(obj == CONFIGURATION);
  if (!strcmp(name, "densityDpi")) return dots;
  if (!strcmp(name, "screenWidthDp")) return 946;
  if (!strcmp(name, "screenHeightDp")) return 425;
  assert(!strcmp(name, "uiMode"));
  return mode;
}
static int32_t direction_of(uintptr_t obj, const char *name, const uintptr_t *args) {
  assert(obj == CONFIGURATION && !strcmp(name, "getLayoutDirection"));
  return direction;
}
static int saving_of(uintptr_t obj, const char *name, const uintptr_t *args) {
  assert(obj == POWER && !strcmp(name, "isPowerSaveMode"));
  return saving;
}
int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  assert(lib);
  int32_t (*dpi)(uintptr_t) = dlsym(lib, "dpi"), (*dark)(uintptr_t) = dlsym(lib, "dark");
  int32_t (*rtl)(uintptr_t) = dlsym(lib, "rtl"), (*saver)(uintptr_t) = dlsym(lib, "saver");
  int32_t (*screen)(uintptr_t) = dlsym(lib, "screen");
  assert(dpi && dark && rtl && saver && screen);
  uintptr_t ctx = mock_ctx();
  on_object = get; on_int_field = field_of; on_int = direction_of; on_boolean = saving_of;
  for (int alone = 0; alone < 2; alone++) {
    if (alone) {
      // A loop that never had an activity: the Application is its Context.
      context[2] = 0;
      context[21] = APPLICATION;
      owner = APPLICATION;
    }
    dots = 440; mode = 0x21; direction = 1; saving = 1; power = POWER;
    assert(dpi(ctx) == 440); clean();
    assert(screen(ctx) == 9460425); clean();
    assert(dark(ctx) == 1); clean();
    assert(rtl(ctx) == 1); clean();
    assert(saver(ctx) == 1); clean();
    // An undefined density is the density of one pixel for each dp. The
    // night bits of uiMode are apart from the type of the device.
    dots = 0; mode = 0x11; direction = 0; saving = 0;
    assert(dpi(ctx) == 160); clean();
    assert(dark(ctx) == 0); clean();
    assert(rtl(ctx) == 0); clean();
    assert(saver(ctx) == 0); clean();
    mode = 0x24;
    assert(dark(ctx) == 1); clean();
    // A device with no PowerManager has no battery saver.
    saving = 1; power = 0;
    assert(saver(ctx) == 0); clean();
    // A call that throws gives the default, and no exception stays.
    dots = 440; mode = 0x21; direction = 1; power = POWER; throws = 1;
    assert(dpi(ctx) == 160); clean();
    assert(screen(ctx) == 0); clean();
    assert(dark(ctx) == 0); clean();
    assert(rtl(ctx) == 0); clean();
    assert(saver(ctx) == 0); clean();
    throws = 0;
  }
  return 0;
}
`
	androidJNIMockCheck(t, src, "dpi,screen,dark,rtl,saver", check)
}
