package e2e

import "testing"

// translucent of std/android gives the activity a window format with an
// alpha, WINDOW_FORMAT_RGBA_8888, and the opaque format that NativeActivity
// starts with, WINDOW_FORMAT_RGB_565. A loop with no activity sets no format.
func TestAndroidTranslucent(t *testing.T) {
	const src = `import "std/android";
pub function translucent(raw: usize, on: i32): () {
  let ctx = unsafe { android.app_from_raw(raw) };
  android.translucent(ctx, on != 0);
}
`
	const defined = `
#include <stdint.h>
static void *format_activity;
static int formats[4], format_count;
void ANativeActivity_setWindowFormat(void *activity, int32_t format) {
  format_activity = activity;
  if (format_count < 4) formats[format_count] = format;
  format_count++;
}
void *probe_format_activity(void) { return format_activity; }
int probe_format(int i) { return i < 0 ? format_count : formats[i]; }
`
	const check = androidBindingsMock + `
int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  assert(lib);
  void (*translucent)(uintptr_t, int32_t) = dlsym(lib, "translucent");
  assert(translucent);
  void *android = dlopen("libandroid.so", RTLD_NOW);
  assert(android);
  int (*format)(int) = dlsym(android, "probe_format");
  void *(*format_activity)(void) = dlsym(android, "probe_format_activity");
  assert(format && format_activity);
  uintptr_t ctx = mock_ctx();
  translucent(ctx, 1);
  clean();
  translucent(ctx, 0);
  clean();
  assert(format(-1) == 2 && format(0) == 1 && format(1) == 4);
  assert(format_activity() == (void *)activity);
  context[2] = 0;
  translucent(ctx, 1);
  clean();
  assert(format(-1) == 2);
  return 0;
}
`
	androidMockCheck(t, src, "translucent", check, defined)
}
