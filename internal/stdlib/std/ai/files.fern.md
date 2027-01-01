# The files of a model

This module loads the files of a model: the tensors of a safetensors file or of a GGUF file, and the checkpoint of a language model in a directory.

## Model

`load` opens the file and reads it in order, one part of 1 MiB at a time. It converts each part to 32-bit floats. Thus the process does not hold the bytes of the file and the values of the tensors together. A matrix of BF16 stays as the bytes of the file, as `safetensors.tensors` keeps it, with no conversion.

`map` maps the file. A matrix of F32 or of F16 keeps its values in the file, so `map` reads only the header and the small tensors. The process then holds no copy of such a matrix. The time of the call does not go up with the size of the matrices. An engine that cannot map a file reads it.

`halve` writes a copy of a safetensors file in which each matrix of F32 is a matrix of F16. The copy is about half the size. On a processor with 16-bit floats, `map` of the copy gives a model that is faster and less exact (`std/ai/tensor`).

`load_without` is `load` for a file with tensors that the program does not use. It does not read their values.

`load_blocks` reads a GGUF file in the same way. A matrix of Q8_0 or of Q4_0 stays as the blocks of the file, as `gguf.tensors` keeps it. A matrix of Q4_1 or of Q6_K becomes blocks of 8 bits, one part of the file at a time. Each tensor gets the name that a checkpoint has for it (`gguf.model_name`), so `std/ai/decoder` reads the tensors of the two formats with the same names.

`open` loads a language model from a directory with the files of a Hugging Face checkpoint: `config.json`, `tokenizer.json`, `generation_config.json` and `model.safetensors`. A directory with a file `model.gguf` gives its weights from that file, and `open` does not read `model.safetensors`. It does not check the sums of the files. The model takes its scores from the embedding matrix, so `open` does not read the `lm_head.weight` tensor that the file of Qwen3 has.

`open_viewer` loads a language model that reads pictures, with the encoder of the pictures (`std/ai/picture`), from a directory with the files of an Idefics3 checkpoint. It reads the `lm_head.weight` tensor, because such a model does not take its scores from the embedding matrix.

`open_finder` loads a model that compares pictures with words (`std/ai/clip`), from a directory with the files `config.json`, `tokenizer.json` and `model.safetensors` of a CLIP checkpoint. It maps the weights and makes 8 bits of the matrices of the blocks.

The other modules of `std/ai` do not open files, so a program with no file system can use them. This module is the one that needs the file system.

## Contracts

`map` returns the errors of `load`. The program must not change the file while it uses a tensor of `map`: the values of such a tensor are the bytes of the file at each read.

`halve` returns `CannotWrite` when it cannot write the copy, and it leaves no file. The copy is full only when the call returns. A program that can stop before that must write to a different name, and then rename the file.

`load` returns `CannotOpen` for a path that the program cannot open. For a file that is not a correct safetensors file, it returns `Format` with the error of `std/ai/safetensors`. `load_blocks` returns `Blocks` with the error of `std/ai/gguf` for a file that is not a correct GGUF file.

`open` returns `CannotOpen` for a file that is not there, and `Config`, `Words` or `Stops` with the error of the module that reads the file. `open_viewer` and `open_finder` return the same errors, and `Eyes` with the error of `std/ai/picture`.

A file that becomes shorter during the read gives `Truncated` with the name of the tensor. For a GGUF file it gives `Outside` of `std/ai/gguf` with that name. `load` does not read bytes that a file gets after its last tensor.

## Executable example

```fern test name=std-ai-files-example
import "std/ai/files";

function main(): i32 {
  match (files.load("no/such/model.safetensors")) {
    Ok(_) => { return 1; },
    Err(e) => {
      if (e.message() != "files: the program cannot open no/such/model.safetensors") { return 2; }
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

<<parts>>

<<load>>

<<load blocks>>

<<halve>>

<<checkpoint>>

<<start>>

<<viewer>>

<<finder>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module loads the files of a model: the tensors of a safetensors
// file or of a GGUF file, and the checkpoint of a language model in a
// directory.
```

