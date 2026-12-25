package coreutils

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// The corpus of the sed port. GNU sed 4.9 is the oracle: each case runs on
// both sides and the streams, the status and the tree must match. The cases
// come from the documented behaviour of GNU sed and from runs of the GNU
// binary. No case is copied from the GNU test suite.

func init() {
	registerCorpus("sed", sedCases)
}

func sedCases(t *testing.T) []invocation {
	stdinFile := writeFile(t, t.TempDir(), "redirected", "body\n")
	cases := []invocation{{
		name: "sed r reopens redirected stdin on each input line",
		args: []string{"-n", "r /dev/stdin", "f3"}, stdinPath: stdinFile, seedTree: sedTree,
	}}
	cases = append(cases, sedScriptCases()...)
	cases = append(cases, sedOptionCases()...)
	cases = append(cases, sedBigCases()...)
	cases = append(cases, sedCaptureCases()...)
	cases = append(cases, sedDebugCases()...)
	cases = append(cases, sedUTF8Cases()...)
	cases = append(cases, sedNullDataMultilineCases()...)
	cases = append(cases, sedBracketEscapeCases()...)
	cases = append(cases, sedReadNewlineCases()...)
	for _, script := range []string{
		"b done\x00target\np\n:done\x00label\n=",
		"b a\vb\fc\rd\np\n:a\vb\fc\rd\n=",
		"v 4.9\x00suffix\n=",
		"b label\xff\np\n:label\xff\n=",
		"w result\x00suffix\n",
		"r \x00suffix\n",
	} {
		cases = append(cases, invocation{
			name: "sed script name " + strconv.Quote(script),
			args: []string{"--debug", "-n", "-f", "script"}, stdin: "first\nsecond\n",
			seedTree: func(t *testing.T, dir string) { seedWrite(t, dir, "script", script) },
		})
	}
	if rawByteNamesHeld(t) {
		cases = append(cases, invocation{
			name: "in-place backup through a raw-byte symlink target",
			args: []string{"-i.bak", "--follow-symlinks", "s/original/edited/", "link"},
			seedTree: func(t *testing.T, dir string) {
				seedWrite(t, dir, "target\xff", "original\n")
				seedSymlink(t, dir, "target\xff", "middle")
				seedSymlink(t, dir, "middle", "link")
			},
		})
	}
	return cases
}

// sedReadNewlineCases: glibc takes a ^ in the middle of a regex as true
// after a newline that the match reads, also without the M flag. A newline
// before the start of the match does not count. A $ is true before a newline
// that the match reads next. With -z the dfa of GNU sed first runs on the
// whole text when a search starts at its first byte. Its line end is the
// NUL, so it refuses such a match.
//
// The pass of glibc for the groups does not take such a $. It runs for an s
// command when the regex has a group, and for each regex with a
// backreference. It keeps only the paths to the first end node of the last
// state: the node with no anchor before it, else the node of the first
// anchor. Without a path that it keeps, the match from that start is lost.
//
// From the start of a group to the end of a backreference to it, glibc
// does not take a ^ after a read newline.
func sedReadNewlineCases() []invocation {
	two := "ab\nc\n"
	ba := "b\na\n"
	bc := "b\nc\n"
	cases := []invocation{
		{name: "$ before a read newline", args: []string{"-E", "N;s/b$\\n/X/"}, stdin: ba},
		{name: "$ before a read newline in a bracket", args: []string{"-E", "N;s/b$[^a]/X/"}, stdin: ba},
		{name: "$ before a newline that the match does not read", args: []string{"-E", "N;s/b$/X/g"}, stdin: ba},
		{name: "$ then a newline then $", args: []string{"-E", "N;s/b$\\nc$/X/"}, stdin: bc},
		{name: "$ then a word boundary", args: []string{"-E", "N;s/b$\\b\\n/X/;s/b$\\B\\n/Y/"}, stdin: bc},
		{name: "$ before a read newline in an address", args: []string{"-E", "-n", "N;/(b)$\\n/p"}, stdin: ba},
		{name: "BRE $ before a group close", args: []string{"N;s/\\(b$\\)\\n/X/;s/b$\\n/Y/"}, stdin: bc},
		{name: "group loses $ before a read newline", args: []string{"-E", "N;s/(b)$\\n/X/"}, stdin: ba},
		{name: "group loses the start, search goes on", args: []string{"-E", "N;s/(b)$\\n|a/X/g"}, stdin: "b\nab\n"},
		{name: "group loses the longest end", args: []string{"-E", "N;s/(b$\\n)?b?/X/g"}, stdin: bc},
		{name: "group with another path to the end", args: []string{"-E", "N;s/(b$|b)\\n/X/"}, stdin: bc},
		{name: "group after a match", args: []string{"-E", "N;s/a|(b)$\\n/X/g"}, stdin: two},
		{name: "first end node has no anchor", args: []string{"-E", "N;N;s/(x)|$\\n|\\n$/[&]/g"}, stdin: "\nb\n\n"},
		{name: "first end node of a later $", args: []string{"-E", "N;N;s/(x)|$\\n$|\\n$/[&]/g"}, stdin: "\nb\n\n"},
		{name: "first end node of an earlier $", args: []string{"-E", "N;N;s/(x)|\\n$|$\\n$/[&]/g"}, stdin: "\nb\n\n"},
		{name: "first end node of \\B", args: []string{"-E", "N;N;s/(x)|$\\n\\B|\\n$/[&]/g"}, stdin: "\nb\n\n"},
		{name: "backreference in an address", args: []string{"-E", "-n", "N;/(b)$\\n\\1/p;/(b)\\n\\1/p"}, stdin: "b\nb\n"},
		{name: "backreference takes a shorter end", args: []string{"-E", "N;s/(b)$\\n\\1|b/[&]/"}, stdin: "b\nb\n"},
		{name: "^ before a backreference", args: []string{"-E", "N;N;s/(.*){1,2}^\\1$/[&]/"}, stdin: "\n\n\nb\n"},
		{name: "^ before a backreference, shorter match", args: []string{"-E", "N;N;s/(.*)^\\1/[&]/"}, stdin: "\n\n\n"},
		{name: "^ between a group and its backreference", args: []string{"-E", "N;N;s/(\\n)^x\\1/[&]/"}, stdin: "\nx\n\n"},
		{name: "^ at the start of a group", args: []string{"-E", "N;s/\\n^(x)\\1/[&]/"}, stdin: "\nxx\n"},
		{name: "^ at the start of a later group", args: []string{"-E", "N;s/(y)\\n^(x)\\1/[&]/"}, stdin: "y\nxy\n"},
		{name: "^ before the start of a group", args: []string{"-E", "N;s/\\n^x(y)\\1/[&]/"}, stdin: "\nxyy\n"},
		{name: "^ after a backreference", args: []string{"-E", "N;N;s/(\\n)\\1^x/[&]/;s/(\\n)\\1(^x)/<&>/"}, stdin: "\n\nx\n"},
		{name: "^ after a newline after a backreference", args: []string{"-E", "N;s/(x)\\1\\n^y/[&]/"}, stdin: "xx\ny\n"},
		{name: "^ on a branch with no backreference", args: []string{"-E", "N;s/(.*)^(x|\\1)$/[&]/"}, stdin: "\nx\n"},
		{name: "-z first search refuses $ before a newline", args: []string{"-z", "-E", "s/b$\\n/X/"}, stdin: ba},
		{name: "-z later search takes $ before a newline", args: []string{"-z", "-E", "s/a|b$\\n/X/g"}, stdin: ba},
		{name: "read newline then ^", args: []string{"-E", "N;s/\\n^/[&]/"}, stdin: two},
		{name: "read newline then ^ in a group", args: []string{"-E", "N;s/(\\n)^|c/[&]/"}, stdin: two},
		{name: "read newline then ^ before a letter", args: []string{"-E", "N;s/b\\n^c/[&]/"}, stdin: two},
		{name: "period then ^", args: []string{"-E", "N;s/.^/[&]/g"}, stdin: "a\nb\nc\n"},
		{name: "negated bracket then ^", args: []string{"-E", "N;N;s/[^a]^/[&]/g"}, stdin: "\nbaaa\n\n"},
		{name: "^ after a newline that the match does not read", args: []string{"-E", "N;s/a|^c/[&]/g"}, stdin: two},
		{name: "^ after a newline in an address", args: []string{"-E", "-n", "N;/b\\n^c/p"}, stdin: two},
		{name: "^ alone after a newline in an address", args: []string{"-n", "N;/^c/p"}, stdin: two},
		{name: "BRE ^ after a group open", args: []string{"N;s/a\\|\\n\\(^\\)/[&]/g"}, stdin: two},
		{name: "-z first search refuses ^ after a newline", args: []string{"-z", "-E", "s/\\n^/[&]/"}, stdin: two},
		{name: "-z first search refuses .^", args: []string{"-z", "-E", "s/.^/[&]/g"}, stdin: two},
		{name: "-z later search takes ^ after a newline", args: []string{"-z", "-E", "s/a|\\n^/[&]/g"}, stdin: two},
		{name: "-z first search takes another branch", args: []string{"-z", "-E", "s/\\n^|c/[&]/"}, stdin: two},
		{name: "-z second match", args: []string{"-z", "-E", "s/a|\\n^/[&]/2"}, stdin: two},
		{name: "-z \\B and an interval before ^", args: []string{"-z", "-E", "s/\\B[^ ]{1,2}^|é/[&]/g"}, stdin: "b\xc3\xfd\xbf\xbf\xbf\xbf\xbf\n"},
		{name: "-z address refuses ^ after a newline", args: []string{"-z", "-E", "/a[^a]^/s/^/X/"}, stdin: "ba\naa\n\naa\n"},
		{name: "-z with \\` before ^", args: []string{"-z", "-E", "s/\\`b\\n^|a/X/"}, stdin: "b\na"},
	}
	for _, c := range cases {
		cases = append(cases, invocation{name: "C.UTF-8 " + c.name, args: c.args, stdin: c.stdin, env: []string{"LC_ALL=C.UTF-8"}})
	}
	return cases
}

// sedBracketEscapeCases: in POSIX mode (--posix or POSIXLY_CORRECT) sed
// converts no escape inside a bracket expression of a regex. A ] just after
// [ or [^ ends the bracket for this rule. \n is one of these escapes, and an
// escaped delimiter n is the byte n. The dfa refuses a bracket such as
// [:alpha:] in each mode, and POSIXLY_CORRECT turns that check off.
func sedBracketEscapeCases() []invocation {
	in := "A\tB\\d65x\\\\n:d65 [A\n"
	posix := []string{"POSIXLY_CORRECT=1"}
	cases := []invocation{
		{name: "posix bracket keeps a decimal escape", args: []string{"--posix", "s/[\\d65]/Z/g"}, stdin: in},
		{name: "posix ERE bracket keeps a hex escape", args: []string{"--posix", "-E", "s/[\\x41]/Z/g"}, stdin: in},
		{name: "POSIXLY_CORRECT bracket keeps a tab escape", args: []string{"s/[\\t]/Z/g"}, stdin: in, env: posix},
		{name: "posix bracket keeps \\cA", args: []string{"--posix", "s/[\\cA]/Z/g"}, stdin: in},
		{name: "posix range of escapes", args: []string{"--posix", "s/[\\d65-\\d66]/Z/g"}, stdin: in},
		{name: "posix escape after a class", args: []string{"--posix", "s/[[:alpha:]\\d65]/Z/g"}, stdin: in},
		{name: "posix ] after [ ends the bracket", args: []string{"--posix", "s/[]\\d65]/Z/g"}, stdin: in},
		{name: "posix ] after [^ ends the bracket", args: []string{"--posix", "s/[^]\\d65]/Z/g"}, stdin: in},
		{name: "posix escape after a bracket", args: []string{"--posix", "s/[[]\\d65/Z/g"}, stdin: in},
		{name: "posix escaped [ opens no bracket", args: []string{"--posix", "s/\\[\\d65/Z/g"}, stdin: in},
		{name: "posix backslash in a bracket", args: []string{"--posix", "s/[\\]\\d65/Z/g"}, stdin: in},
		{name: "posix escape after [:]", args: []string{"--posix", "s/[:]\\d65/Z/g"}, stdin: in},
		{name: "posix escape after [.a.]", args: []string{"--posix", "-E", "s/[.a.]\\n/<&>/g"}, stdin: "a.n\\na\n"},
		{name: "posix newline escape in a bracket", args: []string{"--posix", "N;s/[a\\n]/X/g"}, stdin: ".\nb\\n\n"},
		{name: "posix newline escape after [.]", args: []string{"--posix", "N;s/[.]\\nb/X/"}, stdin: ".\nb\\n\n"},
		{name: "newline escape in a bracket", args: []string{"N;s/[a\\n]/X/g"}, stdin: ".\nb\\n\n"},
		{name: "decimal escape in a bracket", args: []string{"s/[\\d65]/Z/g"}, stdin: in},
		{name: "escaped delimiter n", args: []string{"sn\\nnXn"}, stdin: "n\nab\n"},
		{name: "escaped delimiter n after N", args: []string{"N;sn\\nnXn"}, stdin: "n\nab\n"},
		{name: "escaped delimiter n in a bracket", args: []string{"N;sn[\\n]nXn"}, stdin: "n\nab\n"},
		{name: "escaped delimiter n in an address", args: []string{"N;\\n\\nnd"}, stdin: "n\nab\n"},
	}
	for _, rx := range []string{"[:alpha:]", "[:a:]", "[^:a:]", "[:é:]", "[:a\\:]", "[::]", "[:a]", "[:]a:]", "[]:a:]", "[:a-b:]", "[:a[:alpha:]:]", "[:a[=a=]:]", "[:a[.a.]:]", "[:-:]"} {
		cases = append(cases,
			invocation{name: "colon bracket " + rx, args: []string{"s/" + rx + "/X/"}, stdin: "a:b\n"},
			invocation{name: "colon bracket -E " + rx, args: []string{"-E", "s/" + rx + "/X/"}, stdin: "a:b\n"})
	}
	cases = append(cases,
		invocation{name: "colon bracket with --posix", args: []string{"--posix", "s/[:a:]/X/"}, stdin: "a:b\n"},
		invocation{name: "colon bracket with POSIXLY_CORRECT", args: []string{"s/[:a:]/X/"}, stdin: "a:b\n", env: posix},
		invocation{name: "colon bracket in an address", args: []string{"-n", "$!d;/[:a:]/p"}},
		invocation{name: "colon bracket with I", args: []string{"s/[:a:]/X/I"}, stdin: "a:b\n"},
		invocation{name: "colon bracket before a bad regex", args: []string{"s/[:a:]/X/;s/\\(/X/"}, stdin: "a:b\n"},
		invocation{name: "colon bracket after a bad regex", args: []string{"s/[:a:]\\(/X/"}, stdin: "a:b\n"},
		invocation{name: "colon bracket after a bad reference", args: []string{"s/[:a:]/\\1/"}, stdin: "a:b\n"})
	for _, c := range cases {
		cases = append(cases, invocation{name: "C.UTF-8 " + c.name, args: c.args, stdin: c.stdin, env: append([]string{"LC_ALL=C.UTF-8"}, c.env...)})
	}
	return cases
}

