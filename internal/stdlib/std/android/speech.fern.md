# Android speech recognition

This module recognizes the speech of a person with the `SpeechRecognizer` of Android, for an app of `std/android`. The loop of the app needs no activity, so a service such as an input method can use it.

## Model

Android gives an app a `SpeechRecognizer`, which records from the microphone and gives the words that it hears. The recognition service of the device does the work. A device can have no such service.

A `SpeechRecognizer` takes each call on the main thread of the app, and it calls its listener on that thread. The loop thread does not call it: each function of the loop thread sends a command to the main thread through `std/android/handler`. The main thread runs the commands in their order.

The module declares the class `dev.fern.android.Speech`. It extends `java.util.concurrent.atomic.AtomicReference`, and it implements `android.os.Handler$Callback` and `android.speech.RecognitionListener`. So the APK of an app that imports this module holds that class. `new` makes one object of the class for each recognizer. The object holds its `SpeechRecognizer`, so the main thread finds it with no table.

The listener sends each change to the live loop of the app with `android.tell`. The loop gives it to the app as a `Posted` event. `event` decodes it:

- `Ready` comes when the recognizer listens, after `start`.
- `Partial` has the words that the recognizer hears while the person speaks. Not each recognition service sends it.
- `Words` has the words of the person, after the person stops or after `stop`. The recognizer does not listen after it.
- `Failed` has a `Fault`, which tells the cause. `message` gives it in words. The recognizer does not listen after it.

`new` makes the default recognizer of the device, which can send the audio to a server. `new_on_device` makes a recognizer that does all its work on the device, from Android 12. `available_on_device` tells whether the device has one. Use these two when no audio can leave the device.

`start` listens in the language of a BCP 47 tag, such as `en-US`. An empty tag is the language of the device.

`stop` tells the recognizer to listen no more, and the words that it heard come as `Words`. `cancel` ends the recognition with no event.

An app needs the permission `RECORD_AUDIO`: give `RECORD_AUDIO` to `-apk-permission`. `allowed` tells whether the person gave it, and `ask` shows the dialog. `ask` needs an activity. A `start` with no permission gives `Failed(Permissions)`.

From Android 11 an app sees the recognition service only when its manifest has a query for it. `fern -apk` writes that query for an app that has a class that implements `android.speech.RecognitionListener`.

## Contracts

Call `available`, `available_on_device`, `allowed`, `ask`, `new`, `new_on_device`, `start`, `stop`, `cancel`, `close` and `event` on the loop thread. Call `close` one time for each recognizer before Destroy.

`start`, `stop` and `cancel` do not wait for the main thread. They are true when the command went to the main thread.

Give each `Posted` event to `event` one time. `event` frees the text of a `Partial` or a `Words` event.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>

<<the recognizer>>

<<the main thread>>

<<the listener>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module recognizes speech with the SpeechRecognizer of Android.
import "core/cmp";
import "std/android";
import "std/android/handler";
import "std/android/speech/bindings";
import "std/jni";
import "std/log";
import "std/result";
```

### `events`

The listener runs on the main thread of the app. It sends each change as a `Posted` event of a kind from 42 to 45. The argument of `PARTIAL` and of `WORDS` is a buffer of `android.text_buffer`. The argument of `FAILED` is the error code.

```fern
<<events>>=
pub enum Change { Ready, Partial(string), Words(string), Failed(Fault) }

const READY: i32 = 42;

const PARTIAL: i32 = 43;

const WORDS: i32 = 44;

const FAILED: i32 = 45;

// Why the recognition failed: the ERROR_ codes of
// android.speech.SpeechRecognizer. `NoMatch` is speech with no words, and
// `SpeechTimeout` is no speech. `Other` has a code that this module does
// not name.
@derive(cmp.Eq)
pub enum Fault { NetworkTimeout, Network, Audio, Server, Client, SpeechTimeout, NoMatch, Busy, Permissions, TooManyRequests, Disconnected, LanguageNotSupported, LanguageUnavailable, Other(i32) }

const ERROR_NO_MATCH: i32 = 7;

function fault_of(code: i32): Fault {
  match code {
    1 => NetworkTimeout,
    2 => Network,
    3 => Audio,
    4 => Server,
    5 => Client,
    6 => SpeechTimeout,
    ERROR_NO_MATCH => NoMatch,
    8 => Busy,
    9 => Permissions,
    _ => late_fault_of(code),
  }
}

