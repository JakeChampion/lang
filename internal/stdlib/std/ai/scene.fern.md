# Pictures of any shape for a language model

This module reads a picture for a language model of the Qwen3-VL family. It gives rows that the model reads in the place of the embeddings of tokens, and rows that the model adds after its first blocks.

## Model

A `Config` has the sizes of the encoder, from the `config.json` file of the checkpoint. `model` takes the tensors of the checkpoint and checks each shape against the configuration.

`view` has four steps. First, the picture is cut into squares of `patch` pixels, and a matrix gives `hidden` values for each square. The encoder has a learned row for each place of a grid of `side` by `side` places. A square adds the row at its place in the picture, from the four nearest places of the grid.

Second, a stack of encoder blocks runs. Each block has a layer norm and attention from each square to all the squares. Then it has a second layer norm and an MLP with the tanh form of GELU. The attention turns the queries and the keys by the row and by the column of the square.

Third, a merger joins each group of `group` by `group` squares into one row of the language model. It has a layer norm and two matrices with GELU between them.

Fourth, each block of `taps` also gives its rows to a merger of its own. The language model adds the rows of the first one after its first block. It adds the rows of the second one after its second block.

`fitted` reads a PNG or JPEG file. It keeps the shape of the picture, and it puts a photograph upright. `asked` gives the text of a conversation about a picture, and `shown` puts one mark for each row in it. `picture.mixed` then gives the embeddings of the tokens. `placed` gives the `decoder.Picture` that the cache of the language model must have.

## Contracts

`config` refuses a configuration that the module does not run, and the error names the field. The model type must be `qwen3_vl`, and the activation of the encoder must be `gelu_pytorch_tanh`. A square must have 3 channels and 2 times. A picture has no time, so the two times of a square have the same pixels.

`model` returns an error for a missing tensor and for a wrong shape, before any step runs. It reads the names of a safetensors checkpoint and the names that `gguf.model_name` gives.

`view` reads a picture whose width and height are multiples of `patch * group` pixels. Each other size, and a wrong number of bytes, gives `picture.BadPicture`. `size` gives such a width and height for a picture of each size. The time of the attention grows with the square of the number of squares, so `size` has a limit for the pixels.

With random weights, the rows are within 5e-5 of the `transformers` library.

## Executable example

```fern test name=std-ai-scene-example
import "std/ai/scene";

function main(): i32 {
  // Squares of 16 pixels in groups of 2 by 2: a side is a multiple of 32.
  if (scene.size(640, 480, 32, 65536, 1048576) != (640, 480)) { return 1; }
  if (scene.size(4000, 3000, 32, 65536, 262144) != (576, 416)) { return 2; }
  if (scene.size(40, 40, 32, 65536, 262144) != (256, 256)) { return 3; }
  let text = scene.shown(scene.asked([], "What is this?"), 2);
  if (text != "<|im_start|>user\n<|vision_start|><|image_pad|><|image_pad|><|vision_end|>What is this?<|im_end|>\n<|im_start|>assistant\n") { return 4; }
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

<<size>>

<<squares>>

<<blocks>>

<<mergers>>

<<prompt>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads a picture of any shape for a language model of the
// Qwen3-VL family.
```

### `dependencies`

```fern
<<dependencies>>=
import "std/ai/decoder";
import "std/ai/picture";
import "std/ai/safetensors";
import "std/ai/tensor";
import "std/f64";
import "std/json";
import "std/number_parse";
import "std/option";
```

### `configuration`

