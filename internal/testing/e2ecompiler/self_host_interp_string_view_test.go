package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// Each use of the view that `as_bytes` gives of a string: a read, a slice, a
// loop, a view parameter, a builtin, and a copy that the program changes.
const interpStringViewSrc = `import "std/hex";
import "std/string";

struct Holder { text: string, start: i32 }

function (h: Holder) at(i: i32): u8 {
  let bytes = h.text.as_bytes();
  return bytes[h.start + i];
}

function total(b: [u8]): i32 {
  let sum = 0;
  for x in b {
    sum += x as i32;
  }
  return sum;
}

function main(): i32 {
  let text = "fern scan";
  let view = text.as_bytes();
  if (view.len() != 9 || view[0] != 102 || view[8] != 110) { return 1; }
  let part = view[5:9];
  if (part.len() != 4 || part[0] != 115 || part[3] != 110) { return 2; }
  let sum = 0;
  for b in view { sum += b as i32; }
  if (sum != 880 || total(view) != 880 || total(part) != 421) { return 3; }
  let own: u8[] = [];
  own = own.concat(view);
  own = own.with(0, 70u8).append(33u8);
  if (own.len() != 10 || own[0] != 70 || view[0] != 102 || text != "fern scan") { return 4; }
  if (total(own) != 881) { return 5; }
  let h = Holder { text: text, start: 5 };
  if (h.at(0) != 115 || h.at(3) != 110) { return 6; }
  let empty = "".as_bytes();
  if (empty.len() != 0 || total(empty) != 0) { return 7; }
  if (hex.encode(view) != "6665726e207363616e" || hex.encode(part) != "7363616e") { return 8; }
  let copy = text.bytes();
  if (copy.len() != 9 || copy[4] != 32) { return 9; }
  print("ok");
  return 0;
}
`

func TestSelfHostInterpStringView(t *testing.T) {
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	src := filepath.Join(t.TempDir(), "string_view.fern")
	if err := os.WriteFile(src, []byte(interpStringViewSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, cli := range []string{buildLangBinForInterp(t), e2eharness.SelfHostCLI(t)} {
		if out, err := exec.Command(cli, "-interp", src, stdlib).CombinedOutput(); err != nil || string(out) != "ok\n" {
			t.Fatalf("%s -interp: %v\n%s", cli, err, out)
		}
	}
}

// A read through `as_bytes` does not copy the string. 200,000 reads of a
// string of 200,000 bytes finish well inside the budget.
func TestSelfHostInterpStringViewSharesTheString(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "string_view_reads.fern")
	prog := `import "std/string";

struct Holder { text: string }

function (h: Holder) at(i: i32): u8 {
  let bytes = h.text.as_bytes();
  return bytes[i];
}

function main(): i32 {
  let h = Holder { text: "ab".repeat(100000) };
  let sum = 0;
  for i in 0..200000 {
    sum += h.at(i) as i32;
  }
  print(sum);
  return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	const budget = time.Minute
	cmd := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	timer := time.AfterFunc(budget, func() { cmd.Process.Kill() })
	err := cmd.Wait()
	timer.Stop()
	elapsed := time.Since(start)
	if elapsed >= budget {
		t.Fatalf("fern -interp took longer than %v for 200,000 reads of a string of 200,000 bytes", budget)
	}
	if want := "19500000\n"; err != nil || out.String() != want {
		t.Fatalf("fern -interp: %v, output %q; want %q", err, out.String(), want)
	}
	t.Logf("200,000 reads in %v", elapsed)
}
