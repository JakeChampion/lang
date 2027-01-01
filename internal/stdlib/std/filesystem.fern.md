# File systems

This module gives facts about the file systems of the machine, writes their data to the disk, and changes their entries.

## Contracts

A program reaches these builtins only through this module. They are reserved for the standard library (E097).

The facts of a file system have the type `FsStat`. The kernel of the machine selects the numbers for the type and the identity of a file system. They are different on Linux and on Darwin.

A `Reader` and a `Writer` have methods that write the data of one file to the disk.

## Module assembly

```fern
<<*>>=
// This module gives facts about the file systems of the machine, writes
// their data to the disk, and changes their entries.

<<one file system>>

<<all file systems>>

<<the entries>>

<<the links>>

<<the contents>>
```

### One file system

```fern
<<one file system>>=
// The facts of the file system that holds the file: its type, its size and
// its limits.
pub function info(path: string): Result[FsStat, IoError] {
  statfs(path)
}
```

### All file systems

```fern
<<all file systems>>=
// The file systems that the process can see, each with its mount point.
pub function mounted(): Result[MountEntry[], IoError] {
  mounts()
}

// Writes the changed data of all file systems to the disk.
pub function flush(): () {
  sync();
}
```

### The entries

A rename in one step prevents a race. A program that first looks for the destination, and then renames, can replace a file that another process makes between the two steps.

```fern
<<the entries>>=
// Renames `from` to `to`. If `to` exists, the result is `AlreadyExists` and
// nothing changes.
pub function rename_new(from: string, to: string): Result[(), IoError] {
  rename_noreplace(from, to)
}

// Each of the two names gets the file of the other name, in one step. The
// two names must exist.
pub function exchange(a: string, b: string): Result[(), IoError] {
  rename_exchange(a, b)
}

// Gives the facts of the entry `path`. A symbolic link gives the facts of its
// target.
pub function metadata(path: string): Result[FileStat, IoError] {
  stat(path)
}

// Gives the facts of the entry `path`. A symbolic link gives its own facts
// and not the facts of its target.
pub function link_metadata(path: string): Result[FileStat, IoError] {
  lstat(path)
}

// Gives the entry `from` the name `to`, and replaces an entry that has that
// name. A reader of `to` sees the old entry or the new one. The two names must
// be on one file system.
pub function replace(from: string, to: string): Result[(), IoError] {
  rename(from, to)
}

// Makes a new directory that only its owner can use, and gives its path. Its
// name starts with `prefix`, and it is in the directory that `TMPDIR` names or
// in `/tmp`.
pub function make_temporary_directory(prefix: string): Result[string, IoError] {
  temp_dir(prefix)
}

// Gives the name of each entry in the directory `path`, but not `.` and `..`.
// The names are in the order in which the system gives them. A name that is not
// UTF-8 is an error.
pub function entries(path: string): Result[string[], IoError] {
  read_dir(path)
}

// Gives the names of `entries` as bytes, so each name is permitted.
pub function entries_bytes(path: string): Result[u8[][], IoError] {
  read_dir_bytes(path)
}

// Gives the names of `entries` with the inode number and the kind of each one.
pub function entries_ino(path: string): Result[DirEntry[], IoError] {
  read_dir_ino(path)
}

// Gives the entries of `entries_ino` with their names as bytes.
pub function entries_ino_bytes(path: string): Result[DirEntryBytes[], IoError] {
  read_dir_ino_bytes(path)
}

// Gives the names of `entries`, and also `.` and `..`.
pub function all_entries(path: string): Result[string[], IoError] {
  read_dir_all(path)
}

// Gives the entries of `entries_ino`, and also `.` and `..`.
pub function all_entries_ino(path: string): Result[DirEntry[], IoError] {
  read_dir_ino_all(path)
}

// Gives the entries of `all_entries_ino` with their names as bytes.
pub function all_entries_ino_bytes(path: string): Result[DirEntryBytes[], IoError] {
  read_dir_ino_all_bytes(path)
}

// Makes the directory `path`. `mode` has the permission bits, and the file
// mode mask removes bits from it. The parent must exist, and a path that
// exists is an error.
pub function make_directory(path: string, mode: i32): Result[(), IoError] {
  create_dir(path, mode)
}

// Makes the directory `path` and each parent that does not exist. A
// directory that exists is not an error.
pub function make_directories(path: string): Result[(), IoError] {
  create_dir_all(path)
}

// Removes the directory `path`, which must be empty.
pub function remove_directory(path: string): Result[(), IoError] {
  remove_dir(path)
}

// Removes the entry at `path`. When the entry is a symbolic link, only the link
// goes. Use `remove_directory` for a directory.
pub function remove(path: string): Result[(), IoError] {
  remove_file(path)
}

// Removes the directory `path` and all that is in it. It does not follow a
// symbolic link. A path that does not exist is not an error.
pub function remove_tree(path: string): Result[(), IoError] {
  remove_dir_all(path)
}

// Makes a FIFO or a device at `path`. `mode` has the bits of the file type
// and the permission bits, and the file mode mask removes bits from it. A
// FIFO does not use `major` and `minor`.
pub function make_node(path: string, mode: i32, major: i32, minor: i32): Result[(), IoError] {
  mknod(path, mode, major, minor)
}
```

