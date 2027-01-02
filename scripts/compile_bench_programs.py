"""Write one generated program in Fern, C, Rust, Go and Zig.

`program(language, lines, nonce)` gives the files of a program of about `lines`
lines. The seed of each unit is its number, so each language gets the same
functions with the same operations, and each binary prints the same number. A
line of a unit in one language is one line of that unit in the others.

A unit has a struct and five functions: a constructor, a loop with a table and
branches, a selection, a float function, and a caller of the other four. A
remainder follows each operation on integers, so no product can overflow. The
float values are exact, so a fused multiply-add gives the same result.
"""

import random
import re
from dataclasses import dataclass

MODULUS = 10007
GROUP = 20  # the units that one function calls
PARTS = 4  # the largest number of files of a program


@dataclass(frozen=True)
class Language:
    """The form of each construct, with $1, $2 and so on for its parts."""

    suffix: str
    integer: str
    real: str
    main: str  # $1 is the nonce
    struct: str
    field: str
    struct_end: str
    literal: str
    literal_field: str
    parameter: str
    borrowed: str  # a parameter with the struct $1
    borrow: str
    access: str
    function: str
    let: str
    var: str
    loop: str  # an i64 $1 counts from 0 to $2
    test: str
    table: str
    element: str
    select: str
    arm: str
    default: str
    select_end: str
    real_of: str
    struct_name: str = "$1"
    remainder: str = "($1) % $2"
    nothing: str = ""  # an empty list of parameters
    # A program of more than one file: a function that another file calls, the
    # line that names it there, and the line that names another file $1.
    shared: str = ""
    shared_line: str = ""
    file_line: str = ""
    head: str = ""


FERN = Language(
    suffix="fern", integer="i64", real="f64",
    main="function main(): i32 {\n  print((program() + $1).to_string());\n  return 0;\n}\n",
    struct="struct $1 {", field="  $1: $2,", struct_end="}",
    literal="$1 { $2 }", literal_field="$1: $2",
    parameter="$1: $2", borrowed="p: $1", borrow="p", access="p.$1",
    function="function $1($2): $3 {",
    let="let $1: $2 = $3;", var="let $1: $2 = $3;",
    loop="for $1 in 0i64..$2 {", test="if $1 {",
    table="let table: i64[] = [$1];", element="table[($1) as usize]",
    select="let chosen: i64 = match $1 {", arm="$1 => $2,", default="_ => $1,", select_end="};",
    real_of="($1 as f64)",
)

C = Language(
    suffix="c", integer="int64_t", real="double", struct_name="struct $1", nothing="void",
    shared="$3 $1($2) {", shared_line="int64_t group$1(int64_t n);",
    head="#include <stdint.h>\n#include <stdio.h>\n\n",
    main='int main(void) {\n  printf("%lld\\n", (long long)(program() + $1));\n  return 0;\n}\n',
    struct="struct $1 {", field="  $2 $1;", struct_end="};",
    literal="(struct $1){ $2 }", literal_field=".$1 = $2",
    parameter="$2 $1", borrowed="const struct $1 *p", borrow="&p", access="p->$1",
    function="static $3 $1($2) {",
    let="const $2 $1 = $3;", var="$2 $1 = $3;",
    loop="for (int64_t $1 = 0; $1 < $2; $1++) {", test="if ($1) {",
    table="static const int64_t table[8] = { $1 };", element="table[$1]",
    select="int64_t chosen; switch ($1) {", arm="case $1: chosen = $2; break;", default="default: chosen = $1;",
    select_end="}",
    real_of="(double)$1",
)

