# Android speech output

This module reads a text aloud with the `TextToSpeech` of Android, for an app of `std/android`. The loop of the app needs no activity, so a service can use it.

## Model

Android gives an app a `TextToSpeech`, which sends a text to the speech engine of the device. A device can have no such engine.

A `TextToSpeech` calls its listeners on the main thread of the app, or on a thread of its own. The loop thread does not call it: each function of the loop thread sends a command to the main thread through `std/android/handler`. The main thread runs the commands in their order.

The module declares two classes, so the APK of an app that imports this module holds them:

- `dev.fern.android.Voice` extends `java.util.concurrent.atomic.AtomicReference`, and it implements `android.os.Handler$Callback` and `android.speech.tts.TextToSpeech$OnInitListener`. `new` makes one object of the class for each voice. The object holds its `TextToSpeech`, so the main thread finds it with no table.
- `dev.fern.android.VoiceEnd` extends `android.speech.tts.UtteranceProgressListener`. The `TextToSpeech` tells it when a text ends.

The listeners send each change to the live loop of the app with `android.tell`. The loop gives it to the app as a `Posted` event. `event` decodes it:

- `Ready` comes one time after `new`, when the engine can speak. A `say` before it speaks nothing.
- `Done` comes when the engine spoke all the text of a `say`. It does not come after a `stop`, or after a newer `say`.
- `Failed` has a `Fault`, which tells the cause. `message` gives it in words. After `new`, it tells that the device has no engine that the app can use. After `say`, it tells that the engine did not speak the text.

`say` speaks in the language of the device, or in the language of the last `set_language`. It stops the text of an earlier `say`. The engine takes 4000 characters at most in one call, so `say` sends a long text in pieces. `pieces` cuts the text at the end of a sentence where it can.

`set_language(ctx, voice, tag)` gives the voice the language of a BCP 47 tag, such as `fr` or `pt-BR`. The tag `""` is the language of the device. An engine that does not have the language speaks in the language of the device. A `set_language` before `Ready` does nothing.

From Android 11 an app sees the speech engine only when its manifest has a query for it. `fern -apk` writes that query for an app that has a class that implements `android.speech.tts.TextToSpeech$OnInitListener`.

## Contracts

Call `new`, `say`, `set_language`, `stop`, `close` and `event` on the loop thread. Call `close` one time for each voice before Destroy.

`say`, `set_language` and `stop` do not wait for the main thread. They are true when each command went to the main thread.

Give each `Posted` event to `event` one time.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>

<<pieces>>

<<the voice>>

<<the main thread>>

<<the listeners>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads a text aloud with the TextToSpeech of Android.
import "core/cmp";
import "std/android";
import "std/android/handler";
import "std/android/voice/bindings";
import "std/jni";
import "std/log";
import "std/result";
```

### `events`

The listeners send each change as a `Posted` event of the kind 98 or 99. The argument is 0, or an `ERROR_` code. Kind 98 comes from `onInit`, and kind 99 comes from the end of a text.

```fern
<<events>>=
pub enum Change { Ready, Done, Failed(Fault) }

const STARTED: i32 = 98;

const ENDED: i32 = 99;

// Why the engine failed: the ERROR_ codes of
// android.speech.tts.TextToSpeech. `Unknown` is its ERROR, which gives no
// cause. `Other` has a code that this module does not name.
@derive(cmp.Eq)
pub enum Fault { Unknown, Synthesis, Service, Output, Network, NetworkTimeout, InvalidRequest, NotInstalledYet, Other(i32) }

const ERROR: i32 = -1;

function fault_of(code: i32): Fault {
  match code {
    ERROR => Unknown,
    -3 => Synthesis,
    -4 => Service,
    -5 => Output,
    -6 => Network,
    -7 => NetworkTimeout,
    -8 => InvalidRequest,
    -9 => NotInstalledYet,
    _ => Other(code),
  }
}

// The cause in words, for a log or for the person.
pub function (f: Fault) message(): string {
  match f {
    Unknown => "no cause given",
    Synthesis => "the engine cannot speak the text",
    Service => "the speech service failed",
    Output => "the audio output failed",
    Network => "the network failed",
    NetworkTimeout => "the network is too slow",
    InvalidRequest => "the request is not valid",
    NotInstalledYet => "the voice is not installed yet",
    Other(code) => "error " + code.to_string(),
  }
}

