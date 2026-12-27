# NFC tags on Android

This module reads and writes NFC tags, for a NativeActivity app of `std/android`.

## Model

The phone is the reader. `open` gives the `Adapter` of the phone, and `listen` starts the reader mode of Android. While the reader mode is on, Android gives each tag to the app and to no other app, and the phone is not a card.

A tag that comes near gives a `Found` event. Its `Seen` has what Android read from the tag at that time: the identifier, the technologies, the data of each technology, and the NDEF message. The `Tag` of a `Seen` is a reference to the tag, and `release` lets it go.

`link` gives a `Link` to one technology of a tag. `transceive` sends bytes through a link and gives the answer as an `Answer` event. `write` puts an NDEF message on a tag, and `lock` makes a tag read-only. `Done` tells that such an operation succeeded. `Failed` tells that an operation did not succeed. Its fault is `Lost` when the tag is not near the phone.

Three threads run the code of this module:

- The loop thread calls the functions.
- Android calls the reader callback on a binder thread. The class `dev.fern.android.NfcReader` implements `android.nfc.NfcAdapter$ReaderCallback`. The callback reads only what Android keeps for the tag, so it does not wait for the tag.
- An exchange with a tag waits for the tag. Thus a thread of this module does each exchange. The class `dev.fern.android.NfcWork` implements `android.os.Handler$Callback`, and `std/android/handler` gives it a thread. The operations of the links run on that thread in the sequence of the calls.

The two other threads send each event to the live loop of the app with `android.tell`. The loop gives it to the app as a `Posted` event, and `event` decodes it.

The module calls Java only through `std/android/nfc/bindings`, which `jnibind` writes from `bindings.spec`.

Android connects one technology of a tag at a time. Close the link of one technology before an operation on a link of a different technology of the same tag.

## The manifest

The app needs the permission `NFC`. An app that is of no use on a phone with no NFC also declares the feature:

```toml
[android]
permissions = ["NFC"]
features = ["android.hardware.nfc"]
```

## Contracts

The app gives each `Posted` event to `event`, which frees the memory of the message. Call each function on the loop thread, except the two callbacks, which Android calls.

Call `listen` when the activity is in front, at each `Resume`. Android stops the reader mode of an activity that is not in front.

Call `close` for each link, `release` for each tag and `shut` for the adapter. Do not use a link after `close`, a tag after `release` or the adapter after `shut`.

An operation function gives true when the command went to the thread of the module. The event of the operation comes later. Start the next operation of a link after the event of the last one.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<events>>

<<codec>>

<<adapter>>

<<links>>

<<operations>>

<<reader callback>>

<<worker>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads and writes NFC tags.
import "std/android";
import "std/android/handler";
import "std/android/nfc/bindings";
import "std/hex";
import "std/i32";
import "std/jni";
import "std/url";
import "std/usize";
```

### `events`

```fern
<<events>>=
// A technology of a tag. `Ndef` is a tag with NDEF data, and `Formatable`
// is a tag that can get NDEF data.
pub enum Tech { IsoDep, NfcA, NfcB, NfcF, NfcV, Ultralight, Ndef, Formatable }

const TECH_NAMES: string[] = ["IsoDep", "NfcA", "NfcB", "NfcF", "NfcV", "MifareUltralight", "Ndef", "NdefFormatable"];

function code(t: Tech): i32 {
  return match (t) {
    IsoDep => 0,
    NfcA => 1,
    NfcB => 2,
    NfcF => 3,
    NfcV => 4,
    Ultralight => 5,
    Ndef => 6,
    Formatable => 7,
  };
}

function tech_of(n: i32): Option[Tech] {
  return match (n) {
    0 => Some(IsoDep),
    1 => Some(NfcA),
    2 => Some(NfcB),
    3 => Some(NfcF),
    4 => Some(NfcV),
    5 => Some(Ultralight),
    6 => Some(Ndef),
    7 => Some(Formatable),
    _ => None,
  };
}

// The name of the class of `android.nfc.tech` for the technology, such as
// `IsoDep`.
pub function (t: Tech) name(): string {
  return TECH_NAMES[code(t)];
}

// A reference to a tag that is near, or was.
pub struct Tag { held: jni.Global }

// A reference to one technology of a tag.
pub struct Link { held: jni.Global, tech: Tech }

// The data of an NFC-A tag: the ATQA bytes and the SAK.
pub struct TypeA { atqa: u8[], sak: i32 }

// The data of an NFC-B tag: the application data and the protocol
// information.
pub struct TypeB { application: u8[], protocol: u8[] }

// The data of an NFC-F tag: the manufacturer bytes and the system code.
pub struct TypeF { manufacturer: u8[], system: u8[] }

// The data of an NFC-V tag: the DSF identifier and the response flags.
pub struct TypeV { dsf: i32, flags: i32 }

// The data of an ISO-DEP tag: the historical bytes of an NFC-A tag, and
// the higher layer response of an NFC-B tag.
pub struct Dep { historical: u8[], higher: u8[] }

