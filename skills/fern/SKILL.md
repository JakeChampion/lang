---
name: fern
description: Writes, checks and tests programs in the Fern language (.fern files). Use when a task creates or changes Fern source, when a `fern` command reports a diagnostic, or when the user asks for a program in Fern.
---

# Writing Fern

Fern is a compiled language with value semantics, errors as values and reference counting.
Its surface looks like TypeScript and Rust, but many habits from the two languages are wrong here.
Read this skill before you write Fern, and check each file with the compiler before you report a result.

Each `fern` block in this skill is a complete program that the Fern repository compiles and runs in its tests.

## The loop

Do these steps in this order after each change.

| Step | Command | What it tells you |
| --- | --- | --- |
| Check | `fern -check FILE.fern` | Each type error, with a code such as `E003`. No output means no error. |
| Run | `fern -interp FILE.fern` | The output of the program, with no build. |
| Build and run | `fern -run FILE.fern` | The same output from a native binary. `-o OUT` keeps the binary. |
| Test | `fern -interp FILE_test.fern` | TAP output from `std/test`. The exit code is 1 when a case fails. |
| Lint | `fern -lint PATH` | Complexity and style findings. |
| Format | `fern -fmt -w FILE.fern` | The file in the standard layout. `-d` shows the difference and writes nothing. |

`fern -explain E030` prints the full text for a code.
`fern -check DIR` checks a package or a workspace.
The arguments of the program follow the file: `fern -run tool.fern -- --flag value`.

## Rules against shortcuts

- Do not report that a program works until `fern -check` gives no diagnostic and you ran the program.
- Do not add a `_` arm to a `match` to remove an `E030`. Add the arm for the variant that the diagnostic names.
- Do not remove or weaken a test that fails. Correct the program.
- Do not guess a library function. Read the standard library reference, or run `fern -doc MODULE.fern`.
- Do not add an `as` cast to remove a type error. First find which side has the wrong type.
- The compiler can refuse a correct program or accept a wrong one. Report that at https://github.com/JakeChampion/lang/issues.

## A first program

```fern
import "std/i32";

function fizz(n: i32): string {
  if n % 15 == 0 {
    return "FizzBuzz";
  }
  if n % 3 == 0 {
    return "Fizz";
  }
  if n % 5 == 0 {
    return "Buzz";
  }
  return n.to_string();
}

function main(): i32 {
  for n in 1..=15 {
    print(fizz(n));
  }
  return 0;
}
```

- The keyword is `function`, not `fn` or `func`. The result type comes after `:` and is necessary, also when it is `()`.
- `main` returns `i32`, the exit code.
- `if`, `while`, `match` and `for` have no parentheses around the head: `if a < b {`. A head that contains a struct literal needs them: `if (P { x: 1 }.x == a) {`.
- Each statement ends with `;`. A block has braces, also when it has one statement.
- `print` writes one line to standard output. `eprint` writes to standard error.

## Bindings and values

`let` is the only binding keyword. There is no `const`, `var` or `mut` for a local.
You can assign a new value to each binding, but you cannot change a value in place.
Array elements and struct fields are read-only after construction (`E056`, `E048`).
An update method returns the new value, and you assign it to the name again.
The runtime does the update in place when no other owner holds the value, so this costs no copy.

```fern
import "std/array";
import "std/i32";

struct Point {
  x: i32,
  y: i32,
}

function main(): i32 {
  let xs: i32[] = [1, 2, 3];
  xs = xs.append(4);
  xs = xs.with(0, 10);

  let p = Point { x: 1, y: 2 };
  p = Point { ...p, x: 5 };

  let total: i32 = 0;
  for x in xs {
    total += x;
  }
  print(f"{total} {p.x} {p.y}");
  return 0;
}
```

- `T[]` is an array. `[T]` is a slice, a view that `xs[a:b]` makes. A function that reads a sequence takes `[T]`.
- An index outside an array aborts the program. It does not give `undefined` or an `Option`.
- A string index `s[i]` gives a byte (`u8`). Compare it with a byte literal: `s[i] == b'x'`. `s.len()` counts bytes.
- A string slice `s[a:b]` gives `Option[str]`.
- An f-string `f"{expr}"` calls `.to_string()` on each hole.
- A lambda is `(x: i32) => x * 2`. Its type is `(i32) => i32`.

## Imports: there is no prelude