// The change of a Posted event of this module, or None for each other
// event.
pub function event(e: android.Event): Option[Change] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if kind != STARTED && kind != ENDED {
    return None;
  }
  let code = arg as i32;
  if code != 0 {
    return Some(Failed(fault_of(code)));
  }
  Some(if kind == STARTED { Ready } else { Done })
}
```

### `pieces`

A piece ends after a full stop, a question mark, an exclamation mark or a line feed, when the piece has one. If not, it ends at a space. If the piece has no space, it ends at the limit.

```fern
<<pieces>>=
// The most bytes of one piece of `say`. A character of Java is not longer
// than a byte of UTF-8, so a piece is below the 4000 characters that the
// engine takes.
pub const PIECE: i32 = 3000;

function ends_sentence(c: string): bool {
  c == "." || c == "?" || c == "!" || c == "\n"
}

// The index after the best end of a piece of `cs` that starts at `start`
// and has `limit` bytes at most. It is `cs.len()` when the remaining text
// is one piece.
function cut(cs: string[], start: i32, limit: i32): i32 {
  let bytes = 0;
  let sentence = -1;
  let space = -1;
  let i = start;
  while i < cs.len() {
    bytes += cs[i].len();
    if bytes > limit {
      break;
    }
    i += 1;
    if ends_sentence(cs[i - 1]) {
      sentence = i;
    } else if cs[i - 1] == " " {
      space = i;
    }
  }
  if i == cs.len() {
    return i;
  }
  if sentence > start {
    return sentence;
  }
  if space > start {
    return space;
  }
  if i > start { i } else { start + 1 }
}

// `text` in pieces of `limit` bytes at most, with no empty piece. A
// character that is longer than the limit is a piece of its own.
pub function pieces(text: string, limit: i32): string[] {
  let cs: string[] = [];
  for c in text.chars() {
    cs = cs.append(c.to_string());
  }
  let out: string[] = [];
  let start = 0;
  while start < cs.len() {
    let end = cut(cs, start, limit);
    let piece = cs.slice(start, end).join("").trim();
    if piece.len() > 0 {
      out = out.append(piece);
    }
    start = end;
  }
  out
}
```

### `the voice`

The commands are the `what` of a message. `CREATE` has the activity as its object. `SAY` has a piece of the text as a Java string. Its number tells whether the piece is the first one, and whether it is the last one.

```fern
<<the voice>>=
// The global reference of the listener object, and the Handler that gives
// it the commands.
pub struct Voice { listener: jni.Global, handler: handler.Handler }

const CLASS: string = "dev.fern.android.Voice";

const END_CLASS: string = "dev.fern.android.VoiceEnd";

const CREATE: i32 = 1;

const SAY: i32 = 2;

const STOP: i32 = 3;

const RELEASE: i32 = 4;

const LANGUAGE: i32 = 5;

// The bits of the number of a SAY command.
const FIRST: i32 = 1;

const LAST: i32 = 2;

function made(e: jni.Env, activity: bindings.Context): Result[Voice, jni.JavaError] {
  let c = bindings.classes(e)?;
  defer c.release(e);
  let loader = c.context.get_class_loader(e, activity)?;
  let class = c.class_loader.load_class(e, loader, CLASS)?;
  let listener = c.class.new_instance(e, class)?;
  let commands = handler.new(e, listener)?;
  let kept = jni.new_global_ref(e, listener);
  if kept.is_null() {
    commands.close(e);
    jni.check(e)?;
    return Err(jni.JavaError { text: "voice listener reference is null" });
  }
  Ok(Voice { listener: kept, handler: commands })
}

function forget(e: jni.Env, v: Voice): () {
  v.handler.close(e);
  jni.delete_global_ref(e, v.listener);
}

// A voice, or None when the app cannot make one. The main thread makes
// its TextToSpeech with the activity as its context, or with the
// Application Context when the loop has no activity. Ready or Failed
// comes after it.
pub function new(ctx: android.App): Option[Voice] {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return None;
  }
  defer jni.pop_local_frame(e, jni.null());
  let activity = android.activity_object(ctx);
  let Ok(v) = made(e, unsafe { bindings.context_from_raw(activity.raw()) }) else {
    return None;
  };
  if !v.handler.send(e, CREATE, 0, activity) {
    forget(e, v);
    return None;
  }
  Some(v)
}

function send(ctx: android.App, v: Voice, what: i32): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  v.handler.send(e, what, 0, jni.null())
}