### `dependencies`

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "std/ai/chat";
import "std/ai/clip";
import "std/ai/decoder";
import "std/ai/gguf";
import "std/ai/picture";
import "std/ai/safetensors";
import "std/ai/scene";
import "std/ai/tensor";
import "std/ai/tokenizer";
import "std/array";
import "std/i32";
import "std/json";
import "std/result";
```

### `errors`

```fern
<<errors>>=
pub enum Error {
  // The program cannot open the file at the path of the string.
  CannotOpen(string),
  // The program cannot write the file at the path of the string.
  CannotWrite(string),
  // The file is not a correct safetensors file.
  Format(safetensors.Error),
  // The file is not a correct GGUF file.
  Blocks(gguf.Error),
  // The configuration or the weights are not a model that `decoder` supports.
  Config(decoder.Error),
  // The tokenizer is not one that `tokenizer` supports.
  Words(tokenizer.Error),
  // The generation configuration does not give the stop tokens.
  Stops(chat.Error),
  // The configuration or the weights are not an encoder that `picture`,
  // `scene` or `clip` supports.
  Eyes(picture.Error),
}

pub function (e: Error) message(): string {
  match e {
    CannotOpen(path) => {
      return "files: the program cannot open " + path;
    },
    CannotWrite(path) => {
      return "files: the program cannot write " + path;
    },
    Format(inner) => {
      return "files: " + inner.message();
    },
    Blocks(inner) => {
      return "files: " + inner.message();
    },
    Config(inner) => {
      return "files: " + inner.message();
    },
    Words(inner) => {
      return "files: " + inner.message();
    },
    Stops(inner) => {
      return "files: " + inner.message();
    },
    Eyes(inner) => {
      return "files: " + inner.message();
    }
  }
}

pub function (e: Error) to_string(): string {
  e.message()
}

impl error.Error for Error {}

impl cmp.Display for Error {}
```

### `parts`

A read of a file can return fewer bytes than it asks for. `exactly` reads again until it has the count or the file ends.

```fern
<<parts>>=
const PART: i32 = 1048576;

// The next `count` bytes of `r`. None when the file ends before them.
function exactly(r: Reader, count: i32): Option[u8[]] {
  let out: u8[] = [];
  while out.len() < count {
    let Ok(more) = r.read_chunk_bytes(count - out.len()) else {
      return None;
    };
    if more.len() == 0 {
      return None;
    }
    out = if out.len() == 0 { more } else { out.concat(more) };
  }
  Some(out)
}

// The next `count` bytes of `r`, which are data of the tensor `name`.
function part(r: Reader, count: i32, name: string): Result[u8[], Error] {
  let Some(bytes) = exactly(r, count) else {
    return Err(Format(safetensors.Truncated(name)));
  };
  Ok(bytes)
}

// Reads and drops `count` bytes.
function skip(r: Reader, count: i32, name: string): Result[(), Error] {
  let left = count;
  while left > 0 {
    let want = left.min(PART);
    part(r, want, name)?;
    left -= want;
  }
  Ok(())
}
```

### `load`

```fern
<<load>>=
function format[T](r: Result[T, safetensors.Error]): Result[T, Error] {
  match r {
    Ok(value) => {
      return Ok(value);
    },
    Err(e) => {
      return Err(Format(e));
    }
  }
}

// The header of the file that `r` reads from its start, and the index in
// the file of the first byte after the header.
function header_from(r: Reader): Result[(safetensors.Header, i32), Error] {
  let Some(first) = exactly(r, 8) else {
    return Err(Format(safetensors.TooShort));
  };
  let size = format(safetensors.header_length(first))?;
  let Some(head) = exactly(r, size) else {
    return Err(Format(safetensors.HeaderLength));
  };
  Ok((format(safetensors.header(head))?, 8 + size))
}

