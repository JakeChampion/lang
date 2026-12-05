package coreutils

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The corpus of the xargs port. GNU findutils 4.9.0 is the oracle. The
// cases come from the documented behaviour of GNU xargs and from runs of
// the GNU binary. No case is copied from the GNU test suite.

func init() {
	registerCorpus("xargs", xargsCases)
}

func xargsCases(t *testing.T) []invocation {
	var cases []invocation
	cases = append(cases, xargsInputCases()...)
	cases = append(cases, xargsOptionCases()...)
	cases = append(cases, xargsExitCases()...)
	cases = append(cases, xargsSizeCases()...)
	cases = append(cases, xargsParallelCases()...)
	cases = append(cases, xargsOutOfOrderCases()...)
	cases = append(cases, xargsFileCases()...)
	cases = append(cases, invocation{name: "xargs, the command is open for a write", args: []string{"./busy"}, stdin: "a\n", seedTree: seedBusy})
	return cases
}

func xc(stdin, line string) invocation {
	return invocation{name: fmt.Sprintf("xargs %s <<< %q", line, stdin), args: shellWords(line), stdin: stdin}
}

// xcUTF8 is xc in the C.UTF-8 locale.
func xcUTF8(stdin, line string) invocation {
	inv := xc(stdin, line)
	inv.name += " (C.UTF-8)"
	inv.env = []string{"LC_ALL=C.UTF-8"}
	return inv
}

// xcDarwin is xc for a case whose Darwin reference is wrong, for the reason
// given.
func xcDarwin(stdin, line, reason string) invocation {
	inv := xc(stdin, line)
	inv.darwinLibcDefect = reason
	return inv
}

// appleAssertForm is why the Darwin reference is wrong when GNU xargs fails
// an assertion.
const appleAssertForm = "Apple's assert words a failed assertion in its own form, not in the form of glibc"