// The codes that Android 12 added.
function late_fault_of(code: i32): Fault {
  match code {
    10 => TooManyRequests,
    11 => Disconnected,
    12 => LanguageNotSupported,
    13 => LanguageUnavailable,
    _ => Other(code),
  }
}

// True when the recognizer heard no words, and nothing else is wrong.
pub function (f: Fault) no_words(): bool {
  match f {
    SpeechTimeout | NoMatch => true,
    _ => false,
  }
}

// The cause in words, for a log or for the person.
pub function (f: Fault) message(): string {
  match f {
    NetworkTimeout => "the network is too slow",
    Network => "the network failed",
    Audio => "the microphone failed",
    Server => "the server failed",
    Client => "the recognizer failed",
    SpeechTimeout => "no speech",
    NoMatch => "no words",
    Busy => "the recognizer is busy",
    Permissions => "no permission for the microphone",
    TooManyRequests => "too many requests",
    Disconnected => "the server disconnected",
    LanguageNotSupported => "the language is not supported",
    LanguageUnavailable => "the language is not installed",
    Other(code) => "error " + code.to_string(),
  }
}

// The change of a Posted event of this module, or None for each other
// event.
pub function event(e: android.Event): Option[Change] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if kind == READY {
    return Some(Ready);
  }
  if kind == PARTIAL {
    return Some(Partial(android.taken_text(arg)));
  }
  if kind == WORDS {
    return Some(Words(android.taken_text(arg)));
  }
  if kind == FAILED {
    return Some(Failed(fault_of(arg as i32)));
  }
  None
}
```

### `the recognizer`

The commands are the `what` of a message. `CREATE` has the activity as its object, and `START` has the language tag as a Java string.

```fern
<<the recognizer>>=
// The global reference of the listener object, and the Handler that gives
// it the commands.
pub struct Recognizer { listener: jni.Global, handler: handler.Handler }

const CLASS: string = "dev.fern.android.Speech";

const RECORD: string = "android.permission.RECORD_AUDIO";

const CREATE: i32 = 1;

const START: i32 = 2;

const STOP: i32 = 3;

const CANCEL: i32 = 4;

const RELEASE: i32 = 5;

// Whether the person gave the app the permission to record.
pub function allowed(ctx: android.App): bool {
  android.has_permission(ctx, RECORD)
}

// Shows the dialog of the permission. The answer comes with the next Resume.
pub function ask(ctx: android.App): () {
  if !allowed(ctx) {
    android.request_permissions(ctx, [RECORD]);
  }
}

// Whether the device has a recognition service that the app sees.
pub function available(ctx: android.App): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.speech_recognizer_class(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(found) = c.is_recognition_available(e, unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) }) else {
    return false;
  };
  found
}

// Whether the device has a recognition service that does all its work on
// the device. It is false before Android 12.
pub function available_on_device(ctx: android.App): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  let Ok(c) = bindings.speech_recognizer_class(e) else {
    return false;
  };
  defer c.release(e);
  if !c.has_is_on_device_recognition_available() {
    return false;
  }
  let Ok(found) = c.is_on_device_recognition_available(e, unsafe { bindings.context_from_raw(android.activity_object(ctx).raw()) }) else {
    return false;
  };
  found
}

function made(e: jni.Env, activity: bindings.Context): Result[Recognizer, jni.JavaError] {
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
    return Err(jni.JavaError { text: "speech listener reference is null" });
  }
  Ok(Recognizer { listener: kept, handler: commands })
}

function forget(e: jni.Env, r: Recognizer): () {
  r.handler.close(e);
  jni.delete_global_ref(e, r.listener);
}

// A recognizer, or None when the device has no recognition service. The
// main thread makes its SpeechRecognizer with the activity as its context,
// or with the Application Context when the loop has no activity.
pub function new(ctx: android.App): Option[Recognizer] {
  if !available(ctx) {
    return None;
  }
  recognizer(ctx, 0)
}

// A recognizer that does all its work on the device, or None when the
// device has no such recognition service.
pub function new_on_device(ctx: android.App): Option[Recognizer] {
  if !available_on_device(ctx) {
    return None;
  }
  recognizer(ctx, ON_DEVICE)
}

// The number of a CREATE command for a recognizer on the device.
const ON_DEVICE: i32 = 1;

function recognizer(ctx: android.App, where: i32): Option[Recognizer] {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return None;
  }
  defer jni.pop_local_frame(e, jni.null());
  let activity = android.activity_object(ctx);
  let Ok(r) = made(e, unsafe { bindings.context_from_raw(activity.raw()) }) else {
    return None;
  };
  if !r.handler.send(e, CREATE, where, activity) {
    forget(e, r);
    return None;
  }
  Some(r)
}

