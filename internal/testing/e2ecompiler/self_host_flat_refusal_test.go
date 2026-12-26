package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// P and R are arrays inside another type, a record field and an enum
// payload, so the flat-array plan keeps them boxed. Each function of the
// module carries both types, and the reason names the first function that
// the plan scans. Q is only an array in a local, so it stays flat.
const flatRefusalProgram = `struct P { x: i32, y: i32 }
struct Q { a: i32, b: i32 }
struct R { c: i32, d: i32 }
struct Bag { ps: P[] }
enum Holder { Has(R[]), Empty }

function first(b: Bag, h: Holder): i32 {
  let n = match (h) { Has(rs) => rs.len(), Empty => 0 };
  return b.ps.len() + n;
}

function second(b: Bag, qs: Q[]): i32 {
  return b.ps.len() + qs.len();
}

function main(): i32 {
  let ps: P[] = [P { x: 1, y: 2 }];
  let qs: Q[] = [Q { a: 1, b: 2 }, Q { a: 3, b: 4 }];
  let rs: R[] = [R { c: 5, d: 6 }];
  let b = Bag { ps: ps };
  return first(b, Has(rs)) + second(b, qs) - 5;
}
`

func TestSelfHostFlatArrayRefusals(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "flat_refusal.fern")
	if err := os.WriteFile(src, []byte(flatRefusalProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(h.cli, "-target", "x86-64-linux", "-o", filepath.Join(dir, "prog"), src, h.stdlib)
	cmd.Env = append(os.Environ(), "FERN_DEBUG_FLAT_ARRAYS=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	var got []string
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "flat arrays: ") {
			got = append(got, line)
		}
	}
	want := []string{
		"flat arrays: boxed P: an array of it in another type in main",
		"flat arrays: boxed R: an array of it in another type in main",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("flat-array refusals:\ngot:\n%s\nwant:\n%s\nfull output:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"), out)
	}
}

// A usize field is an integer field, so an array of a record with one makes no
// box for its elements.
func TestSelfHostFlatArrayOfUsizeRecord(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "flat_usize.fern")
	prog := `struct Id { raw: usize }

@noinline
function ids(n: i32): Id[] {
  let out: Id[] = [];
  for i in 0..n {
    out = out.append(Id { raw: i as usize });
  }
  return out;
}

function main(): i32 {
  return ids(5)[4].raw as i32 - 4;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	asm := filepath.Join(dir, "out.s")
	out, err := exec.Command(h.cli, "-target", "x86-64-linux", "-emit", "asm", "-o", asm, src, h.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	text, err := os.ReadFile(asm)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(text), "call __fern_rec_box") {
		t.Error("an array of a record with a usize field makes a box for an element")
	}
}
