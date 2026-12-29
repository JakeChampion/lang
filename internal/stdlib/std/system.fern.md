# The host system

This module gives facts about the machine and the kernel that run the program.

## Contracts

A program reaches these builtins only through this module. They are reserved for the standard library (E097).

Only Darwin has kernel variables. A program that also builds for Linux calls `kernel_variable` in a branch on `target_os()`.

## Module assembly

```fern
<<*>>=
// This module gives facts about the machine and the kernel.

<<the names of the system>>

<<the processors>>

<<the kernel queries>>
```

### The names of the system

```fern
<<the names of the system>>=
pub function host_name(): string {
  return hostname();
}

// One field of uname(2): 0 is the system, 1 the node, 2 the release,
// 3 the version and 4 the machine. Another number gives "".
pub function uname(field: i32): string {
  return uname_field(field);
}
```

### The processors

```fern
<<the processors>>=
// The number of processors that this process can use.
pub function cpus(): i32 {
  return cpu_count();
}
```

### The kernel queries

```fern
<<the kernel queries>>=
// The answer of prctl(2) to a query option, or the negated error number.
pub function process_control(option: i32): i64 {
  return prctl_query(option);
}

// The bytes of the kernel variable that `mib` names, from sysctl(3).
pub function kernel_variable(mib: i32[]): Result[u8[], IoError] {
  return sysctl(mib);
}
```