// xargsInputCases: how the input splits into arguments.
func xargsInputCases() []invocation {
	return []invocation{
		xc("a b c", ``),
		xc("a b c\n", `echo`),
		xc("a b c", `-n 1`),
		xc("a b c", `-n 2 echo X`),
		xc("a 'b c' \"d e\" f\\ g", `echo`),
		xc("a 'b", `echo`),
		xc("a \"b", `echo`),
		xc("a\\", `echo`),
		xc("a\nb\n\nc", `-L 1 echo`),
		xc("a \nb\nc d", `-L 1 echo`),
		xc("a\t\nb\nc d\n", `-L 1 echo`),
		xc("a\nb", `-l echo`),
		xc("a\nb\nc", `-l2 echo`),
		xc("a b c\nd\ne f\n", `-L 2 echo`),
		xc("a b", `-i echo [{}]`),
		xc("a b\nc d", `-I XX echo [XX] XX`),
		xc("a\nb", `-I {} -n 1 echo {}`),
		xc("  a  b  \n  c\n", `-I X echo [X]`),
		xc("a\\\nb\n", `-I X echo [X]`),
		xc("\"a b\"  c\n", `-I X echo [X]`),
		xc("a\n\nb\n", `-I X echo [X]`),
		xc("a\n", `-I X echo X X XX`),
		xc("/bin/echo\n", `-I X X hi X`),
		xc("a\n", `-I X sh -c 'echo $0' X`),
		xc("a b", `-0 echo`),
		xc("a\x00b c\x00", `-0 echo`),
		xc("a\x00b c\x00", `-0 -n 1 echo`),
		xc("a\x00\x00b\x00", `-0 -n 1 echo`),
		xc("a\x00b", `-0 -L 1 echo`),
		xc("a\x00b\x00", `-0 -I X echo [X]`),
		xc("a:b:c", `-d : echo`),
		xc("a:"+strings.Repeat("x", 65536)+":\xff:", `-d : echo`),
		xc("a:b:c", `-d '\n' echo`),
		xc("a\nb\n", `-d '\n' -n 1 echo`),
		xc("a\tb", `-d '\t' echo`),
		xc("a\nb", `-d '\nignored' -n1 echo`),
		xc("aXb", `-d '\x +0X58' -n1 echo`),
		xc("aXb", `-d '\x-ffffffffffffffa8' -n1 echo`),
		xc("aXb", `-d '\8' echo`),
		xc("aXb", `-d '\x+no' echo`),
		xc("aXb", `-d '\x58' echo`),
		xc("aXb", `-d '\130' echo`),
		xc("aXb", `-d '\x' echo`),
		xc("aXb", `-d '\q' echo`),
		xc("aXb", `-d '\' echo`),
		xc("aXb", `-d '' echo`),
		xc("aXb", `-d ab echo`),
		xc("a\\b", `-d '\\' echo`),
		xc("a\x7fb", `-d '\177' echo`),
		xc("a,b,,c,", `-d , -n 1 echo`),
		xc("a\x00b,c\x00d,", `-d , echo`),
		xc("a\x00b\nc\n", `-d '\n' -I X echo [X]`),
		xc("a 'b c' d", `-d ' ' echo`),
		xc("a b STOP c", `-E STOP echo`),
		xc("STOP", `-E STOP echo`),
		xc("a '\n", `-L 1 echo`),
		xc("a\n'STOP'", `-E STOP echo`),
		xc("a \nSTOP", `-E STOP echo`),
		xc("a\x00b\nc\n", `-I X echo [X]`),
		xc("a\\\x00b\nc\n", `-I X echo X`),
		xc("\x00\n\x00\n", `-I X echo X`),
		xc("x\n''", `-n 1 echo`),
		xc("\r\vfoo\vbar\n", `-I X echo X`),
		xc("a b STOP c", `-e STOP echo`),
		xc("a b STOP c", `-eSTOP echo`),
		xc("a b STOP c", `--eof=STOP echo`),
		xc("a b STOP c", `--eof echo`),
		xc("a b\n", `-E b echo`),
		xc("a b", `-E b echo`),
		xc("a b \n", `-E b echo`),
		xc("a\nb\nc\n", `-E b echo`),
		xc("a \"b\" c\n", `-E b echo`),
		xc("a b\n", `-E '' echo`),
		xc("a b\n", `-e echo`),
		xc("a b\n", `-E b -0 echo`),
		xc("a b\n", `-E b -d , echo`),
		xc("a\nSTOP\nb\n", `-I X -E STOP echo X`),
		xc("a\x00b c\n", `echo`),
		xc("a\x00b\x00c\n", `-n 1 echo`),
		xc("a\x00b,c\x00\x00d,e\n", `-d , echo`),
		xc("a\x00b,c\n", `-d , -t echo`),
		xc("a\x00bbbbbbbbbbbb,c,d", `-d , -s 20 echo`),
		xc("a\x00bbbbbbbbbbbbb,c,d", `-d , -s 20 echo`),
		xc("a\x00b,c\x00", `-d , -I X echo [X]`),
		xc("xxxxxxxxxxxxxx\x00y\n", `-s 20 echo`),
		xc("xxxxxxxxxxxxxxx\x00y\n", `-s 20 echo`),
		xc("xxxxxxxxxxxxxxxxxxx\x00y\n", `-I X -s 20 echo X`),
		xc("xxxxxxxxxxxxxxxxxxxx\x00y\n", `-I X -s 20 echo X`),
		xc("a\\ b c\n", `echo`),
		xc("a\\\nb\n", `echo`),
		xc("a\\\\b\n", `echo`),
		xc("\"a\\\"b\"\n", `echo`),
		xc("'a\\'b\n", `echo`),
		xc("\"a\nb\"\n", `echo`),
		xc("'a\nb'\n", `echo`),
		xc("x 'a\nb'\n", `echo`),
		xc("a\tb\vc\fd\re\n", `echo`),
		xc("'' \"\" x\n", `echo`),
		xc("''\n", `-n 1 echo [`),
		xc("", `echo empty`),
		xc("", `-r echo empty`),
		xc("\n", `-r echo nothing`),
		xc("   \n\n", `echo blank`),
		xc("   \n\n", `-r echo blank`),
		xc("", `-I X echo X`),
		xc("", `-L 1 echo`),
		xc("", `-n 1 echo`),
		xc("", `-0 echo`),
		xc("a\xffb\n", `echo`),
		xc(strings.Repeat("word ", 3000), `-n 7 echo`),
		xc(strings.Repeat("line one\n", 500), `-L 3 echo`),
	}
}

