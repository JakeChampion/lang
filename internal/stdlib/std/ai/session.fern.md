# A model in its own process

This module keeps a language model in a worker process and gives each token of an answer when the model writes it.

## Model

A program with an event loop, such as an Android app, must not run a model on its loop. `start` makes a worker of `std/worker` that loads the checkpoint one time and stays up. The process of the program does not hold the weights.

`ask` gives a prompt to the worker. The worker turns the prompt into tokens and runs the model. It sends each token and the text of the token when the model writes it. `poll` gives the next event and does not wait, so a loop calls it on its timeouts. `wait` gives the next event and waits for it.

`cancel` asks the worker to stop the answer. The worker looks for a cancel before each 8 tokens of the prompt and after each token of the answer. Thus it stops in one step of the model, and it is then ready for the next prompt.

A session has one answer at work at a time. Each answer has a new cache.

## Contracts

An answer is a list of `Token` events, and then one `Ended` or one `Failed` event. `Ended` has the cause and the text that the last tokens left: bytes that were not complete UTF-8.

`check` asks if the checkpoint is in memory. Its answer is one `Loaded` event after the load, so a program can show that the model is ready before the first prompt.

`Failed` has a message. A checkpoint that does not load gives `Failed` for each prompt and for each `check`. A prompt with no tokens, and a limit below 1, give `Failed`.

`Gone` tells that the process of the worker ended, with its status. The system can stop a process for memory. The program then closes the session and can start a new one.

`ask` on a session that is busy stops the program with exit 134.

On an engine with no processes, `start` loads the checkpoint, and `ask` runs the model before it returns.

## Executable example

```fern test name=std-ai-session-example
import "std/ai/session";

function main(): i32 {
  let s = session.start("no/such/directory");
  let (after, event) = s.ask("A prompt", 4).wait();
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
import "std/ai/tokenizer";
import "std/binary";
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

A request is the limit of the answer in 4 bytes, little-endian, and then the prompt. A request with no bytes is a `check`. A part starts with one byte that tells its kind.

```fern
<<messages>>=
const TOKEN: u8 = 1u8;

const ENDED: u8 = 2u8;

const FAILED: u8 = 3u8;

const LOADED: u8 = 4u8;

function number(n: i32): u8[] {
  return [(n & 255) as u8, (n >> 8 & 255) as u8, (n >> 16 & 255) as u8, (n >> 24 & 255) as u8];
}

function number_at(bytes: [u8], at: i32): i32 {
  return bytes[at] as i32 | bytes[at + 1] as i32 << 8 | bytes[at + 2] as i32 << 16 | bytes[at + 3] as i32 << 24;
}

function with_text(head: u8[], text: string): u8[] {
  for b in text.as_bytes() {
    head = head.append(b);
  }
  return head;
}

function text_from(bytes: [u8], at: i32): string {
  let rest: u8[] = [];
  for i in at..bytes.len() {
    rest = rest.append(bytes[i]);
  }
  return utf8.from_bytes_lossy(rest);
}

