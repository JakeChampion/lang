package coreutils

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func splitSeed(t *testing.T, dir string) {
	t.Helper()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("in", "a\nb\nc\nd\ne\nf\ng\nh\ni\nj\n")
	write("uneven", "aaaa\nbb\nc\nddddddddddddd\ne\n")
	write("nonl", "a\nb\nc")
	write("empty", "")
	write("nul", "a\x00b\x00c\x00")
	write("big", strings.Repeat("q", 800))
	write("f name", "x\ny\n")
	write("f'n", "x\ny\n")
	seedRawByteName(t, dir, "x\ny\n")
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func splitCase(name string, args ...string) invocation {
	return invocation{name: name, args: args, seedTree: splitSeed}
}

func splitStdin(name, stdin string, args ...string) invocation {
	return invocation{name: name, args: args, stdin: stdin, seedTree: splitSeed}
}

func init() {
	registerCorpus("split", splitCases)
}

func splitCases(*testing.T) []invocation {
	return []invocation{
		splitCase("default 1000 lines", "in"),
		splitCase("lines", "-l", "3", "in"),
		splitCase("lines glued", "-l3", "in"),
		splitCase("lines long", "--lines=3", "in"),
		splitCase("lines one", "-l", "1", "in"),
		splitCase("lines more than the file", "-l", "100", "in"),
		splitCase("bytes", "-b", "4", "in"),
		splitCase("bytes one", "-b", "1", "in"),
		splitCase("bytes long", "--bytes=4", "in"),
		splitCase("bytes with a suffix", "-b", "1K", "in"),
		splitCase("bytes with a binary suffix", "-b", "1KiB", "in"),
		splitCase("bytes with the suffix m", "-b", "1m", "in"),
		splitCase("bytes with the suffix mB", "-b", "1mB", "in"),
		splitCase("bytes with the suffix miB", "-b", "1miB", "in"),
		splitCase("line bytes with the suffix m", "-C", "1m", "in"),
		splitCase("bytes with the suffix mb", "-b", "1mb", "in"),
		splitCase("lines take no suffix m", "-l", "1m", "in"),
		splitCase("bytes of zero with a suffix too large for the type", "-b", "0Y", "in"),
		splitCase("bytes with a plus before a suffix alone", "-b", "+K", "in"),
		splitCase("bytes with the suffix KD", "-b", "1KD", "in"),
		splitCase("bytes with the suffix kD", "-b", "1kD", "in"),
		splitCase("bytes with the suffix mD", "-b", "1mD", "in"),
		splitCase("line bytes with the suffix KD", "-C", "1KD", "in"),
		splitCase("bytes with the suffix D alone", "-b", "1D", "in"),
		splitCase("bytes with the suffix bD", "-b", "1bD", "in"),
		splitCase("bytes with the suffix KDB", "-b", "1KDB", "in"),
		splitCase("bytes with the suffix ZD", "-b", "1ZD", "in"),
		splitCase("lines take no suffix KD", "-l", "1KD", "in"),
		splitCase("bytes more than the file", "-b", "100", "in"),
		splitCase("line bytes", "-C", "4", "in"),
		splitCase("line bytes long", "--line-bytes=4", "in"),
		splitCase("line bytes one", "-C", "1", "in"),
		splitCase("line bytes uneven", "-C", "5", "uneven"),
		splitCase("line bytes uneven small", "-C", "3", "uneven"),
		splitCase("line bytes uneven large", "-C", "10", "uneven"),
		splitCase("line bytes more than the file", "-C", "100", "in"),

		splitCase("chunks one", "-n", "1", "in"),
		splitCase("chunks three", "-n", "3", "in"),
		splitCase("chunks seven", "-n", "7", "in"),
		splitCase("chunks equal to the size", "-n", "20", "in"),
		splitCase("chunks past the size", "-n", "30", "in"),
		splitCase("chunks long", "--number=3", "in"),
		splitCase("chunks uneven", "-n", "4", "uneven"),
		splitCase("chunks of an empty file", "-n", "3", "empty"),
		splitCase("chunks of an unterminated file", "-n", "3", "nonl"),
		splitCase("chunk to stdout", "-n", "2/3", "in"),
		splitCase("first chunk to stdout", "-n", "1/3", "in"),
		splitCase("last chunk to stdout", "-n", "3/3", "in"),
		splitCase("line chunks", "-n", "l/3", "in"),
		splitCase("line chunks one", "-n", "l/1", "in"),
		splitCase("line chunks four", "-n", "l/4", "in"),
		splitCase("line chunks six", "-n", "l/6", "in"),
		splitCase("line chunks equal to the size", "-n", "l/20", "in"),
		splitCase("line chunks uneven", "-n", "l/5", "uneven"),
		splitCase("line chunks of an empty file", "-n", "l/4", "empty"),
		splitCase("line chunks of an unterminated file", "-n", "l/10", "nonl"),
		splitCase("line chunks past the size", "-a", "1", "-n", "l/11", "in"),
		splitCase("line chunk to stdout", "-n", "l/2/3", "in"),
		splitCase("line chunk to stdout past the size", "-n", "l/2/30", "in"),
		splitCase("round robin", "-n", "r/3", "in"),
		splitCase("round robin one", "-n", "r/1", "in"),
		splitCase("round robin more files than records", "-n", "r/20", "in"),
		splitCase("round robin unterminated", "-n", "r/2", "nonl"),
		splitCase("round robin empty", "-n", "r/3", "empty"),
		splitCase("round robin to stdout", "-n", "r/2/3", "in"),
		splitCase("round robin to stdout unterminated", "-n", "r/1/2", "nonl"),

		splitCase("elide", "-e", "-n", "20", "in"),
		splitCase("elide round robin", "-e", "-n", "r/20", "in"),
		splitCase("elide reuses the names it skipped", "-e", "-n", "l/6", "in"),
		splitCase("elide with nothing to elide", "-e", "-n", "3", "in"),

		splitCase("suffix length one", "-a", "1", "-l", "3", "in"),
		splitCase("suffix length three", "-a", "3", "-l", "3", "in"),
		splitCase("suffix length long", "--suffix-length=3", "-l", "3", "in"),
		splitCase("suffix length zero is the default", "-a", "0", "-l", "3", "in"),
		splitCase("suffix length negative zero is the default", "-a", "-00", "-l", "3", "in"),
		splitCase("suffix length with a second sign", "-a", "-+1", "in"),
		splitCase("suffix length exhausted", "-a", "1", "-b", "1", "big"),
		splitCase("suffix widens past two letters", "-b", "1", "big"),
		splitCase("suffix widens with three declared", "-a", "3", "-b", "1", "big"),
		splitCase("numeric suffixes", "-d", "-l", "3", "in"),
		splitCase("numeric suffixes widen", "-d", "-b", "1", "big"),
		splitCase("numeric suffixes long", "--numeric-suffixes", "-l", "3", "in"),
		splitCase("numeric suffixes from", "--numeric-suffixes=5", "-l", "3", "in"),
		splitCase("numeric suffixes from does not widen", "--numeric-suffixes=5", "-b", "1", "big"),
		splitCase("numeric suffixes from with leading zeros", "--numeric-suffixes=007", "-a", "2", "-l", "3", "in"),
		splitCase("numeric suffix start beyond uint64", "--numeric-suffixes=18446744073709551616", "-a", "20", "-l", "3", "in"),
		splitCase("wide numeric start with insufficient suffix length", "--numeric-suffixes=18446744073709551616", "in"),
		splitCase("numeric suffixes from empty", "--numeric-suffixes=", "-l", "3", "in"),
		splitCase("bare decimal retains numeric start", "--numeric-suffixes=17", "-d", "-l", "3", "in"),
		splitCase("bare hex retains numeric start", "--numeric-suffixes=19", "-x", "-l", "3", "in"),
		splitCase("hex suffixes", "-x", "-l", "3", "in"),
		splitCase("hex suffixes widen", "-x", "-b", "1", "big"),
		splitCase("hex suffixes long", "--hex-suffixes", "-l", "3", "in"),
		splitCase("hex suffixes from digits", "--hex-suffixes=10", "-l", "3", "in"),
		splitCase("last suffix kind wins", "-d", "-x", "-l", "3", "in"),
		splitCase("additional suffix", "--additional-suffix=.txt", "-l", "3", "in"),
		splitCase("additional suffix empty", "--additional-suffix=", "-l", "3", "in"),
		splitCase("additional suffix with widening", "--additional-suffix=.q", "-b", "1", "big"),
		splitCase("suffix sized for the chunk count", "-n", "700", "big"),
		splitCase("suffix exactly sized for the chunk count", "-n", "676", "big"),
		splitCase("suffix one too small for the chunk count", "-n", "677", "big"),
		splitCase("declared suffix large enough for the chunks", "-a", "5", "-n", "700", "big"),

		splitCase("separator", "-t", "b", "-l", "2", "in"),
		splitCase("separator long", "--separator=b", "-l", "2", "in"),
		splitCase("separator nul", "-t", `\0`, "-l", "2", "nul"),
		splitCase("separator absent from the input", "-t", "Z", "-l", "2", "in"),
		splitCase("separator repeated identically", "-t", "b", "-t", "b", "-l", "2", "in"),
		splitCase("separator with line chunks", "-t", "b", "-n", "l/3", "in"),
		splitCase("separator with round robin", "-t", "b", "-n", "r/3", "in"),

		splitCase("verbose", "--verbose", "-l", "3", "in"),
		splitCase("verbose chunks", "--verbose", "-n", "4", "in"),
		splitCase("verbose elided chunks", "--verbose", "-e", "-n", "20", "in"),
		splitCase("verbose round robin", "--verbose", "-n", "r/4", "in"),
		splitCase("verbose with a chunk on stdout", "--verbose", "-n", "2/3", "in"),
		splitCase("unbuffered", "-u", "-l", "3", "in"),
		splitCase("unbuffered round robin", "-u", "-n", "r/2/3", "in"),
		splitCase("prefix", "-l", "3", "in", "piece-"),
		splitCase("prefix empty", "-l", "3", "in", ""),
		splitCase("prefix into a subdirectory", "-l", "3", "in", "d/p"),

		splitStdin("stdin by default", "1\n2\n3\n4\n", "-l", "2"),
		splitStdin("stdin named", "1\n2\n3\n4\n", "-l", "2", "-"),
		splitStdin("stdin bytes", "12345", "-b", "2"),
		splitStdin("stdin line bytes", "1\n22\n333\n", "-C", "4"),
		splitStdin("stdin chunks", "1\n2\n3\n4\n", "-n", "3"),
		splitStdin("stdin line chunks", "1\n2\n3\n4\n", "-n", "l/3"),
		splitStdin("stdin round robin", "1\n2\n3\n4\n", "-n", "r/3"),
		splitStdin("stdin chunk to stdout", "1\n2\n3\n4\n", "-n", "2/3"),
		splitStdin("stdin empty", "", "-l", "2"),
		splitStdin("stdin empty chunks", "", "-n", "3"),
		splitStdin("stdin unterminated", "a\nb", "-l", "1"),
		splitStdin("stdin chunks past one block", strings.Repeat("0123456789\n", 20000), "-n", "3"),
		splitStdin("stdin line chunks past one block", strings.Repeat("0123456789\n", 20000), "-n", "l/3"),
		splitStdin("stdin chunk to stdout past one block", strings.Repeat("0123456789\n", 20000), "-n", "2/3"),
		splitStdin("stdin round robin past one block", strings.Repeat("0123456789\n", 20000), "-n", "r/3"),
		splitStdin("stdin lines past one block", strings.Repeat("0123456789\n", 20000), "-l", "5000"),
		splitCase("double dash", "-l", "3", "--", "in"),
		splitCase("double dash alone", "-l", "3", "--"),
		splitCase("operand with a space", "-l", "1", "f name"),
		splitCase("operand with a quote", "-l", "1", "f'n"),
		rawByteCase(splitCase("operand that is not utf-8", "-l", "1", rawByteNameFixture)),
		splitCase("operand empty", "-l", "1", ""),
		splitCase("operand missing", "-l", "2", "nosuch"),
		splitCase("operand is a directory", "-l", "2", "d"),
		splitCase("extra operand", "in", "p", "q"),
		splitCase("prefix cannot be created", "-l", "2", "in", "nodir/p"),

		splitCase("lines zero", "-l", "0", "in"),
		splitCase("lines not a number", "-l", "x", "in"),
		splitCase("lines empty", "-l", "", "in"),
		splitCase("lines negative", "-l", "-5", "in"),
		splitCase("lines take no suffix", "-l", "1K", "in"),
		splitCase("lines past uintmax saturate", "-l", "99999999999999999999999", "in"),
		splitCase("bytes zero", "-b", "0", "in"),
		splitCase("bytes not a number", "-b", "1x", "in"),
		splitCase("bytes negative", "-b", "-1", "in"),
		splitCase("bytes plus", "-b", "+5", "in"),
		splitCase("bytes leading blank", "-b", " 5", "in"),
		splitCase("bytes past uintmax saturate", "-b", "99999999999999999999999", "in"),
		splitCase("line bytes zero says lines", "-C", "0", "in"),
		splitCase("line bytes not a number says lines", "-C", "x", "in"),
		splitCase("line bytes empty says lines", "-C", "", "in"),
		splitCase("chunks zero", "-n", "0", "in"),
		splitCase("chunks not a number", "-n", "x", "in"),
		splitCase("chunks empty", "-n", "", "in"),
		splitCase("chunks take no suffix", "-n", "1K", "in"),
		splitCase("chunk number too large", "-n", "6/3", "in"),
		splitCase("chunk number zero", "-n", "0/3", "in"),
		splitCase("invalid count before zero selector", "-n", "0/0", "in"),
		splitCase("negative selector", "-n", "r/-1/2", "in"),
		splitCase("selector exceeds signed range", "-n", "9223372036854775808/1", "in"),
		splitCase("chunk number with a style", "-n", "l/4/3", "in"),
		splitCase("chunk number round robin zero", "-n", "r/0/3", "in"),
		splitCase("chunks with a bare style", "-n", "l", "in"),
		splitCase("chunks with an empty style body", "-n", "l/", "in"),
		splitCase("chunks with a leading slash", "-n", "/3", "in"),
		splitCase("chunks with a trailing slash", "-n", "3/", "in"),
		splitCase("chunks with two slashes", "-n", "2/3/4", "in"),
		splitCase("chunks with a style and two slashes", "-n", "l/1/2/3", "in"),
		splitCase("chunks with a style inside", "-n", "r/l/3", "in"),
		splitCase("suffix length not a number", "-a", "x", "in"),
		splitCase("suffix length empty", "-a", "", "in"),
		splitCase("suffix length negative", "-a", "-1", "in"),
		splitCase("suffix length negative after a blank", "-a", " -1", "in"),
		splitCase("suffix length negative and not a number", "-a", "-x", "in"),
		splitCase("suffix length with a trailing letter", "-a", "1x", "in"),
		splitCase("suffix length past uintmax", "-a", "99999999999999999999999", "in"),
		splitCase("suffix length too small for the chunks", "-a", "2", "-n", "700", "in"),
		splitCase("numeric start not a number", "--numeric-suffixes=abc", "in"),
		splitCase("numeric start negative", "--numeric-suffixes=-1", "in"),
		splitCase("numeric start too large", "--numeric-suffixes=995", "in"),
		splitCase("hex start not hexadecimal", "--hex-suffixes=G", "in"),
		splitCase("hex start uppercase", "--hex-suffixes=A", "in"),
		splitCase("hex start too large", "--hex-suffixes=111", "-a", "2", "in"),

		splitCase("two ways", "-b", "5", "-l", "5", "in"),
		splitCase("two ways reversed", "-l", "5", "-b", "5", "in"),
		splitCase("two ways with chunks", "-b", "5", "-n", "3", "in"),
		splitCase("two ways with line bytes", "-n", "3", "-C", "5", "in"),
		splitCase("the same way twice", "-l", "5", "-l", "6", "in"),
		splitCase("digits", "-3", "in"),
		splitCase("digits of one argument make one number", "-12", "in"),
		splitCase("digits with a leading zero", "-03", "in"),
		splitCase("digits before a flag", "-3x", "in"),
		splitCase("digits after a flag", "-x3", "in"),
		splitCase("digits on each side of a flag make one number", "-1x2", "in"),
		splitCase("digits before a glued value", "-3a1", "in"),
		splitCase("digits before a separate value", "-3a", "1", "in"),
		splitCase("digits after a short numeric suffix flag", "-d3", "in"),
		splitCase("digits in a later argument start again", "-2", "-3", "in"),
		splitCase("digits start again after a flag argument", "-2x", "-3", "in"),
		splitCase("digits start again in a later cluster", "-2", "-3x4", "in"),
		splitCase("digits zero then a later argument", "-0", "-2", "in"),
		splitCase("digits then a later zero", "-2", "-0", "in"),
		splitCase("digits after the operand start again at the second digit", "in", "-23"),
		splitCase("three digits after the operand", "in", "-234"),
		splitCase("digits after the operand and a flag", "in", "-x23"),
		splitCase("digits after the operand and the prefix", "in", "p", "-3"),
		splitCase("digits between the operands", "in", "-2", "p", "-3"),
		splitStdin("digits read standard input", "1\n2\n3\n", "-2"),
		splitCase("digits past intmax saturate", "-9223372036854775808", "in"),
		splitCase("digits past uintmax saturate", "-99999999999999999999999", "in"),
		splitCase("digits with the other flags", "-4", "-e", "-u", "--verbose", "--additional-suffix=.t", "in"),
		splitCase("digits with a filter", "-4", "--filter=wc -c", "in"),
		splitCase("digits with a separator", "-2", "-t", "c", "in"),
		splitCase("digits zero", "-0", "in"),
		splitCase("digits two zeros", "-00", "in"),
		splitCase("digits zero comes before an extra operand", "-0", "in", "p", "q"),
		splitCase("digits zero comes before a missing file", "-0", "nosuch"),
		splitCase("digits zero comes after an invalid suffix length", "-0", "-a", "x", "in"),
		splitCase("digits zero comes after an invalid option", "-0", "-Q", "in"),
		splitCase("digits then lines", "-3", "-l", "3", "in"),
		splitCase("lines then digits", "-l", "3", "-3", "in"),
		splitCase("digits then lines in one cluster", "-3l3", "in"),
		splitCase("digits then bytes", "-3", "-b", "3", "in"),
		splitCase("bytes then digits", "-b", "3", "-3", "in"),
		splitCase("digits then line bytes", "-3", "-C", "3", "in"),
		splitCase("digits then chunks", "-3", "-n", "3", "in"),
		splitCase("chunks then digits zero", "-n", "3", "-0", "in"),
		splitCase("digits then an invalid byte", "-3+", "in"),
		splitCase("digits after a double dash are an operand", "-3", "--", "-4"),
		splitCase("filter for a chunk on stdout comes before an extra operand", "-n", "1/2", "--filter=cat", "in", "p", "q"),
		splitCase("suffix length too small comes before an extra operand", "-a", "1", "-n", "100", "in", "p", "q"),
		splitCase("suffix length too small comes before a missing file", "-a", "1", "-n", "100", "nosuch"),
		splitCase("numeric start too large comes after an extra operand", "--numeric-suffixes=99", "-a", "1", "in", "p", "q"),
		splitCase("numeric start too large comes before a missing file", "--numeric-suffixes=99", "-a", "1", "nosuch"),
		splitCase("separator empty", "-t", "", "-l", "2", "in"),
		splitCase("separator multi character", "-t", "bb", "-l", "2", "in"),
		splitCase("separator escaped newline is two characters", "-t", `\n`, "-l", "2", "in"),
		splitCase("separator contradicted", "-t", "a", "-t", "b", "-l", "2", "in"),
		splitCase("additional suffix with a slash", "--additional-suffix=a/b", "in"),

		splitCase("ambiguous s", "--s", "in"),
		splitCase("ambiguous n", "--n", "in"),
		splitCase("ambiguous h", "--h", "in"),
		splitCase("ambiguous v", "--v", "in"),
		splitCase("ambiguous nu", "--nu", "in"),
		splitCase("unique prefix e", "--e", "-l", "3", "in"),
		splitCase("unique prefix hex", "--hex", "-l", "3", "in"),
		splitCase("unique prefix su takes the next token", "--su", "in"),
		splitCase("long lines wants a value", "--lines", "in"),
		splitCase("short a wants a value", "-a"),
		splitCase("long filter wants a value", "--filter"),
		splitCase("filter sees FILE and its piece", "-l", "3", `--filter=echo "$FILE:"; cat`, "in"),
		splitCase("filter verbose", "--verbose", "-l", "4", "--filter=wc -c", "in"),
		splitCase("filter round robin", "-n", "r/3", `--filter=tr -d '\n'; echo " $FILE"`, "in"),
		splitCase("filter exit status", "-l", "4", "--filter=exit 3", "in"),
		splitCase("filter killed", "-l", "4", "--filter=kill -TERM $$", "in"),
		splitCase("filter stops reading", "-b", "4", "--filter=head -c1 >/dev/null", "big"),
		splitCase("filter not for a chunk on stdout", "-n", "1/2", "--filter=cat", "in"),
		splitCase("verbose allows no value", "--verbose=x", "in"),
		splitCase("help allows no value", "--help=x", "in"),
		splitCase("invalid short option", "-Q", "in"),
		splitCase("unrecognized long option", "--foo=bar", "in"),
		splitCase("cluster", "-el", "3", "in"),
		splitCase("options after the operand are permuted", "in", "-l", "3"),
		{name: "posixly correct stops at the operand", args: []string{"-l", "2", "-", "-e"}, stdin: "1\n2\n", env: []string{"POSIXLY_CORRECT=1"}, seedTree: splitSeed},
	}
}

func TestSplitChunkVirtualFile(t *testing.T) {
	for _, path := range []string{"/proc/version", "/sys/devices/system/cpu/online"} {
		if _, err := os.ReadFile(path); err == nil {
			requireParity(t, "split", []invocation{{name: path, args: []string{"-n", "1/3", path}}})
		}
	}
}

func TestSplitParity(t *testing.T) {
	requireParity(t, "split", splitCases(t))
}

func TestSplitHelpVersion(t *testing.T) {
	requireHelp(t, "split", []string{"--help"}, 0)
	requireHelp(t, "split", []string{"--hel"}, 0)
	requireHelp(t, "split", []string{"--help", "ignored"}, 0)
	requireVersion(t, "split", []string{"--version"}, 0)
	requireVersion(t, "split", []string{"--vers"}, 0)
}

func TestSplitSpoolHasNoName(t *testing.T) {
	bin := fernBin(t, "split")
	dir := t.TempDir()
	tmp := t.TempDir()
	cmd := exec.Command(bin, "-n", "2", "-", filepath.Join(dir, "x"))
	cmd.Env = append(os.Environ(), "TMPDIR="+tmp)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line := strings.Repeat("0123456789\n", 20000)
	if _, err := io.WriteString(stdin, line); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		names, err := os.ReadDir(tmp)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range names {
			if info, err := e.Info(); err == nil && info.Size() > 0 {
				t.Fatalf("spool %s is named in $TMPDIR holding %d bytes", e.Name(), info.Size())
			}
		}
	}
	if _, err := io.WriteString(stdin, line); err != nil {
		t.Fatal(err)
	}
	stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("split: %v", err)
	}
	if names, _ := os.ReadDir(tmp); len(names) != 0 {
		t.Errorf("$TMPDIR holds %d entries after split exited", len(names))
	}
	var got []byte
	for _, part := range []string{"xaa", "xab"} {
		b, err := os.ReadFile(filepath.Join(dir, part))
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, b...)
	}
	if string(got) != line+line {
		t.Errorf("the two chunks hold %d bytes, want the %d written", len(got), 2*len(line))
	}
}