// xargsOptionCases: the options and the errors in them.
func xargsOptionCases() []invocation {
	return []invocation{
		xc("a b\n", `-t echo`),
		xc("a b\n", `-t -n 1 echo`),
		xc("a b\n", `--verbose echo "x y" "'q'"`),
		xc("a b\n", `-t sh -c 'echo $1' sh`),
		xc("a\n", `-t echo 'a"b' 'c$d' "e\\f" ''`),
		xc("a\n", "-t echo 'tab\tx' 'line\nend' '\x01' '\xff' 'é'"),
		xc("a\n", "-p echo 'tab\tx' 'é'"),
		// The gnulib of findutils 4.9.0 writes a string that has a single quote
		// in two passes. GNU coreutils 9.12 does not.
		xc("a\n", "-t echo \"it's é\" \"é'\x01\" \"\x01'\" \"'\x01\" \"a'\x01b\" \"é'\""),
		xcUTF8("a\n", "-t echo 'tab\tx' 'é' 'é\t' '日本 語' '\xc3' '\xc2\x80' '\xe2\x80\x8b' '\xff'"),
		xcUTF8("a\n", "-t echo \"it's é\" \"é'\x01\" \"é'\" \"é'$\" \"é'x\x01y\""),
		xc("a b\n", `-L 1 -n 1 echo`),
		xc("a b\n", `-n 1 -L 1 echo`),
		xc("a b\n", `-n 1 -I X echo X`),
		xc("a b\n", `-I X -n 1 echo X`),
		xc("a b\nc d\n", `-I X -n 2 echo X`),
		xc("a b\nc d\n", `-I X -n 2 -I Y echo Y`),
		xc("aaaa bbbb\n", `-s 12 -I X -n 2 echo`),
		xc("aaaa bbbb\n", `-s 12 -L 1 echo`),
		xc("aaaa bbbb\n", `-s 12 -x -I X -n 2 echo`),
		xc("a b\n", `-L 1 -I X echo X`),
		xc("a b\n", `-I X -L 1 echo X`),
		xc("a b\n", `-n1 -l echo`),
		xc("a b\n", `-l -n1 echo`),
		xc("a b\n", `-i -l echo`),
		xc("a b\n", `-l -i echo {}`),
		xc("a b\n", `-L 0 echo`),
		xc("a b\n", `-l0 echo`),
		xc("a b\n", `-L -1 echo`),
		xc("a b", `-n 0 echo`),
		xc("a b", `-P x echo`),
		xc("x", `-q`),
		xc("x", `--foo`),
		xc("x", `-n`),
		xc("x", `-L x`),
		xc("x", `-n x`),
		xc("x", `-n -1`),
		xc("x", `-P -1`),
		xc("a\n", `-h`),
		xc("a\n", `-v`),
		xc("a\n", `--m 5 echo`),
		xc("a\n", `--n echo`),
		xc("a\n", `--e echo`),
		xc("a\n", `--ver`),
		xc("a\n", `--max-procs=x echo`),
		xc("a\n", `-P 99999999999 echo`),
		xc("a\n", `-n 99999999999 echo`),
		xc("a b\n", `-n 9223372036854775808 echo`),
		xc("a b\n", `-L -9223372036854775809 echo`),
		xc("a b\n", `-P 92233720368547758080 echo`),
		xc("a b\n", `-n 92233720368547758081x echo`),
		xc("a\n", `-L 99999999999 echo`),
		xc("a\n", `-n ' 5' echo`),
		xc("a\n", `-n 5x echo`),
		xc("a\n", `-n 0x10 echo`),
		xc("a\n", `-n 010 echo`),
		xc("a\n", `-n +5 echo`),
		xc("a\n", `--max-args=1 echo`),
		xc("a\n", `--max-ar 1 echo`),
		xc("a\n", `--max-lines echo`),
		xc("a\n", `--max-lines=1 echo`),
		xc("a\n", `--max-lines= echo`),
		xc("a\n", `--max-args`),
		xc("a\n", `-i echo {} x`),
		xc("a\n", `-iX echo X`),
		xc("a\n", `--replace echo {}`),
		xc("a\n", `--replace=X echo X`),
		xc("a\n", `--replace= echo x`),
		xc("a\n", `-I '' echo x`),
		xc("a\n", `-- -n 1 echo`),
		xc("a\n", `echo -n`),
		xc("a\n", `-x echo`),
		xc("a\n", `--null=x echo`),
		xc("a\n", `--verbose=x echo`),
		xc("a\n", `--help=x`),
		xc("a\n", `--show-limits=1`),
		xc("a\n", `--process-slot-var= echo`),
		xc("a\n", `--process-slot-var=A=B echo`),
		xc("a\n", `--process-slot-var=A=B --process-slot-var=S echo`),
		xc("a\n", `--process-slot-var= --help`),
		{name: "xargs removes all earlier slot variables", args: []string{"--process-slot-var=X", "--process-slot-var=Y", "sh", "-c", `echo "${X-unset} $Y"`}, stdin: "a\n", env: []string{"X=before", "Y=before"}},
		xc("a\n", `--process-slot-var=FOO sh -c 'echo ${FOO-unset}'`),
		xc("a\n", `sh -c 'echo ${FOO-unset}'`),
		xc("a\n", `-p true`),
		xc("a\n", `--interactive echo`),
		xc("a\n", `-p -t echo`),
		xcDarwin("a b\n", `-o echo`, appleAssertForm),
		xcDarwin("a b\n", `--open-tty echo`, appleAssertForm),
		{name: "xargs terminal limits name the default command", args: []string{"-a", "/dev/null", "--show-limits"}, ttyIn: true},
		{name: "xargs terminal limits name the explicit command", args: []string{"-a", "/dev/null", "--show-limits", "/bin/true"}, ttyIn: true},
		{name: "xargs terminal limits skip the command warning with -r", args: []string{"-a", "/dev/null", "--show-limits", "-r"}, ttyIn: true},
		xc("a\n", `--show-limits -r true`),
		xc("a\n", `--show-limits echo`),
		xc("a\n", `-s 2000 --show-limits true`),
		xc("a\n", `-s 99999999999 --show-limits true`),
		xc("a\n", `--show-limit true`),
		xc("a\n", `-a nosuch echo`),
		xc("a\n", `-a /dev/null echo`),
		xc("a\n", `--arg-file=/dev/null echo`),
		xc("a b", `--delimiter=b echo`),
		xc("a b", `--null echo`),
		xc("a b", `--no-run-if-empty echo`),
		xc("a b", `--exit echo`),
		xc("a b", `--max-procs=1 echo`),
		xc("a b", `--max-chars=20 echo`),
	}
}

