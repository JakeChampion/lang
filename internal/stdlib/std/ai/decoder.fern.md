# Decoder-only transformers

This module runs a language model of the Llama family or of the Qwen3 family: a stack of decoder blocks that gives a score for each token that can come next.

## Model

A `Config` has the sizes of the model, from its `config.json` file. `model` takes the tensors of a safetensors file and checks each shape against the configuration. `forward` takes a list of tokens and gives the scores at each position.

Each block has an RMS norm and attention to the positions at and before its own. Then it has a second RMS norm and an MLP with a SiLU gate. The attention turns the queries and the keys by their positions (rotary positions). It can have fewer heads for the keys and the values than for the queries. The output matrix is the embedding matrix, or the `lm_head.weight` matrix for a model whose `tie_word_embeddings` field is false.

A Qwen3 model also has an RMS norm for each head of the queries and of the keys, before the rotary positions. The size of its heads comes from the `head_dim` field, and it is not always the hidden size divided by the heads.

A `qwen3_vl_text` model is a Qwen3 model that reads pictures. A place of a picture has a position for its token, for its row and for its column. A part of the pairs of a head turns by each of the three. For a token of text, the three positions are equal. The model also adds rows of the picture to its own rows after its first blocks. `showing` gives such a `Picture` to a cache.

## Contracts

`config` refuses a configuration that the module does not run, and the error names the field. The model type must be `llama`, `qwen3` or `qwen3_vl_text`, and the activation must be SiLU. The attention and the MLP must have no bias. The rotary positions must have no scale. A `qwen3_vl_text` model must have the `rope_scaling` field with the number of pairs for each of its three positions.

`model` returns an error for a missing tensor and for a wrong shape, before any step runs. `model_at` is `model` for a checkpoint that has the tensors of its language model under a different prefix, as a model that reads pictures has. `config_of` reads the object of such a checkpoint that has the configuration of the language model. `forward`, `step` and `prefill` return an error for a token outside the vocabulary and for more tokens than the longest context.

`forward` computes each position again for each call. It is the reference for the cache. With the weights of each of the two fixtures, its hidden states and its scores are within 5e-5 of the `transformers` library.

A `Cache` keeps the keys and the values of the tokens that the model read. `step` gives one token to the model and returns the scores of the next token. `prefill` gives many tokens, and it computes the scores only after the last one. `advance` gives many tokens and computes no scores. `advance_rows` is `advance` for rows that are not the embeddings of tokens, and `embedded` gives the rows of tokens. Values that are not whole rows give the `Kernel` error.

The tokens of one call go through each block together, so each matrix is read one time for the call. Thus one call with many tokens is faster than many calls, and the values are the same. The scores of `step` and `prefill` are within 1e-5 of the scores of `forward`.

`cache` allocates all the memory of a cache: `8 * limit * layers * kv_heads * head_dim` bytes. A step allocates the scores of one row for each block: `4 * heads` bytes for each token in the cache. A step into a full cache returns `ContextFull`. The cache does not remove old tokens.

## Executable example

```fern test name=std-ai-decoder-example
import "std/ai/decoder";

function main(): i32 {
  let text = "{\"model_type\":\"llama\",\"vocab_size\":64,\"hidden_size\":24,\"num_hidden_layers\":2,\"num_attention_heads\":6,\"num_key_value_heads\":2,\"intermediate_size\":40,\"rms_norm_eps\":1e-05,\"rope_theta\":100000.0,\"max_position_embeddings\":32,\"hidden_act\":\"silu\",\"tie_word_embeddings\":true,\"bos_token_id\":1,\"eos_token_id\":2}";
  let Ok(c) = decoder.config(text) else { return 1; };
  if (c.head_dim != 4 || c.layers != 2 || c.last_token != 2) { return 2; }
  match (decoder.config("{\"model_type\":\"gpt2\"}")) {
    Ok(_) => { return 3; },
    Err(e) => {
      if (e.message() != "decoder: the configuration has the model_type gpt2, which is not supported") { return 4; }
    }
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

<<errors>>

<<configuration>>

<<weights>>

<<rotary positions>>


<<blocks>>

<<forward>>

<<cache>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module runs a language model of the Llama family.
```