// sedNullDataMultilineCases: with -z, a regex with the M flag matches in one
// part of the pattern space at a time, and a NUL divides two parts. The
// anchors match at the ends of each part. A newline is an anchor only when
// the regex comes before -z on the command line. GNU sed first runs its dfa
// on the pattern space, where a NUL divides nothing. The dfa decides an
// address unless it cannot read the pattern, and its anchor is the NUL only
// when the regex comes after -z. In the dfa, \` and \' are ^ and $. The
// command of e stops at a NUL.
func sedNullDataMultilineCases() []invocation {
	var cases []invocation
	const in = "a\nb\x00b\nc\x00d\x00"
	for _, script := range []string{
		`s/^/</Mg`, `s/$/>/Mg`, "s/\\`b/X/Mg", `s/b\'/X/Mg`, `s/c\'/X/Mg`, "s/\\`/X/Mg", `s/\'/X/Mg`,
		`s/b.b/X/Mg`, `s/b.b/X/g`, `s/a.b/X/Mg`, `s/b[^x]b/X/Mg`, `s/[^x]*/X/Mg`, `s/.*/X/Mg`, `s/.*/X/M2`, `s/.*/X/M3`,
		`s/b\x00b/X/M`, `s/\n/X/Mg`, `s/x*/-/Mg`, `s/^$/E/Mg`, `s/^b/X/Mg;s//Y/g`, `/^b/M{s//Y/g}`, `s/B/X/IMg`,
		`s/c\x00d/X/Mg`, `s/c$/X/M;s/^d/Y/M`, `s/\W/S/Mg`, `s/^b\nc$/X/M`, `s/^a\nb$/X/M`, `s/b$/X/M2`,
		`s/^./X/M2`, `s/^./X/M3`, `s/^./X/M2g`, `s/a*$/X/Mg`, `s/^a*/X/Mg`, `s/\(b\)\n*\(.\)$/\2\1/Mg`,
		`s/\(^.\)\(\n\)\?/[\2\1]/Mg`, `s/\(.\)$/<\1>/M3`, `s/\(.\)$/<\1>/M2g`, `s/d$/&\x00/;s/^$/E/Mg`, `s/\(x\)*$/[\1]/Mg`,
		`s/^\(.\)\(.\)/\2\1/Mg`, `s/\<./X/Mg;s/.\>/Y/Mg`, `s/\b/|/Mg`, `s/\B/|/Mg`,
	} {
		cases = append(cases,
			invocation{name: "sed -z N;N;" + script, args: []string{"-z", "N;N;" + script}, stdin: in},
			invocation{name: "sed -z --debug N;N;" + script, args: []string{"-z", "--debug", "N;N;" + script}, stdin: in},
			invocation{name: "sed -z N;N;" + script + " UTF-8", args: []string{"-z", "N;N;" + script}, stdin: in, env: []string{"LC_ALL=C.UTF-8"}},
			invocation{name: "sed -z " + script, args: []string{"-z", script}, stdin: in},
			invocation{name: "sed N;N;" + script, args: []string{"N;N;" + script}, stdin: in})
	}
	for _, addr := range []string{
		`/^b$/M`, `/^c/M`, `/^d/M`, `/c$/M`, `/^b/M`, `/b$/M`, `/a$/M`, `/^d/M,/x/`, `0,/^b/M`, `/^b/M!`, "/\\`b/M", `/c\'/M`, `/^$/M`, `/a\nb/M`, `/\(b\).\1/M`,
	} {
		cases = append(cases,
			invocation{name: "sed -z -n N;N;" + addr + "p", args: []string{"-z", "-n", "N;N;" + addr + "p"}, stdin: in},
			invocation{name: "sed -z -n " + addr + "p", args: []string{"-z", "-n", addr + "p"}, stdin: in},
			invocation{name: "sed -n " + addr + "p", args: []string{"-n", addr + "p"}, stdin: in})
	}
	for _, script := range []string{
		`s/$/\x00/;s/^/</Mg`, `s/$/\x00/;s/$/>/Mg`, `s/$/\x00/;s/^$/E/Mg`, `s/^/\x00/;s/^$/E/Mg`, `s/$/\x00/;s/x*/E/Mg`,
		`s/$/\x00/;s/x*/E/M3`, `s/$/\x00\x00/;s/^$/E/Mgp`, `s/a/&\x00/;s/\x00/X/Mg`, `s/a/&\x00/;s/[^b]/X/Mg`,
		`s/a/&\x00/;s/a\?$/X/Mg`, `s/a/&\x00/;s/\(a\)\?\(^b\)\?/[\1\2]/Mg`, `s/a/&\x00/;s/^./\U&/Mg`, `s/a/&\x00/;/^$/M!d`,
	} {
		cases = append(cases, invocation{name: "sed -z " + script, args: []string{"-z", script}, stdin: "ab\x00"})
	}
	for _, script := range []string{
		"s/\\`b/X/Mg", `s/b\'/X/Mg`, `s/b.b/X/Mg`, `s/.*/X/Mg`, `s/.*/X/M3`, `s/^b/X/Mg`, `s/b$/X/Mg`, `s/b$/X/M2`,
		`s/^./X/M4`, `s/^./X/Mg`, `s/.$/X/M3`, `s/.$/X/Mg`, `s/a*$/X/Mg`, `s/^a*/X/Mg`, `s/^[bd]/X/Mg`, `s/[bc]$/X/Mg`, `/^b/M!d`, `/b$/M!d`,
		`s/^/</Mg`, `s/$/>/Mg`, `s/^/</M2`, `s/$/>/M2`, `s/^*/</Mg`, `s/\(^\)/</Mg`, `s/^$/E/Mg`, `s/c$/X/M`, `s/^d/Y/M`, `s/c$/X/Mg;s/^d/Y/Mg`,
		`s/\(c\)$/X/M`, `s/\(c\)\1*$/X/M`, `s/^\(d\)\1*/X/Mg`, `s/^\(b\)\1*/X/Mg`, `s/c.\?$/X/M`, `s/c.*$/X/M`, `s/^b$/X/Mg`, `s/c.d/X/M`,
		`s/c[[=x=]]*$/X/M`, `s/c[[.x.]]*$/X/Mg`, `s/c\W/X/M`, `s/c\>$/X/M`, `s/[^b]$/X/Mg`, `s/^[b-d]/X/Mg`, `s/C$/X/IM`,
		`/c$/M!s/c/X/`, `/^d/M!s/d/X/`, `/b.b/M!d`, `/^c.d$/M!d`, `/\(c\).d/M!d`, `/^\(c\)\1*.d$/M!d`, `/\(c\)\1*$/M!d`, `/^\(b\)\1*/M!d`,
		`/c[[=x=]]*$/M!d`, `/c\>$/M!d`, `/[^b]$/M!d`, `/^b$/Ms//X/`, `/b$/M{s//X/g}`, `/^c/M{s//X/g}`, `/b$/M{s//X/g};/b$/M!d`, `/[bc]$/IM{s//X/g}`,
		"/\\`b/M!d", `/d\'/M!d`, "s/\\`a/X/Mg",
	} {
		cases = append(cases,
			invocation{name: "sed -e N;N;" + script + " -z", args: []string{"-e", "N;N;" + script, "-z"}, stdin: in},
			invocation{name: "sed -e N;N;" + script + " -z UTF-8", args: []string{"-e", "N;N;" + script, "-z"}, stdin: in, env: []string{"LC_ALL=C.UTF-8"}})
	}
	for _, addr := range []string{
		`/b.b/M`, `/b\x00b/M`, `/b[^x]b/M`, `/c.d$/M`, `/\(b\).b/M`, `/b$.^b/M`, `/^b.b/M`, `/b.*d/M`, `/B.B/IM`, `/b\W\+b/M`, `/b\>.\<b/M`,
		`/b\b.\bb/M`, `/a\nb.b\nc.d/M`, `/b.b/M!`, `/c.d/M,/x/`, `/b\(.\)b/M`, `/\w.\w/M`, `/[a-c].[a-c]/M`, `/b[[=x=]]*.b/M`, `/\(b\)\x00\1/M`,
		"/b.\\`b/M", `/b\'.b/M`, "/\\`b.b/M", `/c\'/M`,
	} {
		cases = append(cases,
			invocation{name: "sed -z -n N;N;" + addr + "p", args: []string{"-z", "-n", "N;N;" + addr + "p"}, stdin: in},
			invocation{name: "sed -z -n N;N;" + addr + "p UTF-8", args: []string{"-z", "-n", "N;N;" + addr + "p"}, stdin: in, env: []string{"LC_ALL=C.UTF-8"}},
			invocation{name: "sed -z -n N;N;" + addr + "{s//X/g;p}", args: []string{"-z", "-n", "N;N;" + addr + "{s//X/g;p}"}, stdin: in})
	}
	for _, script := range []string{
		"/\\`b/Mp", `/a\'/Mp`, "/\\`b/M{s//X/;p}", "/\\`b/p", "s/\\`b/X/Mp", "/\\(a\\)\\1*\\n\\`b/Mp", "/\\`a\\nb/M!p", `/a\'\nb/Mp`,
	} {
		cases = append(cases,
			invocation{name: "sed -n N;" + script, args: []string{"-n", "N;" + script}, stdin: "a\nb\n"},
			invocation{name: "sed -n N;" + script + " UTF-8", args: []string{"-n", "N;" + script}, stdin: "a\nb\n", env: []string{"LC_ALL=C.UTF-8"}})
	}
	return append(cases,
		invocation{name: "sed -z s///e, a NUL in the command", args: []string{"-z", `s/a/echo x\x00y/e`}, stdin: "ab\x00"},
		invocation{name: "sed s///e, a NUL in the command", args: []string{"--debug", `s/a/echo x\x00y/e`}, stdin: "ab\n"},
		invocation{name: "sed e, a NUL in the pattern space", args: []string{`s/$/\x00zz/;e`}, stdin: "echo q\n"},
		invocation{name: "sed e command, a NUL in the command", args: []string{`1e echo a\x00b`}, stdin: "ab\n"},
		invocation{name: "sed e, a NUL at the start", args: []string{`s/^/\x00/;e`}, stdin: "ab\n"},
		invocation{name: "sed -z s///Me, a part is the command", args: []string{"-z", `s/ /\x00/;s/^.*$/echo &/Me`}, stdin: "ab cd\x00"})
}