// xargsExitCases: the exit statuses of the commands and of xargs.
func xargsExitCases() []invocation {
	return []invocation{
		xc("a b", `false`),
		xc("a b", `true`),
		xc("a b", `sh -c 'exit 255'`),
		xc("a b", `sh -c 'kill -9 $$'`),
		xc("a\n", `-n 1 sh -c 'kill -15 $$'`),
		xc("a b", `nosuchcmd`),
		xc("a b", `/etc`),
		xc("a\n", `./nosuch`),
		xc("a\n", `''`),
		xc("a b", `-n 1 sh -c 'exit 3'`),
		xc("a b\n", `-n 1 sh -c 'exit $1' sh`),
		xc("1 255 2\n", `-n 1 sh -c 'exit $0'`),
		xc("1 255\n", `-n 1 sh -c 'exit $0'`),
		xc("1 0 255\n", `-n 1 sh -c 'exit $0'`),
		xc("a 'b", `-n 1 sh -c 'exit 255'`),
		xc("a\nb 'c", `-n 1 sh -c 'exit 3'`),
		xc("a 'b", `nosuchcmd`),
		xc("255 1\n", `-n 1 sh -c 'exit $0'`),
		xc("0 255 3\n", `-n 1 sh -c 'exit $0'`),
		xc("1 0\n", `-n 1 sh -c 'exit $0'`),
		xc("126 0\n", `-n 1 sh -c 'exit $0'`),
		xc("127 0\n", `-n 1 sh -c 'exit $0'`),
		xc("125 0\n", `-n 1 sh -c 'exit $0'`),
		xc("a b c\n", `-n 1 sh -c 'echo $0; exit 255'`),
		xc("a b c\n", `-n 1 sh -c 'echo $0; kill -9 $$'`),
		xc("a 'b\n", `-n 1 false`),
	}
}