```fern
<<configuration>>=
// The sizes of a vision encoder. `hidden` is the width of a row of the
// encoder, `layers` is the number of blocks, and `mlp` is the width of the
// MLP. A square has `patch` pixels on each side. The grid of the learned
// rows has `side` places on each side. A merger joins `group` by `group`
// squares into one row of `out` values. `taps` has the numbers of the
// blocks that give rows to a merger of their own. `mark` is the token
// that a row of a picture replaces.
pub struct Config { hidden: i32, layers: i32, heads: i32, mlp: i32, patch: i32, side: i32, group: i32, out: i32, taps: i32[], mark: i32 }

// The value that each layer norm of the encoder adds.
const EPS: f32 = 0.000001f32;

// The base of the rotary positions of the encoder.
const ROPE_BASE: f64 = 10000.0;

function taps_of(v: json.JsonObject, layers: i32): Result[i32[], picture.Error] {
  let Some(json.JArray(parts)) = v.get("deepstack_visual_indexes") else {
    return Err(picture.BadField("deepstack_visual_indexes"));
  };
  let taps: i32[] = [];
  let last = -1;
  for part in parts {
    let n = match (part) {
      json.JNumber(text) => text.parse[i32]().unwrap_or(-1),
      _ => -1,
    };
    if (n <= last || n >= layers) {
      return Err(picture.BadField("deepstack_visual_indexes"));
    }
    taps = taps.append(n);
    last = n;
  }
  return Ok(taps);
}

// The side of the square grid of the learned places.
function side_of(v: json.JsonObject): Result[i32, picture.Error] {
  let count = picture.whole(v, "num_position_embeddings")?;
  let side = (count as f64).sqrt().round() as i32;
  if (side < 2 || side * side != count) {
    return Err(picture.BadField("num_position_embeddings"));
  }
  return Ok(side);
}

// The number of the heads of a row of `hidden` values. A head has pairs
// for the row and as many pairs for the column.
function heads_of(v: json.JsonObject, hidden: i32): Result[i32, picture.Error] {
  let heads = picture.whole(v, "num_heads")?;
  if (hidden % heads != 0 || hidden / heads % 4 != 0) {
    return Err(picture.BadField("num_heads"));
  }
  return Ok(heads);
}

// Only the value `want` of the field `name` has code.
function only(v: json.JsonObject, name: string, want: i32): Result[void, picture.Error] {
  if (picture.whole(v, name)? != want) {
    return Err(picture.Unsupported(name, "that is not " + want.to_string()));
  }
  return Ok(());
}

function sizes_in(v: json.JsonObject, mark: i32): Result[Config, picture.Error] {
  let hidden = picture.whole(v, "hidden_size")?;
  let layers = picture.whole(v, "depth")?;
  return Ok(Config { hidden: hidden, layers: layers, heads: heads_of(v, hidden)?, mlp: picture.whole(v, "intermediate_size")?, patch: picture.whole(v, "patch_size")?, side: side_of(v)?, group: picture.whole(v, "spatial_merge_size")?, out: picture.whole(v, "out_hidden_size")?, taps: taps_of(v, layers)?, mark: mark });
}

// The configuration of the `config.json` file `text` of a checkpoint
// that reads pictures.
pub function config(text: string): Result[Config, picture.Error] {
  let Ok(json.JObject(o)) = json.parse(text) else {
    return Err(picture.NotJson);
  };
  picture.text_is(o, "model_type", "qwen3_vl")?;
  let v = picture.part(o, "vision_config")?;
  picture.text_is(v, "hidden_act", "gelu_pytorch_tanh")?;
  only(v, "in_channels", 3)?;
  only(v, "temporal_patch_size", 2)?;
  let c = sizes_in(v, picture.whole(o, "image_token_id")?)?;
  if (c.out != picture.whole(picture.part(o, "text_config")?, "hidden_size")?) {
    return Err(picture.BadField("out_hidden_size"));
  }
  return Ok(c);
}
```

### `weights`