// The values of the tensor `e`, which starts where `r` is.
function values_from(r: Reader, e: safetensors.Entry): Result[f32[], Error] {
  let out = __alloc_f32(e.count);
  let done = 0;
  while done < e.count {
    let count = (e.count - done).min(PART / e.dtype.width());
    let bytes = part(r, count * e.dtype.width(), e.name)?;
    out = safetensors.fill(out, done, bytes, 0, count, e.dtype);
    done += count;
  }
  Ok(out)
}

// The tensors that `r` gives, with no tensor that has a name of
// `left_out`.
function tensors_from(r: Reader, left_out: string[]): Result[safetensors.Tensors, Error] {
  let (h, data) = header_from(r)?;
  // The index in the file of the next byte that `r` gives. The entries are
  // in the order of their data.
  let at = data;
  let all: tensor.Tensor[] = [];
  let places: Map[string, i32] = Map { };
  for e in h.entries {
    if left_out.contains(e.name) {
      continue;
    }
    places = places.insert(e.name, all.len());
    if e.size() > 0 {
      skip(r, e.start - at, e.name)?;
      at = e.start + e.size();
    }
    if e.keeps_half() {
      all = all.append(tensor.of_half(e.shape, part(r, e.size(), e.name)?));
    } else {
      all = all.append(tensor.of(e.shape, values_from(r, e)?));
    }
  }
  Ok(safetensors.Tensors { places: places, tensors: all })
}

// The tensors of the safetensors file at `path`, which the program maps.
// A matrix of F32 or F16 keeps its values in the file, so the call reads only
// the header and the small tensors.
pub function map(path: string): Result[safetensors.Tensors, Error] {
  let mapped = unsafe { map_file_unchecked(path) };
  let Ok(file) = mapped else {
    return Err(CannotOpen(path));
  };
  format(safetensors.tensors_in(file))
}

// The tensors of the safetensors file at `path`.
pub function load(path: string): Result[safetensors.Tensors, Error] {
  load_without(path, [])
}

// `load` with no tensor that has a name of `left_out`. The call does not
// read the values of such a tensor.
pub function load_without(path: string, left_out: string[]): Result[safetensors.Tensors, Error] {
  let Ok(r) = open_reader(path) else {
    return Err(CannotOpen(path));
  };
  let out = tensors_from(r, left_out);
  let _ = r.close();
  out
}
```

### `load blocks`

The header of a GGUF file has no length at its start. It has the words of the tokenizer, so it can have some megabytes. `blocks_header` reads the start of the file until the header is complete.

```fern
<<load blocks>>=
// The first read of a GGUF file for its header, and the most bytes of a
// header.
const HEAD: i32 = 8388608;

const HEAD_LIMIT: i32 = 536870912;

// The header of the GGUF file that `r` reads from its start.
function blocks_header(r: Reader): Result[gguf.Header, Error] {
  let bytes: u8[] = [];
  let want = HEAD;
  while want <= HEAD_LIMIT {
    let ended = false;
    while bytes.len() < want && !ended {
      let Ok(more) = r.read_chunk_bytes(PART) else {
        return Err(Blocks(gguf.TooShort));
      };
      ended = more.len() == 0;
      bytes = bytes.concat(more);
    }
    match gguf.header(bytes) {
      Ok(h) => {
        return Ok(h);
      },
      Err(gguf.TooShort) => {
        if ended {
          return Err(Blocks(gguf.TooShort));
        }
        want *= 2;
      },
      Err(e) => {
        return Err(Blocks(e));
      }
    }
  }
  Err(Blocks(gguf.Bad("length")))
}

// The next `count` bytes of `r`, which are data of the tensor `name`.
function block_part(r: Reader, count: i32, name: string): Result[u8[], Error] {
  let Some(bytes) = exactly(r, count) else {
    return Err(Blocks(gguf.Outside(name)));
  };
  Ok(bytes)
}

// Reads and drops `count` bytes before the tensor `name`.
function skip_far(r: Reader, count: i64, name: string): Result[(), Error] {
  let left = count;
  while left > 0i64 {
    let want = if left > PART as i64 { PART } else { left as i32 };
    block_part(r, want, name)?;
    left -= want as i64;
  }
  Ok(())
}