// The NDEF data of a tag: the type of the tag, such as
// `org.nfcforum.ndef.type2`, the bytes that the tag can hold, and the
// message that Android read. `message` has no bytes for an empty tag.
pub struct Stored { kind: string, capacity: i32, writable: boolean, lockable: boolean, message: u8[] }

// A tag that came near. `techs` has the name of each technology class of
// the tag, such as `NfcA` and `MifareClassic`. `ultralight` is 0 for a tag
// that is not a MIFARE Ultralight tag, 1 for Ultralight, 2 for
// Ultralight C, and -1 for a type that Android does not know.
pub struct Seen {
  tag: Tag,
  id: u8[],
  techs: string[],
  a: Option[TypeA],
  b: Option[TypeB],
  f: Option[TypeF],
  v: Option[TypeV],
  dep: Option[Dep],
  ultralight: i32,
  stored: Option[Stored],
}

// The tag has the technology `t`.
pub function (s: Seen) has(t: Tech): boolean {
  return s.techs.contains(t.name());
}

// `Lost` tells that the tag is not near the phone. `Refused` has the text
// of the error of Android.
pub enum Fault { Lost, Refused(string) }

// An operation with no answer bytes that succeeded.
pub enum Step { Wrote, Formatted, Locked }

// `Found` is a tag that came near. `Answer` has the bytes that a tag gave
// to a `transceive`. `Done` tells that a `write` or a `lock` succeeded.
// `Failed` tells that an operation of the link did not succeed.
pub enum Event {
  Found(Seen),
  Answer(Link, u8[]),
  Done(Link, Step),
  Failed(Link, Fault),
}

// Read NFC-A tags.
pub const READ_A: i32 = 1;

// Read NFC-B tags.
pub const READ_B: i32 = 2;

// Read NFC-F tags.
pub const READ_F: i32 = 4;

// Read NFC-V tags.
pub const READ_V: i32 = 8;

// Read each type of tag.
pub const READ_ALL: i32 = 15;

// Do not read the NDEF message of a tag. A `Seen` then has no `stored`.
// A reader of cards that have no NDEF data finds a card faster with it.
pub const SKIP_NDEF: i32 = 128;

// Make no sound when a tag comes near.
pub const NO_SOUND: i32 = 256;

const FOUND: i32 = 84;

const ANSWER: i32 = 85;

const DONE: i32 = 86;

const FAILED: i32 = 87;
```

### `codec`

A thread sends an event to the loop as a kind and a text. A tab separates the fields of the text, and a slash separates the parts of a field. Bytes are hex digits. The type of the NDEF data and the text of an error are encoded, so their tabs and slashes survive.

```fern
<<codec>>=
function link_text(l: Link): string {
  return (l.held.ref as u64).to_string() + "\t" + code(l.tech).to_string();
}

function flag(on: boolean): string {
  return if (on) { "1" } else { "0" };
}

function pair_text(first: [u8], second: [u8]): string {
  return hex.encode(first) + "/" + hex.encode(second);
}

function a_text(a: Option[TypeA]): string {
  return match (a) {
    Some(x) => hex.encode(x.atqa) + "/" + x.sak.to_string(),
    None => "",
  };
}

function b_text(b: Option[TypeB]): string {
  return match (b) {
    Some(x) => pair_text(x.application, x.protocol),
    None => "",
  };
}

function f_text(f: Option[TypeF]): string {
  return match (f) {
    Some(x) => pair_text(x.manufacturer, x.system),
    None => "",
  };
}

function v_text(v: Option[TypeV]): string {
  return match (v) {
    Some(x) => x.dsf.to_string() + "/" + x.flags.to_string(),
    None => "",
  };
}

function dep_text(d: Option[Dep]): string {
  return match (d) {
    Some(x) => pair_text(x.historical, x.higher),
    None => "",
  };
}

function stored_text(s: Option[Stored]): string {
  return match (s) {
    Some(x) => url.encode(x.kind) + "/" + x.capacity.to_string() + "/" + flag(x.writable) + "/" + flag(x.lockable) + "/" + hex.encode(x.message),
    None => "",
  };
}

function seen_text(s: Seen): string {
  let head = (s.tag.held.ref as u64).to_string() + "\t" + hex.encode(s.id) + "\t" + s.techs.join(",");
  let types = a_text(s.a) + "\t" + b_text(s.b) + "\t" + f_text(s.f) + "\t" + v_text(s.v) + "\t" + dep_text(s.dep);
  return head + "\t" + types + "\t" + s.ultralight.to_string() + "\t" + stored_text(s.stored);
}

function step_code(s: Step): i32 {
  return match (s) {
    Wrote => 0,
    Formatted => 1,
    Locked => 2,
  };
}

function fault_text(f: Fault): string {
  return match (f) {
    Lost => "0\t",
    Refused(text) => "1\t" + url.encode(text),
  };
}

