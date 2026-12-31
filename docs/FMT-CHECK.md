# The check of formatted output

Status: [reference] shipped.

`fern -fmt` checks its output before it writes it. The output must keep the
program of the input. If it does not, `-fmt` writes nothing, prints the first
difference with its line, and exits with a non-zero status.

Engine: `compiler/fmtcheck.fern` for `fern`, and
`internal/syntax/fmtsource/verify.go` for the Go oracle. CLI: `fmt_file` in
`compiler/fern.fern`, and `formatFile` in `cmd/fern/main.go`.

## Why the check runs at run time

The tests of the formatter check a corpus and a list of fixtures. They cannot
stop a fault on a file that they do not contain. The check runs on each file
that a person formats, so a fault of the formatter cannot change that file.

## What the output must keep

The check makes two comparisons.

1. **Tokens and comments.** The lexer reads the input and the output. The two
   sequences of tokens and comments must be the same, in the same order. The
   text of a comment must be the same, without the spaces at its end.
2. **Syntax tree.** The parser reads the input and the output. The two trees
   must have the same nodes in the same order. `fern` compares the kind of
   each node, its names, its types and its number of children. The Go oracle
   compares each field that is not a position.

`fern` also formats the output again. The second result must be the same
text as the first one.

## What can differ

The formatter changes the layout. It also writes some forms in one way. The
check permits these differences and no others.

| Difference | Example | What makes it safe |
| --- | --- | --- |
| Space, line breaks and blank lines | | The lexer does not see them |
| The separators `,` `;` `(` `)` `{` `}` | A comma after the last element. A block around a match arm | The syntax trees must be the same |
| `return` | `(x) => { return x; }` becomes `(x) => x`. The last `return x;` of a function becomes `x` | The syntax trees must be the same |
| The two spellings of a type | `boolean` becomes `bool`. `void` becomes `()` | The parser reads the two spellings as one type |
| The short form of a field | `P { x: x }` in a pattern becomes `P { x }`, and `P { x: (x) }` in a literal becomes `P { x: x }` | The syntax trees must be the same |
| A pipe to a call with no arguments | `x \|> f()` becomes `x \|> f` | The two forms are the same call |

A comment must stay between the same two tokens. The separators above are not
tokens for this rule, thus three more rules apply to a comment.

- A comment stays on its side of each brace, where the formatter kept the
  braces.
- A comment on a line of its own cannot move to the end of a line of code.
  The opposite move is permitted: `} // end if` can become a line of its own.
- A comment at the end of a block of one line can move to the brace that
  opens the block. `while c { f(); } // note` becomes `while c { // note`
  with the body on the next lines.
- A comment between the modifiers of a declaration (`pub`, `unsafe`, `fip`,
  `fbip`, `async` and each attribute) can move to the line before the first
  modifier.

The parser gives some bindings a name that contains the position of their
source, for example `__na8_3_s`. The comparison of the trees ignores the
digits of a name that starts with `__` or `$`.

## Literate documents

The check reads a `.fern.md` document as the formatter does. A line that is
not the code of a chunk or of a `file=` block must stay as it is. The code of
each block gets the check above. If the code of a block does not parse, the
formatter must not change it. The lines in a report are the lines of the
document.

## Where the check applies

The check applies to each mode of `-fmt`: the output on stdout, `-w`, `-d`
and `-o OUT`. It also applies when an editor asks `fern -lsp` to format a
document. The server then gives no edit.

| Mode | Status when the check fails |
| --- | --- |
| stdout, `-w`, `-o OUT` | 1 |
| `-d` | 2, because 1 means that the file differs |

The report has two lines on stderr:

```
fern: a.fern: -fmt wrote nothing, because its output does not keep the program: line 3: the output loses the comment `// one` (line 2 of the output)
fern: this is a fault of the formatter: report it
```

The first line number is a line of the input. The second is a line of the
output.

## How to test a fault

`FERN_DEBUG_FMT_FAULT=OLD=>NEW` gives the formatter a fault. The formatter
puts `NEW` in place of the first `OLD` in its output, before the check.
`fern` and the Go oracle read the same variable.

```
FERN_DEBUG_FMT_FAULT='unsafe { =>{ ' fern -fmt -w a.fern
```

Tests:

- `TestSelfHostFmtRefusesOutputThatDoesNotKeepTheProgram` and
  `TestOracleFmtRefusesOutputThatDoesNotKeepTheProgram`
  (`internal/testing/e2ecompiler`) give each formatter a fault in each mode.
- `compiler/drivers/fmtcheck_run.fern` and
  `internal/syntax/fmtsource/verify_test.go` give each check pairs of input
  and output.

## How to add a permitted difference

A new rule of the formatter can change a token or the tree. Add the rule to
the two checks and to the table above in the same change. Keep each rule
narrow. Where a rule permits a token to change, the comparison of the trees
must decide if the program is the same.
