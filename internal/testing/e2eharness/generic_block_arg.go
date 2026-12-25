package e2eharness

import (
	"os"
	"path/filepath"
	"testing"
)

// GenericBlockArgProgram passes an `if` value, a `match` value and a block
// value to a generic call. Only the result type of the outer call gives the
// type argument of the generic calls in each value. A return in a block
// leaves the function, so the result type of the function gives its type
// argument.
const GenericBlockArgProgram = `struct El[M] { n: i32 }
function column[M](kids: El[M][]): El[M] { return El { n: kids.len() as i32 * 10 + kids[0].n }; }
function one[M](kid: El[M]): El[M] { return El { n: kid.n + 100 }; }
function leaf[M](s: string): El[M] { return El { n: s.len() }; }
enum Msg { A, B }
enum Other { C }
function count(e: El[Other]): i32 { return e.n; }

function by_if(c: i32): El[Msg] { return one(if (c == 0) { leaf("a") } else { leaf("bb") }); }
function by_match(c: i32): El[Msg] { return one(match (c) { 0 => leaf("a"), 1 => leaf("bb"), _ => leaf("ccc") }); }
function by_block(c: i32): El[Msg] {
    return one({
        let s = if (c == 0) { "a" } else { "bbbb" };
        leaf(s)
    });
}
function in_array(c: i32): El[Msg] { return column([if (c == 0) { leaf("a") } else { leaf("bb") }, leaf("z")]); }
function nested(c: i32): El[Msg] {
    return one(if (c == 0) { leaf("a") } else { one(match (c) { 1 => leaf("bb"), _ => leaf("ccc") }) });
}
function by_loop(c: i32): El[Msg] {
    return one({
        for i in 0..c {
            if (i == 2) { return leaf("found"); }
        }
        leaf("no")
    });
}
function early_block(c: i32): El[Msg] {
    let k: El[Other] = {
        if (c == 0) { return leaf("early"); }
        leaf("no")
    };
    return El { n: k.n + 50 };
}
function early_if(c: i32): El[Msg] {
    let k: El[Other] = if (c == 0) { return leaf("early"); } else { leaf("no") };
    return El { n: k.n + 50 };
}
function early_match(c: i32): El[Msg] {
    let k: El[Other] = match (c) { 0 => { return leaf("early"); }, _ => leaf("no") };
    return El { n: k.n + 50 };
}
function early_arg(c: i32): El[Msg] {
    let n = count({
        if (c == 0) { return leaf("early"); }
        leaf("no")
    });
    return El { n: n + 50 };
}

function main(): i32 {
    if (by_if(0).n != 101 || by_if(5).n != 102) { return 1; }
    if (by_match(0).n != 101 || by_match(1).n != 102 || by_match(9).n != 103) { return 2; }
    if (by_block(0).n != 101 || by_block(1).n != 104) { return 3; }
    if (in_array(0).n != 21 || in_array(1).n != 22) { return 4; }
    if (nested(0).n != 101 || nested(1).n != 202 || nested(2).n != 203) { return 5; }
    // The return in the loop leaves by_loop, so one() does not add 100.
    if (by_loop(1).n != 102 || by_loop(4).n != 5) { return 6; }
    if (early_block(0).n != 5 || early_block(1).n != 52) { return 7; }
    if (early_if(0).n != 5 || early_if(1).n != 52) { return 8; }
    if (early_match(0).n != 5 || early_match(1).n != 52) { return 9; }
    if (early_arg(0).n != 5 || early_arg(1).n != 52) { return 10; }
    return 0;
}
`

func WriteGenericBlockArgProgram(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(GenericBlockArgProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
