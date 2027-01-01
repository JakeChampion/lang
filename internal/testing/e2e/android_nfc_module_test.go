package e2e

import "testing"

// std/android/nfc calls Java only through its typed bindings. The reader
// keeps one global reference for the adapter, one for the callback object
// and one for each link. Each operation of a link goes to the thread of the
// module as a command, and that thread does the exchange with the tag. Each
// event survives its text form. The reader callback reads what Android
// keeps for a tag in one frame of local references.
func TestAndroidNfcModule(t *testing.T) {
	const src = `import "std/android";
import "std/android/nfc";
import "std/jni";

// 1 when each step of the reader works, or the number of the step that
// fails. ` + "`tag`" + ` is the reference of a tag.
pub function reader(raw: usize, tag: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let Some(a) = nfc.open(ctx) else { return 0; };
  let done = session(ctx, a, nfc.Tag { held: unsafe { jni.global_from_raw(tag) } });
  nfc.shut(ctx, a);
  return done;
}

function session(ctx: android.App, a: nfc.Adapter, t: nfc.Tag): i32 {
  if (!nfc.enabled(ctx, a)) { return 2; }
  if (!nfc.listen(ctx, a, nfc.READ_ALL | nfc.NO_SOUND)) { return 3; }
  let Some(dep) = nfc.link(ctx, t, nfc.IsoDep) else { return 4; };
  if (nfc.link(ctx, t, nfc.NfcV).is_some()) { return 5; }
  if (!nfc.set_timeout(ctx, a, dep, 2000)) { return 6; }
  if (!nfc.transceive(ctx, a, dep, [0u8, 164u8, 4u8, 0u8])) { return 7; }
  if (nfc.write(ctx, a, dep, [1u8]) || nfc.lock(ctx, a, dep)) { return 8; }
  nfc.close(ctx, a, dep);
  let Some(stored) = nfc.link(ctx, t, nfc.Ndef) else { return 9; };
  if (nfc.transceive(ctx, a, stored, [1u8]) || nfc.set_timeout(ctx, a, stored, 5)) { return 10; }
  if (!nfc.write(ctx, a, stored, [208u8, 0u8, 0u8])) { return 11; }
  if (!nfc.lock(ctx, a, stored)) { return 12; }
  nfc.close(ctx, a, stored);
  return 1;
}

function same(ev: nfc.Event): bool {
  let (kind, text) = nfc.encode(ev);
  let Some(back) = nfc.decode(kind, text) else { return false; };
  let (kind2, text2) = nfc.encode(back);
  return kind == kind2 && text == text2;
}

function plain(held: usize): nfc.Seen {
  return nfc.Seen { tag: nfc.Tag { held: unsafe { jni.global_from_raw(held) } }, id: [], techs: [], a: None, b: None, f: None, v: None, dep: None, ultralight: 0, stored: None };
}

function full(): nfc.Seen {
  return nfc.Seen {
    tag: nfc.Tag { held: unsafe { jni.global_from_raw(281474976710655 as usize) } },
    id: [4u8, 161u8, 178u8, 195u8],
    techs: ["IsoDep", "NfcA", "MifareClassic", "Ndef"],
    a: Some(nfc.TypeA { atqa: [68u8, 0u8], sak: 32 }),
    b: Some(nfc.TypeB { application: [], protocol: [1u8] }),
    f: Some(nfc.TypeF { manufacturer: [1u8, 2u8], system: [136u8, 180u8] }),
    v: Some(nfc.TypeV { dsf: -1, flags: 0 }),
    dep: Some(nfc.Dep { historical: [], higher: [] }),
    ultralight: 2,
    stored: Some(nfc.Stored { kind: "a/b\tc", capacity: 137, writable: true, lockable: false, message: [208u8, 0u8, 0u8] }),
  };
}

function fields(): bool {
  let (kind, text) = nfc.encode(nfc.Found(full()));
  let Some(nfc.Found(s)) = nfc.decode(kind, text) else { return false; };
  if (s.tag.held.raw() != 281474976710655 as usize || s.id.len() != 4 || s.id[3] != 195u8 || s.techs.len() != 4 || s.techs[2] != "MifareClassic") { return false; }
  if (!s.has(nfc.IsoDep) || !s.has(nfc.Ndef) || s.has(nfc.NfcV) || s.has(nfc.Ultralight) || s.ultralight != 2) { return false; }
  let Some(a) = s.a else { return false; };
  let Some(b) = s.b else { return false; };
  let Some(v) = s.v else { return false; };
  let Some(d) = s.dep else { return false; };
  let Some(st) = s.stored else { return false; };
  if (a.atqa.len() != 2 || a.atqa[0] != 68u8 || a.sak != 32 || b.application.len() != 0 || b.protocol.len() != 1) { return false; }
  if (v.dsf != -1 || v.flags != 0 || d.historical.len() != 0 || d.higher.len() != 0) { return false; }
  return st.kind == "a/b\tc" && st.capacity == 137 && st.writable && !st.lockable && st.message.len() == 3 && st.message[0] == 208u8;
}

// The number of the first check of the text form that fails, or 0.
pub function codec(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let l = nfc.Link { held: unsafe { jni.global_from_raw(4096 as usize) }, tech: nfc.IsoDep };
  let n = nfc.Link { held: unsafe { jni.global_from_raw(8192 as usize) }, tech: nfc.Formatable };
  let events = [
    nfc.Found(plain(1 as usize)),
    nfc.Found(full()),
    nfc.Answer(l, [144u8, 0u8]),
    nfc.Answer(l, []),
    nfc.Done(n, nfc.Wrote),
    nfc.Done(n, nfc.Formatted),
    nfc.Done(n, nfc.Locked),
    nfc.Failed(l, nfc.Lost),
    nfc.Failed(l, nfc.Refused("java.io.IOException: a\tb/c")),
    nfc.Failed(l, nfc.Refused("")),
  ];
  for k in 0..events.len() {
    if (!same(events[k])) { return k + 1; }
  }
  if (!fields()) { return 20; }
  let (found, found_text) = nfc.encode(nfc.Found(plain(1 as usize)));
  let Some(nfc.Found(p)) = nfc.decode(found, found_text) else { return 21; };
  if (p.a.is_some() || p.dep.is_some() || p.stored.is_some() || p.techs.len() != 0) { return 22; }
  if (nfc.decode(found, found_text + "\tmore").is_some() || nfc.decode(found, "x" + found_text).is_some()) { return 23; }
  let (answer, answer_text) = nfc.encode(nfc.Answer(l, [1u8]));
  if (nfc.decode(answer, "4096\t0\tzz").is_some() || nfc.decode(answer, "4096\t8\t01").is_some() || nfc.decode(answer, "4096\t0").is_some()) { return 24; }
  let (done, done_text) = nfc.encode(nfc.Done(n, nfc.Locked));
  if (nfc.decode(done, "8192\t7\t3").is_some() || nfc.decode(1, done_text).is_some()) { return 25; }
  let (failed, failed_text) = nfc.encode(nfc.Failed(l, nfc.Lost));
  if (nfc.decode(failed, "4096\t0\t0\tmore").is_some() || nfc.decode(failed, "4096\t0\t2\t").is_some() || nfc.decode(failed, "4096\t0\t0").is_some()) { return 26; }
  match (nfc.decode(failed, "4096\t0\t1\ta%09b")) {
    Some(nfc.Failed(_, nfc.Refused(text))) => { if (text != "a\tb") { return 27; } },
    _ => { return 28; }
  }
  if (nfc.IsoDep.name() != "IsoDep" || nfc.Ultralight.name() != "MifareUltralight" || nfc.Formatable.name() != "NdefFormatable") { return 29; }
  return 0;
}`
	const check = `
#include <assert.h>
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

enum { ACTIVITY=100, ADAPTER, LOADER, READER_CLASS, WORK_CLASS, ON_TAG, WORK, THREAD, LOOPER, HANDLER, MESSAGE, TAG, ID,
  TECH_LIST, ISO_DEP, NFC_A, NDEF, NDEF_MESSAGE, MESSAGE_BYTES, ATQA, HISTORICAL, NEW_BYTES, ANSWER_BYTES, MADE_MESSAGE, OBJ,
  EXCEPTION };
enum { ISO_DEP_CLASS=500, NFC_A_CLASS, NDEF_CLASS, THREAD_CLASS, HANDLER_CLASS, NDEF_MESSAGE_CLASS, STRINGS=1000 };
struct sent { int what, arg, n; uint8_t bytes[32]; };

static char log_[16384];
static char *names[200];
static char *strings[200];
static int n_names, n_strings, frames, globals, pending;
static int no_adapter, nfc_off, live, connected, lost, refuse_lock, no_message;
static int flags, timeout, n_sent, obtained_what, obtained_arg, msg_what, msg_arg, obj_n;
static struct sent sent[8];
static uint8_t written[32], obj[32];
static int written_n;

static void require(int ok, const char *what) {
  if (!ok) { fprintf(stderr, "nfc: %s (frames=%d globals=%d)\nlog: %s\n", what, frames, globals, log_); exit(1); }
}
static int has(const char *part) { return strstr(log_, part) != 0; }
static int count(const char *part) {
  int n = 0;
  for (const char *at = strstr(log_, part); at; at = strstr(at + 1, part)) n++;
  return n;
}
static uintptr_t text(const char *s) {
  for (int i = 0; i < n_strings; i++) if (!strcmp(strings[i], s)) return STRINGS + i;
  assert(n_strings < 200);
  strings[n_strings] = strdup(s);
  return STRINGS + n_strings++;
}
static const char *string_of(uintptr_t s) { assert(s >= STRINGS && s < STRINGS + (uintptr_t)n_strings); return strings[s - STRINGS]; }
static uintptr_t new_string(uintptr_t e, const uint16_t *units, uintptr_t n) {
  char buf[128];
  assert(n < sizeof(buf));
  for (uintptr_t i = 0; i < n; i++) buf[i] = (char)units[i];
  buf[n] = 0;
  return text(buf);
}
static int32_t utf_length(uintptr_t e, uintptr_t s) { return (int32_t)strlen(string_of(s)); }
static const char *utf_chars(uintptr_t e, uintptr_t s, uintptr_t copy) { return string_of(s); }
static void utf_release(uintptr_t e, uintptr_t s, const char *chars) {}

static uintptr_t find(uintptr_t e, const char *name) {
  if (!strcmp(name, "android/nfc/tech/IsoDep")) return ISO_DEP_CLASS;
  if (!strcmp(name, "android/nfc/tech/NfcA")) return NFC_A_CLASS;
  if (!strcmp(name, "android/nfc/tech/Ndef")) return NDEF_CLASS;
  if (!strcmp(name, "android/os/HandlerThread")) return THREAD_CLASS;
  if (!strcmp(name, "android/os/Handler")) return HANDLER_CLASS;
  if (!strcmp(name, "android/nfc/NdefMessage")) return NDEF_MESSAGE_CLASS;
  return 1;
}
static uintptr_t get_class(uintptr_t e, uintptr_t obj) { assert(obj == EXCEPTION); return 1; }
static uintptr_t member(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  for (int i = 0; i < n_names; i++) if (!strcmp(names[i], name)) return i + 1;
  assert(n_names < 200);
  names[n_names] = strdup(name);
  return ++n_names;
}
static const char *called(uintptr_t id, uintptr_t obj) {
  assert(id >= 1 && id <= (uintptr_t)n_names);
  char line[96];
  snprintf(line, sizeof(line), "%s@%d;", names[id - 1], (int)obj);
  assert(strlen(log_) + strlen(line) < sizeof(log_));
  strcat(log_, line);
  return names[id - 1];
}
static int is(const char *name, const char *want) { return !strcmp(name, want); }
static int is_link(uintptr_t obj) { return obj == ISO_DEP || obj == NDEF; }

static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  const char *name = called(id, obj);
  if (is(name, "getClassLoader")) { assert(obj == ACTIVITY); return LOADER; }
  if (is(name, "loadClass")) { assert(obj == LOADER); return !strcmp(string_of(args[0]), "dev.fern.android.NfcReader") ? READER_CLASS : WORK_CLASS; }
  if (is(name, "newInstance")) { assert(obj == READER_CLASS || obj == WORK_CLASS); return obj == READER_CLASS ? ON_TAG : WORK; }
  if (is(name, "getLooper")) { assert(obj == THREAD || obj == HANDLER); return LOOPER; }
  if (is(name, "obtainMessage")) { assert(obj == HANDLER && args[2] == 0 && args[3] == NEW_BYTES); obtained_what = (int)args[0]; obtained_arg = (int)args[1]; return MESSAGE; }
  if (is(name, "getId")) { assert(obj == TAG); return ID; }
  if (is(name, "getTechList")) { assert(obj == TAG); return TECH_LIST; }
  if (is(name, "getAtqa")) { assert(obj == NFC_A); return ATQA; }
  if (is(name, "getHistoricalBytes")) { assert(obj == ISO_DEP); return HISTORICAL; }
  if (is(name, "getHiLayerResponse")) { assert(obj == ISO_DEP); return 0; }
  if (is(name, "getCachedNdefMessage")) { assert(obj == NDEF); return no_message ? 0 : NDEF_MESSAGE; }
  if (is(name, "toByteArray")) { assert(obj == NDEF_MESSAGE); return MESSAGE_BYTES; }
  if (is(name, "getType")) { assert(obj == NDEF); return text("org.nfcforum.ndef.type2"); }
  if (is(name, "transceive")) {
    assert(obj == ISO_DEP && args[0] == NEW_BYTES && connected);
    if (lost) { pending = 1; return 0; }
    return ANSWER_BYTES;
  }
  if (is(name, "toString") || is(name, "getCause")) { assert(obj == EXCEPTION); return 0; }
  fprintf(stderr, "nfc: no object method %s\n", name);
  abort();
}
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uintptr_t *args) {
  const char *name = called(id, cls);
  if (is(name, "getProperty")) {
    if (!strcmp(string_of(args[0]), "dev.fern.android.loop")) return live ? text("4096") : 0;
    return 0;
  }
  if (is(name, "getDefaultAdapter")) { assert(args[0] == ACTIVITY); return no_adapter ? 0 : ADAPTER; }
  assert(is(name, "get") && args[0] == TAG);
  return cls == ISO_DEP_CLASS ? ISO_DEP : cls == NFC_A_CLASS ? NFC_A : cls == NDEF_CLASS ? NDEF : 0;
}
static uintptr_t construct(uintptr_t e, uintptr_t cls, uintptr_t id, const uintptr_t *args) {
  if (cls == THREAD_CLASS) { assert(!strcmp(string_of(args[0]), "fern-nfc")); strcat(log_, "thread;"); return THREAD; }
  if (cls == HANDLER_CLASS) { assert(args[0] == LOOPER && args[1] == WORK); return HANDLER; }
  assert(cls == NDEF_MESSAGE_CLASS && args[0] == NEW_BYTES);
  strcat(log_, "message;");
  return MADE_MESSAGE;
}
static uintptr_t boolean(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  const char *name = called(id, obj);
  if (is(name, "isEnabled")) { assert(obj == ADAPTER); return !nfc_off; }
  if (is(name, "isConnected")) { assert(is_link(obj)); return connected; }
  if (is(name, "makeReadOnly")) { assert(obj == NDEF && connected); return !refuse_lock; }
  assert(obj == NDEF && (is(name, "isWritable") || is(name, "canMakeReadOnly")));
  return is(name, "isWritable");
}
static uintptr_t short_call(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  assert(is(called(id, obj), "getSak") && obj == NFC_A);
  return 0x20;
}
static uintptr_t integer(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  assert(is(called(id, obj), "getMaxSize") && obj == NDEF);
  return 137;
}
static uintptr_t void_call(uintptr_t e, uintptr_t obj, uintptr_t id, const uintptr_t *args) {
  const char *name = called(id, obj);
  if (is(name, "enableReaderMode")) { assert(obj == ADAPTER && args[0] == ACTIVITY && args[1] == ON_TAG && args[3] == 0); flags = (int)args[2]; return 0; }
  if (is(name, "disableReaderMode")) { assert(obj == ADAPTER && args[0] == ACTIVITY); return 0; }
  if (is(name, "start")) { assert(obj == THREAD); return 0; }
  if (is(name, "quitSafely")) { assert(obj == LOOPER); return 0; }
  if (is(name, "sendToTarget")) {
    assert(obj == MESSAGE && n_sent < 8 && written_n <= 32);
    sent[n_sent].what = obtained_what; sent[n_sent].arg = obtained_arg; sent[n_sent].n = written_n;
    memcpy(sent[n_sent].bytes, written, written_n);
    n_sent++;
    return 0;
  }
  if (is(name, "connect")) { assert(is_link(obj) && !connected); if (lost) { pending = 1; return 0; } connected = 1; return 0; }
  if (is(name, "close")) { assert(is_link(obj)); connected = 0; return 0; }
  if (is(name, "setTimeout")) { assert(obj == ISO_DEP); timeout = (int)args[0]; return 0; }
  assert(is(name, "writeNdefMessage") && obj == NDEF && args[0] == MADE_MESSAGE && connected);
  return 0;
}
static uintptr_t object_field(uintptr_t e, uintptr_t obj, uintptr_t id) { assert(obj == MESSAGE && is(called(id, obj), "obj")); return OBJ; }
static int32_t int_field(uintptr_t e, uintptr_t obj, uintptr_t id) {
  const char *name = called(id, obj);
  assert(obj == MESSAGE && (is(name, "what") || is(name, "arg1")));
  return is(name, "what") ? msg_what : msg_arg;
}
static int32_t length(uintptr_t e, uintptr_t array) {
  if (array == OBJ) return obj_n;
  if (array == ID) return 4;
  if (array == MESSAGE_BYTES || array == HISTORICAL) return 3;
  assert(array == TECH_LIST || array == ATQA || array == ANSWER_BYTES);
  return 2;
}
static uintptr_t element(uintptr_t e, uintptr_t array, int32_t k) {
  assert(array == TECH_LIST && k >= 0 && k < 2);
  return text(k ? "android.nfc.tech.NfcA" : "android.nfc.tech.IsoDep");
}
static uintptr_t new_bytes(uintptr_t e, int32_t n) { assert(n >= 0 && n <= 32); written_n = n; return NEW_BYTES; }
static void set_region(uintptr_t e, uintptr_t array, int32_t start, int32_t n, const uint8_t *from) {
  assert(array == NEW_BYTES && start >= 0 && n >= 0 && start + n <= written_n);
  memcpy(written + start, from, n);
}
static void get_region(uintptr_t e, uintptr_t array, int32_t start, int32_t n, uint8_t *to) {
  assert(start == 0 && n == length(e, array));
  if (array == OBJ) memcpy(to, obj, n); else memset(to, 0xA5, n);
  char line[32];
  snprintf(line, sizeof(line), "region@%d;", (int)array);
  strcat(log_, line);
}
static int push(uintptr_t e, int n) { assert(!frames); frames++; return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { assert(frames == 1 && keep == 0); frames--; return 0; }
static uintptr_t global(uintptr_t e, uintptr_t ref) { globals++; return ref; }
static void release(uintptr_t e, uintptr_t ref) { assert(globals > 0); globals--; }
static void local(uintptr_t e, uintptr_t ref) {}
static uintptr_t exception(uintptr_t e) { return pending ? EXCEPTION : 0; }
static void clear(uintptr_t e) { pending = 0; }
static void clean(const char *what) { require(!frames && !globals && !pending, what); }

static void *lib;
static void *symbol(const char *name) {
  void *f = dlsym(lib, name);
  if (!f) { fprintf(stderr, "nfc: no symbol %s\n", name); exit(1); }
  return f;
}

// One command as the thread of the module gets it: the Message has what
// and arg, and its object has the reference of the link and the bytes.
static uint8_t (*handle)(uintptr_t, uintptr_t, uintptr_t);
static void command(uintptr_t env, int what, int arg, uintptr_t held, const uint8_t *bytes, int n) {
  msg_what = what; msg_arg = arg; obj_n = 8 + n;
  for (int k = 0; k < 8; k++) obj[k] = (uint8_t)(held >> (8 * k));
  memcpy(obj + 8, bytes, n);
  log_[0] = 0;
  require(handle(env, WORK, MESSAGE) == 1, "handleMessage is true");
  require(!frames && !pending, "a command leaves no frame and no exception");
}
static int was_sent(int k, int what, int arg, uintptr_t held, const uint8_t *bytes, int n) {
  if (sent[k].what != what || sent[k].arg != arg || sent[k].n != 8 + n || memcmp(sent[k].bytes + 8, bytes, n)) return 0;
  for (int i = 0; i < 8; i++) if (sent[k].bytes[i] != (uint8_t)(held >> (8 * i))) return 0;
  return 1;
}

static void worker(uintptr_t env) {
  static const uint8_t select_[4] = {0, 0xA4, 4, 0}, record[3] = {0xD0, 0, 0};
  handle = symbol("Java_dev_fern_android_NfcWork_handleMessage");

  connected = 0;
  command(env, 16, 0, ISO_DEP, select_, 4);
  require(has("isConnected@114;connect@114;") && has("transceive@114;") && has("region@122;"), "the first exchange connects the link and reads the answer");
  require(written_n == 4 && !memcmp(written, select_, 4), "the exchange sends the bytes of the command");
  command(env, 16, 0, ISO_DEP, select_, 4);
  require(!has("connect@") && has("transceive@114;"), "a connected link does not connect again");

  timeout = 0;
  command(env, 64, 2000, ISO_DEP, 0, 0);
  require(timeout == 2000 && !has("isConnected@") && !has("transceive@"), "the timeout command sets the timeout only");

  lost = 1;
  command(env, 16, 0, ISO_DEP, select_, 4);
  require(has("transceive@114;") && has("getCause@") && !has("region@122;"), "a tag that went away gives an error and no answer");
  connected = 0;
  command(env, 16, 0, ISO_DEP, select_, 4);
  require(has("connect@114;") && !has("transceive@"), "a link that does not connect does no exchange");
  lost = 0;

  connected = 1;
  command(env, 80, 0, ISO_DEP, 0, 0);
  require(has("close@114;") && globals == 1 && !connected, "the close command closes the link and deletes its reference");

  command(env, 38, 0, NDEF, record, 3);
  require(has("connect@116;message;") && has("writeNdefMessage@116;") && written_n == 3 && !memcmp(written, record, 3), "the write command makes the message and writes it");
  command(env, 54, 0, NDEF, 0, 0);
  require(has("makeReadOnly@116;") && !has("connect@"), "the lock command makes the tag read-only");
  refuse_lock = 1;
  command(env, 54, 0, NDEF, 0, 0);
  require(has("makeReadOnly@116;"), "a tag that refuses the lock");
  refuse_lock = 0;
  command(env, 86, 0, NDEF, 0, 0);
  require(has("close@116;") && globals == 0, "the close command of the second link");

  command(env, 16 + 9, 0, ISO_DEP, select_, 4);
  require(!has("isConnected@") && !has("transceive@"), "a command with no such technology does nothing");
  obj_n = 4; msg_what = 16; log_[0] = 0;
  require(handle(env, WORK, MESSAGE) == 1 && !has("isConnected@"), "a command with no reference does nothing");
  clean("the thread of the module");
}

static void callback(uintptr_t env) {
  void (*discovered)(uintptr_t, uintptr_t, uintptr_t) = symbol("Java_dev_fern_android_NfcReader_onTagDiscovered");

  live = 0; log_[0] = 0;
  discovered(env, ON_TAG, TAG);
  require(!has("getId@") && !has("get@"), "a tag with no loop reads nothing");
  clean("a tag with no loop");

  live = 1; log_[0] = 0;
  discovered(env, ON_TAG, 0);
  require(!has("getId@"), "a null tag reads nothing");

  log_[0] = 0;
  discovered(env, ON_TAG, TAG);
  require(has("getId@111;") && has("region@112;") && has("getTechList@111;"), "the callback reads the identifier and the technologies");
  require(has("getAtqa@115;") && has("getSak@115;") && has("getHistoricalBytes@114;") && has("getHiLayerResponse@114;"), "the callback reads the NFC-A data and the ISO-DEP data");
  require(has("getCachedNdefMessage@116;toByteArray@117;") && has("region@118;") && has("getMaxSize@116;") && has("isWritable@116;") && has("canMakeReadOnly@116;"), "the callback reads the NDEF data");
  require(count("get@") == 7 && !has("connect@") && !has("transceive@"), "the callback asks for each technology and does no exchange");
  clean("a tag that no loop takes deletes its reference");

  no_message = 1; log_[0] = 0;
  discovered(env, ON_TAG, TAG);
  require(has("getCachedNdefMessage@116;") && !has("toByteArray@") && has("getMaxSize@116;"), "an empty tag has no message bytes");
  no_message = 0;
  clean("an empty tag");
}

int main(int argc, char **argv) {
  static const uint8_t select_[4] = {0, 0xA4, 4, 0}, record[3] = {0xD0, 0, 0};
  lib = dlopen(argv[1], RTLD_NOW);
  assert(lib);
  int (*reader)(uintptr_t, uintptr_t) = symbol("reader");
  int (*codec)(uintptr_t) = symbol("codec");
  static uintptr_t table[240];
  table[6] = (uintptr_t)find; table[15] = (uintptr_t)exception; table[17] = (uintptr_t)clear;
  table[19] = (uintptr_t)push; table[20] = (uintptr_t)pop; table[21] = (uintptr_t)global; table[22] = (uintptr_t)release;
  table[23] = (uintptr_t)local; table[30] = (uintptr_t)construct; table[31] = (uintptr_t)get_class;
  table[33] = (uintptr_t)member; table[36] = (uintptr_t)object; table[39] = (uintptr_t)boolean; table[48] = (uintptr_t)short_call;
  table[51] = (uintptr_t)integer; table[63] = (uintptr_t)void_call; table[94] = (uintptr_t)member;
  table[95] = (uintptr_t)object_field; table[100] = (uintptr_t)int_field; table[113] = (uintptr_t)member;
  table[116] = (uintptr_t)static_object; table[163] = (uintptr_t)new_string; table[168] = (uintptr_t)utf_length;
  table[169] = (uintptr_t)utf_chars; table[170] = (uintptr_t)utf_release; table[171] = (uintptr_t)length;
  table[173] = (uintptr_t)element; table[176] = (uintptr_t)new_bytes; table[200] = (uintptr_t)get_region;
  table[208] = (uintptr_t)set_region;
  uintptr_t activity[10] = {[3]=ACTIVITY}, env = (uintptr_t)table, ctx[40] = {[2]=(uintptr_t)activity, [4]=(uintptr_t)&env};

  int got = codec((uintptr_t)ctx);
  if (got) { fprintf(stderr, "nfc: codec check %d fails\n", got); return 1; }

  no_adapter = 1;
  require(reader((uintptr_t)ctx, TAG) == 0 && !has("loadClass@") && !has("thread;"), "a phone with no NFC gives no adapter");
  clean("no adapter");
  no_adapter = 0; nfc_off = 1; log_[0] = 0;
  require(reader((uintptr_t)ctx, TAG) == 2 && !has("enableReaderMode@"), "NFC off");
  require(has("thread;start@107;getLooper@107;") && has("disableReaderMode@101;") && has("getLooper@109;quitSafely@108;"), "open starts the thread, and shut stops the reader mode and ends the thread");
  clean("NFC off");

  nfc_off = 0; log_[0] = 0; n_sent = 0;
  require(reader((uintptr_t)ctx, TAG) == 1, "the reader");
  require(flags == (15 | 256) && count("loadClass@102;") == 2, "listen gives the flags and the callback object to the reader mode");
  require(n_sent == 6 && count("sendToTarget@110;") == 6, "each operation is one command");
  require(was_sent(0, 64, 2000, ISO_DEP, 0, 0), "the timeout command");
  require(was_sent(1, 16, 0, ISO_DEP, select_, 4), "the exchange command has the reference and the bytes");
  require(was_sent(2, 80, 0, ISO_DEP, 0, 0), "the close command of the ISO-DEP link");
  require(was_sent(3, 38, 0, NDEF, record, 3) && was_sent(4, 54, 0, NDEF, 0, 0) && was_sent(5, 86, 0, NDEF, 0, 0), "the write, lock and close commands of the NDEF link");
  require(globals == 2 && !frames && !pending, "the thread of the module owns the references of the two links");

  worker((uintptr_t)&env);
  callback((uintptr_t)&env);
  return 0;
}
`
	androidJNIMockCheck(t, src, "reader,codec", check)
}
