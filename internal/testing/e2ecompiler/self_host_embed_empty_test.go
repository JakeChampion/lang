package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const embedEmptyGenerics = `function wrap[T](xs: T[]): T[] { xs }
function first[T](xs: T[], d: T): T { d }
struct Box[T] { xs: T[] }
struct Held { xs: i32[] }
`

// Each program reads the assets of a directory that has no file. want is the
// diagnostic that the two checkers give, with its position.
var embedEmptyCases = []struct{ name, body, want string }{
	{"an argument", "function numbers(xs: [i32]): i32 { xs.len() }\nfunction main(): i32 { numbers(__fern_assets()) }\n",
		`6:45 E038 argument 1 to "numbers": expected [i32], got (string, string)[]`},
	{"a declared local", "function main(): i32 { let xs: i32[] = __fern_assets(); xs.len() }\n",
		`5:24 E003 variable "xs": expected i32[], got (string, string)[]`},
	{"an assignment", "function main(): i32 { let xs: i32[] = [1]; xs = __fern_assets(); xs.len() }\n",
		`5:48 E003 variable "xs": expected i32[], got (string, string)[]`},
	{"a tuple", "function main(): i32 { let t: (i32[], i32) = (__fern_assets(), 1); t.1 }\n",
		`5:24 E003 variable "t": expected (i32[], i32), got ((string, string)[], i32)`},
	{"a payload", "function main(): i32 { let o: Option[i32[]] = Some(__fern_assets()); 0 }\n",
		`5:24 E003 variable "o": expected Option[i32[]], got Option[(string, string)[]]`},
	{"a struct field", "function main(): i32 { let s = Held { xs: __fern_assets() }; s.xs.len() }\n",
		`5:56 E043 field "xs": expected i32[], got (string, string)[]`},
	{"a join", "function main(): i32 { let c = true; let xs = if c { [1, 2] } else { __fern_assets() }; xs.len() }\n",
		`5:47 E031 if-expression branches differ: i32[] vs (string, string)[]`},
	{"a returned value", "function f(): i32[] { __fern_assets() }\nfunction main(): i32 { f().len() }\n",
		`5:36 E002 return value: expected i32[], got (string, string)[]`},
	{"an element", "function main(): i32 { let xs: i32[][] = [[], __fern_assets()]; xs.len() }\n",
		`5:24 E003 variable "xs": expected i32[][], got (string, string)[][]`},
	{"the bytes form", "function main(): i32 { let xs: (string, string)[] = __fern_assets_bytes(); xs.len() }\n",
		`5:24 E003 variable "xs": expected (string, string)[], got (string, u8[])[]`},
	{"a generic call that a second argument refuses", "function main(): i32 { first(__fern_assets(), 1); 0 }\n",
		`5:47 E038 argument 2 to "first": expected (string, string), got i32`},
	{"the result of a generic call", "function main(): i32 { let a = wrap(__fern_assets()); let c: i32[] = a; 0 }\n",
		`5:55 E003 variable "c": expected i32[], got (string, string)[]`},
	{"a generic struct", "function main(): i32 { let b = Box { xs: __fern_assets() }; let d: Box[i32] = b; 0 }\n",
		`5:61 E003 variable "d": expected Box[i32], got Box[(string, string)]`},
	{"a const", "const FILES: i32[] = __fern_assets();\nfunction main(): i32 { FILES.len() }\n",
		`5:1 E002 const FILES: expected i32[], got (string, string)[]`},
	{"a const of the type of the assets", "const FILES: (string, string)[] = __fern_assets();\nconst RAW: (string, u8[])[] = __fern_assets_bytes();\nfunction main(): i32 { FILES.len() + RAW.len() }\n", ""},
	{"the types of the assets", "function main(): i32 { let xs: (string, string)[] = __fern_assets(); let ys: (string, u8[])[] = __fern_assets_bytes(); let a = wrap(__fern_assets()); let b = [__fern_assets(), []]; let c = [[], __fern_assets()]; xs.len() + ys.len() + a.len() + b.len() + c.len() }\n",
		""},
}

// The assets of an empty directory keep their element type (#22109).
func TestSelfHostEmbedEmptyDirectoryKeepsTheElementType(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	empty := t.TempDir()
	for _, tc := range embedEmptyCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(p, []byte(embedEmptyGenerics+tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			goDiags := strings.Join(checkDiags(t, exec.Command(oracle, "-check", "-embed", empty, p)), "\n")
			shDiags := strings.Join(checkDiags(t, exec.Command(cli, "-check", "-embed", empty, p, root)), "\n")
			if goDiags != shDiags {
				t.Errorf("diagnostics differ\n--- Go ---\n%s\n--- self-host ---\n%s", goDiags, shDiags)
			}
			if shDiags != tc.want {
				t.Errorf("self-host diagnostics\n%s\nwant\n%s", shDiags, tc.want)
			}
		})
	}
}

const embedEmptyRunSource = `const ALL: (string, string)[] = __fern_assets();

const RAW: (string, u8[])[] = __fern_assets_bytes();

function count(xs: [(string, string)]): i32 {
  xs.len()
}

function wrap[T](xs: T[]): T[] {
  xs
}

function main(): i32 {
  let xs = __fern_assets();
  if xs.len() != 0 || count(__fern_assets()) != 0 || wrap(__fern_assets()).len() != 0 {
    return 1;
  }
  let ys = xs.append(("a", "b"));
  if ys.len() != 1 || ys[0].1 != "b" || xs.len() != 0 {
    return 2;
  }
  let n = 0;
  for (k, v) in __fern_assets() {
    n += k.len() + v.len();
  }
  for (k, v) in __fern_assets_bytes().append(("k", [1u8, 2u8])) {
    n += k.len() + v.len();
  }
  if n != 3 {
    return 3;
  }
  let nested = [__fern_assets(), [], [("c", "d")]];
  if nested.len() != 3 || nested[2][0].0 != "c" {
    return 4;
  }
  let joined = if n > 5 { [] } else { __fern_assets() };
  if joined.len() != 0 {
    return 5;
  }
  if ALL.len() != 0 || RAW.len() != 0 || ALL.append(("e", "f"))[0].0 != "e" || count(ALL) != 0 {
    return 6;
  }
  0
}
`

func TestSelfHostEmbedEmptyDirectoryEveryTarget(t *testing.T) {
	cli := buildSelfHostCLI(t)
	cli.flags = []string{"-embed", t.TempDir()}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, embedEmptyRunSource, target, "FERN_STRICT_IR=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("exit = %d, want 0. The code is the check of embedEmptyRunSource that failed.\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}
