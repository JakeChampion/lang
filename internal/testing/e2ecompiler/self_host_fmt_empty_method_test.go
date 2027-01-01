package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const emptyMethodMain = `import "core/mem";

struct Hold { n: i32 }

trait Rest {
  function (self: Self) rest(): ();
  function (self: Self) noted(): ();
}

impl mem.Drop for Hold {
  function (self: Hold) drop(): () {
  }
}

impl Rest for Hold {
  function (self: Hold) rest(): () {
  }

  function (self: Hold) noted(): () {
    // A body that holds only a comment.
  }
}

function main(): i32 {
  let h = Hold { n: 1 };
  h.rest();
  h.noted();
  h.n
}
`

const emptyMethodWant = `import "core/mem";

struct Hold { n: i32 }

trait Rest {
  function (self: Self) rest(): ();
  function (self: Self) noted(): ();
}

impl mem.Drop for Hold {
  function (self: Hold) drop(): () {}
}

impl Rest for Hold {
  function (self: Hold) rest(): () {}

  function (self: Hold) noted(): () {
    // A body that holds only a comment.
  }
}

function main(): i32 {
  let h = Hold { n: 1 };
  h.rest();
  h.noted();
  h.n
}
`

// The two formatters print a method that has no statements with an empty
// body, because a method of an impl block cannot omit its body.
func TestSelfHostFmtEmptyMethod(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(emptyMethodMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, bin := range map[string]string{"compiler": buildSelfHostCLI(t).bin, "oracle": buildLangBinForInterp(t)} {
		out, err := exec.Command(bin, "-fmt", src).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		if string(out) != emptyMethodWant {
			t.Errorf("%s: got\n%s\nwant\n%s", name, out, emptyMethodWant)
		}
	}
}
