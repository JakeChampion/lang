package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// An entry-module function with the name of a builtin shadows it, as a
// function of an imported module does (#14244). The calls, the recursion and
// the lambda reach the program's own env.
const entryShadowSrc = `function env(x: i32): i32 {
  if (x > 0) {
    return env(x - 1) + 2;
  }
  return 1;
}

function main(): i32 {
  let f = (n: i32): i32 => env(n);
  let xs: i32[] = [f(3), env(2)];
  if (xs[0] != 7 || xs[1] != 5) {
    return 1;
  }
  print("ok " + xs.len().to_string());
  return 0;
}
`

func TestSelfHostEntryFunctionShadowsABuiltin(t *testing.T) {
	selfHostRunOnEveryTarget(t, entryShadowSrc)
}

func TestInterpEntryFunctionShadowsABuiltin(t *testing.T) {
	if out, code := e2eharness.RunInterp(t, entryShadowSrc); code != 0 || out != "ok 2\n" {
		t.Fatalf("exit %d, output %q", code, out)
	}
}

// The shadow is applied where the program is bundled, so both checkers run
// through their command lines here, not through the codes harness.
func TestEntryShadowDiagnostics(t *testing.T) {
	h := selfHostCLIForHost(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	const env = "function env(x: i32): i32 { return x; }\n"
	cases := []struct {
		name, src, module, want string
	}{
		{"shadow", env + "function main(): i32 { return env(0); }\n", "", ""},
		{"call-names-the-function", env + "function main(): i32 { return env(\"a\"); }\n", "", `error[E038]: argument 1 to "env": expected i32, got string`},
		{"redeclared", env + env + "function main(): i32 { return env(0); }\n", "", `error[E006]: function "env" redeclared`},
		{"beside-a-module-env", "import \"./m\";\n" + env + "function main(): i32 { return env(m.env(1)); }\n", "pub function env(x: i32): i32 { return x + 1; }\n", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "main.fern")
			if err := os.WriteFile(path, []byte(c.src), 0o644); err != nil {
				t.Fatal(err)
			}
			if c.module != "" {
				if err := os.WriteFile(filepath.Join(dir, "m.fern"), []byte(c.module), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for _, run := range [][]string{{h.cli, "-check", path, h.stdlib}, {oracle, "-check", path}} {
				out, err := exec.Command(run[0], run[1:]...).CombinedOutput()
				if c.want == "" && err != nil || c.want != "" && !strings.Contains(string(out), c.want) {
					t.Fatalf("%s -check: err=%v, want %q\n%s", filepath.Base(run[0]), err, c.want, out)
				}
			}
		})
	}
}

// A function with the name of a variant hides the constructor in the calls of
// its own module only. A pattern and the code of other modules keep the
// variant.
func TestFunctionWithTheNameOfAVariant(t *testing.T) {
	h := selfHostCLIForHost(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	const half = `pub function half(n: i32): Result[i32, string] {
  if (n % 2 == 1) { return Err("odd"); }
  return Ok(n / 2);
}
`
	const box = `pub enum Box { Packed(i32), Empty }
pub function packed(n: i32): Box { return Packed(n); }
`
	const packed = "function Packed(n: i32): i32 { return n + 1; }\n"
	cases := []struct{ name, src, module, other string }{
		{"ok-of-the-entry", `import "./m";
function Ok(n: i32): i32 { return n + 1; }
function main(): i32 {
  return match (m.half(8)) { Ok(v) => v + Ok(1), Err(_) => 99 } - 6;
}
`, half, ""},
		{"every-constructor-of-the-entry", `import "./m";
function Err(s: string): string { return s + "!"; }
function Some(n: i32): i32 { return n * 2; }
function None(): i32 { return 3; }
function main(): i32 {
  let k = match (m.half(7)) { Ok(v) => v, Err(e) => e.len() };
  let o: Option[i32] = Option.Some(k);
  let n = match (o) { Some(v) => v, None => 50 };
  return n + Some(2) + None() + Err("a").len() - 12;
}
`, half, ""},
		{"ok-of-a-module", `import "./m";
function main(): i32 { return m.run(Ok(4)) - 6; }
`, `function Ok(n: i32): i32 { return n + 1; }
pub function run(r: Result[i32, string]): i32 { return match (r) { Ok(v) => v + Ok(1), Err(_) => 9 }; }
`, ""},
		{"imported-variant-in-the-entry", `import "./other";
` + packed + `function main(): i32 { return match (other.packed(4)) { Packed(v) => v + Packed(1), Empty => 9 } - 6; }
`, "", box},
		{"imported-variant-in-a-module", `import "./m";
import "./other";
function main(): i32 { return m.run(other.packed(4)) - 6; }
`, `import "./other";
` + packed + `pub function run(b: other.Box): i32 { return match (b) { Packed(v) => v + Packed(1), Empty => 9 }; }
`, box},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, src := range map[string]string{"main": c.src, "m": c.module, "other": c.other} {
				if src == "" {
					continue
				}
				if err := os.WriteFile(filepath.Join(dir, name+".fern"), []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(dir, "main.fern")
			for _, run := range [][]string{{h.cli, "-interp", path, h.stdlib}, {oracle, "-interp", path}} {
				if out, err := exec.Command(run[0], run[1:]...).CombinedOutput(); err != nil {
					t.Errorf("%s -interp: %v\n%s", filepath.Base(run[0]), err, out)
				}
			}
			bin := filepath.Join(dir, "main")
			if out, err := exec.Command(h.cli, "-o", bin, path, h.stdlib).CombinedOutput(); err != nil {
				t.Fatalf("build: %v\n%s", err, out)
			}
			if out, err := exec.Command(bin).CombinedOutput(); err != nil {
				t.Errorf("run: %v\n%s", err, out)
			}
		})
	}
}
