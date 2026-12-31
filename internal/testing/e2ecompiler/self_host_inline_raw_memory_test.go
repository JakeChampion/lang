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

// Each accessor has more than two callers and reads its address from a record
// of numbers. counted stores a number that it loaded.
const inlineRawMemoryProgram = `struct Block { p: usize }
function get(g: Block, word: i32): i32 { unsafe { return __load_i32(g.p + (word * 4) as usize); } }
function set(g: Block, word: i32, v: i32): () { unsafe { __store_i32(g.p + (word * 4) as usize, v); } }
function byte(g: Block, at: i32): i32 { unsafe { return __load_u8(g.p + at as usize) as i32; } }
function set_byte(g: Block, at: i32, v: i32): () { unsafe { __store_u8(g.p + at as usize, v & 255); } }
function wide(g: Block, at: i32, v: i64): () { unsafe { __store_i64(g.p + at as usize, v); } }
@noinline function cleared(g: Block, n: i32): () {
  for k in 0..n { set(g, k, 0); }
  set(g, 1, 5);
  set(g, 2, 6);
  wide(g, 32, 4294967298i64);
  wide(g, 40, 1i64);
  wide(g, 48, 2i64);
}
@noinline function counted(g: Block, n: i32): () {
  for k in 0..n {
    set(g, 0, get(g, 0) + get(g, 1));
    set_byte(g, 12 + (k & 3), byte(g, 12 + (k & 3)) + k);
  }
  set_byte(g, 16, 7);
  set_byte(g, 17, 300);
}
@noinline function total(g: Block): i32 {
  get(g, 0) + get(g, 2) + get(g, 8) + get(g, 9) + get(g, 10) + get(g, 12) + byte(g, 12) + byte(g, 13) + byte(g, 16) + byte(g, 17)
}
function main(): i32 {
  unsafe {
    let g = Block { p: __alloc(400) };
    cleared(g, 100);
    counted(g, 8);
    let t = total(g);
    if t != 40 + 6 + 2 + 1 + 1 + 2 + 4 + 6 + 7 + 44 { return 1; }
  }
  print("ok");
  return 0;
}
`

// A leaf that loads or stores a number at an address goes into each caller
// in the first inliner, which has no limit on the growth of the program.
func TestSelfHostInlineRawMemory(t *testing.T) {
	h := selfHostCLIForHost(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(inlineRawMemoryProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	accessor := regexp.MustCompile(`= call (get|set|byte|set_byte|wide) `)
	for _, name := range []string{"cleared", "counted", "total"} {
		cmd := exec.Command(h.cli, "-O", "-target", "x86-64-linux", "-o", filepath.Join(t.TempDir(), "out"), src, h.stdlib)
		cmd.Env = append(os.Environ(), "FERN_DEBUG_SEM_DUMP="+name)
		dump, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, dump)
		}
		if !strings.Contains(string(dump), "func "+name+" {") {
			t.Fatalf("no dump of %s:\n%s", name, dump)
		}
		if got := accessor.FindString(string(dump)); got != "" {
			t.Errorf("%s has the call %q:\n%s", name, got, dump)
		}
	}
	for _, target := range selfHostFusionTargets {
		bin := e2eharness.CompileSelfHostSource(t, target, inlineRawMemoryProgram, nil)
		if out, err := runScaleTarget(t, target, bin).CombinedOutput(); err != nil || !strings.HasPrefix(string(out), "ok") {
			t.Errorf("%s: %v:\n%s", target, err, out)
		}
	}
}
