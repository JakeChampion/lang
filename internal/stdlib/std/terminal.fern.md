# The terminal of a descriptor

This module reads and changes the state of the terminal that a descriptor names.

## Model

A program asks about a terminal by descriptor number: 0 is the standard input, 1 is the standard output, and 2 is the standard error. A `Reader` and a `Writer` have methods for the same work on a handle.

## Contracts

`attributes` gives the words of the termios state of the host, and `set_attributes` takes the same words back. The count and the meaning of the words are different on Linux and on Darwin. Change a copy of the words, and keep the first copy to restore the terminal.

The other functions that change a terminal give an error for a descriptor that is not a terminal.

A program reaches these builtins only through this module. They are reserved for the standard library (E097).

## Module assembly

```fern
<<*>>=
// This module reads and changes the state of a terminal.

<<the terminal and its size>>

<<the attributes>>
```

### The terminal and its size

```fern
<<the terminal and its size>>=
pub function is_terminal(fd: i32): boolean {
  return isatty(fd);
}

pub function size(fd: i32): Result[WinSize, IoError] {
  return window_size(fd);
}

pub function set_size(fd: i32, rows: i32, cols: i32): Result[void, IoError] {
  return set_window_size(fd, rows, cols);
}
```

### The attributes

```fern
<<the attributes>>=
// The termios state of `fd`.
pub function attributes(fd: i32): Result[i64[], IoError] {
  return termios_get(fd);
}

// Sets the termios state of `fd` to `words`. `action` is 0 for now, 1 after
// the output drains, and 2 after the output drains with the input discarded.
pub function set_attributes(fd: i32, action: i32, words: i64[]): Result[void, IoError] {
  return termios_set(fd, action, words);
}

// Tells the driver of the terminal that another program edits the lines
// (the EXTPROC flag).
pub function set_external_processing(fd: i32, on: boolean): Result[void, IoError] {
  return set_extproc(fd, on);
}
```
