# Token sampling

This module chooses the next token of a language model from the scores of all the tokens.

## Model

`Options` has four controls and a seed. `choices` applies the controls to the scores, in the order of the `transformers` library. It gives the tokens that can come next, with the probability of each. `draw` takes one token of the choices with a seeded generator of `std/rand/pcg`. `pick` does the two steps.

The controls apply in this order:

1. The repetition penalty changes the score of each token that the model read or wrote. It divides a positive score by the penalty and multiplies a negative score by it.
2. A temperature of 0 keeps only the token with the largest score. A different temperature divides each score.
3. Top-k keeps the `top_k` largest scores, and each score equal to the smallest of them.
4. Top-p keeps the most probable tokens until their probabilities add to `top_p` or more.

## Contracts

A control with a value out of its range is off. A penalty of 1 or of 0 or less is off. A `top_k` of 0 or less is off. A `top_p` of 0 or less, or of 1 or more, is off.

A temperature of 0 or less gives the token of `tensor.argmax` after the penalty: the largest score, and the lowest token number among equal scores.

The choices always have one token at least, for scores that have one value at least. The probabilities of the choices add to 1.

The same scores, options and generator state give the same token on each target. The arithmetic is IEEE 754 with the software exponent of `std/f64`.

Top-k does not sort the scores. It keeps a heap of `top_k` values. Top-p sorts only the tokens that top-k keeps. With no top-k, top-p sorts all the tokens.

## Executable example

```fern test name=std-ai-sample-example
import "std/ai/sample";
import "std/rand/pcg";

function main(): i32 {
  let scores: f32[] = [1.0f32, 3.0f32, 2.0f32, 0.0f32];
  let o = sample.Options { ...sample.greedy(), temperature: 1.0f32, top_k: 2 };
  let c = sample.choices(scores, [], o);
  if (c.ids.len() != 2 || c.ids[0] != 1 || c.ids[1] != 2) { return 1; }
  let (state, token) = sample.pick(scores, [], o, pcg.rng_seed(7));
  if (token != 1 && token != 2) { return 2; }
  if (sample.pick(scores, [], sample.greedy(), state).1 != 1) { return 3; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<options>>

<<penalty>>

<<top-k>>

<<order>>

<<choices>>

<<draw>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module chooses the next token of a language model from the scores
// of all the tokens.
```

### `dependencies`

```fern
<<dependencies>>=
import "std/ai/tensor";
import "std/f64";
import "std/option";
import "std/rand/pcg";
```

### `options`

```fern
<<options>>=
// The controls of a choice. `repeat` is the repetition penalty. `seed`
// starts the generator of a run.
pub struct Options { temperature: f32, top_k: i32, top_p: f32, repeat: f32, seed: i64 }

// The options that always give the token with the largest score.
pub function greedy(): Options {
  return Options { temperature: 0.0f32, top_k: 0, top_p: 1.0f32, repeat: 1.0f32, seed: 0 };
}

// True if the repetition penalty changes a score.
pub function (o: Options) penalises(): boolean {
  return o.repeat > 0.0f32 && o.repeat != 1.0f32;
}

// True if the options give `tensor.argmax` of the scores for all scores.
pub function (o: Options) is_greedy(): boolean {
  return o.temperature <= 0.0f32 && !o.penalises();
}

// The tokens that can come next, and the probability of each.
pub struct Choices { ids: i32[], weights: f64[] }
```

### `penalty`

```fern
<<penalty>>=
// The scores with the repetition penalty `by` on each token of `seen`. A
// token that is in `seen` many times gets the penalty one time.
function penalised(scores: [f32], seen: [i32], by: f32): f32[] {
  let out = __alloc_f32(scores.len());
  for i in 0..scores.len() {
    out = out.with(i, scores[i]);
  }
  for id in seen {
    if (id >= 0 && id < scores.len()) {
      let s = scores[id];
      out = out.with(id, if (s > 0.0f32) { s / by } else { s * by });
    }
  }
  return out;
}
```

### `top-k`

```fern
<<top-k>>=
// The heap `h` of `count` values, smallest first, after the value at `at`
// moved down to its place.
function settle(own h: f32[], count: i32, at: i32): f32[] {
  let i = at;
  while (true) {
    let low = i;
    let l = 2 * i + 1;
    if (l < count && h[l] < h[low]) {
      low = l;
    }
    if (l + 1 < count && h[l + 1] < h[low]) {
      low = l + 1;
    }
    if (low == i) {
      return h;
    }
    h = h.swap(i, low);
    i = low;
  }
}

// The `k`th largest of the scores, for 0 < k <= scores.len().
function kth_largest(scores: [f32], k: i32): f32 {
  let h = __alloc_f32(k);
  for i in 0..k {
    h = h.with(i, scores[i]);
  }
  let i = k / 2 - 1;
  while (i >= 0) {
    h = settle(h, k, i);
    i -= 1;
  }
  for j in k..scores.len() {
    if (scores[j] > h[0]) {
      h = h.with(0, scores[j]);
      h = settle(h, k, 0);
    }
  }
  return h[0];
}

// The tokens that top-k keeps, in the order of their numbers.
function kept(scores: [f32], k: i32): i32[] {
  let ids: i32[] = [];
  if (k <= 0 || k >= scores.len()) {
    for i in 0..scores.len() {
      ids = ids.append(i);
    }
    return ids;
  }
  let least = kth_largest(scores, k);
  for i in 0..scores.len() {
    if (scores[i] >= least) {
      ids = ids.append(i);
    }
  }
  return ids;
}
```

