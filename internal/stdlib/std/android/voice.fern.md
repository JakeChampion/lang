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
- `Failed` has an `ERROR_` code of `TextToSpeech`. After `new`, it tells that the device has no engine that the app can use. After `say`, it tells that the engine did not speak the text.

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
pub enum Change { Ready, Done, Failed(i32) }

const STARTED: i32 = 98;

const ENDED: i32 = 99;

// The ERROR_ codes of android.speech.tts.TextToSpeech.
pub const ERROR: i32 = -1;

pub const ERROR_SYNTHESIS: i32 = -3;

pub const ERROR_SERVICE: i32 = -4;

pub const ERROR_OUTPUT: i32 = -5;

pub const ERROR_NETWORK: i32 = -6;

pub const ERROR_NETWORK_TIMEOUT: i32 = -7;

pub const ERROR_INVALID_REQUEST: i32 = -8;

pub const ERROR_NOT_INSTALLED_YET: i32 = -9;

// The change of a Posted event of this module, or None for each other
// event.
pub function event(e: android.Event): Option[Change] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if (kind != STARTED && kind != ENDED) {
    return None;
  }
  let code = arg as i32;
  if (code != 0) {
    return Some(Failed(code));
  }
  return Some(if (kind == STARTED) { Ready } else { Done });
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

function ends_sentence(c: string): boolean {
  return c == "." || c == "?" || c == "!" || c == "\n";
}

// The index after the best end of a piece of `cs` that starts at `start`
// and has `limit` bytes at most. It is `cs.len()` when the remaining text
// is one piece.
function cut(cs: string[], start: i32, limit: i32): i32 {
  let bytes = 0;
  let sentence = -1;
  let space = -1;
  let i = start;
  while (i < cs.len()) {
    bytes += cs[i].len();
    if (bytes > limit) {
      break;
    }
    i += 1;
    if (ends_sentence(cs[i - 1])) {
      sentence = i;
    } else if (cs[i - 1] == " ") {
      space = i;
    }
  }
  if (i == cs.len()) {
    return i;
  }
  if (sentence > start) {
    return sentence;
  }
  if (space > start) {
    return space;
  }
  return if (i > start) { i } else { start + 1 };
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
  while (start < cs.len()) {
    let end = cut(cs, start, limit);
    let piece = cs.slice(start, end).join("").trim();
    if (piece.len() > 0) {
      out = out.append(piece);
    }
    start = end;
  }
  return out;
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
  let commands = handler.new(e, listener.ref)?;
  let kept = jni.new_global_ref(e, listener.ref);
  if (kept.is_null()) {
    commands.close(e);
    jni.check(e)?;
    return Err(jni.JavaError { text: "voice listener reference is null" });
  }
  return Ok(Voice { listener: kept, handler: commands });
}

function forget(e: jni.Env, v: Voice): void {
  v.handler.close(e);
  jni.delete_global_ref(e, v.listener);
}

// A voice, or None when the app cannot make one. The main thread makes
// its TextToSpeech with the activity as its context, or with the
// Application Context when the loop has no activity. Ready or Failed
// comes after it.
pub function new(ctx: usize): Option[Voice] {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return None;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let activity = android.activity_object(ctx);
  let Ok(v) = made(e, bindings.Context { ref: activity }) else {
    return None;
  };
  if (!v.handler.send(e, CREATE, 0, activity)) {
    forget(e, v);
    return None;
  }
  return Some(v);
}

function send(ctx: usize, v: Voice, what: i32): boolean {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  return v.handler.send(e, what, 0, 0 as usize);
}

// Sends the command `what` with the number `bits` and the text `words`
// to the main thread.
function send_text(ctx: usize, v: Voice, what: i32, bits: i32, words: string): boolean {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let text = jni.new_string(e, words);
  if (jni.check(e).is_err() || text.is_null()) {
    return false;
  }
  return v.handler.send(e, what, bits, text.ref);
}

// Speaks `text` in the language of the voice, in the place of the text
// of an earlier `say`. Done comes after the last word. A text with no
// words speaks nothing, and gives false.
pub function say(ctx: usize, v: Voice, text: string): boolean {
  let parts = pieces(text, PIECE);
  for i in 0..parts.len() {
    let bits = (if (i == 0) { FIRST } else { 0 }) | (if (i == parts.len() - 1) { LAST } else { 0 });
    if (!send_text(ctx, v, SAY, bits, parts[i])) {
      return false;
    }
  }
  return parts.len() > 0;
}

// Gives the voice the language of the BCP 47 tag `tag`, such as "fr" or
// "pt-BR". The tag "" is the language of the device. An engine that
// does not have the language speaks in the language of the device. No
// event comes.
pub function set_language(ctx: usize, v: Voice, tag: string): boolean {
  return if (tag == "") { send(ctx, v, LANGUAGE) } else { send_text(ctx, v, LANGUAGE, 0, tag) };
}

// Tells the engine to speak no more. No event comes.
pub function stop(ctx: usize, v: Voice): boolean {
  return send(ctx, v, STOP);
}

