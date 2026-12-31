# Pictures and words in one space

This module compares pictures with words: it gives a row of numbers for a picture and a row of numbers for a text. The rows of a picture and of a text that describes it are near.

## Model

The model is a CLIP checkpoint. It has two encoders. One encoder reads a picture, and the other one reads the tokens of a text. Each of them ends with a matrix that gives `out` values, and the module divides these values by their length. Thus the product of two rows, `tensor.dot`, is the cosine of their angle: 1 for the same direction, and 0 for rows that have nothing in common.

`picture` cuts a square picture into squares of `patch` pixels. A matrix gives `hidden` values for each square. One more row, which the checkpoint has, goes before the rows of the squares. A learned row for its position is added to each row. The blocks run on all the rows, and the result comes from the first one.

`words` adds the learned row of a position to the row of each token. Each token reads only itself and the tokens before it. The result comes from the last token.

`in_blocks` gives a model with the matrices of its blocks in 8 bits. It is faster and uses less memory. The rows of the two models are near, and a program can compare a row of one with a row of the other.

`tokens` gives the tokens of a text: the start mark, the tokens, and the end mark. `square` reads a PNG or JPEG file, and `squared` reads pixels. Each of them gives the square from the middle of the picture, as the checkpoint expects it.

To search in pictures, a program keeps the row of each picture. It then computes the row of a text one time, and the product of it with each row that it kept. The products of a CLIP model are not a probability: a picture that agrees with the text can have a product of 0.25. Only their sequence has a meaning.

## Contracts

The functions give the errors of `std/ai/picture`. `config` refuses a configuration that is not a CLIP configuration, and each activation function that is not `gelu`. `model` returns an error for a missing tensor and for a wrong shape, before any step runs.

`picture` reads `image` by `image` pixels: three bytes for each pixel, red, green and blue, from the top row. Each other number of bytes gives `BadPicture`.

`words` gives the error of the decoder for a token that is not in the vocabulary. It gives an error also for no tokens, and for more tokens than the model has positions. `tokens` cuts a long text, and it keeps the end mark.

The rows agree with the `transformers` library for a small model with random weights in the tests.

## Executable example

```fern test name=std-ai-clip-example
import "std/ai/clip";

function main(): i32 {
  // A picture that is wider than it is high: the square is its middle.
  let rgb: u8[] = [];
  for red in [0u8, 50u8, 100u8, 150u8] {
    rgb = rgb.append(red).append(0u8).append(0u8);
  }
  let Ok(middle) = clip.squared(4, 1, rgb, 1) else { return 1; };
  if (middle.len() != 3 || middle[0] != 50u8) { return 2; }
  match (clip.config("{\"model_type\":\"idefics3\"}")) {
    Ok(_) => { return 3; },
    Err(e) => {
      if (e.message() != "picture: the configuration has the model_type idefics3, which is not supported") { return 4; }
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

<<configuration>>

<<weights>>

<<encoders>>

<<tokens>>

<<squares>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module gives a row of numbers for a picture and for a text, which
// are near when the text describes the picture.
```

### `dependencies`

```fern
<<dependencies>>=
import "std/ai/decoder";
import "std/ai/picture";
import "std/ai/safetensors";
import "std/ai/tensor";
import "std/ai/tokenizer";
import "std/i32";
import "std/json";
```

### `configuration`

```fern
<<configuration>>=
// The sizes of the two encoders. A picture has `image` pixels on each
// side, and a square has `patch` pixels on each side. A text has `places`
// tokens at most, from a vocabulary of `vocab`. A row of a picture or of a
// text has `out` values.
pub struct Config { pictures: picture.Shape, texts: picture.Shape, image: i32, patch: i32, places: i32, vocab: i32, out: i32 }

// The number of rows that the encoder of pictures reads: one for each
// square, and the row before them.
function (c: Config) rows(): i32 {
  let side = c.image / c.patch;
  side * side + 1
}

function shape_of(o: json.JsonObject): Result[picture.Shape, picture.Error] {
  picture.text_is(o, "hidden_act", "gelu")?;
  let hidden = picture.whole(o, "hidden_size")?;
  let heads = picture.whole(o, "num_attention_heads")?;
  if hidden % heads != 0 {
    return Err(picture.BadField("num_attention_heads"));
  }
  Ok(picture.Shape { hidden: hidden, layers: picture.whole(o, "num_hidden_layers")?, heads: heads, mlp: picture.whole(o, "intermediate_size")?, eps: picture.eps_of(o)?, exact: true })
}

// The configuration of the `config.json` file `text` of a CLIP checkpoint.
pub function config(text: string): Result[Config, picture.Error] {
  let Ok(json.JObject(o)) = json.parse(text) else {
    return Err(picture.NotJson);
  };
  picture.text_is(o, "model_type", "clip")?;
  let v = picture.part(o, "vision_config")?;
  let t = picture.part(o, "text_config")?;
  if picture.whole(v, "num_channels")? != 3 {
    return Err(picture.Unsupported("num_channels", "that is not 3"));
  }
  let image = picture.whole(v, "image_size")?;
  let patch = picture.whole(v, "patch_size")?;
  if image % patch != 0 {
    return Err(picture.BadField("image_size or patch_size"));
  }
  Ok(Config { pictures: shape_of(v)?, texts: shape_of(t)?, image: image, patch: patch, places: picture.whole(t, "max_position_embeddings")?, vocab: picture.whole(t, "vocab_size")?, out: picture.whole(o, "projection_dim")? })
}
```