// The most values of a part of a tensor: a whole number of blocks of each
// type, whose bytes are fewer than `PART`.
const MOST: i32 = PART / 34 / 256 * 256;

// The values of the tensor `e`, which starts where `r` is.
function block_values(r: Reader, e: gguf.Entry): Result[f32[], Error] {
  let out = __alloc_f32(e.count);
  let done = 0;
  while done < e.count {
    let count = (e.count - done).min(MOST);
    let bytes = block_part(r, e.kind.size(count), e.name)?;
    out = gguf.fill(out, done, bytes, 0, count, e.kind);
    done += count;
  }
  Ok(out)
}

// The blocks of 8 bits for the values of the tensor `e`, which starts
// where `r` is. The values go through memory one part at a time.
function made_blocks(r: Reader, e: gguf.Entry): Result[u8[], Error] {
  let size = e.made_size();
  if size > 2147483647i64 {
    return Err(Blocks(gguf.BadShape(e.name)));
  }
  let out = __alloc_u8(size as i32);
  let done = 0;
  while done < e.count {
    let count = (e.count - done).min(MOST);
    let bytes = block_part(r, e.kind.size(count), e.name)?;
    out = gguf.fill_blocks(out, done / 32 * 34, bytes, 0, count, e.kind);
    done += count;
  }
  Ok(out)
}

// The tensors of the header `h` that `r` gives from the start of the
// file.
function blocks_from(r: Reader, h: gguf.Header): Result[safetensors.Tensors, Error] {
  let at = 0i64;
  let all: tensor.Tensor[] = [];
  let places: Map[string, i32] = Map { };
  for e in h.entries {
    places = places.insert(gguf.model_name(e.name), all.len());
    if e.size() > 0i64 {
      skip_far(r, e.start - at, e.name)?;
      at = e.start + e.size();
    }
    if e.keeps_blocks() {
      if e.size() > 2147483647i64 {
        return Err(Blocks(gguf.BadShape(e.name)));
      }
      all = all.append(e.kept(block_part(r, e.size() as i32, e.name)?));
    } else if e.makes_blocks() {
      all = all.append(tensor.of_blocks(e.shape, made_blocks(r, e)?));
    } else {
      all = all.append(tensor.of(e.shape, block_values(r, e)?));
    }
  }
  Ok(safetensors.Tensors { places: places, tensors: all })
}

// The tensors of the GGUF file at `path`, with the names of a checkpoint.
pub function load_blocks(path: string): Result[safetensors.Tensors, Error] {
  let Ok(first) = open_reader(path) else {
    return Err(CannotOpen(path));
  };
  let found = blocks_header(first);
  let _ = first.close();
  let h = found?;
  let Ok(r) = open_reader(path) else {
    return Err(CannotOpen(path));
  };
  let out = blocks_from(r, h);
  let _ = r.close();
  out
}
```

### `halve`

```fern
<<halve>>=
// Whether `halve` writes the tensor `e` as F16.
function halves(e: safetensors.Entry): bool {
  e.dtype.name() == "F32" && e.shape.len() == 2
}

// The header of the copy with the tensors `entries`, with its length.
function half_head(entries: safetensors.Entry[]): u8[] {
  let parts: string[] = [];
  let at = 0;
  for e in entries {
    let size = if halves(e) { 2 * e.count } else { e.size() };
    let extents: string[] = [];
    for extent in e.shape {
      extents = extents.append(extent.to_string());
    }
    let kind = if halves(e) { "F16" } else { e.dtype.name() };
    parts = parts.append(json.encode(json.JString(e.name)) + ":{\"dtype\":\"" + kind + "\",\"shape\":[" + extents.join(",") + "],\"data_offsets\":[" + at.to_string() + "," + (at + size).to_string() + "]}");
    at += size;
  }
  let text = "{" + parts.join(",") + "}";
  text += " ".repeat((8 - text.len() % 8) % 8);
  let n = text.len();
  let out: u8[] = [n as u8, (n >> 8) as u8, (n >> 16) as u8, (n >> 24) as u8, 0u8, 0u8, 0u8, 0u8];
  out.concat(text.as_bytes())
}

