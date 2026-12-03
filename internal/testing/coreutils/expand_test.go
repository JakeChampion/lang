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

func tabFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func tabRawCases(t *testing.T) []invocation {
	all := make([]byte, 256)
	for i := range all {
		all[i] = byte(i)
	}
	long := "\t" + strings.Repeat("\xff\xc0\x80        x\b\x00\t", 20000)
	dir := t.TempDir()
	first := tabFile(t, dir, "first", long[:131073])
	second := tabFile(t, dir, "second", long[131073:]+"\n\tlast\xff")
	return []invocation{
		{name: "raw all bytes", stdin: string(all)},
		{name: "raw all bytes custom stops", args: []string{"-t", "3,+5"}, stdin: strings.Repeat(string(all), 513)},
		{name: "raw long final line", stdin: long},
		{name: "raw long terminated line", stdin: long + "\n"},
		{name: "raw line across operands", args: []string{first, second}},
	}
}

func tabListCases(stdin string) []invocation {
	lists := []string{
		"4", "8", "1", "100", "1,4,8", "4,8", "4,8,12", "2,4,6,8",
		"/4", "+4", "/1", "+1", "2,/4", "2,+4", "3,/2", "3,+2", "/0", "+0",
		"", ",,", ",4", "4,", "4,,8", "4 8", "4\t8", " 4", "4 ",
		"0", "4,0", "1,1", "4,2", "2,4,3",
		"/4,8", "+4,8", "/4,/8", "+4,+8", "/4,+8", "+4,/8", "4,/8,/9",
		"4/8", "4+8", "/4,,8", "4,/8,", "/ 4", "/,4", "9+/0", "2/-",
		"x", "1,x", "1,2x3", "-1", "+", "/", "++", "//",
	}
	huge := []string{
		"1000000", "18446744073709551616", "99999999999999999999",
		"99999999999999999999,5", "5,99999999999999999999",
		"99999999999999999999,88888888888888888888", "99999999999999999999x",
		"x99999999999999999999",
	}
	var out []invocation
	for _, l := range lists {
		out = append(out, invocation{name: "tab list " + quote([]byte(l)), args: []string{"-t", l}, stdin: stdin})
	}
	for _, l := range huge {
		out = append(out, invocation{name: "tab list " + quote([]byte(l)), args: []string{"-t", l}})
	}
	pairs := [][2]string{
		{"/4", "8"}, {"4", "/8"}, {"/4", "/8"}, {"+4", "+8"}, {"/4", "+8"},
		{"4", "2"}, {"4", "8"}, {"0", "4"}, {"4", "0"}, {"1,2", "/3"},
		{"4,/8", "9"}, {"", "4"}, {"4", ""},
	}
	for _, p := range pairs {
		out = append(out, invocation{
			name:  "tab lists " + quote([]byte(p[0])) + " then " + quote([]byte(p[1])),
			args:  []string{"-t", p[0], "-t", p[1]},
			stdin: stdin,
		})
	}
	out = append(out,
		invocation{name: "zero tab size then a bad option", args: []string{"-t", "0", "-Q"}, stdin: stdin},
		invocation{name: "bad option then a zero tab size", args: []string{"-Q", "-t", "0"}, stdin: stdin},
		invocation{name: "descending stops then a bad option", args: []string{"-t", "4,2", "-Q"}, stdin: stdin},
		invocation{name: "an invalid byte is reported during the scan", args: []string{"-t", "x", "-Q"}, stdin: stdin},
		invocation{name: "long tabs option", args: []string{"--tabs=4"}, stdin: stdin},
		invocation{name: "long tabs option with a space", args: []string{"--tabs", "4"}, stdin: stdin},
		invocation{name: "long tabs prefix", args: []string{"--t=4"}, stdin: stdin},
		invocation{name: "long tabs needs a value", args: []string{"--tabs"}, stdin: stdin},
		invocation{name: "short tabs needs a value", args: []string{"-t"}, stdin: stdin},
	)
	return out
}

func init() {
	registerCorpus("expand", expandCases)
}