function send(ctx: android.App, r: Recognizer, what: i32): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  r.handler.send(e, what, 0, jni.null())
}

// Starts to listen for speech in the language of the BCP 47 tag
// `language`, or in the language of the device for an empty tag.
pub function start(ctx: android.App, r: Recognizer, language: string): bool {
  let e = android.env(ctx);
  if !jni.push_local_frame(e, 32) {
    return false;
  }
  defer jni.pop_local_frame(e, jni.null());
  let tag = jni.new_string(e, language);
  if jni.check(e).is_err() || tag.is_null() {
    return false;
  }
  r.handler.send(e, START, 0, tag.object())
}

// Tells the recognizer to listen no more. The words that it heard come
// as Words.
pub function stop(ctx: android.App, r: Recognizer): bool {
  send(ctx, r, STOP)
}

// Ends the recognition with no event.
pub function cancel(ctx: android.App, r: Recognizer): bool {
  send(ctx, r, CANCEL)
}

// Destroys the SpeechRecognizer on the main thread, and deletes the
// references of the loop thread. Call it before Destroy.
pub function close(ctx: android.App, r: Recognizer): () {
  let sent = send(ctx, r, RELEASE);
  forget(android.env(ctx), r);
}
```

### `the main thread`

`handle` runs on the main thread, in the native `handleMessage` of the listener. It finds the classes in a local frame, and lets them go at its end. A command before `CREATE` or after `RELEASE` does nothing.

The intent of `START` asks for free speech, and for the words while the person speaks.

```fern
<<the main thread>>=
const ACTION: string = "android.speech.action.RECOGNIZE_SPEECH";

const EXTRA_MODEL: string = "android.speech.extra.LANGUAGE_MODEL";

const FREE_FORM: string = "free_form";

const EXTRA_PARTIAL: string = "android.speech.extra.PARTIAL_RESULTS";

const EXTRA_LANGUAGE: string = "android.speech.extra.LANGUAGE";

// The key of the words in the Bundle of onResults and onPartialResults.
const RESULTS: string = "results_recognition";

// Runs one command. It gives 1, as the message needs no other handler.
function handle(e: jni.Env, listener: usize, msg: jni.Object): u8 {
  if !jni.push_local_frame(e, 32) {
    return 0u8;
  }
  defer jni.pop_local_frame(e, jni.null());
  match bindings.classes(e) {
    Ok(c) => {
      if let Err(err) = command(e, c, listener, msg) {
        log.warn("speech: a command failed: " + err.message());
      }
      c.release(e);
    },
    Err(err) => {
      log.warn("speech: no classes: " + err.message());
    }
  }
  1u8
}

function command(e: jni.Env, c: bindings.Classes, listener: usize, msg: jni.Object): Result[(), jni.JavaError] {
  let m = handler.command(e, msg)?;
  let box = unsafe { bindings.atomic_reference_from_raw(listener) };
  if m.what == CREATE {
    return create(e, c, box, unsafe { bindings.context_from_raw(m.obj.raw()) }, m.arg == ON_DEVICE);
  }
  let held = c.atomic_reference.get(e, box)?;
  if held.raw() == 0 as usize {
    return Ok(());
  }
  let r = unsafe { bindings.speech_recognizer_from_raw(held.raw()) };
  if m.what == START {
    return listen(e, c, r, jni.string_of(e, m.obj.object()));
  }
  if m.what == STOP {
    return c.speech_recognizer.stop_listening(e, r);
  }
  if m.what == CANCEL {
    return c.speech_recognizer.cancel(e, r);
  }
  if m.what == RELEASE {
    c.atomic_reference.set(e, box, unsafe { jni.object_from_raw(0 as usize) })?;
    return c.speech_recognizer.destroy(e, r);
  }
  Ok(())
}

// Makes the SpeechRecognizer of the listener `box`, which holds it.
function create(e: jni.Env, c: bindings.Classes, box: bindings.AtomicReference, activity: bindings.Context, on_device: bool): Result[(), jni.JavaError] {
  let r = if on_device { c.speech_recognizer.create_on_device_speech_recognizer(e, activity)? } else { c.speech_recognizer.create_speech_recognizer(e, activity)? };
  if r.is_null() {
    return Err(jni.JavaError { text: "no speech recognizer" });
  }
  if let Err(err) = c.speech_recognizer.set_recognition_listener(e, r, unsafe { bindings.recognition_listener_from_raw(box.raw()) }) {
    let gone = c.speech_recognizer.destroy(e, r);
    return Err(err);
  }
  c.atomic_reference.set(e, box, r.object())
}