// The kind and the text of the message that carries `ev` to the loop.
pub function encode(ev: Event): (i32, string) {
  match (ev) {
    Found(s) => {
      return (FOUND, seen_text(s));
    },
    Answer(l, bytes) => {
      return (ANSWER, link_text(l) + "\t" + hex.encode(bytes));
    },
    Done(l, step) => {
      return (DONE, link_text(l) + "\t" + step_code(step).to_string());
    },
    Failed(l, fault) => {
      return (FAILED, link_text(l) + "\t" + fault_text(fault));
    }
  }
}

// The number in `s`, or None when `s` is not a number.
function number(s: string): Option[i32] {
  let Ok(n) = i32.parse_i32(s) else {
    return None;
  };
  return Some(n);
}

function bytes_of(s: string): Option[u8[]] {
  let Ok(b) = hex.decode(s) else {
    return None;
  };
  return Some(b);
}

function held_of(s: string): Option[jni.Global] {
  let Ok(held) = usize.parse_usize(s) else {
    return None;
  };
  return Some(jni.Global { ref: held });
}

function boolean_of(s: string): Option[boolean] {
  if (s == "1") {
    return Some(true);
  }
  if (s == "0") {
    return Some(false);
  }
  return None;
}

// The parts of the field `s`, or None when it does not have `n` parts.
function parts_of(s: string, n: i32): Option[string[]] {
  let parts: string[] = s.split("/");
  if (parts.len() != n) {
    return None;
  }
  return Some(parts);
}

function a_of(s: string): Option[Option[TypeA]] {
  if (s == "") {
    return Some(None);
  }
  let p = parts_of(s, 2)?;
  return Some(Some(TypeA { atqa: bytes_of(p[0])?, sak: number(p[1])? }));
}

function b_of(s: string): Option[Option[TypeB]] {
  if (s == "") {
    return Some(None);
  }
  let p = parts_of(s, 2)?;
  return Some(Some(TypeB { application: bytes_of(p[0])?, protocol: bytes_of(p[1])? }));
}

function f_of(s: string): Option[Option[TypeF]] {
  if (s == "") {
    return Some(None);
  }
  let p = parts_of(s, 2)?;
  return Some(Some(TypeF { manufacturer: bytes_of(p[0])?, system: bytes_of(p[1])? }));
}

function v_of(s: string): Option[Option[TypeV]] {
  if (s == "") {
    return Some(None);
  }
  let p = parts_of(s, 2)?;
  return Some(Some(TypeV { dsf: number(p[0])?, flags: number(p[1])? }));
}

function dep_of(s: string): Option[Option[Dep]] {
  if (s == "") {
    return Some(None);
  }
  let p = parts_of(s, 2)?;
  return Some(Some(Dep { historical: bytes_of(p[0])?, higher: bytes_of(p[1])? }));
}

function stored_of(s: string): Option[Option[Stored]] {
  if (s == "") {
    return Some(None);
  }
  let p = parts_of(s, 5)?;
  return Some(Some(Stored { kind: url.decode(p[0]), capacity: number(p[1])?, writable: boolean_of(p[2])?, lockable: boolean_of(p[3])?, message: bytes_of(p[4])? }));
}

function names_of(s: string): string[] {
  if (s.len() == 0) {
    return [];
  }
  return s.split(",");
}

// `s` with the data of each type of tag from the fields `f`.
function typed(s: Seen, f: string[]): Option[Seen] {
  return Some(Seen { ...s, a: a_of(f[3])?, b: b_of(f[4])?, f: f_of(f[5])?, v: v_of(f[6])?, dep: dep_of(f[7])? });
}

function found_of(f: string[]): Option[Event] {
  if (f.len() != 10) {
    return None;
  }
  let tag = Tag { held: held_of(f[0])? };
  let id = bytes_of(f[1])?;
  let s = Seen { tag: tag, id: id, techs: names_of(f[2]), a: None, b: None, f: None, v: None, dep: None, ultralight: number(f[8])?, stored: stored_of(f[9])? };
  return Some(Found(typed(s, f)?));
}

function link_of(f: string[]): Option[Link] {
  return Some(Link { held: held_of(f[0])?, tech: tech_of(number(f[1])?)? });
}

function step_of(n: i32): Option[Step] {
  return match (n) {
    0 => Some(Wrote),
    1 => Some(Formatted),
    2 => Some(Locked),
    _ => None,
  };
}

function done_of(f: string[]): Option[Event] {
  return Some(Done(link_of(f)?, step_of(number(f[2])?)?));
}

function failed_of(f: string[]): Option[Event] {
  if (f.len() != 4) {
    return None;
  }
  let l = link_of(f)?;
  if (f[2] == "0" && f[3] == "") {
    return Some(Failed(l, Lost));
  }
  if (f[2] == "1") {
    return Some(Failed(l, Refused(url.decode(f[3]))));
  }
  return None;
}

