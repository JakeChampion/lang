package e2eharness

import (
	"regexp"
	"strings"
)

var (
	stdioBuiltin    = regexp.MustCompile(`\b(stdin|stdout|stderr)\(\)`)
	stdioCall       = regexp.MustCompile(`\bio\.(stdin|stdout|stderr)\(\)`)
	argsBuiltin     = regexp.MustCompile(`(^|[^.\w])args\(\)`)
	envBuiltin      = regexp.MustCompile(`(^|[^.\w])env\(`)
	declaresArgsEnv = regexp.MustCompile(`\bfunction (args|env)\(`)
)

// ImportStdlibCalls gives the oracle a program that a driver with no module
// loader takes: its calls of builtins that only the standard library can call
// become calls of the modules that wrap them.
func ImportStdlibCalls(src string) string {
	src, stdio := rename(src, stdioBuiltin, "io.$1()")
	if stdio {
		src = "import \"std/io\";\n" + src
	}
	src, process := renameArgsEnv(src, "process.arguments", "process.variable")
	if process {
		src = "import \"std/process\";\n" + src
	}
	return src
}

// BuiltinStdio gives a driver with no module loader a program that opens the
// standard streams through std/io.
func BuiltinStdio(src string) string {
	return stdioCall.ReplaceAllString(strings.Replace(src, "import \"std/io\";\n", "", 1), "$1()")
}

// StubStdlibCalls gives a checker driver with no module loader a program that
// calls builtins that only the standard library can call. Each call becomes a
// call of a function with the same signature, which the end of the program
// declares.
func StubStdlibCalls(src string) string {
	src, stdio := rename(src, stdioBuiltin, "open_$1()")
	src, process := renameArgsEnv(src, "read_args", "read_env")
	if stdio {
		src += `
function open_stdin(): Reader { open_stdin() }
function open_stdout(): Writer { open_stdout() }
function open_stderr(): Writer { open_stderr() }
`
	}
	if process {
		src += `
function read_args(): string[] { read_args() }
function read_env(name: string): Option[string] { read_env(name) }
`
	}
	return src
}

func rename(src string, call *regexp.Regexp, to string) (string, bool) {
	return call.ReplaceAllString(src, to), call.MatchString(src)
}

func renameArgsEnv(src, args, env string) (string, bool) {
	if declaresArgsEnv.MatchString(src) {
		return src, false
	}
	src, hasArgs := rename(src, argsBuiltin, "${1}"+args+"()")
	src, hasEnv := rename(src, envBuiltin, "${1}"+env+"(")
	return src, hasArgs || hasEnv
}