```fern
<<weights>>=
// The weights of one encoder block. `qkv` gives the query, then the key,
// then the value of a row.
struct Layer { norm_in: picture.Dense, qkv: picture.Dense, o: picture.Dense, norm_mid: picture.Dense, up: picture.Dense, down: picture.Dense }

// The weights of one merger. The norm of the last merger is for the row of
// a square, and the norm of each other merger is for the row of a group.
struct Merger { norm: picture.Dense, up: picture.Dense, down: picture.Dense }

// A vision encoder with its weights. `patch` gives the values of a square
// from its `3 * patch * patch` pixel values. `places` has one row for each
// place of the grid. `taps` has the merger of each block of `Config.taps`,
// and `last` is the merger after the last block.
pub struct Model { config: Config, patch: picture.Dense, places: f32[], layers: Layer[], taps: Merger[], last: Merger }

const AT: string = "model.visual.";

function layer(c: Config, all: safetensors.Tensors, n: i32): Result[Layer, picture.Error] {
  let at = AT + "blocks." + n.to_string() + ".";
  let h = c.hidden;
  return Ok(Layer { norm_in: picture.norm(all, at + "norm1.", h)?, qkv: picture.dense(all, at + "attn.qkv.", 3 * h, h)?, o: picture.dense(all, at + "attn.proj.", h, h)?, norm_mid: picture.norm(all, at + "norm2.", h)?, up: picture.dense(all, at + "mlp.linear_fc1.", c.mlp, h)?, down: picture.dense(all, at + "mlp.linear_fc2.", h, c.mlp)? });
}

function merger(c: Config, all: safetensors.Tensors, at: string, norm: i32): Result[Merger, picture.Error] {
  let wide = c.hidden * c.group * c.group;
  return Ok(Merger { norm: picture.norm(all, at + "norm.", norm)?, up: picture.dense(all, at + "linear_fc1.", wide, wide)?, down: picture.dense(all, at + "linear_fc2.", c.out, wide)? });
}

// The merger of the block `Config.taps[n]`. A safetensors file names it by
// `n`, and a GGUF file names it by the number of the block.
function tap(c: Config, all: safetensors.Tensors, n: i32): Result[Merger, picture.Error] {
  let by_block = AT + "deepstack." + c.taps[n].to_string() + ".";
  let at = if (all.find(by_block + "norm.weight").is_some()) { by_block } else { AT + "deepstack_merger_list." + n.to_string() + "." };
  return merger(c, all, at, c.hidden * c.group * c.group);
}

// The sum of the two parts of the matrix of the squares, one for each
// time. A safetensors file has them in one tensor, and a GGUF file has
// two.
function patch_of(c: Config, all: safetensors.Tensors): Result[picture.Dense, picture.Error] {
  let name = AT + "patch_embed.proj.weight";
  let Some(found) = all.find(name) else {
    return Err(picture.MissingTensor(name));
  };
  let p = c.patch;
  let both = found.shape == [c.hidden, 3, 2, p, p];
  let Some(second) = if (both) { Some(found) } else { all.find(name + ".1") } else {
    return Err(picture.WrongShape(name));
  };
  let shape = [c.hidden, 3, p, p];
  if (!both && (found.shape != shape || second.shape != shape) || found.data.len() != found.count() || second.data.len() != second.count()) {
    return Err(picture.WrongShape(name));
  }
  // With the two parts in one tensor, they alternate for each color.
  let n = p * p;
  let step = if (both) { 2 } else { 1 };
  let out = __alloc_f32(c.hidden * 3 * n);
  for i in 0..out.len() {
    let at = i / n * step * n + i % n;
    out = out.with(i, found.data[at] + second.data[at + (step - 1) * n]);
  }
  return Ok(picture.Dense { w: tensor.of([c.hidden, 3 * n], out), bias: picture.vector(all, AT + "patch_embed.proj.bias", c.hidden)? });
}

// The encoder of the configuration `c` with the tensors `all`.
pub function model(c: Config, all: safetensors.Tensors): Result[Model, picture.Error] {
  let patch = patch_of(c, all)?;
  let grid = picture.matrix(all, AT + "pos_embed.weight", c.side * c.side, c.hidden)?;
  let places = __alloc_f32(grid.count());
  for i in 0..places.len() {
    places = places.with(i, grid.at(i));
  }
  let layers: Layer[] = [];
  for n in 0..c.layers {
    layers = layers.append(layer(c, all, n)?);
  }
  let taps: Merger[] = [];
  for n in 0..c.taps.len() {
    taps = taps.append(tap(c, all, n)?);
  }
  return Ok(Model { config: c, patch: patch, places: places, layers: layers, taps: taps, last: merger(c, all, AT + "merger.", c.hidden)? });
}
```