RUST = Language(
    suffix="rs", integer="i64", real="f64",
    shared="pub fn $1($2) -> $3 {", file_line="mod program$1; use program$1::*;",
    main='fn main() {\n  println!("{}", program() + $1);\n}\n',
    struct="struct $1 {", field="  $1: $2,", struct_end="}",
    literal="$1 { $2 }", literal_field="$1: $2",
    parameter="$1: $2", borrowed="p: &$1", borrow="&p", access="p.$1",
    function="fn $1($2) -> $3 {",
    let="let $1: $2 = $3;", var="let mut $1: $2 = $3;",
    loop="for $1 in 0..$2 {", test="if $1 {",
    table="let table: [i64; 8] = [$1];", element="table[($1) as usize]",
    select="let chosen: i64 = match $1 {", arm="$1 => $2,", default="_ => $1,", select_end="};",
    real_of="($1 as f64)",
)

GO = Language(
    suffix="go", integer="int64", real="float64",
    head='package main\n\nimport "fmt"\n\n',
    main="func main() {\n  fmt.Println(program() + $1)\n}\n",
    struct="type $1 struct {", field="  $1 $2", struct_end="}",
    literal="$1{$2}", literal_field="$1: $2",
    parameter="$1 $2", borrowed="p *$1", borrow="&p", access="p.$1",
    function="func $1($2) $3 {",
    let="var $1 $2 = $3", var="var $1 $2 = $3",
    loop="for $1 := int64(0); $1 < $2; $1++ {", test="if $1 {",
    table="table := [8]int64{$1}", element="table[$1]",
    select="var chosen int64; switch $1 {", arm="case $1: chosen = $2", default="default: chosen = $1",
    select_end="}",
    real_of="float64($1)",
)

ZIG = Language(
    suffix="zig", integer="i64", real="f64",
    head='const std = @import("std");\n\n',
    main='pub fn main() void {\n  std.debug.print("{d}\\n", .{program() + $1});\n}\n',
    struct="const $1 = struct {", field="  $1: $2,", struct_end="};",
    literal="$1{ $2 }", literal_field=".$1 = $2",
    parameter="$1: $2", borrowed="p: *const $1", borrow="&p", access="p.$1",
    function="fn $1($2) $3 {",
    let="const $1: $2 = $3;", var="var $1: $2 = $3;",
    loop="var $1: i64 = 0; while ($1 < $2) : ($1 += 1) {", test="if ($1) {",
    table="const table = [8]i64{ $1 };", element="table[@intCast($1)]",
    select="const chosen: i64 = switch ($1) {", arm="$1 => $2,", default="else => $1,", select_end="};",
    real_of="@as(f64, @floatFromInt($1))", remainder="@rem($1, $2)",
)

LANGUAGES = {lang.suffix: lang for lang in (FERN, C, RUST, GO, ZIG)}


def fill(form, *parts):
    return re.sub(r"\$(\d)", lambda m: str(parts[int(m[1]) - 1]), form)


def reduced(lang, expression, modulus=MODULUS):
    return fill(lang.remainder, expression, modulus)


def signature(lang, name, parameters, result):
    return fill(lang.function, name, ", ".join(fill(lang.parameter, *p) for p in parameters), result)