// The event of the message with `kind` and `text`, or None when the text
// is not what `encode` writes for that kind.
pub function decode(kind: i32, text: string): Option[Event] {
  let f: string[] = text.split("\t");
  if (kind == FOUND) {
    return found_of(f);
  }
  if (kind == FAILED) {
    return failed_of(f);
  }
  if (f.len() != 3) {
    return None;
  }
  if (kind == ANSWER) {
    return Some(Answer(link_of(f)?, bytes_of(f[2])?));
  }
  if (kind == DONE) {
    return done_of(f);
  }
  return None;
}

// The event of this module in the event `e` of the loop, or None.
pub function event(e: android.Event): Option[Event] {
  let android.Posted(kind, arg) = e else {
    return None;
  };
  if (kind < FOUND || kind > FAILED) {
    return None;
  }
  return decode(kind, android.taken_text(arg));
}

// Sends `ev` to the live loop. It is false when no loop took the event.
function send(e: jni.Env, ev: Event): boolean {
  let (kind, text) = encode(ev);
  return android.tell_text(e, kind, text);
}
```

### `adapter`

```fern
<<adapter>>=
// The global references of the NFC adapter and of the reader callback
// object, and the Handler of the thread that does each exchange.
pub struct Adapter { adapter: jni.Global, on_tag: jni.Global, work: handler.Handler }

// A new object of the class `name` of this module. The class has a public
// constructor with no arguments. Load it through the class loader of the
// app, because the loop runs on a native thread.
function new_object(e: jni.Env, c: bindings.Classes, activity: bindings.Context, name: string): Result[jni.Object, jni.JavaError] {
  let loader = c.context.get_class_loader(e, activity)?;
  let class = c.class_loader.load_class(e, loader, name)?;
  return c.class.new_instance(e, class);
}

// A global reference to `ref`, or None when the VM refuses it.
function global(e: jni.Env, ref: usize): Option[jni.Global] {
  let kept = jni.new_global_ref(e, ref);
  if (kept.is_null()) {
    jni.exception_clear(e);
    return None;
  }
  return Some(kept);
}

// Global references to the two objects and a thread for `worker`, or None
// with none of them kept.
function kept(e: jni.Env, adapter: usize, on_tag: usize, worker: usize): Option[Adapter] {
  let Some(a) = global(e, adapter) else {
    return None;
  };
  let Some(t) = global(e, on_tag) else {
    jni.delete_global_ref(e, a);
    return None;
  };
  let Ok(work) = handler.on_thread(e, "fern-nfc", worker) else {
    jni.delete_global_ref(e, t);
    jni.delete_global_ref(e, a);
    return None;
  };
  return Some(Adapter { adapter: a, on_tag: t, work: work });
}

function opened(e: jni.Env, c: bindings.Classes, activity: bindings.Context): Result[Option[Adapter], jni.JavaError] {
  let adapter = c.nfc_adapter.get_default_adapter(e, activity)?;
  if (adapter.is_null()) {
    return Ok(None);
  }
  let on_tag = new_object(e, c, activity, "dev.fern.android.NfcReader")?;
  let worker = new_object(e, c, activity, "dev.fern.android.NfcWork")?;
  return Ok(kept(e, adapter.ref, on_tag.ref, worker.ref));
}

// The NFC adapter of the phone, or None when the phone has none. Call it
// on the loop thread.
pub function open(ctx: usize): Option[Adapter] {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return None;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return None;
  };
  defer c.release(e);
  let Ok(a) = opened(e, c, bindings.Context { ref: android.activity_object(ctx) }) else {
    return None;
  };
  return a;
}

// Runs `call` with the classes of this module in a frame of local
// references. It is false when `call` gives false or an error of Java.
function with_classes(ctx: usize, call: (jni.Env, bindings.Classes) => Result[boolean, jni.JavaError]): boolean {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  return call(e, c).unwrap_or(false);
}

// NFC is on in the settings of the phone.
pub function enabled(ctx: usize, a: Adapter): boolean {
  return with_classes(ctx, (e: jni.Env, c: bindings.Classes): Result[boolean, jni.JavaError] => c.nfc_adapter.is_enabled(e, bindings.NfcAdapter { ref: a.adapter.ref }));
}

// Starts the reader mode for the tags of `flags`, which is the sum of
// `READ_` constants, `SKIP_NDEF` and `NO_SOUND`. Each tag that comes near
// then gives a `Found` event. It is false when Android refuses.
pub function listen(ctx: usize, a: Adapter, flags: i32): boolean {
  let activity = bindings.Activity { ref: android.activity_object(ctx) };
  return with_classes(ctx, (e: jni.Env, c: bindings.Classes): Result[boolean, jni.JavaError] => {
    c.nfc_adapter.enable_reader_mode(e, bindings.NfcAdapter { ref: a.adapter.ref }, activity, bindings.NfcAdapter_ReaderCallback { ref: a.on_tag.ref }, flags, bindings.Bundle { ref: 0 as usize })?;
    return Ok(true);
  });
}

// Stops the reader mode.
pub function stop(ctx: usize, a: Adapter): void {
  let activity = bindings.Activity { ref: android.activity_object(ctx) };
  let stopped = with_classes(ctx, (e: jni.Env, c: bindings.Classes): Result[boolean, jni.JavaError] => {
    c.nfc_adapter.disable_reader_mode(e, bindings.NfcAdapter { ref: a.adapter.ref }, activity)?;
    return Ok(true);
  });
}

