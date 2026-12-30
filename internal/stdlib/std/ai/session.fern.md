# A model in its own process

This module keeps a language model in a worker process and gives each token of an answer when the model writes it.

## Model

A program with an event loop, such as an Android app, must not run a model on its loop. `start` makes a worker of `std/worker` that loads the checkpoint one time and stays up. The process of the program does not hold the weights.

`ask` gives a prompt to the worker. The worker turns the prompt into tokens and runs the model. It sends each token and the text of the token when the model writes it. `poll` gives the next event and does not wait, so a loop calls it on its timeouts. `wait` gives the next event and waits for it.

`cancel` asks the worker to stop the answer. The worker looks for a cancel before each 16 tokens of the prompt and after each token of the answer. Thus it stops in one step of the model, and it is then ready for the next prompt. After a stop in the prompt, the cache has the tokens that the model read.

`read` asks the worker to read a prompt and to write no answer. A program that knows the start of the next prompt gives it to the worker while the person types. The next `ask` then reads only the tokens after that start.

The first `keep` bytes of the text of `read` or of `ask_and_keep` can be a text that each prompt starts with. The worker then writes the cache of those bytes to a file in the directory of the checkpoint, with `files.save_start`. A later worker of the same checkpoint loads that file and does not read the text again. The file has the tokens of the text, so do not give a text that must not stay on the disk.

A session has one answer at work at a time.

`start_viewer` makes a worker for a model that reads pictures, from the files of an Idefics3 checkpoint (`std/ai/picture`). `look` gives that worker a PNG or JPEG file and a prompt. The prompt is the text of `picture.asked`, which has `picture.PLACE` where the picture goes. The worker runs the encoder of the pictures one time for a picture, and it keeps the rows. A second `look` with the same file does not run the encoder again, and it uses the cache as `ask` does.

The worker keeps its cache after an answer, with the tokens that the cache has. For the next prompt, it finds the tokens that the prompt and the cache have in common from the start. The model reads only the tokens after them. Thus the next turn of a conversation does not read the earlier turns again, and its tokens are the tokens of a new cache. A new cache has a size in steps of 512 tokens. The worker does not keep a cache for more than `KEPT` tokens.

## Contracts

An answer is a list of `Read` and `Token` events, and then one `Ended` or one `Failed` event. `Read` tells how many of the new tokens of a long prompt the model read, so a program can show the progress. `read` gives no `Token`, and its cause is `Stopped(generate.TokenLimit)`. `Ended` has the cause and the text that the last tokens left: bytes that were not complete UTF-8.

`peak_kb` gives the most resident memory of the worker process, which the worker reads from the Linux kernel at the end of each load and each answer.

`tokens` gives the number of tokens that the model had in its context at the end of the last answer: the tokens of the prompt and of the answer. A program compares it with the context of the model before it makes a conversation longer. A scripted session counts each word as one token.

`scripted` gives a session with no model, for a test of a program that uses a session. The test gives a list of lines. For each prompt, the worker writes the text of the first line whose `has` text is in the prompt, one token for each word.

`check` asks if the checkpoint is in memory. Its answer is one `Loaded` event after the load, so a program can show that the model is ready before the first prompt.

A `look` at a session that `start` made gives `Failed`, and so does a file that is not a PNG or JPEG picture. `ask` at a session that `start_viewer` made gives an answer with no picture.

`Failed` has a message. A checkpoint that does not load gives `Failed` for each prompt and for each `check`. A prompt with no tokens, and a limit below 1, give `Failed`. A prompt with more tokens than the context of the model gives `Failed`, and `too_long` is true for its message.

`Gone` tells that the process of the worker ended, with its status. The system can stop a process for memory. The program then closes the session and can start a new one.

`ask` on a session that is busy stops the program with exit 134.

On an engine with no processes, `start` loads the checkpoint, and `ask` runs the model before it returns.

## Executable example

```fern test name=std-ai-session-example
import "std/ai/sample";
import "std/ai/session";

function main(): i32 {
  let s = session.start("no/such/directory");
  let (after, event) = s.ask("A prompt", 4, sample.greedy()).wait();
  let _ = after.close();
  match (event) {
    session.Failed(why) => {
      if (why != "files: the program cannot open no/such/directory/config.json") { return 2; }
    },
    _ => { return 1; }
  }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<events>>

<<messages>>

<<the worker>>

<<the session>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module keeps a language model in a worker process and gives each
// token of an answer when the model writes it.
```

### `dependencies`

```fern
<<dependencies>>=
import "std/ai/decoder";
import "std/ai/files";
import "std/ai/generate";
import "std/ai/picture";
import "std/ai/sample";
import "std/ai/scene";
import "std/ai/tokenizer";
import "std/binary";
import "std/crypto";
import "std/hex";
import "std/number_parse";
import "std/utf8";
import "std/worker";
```

