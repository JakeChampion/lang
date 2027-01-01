# Pictures for a language model

This module reads a picture for a language model: it gives rows that the model reads in the place of the embeddings of tokens.

## Model

The model is the vision part of an Idefics3 checkpoint, which SmolVLM has. A `Config` has its sizes, from the `config.json` file of the checkpoint. `model` takes the tensors of the checkpoint and checks each shape against the configuration.

`rows` has three steps. First, the picture is cut into squares of `patch` pixels, and a matrix gives `hidden` values for each square. The position of the square adds a learned row.

Second, a stack of encoder blocks runs. Each block has a layer norm and attention from each square to all the squares. Then it has a second layer norm and an MLP with the tanh form of GELU. `Shape.stack` gives such a stack to other modules too, with the exact form of GELU or with attention only to the rows before each row. `std/ai/clip` has one stack for pictures and one for words.

Third, the connector joins each group of `shrink` by `shrink` squares into one row. A matrix then gives the row the width of the language model.

`square` reads a PNG or JPEG file. It gives the square that `rows` reads, and it puts a photograph upright by the EXIF orientation of its file.

`prompt` gives the text of a question about a picture, with one mark for each row. `asked` gives the text of a conversation about a picture, with `PLACE` where the picture goes, and `shown` puts the marks there. `mixed` gives the embeddings of the tokens of that text, with the rows of the picture in the place of the marks. `decoder.Model.advance_rows` reads the result.

## Contracts

`config` refuses a configuration that the module does not run, and the error names the field. The model type must be `idefics3`, the activation of the encoder must be `gelu_pytorch_tanh`, and the picture must have 3 channels.

`model` returns an error for a missing tensor and for a wrong shape, before any step runs.

`rows` reads a square picture of `image` by `image` pixels: three bytes for each pixel, red, green and blue, from the top row. Each other number of bytes gives `BadPicture`. `sized` gives such a square from a picture of each size, with a Lanczos filter in each direction. The module does not cut a large picture into parts, so a picture is always `tokens()` rows.

`square` and `preview` return `NotRead` with the message of the decoder for a file that is not a PNG or JPEG picture. They return it also for a picture with more than `MOST_PIXELS` pixels.

`asked` puts the picture in the first question. It takes each `PLACE` out of the text of the person and of the model, so the result has one `PLACE`.

`mixed` returns `BadMarks` when the number of marks in the tokens is not the number of rows of the picture.

With the weights of SmolVLM-256M-Instruct, the tokens of an answer agree with the `transformers` library for the picture of `scripts/ai-checkpoints`.

## Executable example

```fern test name=std-ai-picture-example
import "std/ai/picture";

function main(): i32 {
  let text = "{\"model_type\":\"idefics3\",\"image_token_id\":9,\"scale_factor\":2,\"text_config\":{\"hidden_size\":12},\"vision_config\":{\"hidden_size\":8,\"num_hidden_layers\":1,\"num_attention_heads\":2,\"intermediate_size\":16,\"image_size\":16,\"patch_size\":4,\"num_channels\":3,\"layer_norm_eps\":1e-06,\"hidden_act\":\"gelu_pytorch_tanh\"}}";
  let Ok(c) = picture.config(text) else { return 1; };
  if (c.tokens() != 4 || c.mark != 9 || c.out != 12) { return 2; }
  if (picture.prompt("What is this?", 2) != "<|im_start|>User:<fake_token_around_image><global-img><image><image><fake_token_around_image>What is this?<end_of_utterance>\nAssistant:") { return 3; }
  match (picture.config("{\"model_type\":\"clip\"}")) {
    Ok(_) => { return 4; },
    Err(e) => {
      if (e.message() != "picture: the configuration has the model_type clip, which is not supported") { return 5; }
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

<<size>>

<<files>>

<<squares>>

<<blocks>>

<<connector>>

<<prompt>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads a picture for a language model: it gives rows that
// the model reads in the place of the embeddings of tokens.
```

### `dependencies`

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "std/ai/decoder";
import "std/ai/safetensors";
import "std/ai/tensor";
import "std/f64";
import "std/jpeg";
import "std/json";
import "std/number_parse";
import "std/png";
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
  // The picture does not have the number of bytes of the configuration.
  BadPicture,
  // The file is not a picture that the module reads. The string is the
  // message of the decoder.
  NotRead(string),
  // The tokens do not have one mark for each row of the picture.
  BadMarks,
  // The language model refused the tokens.
  Words(decoder.Error),
  // A kernel refused a shape.
  Kernel(tensor.Error),
}