// sedUTF8Cases: in a UTF-8 locale, sed reads characters of UTF-8 in a regex,
// in y and in the case conversions of s. A byte that starts no character
// stays a byte. Each script also runs in the C locale, where each byte is a
// character. The names of the locale come from LC_ALL, LC_CTYPE and LANG.
func sedUTF8Cases() []invocation {
	var cases []invocation
	for _, c := range []struct {
		in   string
		args []string
	}{
		{"a\xffb\n", []string{"s/\\B/|/g"}},
		{"\xffb\n", []string{"s/\\B/|/g"}},
		{"\xffb\n", []string{"s/\\b/|/g"}},
		{"a\xc3\n", []string{"s/\\B/|/g"}},
		{" \xff \n", []string{"s/\\B/|/g"}},
		{"a\xe2\x82b\n", []string{"s/\\B/|/g"}},
		{"éé\n", []string{"s/\\B/|/g"}},
		{"éé\n", []string{"s/x*\\B/|/g"}},
		{"éé\n", []string{"s/\\>/|/g"}},
		{"éa\n", []string{"s/\\B\\|x/|/g"}},
		{"a\xffb\n", []string{"s/a\\xffb/\\U&/"}},
		{"\xffb\n", []string{"s/\\xffb/\\u&/"}},
		{"xé\n", []string{"s/x\\xc3/\\U&/"}},
		{"a\xe2\x82x\n", []string{"s/a\\xe2\\x82x/\\U&/"}},
		{"aéb\n", []string{"s/./X/g"}},
		{"a\xffb\n", []string{"s/./X/g"}},
		{"a\xc3b\n", []string{"s/./X/g"}},
		{"éÉ\n", []string{"s/é/x/Ig"}},
		{"aéz\n", []string{"s/[à-ê]/R/g"}},
		{"a\xc2\x80|ÿ|Ā|€|\x80|\xff|\xc3|z\n", []string{"s/[\\d128-\\d255]/H/g"}},
		{"b|ÿ|Ā|\xff\n", []string{"s/[a-\\d255]/H/g"}},
		{"z{\xc2\x80\xc2\x81\x80\n", []string{"s/[z-\\d128]/H/g"}},
		{"aé\x80Ā\n", []string{"s/[^\\d128-\\d255]/H/g"}},
		{"AéÉ\x80ÿµŸ\n", []string{"s/[\\d128-\\d255]/H/Ig"}},
		{"Ãé©\n", []string{"s/[\\d195-\\d255]/H/g"}},
		{"café è\n", []string{"-E", "s/[\\o200-\\xff]+/H/g"}},
		{"a\né\n\x80\n", []string{"/[\\d128-\\d255]/d"}},
		{"x\n", []string{"s/[\\d200-\\d128]/H/g"}},
		{"x\n", []string{"s/[\\d128-z]/H/g"}},
		{"x\n", []string{"s/[\\d128-ÿ]/H/g"}},
		{"x\n", []string{"s/[\\d128-\\d255-z]/H/g"}},
		{"aé\n", []string{"s\xa9é\xa9X\xa9"}},
		{"aé\n", []string{"s\xa9a\xa9é\xa9"}},
		{"aé\n", []string{"y\xa9é\xa9X\xa9"}},
		{"aé\n", []string{"y\xa9a\xa9é\xa9"}},
		{"aé\n", []string{"-n", "\\\xa9é\xa9p"}},
		{"a\n", []string{"s\xa9a\xa9\xe2\xa9x\xa9"}},
		{"a\n", []string{"s\xa9a\xa9\xc3\xc3\xa9"}},
		{"a\n", []string{"séaébé"}},
		{"a\n", []string{"y界a界b界"}},
		{"a\n", []string{"\\💡a💡p"}},
		{"s\x00a\x00b\x00", []string{"-f", "-"}},
		{"s\xffa\xffb\xff", []string{"-f", "-"}},
		{"s\xc3a\xc3b\xc3", []string{"-f", "-"}},
		{"aé\n", []string{"s\xa9\\\xc3\xa9\xa9X\xa9"}},
		{"a\n", []string{"s\xa9\xc3\xa9X\xa9"}},
		{"a\n", []string{"s\xa9\xe2\x82\xa9X\xa9"}},
		{"a\n", []string{"s\xa9\xc3[\xa9]\xa9X\xa9g"}},
		{"aé]\n", []string{"s\xa9[\xc3\xa9]\xa9X\xa9"}},
		{"éa\n", []string{"y/éa/eb/"}},
		{"éa\n", []string{"s/.*/\\U&/"}},
		{"ÉA\n", []string{"s/.*/\\L&/;s/^./\\u&/"}},
		{"é\xff\n", []string{"l"}},
		{"éa\n", []string{"s/\\w/W/g"}},
		{"é\n", []string{"s/\\xc3/Z/"}},
		{"ab\n", []string{"y/a/é/"}},
		{"a\xffb\n", []string{"s/a.b/X/"}},
		{"a\xffb\n", []string{"s/a[^x]b/X/"}},
		{"a\xffb\n", []string{"s/\\o377/X/"}},
		{"éé\n", []string{"s/x*/-/g"}},
		{"\xed\xa0\x80\n", []string{"s/./X/g"}},
		{"\xc0\x80\n", []string{"s/./X/g"}},
		{"\xf4\x8f\xbf\xbf\n", []string{"s/./X/g"}},
		{"\xf4\x90\x80\x80\n", []string{"s/./X/g"}},
		{"\xc3\xa9\n", []string{"s/\\xa9/Z/"}},
		{"éééa\n", []string{"s/é*/X/g"}},
		{"é\xc3\n", []string{"s/[é]/X/g"}},
		{"é\xffb\n", []string{"s/[^a]/X/g"}},
		{"K\n", []string{"s/k/X/Ig"}},
		{"k\n", []string{"s/K/X/Ig"}},
		{"É\n", []string{"s/[é]/X/I"}},
		{"x\n", []string{"s/[a-é]/X/"}},
		{"x\n", []string{"s/[α-ω]/X/"}},
		{"é²中٣\u0301‿\n", []string{"s/[[:alpha:]]/A/g"}},
		{"ÉΣé\n", []string{"s/[[:upper:]]/U/g"}},
		{"¿«a\n", []string{"s/[[:punct:]]/P/g"}},
		{" x\xa0x\u3000x\n", []string{"s/[[:space:]]/S/g"}},
		{"٣3\n", []string{"s/[[:digit:]]/D/g"}},
		{"é中٣_\n", []string{"s/\\w/W/g"}},
		{"éa b\n", []string{"s/\\b/|/g"}},
		{"éa b\n", []string{"s/\\</|/g"}},
		{"éa b\n", []string{"s/\\>/|/g"}},
		{"éa béc\n", []string{"s/\\B/|/g"}},
		{"ßﬁǅǆ\n", []string{"s/.*/\\U&/"}},
		{"ǆa\n", []string{"s/.*/\\u&/"}},
		{"ÉΣ\n", []string{"s/.*/\\L&/"}},
		{"éaé\n", []string{"y/éa/EÀ/"}},
		{"éa\n", []string{"y/éa/E/"}},
		{"éa\n", []string{"y/éa/E/J"}},
		{"éa\n", []string{"y/éa/E/ ; p"}},
		{"aéa\n", []string{"s/./X/2"}},
		{"éé\n", []string{"s/\\(.\\)\\1/X/"}},
		{"a\xff\n", []string{"s/[\\xff]/X/"}},
		{"a\xffé\n", []string{"s/[^a]/X/g"}},
		{"a\xffé \n", []string{"s/\\W/X/g"}},
		{"a\xffé \n", []string{"s/\\S/X/g"}},
		{"éeÉ\n", []string{"s/[[=é=]]/X/g"}},
		{"éeÉ\n", []string{"s/[[=e=]]/X/g"}},
		{"éeÉ\n", []string{"s/[[.é.]]/X/g"}},
		{"aé\n", []string{"s/[[:alpha:]é]/X/g"}},
		{"a\xffb\n", []string{"s/\\b/|/g"}},
		{"a\xffb\n", []string{"s/\\</|/g"}},
		// glibc moves the start of a search past each character that
		// leaves its DFA in the initial state. It keeps the move when the
		// only match is the empty one at the first position.
		{"\xbf b\n", []string{"s/\\W*\\B/[&]/g"}},
		{". b\n", []string{"s/\\W*\\B/[&]/g"}},
		{".. b\n", []string{"s/[ .]*\\B/[&]/g"}},
		{"ab c\n", []string{"s/\\w*\\B/X/g"}},
		{". b\n", []string{"s/\\(\\W\\)*\\B/[&]/g"}},
		{". b\n", []string{"s/\\W*\\(\\B\\)/[\\1]/g"}},
		{". b\n", []string{"s/x*\\W*\\B/[&]/g"}},
		{". b\n", []string{"s/\\W*\\B\\|z/[&]/g"}},
		{". b\n", []string{"s/\\W\\{0,\\}\\B/[&]/g"}},
		{"a.é- b\n", []string{"s/\\W*\\B/[&]/g"}},
		{"ééé x\n", []string{"s/\\w*\\B/[&]/g"}},
		{"é\xbf b\n", []string{"s/\\W*\\B/[&]/g"}},
		{"a\n\n b\n", []string{"N;N;s/[^a]*\\B/[&]/Mg"}},
		// Under I, glibc tries a match inside the last character of the
		// text when the upper case of that character has fewer bytes.
		{"ı\n", []string{"s/\\>/X/I"}},
		{"aı\n", []string{"s/\\>/X/Ig"}},
		{"ıa\n", []string{"s/\\>/X/Ig"}},
		{"ı ı\n", []string{"s/\\>/X/Ig"}},
		{"ıı\n", []string{"s/\\>/X/Ig"}},
		{"ı\n", []string{"s/\\B/X/Ig"}},
		{"ſ\n", []string{"s/\\>\\xbf/<&>/Ig"}},
		{"ⱥ\n", []string{"s/\\>/X/Ig"}},
		{"ɐ\n", []string{"s/\\>/X/Ig"}},
		{"ı\n", []string{"/\\>\\xb1/Is/^/Y/"}},
		{"\xc3\xa9\n", []string{"s/\\xc3\\xa9/X/"}},
		{"\xc3\xa9\n", []string{"s/[\\xc3][\\xa9]/X/"}},
		{"éa\n", []string{"s/\\xa9/X/I"}},
		{"aéa\n", []string{"s/\\xa9/X/Ig"}},
		{"ééa\n", []string{"s/\\xa9\\xc3/X/I"}},
		{"a\xa9b\n", []string{"s/\\xa9/X/I"}},
		{"éa\n", []string{"/\\xa9/Is/^/Y/"}},
		{"ıb\n", []string{"/\\xb1/Is/^/Y/"}},
		{"ıb\n", []string{"/\\xb1b/Is/^/Y/"}},
		{"aé\n", []string{"/\\xa9$/Is/^/Y/"}},
		{"éa\n", []string{"/\\xa9[a-z]/s/^/Y/"}},
		{"éa\n", []string{"/\\xa9[[:alpha:]]/s/^/Y/"}},
		{"éa\n", []string{"/\\xa9./s/^/Y/"}},
		{"é\n", []string{"s/\\(\\xc3\\)/[\\1]/"}},
		{"aé\n", []string{"s/a\\|é/X/g"}},
		{"éé\n", []string{"s/é\\{2\\}/X/"}},
		{"Éé\n", []string{"s/É/X/Ig"}},
		{"ab\n", []string{"s/[^é]/X/g"}},
		{"éa\n", []string{"s/./(&)/g"}},
		{"a\xffé\n", []string{"s/.*/\\U&/"}},
		{"É\xc3\n", []string{"s/.*/\\L&/"}},
		{"a\xffb\n", []string{"y/\\xff/X/"}},
		{"a\xffb\n", []string{"y/a\\xff/XY/"}},
		{"aéb\n", []string{"y/é/\\xff/"}},
		{"aéb\n", []string{"y/aé/é\\n/"}},
		{"aé\n", []string{"--debug", "y/aé/éa/"}},
		{"aé\n", []string{"--debug", "s/é/É/"}},
		{"aé\n", []string{"--debug", "-n", "/[é]/p;l"}},
		{"ab\n", []string{"y/aa/bc/"}},
		{"é\n", []string{"y/\\xc3/X/"}},
		{"aé\n", []string{"--debug", "y/aa/bc/"}},
		{"\x00ABC\n", []string{"--debug", `y/A\x00BC/12\x004/`}},
		{"é\xc3\n", []string{"y/\\xc3/X/"}},
		{"a\xffbé\n", []string{"s/.*/\\U&/"}},
		{"\xffab\n", []string{"s/.*/\\U&/"}},
		{"é\xffa\n", []string{"s/.*/\\U&/"}},
		{"ab\xc3\n", []string{"s/.*/\\U&/"}},
		{"a\xc3bc\n", []string{"s/a\\(.*\\)/\\U&-\\1/"}},
		{"a\xffb\n", []string{"s/\\(a\\)\\(.*\\)/\\U\\1\\2x/"}},
		{"ab\n", []string{"s/a/\\xff\\U&/"}},
		{"ab\n", []string{"s/a/\\U\\xffx&/"}},
		{"éa\n", []string{"s/.*/\\u&/"}},
		{"\xffa\n", []string{"s/.*/\\u&/"}},
		{"éa\n", []string{"s/.*/\\U\\l&/"}},
		{"a\xc3bc\n", []string{"s/.*/\\U&\\Ex/"}},
		{"a\xc3bc\n", []string{"s/.*/\\U&\\E&x/"}},
		{"a\xc3bc\n", []string{"s/\\(a\\)\\(.*\\)/\\U&\\E\\2x/"}},
		{"a\xc3bc\n", []string{"s/.*/&x/"}},
		{"a\xc3b a\xc3b\n", []string{"s/a\\(\\S*\\)/\\U\\1[&]/g"}},
		{"\xc3bc\n", []string{"s/.*/\\u&x/"}},
		{"x\xc3\n", []string{"s/x/\\u\\xffy/"}},
		{"x\n", []string{"s/x/\\u\\xe2\\x82y/"}},
		{"aé\n", []string{"s/a/\\u\\xc3\\xa9/"}},
		{"İıiI\n", []string{"s/i/X/Ig"}},
		{"sSſ\n", []string{"s/[s]/X/Ig"}},
		{"ſ\n", []string{"s/[a-z]/X/I"}},
		{"ab\nc\n", []string{"N;s/[^a]/X/g"}},
		{"ab\nc\n", []string{"N;s/[^a]/X/Mg"}},
		{"ab\nc\n", []string{"N;s/./X/Mg"}},
		{"aé\n", []string{"-E", "s/(é|a)+/X/"}},
		{"é\n", []string{"s/[[:alpha:]-z]/X/"}},
		{"é\n", []string{"s/[[=a=]-z]/X/"}},
		{"ééé\n", []string{"s/é/X/2"}},
		{"éaé\n", []string{"/é$/s//X/"}},
		{"é\n", []string{"-n", "/^.$/p"}},
		{"é\n", []string{"-n", "/^..$/p"}},
		{"Ǆǅǆ\n", []string{"s/ǅ/X/Ig"}},
		{"aé\n", []string{"s/\\(é\\)/\\L\\1\\U\\1/"}},
		{"ﬀ\n", []string{"s/.*/\\U&/"}},
		{"é\n", []string{"--posix", "s/./X/"}},
		{"a é\n", []string{"s/\\s/X/;s/\\S\\S*/Y/"}},
		// The tables of glibc 2.39: U+0363 is punctuation there, and
		// U+1C89 of Unicode 16 is no letter.
		{"\u0363\n", []string{"s/[[:punct:]]/X/"}},
		{"\u1c89\u1c8a\n", []string{"s/[[:alpha:]]/X/g;s/.*/\\U&\\L&/"}},
		// Under I the regex compares upper cases, and the pattern is in
		// upper case but for its escaped bytes and class names. The dfa
		// takes the counterparts of gnulib, which leave out U+1C80 to
		// U+1C88, and rejects the line first when a search starts at 0.
		{"ᲄТт\n", []string{"s/т/X/Ig"}},
		{"ᲄ т\n", []string{"s/т/X/I"}},
		{"ᲄ т\n", []string{"s/т/X/2I"}},
		{"ᲄ\n", []string{"s/т*$/X/I"}},
		{"ᲄ\nᲄ т\n", []string{"/т/Id"}},
		{"ᲄт\n", []string{"s/\\(ᲄ\\)\\1/X/I"}},
		{"ᲄ т\n", []string{"s/\\bт/X/I;s/[т]/Y/I"}},
		{"ᲄ т\n", []string{"s/[[:digit:]т]/X/I"}},
		{"qQ\n", []string{"s/\\q/X/Ig;s/\\Q/Y/I"}},
		{"qQ\n", []string{"s/[[=q=]]/X/I;s/[[.q.]]/Y/I"}},
		{"x\n", []string{"s/[Z-a]/X/I"}},
		{"ab\n", []string{"s/[a-Z]/X/Ig"}},
		{"xy\n", []string{"s/[ſ-x]/X/Ig"}},
		{"aA\n", []string{"s/[[:lower:]]/X/Ig"}},
		{"éÉ ıI Iı ſs\n", []string{"s/\\(.\\)\\1/X/Ig"}},
		{"ᲄТт\n", []string{"s/ᲄ/X/Ig"}},
		{"ᲄᲅТт\n", []string{"s/[^ᲄ]/X/Ig"}},
		{"\u212akK\n", []string{"s/k/X/Ig"}},
		{"ıiI\n", []string{"s/i/X/Ig;s/ı/Y/Ig"}},
		{"ſsS\n", []string{"s/[s]/X/Ig"}},
		{"ẞß\n", []string{"s/ß/X/Ig;s/.*/\\U&/"}},
		{"ǅǄǆ\n", []string{"s/.*/\\u&\\l&/"}},
		// The mbrtowc of glibc reads a character of the first form of UTF-8, to
		// 6 bytes. The dfa of GNU sed reads only the UTF-8 of RFC 3629, and a
		// period of the regex takes a surrogate when the regex matches bytes.
		{"a\xf4\x90\x80\x80b\n", []string{"s/./X/g"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/[^ ]/X/g"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/a[^ ]b/X/"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/\\W/X/g"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/\\S/N/g"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/\\w/W/g"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/.b/X/"}},
		{"a\xf4\x90\x80\x80b\n", []string{"/^...$/d"}},
		{"a\xf4\x90\x80\x80b\n", []string{"/^a.b$/Id"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/.\\|[^q]qqq/X/g"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/a.\\|[^q]qqq/X/g"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/.[^q]/X/"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/.b\\|a/X/g"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/x*/-/Ig"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/\\B/|/g"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/.*/\\U&/"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/[^[:print:]]/P/g"}},
		{"a\xf4\x90\x80\x80b\n", []string{"s/[[:print:]]/P/g"}},
		{"a\xf7\xbf\xbf\xbfb\n", []string{"s/./X/g"}},
		{"a\xf7\xbf\xbf\xbfb\n", []string{"s/[^ ]/X/g"}},
		{"a\xf7\xbf\xbf\xbfb\n", []string{"s/x*/-/Ig"}},
		{"a\xf8\x88\x80\x80\x80b\n", []string{"s/./X/g"}},
		{"a\xf8\x88\x80\x80\x80b\n", []string{"s/[^ ]/X/g"}},
		{"a\xf8\x88\x80\x80\x80b\n", []string{"s/x*/-/Ig"}},
		{"a\xfc\x84\x80\x80\x80\x80b\n", []string{"s/./X/g"}},
		{"a\xfc\x84\x80\x80\x80\x80b\n", []string{"s/[^ ]/X/g"}},
		{"a\xfc\x84\x80\x80\x80\x80b\n", []string{"s/x*/-/Ig"}},
		{"a\xfd\xbf\xbf\xbf\xbf\xbfb\n", []string{"s/./X/g"}},
		{"a\xfd\xbf\xbf\xbf\xbf\xbfb\n", []string{"s/[^ ]/X/g"}},
		{"a\xfd\xbf\xbf\xbf\xbf\xbfb\n", []string{"s/x*/-/Ig"}},
		{"a\xed\xa0\x80b\n", []string{"s/./X/g"}},
		{"a\xed\xa0\x80b\n", []string{"s/[^ ]/X/g"}},
		{"a\xed\xa0\x80b\n", []string{"s/.\\|[^q]qqq/X/g"}},
		{"a\xed\xa0\x80b\n", []string{"/^...$/d"}},
		{"a\xed\xa0\x80b\n", []string{"s/.*/X/"}},
		{"a\xf8\x80\x80\x80\x80b\n", []string{"s/[^q]\\?/<&>/g"}},
		{"a\xf8\x80\x80\x80\x80b\n", []string{"s/./X/g"}},
		{"a\xfc\x80\x80\x80\x80\x80b\n", []string{"s/[^q]\\?/<&>/g"}},
		{"a\xfc\x80\x80\x80\x80\x80b\n", []string{"s/./X/g"}},
		{"a\xf8\x88\x80\x80b\n", []string{"s/[^q]\\?/<&>/g"}},
		{"a\xf8\x88\x80\x80b\n", []string{"s/./X/g"}},
		{"a\xfe\x80\x80\x80\x80\x80\x80b\n", []string{"s/[^q]\\?/<&>/g"}},
		{"a\xfe\x80\x80\x80\x80\x80\x80b\n", []string{"s/./X/g"}},
		{"a\xf4\x90\x80\x80\xf4\x90\x80\x80b\n", []string{"s/a\xf4\x90\x80\x80*b/X/"}},
		{"a\xfc\x84\x80\x80\x80\x80b\n", []string{"s/[\xfc\x84\x80\x80\x80\x80]/X/"}},
		{"a\xf4\x90\x80\x80b\n", []string{"y/\xf4\x90\x80\x80/x/"}},
		{"a\xf8\x88\x80\x80\x80b\n", []string{"s\xf8\x88\x80\x80\x80a\xf8\x88\x80\x80\x80X\xf8\x88\x80\x80\x80"}},
		// Under I, glibc keeps the state of a character that the end of the
		// line cuts. A cut character of 5 bytes with 3 left, or of 6 bytes
		// with 4 left, takes its next 2 bytes as its last 2 bytes.
		{"\xf8\x88\x80\n", []string{"s/[^q]/[&]/Ig"}},
		{"a\xf8\x88\x80\n", []string{"s/[^q]/[&]/Ig"}},
		{"\xf9\x80\x80\n", []string{"s/[^q]/[&]/I"}},
		{"\xfc\x84\x80\x80\n", []string{"s/[^q]/[&]/Ig"}},
		{"\xfd\xbf\xbf\xbf\n", []string{"s/\\W/[&]/Ig"}},
		{"\xfc\x84\x80\x80\n", []string{"s/[^q]\\{2\\}/[&]/Ig"}},
		{"\xf8\x87\x80\n", []string{"s/[^q]/[&]/Ig"}},
		{"\xfc\x83\x80\x80\n", []string{"s/[^q]/[&]/Ig"}},
		{"\xf8\x88\x80\x80\n", []string{"s/[^q]/[&]/Ig"}},
		{"\xf8\x88\x80\xf8\x88\x80\n", []string{"s/[^q]/[&]/Ig"}},
		{"a\xf8\x88\x80\n", []string{"s/[^q]*/[&]/Ig"}},
		{"a\xf8\x88\x80\n", []string{"s/\\(a\\)\\?\\([^q]\\)$/<\\2>/I"}},
		{"qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq\xf8\x88\x80\n", []string{"s/q*\\([^q]\\)$/<\\1>/I"}},
		{"a\xf8\x88\x80\n", []string{"s/./[&]/Ig"}},
		{"\xf8\x88\x80\n", []string{"s/./[&]/Ig"}},
		{"é\xf8\x88\x80\n", []string{"s/.$/[&]/I"}},
		{"é\xf8\x88\x80\n", []string{"/.$/Id"}},
		{"\xf8\x88\x80\n", []string{"/[^q]$/Id"}},
		// A cut character that 1 byte completes gives its second byte the
		// code point of the whole character, when the search starts at or
		// before its first byte.
		{"\xf0\x90\x80\n", []string{"s/\\B/[&]/Ig"}},
		{"\xf0\x90\x80\n", []string{"s/\\>/[&]/Ig"}},
		{"\xf0\x90\x80\n", []string{"s/\\B/[&]/2I"}},
		{"a\xf0\x90\x80\n", []string{"s/\\b/[&]/Ig"}},
		{"\xe0\xa0\n", []string{"s/\\B/[&]/Ig"}},
		{"b \xe0\xa0\n", []string{"s/\\>/[&]/Ig"}},
		{"\xf0\x90\x80\n", []string{"s/\\(.\\)\\b/<\\1>/Ig"}},
		{"\xf0\x90\x80\n", []string{"-n", "/\\B/Ip"}},
	} {
		for _, locale := range []string{"C.UTF-8", "C"} {
			cases = append(cases, invocation{name: "locale " + locale + " " + strings.Join(c.args, " ") + " " + strconv.Quote(c.in), args: c.args, stdin: c.in, env: []string{"LC_ALL=" + locale}})
		}
	}
	for _, env := range [][]string{
		{"LC_ALL=hi_IN"}, {"LC_ALL=en_US"}, {"LC_ALL=C.utf8"}, {"LC_ALL=", "LC_CTYPE=C.UTF-8"}, {"LC_ALL=", "LANG=C.UTF-8"}, {"LC_ALL=", "LC_CTYPE=C", "LANG=C.UTF-8"}, {"LC_ALL=C", "LC_CTYPE=C.UTF-8"},
		// A locale that is not on the system gives the C locale, and so
		// does a category of the locale that does not load.
		{"LC_ALL=xx_YY.UTF-8"}, {"LC_ALL=", "LANG=C.UTF-8", "LC_TIME=xx_YY.UTF-8"}, {"LC_ALL=", "LANG=C.UTF-8", "LC_MESSAGES=xx_YY"},
		{"LC_ALL=", "LANG=C.UTF-8", "LC_TIME=POSIX", "LC_NUMERIC=C"}, {"LC_ALL=", "LC_CTYPE=xx_YY.UTF-8", "LANG=C.UTF-8"},
		// glibc drops the territory and the modifier to find a locale, and
		// compares the codeset by its aliases.
		{"LC_ALL=C_XX.UTF-8"}, {"LC_ALL=C.UTF-8@euro"}, {"LC_ALL=C.UTF8"}, {"LC_ALL=C.u-t-f-8"}, {"LC_ALL=c.utf8"},
		{"LC_ALL=", "LANG=C.UTF-8", "LC_TIME=french"}, {"LC_ALL=", "LANG=C.UTF-8", "LC_NUMERIC=GERMAN"},
		{"LC_ALL=../C.utf8"}, {"LC_ALL=C.UTF-8", "LOCPATH=/nonexistent"},
	} {
		cases = append(cases, invocation{name: "locale from " + strings.Join(env, " "), args: []string{"s/./X/g;y/é/e/"}, stdin: "aé\xff\n", env: env})
	}
	cases = append(cases, invocation{
		name: "codeset from LC_CTYPE in LOCPATH", args: []string{"s/./X/g"}, stdin: "é\n",
		env: []string{"LC_ALL=", "LANG=C", "LC_CTYPE=fern", "LOCPATH=."},
		seedTree: func(t *testing.T, dir string) {
			if err := os.Symlink("/usr/lib/locale/C.utf8", filepath.Join(dir, "fern")); err != nil {
				t.Fatal(err)
			}
		},
	})
	for _, group := range []struct {
		locale   string
		codesets []string
	}{
		{"de_DE", []string{"lAtIn1", "L1", "ISO_8859-1:1987", "L!1", "latin-1", "ISO.8859.1", "88591"}},
		{"be_BY", []string{"Windows-1251", "MS-CYRL", "CP-1251"}},
		{"ru_UA", []string{"KOI8U", "K.O.I.8.U"}},
		{"th_TH", []string{"ISO-IR-166", "TIS620.2533-0"}},
		{"zh_CN", []string{"CN-GB", "csGB2312"}},
		{"zh_HK", []string{"Big5HKSCS", "BIG5_HKSCS"}},
		{"zh_TW", []string{"CP950", "BIG-FIVE"}},
		{"ka_GE", []string{"GEORGIAN_PS"}},
		{"kk_KZ", []string{"PT-154"}},
		{"bs_BA", []string{"latin2", "CP912", "latin-2"}},
		{"mk_MK", []string{"Cyrillic", "IBM915"}},
		{"ar_AE", []string{"Arabic", "ASMO-708"}},
		{"el_CY", []string{"Greek8", "ELOT_928"}},
		{"ku_TR", []string{"L5", "ECMA-128"}},
		{"lt_LT", []string{"Baltic", "latin7", "ISO.8859.13"}},
	} {
		for _, codeset := range group.codesets {
			cases = append(cases, invocation{
				name: group.locale + " numeric category " + codeset, args: []string{"s/./X/g"}, stdin: "é中\n",
				env: []string{"LC_ALL=", "LANG=C.UTF-8", "LC_NUMERIC=fern." + codeset, "LOCPATH=."},
				seedTree: func(t *testing.T, dir string) {
					if err := os.Symlink(filepath.Join("/usr/lib/locale", group.locale), filepath.Join(dir, "fern")); err != nil {
						t.Fatal(err)
					}
				},
			})
		}
	}
	for _, tc := range []struct{ locale, name, data string }{
		{"fern.UTF-8", "fern", "C.utf8"},
		{"fern_XX.utf8@euro", "fern", "C.utf8"},
		{"fern.UTF-8", "fern.UTF-8", "de_DE"},
	} {
		cases = append(cases, invocation{
			name: "UTF-8 category files " + tc.locale + " in " + tc.data,
			args: []string{"s/./X/g"}, stdin: "é\n",
			env: []string{"LC_ALL=" + tc.locale, "LOCPATH=."},
			seedTree: func(t *testing.T, dir string) {
				if err := os.Symlink(filepath.Join("/usr/lib/locale", tc.data), filepath.Join(dir, tc.name)); err != nil {
					t.Fatal(err)
				}
			},
		})
	}
	return cases
}

