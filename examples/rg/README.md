# rg

A port of [ripgrep](https://github.com/BurntSushi/ripgrep) 14.1.0 to Fern
(#15590). It searches files for a regular expression with `std/regex`, or
with `-P` with `std/pcre`, which follows PCRE2 10.42. The port implements the
behaviour that ripgrep shows. It does not copy source code from ripgrep.

```
$ fern -O -target x86-64-linux -o rg examples/rg/rg.fern    # or arm64-linux
$ ./rg -n -C1 foo a.txt b.txt
$ ./rg -t rust -g '!target' fn
$ cat a.txt | ./rg -c -e foo -e bar
```

## What it has

The port searches the files on the command line, each file under each
directory on the command line, or the standard input (`-`). With no path, it
reads the standard input when that is a file, a pipe or a socket. Else it
searches the current directory, and it writes each name without the leading
`./`.

### The search

| Option | Long form | Effect |
| --- | --- | --- |
| `-e P` | `--regexp P` | A pattern. Give it more than once for more patterns. |
| `-i`, `-s`, `-S` | `--ignore-case`, `--case-sensitive`, `--smart-case` | The case rule. The last one wins. With the default regex engine, `-S` ignores case when the patterns contain a literal and none of their literals is uppercase. |
| `-v` | `--invert-match` | Select the lines that do not match. |
| `-w` | `--word-regexp` | Match only between `\b{start-half}` and `\b{end-half}`. |
| `-P` | `--pcre2`, `--no-pcre2` | Search with `std/pcre`, which has the syntax and the matches of PCRE2: look-ahead and look-behind, back references, atomic groups, possessive repetitions, `\K`, named groups, calls of groups and conditions. |
| | `--engine E` | `default`, `pcre2`, or `auto`: PCRE2 only for a pattern that `std/regex` refuses. |
| | `--no-pcre2-unicode`, `--pcre2-unicode` | As `--no-unicode` and `--unicode`. |
| `-x` | `--line-regexp` | Match only a whole line. |
| `-F` | `--fixed-strings` | Each pattern is a literal. |
| `-m N` | `--max-count N` | Stop the search of a file after N selected lines. |
| `-f F` | `--file F` | The patterns of the lines of F, or of the standard input for `-`. |
| | `--pre P`, `--no-pre` | Search the output of the program P for each file. P gets the path of the file as its argument, and the file on its standard input. `std/process` runs it. |
| | `--pre-glob G` | Run the program of `--pre` only for the files that the globs keep, as with `-g`. |
| `-z` | `--search-zip` | Run the program of each file with the extension of gzip, bzip2, xz, lzma, lz4, brotli, zstd or compress, and search its output. When the program is not on the host, search the file as it is. |
| `-a` | `--text` | Search binary files as text. |
| | `--binary` | Search a binary file that the walk finds as a file on the command line. |
| | `--mmap`, `--no-mmap` | Map the files into memory, or read them in buffers. This changes the rules for binary files. |
| `-j N` | `--threads N` | The count of workers. |
| `-E E` | `--encoding E`, `--no-encoding` | Decode the files from an encoding of the Encoding Standard, with `std/encoding`: each label of the standard, such as `latin1`, `sjis`, `euc-jp`, `gbk` or `koi8-r`, names one. `none` does not decode, and `auto` is the default: a file with a byte order mark of UTF-8 or UTF-16 is decoded. |
| | `--crlf` | A line ends with CRLF: `$` matches before `\r\n`, and the output writes `\r\n`. |
| | `--null-data` | A line ends with NUL, and the search is of text. |
| | `--stop-on-nonmatch` | Stop the search of a file at a line that is not selected after a selected line. |
| | `--no-unicode` | The pattern has the semantics of bytes and ASCII, as `(?-u)`. |
| `-U` | `--multiline`, `--multiline-dotall` | A match can hold line terminators, and the output writes each line of a match. `^` and `$` match at each line. With `--multiline-dotall`, `.` also matches a line terminator. |

### The output

| Option | Long form | Effect |
| --- | --- | --- |
| `-n`, `-N` | `--line-number`, `--no-line-number` | Line numbers on or off. |
| | `--column`, `--no-column` | The column of the first match, from 1. With `-o`, the column of each match. |
| `-b` | `--byte-offset` | The byte offset of each line, or with `-o` of each match. |
| | `--vimgrep` | Each match on a line of its own, with the file name, the line number, the column and the whole line. |
| `-r R` | `--replace R` | Write each match as R, with `$1`, `$name`, `${name}` and `$$`. |
| | `--trim` | Write no white space at the start of a line. |
| `-M N` | `--max-columns N`, `--max-columns-preview` | A line longer than N bytes is a note, or the first N characters and a note. |
| | `--passthru` | Write each line: the selected lines and the others as context. A later `-A`, `-B` or `-C` switches back to bounded context. |
| `-c` | `--count` | The count of selected lines, or with `-o` of matches. |
| | `--count-matches` | The count of matches. |
| | `--include-zero` | With `-c`, also the files with a count of 0. |
| `-l` | `--files-with-matches` | The names of the files with a selected line. |
| | `--files-without-match` | The names of the files with no selected line. |
| `-q` | `--quiet` | No output. The search stops at the first match. |
| `-o` | `--only-matching` | Each match on a line of its own. |
| `-A N`, `-B N`, `-C N` | `--after-context`, `--before-context`, `--context` | Context lines. `-A` and `-B` take precedence over `-C`. |
| | `--context-separator S`, `--no-context-separator` | The line between groups of context, with the escapes `\n`, `\t` and `\xHH`, or no line. |
| `-H`, `-I` | `--with-filename`, `--no-filename` | File names on or off. |
| | `--heading`, `--no-heading` | The file name on a line of its own, before the lines of the file. |
| `-0` | `--null` | A NUL byte after each file name. |
| | `--path-separator S` | The byte that takes the place of `/` in a file name. |
| | `--color never\|auto\|always\|ansi` | Color, with the default colors of ripgrep. `auto` writes color on a terminal with a TERM that is not `dumb`, and with no NO_COLOR. |
| | `--colors SPEC` | The color of the file names, the line numbers, the columns or the matches: `TYPE:fg:COLOR`, `TYPE:bg:COLOR`, `TYPE:style:STYLE` or `TYPE:none`. A color is a name, a number from 0 to 255, or three numbers with commas. |
| | `--hyperlink-format F`, `--hostname-bin P` | Each file name is a link of the format F, or of one of its aliases (`default`, `file`, `grep+`, `kitty`, `macvim`, `none`, `textmate`, `vscode`, `vscode-insiders`, `vscodium`). A link needs color. `{host}` is the output of P, or the host name of the system. |
| | `--field-match-separator S`, `--field-context-separator S` | The text after each field of a selected line and of a context line, with escapes. |
| | `--line-buffered`, `--block-buffered` | Accepted. The port writes its output in blocks of 64 KiB, and after each file on a terminal. |
| `-p` | `--pretty` | Color, a heading and line numbers. |
| | `--stats` | The counts and the times of the search, after the output. |
| | `--json` | Each line as a JSON message of ripgrep, with a message at the start and at the end of each file, and a summary. |

### The walk

| Option | Long form | Effect |
| --- | --- | --- |
| | `--files` | The names of the files to search, with no search. |
| `-.` | `--hidden` | Search hidden files and directories. |
| `-L` | `--follow` | Follow symbolic links. |
| `-d N` | `--max-depth N` | Go down at most N directories. |
| | `--max-filesize N` | Search no walked file larger than N bytes. `K`, `M` and `G` after N multiply it by 1024 once, twice or three times. |
| `-g G` | `--glob G` | Search only the files that match a glob. A glob with `!` excludes. |
| | `--iglob G`, `--glob-case-insensitive` | The globs ignore the case. |
| `-t T`, `-T T` | `--type T`, `--type-not T` | Search only the files of a type, or not those files. `all` is each type. |
| | `--type-add D`, `--type-clear T`, `--type-list` | Add to a type, clear a type, or write the types. |
| | `--sort S`, `--sortr S` | Sort by `path`, `modified`, `accessed` or `created`, up or down. A sort uses one thread. |
| | `--no-ignore`, `--ignore` | Ignore files off or on. |
| | `--no-ignore-vcs`, `--no-ignore-dot`, `--no-ignore-parent`, `--no-ignore-exclude`, `--no-ignore-global`, `--no-ignore-files` | One kind of ignore file off. Each has a form without `no-`. |
| | `--ignore-file F` | More ignore rules. |
| | `--no-require-git` | Use `.gitignore` files also outside a git repository. |
| `-u`, `-uu`, `-uuu` | `--unrestricted` | `--no-ignore`, then also `--hidden`, then also `--binary`. |
| | `--one-file-system` | Do not go down into a directory on another file system than the root of the walk. |
| | `--no-messages`, `--no-ignore-messages` | No error messages, or no messages about ignore files. |

### Other modes

| Option | Long form | Effect |
| --- | --- | --- |
| `-h` | `--help` | The short or the long help of ripgrep 14.1.0. |
| `-V` | `--version` | The version, or with `--version` the features too. |
| | `--pcre2-version` | The version of PCRE2 that `-P` follows, 10.42. |
| | `--generate K` | The man page, or the completions of `complete-bash`, `complete-zsh`, `complete-fish` or `complete-powershell`. |
| | `--no-config` | Do not read the file that `RIPGREP_CONFIG_PATH` names. Else each line of that file that is not empty and does not start with `#` is an argument before those of the command line. |
| | `--debug`, `--trace` | Write diagnostic messages about configuration, matchers and search decisions. |

Options and paths can come in any order. `--` ends the options. Short options
can share one dash, and a value can follow its letter, as in `-nA1`.

When the standard output is a terminal, the output has a heading and line
numbers, as in ripgrep. Else it has no heading, and no line numbers without
`-n`. These rules are the same as in ripgrep:

- A file name comes before each line when the search is of more than one
  file, or with `-H`. The standard input is `<stdin>`.

- A match line has `:` after its name and number, and a context line has
  `-`. A `--` line comes between groups of lines that are not adjacent, in a
  file and from file to file. With no context, there is no `--`. With
  `--heading`, an empty line comes between files.

- A last line without a line terminator gets one. A CRLF line keeps its CR.
  A byte order mark at the start of a file is not searched.

- With `-o`, an empty match is an empty line. An empty match that starts where
  the last match ends does not count.

- With `-m N` and context, the after-context of the last match continues. A
  match in that context counts as a context line, but it has `:`.

- The exit status is 0 when a line is selected, 1 when none is, and 2 after
  an error, also when lines are selected. With `-q`, a selected line gives 0
  also after an error.

- A file that does not exist gives `rg: PATH: No such file or directory (os
  error 2)`. With one thread (`-j1`, `--sort`, or one file), ripgrep writes
  `rg: PATH: IO error for operation on PATH: ...`, and the port does the same.

- The messages for an unknown flag, a missing value, an invalid count, an
  invalid choice, an invalid glob and an unknown type are those of ripgrep.
  When a walk with no path finds no file, the port writes the message of
  ripgrep about filters. For a long flag that it does not know, it names the flags with
  similar names, as ripgrep does.

### The ignore rules

The walk reads `.gitignore`, `.ignore` and `.rgignore` in each directory, and
`.git/info/exclude` in a git repository. For a worktree, it finds the exclude
file from the `gitdir:` line of the `.git` file. It also reads the global
gitignore: `core.excludesFile` of `$HOME/.gitconfig`, else
`$XDG_CONFIG_HOME/git/ignore` or `$HOME/.config/git/ignore`. The precedence is
that of the ignore crate of ripgrep:

1. The `-g` globs. When a glob without `!` is given, a file that no glob
   matches is ignored.
2. `.rgignore`, then `.ignore`, then `.gitignore`, then the exclude file,
   then the global gitignore, then `--ignore-file`. In each kind, the file
   of the innermost directory wins, and in a file the last matching line
   wins.
3. The `-t` and `-T` types.
4. A hidden file is ignored unless a rule above keeps it.

A `.gitignore` applies only in a git repository: a directory with a `.git`
directory or file, or a directory below one. The walk does not use a
`.gitignore` above the root of the repository. The ignore files of the
directories above the root of the walk also apply. A path on the command
line is searched whatever the rules say.

The globs have the syntax of the globset crate, which `glob.compile` in
`std/glob` implements. The file types are those that ripgrep 14.1.0 writes
with `--type-list` (`types.fern`).

### Binary files

The port finds binary data as ripgrep does. A file that a walk finds is
"implicit", and a file on the command line is "explicit".

- ripgrep maps an explicit file into memory when the command line has at
  most ten paths and all of them are files. Then it examines the first 64 KiB
  and each line that it writes for a NUL byte. When it finds one, the next
  line that it writes stops the search, and it writes `binary file matches
  (found "\0" byte around offset N)`.

- Else ripgrep reads the file in buffers. The first buffer has 64 KiB, and
  it grows to three times its size when a line does not fit. The next file
  of the same thread keeps the grown buffer. In an explicit file, each NUL
  byte from the buffer that holds the first one becomes a line terminator.
  In an implicit file, the search stops before that buffer. It writes
  `WARNING: stopped searching binary file after match ...` when it found a
  line before. With `-c`, `-l` and `--files-without-match`, an implicit
  binary file has no output.

The port computes the offsets of the buffers from the size of the file and
its line terminators. When the first 64 KiB of an implicit file hold a NUL
byte, the port reads no more of the file, as ripgrep does not.

### Parallel search

With more than one thread, the port reads only the first levels of the
tree, until it has 512 directories that it did not read. Then it gives each
worker process from `std/worker` every Nth file and every Nth directory.
A worker walks its directories with the ignore rules from above them, and
it searches their files. A sorted walk and a walk with `--debug` or
`--trace` read the whole tree before the search.

The port writes the messages and the output of the workers in turn. The
output of each file stays together, as in ripgrep. The order of the files
is not that of the walk, and ripgrep also writes the files in no fixed
order. Use `-j1` or `--sort path` for the order of the walk.

## Differences from ripgrep

- **Unicode tables.** `std/regex` uses the tables of Unicode 17.0.0 from
  Go's `unicode` package, and ripgrep 14.1.0 uses Unicode 15.0 through
  regex-syntax 0.8.2. A script takes its long name or its short name, as
  `\p{Greek}` and `\p{Grek}`, and the properties of emoji are there. As in
  ripgrep, `\p{sc!=Greek}` is `\p{Greek}`. Script_Extensions uses the Unicode 17 script sets. Age matches characters
  assigned by the selected release, including earlier releases. The
  binary properties include ID_Start, ID_Continue, XID_Start, XID_Continue,
  Bidi_Mirrored and the five Changes_When case properties.

- **Pattern errors.** `regex.check` reports each error of regex-syntax
  0.8.2 with its text and its span, and ripgrep's hint about PCRE2. `-P`
  reports the errors of PCRE2 10.42 with their text and their offset. A
  pattern that regex-syntax accepts can go above a limit of `std/regex`:
  a count of a repetition above 1000, groups nested more than 128 deep, or
  a program of more than 100,000 instructions. Then the message is that of
  `std/regex`.

- **Times.** `--stats` and `--json` write times, and the times of two runs
  are not the same.

- **Logs.** `--debug` and `--trace` write the lines of ripgrep 14.1.0 in
  its format, with the paths of the crates of the Debian build. The lines of
  the config file, the paths, the host name, the links and the threads are
  the same. The log includes glob sets and the matching glob or file type selection for each walk entry.
  When several types match under `-t all` or `-T all`, ripgrep can log a
  different type name on successive runs because it visits a hash map.
  The decisions of a walk, the binary files and the strategy of each
  search are also the same. For a pattern of literals, the lines of the
  matcher are the same.

  These lines are not written. For another pattern, ripgrep writes the
  regex that regex-syntax makes and its inner literals, and the port has
  no regex-syntax. ripgrep writes `glob converted to regex` with the parts
  of a glob of globset. With more than one thread, ripgrep writes the
  lines of the searches in the order that the threads run them.

- **PCRE2.** `std/pcre` is a backtracking engine in Fern, and ripgrep links
  the C library of PCRE2 with its JIT. Thus `--pcre2-version` and
  `--version` say `JIT is unavailable`. The match limit of `std/pcre` counts
  the choices of each attempt at a start, ten million, and PCRE2 counts the
  calls of its match function. A search that goes far above the limit gives
  the error of PCRE2 in each, but near the limit the two can differ.

- **Calls and verbs of PCRE2.** `std/pcre` follows the interpreter of
  PCRE2 10.42, and ripgrep runs the JIT. A pattern such as `(?R)` alone
  calls a group in the same group at the same offset. The interpreter
  gives the error `nested recursion at the same subject position`, and
  the JIT of ripgrep gives `JIT stack limit reached`. When (*THEN) goes
  back through a look-ahead that matched, the interpreter ends the branch,
  and the JIT goes on to the next branch. The port does what the
  interpreter does.

- **Start options.** ripgrep puts each pattern in a group. Thus an option
  at the start of a pattern, such as (*UTF), gives the error of a verb
  that is not known, in each.

- **Size limits.** `--dfa-size-limit` does not change the output of
  ripgrep, and the port accepts it. `--regex-size-limit` is not a limit of
  `std/regex`, and a pattern that ripgrep finds too large can compile.

With `-P`, script-run groups check Unicode 14 script extensions, the permitted Han combinations, and decimal digit sets as in PCRE2 10.42. Both ordinary (`(*sr:...)`) and atomic (`(*asr:...)`) groups are supported.

## Tests

- `rg_test.fern` tests the options, the errors, the pattern, the context,
  the separators, the counts, the colors, the links and the binary files.
  It tests the ignore rules, the globs and the types. It tests `-m`,
  `--heading`, `--null`, `-r`, `--trim`, `-M`, `--passthru`, `-U`, the
  line terminators, the encodings, `--json` and `-P`.
  `TestSelfHostExampleRgUnit` runs it on x86-64, arm64 and wasm32-wasi
  with the leak census.

- `TestSelfHostExampleRgAgainstRipgrep` runs the port and `/usr/bin/rg`
  14.1.0 with 681 command lines on the same files, on x86-64 and on arm64.
  The stdout, the stderr and the exit status must be the same. The files
  include an empty file and a file with no last line terminator. They also
  include CRLF lines, NUL lines, a line of 209,008 bytes, UTF-8 text,
  windows-1252 and UTF-16 text, pattern files and four binary files. The
  cases include each option, a missing file, the standard input and the
  errors. The walk cases search three trees with each kind of ignore file,
  a link, hidden files, a binary file of 70 KiB and 12 levels.

  The cases of `-z` search files
  of gzip, bzip2, xz, lzma and compress, and files that are not valid. They
  also search files of lz4, zstd and brotli that the programs refuse, or
  that a host with no program searches as they are. The
  cases of `--pre` run scripts that pass, that fail and that write no
  error.

  106 cases give `-P`, `--engine pcre2` or `--engine auto`: the syntax of
  PCRE2, its verbs, calls and callouts, its errors, and a search that goes
  above the match limit.

  The logging cases give `--debug` or `--trace`: the settings, the matchers, binary
  files and walks with each kind of ignore file.

  The test makes the times of `--stats` and `--json` the same before it
  compares them. 8 cases run with the standard output on a terminal, with
  and without a TERM.

  The test fails when `/usr/bin/rg` is not ripgrep 14.1.0. A case with more
  than one file gives `-j1` or `--sort`. With more threads, ripgrep writes
  the files in the order that their searches end. Four cases use
  more threads and compare the lines in sorted order.

- `TestSelfHostExampleRgPcre2Version` checks the text of `--pcre2-version`
  and `--version`, which say that the port has no JIT.

- The stdlib suite of `std/pcre`, `tests/stdlib/pcre_test.fern`, holds
  matches and errors of PCRE2 10.42. Its cases of verbs, calls, callouts and
  start options came from `libpcre2-8` 10.42. A differential test outside
  the tree compared `std/pcre` with `libpcre2-8` on 17,099 pairs of a
  pattern and a text. Each pair gave the same matches, groups and errors.

  A later run compared 39,000 random patterns with verbs, calls,
  conditions and look-arounds, and 10 gave a different result. In 9, a
  call is in the same group at the same offset, and the start
  optimizations of PCRE2 try other starts. One is a capture in a
  possessive group with a back reference.

- `TestSelfHostExampleRgVendoredCases` runs the cases of the integration
  tests of ripgrep 14.1.1 (`testdata/ripgrep-tests.json`, from
  `tests/*.rs`) with the port and with `/usr/bin/rg`. Each case makes its
  files in a new directory, and each run gets `--path-separator / -j1`.
  `testdata/ripgrep-pass.txt` names all 306 cases that give the
  output of ripgrep. The test fails when a named case fails, and when a case
  that it does not name passes. The four `--stats` cases compare every count
  and ignore elapsed times.
  The parallel case permits either file to finish first. The licence is in
  `licenses/ripgrep/`.

## Performance

The port is faster than ripgrep 14.1.0 in each of these cases. They are the
cases of the benchmark suite of ripgrep.

The host is an Intel Xeon at 2.30 GHz with 4 CPUs, Linux 6.18 on x86-64. The
output of each command goes to a pipe. The times are the least of 15 runs, in
milliseconds. The two programs give the same lines for each command.
`bench/rg/run.py` makes the tables, and its first lines tell how to get the
texts. `regex_bench.fern` times `std/regex` alone, on a text in memory.

### The source tree of Linux

The tree is Linux 6.6, 81,703 files in the page cache. The search uses all
four CPUs, which is the default.

| Command | ripgrep wall | Port wall | Ratio | ripgrep CPU | Port CPU | Ratio |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `rg -n 'PM_RESUME'` | 168 | 164 | 0.98 | 646 | 635 | 0.98 |
| `rg -n -i 'PM_RESUME'` | 210 | 198 | 0.94 | 813 | 759 | 0.93 |
| `rg -n '[A-Z]+_RESUME'` | 174 | 161 | 0.93 | 668 | 622 | 0.93 |
| `rg -n -w 'PM_RESUME'` | 167 | 156 | 0.93 | 643 | 606 | 0.94 |
| `rg -n '\p{Greek}'` | 696 | 161 | 0.23 | 2715 | 622 | 0.23 |
| `rg -n -i '\p{Greek}'` | 696 | 161 | 0.23 | 2745 | 617 | 0.22 |
| `rg -n '\wAh'` | 165 | 153 | 0.93 | 624 | 588 | 0.94 |
| `rg -n 'ERR_SYS\|PME_TURN_OFF\|LINK_REQ_RST\|CFG_BME_EVT'` | 189 | 170 | 0.90 | 730 | 660 | 0.90 |
| `rg -n -i 'ERR_SYS\|PME_TURN_OFF\|LINK_REQ_RST\|CFG_BME_EVT'` | 221 | 172 | 0.78 | 858 | 661 | 0.77 |
| `rg -n '(?-u)\w{5}\s+\w{5}\s+\w{5}\s+\w{5}\s+\w{5}'` | 691 | 465 | 0.67 | 2716 | 1824 | 0.67 |
| `rg -n '\w{5}\s+\w{5}\s+\w{5}\s+\w{5}\s+\w{5}'` | 704 | 479 | 0.68 | 2724 | 1873 | 0.69 |

### English subtitles

The file is the first 1,000,000,000 bytes of the English text of OpenSubtitles
2016.

| Command | ripgrep wall | Port wall | Ratio | ripgrep CPU | Port CPU | Ratio |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `rg -n 'Sherlock Holmes'` | 222 | 219 | 0.98 | 222 | 218 | 0.98 |
| `rg -n -i 'Sherlock Holmes'` | 541 | 274 | 0.51 | 540 | 274 | 0.51 |
| `rg -n -w 'Sherlock Holmes'` | 226 | 218 | 0.97 | 226 | 218 | 0.97 |
| `rg -n 'Sherlock Holmes\|John Watson\|Irene Adler\|Inspector Lestrade\|Professor Moriarty'` | 532 | 329 | 0.62 | 531 | 329 | 0.62 |
| `rg -n -i 'Sherlock Holmes\|John Watson\|Irene Adler\|Inspector Lestrade\|Professor Moriarty'` | 648 | 286 | 0.44 | 647 | 286 | 0.44 |
| `rg -n '\w+\s+Holmes\s+\w+'` | 221 | 216 | 0.98 | 221 | 216 | 0.98 |
| `rg -n '(?-u)\w{5}\s+\w{5}\s+\w{5}\s+\w{5}\s+\w{5}'` | 1702 | 1119 | 0.66 | 1700 | 1118 | 0.66 |
| `rg -n '\w{5}\s+\w{5}\s+\w{5}\s+\w{5}\s+\w{5}'` | 1722 | 1183 | 0.69 | 1722 | 1182 | 0.69 |

### Russian subtitles

The file is the first 1,000,000,000 bytes of the Russian text.

| Command | ripgrep wall | Port wall | Ratio | ripgrep CPU | Port CPU | Ratio |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `rg -n 'Шерлок Холмс'` | 168 | 153 | 0.91 | 167 | 153 | 0.91 |
| `rg -n -i 'Шерлок Холмс'` | 496 | 287 | 0.58 | 495 | 285 | 0.58 |
| `rg -n -w 'Шерлок Холмс'` | 169 | 144 | 0.85 | 168 | 143 | 0.85 |
| `rg -n 'Шерлок Холмс\|Джон Уотсон\|Ирен Адлер\|инспектор Лестрейд\|профессор Мориарти'` | 456 | 302 | 0.66 | 456 | 301 | 0.66 |
| `rg -n -i 'Шерлок Холмс\|Джон Уотсон\|Ирен Адлер\|инспектор Лестрейд\|профессор Мориарти'` | 900 | 429 | 0.48 | 899 | 428 | 0.48 |
| `rg -n '\w+\s+Холмс\s+\w+'` | 175 | 152 | 0.87 | 174 | 151 | 0.87 |
| `rg -n '(?-u)\w{5}\s+\w{5}\s+\w{5}\s+\w{5}\s+\w{5}'` | 1678 | 989 | 0.59 | 1676 | 988 | 0.59 |
| `rg -n '\w{5}\s+\w{5}\s+\w{5}\s+\w{5}\s+\w{5}'` | 1670 | 1232 | 0.74 | 1670 | 1229 | 0.74 |

### Why it is fast

- **Large files.** The port maps a file when ripgrep maps it: at most ten paths
  on the command line, each a file, or `--mmap`. A mapped file is examined for
  a NUL byte only in its first 64 KiB, as ripgrep does.
- **Literals.** `std/regex` finds the literals that each match starts with, or
  holds, with the kernels `__memchr` and `__scan_masks`. Under `-i` a literal
  has each case of its letters, also outside ASCII.
- **No literal.** One pass of the DFA goes over all the lines, and the port
  finds the line of the match from its end. The DFA goes over two parts of the
  text at once, because the steps of one part do not wait for the other.
- **A tree.** The walk reads a directory first, and it opens only the ignore
  files that the directory has. The workers take directories one at a time with
  `worker.divide`. A worker with many files left gives some of them to a worker
  that is free.
- **Small files.** One read gets a file, and nothing copies its bytes.

### Where ripgrep is faster

The benchmark suite does not have these cases.

- `-P`: ripgrep runs PCRE2 with its JIT, and `std/pcre` runs a program of
  instructions. `-c -P '(?<=fn )main'` takes 2.2 times as long.
- An alternation in which one branch has no literal at its start.
  `-c '[A-Z]+_RESUME|foo|bar'` takes 5.8 times as long, because ripgrep finds
  such a pattern from a literal inside it.
- An assertion next to a frequent word. `-c '^the'` and `-c 'the$'` take 2.1
  times as long, and `-c '\bthe\b'` takes 1.7 times as long.
- The start of each match of a pattern that has only a literal at its end.
  `-o '\w+ing\b'` takes 2.7 times as long.
