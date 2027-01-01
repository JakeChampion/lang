package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const emptyMethodBodyMain = `import "core/mem";

struct Hold { n: i32 }

impl mem.Drop for Hold {
  function (self: Hold) drop(): () {
  }
}

trait Mark {
  function (self: Self) mark(): ();
}

impl Mark for Hold {
  function (self: Hold) mark(): () { }
}

function main(): i32 {
  let h = Hold { n: 1 };
  h.mark();
  h.n
}
`

const emptyMethodBodyWant = `import "core/mem";

struct Hold { n: i32 }

impl mem.Drop for Hold {
  function (self: Hold) drop(): () {}
}

trait Mark {
  function (self: Self) mark(): ();
}

impl Mark for Hold {
  function (self: Hold) mark(): () {}
}

function main(): i32 {
  let h = Hold { n: 1 };
  h.mark();
  h.n
}
`

// The two formatters keep the empty body of a method of an impl block. A
// method of a trait that has no body keeps its `;`.
func TestSelfHostFmtEmptyMethodBody(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(emptyMethodBodyMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, bin := range map[string]string{"compiler": buildSelfHostCLI(t).bin, "oracle": buildLangBinForInterp(t)} {
		out, err := exec.Command(bin, "-fmt", src).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		if string(out) != emptyMethodBodyWant {
			t.Errorf("%s: got\n%s\nwant\n%s", name, out, emptyMethodBodyWant)
		}
	}
}
