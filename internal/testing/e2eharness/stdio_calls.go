package e2eharness

import (
	"regexp"
	"strings"
)

var (
	stdioBuiltin = regexp.MustCompile(`\b(stdin|stdout|stderr)\(\)`)
	stdioCall    = regexp.MustCompile(`\bio\.(stdin|stdout|stderr)\(\)`)
)

// ImportStdio gives the oracle a program that a driver with no module loader
// takes: its calls of the stream builtins become calls of std/io.
func ImportStdio(src string) string {
	return "import \"std/io\";\n" + stdioBuiltin.ReplaceAllString(src, "io.$1()")
}

// BuiltinStdio gives a driver with no module loader a program that opens the
// standard streams through std/io. It is the opposite of ImportStdio.
func BuiltinStdio(src string) string {
	return stdioCall.ReplaceAllString(strings.Replace(src, "import \"std/io\";\n", "", 1), "$1()")
}

// StubStdio gives a checker driver with no module loader a program that opens
// the standard streams. Each call of a stream builtin becomes a call of a
// function with the same signature, which the end of the program declares.
func StubStdio(src string) string {
	if !stdioBuiltin.MatchString(src) {
		return src
	}
	return stdioBuiltin.ReplaceAllString(src, "open_$1()") + `
function open_stdin(): Reader { open_stdin() }
function open_stdout(): Writer { open_stdout() }
function open_stderr(): Writer { open_stderr() }
`
}