// Writes the values of the tensor `e` of the file `bytes` to `w`. False
// if a write fails.
function wrote(w: Writer, bytes: [u8], e: safetensors.Entry): bool {
  let width = e.dtype.width();
  let done = 0;
  while done < e.count {
    let count = (e.count - done).min(PART / width);
    let at = e.start + done * width;
    let ok = if halves(e) { w.write_bytes(__half_of(safetensors.fill(__alloc_f32(count), 0, bytes, at, count, e.dtype))).is_ok() } else { w.write_bytes(bytes[at:at + count * width]).is_ok() };
    if !ok {
      return false;
    }
    done += count;
  }
  true
}

// Writes the safetensors file at `from` to the file `to` with each matrix
// of F32 as F16.
pub function halve(from: string, to: string): Result[(), Error] {
  let mapped = unsafe { map_file_unchecked(from) };
  let Ok(file) = mapped else {
    return Err(CannotOpen(from));
  };
  let bytes = file.as_bytes();
  let h = format(safetensors.parse(bytes))?;
  let Ok(w) = open_writer(to) else {
    return Err(CannotWrite(to));
  };
  let ok = w.write_bytes(half_head(h.entries)).is_ok();
  for e in h.entries {
    ok = ok && wrote(w, bytes, e);
  }
  if w.close().is_err() || !ok {
    let _ = remove_file(to);
    return Err(CannotWrite(to));
  }
  Ok(())
}
```

### `checkpoint`

A checkpoint is what a program needs to give text to a language model and to read its answer: the model, the tokenizer, and the tokens that end an answer.

```fern
<<checkpoint>>=
// A language model with its tokenizer and its stop tokens.
pub struct Checkpoint { model: decoder.Model, words: tokenizer.Tokenizer, stops: i32[] }

function text_of(path: string): Result[string, Error] {
  let Ok(text) = read_file(path) else {
    return Err(CannotOpen(path));
  };
  Ok(text)
}

function config_of(dir: string): Result[decoder.Config, Error] {
  match decoder.config(text_of(dir + "/config.json")?) {
    Ok(c) => {
      return Ok(c);
    },
    Err(e) => {
      return Err(Config(e));
    }
  }
}

function words_of(dir: string): Result[tokenizer.Tokenizer, Error] {
  match tokenizer.parse(text_of(dir + "/tokenizer.json")?) {
    Ok(t) => {
      return Ok(t);
    },
    Err(e) => {
      return Err(Words(e));
    }
  }
}

function stops_of(dir: string): Result[i32[], Error] {
  match chat.stops(text_of(dir + "/generation_config.json")?) {
    Ok(ids) => {
      return Ok(ids);
    },
    Err(e) => {
      return Err(Stops(e));
    }
  }
}

// The checkpoint in the directory `dir`. The function reads the small
// files first, so a fault in one of them costs no read of the weights.
pub function open(dir: string): Result[Checkpoint, Error] {
  let config = config_of(dir)?;
  let words = words_of(dir)?;
  let stops = stops_of(dir)?;
  // The scores come from the embeddings, so the model does not use the
  // copy of them that a file can have for the output.
  let blocks = dir + "/model.gguf";
  let all = match open_reader(blocks) {
    Ok(r) => {
      let _ = r.close();
      load_blocks(blocks)?
    },
    Err(_) => load_without(dir + "/model.safetensors", ["lm_head.weight"])?,
  };
  match decoder.model(config, all) {
    Ok(model) => {
      return Ok(Checkpoint { model: model, words: words, stops: stops });
    },
    Err(e) => {
      return Err(Config(e));
    }
  }
}
```

### `start`

A program such as an assistant starts each prompt with the same long text. A model needs time to read that text, and the result is always the same. `save_start` writes the cache after that text to the file `start.cache` in the directory of the checkpoint. A program that starts later loads it with `saved_start` and `cache`, which takes less than one second.

The file has the size and the time of the file of the weights, so a cache of different weights is not used. A new file replaces the old file in one step.

```fern
<<start>>=
// The name of the file of `save_start`.
pub const START: string = "start.cache";