function token_part(id: i32, text: string): u8[] {
  let head: u8[] = [TOKEN];
  return with_text(head.concat(number(id)), text);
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

function ended_part(c: Cause, rest: string): u8[] {
  let (kind, value) = cause_code(c);
  let head: u8[] = [ENDED, kind as u8];
  return with_text(head.concat(number(value)), rest);
}

function failed_part(why: string): u8[] {
  let head: u8[] = [FAILED];
  return with_text(head, why);
}

// The event of the part `part`.
function event_of(part: [u8]): Event {
  if (part.len() >= 5 && part[0] == TOKEN) {
    return Token(number_at(part, 1), text_from(part, 5));
  }
  if (part.len() >= 6 && part[0] == ENDED) {
    return Ended(cause_of(part[1] as i32, number_at(part, 2)), text_from(part, 6));
  }
  if (part.len() >= 1 && part[0] == FAILED) {
    return Failed(text_from(part, 1));
  }
  if (part.len() == 1 && part[0] == LOADED) {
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

// The number of tokens of a prompt that the model reads between two
// looks for a cancel.
const PART: i32 = 8;

// The cache with the tokens `ids`, and the scores after the last one.
// The model reads PART tokens together. None when `go` asked for a stop
// between two parts.
function prompt_read(m: decoder.Model, own c: decoder.Cache, ids: [i32], go: () => boolean): Result[Option[(decoder.Cache, f32[])], decoder.Error] {
  let row: f32[] = [];
  let at = 0;
  while (at < ids.len()) {
    if (!go()) {
      return Ok(None);
    }
    let part: i32[] = [];
    while (part.len() < PART && at < ids.len()) {
      part = part.append(ids[at]);
      at += 1;
    }
    let (next, x) = m.advance(c, part)?;
    c = next;
    row = x;
  }
  return Ok(Some((c, m.scores(row, 1)?)));
}

// Writes the answer of the run `r` to `emit`, and returns its cause.
function written(l: files.Checkpoint, own r: generate.Run, emit: (u8[]) => boolean): Result[(Cause, string), decoder.Error] {
  let s = tokenizer.stream(true);
  while (true) {
    let (after, token) = generate.next(l.model, r)?;
    r = after;
    let Some(id) = token else {
      break;
    };
    let (rest, text) = l.words.next(s, id);
    s = rest;
    if (!emit(token_part(id, text))) {
      return Ok((Cancelled, s.rest()));
    }
  }
  let Some(why) = r.stop() else {
    return Ok((Cancelled, s.rest()));
  };
  return Ok((Stopped(why), s.rest()));
}

function run(l: files.Checkpoint, prompt: string, limit: i32, emit: (u8[]) => boolean, go: () => boolean): Result[(Cause, string), decoder.Error] {
  let ids = l.words.encode(prompt);
  if (ids.len() == 0) {
    return Err(decoder.NoTokens);
  }
  let room = (ids.len() + limit).min(l.model.config.context);
  let cache = l.model.cache(room)?;
  let Some((filled, scores)) = prompt_read(l.model, cache, ids, go)? else {
    return Ok((Cancelled, ""));
  };
  return written(l, generate.after(filled, scores, l.stops, limit), emit);
}

// Does the work of the request `request` with the model `l`. `emit` takes
// each part and returns false to ask for a stop. `go` returns false to ask
// for a stop while the model reads the prompt.
pub function answer(l: Loaded, request: [u8], emit: (u8[]) => boolean, go: () => boolean): void {
  match (l) {
    NotReady(why) => {
      let _ = emit(failed_part(why));
    },
    Ready(checkpoint) => {
      if (request.len() == 0) {
        let _ = emit([LOADED]);
        return;
      }
      if (request.len() < 4 || number_at(request, 0) < 1) {
        let _ = emit(failed_part("session: the limit of an answer must be 1 or more"));
        return;
      }
      match (run(checkpoint, text_from(request, 4), number_at(request, 0), emit, go)) {
        Ok((cause, rest)) => {
          let _ = emit(ended_part(cause, rest));
        },
        Err(e) => {
          let _ = emit(failed_part(e.message()));
        }
      }
    }
  }
}

// The request for an answer to `prompt` of `limit` tokens at most.
pub function request_of(prompt: string, limit: i32): u8[] {
  return with_text(number(limit), prompt);
}
```

### `the session`

The service gives its own `End` after the handler returns. The handler returns immediately after it sends `Ended` or `Failed`, so the session reads that `End` in the same call. The session is then ready for the next prompt.

```fern
<<the session>>=
// A model in a worker process.
pub struct Session { service: worker.Service[Loaded] }

// Starts a worker that loads the checkpoint in the directory `dir`. The
// call does not wait for the load.
pub function start(dir: string): Session {
  return Session { service: worker.service((): Loaded => load(dir), (l: Loaded, request: u8[], out: worker.Outbox): Loaded => {
    answer(l, request, (part: u8[]): boolean => out.emit(part), (): boolean => !out.cancelled());
    return l;
  }) };
}

// True from `ask` or `check` to the last event of its answer.
pub function (s: Session) busy(): boolean {
  return s.service.busy();
}

// Asks for an answer to `prompt` of `limit` tokens at most. The session
// must not be busy.
pub function (own s: Session) ask(prompt: string, limit: i32): Session {
  return Session { service: s.service.request(request_of(prompt, limit)) };
}

// Asks if the checkpoint is in memory. The answer is one `Loaded` event
// when the load ends, or one `Failed` event with the cause. The session
// must not be busy.
pub function (own s: Session) check(): Session {
  return Session { service: s.service.request([]) };
}

// Asks the worker to stop the answer. The answer then ends with
// `Ended(Cancelled, ...)`, or with its own cause when it ended first.
pub function (own s: Session) cancel(): Session {
  return Session { service: s.service.cancel() };
}

function turned(own service: worker.Service[Loaded], event: worker.Event): (Session, Event) {
  match (event) {
    worker.Part(part) => {
      let out = event_of(part);
      match (out) {
        Token(_, _) => {
          return (Session { service: service }, out);
        },
        _ => {
          // The handler returned after this part, so its `End` is next.
          let (after, _) = service.wait();
          return (Session { service: after }, out);
        }
      }
    },
    worker.Gone(status) => {
      return (Session { service: service }, Gone(status));
    },
    _ => {
      return (Session { service: service }, Nothing);
    }
  }
}

// The next event of the session. The call does not wait.
pub function (own s: Session) poll(): (Session, Event) {
  let (service, event) = s.service.poll();
  return turned(service, event);
}

// The next event of the session. The call waits for it. A session that is
// not busy has no event to wait for, and the call returns `Nothing`.
pub function (own s: Session) wait(): (Session, Event) {
  let (service, event) = s.service.wait();
  return turned(service, event);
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
