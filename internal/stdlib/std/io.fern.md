# Reader and input helpers

This module provides methods for readers and writers.

## Model

The helpers collect reader input into owned bytes or text. File and standard-input helpers share that result-based I/O interface.

Import `std/io/traits` to write generic byte readers and writers. Its `Read` and `Write` traits support file handles, buffered I/O, and memory-backed streams and writers.

## Contracts

A line read distinguishes end of input from an empty line. An I/O failure remains an error instead of ordinary end of input.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 function read_all_buffer(r: Reader): Result[usize, IoError]>>

<<4 pub function read_all_bytes(r: Reader): Result[u8[], IoError]>>

<<5 function read_stdin_buffer(): Result[usize, IoError]>>

<<6 pub function read_all_stdin_bytes(): Result[u8[], IoError]>>

<<6a pub function read_up_to(r: Reader, n: i32): Result[u8[], IoError]>>

<<7 pub function temp_file(prefix: string): Result[TempFile, IoError]>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module provides methods for readers and writers.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "std/utf8" as utf8;
```

### `3 function read_all_buffer(r: Reader): Result[usize, IoError]`

```fern
<<3 function read_all_buffer(r: Reader): Result[usize, IoError]>>=
function read_all_buffer(r: Reader): Result[usize, IoError] {
  let b = buf_new(4096);
  while (true) {
    match (r.read_chunk_bytes(4096)) {
      Ok(chunk) => {
        if (chunk.len() == 0) {
          return Ok(b);
        }
        buf_push_bytes_range(b, chunk, 0, chunk.len());
      },
      Err(e) => {
        buf_free(b);
        return Err(e);
      }
    }
  }
}
```

### `4 pub function read_all_bytes(r: Reader): Result[u8[], IoError]`

```fern
<<4 pub function read_all_bytes(r: Reader): Result[u8[], IoError]>>=
pub function read_all_bytes(r: Reader): Result[u8[], IoError] {
  match (read_all_buffer(r)) {
    Err(e) => {
      return Err(e);
    },
    Ok(b) => {
      let bytes = buf_take_bytes(b);
      buf_free(b);
      return Ok(bytes);
    }
  }
}
```

### `5 function read_stdin_buffer(): Result[usize, IoError]`

```fern
<<5 function read_stdin_buffer(): Result[usize, IoError]>>=
function read_stdin_buffer(): Result[usize, IoError] {
  let r = stdin();
  let result = read_all_buffer(r);
  let closed = r.close();
  match (result) {
    Err(e) => {
      return Err(e);
    },
    Ok(b) => {
      match (closed) {
        Err(e) => {
          buf_free(b);
          return Err(e);
        },
        Ok(_) => {
          return Ok(b);
        }
      }
    }
  }
}
```

### `6 pub function read_all_stdin_bytes(): Result[u8[], IoError]`

```fern
<<6 pub function read_all_stdin_bytes(): Result[u8[], IoError]>>=
pub function read_all_stdin_bytes(): Result[u8[], IoError] {
  match (read_stdin_buffer()) {
    Err(e) => {
      return Err(e);
    },
    Ok(b) => {
      let bytes = buf_take_bytes(b);
      buf_free(b);
      return Ok(bytes);
    }
  }
}

pub function read_input_bytes(path: string): Result[u8[], IoError] {
  if (path == "-" || path == "") {
    return read_all_stdin_bytes();
  }
  return read_file_bytes(path);
}

pub function read_line(r: Reader): Result[Option[string], IoError] {
  let b = buf_new(128);
  let more = true;
  while (more) {
    match (r.read_chunk_bytes(1)) {
      Ok(byte) => {
        if (byte.len() == 0) {
          more = false;
        } else {
          buf_push_byte(b, byte[0] as i32);
          more = byte[0] != 10;
        }
      },
      Err(e) => {
        buf_free(b);
        return Err(e);
      }
    }
  }
  if (buf_len(b) == 0) {
    buf_free(b);
    return Ok(None);
  }
  let bytes = buf_take_bytes(b);
  buf_free(b);
  match (utf8.from_bytes(bytes)) {
    Ok(line) => {
      return Ok(Some(line));
    },
    Err(_) => {
      return Err(InvalidUtf8(""));
    }
  }
}

pub function read_all_stdin(): Result[string, IoError] {
  match (read_stdin_buffer()) {
    Err(e) => {
      return Err(e);
    },
    Ok(b) => {
      let bytes = buf_take_bytes(b);
      buf_free(b);
      match (utf8.from_bytes(bytes)) {
        Ok(text) => {
          return Ok(text);
        },
        Err(_) => {
          return Err(InvalidUtf8("stdin"));
        }
      }
    }
  }
}