### `weights`

```fern
<<weights>>=
// The encoder of pictures. `patch` gives the values of a square, `first`
// is the row before the squares, and `places` has one row for each
// position. `before` and `after` are the layer norms on the two sides of
// the blocks.
struct Pictures { patch: tensor.Tensor, first: f32[], places: f32[], before: picture.Dense, stack: picture.Stack, after: picture.Dense, out: tensor.Tensor }

// The encoder of texts. `embed` has one row for each token.
struct Texts { embed: tensor.Tensor, places: f32[], stack: picture.Stack, after: picture.Dense, out: tensor.Tensor }

// The two encoders with their weights.
pub struct Model { config: Config, pictures: Pictures, texts: Texts }

// The checkpoints have the wrong spelling `pre_layrnorm`.
function pictures_of(c: Config, all: safetensors.Tensors): Result[Pictures, picture.Error] {
  let h = c.pictures.hidden;
  let at = "vision_model.";
  let patch = picture.patch_matrix(all, at + "embeddings.patch_embedding.weight", h, c.patch)?;
  let first = picture.vector(all, at + "embeddings.class_embedding", h)?;
  let places = picture.values(all, at + "embeddings.position_embedding.weight", c.rows(), h)?;
  let before = picture.norm(all, at + "pre_layrnorm.", h)?;
  let stack = c.pictures.stack(all, at + "encoder.layers.")?;
  let after = picture.norm(all, at + "post_layernorm.", h)?;
  Ok(Pictures { patch: patch, first: first, places: places, before: before, stack: stack, after: after, out: picture.matrix(all, "visual_projection.weight", c.out, h)? })
}

function texts_of(c: Config, all: safetensors.Tensors): Result[Texts, picture.Error] {
  let h = c.texts.hidden;
  let at = "text_model.";
  let embed = picture.matrix(all, at + "embeddings.token_embedding.weight", c.vocab, h)?;
  let places = picture.values(all, at + "embeddings.position_embedding.weight", c.places, h)?;
  let stack = c.texts.stack(all, at + "encoder.layers.")?;
  let after = picture.norm(all, at + "final_layer_norm.", h)?;
  Ok(Texts { embed: embed, places: places, stack: stack, after: after, out: picture.matrix(all, "text_projection.weight", c.out, h)? })
}

// The model of the configuration `c` with the tensors `all` of a CLIP
// checkpoint.
pub function model(c: Config, all: safetensors.Tensors): Result[Model, picture.Error] {
  Ok(Model { config: c, pictures: pictures_of(c, all)?, texts: texts_of(c, all)? })
}

// The model with the matrices of its blocks in 8 bits. It is faster and
// uses less memory, and its rows are not exactly those of the checkpoint.
pub function (m: Model) in_blocks(): Model {
  Model { config: m.config, pictures: Pictures { ...m.pictures, stack: m.pictures.stack.in_blocks() }, texts: Texts { ...m.texts, stack: m.texts.stack.in_blocks() } }
}
```

### `encoders`