A program sees only the modules that it imports.
`print`, `Option`, `Result`, `.len()`, `.to_string()` on a number and the host functions such as `read_file` need no import.
Each other method comes from a module: `std/string` gives a string its `.trim()` and `.split()`, and `core/map` gives a `Map` its operations.
You call a method with no prefix and a function with the module prefix.
When an import is not there, the checker names the module to add.

```fern
import "core/map";
import "std/i32";
import "std/path";
import "std/string";

function main(): i32 {
  let words: string[] = "  ash beech ash  ".trim().split(" ");
  let counts: Map[string, i32] = Map { };
  for w in words {
    counts = counts.insert(w, counts.get_or(w, 0) + 1);
  }
  for (word, n) in counts {
    print(f"{word}: {n}");
  }
  print(path.join(["docs", "notes.md"]));
  return 0;
}
```

- A file of your own is `import "./util";`, and you call `util.run()`. `import "./util" as u;` gives it a different name.
- A declaration is private to its module unless it has `pub`.
- A `Map` keeps the order in which the keys were inserted.

## Enums, `match` and patterns

A `match` must have an arm for each variant (`E030`).
A variant has no payload, positional payloads or named fields.
You write a variant with its bare name when the position gives the type.

```fern
import "std/f64";

enum Shape {
  Circle { r: f64 },
  Rect { w: f64, h: f64 },
  Empty,
}

function area(s: Shape): f64 {
  return match s {
    Circle { r } => 3.0 * r * r,
    Rect { w, h } => w * h,
    Empty => 0.0,
  };
}

function describe(n: i32): string {
  return match n {
    0 => "zero",
    1 | 2 => "small",
    x when x < 0 => "negative",
    _ => "large",
  };
}

function first_wide(shapes: Shape[]): f64 {
  for s in shapes {
    if let Rect { w, .. } = s {
      return w;
    }
  }
  return 0.0;
}

function main(): i32 {
  let shapes: Shape[] = [Circle { r: 1.0 }, Rect { w: 3.0, h: 4.0 }, Empty];
  for s in shapes {
    print(area(s).to_string());
  }
  print(describe(2));
  print(first_wide(shapes).to_string());
  return 0;
}
```

- The scrutinee of `match` has parentheses. Arms have `=>` and a comma between them.
- A `match` and an `if` are expressions. An `if` expression needs its `else`, and each branch has braces.
- `let Pat = expr else { return ...; };` binds a pattern that can miss. The `else` block must leave the function or the loop.

## Errors are values

Fern has no exceptions, no `null` and no `panic`.
A function that can fail returns `Result[T, E]`, and a value that can be absent is `Option[T]`.
Generic arguments have square brackets: `Result[i32, string]`, not angle brackets.
The postfix `?` returns the `Err` or the `None` to the caller.
The function that has the `?` must return the same enum.

```fern
import "std/number_parse";
import "std/string";

function parse_port(text: string): Result[i32, string] {
  let Ok(n) = text.parse[i32]() else {
    return Err(f"not a number: {text}");
  };
  if n < 1 || n > 65535 {
    return Err(f"out of range: {n}");
  }
  return Ok(n);
}

function parse_address(text: string): Result[string, string] {
  let parts: string[] = text.split(":");
  if parts.len() != 2 {
    return Err(f"no port: {text}");
  }
  let port: i32 = parse_port(parts[1])?;
  return Ok(f"host {parts[0]}, port {port}");
}

function main(): i32 {
  for text in ["localhost:8080", "localhost", "localhost:http", "localhost:70000"] {
    match parse_address(text) {
      Ok(address) => {
        print(address);
      },
      Err(why) => {
        print(f"error: {why}");
      }
    }
  }
  return 0;
}
```

- A function that fails and gives no value returns `Result[(), E]`, and its success is `Ok(())`.
- `std/option` and `std/result` give the methods `unwrap_or`, `map`, `and_then`, `ok_or` and `ok`.
- There is no `unwrap` that aborts. Use `match`, `?`, `unwrap_or` or `let ... else`.
- The file functions fail with the built-in enum `IoError`.

## Integers

There is no `int` and no `number`. The integer types are `i16`, `i32`, `i64`, `u8`, `u16`, `u32`, `u64` and `usize`. The float types are `f32` and `f64`.
An integer literal takes the type that its position needs, or `i32`.
Two different integer types do not mix. Convert with `as`, or with `as?` for a checked conversion that gives an `Option`.

Integer arithmetic does not abort, and it gives the same result on each target:

- `+`, `-`, `*` and `<<` wrap at the width of the type.
- `x / 0` is `0`, and `x % 0` is `x`.
- `+|`, `-|` and `*|` saturate. `+?`, `-?`, `*?`, `/?` and `%?` give an `Option` that is `None` on overflow or on a zero divisor.

```fern
import "std/i32";
import "std/i64";

function main(): i32 {
  let big: i32 = 2147483647;
  print((big + 1).to_string());
  print((big +| 1).to_string());
  match big +? 1 {
    Some(n) => {
      print(n.to_string());
    },
    None => {
      print("overflow");
    }
  }
  let wide: i64 = big as i64 + 1;
  print(wide.to_string());
  match 300 as? u8 {
    Some(b) => {
      print(b.to_string());
    },
    None => {
      print("300 is too large for u8");
    }
  }
  return 0;
}
```

## Ownership

Memory is reference counted, and the compiler puts in each count. You write no lifetime, no `&` and no `Box`.

A parameter borrows its argument, so the caller can use the value again after the call.
A parameter with `own` consumes its argument. Use `own` for a value that the function updates and returns, so that the update is in place.
After a value goes to an `own` parameter, a second use of it is `E050` or `E051`.
A handle such as a `Reader` or a `Writer` closes one time, and `close()` consumes it.

```fern
import "std/array";
import "std/i32";

function push_squares(own out: i32[], upto: i32): i32[] {
  for n in 1..=upto {
    out = out.append(n * n);
  }
  return out;
}

function sum(xs: [i32]): i32 {
  let total: i32 = 0;
  for x in xs {
    total += x;
  }
  return total;
}

function main(): i32 {
  let squares: i32[] = push_squares([], 4);
  print(sum(squares).to_string());
  print(sum(squares[1:3]).to_string());
  return 0;
}
```

## Tests

A test file is a Fern program that imports `std/test`.
Each case is a function that returns `test.TestOutcome`.
You call the functions of the module with the `test.` prefix and the methods of the runner without it.

```fern
import "std/test";

function double(n: i32): i32 {
  return n * 2;
}

function test_double(): test.TestOutcome {
  return test.assert_eq(double(21), 42);
}

function test_text(): test.TestOutcome {
  return test.assert_contains("hello fern", "fern");
}

function main(): i32 {
  let r: test.TestRunner = test.new("double");
  r = r.it("doubles a number", test_double);
  r = r.it("finds a word", test_text);
  return r.finish();
}
```

A case that fails prints `not ok` with the actual value and the expected value.

## The diagnostics that you see first

Each block below is a program that the compiler refuses. The code after `fern` is the code that it reports.

A value has the wrong type. Change the value or the annotation. Use `as` only when the conversion is what you want.

```fern E003
function main(): i32 {
  let wide: i64 = 7;
  let n: i32 = wide;
  return n;
}
```

A `match` has no arm for a variant. Add the arm.

```fern E030
enum Light { Red, Amber, Green }

function go(l: Light): bool {
  return match (l) {
    Red => false,
    Green => true,
  };
}

function main(): i32 {
  if (go(Green)) {
    return 0;
  }
  return 1;
}
```

An integer literal does not fit its type. A literal does not wrap.

```fern E047
function main(): i32 {
  let b: u8 = 300;
  return b as i32;
}
```

An assignment to a struct field. Build a new value with `Point { ...p, x: 5 }`.

```fern E048
struct Point { x: i32, y: i32 }

function main(): i32 {
  let p = Point { x: 1, y: 2 };
  p.x = 5;
  return p.x;
}
```

An assignment to an array element. Use `xs = xs.with(0, 9);`.

```fern E056
import "std/array";

function main(): i32 {
  let xs: i32[] = [1, 2, 3];
  xs[0] = 9;
  return xs[0];
}
```

A method with no import. The diagnostic names the module: add `import "std/string";`.

```fern E043
function main(): i32 {
  print("  fern  ".trim());
  return 0;
}
```

## Where to read more

Do not work from memory of a different language. Read the reference:

- Language: https://fern-lang.netlify.app/reference/syntax/, https://fern-lang.netlify.app/reference/types/ and https://fern-lang.netlify.app/reference/language-features/
- Errors: https://fern-lang.netlify.app/reference/error-handling/
- Traits and generics: https://fern-lang.netlify.app/reference/traits/
- Standard library: https://fern-lang.netlify.app/stdlib/
- Tools: https://fern-lang.netlify.app/reference/tooling/
- Tests: https://fern-lang.netlify.app/tutorial/testing/
- HTTP servers: https://fern-lang.netlify.app/http/