pub function read_input(path: string): Result[string, IoError] {
  if (path == "-" || path == "") {
    return read_all_stdin();
  }
  return read_file(path);
}
```

### `6a pub function read_up_to(r: Reader, n: i32): Result[u8[], IoError]`

A read of a pipe or a socket can return fewer bytes than it asks for. Such a read allocates all of the request and then copies what it got. Use the first short read to size subsequent requests. When tiny requests fill, grow them up to 4096 bytes so that a short prefix does not force one read per byte for the rest of the input. Allocate the buffer of `n` bytes when a second read contributes data.

```fern
<<6a pub function read_up_to(r: Reader, n: i32): Result[u8[], IoError]>>=
/// Reads `n` bytes, or fewer when the input ends first.
pub function read_up_to(r: Reader, n: i32): Result[u8[], IoError] {
  if (n <= 0) {
    return Ok([]);
  }
  let first = r.read_chunk_bytes(n)?;
  let got = first.len();
  if (got == n || got == 0) {
    return Ok(first);
  }
  let part = got;
  let out = first;
  while (got < n) {
    let chunk = r.read_chunk_bytes(if (n - got < part) { n - got } else { part })?;
    if (chunk.len() == 0) {
      return Ok(out.truncate(got));
    }
    if (out.len() < n) {
      out = __bytes_into(__alloc_u8(n), 0, out, 0, got);
    }
    out = __bytes_into(out, got, chunk, 0, chunk.len());
    got += chunk.len();
    if (part < 4096) {
      part = chunk.len() * 2;
      if (part > 4096) {
        part = 4096;
      }
    }
  }
  return Ok(out);
}
```

### `7 pub function temp_file(prefix: string): Result[TempFile, IoError]`

A temporary file is created exclusively, with mode 0600, under a name that carries 16 hexadecimal digits of kernel entropy. The call skips a name that already exists as a file or as a symbolic link. A prepared link at a guessed name therefore cannot redirect the write. The prefix must not contain a path separator. The file goes where `temp_dir` puts a directory: under `TMPDIR` or `/tmp` on a native target, and in the directory that the host gives the program on wasm.

```fern
<<7 pub function temp_file(prefix: string): Result[TempFile, IoError]>>=
pub struct TempFile { path: string, file: Writer }

function __has_separator(prefix: string): boolean {
  for b in prefix.bytes() {
    if (b == 47 as u8) {
      return true;
    }
  }
  return false;
}

// temp_file_in is temp_file with its directory given as a handle. The open is
// relative to the handle, so no path of the directory resolves a second time.
// The path of the result is the name of the entry in that directory.
pub function temp_file_in(dir: Dir, prefix: string): Result[TempFile, IoError] {
  if (__has_separator(prefix)) {
    return Err(Other(prefix, "Invalid argument", 22));
  }
  let tries = 0;
  while (tries < 64) {
    let name = prefix + "-" + __hex_name(random_bytes(8));
    // Bit 1 creates the file, bit 4 refuses a name that exists, and bit 1024
    // gives the new file mode 0600.
    match (dir.open_writer_with(name, 1029)) {
      Ok(w) => {
        return Ok(TempFile { path: name, file: w });
      },
      Err(e) => {
        match (e) {
          AlreadyExists(_) => {},
          _ => {
            return Err(e);
          }
        }
      }
    }
    tries += 1;
  }
  return Err(AlreadyExists(prefix));
}

pub function temp_file(prefix: string): Result[TempFile, IoError] {
  if (__has_separator(prefix)) {
    return Err(Other(prefix, "Invalid argument", 22));
  }
  let tries = 0;
  while (tries < 64) {
    let path = temp_root() + prefix + "-" + __hex_name(random_bytes(8));
    match (open_exclusive(path)) {
      Ok(w) => {
        return Ok(TempFile { path: path, file: w });
      },
      Err(e) => {
        match (e) {
          AlreadyExists(_) => {},
          _ => {
            return Err(e);
          }
        }
      }
    }
    tries += 1;
  }
  return Err(AlreadyExists(prefix));
}

// The directory part of a temporary name, with its trailing separator: the
// rule the runtime applies for temp_dir. TMPDIR names the root when it is an
// absolute path with more than the leading separator, and one trailing
// separator is dropped. Anything else is /tmp. On wasm the name is relative to
// the directory that the host gives the program, which is all that it can
// reach.
function temp_root(): string {
  if (target_arch() == "wasm32") {
    return "";
  }
  match (env("TMPDIR")) {
    Some(v) => {
      let n = v.len();
      if (n > 1 && v[n - 1] == 47 as u8) {
        n -= 1;
      }
      if (n > 1 && v[0] == 47 as u8) {
        return slice_unchecked(v, 0, n) + "/";
      }
      return "/tmp/";
    },
    None => {
      return "/tmp/";
    }
  }
}

function __hex_name(bytes: u8[]): string {
  let out: u8[] = [];
  for b in bytes {
    let v = b as i32;
    out = out.append(__hex_digit(v >> 4));
    out = out.append(__hex_digit(v & 15));
  }
  match (utf8.from_bytes(out)) {
    Ok(text) => {
      return text;
    },
    Err(_) => {
      return "";
    }
  }
}

function __hex_digit(d: i32): u8 {
  if (d < 10) {
    return (48 + d) as u8;
  }
  return (87 + d) as u8;
}
```
