package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const wasmReachSrc = `import "core/map";
import "std/option";
trait Shape { function (self: Self) area(): i32; }
struct Square { side: i32 }
struct Strip { length: i32 }
impl Shape for Square { function (self: Self) area(): i32 { self.side * self.side } }
impl Shape for Strip { function (self: Self) area(): i32 { self.length } }
@noinline function total(shapes: dyn Shape[]): i32 {
  let sum = 0;
  for s in shapes {
    sum += s.area();
  }
  sum
}
@noinline function adder(n: i32): (i32) => i32 { (x: i32): i32 => x + n }
@noinline function even(n: i32): bool { if n == 0 { true } else { odd(n - 1) } }
@noinline function odd(n: i32): bool { if n == 0 { false } else { even(n - 1) } }
function main(): i32 {
  let m: Map[string, i32] = map_new(4);
  m = m.insert("a", total([Square { side: 3 }, Strip { length: 4 }]));
  let n = m.get("a").unwrap_or(0);
  if even(100000) { adder(n)(29) } else { 1 }
}
`

var (
	watFunc = regexp.MustCompile(`^  \(func \$(\S+)`)
	watRef  = regexp.MustCompile(`\$([^\s()]+)`)
	watCall = regexp.MustCompile(`call \$([^\s()]+)`)
)

// Each function of a module is one that an export, the table, or a function
// that one of these reaches, refers to.
func TestSelfHostWasmModulesHaveNoUnreachedFunction(t *testing.T) {
	requireWasmTools(t)
	cli := e2eharness.ShippedFern(t)
	dir := t.TempDir()
	for name, want := range map[string]struct {
		src  string
		code int
	}{
		"empty": {"function main(): i32 { 7 }\n", 7},
		"calls": {wasmReachSrc, 42},
	} {
		t.Run(name, func(t *testing.T) {
			src, out := filepath.Join(dir, name+".fern"), filepath.Join(dir, name+".wasm")
			if err := os.WriteFile(src, []byte(want.src), 0o644); err != nil {
				t.Fatal(err)
			}
			if msg, err := exec.Command(cli, "-g", "-target", "wasm32-wasi", "-emit", "core-module", "-o", out, src).CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, msg)
			}
			text, err := exec.Command("wasm-tools", "print", out).Output()
			if err != nil {
				t.Fatal(err)
			}
			refs := map[string][]string{}
			var work []string
			in := ""
			for _, line := range strings.Split(string(text), "\n") {
				if strings.HasPrefix(line, "  (") {
					in = ""
				}
				if m := watFunc.FindStringSubmatch(line); m != nil {
					in = m[1]
					refs[in] = []string{}
				}
				pattern := watCall
				if in == "" {
					pattern = watRef
				}
				for _, m := range pattern.FindAllStringSubmatch(line, -1) {
					if in == "" {
						work = append(work, m[1])
					} else {
						refs[in] = append(refs[in], m[1])
					}
				}
			}
			if _, ok := refs["main"]; !ok {
				t.Fatalf("no function main in the module:\n%s", text)
			}
			reached := map[string]bool{}
			for len(work) > 0 {
				f := work[len(work)-1]
				work = work[:len(work)-1]
				if !reached[f] {
					reached[f] = true
					work = append(work, refs[f]...)
				}
			}
			for f := range refs {
				if !reached[f] {
					t.Errorf("nothing refers to the function %s", f)
				}
			}
			cmd := exec.Command("wasmtime", "run", out)
			if msg, _ := cmd.CombinedOutput(); cmd.ProcessState.ExitCode() != want.code {
				t.Errorf("exit %d, want %d\n%s", cmd.ProcessState.ExitCode(), want.code, msg)
			}
		})
	}
}