function listen(e: jni.Env, c: bindings.Classes, r: bindings.SpeechRecognizer, language: string): Result[(), jni.JavaError] {
  let intent = c.intent.new(e, ACTION)?;
  let modelled = c.intent.put_extra_string_string(e, intent, EXTRA_MODEL, FREE_FORM)?;
  let partial = c.intent.put_extra_string_boolean(e, intent, EXTRA_PARTIAL, true)?;
  if language.len() > 0 {
    let spoken = c.intent.put_extra_string_string(e, intent, EXTRA_LANGUAGE, language)?;
  }
  c.speech_recognizer.start_listening(e, r, intent)
}

// The first words of the Bundle `results`, which are the most probable
// ones, or "" when it has none.
function first(e: jni.Env, results: jni.Object): Result[string, jni.JavaError] {
  let bundles = bindings.bundle_class(e)?;
  defer bundles.release(e);
  let list = bundles.get_string_array_list(e, unsafe { bindings.bundle_from_raw(results.raw()) }, RESULTS)?;
  if list.is_null() {
    return Ok("");
  }
  let lists = bindings.array_list_class(e)?;
  defer lists.release(e);
  if lists.size(e, list)? == 0 {
    return Ok("");
  }
  let words = lists.get(e, list, 0)?;
  Ok(jni.string_of(e, words))
}

// The first words of the Bundle `results`, in a local frame.
function heard(e: jni.Env, results: jni.Object): string {
  if results.is_null() || !jni.push_local_frame(e, 32) {
    return "";
  }
  defer jni.pop_local_frame(e, jni.null());
  first(e, results).unwrap_or("")
}

// Sends `text` to the loop thread as the event `kind`.
function post(e: jni.Env, kind: i32, text: string): () {
  let buf = android.text_buffer(text);
  if !android.tell(e, kind, buf) {
    let dropped = android.taken_text(buf);
  }
}
```

### `the listener`

The system calls these methods on the main thread. A result with no words is `Failed(NoMatch)`.

```fern
<<the listener>>=
@jni("dev.fern.android.Speech extends java.util.concurrent.atomic.AtomicReference implements android.os.Handler$Callback, android.speech.RecognitionListener", "boolean handleMessage(android.os.Message)")
pub function handle_message(env: jni.Env, thiz: jni.Object, msg: jni.Object): u8 {
  handle(env, thiz.raw(), msg)
}

@jni("dev.fern.android.Speech", "void onReadyForSpeech(android.os.Bundle)")
pub function on_ready(env: jni.Env, thiz: jni.Object, params: jni.Object): () {
  let sent = android.tell(env, READY, 0 as usize);
}

@jni("dev.fern.android.Speech", "void onBeginningOfSpeech()")
pub function on_beginning(env: jni.Env, thiz: jni.Object): () {}

@jni("dev.fern.android.Speech", "void onRmsChanged(float)")
pub function on_rms(env: jni.Env, thiz: jni.Object, level: f32): () {}

@jni("dev.fern.android.Speech", "void onBufferReceived(byte[])")
pub function on_buffer(env: jni.Env, thiz: jni.Object, buffer: jni.Object): () {}

@jni("dev.fern.android.Speech", "void onEndOfSpeech()")
pub function on_end(env: jni.Env, thiz: jni.Object): () {}

@jni("dev.fern.android.Speech", "void onError(int)")
pub function on_error(env: jni.Env, thiz: jni.Object, code: i32): () {
  let sent = android.tell(env, FAILED, code as usize);
}

@jni("dev.fern.android.Speech", "void onResults(android.os.Bundle)")
pub function on_results(env: jni.Env, thiz: jni.Object, results: jni.Object): () {
  let text = heard(env, results);
  if text.len() == 0 {
    let sent = android.tell(env, FAILED, ERROR_NO_MATCH as usize);
    return;
  }
  post(env, WORDS, text);
}

@jni("dev.fern.android.Speech", "void onPartialResults(android.os.Bundle)")
pub function on_partial(env: jni.Env, thiz: jni.Object, results: jni.Object): () {
  let text = heard(env, results);
  if text.len() > 0 {
    post(env, PARTIAL, text);
  }
}

@jni("dev.fern.android.Speech", "void onEvent(int, android.os.Bundle)")
pub function on_event(env: jni.Env, thiz: jni.Object, kind: i32, params: jni.Object): () {}
```