// Stops the reader mode, ends the thread of the module after the
// operations that wait, and deletes the references of the adapter.
pub function shut(ctx: usize, a: Adapter): void {
  stop(ctx, a);
  let e = android.env(ctx);
  a.work.end_thread(e);
  jni.delete_global_ref(e, a.on_tag);
  jni.delete_global_ref(e, a.adapter);
}
```

### `links`

```fern
<<links>>=
// The object of the technology `tech` for `tag`, from the static `get` of
// its class. It is the Java null for a tag with no such technology. It
// has one arm for each technology.
// fern-lint: allow cyclomatic-complexity
function technology(e: jni.Env, c: bindings.Classes, tag: bindings.Tag, tech: Tech): Result[usize, jni.JavaError] {
  match (tech) {
    IsoDep => {
      return Ok(c.iso_dep.get(e, tag)?.ref);
    },
    NfcA => {
      return Ok(c.nfc_a.get(e, tag)?.ref);
    },
    NfcB => {
      return Ok(c.nfc_b.get(e, tag)?.ref);
    },
    NfcF => {
      return Ok(c.nfc_f.get(e, tag)?.ref);
    },
    NfcV => {
      return Ok(c.nfc_v.get(e, tag)?.ref);
    },
    Ultralight => {
      return Ok(c.mifare_ultralight.get(e, tag)?.ref);
    },
    Ndef => {
      return Ok(c.ndef.get(e, tag)?.ref);
    },
    Formatable => {
      return Ok(c.ndef_formatable.get(e, tag)?.ref);
    }
  }
}

function linked(e: jni.Env, t: Tag, tech: Tech): Result[Option[Link], jni.JavaError] {
  let c = bindings.classes(e)?;
  defer c.release(e);
  let made = technology(e, c, bindings.Tag { ref: t.held.ref }, tech)?;
  if (made == 0 as usize) {
    return Ok(None);
  }
  let Some(held) = global(e, made) else {
    return Ok(None);
  };
  return Ok(Some(Link { held: held, tech: tech }));
}

// A link to the technology `tech` of the tag `t`, or None when the tag
// does not have that technology. Close it with `close`.
pub function link(ctx: usize, t: Tag, tech: Tech): Option[Link] {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 32)) {
    return None;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let Ok(l) = linked(e, t, tech) else {
    return None;
  };
  return l;
}

// Deletes the reference of `t`. The links of the tag stay. Do not use `t`
// after this call.
pub function release(ctx: usize, t: Tag): void {
  jni.delete_global_ref(android.env(ctx), t.held);
}
```

### `operations`

A command for the thread of the module is an `android.os.Message`. Its `what` is the operation and the technology of the link. Its object is a Java byte array: the reference of the link in eight bytes, then the bytes of the operation. A reference is global, so the thread of the module can use it.

`close` is a command too. Thus the thread closes a link after the operations that wait for it, and no operation uses a reference that is deleted.

```fern
<<operations>>=
const OP_TRANSCEIVE: i32 = 1;

const OP_WRITE: i32 = 2;

const OP_LOCK: i32 = 3;

const OP_TIMEOUT: i32 = 4;

const OP_CLOSE: i32 = 5;

// The technologies that fit in the `what` of a command.
const TECH_ROOM: i32 = 16;

// The bytes of a reference in a command.
const HELD_SIZE: i32 = 8;

// The reference `held` in eight bytes, the low byte first.
function held_bytes(held: jni.Global): u8[] {
  let out: u8[] = [];
  let left = held.ref as u64;
  for k in 0..HELD_SIZE {
    out = out.append((left % 256u64) as u8);
    left /= 256u64;
  }
  return out;
}

// The reference in the first eight bytes of `b`.
function held_from(b: [u8]): jni.Global {
  let held = 0u64;
  for k in 0..HELD_SIZE {
    held = held * 256u64 + b[HELD_SIZE - 1 - k] as u64;
  }
  return jni.Global { ref: held as usize };
}

// Sends the operation `op` of `l` with the number `arg` and the bytes
// `data` to the thread of the module. It is false when the command did
// not go.
function post(ctx: usize, a: Adapter, op: i32, l: Link, arg: i32, data: [u8]): boolean {
  let e = android.env(ctx);
  if (!jni.push_local_frame(e, 8)) {
    return false;
  }
  defer jni.pop_local_frame(e, 0 as usize);
  let array = jni.new_byte_array(e, HELD_SIZE + data.len());
  if (jni.check(e).is_err()) {
    return false;
  }
  jni.set_byte_array_region(e, array.ref, 0, held_bytes(l.held));
  jni.set_byte_array_region(e, array.ref, HELD_SIZE, data);
  if (jni.check(e).is_err()) {
    return false;
  }
  return a.work.send(e, op * TECH_ROOM + code(l.tech), arg, array.ref);
}