### `events`

```fern
<<events>>=
// Why an answer ended.
pub enum Cause {
  // The model reached a stop of `std/ai/generate`.
  Stopped(generate.Stop),
  // The program asked for a cancel.
  Cancelled,
}

pub function (c: Cause) name(): string {
  match (c) {
    Stopped(why) => {
      return why.name();
    },
    Cancelled => {
      return "a cancel";
    }
  }
}

// One event of a session.
pub enum Event {
  // A token of the answer, and its text.
  Token(i32, string),
  // The model read the first value of the tokens of the prompt that are not
  // in its cache. The second value is the number of those tokens. A prompt
  // of one part has no such event.
  Read(i32, i32),
  // The answer ended. The string is the text that the last tokens left.
  Ended(Cause, string),
  // The worker cannot give an answer. The string tells why.
  Failed(string),
  // The checkpoint is in memory. This is the answer to `check`.
  Loaded,
  // The session has no event at this time.
  Nothing,
  // The process of the worker ended. The value is its status.
  Gone(i32),
}
```

### `messages`

A request is a head, then the prompt, then the file of a picture. The head has the limit of the answer in 4 bytes, little-endian, the options, and the number of bytes of the file. A request with no bytes is a `check`. A part starts with one byte that tells its kind.

```fern
<<messages>>=
const TOKEN: u8 = 1u8;

const ENDED: u8 = 2u8;

const FAILED: u8 = 3u8;

const LOADED: u8 = 4u8;

const READ: u8 = 5u8;

function number(n: i32): u8[] {
  return [(n & 255) as u8, (n >> 8 & 255) as u8, (n >> 16 & 255) as u8, (n >> 24 & 255) as u8];
}

function number_at(bytes: [u8], at: i32): i32 {
  return bytes[at] as i32 | bytes[at + 1] as i32 << 8 | bytes[at + 2] as i32 << 16 | bytes[at + 3] as i32 << 24;
}

// The bytes before the prompt of a request: the limit, which is negative
// for a request that reads the prompt and writes no answer, the options,
// the number of bytes of the file of a picture after the prompt, and the
// number of bytes of the prompt whose cache the worker writes to its file.
const HEAD: i32 = 36;

function head_of(limit: i32, o: sample.Options, file: i32, keep: i32): u8[] {
  let out: u8[] = [];
  for n in [limit, f32_bits(o.temperature), o.top_k, f32_bits(o.top_p), f32_bits(o.repeat), (o.seed & 4294967295i64) as i32, (o.seed >> 32i64) as i32, file, keep] {
    out = out.concat(number(n));
  }
  return out;
}

// The index of the first byte of the file of a picture in the request
// `request`, which is the number of its bytes when it has no file.
function file_at(request: [u8]): i32 {
  let size = number_at(request, 28);
  return if (size < 0 || size > request.len() - HEAD) { request.len() } else { request.len() - size };
}

function options_at(bytes: [u8], at: i32): sample.Options {
  let seed = number_at(bytes, at + 16) as i64 & 4294967295i64 | number_at(bytes, at + 20) as i64 << 32i64;
  return sample.Options { temperature: f32_from_bits(number_at(bytes, at)), top_k: number_at(bytes, at + 4), top_p: f32_from_bits(number_at(bytes, at + 8)), repeat: f32_from_bits(number_at(bytes, at + 12)), seed: seed };
}

function with_text(head: u8[], text: string): u8[] {
  for b in text.as_bytes() {
    head = head.append(b);
  }
  return head;
}

function text_between(bytes: [u8], at: i32, end: i32): string {
  let rest: u8[] = [];
  for i in at..end {
    rest = rest.append(bytes[i]);
  }
  return utf8.from_bytes_lossy(rest);
}

function text_from(bytes: [u8], at: i32): string {
  return text_between(bytes, at, bytes.len());
}

function token_part(id: i32, text: string): u8[] {
  let head: u8[] = [TOKEN];
  return with_text(head.concat(number(id)), text);
}

function read_part(done: i32, count: i32): u8[] {
  let head: u8[] = [READ];
  return head.concat(number(done)).concat(number(count));
}

// The kind and the value of a cause: 0 is a stop token and its number, 1
// is the token limit, 2 is a full cache, and 3 is a cancel.
function cause_code(c: Cause): (i32, i32) {
  match (c) {
    Stopped(generate.StopToken(id)) => {
      return (0, id);
    },
    Stopped(generate.TokenLimit) => {
      return (1, 0);
    },
    Stopped(generate.ContextFull) => {
      return (2, 0);
    },
    Cancelled => {
      return (3, 0);
    }
  }
}

function cause_of(kind: i32, value: i32): Cause {
  if (kind == 0) {
    return Stopped(generate.StopToken(value));
  }
  if (kind == 1) {
    return Stopped(generate.TokenLimit);
  }
  if (kind == 2) {
    return Stopped(generate.ContextFull);
  }
  return Cancelled;
}

// The most resident memory of this process in KiB, from the Linux kernel.
// 0 when the system does not tell it.
function peak_now(): i32 {
  let Ok(status) = read_file("/proc/self/status") else {
    return 0;
  };
  for line in status.split("\n") {
    if (line.starts_with("VmHWM:") && line.ends_with(" kB")) {
      return line.drop(6).remove_suffix(" kB").trim().parse[i32]().unwrap_or(0);
    }
  }
  return 0;
}

// The end of an answer: its cause, the memory of the worker, and the text
// that the stream kept.
// The bytes of an ENDED part before its text: the kind, the cause, the
// memory, and the tokens of the context.
const ENDED_HEAD: i32 = 14;

function ended_part(c: Cause, rest: string, tokens: i32): u8[] {
  let (kind, value) = cause_code(c);
  let head: u8[] = [ENDED, kind as u8];
  return with_text(head.concat(number(value)).concat(number(peak_now())).concat(number(tokens)), rest);
}

// The end of a load, with the memory of the worker.
function loaded_part(): u8[] {
  let head: u8[] = [LOADED];
  return head.concat(number(peak_now()));
}

// The memory of the worker that the part `part` tells, or -1.
function peak_in(part: [u8]): i32 {
  if (part.len() >= ENDED_HEAD && part[0] == ENDED) {
    return number_at(part, 6);
  }
  if (part.len() == 5 && part[0] == LOADED) {
    return number_at(part, 1);
  }
  return -1;
}

// The number of tokens of the context that the part `part` tells, or -1.
function tokens_in(part: [u8]): i32 {
  if (part.len() >= ENDED_HEAD && part[0] == ENDED) {
    return number_at(part, 10);
  }
  return -1;
}

function failed_part(why: string): u8[] {
  let head: u8[] = [FAILED];
  return with_text(head, why);
}

// The event of the part `part`.
pub function event_of(part: [u8]): Event {
  if (part.len() >= 5 && part[0] == TOKEN) {
    return Token(number_at(part, 1), text_from(part, 5));
  }
  if (part.len() == 9 && part[0] == READ) {
    return Read(number_at(part, 1), number_at(part, 5));
  }
  if (part.len() >= ENDED_HEAD && part[0] == ENDED) {
    return Ended(cause_of(part[1] as i32, number_at(part, 2)), text_from(part, ENDED_HEAD));
  }
  if (part.len() >= 1 && part[0] == FAILED) {
    return Failed(text_from(part, 1));
  }
  if (part.len() == 5 && part[0] == LOADED) {
    return Event.Loaded;
  }
  return Failed("session: the worker sent a part of no known kind");
}
```