### `dependencies`

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "std/ai/safetensors";
import "std/ai/tensor";
import "std/f32";
import "std/json";
import "std/number_parse";
```

### `errors`

```fern
<<errors>>=
pub enum Error {
  // The configuration is not a JSON object.
  NotJson,
  // The configuration does not have the field of the string, or the field
  // has a wrong value.
  BadField(string),
  // The field of the first string has the value of the second string,
  // which the module does not run.
  Unsupported(string, string),
  // The weights do not have the tensor of the string.
  MissingTensor(string),
  // The tensor of the string does not have the shape of the configuration.
  WrongShape(string),
  // The token is not in the vocabulary.
  BadToken(i32),
  // There are more tokens than the longest context, or than a cache can
  // have.
  ContextFull,
  // There are no tokens.
  NoTokens,
  // A cache cannot have the number of tokens.
  BadLimit(i32),
  // A kernel refused a shape.
  Kernel(tensor.Error),
}

// One arm for each case.
// fern-lint: allow cyclomatic-complexity
pub function (e: Error) message(): string {
  match (e) {
    NotJson => {
      return "decoder: the configuration is not a JSON object";
    },
    BadField(name) => {
      return "decoder: the configuration has no correct " + name;
    },
    Unsupported(name, value) => {
      return "decoder: the configuration has the " + name + " " + value + ", which is not supported";
    },
    MissingTensor(name) => {
      return "decoder: the weights have no tensor " + name;
    },
    WrongShape(name) => {
      return "decoder: the tensor " + name + " does not have the shape of the configuration";
    },
    BadToken(id) => {
      return "decoder: the token " + id.to_string() + " is not in the vocabulary";
    },
    ContextFull => {
      return "decoder: there are more tokens than the longest context";
    },
    NoTokens => {
      return "decoder: there are no tokens";
    },
    BadLimit(limit) => {
      return "decoder: a cache cannot have " + limit.to_string() + " tokens";
    },
    Kernel(inner) => {
      return "decoder: " + inner.message();
    }
  }
}

pub function (e: Error) to_string(): string {
  return e.message();
}

impl error.Error for Error {}

impl cmp.Display for Error {}

function checked[T](r: Result[T, tensor.Error]): Result[T, Error] {
  match (r) {
    Ok(value) => {
      return Ok(value);
    },
    Err(e) => {
      return Err(Kernel(e));
    }
  }
}
```

### `configuration`

```fern
<<configuration>>=
// The sizes of a model. `heads` is the number of query heads, and
// `kv_heads` is the number of heads of the keys and the values. `mlp` is
// the width of the MLP. `eps` is the value that each RMS norm adds, and
// `rope_base` is the base of the rotary positions. `context` is the
// largest number of tokens. With `qk_norm`, each head of the queries and
// of the keys has an RMS norm, as Qwen3 has. `turns` is the number of
// pairs of a head that turn by the row of a place of a picture, and the
// number that turn by its column. It is 0 for a model with no such pairs.
pub struct Config { vocab: i32, hidden: i32, layers: i32, heads: i32, kv_heads: i32, head_dim: i32, mlp: i32, eps: f32, rope_base: f64, context: i32, first_token: i32, last_token: i32, qk_norm: boolean, tied: boolean, turns: i32 }

function whole(o: json.JsonObject, name: string): Result[i32, Error] {
  let Some(json.JNumber(text)) = o.get(name) else {
    return Err(BadField(name));
  };
  let Ok(n) = text.parse[i32]() else {
    return Err(BadField(name));
  };
  if (n < 0) {
    return Err(BadField(name));
  }
  return Ok(n);
}

function real(o: json.JsonObject, name: string): Result[f64, Error] {
  let Some(json.JNumber(text)) = o.get(name) else {
    return Err(BadField(name));
  };
  let Ok(x) = text.parse[f64]() else {
    return Err(BadField(name));
  };
  if (!(x > 0.0)) {
    return Err(BadField(name));
  }
  return Ok(x);
}

// The field `name` must be the string `want`.
function text_is(o: json.JsonObject, name: string, want: string): Result[void, Error] {
  match (o.get(name)) {
    Some(json.JString(got)) => {
      if (got == want) {
        return Ok(());
      }
      return Err(Unsupported(name, got));
    },
    _ => {
      return Err(BadField(name));
    }
  }
}