// The link is to a technology that exchanges bytes with the tag.
function exchanges(l: Link): boolean {
  return match (l.tech) {
    Ndef => false,
    Formatable => false,
    _ => true,
  };
}

// Sends `bytes` to the tag of `l`. The answer of the tag comes as an
// `Answer` event. The first operation of a link connects it. It is false
// for an `Ndef` link and a `Formatable` link, which exchange no bytes.
pub function transceive(ctx: usize, a: Adapter, l: Link, bytes: [u8]): boolean {
  return exchanges(l) && post(ctx, a, OP_TRANSCEIVE, l, 0, bytes);
}

// Sets the time that an exchange of `l` waits for the tag, in
// milliseconds. It is for an `IsoDep` link, and it is false for each
// other link. A failure comes as a `Failed` event.
pub function set_timeout(ctx: usize, a: Adapter, l: Link, ms: i32): boolean {
  return match (l.tech) {
    IsoDep => post(ctx, a, OP_TIMEOUT, l, ms, []),
    _ => false,
  };
}

// Writes the NDEF message `message` to the tag of `l`. An `Ndef` link
// replaces the message of the tag, and a `Formatable` link formats the
// tag with the message. `Done` comes with `Wrote` or `Formatted`. It is
// false for each other link.
pub function write(ctx: usize, a: Adapter, l: Link, message: [u8]): boolean {
  return !exchanges(l) && post(ctx, a, OP_WRITE, l, 0, message);
}

// Makes the tag of the `Ndef` link `l` read-only. No command of the tag
// can change it back. `Done` comes with `Locked`. It is false for each
// other link.
pub function lock(ctx: usize, a: Adapter, l: Link): boolean {
  return match (l.tech) {
    Ndef => post(ctx, a, OP_LOCK, l, 0, []),
    _ => false,
  };
}

// Closes the link after its operations that wait, and deletes its
// reference. Do not use `l` after this call.
pub function close(ctx: usize, a: Adapter, l: Link): void {
  if (!post(ctx, a, OP_CLOSE, l, 0, [])) {
    jni.delete_global_ref(android.env(ctx), l.held);
  }
}
```

### `reader callback`

Android calls `onTagDiscovered` on a binder thread. Each read here is of data that Android keeps for the tag.

```fern
<<reader callback>>=
// The bytes of the Java byte[] `array`, or no bytes for null.
function bytes_from(e: jni.Env, array: usize): u8[] {
  if (array == 0 as usize) {
    return [];
  }
  return jni.byte_array_region(e, array, 0, jni.get_array_length(e, array));
}

// The name of each technology class of `tag`, with no package.
function tech_names(e: jni.Env, c: bindings.Classes, tag: bindings.Tag): Result[string[], jni.JavaError] {
  let out: string[] = [];
  let list = c.tag.get_tech_list(e, tag)?;
  if (list.ref == 0 as usize) {
    return Ok(out);
  }
  for k in 0..jni.get_array_length(e, list.ref) {
    let item = jni.get_object_array_element(e, list.ref, k);
    jni.check(e)?;
    let name = jni.string_of(e, item.ref);
    jni.delete_local_ref(e, item);
    let parts: string[] = name.split(".");
    out = out.append(parts[parts.len() - 1]);
  }
  return Ok(out);
}

function type_a(e: jni.Env, c: bindings.Classes, tag: bindings.Tag): Result[Option[TypeA], jni.JavaError] {
  let of = c.nfc_a.get(e, tag)?;
  if (of.is_null()) {
    return Ok(None);
  }
  return Ok(Some(TypeA { atqa: bytes_from(e, c.nfc_a.get_atqa(e, of)?.ref), sak: c.nfc_a.get_sak(e, of)? }));
}

function type_b(e: jni.Env, c: bindings.Classes, tag: bindings.Tag): Result[Option[TypeB], jni.JavaError] {
  let of = c.nfc_b.get(e, tag)?;
  if (of.is_null()) {
    return Ok(None);
  }
  return Ok(Some(TypeB { application: bytes_from(e, c.nfc_b.get_application_data(e, of)?.ref), protocol: bytes_from(e, c.nfc_b.get_protocol_info(e, of)?.ref) }));
}

function type_f(e: jni.Env, c: bindings.Classes, tag: bindings.Tag): Result[Option[TypeF], jni.JavaError] {
  let of = c.nfc_f.get(e, tag)?;
  if (of.is_null()) {
    return Ok(None);
  }
  return Ok(Some(TypeF { manufacturer: bytes_from(e, c.nfc_f.get_manufacturer(e, of)?.ref), system: bytes_from(e, c.nfc_f.get_system_code(e, of)?.ref) }));
}

function type_v(e: jni.Env, c: bindings.Classes, tag: bindings.Tag): Result[Option[TypeV], jni.JavaError] {
  let of = c.nfc_v.get(e, tag)?;
  if (of.is_null()) {
    return Ok(None);
  }
  return Ok(Some(TypeV { dsf: c.nfc_v.get_dsf_id(e, of)?, flags: c.nfc_v.get_response_flags(e, of)? }));
}