// sedDebugCases: --debug prints the program and a trace of each cycle. Each
// script runs on lines that end in a newline, and on bytes that the trace
// escapes, with no newline after the last line.
func sedDebugCases() []invocation {
	var cases []invocation
	inputs := []string{"ab\ncd\nef\n", "a\x01\x08\x7f\x80\xff\tb\\c\nx"}
	for _, script := range []string{
		"1{h;s/a/X/gw /dev/null\n};$!d;/b/I,+2!p;y/ab/cd/;l 5;=;a foo\ni\\\nbar\nc baz\n:x\nb y;t x;T;r f3\nR f4\nw /dev/null\nW /dev/null\nq5;Q;s/x/\\U&\\E\\l&/2pie;N;n;D;P;G;H;x;z;F;e echo hi\n#c\n0~3p;2,~4p;\\,x,Mp;/x/,/y/p;$p;v\n:y",
		`s/\(a\)\|\(b\)/[\1\2]/g`, `s/x/y/`, `n;N;D`, `G;H;x;g`, `2q`, `2Q7`, `$!N;P;D`, `s/\(.\)\(x\)*/\1/`, `=;l;F`,
		`z;s/^$/e/`, `1!G;h;$!d`, "2c\\\nX", "1,2c\\\nX", `y/a\n/\tb/`, `y/cba/xyz/`, `s/a/\n\t\\/`, `1{b x};:x`, `1{2{p};x}`,
		`s/a/&&/2`, `e echo hi`, `e`, `s/a/echo z/e`, `n`, `D`, "a X\nn", `\%a%Ip;s/a/b/Mg3w /dev/stdout`, `//p`, `/a/s//x/`,
		`s/\o377\t/x/`, `0,/c/p;2,~2p;1~2p;$p`, `b;:a;t;T a`, `l 1;l 0`, `s/a/\u&x\Ub\lc\Ed\L\uE/`, `s/\(.*\)/\L\1\E-\U\1/;s/$/\\/`,
		"2i\\\nX\\\nY", "$a\\\nEND", `s/\(x\)*\(b\)/\2\1/`, `s/a/x/gp`, `w /dev/stdout`, `e printf 'a\\0b'`, `$!{N};P;D`, `2{x;p;x}`,
		`s/b*/x/g`, `s/a\nb\.\x41\x5c\*\t\d065\o101\cA[\n]\w/x/`, `s/a/\x26\x5c\&\\/`, `s,a\,b,x\,y,`, `/a/,$!{/b/d}`,
		`s/\(a\|b\)\+/<\1>/g`, `:a;N;$!ba;s/\n/ /g`, `!p;1!{p}`, "#n\np",
	} {
		for k, in := range inputs {
			cases = append(cases, invocation{name: "debug " + script + " #" + strconv.Itoa(k), args: []string{"--debug", script}, stdin: in, seedTree: sedTree})
		}
	}
	for _, args := range [][]string{
		{"-n", "--debug", `N;N;s/\n/+/;P;D`}, {"-z", "--debug", "s/b/x/;l"}, {"-E", "--debug", `s/(a|b)+/<\1>/g`},
		{"--debug", `s/a\/b/x\/y/`}, {"--debug", "s|a/b|x/y|g"}, {"--debug", `s|\/|x|`}, {"--debug", "s/[/]/x/"}, {"--debug", "-n", `\,/,,\|/|Ip`}, {"--debug", "y|a/|b/|"},
		{"--posix", "--debug", `s/a/\U&/`}, {"-s", "--debug", "-n", "$=;F", "f3", "f4"}, {"--debug", "-n", "$p;F", "f3", "-", "na"},
		{"--debug", "-i", "s/1/X/;$F;w o", "f3", "f4"}, {"--debug", "p", "nosuch", "f3"}, {"--debug", "-i", "p"}, {"--debug", "-u", "-l", "3", "l"},
	} {
		cases = append(cases, invocation{name: "debug " + strings.Join(args, " "), args: args, stdin: "ab\ncd\n", seedTree: sedTree})
	}
	cases = append(cases, invocation{name: "debug with POSIXLY_CORRECT", args: []string{"--debug", "N;N;n"}, stdin: "a\nb\nc\nd\n", env: []string{"POSIXLY_CORRECT=1"}})
	for _, script := range []string{`s/.*/\U&/`, `s/.*/\L&/`, `s/.*/\u&/`, `s/\(.\)\(.*\)/\l\1\U\2/`} {
		cases = append(cases, invocation{name: "case conversion of bytes above 127 " + script, args: []string{script}, stdin: "a\x80\xc3\xa9z\xff\n"})
	}
	// The newline at the end of the output depends on the spare line of GNU
	// sed: a substitution that cuts the pattern space in place does not use it.
	for _, script := range []string{
		"e", "s/^//e", "s/^//ep", "s/.*/&/e", "s/^/ /e", "s/ b$//e", "s/x*//ge", "s/o//2e", "s/.*/&/;e", "s/^//;e", "s/q//;s/^//e",
		"s/.*/&/;s/^//e", "s/e/e/3;$e", "1s/.*/&/;e", "2s/.*/&/;e", "$!{s/^//e;d};e", "$!N;s/\n.*//e", `s/b/\U&/;s/^//e`,
	} {
		cases = append(cases, invocation{name: "e on a last line with no newline " + script, args: []string{script}, stdin: "echo a\necho b"})
	}
	return cases
}

// sedCaptureCases: the groups of a match where more than one division of the
// match is possible.
func sedCaptureCases() []invocation {
	var cases []invocation
	for _, script := range []string{
		`s/\(a\|ab\)\(c\|bcd\)\(d*\)/[\1|\2|\3]/`, `s/\(a*\)\(ab\)*b/[\1|\2]/`, `s/\(a*\)\(a*\)/[\1|\2]/`,
		`s/\(x*\)\(\w*\)/[\1|\2]/g`, `s/\(.*\)\(b\)/[\1|\2]/`, `s/\(a\)\|\(b\)/[\1|\2]/g`,
		`s/\(a*\)*/[\1]/g`, `s/\(ab\|a\)\(bc\|c\)*/[\1|\2]/`,
	} {
		cases = append(cases, invocation{name: "groups " + script, args: []string{script}, stdin: "abcdab\nabcabc\naaa\n"})
	}
	// In a UTF-8 locale a shorthand, a period or a bracket reads one character
	// through more than one byte node. A repeated group with a repetition or
	// an alternation in it takes the thread matcher, and its lines of
	// different lengths reuse its arrays.
	in := "fox éte fox\nla fox ébène, fox x\xffy fox\nfoxé\nsans renard\n\xc3fox ü\n"
	for _, script := range []string{
		`s/\(fox\) \(\w*\)/\2 \1/g`, `s/\(\w*\) \(.*\)/[\2|\1]/`, `s/\([^ ]*\)\(fox\)/[\1|\2]/g`,
		`s/\(o\w\)\+/<\1>/g`, `s/\(\w\+ \)\{2\}/[\1]/g`, `s/\(\W*\)\(\w\)\(\w*\)/\1\3\2/g`,
	} {
		for _, locale := range []string{"C.UTF-8", "C"} {
			cases = append(cases, invocation{name: "groups " + locale + " " + script, args: []string{script}, stdin: in, env: []string{"LC_ALL=" + locale}})
		}
	}
	// A repeated group with a plain body takes the backtracking walk when the
	// match has at most 256 bytes, and the thread matcher above that.
	runs := strings.Repeat("a", 255) + "b\n" + strings.Repeat("a", 254) + "\n" + strings.Repeat("ab", 127) + "c\n" + strings.Repeat("ab", 200) + "\n" + strings.Repeat("é", 90) + "ab\n"
	for _, script := range []string{
		`s/\(a\)*\(aa\)*b$/[\1|\2]/`, `s/\(a\)*\(a\)*$/[\1|\2]/`, `s/\(ab\)\+\(a\)\?c\?/[\1|\2]/g`,
		`s/\(a\)\{3,\}\(aaa\)*$/[\1|\2]/`, `s/\(.\w\)\+/[\1]/g`, `s/\(\w\)\{2\}\(.\)*/[\1|\2]/`,
	} {
		for _, locale := range []string{"C.UTF-8", "C"} {
			cases = append(cases, invocation{name: "repeated groups " + locale + " " + script, args: []string{script}, stdin: runs, env: []string{"LC_ALL=" + locale}})
		}
	}
	return cases
}

// sedTree holds the input files, the script files, the directories and
// two links of the cases that read files or edit them in place.
func sedTree(t *testing.T, dir string) {
	t.Helper()
	files := map[string]string{
		"f3": "1\n2\n3\n", "f4": "1\n2\n3\n4\n", "na": "a", "nonl": "x", "empty": "",
		"s1.sed": "p\n{p\n", "s2.sed": "p\ns/a/b\np\n", "s3.sed": "s//x/\n", "s4.sed": "#n\np\n",
		"s5.sed": "a\\\nfoo\\\n", "s6.sed": "p\nk\n", "s7.sed": "p;k", "sub/f": "x\ny\n",
		"big": strings.Repeat("0123456789abcde\n", 1500),
	}
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, dir, name, content)
	}
	for _, sub := range []string{"d", "old_sub", "bak/sub"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{"link": "f3", "dlink": "sub/f"} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
}

// sedFullTree adds the link "full" to /dev/full, a w file that cannot be
// written.
func sedFullTree(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("/dev/full is a Linux device")
	}
	sedTree(t, dir)
	if err := os.Symlink("/dev/full", filepath.Join(dir, "full")); err != nil {
		t.Fatal(err)
	}
}

// sedBigTree holds files larger than the read buffer of the port: many
// lines, a line of 200000 bytes, and lines that end at the buffer edge.
func sedBigTree(t *testing.T, dir string) {
	t.Helper()
	var big strings.Builder
	for i := 1; i <= 60000; i++ {
		big.WriteString("line ")
		big.WriteString(strconv.Itoa(i))
		big.WriteString(" foo bar\n")
	}
	writeFile(t, dir, "big", big.String())
	writeFile(t, dir, "long", strings.Repeat("x", 200000)+"\nshort\n"+strings.Repeat("y", 70000))
	writeFile(t, dir, "exact", strings.Repeat("a", 65535)+"\n"+strings.Repeat("b", 65535)+"\n")
}

// GNU sed writes its whole usage after a bad option. The usage is the text
// of each program, as --help is, so the comparison stops at it.
// darwinSedGetopt is why the Darwin reference is wrong for an option error.
const darwinSedGetopt = "the Darwin build of GNU sed words its getopt errors in an older form, with a backtick and no quotes round an option letter"

func sedUsageMask(s string) string {
	if i := strings.Index(s, "Usage:"); i >= 0 {
		return s[:i] + "<usage>"
	}
	return s
}

func TestSedParity(t *testing.T) {
	requireParity(t, "sed", sedCases(t))
}

// The results of the port where a fault of the regex of glibc gives GNU sed
// a different one. sed/README.md lists them.
func TestSedPosixWhereGlibcDiffers(t *testing.T) {
	ours := fernBin(t, "sed")
	for _, c := range []struct {
		args        []string
		stdin, want string
	}{
		{[]string{`s/\(\<\>-\|b*\)\{1,2\}/<\1>/g`}, "a-\n", "<>a<>-<>\n"},
		{[]string{`s/\(^.\)\+/[\0|\1]/`}, "ba\n", "[b|b]a\n"},
		{[]string{"-E", `s/(^.)+/[\0|\1]/`}, "ba\n", "[b|b]a\n"},
		{[]string{"-E", `s/(^.){1,}/[\0|\1]/`}, "ba\n", "[b|b]a\n"},
		{[]string{"-E", `s/(^b)+/[\0|\1]/`}, "bba\n", "[b|b]ba\n"},
		{[]string{"-E", `s/(\<\w)+/[\0|\1]/`}, "ab\n", "[a|a]b\n"},
		{[]string{"-E", `s/(\b\w)+/[\0|\1]/`}, "abc\n", "[a|a]bc\n"},
	} {
		got := invocation{args: c.args, stdin: c.stdin}.run(t, ours, "sed")
		if string(got.stdout) != c.want || got.exit != 0 || len(got.stderr) != 0 {
			t.Errorf("sed %s on %q: %s, stdout %q, stderr %q, want %q", quoteArgs(c.args), c.stdin, got.how(), got.stdout, got.stderr, c.want)
		}
	}
}

func TestSedHelpVersion(t *testing.T) {
	requireHelp(t, "sed", []string{"--help"}, 0)
	requireHelp(t, "sed", []string{"--he"}, 0)
	requireVersion(t, "sed", []string{"--version"}, 0)
	requireVersion(t, "sed", []string{"--vers"}, 0)
}