// The field `name` must be `want`. Without the field, `fallback` is its
// value.
function flag_is(o: json.JsonObject, name: string, want: boolean, fallback: boolean): Result[void, Error] {
  let got = fallback;
  match (o.get(name)) {
    Some(json.JBool(b)) => {
      got = b;
    },
    _ => {}
  }
  if (got == want) {
    return Ok(());
  }
  return Err(Unsupported(name, got.to_string()));
}

function not_set(o: json.JsonObject, name: string): Result[void, Error] {
  match (o.get(name)) {
    None => {
      return Ok(());
    },
    Some(json.JNull) => {
      return Ok(());
    },
    Some(_) => {
      return Err(Unsupported(name, "that is set"));
    }
  }
}

// Whether the model has the norms of Qwen3. The `model_type` field must be
// `llama`, `qwen3` or `qwen3_vl_text`.
function has_qk_norm(o: json.JsonObject): Result[boolean, Error] {
  match (o.get("model_type")) {
    Some(json.JString(got)) => {
      if (got == "llama" || got == "qwen3" || got == "qwen3_vl_text") {
        return Ok(got != "llama");
      }
      return Err(Unsupported("model_type", got));
    },
    _ => {
      return Err(BadField("model_type"));
    }
  }
}

function supported(o: json.JsonObject): Result[void, Error] {
  text_is(o, "hidden_act", "silu")?;
  flag_is(o, "attention_bias", false, false)?;
  return flag_is(o, "mlp_bias", false, false);
}

// The number of pairs of a head that turn by the row of a place of a
// picture. The `rope_scaling` field of a language model that reads
// pictures gives it. The pairs for the row, for the column and for the
// token must alternate. A different model must not have the field.
function turns_of(o: json.JsonObject, head_dim: i32): Result[i32, Error] {
  if (o.get("model_type") != Some(json.JString("qwen3_vl_text"))) {
    not_set(o, "rope_scaling")?;
    return Ok(0);
  }
  let Some(json.JObject(scaling)) = o.get("rope_scaling") else {
    return Err(BadField("rope_scaling"));
  };
  text_is(scaling, "rope_type", "default")?;
  flag_is(scaling, "mrope_interleaved", true, false)?;
  return section_of(scaling, head_dim / 2);
}

// The middle one of the three sizes of `mrope_section`, for a head of
// `pairs` pairs.
function section_of(scaling: json.JsonObject, pairs: i32): Result[i32, Error] {
  let Some(json.JArray(parts)) = scaling.get("mrope_section") else {
    return Err(BadField("mrope_section"));
  };
  let sizes = parts.map((part: json.JsonValue): i32 => match (part) {
    json.JNumber(text) => text.parse[i32]().unwrap_or(0),
    _ => 0,
  });
  if (sizes.len() != 3 || sizes[1] < 1 || sizes[1] != sizes[2] || sizes[0] < sizes[1] || sizes[0] + 2 * sizes[1] != pairs) {
    return Err(BadField("mrope_section"));
  }
  return Ok(sizes[1]);
}

// The sizes must agree: the heads of the keys divide the heads of the
// queries, and a head has pairs of values.
function heads_agree(c: Config): Result[void, Error] {
  if (c.heads == 0 || c.head_dim == 0 || c.head_dim % 2 != 0) {
    return Err(BadField("num_attention_heads or head_dim"));
  }
  if (c.kv_heads == 0 || c.heads % c.kv_heads != 0) {
    return Err(BadField("num_key_value_heads"));
  }
  return Ok(());
}

function sized(c: Config): Result[Config, Error] {
  if (c.vocab == 0 || c.hidden == 0 || c.mlp == 0 || c.context == 0) {
    return Err(BadField("vocab_size, hidden_size, intermediate_size or max_position_embeddings"));
  }
  heads_agree(c)?;
  if (c.first_token >= c.vocab || c.last_token >= c.vocab) {
    return Err(BadField("bos_token_id or eos_token_id"));
  }
  return Ok(c);
}

// The number of values of a head: the `head_dim` field, or without it the
// hidden size divided by the heads.
function head_dim_of(o: json.JsonObject, hidden: i32, heads: i32): Result[i32, Error] {
  match (o.get("head_dim")) {
    None => {},
    Some(json.JNull) => {},
    Some(_) => {
      return whole(o, "head_dim");
    }
  }
  if (heads == 0 || hidden % heads != 0) {
    return Err(BadField("num_attention_heads"));
  }
  return Ok(hidden / heads);
}

