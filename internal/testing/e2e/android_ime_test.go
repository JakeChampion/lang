package e2e

import "testing"

// The input method of std/android/ime on a fake JNI, with a thread of the
// harness in the place of the loop of the app. input_view makes an object
// of the view class with the service as its context, holds the loop with
// the bit of the input method, adds the view to the callbacks of its
// holder, and makes a Handler for the service. The view takes the width of
// its parent and the height of input_view in pixels. A surface gives a
// window, which the view holds until the loop took SurfaceDestroyed. A
// view that is not the last one sends nothing. Each command of the loop
// goes to the Handler, and the main thread runs it on the InputConnection
// of the service. With no editor, a command does nothing, and ask_before
// gives an empty text. After a new configuration, the window hides and
// shows again. onDestroy deletes each reference and lets the loop
// go.
func TestAndroidIme(t *testing.T) {
	const src = `import "std/android";
import "std/android/ime";
import "std/jni";
const KEYS: string = "dev.fern.imetest.Keys";
pub function make(e: usize, service: usize): usize {
  return unsafe { ime.input_view(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, "dev.fern.imetest.Board", 240, 0 as usize) };
}
pub function on_start(e: usize, service: usize, info: usize, restarting: i32): () {
  ime.started(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, unsafe { jni.object_from_raw(info) }, restarting as u8);
}
pub function on_finish(e: usize): () {
  ime.finished(unsafe { jni.env_from_raw(e) });
}
pub function on_config(e: usize, service: usize, config: usize): () {
  ime.configured(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, unsafe { jni.object_from_raw(config) });
}
pub function on_select(e: usize, service: usize, start: i32, end: i32): () {
  ime.selected(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, 4, 4, start, end, -1, -1);
}
pub function on_destroy(e: usize, service: usize): () {
  ime.destroyed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) });
}
pub function on_message(e: usize, service: usize, msg: usize): i32 {
  return ime.message(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(service) }, unsafe { jni.object_from_raw(msg) }) as i32;
}
pub function on_surface(e: usize, view: usize, holder: usize): () {
  ime.surface_created(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(view) }, unsafe { jni.object_from_raw(holder) });
}
pub function on_size(e: usize, view: usize, holder: usize, width: i32, height: i32): () {
  ime.surface_changed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(view) }, unsafe { jni.object_from_raw(holder) }, 1, width, height);
}
pub function on_gone(e: usize, view: usize, holder: usize): () {
  ime.surface_destroyed(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(view) }, unsafe { jni.object_from_raw(holder) });
}
pub function on_measure(e: usize, view: usize, width_spec: i32): () {
  ime.measured(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(view) }, width_spec, 0);
}
pub function on_insets(e: usize, view: usize, insets: usize): usize {
  return ime.insets(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(view) }, unsafe { jni.object_from_raw(insets) });
}
pub function on_touch(e: usize, view: usize, motion: usize): i32 {
  return ime.touched(unsafe { jni.env_from_raw(e) }, unsafe { jni.object_from_raw(view) }, unsafe { jni.object_from_raw(motion) }) as i32;
}
function flag(on: bool): i32 {
  return if (on) { 1 } else { 0 };
}
pub function do_commit(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return flag(ime.commit(ctx, KEYS, "Hello"));
}
pub function do_compose(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return flag(ime.compose(ctx, KEYS, "wor"));
}
pub function do_finish(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return flag(ime.finish(ctx, KEYS));
}
pub function do_delete(raw: usize, before: i32, after: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return flag(ime.delete(ctx, KEYS, before, after));
}
pub function do_replace(raw: usize, before: i32, live: i32, composed: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return flag(ime.replace(ctx, KEYS, before, live, "now\nyes", if (composed != 0) { " and" } else { "" }));
}
pub function do_ask(raw: usize, n: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return flag(ime.ask_before(ctx, KEYS, n));
}
pub function do_act(raw: usize, action: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let editor = ime.Editor { input_type: 1, options: action, restarting: false };
  let Some(a) = editor.action() else { return 0; };
  return flag(ime.act(ctx, KEYS, a));
}
pub function do_key(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return flag(ime.key(ctx, KEYS, 21));
}
pub function do_erase(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return flag(ime.erase(ctx, KEYS));
}
pub function do_tap(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return flag(ime.tap(ctx, KEYS));
}
pub function do_sound(raw: usize, k: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let sounds: ime.Sound[] = [ime.KeySound, ime.SpaceSound, ime.DeleteSound, ime.EnterSound];
  return flag(ime.sound(ctx, KEYS, sounds[k]));
}
pub function do_edit(raw: usize, k: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let edits: ime.Edit[] = [ime.SelectAll, ime.Cut, ime.Copy, ime.Paste, ime.Undo, ime.Redo];
  return flag(ime.edit(ctx, KEYS, edits[k]));
}
pub function do_bar(raw: usize, light: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return if (ime.light_bar(ctx, "dev.fern.imetest.Keys", light != 0)) { 1 } else { 0 };
}
pub function do_resize(raw: usize, dp: i32): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return flag(ime.resize(ctx, KEYS, dp));
}
pub function action_of(options: i32): i32 {
  return match (ime.Editor { input_type: 1, options: options, restarting: false }.action()) {
    Some(ime.Go) => 2,
    Some(ime.Search) => 3,
    Some(ime.Send) => 4,
    Some(ime.Next) => 5,
    Some(ime.Done) => 6,
    Some(ime.Previous) => 7,
    None => 0,
  };
}
// The bytes of an asset, read with no activity: the count, and the sum.
pub function asset_sum(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  let Some(bytes) = android.asset(ctx, "words.txt") else {
    return -1;
  };
  let sum = 0;
  for b in bytes {
    sum += b as i32;
  }
  return bytes.len() * 1000 + sum;
}
pub function no_asset(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return flag(android.asset(ctx, "none.txt").is_none());
}
pub function do_hide(raw: usize): i32 {
  let ctx = unsafe { android.app_from_raw(raw) };
  return flag(ime.hide(ctx, KEYS));
}
`
	const android = `
#include <string.h>
int fern_windows_held;
void *ANativeWindow_fromSurface(void *env, void *surface) { fern_windows_held++; return (void *)((unsigned long)surface + 0x10000); }
void ANativeWindow_release(void *window) { fern_windows_held--; }
// The assets of the Application Context: the Java object 0x580 gives the
// manager 0x5800, which has the one file words.txt.
int fern_assets_open;
static int asset_at;
void *AAssetManager_fromJava(void *env, void *assets) { return assets == (void *)0x580 ? (void *)0x5800 : 0; }
void *AAssetManager_open(void *manager, const char *name, int mode) {
  if (manager != (void *)0x5800 || mode != 3 || strcmp(name, "words.txt")) return 0;
  fern_assets_open++;
  asset_at = 0;
  return (void *)0x5900;
}
long long AAsset_getLength64(void *asset) { return 5; }
// Gives at most 2 bytes at a time, as a short read does.
int AAsset_read(void *asset, void *buf, unsigned long n) {
  int k = 5 - asset_at < 2 ? 5 - asset_at : 2;
  if ((unsigned long)k > n) k = (int)n;
  memcpy(buf, "abcde" + asset_at, k);
  asset_at += k;
  return k;
}
void AAsset_close(void *asset) { fern_assets_open--; }
`
	const check = `#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <dlfcn.h>

enum { SERVICE = 0x100, LOADER = 0x200, KEYS_CLASS = 0x300, BOARD_CLASS = 0x308, HANDLER_CLASS = 0x310, CALLBACK_CLASS = 0x320, IME_CLASS = 0x400, CONFIG = 0x410, DIALOG = 0x418, IME_WINDOW = 0x420, DECOR = 0x428, BARS = 0x430,
       EXTRACT_CLASS = 0x440, EXTRACT = 0x448, EXTRACTED = 0x450, RESOURCES = 0x500, METRICS = 0x510, INFO = 0x520, CONNECTION = 0x530, SEQ = 0x540, SELECTED = 0x550, INSETS = 0x560, SURFACE = 0x700, MOTION = 0x800, HOLDER = 0x900,
       APP = 0x570, ASSETS = 0x580, AUDIO = 0x590, VIEW = 0x1000, HANDLER = 0x20000, MESSAGE = 0x50000 };
struct point { int32_t id, tool; float x, y; int64_t ns; };
struct note { int32_t flag, width, height; uintptr_t window; struct point *points; };
struct message { int32_t kind; uintptr_t arg; };

static int globals, next = 5000, nnames, nstrings, views, handlers, supers, configs, moves, waits, visibility, bar = -1, old, added, sends, hides, key_sent, taps, sounds, callbacks = 1, has_editor = 1, *windows_held;
static uintptr_t keys_field, board_field, made_with, handler_callback, sent_obj;
// The text before the cursor of the editor, and its selected text or null.
static const char *before = "Dear Sam,", *selected;
// The cursor that the editor tells, or -1 when it tells none.
static int32_t cursor = 30, selection_end = 30;
static float dots = 2.75f;
static int32_t sent_what, sent_arg, measured_width, measured_height, asked, inset_bottom, layouts;
static const char *names[96];
static struct { uintptr_t id; char text[96]; } strings[512];
static char seen[4096], calls[1024];
static uintptr_t ctx[40];
static pthread_mutex_t lock;
static int live;

static void require(int ok, const char *what) { if (!ok) { fprintf(stderr, "ime: %s (globals=%d windows=%d)\nseen: %s\ncalls: %s\n", what, globals, *windows_held, seen, calls); exit(1); } }
static uintptr_t fresh(void) { return next++; }
static const char *string_of(uintptr_t id) {
  for (int k = 0; k < nstrings; k++) if (strings[k].id == id) return strings[k].text;
  return 0;
}
static uintptr_t text(const char *s) {
  require(nstrings < 512, "the strings are full");
  uintptr_t id = fresh();
  strings[nstrings].id = id;
  strcpy(strings[nstrings++].text, s);
  return id;
}
static int is_view(uintptr_t obj) { return obj >= VIEW && obj < VIEW + 16; }
// Set for a view class that has no constructor from a context.
static int no_ctor;
static uintptr_t member(uintptr_t e, uintptr_t cls, const char *name, const char *sig) {
  if (no_ctor && cls == BOARD_CLASS && !strcmp(name, "<init>")) return 0;
  for (int k = 0; k < nnames; k++) if (!strcmp(names[k], name)) return k + 1;
  require(nnames < 96, "the names are full");
  names[nnames++] = strdup(name);
  return nnames;
}
static int is(uintptr_t id, const char *name) { return !strcmp(names[id - 1], name); }
static uintptr_t find_class(uintptr_t e, const char *name) {
  if (!strcmp(name, "android/os/Handler")) return HANDLER_CLASS;
  if (!strcmp(name, "android/os/Handler$Callback")) return CALLBACK_CLASS;
  if (strstr(name, "ExtractedTextRequest")) return EXTRACT_CLASS;
  if (strstr(name, "WindowInsetsController") && old) return 0;
  return strstr(name, "InputMethodService") ? IME_CLASS : fresh();
}
static uintptr_t instance(uintptr_t e, uintptr_t obj, uintptr_t cls) { require(obj == SERVICE && cls == CALLBACK_CLASS, "the service is a Handler.Callback or not"); return callbacks; }
static uintptr_t get_class(uintptr_t e, uintptr_t obj) { return obj == SERVICE ? KEYS_CLASS : is_view(obj) ? BOARD_CLASS : fresh(); }
static uintptr_t new_object(uintptr_t e, uintptr_t cls, uintptr_t ctor, const uint64_t *args) {
  if (cls == HANDLER_CLASS) { handler_callback = args[1]; return HANDLER + handlers++; }
  if (cls == EXTRACT_CLASS) return EXTRACT;
  require(cls == BOARD_CLASS && is(ctor, "<init>"), "the constructor of the view class");
  made_with = args[0];
  return VIEW + views++;
}
static uintptr_t object(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "getClassLoader")) return LOADER;
  if (is(id, "getSystemService")) { require(obj == SERVICE && !strcmp(string_of(args[0]), "audio"), "the audio service"); return AUDIO; }
  if (is(id, "getAssets")) { require(obj == APP, "the assets of the Application Context"); return ASSETS; }
  if (is(id, "loadClass")) {
    require(obj == LOADER, "a class of the app by its name");
    if (!strcmp(string_of(args[0]), "dev.fern.imetest.Board")) return BOARD_CLASS;
    require(!strcmp(string_of(args[0]), "dev.fern.imetest.Keys"), "the service class by its name");
    return KEYS_CLASS;
  }
  if (is(id, "getHolder")) { require(is_view(obj), "the holder of the view"); return HOLDER + (obj & 15); }
  if (is(id, "getWindow")) { require(obj == SERVICE || obj == DIALOG, "the window of the service"); return obj == SERVICE ? DIALOG : IME_WINDOW; }
  if (is(id, "getInsetsController")) { require(obj == IME_WINDOW && !old, "the bars of the window"); return BARS; }
  if (is(id, "getDecorView")) { require(obj == IME_WINDOW, "the view of the window"); return DECOR; }
  if (is(id, "getSurface")) return SURFACE + (obj & 15);
  if (is(id, "getResources")) { require(obj == SERVICE, "the resources of the service"); return RESOURCES; }
  if (is(id, "getDisplayMetrics")) { require(obj == RESOURCES, "the metrics of the resources"); return METRICS; }
  if (is(id, "obtainMessage")) {
    require(obj == HANDLER + handlers - 1, "the Handler of the service");
    sent_what = (int32_t)args[0];
    sent_arg = (int32_t)args[1];
    sent_obj = args[3];
    return MESSAGE;
  }
  if (is(id, "getCurrentInputConnection")) { require(obj == SERVICE, "the connection of the service"); return has_editor ? CONNECTION : 0; }
  if (is(id, "getTextBeforeCursor")) { require(obj == CONNECTION && args[1] == 0, "the text before the cursor"); asked = (int32_t)args[0]; return SEQ; }
  if (is(id, "getExtractedText")) { require(obj == CONNECTION && args[0] == EXTRACT && args[1] == 0, "the place of the cursor"); return cursor < 0 ? 0 : EXTRACTED; }
  if (is(id, "getSelectedText")) { require(obj == CONNECTION && args[0] == 0, "the selected text"); return selected ? SELECTED : 0; }
  if (is(id, "toString")) { require(obj == SEQ || obj == SELECTED && selected, "the text of the CharSequence"); return text(obj == SEQ ? before : selected); }
  return fresh();
}
static uintptr_t static_object(uintptr_t e, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  if (is(id, "getProperty")) {
    char number[32];
    const char *key = string_of(args[0]);
    uintptr_t value = !strcmp(key, "dev.fern.android.lock") ? (uintptr_t)&lock : live ? (uintptr_t)ctx : 0;
    if (!value) return text("");
    snprintf(number, sizeof number, "%lu", (unsigned long)value);
    return text(number);
  }
  return fresh();
}
// A MotionEvent of one pointer that goes down.
static uintptr_t icall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (obj == INSETS) { require(is(id, "getSystemWindowInsetBottom"), "the bottom of the insets"); return inset_bottom; }
  if (is(id, "getVisibility")) { require(obj == DECOR, "the visibility of the window"); return visibility; }
  require(obj == MOTION, "a call on the MotionEvent");
  if (is(id, "getActionMasked")) return 0;
  if (is(id, "getActionIndex")) return 0;
  if (is(id, "getPointerCount")) return 1;
  if (is(id, "getPointerId")) return 3;
  if (is(id, "getToolType")) return 1;
  require(0, "a method of MotionEvent that gives an int");
  return 0;
}
static int64_t jcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) { require(obj == MOTION && is(id, "getEventTime"), "getEventTime"); return 1234; }
static float fcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) { require(obj == MOTION, "a place of the MotionEvent"); return is(id, "getX") ? 100.5f : 200.25f; }
static void vcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  if (is(id, "sendToTarget")) { require(obj == MESSAGE, "the message goes to its Handler"); sends++; return; }
  if (is(id, "addCallback")) { require(obj == HOLDER + (args[0] & 15) && is_view(args[0]), "the view is the callback of its holder"); added++; return; }
  if (is(id, "removeMessages")) { require(obj == HANDLER + handlers - 1 && ((int32_t)args[0] == 12 || (int32_t)args[0] == 13 || (int32_t)args[0] == 16), "only the commands of the window and of the layout go"); return; }
  if (is(id, "setSystemBarsAppearance")) { require(obj == BARS && args[1] == 16, "only the bar below the keys"); bar = (int)args[0]; return; }
  if (is(id, "setVisibility")) { require(obj == DECOR, "the visibility of the window"); visibility = (int32_t)args[0]; return; }
  if (is(id, "requestLayout")) { require(is_view(obj), "the layout of the view"); layouts++; return; }
  if (is(id, "setMeasuredDimension")) { require(is_view(obj), "the size of the view"); measured_width = (int32_t)args[0]; measured_height = (int32_t)args[1]; return; }
  if (is(id, "playSoundEffect")) {
    float volume;
    memcpy(&volume, &args[1], sizeof volume);
    require(obj == AUDIO && (int32_t)args[0] == 7 && volume == -1.0f, "the sound of the Delete key at the volume of the phone");
    sounds++;
    return;
  }
  if (is(id, "sendDownUpKeyEvents")) { require(obj == SERVICE, "the service sends the key"); key_sent = (int32_t)args[0]; return; }
  require(is(id, "requestHideSelf") && obj == SERVICE && args[0] == 0, "requestHideSelf(0)");
  hides++;
}
// A call of the InputConnection: its name and its arguments.
static uintptr_t bcall(uintptr_t e, uintptr_t obj, uintptr_t id, const uint64_t *args) {
  char line[160];
  if (is(id, "sendEmptyMessageDelayed")) { require(obj == HANDLER + handlers - 1, "the Handler of the service"); sent_what = (int32_t)args[0]; sent_arg = 0; sent_obj = 0; waits = (int)args[1]; return 1; }
  if (is(id, "performHapticFeedback")) { require(is_view(obj) && args[0] == 3, "the view gives the vibration of a keyboard"); taps++; return 1; }
  require(obj == CONNECTION, "a call of the InputConnection");
  if (is(id, "finishComposingText")) snprintf(line, sizeof line, "finishComposingText();");
  else if (is(id, "performEditorAction")) snprintf(line, sizeof line, "performEditorAction(%d);", (int)(int32_t)args[0]);
  else if (is(id, "performContextMenuAction")) snprintf(line, sizeof line, "performContextMenuAction(%d);", (int)(int32_t)args[0]);
  else if (is(id, "beginBatchEdit") || is(id, "endBatchEdit")) snprintf(line, sizeof line, "%s;", names[id - 1]);
  else if (is(id, "setComposingRegion")) snprintf(line, sizeof line, "setComposingRegion(%d,%d);", (int)(int32_t)args[0], (int)(int32_t)args[1]);
  else if (is(id, "deleteSurroundingText")) snprintf(line, sizeof line, "deleteSurroundingText(%d,%d);", (int)(int32_t)args[0], (int)(int32_t)args[1]);
  else { require(string_of(args[0]) != 0, "a Java string"); snprintf(line, sizeof line, "%s('%s',%d);", names[id - 1], string_of(args[0]), (int)(int32_t)args[1]); }
  strcat(calls, line);
  return 1;
}
static uintptr_t int_field(uintptr_t e, uintptr_t obj, uintptr_t id) {
  if (obj == INFO) return is(id, "inputType") ? 131073 : is(id, "imeOptions") ? 6 : 0;
  if (obj == EXTRACTED) return is(id, "startOffset") ? 10 : is(id, "selectionStart") ? cursor - 10 : is(id, "selectionEnd") ? selection_end - 10 : 0;
  require(obj == MESSAGE, "a field of the message");
  return is(id, "what") ? sent_what : is(id, "arg1") ? sent_arg : 0;
}
static float float_field(uintptr_t e, uintptr_t obj, uintptr_t id) { require(obj == METRICS && is(id, "density"), "the density of the display"); return dots; }
static uintptr_t object_field(uintptr_t e, uintptr_t obj, uintptr_t id) { require(obj == MESSAGE && is(id, "obj"), "the object of the message"); return sent_obj; }
static uintptr_t new_local(uintptr_t e, uintptr_t ref) { return ref; }
static uintptr_t nonvirtual(uintptr_t e, uintptr_t obj, uintptr_t cls, uintptr_t id, const uint64_t *args) {
  if (is(id, "onUpdateSelection")) {
    require(obj == SERVICE && cls == IME_CLASS && args[0] == 4 && args[1] == 4 && (int32_t)args[4] == -1 && (int32_t)args[5] == -1, "InputMethodService gets the old selection and the composing text");
    moves += (int32_t)args[2] * 100 + (int32_t)args[3];
    return 0;
  }
  if (is(id, "onConfigurationChanged")) { require(obj == SERVICE && cls == IME_CLASS && args[0] == CONFIG, "InputMethodService gets the new configuration"); configs++; return 0; }
  require(obj == SERVICE && cls == IME_CLASS && is(id, "onDestroy"), "the onDestroy of InputMethodService"); supers++; return 0; }
static uintptr_t get_long(uintptr_t e, uintptr_t cls, uintptr_t field) { require(cls == KEYS_CLASS || cls == BOARD_CLASS, "the field of a class of the app"); return cls == KEYS_CLASS ? keys_field : board_field; }
static void set_long(uintptr_t e, uintptr_t cls, uintptr_t field, uintptr_t value) {
  require(cls == KEYS_CLASS || cls == BOARD_CLASS, "the field of a class of the app");
  if (cls == KEYS_CLASS) keys_field = value; else board_field = value;
}
static uintptr_t same(uintptr_t e, uintptr_t a, uintptr_t b) { return a == b; }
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
static int32_t push(uintptr_t e, int32_t n) { return 0; }
static uintptr_t pop(uintptr_t e, uintptr_t keep) { return 0; }
static uintptr_t none(uintptr_t e) { return 0; }
static void release(uintptr_t e, uintptr_t ref) {}

// The loop of the app: it writes what each event carries, with the number
// of windows that the view holds at that time, and then it replies.
static void *loop(void *arg) {
  int *fds = (int *)ctx;
  struct message m;
  while (read(fds[0], &m, sizeof m) == sizeof m) {
    char line[200];
    if (m.kind == 81) {
      snprintf(line, sizeof line, "81:%d;", (int)m.arg);
    } else if (m.kind == 79) {
      int32_t n = *(int32_t *)m.arg;
      snprintf(line, sizeof line, "79:'%.*s';", (int)n, (const char *)m.arg + 4);
    } else if (!m.arg) {
      snprintf(line, sizeof line, "%d;", m.kind);
    } else {
      struct note *n = (struct note *)m.arg;
      snprintf(line, sizeof line, "%d:f%d %dx%d w%lx h%d;", m.kind, n->flag, n->width, n->height, (unsigned long)n->window, *windows_held);
      if (m.kind == 78) snprintf(line + strlen(line), sizeof line - strlen(line), "(%d/%d %d,%d %ld)", n->points[0].id, n->points[0].tool, (int)(n->points[0].x * 100), (int)(n->points[0].y * 100), (long)n->points[0].ns);
    }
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
  void *android = dlopen("libandroid.so", RTLD_NOW);
  if (!android) { fprintf(stderr, "%s\n", dlerror()); return 2; }
  windows_held = dlsym(android, "fern_windows_held");
  uintptr_t (*make)(uintptr_t, uintptr_t) = dlsym(lib, "make");
  void (*on_start)(uintptr_t, uintptr_t, uintptr_t, int32_t) = dlsym(lib, "on_start");
  void (*on_finish)(uintptr_t) = dlsym(lib, "on_finish");
  void (*on_destroy)(uintptr_t, uintptr_t) = dlsym(lib, "on_destroy");
  void (*on_config)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_config");
  void (*on_select)(uintptr_t, uintptr_t, int32_t, int32_t) = dlsym(lib, "on_select");
  int32_t (*on_message)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_message");
  void (*on_surface)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_surface");
  void (*on_size)(uintptr_t, uintptr_t, uintptr_t, int32_t, int32_t) = dlsym(lib, "on_size");
  void (*on_gone)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_gone");
  void (*on_measure)(uintptr_t, uintptr_t, int32_t) = dlsym(lib, "on_measure");
  uintptr_t (*on_insets)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_insets");
  int32_t (*on_touch)(uintptr_t, uintptr_t, uintptr_t) = dlsym(lib, "on_touch");
  int32_t (*do_commit)(uintptr_t) = dlsym(lib, "do_commit");
  int32_t (*do_compose)(uintptr_t) = dlsym(lib, "do_compose");
  int32_t (*do_finish)(uintptr_t) = dlsym(lib, "do_finish");
  int32_t (*do_delete)(uintptr_t, int32_t, int32_t) = dlsym(lib, "do_delete");
  int32_t (*do_replace)(uintptr_t, int32_t, int32_t, int32_t) = dlsym(lib, "do_replace");
  int32_t (*do_ask)(uintptr_t, int32_t) = dlsym(lib, "do_ask");
  int32_t (*do_hide)(uintptr_t) = dlsym(lib, "do_hide");
  int32_t (*asset_sum)(uintptr_t) = dlsym(lib, "asset_sum");
  int32_t (*no_asset)(uintptr_t) = dlsym(lib, "no_asset");
  int *assets_open = dlsym(android, "fern_assets_open");
  int32_t (*do_act)(uintptr_t, int32_t) = dlsym(lib, "do_act");
  int32_t (*do_key)(uintptr_t) = dlsym(lib, "do_key");
  int32_t (*do_erase)(uintptr_t) = dlsym(lib, "do_erase");
  int32_t (*do_tap)(uintptr_t) = dlsym(lib, "do_tap");
  int32_t (*do_bar)(uintptr_t, int32_t) = dlsym(lib, "do_bar");
  int32_t (*do_sound)(uintptr_t, int32_t) = dlsym(lib, "do_sound");
  int32_t (*do_resize)(uintptr_t, int32_t) = dlsym(lib, "do_resize");
  int32_t (*do_edit)(uintptr_t, int32_t) = dlsym(lib, "do_edit");
  int32_t (*action_of)(int32_t) = dlsym(lib, "action_of");
  require(windows_held && make && on_start && on_finish && on_destroy && on_config && on_select && on_message && on_surface && on_size && on_gone && on_measure && on_insets && on_touch
          && do_commit && do_compose && do_finish && do_delete && do_replace && do_ask && do_hide && do_act && do_key && do_erase && do_tap && do_sound && do_bar && do_resize && do_edit && action_of && asset_sum && no_asset && assets_open, "the entries");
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
  table[24] = (uintptr_t)same;
  table[25] = (uintptr_t)new_local;
  table[30] = (uintptr_t)new_object;
  table[31] = (uintptr_t)get_class;
  table[32] = (uintptr_t)instance;
  table[33] = (uintptr_t)member;
  table[36] = (uintptr_t)object;
  table[39] = (uintptr_t)bcall;
  table[51] = (uintptr_t)icall;
  table[54] = (uintptr_t)jcall;
  table[57] = (uintptr_t)fcall;
  table[63] = (uintptr_t)vcall;
  table[93] = (uintptr_t)nonvirtual;
  table[94] = (uintptr_t)member;
  table[95] = (uintptr_t)object_field;
  table[100] = (uintptr_t)int_field;
  table[102] = (uintptr_t)float_field;
  table[113] = (uintptr_t)member;
  table[116] = (uintptr_t)static_object;
  table[144] = (uintptr_t)member;
  table[151] = (uintptr_t)get_long;
  table[160] = (uintptr_t)set_long;
  table[163] = (uintptr_t)new_string;
  table[168] = (uintptr_t)utf_length;
  table[169] = (uintptr_t)utf_chars;
  table[170] = (uintptr_t)utf_release;
  env = (uintptr_t)table;
  uintptr_t e = (uintptr_t)&env;
  int *fds = (int *)ctx, *held = (int *)ctx + 58;
  ctx[4] = e;
  require(pipe(fds) == 0 && pipe(fds + 2) == 0, "the pipes of the loop");
  pthread_t thread;
  require(pthread_create(&thread, 0, loop, 0) == 0, "the thread of the loop");
  live = 1;
  uintptr_t c = (uintptr_t)ctx;
  // The media browser of the app holds the loop too.
  *held = 1;

  uintptr_t board = make(e, SERVICE);
  require(board == VIEW && made_with == SERVICE, "input_view makes an object of the view class with the service");
  require(*held == 9, "input_view holds the loop with the bit of the input method");
  require(globals == 3 && handlers == 1 && handler_callback == SERVICE, "the service, its Handler and the view each have one global reference");
  require(added == 1 && keys_field != 0 && board_field == keys_field && seen[0] == 0, "the view is the callback of its holder, and the two classes have one table");

  // 240 dp at 2.75 pixels to the dp, and the width of an AT_MOST size.
  on_measure(e, board, (int32_t)0x80000000 | 1080);
  require(measured_width == 1080 && measured_height == 660, "the view takes the width of its parent and its own height");

  // A system bar of 126 pixels covers the bottom of the view.
  inset_bottom = 126;
  require(on_insets(e, board, INSETS) == INSETS && layouts == 0 && sent_what == 16 && waits == 0, "new insets ask for a layout after the present one");
  require(on_message(e, SERVICE, MESSAGE) == 1 && layouts == 1, "the layout for the new insets");
  expect("81:126;", "the loop gets the height of the bar");
  on_measure(e, board, (int32_t)0x80000000 | 1080);
  require(measured_height == 786, "the view is higher by the height of the bar");
  require(on_insets(e, board, INSETS) == INSETS && layouts == 1 && seen[0] == 0, "the same insets do nothing");
  inset_bottom = 0;
  require(on_insets(e, board, INSETS) == INSETS && on_message(e, SERVICE, MESSAGE) == 1 && layouts == 2, "the bar goes");
  expect("81:0;", "the loop gets the height 0");

  on_start(e, SERVICE, INFO, 1);
  on_surface(e, board, HOLDER);
  on_size(e, board, HOLDER, 1080, 660);
  expect("73:f1 131073x6 w0 h0;75:f0 0x0 w10700 h1;76:f0 1080x660 w10700 h1;", "the keys start for an editor and get a surface");
  require(on_touch(e, board, MOTION) == 1, "the view takes the touch");
  expect("78:f0 0x1 w0 h1;(3/1 10050,20025 1234000000)", "a touch of one pointer");
  on_select(e, SERVICE, 7, 9);
  require(moves == 709, "InputMethodService gets the new selection");
  expect("-2:f0 7x9 w0 h1;", "the loop gets the new selection");

  // Each command goes to the Handler, and the main thread runs it.
  require(do_commit(c) == 1 && sends == 1 && sent_what == 1 && !strcmp(string_of(sent_obj), "Hello"), "commit sends its text");
  require(on_message(e, SERVICE, MESSAGE) == 1, "the message needs no other handler");
  require(do_compose(c) == 1 && sent_what == 2 && on_message(e, SERVICE, MESSAGE) == 1, "compose");
  require(do_finish(c) == 1 && sent_what == 3 && sent_obj == 0 && on_message(e, SERVICE, MESSAGE) == 1, "finish");
  require(do_delete(c, 4, 70000) == 1 && sent_what == 4 && on_message(e, SERVICE, MESSAGE) == 1, "delete");
  for (int k = 2; k <= 7; k++) require(action_of(k) == k && do_act(c, k) == 1 && sent_what == 7 && sent_arg == k, "the value of each action");
  require(do_act(c, 8) == 0, "an editor with no action");
  static const int32_t menu[6] = {16908319, 16908320, 16908321, 16908322, 16908338, 16908339};
  for (int k = 0; k < 6; k++) require(do_edit(c, k) == 1 && sent_what == 11 && sent_arg == menu[k], "the value of each command of the menu");
  for (int k = 0; k < 4; k++) require(do_sound(c, k) == 1 && sent_what == 14 && sent_arg == 5 + k, "the value of each sound");
  require(do_act(c, 3) == 1 && sent_what == 7 && on_message(e, SERVICE, MESSAGE) == 1, "act");
  require(do_edit(c, 4) == 1 && sent_what == 11 && on_message(e, SERVICE, MESSAGE) == 1, "edit");
  require(do_key(c) == 1 && sent_what == 8 && on_message(e, SERVICE, MESSAGE) == 1 && key_sent == 21, "key sends the key to the left");
  require(do_tap(c) == 1 && sent_what == 9 && on_message(e, SERVICE, MESSAGE) == 1 && taps == 1, "tap gives the vibration of a key");
  require(do_sound(c, 2) == 1 && sent_what == 14 && on_message(e, SERVICE, MESSAGE) == 1 && sounds == 1, "sound plays the sound of a key");
  old = 1;
  require(do_bar(c, 1) == 1 && sent_what == 15 && on_message(e, SERVICE, MESSAGE) == 1 && bar == -1, "Android 10 has no color for the bar");
  old = 0;
  require(do_bar(c, 1) == 1 && on_message(e, SERVICE, MESSAGE) == 1 && bar == 16, "the buttons of the bar are dark on a light view");
  require(do_bar(c, 0) == 1 && on_message(e, SERVICE, MESSAGE) == 1 && bar == 0, "the buttons of the bar are light on a dark view");
  require(do_resize(c, 300) == 1 && sent_what == 10 && sent_arg == 300 && on_message(e, SERVICE, MESSAGE) == 1 && layouts == 3, "resize asks for a layout");
  on_measure(e, board, (int32_t)0x80000000 | 1080);
  require(measured_height == 825, "the view has its new height: 300 dp at 2.75 pixels to the dp");
  on_config(e, SERVICE, CONFIG);
  require(configs == 1 && sent_what == 12 && waits == 500 && visibility == 0, "a new configuration waits before the window hides");
  on_message(e, SERVICE, MESSAGE);
  require(visibility == 4 && sent_what == 13 && waits == 100, "the window hides for a moment");
  on_message(e, SERVICE, MESSAGE);
  require(visibility == 0, "the window shows again");
  visibility = 8;
  on_message(e, SERVICE, MESSAGE);
  require(visibility == 8, "a window that Android hid stays hidden");
  on_config(e, SERVICE, CONFIG);
  on_message(e, SERVICE, MESSAGE);
  require(visibility == 8 && sent_what == 12, "a hidden window does not show at a new configuration");
  visibility = 0;
  dots = 2.0f;
  on_measure(e, board, (int32_t)0x80000000 | 1768);
  require(measured_width == 1768 && measured_height == 600, "the view that stays has the size for the new screen");
  dots = 2.75f;
  called("commitText('Hello',1);setComposingText('wor',1);finishComposingText();deleteSurroundingText(4,32767);performEditorAction(3);performContextMenuAction(16908338);", "the calls of the InputConnection");
  require(action_of(3) == 3 && action_of(6) == 6 && action_of(0) == 0 && action_of(1) == 0 && action_of(1073741827) == 0 && action_of(33554436) == 4, "the action of the Enter key of an editor");
  require(do_ask(c, 64) == 1 && sent_what == 5 && on_message(e, SERVICE, MESSAGE) == 1 && asked == 64, "ask_before");
  expect("79:'Dear Sam,';", "the text before the cursor comes as Before");

  // replace changes the text in one step: the composing text does not go.
  require(do_replace(c, 3, 4, 1) == 1 && sent_what == 19 && on_message(e, SERVICE, MESSAGE) == 1, "replace");
  called("beginBatchEdit;setComposingRegion(23,30);setComposingText('now\nyes and',1);setComposingRegion(30,34);endBatchEdit;", "replace keeps the composing text on the screen");
  require(do_replace(c, 3, 4, 0) == 1 && on_message(e, SERVICE, MESSAGE) == 1, "replace with no composing text after it");
  called("beginBatchEdit;setComposingRegion(23,30);setComposingText('now\nyes',1);finishComposingText();endBatchEdit;", "replace ends the composing text");
  // An editor with no place of the cursor, with a selection, or with less
  // text gets the change in steps.
  cursor = -1;
  require(do_replace(c, 3, 4, 1) == 1 && on_message(e, SERVICE, MESSAGE) == 1, "replace with no place of the cursor");
  called("beginBatchEdit;commitText('',1);deleteSurroundingText(3,0);commitText('now\nyes',1);setComposingText(' and',1);endBatchEdit;", "replace in steps");
  cursor = 30, selection_end = 31;
  require(do_replace(c, 3, 4, 1) == 1 && on_message(e, SERVICE, MESSAGE) == 1, "replace with a selection");
  called("beginBatchEdit;commitText('',1);deleteSurroundingText(3,0);commitText('now\nyes',1);setComposingText(' and',1);endBatchEdit;", "replace with a selection goes in steps");
  selection_end = cursor = 12;
  require(do_replace(c, 9, 4, 1) == 1 && on_message(e, SERVICE, MESSAGE) == 1, "replace of more than the text");
  called("beginBatchEdit;commitText('',1);deleteSurroundingText(9,0);commitText('now\nyes',1);setComposingText(' and',1);endBatchEdit;", "replace of more than the text goes in steps");
  selection_end = cursor = 30;

  // erase reads the editor and changes it in one command, so no key goes
  // to an editor that gives its text.
  key_sent = asked = 0;
  require(do_erase(c) == 1 && sent_what == 18 && on_message(e, SERVICE, MESSAGE) == 1 && asked == 64, "erase reads the text before the cursor");
  before = "ok \xf0\x9f\x91\x8d\xf0\x9f\x8f\xbd";
  require(do_erase(c) == 1 && on_message(e, SERVICE, MESSAGE) == 1, "erase of an emoji with a skin tone");
  selected = "Sam";
  require(do_erase(c) == 1 && on_message(e, SERVICE, MESSAGE) == 1 && key_sent == 0, "erase of a selection");
  selected = 0;
  called("deleteSurroundingText(1,0);deleteSurroundingText(4,0);finishComposingText();commitText('',1);", "erase removes a character, a whole emoji, and the selection");
  before = "";
  require(do_erase(c) == 1 && on_message(e, SERVICE, MESSAGE) == 1 && key_sent == 67 && calls[0] == 0, "erase sends the Delete key when the editor gives no text");
  before = "Dear Sam,";
  require(do_hide(c) == 1 && on_message(e, SERVICE, MESSAGE) == 1 && hides == 1, "hide closes the keys");

  // The loop has no activity, so an asset comes from the Application Context.
  require(ctx[2] == 0, "the loop has no activity");
  ctx[21] = APP;
  require(asset_sum(c) == 5 * 1000 + 'a' + 'b' + 'c' + 'd' + 'e' && *assets_open == 0, "an asset with no activity, read in parts and closed");
  require(no_asset(c) == 1 && *assets_open == 0, "no asset of that name");
  ctx[21] = 0;
  require(no_asset(c) == 1, "no asset with no Application Context");

  // With no editor, a command does nothing, and ask_before gives "".
  has_editor = 0;
  require(do_commit(c) == 1 && on_message(e, SERVICE, MESSAGE) == 1 && calls[0] == 0, "a commit with no editor");
  require(do_ask(c, 8) == 1 && on_message(e, SERVICE, MESSAGE) == 1, "ask_before with no editor");
  expect("79:'';", "an empty text with no editor");
  key_sent = 0;
  require(do_erase(c) == 1 && on_message(e, SERVICE, MESSAGE) == 1 && key_sent == 0 && calls[0] == 0, "erase with no editor");
  has_editor = 1;

  // A new view takes the place of the old one: the window of the old view
  // goes, and its callbacks send nothing.
  uintptr_t turned = make(e, SERVICE);
  require(turned == VIEW + 1 && globals == 3 && handlers == 1 && *windows_held == 0, "a second view, with no second Handler");
  expect("77:f0 0x0 w10700 h1;", "the window of the old view goes");
  inset_bottom = 126;
  int asked_before = layouts;
  require(on_insets(e, turned, INSETS) == INSETS && on_message(e, SERVICE, MESSAGE) == 1 && layouts == asked_before + 1, "a bar below the second view");
  expect("81:126;", "the loop gets the bar of the second view");
  on_surface(e, turned, HOLDER + 1);
  on_gone(e, board, HOLDER);
  on_size(e, board, HOLDER, 5, 5);
  require(on_touch(e, board, MOTION) == 1, "the old view takes its touch");
  expect("75:f0 0x0 w10701 h1;", "the old view sends nothing");
  on_finish(e);
  on_gone(e, turned, HOLDER + 1);
  expect("74;77:f0 0x0 w10701 h1;", "the keys go, and then the surface");
  require(*windows_held == 0, "the view holds no window after SurfaceDestroyed");

  // A view class with no constructor from a context gives null, and the
  // view before it stays.
  no_ctor = 1;
  require(make(e, SERVICE) == 0 && globals == 3, "no view from a class with no constructor");
  no_ctor = 0;

  on_surface(e, turned, HOLDER + 1);
  seen[0] = 0;
  on_destroy(e, SERVICE);
  expect("77:f0 0x0 w10701 h1;80;0;", "onDestroy takes the window, sends Destroyed, and wakes the loop to read its holders");
  require(*held == 1 && supers == 1 && globals == 0 && *windows_held == 0, "onDestroy lets go the bit of the input method only, and each reference");
  require(do_commit(c) == 0 && sends == 43, "no command after onDestroy");

  // A service that is not a Handler.Callback takes no command.
  callbacks = 0;
  uintptr_t plain = make(e, SERVICE);
  require(plain == VIEW + 2 && globals == 2 && do_commit(c) == 0, "a service with no Handler");
  // The next service has a new loop, which does not know the bar.
  seen[0] = 0;
  require(on_insets(e, plain, INSETS) == INSETS && layouts == asked_before + 1, "the same bar needs no layout");
  expect("81:126;", "the loop of the next service gets the same bar");
  require(on_insets(e, plain, INSETS) == INSETS && seen[0] == 0, "the loop gets the bar one time");
  on_destroy(e, SERVICE);
  require(globals == 0, "the service with no Handler leaves nothing");

  // When the loop is gone, a surface still comes and goes.
  callbacks = 1;
  seen[0] = 0;
  uintptr_t alone = make(e, SERVICE);
  live = 0;
  on_surface(e, alone, HOLDER + 3);
  require(*windows_held == 1, "a view holds its window with no loop");
  on_gone(e, alone, HOLDER + 3);
  on_destroy(e, SERVICE);
  require(*windows_held == 0 && globals == 0 && seen[0] == 0, "a view with no loop leaves nothing");
  return 0;
}
`
	androidMockCheck(t, src, "make,on_start,on_finish,on_config,on_select,on_destroy,on_message,on_surface,on_size,on_gone,on_measure,on_insets,on_touch,do_commit,do_compose,do_finish,do_delete,do_replace,do_ask,do_hide,do_act,do_key,do_erase,do_tap,do_sound,do_bar,do_resize,do_edit,action_of,asset_sum,no_asset", check, android)
}