func expandCases(t *testing.T) []invocation {
	dir := t.TempDir()
	tabby := tabFile(t, dir, "tabby", "\t\ta\tb\n")
	lead := tabFile(t, dir, "lead", "  a\tb\tc\n")
	back := tabFile(t, dir, "back", "ab\b\tc\n")
	nonl := tabFile(t, dir, "nonl", "a\t")
	rest := tabFile(t, dir, "rest", "\tb\n")
	empty := tabFile(t, dir, "e0", "")
	blank := tabFile(t, dir, "blank", "\n\n")
	nul := tabFile(t, dir, "nul", "a\x00\tb\n")
	raw := rawByteFile(t, dir, "a\tb\n")
	missing := filepath.Join(dir, "nosuch")
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := filepath.Join(dir, "d")
	big := tabFile(t, dir, "big", strings.Repeat("col\tcol\tcol\n", 20000))
	plain := tabFile(t, dir, "plain", strings.Repeat("no tabs here\n", 20000))

	firstByte := tabFile(t, dir, "lead-byte", "\xe7")
	lastBytes := tabFile(t, dir, "continuations", "\x8c\xab\t")
	cases := []invocation{
		{name: "UTF-8 display columns", args: []string{"-t4"}, stdin: "猫\té\tA\u0301\t\x00\t\xff\t", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "initial UTF-8 blanks", args: []string{"-i"}, stdin: "　\t\u1680\tx\t\n", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "UTF-8 scalar across reads", args: []string{"-t4"}, stdin: strings.Repeat("a", 65535) + "猫\t", env: []string{"LC_ALL=C.UTF-8"}},
		{name: "UTF-8 decoder restarts at file end", args: []string{firstByte, lastBytes}, env: []string{"LC_ALL=C.UTF-8"}},
		{name: "default eight columns", args: []string{tabby}},
		{name: "explicit width", args: []string{"-t4", tabby}},
		{name: "stop list", args: []string{"-t", "1,4,8", tabby}},
		{name: "past the last stop is one space", args: []string{"-t", "4,8", tabby}},
		{name: "extend after the last stop", args: []string{"-t", "2,/4", tabby}},
		{name: "increment after the last stop", args: []string{"-t", "2,+4", tabby}},
		{name: "backspace rewinds a column", args: []string{"-t4", back}},
		{name: "backspace at column zero", args: []string{"-t4"}, stdin: "\b\b\tc\n"},
		{name: "backspace with a stop list", args: []string{"-t", "2,4,6"}, stdin: "\t\t\b\ta\n"},
		{name: "carriage return is one column", args: []string{"-t4"}, stdin: "a\r\tb\n"},
		{name: "NUL takes no column", args: []string{"-t4", nul}},
		{name: "NUL takes no column at eight", args: []string{nul}},
		{name: "no tabs at all", args: []string{"-t4"}, stdin: "plain text\n"},
		{name: "empty lines", args: []string{"-t4", blank}},
		{name: "empty file", args: []string{"-t4", empty}},
		{name: "no final newline", args: []string{"-t4"}, stdin: "a\tb"},

		{name: "initial only", args: []string{"-i", "-t4", lead}},
		{name: "initial with a leading tab", args: []string{"-i", "-t4", tabby}},
		{name: "initial with no leading blank", args: []string{"-i", "-t4"}, stdin: "x\ty\n"},
		{name: "initial stops at a backspace", args: []string{"-i", "-t4"}, stdin: " \b\ta\n"},
		{name: "initial across blanks and tabs", args: []string{"-i", "-t4"}, stdin: "\t \tx\ty\n"},
		{name: "long initial option", args: []string{"--initial", "-t4", lead}},
		{name: "initial clustered with a digit", args: []string{"-i4", tabby}},

		{name: "obsolete width", args: []string{"-4", tabby}},
		{name: "obsolete list", args: []string{"-4,8", tabby}},
		{name: "obsolete extend", args: []string{"-2,/4", tabby}},
		{name: "obsolete after an operand", args: []string{tabby, "-4"}},
		{name: "obsolete after dashdash is a file", args: []string{"--", "-4"}},
		{name: "obsolete with a bad suffix", args: []string{"-4x", tabby}},
		{name: "obsolete zero", args: []string{"-0", tabby}},
		{name: "obsolete then explicit", args: []string{"-4", "-t8", tabby}},
		{name: "obsolete slash is not an option", args: []string{"-/4", tabby}},
		{name: "digit after a flag", args: []string{"-i", "-4", tabby}},

		{name: "no operand reads stdin", stdin: "a\tb\n"},
		{name: "lone dash", args: []string{"-t4", "-"}, stdin: "a\tb\n"},
		{name: "two files join", args: []string{"-t4", nonl, rest}},
		{name: "a missing file between two that join", args: []string{"-t4", nonl, missing, rest}},
		{name: "dashdash", args: []string{"-t4", "--", tabby}},
		{name: "empty operand", args: []string{""}},
		{name: "operand that is not valid UTF-8", args: []string{"-t4", raw}, rawByteName: true},
		{name: "missing file", args: []string{missing}},
		{name: "missing then good", args: []string{"-t4", missing, tabby}},
		{name: "missing name that needs quoting", args: []string{filepath.Join(dir, "no such")}},
		{name: "directory", args: []string{d}},
		{name: "directory then a file", args: []string{"-t4", d, tabby}},

		{name: "invalid short option", args: []string{"-x"}},
		{name: "unrecognized long option", args: []string{"--foo"}},
		{name: "flag rejects a glued value", args: []string{"--initial=x", tabby}},
		{name: "empty long name is ambiguous", args: []string{"--=x"}},
		{name: "help rejects a glued value", args: []string{"--help=x"}},
		{name: "version rejects a glued value", args: []string{"--version=x"}},
		{name: "posix operand then option", args: []string{tabby, "-t4"}, env: []string{"POSIXLY_CORRECT=1"}},
		{name: "posix option before the operand", args: []string{"-t4", tabby}, env: []string{"POSIXLY_CORRECT=1"}},

		{name: "stdout closed", args: []string{"-t4", tabby}, stdout: stdoutClosed},
		{name: "stdout full", args: []string{"-t4", tabby}, stdout: stdoutFull},
		{name: "stdout closed with a large output", args: []string{"-t4", big}, stdout: stdoutClosed},
		{name: "stdout full with a large output", args: []string{"-t4", big}, stdout: stdoutFull},
		{name: "stdout closed with nothing to write", args: []string{empty}, stdout: stdoutClosed},
		{name: "stdout closed with a missing file", args: []string{missing}, stdout: stdoutClosed},

		{name: "large tabbed file", args: []string{"-t4", big}},
		{name: "large file with no tabs", args: []string{plain}},
		{name: "line longer than one read block", args: []string{"-t4"}, stdin: strings.Repeat("z", 70000) + "\ta\n"},
		{name: "initial stops after nonblank across reads", args: []string{"-i"}, stdin: "x" + strings.Repeat(" ", 131100) + "\t\n\t"},
		{name: "initial blanks continue across reads", args: []string{"-i", "-t7"}, stdin: strings.Repeat(" ", 131100) + "\t"},
		{name: "backspace after explicit stops across reads", args: []string{"-t2,4,+7"}, stdin: "\t\t" + strings.Repeat("x", 131100) + "\b\x00\t"},
		{name: "tabs across read blocks", args: []string{"-t4"}, stdin: strings.Repeat("a\tb\n", 30000)},
		{name: "a wide tab stop", args: []string{"-t", "5000"}, stdin: "\ta\n"},
	}
	cases = append(cases, tabRawCases(t)...)
	return append(cases, tabListCases("\ta\tb\n")...)
}