def unit(lang, number):
    rng = random.Random(number)
    n = lambda low=2, high=97: rng.randint(low, high)
    op = lambda: rng.choice("+*^|&")
    name = lambda stem: f"{stem}{number}"
    struct = lambda: fill(lang.struct_name, record)
    integer, real = lang.integer, lang.real
    record = name("Record")
    literal = fill(lang.literal, record, ", ".join(fill(lang.literal_field, *f) for f in (
        ("x", reduced(lang, f"n * {n()} + {n()}")),
        ("y", reduced(lang, f"n + {n()}")),
        ("weight", fill(lang.real_of, "n")))))
    x, y, weight = (fill(lang.access, f) for f in ("x", "y", "weight"))
    element = fill(lang.element, reduced(lang, "total + k", 8))
    return [
        fill(lang.struct, record),
        fill(lang.field, "x", integer),
        fill(lang.field, "y", integer),
        fill(lang.field, "weight", real),
        lang.struct_end,
        "",
        signature(lang, name("make"), [("n", integer)], struct()),
        f"  return {literal};",
        "}",
        "",
        signature(lang, name("sum"), [("n", integer)], integer),
        "  " + fill(lang.table, ", ".join(str(n()) for _ in range(8))),
        "  " + fill(lang.var, "total", integer, "n"),
        "  " + fill(lang.loop, "k", n(4, 12)),
        "    " + fill(lang.let, "item", integer, element),
        "    " + fill(lang.test, f"item > {n(20, 70)}"),
        f"      total = {reduced(lang, f'(total {op()} item) + k * {n()}')};",
        "    } else {",
        f"      total = {reduced(lang, f'(total * {n()}) {op()} (item + k)')};",
        "    }",
        "  }",
        "  return total;",
        "}",
        "",
        signature(lang, name("pick"), [("a", integer), ("b", integer)], integer),
        "  " + fill(lang.select, reduced(lang, f"a + b * {n()}", 5)),
        "    " + fill(lang.arm, 0, f"a + {n()}"),
        "    " + fill(lang.arm, 1, f"(a {op()} b) + {n()}"),
        "    " + fill(lang.arm, 2, f"b * {n()}"),
        "    " + fill(lang.default, f"(a {op()} {n()}) + b"),
        "  " + lang.select_end,
        f"  return {reduced(lang, 'chosen')};",
        "}",
        "",
        fill(lang.function, name("scale"), fill(lang.borrowed, record), real),
        "  " + fill(lang.var, "value", real, f"{weight} * {rng.choice(('0.5', '0.25', '1.5'))}"),
        "  " + fill(lang.loop, "k", n(2, 5)),
        f"    value = value * 0.5 + {fill(lang.real_of, 'k')};",
        "    " + fill(lang.test, f"value > {n(100, 900)}.0"),
        f"      value = value - {n(10, 90)}.0;",
        "    }",
        "  }",
        "  return value;",
        "}",
        "",
        signature(lang, name("work"), [("n", integer)], integer),
        "  " + fill(lang.let, "p", struct(), name("make") + "(n)"),
        "  " + fill(lang.var, "total", integer, name("sum") + "(p.x)"),
        f"  total = {reduced(lang, f'total + pick{number}(p.y, total)')};",
        "  " + fill(lang.test, f"{name('scale')}({lang.borrow}) > {n(4, 40)}.0"),
        f"    total = {reduced(lang, f'total * {n()} + p.x')};",
        "  }",
        "  return total;",
        "}",
        "",
    ]


def group(lang, number, units):
    return [
        fill(lang.shared or lang.function, f"group{number}", fill(lang.parameter, "n", lang.integer), lang.integer),
        "  " + fill(lang.var, "total", lang.integer, "n"),
        *(f"  total = {reduced(lang, f'total + work{u}(total)')};" for u in units),
        "  return total;",
        "}",
        "",
    ]


def program(lang, lines, nonce, parts=1):
    """The text of each file, in the order of their numbers. The last one has
    the main function."""
    units = max(1, round(lines / len(unit(lang, 0))))
    groups = max(PARTS, units // GROUP)
    size = max(1, units // groups)
    files = []
    for part in range(parts):
        body = []
        for g in range(groups * part // parts, groups * (part + 1) // parts):
            members = range(g * size, (g + 1) * size)
            for u in members:
                body += unit(lang, u)
            body += group(lang, g, members)
        files.append(body)
    last = files[-1]
    if parts > 1:
        names = [(lang.shared_line, g) for g in range(groups)] + [(lang.file_line, f) for f in range(parts - 1)]
        last[:0] = [fill(form, number) for form, number in names if form] + [""]
    last += [
        fill(lang.function, "program", lang.nothing, lang.integer),
        "  " + fill(lang.var, "total", lang.integer, 1),
        *(f"  total = {reduced(lang, f'total + group{g}(total)')};" for g in range(groups)),
        "  return total;",
        "}",
        "",
    ]
    texts = [lang.head + "\n".join(f) + "\n" for f in files]
    texts[-1] += fill(lang.main, nonce)
    return texts
