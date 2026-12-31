package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const emptyStructMain = `struct Empty {  }

struct One { e: Empty }

function main(): i32 {
  let e = Empty {  };
  let o = One { e: Empty { } };
  let c = One { ...o };
  0
}
`

const emptyStructWant = `struct Empty {}

struct One { e: Empty }

function main(): i32 {
  let e = Empty {};
  let o = One { e: Empty {} };
  let c = One { ...o };
  0
}
`

// The two formatters print a struct that has no fields as a closed pair of
// braces, in a declaration and in a literal.
func TestSelfHostFmtEmptyStruct(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(emptyStructMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, bin := range map[string]string{"compiler": buildSelfHostCLI(t).bin, "oracle": buildLangBinForInterp(t)} {
		out, err := exec.Command(bin, "-fmt", src).Output()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if string(out) != emptyStructWant {
			t.Errorf("%s: got\n%s\nwant\n%s", name, out, emptyStructWant)
		}
	}
}