const START_KIND: i32 = 827740486;

// The numbers at the start of the file: its kind, the heads of the cache
// in all blocks, the numbers of a head, the size and the time of the file
// of the weights, and the number of the tokens.
const START_HEAD: i32 = 32;

function start_mark(dir: string, m: decoder.Model): Option[i32[]] {
  let found = match stat(dir + "/model.gguf") {
    Ok(s) => Some(s),
    Err(_) => match stat(dir + "/model.safetensors") {
      Ok(s) => Some(s),
      Err(_) => None,
    },
  };
  let Some(w) = found else {
    return None;
  };
  let c = m.config;
  Some([START_KIND, c.layers * c.kv_heads, c.head_dim, w.size as i32, (w.size >> 32i64) as i32, w.mtime as i32, (w.mtime >> 32i64) as i32])
}

function with_word(own out: u8[], n: i32): u8[] {
  out.append(n as u8).append((n >> 8) as u8).append((n >> 16) as u8).append((n >> 24) as u8)
}

function word_at(bytes: [u8], at: i32): i32 {
  bytes[at] as i32 | bytes[at + 1] as i32 << 8 | bytes[at + 2] as i32 << 16 | bytes[at + 3] as i32 << 24
}

// Writes the first `count` places of each head of `values`.
function wrote_heads(w: Writer, values: [f32], heads: i32, limit: i32, dim: i32, count: i32): bool {
  for head in 0..heads {
    let from = head * limit * dim;
    let out: u8[] = [];
    for i in from..from + count * dim {
      out = with_word(out, f32_bits(values[i]));
    }
    if w.write_bytes(out).is_err() {
      return false;
    }
  }
  true
}

// Writes the first tokens of the cache `c` of the model of the directory
// `dir` to its file. `tokens` are those tokens. The result is false when
// the system does not take the file.
pub function save_start(dir: string, m: decoder.Model, c: decoder.Cache, tokens: [i32]): bool {
  let count = tokens.len();
  let Some(mark) = start_mark(dir, m) else {
    return false;
  };
  if count < 1 || count > c.used || start_bytes(m, count) > 2147483647i64 {
    return false;
  }
  let part = dir + "/" + START + ".part";
  let Ok(w) = open_writer(part) else {
    return false;
  };
  let head: u8[] = [];
  for n in mark {
    head = with_word(head, n);
  }
  head = with_word(head, count);
  for id in tokens {
    head = with_word(head, id);
  }
  let heads = m.config.layers * m.config.kv_heads;
  let dim = m.config.head_dim;
  let ok = w.write_bytes(head).is_ok() && wrote_heads(w, c.keys, heads, c.limit, dim, count) && wrote_heads(w, c.values, heads, c.limit, dim, count) && w.fsync().is_ok();
  if w.close().is_err() || !ok || rename(part, dir + "/" + START).is_err() {
    let _ = remove_file(part);
    return false;
  }
  true
}

function start_bytes(m: decoder.Model, count: i32): i64 {
  let c = m.config;
  START_HEAD as i64 + 4i64 * (count as i64) + 8i64 * (count as i64) * ((c.layers * c.kv_heads) as i64) * (c.head_dim as i64)
}

// The file of `save_start`, which the program maps, and its tokens.
pub struct Start { file: string, tokens: i32[] }

