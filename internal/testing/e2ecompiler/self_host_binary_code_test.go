package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// binary_code finds the code of an operator from its length and bytes. Each
// spelling of binary_text must give its own code back, and a string that is
// not an operator must give 0.
func TestSelfHostBinaryCodeOfEachOperator(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := fullSelfHostProject(t)
	if err := os.WriteFile(filepath.Join(dir, "binary_code.fern"), []byte(binaryCodeDriver), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "binary_code.fern", "binary_code")
	if out, err := runX86_64Bin(runner, bin).CombinedOutput(); err != nil {
		t.Fatalf("binary_code: %v\n%s", err, out)
	}
}

const binaryCodeDriver = `import "./ast";

function main(): i32 {
  for code in 1..=ast.OP_CHECKED_SHR {
    let op = ast.binary_text(code);
    if (ast.binary_code(op) != code) {
      eprint("binary_code(" + op + ") is not its code");
      return 1;
    }
  }
  let others = ["", "=", "!", "?", "&|", "|?", "!!", "=!", ">=?", ">>|", "&&?", "<<<", "+++", "<<|?", "a", "ab"];
  for op in others {
    if (ast.binary_code(op) != 0) {
      eprint("binary_code(" + op + ") is not 0");
      return 2;
    }
  }
  return 0;
}
`
