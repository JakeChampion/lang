# File systems

This module gives facts about the file systems of the machine, and writes their data to the disk.

## Contracts

A program reaches these builtins only through this module. They are reserved for the standard library (E097).

The facts of a file system have the type `FsStat`. The kernel of the machine selects the numbers for the type and the identity of a file system. They are different on Linux and on Darwin.

A `Reader` and a `Writer` have methods that write the data of one file to the disk.

## Module assembly

```fern
<<*>>=
// This module gives facts about the file systems of the machine.

<<one file system>>

<<all file systems>>
```

### One file system

```fern
<<one file system>>=
// The facts of the file system that holds the file: its type, its size and
// its limits.
pub function info(path: string): Result[FsStat, IoError] {
  return statfs(path);
}
```

### All file systems

```fern
<<all file systems>>=
// The file systems that the process can see, each with its mount point.
pub function mounted(): Result[MountEntry[], IoError] {
  return mounts();
}

// Writes the changed data of all file systems to the disk.
pub function flush(): void {
  sync();
}
```