// The file of `save_start` in the directory `dir`, when it is for the
// model `m` of that directory.
pub function saved_start(dir: string, m: decoder.Model): Option[Start] {
  let Some(mark) = start_mark(dir, m) else {
    return None;
  };
  let mapped = unsafe { map_file_unchecked(dir + "/" + START) };
  let Ok(file) = mapped else {
    return None;
  };
  let bytes = file.as_bytes();
  if bytes.len() < START_HEAD {
    return None;
  }
  for i in 0..mark.len() {
    if word_at(bytes, 4 * i) != mark[i] {
      return None;
    }
  }
  let count = word_at(bytes, START_HEAD - 4);
  if count < 1 || start_bytes(m, count) != bytes.len() as i64 {
    return None;
  }
  let tokens: i32[] = [];
  for i in 0..count {
    tokens = tokens.append(word_at(bytes, START_HEAD + 4 * i));
  }
  Some(Start { file: file, tokens: tokens })
}

// A cache of the model `m` for `limit` tokens at most that has the first
// `keep` tokens of the file.
pub function (s: Start) cache(m: decoder.Model, limit: i32, keep: i32): Result[decoder.Cache, decoder.Error] {
  let count = s.tokens.len();
  if keep > count || keep > limit {
    return Err(decoder.BadLimit(limit));
  }
  let to = m.cache(limit)?;
  let bytes = s.file.as_bytes();
  let dim = m.config.head_dim;
  let heads = m.config.layers * m.config.kv_heads;
  let keys = to.keys;
  let values = to.values;
  let first = START_HEAD + 4 * count;
  let second = first + 4 * heads * count * dim;
  for head in 0..heads {
    let at = head * limit * dim;
    let from = 4 * head * count * dim;
    for i in 0..keep * dim {
      keys = keys.with(at + i, f32_from_bits(word_at(bytes, first + from + 4 * i)));
      values = values.with(at + i, f32_from_bits(word_at(bytes, second + from + 4 * i)));
    }
  }
  Ok(decoder.Cache { limit: limit, used: keep, keys: keys, values: values, shows: decoder.no_picture() })
}
```

### `viewer`

A viewer is a checkpoint of a language model that also reads pictures, with the encoder of the pictures.

```fern
<<viewer>>=
// The encoder of the pictures of a model: `Square` for an Idefics3
// checkpoint, and `Scene` for a Qwen3-VL checkpoint.
pub enum Eyes { Square(picture.Model), Scene(scene.Model) }

// The most pixels of a picture that a `Scene` encoder reads. Its time
// grows faster than the number of pixels.
pub const MOST_PIXELS: i32 = 262144;

// The token that a row of a picture replaces.
pub function (e: Eyes) mark(): i32 {
  match e {
    Square(m) => m.config.mark,
    Scene(m) => m.config.mark,
  }
}

// The number of values in a row for the language model.
function (e: Eyes) width(): i32 {
  match e {
    Square(m) => m.config.out,
    Scene(m) => m.config.out,
  }
}

// What the language model reads for the picture of the PNG or JPEG file
// `data`. The rows of a `Square` encoder have the positions of tokens, so
// its view has 0 for `high`.
pub function (e: Eyes) view(data: [u8]): Result[scene.View, picture.Error] {
  match e {
    Square(m) => {
      return Ok(scene.View { high: 0, wide: 0, rows: m.rows(picture.square(data, m.config.image)?)?, more: [] });
    },
    Scene(m) => {
      return m.view(m.config.fitted(data, MOST_PIXELS)?);
    }
  }
}

// The text of a conversation about one picture, for the model of the
// encoder: the turns `earlier`, then `question`.
pub function (e: Eyes) asked(earlier: [picture.Turn], question: string): string {
  match e {
    Square(_) => picture.asked(earlier, question),
    Scene(_) => scene.asked(earlier, question),
  }
}

// The text `text` of `asked` with one mark for each row of `v`.
pub function (e: Eyes) shown(text: string, v: scene.View): string {
  let count = v.rows.len() / e.width();
  match e {
    Square(_) => picture.shown(text, count),
    Scene(_) => scene.shown(text, count),
  }
}

// A language model that reads pictures: `eyes` gives the rows of a
// picture, and `words.model` reads them between the rows of its tokens.
pub struct Viewer { words: Checkpoint, eyes: Eyes }

