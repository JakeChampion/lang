# Model installation

This module puts the files of a model in a directory and checks them with their sizes and their SHA-256 sums.

## Model

A `Manifest` names a model: its name, the revision of its source, its licence, and each file with its size and its SHA-256. The manifest is the only source of truth. A file that does not agree with it does not stay in the directory.

An install writes the bytes to a name that ends in `.part`, and it computes the sum during the write. When the size and the sum agree with the manifest, it renames the file. When they do not, it removes the `.part` file.

The directory has a record, the file `installed.sha256`. It has one line for each file that an install put there: the SHA-256 of the file, two spaces, and its name. A file is installed only when its line agrees with the manifest. Thus a file of a different revision is not installed, also when it has the size of the manifest.

There are three sources. `copy` takes each file from a second directory. `put` takes one named file from a `Reader`, and `put_bytes` from bytes in memory. `take` takes bytes with no name: their sum tells which file of the model they are.

## Contracts

An install reads its source in parts of 1 MiB. It allocates no memory in proportion to the size of the file. `put_bytes` does not copy the bytes that the caller has.

`installed` is true when each file of the manifest is in the directory with its size and with its line in the record. It reads the record and no file of the model. `missing` gives the files that are not there, with the same check. `verify` reads each file and compares its sum. When each sum agrees, it writes the record.

`adopt` is for a directory that got its files before the record was kept. It reads each file that has the size of the manifest and no line in the record. It records the file when its sum agrees, and it removes the file when its sum does not. Thus no file is read two times.

Each install removes the `.part` files that an earlier install left. An install over a good file replaces it with the same bytes.

The module does not get a file from a network.

## Executable example

```fern test name=std-ai-install-example
import "std/ai/install";

function main(): i32 {
  // The SHA-256 of "abc".
  let weights = install.File { name: "model.bin", size: 3, sha256: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" };
  let m = install.Manifest { model: "example", revision: "1", licence: "MIT", files: [weights] };
  if (m.installed("/an/absent/directory")) { return 1; }
  if (m.file("model.bin").is_none() || m.file("other").is_some()) { return 2; }
  if (install.WrongFile("model.bin").message() != "install: model.bin is not the file of the model") { return 3; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<manifest and error>>

<<checks>>

<<writes>>

<<installs>>

<<removal>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module puts the files of a model in a directory and checks them
// with their sizes and their SHA-256 sums.
```

### `dependencies`

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "std/crypto";
import "std/hex";
import "std/option";
import "std/result";
```

### `manifest and error`

```fern
<<manifest and error>>=
// One file of a model. `sha256` is in lowercase hexadecimal.
pub struct File { name: string, size: i64, sha256: string }

// A model: its name, the revision of its source, its licence and its
// files.
pub struct Manifest { model: string, revision: string, licence: string, files: File[] }

// Why an install or a check stopped. A name is the name of a file of the
// manifest. It is empty when the bytes have no name yet.
pub enum Error {
  // The directory cannot be made.
  NoDirectory(string),
  // The source or the directory does not have this file.
  NoFile(string),
  // The bytes do not have the size and the sum of this file.
  WrongFile(string),
  // The bytes are no file of the manifest.
  Unknown,
  // The source cannot be read to its end.
  CannotRead(string),
  // The file cannot be written.
  CannotWrite(string),
}

pub function (e: Error) message(): string {
  match (e) {
    NoDirectory(dir) => {
      return "install: the directory " + dir + " cannot be made";
    },
    NoFile(name) => {
      return "install: there is no file " + name;
    },
    WrongFile(name) => {
      return "install: " + name + " is not the file of the model";
    },
    Unknown => {
      return "install: the bytes are no file of the model";
    },
    CannotRead(name) => {
      return "install: the source of " + name + " cannot be read";
    },
    CannotWrite(name) => {
      return "install: " + name + " cannot be written";
    }
  }
}

pub function (e: Error) to_string(): string {
  return e.message();
}

impl error.Error for Error {}

impl cmp.Display for Error {}

// The file `name` of the manifest.
pub function (m: Manifest) file(name: string): Option[File] {
  for f in m.files {
    if (f.name == name) {
      return Some(f);
    }
  }
  return None;
}
```

### `checks`

```fern
<<checks>>=
const CHUNK: i32 = 1048576;

// The name of the bytes that `take` writes before it knows their file.
const TAKEN: string = "import";

// The name of the record of the installed files.
const RECORD: string = "installed.sha256";

function path_of(dir: string, name: string): string {
  return dir + "/" + name;
}

function part_of(dir: string, name: string): string {
  return dir + "/" + name + ".part";
}

// The line of the file `f` in the record.
function line_of(f: File): string {
  return f.sha256 + "  " + f.name;
}

// The lines of the record of the directory `dir`. There are none when the
// directory has no record.
function recorded(dir: string): string[] {
  let Ok(text) = read_file(path_of(dir, RECORD)) else {
    return [];
  };
  let out: string[] = [];
  for line in text.split("\n") {
    if (line != "") {
      out = out.append(line);
    }
  }
  return out;
}