function wholes(o: json.JsonObject, names: string[]): Result[i32[], Error] {
  let out: i32[] = [];
  for name in names {
    out = out.append(whole(o, name)?);
  }
  return Ok(out);
}

// Whether the scores come from the embeddings: the `tie_word_embeddings`
// field, which is true without the field.
function is_tied(o: json.JsonObject): boolean {
  match (o.get("tie_word_embeddings")) {
    Some(json.JBool(b)) => {
      return b;
    },
    _ => {
      return true;
    }
  }
}

// The configuration of the `config.json` file `text`.
pub function config(text: string): Result[Config, Error] {
  let Ok(json.JObject(o)) = json.parse(text) else {
    return Err(NotJson);
  };
  return config_of(o);
}

// The configuration of the object `o` of a `config.json` file. A model
// that reads more than text has the configuration of its language model
// in such an object.
pub function config_of(o: json.JsonObject): Result[Config, Error] {
  let qk_norm = has_qk_norm(o)?;
  supported(o)?;
  let n = wholes(o, ["vocab_size", "hidden_size", "num_hidden_layers", "num_attention_heads", "num_key_value_heads", "intermediate_size", "max_position_embeddings", "bos_token_id", "eos_token_id"])?;
  let head_dim = head_dim_of(o, n[1], n[3])?;
  return sized(Config { vocab: n[0], hidden: n[1], layers: n[2], heads: n[3], kv_heads: n[4], head_dim: head_dim, mlp: n[5], eps: real(o, "rms_norm_eps")? as f32, rope_base: real(o, "rope_theta")?, context: n[6], first_token: n[7], last_token: n[8], qk_norm: qk_norm, tied: is_tied(o), turns: turns_of(o, head_dim)? });
}
```

### `weights`

```fern
<<weights>>=
// The tensors of one block. `q_norm` and `k_norm` are empty for a model
// with no norm of the queries and the keys.
pub struct Layer { q_norm: f32[], k_norm: f32[], norm_in: f32[], q: tensor.Tensor, k: tensor.Tensor, v: tensor.Tensor, o: tensor.Tensor, norm_mid: f32[], gate: tensor.Tensor, up: tensor.Tensor, down: tensor.Tensor }

// A model with its weights. `embed` has one row for each token. `out`
// gives the scores, and it is `embed` for a model with tied embeddings.
pub struct Model { config: Config, embed: tensor.Tensor, layers: Layer[], norm: f32[], out: tensor.Tensor }

function matrix(all: safetensors.Tensors, name: string, rows: i32, cols: i32): Result[tensor.Tensor, Error] {
  let Some(found) = all.find(name) else {
    return Err(MissingTensor(name));
  };
  if (!found.is_matrix(rows, cols)) {
    return Err(WrongShape(name));
  }
  return Ok(found);
}

function vector(all: safetensors.Tensors, name: string, count: i32): Result[f32[], Error] {
  let Some(found) = all.find(name) else {
    return Err(MissingTensor(name));
  };
  if (!found.is_vector(count)) {
    return Err(WrongShape(name));
  }
  return Ok(found.data);
}

// The norms of the queries and of the keys of the block with the names
// from `at`. They are empty for a model with no such norm.
function head_norms(c: Config, all: safetensors.Tensors, at: string): Result[(f32[], f32[]), Error] {
  if (!c.qk_norm) {
    return Ok(([], []));
  }
  return Ok((vector(all, at + "self_attn.q_norm.weight", c.head_dim)?, vector(all, at + "self_attn.k_norm.weight", c.head_dim)?));
}

// The three matrices of the MLP of the block with the names from `at`.
function mlp_of(c: Config, all: safetensors.Tensors, at: string): Result[(tensor.Tensor, tensor.Tensor, tensor.Tensor), Error] {
  return Ok((matrix(all, at + "mlp.gate_proj.weight", c.mlp, c.hidden)?, matrix(all, at + "mlp.up_proj.weight", c.mlp, c.hidden)?, matrix(all, at + "mlp.down_proj.weight", c.hidden, c.mlp)?));
}