function dep(e: jni.Env, c: bindings.Classes, tag: bindings.Tag): Result[Option[Dep], jni.JavaError] {
  let of = c.iso_dep.get(e, tag)?;
  if (of.is_null()) {
    return Ok(None);
  }
  return Ok(Some(Dep { historical: bytes_from(e, c.iso_dep.get_historical_bytes(e, of)?.ref), higher: bytes_from(e, c.iso_dep.get_hi_layer_response(e, of)?.ref) }));
}

function ultralight(e: jni.Env, c: bindings.Classes, tag: bindings.Tag): Result[i32, jni.JavaError] {
  let of = c.mifare_ultralight.get(e, tag)?;
  if (of.is_null()) {
    return Ok(0);
  }
  return c.mifare_ultralight.get_type(e, of);
}

function stored(e: jni.Env, c: bindings.Classes, tag: bindings.Tag): Result[Option[Stored], jni.JavaError] {
  let of = c.ndef.get(e, tag)?;
  if (of.is_null()) {
    return Ok(None);
  }
  let message: u8[] = [];
  let cached = c.ndef.get_cached_ndef_message(e, of)?;
  if (!cached.is_null()) {
    message = bytes_from(e, c.ndef_message.to_byte_array(e, cached)?.ref);
  }
  let kind = c.ndef.get_type(e, of)?;
  let capacity = c.ndef.get_max_size(e, of)?;
  let writable = c.ndef.is_writable(e, of)?;
  let lockable = c.ndef.can_make_read_only(e, of)?;
  return Ok(Some(Stored { kind: kind, capacity: capacity, writable: writable, lockable: lockable, message: message }));
}

// What Android keeps for the tag `tag`, with `t` as its reference.
function seen(e: jni.Env, c: bindings.Classes, t: Tag, tag: bindings.Tag): Result[Seen, jni.JavaError] {
  let id = bytes_from(e, c.tag.get_id(e, tag)?.ref);
  let techs = tech_names(e, c, tag)?;
  let a = type_a(e, c, tag)?;
  let b = type_b(e, c, tag)?;
  let f = type_f(e, c, tag)?;
  let v = type_v(e, c, tag)?;
  let d = dep(e, c, tag)?;
  let kind = ultralight(e, c, tag)?;
  let s = stored(e, c, tag)?;
  return Ok(Seen { tag: t, id: id, techs: techs, a: a, b: b, f: f, v: v, dep: d, ultralight: kind, stored: s });
}

// Sends the `Found` event of `tag`, with the global reference `held`. It
// is false when the loop did not get the event.
function found(e: jni.Env, held: jni.Global, tag: usize): boolean {
  let Ok(c) = bindings.classes(e) else {
    return false;
  };
  defer c.release(e);
  let Ok(s) = seen(e, c, Tag { held: held }, bindings.Tag { ref: tag }) else {
    return false;
  };
  return send(e, Found(s));
}

@jni("dev.fern.android.NfcReader implements android.nfc.NfcAdapter$ReaderCallback", "void onTagDiscovered(android.nfc.Tag)")
pub function tag_discovered(env: jni.Env, thiz: usize, tag: usize): void {
  if (android.live_loop(env) == 0 as usize || tag == 0 as usize || !jni.push_local_frame(env, 32)) {
    return;
  }
  defer jni.pop_local_frame(env, 0 as usize);
  let Some(held) = global(env, tag) else {
    return;
  };
  if (!found(env, held, tag)) {
    jni.delete_global_ref(env, held);
  }
}
```

### `worker`

The native `handleMessage` runs on the thread of the module. An exchange is a C call, so the loop thread runs while the thread waits for the tag.

```fern
<<worker>>=
// One command for the thread: the operation, the link, the number and the
// bytes.
struct Job { op: i32, link: Link, arg: i32, data: u8[] }

function job_of(e: jni.Env, cmd: handler.Command): Option[Job] {
  let tech = tech_of(cmd.what % TECH_ROOM)?;
  let bytes = bytes_from(e, cmd.obj.ref);
  if (jni.check(e).is_err() || bytes.len() < HELD_SIZE) {
    return None;
  }
  return Some(Job { op: cmd.what / TECH_ROOM, link: Link { held: held_from(bytes), tech: tech }, arg: cmd.arg, data: bytes.drop(HELD_SIZE) });
}

// A Java byte[] with `bytes`.
function java_bytes(e: jni.Env, bytes: [u8]): Result[jni.Object, jni.JavaError] {
  let array = jni.new_byte_array(e, bytes.len());
  jni.check(e)?;
  jni.set_byte_array_region(e, array.ref, 0, bytes);
  jni.check(e)?;
  return Ok(jni.Object { ref: array.ref });
}