### `order`

```fern
<<order>>=
// True if the token `a` comes after the token `b`: a smaller score, or an
// equal score and a larger number.
function after(scores: [f32], a: i32, b: i32): boolean {
  return scores[a] < scores[b] || scores[a] == scores[b] && a > b;
}

// The heap `ids` of `count` tokens, last token first, after the token at
// `at` moved down to its place.
function sink(scores: [f32], own ids: i32[], count: i32, at: i32): i32[] {
  let i = at;
  while (true) {
    let top = i;
    let l = 2 * i + 1;
    if (l < count && after(scores, ids[l], ids[top])) {
      top = l;
    }
    if (l + 1 < count && after(scores, ids[l + 1], ids[top])) {
      top = l + 1;
    }
    if (top == i) {
      return ids;
    }
    ids = ids.swap(i, top);
    i = top;
  }
}

// The tokens `ids` with the largest score first. Equal scores are in the
// order of the token numbers.
function sorted(scores: [f32], own ids: i32[]): i32[] {
  let count = ids.len();
  let i = count / 2 - 1;
  while (i >= 0) {
    ids = sink(scores, ids, count, i);
    i -= 1;
  }
  let end = count - 1;
  while (end > 0) {
    ids = ids.swap(0, end);
    ids = sink(scores, ids, end, 0);
    end -= 1;
  }
  return ids;
}
```

### `choices`

```fern
<<choices>>=
// The largest score of the tokens `ids`.
function largest(scores: [f32], ids: [i32]): f32 {
  let most = scores[ids[0]];
  for id in ids {
    if (scores[id] > most) {
      most = scores[id];
    }
  }
  return most;
}

// The first tokens of `c` with probabilities that add to `p` or more.
function nucleus(c: Choices, p: f64): Choices {
  let ids: i32[] = [];
  let weights: f64[] = [];
  let sum = 0.0;
  for i in 0..c.ids.len() {
    ids = ids.append(c.ids[i]);
    weights = weights.append(c.weights[i]);
    sum += c.weights[i];
    if (sum >= p) {
      break;
    }
  }
  for i in 0..weights.len() {
    weights = weights.with(i, weights[i] / sum);
  }
  return Choices { ids: ids, weights: weights };
}

// The choices for the scores `s`, which have the penalty.
function weighed(s: [f32], o: Options): Choices {
  if (o.temperature <= 0.0f32) {
    return Choices { ids: [tensor.argmax(s).unwrap_or(0)], weights: [1.0] };
  }
  let top_p = o.top_p > 0.0f32 && o.top_p < 1.0f32;
  let ids = kept(s, o.top_k);
  if (top_p) {
    ids = sorted(s, ids);
  }
  let most = largest(s, ids);
  let weights: f64[] = [];
  let sum = 0.0;
  for id in ids {
    let w = (((s[id] - most) / o.temperature) as f64).exp();
    weights = weights.append(w);
    sum += w;
  }
  for i in 0..weights.len() {
    weights = weights.with(i, weights[i] / sum);
  }
  let all = Choices { ids: ids, weights: weights };
  if (top_p) {
    return nucleus(all, o.top_p as f64);
  }
  return all;
}

// The tokens that can come after the scores `scores` with the options
// `o`, and the probability of each. `seen` has the tokens that the model
// read and wrote. With top-p, the most probable token is first. With no
// top-p, the tokens are in the order of their numbers.
pub function choices(scores: [f32], seen: [i32], o: Options): Choices {
  if (scores.len() == 0) {
    return Choices { ids: [], weights: [] };
  }
  if (o.penalises()) {
    return weighed(penalised(scores, seen, o.repeat), o);
  }
  return weighed(scores, o);
}
```

### `draw`

```fern
<<draw>>=
// One token of `c`, with the probability that `c` gives it, and the state
// of the generator after the draw. -1 for no choices.
pub function draw(c: Choices, state: i64): (i64, i32) {
  if (c.ids.len() == 0) {
    return (state, -1);
  }
  let (next, bits) = pcg.rng_next(state);
  let at = bits as f64 / 4294967296.0;
  let sum = 0.0;
  for i in 0..c.ids.len() {
    sum += c.weights[i];
    if (at < sum) {
      return (next, c.ids[i]);
    }
  }
  return (next, c.ids[c.ids.len() - 1]);
}

// The next token for the scores `scores`: `draw` of `choices`.
pub function pick(scores: [f32], seen: [i32], o: Options, state: i64): (i64, i32) {
  return draw(choices(scores, seen, o), state);
}
```