### `the worker`

`answer` is the work of one request. It gives each part to `emit`, and it stops when `emit` returns false. The worker gives it the `emit` of its outbox. A test gives it a function of its own.

```fern
<<the worker>>=
// The model of a worker, or the message of the load that failed.
pub enum Loaded {
  Ready(files.Checkpoint),
  NotReady(string),
}

// Loads the checkpoint in the directory `dir`.
pub function load(dir: string): Loaded {
  match (files.open(dir)) {
    Ok(checkpoint) => {
      return Ready(checkpoint);
    },
    Err(e) => {
      return NotReady(e.message());
    }
  }
}

// What the model reads for the picture of a file. `mark` is the SHA-256 of
// the file, or "" for no picture.
pub struct Seen { mark: string, view: scene.View }

function unseen(): Seen {
  return Seen { mark: "", view: scene.View { high: 0, wide: 0, rows: [], more: [] } };
}

// The model of a worker, with the cache that the last answer left.
// `tokens` has the tokens of that cache. `read` is the number of tokens of
// the last prompt that the model read. A worker that reads pictures has
// their encoder in `eyes`, and the view of its last picture in `seen`.
// `shows` is the mark of the picture whose rows the cache has, or "".
// `dir` is the directory of the checkpoint.
pub struct Held { dir: string, model: Loaded, cache: Option[decoder.Cache], tokens: i32[], read: i32, eyes: Option[files.Eyes], seen: Seen, shows: string }

// Loads the checkpoint in the directory `dir`, with no cache.
pub function held(dir: string): Held {
  return Held { dir: dir, model: load(dir), cache: None, tokens: [], read: 0, eyes: None, seen: unseen(), shows: "" };
}

// Loads the checkpoint of a model that reads pictures in the directory
// `dir`, with no cache.
pub function held_viewer(dir: string): Held {
  match (files.open_viewer(dir)) {
    Ok(v) => {
      return Held { dir: dir, model: Ready(v.words), cache: None, tokens: [], read: 0, eyes: Some(v.eyes), seen: unseen(), shows: "" };
    },
    Err(e) => {
      return Held { dir: dir, model: NotReady(e.message()), cache: None, tokens: [], read: 0, eyes: None, seen: unseen(), shows: "" };
    }
  }
}

// The number of tokens of a prompt that the model reads between two
// looks for a cancel.
const PART: i32 = 16;

// A new cache has a size in steps of STEP tokens, so that the next turn of
// a conversation can use it too.
const STEP: i32 = 512;

// The least number of tokens that make the file of the directory useful.
const LONG: i32 = 32;

// The worker keeps a cache for KEPT tokens at most between two answers.
pub const KEPT: i32 = 4096;

// The number of tokens that `had` and `ids` have in common from the start.
pub function shared(had: [i32], ids: [i32]): i32 {
  let n = 0;
  while (n < had.len() && n < ids.len() && had[n] == ids[n]) {
    n += 1;
  }
  return n;
}

// A cache for `room` tokens with the first `same` tokens of `kept`.
function room_of(m: decoder.Model, room: i32): i32 {
  return ((room + STEP - 1) / STEP * STEP).min(m.config.context);
}

// The tokens of the prompt of the request `request` for a model with the
// words of `l`, or none for a request with no prompt.
function ids_of(l: files.Checkpoint, request: [u8]): i32[] {
  return if (request.len() <= HEAD || number_at(request, 0) == 0) { [] } else { l.words.encode(text_from(request, HEAD)) };
}

// The cache and its tokens for the request `request`: the cache of the file
// of the directory `dir` when it has more of the prompt than `cache`.
function with_start(dir: string, l: Loaded, own cache: Option[decoder.Cache], tokens: i32[], request: [u8]): (Option[decoder.Cache], i32[]) {
  let Ready(checkpoint) = l else {
    return (cache, tokens);
  };
  let ids = ids_of(checkpoint, request);
  let m = checkpoint.model;
  let had = shared(tokens, ids);
  // The model reads a short prompt in less time than the file.
  if (ids.len() - had < LONG) {
    return (cache, tokens);
  }
  let Some(saved) = files.saved_start(dir, m) else {
    return (cache, tokens);
  };
  let same = shared(saved.tokens, ids);
  if (same < had + LONG) {
    return (cache, tokens);
  }
  return match (saved.cache(m, room_of(m, ids.len() + number_at(request, 0).abs()), same)) {
    Ok(c) => (Some(c), ids.slice(0, same)),
    Err(_) => (cache, tokens),
  };
}

// Writes the file of the directory `dir` when the request `request` asks
// for it, the cache has all the tokens of that text, and the file does not
// have them.
function save_start(dir: string, l: Loaded, cache: Option[decoder.Cache], tokens: i32[], request: [u8]): void {
  let keep = if (request.len() <= HEAD) { 0 } else { number_at(request, 32) };
  if (keep <= 0) {
    return;
  }
  if let Ready(checkpoint) = l {
    if let Some(c) = cache {
      let ids = checkpoint.words.encode(text_between(request, HEAD, (HEAD + keep).min(request.len())));
      let saved = match (files.saved_start(dir, checkpoint.model)) {
        Some(s) => shared(s.tokens, ids),
        None => 0,
      };
      if (ids.len() > saved && shared(tokens, ids) == ids.len()) {
        let _ = files.save_start(dir, checkpoint.model, c, ids);
      }
    }
  }
}

function room_for(m: decoder.Model, own kept: Option[decoder.Cache], room: i32, same: i32): Result[decoder.Cache, decoder.Error] {
  match (kept) {
    Some(c) => {
      let has = c.len() + c.room();
      return m.kept(c, if (has >= room) { has } else { room_of(m, room) }, same);
    },
    None => {
      return m.cache(room_of(m, room));
    }
  }
}

// What a request left: the cause of its end, the text that the stream
// kept, the cache with its tokens, and the number of tokens of the prompt
// that the model read.
struct Left { cause: Cause, rest: string, cache: decoder.Cache, tokens: i32[], read: i32 }

// The cache after the model read `count` places, and the scores after
// the last one. `rows` gives the rows of the places from its first value
// to before its second one. The model reads PART places together, and
// `emit` takes the progress between two parts. The scores are None when
// `emit` or `go` asked for a stop there: the cache then has the parts
// before the stop.
function prompt_read(m: decoder.Model, own c: decoder.Cache, count: i32, rows: (i32, i32) => Result[f32[], decoder.Error], emit: (u8[]) => boolean, go: () => boolean): Result[(decoder.Cache, Option[f32[]]), decoder.Error] {
  let row: f32[] = [];
  let at = 0;
  while (at < count) {
    if (!go() || at > 0 && !emit(read_part(at, count))) {
      return Ok((c, None));
    }
    let end = if (at + PART < count) { at + PART } else { count };
    let (next, x) = m.advance_rows(c, rows(at, end)?)?;
    c = next;
    row = x;
    at = end;
  }
  let scores = m.scores(row, 1)?;
  return Ok((c, Some(scores)));
}

function cause_of_end(stop: Option[generate.Stop], cancelled: boolean): Cause {
  if (cancelled) {
    return Cancelled;
  }
  return match (stop) {
    Some(why) => Stopped(why),
    None => Cancelled,
  };
}

// Writes the answer of the run `r` to `emit`. `ids` has the tokens of the
// prompt, and the model read `read` of them.
function written(l: files.Checkpoint, own r: generate.Run, ids: i32[], read: i32, emit: (u8[]) => boolean): Result[Left, decoder.Error] {
  let s = tokenizer.stream(true);
  let all = ids.slice(0, ids.len());
  let cancelled = false;
  while (!cancelled) {
    let (after, token) = generate.next(l.model, r)?;
    r = after;
    let Some(id) = token else {
      break;
    };
    all = all.append(id);
    let (rest, text) = l.words.next(s, id);
    s = rest;
    cancelled = !emit(token_part(id, text));
  }
  let cause = cause_of_end(r.stop(), cancelled);
  let cache = r.cache;
  // The model did not read the last token of the answer.
  let tokens = all.slice(0, cache.len());
  return Ok(Left { cause: cause, rest: s.rest(), cache: cache, tokens: tokens, read: read });
}

// Answers `prompt`. `kept` is the cache that the last answer left, with
// the tokens `had`. The model reads only the tokens of the prompt after
// the tokens that the prompt and the cache have in common from the start.
// It reads the last token of the prompt each time, for the scores after
// it.
function run(l: files.Checkpoint, own kept: Option[decoder.Cache], had: [i32], prompt: string, limit: i32, o: sample.Options, emit: (u8[]) => boolean, go: () => boolean): Result[Left, decoder.Error] {
  let ids = l.words.encode(prompt);
  if (ids.len() == 0) {
    return Err(decoder.NoTokens);
  }
  let same = shared(had, ids).min(ids.len() - 1);
  let model = l.model;
  return read_on(l, kept, decoder.no_picture(), ids, same, (at: i32, end: i32): Result[f32[], decoder.Error] => model.embedded(ids.slice(same + at, same + end)), limit, o, emit, go);
}

// The answer to the prompt with the tokens `ids`, after the model read
// them from the token `same`. `rows` gives the rows of those tokens, with
// 0 for the token `same`. `shows` is the picture of the prompt. A negative
// `limit` asks for no answer.
function read_on(l: files.Checkpoint, own kept: Option[decoder.Cache], shows: decoder.Picture, ids: i32[], same: i32, rows: (i32, i32) => Result[f32[], decoder.Error], limit: i32, o: sample.Options, emit: (u8[]) => boolean, go: () => boolean): Result[Left, decoder.Error] {
  let cache = decoder.showing(room_for(l.model, kept, (ids.len() + limit.abs()).min(l.model.config.context), same)?, shows);
  let (filled, scores) = prompt_read(l.model, cache, ids.len() - same, rows, emit, go)?;
  let read = filled.len() - same;
  let Some(first) = scores else {
    let tokens = ids.slice(0, filled.len());
    return Ok(Left { cause: Cancelled, rest: "", cache: filled, tokens: tokens, read: read });
  };
  if (limit < 0) {
    return Ok(Left { cause: Stopped(generate.TokenLimit), rest: "", cache: filled, tokens: ids, read: read });
  }
  return written(l, generate.after(filled, first, l.stops, limit).sampled(o, ids), ids, read, emit);
}

// `run` for a prompt about the picture with the view `view` of the encoder
// `eyes`.
function run_seen(l: files.Checkpoint, eyes: files.Eyes, view: scene.View, own kept: Option[decoder.Cache], had: [i32], prompt: string, limit: i32, o: sample.Options, emit: (u8[]) => boolean, go: () => boolean): Result[Left, decoder.Error] {
  let ids = l.words.encode(eyes.shown(prompt, view));
  if (ids.len() == 0) {
    return Err(decoder.NoTokens);
  }
  let same = shared(had, ids).min(ids.len() - 1);
  let h = l.model.config.hidden;
  let x = match (picture.mixed(l.model, ids, eyes.mark(), view.rows)) {
    Ok(x) => x,
    Err(picture.Words(e)) => {
      return Err(e);
    },
    Err(_) => {
      return Err(decoder.BadToken(eyes.mark()));
    },
  };
  return read_on(l, kept, view.placed(ids, eyes.mark()), ids, same, (at: i32, end: i32): Result[f32[], decoder.Error] => Ok(x.slice((same + at) * h, (same + end) * h)), limit, o, emit, go);
}

// The work of one request with the model `l`: the cache and its tokens
// for the next request, and the number of tokens that the model read.
function turn(l: Loaded, own cache: Option[decoder.Cache], tokens: i32[], request: [u8], emit: (u8[]) => boolean, go: () => boolean): (Option[decoder.Cache], i32[], i32) {
  match (l) {
    NotReady(why) => {
      let _ = emit(failed_part(why));
      return (None, [], 0);
    },
    Ready(checkpoint) => {
      if (request.len() == 0) {
        let _ = emit(loaded_part());
        return (cache, tokens, 0);
      }
      if (request.len() < HEAD || number_at(request, 0) == 0) {
        let _ = emit(failed_part("session: the limit of an answer must be 1 or more"));
        return (cache, tokens, 0);
      }
      if (file_at(request) < request.len()) {
        let _ = emit(failed_part("session: this model does not read pictures"));
        return (cache, tokens, 0);
      }
      return kept_after(run(checkpoint, cache, tokens, text_from(request, HEAD), number_at(request, 0), options_at(request, 4), emit, go), emit);
    }
  }
}

// Sends the end of the answer `r`, and gives the cache and its tokens for
// the next request, and the number of tokens that the model read.
function kept_after(r: Result[Left, decoder.Error], emit: (u8[]) => boolean): (Option[decoder.Cache], i32[], i32) {
  match (r) {
    Ok(left) => {
      let _ = emit(ended_part(left.cause, left.rest, left.tokens.len()));
      let read = left.read;
      let had = left.tokens;
      let after = left.cache;
      if (after.len() + after.room() > KEPT) {
        return (None, [], read);
      }
      return (Some(after), had, read);
    },
    Err(e) => {
      let _ = emit(failed_part(e.message()));
      return (None, [], 0);
    }
  }
}

// The view of the picture of the file `file` with the mark `mark`. The
// encoder does not run for the picture of `had`.
function view_of(eyes: files.Eyes, had: Seen, mark: string, file: [u8]): Result[Seen, picture.Error] {
  if (mark == had.mark) {
    return Ok(had);
  }
  return Ok(Seen { mark: mark, view: eyes.view(file)? });
}

// Does the work of the request `request` with the model and the cache of
// `h`, and returns them for the next request. `emit` takes each part and
// returns false to ask for a stop. `go` returns false to ask for a stop
// while the model reads the prompt.
pub function answer(own h: Held, request: [u8], emit: (u8[]) => boolean, go: () => boolean): Held {
  let dir = h.dir;
  let model = h.model;
  let eyes = h.eyes;
  let seen = h.seen;
  let (cache, tokens) = with_start(dir, model, h.cache, h.tokens, request);
  let (kept, had, read) = turn(model, cache, tokens, request, emit, go);
  save_start(dir, model, kept, had, request);
  return Held { dir: dir, model: model, cache: kept, tokens: had, read: read, eyes: eyes, seen: seen, shows: "" };
}

// The language model, the encoder and the view of the picture of `file`
// for the worker `h`, or the message of a failure.
function looked(h: Held, limit: i32, mark: string, file: [u8]): Result[(files.Checkpoint, files.Eyes, Seen), string] {
  let l = match (h.model) {
    Ready(l) => l,
    NotReady(why) => {
      return Err(why);
    },
  };
  let Some(eyes) = h.eyes else {
    return Err("session: this model does not read pictures");
  };
  if (limit < 1) {
    return Err("session: the limit of an answer must be 1 or more");
  }
  match (view_of(eyes, h.seen, mark, file)) {
    Ok(seen) => {
      return Ok((l, eyes, seen));
    },
    Err(why) => {
      return Err(why.message());
    }
  }
}

// `answer` for a worker that reads pictures. A request with the file of
// a picture is a prompt about that picture.
pub function answer_seen(own h: Held, request: [u8], emit: (u8[]) => boolean, go: () => boolean): Held {
  let at = if (request.len() < HEAD) { request.len() } else { file_at(request) };
  if (at == request.len()) {
    // The cache of a picture is not for a prompt with no picture.
    return answer(if (h.shows == "") { h } else { Held { ...h, cache: None, tokens: [] } }, request, emit, go);
  }
  let file = request[at:request.len()];
  let mark = hex.encode(crypto.sha256(file));
  let (l, eyes, seen) = match (looked(h, number_at(request, 0), mark, file)) {
    Ok(all) => all,
    Err(why) => {
      let _ = emit(failed_part(why));
      return Held { ...h, read: 0 };
    },
  };
  // The cache of a different picture, or of no picture, has other rows
  // for the same tokens.
  let same = h.shows == mark;
  let dir = h.dir;
  let model = h.model;
  let tokens = if (same) { h.tokens } else { [] };
  let cache = if (same) { h.cache } else { None };
  let (kept, had, read) = kept_after(run_seen(l, eyes, seen.view, cache, tokens, text_between(request, HEAD, at), number_at(request, 0), options_at(request, 4), emit, go), emit);
  let shows = if (kept.is_some()) { mark } else { "" };
  return Held { dir: dir, model: model, cache: kept, tokens: had, read: read, eyes: Some(eyes), seen: seen, shows: shows };
}

// True when `why` is the message of a `Failed` event for a prompt that has
// more tokens than the context of the model. A shorter prompt can then
// get an answer.
pub function too_long(why: string): boolean {
  return why == decoder.ContextFull.message();
}

// The request for an answer to `prompt` of `limit` tokens at most, with
// the options `o` for the choice of each token.
pub function request_of(prompt: string, limit: i32, o: sample.Options): u8[] {
  return with_text(head_of(limit.max(0), o, 0, 0), prompt);
}

// The request to read `prompt` with no answer. The cache gets room for an
// answer of `limit` tokens after it. The worker writes the cache of the
// first `keep` bytes to its file.
pub function read_request(prompt: string, limit: i32, keep: i32): u8[] {
  return with_text(head_of(-limit.max(1), sample.greedy(), 0, keep.clamp(0, prompt.len())), prompt);
}

// The request for an answer to `prompt` about the picture of the PNG or
// JPEG file `file`. `prompt` is a text of `picture.asked`.
pub function look_request(file: [u8], prompt: string, limit: i32, o: sample.Options): u8[] {
  return with_text(head_of(limit.max(0), o, file.len(), 0), prompt).concat(file);
}

// The prompt of the request `request`. A check has no prompt.
pub function prompt_in(request: [u8]): Option[string] {
  if (request.len() < HEAD) {
    return None;
  }
  return Some(text_between(request, HEAD, file_at(request)));
}

// Sends `text` as an answer: one token for each word, and then the end at
// a stop token. It stops after a token that `emit` refuses.
function said(text: string, before: i32, emit: (u8[]) => boolean): void {
  let words = text.split(" ");
  for i in 0..words.len() {
    let word = if (i == 0) { words[i] } else { " " + words[i] };
    if (!emit(token_part(0, word))) {
      let _ = emit(ended_part(Cancelled, "", before + i));
      return;
    }
  }
  let _ = emit(ended_part(Stopped(generate.StopToken(0)), "", before + words.len()));
}
```