// xargsSizeCases: the size of the command line.
func xargsSizeCases() []invocation {
	return []invocation{
		xc("a b c d", `-s 10 echo`),
		xc("aaaaaaaaaaaaaaaa", `-s 10 echo`),
		xc("a b c d", `-x -s 10 echo`),
		xc("a b\n", `-s 5 echo`),
		xc("a b\n", `-s 6 echo`),
		xc("a b\n", `-s 7 echo`),
		xc("a b\n", `-s 8 echo`),
		xc("a b\n", `-x -s 7 echo`),
		xc("a b c\n", `-x -n 2 -s 9 echo`),
		xc("a b c\n", `-x -n 2 -s 8 echo`),
		xc("ab xxxxxxxxxxxxxxx\n", `-x -s 20 echo`),
		xc("ab\nxxxxxxxxxxxxxxx\n", `-x -s 20 echo`),
		xc("ab xxxxxxxxxxxxxxx\n", `-x -n 5 -s 20 echo`),
		xc("ab xxxxxxxxxxxxxxx\n", `-x -L 1 -s 20 echo`),
		xc("ab xxxxxxxxxxxxxx\n", `-x -s 20 echo`),
		xc("ab,xxxxxxxxxxxxxxx", `-d , -x -s 20 echo`),
		xc("a b c\n", `-n 2 -s 9 echo`),
		xc("a b c\nd\n", `-x -L 1 -s 9 echo`),
		xc("aaa\n", `-I X -s 10 echo X`),
		xc("aaa\n", `-I X -s 20 echo X X X X`),
		xc("aaa\n", `-I X -s 10 echo 0123456789X`),
		xc("un'matched\n", `-s 12 echo`),
		xc("a un\"matched\n", `-s 12 echo`),
		xc("a 'un matched\n", `-x -s 15 echo`),
		xc("a\nEOF\nb\n", `-x -n 3 -s 8 echo`),
		xc("a\nxxxxxxxxxxxxxxx\n", `-I X -s 20 true`),
		xc("a\nxxxxxxxxxxxxxx\n", `-I X -s 20 true`),
		xc("a\nxxxxxxxxxxxxxxx\n", `-d '\n' -I X -s 20 echo X`),
		xc("a\n'xxxxxxxxxxxxxxx\n", `-I X -s 20 true`),
		xc("", `-I X -s 10 echo 0123456789X`),
		xc("aaa\n", `-I X -s 10 echo 0123456789`),
		xc("aaaa\n", `-I X -s 10 echo X`),
		xc("aaaaa\n", `-I X -s 10 echo X`),
		xc("aaaaaaaa\n", `-I X -s 10 echo X`),
		xc("aaaaaaaaa\n", `-I X -s 10 echo X`),
		xc("aaaaaaaaaa\n", `-I X -s 10 echo X`),
		xc("aaaaaaaaaa\n", `-I X -s 10 echo`),
		xc("    aaaaaaa  \n", `-I X -s 10 echo`),
		xc("    aaaaaaaa  \n", `-I X -s 10 echo`),
		xc("a\n", `-I X -s 10 0123456789 X`),
		xc("a\n", `-I X -s 10 012345678`),
		xc("", `-I X -s 10 0123456789 X`),
		xc("aaaaaaaaaa\n", `-I X -s 10 0123456789 X`),
		xc("a\naaaaaaaaaa\n", `-I X -s 10 echo X`),
		xc("a\nb\n", `-I X -s 10 echo XXXX`),
		xc("a\n", `-I '' -s 10 echo`),
		xc("a aaaaaaaaaaaaaaa\n", `-s 20 echo`),
		xc("a aaaaaaaaaaaaaa\n", `-s 20 echo`),
		xc("a b aaaaaaaaaaaaaaa c\n", `-n 2 -s 20 echo`),
		xc("a b", `-s 0 echo`),
		xc("a\n", `-s 1 echo`),
		xc("a\n", `-s abc echo`),
		xc("a\n", `-s 10k echo`),
		xc("a\n", `-s 99999999999 echo`),
		xc(strings.Repeat("abcdefghij ", 30000), `echo`),
		xc(strings.Repeat("abcdefghij ", 30000), `-s 4096 echo`),
		xc(strings.Repeat("abcdefghij\n", 2000), `-I X -s 4096 echo X`),
	}
}

