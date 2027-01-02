package e2e

import "testing"

// std/android/geocoder on a fake JNI. find gives the question and a listener to
// the service, and the number of the question is the hash code of that listener.
// The listener sends its answer to the live loop, and event decodes it. A phone
// below API level 33, one with no service and an error of Java give None.
func TestAndroidGeocoder(t *testing.T) {
	const src = `import "std/android";
import "std/android/geocoder";
import "std/f64";
import "std/option";

pub function ask(raw: usize, close: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let near = if close == 1 { Some(geocoder.around(89.9, 10.0, 0.5)) } else { None };
  geocoder.find(ctx, "10 Downing Street", 5, near).unwrap_or(-1)
}

const WANT: string = "77: 51.5034 -0.1276 10|Downing Street|10 x|London|SW1A 2AA|United Kingdom; 1.0000 2.0000 |||Region||Nowhere;";

// The number of the addresses of an answer, or -1 for a wrong one.
pub function decode(kind: i32, arg: usize): i32 {
  let Some(a) = geocoder.event(android.Posted(kind, arg)) else {
    return -2;
  };
  let out = f"{a.id}:";
  for p in a.addresses {
    out = out + " " + p.latitude.to_string_prec(4) + " " + p.longitude.to_string_prec(4) + " " + [p.house, p.street, p.name, p.town, p.postcode, p.country].join("|") + ";";
  }
  if out == WANT || out == "77:" { a.addresses.len() } else { -1 }
}`
	const check = `
#include <dlfcn.h>
#include <poll.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

enum { ACTIVITY = 100, LOADER, CLASS_OF, LISTENER, GEOCODER, LIST, FIRST, SECOND, THIRD, EXCEPTION, STRING = 3000 };
static int frames, globals, pending, nnames, nstrings, asked, boxed, live, present = 1, refuse, broken;
static char names[128][64], strings[256][96], lock_[64];
// The context of the loop. ctx[23] is the API level of the phone.
static uintptr_t ctx[40], env;

static void require(int ok, const char *what) { if (!ok) { fprintf(stderr, "geocoder: %s (frames=%d globals=%d)\n", what, frames, globals); exit(1); } }
static uintptr_t text(const char *s) { require(nstrings < 256 && strlen(s) < 96, "a short string"); strcpy(strings[nstrings], s); return STRING + nstrings++; }
static const char *str(uintptr_t id) { return strings[id - STRING]; }
static int is(uintptr_t id, const char *name) { return !strcmp(names[id - 1], name); }
static uintptr_t find_class(uintptr_t e, const char *name) { return 1; }
static uintptr_t get_class(uintptr_t e, uintptr_t obj) { return 1; }
static uintptr_t member(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  char key[64];
  snprintf(key, sizeof key, "%s%s", name, strstr(sig, "IDDDD") ? "InBox" : "");
  for (int k = 0; k < nnames; k++) if (!strcmp(names[k], key)) return k + 1;
  require(nnames < 128, "too many members");
  strcpy(names[nnames], key);
  return ++nnames;
}
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "getClassLoader")) { require(obj == ACTIVITY, "the loader of the activity"); return LOADER; }
  if (is(id, "loadClass")) { require(obj == LOADER && !strcmp(str(args[0]), "dev.fern.android.Geocoder"), "the class of the listener"); return CLASS_OF; }
  if (is(id, "newInstance")) { require(obj == CLASS_OF, "an object of the listener class"); return LISTENER; }
  if (is(id, "get")) { require(obj == LIST && args[0] < 3, "an address of the list"); return FIRST + args[0]; }
  if (is(id, "toString") || is(id, "getCause")) { require(obj == EXCEPTION, "the exception"); return 0; }
  require(obj >= FIRST && obj <= THIRD, names[id - 1]);
  if (is(id, "getCountryName")) return text(obj == FIRST ? "United Kingdom" : "Nowhere");
  if (obj == THIRD && is(id, "getSubAdminArea")) return text("Region");
  if (obj != FIRST) return 0;
  if (is(id, "getSubThoroughfare")) return text("10");
  if (is(id, "getThoroughfare")) return text("Downing Street");
  if (is(id, "getFeatureName")) return text("10\tx");
  if (is(id, "getLocality")) return 0;
  if (is(id, "getAddressLine")) { require((int32_t)args[0] == 0, "the first line"); return text("10 Downing St, London SW1A 2AA, UK"); }
  require(is(id, "getPostalCode"), names[id - 1]);
  return text("SW1A 2AA");
}
static double real(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  int latitude = is(id, "getLatitude");
  require(latitude || is(id, "getLongitude"), names[id - 1]);
  if (obj == FIRST) return latitude ? 51.5034 : -0.1276;
  require(obj == THIRD, "no place is read for an address that has none");
  return latitude ? 1.0 : 2.0;
}
static uint8_t boolean(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  require(is(id, "hasLatitude") || is(id, "hasLongitude"), names[id - 1]);
  if (broken) pending = 1;
  return obj != SECOND;
}
static int32_t integer(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "size")) { require(obj == LIST, "the size of the list"); return 3; }
  require(is(id, "hashCode") && obj == LISTENER, names[id - 1]);
  return 77;
}
static void vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  require(obj == GEOCODER && !strcmp(str(args[0]), "10 Downing Street") && (int32_t)args[1] == 5, "the question");
  if (is(id, "getFromLocationNameInBox")) {
    double b[4];
    memcpy(b, args + 2, sizeof b);
    require(b[0] == 89.4 && b[1] == 9.5 && b[2] == 90.0 && b[3] == 10.5 && args[6] == LISTENER, "the box and the listener");
    boxed++;
  } else {
    require(is(id, "getFromLocationName") && args[2] == LISTENER, "the listener");
  }
  asked++;
  pending = refuse;
}
static uintptr_t new_object(uintptr_t e, uintptr_t cls, uintptr_t ctor, const uint64_t *args) { require(args[0] == ACTIVITY, "the geocoder of the activity"); return GEOCODER; }
static uint8_t static_bool(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) { require(is(id, "isPresent"), names[id - 1]); return present; }
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  require(is(id, "getProperty"), names[id - 1]);
  if (!live) return 0;
  char number[32];
  snprintf(number, sizeof number, "%lu", !strcmp(str(args[0]), "dev.fern.android.lock") ? (unsigned long)lock_ : (unsigned long)ctx);
  return text(number);
}
static uintptr_t new_string(uintptr_t e, const uint16_t *units, uintptr_t n) {
  char s[96];
  require(n < 96, "a short string");
  for (uintptr_t i = 0; i < n; i++) s[i] = (char)units[i];
  s[n] = 0;
  return text(s);
}
static int32_t utf_length(uintptr_t e, uintptr_t s) { return (int32_t)strlen(str(s)); }
static const char *utf_chars(uintptr_t e, uintptr_t s, uintptr_t copy) { return str(s); }
static void utf_release(uintptr_t e, uintptr_t s, const char *chars) {}
static int32_t push(uintptr_t e, int32_t n) { frames++; return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { require(frames > 0, "the end of a local frame"); frames--; return 0; }
static uintptr_t new_global(uintptr_t e, uintptr_t ref) { globals++; return ref; }
static void delete_global(uintptr_t e, uintptr_t ref) { require(globals > 0, "a global reference deleted twice"); globals--; }
static void delete_local(uintptr_t e, uintptr_t ref) {}
static uintptr_t exception(uintptr_t e) { return pending ? EXCEPTION : 0; }
static void clear(uintptr_t e) { pending = 0; }
static int clean(void) { return !frames && !globals && !pending; }

static int32_t (*decode)(int32_t, uintptr_t);
static int message_fd, reply_fd;
// The addresses of the answer that waits, or -1000 with no message.
static int32_t taken(void) {
  struct pollfd p = { message_fd, POLLIN, 0 };
  struct { int32_t kind; uintptr_t arg; } m;
  if (poll(&p, 1, 0) != 1) return -1000;
  require(read(message_fd, &m, sizeof m) == sizeof m, "a whole message");
  return decode(m.kind, m.arg);
}
static void reply(void) { require(write(reply_fd, "", 1) == 1, "the reply of the loop"); }

int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  if (!lib) { fprintf(stderr, "%s\n", dlerror()); return 2; }
  int32_t (*ask)(uintptr_t, int32_t) = dlsym(lib, "ask");
  decode = dlsym(lib, "decode");
  void (*on_geocode)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "Java_dev_fern_android_Geocoder_onGeocode");
  void (*on_error)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "Java_dev_fern_android_Geocoder_onError");
  require(ask && decode && on_geocode && on_error, "the entries");
  static uintptr_t table[240];
  table[6] = (uintptr_t)find_class;
  table[15] = (uintptr_t)exception;
  table[17] = (uintptr_t)clear;
  table[19] = (uintptr_t)push;
  table[20] = (uintptr_t)pop;
  table[21] = (uintptr_t)new_global;
  table[22] = (uintptr_t)delete_global;
  table[23] = (uintptr_t)delete_local;
  table[30] = (uintptr_t)new_object;
  table[31] = (uintptr_t)get_class;
  table[33] = (uintptr_t)member;
  table[36] = (uintptr_t)object;
  table[39] = (uintptr_t)boolean;
  table[51] = (uintptr_t)integer;
  table[60] = (uintptr_t)real;
  table[63] = (uintptr_t)vcall;
  table[113] = (uintptr_t)member;
  table[116] = (uintptr_t)static_object;
  table[119] = (uintptr_t)static_bool;
  table[163] = (uintptr_t)new_string;
  table[168] = (uintptr_t)utf_length;
  table[169] = (uintptr_t)utf_chars;
  table[170] = (uintptr_t)utf_release;
  env = (uintptr_t)table;
  uintptr_t activity[10] = {0};
  int to_loop[2], from_loop[2];
  require(pipe(to_loop) == 0 && pipe(from_loop) == 0, "the pipes of the loop");
  message_fd = to_loop[0];
  reply_fd = from_loop[1];
  ((int32_t *)ctx)[1] = to_loop[1];
  ((int32_t *)ctx)[2] = from_loop[0];
  activity[3] = ACTIVITY;
  ctx[2] = (uintptr_t)activity;
  ctx[4] = (uintptr_t)&env;
  uintptr_t c = (uintptr_t)ctx, e = (uintptr_t)&env;

  ctx[23] = 32;
  require(ask(c, 0) == -1 && !asked && !nnames && clean(), "no question below API level 33");
  ctx[23] = 33;
  present = 0;
  require(ask(c, 0) == -1 && !asked && clean(), "no question with no service");
  present = 1;
  require(ask(c, 0) == 77 && asked == 1 && !boxed && clean(), "the number of the question");
  require(ask(c, 1) == 77 && asked == 2 && boxed == 1 && clean(), "a question for an area");
  refuse = 1;
  require(ask(c, 0) == -1 && clean(), "an error of Java is no question");

  on_geocode(e, LISTENER, LIST);
  require(taken() == -1000 && clean(), "no event with no live loop");
  live = 1;
  reply(); on_geocode(e, LISTENER, LIST);
  require(taken() == 2 && clean(), "the addresses that have a place");
  reply(); on_error(e, LISTENER, 0);
  require(taken() == 0 && clean(), "an error is an answer with no address");
  broken = 1;
  reply(); on_geocode(e, LISTENER, LIST);
  require(taken() == 0 && clean(), "an address that Java does not give is an answer with no address");
  require(decode(110, 0) == -2, "the event of a different module");
  return 0;
}
`
	androidJNIMockCheck(t, src, "ask,decode", check)
}