function seen[T](r: Result[T, picture.Error]): Result[T, Error] {
  match r {
    Ok(v) => {
      return Ok(v);
    },
    Err(e) => {
      return Err(Eyes(e));
    }
  }
}

// The configuration of an encoder.
enum Sizes { OfSquare(picture.Config), OfScene(scene.Config) }

// The configuration of the encoder in the `config.json` file `text`.
function sizes_of(text: string): Result[Sizes, picture.Error] {
  match scene.config(text) {
    Ok(c) => {
      return Ok(OfScene(c));
    },
    Err(picture.Unsupported("model_type", _)) => {
      return Ok(OfSquare(picture.config(text)?));
    },
    Err(e) => {
      return Err(e);
    }
  }
}

function eyes_of(sizes: Sizes, all: safetensors.Tensors): Result[Eyes, picture.Error] {
  match sizes {
    OfSquare(c) => {
      return Ok(Square(picture.model(c, all)?));
    },
    OfScene(c) => {
      return Ok(Scene(scene.model(c, all)?));
    }
  }
}

function viewer_of(words: tokenizer.Tokenizer, stops: i32[], model: Result[decoder.Model, decoder.Error], eyes: Eyes): Result[Viewer, Error] {
  match model {
    Ok(model) => {
      return Ok(Viewer { words: Checkpoint { model: model, words: words, stops: stops }, eyes: eyes });
    },
    Err(e) => {
      return Err(Config(e));
    }
  }
}

// The encoder and the language model of the weights in the directory
// `dir`: `model.safetensors`, or `eyes.gguf` and `model.gguf`.
function weights_of(dir: string, sizes: Sizes, config: decoder.Config): Result[(Eyes, Result[decoder.Model, decoder.Error]), Error] {
  if let Ok(r) = open_reader(dir + "/eyes.gguf") {
    let _ = r.close();
    let eyes = seen(eyes_of(sizes, load_blocks(dir + "/eyes.gguf")?))?;
    return Ok((eyes, decoder.model(config, load_blocks(dir + "/model.gguf")?)));
  }
  let all = load(dir + "/model.safetensors")?;
  let eyes = seen(eyes_of(sizes, all))?;
  let from = match eyes {
    Square(_) => "model.text_model.",
    Scene(_) => "model.language_model.",
  };
  Ok((eyes, decoder.model_at(config, all, from, "lm_head.weight")))
}

// The viewer in the directory `dir`, which has the files of an Idefics3
// or of a Qwen3-VL checkpoint. The function reads the small files first.
pub function open_viewer(dir: string): Result[Viewer, Error] {
  let text = text_of(dir + "/config.json")?;
  let sizes = seen(sizes_of(text))?;
  let config = seen(picture.words_config(text))?;
  let words = words_of(dir)?;
  let stops = stops_of(dir)?;
  let (eyes, model) = weights_of(dir, sizes, config)?;
  viewer_of(words, stops, model, eyes)
}
```

### `finder`

```fern
<<finder>>=
// A model that compares pictures with words, and the tokenizer of its
// texts.
pub struct Finder { model: clip.Model, words: tokenizer.Tokenizer }

// The finder in the directory `dir`, which has the files of a CLIP
// checkpoint. The function reads the small files first.
pub function open_finder(dir: string): Result[Finder, Error] {
  let config = seen(clip.config(text_of(dir + "/config.json")?))?;
  let words = words_of(dir)?;
  let model = seen(clip.model(config, map(dir + "/model.safetensors")?))?;
  Ok(Finder { model: model.in_blocks(), words: words })
}

// The row of `text`. The product of it with the row of a picture is larger
// for a picture that agrees with the text.
pub function (f: Finder) text(text: string): Result[f32[], Error] {
  seen(f.model.words(seen(f.model.config.tokens(f.words, text))?))
}

// The row of the PNG or JPEG file `data`.
pub function (f: Finder) picture(data: [u8]): Result[f32[], Error] {
  seen(f.model.picture(seen(clip.square(data, f.model.config.image))?))
}
```
