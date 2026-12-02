package coreutils

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func headFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func init() {
	registerCorpus("head", headCases)
}

func headCases(t *testing.T) []invocation {
	dir := t.TempDir()
	var b strings.Builder
	for i := 1; i <= 20; i++ {
		b.WriteString(itoa(i))
		b.WriteByte('\n')
	}
	s20 := headFile(t, dir, "s20", b.String())
	b.Reset()
	for i := 1; i <= 400; i++ {
		b.WriteString(itoa(i))
		b.WriteByte('\n')
	}
	s400 := headFile(t, dir, "s400", b.String())
	nonl := headFile(t, dir, "nonl", "a\nb\nc")
	empty := headFile(t, dir, "e0", "")
	nul := headFile(t, dir, "nul", "a\x00b\x00c\x00")
	spaced := headFile(t, dir, "f name", "x\n")
	unicodeName := headFile(t, dir, "é\nβ", "line\n")
	quoted := headFile(t, dir, "f'n", "x\n")
	raw := rawByteFile(t, dir, "x\n")
	missing := filepath.Join(dir, "nosuch")
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := filepath.Join(dir, "d")
	big := headFile(t, dir, "big", strings.Repeat("0123456789\n", 5000))
	seekText := seqLines(5000)
	seek := headFile(t, dir, "seek", seekText)
	seekNonl := headFile(t, dir, "seeknonl", seekText[:len(seekText)-1])
	seekNul := headFile(t, dir, "seeknul", strings.ReplaceAll(seekText, "\n", "\x00"))
	straddle := headFile(t, dir, "straddle", strings.Repeat("a", 99999)+"\n"+strings.Repeat("b", 10)+"\n")
	blockLines := headFile(t, dir, "block-lines", strings.Repeat("x\n", 131073))
	blockNonl := headFile(t, dir, "block-nonl", strings.Repeat("x\n", 131072)+"x")
	blockNul := headFile(t, dir, "block-nul", strings.Repeat("x\x00", 131073))

	return []invocation{
		{name: "default ten lines", args: []string{s20}},
		{name: "n with a space", args: []string{"-n", "3", s20}},
		{name: "n glued", args: []string{"-n3", s20}},
		{name: "long lines", args: []string{"--lines", "3", s20}},
		{name: "long lines glued", args: []string{"--lines=3", s20}},
		{name: "c with a space", args: []string{"-c", "5", s20}},
		{name: "c glued", args: []string{"-c5", s20}},
		{name: "long bytes", args: []string{"--bytes=5", s20}},
		{name: "zero lines", args: []string{"-n", "0", s20}},
		{name: "zero bytes", args: []string{"-c", "0", s20}},
		{name: "plus is accepted", args: []string{"-n", "+3", s20}},
		{name: "leading blank is accepted", args: []string{"-n", " 3", s20}},
		{name: "leading zero is decimal", args: []string{"-n", "010", s20}},
		{name: "count larger than the file", args: []string{"-n", "500", s20}},
		{name: "bytes larger than the file", args: []string{"-c", "500", s20}},
		{name: "last count wins", args: []string{"-n", "2", "-n", "3", s20}},
		{name: "bytes then lines", args: []string{"-c", "3", "-n", "2", s20}},
		{name: "lines then bytes", args: []string{"-n", "2", "-c", "3", s20}},

		{name: "elide lines", args: []string{"-n", "-3", s20}},
		{name: "elide an exact block of lines", args: []string{"-n", "-32768", blockLines}},
		{name: "elide two blocks of lines", args: []string{"-n", "-65536", blockLines}},
		{name: "elide all lines across blocks", args: []string{"-n", "-131073", blockLines}},
		{name: "elide an unterminated tail across blocks", args: []string{"-n", "-32769", blockNonl}},
		{name: "elide NUL records across blocks", args: []string{"-z", "-n", "-65537", blockNul}},
		{name: "elide across blocks before a missing file", args: []string{"-n", "-65536", blockLines, missing}},
		{name: "elide the largest line count from a directory", args: []string{"-n", "-18446744073709551615", d}},
		{name: "elide the largest line count from a missing file", args: []string{"-n", "-18446744073709551615", missing}},
		{name: "elide the largest line count from stdin", args: []string{"-n", "-18446744073709551615"}, stdin: "a\nb\n"},
		{name: "elide zero lines", args: []string{"-n", "-0", s20}},
		{name: "elide bytes", args: []string{"-c", "-5", s20}},
		{name: "elide zero bytes", args: []string{"-c", "-0", s20}},
		{name: "elide more lines than there are", args: []string{"-n", "-100", s20}},
		{name: "elide more bytes than there are", args: []string{"-c", "-1000", s20}},
		{name: "elide from an empty file", args: []string{"-n", "-5", empty}},
		{name: "elide bytes from an empty file", args: []string{"-c", "-5", empty}},
		{name: "elide the unterminated tail", args: []string{"-n", "-1", nonl}},
		{name: "elide two with an unterminated tail", args: []string{"-n", "-2", nonl}},
		{name: "elide all with an unterminated tail", args: []string{"-n", "-3", nonl}},
		{name: "elide bytes with an unterminated tail", args: []string{"-c", "-1", nonl}},
		{name: "elide across a large file", args: []string{"-n", "-4", s400}},
		{name: "elide bytes across a large file", args: []string{"-c", "-4", s400}},

		{name: "seekable elide lines", args: []string{"-n", "-3", seek}},
		{name: "seekable elide bytes", args: []string{"-c", "-3", seek}},
		{name: "seekable elide a whole block of lines", args: []string{"-n", "-2000", seek}},
		{name: "seekable elide a whole block of bytes", args: []string{"-c", "-20000", seek}},
		{name: "seekable elide zero lines", args: []string{"-n", "-0", seek}},
		{name: "seekable elide zero bytes", args: []string{"-c", "-0", seek}},
		{name: "seekable elide more lines than there are", args: []string{"-n", "-99999", seek}},
		{name: "seekable elide more bytes than there are", args: []string{"-c", "-99999", seek}},
		{name: "seekable elide exactly the line count", args: []string{"-n", "-5000", seek}},
		{name: "seekable elide exactly the file's size", args: []string{"-c", "-" + itoa(len(seekText)), seek}},
		{name: "seekable elide one byte less than the file", args: []string{"-c", "-" + itoa(len(seekText)-1), seek}},
		{name: "seekable elide one byte more than the file", args: []string{"-c", "-" + itoa(len(seekText)+1), seek}},
		{name: "seekable elide an unterminated tail", args: []string{"-n", "-1", seekNonl}},
		{name: "seekable elide zero lines with an unterminated tail", args: []string{"-n", "-0", seekNonl}},
		{name: "seekable elide bytes with an unterminated tail", args: []string{"-c", "-1", seekNonl}},
		{name: "seekable elide NUL-terminated lines", args: []string{"-z", "-n", "-3", seekNul}},
		{name: "seekable elide with no terminator to find", args: []string{"-z", "-n", "-1", seek}},
		{name: "seekable elide across a line longer than a read block", args: []string{"-n", "-2", straddle}},
		{name: "seekable elide inside a line longer than a read block", args: []string{"-n", "-1", straddle}},
		{name: "seekable file with headers", args: []string{"-n", "-3", seek, seekNonl}},
		{name: "seekable file then a pipe", args: []string{"-n", "-3", seek, "-"}, stdin: "p\nq\nr\ns\n"},
		{name: "pipe then a seekable file", args: []string{"-c", "-3", "-", seek}, stdin: "abcdef"},
		{name: "piped elide falls back to streaming", args: []string{"-n", "-3"}, stdin: seekText},
		{name: "piped elide bytes falls back to streaming", args: []string{"-c", "-3"}, stdin: seekText},
		{name: "presumed pipe elides by streaming", args: []string{"---presume-input-pipe", "-n", "-3", seek}},
		{name: "presumed pipe elides bytes by streaming", args: []string{"---presume-input-pipe", "-c", "-3", seek}},
		{name: "presumed pipe across a line longer than a read block", args: []string{"---presume-input-pipe", "-n", "-2"}, stdinPath: straddle},
		{name: "presumed pipe inside a line longer than a read block", args: []string{"---presume-input-pipe", "-n", "-1"}, stdinPath: straddle},
		{name: "seekable stdin elide lines", args: []string{"-n", "-3"}, stdinPath: seek},
		{name: "seekable stdin elide bytes", args: []string{"-c", "-3"}, stdinPath: seek},
		{name: "seekable stdin twice", args: []string{"-n", "-3", "-", "-"}, stdinPath: seek},
		{name: "seekable stdin twice by bytes", args: []string{"-c", "-3", "-", "-"}, stdinPath: seek},
		{name: "seekable stdin twice elided whole", args: []string{"-n", "-99999", "-", "-"}, stdinPath: seek},
		{name: "elide from a character device", args: []string{"-c", "-1", "/dev/null"}},

		{name: "b is 512", args: []string{"-c", "1b", s400}},
		{name: "k is 1024", args: []string{"-c", "1k", s400}},
		{name: "K is 1024", args: []string{"-c", "1K", s400}},
		{name: "kB is 1000", args: []string{"-c", "1kB", s400}},
		{name: "KiB is 1024", args: []string{"-c", "1KiB", s400}},
		{name: "MB", args: []string{"-c", "1MB", s400}},
		{name: "M", args: []string{"-c", "1M", s400}},
		{name: "m is M", args: []string{"-c", "1m", s400}},
		{name: "mB is MB", args: []string{"-c", "1mB", s400}},
		{name: "miB is MiB", args: []string{"-c", "1miB", s400}},
		{name: "m alone", args: []string{"-c", "m", s400}},
		{name: "m on lines", args: []string{"-n", "1m", s400}},
		{name: "m on all but the last bytes", args: []string{"-c", "-1m", s400}},
		{name: "m on all but the last lines", args: []string{"-n", "-1m", s400}},
		{name: "mb is not a suffix", args: []string{"-c", "1mb", s400}},
		{name: "mi is not a suffix", args: []string{"-c", "1mi", s400}},
		{name: "zero with a suffix too large for the type", args: []string{"-c", "0Y", s400}},
		{name: "zero lines with a suffix too large for the type", args: []string{"-n", "0Q", s400}},
		{name: "all but zero with a suffix too large for the type", args: []string{"-c", "-0R", s400}},
		{name: "plus before a suffix alone", args: []string{"-c", "+K", s400}},
		{name: "plus before a suffix alone on lines", args: []string{"-n", "+m", s400}},
		{name: "minus before a suffix alone", args: []string{"-c", "-K", s400}},
		{name: "KD is 1000", args: []string{"-c", "1KD", s400}},
		{name: "kD is 1000", args: []string{"-c", "1kD", s400}},
		{name: "KD alone", args: []string{"-c", "KD", s400}},
		{name: "MD is 1000000", args: []string{"-c", "1MD", s400}},
		{name: "mD is MD", args: []string{"-c", "1mD", s400}},
		{name: "KD on lines", args: []string{"-n", "1KD", s400}},
		{name: "KD on all but the last bytes", args: []string{"-c", "-1KD", s400}},
		{name: "KD on all but the last lines", args: []string{"-n", "-1KD", s400}},
		{name: "D alone is not a suffix", args: []string{"-c", "1D", s400}},
		{name: "bD is not a suffix", args: []string{"-c", "1bD", s400}},
		{name: "KDB is not a suffix", args: []string{"-c", "1KDB", s400}},
		{name: "KiD is not a suffix", args: []string{"-c", "1KiD", s400}},
		{name: "zero with ZD", args: []string{"-c", "0ZD", s400}},
		{name: "ZD is too large", args: []string{"-c", "1ZD", s400}},
		{name: "the largest count with KD", args: []string{"-c", "18446744073709551KD", s400}},
		{name: "past the largest count with KD", args: []string{"-c", "18446744073709552KD", s400}},
		{name: "lines take suffixes too", args: []string{"-n", "1b", s20}},
		{name: "B alone is not a suffix", args: []string{"-c", "1B", s20}},
		{name: "Ki without B is not a suffix", args: []string{"-n", "1Ki", s20}},
		{name: "Y overflows", args: []string{"-n", "1Y", s20}},

		{name: "not a number", args: []string{"-n", "x", s20}},
		{name: "trailing garbage", args: []string{"-n", "1x", s20}},
		{name: "hex is not accepted", args: []string{"-n", "0x10", s20}},
		{name: "exponent is not accepted", args: []string{"-n", "1e3", s20}},
		{name: "trailing blank", args: []string{"-n", "3 ", s20}},
		{name: "blank before the sign", args: []string{"-n", " -3", s20}},
		{name: "blank after the sign", args: []string{"-n", "+ 3", s20}},
		{name: "double sign", args: []string{"-n", "++1", s20}},
		{name: "empty count", args: []string{"-n", "", s20}},
		{name: "empty byte count", args: []string{"-c", "", s20}},
		{name: "bare minus is not a number", args: []string{"-n", "-", s20}},
		{name: "elide garbage", args: []string{"-n", "-3x", s20}},
		{name: "elide with a suffix", args: []string{"-n", "-3b", s20}},
		{name: "far too many lines", args: []string{"-n", "99999999999999999999", s20}},
		{name: "uintmax lines", args: []string{"-n", "18446744073709551615", s20}},
		{name: "past uintmax lines", args: []string{"-n", "18446744073709551616", s20}},
		{name: "uintmax bytes", args: []string{"-c", "18446744073709551615", s20}},
		{name: "past uintmax bytes", args: []string{"-c", "18446744073709551616", s20}},
		{name: "elide uintmax lines", args: []string{"-n", "-18446744073709551615", s20}},
		{name: "elide past uintmax lines", args: []string{"-n", "-18446744073709551616", s20}},
		{name: "elide off_t max bytes", args: []string{"-c", "-9223372036854775807", s20}},
		{name: "elide past off_t max bytes", args: []string{"-c", "-9223372036854775808", s20}},
		{name: "elide uintmax bytes", args: []string{"-c", "-18446744073709551615", s20}},
		{name: "past off_t max bytes is fine unelided", args: []string{"-c", "9223372036854775808", s20}},
		{name: "elide off_t max lines", args: []string{"-n", "-9223372036854775808", s20}},

		{name: "two files get headers", args: []string{"-n", "2", s20, s20}},
		{name: "three files", args: []string{"-n", "2", s20, s20, s20}},
		{name: "verbose forces a header", args: []string{"-v", "-n", "1", s20}},
		{name: "quiet suppresses headers", args: []string{"-q", "-n", "1", s20, s20}},
		{name: "silent suppresses headers", args: []string{"--silent", "-n", "1", s20, s20}},
		{name: "long quiet", args: []string{"--quiet", "-n", "1", s20, s20}},
		{name: "long verbose", args: []string{"--verbose", "-n", "1", s20}},
		{name: "quiet then verbose", args: []string{"-q", "-v", "-n", "1", s20, s20}},
		{name: "verbose then quiet", args: []string{"-v", "-q", "-n", "1", s20, s20}},
		{name: "headers around an empty file", args: []string{empty, empty}},
		{name: "verbose on an empty file", args: []string{"-v", empty}},
		{name: "header for stdin", args: []string{"-n", "2", "-", s20}, stdin: "p\nq\nr\n"},

		{name: "no operand reads stdin", stdin: "a\nb\nc\n"},
		{name: "lone dash is stdin", args: []string{"-"}, stdin: "a\nb\n"},
		{name: "dashdash alone", args: []string{"--"}, stdin: "a\nb\n"},
		{name: "dashdash then an option-looking name", args: []string{"-n", "2", "--", "-3"}},
		{name: "empty operand", args: []string{""}},
		{name: "empty operand among others", args: []string{"-n", "1", "", s20}},
		{name: "operand that is not valid UTF-8", args: []string{raw}, rawByteName: true},
		{name: "verbose header of a name that is not valid UTF-8", args: []string{"-v", raw}, rawByteName: true},
		{name: "name with a space", args: []string{"-v", spaced}},
		{name: "name with a quote", args: []string{"-v", quoted}},
		{name: "UTF-8 name with embedded newline", args: []string{"-v", unicodeName}, env: []string{"LC_ALL=C.UTF-8"}},
		{name: "C locale name with embedded newline", args: []string{"-v", unicodeName}, env: []string{"LC_ALL=C"}},
		{name: "missing file", args: []string{missing}},
		{name: "missing file then a good one", args: []string{"-n", "2", missing, s20}},
		{name: "good file then a missing one", args: []string{"-n", "2", s20, missing}},
		{name: "missing between two good ones", args: []string{"-n", "2", s20, missing, s20}},
		{name: "two missing files", args: []string{"-n", "2", missing, missing}},
		{name: "missing name that needs quoting", args: []string{filepath.Join(dir, "no such")}},
		{name: "missing name with a quote", args: []string{filepath.Join(dir, "no'such")}},
		{name: "missing name that is not valid UTF-8", args: []string{filepath.Join(dir, "no\xffsuch")}},

		{name: "directory", args: []string{d}},
		{name: "directory then a file", args: []string{"-n", "3", d, s20}},
		{name: "directory with a zero count", args: []string{"-n", "0", d}},
		{name: "directory with a zero byte count", args: []string{"-c", "0", d}},
		{name: "directory elided", args: []string{"-n", "-1", d}},

		{name: "zero terminated", args: []string{"-z", "-n", "2", nul}},
		{name: "zero terminated long", args: []string{"--zero-terminated", "-n", "2", nul}},
		{name: "zero terminated prefix", args: []string{"--zero", "-n", "2", nul}},
		{name: "zero terminated bytes", args: []string{"-z", "-c", "3", nul}},
		{name: "zero terminated headers", args: []string{"-z", "-v", "-n", "1", nul, nul}},
		{name: "zero terminated elision", args: []string{"-z", "-n", "-1", nul}},
		{name: "newline is not a terminator under -z", args: []string{"-z", "-n", "1", s20}},

		{name: "obsolete count", args: []string{"-3", s20}},
		{name: "obsolete zero", args: []string{"-0", s20}},
		{name: "obsolete two digits", args: []string{"-12", s20}},
		{name: "obsolete bytes", args: []string{"-5c", s20}},
		{name: "obsolete lines", args: []string{"-5l", s20}},
		{name: "obsolete blocks", args: []string{"-1b", s400}},
		{name: "obsolete kibibytes", args: []string{"-1k", s400}},
		{name: "obsolete mebibytes", args: []string{"-1m", s400}},
		{name: "obsolete two blocks", args: []string{"-2b", s400}},
		{name: "obsolete blocks then bytes", args: []string{"-1bc", s400}},
		{name: "obsolete bytes then blocks", args: []string{"-1cb", s400}},
		{name: "obsolete lines then blocks", args: []string{"-1lb", s400}},
		{name: "obsolete lines then bytes", args: []string{"-1lc", s400}},
		{name: "obsolete bytes then lines", args: []string{"-1cl", s400}},
		{name: "obsolete quiet", args: []string{"-5q", s20}},
		{name: "obsolete quiet then verbose", args: []string{"-5qv", s20}},
		{name: "obsolete verbose then quiet", args: []string{"-1vq", s400}},
		{name: "obsolete repeated flag", args: []string{"-1qq", s400}},
		{name: "obsolete bytes then quiet", args: []string{"-5cq", s20}},
		{name: "obsolete zero terminated", args: []string{"-1z", nul}},
		{name: "obsolete then a real option", args: []string{"-5", "-c", "3", s20}},
		{name: "obsolete with two files", args: []string{"-5", s20, s20}},
		{name: "obsolete overflow", args: []string{"-9999999999999999999999", s20}},
		{name: "obsolete past uintmax", args: []string{"-18446744073709551616", s20}},
		{name: "obsolete bad suffix", args: []string{"-5x", s20}},
		{name: "obsolete bad suffix after a good one", args: []string{"-5cx", s20}},
		{name: "obsolete bad suffix after a multiplier", args: []string{"-1kx", s400}},
		{name: "obsolete digit after a suffix", args: []string{"-1c2", s20}},
		{name: "obsolete letter that is not a suffix", args: []string{"-1n", s400}},
		{name: "two obsolete counts", args: []string{"-1", "-2", s20}},
		{name: "obsolete after an option", args: []string{"-c", "5", "-3", s20}},
		{name: "obsolete after an obsolete", args: []string{"-5c", "-3", s20}},
		{name: "obsolete after an operand", args: []string{s20, "-5"}},
		{name: "obsolete after a dash operand", args: []string{"-", "-5", s20}},
		{name: "digit inside a cluster", args: []string{"-q5", s20}},
		{name: "sign is not the obsolete form", args: []string{"-+5", s20}},

		{name: "invalid short option", args: []string{"-x"}},
		{name: "invalid short option in a cluster", args: []string{"-qx", s20}},
		{name: "unrecognized long option", args: []string{"--foo"}},
		{name: "unrecognized long option with a value", args: []string{"--foo=bar"}},
		{name: "short option needs a value", args: []string{"-n"}},
		{name: "long option needs a value", args: []string{"--lines"}},
		{name: "long bytes needs a value", args: []string{"--bytes"}},
		{name: "flag rejects a glued value", args: []string{"--verbose=x", s20}},
		{name: "help rejects a glued value", args: []string{"--help=x"}},
		{name: "version rejects a glued value", args: []string{"--version=x"}},
		{name: "empty long name is ambiguous", args: []string{"--=x"}},
		{name: "v is ambiguous between verbose and version", args: []string{"--v", s20}},
		{name: "unique prefix lines", args: []string{"--li", "3", s20}},
		{name: "one letter prefix lines", args: []string{"--l", "3", s20}},
		{name: "unique prefix silent", args: []string{"--s", s20}},
		{name: "hidden option in full", args: []string{"---presume-input-pipe", s20}},
		{name: "hidden option by prefix", args: []string{"---p", s20}, stdin: "a\n"},
		{name: "hidden option as a bare dash name", args: []string{"---", s20}},
		{name: "hidden option does not match without its dash", args: []string{"--p", s20}},
		{name: "hidden option prefix without its dash", args: []string{"--presume", s20}},
		{name: "hidden option changes nothing", args: []string{"---presume-input-pipe", "-n", "-3", s20}},
		{name: "posix operand then option", args: []string{s20, "-n", "1"}, env: []string{"POSIXLY_CORRECT=1"}},
		{name: "posix option before the operand", args: []string{"-n", "1", s20}, env: []string{"POSIXLY_CORRECT=1"}},

		{name: "stdout closed", args: []string{"-n", "1", s20}, stdout: stdoutClosed},
		{name: "stdout full", args: []string{"-n", "1", s20}, stdout: stdoutFull},
		{name: "stdout closed with a large output", args: []string{"-n", "5000", big}, stdout: stdoutClosed},
		{name: "stdout full with a large output", args: []string{"-n", "5000", big}, stdout: stdoutFull},
		{name: "stdout closed with nothing to write", args: []string{"-n", "0", s20}, stdout: stdoutClosed},
		{name: "stdout closed with a missing file", args: []string{missing}, stdout: stdoutClosed},

		{name: "stdin lines", args: []string{"-n", "2"}, stdin: "1\n2\n3\n4\n"},
		{name: "stdin bytes", args: []string{"-c", "3"}, stdin: "12345"},
		{name: "stdin elide lines", args: []string{"-n", "-2"}, stdin: "1\n2\n3\n4\n"},
		{name: "stdin elide bytes", args: []string{"-c", "-2"}, stdin: "12345"},
		{name: "stdin elide zero bytes", args: []string{"-c", "-0"}, stdin: "12345"},
		{name: "stdin empty", stdin: ""},
		{name: "stdin with no trailing newline", args: []string{"-n", "5"}, stdin: "a\nb"},
		{name: "stdin larger than one read block", args: []string{"-n", "3"}, stdin: strings.Repeat("x\n", 40000)},
		{name: "stdin bytes across read blocks", args: []string{"-c", "70000"}, stdin: strings.Repeat("y", 100000)},
		{name: "stdin elide across read blocks", args: []string{"-n", "-2"}, stdin: strings.Repeat("z\n", 40000)},
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func TestHeadParity(t *testing.T) {
	requireParity(t, "head", headCases(t))
}

func TestHeadStdinOffset(t *testing.T) {
	gnu, _ := gnuDir(t)
	bins := []string{filepath.Join(gnu, "head"), fernBin(t, "head")}
	dir := t.TempDir()
	for _, content := range []string{"a\nb\nc", seqLines(5000), strings.Repeat("x\n", 131073), strings.Repeat("x", 9000)} {
		path := headFile(t, dir, "offset", content)
		for _, start := range []int64{0, 13} {
			for _, args := range [][]string{{"-n", "-0"}, {"-n", "-1"}, {"-n", "-5000"}, {"-n", "-65536"}, {"-n", "-999999"}, {"-n", "-18446744073709551615"}, {"-c", "-2"}, {"-c", "2", "-", "-"}, {"-n", "1", "-", "-"}} {
				var wantOut, wantErr []byte
				var wantPos int64
				for i, bin := range bins {
					f, err := os.Open(path)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := f.Seek(start, io.SeekStart); err != nil {
						f.Close()
						t.Fatal(err)
					}
					cmd := exec.Command(bin, args...)
					cmd.Args[0] = "head"
					cmd.Env = append(os.Environ(), "LC_ALL=C")
					cmd.Stdin = f
					var out, diagnostic bytes.Buffer
					cmd.Stdout, cmd.Stderr = &out, &diagnostic
					runErr := cmd.Run()
					pos, seekErr := f.Seek(0, io.SeekCurrent)
					f.Close()
					if runErr != nil || seekErr != nil {
						t.Fatalf("head %v: run=%v seek=%v stderr=%q", args, runErr, seekErr, diagnostic.Bytes())
					}
					if i == 0 {
						wantOut, wantErr, wantPos = out.Bytes(), diagnostic.Bytes(), pos
					} else if !bytes.Equal(out.Bytes(), wantOut) || !bytes.Equal(diagnostic.Bytes(), wantErr) || pos != wantPos {
						t.Errorf("head %v from %d: stdout equal=%t stderr equal=%t offset=%d, GNU offset=%d", args, start, bytes.Equal(out.Bytes(), wantOut), bytes.Equal(diagnostic.Bytes(), wantErr), pos, wantPos)
					}
				}
			}
		}
	}
}

func TestHeadSeekableMatchesStreaming(t *testing.T) {
	bin := fernBin(t, "head")
	fixtures := map[string]string{
		"lines":            seqLines(5000),
		"unterminated":     strings.TrimSuffix(seqLines(5000), "\n"),
		"terminators only": strings.Repeat("\n", 9000),
		"no terminator":    strings.Repeat("x", 9000),
		"one long line":    strings.Repeat("a", 99999) + "\n" + strings.Repeat("b", 10) + "\n",
		"block boundary":   strings.Repeat("y", 65535) + "\n" + strings.Repeat("z", 65535) + "\n",
		"nul records":      strings.ReplaceAll(seqLines(5000), "\n", "\x00"),
	}
	counts := []string{"0", "1", "2", "3", "9", "4999", "5000", "5001", "65535", "65536", "65537", "18446744073709551615"}
	dir := t.TempDir()
	for name, content := range fixtures {
		path := headFile(t, dir, strings.ReplaceAll(name, " ", "_"), content)
		counts := append(append([]string{}, counts...), itoa(len(content)), itoa(len(content)-1))
		for _, flag := range []string{"-n", "-c"} {
			for _, z := range [][]string{nil, {"-z"}} {
				for _, n := range counts {
					opts := append(append([]string{}, z...), flag, "-"+n)
					t.Run(name+" "+strings.Join(opts, " "), func(t *testing.T) {
						seekable := invocation{args: append(append([]string{}, opts...), path)}.run(t, bin, "head")
						onStdin := invocation{args: opts, stdinPath: path}.run(t, bin, "head")
						piped := invocation{args: opts, stdin: content}.run(t, bin, "head")
						forced := invocation{args: append([]string{"---presume-input-pipe"}, append(append([]string{}, opts...), path)...)}.run(t, bin, "head")
						for _, other := range []struct {
							who string
							got outcome
						}{
							{"the same file on stdin", onStdin},
							{"the same bytes through a pipe", piped},
							{"the same file with the seek refused", forced},
						} {
							if !bytes.Equal(seekable.stdout, other.got.stdout) {
								t.Errorf("head %s: the operand seeks and %s streams, and they differ\n  seek: %s\nstream: %s",
									quoteArgs(opts), other.who, quote(seekable.stdout), quote(other.got.stdout))
							}
							if seekable.how() != other.got.how() {
								t.Errorf("head %s: the operand %s and %s %s", quoteArgs(opts), seekable.how(), other.who, other.got.how())
							}
						}
					})
				}
			}
		}
	}
}

func TestHeadHelpVersion(t *testing.T) {
	requireHelp(t, "head", []string{"--help"}, 0)
	requireHelp(t, "head", []string{"--he"}, 0)
	requireHelp(t, "head", []string{"--help", "ignored"}, 0)
	requireVersion(t, "head", []string{"--version"}, 0)
	requireVersion(t, "head", []string{"--vers"}, 0)
}