function layer(c: Config, all: safetensors.Tensors, from: string, n: i32): Result[Layer, Error] {
  let at = from + "layers." + n.to_string() + ".";
  let wide = c.heads * c.head_dim;
  let narrow = c.kv_heads * c.head_dim;
  let (q_norm, k_norm) = head_norms(c, all, at)?;
  let (gate, up, down) = mlp_of(c, all, at)?;
  return Ok(Layer { q_norm: q_norm, k_norm: k_norm, norm_in: vector(all, at + "input_layernorm.weight", c.hidden)?, q: matrix(all, at + "self_attn.q_proj.weight", wide, c.hidden)?, k: matrix(all, at + "self_attn.k_proj.weight", narrow, c.hidden)?, v: matrix(all, at + "self_attn.v_proj.weight", narrow, c.hidden)?, o: matrix(all, at + "self_attn.o_proj.weight", c.hidden, wide)?, norm_mid: vector(all, at + "post_attention_layernorm.weight", c.hidden)?, gate: gate, up: up, down: down });
}

// The model of the configuration `c` with the tensors `all`.
pub function model(c: Config, all: safetensors.Tensors): Result[Model, Error] {
  return model_at(c, all, "model.", "lm_head.weight");
}

// The model of the configuration `c` with the tensors `all`. The name of
// each tensor of the blocks starts with `from`. `out` is the name of the
// matrix that gives the scores, and only a model without tied embeddings
// reads it.
pub function model_at(c: Config, all: safetensors.Tensors, from: string, out: string): Result[Model, Error] {
  let embed = matrix(all, from + "embed_tokens.weight", c.vocab, c.hidden)?;
  let layers: Layer[] = [];
  for n in 0..c.layers {
    layers = layers.append(layer(c, all, from, n)?);
  }
  let scores = if (c.tied) { embed } else { matrix(all, out, c.vocab, c.hidden)? };
  return Ok(Model { config: c, embed: embed, layers: layers, norm: vector(all, from + "norm.weight", c.hidden)?, out: scores });
}
```

### `rotary positions`

```fern
<<rotary positions>>=
// The place of a picture between the tokens of a prompt, for a model with
// `Config.turns`. The picture has `high` rows of `wide` places from the
// token `first`. The model adds the rows of `more[n]` to the rows of these
// places after the block `n`. With 0 for `high`, there is no picture.
pub struct Picture { first: i32, high: i32, wide: i32, more: f32[][] }

pub function no_picture(): Picture {
  return Picture { first: 0, high: 0, wide: 0, more: [] };
}

// The positions of the token `n`: for the pairs of the token, of the row
// and of the column. A picture uses as many positions as its longer side
// has places.
function (p: Picture) positions(n: i32): (i32, i32, i32) {
  let count = p.high * p.wide;
  if (count == 0 || n < p.first) {
    return (n, n, n);
  }
  if (n < p.first + count) {
    let at = n - p.first;
    return (p.first, p.first + at / p.wide, p.first + at % p.wide);
  }
  let after = n - count + p.high.max(p.wide);
  return (after, after, after);
}

// The angles of the tokens from `first` to before `first + rows`, as
// `tensor.turned` reads them: for each token, the cosine of the angle of
// each pair of a head, and then the sine of each angle. A head of
// `head_dim` values has `head_dim / 2` pairs.
function angles(c: Config, p: Picture, first: i32, rows: i32): f32[] {
  let half = c.head_dim / 2;
  let rates = __alloc_f64(half);
  for j in 0..half {
    rates = rates.with(j, (-((2 * j) as f64) / (c.head_dim as f64) * c.rope_base.log()).exp());
  }
  let out = __alloc_f32(rows * c.head_dim);
  for i in 0..rows {
    let (token, row, col) = p.positions(first + i);
    for j in 0..half {
      let place = if (j >= 3 * c.turns || j % 3 == 0) { token } else if (j % 3 == 1) { row } else { col };
      let angle = place as f64 * rates[j];
      out = out.with(i * c.head_dim + j, angle.cos() as f32).with(i * c.head_dim + half + j, angle.sin() as f32);
    }
  }
  return out;
}
```

### `blocks`

```fern
<<blocks>>=
// The `rows` rows `x` of `heads` heads, after the norm `gain` of each
// head. An empty `gain` is no norm.
function (c: Config) head_norm(own x: f32[], gain: [f32]): Result[f32[], Error] {
  if (gain.len() == 0) {
    return Ok(x);
  }
  return checked(tensor.rms_norm(x, c.head_dim, gain, c.eps));
}

