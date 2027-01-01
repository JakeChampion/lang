# Handles of the standard streams

The functions open the input, the output and the error output of the process.
`std/io` gives them to programs as `io.stdin`, `io.stdout` and `io.stderr`. A
function of that name in `std/io` hides the builtin there, so the calls of the
builtins are in this module.

```fern
<<*>>=
// This module opens the standard streams of the process for std/io.

pub function input(): Reader {
  stdin()
}

pub function output(): Writer {
  stdout()
}

pub function error_output(): Writer {
  stderr()
}
```