### `size`

```fern
<<size>>=
// The least pixels of a picture.
pub const LEAST: i32 = 65536;

// `x` as a whole number. A half goes to the even number.
function nearest(x: f64): i32 {
  let low = x.floor() as i32;
  let rest = x - low as f64;
  return if (rest > 0.5 || rest == 0.5 && low % 2 == 1) { low + 1 } else { low };
}

// The width and the height that the encoder reads for a picture of `width`
// by `height` pixels. Each one is a multiple of `unit`. Their product is
// from `least` to `most`, and the shape is as near as possible.
pub function size(width: i32, height: i32, unit: i32, least: i32, most: i32): (i32, i32) {
  let u = unit as f64;
  let w = width as f64;
  let h = height as f64;
  let wide = nearest(w / u) * unit;
  let high = nearest(h / u) * unit;
  let area = wide as i64 * (high as i64);
  if (area > most as i64) {
    let by = (w * h / (most as f64)).sqrt();
    return (((w / by / u).floor() as i32).max(1) * unit, ((h / by / u).floor() as i32).max(1) * unit);
  }
  if (area < least as i64) {
    let by = (least as f64 / (w * h)).sqrt();
    return ((w * by / u).ceil() as i32 * unit, (h * by / u).ceil() as i32 * unit);
  }
  return (wide, high);
}

// The picture of the PNG or JPEG file `data` for `view`, upright and with
// its shape kept. It has `most` pixels at most.
pub function (c: Config) fitted(data: [u8], most: i32): Result[picture.Shaped, picture.Error] {
  return picture.shaped(data, (width: i32, height: i32): (i32, i32) => size(width, height, c.patch * c.group, LEAST.min(most), most), picture.Cubic);
}
```

### `squares`

The squares of one group are together in all the steps, so that a merger reads a group with no copy.

```fern
<<squares>>=
// The row and the column of each square of a picture of `high` rows of
// `wide` squares: for each square, its row and then its column.
function (c: Config) order(high: i32, wide: i32): i32[] {
  let out = __alloc_i32(high * wide * 2);
  let at = 0;
  for row in 0..high / c.group {
    for col in 0..wide / c.group {
      for y in 0..c.group {
        for x in 0..c.group {
          out = out.with(at, row * c.group + y).with(at + 1, col * c.group + x);
          at += 2;
        }
      }
    }
  }
  return out;
}

// The values of the squares of the picture `p`: the red values of a
// square, then the green values, then the blue values. A byte of 0 gives
// -1, and a byte of 255 gives 1.
function (c: Config) squares(p: picture.Shaped, order: [i32]): f32[] {
  let side = c.patch;
  let width = 3 * side * side;
  let count = order.len() / 2;
  let out = __alloc_f32(count * width);
  for n in 0..count {
    for y in 0..side {
      let from = ((order[2 * n] * side + y) * p.width + order[2 * n + 1] * side) * 3;
      for x in 0..side {
        for channel in 0..3 {
          let value = (p.rgb[from + x * 3 + channel] as i32) as f32 * 0.00392156862745098f32;
          out = out.with(n * width + (channel * side + y) * side + x, (value - 0.5f32) / 0.5f32);
        }
      }
    }
  }
  return out;
}

// The place on the grid of `side` places for the square `at` of `count`
// squares: the place before it, the place after it, and the share of the
// second one.
function between(at: i32, count: i32, side: i32): (i32, i32, f32) {
  let place = at as f32 * ((side - 1) as f32) / ((count - 1).max(1) as f32);
  let first = place as i32;
  return (first, (first + 1).min(side - 1), place - first as f32);
}

// The rows of the squares of the picture `p`, before the first block.
function (m: Model) placed(p: picture.Shaped, order: [i32]): Result[f32[], picture.Error] {
  let c = m.config;
  let h = c.hidden;
  let count = order.len() / 2;
  let x = picture.checked(tensor.linear(c.squares(p, order), count, m.patch.w, m.patch.bias))?;
  for n in 0..count {
    let (up, low, down) = between(order[2 * n], p.height / c.patch, c.side);
    let (left, right, along) = between(order[2 * n + 1], p.width / c.patch, c.side);
    let a = (1.0f32 - down) * (1.0f32 - along);
    let b = (1.0f32 - down) * along;
    let d = down * (1.0f32 - along);
    let e = down * along;
    for i in 0..h {
      let sum = a * m.places[(up * c.side + left) * h + i] + b * m.places[(up * c.side + right) * h + i] + d * m.places[(low * c.side + left) * h + i] + e * m.places[(low * c.side + right) * h + i];
      x = x.with(n * h + i, x[n * h + i] + sum);
    }
  }
  return Ok(x);
}
```

