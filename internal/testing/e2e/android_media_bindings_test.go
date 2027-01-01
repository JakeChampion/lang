package e2e

import "testing"

func TestAndroidMediaBindings(t *testing.T) {
	const src = `import "std/android";
import "std/android/media";
import "std/jni";
pub function locate(e: usize): usize { return media.audio_uri(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(100 as usize) }, "/music/test").raw(); }
pub function write_file(e: usize): bool { return media.write(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(100 as usize) }, "/music/test", [1 as u8, 2 as u8]); }
pub function ask(raw: usize): bool { let ctx = unsafe { android.app_from_raw(raw) }; return media.ask_write(ctx, "/music/test"); }
pub function keep(e: usize, kind: i32): bool {
  let dirs = ["Download/Rides/", "Pictures/Rides/", "Movies/Rides/", "Podcasts/Rides/", "Documents/Rides/"];
  return media.save(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(100 as usize) }, "ride.csv", "text/csv", dirs[kind], [1 as u8, 2 as u8]);
}
pub function give(raw: usize): bool { let ctx = unsafe { android.app_from_raw(raw) }; return media.share(ctx, "ride.csv", "text/csv", "Download/Rides/", [1 as u8, 2 as u8]); }
`
	const check = `#include <assert.h>
#include <dlfcn.h>
#include <stdint.h>
#include <string.h>

static int frames, globals, pending, missing_request, found = 1;
static int cursors, streams, writes, dialogs, copy_failure;
static int puts, inserts, deletes, shares, refuse_insert;
static uintptr_t base;
// A class of a collection has its own reference, so the test can tell which
// collection got the file.
static const char *collections[] = {"android/provider/MediaStore$Downloads","android/provider/MediaStore$Images$Media",
  "android/provider/MediaStore$Video$Media","android/provider/MediaStore$Audio$Media","android/provider/MediaStore$Files"};
static const char *fail;
static uintptr_t push(uintptr_t e, int capacity) { assert(!frames); frames++; return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) {
  assert(frames == 1 && !globals && !pending); frames--; return keep ? keep + 1 : 0;
}
static uintptr_t find(uintptr_t e, const char *name) {
  assert(frames && !pending);
  for (unsigned i=0; i<sizeof(collections)/sizeof(*collections); i++)
    if (!strcmp(name,collections[i])) return 10 + i;
  return 1;
}
static uintptr_t global(uintptr_t e, uintptr_t ref) { globals++; return ref; }
static void release(uintptr_t e, uintptr_t ref) { assert(globals); globals--; }
static void drop(uintptr_t e, uintptr_t ref) {}
static uintptr_t exception(uintptr_t e) { return pending; }
static void clear(uintptr_t e) { pending = 0; }
static uintptr_t class_of(uintptr_t e, uintptr_t obj) { assert(obj); return 1; }
static const char *methods[] = {"getContentResolver","getContentUri","query","moveToFirst","getLong","close",
  "withAppendedId","singletonList","createWriteRequest","getIntentSender","startIntentSenderForResult",
  "openOutputStream","write","toString","getCause","<init>","put","insert","delete","setType","putExtra",
  "addFlags","createChooser","startActivity"};
static uintptr_t method(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  if (missing_request && !strcmp(name,"createWriteRequest")) { pending = 1; return 0; }
  for (unsigned i=0; i<sizeof(methods)/sizeof(*methods); i++)
    if (!strcmp(name,methods[i])) return (uintptr_t)methods[i];
  assert(0); return 0;
}
static uintptr_t invoke(uintptr_t e, uintptr_t obj, const char *name, const uintptr_t *args) {
  assert(frames && globals && obj && !pending);
  if (fail && !strcmp(name,fail)) { pending = 1; return 0; }
  if (!strcmp(name,"query")) { assert(args[0] && args[1] && args[2] && args[3] && !args[4]); return 201; }
  if (!strcmp(name,"moveToFirst")) return 0x100 | found;
  if (!strcmp(name,"getLong")) { assert(!args[0]); return 0x100000003ULL; }
  if (!strcmp(name,"withAppendedId")) { assert(args[1] == 0x100000003ULL); return 300; }
  if (!strcmp(name,"openOutputStream")) { assert(args[0] == 300); return 202; }
  if (!strcmp(name,"close")) { if (obj == 201) cursors++; else { assert(obj == 202); streams++; } }
  if (!strcmp(name,"write")) { assert(obj == 202 && args[1] == 0 && args[2] == 2); writes++; }
  if (!strcmp(name,"startIntentSenderForResult")) { assert(args[1] == 7301 && !args[2]); dialogs++; }
  if (!strcmp(name,"toString") || !strcmp(name,"getCause")) return 0;
  if (!strcmp(name,"getContentUri") && obj >= 10) return 230 + obj;
  if (!strcmp(name,"<init>")) return 220;
  if (!strcmp(name,"put")) { assert(obj == 220 && args[0] && args[1]); puts++; }
  if (!strcmp(name,"insert")) {
    assert(args[0] >= 240 && args[1] == 220 && puts % 3 == 0);
    base = args[0];
    if (refuse_insert) return 0;
    inserts++; return 300;
  }
  if (!strcmp(name,"delete")) { assert(args[0] == 300 && !args[1] && !args[2]); deletes++; return 1; }
  if (!strcmp(name,"putExtra")) { assert(obj == 220 && args[1] == 300); return 220; }
  if (!strcmp(name,"addFlags")) { assert(obj == 220 && args[0] == 1); return 220; }
  if (!strcmp(name,"setType")) return 220;
  if (!strcmp(name,"createChooser")) { assert(args[0] == 220 && !args[1]); return 221; }
  if (!strcmp(name,"startActivity")) { assert(obj == 100 && args[0] == 221); shares++; }
  return 200;
}
static uintptr_t string(uintptr_t e, const uint16_t *s, int n) { return 200; }
static uintptr_t array(uintptr_t e, int n, uintptr_t cls, uintptr_t first) { assert(n == 1 && first); return 210; }
static uintptr_t bytes(uintptr_t e, int n) { assert(n == 2); return 211; }
static void region(uintptr_t e, uintptr_t array, int start, int n, const uint8_t *data) {
  assert(array == 211 && !start && n == 2 && data[0] == 1 && data[1] == 2);
  pending = copy_failure;
}
int main(int argc, char **argv) {
  void *lib=dlopen(argv[1], RTLD_NOW); assert(lib);
  uintptr_t (*locate)(uintptr_t)=dlsym(lib,"locate");
  int (*write_file)(uintptr_t)=dlsym(lib,"write_file"), (*ask)(uintptr_t)=dlsym(lib,"ask");
  int (*keep)(uintptr_t, int)=dlsym(lib,"keep"), (*give)(uintptr_t)=dlsym(lib,"give");
  assert(locate && write_file && ask && keep && give);
  uintptr_t table[240] = {[6]=(uintptr_t)find,[15]=(uintptr_t)exception,[17]=(uintptr_t)clear,
    [19]=(uintptr_t)push,[20]=(uintptr_t)pop,[21]=(uintptr_t)global,[22]=(uintptr_t)release,[23]=(uintptr_t)drop,
    [30]=(uintptr_t)invoke,[31]=(uintptr_t)class_of,[33]=(uintptr_t)method,[36]=(uintptr_t)invoke,[39]=(uintptr_t)invoke,
    [51]=(uintptr_t)invoke,[54]=(uintptr_t)invoke,
    [63]=(uintptr_t)invoke,[113]=(uintptr_t)method,[116]=(uintptr_t)invoke,[163]=(uintptr_t)string,
    [172]=(uintptr_t)array,[176]=(uintptr_t)bytes,[208]=(uintptr_t)region};
  uintptr_t env=(uintptr_t)table, e=(uintptr_t)&env, activity[10]={[3]=100}, ctx[40]={[2]=(uintptr_t)activity,[4]=e,[23]=29};
  missing_request=1;
  assert(!ask((uintptr_t)ctx) && locate(e) == 301 && cursors == 1);
  found=0; assert(!locate(e) && cursors == 2);
  found=1; fail="getLong"; assert(!locate(e) && cursors == 3); fail=0;
  assert(write_file(e) && streams == 1 && writes == 1);
  copy_failure=1; assert(!write_file(e) && streams == 2 && writes == 1); copy_failure=0;
  fail="write"; assert(!write_file(e) && streams == 3 && writes == 1); fail=0;
  ctx[23]=30; missing_request=0; assert(ask((uintptr_t)ctx) && dialogs == 1);
  // Each folder goes to its collection: the downloads, the images, the
  // video, the audio and the files.
  for (int kind=0; kind<5; kind++) {
    assert(keep(e, kind) && base == 240 + kind && inserts == kind + 1 && streams == 4 + kind && writes == 2 + kind);
  }
  assert(puts == 15 && !deletes);
  // A file that does not get all its bytes goes away.
  copy_failure=1; assert(!keep(e, 0) && inserts == 6 && deletes == 1); copy_failure=0;
  fail="write"; assert(!keep(e, 0) && inserts == 7 && deletes == 2); fail=0;
  refuse_insert=1; assert(!keep(e, 0) && inserts == 7 && deletes == 2 && !give((uintptr_t)ctx) && !shares); refuse_insert=0;
  assert(give((uintptr_t)ctx) && shares == 1 && inserts == 8 && base == 240 && deletes == 2);
  fail="startActivity"; assert(!give((uintptr_t)ctx) && shares == 1); fail=0;
  assert(!globals && !frames && !pending);
  return 0;
}
`
	androidJNIMockCheck(t, src, "locate,write_file,ask,keep,give", check)
}