### The links

A hard link is one more name for a file. A symbolic link holds the text of a path, and that path can name nothing.

A clone shares the data of its source on the disk until one of the two files changes. The kernel refuses a clone when the file system cannot share data, and `errno.of` then gives a value such as `EOPNOTSUPP`. A WASI target gives `Unsupported`.

```fern
<<the links>>=
// Makes `path` one more name for the file `target`. If `target` is a symbolic
// link, the new name is for the link.
pub function hard_link(target: string, path: string): Result[(), IoError] {
  create_link(target, path)
}

// Makes a symbolic link at `path` that holds the text `target`.
pub function symlink(target: string, path: string): Result[(), IoError] {
  create_symlink(target, path)
}

// The text of the symbolic link at `path`. Text that is not UTF-8 gives
// `InvalidUtf8`.
pub function link_target(path: string): Result[string, IoError] {
  read_link(path)
}

// The bytes of the symbolic link at `path`.
pub function link_target_bytes(path: string): Result[u8[], IoError] {
  read_link_bytes(path)
}

// Makes the new file `to` a clone of the file `from`.
pub function clone(from: string, to: string): Result[(), IoError] {
  clone_file(from, to)
}
```

### The contents

```fern
<<the contents>>=
// Sets the length of the file at `path`. A shorter length removes the end of
// the file, and a longer length adds bytes of zero. The file must exist.
pub function resize(path: string, length: i64): Result[(), IoError] {
  truncate(path, length)
}

// Writes `text` to the file at `path`, and lets each user run the file. The
// file mode mask removes bits from the mode.
pub function write_program(path: string, text: string): Result[(), IoError] {
  write_file_exec(path, text)
}

// The text of the file at `path`. Bytes that are not UTF-8 give `InvalidUtf8`.
pub function read(path: string): Result[string, IoError] {
  read_file(path)
}

// The bytes of the file at `path`.
pub function read_bytes(path: string): Result[u8[], IoError] {
  read_file_bytes(path)
}

// Writes `text` to the file at `path`. It makes the file, or replaces its
// contents.
pub function write(path: string, text: string): Result[(), IoError] {
  write_file(path, text)
}

// Writes `data` to the file at `path`. It makes the file, or replaces its
// contents.
pub function write_bytes(path: string, data: u8[]): Result[(), IoError] {
  write_file_bytes(path, data)
}

// Opens the file at `path` to read.
pub function reader(path: string): Result[Reader, IoError] {
  open_reader(path)
}

// Opens the file at `path` to write. A file that exists loses its bytes. A file
// that does not exist starts empty.
pub function writer(path: string): Result[Writer, IoError] {
  open_writer(path)
}

// Opens the file at `path` to write after its end. A file that does not exist
// starts empty.
pub function appender(path: string): Result[Writer, IoError] {
  open_appender(path)
}

// Makes the file `path` and opens it to write. Only its owner can use it. If
// `path` exists, the result is `AlreadyExists` and nothing changes.
pub function new_writer(path: string): Result[Writer, IoError] {
  open_exclusive(path)
}

// Opens the file at `path` to read, with a sum of these flags. A target that
// has no direct access, no access times or no terminals refuses the flags 8,
// 128 and 256 with `Unsupported`.
//
// - 1: make the file if it does not exist
// - 2: do not wait
// - 4: with 1, a file that exists is an error
// - 8: do not use the cache of the system
// - 16: the path must be a directory
// - 32: each write waits until the data is on the disk
// - 64: each write waits until the data and the facts of the file are there
// - 128: do not change the time of the last access
// - 256: a terminal does not become the terminal of the process
// - 512: the last part of the path must not be a symbolic link
// - 1024: only its owner can use a file that this makes
pub function reader_with(path: string, flags: i32): Result[Reader, IoError] {
  open_reader_with(path, flags)
}

// Opens the file at `path` to write from its start, with the flags of
// `reader_with`. The bytes that are there stay, so the file can keep an old end.
pub function writer_with(path: string, flags: i32): Result[Writer, IoError] {
  open_writer_with(path, flags)
}

// Opens the directory at `path`. Each method of a `Dir` starts from the open
// directory, so a different entry at `path` does not change where it works.
// The last part of `path` must not be a symbolic link.
pub function directory(path: string): Result[Dir, IoError] {
  open_dir(path)
}

// The bytes of the file at `path` as text, with no copy where the system can
// map a file. No check finds bytes that are not UTF-8. The text can
// change when the file changes. When the file gets shorter, a read after its
// new end can stop the program.
pub unsafe function map_unchecked(path: string): Result[string, IoError] {
  unsafe { map_file_unchecked(path) }
}
```