// Sends the command `what` with the number `bits` and the text `words`
// to the main thread.
function send_text(ctx: android.App, v: Voice, what: i32, bits: i32, words: string): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  let text = jni.new_string(e, words);
  if jni.check(e).is_err() || text.is_null() {
    return false;
  }
  v.handler.send(e, what, bits, text.object())
}

// Speaks `text` in the language of the voice, in the place of the text
// of an earlier `say`. Done comes after the last word. A text with no
// words speaks nothing, and gives false.
pub function say(ctx: android.App, v: Voice, text: string): bool {
  let parts = pieces(text, PIECE);
  for i in 0..parts.len() {
    let bits = (if i == 0 { FIRST } else { 0 }) | (if i == parts.len() - 1 { LAST } else { 0 });
    if !send_text(ctx, v, SAY, bits, parts[i]) {
      return false;
    }
  }
  parts.len() > 0
}

// Gives the voice the language of the BCP 47 tag `tag`, such as "fr" or
// "pt-BR". The tag "" is the language of the device. An engine that
// does not have the language speaks in the language of the device. No
// event comes.
pub function set_language(ctx: android.App, v: Voice, tag: string): bool {
  if tag == "" { send(ctx, v, LANGUAGE) } else { send_text(ctx, v, LANGUAGE, 0, tag) }
}

// Tells the engine to speak no more. No event comes.
pub function stop(ctx: android.App, v: Voice): bool {
  send(ctx, v, STOP)
}

// Shuts the TextToSpeech down on the main thread, and deletes the
// references of the loop thread. Call it before Destroy.
pub function close(ctx: android.App, v: Voice): () {
  let sent = send(ctx, v, RELEASE);
  forget(android.env(ctx), v);
}
```

### `the main thread`

`handle` runs on the main thread, in the native `handleMessage` of the listener. It finds the classes in a local frame, and lets them go at its end. A command before `CREATE` or after `RELEASE` does nothing.

The first piece of a text goes in the place of the queue of the engine. Each other piece goes to the end of the queue. The last piece has the utterance identifier `end`, and `Done` comes only for it.

```fern
<<the main thread>>=
// The queue modes of TextToSpeech.speak.
const QUEUE_FLUSH: i32 = 0;

const QUEUE_ADD: i32 = 1;

const LAST_ID: string = "end";

const PART_ID: string = "part";

// Runs one command. It gives 1, as the message needs no other handler.
function handle(e: jni.Env, listener: usize, msg: jni.Object): u8 {
  if !jni.push_local_frame(e, 32) {
    return 0u8;
  }
  defer jni.pop_local_frame(e, jni.null());
  match bindings.classes(e) {
    Ok(c) => {
      if let Err(err) = command(e, c, listener, msg) {
        log.warn("voice: a command failed: " + err.message());
      }
      c.release(e);
    },
    Err(err) => {
      log.warn("voice: no classes: " + err.message());
    }
  }
  1u8
}

function command(e: jni.Env, c: bindings.Classes, listener: usize, msg: jni.Object): Result[(), jni.JavaError] {
  let m = handler.command(e, msg)?;
  let box = unsafe { bindings.atomic_reference_from_raw(listener) };
  if m.what == CREATE {
    return create(e, c, box, unsafe { bindings.context_from_raw(m.obj.raw()) });
  }
  let held = c.atomic_reference.get(e, box)?;
  if held.raw() == 0 as usize {
    return Ok(());
  }
  let t = unsafe { bindings.text_to_speech_from_raw(held.raw()) };
  if m.what == SAY {
    return speak(e, c, t, m.obj.raw(), m.arg);
  }
  if m.what == STOP {
    let stopped = c.text_to_speech.stop(e, t)?;
    return Ok(());
  }
  if m.what == LANGUAGE {
    return language(e, c, t, m.obj.object());
  }
  if m.what == RELEASE {
    c.atomic_reference.set(e, box, unsafe { jni.object_from_raw(0 as usize) })?;
    return c.text_to_speech.shutdown(e, t);
  }
  Ok(())
}