// The lines `lines` without the line of each file of `files`.
function without(lines: string[], files: File[]): string[] {
  let out: string[] = [];
  for line in lines {
    let theirs = false;
    for f in files {
      theirs = theirs || line.ends_with("  " + f.name);
    }
    if (!theirs) {
      out = out.append(line);
    }
  }
  return out;
}

// Writes the lines `lines` as the record of the directory `dir`. A
// directory with no line has no record.
function record(dir: string, lines: string[]): boolean {
  let path = path_of(dir, RECORD);
  if (lines.len() == 0) {
    return stat(path).is_err() || remove_file(path).is_ok();
  }
  let part = part_of(dir, RECORD);
  if (write_file(part, lines.join("\n") + "\n").is_ok() && rename(part, path).is_ok()) {
    return true;
  }
  let _ = remove_file(part);
  return false;
}

// Writes the line of each file of `files` in the record of `dir`.
function note(dir: string, files: File[]): boolean {
  let lines = without(recorded(dir), files);
  for f in files {
    lines = lines.append(line_of(f));
  }
  return record(dir, lines);
}

// True if the file `f` is in the directory `dir` with its size.
function sized(dir: string, f: File): boolean {
  return match (stat(path_of(dir, f.name))) {
    Ok(st) => st.is_file && st.size == f.size,
    Err(_) => false,
  };
}

// True if each file of the manifest is in the directory `dir` with its
// size and with its line in the record. No file of the model is read.
pub function (m: Manifest) installed(dir: string): boolean {
  return dir != "" && m.missing(dir).len() == 0;
}

// The files of the manifest that are not in the directory `dir` with
// their size and with their line in the record, in the sequence of the
// manifest. No file of the model is read.
pub function (m: Manifest) missing(dir: string): File[] {
  let lines = recorded(dir);
  let out: File[] = [];
  for f in m.files {
    if (!sized(dir, f) || !lines.contains(line_of(f))) {
      out = out.append(f);
    }
  }
  return out;
}

// The number of bytes of `r` to its end, and their SHA-256. None if a
// read fails.
function summed(r: Reader): Option[(i64, string)] {
  let sum = crypto.sha256_new();
  let size = 0i64;
  while (true) {
    let Ok(chunk) = r.read_chunk_bytes(CHUNK) else {
      return None;
    };
    if (chunk.len() == 0) {
      break;
    }
    sum = sum.update(chunk);
    size += chunk.len() as i64;
  }
  return Some((size, hex.encode(sum.finish())));
}

// Reads the file `f` in the directory `dir` and compares its size and
// its sum.
function agrees(dir: string, f: File): Result[void, Error] {
  let Ok(r) = open_reader(path_of(dir, f.name)) else {
    return Err(NoFile(f.name));
  };
  let got = summed(r);
  let _ = r.close();
  let Some((size, sum)) = got else {
    return Err(CannotRead(f.name));
  };
  if (size != f.size || sum != f.sha256) {
    return Err(WrongFile(f.name));
  }
  return Ok(());
}

// Reads each file of the manifest in the directory `dir` and compares
// its size and its sum. When each file agrees, it writes their lines in
// the record.
pub function (m: Manifest) verify(dir: string): Result[void, Error] {
  for f in m.files {
    agrees(dir, f)?;
  }
  if (!note(dir, m.files)) {
    return Err(CannotWrite(RECORD));
  }
  return Ok(());
}

// Reads each file of the manifest that is in the directory `dir` with its
// size and with no line in the record. It records the file when its sum
// agrees, and it removes the file when its sum does not. True if each file
// of the manifest is then installed.
pub function (m: Manifest) adopt(dir: string): boolean {
  if (dir == "") {
    return false;
  }
  let lines = recorded(dir);
  let good: File[] = [];
  for f in m.files {
    if (sized(dir, f) && !lines.contains(line_of(f))) {
      match (agrees(dir, f)) {
        Ok(_) => {
          good = good.append(f);
        },
        Err(WrongFile(_)) => {
          let _ = remove_file(path_of(dir, f.name));
        },
        Err(_) => {}
      }
    }
  }
  if (good.len() > 0) {
    let _ = note(dir, good);
  }
  return m.installed(dir);
}
```

### `writes`

```fern
<<writes>>=
// Removes the `.part` files that an earlier install left in `dir`.
function (m: Manifest) clean(dir: string): void {
  let _ = remove_file(part_of(dir, TAKEN));
  let _ = remove_file(part_of(dir, RECORD));
  for f in m.files {
    let _ = remove_file(part_of(dir, f.name));
  }
}

function (m: Manifest) ready(dir: string): Result[void, Error] {
  if (create_dir_all(dir).is_err()) {
    return Err(NoDirectory(dir));
  }
  m.clean(dir);
  return Ok(());
}