// The answer of the tag of `l` to `bytes`. It has one arm for each
// technology.
// fern-lint: allow cyclomatic-complexity
function exchange(e: jni.Env, c: bindings.Classes, l: Link, bytes: jni.Object): Result[jni.Object, jni.JavaError] {
  match (l.tech) {
    IsoDep => {
      return c.iso_dep.transceive(e, bindings.IsoDep { ref: l.held.ref }, bytes);
    },
    NfcA => {
      return c.nfc_a.transceive(e, bindings.NfcA { ref: l.held.ref }, bytes);
    },
    NfcB => {
      return c.nfc_b.transceive(e, bindings.NfcB { ref: l.held.ref }, bytes);
    },
    NfcF => {
      return c.nfc_f.transceive(e, bindings.NfcF { ref: l.held.ref }, bytes);
    },
    NfcV => {
      return c.nfc_v.transceive(e, bindings.NfcV { ref: l.held.ref }, bytes);
    },
    Ultralight => {
      return c.mifare_ultralight.transceive(e, bindings.MifareUltralight { ref: l.held.ref }, bytes);
    },
    _ => {
      return Err(jni.absent("transceive"));
    }
  }
}

// Writes the NDEF message `bytes` to the tag of `l`, or formats the tag
// with it.
function written(e: jni.Env, c: bindings.Classes, l: Link, bytes: [u8]): Result[Step, jni.JavaError] {
  let message = c.ndef_message.new(e, java_bytes(e, bytes)?)?;
  match (l.tech) {
    Ndef => {
      c.ndef.write_ndef_message(e, bindings.Ndef { ref: l.held.ref }, message)?;
      return Ok(Wrote);
    },
    Formatable => {
      c.ndef_formatable.format(e, bindings.NdefFormatable { ref: l.held.ref }, message)?;
      return Ok(Formatted);
    },
    _ => {
      return Err(jni.absent("writeNdefMessage"));
    }
  }
}

// Connects the technology of `l` when it is not connected.
function connected(e: jni.Env, c: bindings.Classes, l: Link): Result[void, jni.JavaError] {
  let of = bindings.TagTechnology { ref: l.held.ref };
  if (c.tag_technology.is_connected(e, of)?) {
    return Ok(());
  }
  return c.tag_technology.connect(e, of);
}

// Does the write or the lock of `j`.
function changed(e: jni.Env, c: bindings.Classes, j: Job): Result[Step, jni.JavaError] {
  if (j.op == OP_WRITE) {
    return written(e, c, j.link, j.data);
  }
  if (j.op == OP_LOCK && c.ndef.make_read_only(e, bindings.Ndef { ref: j.link.held.ref })?) {
    return Ok(Locked);
  }
  return Err(jni.JavaError { text: "the tag refused the operation" });
}

// Does the operation of `j`, and gives its event. A change of the timeout
// gives none.
function done(e: jni.Env, c: bindings.Classes, j: Job): Result[Option[Event], jni.JavaError] {
  if (j.op == OP_TIMEOUT) {
    c.iso_dep.set_timeout(e, bindings.IsoDep { ref: j.link.held.ref }, j.arg)?;
    return Ok(None);
  }
  connected(e, c, j.link)?;
  if (j.op == OP_TRANSCEIVE) {
    let answer = exchange(e, c, j.link, java_bytes(e, j.data)?)?;
    return Ok(Some(Answer(j.link, bytes_from(e, answer.ref))));
  }
  return Ok(Some(Done(j.link, changed(e, c, j)?)));
}

// The fault of the error text `text` of Java. Android gives a
// TagLostException for a tag that went away. It gives a SecurityException
// with `out of date` for a tag that a newer tag replaced.
function fault_of(text: string): Fault {
  if (text.contains("TagLostException") || text.contains("out of date")) {
    return Lost;
  }
  return Refused(text);
}

// Closes the technology of `l` and deletes its reference.
function closed(e: jni.Env, c: bindings.Classes, l: Link): void {
  let shut = c.tag_technology.close(e, bindings.TagTechnology { ref: l.held.ref }).is_ok();
  jni.delete_global_ref(e, l.held);
}

function run(e: jni.Env, j: Job): void {
  let Ok(c) = bindings.classes(e) else {
    let told = send(e, Failed(j.link, Refused("the NFC classes are not there")));
    return;
  };
  defer c.release(e);
  if (j.op == OP_CLOSE) {
    closed(e, c, j.link);
    return;
  }
  match (done(e, c, j)) {
    Ok(Some(ev)) => {
      let told = send(e, ev);
    },
    Ok(None()) => {},
    Err(err) => {
      let told = send(e, Failed(j.link, fault_of(err.text)));
    }
  }
}

@jni("dev.fern.android.NfcWork implements android.os.Handler$Callback", "boolean handleMessage(android.os.Message)")
pub function work(env: jni.Env, thiz: usize, msg: usize): u8 {
  if (!jni.push_local_frame(env, 32)) {
    return 1u8;
  }
  defer jni.pop_local_frame(env, 0 as usize);
  if let Ok(cmd) = handler.command(env, msg) {
    if let Some(j) = job_of(env, cmd) {
      run(env, j);
    }
  }
  return 1u8;
}
```