// Makes the TextToSpeech of the listener `box`, which holds it. The
// engine calls onInit of the listener when it can speak.
function create(e: jni.Env, c: bindings.Classes, box: bindings.AtomicReference, activity: bindings.Context): Result[(), jni.JavaError] {
  let loader = c.context.get_class_loader(e, activity)?;
  let class = c.class_loader.load_class(e, loader, END_CLASS)?;
  let end = c.class.new_instance(e, class)?;
  let t = c.text_to_speech.new(e, activity, unsafe { bindings.text_to_speech_on_init_listener_from_raw(box.raw()) })?;
  if let Err(err) = c.text_to_speech.set_on_utterance_progress_listener(e, t, unsafe { bindings.utterance_progress_listener_from_raw(end.raw()) }) {
    let gone = c.text_to_speech.shutdown(e, t);
    return Err(err);
  }
  c.atomic_reference.set(e, box, t.object())
}

// Gives the piece `text`, a Java string, to the engine. A piece that the
// engine does not take is a Failed event.
function speak(e: jni.Env, c: bindings.Classes, t: bindings.TextToSpeech, text: usize, bits: i32): Result[(), jni.JavaError] {
  let mode = if (bits & FIRST) != 0 { QUEUE_FLUSH } else { QUEUE_ADD };
  let id = if (bits & LAST) != 0 { LAST_ID } else { PART_ID };
  let took = c.text_to_speech.speak(e, t, unsafe { jni.object_from_raw(text) }, mode, unsafe { bindings.bundle_from_raw(0 as usize) }, id)?;
  if took != 0 {
    let sent = android.tell(e, ENDED, took as usize);
  }
  Ok(())
}

// Gives the engine the language of `tag`, a Java string of a BCP 47
// tag. No string is the language of the device. A result of
// `setLanguage` below 0 tells that the engine does not have the
// language. The engine then gets the language of the device.
function language(e: jni.Env, c: bindings.Classes, t: bindings.TextToSpeech, tag: jni.Object): Result[(), jni.JavaError] {
  let own = c.locale.get_default(e)?;
  if tag.is_null() {
    let set = c.text_to_speech.set_language(e, t, own)?;
    return Ok(());
  }
  let asked = c.locale.for_language_tag(e, jni.string_of(e, tag))?;
  if c.text_to_speech.set_language(e, t, asked)? < 0 {
    let set = c.text_to_speech.set_language(e, t, own)?;
  }
  Ok(())
}

// Whether the utterance identifier `id`, a Java string, is the one of the
// last piece of a text.
function last(e: jni.Env, id: jni.Object): bool {
  if id.is_null() || !jni.push_local_frame(e, 8) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  jni.string_of(e, id) == LAST_ID
}
```

### `the listeners`

The system calls `onInit` on the main thread, and the methods of `VoiceEnd` on a thread of the `TextToSpeech`. An error of a piece is `Failed`, and the engine speaks no more pieces of that text. The system calls `onError` with an error code. `UtteranceProgressListener` also has an abstract `onError` with no code, so the class declares both.

```fern
<<the listeners>>=
@jni("dev.fern.android.Voice extends java.util.concurrent.atomic.AtomicReference implements android.os.Handler$Callback, android.speech.tts.TextToSpeech$OnInitListener", "boolean handleMessage(android.os.Message)")
pub function handle_message(env: jni.Env, thiz: jni.Object, msg: jni.Object): u8 {
  handle(env, thiz.raw(), msg)
}

@jni("dev.fern.android.Voice", "void onInit(int)")
pub function on_init(env: jni.Env, thiz: jni.Object, status: i32): () {
  let sent = android.tell(env, STARTED, status as usize);
}

@jni("dev.fern.android.VoiceEnd extends android.speech.tts.UtteranceProgressListener", "void onStart(java.lang.String)")
pub function on_start(env: jni.Env, thiz: jni.Object, id: jni.Object): () {}

@jni("dev.fern.android.VoiceEnd", "void onDone(java.lang.String)")
pub function on_done(env: jni.Env, thiz: jni.Object, id: jni.Object): () {
  if last(env, id) {
    let sent = android.tell(env, ENDED, 0 as usize);
  }
}

@jni("dev.fern.android.VoiceEnd", "void onError(java.lang.String)")
pub function on_error(env: jni.Env, thiz: jni.Object, id: jni.Object): () {
  let sent = android.tell(env, ENDED, ERROR as usize);
}

@jni("dev.fern.android.VoiceEnd", "void onError(java.lang.String, int)")
pub function on_error_code(env: jni.Env, thiz: jni.Object, id: jni.Object, code: i32): () {
  let sent = android.tell(env, ENDED, code as usize);
}
```