// Writes the bytes of `r` to the file `part`, and gives their number and
// their SHA-256. `name` is the name for an error.
function drained(r: Reader, part: string, name: string): Result[(i64, string), Error] {
  let Ok(w) = open_writer(part) else {
    return Err(CannotWrite(name));
  };
  let sum = crypto.sha256_new();
  let size = 0i64;
  let why: Option[Error] = None;
  while (true) {
    let Ok(chunk) = r.read_chunk_bytes(CHUNK) else {
      why = Some(CannotRead(name));
      break;
    };
    if (chunk.len() == 0) {
      break;
    }
    sum = sum.update(chunk);
    size += chunk.len() as i64;
    if (w.write_bytes(chunk).is_err()) {
      why = Some(CannotWrite(name));
      break;
    }
  }
  let closed = w.close().is_ok();
  match (why) {
    Some(e) => {
      return Err(e);
    },
    None => {}
  }
  if (!closed) {
    return Err(CannotWrite(name));
  }
  return Ok((size, hex.encode(sum.finish())));
}

// Gives the file `part` the name of the file `f` in `dir`, and writes the
// line of `f` in the record.
function settled(dir: string, part: string, f: File): Result[void, Error] {
  if (rename(part, path_of(dir, f.name)).is_err()) {
    let _ = remove_file(part);
    return Err(CannotWrite(f.name));
  }
  if (!note(dir, [f])) {
    return Err(CannotWrite(f.name));
  }
  return Ok(());
}
```

### `installs`

```fern
<<installs>>=
// The file `f` from the bytes of `r`, in the directory `dir`.
function placed(dir: string, f: File, r: Reader): Result[void, Error] {
  let part = part_of(dir, f.name);
  let (size, sum) = match (drained(r, part, f.name)) {
    Ok(got) => got,
    Err(e) => {
      let _ = remove_file(part);
      return Err(e);
    },
  };
  if (size != f.size || sum != f.sha256) {
    let _ = remove_file(part);
    return Err(WrongFile(f.name));
  }
  return settled(dir, part, f);
}

// Installs the file `name` of the manifest in the directory `dir` from
// the bytes of `r`.
pub function (m: Manifest) put(dir: string, name: string, r: Reader): Result[void, Error] {
  let Some(f) = m.file(name) else {
    return Err(Unknown);
  };
  m.ready(dir)?;
  return placed(dir, f, r);
}

// Installs the file `name` of the manifest in the directory `dir` from
// the bytes `bytes`.
pub function (m: Manifest) put_bytes(dir: string, name: string, bytes: [u8]): Result[void, Error] {
  let Some(f) = m.file(name) else {
    return Err(Unknown);
  };
  m.ready(dir)?;
  if (bytes.len() as i64 != f.size || hex.encode(crypto.sha256(bytes)) != f.sha256) {
    return Err(WrongFile(f.name));
  }
  let part = part_of(dir, f.name);
  let Ok(w) = open_writer(part) else {
    return Err(CannotWrite(f.name));
  };
  let ok = true;
  let at = 0;
  while (ok && at < bytes.len()) {
    let end = (at + CHUNK).min(bytes.len());
    ok = w.write_bytes(bytes[at:end]).is_ok();
    at = end;
  }
  if (w.close().is_err() || !ok) {
    let _ = remove_file(part);
    return Err(CannotWrite(f.name));
  }
  return settled(dir, part, f);
}

// Installs the bytes of `r` in the directory `dir` when they are a file
// of the manifest, and gives the name of that file. The size and the sum
// of the bytes tell which file they are.
pub function (m: Manifest) take(dir: string, r: Reader): Result[string, Error] {
  m.ready(dir)?;
  let part = part_of(dir, TAKEN);
  let (size, sum) = match (drained(r, part, "")) {
    Ok(got) => got,
    Err(e) => {
      let _ = remove_file(part);
      return Err(e);
    },
  };
  for f in m.files {
    if (f.size == size && f.sha256 == sum) {
      settled(dir, part, f)?;
      return Ok(f.name);
    }
  }
  let _ = remove_file(part);
  return Err(Unknown);
}

// Installs each file of the manifest from the directory `from` in the
// directory `to`, in the order of the manifest. It stops at the first
// file that fails.
pub function (m: Manifest) copy(from: string, to: string): Result[void, Error] {
  m.ready(to)?;
  for f in m.files {
    let Ok(r) = open_reader(path_of(from, f.name)) else {
      return Err(NoFile(f.name));
    };
    let done = placed(to, f, r);
    let _ = r.close();
    done?;
  }
  return Ok(());
}
```

### `removal`

```fern
<<removal>>=
// Removes the files of the manifest, their lines in the record and the
// `.part` files from the directory `dir`. A file that is not there is not
// an error.
pub function (m: Manifest) remove(dir: string): Result[void, Error] {
  m.clean(dir);
  if (!record(dir, without(recorded(dir), m.files))) {
    return Err(CannotWrite(RECORD));
  }
  for f in m.files {
    let path = path_of(dir, f.name);
    if (stat(path).is_ok() && remove_file(path).is_err()) {
      return Err(CannotWrite(f.name));
    }
  }
  return Ok(());
}
```