// Shuts the TextToSpeech down on the main thread, and deletes the
// references of the loop thread. Call it before Destroy.
pub function close(ctx: usize, v: Voice): void {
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
function handle(e: jni.Env, listener: usize, msg: usize): u8 {
  if (!jni.push_local_frame(e, 32)) {
    return 0u8;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  match (bindings.classes(e)) {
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
  return 1u8;
}

function command(e: jni.Env, c: bindings.Classes, listener: usize, msg: usize): Result[void, jni.JavaError] {
  let m = handler.command(e, msg)?;
  let box = bindings.AtomicReference { ref: listener };
  if (m.what == CREATE) {
    return create(e, c, box, bindings.Context { ref: m.obj.ref });
  }
  let held = c.atomic_reference.get(e, box)?;
  if (held.ref == 0 as usize) {
    return Ok(());
  }
  let t = bindings.TextToSpeech { ref: held.ref };
  if (m.what == SAY) {
    return speak(e, c, t, m.obj.ref, m.arg);
  }
  if (m.what == STOP) {
    let stopped = c.text_to_speech.stop(e, t)?;
    return Ok(());
  }
  if (m.what == LANGUAGE) {
    return language(e, c, t, m.obj.ref);
  }
  if (m.what == RELEASE) {
    c.atomic_reference.set(e, box, jni.Object { ref: 0 as usize })?;
    return c.text_to_speech.shutdown(e, t);
  }
  return Ok(());
}

// Makes the TextToSpeech of the listener `box`, which holds it. The
// engine calls onInit of the listener when it can speak.
function create(e: jni.Env, c: bindings.Classes, box: bindings.AtomicReference, activity: bindings.Context): Result[void, jni.JavaError] {
  let loader = c.context.get_class_loader(e, activity)?;
  let class = c.class_loader.load_class(e, loader, END_CLASS)?;
  let end = c.class.new_instance(e, class)?;
  let t = c.text_to_speech.new(e, activity, bindings.TextToSpeech_OnInitListener { ref: box.ref })?;
  if let Err(err) = c.text_to_speech.set_on_utterance_progress_listener(e, t, bindings.UtteranceProgressListener { ref: end.ref }) {
    let gone = c.text_to_speech.shutdown(e, t);
    return Err(err);
  }
  return c.atomic_reference.set(e, box, t.object());
}

// Gives the piece `text`, a Java string, to the engine. A piece that the
// engine does not take is a Failed event.
function speak(e: jni.Env, c: bindings.Classes, t: bindings.TextToSpeech, text: usize, bits: i32): Result[void, jni.JavaError] {
  let mode = if ((bits & FIRST) != 0) { QUEUE_FLUSH } else { QUEUE_ADD };
  let id = if ((bits & LAST) != 0) { LAST_ID } else { PART_ID };
  let took = c.text_to_speech.speak(e, t, jni.Object { ref: text }, mode, bindings.Bundle { ref: 0 as usize }, id)?;
  if (took != 0) {
    let sent = android.tell(e, ENDED, took as usize);
  }
  return Ok(());
}

// Gives the engine the language of `tag`, a Java string of a BCP 47
// tag. No string is the language of the device. A result of
// `setLanguage` below 0 tells that the engine does not have the
// language. The engine then gets the language of the device.
function language(e: jni.Env, c: bindings.Classes, t: bindings.TextToSpeech, tag: usize): Result[void, jni.JavaError] {
  let own = c.locale.get_default(e)?;
  if (tag == 0 as usize) {
    let set = c.text_to_speech.set_language(e, t, own)?;
    return Ok(());
  }
  let asked = c.locale.for_language_tag(e, jni.string_of(e, tag))?;
  if (c.text_to_speech.set_language(e, t, asked)? < 0) {
    let set = c.text_to_speech.set_language(e, t, own)?;
  }
  return Ok(());
}

// Whether the utterance identifier `id`, a Java string, is the one of the
// last piece of a text.
function last(e: jni.Env, id: usize): boolean {
  if (id == 0 as usize || !jni.push_local_frame(e, 8)) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  return jni.string_of(e, id) == LAST_ID;
}
```

### `the listeners`

The system calls `onInit` on the main thread, and the methods of `VoiceEnd` on a thread of the `TextToSpeech`. An error of a piece is `Failed`, and the engine speaks no more pieces of that text.

```fern
<<the listeners>>=
@jni("dev.fern.android.Voice extends java.util.concurrent.atomic.AtomicReference implements android.os.Handler$Callback, android.speech.tts.TextToSpeech$OnInitListener", "boolean handleMessage(android.os.Message)")
pub function handle_message(env: jni.Env, thiz: usize, msg: usize): u8 {
  return handle(env, thiz, msg);
}

@jni("dev.fern.android.Voice", "void onInit(int)")
pub function on_init(env: jni.Env, thiz: usize, status: i32): void {
  let sent = android.tell(env, STARTED, status as usize);
}

@jni("dev.fern.android.VoiceEnd extends android.speech.tts.UtteranceProgressListener", "void onStart(java.lang.String)")
pub function on_start(env: jni.Env, thiz: usize, id: usize): void {}

@jni("dev.fern.android.VoiceEnd", "void onDone(java.lang.String)")
pub function on_done(env: jni.Env, thiz: usize, id: usize): void {
  if (last(env, id)) {
    let sent = android.tell(env, ENDED, 0 as usize);
  }
}

@jni("dev.fern.android.VoiceEnd", "void onError(java.lang.String)")
pub function on_error(env: jni.Env, thiz: usize, id: usize): void {
  let sent = android.tell(env, ENDED, ERROR as usize);
}
```