// xargsParallelCases: -P runs commands at once, so their output is
// compared as a set of lines. A child that writes its line in more than one
// write can split the line of another child, as /bin/echo of Darwin does, so
// each child that shares the output with another child prints with printf.
func xargsParallelCases() []invocation {
	unordered := func(inv invocation) invocation {
		inv.unordered = true
		return inv
	}
	return []invocation{
		unordered(xc("a b\n", `-P 2 -n 1 sh -c 'printf "%s\\n" "$*"' sh`)),
		unordered(xc("a\n", `-n 1 -P 0 echo`)),
		unordered(xc("a b c\n", `-n 1 -P 3 sh -c 'echo $0'`)),
		unordered(xc("a b c\n", `-n 1 -P 2 --process-slot-var=S sh -c 'echo $0 $S; if [ $0 = a ]; then sleep 1; fi'`)),
		unordered(xc("a b c d e f\n", `-n 1 -P 2 sh -c 'exit 1'`)),
		unordered(xc("1 2 3 4 5 6 7 8 9 10\n", `-n 2 -P 4 sh -c 'printf "%s\\n" "$*"' sh`)),
		{
			name:  "xargs -P 2 waits for both children with status 255",
			args:  []string{"-n", "1", "-P", "2", "sh", "-c", `: > "$0"; while [ ! -e a ] || [ ! -e b ]; do :; done; exit 255`},
			stdin: "a b c\n",
			// Both children start before either exits. Otherwise GNU xargs
			// can stop before the second child starts and print one message.
			seedTree: func(t *testing.T, dir string) {},
		},
		xc("a b c\n", `-n 1 -P 2 nosuchcmd`),
		unordered(xc("x\n", `-P 2 --process-slot-var=SLOT sh -c 'echo $SLOT $0'`)),
	}
}

// xargsOutOfOrderCases: with -P 2 the first command is slow and the later
// ones are fast, so the commands end in a different order than they start.
// Each later command starts when the one before it ends, so the output has
// one order. The slot of each command and the exit status rules must hold.
func xargsOutOfOrderCases() []invocation {
	slow := `if [ $0 = a ]; then sleep 1; `
	seed := func(code, body string) func(t *testing.T, dir string) {
		return func(t *testing.T, dir string) {
			t.Helper()
			// The first shell must open the script before the second child
			// removes it or changes its permissions.
			script := "#!/bin/sh\nif [ \"$1\" = a ]; then : > started; sleep 1; echo a; exit " + code + "; else while [ ! -e started ]; do :; done; " + body + "; fi\n"
			seedExecutable(t, filepath.Join(dir, "cmd"), []byte(script))
		}
	}
	return []invocation{
		xc("a b c d\n", `-n 1 -P 2 --process-slot-var=S sh -c '`+slow+`fi; echo $0 $S'`),
		xc("a b c\n", `-n 1 -P 2 sh -c '`+slow+`exit 3; fi; echo $0'`),
		xc("a b c\n", `-n 1 -P 2 sh -c '`+slow+`echo $0; exit 0; fi; exit 255'`),
		xc("a b c\n", `-n 1 -P 2 sh -c '`+slow+`exit 255; fi; echo $0; exit 1'`),
		xc("a b c\n", `-n 1 -P 2 sh -c '`+slow+`kill -9 $$; fi; echo $0'`),
		xc("a b c\n", `-n 1 -P 2 sh -c '`+slow+`echo $0; exit 0; fi; kill -15 $$'`),
		xc("a b c\n", `-n 1 -P 2 sh -c '`+slow+`exit 126; fi; exit 127'`),
		{name: "xargs -P 2 cannot find the command while a command runs", args: []string{"-n", "1", "-P", "2", "./cmd"}, stdin: "a b c\n", seedTree: seed("0", `rm -f "$0"`)},
		{name: "xargs -P 2 cannot run the command while a command runs", args: []string{"-n", "1", "-P", "2", "./cmd"}, stdin: "a b c\n", seedTree: seed("0", `chmod a-x "$0"`)},
		{name: "xargs -P 2 cannot find the command while a command fails", args: []string{"-n", "1", "-P", "2", "./cmd"}, stdin: "a b c\n", seedTree: seed("1", `rm -f "$0"`)},
		{name: "xargs -P 2 cannot run the command while a command ends with 255", args: []string{"-n", "1", "-P", "2", "./cmd"}, stdin: "a b c\n", seedTree: seed("255", `chmod a-x "$0"`)},
		{name: "xargs -t -P 2 shows a command when it starts", args: []string{"-t", "-n", "1", "-P", "2", "sh", "-c", slow + "fi; echo $0"}, stdin: "a b c\n", merged: true},
	}
}