// The queries and the keys of the rows `a` for the block `l`, with the
// angles `turns` of the rows.
function (m: Model) asks(l: Layer, a: [f32], rows: i32, turns: [f32]): Result[(f32[], f32[]), Error] {
  let c = m.config;
  let none: f32[] = [];
  let q = c.head_norm(checked(tensor.linear(a, rows, l.q, none))?, l.q_norm)?;
  let k = c.head_norm(checked(tensor.linear(a, rows, l.k, none))?, l.k_norm)?;
  return Ok((tensor.turned(q, rows, c.heads, c.head_dim, turns), tensor.turned(k, rows, c.kv_heads, c.head_dim, turns)));
}

// What the attention of the block `l` adds to the rows `x`.
function (m: Model) attention(l: Layer, x: [f32], rows: i32, turns: [f32]): Result[f32[], Error] {
  let c = m.config;
  let none: f32[] = [];
  let a = checked(tensor.rms_norm(x, c.hidden, l.norm_in, c.eps))?;
  let (q, k) = m.asks(l, a, rows, turns)?;
  let v = checked(tensor.linear(a, rows, l.v, none))?;
  let keys = tensor.by_head(__alloc_f32(k.len()), 0, rows, 0, k, rows, c.kv_heads, c.head_dim);
  let values = tensor.by_head(__alloc_f32(v.len()), 0, rows, 0, v, rows, c.kv_heads, c.head_dim);
  let mixed = checked(tensor.attend(q, c.heads, c.head_dim, keys, values, rows, 1, 1))?;
  return checked(tensor.linear(mixed, rows, l.o, none));
}

// What the MLP of the block `l` adds to the rows `x`.
function (m: Model) mlp(l: Layer, x: [f32], rows: i32): Result[f32[], Error] {
  let c = m.config;
  let none: f32[] = [];
  let b = checked(tensor.rms_norm(x, c.hidden, l.norm_mid, c.eps))?;
  let gate = checked(tensor.linear(b, rows, l.gate, none))?;
  let up = checked(tensor.linear(b, rows, l.up, none))?;
  let gated = tensor.silus(gate);
  for i in 0..gated.len() {
    gated = gated.with(i, gated[i] * up[i]);
  }
  return checked(tensor.linear(gated, rows, l.down, none));
}

// One block: `rows` rows of `hidden` values in `x`, and the same rows
// after the attention and the MLP.
function (m: Model) block(l: Layer, own x: f32[], rows: i32, turns: [f32]): Result[f32[], Error] {
  let mixed = m.attention(l, x, rows, turns)?;
  x = checked(tensor.add(x, mixed))?;
  let more = m.mlp(l, x, rows)?;
  return checked(tensor.add(x, more));
}
```

### `forward`

```fern
<<forward>>=
// What `forward` gives for `rows` tokens. `hidden[0]` has the embeddings,
// and `hidden[n]` has the rows after the block `n - 1`: `rows` rows of
// `hidden` values each. `logits` has `rows` rows of one score for each
// token of the vocabulary.
pub struct Trace { rows: i32, hidden: f32[][], logits: f32[] }

// The rows of the embedding matrix for `tokens`: `hidden` values for each
// token.
pub function (m: Model) embedded(tokens: [i32]): Result[f32[], Error] {
  let c = m.config;
  if (tokens.len() > c.context) {
    return Err(ContextFull);
  }
  let x: f32[] = [];
  for token in tokens {
    if (token < 0 || token >= c.vocab) {
      return Err(BadToken(token));
    }
    for i in 0..c.hidden {
      x = x.append(m.embed.at(token * c.hidden + i));
    }
  }
  return Ok(x);
}

// The score of each token of the vocabulary, for each of the `rows` rows
// `x` after the last block.
pub function (m: Model) scores(x: [f32], rows: i32): Result[f32[], Error] {
  let c = m.config;
  let none: f32[] = [];
  let last = checked(tensor.rms_norm(x, c.hidden, m.norm, c.eps))?;
  return checked(tensor.linear(last, rows, m.out, none));
}

