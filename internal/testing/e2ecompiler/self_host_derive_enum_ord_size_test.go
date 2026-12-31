package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// An arm for each pair of variants makes the compile of a large enum slow. The
// score of a function counts its arms.
const deriveEnumOrdSizeSrc = `import "./lexer";
import "./lint";
import "./parser";

function arms(variants: i32): i32 {
  let src = "import \"core/cmp\";\n@derive(cmp.Eq, cmp.Ord)\nenum E {\n";
  for i in 0..variants {
    src = src + "  V" + i.to_string() + (if i % 2 == 0 { "" } else { "(i32)" }) + ",\n";
  }
  let m = parser.parse_module(lexer.tokenize(src + "}\n"));
  for fd in m.funcs {
    if fd.name == "cmp" && fd.receiver_type == "E" {
      return lint.score(fd);
    }
  }
  return -1;
}

function main(): i32 {
  let small = arms(40);
  let large = arms(80);
  print(f"{small} {large}");
  return if small > 0 && large <= 2 * small { 0 } else { 1 };
}
`

func TestSelfHostDeriveEnumOrdIsLinear(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/lint_ratchet_run.fern")
	if err := os.WriteFile(filepath.Join(dir, "ord_size.fern"), []byte(deriveEnumOrdSizeSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "ord_size.fern", "ord_size")
	if out, err := runX86_64Bin(runner, bin).CombinedOutput(); err != nil {
		t.Fatalf("the arms of a derived enum order do not grow in line with the variants: %v\n%s", err, out)
	}
}
