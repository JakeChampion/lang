# Pointer-sized unsigned integers

This module provides the `usize` functions. It writes a `usize` in a radix, and `std/number_parse` reads one from text.

## Contracts

The width of `usize` follows the compilation target. `text.parse[usize]()` refuses a value that the target cannot hold.

## Executable example

```fern test name=std-usize-example
import "std/number_parse";
import "std/usize";

function main(): i32 {
  let Ok(n) = "255".parse[usize]() else { return 1; };
  if (n.to_hex() != "ff" || n.to_string_radix(2) != "11111111") { return 2; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunk below contains the complete implementation.

```fern
<<*>>=
<<dependencies>>

<<formats>>
```

### `dependencies`

```fern
<<dependencies>>=
// This module provides the usize functions.

import "core/int";
```

### Formats

```fern
<<formats>>=
pub function (n: usize) to_binary(): string {
  return n.to_string_radix(2);
}

pub function (n: usize) to_hex(): string {
  return n.to_string_radix(16);
}

pub function (n: usize) to_oct(): string {
  return n.to_string_radix(8);
}

pub function (n: usize) to_string_padded(width: i32): string {
  return int._pad_integer(n.to_string(), width);
}

pub function (n: usize) to_string_radix(base: i32): string {
  if (base == 10) {
    return n.to_string();
  }
  return int._format_integer(n as u64, false, base);
}

pub function (n: usize) to_string_with_sep(sep: string): string {
  return int._group_integer(n.to_string(), sep);
}
```