// The scores at each position of `tokens`, and the rows after each block.
pub function (m: Model) forward(tokens: [i32]): Result[Trace, Error] {
  let c = m.config;
  let rows = tokens.len();
  let x = m.embedded(tokens)?;
  let hidden: f32[][] = [x];
  let turns = angles(c, no_picture(), 0, rows);
  for l in m.layers {
    x = m.block(l, x, rows, turns)?;
    hidden = hidden.append(x);
  }
  return Ok(Trace { rows: rows, hidden: hidden, logits: m.scores(x, rows)? });
}
```

### `cache`

```fern
<<cache>>=
// The keys and the values of the tokens that a model read, for each
// block. `limit` is the largest number of tokens, and `used` is the number
// of tokens that the cache has. The key of the token `n` for the head `h`
// of the block `b` starts at `((b * kv_heads + h) * limit + n) * head_dim`.
// The keys of one head are together, so the attention of a head reads
// memory in sequence. `shows` is the picture that the tokens have.
pub struct Cache { limit: i32, used: i32, keys: f32[], values: f32[], shows: Picture }

// A cache with no tokens, for `limit` tokens at most. It allocates all its
// memory here: `bytes()` bytes.
pub function (m: Model) cache(limit: i32): Result[Cache, Error] {
  let c = m.config;
  let count = c.layers as i64 * (limit as i64) * ((c.kv_heads * c.head_dim) as i64);
  if (limit < 1 || limit > c.context || count > 2147483647i64) {
    return Err(BadLimit(limit));
  }
  return Ok(Cache { limit: limit, used: 0, keys: __alloc_f32(count as i32), values: __alloc_f32(count as i32), shows: no_picture() });
}

// The number of tokens that the cache has.
pub function (c: Cache) len(): i32 {
  return c.used;
}

// The number of tokens that the cache can take before it is full.
pub function (c: Cache) room(): i32 {
  return c.limit - c.used;
}

// The bytes of the cache. For a model with `layers` blocks, the number is
// `8 * limit * layers * kv_heads * head_dim`.
pub function (c: Cache) bytes(): i64 {
  return 4i64 * (c.keys.len() as i64 + c.values.len() as i64);
}

// The cache with no tokens and with the same memory.
pub function (c: Cache) reset(): Cache {
  return Cache { limit: c.limit, used: 0, keys: c.keys, values: c.values, shows: no_picture() };
}

// The cache `c` for a prompt with the picture `p`. Give the picture to the
// cache before the model reads the first row of it.
pub function showing(own c: Cache, p: Picture): Cache {
  return Cache { limit: c.limit, used: c.used, keys: c.keys, values: c.values, shows: p };
}

// A cache for `limit` tokens at most that has the first `keep` tokens of
// `c`. With the limit of `c`, the result has the memory of `c`. The model
// then reads the tokens after them, and the values are the values of a
// new cache that read all the tokens.
pub function (m: Model) kept(own c: Cache, limit: i32, keep: i32): Result[Cache, Error] {
  let had = keep.min(c.used).max(0);
  if (limit == c.limit) {
    return Ok(Cache { limit: c.limit, used: had, keys: c.keys, values: c.values, shows: c.shows });
  }
  if (had > limit) {
    return Err(BadLimit(limit));
  }
  let to = m.cache(limit)?;
  let dim = m.config.head_dim;
  let keys = to.keys;
  let values = to.values;
  for head in 0..m.config.layers * m.config.kv_heads {
    let from = head * c.limit * dim;
    let at = head * limit * dim;
    for i in 0..had * dim {
      keys = keys.with(at + i, c.keys[from + i]);
      values = values.with(at + i, c.values[from + i]);
    }
  }
  return Ok(Cache { limit: limit, used: had, keys: keys, values: values, shows: c.shows });
}