// xargsFileCases read the input from a file with -a, so the command keeps
// the standard input of xargs.
func xargsFileCases() []invocation {
	seed := func(t *testing.T, dir string) {
		t.Helper()
		writeFile(t, dir, "args", "one two\nthree\n")
		writeFile(t, dir, "-", "literal file\n")
		writeFile(t, dir, "nul", "a\x00b c\x00")
	}
	return []invocation{
		{name: "xargs -a dash reads stdin", args: []string{"-a", "-", "sh", "-c", "cat; echo $0"}, stdin: "argument\n", seedTree: seed},
		{name: "xargs -a literal dash path", args: []string{"-a", "./-", "echo"}, stdin: "argument\n", seedTree: seed},
		{name: "xargs -a args", args: []string{"-a", "args", "echo"}, seedTree: seed},
		{name: "xargs -a args cat", args: []string{"-a", "args", "-n", "1", "sh", "-c", "echo $0; cat"}, stdin: "from stdin\n", seedTree: seed},
		{name: "xargs stdin of the command is null", args: []string{"sh", "-c", "cat; echo $0"}, stdin: "x\n", seedTree: seed},
		{name: "xargs -0 -a nul", args: []string{"-0", "-a", "nul", "-n", "1", "echo"}, seedTree: seed},
		{name: "xargs directory stdin", args: []string{"echo", "empty"}, stdinPath: "."},
		{name: "xargs closed stdin", args: []string{"-r", "echo"}, stdinClosed: true},
		{name: "xargs child failure with directory stdin", args: []string{"false"}, stdinPath: "."},
		{name: "xargs -a a directory", args: []string{"-a", ".", "echo"}, seedTree: seed},
		{name: "xargs -a two files", args: []string{"-a", "nul", "-a", "args", "echo"}, seedTree: seed},
		{name: "xargs to a full stdout", args: []string{"echo"}, stdin: "a b\n", stdout: stdoutFull},
		{name: "xargs merged output", args: []string{"-t", "-n", "1", "echo"}, stdin: "a b c\n", merged: true},
		{name: "xargs -p on a terminal", args: []string{"-p", "echo"}, stdin: "a\n", ttyIn: true},
	}
}

func TestXargsParity(t *testing.T) {
	requireParity(t, "xargs", xargsCases(t))
}

func TestXargsHelpVersion(t *testing.T) {
	requireHelp(t, "xargs", []string{"--help"}, 0)
	requireHelp(t, "xargs", []string{"--he"}, 0)
	requireVersion(t, "xargs", []string{"--version"}, 0)
	requireVersion(t, "xargs", []string{"--vers"}, 0)
}

func TestXargsStderrWriteError(t *testing.T) {
	stderr, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	for _, bin := range []string{referenceBin(t, "xargs"), fernBin(t, "xargs")} {
		for _, tc := range []struct {
			args   []string
			out    string
			status int
		}{
			{[]string{"-t", "echo", "ran"}, "", 1},
			{[]string{"--show-limits", "echo", "ran"}, "ran\n", 1},
			{[]string{"--show-limits", "false"}, "", 123},
		} {
			argv := crossArgv(bin, tc.args...)
			cmd := exec.Command(argv[0], argv[1:]...)
			cmd.Env = baseEnv()
			cmd.Stderr = stderr
			out, err := cmd.Output()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.status || string(out) != tc.out {
				t.Errorf("%s %v: stdout %q, error %v; want %q and status %d", bin, tc.args, out, err, tc.out, tc.status)
			}
		}
	}
}
