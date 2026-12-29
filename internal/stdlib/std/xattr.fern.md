# Extended attributes

This module reads and writes the extended attributes of a file.

## Contracts

A program reaches these builtins only through this module. They are reserved for the standard library (E097).

An attribute has a name, for example `user.comment`, and a value of bytes. A value can contain a zero byte, and it can be empty.

A parameter `follow` selects the file that a symbolic link names. With `false`, the function uses the link.

## Module assembly

```fern
<<*>>=
// This module reads and writes the extended attributes of a file.

<<read a value>>

<<write a value>>
```

### Read a value

```fern
<<read a value>>=
// The value as text. A value that is not UTF-8 gives `InvalidUtf8`.
pub function get(path: string, name: string, follow: boolean): Result[string, IoError] {
  return if (follow) { getxattr(path, name) } else { lgetxattr(path, name) };
}

pub function get_bytes(path: string, name: string, follow: boolean): Result[u8[], IoError] {
  return if (follow) { getxattr_bytes(path, name) } else { lgetxattr_bytes(path, name) };
}
```

### Write a value

```fern
<<write a value>>=
// Creates the attribute, or replaces its value.
pub function set(path: string, name: string, value: string, follow: boolean): Result[void, IoError] {
  return if (follow) { setxattr(path, name, value) } else { lsetxattr(path, name, value) };
}

pub function set_bytes(path: string, name: string, value: u8[], follow: boolean): Result[void, IoError] {
  return if (follow) { setxattr_bytes(path, name, value) } else { lsetxattr_bytes(path, name, value) };
}
```