// One block for the `rows` rows `x` of the next tokens: the rows after the
// block, and the cache with the key and the value of each token for the
// block `n`. `turns` has the angles of the rows.
function (m: Model) block_step(l: Layer, n: i32, own x: f32[], rows: i32, turns: [f32], own c: Cache): Result[(f32[], Cache), Error] {
  let cfg = m.config;
  let none: f32[] = [];
  let a = checked(tensor.rms_norm(x, cfg.hidden, l.norm_in, cfg.eps))?;
  let (q, k) = m.asks(l, a, rows, turns)?;
  let v = checked(tensor.linear(a, rows, l.v, none))?;
  let width = cfg.kv_heads * cfg.head_dim;
  let base = n * c.limit * width;
  let limit = c.limit;
  let used = c.used;
  let keys = c.keys;
  let values = c.values;
  let shows = c.shows;
  keys = tensor.by_head(keys, base, limit, used, k, rows, cfg.kv_heads, cfg.head_dim);
  values = tensor.by_head(values, base, limit, used, v, rows, cfg.kv_heads, cfg.head_dim);
  let mixed = checked(tensor.attend(q, cfg.heads, cfg.head_dim, keys[base:base + limit * width], values[base:base + limit * width], limit, used + 1, 1))?;
  x = checked(tensor.add(x, checked(tensor.linear(mixed, rows, l.o, none))?))?;
  let more = m.mlp(l, x, rows)?;
  return Ok((checked(tensor.add(x, more))?, Cache { limit: limit, used: used, keys: keys, values: values, shows: shows }));
}

// The rows `x` of the tokens from `first` after the block `n`, with the
// rows that the picture adds there.
function (p: Picture) added(n: i32, own x: f32[], first: i32, hidden: i32): f32[] {
  if (n >= p.more.len()) {
    return x;
  }
  let low = (p.first - first).max(0);
  let high = (p.first + p.high * p.wide - first).min(x.len() / hidden);
  let from = (first - p.first) * hidden;
  for i in low * hidden..high * hidden {
    x = x.with(i, x[i] + p.more[n][from + i]);
  }
  return x;
}

// Gives the tokens `tokens` to the model together, and computes no scores.
// The result has the cache with the tokens, and the row after the last
// block for the last token. `scores` with one row gives the scores from
// it. Many tokens together are faster than the same tokens one at a time,
// and the values are the same. A caller that must stop in the middle of a
// prompt gives the prompt in parts.
pub function (m: Model) advance(own c: Cache, tokens: [i32]): Result[(Cache, f32[]), Error] {
  if (tokens.len() > c.room()) {
    return Err(ContextFull);
  }
  return m.advance_rows(c, m.embedded(tokens)?);
}

// `advance` for rows that are not from tokens: `x` has `hidden` values
// for each place, as `embedded` gives them. A model that reads a picture
// gives the rows of the picture in the place of the rows of some tokens.
pub function (m: Model) advance_rows(own c: Cache, own x: f32[]): Result[(Cache, f32[]), Error] {
  let rows = x.len() / m.config.hidden;
  if (rows == 0) {
    return Err(NoTokens);
  }
  if (rows * m.config.hidden != x.len()) {
    return Err(Kernel(tensor.BadShape("advance_rows: the values are not whole rows of the model")));
  }
  if (rows > c.room()) {
    return Err(ContextFull);
  }
  let hidden = m.config.hidden;
  let used = c.used;
  let shows = c.shows;
  for p in shows.more {
    if (p.len() != shows.high * shows.wide * hidden) {
      return Err(Kernel(tensor.BadShape("advance_rows: the added values are not the rows of the picture")));
    }
  }
  let turns = angles(m.config, shows, used, rows);
  for n in 0..m.layers.len() {
    let (after, next) = m.block_step(m.layers[n], n, x, rows, turns, c)?;
    x = shows.added(n, after, used, hidden);
    c = next;
  }
  let last = __alloc_f32(hidden);
  for i in 0..hidden {
    last = last.with(i, x[(rows - 1) * hidden + i]);
  }
  return Ok((Cache { limit: c.limit, used: used + rows, keys: c.keys, values: c.values, shows: shows }, last));
}

// Gives the token `token` to the model. The result has the cache with the
// token, and the score of each token that can come next. A full cache
// gives `ContextFull`. After an error, the cache is not available.
pub function (m: Model) step(own c: Cache, token: i32): Result[(Cache, f32[]), Error] {
  let (next, x) = m.advance(c, [token])?;
  return Ok((next, m.scores(x, 1)?));
}

// Gives the tokens `tokens` to the model. The result has the cache with
// the tokens, and the score of each token that can come after the last
// one.
pub function (m: Model) prefill(own c: Cache, tokens: [i32]): Result[(Cache, f32[]), Error] {
  let (next, x) = m.advance(c, tokens)?;
  return Ok((next, m.scores(x, 1)?));
}
```
