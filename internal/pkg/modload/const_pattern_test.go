package modload_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/check/constfold"
	"github.com/jakechampion/lang/internal/oracle/interp"
	"github.com/jakechampion/lang/internal/pkg/modload"
)

const constPatternLib = `pub const ONE: i32 = 1;
pub const TWO: i32 = 2;
const HIDDEN: i32 = 9;
pub enum Colour { Red, Green }
`

const constPatternMid = `pub use "./k".{TWO};
`

func runConstPattern(t *testing.T, main string) (int, error) {
	t.Helper()
	dir := writeFiles(t, map[string]string{"k.fern": constPatternLib, "mid.fern": constPatternMid, "main.fern": main})
	prog, _, err := modload.Load(filepath.Join(dir, "main.fern"))
	if err != nil {
		return 0, err
	}
	if err := constfold.Fold(prog, nil); err != nil {
		return 0, err
	}
	if _, err := checker.Check(prog); err != nil {
		return 0, err
	}
	i := interp.New()
	for _, ed := range prog.Enums {
		i.RegisterEnum(ed)
	}
	for _, fn := range prog.Funcs {
		i.Register(fn)
	}
	v, err := i.CallByName("main", nil)
	if err != nil {
		t.Fatalf("interp: %v", err)
	}
	n, ok := v.(interp.Number)
	if !ok {
		t.Fatalf("main returned %T, want a number", v)
	}
	return int(n), nil
}

// A pattern `m.NAME` is a literal of the constant NAME of the module m.
func TestPatternNamesImportedConst(t *testing.T) {
	for _, test := range []struct {
		name, body string
		want       int
	}{
		{"statement arm", `function f(n: i32): i32 { match (n) { k.ONE => { return 10; }, k.TWO => { return 20; }, _ => { return 0; } } }
function main(): i32 { return f(1) + f(2) + f(3); }`, 30},
		{"expression arm", `function f(n: i32): i32 { return match (n) { k.ONE | k.TWO => 5, _ => 0 }; }
function main(): i32 { return f(1) + f(2) + f(3); }`, 10},
		{"payload", `function f(o: Option[i32]): i32 { return match (o) { Some(k.TWO) => 7, Some(n) => n, None => 0 }; }
function main(): i32 { return f(Some(2)) + f(Some(1)) + f(None); }`, 8},
		{"tuple element", `function f(p: (i32, i32)): i32 { return match (p) { (k.ONE, k.TWO) => 3, (k.ONE, _) => 2, _ => 0 }; }
function main(): i32 { return f((1, 2)) + f((1, 9)) + f((0, 2)); }`, 5},
		{"range", `function f(n: i32): i32 { return match (n) { k.ONE..=k.TWO => 1, _ => 0 }; }
function main(): i32 { return f(0) + f(1) + f(2) + f(3); }`, 2},
		{"if let", `function f(n: i32): i32 { if let k.TWO = n { return 4; } return 0; }
function main(): i32 { return f(2) + f(1); }`, 4},
		{"exported again", `import "./mid";
function f(n: i32): i32 { return match (n) { mid.TWO => 6, _ => 0 }; }
function main(): i32 { return f(2) + f(1); }`, 6},
		{"a variant keeps its meaning", `function f(c: k.Colour): i32 { return match (c) { k.Red => 1, k.Green => 2 }; }
function main(): i32 { return f(k.Red) + f(k.Green); }`, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := runConstPattern(t, `import "./k";`+"\n"+test.body)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Errorf("main() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestPatternCannotNameAPrivateConst(t *testing.T) {
	_, err := runConstPattern(t, `import "./k";
function f(n: i32): i32 { return match (n) { k.HIDDEN => 1, _ => 0 }; }
function main(): i32 { return f(9); }`)
	if err == nil || !strings.Contains(err.Error(), "k.HIDDEN is not exported") {
		t.Fatalf("private const in a pattern: got %v", err)
	}
}

func TestPatternNameThatIsNoConst(t *testing.T) {
	_, err := runConstPattern(t, `import "./k";
function f(n: i32): i32 { return match (n) { k.NOPE => 1, _ => 0 }; }
function main(): i32 { return f(9); }`)
	if err == nil || !strings.Contains(err.Error(), "`k.NOPE` names no constant") {
		t.Fatalf("unknown name in a pattern: got %v", err)
	}
}
