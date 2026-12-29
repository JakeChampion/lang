# The working directory

This module reads and changes the directory that a relative path starts from.

## Contracts

A program reaches these builtins only through this module. They are reserved for the standard library (E097).

The working directory and the root directory belong to the process. A change applies to each path that the process opens after it, and to each child that it starts.

## Module assembly

```fern
<<*>>=
// This module reads and changes the working directory of the process.

<<the working directory>>

<<the root directory>>
```

### The working directory

```fern
<<the working directory>>=
// The absolute path of the working directory. It is an error when the
// directory is gone, or when the path is not UTF-8.
pub function current(): Result[string, IoError] {
  return getcwd();
}

// Makes `path` the working directory.
pub function change(path: string): Result[void, IoError] {
  return chdir(path);
}
```

### The root directory

```fern
<<the root directory>>=
// Makes `path` the root directory, which needs the privilege for chroot(2).
// The working directory does not change, so a program that must stay below
// the new root calls `change("/")` next.
pub function change_root(path: string): Result[void, IoError] {
  return chroot(path);
}
```
