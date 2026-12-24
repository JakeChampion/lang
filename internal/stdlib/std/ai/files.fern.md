# The files of a model

This module loads the files of a model: the tensors of a safetensors file, and the checkpoint of a language model in a directory.

## Model

`load` opens the file and reads it in order, one part of 1 MiB at a time. It converts each part to 32-bit floats. Thus the process does not hold the bytes of the file and the values of the tensors together. A matrix of BF16 stays as the bytes of the file, as `safetensors.tensors` keeps it, with no conversion.

`map` maps the file. A matrix of F32 keeps its values in the file, so `map` reads only the header and the small tensors. The process then holds no copy of such a matrix. The time of the call does not go up with the size of the matrices. An engine that cannot map a file reads it.

`open` loads a language model from a directory with the files of a Hugging Face checkpoint: `config.json`, `tokenizer.json`, `generation_config.json` and `model.safetensors`. It does not check the sums of the files.

The other modules of `std/ai` do not open files, so a program with no file system can use them. This module is the one that needs the file system.

## Contracts

`map` returns the errors of `load`. The program must not change the file while it uses a tensor of `map`: the values of such a tensor are the bytes of the file at each read.

`load` returns `CannotOpen` for a path that the program cannot open. For a file that is not a correct safetensors file, it returns `Format` with the error of `std/ai/safetensors`.

`open` returns `CannotOpen` for a file that is not there, and `Config`, `Words` or `Stops` with the error of the module that reads the file.

A file that becomes shorter during the read gives `Truncated` with the name of the tensor. `load` does not read bytes that a file gets after its last tensor.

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

<<checkpoint>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module loads the files of a model: the tensors of a safetensors
// file, and the checkpoint of a language model in a directory.
```

### `dependencies`

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "std/ai/chat";
import "std/ai/decoder";
import "std/ai/safetensors";
import "std/ai/tensor";
import "std/ai/tokenizer";
```

### `errors`

```fern
<<errors>>=
pub enum Error {
  // The program cannot open the file at the path of the string.
  CannotOpen(string),
  // The file is not a correct safetensors file.
  Format(safetensors.Error),
  // The configuration or the weights are not a model that `decoder` supports.
  Config(decoder.Error),
  // The tokenizer is not one that `tokenizer` supports.
  Words(tokenizer.Error),
  // The generation configuration does not give the stop tokens.
  Stops(chat.Error),
}

pub function (e: Error) message(): string {
  match (e) {
    CannotOpen(path) => {
      return "files: the program cannot open " + path;
    },
    Format(inner) => {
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
    }
  }
}

pub function (e: Error) to_string(): string {
  return e.message();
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
  while (out.len() < count) {
    let Ok(more) = r.read_chunk_bytes(count - out.len()) else {
      return None;
    };
    if (more.len() == 0) {
      return None;
    }
    out = if (out.len() == 0) { more } else { out.concat(more) };
  }
  return Some(out);
}

// The next `count` bytes of `r`, which are data of the tensor `name`.
function part(r: Reader, count: i32, name: string): Result[u8[], Error] {
  let Some(bytes) = exactly(r, count) else {
    return Err(Format(safetensors.Truncated(name)));
  };
  return Ok(bytes);
}

// Reads and drops `count` bytes.
function skip(r: Reader, count: i32, name: string): Result[void, Error] {
  let left = count;
  while (left > 0) {
    let want = left.min(PART);
    part(r, want, name)?;
    left -= want;
  }
  return Ok(());
}
```

### `load`

```fern
<<load>>=
function format[T](r: Result[T, safetensors.Error]): Result[T, Error] {
  match (r) {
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
  return Ok((format(safetensors.header(head))?, 8 + size));
}

// The values of the tensor `e`, which starts where `r` is.
function values_from(r: Reader, e: safetensors.Entry): Result[f32[], Error] {
  let out = __alloc_f32(e.count);
  let done = 0;
  while (done < e.count) {
    let count = (e.count - done).min(PART / e.dtype.width());
    let bytes = part(r, count * e.dtype.width(), e.name)?;
    out = safetensors.fill(out, done, bytes, 0, count, e.dtype);
    done += count;
  }
  return Ok(out);
}

function tensors_from(r: Reader): Result[safetensors.Tensors, Error] {
  let (h, data) = header_from(r)?;
  // The index in the file of the next byte that `r` gives. The entries are
  // in the order of their data.
  let at = data;
  let all: tensor.Tensor[] = [];
  for e in h.entries {
    if (e.size() > 0) {
      skip(r, e.start - at, e.name)?;
      at = e.start + e.size();
    }
    if (e.keeps_half()) {
      all = all.append(tensor.of_half(e.shape, part(r, e.size(), e.name)?));
    } else {
      all = all.append(tensor.of(e.shape, values_from(r, e)?));
    }
  }
  return Ok(safetensors.Tensors { places: h.places, tensors: all });
}

// The tensors of the safetensors file at `path`, which the program maps.
// A matrix of F32 keeps its values in the file, so the call reads only
// the header and the small tensors.
pub function map(path: string): Result[safetensors.Tensors, Error] {
  let mapped = unsafe { map_file_unchecked(path) };
  let Ok(file) = mapped else {
    return Err(CannotOpen(path));
  };
  return format(safetensors.tensors_in(file));
}

// The tensors of the safetensors file at `path`.
pub function load(path: string): Result[safetensors.Tensors, Error] {
  let Ok(r) = open_reader(path) else {
    return Err(CannotOpen(path));
  };
  let out = tensors_from(r);
  r.close();
  return out;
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
  return Ok(text);
}

function config_of(dir: string): Result[decoder.Config, Error] {
  match (decoder.config(text_of(dir + "/config.json")?)) {
    Ok(c) => {
      return Ok(c);
    },
    Err(e) => {
      return Err(Config(e));
    }
  }
}

function words_of(dir: string): Result[tokenizer.Tokenizer, Error] {
  match (tokenizer.parse(text_of(dir + "/tokenizer.json")?)) {
    Ok(t) => {
      return Ok(t);
    },
    Err(e) => {
      return Err(Words(e));
    }
  }
}

function stops_of(dir: string): Result[i32[], Error] {
  match (chat.stops(text_of(dir + "/generation_config.json")?)) {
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
  match (decoder.model(config, load(dir + "/model.safetensors")?)) {
    Ok(model) => {
      return Ok(Checkpoint { model: model, words: words, stops: stops });
    },
    Err(e) => {
      return Err(Config(e));
    }
  }
}
```
