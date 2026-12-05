package coreutils

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func cutFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func init() {
	registerCorpus("cut", cutCases)
}

func cutCases(t *testing.T) []invocation {
	dir := t.TempDir()
	f := cutFile(t, dir, "f", "a:b:c:d\nnodelim\n:x::y:\n")
	tabs := cutFile(t, dir, "tabs", "a\tb\tc\n")
	ws := cutFile(t, dir, "ws", "  a   b  c \nx\ty z\nnoblank\n\n")
	nonl := cutFile(t, dir, "nonl", "a:b:c")
	nul := cutFile(t, dir, "nul", "a:b\x00c:d\x00")
	empty := cutFile(t, dir, "e0", "")
	blank := cutFile(t, dir, "blank", "\n\n")
	raw := rawByteFile(t, dir, "x:y\n")
	missing := filepath.Join(dir, "nosuch")
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := filepath.Join(dir, "d")
	big := cutFile(t, dir, "big", strings.Repeat("alpha:beta:gamma\n", 20000))
	part := cutFile(t, dir, "part", "one:two\nthree:")

	boundary := cutFile(t, dir, "boundary", strings.Repeat("x", 262140)+"\nabc:d\nend")

	return []invocation{
		{name: "empty field selection without delimiter", args: []string{"-f1-", "--complement", "-d:"}, stdin: "one\ntwo"},
		{name: "empty field selection mixed records", args: []string{"-f1-", "--complement", "-d:"}, stdin: "one\nx:y\nthree\n"},
		{name: "suppress empty field selection", args: []string{"-sf1-", "--complement", "-d:"}, stdin: "one\nx:y\nthree\n"},
		{name: "empty selection across read boundary", args: []string{"-f1-", "--complement", "-d:", boundary}},
		{name: "empty selection with malformed delimiter", args: []string{"-f1-", "--complement", "-d\xa0"}, stdin: "a\u00a0b\nc\xa0d\n", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "byte one", args: []string{"-b1", f}},
		{name: "char one", args: []string{"-c1", f}},
		{name: "UTF-8 character ranges", args: []string{"-c", "2,4-5", "-O", ":"}, stdin: "aé猫🌱z\n", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "UTF-8 byte suffixes", args: []string{"-nb", "1,3,5-6,9", "-O", ":"}, stdin: "aé猫🌱z\n", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "malformed character positions", args: []string{"-c2-4"}, stdin: "a\xe2\x82éz", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "multibyte field delimiter", args: []string{"-d猫", "-f1,3-4"}, stdin: "a猫b猫猫d\n", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "delimiter split across reads", args: []string{"-d🌱", "-f2", "-s"}, stdin: strings.Repeat("x", 65535) + "🌱z", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "isolated continuation delimiter", args: []string{"-d\xbb", "-f2"}, stdin: "λa\xbbz\n", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "character split across reads", args: []string{"-c65536-65537"}, stdin: strings.Repeat("x", 65535) + "猫z", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "byte range", args: []string{"-b", "2-4", f}},
		{name: "byte open range", args: []string{"-b", "3-", f}},
		{name: "byte leading range", args: []string{"-b", "-3", f}},
		{name: "byte list", args: []string{"-b", "1,3,5", f}},
		{name: "byte overlapping ranges merge", args: []string{"-b", "1-3,2-5", f}},
		{name: "byte out of order ranges", args: []string{"-b", "5-,1-2", f}},
		{name: "byte repeated position", args: []string{"-b", "1,1,1", f}},
		{name: "byte blank separator", args: []string{"-b", "1 3", f}},
		{name: "byte tab separator", args: []string{"-b", "1\t3", f}},
		{name: "byte past the line", args: []string{"-b", "40", f}},
		{name: "byte range past the line", args: []string{"-b", "3-40", f}},
		{name: "byte whole line", args: []string{"-b", "1-", f}},
		{name: "byte four billion", args: []string{"-b", "4294967295", f}},
		{name: "byte on a file with no final newline", args: []string{"-b", "1", nonl}},
		{name: "byte on empty lines", args: []string{"-b", "1", blank}},
		{name: "byte on an empty file", args: []string{"-b", "1", empty}},
		{name: "no-partial ASCII range", args: []string{"-n", "-b", "2-4", f}},
		{name: "byte -n glued", args: []string{"-nb", "1", f}},
		{name: "characters long option", args: []string{"--characters=2-4", f}},
		{name: "bytes long option", args: []string{"--bytes", "2-4", f}},

		{name: "complement bytes", args: []string{"--complement", "-b", "2-4", f}},
		{name: "complement everything", args: []string{"--complement", "-b", "1-", f}},
		{name: "complement nothing selected", args: []string{"--complement", "-b", "100", f}},
		{name: "complement fields", args: []string{"--complement", "-d:", "-f2", f}},
		{name: "complement all fields", args: []string{"--complement", "-d:", "-f1-", f}},

		{name: "whitespace first field", args: []string{"-w", "-f1", ws}},
		{name: "whitespace second field", args: []string{"-w", "-f2", ws}},
		{name: "whitespace all fields", args: []string{"-w", "-f1-", ws}},
		{name: "whitespace long name", args: []string{"--whitespace-delimited", "-f2", ws}},
		{name: "whitespace trimmed", args: []string{"--whitespace-delimited=trimmed", "-f1", ws}},
		{name: "UTF-8 whitespace fields", args: []string{"-F2"}, stdin: "a　b\na b\na b\n", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "UTF-8 trim outer fields", args: []string{"--whitespace-delimited=trimmed", "-f1-"}, stdin: "　a b \n", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "empty whitespace selection", args: []string{"-s", "-F1-", "--complement"}, stdin: "a　b\nsolo\n", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "whitespace trimmed all", args: []string{"--whitespace-delimited=trimmed", "-f1-", ws}},
		{name: "whitespace bad value", args: []string{"--whitespace-delimited=nope", "-f1", ws}},
		{name: "whitespace with an output delimiter", args: []string{"-w", "-f1-", "-O", ":", ws}},
		{name: "whitespace suppressed", args: []string{"-w", "-s", "-f1", ws}},
		{name: "whitespace complement", args: []string{"-w", "--complement", "-f1", ws}},
		{name: "whitespace with bytes is refused", args: []string{"-w", "-b1", ws}},
		{name: "whitespace and delimiter are exclusive", args: []string{"-w", "-d:", "-f1", ws}},
		{name: "F is whitespace with a space", args: []string{"-F1", ws}},
		{name: "F two fields", args: []string{"-F1,2", ws}},
		{name: "F all fields", args: []string{"-F1-", ws}},
		{name: "F then an explicit delimiter", args: []string{"-F1-", "-d:", f}},
		{name: "F and f are one list", args: []string{"-F1", "-f2", ws}},
		{name: "O short output delimiter", args: []string{"-d:", "-f1,3", "-O", "|", f}},
		{name: "O empty is NUL", args: []string{"-d:", "-f1,3", "-O", "", f}},
		{name: "n is no-partial", args: []string{"-n", "-b1", f}},
		{name: "n long name", args: []string{"--no-partial", "-b1", f}},
		{name: "no-partial with fields", args: []string{"-n", "-d:", "-f2", f}},
		{name: "complement with only-delimited", args: []string{"-s", "--complement", "-d:", "-f1", f}},

		{name: "output delimiter between byte ranges", args: []string{"-b", "1-2,4-5", "--output-delimiter=X", f}},
		{name: "output delimiter between single bytes", args: []string{"-b", "1,3", "--output-delimiter=X", f}},
		{name: "adjacent ranges are two ranges", args: []string{"-b", "1-2,3-4", "--output-delimiter=X", f}},
		{name: "output delimiter after complement", args: []string{"-b", "1-2", "--complement", "--output-delimiter=X", f}},
		{name: "empty output delimiter is NUL", args: []string{"-b", "1,3", "--output-delimiter=", f}},
		{name: "multi-byte output delimiter", args: []string{"-d:", "-f1,3", "--output-delimiter=XY", f}},
		{name: "output delimiter between fields", args: []string{"-d:", "-f1-2,3-4", "--output-delimiter=X", f}},
		{name: "output delimiter on a non-delimited line", args: []string{"-d:", "-f1,2", "--output-delimiter=@", f}},

		{name: "field one", args: []string{"-d:", "-f1", f}},
		{name: "field list", args: []string{"-d:", "-f2,4", f}},
		{name: "field open range", args: []string{"-d:", "-f2-", f}},
		{name: "field past the line", args: []string{"-d:", "-f9", f}},
		{name: "field range past the line", args: []string{"-d:", "-f2-9", f}},
		{name: "default delimiter is tab", args: []string{"-f2", tabs}},
		{name: "long fields option", args: []string{"--fields=2", "--delimiter=:", f}},
		{name: "only delimited", args: []string{"-s", "-d:", "-f2", f}},
		{name: "long only delimited", args: []string{"--only-delimited", "-d:", "-f2", f}},
		{name: "only delimited on empty lines", args: []string{"-s", "-d:", "-f1", blank}},
		{name: "only delimited picks nothing", args: []string{"-s", "-d:", "-f9", f}},
		{name: "fields with no final newline", args: []string{"-d:", "-f2", nonl}},
		{name: "fields from an empty file", args: []string{"-d:", "-f1", empty}},
		{name: "unterminated final record", args: []string{"-d:", "-f1", part}},
		{name: "unterminated final record second field", args: []string{"-d:", "-f2", part}},
		{name: "unterminated final record beyond", args: []string{"-d:", "-f5", part}},
		{name: "unterminated final record suppressed", args: []string{"-s", "-d:", "-f1", part}},

		{name: "empty delimiter is NUL", args: []string{"-d", "", "-f1", nul}},
		{name: "empty delimiter second field", args: []string{"-d", "", "-f2", nul}},
		{name: "delimiter is a letter", args: []string{"-da", "-f2", f}},
		{name: "delimiter equal to the line delimiter", args: []string{"-d", "\n", "-f1", f}},
		{name: "delimiter equal to the line delimiter open range", args: []string{"-d", "\n", "-f1-", f}},
		{name: "delimiter equal to the line delimiter beyond", args: []string{"-d", "\n", "-f9", f}},
		{name: "delimiter equal to the line delimiter suppressed", args: []string{"-s", "-d", "\n", "-f1", f}},
		{name: "delimiter equal to the line delimiter no delimiter at all", args: []string{"-d", "\n", "-f2"}, stdin: "abc"},
		{name: "delimiter equal to the line delimiter suppressed no delimiter", args: []string{"-s", "-d", "\n", "-f1"}, stdin: "abc"},
		{name: "last delimiter wins", args: []string{"-d,", "-d:", "-f2", f}},

		{name: "zero terminated bytes", args: []string{"-z", "-b1", nul}},
		{name: "zero terminated fields", args: []string{"-z", "-d:", "-f2", nul}},
		{name: "zero terminated long", args: []string{"--zero-terminated", "-d:", "-f1", nul}},
		{name: "zero terminated with a NUL delimiter", args: []string{"-z", "-d", "", "-f1", nul}},
		{name: "zero terminated output delimiter", args: []string{"-z", "-d:", "-f1,2", "--output-delimiter=X", nul}},
		{name: "zero terminated unterminated buffered", args: []string{"-z", "-d:", "-f2"}, stdin: "ab:"},
		{name: "zero terminated unterminated unbuffered", args: []string{"-z", "-d:", "-f1"}, stdin: "ab:"},
		{name: "zero terminated unterminated suppressed", args: []string{"-z", "-s", "-d:", "-f1"}, stdin: "ab:"},
		{name: "zero terminated unterminated with content", args: []string{"-z", "-d:", "-f5"}, stdin: "ab:cd"},
		{name: "newline terminated unterminated buffered", args: []string{"-d:", "-f2"}, stdin: "ab:"},

		{name: "no list", args: []string{f}},
		{name: "two lists", args: []string{"-b1", "-f1", f}},
		{name: "two lists same kind", args: []string{"-f1", "-f2", f}},
		{name: "byte zero", args: []string{"-b", "0", f}},
		{name: "field zero", args: []string{"-f", "0", f}},
		{name: "byte zero in a range", args: []string{"-b", "0-3", f}},
		{name: "decreasing range", args: []string{"-b", "3-1", f}},
		{name: "field decreasing range", args: []string{"-f", "3-1", "-d:", f}},
		{name: "range to zero", args: []string{"-b", "1-0", f}},
		{name: "leading range to zero", args: []string{"-b", "-0", f}},
		{name: "lone dash", args: []string{"-b", "-", f}},
		{name: "two dashes", args: []string{"-b", "1-2-3", f}},
		{name: "two dashes in a field list", args: []string{"-f", "1-2-3", "-d:", f}},
		{name: "empty list", args: []string{"-b", "", f}},
		{name: "trailing comma", args: []string{"-b", "1,", f}},
		{name: "empty element", args: []string{"-b", "1,,3", f}},
		{name: "lone comma", args: []string{"-b", ",", f}},
		{name: "leading blank", args: []string{"-b", " 3", f}},
		{name: "trailing blank", args: []string{"-b", "3 ", f}},
		{name: "newline is not a separator", args: []string{"-b", "1\n3", f}},
		{name: "not a number", args: []string{"-b", "x", f}},
		{name: "trailing garbage", args: []string{"-b", "1x", f}},
		{name: "garbage after a dash", args: []string{"-b", "1-x", f}},
		{name: "field not a number", args: []string{"-f", "x", "-d:", f}},
		{name: "plus is not accepted", args: []string{"-b", "+3", f}},
		{name: "too large", args: []string{"-b", "99999999999999999999", f}},
		{name: "too large in a range", args: []string{"-b", "1-99999999999999999999", f}},
		{name: "uintmax is too large", args: []string{"-b", "18446744073709551615", f}},
		{name: "past uintmax", args: []string{"-b", "18446744073709551616", f}},
		{name: "two too-large numbers name the first", args: []string{"-b", "99999999999999999999,88888888888888888888", f}},
		{name: "field too large", args: []string{"-f", "99999999999999999999", "-d:", f}},

		{name: "delimiter without fields", args: []string{"-b1", "-d:", f}},
		{name: "delimiter before the list", args: []string{"-d:", "-b1", f}},
		{name: "tab delimiter still counts as specified", args: []string{"-d", "\t", "-b1", f}},
		{name: "suppress without fields", args: []string{"-b1", "-s", f}},
		{name: "delimiter fault beats the suppress fault", args: []string{"-b1", "-d:", "-s", f}},
		{name: "list fault waits for the mode faults", args: []string{"-b0", "-d:", f}},
		{name: "list fault after a good mode", args: []string{"-z", "-b0", f}},
		{name: "no list beats everything", args: []string{"-s", "-d:", f}},
		{name: "multi-character delimiter", args: []string{"-d::", "-f1", f}},
		{name: "multi-character delimiter is found during the scan", args: []string{"-d::", "-f1", "-x", f}},
		{name: "delimiter fault beats a later list fault", args: []string{"-f0", "-d::", f}},

		{name: "no operand reads stdin", args: []string{"-b1"}, stdin: "abc\ndef\n"},
		{name: "lone dash is stdin", args: []string{"-b1", "-"}, stdin: "abc\n"},
		{name: "dashdash", args: []string{"-b1", "--", f}},
		{name: "two files", args: []string{"-b1", f, f}},
		{name: "two files do not join", args: []string{"-b1", nonl, f}},
		{name: "fields do not join across files", args: []string{"-d:", "-f2", part, f}},
		{name: "empty operand", args: []string{"-b1", ""}},
		{name: "missing file", args: []string{"-b1", missing}},
		{name: "missing then good", args: []string{"-b1", missing, f}},
		{name: "good then missing", args: []string{"-b1", f, missing}},
		{name: "operand that is not valid UTF-8", args: []string{"-d:", "-f2", raw}, rawByteName: true},
		{name: "missing name that needs quoting", args: []string{"-b1", filepath.Join(dir, "no such")}},
		{name: "directory", args: []string{"-b1", d}},
		{name: "directory then a file", args: []string{"-b1", d, f}},

		{name: "invalid short option", args: []string{"-x"}},
		{name: "unrecognized long option", args: []string{"--foo"}},
		{name: "unrecognized long option with a value", args: []string{"--foo=bar"}},
		{name: "short option needs a value", args: []string{"-d"}},
		{name: "long delimiter needs a value", args: []string{"--delimiter"}},
		{name: "output delimiter needs a value", args: []string{"--output-delimiter"}},
		{name: "flag rejects a glued value", args: []string{"--complement=x", "-b1", f}},
		{name: "empty long name is ambiguous", args: []string{"--=x"}},
		{name: "c is ambiguous", args: []string{"--c", "1", f}},
		{name: "o is ambiguous", args: []string{"--o"}},
		{name: "unique prefix bytes", args: []string{"--by", "1", f}},
		{name: "unique prefix zero", args: []string{"--z", "-b1", nul}},
		{name: "n has no long name", args: []string{"--n", "-b1", f}},
		{name: "help rejects a glued value", args: []string{"--help=x"}},
		{name: "version rejects a glued value", args: []string{"--version=x"}},
		{name: "posix operand then option", args: []string{f, "-b1"}, env: []string{"POSIXLY_CORRECT=1"}},
		{name: "posix option before the operand", args: []string{"-b1", f}, env: []string{"POSIXLY_CORRECT=1"}},

		{name: "stdout closed", args: []string{"-b1", f}, stdout: stdoutClosed},
		{name: "stdout full", args: []string{"-b1", f}, stdout: stdoutFull},
		{name: "stdout closed with a large output", args: []string{"-d:", "-f2", big}, stdout: stdoutClosed},
		{name: "stdout full with a large output", args: []string{"-d:", "-f2", big}, stdout: stdoutFull},
		{name: "stdout closed with nothing to write", args: []string{"-b1", empty}, stdout: stdoutClosed},
		{name: "stdout closed with a missing file", args: []string{"-b1", missing}, stdout: stdoutClosed},

		{name: "stdin larger than one read block", args: []string{"-b", "1-3"}, stdin: strings.Repeat("abcdef\n", 20000)},
		{name: "fields across read blocks", args: []string{"-d:", "-f2"}, stdin: strings.Repeat("alpha:beta:gamma\n", 8000)},
		{name: "ranges crossing reads", args: []string{"-b2-4,65535-65539,131071-", "--output-delimiter=::"}, stdin: strings.Repeat("x", 131075)},
		{name: "a line longer than one read block", args: []string{"-d:", "-f2"}, stdin: strings.Repeat("x", 70000) + ":tail\n"},
		{name: "a field longer than one read block", args: []string{"-d:", "-f1"}, stdin: strings.Repeat("y", 70000) + ":tail\n"},
	}
}