// sedScriptCases: The script language: addresses, commands, flags and the errors of the script.
func sedScriptCases() []invocation {
	return []invocation{
		{name: "sed p", args: []string{"p"}, stdin: "1\n2\n3\n"},
		{name: "sed -n p", args: []string{"-n", "p"}, stdin: "1\n2\n3\n"},
		{name: "sed d", args: []string{"d"}, stdin: "1\n2\n3\n"},
		{name: "sed last missing branch", args: []string{"b first;t second;T third"}},
		{name: "sed last duplicate label", args: []string{"-n", "-e", "b target;:target;p", "-e", ":target;="}, stdin: "input\n"},
		{name: "sed 2d", args: []string{"2d"}, stdin: "1\n2\n3\n"},
		{name: "sed $d", args: []string{"$d"}, stdin: "1\n2\n3\n"},
		{name: "sed -n $p", args: []string{"-n", "$p"}, stdin: "1\n2\n3\n"},
		{name: "sed -n $=", args: []string{"-n", "$="}, stdin: "1\n2\n3\n"},
		{name: "sed =", args: []string{"="}, stdin: "1\n2\n3\n"},
		{name: "sed -n /2/p", args: []string{"-n", "/2/p"}, stdin: "1\n2\n3\n"},
		{name: "sed /2/!d", args: []string{"/2/!d"}, stdin: "1\n2\n3\n"},
		{name: "sed p #2", args: []string{"p"}, stdin: "a"},
		{name: "sed -n p #2", args: []string{"-n", "p"}, stdin: "a"},
		{name: "sed $!d", args: []string{"$!d"}, stdin: "a\nb"},
		{name: "sed ", args: []string{""}, stdin: "1\n2\n3\n"},
		{name: "sed  #2", args: []string{""}},
		{name: "sed p #3", args: []string{"p"}},
		{name: "sed -n 1{N;N};2,5p", args: []string{"-n", "1{N;N};2,5p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 2,4{N;N;N;p}", args: []string{"-n", "2,4{N;N;N;p}"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 5,2p", args: []string{"-n", "5,2p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n /2/,1p", args: []string{"-n", "/2/,1p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 0,/1/p", args: []string{"-n", "0,/1/p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 1,/1/p", args: []string{"-n", "1,/1/p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 3,+2p", args: []string{"-n", "3,+2p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 3,+0p", args: []string{"-n", "3,+0p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 3,~4p", args: []string{"-n", "3,~4p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 4,~4p", args: []string{"-n", "4,~4p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 5,~0p", args: []string{"-n", "5,~0p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 0~3p", args: []string{"-n", "0~3p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 2~3p", args: []string{"-n", "2~3p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 2~0p", args: []string{"-n", "2~0p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n /3/,+1p", args: []string{"-n", "/3/,+1p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n /[37]/,~4p", args: []string{"-n", "/[37]/,~4p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n $p #2", args: []string{"-n", "$p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 1,+p", args: []string{"-n", "1,+p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 1,~p", args: []string{"-n", "1,~p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n /5/,$p", args: []string{"-n", "/5/,$p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 2,4!p", args: []string{"-n", "2,4!p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n $,3p", args: []string{"-n", "$,3p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 7,$p", args: []string{"-n", "7,$p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 2,1{N;p}", args: []string{"-n", "2,1{N;p}"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 1,3{N;p}", args: []string{"-n", "1,3{N;p}"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 2,/./p", args: []string{"-n", "2,/./p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 0,/./p", args: []string{"-n", "0,/./p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 0,/x/{/2/q;p}", args: []string{"-n", "0,/x/{/2/q;p}"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n /2/,/[0-9]/{N;N;p}", args: []string{"-n", "/2/,/[0-9]/{N;N;p}"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n /2/,4{N;N;N;p}", args: []string{"-n", "/2/,4{N;N;N;p}"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 1{N;N;N};/2/,3p", args: []string{"-n", "1{N;N;N};/2/,3p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 1{N;N;N;N;N};2,4p", args: []string{"-n", "1{N;N;N;N;N};2,4p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 1{N;N;N;N;N};2,/8/p", args: []string{"-n", "1{N;N;N;N;N};2,/8/p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 1{N;N;N;N;N};2,+1p", args: []string{"-n", "1{N;N;N;N;N};2,+1p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 1{N;N;N;N;N};2,~4p", args: []string{"-n", "1{N;N;N;N;N};2,~4p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 2!{N;N};2,3p", args: []string{"-n", "2!{N;N};2,3p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 2,/4/p", args: []string{"-n", "2,/4/p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 2,+1p", args: []string{"-n", "2,+1p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 2,~4p", args: []string{"-n", "2,~4p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n /1/,+1p", args: []string{"-n", "/1/,+1p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 2,$p;5q", args: []string{"-n", "2,$p;5q"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 0,/2/p", args: []string{"-n", "0,/2/p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 1~3,+1p", args: []string{"-n", "1~3,+1p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 2,1p", args: []string{"-n", "2,1p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n $!N;2,3p", args: []string{"-n", "$!N;2,3p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 0~4p", args: []string{"-n", "0~4p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 1 ! p", args: []string{"-n", "1 ! p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n /1/I,/x/Mp", args: []string{"-n", "/1/I,/x/Mp"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n \\%5%p", args: []string{"-n", "\\%5%p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n \\,5,p", args: []string{"-n", "\\,5,p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n /[0-9]\\{2\\}/p", args: []string{"-n", "/[0-9]\\{2\\}/p"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n $!{$!p}", args: []string{"-n", "$!{$!p}"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n 2{p;p}", args: []string{"-n", "2{p;p}"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed -n /2/,/4/{/3/d;p}", args: []string{"-n", "/2/,/4/{/3/d;p}"}, stdin: "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"},
		{name: "sed s/a/b", args: []string{"s/a/b"}, stdin: "1\n2\n3\n"},
		{name: "sed s/a/b/x", args: []string{"s/a/b/x"}, stdin: "1\n2\n3\n"},
		{name: "sed y/ab/c/", args: []string{"y/ab/c/"}, stdin: "1\n2\n3\n"},
		{name: "sed k", args: []string{"k"}, stdin: "1\n2\n3\n"},
		{name: "sed {p", args: []string{"{p"}, stdin: "1\n2\n3\n"},
		{name: "sed p}", args: []string{"p}"}, stdin: "1\n2\n3\n"},
		{name: "sed }", args: []string{"}"}, stdin: "1\n2\n3\n"},
		{name: "sed 1,2,3p", args: []string{"1,2,3p"}, stdin: "1\n2\n3\n"},
		{name: "sed !!p", args: []string{"!!p"}, stdin: "1\n2\n3\n"},
		{name: "sed 0p", args: []string{"0p"}, stdin: "1\n2\n3\n"},
		{name: "sed 0,5p", args: []string{"0,5p"}, stdin: "1\n2\n3\n"},
		{name: "sed +1p", args: []string{"+1p"}, stdin: "1\n2\n3\n"},
		{name: "sed 1,p", args: []string{"1,p"}, stdin: "1\n2\n3\n"},
		{name: "sed b foo", args: []string{"b foo"}, stdin: "1\n2\n3\n"},
		{name: "sed :", args: []string{":"}, stdin: "1\n2\n3\n"},
		{name: "sed 1:a", args: []string{"1:a"}, stdin: "1\n2\n3\n"},
		{name: "sed 1}", args: []string{"1}"}, stdin: "1\n2\n3\n"},
		{name: "sed 1#x", args: []string{"1#x"}, stdin: "1\n2\n3\n"},
		{name: "sed a", args: []string{"a"}, stdin: "1\n2\n3\n"},
		{name: "sed r", args: []string{"r"}, stdin: "1\n2\n3\n"},
		{name: "sed w", args: []string{"w"}, stdin: "1\n2\n3\n"},
		{name: "sed s/a/b/gg", args: []string{"s/a/b/gg"}, stdin: "1\n2\n3\n"},
		{name: "sed s/a/b/pp", args: []string{"s/a/b/pp"}, stdin: "1\n2\n3\n"},
		{name: "sed s/a/b/2g3", args: []string{"s/a/b/2g3"}, stdin: "1\n2\n3\n"},
		{name: "sed s/a/b/0", args: []string{"s/a/b/0"}, stdin: "1\n2\n3\n"},
		{name: "sed s/a/\\2/", args: []string{"s/a/\\2/"}, stdin: "1\n2\n3\n"},
		{name: "sed y/a/", args: []string{"y/a/"}, stdin: "1\n2\n3\n"},
		{name: "sed y/a/b", args: []string{"y/a/b"}, stdin: "1\n2\n3\n"},
		{name: "sed pq", args: []string{"pq"}, stdin: "1\n2\n3\n"},
		{name: "sed p p", args: []string{"p p"}, stdin: "1\n2\n3\n"},
		{name: "sed q 5 x", args: []string{"q 5 x"}, stdin: "1\n2\n3\n"},
		{name: "sed l 5x", args: []string{"l 5x"}, stdin: "1\n2\n3\n"},
		{name: "sed s/\\(/x/", args: []string{"s/\\(/x/"}, stdin: "1\n2\n3\n"},
		{name: "sed s/a\\{1/x/", args: []string{"s/a\\{1/x/"}, stdin: "1\n2\n3\n"},
		{name: "sed s/[a/x/", args: []string{"s/[a/x/"}, stdin: "1\n2\n3\n"},
		{name: "sed v leading zero major", args: []string{"v 05"}, stdin: "data\n"},
		{name: "sed v leading zero minor", args: []string{"v 4.010"}, stdin: "data\n"},
		{name: "sed v large minor", args: []string{"v 4.18446744073709551616"}, stdin: "data\n"},
		{name: "sed v 9.0", args: []string{"v 9.0"}, stdin: "1\n2\n3\n"},
		{name: "sed /a", args: []string{"/a"}, stdin: "1\n2\n3\n"},
		{name: "sed \\%a", args: []string{"\\%a"}, stdin: "1\n2\n3\n"},
		{name: "sed 1,2!!p", args: []string{"1,2!!p"}, stdin: "1\n2\n3\n"},
		{name: "sed F x", args: []string{"F x"}, stdin: "1\n2\n3\n"},
		{name: "sed h x", args: []string{"h x"}, stdin: "1\n2\n3\n"},
		{name: "sed s/a/b/w", args: []string{"s/a/b/w"}, stdin: "1\n2\n3\n"},
		{name: "sed z 1", args: []string{"z 1"}, stdin: "1\n2\n3\n"},
		{name: "sed u", args: []string{"u"}, stdin: "1\n2\n3\n"},
		{name: "sed s//x/", args: []string{"s//x/"}, stdin: "1\n2\n3\n"},
		{name: "sed s//x/I", args: []string{"s//x/I"}, stdin: "1\n2\n3\n"},
		{name: "sed x;{p}}", args: []string{"x;{p}}"}, stdin: "1\n2\n3\n"},
		{name: "sed {1}", args: []string{"{1}"}, stdin: "1\n2\n3\n"},
		{name: "sed {p} x", args: []string{"{p} x"}, stdin: "1\n2\n3\n"},
		{name: "sed {p}x", args: []string{"{p}x"}, stdin: "1\n2\n3\n"},
		{name: "sed s/a/b/ x", args: []string{"s/a/b/ x"}, stdin: "1\n2\n3\n"},
		{name: "sed s/a/b/g x", args: []string{"s/a/b/g x"}, stdin: "1\n2\n3\n"},
		{name: "sed y/l/x/ g", args: []string{"y/l/x/ g"}, stdin: "1\n2\n3\n"},
		{name: "sed 1", args: []string{"1"}, stdin: "1\n2\n3\n"},
		{name: "sed 1 ", args: []string{"1 "}, stdin: "1\n2\n3\n"},
		{name: "sed !", args: []string{"!"}, stdin: "1\n2\n3\n"},
		{name: "sed 1!", args: []string{"1!"}, stdin: "1\n2\n3\n"},
		{name: "sed /a/", args: []string{"/a/"}, stdin: "1\n2\n3\n"},
		{name: "sed 1,2", args: []string{"1,2"}, stdin: "1\n2\n3\n"},
		{name: "sed s", args: []string{"s"}, stdin: "1\n2\n3\n"},
		{name: "sed y", args: []string{"y"}, stdin: "1\n2\n3\n"},
		{name: "sed s/a", args: []string{"s/a"}, stdin: "1\n2\n3\n"},
		{name: "sed s\na\nb\n", args: []string{"s\na\nb\n"}, stdin: "1\n2\n3\n"},
		{name: "sed k\np", args: []string{"k\np"}, stdin: "1\n2\n3\n"},
		{name: "sed :x};p", args: []string{":x};p"}, stdin: "1\n2\n3\n"},
		{name: "sed s/b/\\c\\d/", args: []string{"s/b/\\c\\d/"}, stdin: "1\n2\n3\n"},
		{name: "sed vfoo", args: []string{"vfoo"}, stdin: "1\n2\n3\n"},
		{name: "sed v4.9.0", args: []string{"v4.9.0"}, stdin: "1\n2\n3\n"},
		{name: "sed v4.10", args: []string{"v4.10"}, stdin: "1\n2\n3\n"},
		{name: "sed y/abc/xy/", args: []string{"y/abc/xy/"}, stdin: "1\n2\n3\n"},
		{name: "sed /x/i", args: []string{"/x/i"}, stdin: "1\n2\n3\n"},
		{name: "sed s/x*\\{2\\}/Y/", args: []string{"s/x*\\{2\\}/Y/"}, stdin: "1\n2\n3\n"},
		{name: "sed s/a**/X/", args: []string{"s/a**/X/"}, stdin: "1\n2\n3\n"},
		{name: "sed s/\\{1\\}/x/", args: []string{"s/\\{1\\}/x/"}, stdin: "1\n2\n3\n"},
		{name: "sed s/[[:foo:]]/x/", args: []string{"s/[[:foo:]]/x/"}, stdin: "1\n2\n3\n"},
		{name: "sed s/[b-a]/x/", args: []string{"s/[b-a]/x/"}, stdin: "1\n2\n3\n"},
		{name: "sed s/\\(a\\)\\2/x/", args: []string{"s/\\(a\\)\\2/x/"}, stdin: "1\n2\n3\n"},
		{name: "sed -e {p -e p", args: []string{"-e", "{p", "-e", "p"}, stdin: "1\n2\n3\n"},
		{name: "sed -e p -e {p", args: []string{"-e", "p", "-e", "{p"}, stdin: "1\n2\n3\n"},
		{name: "sed -e p -e s/x", args: []string{"-e", "p", "-e", "s/x"}, stdin: "1\n2\n3\n"},
		{name: "sed -e p -e b foo", args: []string{"-e", "p", "-e", "b foo"}, stdin: "1\n2\n3\n"},
		{name: "sed -n -e p -e s//x/", args: []string{"-n", "-e", "p", "-e", "s//x/"}, stdin: "1\n2\n3\n"},
		{name: "sed -e p -e k", args: []string{"-e", "p", "-e", "k"}, stdin: "1\n2\n3\n"},
		{name: "sed -e s/a/b\np", args: []string{"-e", "s/a/b\np"}, stdin: "1\n2\n3\n"},
		{name: "sed -e p\ns/a/b", args: []string{"-e", "p\ns/a/b"}, stdin: "1\n2\n3\n"},
		{name: "sed -e y/a/\n/", args: []string{"-e", "y/a/\n/"}, stdin: "1\n2\n3\n"},
		{name: "sed s/a/b/;k", args: []string{"s/a/b/;k"}, stdin: "1\n2\n3\n"},
		{name: "sed s/\\(l*\\)o/[\\1|\\0|&]/g", args: []string{"s/\\(l*\\)o/[\\1|\\0|&]/g"}, stdin: "hello world\n"},
		{name: "sed s/o/X/2g", args: []string{"s/o/X/2g"}, stdin: "hello world\n"},
		{name: "sed s/o/X/2", args: []string{"s/o/X/2"}, stdin: "hello world\n"},
		{name: "sed s/x*/-/g", args: []string{"s/x*/-/g"}, stdin: "hello world\n"},
		{name: "sed s/w*/-/g", args: []string{"s/w*/-/g"}, stdin: "hello world\n"},
		{name: "sed s/\\w\\+/\\u&/g", args: []string{"s/\\w\\+/\\u&/g"}, stdin: "hello world\n"},
		{name: "sed s/.*/\\U&/", args: []string{"s/.*/\\U&/"}, stdin: "hello world\n"},
		{name: "sed s/\\(\\w*\\) \\(\\w*\\)/\\U\\1\\E \\u\\2 \\l\\U\\1x \\L\\uHELLO/", args: []string{"s/\\(\\w*\\) \\(\\w*\\)/\\U\\1\\E \\u\\2 \\l\\U\\1x \\L\\uHELLO/"}, stdin: "hello world\n"},
		{name: "sed s/o/\\n/g", args: []string{"s/o/\\n/g"}, stdin: "hello world\n"},
		{name: "sed s/o/\\t|\\x41|\\d065|\\o101|\\cb|\\a/", args: []string{"s/o/\\t|\\x41|\\d065|\\o101|\\cb|\\a/"}, stdin: "hello world\n"},
		{name: "sed s/o/a\\\nb/", args: []string{"s/o/a\\\nb/"}, stdin: "hello world\n"},
		{name: "sed s&l&\\&x&g", args: []string{"s&l&\\&x&g"}, stdin: "hello world\n"},
		{name: "sed s/l/\\&/", args: []string{"s/l/\\&/"}, stdin: "hello world\n"},
		{name: "sed s|l\\|e|X|g", args: []string{"s|l\\|e|X|g"}, stdin: "hello world\n"},
		{name: "sed s.o\\.w.X.", args: []string{"s.o\\.w.X."}, stdin: "hello world\n"},
		{name: "sed s/l/X/w /dev/stdout", args: []string{"s/l/X/w /dev/stdout"}, stdin: "hello world\n"},
		{name: "sed s/hello/echo hi/e", args: []string{"s/hello/echo hi/e"}, stdin: "hello world\n"},
		{name: "sed s/hello/echo hi/pe", args: []string{"s/hello/echo hi/pe"}, stdin: "hello world\n"},
		{name: "sed s/hello/echo hi/ep", args: []string{"s/hello/echo hi/ep"}, stdin: "hello world\n"},
		{name: "sed s/L/x/I", args: []string{"s/L/x/I"}, stdin: "hello world\n"},
		{name: "sed s/L/x/i", args: []string{"s/L/x/i"}, stdin: "hello world\n"},
		{name: "sed s/l/x/ g", args: []string{"s/l/x/ g"}, stdin: "hello world\n"},
		{name: "sed s/l/x/g ;p", args: []string{"s/l/x/g ;p"}, stdin: "hello world\n"},
		{name: "sed s/l/x/;s//y/", args: []string{"s/l/x/;s//y/"}, stdin: "hello world\n"},
		{name: "sed s/\\x5e/X/", args: []string{"s/\\x5e/X/"}, stdin: "hello world\n"},
		{name: "sed s/b/\\c\\\\/", args: []string{"s/b/\\c\\\\/"}, stdin: "hello world\n"},
		{name: "sed s/b/\\c/", args: []string{"s/b/\\c/"}, stdin: "hello world\n"},
		{name: "sed s/o/\\d300/", args: []string{"s/o/\\d300/"}, stdin: "hello world\n"},
		{name: "sed s/o/\\xZZ/", args: []string{"s/o/\\xZZ/"}, stdin: "hello world\n"},
		{name: "sed s/o/\\x4/", args: []string{"s/o/\\x4/"}, stdin: "hello world\n"},
		{name: "sed s/o/\\x414/", args: []string{"s/o/\\x414/"}, stdin: "hello world\n"},
		{name: "sed s/o/\\o7777/", args: []string{"s/o/\\o7777/"}, stdin: "hello world\n"},
		{name: "sed s/o/\\d/", args: []string{"s/o/\\d/"}, stdin: "hello world\n"},
		{name: "sed s/l/x/3", args: []string{"s/l/x/3"}, stdin: "hello world\n"},
		{name: "sed s/l/x/4", args: []string{"s/l/x/4"}, stdin: "hello world\n"},
		{name: "sed s/\\(h\\)\\(e\\)/\\2\\1/", args: []string{"s/\\(h\\)\\(e\\)/\\2\\1/"}, stdin: "hello world\n"},
		{name: "sed s/[aeiou]/\\u&/g", args: []string{"s/[aeiou]/\\u&/g"}, stdin: "hello world\n"},
		{name: "sed s/\\(.\\)\\(.*\\)/\\2\\1/", args: []string{"s/\\(.\\)\\(.*\\)/\\2\\1/"}, stdin: "hello world\n"},
		{name: "sed s/^/> /", args: []string{"s/^/> /"}, stdin: "hello world\n"},
		{name: "sed s/$/ </", args: []string{"s/$/ </"}, stdin: "hello world\n"},
		{name: "sed s/\\b/|/g", args: []string{"s/\\b/|/g"}, stdin: "hello world\n"},
		{name: "sed s/\\B/-/g", args: []string{"s/\\B/-/g"}, stdin: "hello world\n"},
		{name: "sed s/\\</[/g", args: []string{"s/\\</[/g"}, stdin: "hello world\n"},
		{name: "sed s/\\>/]/g", args: []string{"s/\\>/]/g"}, stdin: "hello world\n"},
		{name: "sed s/\\`/S/g", args: []string{"s/\\`/S/g"}, stdin: "hello world\n"},
		{name: "sed s/\\'/E/g", args: []string{"s/\\'/E/g"}, stdin: "hello world\n"},
		{name: "sed s/[[:space:]]/_/g", args: []string{"s/[[:space:]]/_/g"}, stdin: "hello world\n"},
		{name: "sed s/[[:alpha:]]*/(&)/g", args: []string{"s/[[:alpha:]]*/(&)/g"}, stdin: "hello world\n"},
		{name: "sed s/o\\+/0/g", args: []string{"s/o\\+/0/g"}, stdin: "hello world\n"},
		{name: "sed s/l\\?o/Q/g", args: []string{"s/l\\?o/Q/g"}, stdin: "hello world\n"},
		{name: "sed s/hello\\|world/W/g", args: []string{"s/hello\\|world/W/g"}, stdin: "hello world\n"},
		{name: "sed s/\\(o\\)\\1*/2/g", args: []string{"s/\\(o\\)\\1*/2/g"}, stdin: "hello world\n"},
		{name: "sed s/x\\x26/y/", args: []string{"s/x\\x26/y/"}, stdin: "hello world\n"},
		{name: "sed s/o/[\\x26]/", args: []string{"s/o/[\\x26]/"}, stdin: "hello world\n"},
		{name: "sed s/\\x5c/X/", args: []string{"s/\\x5c/X/"}, stdin: "hello world\n"},
		{name: "sed s/.*/\\L\\u&/", args: []string{"s/.*/\\L\\u&/"}, stdin: "hello world\n"},
		{name: "sed s/\\(\\)\\([a-z]\\)/\\u\\1\\2/g", args: []string{"s/\\(\\)\\([a-z]\\)/\\u\\1\\2/g"}, stdin: "hello world\n"},
		{name: "sed s/o/\\U/;s/l/\\E/", args: []string{"s/o/\\U/;s/l/\\E/"}, stdin: "hello world\n"},
		{name: "sed s/\\(hello\\)\\(.*\\)/\\U\\1\\E\\2/", args: []string{"s/\\(hello\\)\\(.*\\)/\\U\\1\\E\\2/"}, stdin: "hello world\n"},
		{name: "sed s/l*//g", args: []string{"s/l*//g"}, stdin: "hello world\n"},
		{name: "sed s/./&&/3g", args: []string{"s/./&&/3g"}, stdin: "hello world\n"},
		{name: "sed s/b*/-/g", args: []string{"s/b*/-/g"}, stdin: "abc\n"},
		{name: "sed s/b*/-/2", args: []string{"s/b*/-/2"}, stdin: "abc\n"},
		{name: "sed s/b*/-/3", args: []string{"s/b*/-/3"}, stdin: "abc\n"},
		{name: "sed s/b*/-/4", args: []string{"s/b*/-/4"}, stdin: "abc\n"},
		{name: "sed s/b*/-/2g", args: []string{"s/b*/-/2g"}, stdin: "abc\n"},
		{name: "sed s/b*$/-/g", args: []string{"s/b*$/-/g"}, stdin: "abc\n"},
		{name: "sed s/^b*/-/g", args: []string{"s/^b*/-/g"}, stdin: "abc\n"},
		{name: "sed s/\\(b\\)\\|c/[\\1]/g", args: []string{"s/\\(b\\)\\|c/[\\1]/g"}, stdin: "abcabc\n"},
		{name: "sed s/a/b/3", args: []string{"s/a/b/3"}, stdin: "aaa\n"},
		{name: "sed s/a*/x/g", args: []string{"s/a*/x/g"}, stdin: "baaac\n"},
		{name: "sed -E s/*/x/", args: []string{"-E", "s/*/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a|*b/x/", args: []string{"-E", "s/a|*b/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/(*a)/x/", args: []string{"-E", "s/(*a)/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a{1/x/", args: []string{"-E", "s/a{1/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a{/x/", args: []string{"-E", "s/a{/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a{,2}/x/", args: []string{"-E", "s/a{,2}/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a{x}/x/", args: []string{"-E", "s/a{x}/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/()/x/", args: []string{"-E", "s/()/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a**/x/", args: []string{"-E", "s/a**/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a+?/x/", args: []string{"-E", "s/a+?/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/(a|)/x/", args: []string{"-E", "s/(a|)/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a)/x/", args: []string{"-E", "s/a)/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/^*/x/", args: []string{"-E", "s/^*/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/x^a/x/", args: []string{"-E", "s/x^a/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a$b/x/", args: []string{"-E", "s/a$b/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/\\+/x/", args: []string{"-E", "s/\\+/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a\\{1\\}/x/", args: []string{"-E", "s/a\\{1\\}/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/{1}/x/", args: []string{"-E", "s/{1}/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a|b/x/g", args: []string{"-E", "s/a|b/x/g"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/(a)\\2/x/", args: []string{"-E", "s/(a)\\2/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a{1,2}{3}/x/", args: []string{"-E", "s/a{1,2}{3}/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/\\w+/W/g", args: []string{"-E", "s/\\w+/W/g"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/(a|b)+/<&>/g", args: []string{"-E", "s/(a|b)+/<&>/g"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a{2,1}/x/", args: []string{"-E", "s/a{2,1}/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a{1,2/x/", args: []string{"-E", "s/a{1,2/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a{99999}/x/", args: []string{"-E", "s/a{99999}/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/^+/x/", args: []string{"-E", "s/^+/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/(+a)/x/", args: []string{"-E", "s/(+a)/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/(|a)/x/g", args: []string{"-E", "s/(|a)/x/g"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a||b/x/g", args: []string{"-E", "s/a||b/x/g"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/(^a)/x/", args: []string{"-E", "s/(^a)/x/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a|^b/x/g", args: []string{"-E", "s/a|^b/x/g"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/[]a]/x/g", args: []string{"-E", "s/[]a]/x/g"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/[^]a]/x/g", args: []string{"-E", "s/[^]a]/x/g"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a\\|b/x/g", args: []string{"-E", "s/a\\|b/x/g"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a$*/X/", args: []string{"-E", "s/a$*/X/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/\\b*/X/g", args: []string{"-E", "s/\\b*/X/g"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/(^)*/X/", args: []string{"-E", "s/(^)*/X/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/a{1}*/X/", args: []string{"-E", "s/a{1}*/X/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/(a)\\1*/X/", args: []string{"-E", "s/(a)\\1*/X/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -E s/([a-z]+) ([a-z]+)/\\2 \\1/", args: []string{"-E", "s/([a-z]+) ([a-z]+)/\\2 \\1/"}, stdin: "a*b+a{1 ab xa\n"},
		{name: "sed -r s/(a+)(b+)/\\2\\1/", args: []string{"-r", "s/(a+)(b+)/\\2\\1/"}, stdin: "aaabb\n"},
		{name: "sed --regexp-extended s/(a+)(b+)/\\2\\1/", args: []string{"--regexp-extended", "s/(a+)(b+)/\\2\\1/"}, stdin: "aaabb\n"},
		{name: "sed s/[A-Z]/X/Ig", args: []string{"s/[A-Z]/X/Ig"}, stdin: "aAbB\n"},
		{name: "sed s/[^a]/X/Ig", args: []string{"s/[^a]/X/Ig"}, stdin: "aAbB\n"},
		{name: "sed s/\\(a\\)\\1/X/I", args: []string{"s/\\(a\\)\\1/X/I"}, stdin: "aAbB\n"},
		{name: "sed s/A*/X/I", args: []string{"s/A*/X/I"}, stdin: "aAbB\n"},
		{name: "sed s/[[:upper:]]/X/gI", args: []string{"s/[[:upper:]]/X/gI"}, stdin: "aAbB\n"},
		{name: "sed N;s/a.b/X/", args: []string{"N;s/a.b/X/"}, stdin: "a\nb\n"},
		{name: "sed N;s/a[^x]b/X/", args: []string{"N;s/a[^x]b/X/"}, stdin: "a\nb\n"},
		{name: "dot matches NUL", args: []string{"-n", "/^..$/p"}, stdin: "\x00\x00\n"},
		{name: "dot and a back reference match NUL", args: []string{"s/\\(.\\)\\1/<&>/"}, stdin: "\x00\x00\na\x00b\n"},
		{name: "dot matches NUL in ERE", args: []string{"-E", "s/a.b|(.)\\1/<&>/g"}, stdin: "a\x00b \x00\x00\n"},
		{name: "dot matches NUL with --posix", args: []string{"--posix", "-n", "s/x.\\{1,2\\}y/<&>/p"}, stdin: "x\x00\x00y\n"},
		{name: "sed N;s/a.b/X/M", args: []string{"N;s/a.b/X/M"}, stdin: "a\nb\n"},
		{name: "sed N;s/a[^x]b/X/M", args: []string{"N;s/a[^x]b/X/M"}, stdin: "a\nb\n"},
		{name: "sed N;s/^b$/X/M", args: []string{"N;s/^b$/X/M"}, stdin: "a\nb\n"},
		{name: "sed N;s/a$/X/Mg", args: []string{"N;s/a$/X/Mg"}, stdin: "a\nb\n"},
		{name: "sed N;s/\\`a/X/Mg", args: []string{"N;s/\\`a/X/Mg"}, stdin: "a\nb\n"},
		{name: "sed N;s/b\\'/X/Mg", args: []string{"N;s/b\\'/X/Mg"}, stdin: "a\nb\n"},
		{name: "sed N;s/$/X/Mg", args: []string{"N;s/$/X/Mg"}, stdin: "a\nb\n"},
		{name: "sed N;s/^/X/Mg", args: []string{"N;s/^/X/Mg"}, stdin: "a\nb\n"},
		{name: "sed N;/^b/Mp", args: []string{"N;/^b/Mp"}, stdin: "a\nb\n"},
		{name: "sed N;/^b/p", args: []string{"N;/^b/p"}, stdin: "a\nb\n"},
		{name: "sed N;s/\\n/+/", args: []string{"N;s/\\n/+/"}, stdin: "a\nb\n"},
		{name: "sed $!N;P;D", args: []string{"$!N;P;D"}, stdin: "1\n2\n3\n"},
		{name: "sed N", args: []string{"N"}, stdin: "1\n2\n3\n"},
		{name: "sed --posix N", args: []string{"--posix", "N"}, stdin: "1\n2\n3\n"},
		{name: "sed N #2", args: []string{"N"}, stdin: "1\n2\n3\n", env: []string{"POSIXLY_CORRECT=1"}},
		{name: "sed n;d", args: []string{"n;d"}, stdin: "1\n2\n3\n"},
		{name: "sed $!d;n;s/^/X/", args: []string{"$!d;n;s/^/X/"}, stdin: "1\n2\n"},
		{name: "sed 2q;a foo", args: []string{"2q;a foo"}, stdin: "1\n2\n3\n"},
		{name: "sed 2q5", args: []string{"2q5"}, stdin: "1\n2\n3\n"},
		{name: "sed 2Q7", args: []string{"2Q7"}, stdin: "1\n2\n3\n"},
		{name: "sed i\\\nfoo", args: []string{"i\\\nfoo"}, stdin: "1\n2\n3\n"},
		{name: "sed 2,3c\\\nfoo", args: []string{"2,3c\\\nfoo"}, stdin: "1\n2\n3\n"},
		{name: "sed 2,3!c\\\nfoo", args: []string{"2,3!c\\\nfoo"}, stdin: "1\n2\n3\n"},
		{name: "sed $!c\\\nfoo", args: []string{"$!c\\\nfoo"}, stdin: "1\n2\n3\n"},
		{name: "sed /2/,/3/{c\\\nfoo\n}", args: []string{"/2/,/3/{c\\\nfoo\n}"}, stdin: "1\n2\n3\n"},
		{name: "sed 2c\\", args: []string{"2c\\"}, stdin: "1\n2\n3\n"},
		{name: "sed a\\  foo", args: []string{"a\\  foo"}, stdin: "1\n2\n"},
		{name: "sed a   foo\\\nbar", args: []string{"a   foo\\\nbar"}, stdin: "1\n2\n"},
		{name: "sed -e a\\ -e foo", args: []string{"-e", "a\\", "-e", "foo"}, stdin: "1\n2\n"},
		{name: "sed a foo\\", args: []string{"a foo\\"}, stdin: "1\n2\n"},
		{name: "sed 1i\\\n  x\\\n  y", args: []string{"1i\\\n  x\\\n  y"}, stdin: "1\n2\n"},
		{name: "sed 1a\\", args: []string{"1a\\"}, stdin: "1\n2\n"},
		{name: "sed 1a\\ttab\\x41\\o101\\d65\\cA\\\\z", args: []string{"1a\\ttab\\x41\\o101\\d65\\cA\\\\z"}, stdin: "1\n2\n"},
		{name: "sed 1a\\\n\\ttab", args: []string{"1a\\\n\\ttab"}, stdin: "1\n2\n"},
		{name: "sed -e a foo\\ -e bar", args: []string{"-e", "a foo\\", "-e", "bar"}, stdin: "1\n2\n"},
		{name: "sed -e a\\ -e foo\\ -e bar", args: []string{"-e", "a\\", "-e", "foo\\", "-e", "bar"}, stdin: "1\n2\n"},
		{name: "sed -e a\\\n", args: []string{"-e", "a\\\n"}, stdin: "1\n2\n"},
		{name: "sed a\\\nfoo\\\\", args: []string{"a\\\nfoo\\\\"}, stdin: "1\n2\n"},
		{name: "sed -e a  \\  foo", args: []string{"-e", "a  \\  foo"}, stdin: "1\n2\n"},
		{name: "sed -e a\\\tfoo", args: []string{"-e", "a\\\tfoo"}, stdin: "1\n2\n"},
		{name: "sed -e 1{a foo\n}", args: []string{"-e", "1{a foo\n}"}, stdin: "1\n2\n"},
		{name: "sed -e 1{a foo}", args: []string{"-e", "1{a foo}"}, stdin: "1\n2\n"},
		{name: "sed -e a foo;p", args: []string{"-e", "a foo;p"}, stdin: "1\n2\n"},
		{name: "sed -e c\\", args: []string{"-e", "c\\"}, stdin: "1\n2\n"},
		{name: "sed -e $!N;c\\\nX", args: []string{"-e", "$!N;c\\\nX"}, stdin: "1\n2\n"},
		{name: "sed -e 2!{c\\\nX\n}", args: []string{"-e", "2!{c\\\nX\n}"}, stdin: "1\n2\n3\n"},
		{name: "sed -e 2,3{2,3c\\\nX\n}", args: []string{"-e", "2,3{2,3c\\\nX\n}"}, stdin: "1\n2\n3\n"},
		{name: "sed -n -e 2c\\\nX -e p", args: []string{"-n", "-e", "2c\\\nX", "-e", "p"}, stdin: "1\n2\n3\n"},
		{name: "sed -e /2/,/3/c\\\nX", args: []string{"-e", "/2/,/3/c\\\nX"}, stdin: "1\n2\n3\n4\n"},
		{name: "sed -e 0,/2/c\\\nX", args: []string{"-e", "0,/2/c\\\nX"}, stdin: "1\n2\n3\n4\n"},
		{name: "sed -e 2q;c\\\nX", args: []string{"-e", "2q;c\\\nX"}, stdin: "1\n2\n3\n4\n"},
		{name: "sed -e $!N;2,3c\\\nX", args: []string{"-e", "$!N;2,3c\\\nX"}, stdin: "1\n2\n3\n4\n"},
		{name: "sed a foo\\c", args: []string{"a foo\\c"}, stdin: "ab\n"},
		{name: "sed a foo\\tbar\\", args: []string{"a foo\\tbar\\"}, stdin: "ab\n"},
		{name: "sed -e a foo\\tbar\\ -e x", args: []string{"-e", "a foo\\tbar\\", "-e", "x"}, stdin: "ab\n"},
		{name: "sed a\\   \nfoo", args: []string{"a\\   \nfoo"}, stdin: "x\n"},
		{name: "sed a\\   foo", args: []string{"a\\   foo"}, stdin: "x\n"},
		{name: "sed a\tfoo", args: []string{"a\tfoo"}, stdin: "x\n"},
		{name: "sed 1 a foo", args: []string{"1 a foo"}, stdin: "x\n"},
		{name: "sed i\\", args: []string{"i\\"}, stdin: "x\n"},
		{name: "sed l", args: []string{"l"}, stdin: "a b\n"},
		{name: "sed -n l", args: []string{"-n", "l"}, stdin: "a\tb\x01\x7f\xc2\x80\\\n"},
		{name: "sed -n l #2", args: []string{"-n", "l"}, stdin: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n"},
		{name: "sed -n l 5", args: []string{"-n", "l 5"}, stdin: "aaaaaaaaaaaaaaaaaaaa\n"},
		{name: "sed -n l 1", args: []string{"-n", "l 1"}, stdin: "aaaaaaaaaaaaaaaaaaaa\n"},
		{name: "sed -n l 0", args: []string{"-n", "l 0"}, stdin: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n"},
		{name: "sed -n -l 6 l", args: []string{"-n", "-l", "6", "l"}, stdin: "aaaaaaaaaaaaaaaaaaaa\n"},
		{name: "sed -n -l 0 l", args: []string{"-n", "-l", "0", "l"}, stdin: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n"},
		{name: "sed -n -l -1 l", args: []string{"-n", "-l", "-1", "l"}, stdin: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n"},
		{name: "sed -n -l 2x l", args: []string{"-n", "-l", "2x", "l"}, stdin: "aaaaaaaaaa\n"},
		{name: "sed -n l 6", args: []string{"-n", "l 6"}, stdin: "aaa\x01\x01\x01\x01\x01\n"},
		{name: "sed -n N;l", args: []string{"-n", "N;l"}, stdin: "a\nb\n"},
		{name: "sed -n $l", args: []string{"-n", "$l"}, stdin: "a\nb"},
		{name: "sed -n =", args: []string{"-n", "="}, stdin: "a\nb\n"},
		{name: "sed F", args: []string{"F"}, stdin: "a\nb\n"},
		{name: "sed z;s/^$/E/", args: []string{"z;s/^$/E/"}, stdin: "a\nb\n"},
		{name: "sed 1h;2{x;G}", args: []string{"1h;2{x;G}"}, stdin: "a\nb\n"},
		{name: "sed H;$!d;x", args: []string{"H;$!d;x"}, stdin: "a\nb\n"},
		{name: "sed e echo hi", args: []string{"e echo hi"}, stdin: "a\nb\n"},
		{name: "sed 1e echo hi", args: []string{"1e echo hi"}, stdin: "a\nb\n"},
		{name: "sed 1e", args: []string{"1e"}, stdin: "echo X\nb\n"},
		{name: "sed v", args: []string{"v"}, stdin: "a\nb\n"},
		{name: "sed unsigned relative range", args: []string{"-n", "1,+9223372036854775807p"}, stdin: "1\n2\n3\n"},
		{name: "sed unsigned substitution count", args: []string{"s/a/x/18446744073709551615"}, stdin: "aaa\n"},
		{name: "sed branch over range multiple", args: []string{"-n", "3b;1,~3p"}, stdin: "1\n2\n3\n4\n5\n"},
		{name: "sed narrowed quit argument", args: []string{"Q4294967295"}, stdin: "input\n"},
		{name: "sed wrapped null address", args: []string{"--debug", "-n", "+18446744073709551616p"}, stdin: "one\ntwo\n"},
		{name: "sed v 4.2", args: []string{"v 4.2"}, stdin: "a\nb\n"},
		{name: "sed :a;N;$!ba;s/\\n/+/g", args: []string{":a;N;$!ba;s/\\n/+/g"}, stdin: "a\nb\nc\n"},
		{name: "sed -n : a;p", args: []string{"-n", ": a;p"}, stdin: "a\nb\n"},
		{name: "sed -n :a b;p", args: []string{"-n", ":a b;p"}, stdin: "a\nb\n"},
		{name: "sed -n b end;p;:end", args: []string{"-n", "b end;p;:end"}, stdin: "a\nb\n"},
		{name: "sed -n {b end};p;:end", args: []string{"-n", "{b end};p;:end"}, stdin: "a\nb\n"},
		{name: "sed -n bend;p;:end;p", args: []string{"-n", "bend;p;:end;p"}, stdin: "a\nb\n"},
		{name: "sed -n b;p", args: []string{"-n", "b;p"}, stdin: "a\nb\n"},
		{name: "sed -n b};p", args: []string{"-n", "b};p"}, stdin: "a\nb\n"},
		{name: "sed -n {:x};p", args: []string{"-n", "{:x};p"}, stdin: "a\n"},
		{name: "sed -n :x p", args: []string{"-n", ":x p"}, stdin: "a\n"},
		{name: "sed -n :x#c\np", args: []string{"-n", ":x#c\np"}, stdin: "a\n"},
		{name: "sed -n bx#c\np;:x", args: []string{"-n", "bx#c\np;:x"}, stdin: "a\n"},
		{name: "sed -n :a;:a;p", args: []string{"-n", ":a;:a;p"}, stdin: "a\n"},
		{name: "sed q 5", args: []string{"q 5"}, stdin: "a\n"},
		{name: "sed --posix q 5", args: []string{"--posix", "q 5"}, stdin: "a\n"},
		{name: "sed q5;p", args: []string{"q5;p"}, stdin: "a\n"},
		{name: "sed q x", args: []string{"q x"}, stdin: "a\n"},
		{name: "sed a X\nQ", args: []string{"a X\nQ"}, stdin: "a\nb\n"},
		{name: "sed a X\nq", args: []string{"a X\nq"}, stdin: "a\nb\n"},
		{name: "sed $!d;a X\nn;s/^/Y/", args: []string{"$!d;a X\nn;s/^/Y/"}, stdin: "a\nb\n"},
		{name: "sed 1a X\nN", args: []string{"1a X\nN"}, stdin: "a\nb\n"},
		{name: "sed -n P", args: []string{"-n", "P"}, stdin: "a"},
		{name: "sed -n W /dev/stdout", args: []string{"-n", "W /dev/stdout"}, stdin: "a\nb"},
		{name: "sed w /dev/stdout", args: []string{"w /dev/stdout"}, stdin: "a\nb"},
		{name: "sed s/a/A/;N;tx;s/^/NO/;b;:x;s/^/YES/", args: []string{"s/a/A/;N;tx;s/^/NO/;b;:x;s/^/YES/"}, stdin: "a\nb\n"},
		{name: "sed s/a/A/;n;tx;s/^/NO/;b;:x;s/^/YES/", args: []string{"s/a/A/;n;tx;s/^/NO/;b;:x;s/^/YES/"}, stdin: "a\nb\n"},
		{name: "sed s/a/A/;tx;s/^/NO/;b;:x;s/^/YES/", args: []string{"s/a/A/;tx;s/^/NO/;b;:x;s/^/YES/"}, stdin: "a\nb\n"},
		{name: "sed s/a/A/;Tx;s/^/NO/;b;:x;s/^/YES/", args: []string{"s/a/A/;Tx;s/^/NO/;b;:x;s/^/YES/"}, stdin: "a\nb\n"},
		{name: "sed 1h;$g", args: []string{"1h;$g"}, stdin: "a\nb"},
		{name: "sed 1h;$x", args: []string{"1h;$x"}, stdin: "a\nb"},
		{name: "sed x", args: []string{"x"}, stdin: "a\nb"},
		{name: "sed $!d;x;G", args: []string{"$!d;x;G"}, stdin: "a\nb"},
		{name: "sed $!d;H;x", args: []string{"$!d;H;x"}, stdin: "a\nb"},
		{name: "sed $!d;h;x", args: []string{"$!d;h;x"}, stdin: "a\nb"},
		{name: "sed $!d;z", args: []string{"$!d;z"}, stdin: "a\nb"},
		{name: "sed y/a/b/", args: []string{"y/a/b/"}, stdin: "a\nb"},
		{name: "sed 1h;$G", args: []string{"1h;$G"}, stdin: "a\nb"},
		{name: "sed y/ab/\\n\\\\/", args: []string{"y/ab/\\n\\\\/"}, stdin: "ab\n"},
		{name: "sed y/a\\/b/x\\/y/", args: []string{"y/a\\/b/x\\/y/"}, stdin: "a/b\n"},
		{name: "sed y/a\\tb/x\\ty/", args: []string{"y/a\\tb/x\\ty/"}, stdin: "a\tb\n"},
		{name: "sed y/a\\qb/xyz/", args: []string{"y/a\\qb/xyz/"}, stdin: "q\\\n"},
		{name: "sed y/aa/bc/", args: []string{"y/aa/bc/"}, stdin: "aab\n"},
		{name: "sed yXaXzX", args: []string{"yXaXzX"}, stdin: "aXb\n"},
		{name: "sed -n -e p", args: []string{"-n", "-e", "p"}, stdin: "a\n"},
		{name: "sed #n\np", args: []string{"#n\np"}, stdin: "hello\n"},
		{name: "sed #np", args: []string{"#np"}, stdin: "hello\n"},
		{name: "sed  #n\np", args: []string{" #n\np"}, stdin: "hello\n"},
		{name: "sed -e #n -e p", args: []string{"-e", "#n", "-e", "p"}, stdin: "hello\n"},
		{name: "sed -e p -e #n", args: []string{"-e", "p", "-e", "#n"}, stdin: "hello\n"},
		{name: "sed #n", args: []string{"#n"}, stdin: "hello\n"},
		{name: "sed -s #n", args: []string{"-s", "#n"}, stdin: "hello\n"},
		{name: "sed $!N;q3 nosuch", args: []string{"$!N;q3", "nosuch"}, stdin: "x\n"},
		{name: "sed q3 - nosuch", args: []string{"q3", "-", "nosuch"}, stdin: "x\n"},
		{name: "sed $q3 - nosuch", args: []string{"$q3", "-", "nosuch"}, stdin: "x\n"},
		{name: "sed -n /l/I,/x/Mp", args: []string{"-n", "/l/I,/x/Mp"}, stdin: "hello\n"},
		{name: "sed -n /l/ I p", args: []string{"-n", "/l/ I p"}, stdin: "hello\n"},
		{name: "sed -n /l/IMIp", args: []string{"-n", "/l/IMIp"}, stdin: "hello\n"},
		{name: "sed -e 1{ -e p -e }", args: []string{"-e", "1{", "-e", "p", "-e", "}"}, stdin: "hello\n"},
		{name: "sed -n 1!G;h;$p", args: []string{"-n", "1!G;h;$p"}, stdin: "a\nb\nc\n"},
		{name: "sed -n -e /l/p -e s//x/p", args: []string{"-n", "-e", "/l/p", "-e", "s//x/p"}, stdin: "hello\n"},
	}
}

// sedOptionCases: Files, options, w, r, R, e and in-place editing.
func sedOptionCases() []invocation {
	cases := []invocation{
		{name: "list width narrowed", args: []string{"-n", "-l", "4294967300", "l"}, stdin: "abcdefghijklmn\n"},
		{name: "list width overflows long", args: []string{"-n", "-l", "9223372036854775812", "l"}, stdin: "abcdefghijklmn\n"},
		{name: "list width underflows long", args: []string{"-n", "-l", "-9223372041149743100", "l"}, stdin: "abcdefghijklmn\n"},
		{name: "sed -n 2,3p;$= f3 f4", args: []string{"-n", "2,3p;$=", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -s -n 2,3p;$= f3 f4", args: []string{"-s", "-n", "2,3p;$=", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -s -n /2/,3p;F f3 f4", args: []string{"-s", "-n", "/2/,3p;F", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -n $p;3,5p f3 f4", args: []string{"-n", "$p;3,5p", "f3", "f4"}, seedTree: sedTree},
		{name: "sed p na f3", args: []string{"p", "na", "f3"}, seedTree: sedTree},
		{name: "sed -s p na f3", args: []string{"-s", "p", "na", "f3"}, seedTree: sedTree},
		{name: "sed -n p na -", args: []string{"-n", "p", "na", "-"}, seedTree: sedTree},
		{name: "sed -s -n 0,/2/p f3 f4", args: []string{"-s", "-n", "0,/2/p", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -s -n 2,/2/p f3 f4", args: []string{"-s", "-n", "2,/2/p", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -n 2,/3/p f3 f4", args: []string{"-n", "2,/3/p", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -s -n 3,+3p f4 f3", args: []string{"-s", "-n", "3,+3p", "f4", "f3"}, seedTree: sedTree},
		{name: "sed F f3 - na", args: []string{"F", "f3", "-", "na"}, stdin: "s\n", seedTree: sedTree},
		{name: "sed -s F;= f3 empty na", args: []string{"-s", "F;=", "f3", "empty", "na"}, seedTree: sedTree},
		{name: "sed $!d f3 empty", args: []string{"$!d", "f3", "empty"}, seedTree: sedTree},
		{name: "sed $!d f3 nosuch", args: []string{"$!d", "f3", "nosuch"}, seedTree: sedTree},
		{name: "sed $!d f3 nosuch empty", args: []string{"$!d", "f3", "nosuch", "empty"}, seedTree: sedTree},
		{name: "sed -n $p nosuch f3 nosuch2", args: []string{"-n", "$p", "nosuch", "f3", "nosuch2"}, seedTree: sedTree},
		{name: "sed p d", args: []string{"p", "d"}, seedTree: sedTree},
		{name: "sed -n p .", args: []string{"-n", "p", "."}, seedTree: sedTree},
		{name: "sed p - -", args: []string{"p", "-", "-"}, stdin: "a\n", seedTree: sedTree},
		{name: "sed N;N;N;N;s/\\n/,/g f3 f4", args: []string{"N;N;N;N;s/\\n/,/g", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -s N;N;N;N;s/\\n/,/g f3 f4", args: []string{"-s", "N;N;N;N;s/\\n/,/g", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -s $!N;s/\\n/,/g f3 f4", args: []string{"-s", "$!N;s/\\n/,/g", "f3", "f4"}, seedTree: sedTree},
		{name: "sed 1h;1!H;$!d;x f3 f4", args: []string{"1h;1!H;$!d;x", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -s 1h;1!H;$!d;x f3 f4", args: []string{"-s", "1h;1!H;$!d;x", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -f s1.sed", args: []string{"-f", "s1.sed"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -e p -f s1.sed", args: []string{"-e", "p", "-f", "s1.sed"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -f s2.sed", args: []string{"-f", "s2.sed"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -f s3.sed", args: []string{"-f", "s3.sed"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -e p -f s3.sed", args: []string{"-e", "p", "-f", "s3.sed"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -f s3.sed -e p", args: []string{"-f", "s3.sed", "-e", "p"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -f s4.sed", args: []string{"-f", "s4.sed"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -e p -f s4.sed", args: []string{"-e", "p", "-f", "s4.sed"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -f s5.sed", args: []string{"-f", "s5.sed"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -f s5.sed -e bar", args: []string{"-f", "s5.sed", "-e", "bar"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -f s6.sed", args: []string{"-f", "s6.sed"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -f s7.sed", args: []string{"-f", "s7.sed"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -f nosuch", args: []string{"-f", "nosuch"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -e p -f nosuch", args: []string{"-e", "p", "-f", "nosuch"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -f - f3", args: []string{"-f", "-", "f3"}, stdin: "p\n", seedTree: sedTree},
		{name: "sed --file=s4.sed f3", args: []string{"--file=s4.sed", "f3"}, seedTree: sedTree},
		{name: "sed --expression=p f3", args: []string{"--expression=p", "f3"}, seedTree: sedTree},
		{name: "sed -n p nosuch", args: []string{"-n", "p", "nosuch"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -n p nosuch -", args: []string{"-n", "p", "nosuch", "-"}, stdin: "aa\n", seedTree: sedTree},
		{name: "sed -i p", args: []string{"-i", "p"}, stdin: "aa\n"},
		{name: "sed -e s/(a)/\\1/ -E", args: []string{"-e", "s/(a)/\\1/", "-E"}, stdin: "aa\n"},
		{name: "sed -E -e s/(a)/\\1/", args: []string{"-E", "-e", "s/(a)/\\1/"}, stdin: "aa\n"},
		{name: "sed -e k --foo", args: []string{"-e", "k", "--foo"}, stdin: "aa\n"},
		{name: "sed -e s/a/b/w --sandbox", args: []string{"-e", "s/a/b/w", "--sandbox"}, stdin: "aa\n"},
		{name: "sed --sandbox -e s/a/b/w x", args: []string{"--sandbox", "-e", "s/a/b/w x"}, stdin: "aa\n"},
		{name: "sed --sandbox -e r x", args: []string{"--sandbox", "-e", "r x"}, stdin: "aa\n"},
		{name: "sed --sandbox -e e ls", args: []string{"--sandbox", "-e", "e ls"}, stdin: "aa\n"},
		{name: "sed --sandbox -e s/a/ls/e", args: []string{"--sandbox", "-e", "s/a/ls/e"}, stdin: "aa\n"},
		{name: "sed --sandbox -e R x", args: []string{"--sandbox", "-e", "R x"}, stdin: "aa\n"},
		{name: "sed --sandbox -e W x", args: []string{"--sandbox", "-e", "W x"}, stdin: "aa\n"},
		{name: "sed --sandbox -e p", args: []string{"--sandbox", "-e", "p"}, stdin: "aa\n"},
		{name: "sed --posix -e a foo", args: []string{"--posix", "-e", "a foo"}, stdin: "aa\n"},
		{name: "sed --posix, a text that ends at the backslash", args: []string{"--posix", "a\\"}, stdin: "aa\n"},
		{name: "sed --posix, an address and i with no text", args: []string{"--posix", "$i\\"}, stdin: "aa\n"},
		{name: "sed --posix, c with no text in a block", args: []string{"--posix", "{c\\"}, stdin: "aa\n"},
		{name: "sed --posix, a text does not go on in the next -e", args: []string{"--posix", "-e", "a\\", "-e", "foo"}, stdin: "aa\n"},
		{name: "sed --posix, a text line that ends in a backslash", args: []string{"--posix", "a\\\nfoo\\"}, stdin: "aa\n"},
		{name: "sed --posix, a text that ends in a newline", args: []string{"--posix", "a\\\n"}, stdin: "aa\n"},
		{name: "sed --posix, a text of one line", args: []string{"--posix", "a\\\nfoo"}, stdin: "aa\n"},
		{name: "sed, a text goes on in the next -e", args: []string{"-e", "a\\", "-e", "foo\\"}, stdin: "aa\n"},
		{name: "sed s///e on a last line without a newline", args: []string{"s/.*/echo &/e"}, stdin: "x\ny"},
		{name: "sed s///e, output without a newline", args: []string{"s/.*/printf &/e"}, stdin: "x\ny"},
		{name: "sed s///e, output with two newlines", args: []string{"-n", `s/.*/printf "&\\n\\n"/e;p`}, stdin: "x\ny"},
		{name: "sed s///ep on a last line without a newline", args: []string{"-n", "s/.*/echo q/e;h;x;p;p"}, stdin: "x\ny"},
		{name: "sed -z s///e on a last line without a NUL", args: []string{"-z", "s/.*/echo q/e"}, stdin: "x\ny"},
		{name: "sed e on a last line without a newline", args: []string{"e"}, stdin: "true\necho y"},
		{name: "sed --posix -e s/a/b/I", args: []string{"--posix", "-e", "s/a/b/I"}, stdin: "aa\n"},
		{name: "sed --posix -e F", args: []string{"--posix", "-e", "F"}, stdin: "aa\n"},
		{name: "sed --posix -e 1,2=", args: []string{"--posix", "-e", "1,2="}, stdin: "aa\n"},
		{name: "sed --posix -e 0,/a/p", args: []string{"--posix", "-e", "0,/a/p"}, stdin: "aa\n"},
		{name: "sed --posix -e 1~2p", args: []string{"--posix", "-e", "1~2p"}, stdin: "aa\n"},
		{name: "sed --posix -e 1,+2p", args: []string{"--posix", "-e", "1,+2p"}, stdin: "aa\n"},
		{name: "sed --posix -e s/a\\|b/X/g", args: []string{"--posix", "-e", "s/a\\|b/X/g"}, stdin: "aa\n"},
		{name: "sed --posix -E -e s/a\\+/X/g", args: []string{"--posix", "-E", "-e", "s/a\\+/X/g"}, stdin: "a+a\n"},
		{name: "sed --posix -e s/\\w/X/g", args: []string{"--posix", "-e", "s/\\w/X/g"}, stdin: "aa\n"},
		{name: "sed --posix -e s/a/\\U&/g", args: []string{"--posix", "-e", "s/a/\\U&/g"}, stdin: "aa\n"},
		{name: "sed --posix -e s/a/\\t/g", args: []string{"--posix", "-e", "s/a/\\t/g"}, stdin: "aa\n"},
		{name: "sed --posix -e l 3", args: []string{"--posix", "-e", "l 3"}, stdin: "aa\n"},
		{name: "sed --posix -e q5", args: []string{"--posix", "-e", "q5"}, stdin: "aa\n"},
		{name: "sed --posix -e v", args: []string{"--posix", "-e", "v"}, stdin: "aa\n"},
		{name: "sed --posix -e a\\\nfoo", args: []string{"--posix", "-e", "a\\\nfoo"}, stdin: "aa\n"},
		{name: "sed --posix -e s/a/b/e", args: []string{"--posix", "-e", "s/a/b/e"}, stdin: "aa\n"},
		{name: "sed --posix -e s/a/b/M", args: []string{"--posix", "-e", "s/a/b/M"}, stdin: "aa\n"},
		{name: "sed --posix -e /a/Ip", args: []string{"--posix", "-e", "/a/Ip"}, stdin: "aa\n"},
		{name: "sed --posix -e $!N", args: []string{"--posix", "-e", "$!N"}, stdin: "aa\n"},
		{name: "sed -u p", args: []string{"-u", "p"}, stdin: "aa\nbb\n"},
		{name: "sed --unbuffered --null-data --zero-terminated --separate --silent --quiet --regexp-extended --expression=p", args: []string{"--unbuffered", "--null-data", "--zero-terminated", "--separate", "--silent", "--quiet", "--regexp-extended", "--expression=p"}, stdin: "aa\n"},
		{name: "sed --s p", args: []string{"--s", "p"}, stdin: "aa\n", stderrMask: sedUsageMask, darwinLibcDefect: darwinSedGetopt},
		{name: "sed --f p", args: []string{"--f", "p"}, stdin: "aa\n", stderrMask: sedUsageMask, darwinLibcDefect: darwinSedGetopt},
		{name: "sed --e=p", args: []string{"--e=p"}, stdin: "aa\n"},
		{name: "sed -e", args: []string{"-e"}, stdin: "aa\n", stderrMask: sedUsageMask, darwinLibcDefect: darwinSedGetopt},
		{name: "sed -f", args: []string{"-f"}, stdin: "aa\n", stderrMask: sedUsageMask, darwinLibcDefect: darwinSedGetopt},
		{name: "sed -l", args: []string{"-l"}, stdin: "aa\n", stderrMask: sedUsageMask, darwinLibcDefect: darwinSedGetopt},
		{name: "sed -s", args: []string{"-s"}, stdin: "aa\n", stderrMask: sedUsageMask},
		{name: "sed ", args: []string{}, stdin: "aa\n", stderrMask: sedUsageMask},
		{name: "sed -k", args: []string{"-k"}, stdin: "aa\n", stderrMask: sedUsageMask, darwinLibcDefect: darwinSedGetopt},
		{name: "sed -h", args: []string{"-h"}, stdin: "aa\n", stderrMask: sedUsageMask, darwinLibcDefect: darwinSedGetopt},
		{name: "sed --foo", args: []string{"--foo"}, stdin: "aa\n", stderrMask: sedUsageMask, darwinLibcDefect: darwinSedGetopt},
		{name: "sed --help=x", args: []string{"--help=x"}, stdin: "aa\n", stderrMask: sedUsageMask, darwinLibcDefect: darwinSedGetopt},
		{name: "sed --quiet=x p", args: []string{"--quiet=x", "p"}, stdin: "aa\n", stderrMask: sedUsageMask, darwinLibcDefect: darwinSedGetopt},
		{name: "sed -V x p", args: []string{"-V", "x", "p"}, stdin: "aa\n", stderrMask: sedUsageMask},
		{name: "sed -E", args: []string{"-E"}, stdin: "aa\n", stderrMask: sedUsageMask},
		{name: "sed --binary p", args: []string{"--binary", "p"}, stdin: "aa\n"},
		{name: "sed -b p", args: []string{"-b", "p"}, stdin: "aa\n"},
		{name: "sed --follow-symlinks p", args: []string{"--follow-symlinks", "p"}, stdin: "aa\n"},
		{name: "sed  #2", args: []string{""}, stdin: "aa\n"},
		{name: "sed -e ", args: []string{"-e", ""}, stdin: "aa\n"},
		{name: "sed -- p", args: []string{"--", "p"}, stdin: "aa\n"},
		{name: "sed p --", args: []string{"p", "--"}, stdin: "aa\n"},
		{name: "sed -n -- p -", args: []string{"-n", "--", "p", "-"}, stdin: "aa\n"},
		{name: "sed -ns p", args: []string{"-ns", "p"}, stdin: "aa\n"},
		{name: "sed -nEe s/(a)/<\\1>/", args: []string{"-nEe", "s/(a)/<\\1>/"}, stdin: "aa\n"},
		{name: "sed -n -e p -e p", args: []string{"-n", "-e", "p", "-e", "p"}, stdin: "aa\n"},
		{name: "sed -z s/^/X/", args: []string{"-z", "s/^/X/"}, stdin: "a\x00b\x00"},
		{name: "sed -z =", args: []string{"-z", "="}, stdin: "a\x00b"},
		{name: "sed -z a foo", args: []string{"-z", "a foo"}, stdin: "a\x00b\x00"},
		{name: "sed -z G", args: []string{"-z", "G"}, stdin: "a\x00b\x00"},
		{name: "sed -z l", args: []string{"-z", "l"}, stdin: "a\x00b\x00"},
		{name: "sed -z N;s/\\n/X/", args: []string{"-z", "N;s/\\n/X/"}, stdin: "a\nb\n"},
		{name: "sed -z F;=;l;P", args: []string{"-z", "F;=;l;P"}, stdin: "x\x00y\x00"},
		{name: "sed -z $!N;P;D", args: []string{"-z", "$!N;P;D"}, stdin: "x\x00y\x00z\x00"},
		{name: "sed -z N;N;s/\\x00/,/g", args: []string{"-z", "N;N;s/\\x00/,/g"}, stdin: "x\x00y\x00z\x00"},
		{name: "sed -z s/\\n/,/g", args: []string{"-z", "s/\\n/,/g"}, stdin: "x\ny\nz\n"},
		{name: "sed -z p", args: []string{"-z", "p"}, stdin: "a"},
		{name: "sed POSIX p", args: []string{"POSIX", "p"}, stdin: "aa\n", env: []string{"POSIXLY_CORRECT=1"}},
		{name: "sed s/a/\\U&/", args: []string{"s/a/\\U&/"}, stdin: "aa\n", env: []string{"POSIXLY_CORRECT=1"}},
		{name: "sed s/a/\\1/", args: []string{"s/a/\\1/"}, stdin: "aa\n", env: []string{"POSIXLY_CORRECT=1"}},
		{name: "sed s/a\\|b/X/", args: []string{"s/a\\|b/X/"}, stdin: "aa\n", env: []string{"POSIXLY_CORRECT=1"}},
		{name: "sed a\\\nX", args: []string{"a\\\nX"}, stdin: "aa\n", env: []string{"POSIXLY_CORRECT=1"}},
		{name: "sed a X", args: []string{"a X"}, stdin: "aa\n", env: []string{"POSIXLY_CORRECT=1"}},
		{name: "sed $!d;n;s/^/Y/", args: []string{"$!d;n;s/^/Y/"}, stdin: "a\nb\n", env: []string{"POSIXLY_CORRECT=1"}},
		{name: "sed p -n", args: []string{"p", "-n"}, stdin: "aa\n", env: []string{"POSIXLY_CORRECT=1"}},
		{name: "sed -n p", args: []string{"-n", "p"}, stdin: "aa\n", env: []string{"POSIXLY_CORRECT=1"}},
		{name: "sed r nonl", args: []string{"r nonl"}, stdin: "a\nb\n", seedTree: sedTree},
		{name: "sed r nonl #2", args: []string{"r nonl"}, stdin: "a\nb", seedTree: sedTree},
		{name: "sed $a foo", args: []string{"$a foo"}, stdin: "a\nb"},
		{name: "sed $i foo", args: []string{"$i foo"}, stdin: "a\nb"},
		{name: "sed $=", args: []string{"$="}, stdin: "a\nb"},
		{name: "sed w out1", args: []string{"w out1"}, stdin: "a\nb", seedTree: sedTree},
		{name: "sed -n 1{N;a X\nD};p", args: []string{"-n", "1{N;a X\nD};p"}, stdin: "1\n2\n3\n"},
		{name: "sed 1{N;i X\nD}", args: []string{"1{N;i X\nD}"}, stdin: "1\n2\n3\n"},
		{name: "sed a\\\nX\nr /dev/null\ni\\\nY", args: []string{"a\\\nX\nr /dev/null\ni\\\nY"}, stdin: "a\nb\n"},
		{name: "sed 1r s4.sed\n1a\\\nfoo", args: []string{"1r s4.sed\n1a\\\nfoo"}, stdin: "a\nb\n", seedTree: sedTree},
		{name: "sed 1R s1.sed\n1R s1.sed\n2R s1.sed\n2R s1.sed\n2R s1.sed", args: []string{"1R s1.sed\n1R s1.sed\n2R s1.sed\n2R s1.sed\n2R s1.sed"}, stdin: "a\nb\n", seedTree: sedTree},
		{name: "sed R nosuch", args: []string{"R nosuch"}, stdin: "a\nb\n", seedTree: sedTree},
		{name: "sed r nosuch", args: []string{"r nosuch"}, stdin: "a\nb\n", seedTree: sedTree},
		{name: "sed w /dev/stderr", args: []string{"w /dev/stderr"}, stdin: "a\nb\n"},
		{name: "sed W /dev/stdout", args: []string{"W /dev/stdout"}, stdin: "a\nb\n"},
		{name: "sed N;W /dev/stdout", args: []string{"N;W /dev/stdout"}, stdin: "a\nb\n"},
		{name: "sed R nonl", args: []string{"R nonl"}, stdin: "a\nb\n", seedTree: sedTree},
		{name: "sed r nosuch #2", args: []string{"r nosuch"}, stdin: "a", seedTree: sedTree},
		{name: "sed r empty", args: []string{"r empty"}, stdin: "a", seedTree: sedTree},
		{name: "sed a\\\nX\nr nonl", args: []string{"a\\\nX\nr nonl"}, stdin: "a", seedTree: sedTree},
		{name: "sed e printf Z", args: []string{"e printf Z"}, stdin: "a"},
		{name: "sed -n p;e printf Z", args: []string{"-n", "p;e printf Z"}, stdin: "a"},
		{name: "sed -n p;i X", args: []string{"-n", "p;i X"}, stdin: "a"},
		{name: "sed -n p;=", args: []string{"-n", "p;="}, stdin: "a"},
		{name: "sed -n p;l", args: []string{"-n", "p;l"}, stdin: "a"},
		{name: "sed -n p;c X", args: []string{"-n", "p;c X"}, stdin: "a"},
		{name: "sed e", args: []string{"e"}, stdin: "echo hi\nprintf x\n"},
		{name: "sed s/a/printf \"x\\\\n\\\\n\"/e", args: []string{"s/a/printf \"x\\\\n\\\\n\"/e"}, stdin: "a\n"},
		{name: "sed -n P;W /dev/stdout", args: []string{"-n", "P;W /dev/stdout"}, stdin: "a"},
		{name: "sed w out1\ns/a/X/w out1", args: []string{"w out1\ns/a/X/w out1"}, stdin: "a\nb\n", seedTree: sedTree},
		{name: "sed w out1 -e k", args: []string{"w out1", "-e", "k"}, stdin: "a\nb\n", seedTree: sedTree},
		{name: "sed w d", args: []string{"w d"}, stdin: "a\nb\n", seedTree: sedTree},
		{name: "sed w sub/nodir/x", args: []string{"w sub/nodir/x"}, stdin: "a\nb\n", seedTree: sedTree},
		{name: "sed s/a/X/w out2", args: []string{"s/a/X/w out2"}, stdin: "a\nb\n", seedTree: sedTree},
		{name: "sed -n s/a/X/w /dev/stdout", args: []string{"-n", "s/a/X/w /dev/stdout"}, stdin: "a\nb\n"},
		{name: "sed 1e echo one;echo two", args: []string{"1e echo one;echo two"}, stdin: "a\nb\n"},
		{name: "sed e exit 3", args: []string{"e exit 3"}, stdin: "a\n"},
		{name: "sed e echo err >&2", args: []string{"e echo err >&2"}, stdin: "a\n"},
		{name: "sed separate input clears hold space", args: []string{"-ns", "x;p;x;h", "f3", "f4"}, seedTree: sedTree},
		{name: "sed separate input rewinds R files", args: []string{"-ns", "R f4", "f3", "f3"}, seedTree: sedTree},
		{name: "sed -i s/1/X/ f3", args: []string{"-i", "s/1/X/", "f3"}, seedTree: sedTree},
		{name: "sed -i.bak s/1/X/ f3", args: []string{"-i.bak", "s/1/X/", "f3"}, seedTree: sedTree},
		{name: "sed -ibak_* s/1/X/ f3", args: []string{"-ibak_*", "s/1/X/", "f3"}, seedTree: sedTree},
		{name: "sed -i -e $a end f3 f4", args: []string{"-i", "-e", "$a end", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -i -e F;= f3 f4", args: []string{"-i", "-e", "F;=", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -i p nosuch f3", args: []string{"-i", "p", "nosuch", "f3"}, seedTree: sedTree},
		{name: "sed -i p -", args: []string{"-i", "p", "-"}, stdin: "x\n", seedTree: sedTree},
		{name: "sed -i p .", args: []string{"-i", "p", "."}, seedTree: sedTree},
		{name: "sed -i p d", args: []string{"-i", "p", "d"}, seedTree: sedTree},
		{name: "sed -i p /dev/null", args: []string{"-i", "p", "/dev/null"}, seedTree: sedTree},
		{name: "sed -i s/^/X/ link", args: []string{"-i", "s/^/X/", "link"}, seedTree: sedTree},
		{name: "sed follows symlinks for input names", args: []string{"--follow-symlinks", "-n", "F", "link"}, seedTree: sedTree},
		{name: "sed stops on a missing symlink target", args: []string{"--follow-symlinks", "p", "f3", "dangling", "f4"}, seedTree: func(t *testing.T, dir string) {
			sedTree(t, dir)
			seedSymlink(t, dir, "no-target", "dangling")
		}},
		{name: "sed -i --follow-symlinks s/^/X/ link", args: []string{"-i", "--follow-symlinks", "s/^/X/", "link"}, seedTree: sedTree},
		{name: "sed -i.b s/^/X/ sub/f", args: []string{"-i.b", "s/^/X/", "sub/f"}, seedTree: sedTree},
		{name: "sed -i bak/* s/^/X/ sub/f", args: []string{"-i", "bak/*", "s/^/X/", "sub/f"}, seedTree: sedTree},
		{name: "sed --in-place=.orig s/^/X/ sub/f", args: []string{"--in-place=.orig", "s/^/X/", "sub/f"}, seedTree: sedTree},
		{name: "sed -i* s/^/X/ f3", args: []string{"-i*", "s/^/X/", "f3"}, seedTree: sedTree},
		{name: "sed -i 2q f3 f4", args: []string{"-i", "2q", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -i 2Q f3 f4", args: []string{"-i", "2Q", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -i w /dev/stdout f3", args: []string{"-i", "w /dev/stdout", "f3"}, seedTree: sedTree},
		{name: "sed -i -n 1p f3 f4", args: []string{"-i", "-n", "1p", "f3", "f4"}, seedTree: sedTree},
		{name: "sed -n -i $p f3 na", args: []string{"-n", "-i", "$p", "f3", "na"}, seedTree: sedTree},
		{name: "sed -i N;N;s/\\n/+/g f4 f3", args: []string{"-i", "N;N;s/\\n/+/g", "f4", "f3"}, seedTree: sedTree},
		{name: "sed -s -i p f3", args: []string{"-s", "-i", "p", "f3"}, seedTree: sedTree},
		{name: "sed -i -s p f3", args: []string{"-i", "-s", "p", "f3"}, seedTree: sedTree},
		{name: "sed -ni p f3", args: []string{"-ni", "p", "f3"}, seedTree: sedTree},
		{name: "sed -in p f3", args: []string{"-in", "p", "f3"}, seedTree: sedTree},
		{name: "sed -i $!d f3 empty na", args: []string{"-i", "$!d", "f3", "empty", "na"}, seedTree: sedTree},
		{name: "backup with * in a prefix", args: []string{"-iold_*", "s/^/X/", "sub/f"}, seedTree: sedTree},
		{name: "backup with * in a directory", args: []string{"--in-place=bak/*", "s/^/X/", "sub/f"}, seedTree: sedTree},
		{name: "backup with * before a suffix", args: []string{"-i*~", "s/^/X/", "sub/f"}, seedTree: sedTree},
		{name: "backup in a directory that is not there", args: []string{"-ip_*_s", "s/^/X/", "sub/f"}, seedTree: sedTree},
		{name: "backup of a bare name in no directory", args: []string{"--in-place=nodir/*", "s/^/X/", "f3"}, seedTree: sedTree},
		{name: "a read error keeps the output before it", args: []string{"w o", "f3", "d"}, seedTree: sedTree},
		{name: "a read error first, then a file", args: []string{"-n", "p;w o", "d", "f3"}, seedTree: sedTree},
		{name: "in place on a directory, then a file", args: []string{"-i", "s/1/X/", "d", "f3"}, seedTree: sedTree},
		{name: "a script error in place removes the temporary file", args: []string{"-i", "w o\ns//y/", "f3"}, seedTree: sedTree},
		{name: "r of a w file before its buffer is full", args: []string{"w o\nr o", "f3"}, seedTree: sedTree},
		{name: "e of a w file before its buffer is full", args: []string{"w o\n$e cat o", "f3"}, seedTree: sedTree},
		{name: "e of a w file with -u", args: []string{"-u", "w o\n2e cat o", "f3"}, seedTree: sedTree},
		{name: "e keeps the output of sed in its buffer", args: []string{"2e echo hi >&2", "f3"}, merged: true, seedTree: sedTree},
		{name: "w to a full device", args: []string{"w full"}, stdin: "a\nb\nc\n", seedTree: sedFullTree},
		{name: "w to a full device with -u", args: []string{"-u", "w full"}, stdin: "a\nb\nc\n", seedTree: sedFullTree},
		{name: "w to a full device and e", args: []string{"w full\n2e echo hi"}, stdin: "a\nb\nc\n", seedTree: sedFullTree},
		{name: "in place on a full device", args: []string{"-i", "s/a/b/", "full", "f3"}, seedTree: sedFullTree},
		{name: "p to a full stdout", args: []string{"p"}, stdin: "a\nb\n", stdout: stdoutFull},
		{name: "p to a full stdout with -u", args: []string{"-u", "p"}, stdin: "a\nb\n", stdout: stdoutFull},
		{name: "e to a full stdout", args: []string{"e echo hi"}, stdin: "a\n", stdout: stdoutFull},
		{name: "w /dev/stdout to a full stdout", args: []string{"-n", "w /dev/stdout"}, stdin: "a\n", stdout: stdoutFull},
	}
	// Past its first block, the error names the call of GNU sed that
	// filled the buffer of stdio: a line, a newline, a byte of l or a
	// block of 8192 bytes of r. = and F check for no error.
	seq := sedSeq(3000)
	long := strings.Repeat("x", 5000) + "\n" + strings.Repeat("y", 8192) + "\n" + seq
	for _, c := range []struct {
		in   string
		args []string
	}{
		{seq, []string{"p"}}, {seq, []string{"-n", "p"}}, {seq, []string{"s/1/xyz/g"}}, {seq, []string{"G"}},
		{seq, []string{"-n", "l"}}, {seq, []string{"-n", "l 3"}}, {seq, []string{"-n", "="}}, {seq, []string{"-n", "F"}},
		{seq, []string{"-n", "p;="}}, {seq, []string{"-n", "=;p"}}, {seq, []string{"-n", "i\\\nabc"}}, {seq, []string{"-n", "a\\\nabc"}},
		{seq, []string{"-n", "w /dev/stdout"}}, {seq, []string{"-z", "p"}}, {seq, []string{"n;d"}}, {seq, []string{"q5"}},
		{long, []string{"p"}}, {long, []string{"-n", "$p"}}, {"a\nb", []string{"p"}},
		{"1\n2\n", []string{"r big"}}, {"1\n", []string{"R big"}}, {seq, []string{"-n", "e echo hi"}},
	} {
		cases = append(cases, invocation{name: "full stdout " + strings.Join(c.args, " ") + " " + strconv.Itoa(len(c.in)), args: c.args, stdin: c.in, stdout: stdoutFull, seedTree: sedTree})
	}
	return cases
}

// sedSeq is the output of seq n.
func sedSeq(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString(strconv.Itoa(i))
		b.WriteByte('\n')
	}
	return b.String()
}

// sedBigCases: Large inputs: lines across the read buffer, long lines and long files.
func sedBigCases() []invocation {
	return []invocation{
		{name: "line count of a big file", args: []string{"-n", "$=", "big"}, seedTree: sedBigTree},
		{name: "substitution over a big file", args: []string{"s/foo/bar/g", "big"}, seedTree: sedBigTree},
		{name: "address over a big file", args: []string{"-n", "/9999/p", "big"}, seedTree: sedBigTree},
		{name: "range then quit in a big file", args: []string{"-n", "30000,30005p;30005q", "big"}, seedTree: sedBigTree},
		{name: "pairs of lines in a big file", args: []string{"$!N;s/\\n/ /", "big"}, seedTree: sedBigTree},
		{name: "r of a w file after many blocks", args: []string{"-n", "w o\n1000r o\n1000q", "big"}, seedTree: sedBigTree},
		{name: "r of a w file after a long line", args: []string{"-n", "w o\n2r o", "long"}, seedTree: sedBigTree},
		{name: "r of a w file after a long line and a short one", args: []string{"-n", "w o\n3r o", "long"}, seedTree: sedBigTree},
		{name: "r of the w file of s", args: []string{"-n", "s/foo/&/w o\n500r o\n500q", "big"}, seedTree: sedBigTree},
		{name: "list of a long line", args: []string{"-n", "l 50", "long"}, seedTree: sedBigTree},
		{name: "a long match", args: []string{"s/x*/<&>/", "long"}, seedTree: sedBigTree},
		{name: "the last line of a long file without a newline", args: []string{"-n", "$p", "long"}, seedTree: sedBigTree},
		{name: "lines that fill the read buffer exactly", args: []string{"=", "exact"}, seedTree: sedBigTree},
		{name: "line count over two files at a buffer edge", args: []string{"-n", "$=", "exact", "exact"}, seedTree: sedBigTree},
		{name: "separate line counts", args: []string{"-s", "-n", "$=", "exact", "big"}, seedTree: sedBigTree},
		{name: "translate a big file", args: []string{"y/abcdefghij/ABCDEFGHIJ/", "big"}, seedTree: sedBigTree},
		{name: "null data over a big file", args: []string{"-z", "s/\\n/|/g", "big"}, seedTree: sedBigTree},
		{name: "empty regex reuse over a big file", args: []string{"-n", "/^line 5/{s//LINE 5/;p}", "big"}, seedTree: sedBigTree},
		{name: "groups over a big file", args: []string{"-E", "s/([a-z]+) ([0-9]+)/\\2 \\1/", "big"}, seedTree: sedBigTree},
		{name: "unbuffered", args: []string{"-u", "-n", "1,3p", "big"}, seedTree: sedBigTree},
		{name: "last line of a big file by groups", args: []string{":a;N;$!ba;s/\\(.*\\)\\n\\(.*\\)$/\\2/", "big"}, seedTree: sedBigTree},
		{name: "no match of groups that read to the end", args: []string{":a;N;$!ba;s/\\(.*\\)\\n\\(.\\)$/\\2/", "big"}, seedTree: sedBigTree},
	}
}