// One arm for each case.
// fern-lint: allow cyclomatic-complexity
pub function (e: Error) message(): string {
  match e {
    NotJson => {
      return "picture: the configuration is not a JSON object";
    },
    BadField(name) => {
      return "picture: the configuration has no correct " + name;
    },
    Unsupported(name, value) => {
      return "picture: the configuration has the " + name + " " + value + ", which is not supported";
    },
    MissingTensor(name) => {
      return "picture: the weights have no tensor " + name;
    },
    WrongShape(name) => {
      return "picture: the tensor " + name + " does not have the shape of the configuration";
    },
    BadPicture => {
      return "picture: the picture does not have the size of the configuration";
    },
    NotRead(why) => {
      return "picture: the file is not a picture that the module reads: " + why;
    },
    BadMarks => {
      return "picture: the tokens do not have one mark for each row of the picture";
    },
    Words(inner) => {
      return "picture: " + inner.message();
    },
    Kernel(inner) => {
      return "picture: " + inner.message();
    }
  }
}

pub function (e: Error) to_string(): string {
  e.message()
}

impl error.Error for Error {}

impl cmp.Display for Error {}

// `r` with the error of a kernel as an error of this module.
pub function checked[T](r: Result[T, tensor.Error]): Result[T, Error] {
  match r {
    Ok(v) => {
      return Ok(v);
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
// The sizes of a vision encoder and of its connector. `hidden` is the
// width of a row of the encoder, `layers` is the number of blocks, and
// `mlp` is the width of the MLP. A picture has `image` pixels on each
// side, and a square has `patch` pixels on each side. `eps` is the value
// that each layer norm adds. The connector joins `shrink` by `shrink`
// squares into one row of `out` values. `mark` is the token that a row of
// a picture replaces.
pub struct Config { hidden: i32, layers: i32, heads: i32, mlp: i32, image: i32, patch: i32, eps: f32, shrink: i32, out: i32, mark: i32 }

// The number of squares on one side of a picture.
pub function (c: Config) side(): i32 {
  c.image / c.patch
}

// The number of rows that a picture gives to the language model.
pub function (c: Config) tokens(): i32 {
  let side = c.side() / c.shrink;
  side * side
}

// The field `name` of `o` as a whole number of 1 or more.
pub function whole(o: json.JsonObject, name: string): Result[i32, Error] {
  let Some(json.JNumber(text)) = o.get(name) else {
    return Err(BadField(name));
  };
  let Ok(n) = text.parse[i32]() else {
    return Err(BadField(name));
  };
  if n <= 0 {
    return Err(BadField(name));
  }
  Ok(n)
}

// The field `name` must be the string `want`.
pub function text_is(o: json.JsonObject, name: string, want: string): Result[(), Error] {
  match o.get(name) {
    Some(json.JString(got)) => {
      if got == want {
        return Ok(());
      }
      return Err(Unsupported(name, got));
    },
    _ => {
      return Err(BadField(name));
    }
  }
}

// The object in the field `name` of `o`.
pub function part(o: json.JsonObject, name: string): Result[json.JsonObject, Error] {
  let Some(json.JObject(inner)) = o.get(name) else {
    return Err(BadField(name));
  };
  Ok(inner)
}

// The value that each layer norm adds.
pub function eps_of(o: json.JsonObject): Result[f32, Error] {
  let Some(json.JNumber(text)) = o.get("layer_norm_eps") else {
    return Err(BadField("layer_norm_eps"));
  };
  let Ok(x) = text.parse[f64]() else {
    return Err(BadField("layer_norm_eps"));
  };
  if !(x > 0.0) {
    return Err(BadField("layer_norm_eps"));
  }
  Ok(x as f32)
}

// The sizes must agree: the heads divide the width, the squares cover the
// picture, and the groups of the connector cover the squares.
function checked_sizes(c: Config): Result[Config, Error] {
  if c.hidden % c.heads != 0 {
    return Err(BadField("num_attention_heads"));
  }
  if c.image % c.patch != 0 {
    return Err(BadField("image_size or patch_size"));
  }
  if c.side() % c.shrink != 0 {
    return Err(BadField("scale_factor"));
  }
  Ok(c)
}

// The configuration of the `config.json` file `text` of a checkpoint
// that reads pictures.
pub function config(text: string): Result[Config, Error] {
  let Ok(json.JObject(o)) = json.parse(text) else {
    return Err(NotJson);
  };
  text_is(o, "model_type", "idefics3")?;
  let v = part(o, "vision_config")?;
  text_is(v, "hidden_act", "gelu_pytorch_tanh")?;
  if whole(v, "num_channels")? != 3 {
    return Err(Unsupported("num_channels", "that is not 3"));
  }
  checked_sizes(Config { hidden: whole(v, "hidden_size")?, layers: whole(v, "num_hidden_layers")?, heads: whole(v, "num_attention_heads")?, mlp: whole(v, "intermediate_size")?, image: whole(v, "image_size")?, patch: whole(v, "patch_size")?, eps: eps_of(v)?, shrink: whole(o, "scale_factor")?, out: whole(part(o, "text_config")?, "hidden_size")?, mark: whole(o, "image_token_id")? })
}

// The configuration of the language model of the `config.json` file
// `text`, which `decoder.model_at` reads.
pub function words_config(text: string): Result[decoder.Config, Error] {
  let Ok(json.JObject(o)) = json.parse(text) else {
    return Err(NotJson);
  };
  match decoder.config_of(part(o, "text_config")?) {
    Ok(c) => {
      return Ok(c);
    },
    Err(e) => {
      return Err(Words(e));
    }
  }
}
```

### `weights`

```fern
<<weights>>=
// A matrix with one row for each output value, and the value that it adds
// to each output.
pub struct Dense { w: tensor.Tensor, bias: f32[] }

// The sizes of a stack of encoder blocks. `exact` selects the GELU of the
// normal distribution function, and the tanh form is the other one.
pub struct Shape { hidden: i32, layers: i32, heads: i32, mlp: i32, eps: f32, exact: bool }

// The weights of one encoder block.
pub struct Layer { norm_in: Dense, q: Dense, k: Dense, v: Dense, o: Dense, norm_mid: Dense, up: Dense, down: Dense }

// The blocks of an encoder with their weights.
pub struct Stack { shape: Shape, layers: Layer[] }

// A vision encoder with its weights. `patch` gives the values of a
// square, and `places` has one row for each square. `join` is the matrix
// of the connector.
pub struct Model { config: Config, patch: Dense, places: f32[], stack: Stack, norm: Dense, join: tensor.Tensor }

// The tensor `name` of `all`, which must have `rows` rows of `cols` values.
pub function matrix(all: safetensors.Tensors, name: string, rows: i32, cols: i32): Result[tensor.Tensor, Error] {
  let Some(found) = all.find(name) else {
    return Err(MissingTensor(name));
  };
  if !found.is_matrix(rows, cols) {
    return Err(WrongShape(name));
  }
  Ok(found)
}

// The `count` values of the tensor `name` of `all`.
pub function vector(all: safetensors.Tensors, name: string, count: i32): Result[f32[], Error] {
  let Some(found) = all.find(name) else {
    return Err(MissingTensor(name));
  };
  if !found.is_vector(count) {
    return Err(WrongShape(name));
  }
  Ok(found.data)
}

// The matrix `at + "weight"` with the vector `at + "bias"`.
pub function dense(all: safetensors.Tensors, at: string, rows: i32, cols: i32): Result[Dense, Error] {
  Ok(Dense { w: matrix(all, at + "weight", rows, cols)?, bias: vector(all, at + "bias", rows)? })
}

// The gain and the bias of the layer norm with the names from `at`. The
// gain is a matrix of one row.
pub function norm(all: safetensors.Tensors, at: string, count: i32): Result[Dense, Error] {
  let gain = vector(all, at + "weight", count)?;
  Ok(Dense { w: tensor.of([1, count], gain), bias: vector(all, at + "bias", count)? })
}

// One block, with the names of its tensors from `at`.
function (c: Shape) layer(all: safetensors.Tensors, at: string): Result[Layer, Error] {
  let h = c.hidden;
  Ok(Layer { norm_in: norm(all, at + "layer_norm1.", h)?, q: dense(all, at + "self_attn.q_proj.", h, h)?, k: dense(all, at + "self_attn.k_proj.", h, h)?, v: dense(all, at + "self_attn.v_proj.", h, h)?, o: dense(all, at + "self_attn.out_proj.", h, h)?, norm_mid: norm(all, at + "layer_norm2.", h)?, up: dense(all, at + "mlp.fc1.", c.mlp, h)?, down: dense(all, at + "mlp.fc2.", h, c.mlp)? })
}

// The blocks with the names `at + "0."`, `at + "1."` and so on.
pub function (c: Shape) stack(all: safetensors.Tensors, at: string): Result[Stack, Error] {
  let layers: Layer[] = [];
  for n in 0..c.layers {
    layers = layers.append(c.layer(all, at + n.to_string() + ".")?);
  }
  Ok(Stack { shape: c, layers: layers })
}

function (d: Dense) in_blocks(): Dense {
  Dense { w: d.w.in_blocks(), bias: d.bias }
}

// The stack with its matrices in blocks, as `tensor.Tensor.in_blocks`
// makes them.
pub function (s: Stack) in_blocks(): Stack {
  let layers = s.layers.map((l: Layer): Layer => Layer { ...l, q: l.q.in_blocks(), k: l.k.in_blocks(), v: l.v.in_blocks(), o: l.o.in_blocks(), up: l.up.in_blocks(), down: l.down.in_blocks() });
  Stack { shape: s.shape, layers: layers }
}

// The matrix `name` that gives `hidden` values for a square of `patch`
// pixels on each side. The file has 4 sizes for it: the outputs, the 3
// channels, and the two sides of a square.
pub function patch_matrix(all: safetensors.Tensors, name: string, hidden: i32, patch: i32): Result[tensor.Tensor, Error] {
  let Some(found) = all.find(name) else {
    return Err(MissingTensor(name));
  };
  let s = found.shape;
  if s.len() != 4 || s[0] != hidden || s[1] != 3 || s[2] != patch || s[3] != patch || found.data.len() != found.count() {
    return Err(WrongShape(name));
  }
  Ok(tensor.of([hidden, 3 * patch * patch], found.data))
}

// The values of the matrix `name` of `rows` rows of `cols` values.
pub function values(all: safetensors.Tensors, name: string, rows: i32, cols: i32): Result[f32[], Error] {
  let count = rows * cols;
  let found = matrix(all, name, rows, cols)?;
  let out = __alloc_f32(count);
  for i in 0..count {
    out = out.with(i, found.at(i));
  }
  Ok(out)
}

// The encoder of the configuration `c` with the tensors `all` of an
// Idefics3 checkpoint.
pub function model(c: Config, all: safetensors.Tensors): Result[Model, Error] {
  let at = "model.vision_model.embeddings.patch_embedding.";
  let patch = Dense { w: patch_matrix(all, at + "weight", c.hidden, c.patch)?, bias: vector(all, at + "bias", c.hidden)? };
  let places = values(all, "model.vision_model.embeddings.position_embedding.weight", c.side() * c.side(), c.hidden)?;
  let shape = Shape { hidden: c.hidden, layers: c.layers, heads: c.heads, mlp: c.mlp, eps: c.eps, exact: false };
  let stack = shape.stack(all, "model.vision_model.encoder.layers.")?;
  let group = c.hidden * c.shrink * c.shrink;
  Ok(Model { config: c, patch: patch, places: places, stack: stack, norm: norm(all, "model.vision_model.post_layernorm.", c.hidden)?, join: matrix(all, "model.connector.modality_projection.proj.weight", c.out, group)? })
}
```

### `size`

```fern
<<size>>=
// The weights that make `to` pixels from `from` pixels in one direction.
// The pixel `i` of the result is the sum of `width` pixels from the pixel
// `first[i]`, each times its weight from `weights[i * width]`.
struct Taps { first: i32[], width: i32, weights: f32[] }

// The filter that makes a pixel from the pixels near it. `Lanczos` has 3
// lobes. `Cubic` is the cubic convolution with -0.5 for its free number.
pub enum Filter { Lanczos, Cubic }

function (f: Filter) reach(): f64 {
  match f {
    Lanczos => 3.0,
    Cubic => 2.0,
  }
}

// The weight of a pixel at the distance `x`.
function (f: Filter) weight(x: f64): f64 {
  match f {
    Lanczos => lanczos(x),
    Cubic => cubic(x.abs()),
  }
}

function cubic(d: f64): f64 {
  if d < 1.0 {
    return (1.5 * d - 2.5) * d * d + 1.0;
  }
  if d < 2.0 {
    return ((-0.5 * d + 2.5) * d - 4.0) * d + 2.0;
  }
  0.0
}

// The Lanczos filter with 3 lobes at the distance `x`.
function lanczos(x: f64): f64 {
  let d = x.abs();
  if d < 0.0000001 {
    return 1.0;
  }
  if d >= 3.0 {
    return 0.0;
  }
  let a = d * 3.141592653589793;
  3.0 * a.sin() * (a / 3.0).sin() / (a * a)
}

// A smaller result reads more pixels for each of its pixels, so that it
// has the mean of all the pixels that it covers.
function taps(from: i32, to: i32, f: Filter): Taps {
  let scale = from as f64 / (to as f64);
  let wide = scale.max(1.0);
  let support = f.reach() * wide;
  let width = (2.0 * support) as i32 + 2;
  let first = __alloc_i32(to);
  let weights = __alloc_f32(to * width);
  for i in 0..to {
    let center = (i as f64 + 0.5) * scale;
    let low = ((center - support + 0.5) as i32).max(0);
    let high = ((center + support + 0.5) as i32).min(from);
    let sum = 0.0;
    for x in low..high {
      sum += f.weight((x as f64 - center + 0.5) / wide);
    }
    first = first.with(i, low);
    for x in low..high {
      weights = weights.with(i * width + x - low, (f.weight((x as f64 - center + 0.5) / wide) / sum) as f32);
    }
  }
  Taps { first: first, width: width, weights: weights }
}

function byte_of(x: f32): u8 {
  if x <= 0.0f32 {
    return 0u8;
  }
  if x >= 255.0f32 {
    return 255u8;
  }
  ((x + 0.5f32) as i32) as u8
}

// The picture `rgb` of `width` by `height` pixels with `to` pixels in
// each row.
function across(rgb: [u8], width: i32, height: i32, to: i32, f: Filter): u8[] {
  let t = taps(width, to, f);
  let out = __alloc_u8(height * to * 3);
  for y in 0..height {
    for i in 0..to {
      let from = (y * width + t.first[i]) * 3;
      let count = t.width.min(width - t.first[i]);
      for channel in 0..3 {
        let sum = 0.0f32;
        for n in 0..count {
          sum += (rgb[from + n * 3 + channel] as i32) as f32 * t.weights[i * t.width + n];
        }
        out = out.with((y * to + i) * 3 + channel, byte_of(sum));
      }
    }
  }
  out
}

// The picture `rgb` of `width` by `height` pixels with `to` rows.
function down(rgb: [u8], width: i32, height: i32, to: i32, f: Filter): u8[] {
  let t = taps(height, to, f);
  let out = __alloc_u8(to * width * 3);
  let sums = __alloc_f32(width * 3);
  for i in 0..to {
    for x in 0..width * 3 {
      sums = sums.with(x, 0.0f32);
    }
    let count = t.width.min(height - t.first[i]);
    for n in 0..count {
      let weight = t.weights[i * t.width + n];
      let from = (t.first[i] + n) * width * 3;
      for x in 0..width * 3 {
        sums = sums.with(x, sums[x] + (rgb[from + x] as i32) as f32 * weight);
      }
    }
    for x in 0..width * 3 {
      out = out.with(i * width * 3 + x, byte_of(sums[x]));
    }
  }
  out
}

// The picture `rgb` of `width` by `height` pixels with `wide` by `high`
// pixels, through the filter `f`. `rgb` has three bytes for each pixel.
pub function resized(width: i32, height: i32, rgb: [u8], wide: i32, high: i32, f: Filter): Result[u8[], Error] {
  if width <= 0 || height <= 0 || wide <= 0 || high <= 0 || rgb.len() / 3 / width != height || rgb.len() != width * height * 3 {
    return Err(BadPicture);
  }
  let narrow = if width == wide { across_none(rgb) } else { across(rgb, width, height, wide, f) };
  if height == high {
    return Ok(narrow);
  }
  Ok(down(narrow, wide, height, high, f))
}

// The picture `rgb` of `width` by `height` pixels as a square of `side`
// pixels on each side, which `rows` reads. The shape of the picture is not
// kept: the encoder reads a square.
pub function sized(width: i32, height: i32, rgb: [u8], side: i32): Result[u8[], Error] {
  resized(width, height, rgb, side, side, Lanczos)
}

function across_none(rgb: [u8]): u8[] {
  let out: u8[] = [];
  out.concat(rgb)
}
```

### `files`

A camera can hold its sensor on its side, and it then writes the EXIF orientation of the picture to the file. `resized` works on each direction alone. Thus a turn after it gives the same picture as a turn before it, and the small picture is faster to turn.

```fern
<<files>>=
// The most pixels of a file that `square` decodes.
pub const MOST_PIXELS: i32 = 67108864;

// `rgba` with no alpha: three bytes for each of the `count` pixels.
function opaque(rgba: [u8], count: i32): u8[] {
  let out = __alloc_u8(count * 3);
  for i in 0..count {
    out = out.with(i * 3, rgba[i * 4]).with(i * 3 + 1, rgba[i * 4 + 1]).with(i * 3 + 2, rgba[i * 4 + 2]);
  }
  out
}

// The column and the row of the pixel that goes to the column `x` and the
// row `y`, when a picture with the EXIF orientation `o` becomes upright.
// `right` is the largest column of the picture, and `low` is its largest
// row.
function origin(o: i32, x: i32, y: i32, right: i32, low: i32): (i32, i32) {
  match o {
    2 => (right - x, y),
    3 => (right - x, low - y),
    4 => (x, low - y),
    5 => (y, x),
    6 => (y, low - x),
    7 => (right - y, low - x),
    8 => (right - y, x),
    _ => (x, y),
  }
}

// The picture `rgb` of `width` by `height` pixels, upright: `o` is the
// EXIF orientation of its file, a number from 1 to 8. From 5, the result
// has `height` by `width` pixels. A different number gives the same
// pixels.
pub function upright(rgb: [u8], width: i32, height: i32, o: i32): Result[u8[], Error] {
  if width <= 0 || height <= 0 || rgb.len() / 3 / width != height || rgb.len() != width * height * 3 {
    return Err(BadPicture);
  }
  let out = __alloc_u8(rgb.len());
  let turns = o >= 5 && o <= 8;
  let wide = if turns { height } else { width };
  let high = if turns { width } else { height };
  for y in 0..high {
    for x in 0..wide {
      let (col, row) = origin(o, x, y, width - 1, height - 1);
      let from = (row * width + col) * 3;
      let to = (y * wide + x) * 3;
      out = out.with(to, rgb[from]).with(to + 1, rgb[from + 1]).with(to + 2, rgb[from + 2]);
    }
  }
  Ok(out)
}

// The pixels of a file, 3 bytes for each, and its EXIF orientation.
struct Pixels { width: i32, height: i32, rgb: u8[], orientation: i32 }

function pixels_of(data: [u8]): Result[Pixels, Error] {
  if data.len() > 0 && data[0] == 137u8 {
    match png.decode_rgba8(data, MOST_PIXELS) {
      Ok(image) => {
        return Ok(Pixels { width: image.width, height: image.height, rgb: opaque(image.rgba, image.width * image.height), orientation: 1 });
      },
      Err(e) => {
        return Err(NotRead(e.message()));
      }
    }
  }
  match jpeg.decode_image_limit(data, MOST_PIXELS as i64) {
    Ok(image) => {
      return Ok(Pixels { width: image.width, height: image.height, rgb: opaque(image.pixels, image.width * image.height), orientation: jpeg.orientation(data) });
    },
    Err(e) => {
      return Err(NotRead(e.message()));
    }
  }
}

// An upright picture of `width` by `height` pixels, three bytes for each
// pixel.
pub struct Shaped { width: i32, height: i32, rgb: u8[] }

// The picture of the PNG or JPEG file `data`, upright, through the filter
// `f`. `size` takes the width and the height of the upright picture of the
// file, and gives the width and the height of the result.
pub function shaped(data: [u8], size: (i32, i32) => (i32, i32), f: Filter): Result[Shaped, Error] {
  let p = pixels_of(data)?;
  let turns = p.orientation >= 5 && p.orientation <= 8;
  let (wide, high) = if turns { size(p.height, p.width) } else { size(p.width, p.height) };
  let (w, h) = if turns { (high, wide) } else { (wide, high) };
  Ok(Shaped { width: wide, height: high, rgb: upright(resized(p.width, p.height, p.rgb, w, h, f)?, w, h, p.orientation)? })
}

// The picture of the PNG or JPEG file `data` as an upright square of
// `side` pixels on each side, which `rows` reads.
pub function square(data: [u8], side: i32): Result[u8[], Error] {
  Ok(shaped(data, (_: i32, _: i32): (i32, i32) => (side, side), Lanczos)?.rgb)
}

// A small upright picture for a screen: 4 bytes for each pixel, red,
// green, blue and an alpha of 255.
pub struct Preview { width: i32, height: i32, rgba: u8[] }

// The picture of the PNG or JPEG file `data` with its shape kept. Its
// longer side has `side` pixels.
pub function preview(data: [u8], side: i32): Result[Preview, Error] {
  let p = shaped(data, (w: i32, h: i32): (i32, i32) => (part_of(side, w, w.max(h)), part_of(side, h, w.max(h))), Lanczos)?;
  let count = p.width * p.height;
  let out = __alloc_u8(count * 4);
  for i in 0..count {
    out = out.with(i * 4, p.rgb[i * 3]).with(i * 4 + 1, p.rgb[i * 3 + 1]).with(i * 4 + 2, p.rgb[i * 3 + 2]).with(i * 4 + 3, 255u8);
  }
  Ok(Preview { width: p.width, height: p.height, rgba: out })
}

// `side` times `part` divided by `all`, and 1 at least.
function part_of(side: i32, part: i32, all: i32): i32 {
  let n = (side as i64 * (part as i64) / (all as i64)) as i32;
  if n < 1 { 1 } else { n }
}
```

### `squares`

```fern
<<squares>>=
// The values of the squares of `p` pixels on each side of the picture
// `rgb`, which has `image` pixels on each side: one row for each square,
// from the top row of squares. A row has the red values of the square,
// then the green values, then the blue values. A byte becomes a number
// from 0 to 1. Then `mean` is subtracted, and `spread` divides the result.
// The two have a value for each colour.
pub function squares(rgb: [u8], image: i32, p: i32, mean: [f32], spread: [f32]): Result[f32[], Error] {
  if rgb.len() != image * image * 3 {
    return Err(BadPicture);
  }
  let side = image / p;
  let width = 3 * p * p;
  let out = __alloc_f32(side * side * width);
  for row in 0..side {
    for col in 0..side {
      let to = (row * side + col) * width;
      for y in 0..p {
        let from = ((row * p + y) * image + col * p) * 3;
        for x in 0..p {
          for channel in 0..3 {
            let value = (rgb[from + x * 3 + channel] as i32) as f32 * 0.00392156862745098f32;
            out = out.with(to + (channel * p + y) * p + x, (value - mean[channel]) / spread[channel]);
          }
        }
      }
    }
  }
  Ok(out)
}

// The rows of the squares of the picture `rgb`, before the first block. A
// byte of 0 gives -1, and a byte of 255 gives 1.
function (m: Model) placed(rgb: [u8]): Result[f32[], Error] {
  let c = m.config;
  let half = [0.5f32, 0.5f32, 0.5f32];
  let cut = squares(rgb, c.image, c.patch, half, half)?;
  let x = checked(tensor.linear(cut, c.side() * c.side(), m.patch.w, m.patch.bias))?;
  checked(tensor.add(x, m.places))
}
```

### `blocks`

```fern
<<blocks>>=
// The rows `x` of `width` values after the layer norm `n`.
pub function normed(x: [f32], width: i32, n: Dense, eps: f32): Result[f32[], Error] {
  checked(tensor.layer_norm(x, width, n.w.data, n.bias, eps))
}

// What the attention of the block `l` adds to the `rows` rows `x`. Each
// row reads all the rows, or with `causal` only itself and the rows before
// it.
function (c: Shape) attention(l: Layer, x: [f32], rows: i32, causal: bool): Result[f32[], Error] {
  let dim = c.hidden / c.heads;
  let a = normed(x, c.hidden, l.norm_in, c.eps)?;
  let q = checked(tensor.linear(a, rows, l.q.w, l.q.bias))?;
  let k = checked(tensor.linear(a, rows, l.k.w, l.k.bias))?;
  let v = checked(tensor.linear(a, rows, l.v.w, l.v.bias))?;
  let keys = tensor.by_head(__alloc_f32(k.len()), 0, rows, 0, k, rows, c.heads, dim);
  let values = tensor.by_head(__alloc_f32(v.len()), 0, rows, 0, v, rows, c.heads, dim);
  let (first, more) = if causal { (1, 1) } else { (rows, 0) };
  let mixed = checked(tensor.attend(q, c.heads, dim, keys, values, rows, first, more))?;
  checked(tensor.linear(mixed, rows, l.o.w, l.o.bias))
}

// One block: the `rows` rows `x` after the attention and the MLP.
function (c: Shape) block(l: Layer, own x: f32[], rows: i32, causal: bool): Result[f32[], Error] {
  let mixed = c.attention(l, x, rows, causal)?;
  x = checked(tensor.add(x, mixed))?;
  let b = normed(x, c.hidden, l.norm_mid, c.eps)?;
  let up = checked(tensor.linear(b, rows, l.up.w, l.up.bias))?;
  let bent = if c.exact { tensor.gelus(up) } else { tensor.gelu_tanhs(up) };
  let more = checked(tensor.linear(bent, rows, l.down.w, l.down.bias))?;
  checked(tensor.add(x, more))
}

// The `rows` rows `x` after all the blocks.
pub function (s: Stack) run(own x: f32[], rows: i32, causal: bool): Result[f32[], Error] {
  for l in s.layers {
    x = s.shape.block(l, x, rows, causal)?;
  }
  Ok(x)
}

// The rows of the encoder for the picture `rgb`, after the last block and
// its layer norm: one row of `hidden` values for each square.
pub function (m: Model) seen(rgb: [u8]): Result[f32[], Error] {
  let c = m.config;
  let x = m.stack.run(m.placed(rgb)?, c.side() * c.side(), false)?;
  normed(x, c.hidden, m.norm, c.eps)
}
```

### `connector`

```fern
<<connector>>=
// The rows of the connector for the rows `x` of the encoder. A row of the
// result has the values of `shrink` by `shrink` squares, from the top
// square of the group and then from the left, through the matrix `join`.
pub function (m: Model) joined(x: [f32]): Result[f32[], Error] {
  let c = m.config;
  let side = c.side();
  let s = c.shrink;
  let small = side / s;
  let h = c.hidden;
  if x.len() != side * side * h {
    return Err(Kernel(tensor.BadShape("joined: the values are not the rows of the encoder")));
  }
  let groups = __alloc_f32(x.len());
  for row in 0..small {
    for col in 0..small {
      let to = (row * small + col) * s * s * h;
      for dy in 0..s {
        for dx in 0..s {
          let from = ((row * s + dy) * side + col * s + dx) * h;
          let at = to + (dy * s + dx) * h;
          for i in 0..h {
            groups = groups.with(at + i, x[from + i]);
          }
        }
      }
    }
  }
  let none: f32[] = [];
  checked(tensor.linear(groups, small * small, m.join, none))
}

// The rows that the language model reads for the picture `rgb`:
// `tokens()` rows of `out` values.
pub function (m: Model) rows(rgb: [u8]): Result[f32[], Error] {
  m.joined(m.seen(rgb)?)
}
```

### `prompt`

```fern
<<prompt>>=
// The mark of one row of a picture. In the text of `asked`, one mark is
// the place of the picture.
pub const PLACE: string = "<image>";

// A question about the picture and the answer of the model.
pub struct Turn { question: string, answer: string }

// `text` with each `PLACE` as a word.
pub function plain(text: string): string {
  text.replace(PLACE, "image")
}

// The text of a conversation about one picture: the turns `earlier`, then
// `question`, then the start of the answer. The first question has
// `PLACE` before it.
pub function asked(earlier: [Turn], question: string): string {
  let out = "<|im_start|>";
  for i in 0..earlier.len() {
    out += "User:" + (if i == 0 { PLACE } else { " " }) + plain(earlier[i].question) + "<end_of_utterance>\nAssistant: " + plain(earlier[i].answer) + "<end_of_utterance>\n";
  }
  out + "User:" + (if earlier.len() == 0 { PLACE } else { " " }) + plain(question) + "<end_of_utterance>\nAssistant:"
}

// The text `text` of `asked` for a picture of `count` rows: one mark for
// each row in the place of `PLACE`.
pub function shown(text: string, count: i32): string {
  let marks: string[] = [];
  for _ in 0..count {
    marks = marks.append(PLACE);
  }
  text.replace(PLACE, "<fake_token_around_image><global-img>" + marks.join("") + "<fake_token_around_image>")
}

// The text that asks `question` about one picture of `count` rows, with
// the start of the answer. The text has one `<image>` mark for each row.
pub function prompt(question: string, count: i32): string {
  shown(asked([], question), count)
}

// The embeddings of `tokens` for the language model `words`, with the rows
// `picture` in the place of the tokens that are `mark`, in sequence.
pub function mixed(words: decoder.Model, tokens: [i32], mark: i32, picture: [f32]): Result[f32[], Error] {
  let h = words.config.hidden;
  let x = match words.embedded(tokens) {
    Ok(rows) => rows,
    Err(e) => {
      return Err(Words(e));
    },
  };
  let used = 0;
  for n in 0..tokens.len() {
    if tokens[n] == mark {
      if used + h > picture.len() {
        return Err(BadMarks);
      }
      for i in 0..h {
        x = x.with(n * h + i, picture[used + i]);
      }
      used += h;
    }
  }
  if used != picture.len() {
    return Err(BadMarks);
  }
  Ok(x)
}
```