func TestCutParity(t *testing.T) {
	requireParity(t, "cut", cutCases(t))
}

func TestCutHelpVersion(t *testing.T) {
	requireHelp(t, "cut", []string{"--help"}, 0)
	requireHelp(t, "cut", []string{"--he"}, 0)
	requireVersion(t, "cut", []string{"--version"}, 0)
	requireVersion(t, "cut", []string{"--vers"}, 0)
}

func TestCutStreamsBeforeEOF(t *testing.T) {
	for _, flags := range [][]string{{"-b1-"}, {"-c1-"}, {"-n", "-b1-"}} {
		t.Run(strings.Join(flags, "_"), func(t *testing.T) { testCutStreamsBeforeEOF(t, flags) })
	}
}

func testCutStreamsBeforeEOF(t *testing.T, flags []string) {
	argv := crossArgv(fernBin(t, "cut"), flags...)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "LC_ALL=C.UTF-8")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	prefix := strings.Repeat("x", 131072)
	wrote := make(chan error, 1)
	go func() { _, err := io.WriteString(in, prefix); wrote <- err }()
	got := make([]byte, len(prefix))
	_, readErr := io.ReadFull(out, got)
	in.Close()
	tail, tailErr := io.ReadAll(out)
	waitErr := cmd.Wait()
	if err := <-wrote; err != nil {
		t.Fatal(err)
	}
	if readErr != nil || tailErr != nil || waitErr != nil {
		t.Fatalf("reading unterminated record: %v, tail: %v, wait: %v", readErr, tailErr, waitErr)
	}
	if string(got) != prefix || string(tail) != "\n" {
		t.Fatal("selected bytes or final delimiter changed")
	}
}
