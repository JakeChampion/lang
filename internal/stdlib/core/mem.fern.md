# Value lifetime hooks

This module controls value lifetimes.

## Model

`Drop` defines the finalizer hook for values that own resources. A type that implements this trait supplies a `drop` method with no result.

## Contracts

The hook belongs to the value lifetime. Resource owners must keep their release operation consistent with the compiler ownership rules.

The program runs `drop` one time for each value, after the last use of the value and when nothing holds it. Copies of a reference are one value.

The moment is not fixed. A compiled program can run `drop` immediately after the last use. The two interpreters run `drop` when the call, the iteration or the block that owns the value ends. Thus the order of the output of two finalizers, or of a finalizer and the code around it, can be different. Do not make the result of a program depend on that order.

A value that is alive when the program calls `exit` or stops because of an error does not get a `drop`.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<2 pub trait Drop>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module controls value lifetimes.
```

### `2 pub trait Drop`

```fern
<<2 pub trait Drop>>=
pub trait Drop {
  function (self: Self) drop(): ();
}
```