func TestExpandParity(t *testing.T) {
	requireParity(t, "expand", expandCases(t))
}

func TestExpandHelpVersion(t *testing.T) {
	requireHelp(t, "expand", []string{"--help"}, 0)
	requireHelp(t, "expand", []string{"--he"}, 0)
	requireVersion(t, "expand", []string{"--version"}, 0)
	requireVersion(t, "expand", []string{"--vers"}, 0)
	requireHelp(t, "expand", []string{"--tabs=0", "--help"}, 0)
	requireVersion(t, "expand", []string{"--tabs=4,2", "--version"}, 0)
}

func TestExpandStreamsBeforeEOF(t *testing.T) {
	for _, loc := range []string{"C", "C.UTF-8"} {
		t.Run(loc, func(t *testing.T) { testTabsStreamBeforeEOF(t, "expand", loc) })
	}
}

func testTabsStreamBeforeEOF(t *testing.T, tool, loc string) {
	prefix := strings.Repeat("x", 131072)
	path := tabFile(t, t.TempDir(), "prefix", prefix)
	argv := crossArgv(fernBin(t, tool), path, "-")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "LC_ALL="+loc)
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
	// Keep stdin open until the command emits the preceding unterminated file.
	first := make([]byte, 1)
	_, readErr := io.ReadFull(out, first)
	in.Close()
	rest, err := io.ReadAll(out)
	waitErr := cmd.Wait()
	if readErr != nil {
		t.Fatalf("waiting for output before EOF: %v", readErr)
	}
	if err != nil || waitErr != nil {
		t.Fatalf("reading output: %v; wait: %v", err, waitErr)
	}
	if string(first)+string(rest) != prefix {
		t.Fatal("unterminated line changed")
	}
}
