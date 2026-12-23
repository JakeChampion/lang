# Text generation

This module makes the tokens that a language model writes after a prompt.

## Model

A `Run` has a model in the middle of an answer: the cache with the tokens that the model read, and the scores of the next token. `start` gives the prompt to the model. `next` gives one token of the answer for each call, so the caller can show the text while the model writes it. `greedy` calls `next` until the answer ends, and it returns all the tokens.

By default, each token is the token with the largest score. For equal scores, the token with the lowest number wins. `Run.sampled` gives a run the options of `std/ai/sample`: a temperature, top-k, top-p, a repetition penalty and a seed. The same model, prompt, options and seed give the same tokens on each target.

## Contracts

An answer ends for one of three causes, and `Stop` names the cause. The model wrote a token of the stop set. The answer has the largest number of tokens that the caller permits. The cache is full.

The tokens of an answer do not include the stop token. `StopToken` has it.

`next` runs the model only when the caller asks for a token. A run that stops at the token limit does not compute scores that nobody reads.

## Executable example

```fern test name=std-ai-generate-example
import "std/ai/generate";

function main(): i32 {
  if (generate.TokenLimit.name() != "the token limit") { return 1; }
  if (generate.StopToken(2).name() != "the stop token 2") { return 2; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<stop causes>>

<<runs>>

<<greedy>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module makes the tokens that a language model writes after a
// prompt.
```

### `dependencies`

```fern
<<dependencies>>=
import "std/ai/decoder";
import "std/ai/sample";
import "std/ai/tensor";
import "std/option";
import "std/rand/pcg";
```

### `stop causes`

```fern
<<stop causes>>=
// Why an answer ended.
pub enum Stop {
  // The model wrote this token of the stop set.
  StopToken(i32),
  // The answer has the largest number of tokens that the caller permits.
  TokenLimit,
  // The cache has no room for one more token.
  ContextFull,
}

pub function (s: Stop) name(): string {
  match (s) {
    StopToken(id) => {
      return "the stop token " + id.to_string();
    },
    TokenLimit => {
      return "the token limit";
    },
    ContextFull => {
      return "a full cache";
    }
  }
}
```

### `runs`

```fern
<<runs>>=
// A model in the middle of an answer. `scores` has the score of each token
// that can come next. `waiting` is the last token of the answer when the
// model did not read it yet, and -1 if not. `made` is the number of tokens
// of the answer, and `limit` is the largest number. `options` chooses each
// token, `rng` is the state of its generator, and `seen` has the tokens
// that its repetition penalty applies to.
pub struct Run { cache: decoder.Cache, scores: f32[], waiting: i32, made: i32, limit: i32, stops: i32[], ended: Option[Stop], options: sample.Options, rng: i64, seen: i32[] }

// Gives the tokens `prompt` to the model `m`. The answer has `limit`
// tokens at most, and it ends before a token of `stops`.
pub function start(m: decoder.Model, own c: decoder.Cache, prompt: [i32], stops: i32[], limit: i32): Result[Run, decoder.Error] {
  let (cache, scores) = m.prefill(c, prompt)?;
  return Ok(after(cache, scores, stops, limit));
}

// A run for a cache that has the prompt. `scores` has the score of each
// token that can come after the prompt.
pub function after(own c: decoder.Cache, scores: f32[], stops: i32[], limit: i32): Run {
  return Run { cache: c, scores: scores, waiting: -1, made: 0, limit: limit, stops: stops, ended: None, options: sample.greedy(), rng: 0, seen: [] };
}

// The run with the options `o` for each token of the answer. `prompt` has
// the tokens that the model read: the repetition penalty applies to them
// and to the tokens of the answer.
pub function (own r: Run) sampled(o: sample.Options, prompt: [i32]): Run {
  let seen: i32[] = [];
  if (o.penalises()) {
    for id in prompt {
      seen = seen.append(id);
    }
  }
  return Run { ...r, options: o, rng: pcg.rng_seed(o.seed), seen: seen };
}

// Why the answer ended. None while it can continue.
pub function (r: Run) stop(): Option[Stop] {
  return r.ended;
}

// The number of tokens of the answer.
pub function (r: Run) count(): i32 {
  return r.made;
}

function ended(own r: Run, why: Stop): Run {
  return Run { ...r, ended: Some(why) };
}

function has(ids: i32[], id: i32): boolean {
  for x in ids {
    if (x == id) {
      return true;
    }
  }
  return false;
}

// The run after the model read the token that waits.
function read(m: decoder.Model, own r: Run): Result[Run, decoder.Error] {
  let waiting = r.waiting;
  let made = r.made;
  let limit = r.limit;
  let stops = r.stops;
  let options = r.options;
  let rng = r.rng;
  let seen = r.seen;
  // The run must not keep the cache during the step. A second owner makes
  // the step copy the cache.
  let cache = r.cache;
  let (after, scores) = m.step(cache, waiting)?;
  return Ok(Run { cache: after, scores: scores, waiting: -1, made: made, limit: limit, stops: stops, ended: None, options: options, rng: rng, seen: seen });
}

// The next token of the answer, and the run after it. None when the
// answer ended: `stop` then gives the cause.
pub function next(m: decoder.Model, own r: Run): Result[(Run, Option[i32]), decoder.Error] {
  if (r.ended.is_some()) {
    return Ok((r, None));
  }
  if (r.made >= r.limit) {
    return Ok((ended(r, TokenLimit), None));
  }
  if (r.waiting >= 0) {
    if (r.cache.room() == 0) {
      return Ok((ended(r, ContextFull), None));
    }
    r = read(m, r)?;
  }
  // A model has one token at least, so there is a largest score.
  let token = 0;
  if (r.options.is_greedy()) {
    token = tensor.argmax(r.scores).unwrap_or(0);
  } else {
    let (rng, drawn) = sample.pick(r.scores, r.seen, r.options, r.rng);
    r = Run { ...r, rng: rng };
    token = drawn;
  }
  if (has(r.stops, token)) {
    return Ok((ended(r, StopToken(token)), None));
  }
  if (r.options.penalises()) {
    r = Run { ...r, seen: r.seen.append(token) };
  }
  return Ok((Run { ...r, waiting: token, made: r.made + 1 }, Some(token)));
}
```

### `greedy`

```fern
<<greedy>>=
// A complete answer. `cache` has the tokens that the model read. Its
// `reset` gives the memory for the next prompt.
pub struct Output { tokens: i32[], stop: Stop, cache: decoder.Cache }

// The answer of the model `m` to the tokens `prompt`: `limit` tokens at
// most, and it ends before a token of `stops`.
pub function greedy(m: decoder.Model, own c: decoder.Cache, prompt: [i32], stops: i32[], limit: i32): Result[Output, decoder.Error] {
  let r = start(m, c, prompt, stops, limit)?;
  let tokens: i32[] = [];
  let stop = TokenLimit;
  while (true) {
    let (after, token) = next(m, r)?;
    r = after;
    match (token) {
      Some(id) => {
        tokens = tokens.append(id);
      },
      None => {
        stop = r.ended.unwrap_or(TokenLimit);
        break;
      }
    }
  }
  return Ok(Output { tokens: tokens, stop: stop, cache: r.cache });
}
```