### `the session`

The service gives its own `End` after the handler returns. The handler returns immediately after it sends `Ended` or `Failed`, so the session reads that `End` in the same call. The session is then ready for the next prompt.

```fern
<<the session>>=
// A model in a worker process.
// `peak` is the memory of the worker that its last answer told, and
// `context` is the number of tokens of the context that it told.
pub struct Session { service: worker.Service[Held], peak: i32, context: i32 }

// Starts a worker that loads the checkpoint in the directory `dir`. The
// call does not wait for the load.
pub function start(dir: string): Session {
  return Session { service: worker.service((): Held => held(dir), (own h: Held, request: u8[], out: worker.Outbox): Held => answer(h, request, (part: u8[]): boolean => out.emit(part), (): boolean => !out.cancelled())), peak: 0, context: 0 };
}

// Starts a worker that loads the checkpoint of a model that reads
// pictures in the directory `dir`. The call does not wait for the load.
pub function start_viewer(dir: string): Session {
  return Session { service: worker.service((): Held => held_viewer(dir), (own h: Held, request: u8[], out: worker.Outbox): Held => answer_seen(h, request, (part: u8[]): boolean => out.emit(part), (): boolean => !out.cancelled())), peak: 0, context: 0 };
}

// One answer of a scripted session: the worker writes `text` for a prompt
// that has `has` in it. An empty `has` is in each prompt.
pub struct Line { has: string, text: string }

// The text of the first line of `lines` for the prompt `prompt`.
function line_for(lines: Line[], prompt: string): string {
  for l in lines {
    if (prompt.contains(l.has)) {
      return l.text;
    }
  }
  return "";
}

// The work of one request of a scripted session.
function scripted_turn(lines: Line[], own h: Held, request: [u8], out: worker.Outbox): Held {
  let emit = (part: u8[]): boolean => out.emit(part) && !out.cancelled();
  match (prompt_in(request)) {
    Some(prompt) => {
      if (number_at(request, 0) < 0) {
        let _ = emit(ended_part(Stopped(generate.TokenLimit), "", prompt.split(" ").len()));
        return h;
      }
      said(line_for(lines, prompt), prompt.split(" ").len(), emit);
    },
    None => {
      let _ = emit(loaded_part());
    }
  }
  return h;
}

// A session with no model. For each prompt, its worker writes the text of
// the first line of `lines` for that prompt. A test of a program that
// uses a session gives it the answers of a model in this way.
pub function scripted(lines: Line[]): Session {
  return Session { service: worker.service((): Held => Held { dir: "", model: NotReady("session: this session has no model"), cache: None, tokens: [], read: 0, eyes: None, seen: unseen(), shows: "" }, (own h: Held, request: u8[], out: worker.Outbox): Held => scripted_turn(lines, h, request, out)), peak: 0, context: 0 };
}

// True from `ask` or `check` to the last event of its answer.
pub function (s: Session) busy(): boolean {
  return s.service.busy();
}

// The most resident memory of the worker process in KiB, as the worker
// told it at the end of its last load or answer. The worker has the
// weights and the cache. 0 before the first one, and on a system that does
// not tell it.
pub function (s: Session) peak_kb(): i32 {
  return s.peak;
}

// The number of tokens that the model had in its context at the end of
// its last answer: the tokens of the prompt and of the answer. 0 before
// the first answer.
pub function (s: Session) tokens(): i32 {
  return s.context;
}

// Asks for an answer to `prompt` of `limit` tokens at most. `o` has the
// options for the choice of each token: `sample.greedy()` gives the same
// answer each time. The session must not be busy.
pub function (own s: Session) ask(prompt: string, limit: i32, o: sample.Options): Session {
  return Session { service: s.service.request(request_of(prompt, limit, o)), peak: s.peak, context: s.context };
}

// `ask` for a prompt whose first `keep` bytes are the start of each prompt.
// After the answer, the worker writes the cache of those bytes to a file
// for the next session.
pub function (own s: Session) ask_and_keep(prompt: string, limit: i32, o: sample.Options, keep: i32): Session {
  return Session { service: s.service.request(with_text(head_of(limit.max(0), o, 0, keep.clamp(0, prompt.len())), prompt)), peak: s.peak, context: s.context };
}

// Asks the worker to read `prompt` and to write no answer, so that the
// next prompt with the same start has its first token sooner. The cache
// gets room for an answer of `limit` tokens. The worker writes the cache of
// the first `keep` bytes to a file for the next session, and 0 writes no
// file. The session must not be busy.
pub function (own s: Session) read(prompt: string, limit: i32, keep: i32): Session {
  return Session { service: s.service.request(read_request(prompt, limit, keep)), peak: s.peak, context: s.context };
}

// Asks for an answer to `prompt` about the picture of the PNG or JPEG
// file `file`. `prompt` is a text of `picture.asked`. The session must
// not be busy.
pub function (own s: Session) look(file: [u8], prompt: string, limit: i32, o: sample.Options): Session {
  return Session { service: s.service.request(look_request(file, prompt, limit, o)), peak: s.peak, context: s.context };
}

// Asks if the checkpoint is in memory. The answer is one `Loaded` event
// when the load ends, or one `Failed` event with the cause. The session
// must not be busy.
pub function (own s: Session) check(): Session {
  return Session { service: s.service.request([]), peak: s.peak, context: s.context };
}

// Asks the worker to stop the answer. The answer then ends with
// `Ended(Cancelled, ...)`, or with its own cause when it ended first.
pub function (own s: Session) cancel(): Session {
  return Session { service: s.service.cancel(), peak: s.peak, context: s.context };
}

function turned(own service: worker.Service[Held], peak: i32, context: i32, event: worker.Event): (Session, Event) {
  match (event) {
    worker.Part(part) => {
      let out = event_of(part);
      match (out) {
        Token(_, _) | Read(_, _) => {
          return (Session { service: service, peak: peak, context: context }, out);
        },
        _ => {
          // The handler returned after this part, so its `End` is next.
          let told = peak_in(part);
          let tokens = tokens_in(part);
          let (after, _) = service.wait();
          return (Session { service: after, peak: if (told >= 0) { told } else { peak }, context: if (tokens >= 0) { tokens } else { context } }, out);
        }
      }
    },
    worker.Gone(status) => {
      return (Session { service: service, peak: peak, context: context }, Gone(status));
    },
    _ => {
      return (Session { service: service, peak: peak, context: context }, Nothing);
    }
  }
}

// The next event of the session. The call does not wait.
pub function (own s: Session) poll(): (Session, Event) {
  let peak = s.peak;
  let context = s.context;
  let (service, event) = s.service.poll();
  return turned(service, peak, context, event);
}

// The next event of the session. The call waits for it. A session that is
// not busy has no event to wait for, and the call returns `Nothing`.
pub function (own s: Session) wait(): (Session, Event) {
  let peak = s.peak;
  let context = s.context;
  let (service, event) = s.service.wait();
  return turned(service, peak, context, event);
}

// Ends the worker after the answer that it has, and waits for it. Returns
// the status of its process.
pub function (own s: Session) close(): i32 {
  return s.service.close();
}

// Stops the worker at once, and waits for it. Returns the status of its
// process.
pub function (own s: Session) stop(): i32 {
  return s.service.stop();
}
```