### `blocks`

```fern
<<blocks>>=
// The angles of each square, as `tensor.turned` reads them. The first half
// of the pairs of a head turn by the row of the square, and the second
// half turn by its column.
function (c: Config) angles(order: [i32]): f32[] {
  let dim = c.hidden / c.heads;
  let half = dim / 2;
  let part = half / 2;
  let out = __alloc_f32(order.len() / 2 * dim);
  for j in 0..part {
    let rate = (-(j as f64) / (part as f64) * ROPE_BASE.log()).exp();
    for n in 0..order.len() {
      let angle = order[n] as f64 * rate;
      let at = n / 2 * dim + n % 2 * part + j;
      out = out.with(at, angle.cos() as f32).with(at + half, angle.sin() as f32);
    }
  }
  return out;
}

// The part `n` of three parts of each of the `rows` rows `x`.
function third(x: [f32], rows: i32, n: i32): f32[] {
  let width = x.len() / rows / 3;
  let out = __alloc_f32(rows * width);
  for row in 0..rows {
    let from = (row * 3 + n) * width;
    for i in 0..width {
      out = out.with(row * width + i, x[from + i]);
    }
  }
  return out;
}

// What the attention of the block `l` adds to the `rows` rows `x`. Each
// row reads all the rows.
function (m: Model) attention(l: Layer, x: [f32], rows: i32, turns: [f32]): Result[f32[], picture.Error] {
  let c = m.config;
  let dim = c.hidden / c.heads;
  let a = picture.normed(x, c.hidden, l.norm_in, EPS)?;
  let all = picture.checked(tensor.linear(a, rows, l.qkv.w, l.qkv.bias))?;
  let q = tensor.turned(third(all, rows, 0), rows, c.heads, dim, turns);
  let k = tensor.turned(third(all, rows, 1), rows, c.heads, dim, turns);
  let keys = tensor.by_head(__alloc_f32(k.len()), 0, rows, 0, k, rows, c.heads, dim);
  let values = tensor.by_head(__alloc_f32(k.len()), 0, rows, 0, third(all, rows, 2), rows, c.heads, dim);
  let mixed = picture.checked(tensor.attend(q, c.heads, dim, keys, values, rows, rows, 0))?;
  return picture.checked(tensor.linear(mixed, rows, l.o.w, l.o.bias));
}

// One block: the `rows` rows `x` after the attention and the MLP.
function (m: Model) block(l: Layer, own x: f32[], rows: i32, turns: [f32]): Result[f32[], picture.Error] {
  let mixed = m.attention(l, x, rows, turns)?;
  x = picture.checked(tensor.add(x, mixed))?;
  let b = picture.normed(x, m.config.hidden, l.norm_mid, EPS)?;
  let up = tensor.gelu_tanhs(picture.checked(tensor.linear(b, rows, l.up.w, l.up.bias))?);
  let more = picture.checked(tensor.linear(up, rows, l.down.w, l.down.bias))?;
  return picture.checked(tensor.add(x, more));
}
```