```fern
<<encoders>>=
// The mean and the spread of the colours in the pictures of the training,
// which are the same for each CLIP checkpoint.
const MEAN: f32[] = [0.48145466f32, 0.4578275f32, 0.40821073f32];

const SPREAD: f32[] = [0.26862954f32, 0.26130258f32, 0.27577711f32];

// `x` divided by its length.
function unit(own x: f32[]): f32[] {
  let size = tensor.dot(x, 0, x, 0, x.len()).sqrt();
  if size == 0.0f32 {
    return x;
  }
  for i in 0..x.len() {
    x = x.with(i, x[i] / size);
  }
  x
}

// The result of an encoder for its row `x`: a layer norm, then a matrix.
function finished(x: [f32], after: picture.Dense, eps: f32, out: tensor.Tensor): Result[f32[], picture.Error] {
  let none: f32[] = [];
  let last = picture.normed(x, x.len(), after, eps)?;
  Ok(unit(picture.checked(tensor.linear(last, 1, out, none))?))
}

// The row of `out` values for the picture `rgb`, with the length 1.
pub function (m: Model) picture(rgb: [u8]): Result[f32[], picture.Error] {
  let c = m.config;
  let p = m.pictures;
  let shape = c.pictures;
  let none: f32[] = [];
  let cut = picture.squares(rgb, c.image, c.patch, MEAN, SPREAD)?;
  let rows = c.rows();
  let seen = picture.checked(tensor.linear(cut, rows - 1, p.patch, none))?;
  let x = __alloc_f32(rows * shape.hidden);
  for i in 0..shape.hidden {
    x = x.with(i, p.first[i]);
  }
  for i in 0..seen.len() {
    x = x.with(shape.hidden + i, seen[i]);
  }
  x = picture.checked(tensor.add(x, p.places))?;
  x = p.stack.run(picture.normed(x, shape.hidden, p.before, shape.eps)?, rows, false)?;
  finished(x[0:shape.hidden], p.after, shape.eps, p.out)
}

// The row of `out` values for the tokens `ids`, with the length 1. The
// last token is the end mark.
pub function (m: Model) words(ids: [i32]): Result[f32[], picture.Error] {
  let c = m.config;
  let t = m.texts;
  let h = c.texts.hidden;
  if ids.len() == 0 {
    return Err(picture.Words(decoder.NoTokens));
  }
  if ids.len() > c.places {
    return Err(picture.Words(decoder.ContextFull));
  }
  let x = __alloc_f32(ids.len() * h);
  for n in 0..ids.len() {
    if ids[n] < 0 || ids[n] >= c.vocab {
      return Err(picture.Words(decoder.BadToken(ids[n])));
    }
    for i in 0..h {
      x = x.with(n * h + i, t.embed.at(ids[n] * h + i) + t.places[n * h + i]);
    }
  }
  x = t.stack.run(x, ids.len(), true)?;
  finished(x[x.len() - h:x.len()], t.after, c.texts.eps, t.out)
}
```

### `tokens`

```fern
<<tokens>>=
// The marks before and after a text.
const START: string = "<|startoftext|>";

const END: string = "<|endoftext|>";

function mark(t: tokenizer.Tokenizer, name: string): Result[i32, picture.Error] {
  match t.id_of(name) {
    Some(id) => {
      return Ok(id);
    },
    None => {
      return Err(picture.BadField(name));
    }
  }
}

// The tokens of `text` with the two marks, which `words` reads. `t` is the
// tokenizer of the checkpoint. A text with more than `places` tokens loses
// its last ones.
pub function (c: Config) tokens(t: tokenizer.Tokenizer, text: string): Result[i32[], picture.Error] {
  let ids = [mark(t, START)?];
  let end = mark(t, END)?;
  for id in t.encode(text) {
    if ids.len() < c.places - 1 {
      ids = ids.append(id);
    }
  }
  Ok(ids.append(end))
}
```

### `squares`

```fern
<<squares>>=
// The size of a picture of `width` by `height` pixels after its shorter
// side has `side` pixels. The shape of the picture is kept.
function covering(width: i32, height: i32, side: i32): (i32, i32) {
  let short = width.min(height) as i64;
  ((side as i64 * (width as i64) / short) as i32, (side as i64 * (height as i64) / short) as i32)
}

// The square of `side` pixels on each side in the middle of `p`.
function middle(p: picture.Shaped, side: i32): u8[] {
  let left = (p.width - side) / 2;
  let top = (p.height - side) / 2;
  let out = __alloc_u8(side * side * 3);
  for y in 0..side {
    let from = ((top + y) * p.width + left) * 3;
    for i in 0..side * 3 {
      out = out.with(y * side * 3 + i, p.rgb[from + i]);
    }
  }
  out
}

// The square of `side` pixels on each side that `picture` reads, from the
// picture `rgb` of `width` by `height` pixels: its shorter side gets `side`
// pixels, and the square is the middle of the result.
pub function squared(width: i32, height: i32, rgb: [u8], side: i32): Result[u8[], picture.Error] {
  if width <= 0 || height <= 0 {
    return Err(picture.BadPicture);
  }
  let (wide, high) = covering(width, height, side);
  Ok(middle(picture.Shaped { width: wide, height: high, rgb: picture.resized(width, height, rgb, wide, high, picture.Cubic)? }, side))
}

// `squared` for the PNG or JPEG file `data`, which it puts upright.
pub function square(data: [u8], side: i32): Result[u8[], picture.Error] {
  Ok(middle(picture.shaped(data, (w: i32, h: i32): (i32, i32) => covering(w, h, side), picture.Cubic)?, side))
}
```
