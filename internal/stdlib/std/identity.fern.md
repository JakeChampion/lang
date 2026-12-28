# User and group of the process

This module reads and changes the user and the groups of the process.

## Model

A process has a real user, an effective user, a real group, an effective group, and a list of supplementary groups. The host checks access with the effective user, the effective group and the supplementary groups.

## Contracts

An id is the number of the host. A setter takes an `i64`, and refuses an id that is negative or does not fit in 32 bits with EINVAL.

`set_user` and `set_group` change each id of the process when the process has the privilege. Without the privilege they change only the effective id, to the real id or to the saved id. A program that drops its privileges calls `set_groups` first, then `set_group`, then `set_user`.

A program reaches these builtins only through this module. They are reserved for the standard library (E097).

## Module assembly

```fern
<<*>>=
// This module reads and changes the user and the groups of the process.

<<read the ids>>

<<change the ids>>
```

### Read the ids

```fern
<<read the ids>>=
// The real user.
pub function user(): u32 {
  return getuid();
}

// The real group.
pub function group(): u32 {
  return getgid();
}

pub function effective_user(): u32 {
  return geteuid();
}

pub function effective_group(): u32 {
  return getegid();
}

// The supplementary groups.
pub function groups(): i64[] {
  return getgroups();
}
```

### Change the ids

```fern
<<change the ids>>=
pub function set_user(id: i64): Result[void, IoError] {
  return setuid(id);
}

pub function set_group(id: i64): Result[void, IoError] {
  return setgid(id);
}

// Replaces the supplementary groups with `ids`.
pub function set_groups(ids: i64[]): Result[void, IoError] {
  return setgroups(ids);
}
```