### `mergers`

```fern
<<mergers>>=
// What the language model reads for a picture of `high` rows of `wide`
// groups of squares. `rows` has one row for each group, in the place of
// the embedding of its mark. `more` has the rows that the model adds after
// each of its first blocks.
pub struct View { high: i32, wide: i32, rows: f32[], more: f32[][] }

// The row of the language model for each group of the squares `x`. The
// norm `g.norm` is for rows of `width` values.
function (m: Model) merged(g: Merger, x: [f32], width: i32): Result[f32[], picture.Error] {
  let c = m.config;
  let rows = x.len() / (c.hidden * c.group * c.group);
  let a = picture.normed(x, width, g.norm, EPS)?;
  let up = tensor.gelus(picture.checked(tensor.linear(a, rows, g.up.w, g.up.bias))?);
  return picture.checked(tensor.linear(up, rows, g.down.w, g.down.bias));
}

// The picture `p` has groups of squares only, with all its pixels.
function (c: Config) divides(p: picture.Shaped): boolean {
  let unit = c.patch * c.group;
  return p.width >= unit && p.height >= unit && p.width % unit == 0 && p.height % unit == 0 && p.rgb.len() == p.width * p.height * 3;
}

// What the language model reads for the picture `p`.
pub function (m: Model) view(p: picture.Shaped): Result[View, picture.Error] {
  let c = m.config;
  let unit = c.patch * c.group;
  if (!c.divides(p)) {
    return Err(picture.BadPicture);
  }
  let order = c.order(p.height / c.patch, p.width / c.patch);
  let turns = c.angles(order);
  let x = m.placed(p, order)?;
  let more: f32[][] = [];
  for n in 0..c.layers {
    x = m.block(m.layers[n], x, order.len() / 2, turns)?;
    if (more.len() < c.taps.len() && c.taps[more.len()] == n) {
      more = more.append(m.merged(m.taps[more.len()], x, c.hidden * c.group * c.group)?);
    }
  }
  return Ok(View { high: p.height / unit, wide: p.width / unit, rows: m.merged(m.last, x, c.hidden)?, more: more });
}
```

### `prompt`

```fern
<<prompt>>=
// The text of a conversation about one picture: the turns `earlier`, then
// `question`, then the start of the answer. The first question has
// `picture.PLACE` before it.
pub function asked(earlier: [picture.Turn], question: string): string {
  let out = "";
  for turn in earlier {
    out += "<|im_start|>user\n" + (if (out == "") { picture.PLACE } else { "" }) + picture.plain(turn.question) + "<|im_end|>\n<|im_start|>assistant\n" + picture.plain(turn.answer) + "<|im_end|>\n";
  }
  return out + "<|im_start|>user\n" + (if (out == "") { picture.PLACE } else { "" }) + picture.plain(question) + "<|im_end|>\n<|im_start|>assistant\n";
}

// The text `text` of `asked` for a picture of `count` rows: one mark for
// each row in the place of `picture.PLACE`.
pub function shown(text: string, count: i32): string {
  let marks: string[] = [];
  for _ in 0..count {
    marks = marks.append("<|image_pad|>");
  }
  return text.replace(picture.PLACE, "<|vision_start|>" + marks.join("") + "<|vision_end|>");
}

// The picture `v` for the cache of the language model that reads `tokens`.
// The first token that is `mark` has the first row of the picture.
pub function (v: View) placed(tokens: [i32], mark: i32): decoder.Picture {
  let first = 0;
  while (first < tokens.len() && tokens[first] != mark) {
    first += 1;
  }
  return decoder.Picture { first: first, high: v.high, wide: v.wide, more: v.more };
}
```
