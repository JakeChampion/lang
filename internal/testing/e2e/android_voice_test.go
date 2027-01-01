package e2e

import "testing"

// std/android/voice against a JNI mock with two JNIEnv values: one of the
// loop thread and one of the main thread. The loop thread makes the listener
// and the Handler, cuts a text in pieces, and sends each command as a
// Message. Only the main thread calls the TextToSpeech, in the native
// handleMessage of the listener. A language that the engine does not have
// gives the engine the language of the device. The listeners send their events to the live
// loop, and event decodes them.
func TestAndroidVoice(t *testing.T) {
	const src = `import "std/android";
import "std/android/handler";
import "std/android/voice";
import "std/jni";
function of(l: usize, h: usize): voice.Voice {
  return voice.Voice { listener: unsafe { jni.global_from_raw(l) }, handler: handler.Handler { held: unsafe { jni.global_from_raw(h) } } };
}
function flag(on: bool): i32 {
  if (on) {
    return 1;
  }
  return 0;
}
pub function make(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let Some(v) = voice.new(ctx) else { return 0; };
  return 1;
}
pub function act(raw: usize, l: usize, h: usize, op: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let v = of(l, h);
  if (op == 0) { return flag(voice.say(ctx, v, "Hello there.")); }
  if (op == 1) {
    let long = "";
    for _ in 0..600 {
      long += "Ab cd. ";
    }
    return flag(voice.say(ctx, v, long));
  }
  if (op == 2) { return flag(voice.say(ctx, v, "   ")); }
  if (op == 3) { return flag(voice.stop(ctx, v)); }
  if (op == 5) { return flag(voice.set_language(ctx, v, "fr-CA")); }
  if (op == 6) { return flag(voice.set_language(ctx, v, "")); }
  voice.close(ctx, v);
  return 1;
}
pub function cuts(): i32 {
  let sentences = voice.pieces("One. Two three four five. Six!  Seven\neight nine ten eleven twelve", 12).join("|") == "One.|Two three|four five.|Six!|Seven|eight nine|ten eleven|twelve";
  let none = voice.pieces("", 10).len() == 0 && voice.pieces("   ", 10).len() == 0;
  let whole = voice.pieces("short", voice.PIECE).join("|") == "short";
  let no_space = voice.pieces("abcdefghijklmnop", 5).join("|") == "abcde|fghij|klmno|p";
  let wide = voice.pieces("ééé", 1).join("|") == "é|é|é";
  return flag(sentences) + 2 * flag(none) + 4 * flag(whole) + 8 * flag(no_space) + 16 * flag(wide);
}
function cause(why: voice.Fault): i32 {
  return match (why) {
    voice.Unknown => 1,
    voice.Synthesis => 3,
    voice.Service => 4,
    voice.Output => 5,
    voice.Network => 6,
    voice.NetworkTimeout => 7,
    voice.InvalidRequest => 8,
    voice.NotInstalledYet => 9,
    voice.Other(code) => 100 - code,
  };
}
pub function decode(kind: i32, arg: usize): i32 {
  match (voice.event(android.Posted(kind, arg))) {
    Some(voice.Ready) => { return 1; },
    Some(voice.Done) => { return 2; },
    Some(voice.Failed(why)) => { return 100 + cause(why); },
    None => { return 0; }
  }
}`
	const check = `
#include <dlfcn.h>
#include <poll.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

enum { ACTIVITY = 100, LOADER, LISTENER_CLASS, LISTENER, END_CLASS, END, LOOPER, HANDLER, TTS, EXCEPTION, OWN_LOCALE, ASKED_LOCALE, MSG = 1000, CLASS = 2000, STRING = 3000 };
static uintptr_t loop_env, main_env;
static int frames, globals, pending, nnames, nclasses, nstrings, queued, head;
static int live, speak_result, language_result;
static const char *throw_on = "";
static uintptr_t held;
static char log_[8192], names[128][64], classes[32][64], strings[256][3100], lock_[64];
static struct { int what, arg1; uintptr_t obj; } messages[64];
static uintptr_t ctx[40];

static void require(int ok, const char *what) { if (!ok) { fprintf(stderr, "voice: %s (frames=%d globals=%d)\nlog: %s\n", what, frames, globals, log_); exit(1); } }
static char thread_of(uintptr_t e) {
  require(e == (uintptr_t)&loop_env || e == (uintptr_t)&main_env, "a JNIEnv of one of the two threads");
  return e == (uintptr_t)&loop_env ? 'L' : 'M';
}
static void note(uintptr_t e, const char *what) {
  char line[256];
  snprintf(line, sizeof line, "%c:%s;", thread_of(e), what);
  require(strlen(log_) + strlen(line) < sizeof log_, "the log is full");
  strcat(log_, line);
  if (!strcmp(what, throw_on)) pending = 1;
}
static int has(const char *part) { return strstr(log_, part) != 0; }
static uintptr_t text(const char *s) {
  require(nstrings < 256 && strlen(s) < 3100, "a string of one piece at most");
  strcpy(strings[nstrings], s);
  return STRING + nstrings++;
}
static const char *str(uintptr_t id) { return id >= STRING && id < STRING + (uintptr_t)nstrings ? strings[id - STRING] : 0; }
static int is(uintptr_t id, const char *name) { return !strcmp(names[id - 1], name); }

static uintptr_t find_class(uintptr_t e, const char *name) {
  for (int k = 0; k < nclasses; k++) if (!strcmp(classes[k], name)) return CLASS + k;
  require(nclasses < 32, "too many classes");
  strcpy(classes[nclasses], name);
  return CLASS + nclasses++;
}
static uintptr_t get_class(uintptr_t e, uintptr_t obj) { return CLASS - 1; }
static uintptr_t member(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  for (int k = 0; k < nnames; k++) if (!strcmp(names[k], name)) return k + 1;
  require(nnames < 128, "too many members");
  strcpy(names[nnames], name);
  return ++nnames;
}
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "getClassLoader")) { require(obj == ACTIVITY, "the loader of the activity"); return LOADER; }
  if (is(id, "loadClass")) {
    require(obj == LOADER, "a class of the loader of the activity");
    if (!strcmp(str(args[0]), "dev.fern.android.Voice")) { require(thread_of(e) == 'L', "the loop thread loads the listener"); return LISTENER_CLASS; }
    require(!strcmp(str(args[0]), "dev.fern.android.VoiceEnd") && thread_of(e) == 'M', "the main thread loads the class of the end of a text");
    return END_CLASS;
  }
  if (is(id, "newInstance")) { require(obj == LISTENER_CLASS || obj == END_CLASS, "an object of a class of the module"); return obj == LISTENER_CLASS ? LISTENER : END; }
  if (is(id, "obtainMessage")) {
    require(thread_of(e) == 'L' && obj == HANDLER && queued < 64, "a message of the Handler, on the loop thread");
    messages[queued].what = (int32_t)args[0];
    messages[queued].arg1 = (int32_t)args[1];
    messages[queued].obj = args[3];
    return MSG + queued++;
  }
  if (is(id, "get")) { require(obj == LISTENER && thread_of(e) == 'M', "the main thread reads the TextToSpeech"); return held; }
  if (is(id, "toString")) { require(obj == EXCEPTION, "the text of the exception"); return 0; }
  if (is(id, "getCause")) { require(obj == EXCEPTION, "the cause of the exception"); return 0; }
  require(0, names[id - 1]);
  return 0;
}
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  if (is(id, "getMainLooper")) { require(thread_of(e) == 'L', "the loop thread makes the Handler"); return LOOPER; }
  if (is(id, "getDefault")) { require(thread_of(e) == 'M', "the main thread reads the language of the device"); return OWN_LOCALE; }
  if (is(id, "forLanguageTag")) {
    char line[64];
    require(thread_of(e) == 'M' && str(args[0]), "the main thread makes the Locale of a tag");
    snprintf(line, sizeof line, "tag(%.40s)", str(args[0]));
    note(e, line);
    return ASKED_LOCALE;
  }
  require(is(id, "getProperty"), names[id - 1]);
  if (!live) return 0;
  char number[32];
  snprintf(number, sizeof number, "%lu", !strcmp(str(args[0]), "dev.fern.android.lock") ? (unsigned long)lock_ : (unsigned long)ctx);
  return text(number);
}
static uintptr_t new_object(uintptr_t e, uintptr_t cls, uintptr_t ctor, const uint64_t *args) {
  if (!strcmp(classes[cls - CLASS], "android/os/Handler")) {
    require(thread_of(e) == 'L' && args[0] == LOOPER && args[1] == LISTENER, "a Handler of the main Looper for the listener");
    return HANDLER;
  }
  require(!strcmp(classes[cls - CLASS], "android/speech/tts/TextToSpeech") && thread_of(e) == 'M', "a TextToSpeech on the main thread");
  require(args[0] == ACTIVITY && args[1] == LISTENER, "the TextToSpeech of the activity, with the listener");
  note(e, "new");
  return TTS;
}
static void vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "sendToTarget")) {
    char line[32];
    require(thread_of(e) == 'L' && obj == MSG + (uintptr_t)queued - 1, "the loop thread sends the message");
    snprintf(line, sizeof line, "send %d", messages[queued - 1].what);
    note(e, line);
    return;
  }
  require(thread_of(e) == 'M', "only the main thread calls the TextToSpeech and its holder");
  if (is(id, "set")) { require(obj == LISTENER, "the listener holds the TextToSpeech"); held = args[0]; note(e, "set"); return; }
  require(obj == TTS && is(id, "shutdown"), names[id - 1]);
  note(e, "shutdown");
}
static int32_t icall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  require(thread_of(e) == 'M' && obj == TTS, "only the main thread calls the TextToSpeech");
  if (is(id, "setOnUtteranceProgressListener")) { require(args[0] == END, "the listener of the end of a text"); note(e, "listen"); return 0; }
  if (is(id, "stop")) { note(e, "stop"); return 0; }
  if (is(id, "setLanguage")) {
    require(args[0] == OWN_LOCALE || args[0] == ASKED_LOCALE, "a Locale of the module");
    note(e, args[0] == OWN_LOCALE ? "language(own)" : "language(asked)");
    return args[0] == OWN_LOCALE ? 0 : language_result;
  }
  require(is(id, "speak") && str(args[0]) && args[2] == 0 && str(args[3]), names[id - 1]);
  char line[200];
  snprintf(line, sizeof line, "speak(%.40s,%d,%s)", str(args[0]), (int)(int32_t)args[1], str(args[3]));
  note(e, line);
  return pending ? 0 : speak_result;
}
static int32_t int_field(uintptr_t e, uintptr_t obj, uintptr_t id) {
  require(obj >= MSG && obj < MSG + (uintptr_t)queued, "a field of a message");
  return is(id, "what") ? messages[obj - MSG].what : messages[obj - MSG].arg1;
}
static uintptr_t object_field(uintptr_t e, uintptr_t obj, uintptr_t id) {
  require(obj >= MSG && obj < MSG + (uintptr_t)queued && is(id, "obj"), "the object of a message");
  return messages[obj - MSG].obj;
}
static uintptr_t new_string(uintptr_t e, const uint16_t *units, uintptr_t n) {
  static char s[3100];
  require(n < 3100, "a string of one piece at most");
  for (uintptr_t i = 0; i < n; i++) s[i] = (char)units[i];
  s[n] = 0;
  return text(s);
}
static int32_t utf_length(uintptr_t e, uintptr_t s) { return (int32_t)strlen(str(s)); }
static const char *utf_chars(uintptr_t e, uintptr_t s, uintptr_t copy) { return str(s); }
static void utf_release(uintptr_t e, uintptr_t s, const char *chars) {}
static int32_t push(uintptr_t e, int32_t n) { require(frames == 0 && n > 0, "one local frame at a time"); frames++; return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { require(frames == 1 && !keep, "the end of the local frame"); frames--; return 0; }
static uintptr_t new_global(uintptr_t e, uintptr_t ref) { require(ref != 0, "a global reference to an object"); globals++; return ref; }
static void delete_global(uintptr_t e, uintptr_t ref) { require(globals > 0, "a global reference deleted twice"); globals--; }
static void delete_local(uintptr_t e, uintptr_t ref) {}
static uintptr_t exception(uintptr_t e) { return pending ? EXCEPTION : 0; }
static void clear(uintptr_t e) { pending = 0; }

static uint8_t (*handle)(uintptr_t, uintptr_t, uintptr_t);
static int32_t (*decode)(int32_t, uintptr_t);
static int message_fd, reply_fd;
// The main thread: each message that waits, in its order.
static void drain(void) {
  while (head < queued) {
    require(handle((uintptr_t)&main_env, LISTENER, MSG + head) == 1 && frames == 0 && !pending, "handleMessage takes the message");
    head++;
  }
}
// A message with no Handler, for a command that the loop thread cannot send.
static void direct(int what, uintptr_t obj) {
  messages[queued].what = what;
  messages[queued].arg1 = 3;
  messages[queued++].obj = obj;
  drain();
}
// The loop thread: the event of the message that waits, as decode reads it,
// or -1000 with no message.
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
  int32_t (*make)(uintptr_t) = dlsym(lib, "make");
  int32_t (*act)(uintptr_t, uintptr_t, uintptr_t, int32_t) = dlsym(lib, "act");
  int32_t (*cuts)(void) = dlsym(lib, "cuts");
  decode = dlsym(lib, "decode");
  handle = dlsym(lib, "Java_dev_fern_android_Voice_handleMessage");
  void (*on_init)(uintptr_t, uintptr_t, int32_t) = dlsym(lib, "Java_dev_fern_android_Voice_onInit");
  void (*on_start)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "Java_dev_fern_android_VoiceEnd_onStart");
  void (*on_done)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "Java_dev_fern_android_VoiceEnd_onDone");
  void (*on_error)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "Java_dev_fern_android_VoiceEnd_onError__Ljava_lang_String_2");
  void (*on_error_code)(uintptr_t, uintptr_t, uintptr_t, int32_t) = dlsym(lib, "Java_dev_fern_android_VoiceEnd_onError__Ljava_lang_String_2I");
  require(make && act && cuts && decode && handle && on_init && on_start && on_done && on_error && on_error_code, "the entries");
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
  table[51] = (uintptr_t)icall;
  table[63] = (uintptr_t)vcall;
  table[94] = (uintptr_t)member;
  table[95] = (uintptr_t)object_field;
  table[100] = (uintptr_t)int_field;
  table[113] = (uintptr_t)member;
  table[116] = (uintptr_t)static_object;
  table[163] = (uintptr_t)new_string;
  table[168] = (uintptr_t)utf_length;
  table[169] = (uintptr_t)utf_chars;
  table[170] = (uintptr_t)utf_release;
  loop_env = main_env = (uintptr_t)table;
  uintptr_t activity[10] = {0};
  int to_loop[2], from_loop[2];
  require(pipe(to_loop) == 0 && pipe(from_loop) == 0, "the pipes of the loop");
  message_fd = to_loop[0];
  reply_fd = from_loop[1];
  ((int32_t *)ctx)[1] = to_loop[1];
  ((int32_t *)ctx)[2] = from_loop[0];
  activity[3] = ACTIVITY;
  ctx[2] = (uintptr_t)activity;
  ctx[4] = (uintptr_t)&loop_env;
  uintptr_t c = (uintptr_t)ctx, m = (uintptr_t)&main_env;

  require(cuts() == 31, "pieces cuts at a sentence, then at a space, then at the limit");

  require(make(c) == 1 && frames == 0 && globals == 2, "new keeps the listener and the Handler");
  require(queued == 1 && messages[0].what == 1 && messages[0].obj == ACTIVITY && has("L:send 1;") && !has("M:"), "CREATE goes to the main thread with the activity");

  // SAY runs before the CREATE that waits.
  head = 1;
  direct(2, text("too early"));
  require(!has("M:"), "a command before CREATE does nothing");
  head = 0;
  queued = 1;
  drain();
  require(has("M:new;M:listen;M:set;") && held == TTS, "CREATE makes the TextToSpeech, gives it the listener of the end, and the listener holds it");

  log_[0] = 0;
  require(act(c, LISTENER, HANDLER, 0) == 1 && frames == 0 && !has("M:"), "say sends SAY, and calls no TextToSpeech");
  require(messages[queued - 1].what == 2 && messages[queued - 1].arg1 == 3 && !strcmp(str(messages[queued - 1].obj), "Hello there."), "a short text is one piece, the first and the last");
  drain();
  require(has("M:speak(Hello there.,0,end);"), "the piece goes in the place of the queue, with the identifier of the end");

  log_[0] = 0;
  int before = queued;
  require(act(c, LISTENER, HANDLER, 1) == 1 && queued == before + 2, "a long text is two pieces");
  require(messages[before].arg1 == 1 && messages[before + 1].arg1 == 2, "the first piece and the last piece");
  const char *first = str(messages[before].obj), *second = str(messages[before + 1].obj);
  require(strlen(first) == 2995 && first[2994] == '.' && strlen(second) == 1203 && second[0] == 'A' && second[1202] == '.', "the first piece ends at a sentence, and the second has the remaining text");
  drain();
  require(has("M:speak(Ab cd. Ab cd. Ab cd. Ab cd. Ab cd. Ab cd,0,part);M:speak(Ab cd. Ab cd. Ab cd. Ab cd. Ab cd. Ab cd,1,end);"), "the second piece goes to the end of the queue");

  before = queued;
  require(act(c, LISTENER, HANDLER, 2) == 0 && queued == before && frames == 0, "a text with no words sends nothing");

  log_[0] = 0;
  require(act(c, LISTENER, HANDLER, 3) == 1 && has("L:send 3;") && !has("M:"), "stop sends its command");
  drain();
  require(has("M:stop;"), "the main thread stops the TextToSpeech");

  log_[0] = 0;
  require(act(c, LISTENER, HANDLER, 5) == 1 && frames == 0 && has("L:send 5;") && !has("M:"), "set_language sends its command");
  require(!strcmp(str(messages[queued - 1].obj), "fr-CA"), "the command has the tag");
  drain();
  require(has("M:tag(fr-CA);M:language(asked);") && !has("language(own)"), "the engine gets the language of the tag");

  log_[0] = 0;
  language_result = -2;
  require(act(c, LISTENER, HANDLER, 5) == 1, "a language that the engine does not have still goes");
  drain();
  require(has("M:tag(fr-CA);M:language(asked);M:language(own);"), "an engine with no such language gets the language of the device");
  language_result = 0;

  log_[0] = 0;
  require(act(c, LISTENER, HANDLER, 6) == 1 && frames == 0 && messages[queued - 1].what == 5 && messages[queued - 1].obj == 0, "the empty tag sends no string");
  drain();
  require(has("M:language(own);") && !has("tag(") && !has("language(asked)"), "the empty tag is the language of the device");

  throw_on = "speak(Hello there.,0,end)";
  require(act(c, LISTENER, HANDLER, 0) == 1, "a say that fails on the main thread still goes");
  drain();
  throw_on = "";
  require(held == TTS && globals == 2, "a command that fails keeps the TextToSpeech");

  // The listeners, with no live loop: no event goes, and nothing waits.
  on_init(m, LISTENER, 0);
  require(taken() == -1000 && frames == 0, "no event with no live loop");

  live = 1;
  reply(); on_init(m, LISTENER, 0);
  require(taken() == 1, "onInit with SUCCESS gives Ready");
  reply(); on_init(m, LISTENER, -1);
  require(taken() == 101, "onInit with ERROR gives Failed with the code");
  on_start(m, END, text("end"));
  require(taken() == -1000, "onStart gives no event");
  on_done(m, END, text("part"));
  require(taken() == -1000 && frames == 0, "the end of a piece that is not the last gives no event");
  on_done(m, END, 0);
  require(taken() == -1000 && frames == 0, "the end of a piece with no identifier gives no event");
  reply(); on_done(m, END, text("end"));
  require(taken() == 2 && frames == 0, "the end of the last piece gives Done");
  reply(); on_error(m, END, text("part"));
  require(taken() == 101, "onError with no code gives Failed(Unknown)");
  for (int code = 3; code <= 9; code++) {
    reply(); on_error_code(m, END, text("part"), -code);
    require(taken() == 100 + code, "onError gives Failed with its cause");
  }
  reply(); on_error_code(m, END, text("part"), -42);
  require(taken() == 242, "onError keeps a code that has no name");
  speak_result = -1;
  reply();
  require(act(c, LISTENER, HANDLER, 0) == 1, "a say that the engine refuses still goes");
  drain();
  require(taken() == 101, "a piece that the engine does not take gives Failed(Unknown)");
  speak_result = 0;
  live = 0;

  log_[0] = 0;
  require(act(c, LISTENER, HANDLER, 4) == 1 && globals == 0 && frames == 0 && has("L:send 4;") && !has("M:"), "close sends RELEASE and deletes both references");
  drain();
  require(has("M:set;M:shutdown;") && held == 0, "RELEASE shuts the TextToSpeech down, and the listener lets it go");
  log_[0] = 0;
  direct(3, 0);
  require(!has("M:"), "a command after RELEASE does nothing");

  throw_on = "listen";
  direct(1, ACTIVITY);
  throw_on = "";
  require(held == 0 && has("M:new;M:listen;M:shutdown;") && !has("M:set;"), "a TextToSpeech that refuses its listener is shut down");
  require(globals == 0 && frames == 0 && !pending, "nothing is left");
  return 0;
}
`
	androidJNIMockCheck(t, src, "make,act,cuts,decode", check)
}
