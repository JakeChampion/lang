# File modes and owners

This module changes who can use a file, and asks if the process can use it.

## Contracts

A program reaches these builtins only through this module. They are reserved for the standard library (E097).

A mode is the number that chmod(2) takes, for example `0o644`. A parameter `follow` selects the file that a symbolic link names. With `false`, the function changes the link. Linux gives an error for the mode of a link.

The mask belongs to the process. It removes its bits from the mode of each file that the process creates.

## Module assembly

```fern
<<*>>=
// This module changes the mode and the owner of a file, and the mode mask.

<<the mode>>

<<the owner>>

<<the mask>>

<<the access check>>
```

### The mode

```fern
<<the mode>>=
// Gives the file the permission bits of `mode`.
pub function set(path: string, mode: i32): Result[void, IoError] {
  return chmod(path, mode);
}

pub function set_at(path: string, mode: i32, follow: boolean): Result[void, IoError] {
  return chmod_at(path, mode, follow);
}
```

### The owner

```fern
<<the owner>>=
// Gives the file to a user and a group. An id of -1 keeps the present one.
pub function set_owner(path: string, user: i32, group: i32, follow: boolean): Result[void, IoError] {
  return chown_at(path, user, group, follow);
}
```

### The mask

```fern
<<the mask>>=
// Sets the mask, and gives the mask before it.
pub function set_mask(mask: i32): i32 {
  return umask(mask);
}

// The present mask. umask(2) reads only while it sets, so the mask is 0o077
// for a moment.
pub function mask(): i32 {
  let now = umask(0o077);
  umask(now);
  return now;
}
```

### The access check

```fern
<<the access check>>=
// Asks if the process can use the file, with its effective ids. `want` is
// the sum of 4 to read, 2 to write and 1 to execute, or 0 for a file that
// exists.
pub function check_access(path: string, want: i32): Result[void, IoError] {
  return access(path, want);
}
```
