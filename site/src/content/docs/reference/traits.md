---
title: Traits
description: Traits and impls, bounded generics, supertraits, associated types and constants, derive, methods, operators, Drop, and dyn Trait.
sidebar:
  order: 3
---

A **trait** names a set of method signatures a type can implement. It's
how Fern expresses "any type that can do X" — comparison, hashing,
stringification — without inheritance and, by default, without any
runtime cost. Dispatch is resolved at compile time.

## Declaring a trait

A trait lists method signatures. `Self` stands for the implementing
type. A method has a receiver clause, `(self: Self)`, before its name, as
a [method without a trait](#methods-without-a-trait) does. A method is
called on a value. A signature with no receiver clause is an *associated
function* (a constructor-like operation on the type itself). The name of
a parameter does not make a method: `function area(self: Self)` is an
associated function.

```fern
trait Display {
    function (self: Self) to_string(): string;
}

trait Default {
    function default(): Self;          // associated: no receiver
}
```

An impl item writes the receiver the same way. The name of the receiver
is free. Its type must be `Self` or the type of the impl. In
`impl Area for Square`, a receiver of type `Circle` is a parse error.

```fern
trait Area {
    function (s: Self) area(): i32;
}

impl Area for Point {
    function (p: Self) area(): i32 { return p.x * p.y; }
}
```

## Implementing a trait

`impl Trait for Type { … }` provides the bodies. Each method in the impl is a
method of the trait, with the signature of the trait. It takes `own` on the
same parameters as the trait method (E021).

```fern
struct Point { x: i32, y: i32 }

impl Display for Point {
    function (self: Self) to_string(): string {
        "(" + self.x.to_string() + ", " + self.y.to_string() + ")"
    }
}
```

Once a type implements `Display`, its method is callable like any other:

```fern
let p: Point = Point { x: 3, y: 4 };
print(p.to_string());   // (3, 4)
```

### Empty impls adopt existing methods

If a type *already* has a method matching the trait, an **empty impl**
records conformance without redeclaring it. That's how primitives opt
into a trait — `i32` already carries `to_string` from `std/i32`:

```fern
impl Display for i32 { }     // adopts the existing to_string
```

A non-empty impl whose method would collide with an existing one is
rejected (`E074`), so the empty form is the intended way to adopt
behaviour.

### Default methods

A trait method may carry a body. An impl that leaves it out gets the
default; one that writes it replaces it.

### Supertraits

`trait Loud: Named { … }` requires every `Loud` type to implement `Named`
too, and a `[T: Loud]` bound makes `Named`'s methods callable as well:

```fern
import "std/string";
import "std/unicode";

trait Named {
    function (self: Self) name(): string;
    function (self: Self) greet(): string { return "hello, " + self.name(); }
}

trait Loud: Named {
    function (self: Self) shout(): string;
}

struct Ash { }
impl Named for Ash { function (self: Self) name(): string { return "ash"; } }
impl Loud for Ash {
    function (self: Self) shout(): string { return self.name().to_upper(); }
}

function both[T: Loud](t: T): string {
    t.greet() + " / " + t.shout()
}

function main(): i32 {
    print(both(Ash { }));   // hello, ash / ASH
    0
}
```

### Generic traits

A trait can take type parameters — `trait Sink[T] { function (self: Self) put(v: T): i32; }` — and an impl names its argument:
`impl Sink[i32] for Counter { … }`. A type implements a given trait once,
so a second `impl Sink[string] for Counter` is a redeclaration (`E006`).
[`core/convert`](../../stdlib/convert/)'s `From[T]` and `Into[T]` are
generic traits.

### Impls for every instantiation — `impl[T: Bound]`

An impl can itself take type parameters, so one impl covers every
instantiation of a generic type. Bounds on the impl's parameters say
which instantiations qualify:

```fern
import "std/i32";

trait Describe {
    function (self: Self) describe(): string;
}

impl Describe for i32 {
    function (self: i32) describe(): string { return "the number " + self.to_string(); }
}

struct Boxed[T] { inner: T }

// Boxed[i32], Boxed[Boxed[i32]], … — every Boxed[T] whose T is Describe.
impl[T: Describe] Describe for Boxed[T] {
    function (self: Boxed[T]) describe(): string { return "a box holding " + self.inner.describe(); }
}

function main(): i32 {
    let b: Boxed[Boxed[i32]] = Boxed { inner: Boxed { inner: 7 } };
    print(b.describe());   // a box holding a box holding the number 7
    0
}
```

The impl's parameters can also appear in the trait's own arguments:
`impl[I: Iterator[T], T, U] Iterator[U] for Mapped[I, T, U]` is how
`core/iter`'s adapters are written. `@derive` on a generic struct produces
this kind of impl.

Bounds belong on the impl, not on the type: `struct W[T: Describe]` is a
parse error that points you at `impl[T: Describe] … for W[T]`. A type
declares its shape; what it can do under which conditions is the impls'
business.

### Associated types

A trait can declare a type that each impl fixes, and refer to it as
`Self::Name`. Generic code reaches it through the type parameter
(`C::Item`), so it needs no extra parameter of its own:

```fern
import "std/i32";

trait Container {
    type Item;
    function (self: Self) first(): Self::Item;
}

struct Ints { xs: i32[] }

impl Container for Ints {
    type Item = i32;
    function (self: Self) first(): Self::Item { return self.xs[0]; }
}

function head[C: Container](c: C): C::Item {
    c.first()
}

function main(): i32 {
    print(head(Ints { xs: [7, 8] }).to_string());   // 7
    0
}
```

An impl must bind every associated type the trait declares, and no
others.

Behind [`dyn`](#runtime-dispatch--dyn-trait) the concrete type is
erased, so a `dyn` of a trait with an associated type must pin it:
`dyn Container[Item = i32]`. Leaving it unpinned is `E021`.

```fern
import "std/i32";

trait Container {
    type Item;
    function (self: Self) first(): Self::Item;
}

struct Ints { xs: i32[] }
struct One { x: i32 }

impl Container for Ints {
    type Item = i32;
    function (self: Self) first(): Self::Item { return self.xs[0]; }
}
impl Container for One {
    type Item = i32;
    function (self: Self) first(): Self::Item { return self.x; }
}

function main(): i32 {
    let cs: dyn Container[Item = i32][] = [Ints { xs: [7, 8] }, One { x: 3 }];
    for c in cs { print(c.first().to_string()); }   // 7, then 3
    0
}
```

### Associated constants

A trait can declare a constant each impl fixes, read as `Self.NAME`
inside the impl, `T.NAME` through a bound, or `f64.NAME` on a concrete
type. A trait may give it a default:

```fern
import "std/i32";

trait Lanes {
    const LANES: i32;
    const NAME: string = "lanes";
}

struct Pair { a: f64, b: f64 }

impl Lanes for Pair { const LANES: i32 = 2; }
impl Lanes for f64 { const LANES: i32 = 1; }

function chunks[T: Lanes](n: i32): i32 {
    n / T.LANES
}

function main(): i32 {
    print(chunks[Pair](8).to_string());   // 4
    print(Pair.NAME);                    // lanes
    0
}
```

A constant is bound with `const`, never with a `function` of the same
name, and read without an argument list: `T.LANES()` is `E043`, as is
`T.zero` on an associated function.

### Associated functions

A trait function without a receiver is called on the type: `Point.default()`,
`Celsius.from(20)`. Inside a generic function the type parameter stands in
for the type, so `[T: convert.From[i32]]` can build a `T` with
`T.from(v)`.

## Bounded generics — `[T: Trait]`

The payoff is writing one generic function that works for *every* type
implementing a trait. A type parameter carries a bound; inside the
function you may call the trait's methods on values of that type.
Combine bounds with `+`:

```fern
import "core/cmp";

// Works for any T that is both orderable and printable.
function max[T: cmp.Ord + cmp.Display](a: T, b: T): T {
    if a.cmp(b) >= 0 { return a; }
    b
}

function main(): i32 {
    print(max(3, 9).to_string());          // 9
    print(max("apple", "pear"));           // pear
    0
}
```

Bounded generics are **monomorphised**: the compiler stamps out one
concrete copy of `max` per type it's called with and resolves each
method call statically. There's no vtable and no per-call overhead — the
same dispatch story as the rest of the language.

The checker checks a generic body one time, for all type arguments. A
call can require a bound of a type parameter. Then a bound of that type
parameter must be the trait, or must have the trait as a supertrait.
Otherwise the call is an error (`E021`). This is also true when no caller
gives the function a type without the trait:

```fern
function shown[T: cmp.Display](x: T): string { return x.to_string(); }

function bad[T](x: T): string { return shown(x); }                 // E021
function good[T: cmp.Display](x: T): string { return shown(x); }
```

This is exactly how the [test runner](../../tutorial/testing/) types its
assertions — `assert_eq[T: cmp.Eq + cmp.Display]` accepts any comparable,
printable value.

### A trait as a parameter type

A parameter whose type is a trait is shorthand for a type parameter bounded
by it:

```fern
import "core/cmp";

// The same as `describe[T: cmp.Display](s: T): string`.
function describe(s: cmp.Display): string {
    "<" + s.to_string() + ">"
}

function main(): i32 {
    print(describe(42));        // <42>
    print(describe("pear"));    // <pear>
    0
}
```

Each such parameter gets a type parameter of its own, so in
`function pair(a: cmp.Display, b: cmp.Display)` the two arguments may be
different types. Write the type parameter out when two parameters must share
one, or when the return type names it. The parameter's type is the trait
itself, with its type arguments when it has them (`s: Sink[i32]`); an array
of a trait is not it, and a trait's methods are not generic, so inside an
`impl` the rule does not apply. A trait means this only as a parameter type:
in a return type, a field or a `let`, write
[`dyn Trait`](#runtime-dispatch--dyn-trait) for a value of any implementing
type, or a type parameter.

### A generic function as a value

A generic function can be passed or stored where a function type is
expected, and takes its type arguments from that type:

```fern
import "core/cmp";

function show[T: cmp.Display](v: T): string { return v.to_string(); }
function apply(f: (i32) => string, v: i32): string { return f(v); }

function main(): i32 {
    print(apply(show, 42));                 // 42: `show` at T = i32
    let g: (string) => string = show;       // `show` at T = string
    print(g("pear"));
    0
}
```

Each use is its own instance, as a call would be. The expected type has to
determine every type parameter: `let f = show;` has none and is refused
(E040), as is a type that leaves a bound unmet (E021).

## The `core/cmp` foundation

The standard library's [`core/cmp`](../../stdlib/cmp/) module defines the
common traits so you rarely declare your own from scratch:

| Trait     | Method                                  | Meaning                  |
| --------- | --------------------------------------- | ------------------------ |
| `Display` | `to_string(self): string`               | Render as text.          |
| `Eq`      | `eq(self, other): bool`              | Equality.                |
| `Ord`     | `cmp(self, other): i32`                 | Three-way ordering.      |
| `Hash`    | `hash(self): i32`                       | Hash code.               |
| `Default` | `default(): Self`                       | A zero/empty value.      |
| `Debug`   | `to_debug(self): string`                | Diagnostic rendering.    |

The built-in primitives already implement them, so generic code bounded
on `cmp.*` works for `i32`, `string`, and friends out of the box.

`Hash` has a second method, `hash_seeded(self, seed: i32): i32`. A hashed
container such as the built-in `Map` or [`std/pmap`](../../stdlib/pmap/)
calls it with a seed that the process draws at random, so a person outside the process cannot select
keys that share a hash. `hash()` gives the same value in each run, and
`hash_seeded` does not. The trait has a default body for `hash_seeded` that
mixes the seed into `hash()`. That default cannot separate two values that
have one `hash()`. Thus a type that holds a string, a 64-bit number or a
value of such a type passes the seed to each part:

```fern
import "core/cmp";

struct User { name: string, id: i64 }

impl cmp.Hash for User {
  function (self: User) hash(): i32 {
    self.name.hash() * 31 + self.id.hash()
  }

  function (self: User) hash_seeded(seed: i32): i32 {
    self.id.hash_seeded(self.name.hash_seeded(seed))
  }
}
```

`@derive(cmp.Hash)` writes the two methods.

## Deriving traits — `@derive`

For the mechanical traits, writing the `impl` by hand is busywork — the
body is determined entirely by the fields. The `@derive(...)` attribute
on a `struct` or `enum` synthesises it for you:

```fern
import "core/cmp";

@derive(cmp.Eq, cmp.Hash)
struct Point { x: i32, y: i32 }

@derive(cmp.Display, cmp.Default)
enum Status { Idle, Running(i32), Done(i32, i32) }
```

The derivable traits are **`cmp.Eq`, `cmp.Ord`, `cmp.Hash`,
`cmp.Display`, `cmp.Debug`, `cmp.Default`**, and from
[`std/json`](../../stdlib/json/) **`json.Json`** (`to_json()`) and
**`json.FromJson`** (`T.from_json(text)`). From [`std/ffi`](../../stdlib/ffi/),
**`ffi.CLayout`** gives a struct the memory layout of the same struct in C
(`T.c_load(p)`, `t.c_store(p)`). From [`std/prop`](../../stdlib/prop/),
**`prop.Arbitrary`** makes values of the type for a property test
(`prop.any[T]()`). All but `CLayout` compose structurally:

- **`Eq` / `Ord` / `Hash`** fold field-by-field (and, for enums, over the
  variant tag then its payload), so a type is comparable/hashable as soon
  as its fields are.
- **`Display`** renders `Name { field: value, … }` (for an enum,
  `Variant(payload)`); **`Debug`** is the same but quotes strings, for an
  unambiguous diagnostic dump.
- A field that is an array, an `Option`, a `Result` or a tuple has `Eq`,
  `Ord`, `Hash` and `Debug` when each of its parts does. `Debug` shows it
  as the source has it: `[1, 2]`, `Some("x")`, `Err("bad")`, `(2, "y")`.
  Such a field has no `Display`, so `@derive(cmp.Display)` is an error at
  the declaration. Write the impl by hand, or derive `Debug`.
- **`Default`** builds a zero value — scalars use their zero literal,
  nested types delegate to their own `default()`, and an enum defaults to
  its first variant, with each payload at its own default (`Running(0)`
  for an enum whose first variant is `Running(i32)`). An array, an
  `Option`, a `Result`, a tuple, a function and a `char` have no default.
  A field of such a type makes the derive an error at the declaration;
  implement `Default` by hand in that case.

A derived impl is an ordinary impl — it satisfies bounds (`[T: cmp.Eq]`)
and is callable (`p.hash()`, `Status.default()`) exactly like a
hand-written one. Mix and match: derive the boring traits and
hand-write the interesting one. Deriving `Eq` also gives the type `==`
and `!=`, and `Ord` gives `<` `<=` `>` `>=` (see
[operators](#operators-on-your-own-types)).

## Methods without a trait

A method needs no trait: a receiver clause declares one, and a constructor
is a plain function.

```fern
import "std/i32";

struct Point { x: i32, y: i32 }

function origin(): Point { return Point { x: 0, y: 0 }; }

function (p: Point) sum(): i32 { return p.x + p.y; }

function (p: Point) scaled(k: i32): Point {
    Point { x: p.x * k, y: p.y * k }
}

function main(): i32 {
    let p: Point = Point { x: 3, y: 4 };
    print(p.sum().to_string());               // 7
    print(p.scaled(2).sum().to_string());     // 14
    print(origin().sum().to_string());        // 0
    0
}
```

The receiver clause `function (p: Point) name(…)` works on any type,
primitives included — that is how `std/i32` gives `i32` its
`to_string`. Every `impl` names a trait; `impl Point { … }` is an error that
shows the receiver spelling.

## Operators on your own types

An operator on a struct or an enum binds through a trait. The type gets the
operator when it implements the trait of that operator. A method with the
correct name and no impl does not give the operator. A primitive keeps its
own operators even in generic code: on a float, `<` and `==` are IEEE
comparisons, while its `cmp` and `eq` methods are a total order.

| Operator | Trait | Method |
| -------- | ----- | ------ |
| `==` `!=` | `cmp.Eq` | `eq(other): bool` |
| `<` `<=` `>` `>=` | `cmp.Ord` | `cmp(other): i32` |
| `+` `-` `*` `/` `%` | `ops.Add` `ops.Sub` `ops.Mul` `ops.Div` `ops.Rem` | `add` `sub` `mul` `div` `rem` |
| `&` `\|` `^` `<<` `>>` | `ops.BitAnd` `ops.BitOr` `ops.BitXor` `ops.Shl` `ops.Shr` | `bitand` `bitor` `bitxor` `shl` `shr` |
| unary `-` | `ops.Neg` | `neg()` |

[`core/cmp`](../../stdlib/cmp/) declares `Eq` and `Ord`, and
[`core/ops`](../../stdlib/ops/) declares the arithmetic and bit traits. A
generic function that is bounded on one of these traits can use its operator:
`function wrap[T: ops.Rem](a: T, m: T): T { return a % m; }`. Every integer
type implements all of the traits. The float types implement all of them
except `Rem` and the bit traits.

A type parameter without a bound has no operators, `==` included. A function
value, a `dyn` value and a `Map` have no `==` either, and no module can give
them `Eq`.

```fern
import "core/cmp";
import "core/ops";
import "std/i32";

@derive(cmp.Eq)
struct V2 { x: i32, y: i32 }

impl ops.Add for V2 {
    function (self: Self) add(b: V2): V2 { return V2 { x: self.x + b.x, y: self.y + b.y }; }
}

function main(): i32 {
    let p: V2 = V2 { x: 1, y: 2 } + V2 { x: 3, y: 4 };
    print(p.x.to_string());                     // 4
    print((p == V2 { x: 4, y: 6 }).to_string()); // true
    0
}
```

`print`, `write`, `eprint` and an f-string part bind through `cmp.Display` in
the same way. They take a string, a primitive, or a value whose type
implements `Display`. A plain `to_string` method without the impl is not
sufficient.

## Finalizers — `mem.Drop`

`impl mem.Drop for T` (from [`core/mem`](../../stdlib/mem/)) gives `T` a
`drop(self)` that runs when the reference count of a `T` value reaches
zero, before its fields are freed. Calling `drop` yourself is an error
(`E073`).

Treat it as a cleanup hook, not a guarantee. It runs once, at the
compiler's release point: never before the value's last use, but often
earlier than the end of the enclosing block. The interpreter
(`fern -interp`) never runs it at all. For cleanup that must happen at a known point, use
[`defer`](../language-features/#deferred-cleanup--defer-and-errdefer).

## How a method call is resolved

A type may get a method of one name from more than one trait. That is
legal; the *call* must be unambiguous. A call ranks the traits that
could provide the method:

1. a trait declared in the calling module, or in a module it imports
   directly;
2. a trait that is only reachable through some other module's imports.

Exactly one candidate at the best rank resolves the call; two at the
same rank is `E074`. So a trait of your own always beats one that
arrived transitively, and adding an import can turn a working call into
an error but never silently change which method it runs. An inherent
method and a trait method with the same name on one type is `E074` at the
declaration. Inside a trait's default method, the trait's own method
outranks another trait's. `fern -explain E074` has the details and the
ways out.

## Coherence (the orphan rule)

An `impl Trait for Type` is only legal in the module that defines the
**trait** or the module that defines the **type**. This keeps a program
from containing two conflicting impls of the same trait for the same
type — conformance is global and unambiguous.

## Runtime dispatch — `dyn Trait`

Everything above is *static* dispatch. When you genuinely need a
heterogeneous collection — values of different concrete types behind one
trait — `dyn Trait` is the runtime-dispatch counterpart: the value carries
a method table alongside its data, and `d.m()` calls through the table.

```fern
import "core/cmp";

let xs: dyn cmp.Display[] = [42, "hi", true];
for x in xs { print(x.to_string()); }
```

It works on the interpreter and on all three compiled backends (x86-64,
arm64, wasm), for struct, enum, string and primitive concretes, including
multi-trait sets (`dyn A + B`). `e as? T` downcasts back to a concrete
type, giving `Option[T]`:

```fern
import "std/f64";

trait Shape { function (self: Self) area(): f64; }

struct Circle { r: f64 }
struct Rect { w: f64, h: f64 }
impl Shape for Circle { function (self: Self) area(): f64 { return 3.0 * self.r * self.r; } }
impl Shape for Rect { function (self: Self) area(): f64 { return self.w * self.h; } }

function main(): i32 {
    let shapes: dyn Shape[] = [Circle { r: 1.0 }, Rect { w: 2.0, h: 3.0 }];
    for s in shapes {
        match s as? Rect {
            Some(r) => { print(r.w.to_string()); },   // 2, for the Rect
            None    => { print(s.area().to_string()); },  // 3, for the Circle
        }
    }
    0
}
```

A method that has its own type parameters, such as `pick[T](x: T): T`,
has no entry in the method table. A call of it through a `dyn` value is
`E021`. Call it on a concrete type. The other methods of the trait stay
available through `dyn`.

As a downcast, `as?` applies only to a `dyn` value; its other use is the
checked conversion of an integer, and any other operand is `E059`. Bounded generics stay the better choice when the type IS
known at each call site — they monomorphise, so there is no box and no
indirect call. See [`docs/DYN-TRAITS.md`][dyn] for the design, the
representation per backend, and the remaining gaps.

## See also

- [Type system](../types/) — generics, `Cell`, `Option` / `Result`.
- [`core/cmp`](../../stdlib/cmp/) — the reference for the trait set above.
- The full design of record lives in [`docs/TRAITS.md`][traits].
[traits]: https://github.com/JakeChampion/lang/blob/main/docs/TRAITS.md
[dyn]: https://github.com/JakeChampion/lang/blob/main/docs/DYN-TRAITS.md
