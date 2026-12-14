package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const inlineMeasuredFieldProgram = `struct Term { kind: i32, targets: i32[], f: i32 }

// Each reads one field of the term only for its length or for a scalar
// element, so each is a leaf.
function edge_count(t: Term): i32 {
  if (t.kind == 5) {
    return t.targets.len() + 1;
  }
  return if (t.kind == 2) { 1 } else { 0 };
}

function successor(t: Term, which: i32): i32 {
  if (t.kind == 5 && which >= 0 && which <= t.targets.len()) {
    return if (which < t.targets.len()) { t.targets[which] } else { t.f };
  }
  return if (which == 0) { t.f } else { -1 };
}

@noinline
function position(xs: i32[], x: i32): i32 {
  for i in 0..xs.len() {
    if (xs[i] == x) {
      return i;
    }
  }
  return -1;
}

// This one hands the field to a call, so it is not a leaf.
function edge_to(t: Term, id: i32): i32 {
  return position(t.targets, id);
}

@noinline
function sum_edges(ts: Term[]): i32 {
  let n = 0;
  for t in ts {
    for e in 0..edge_count(t) {
      n += successor(t, e);
    }
  }
  return n;
}

@noinline
function widest(ts: Term[]): i32 {
  let w = 0;
  for t in ts {
    if (edge_count(t) > w) {
      w = edge_count(t);
    }
  }
  return w;
}

@noinline
function last_targets(ts: Term[]): i32 {
  let n = 0;
  for t in ts {
    n += successor(t, edge_count(t) - 1) + edge_to(t, 3) + edge_to(t, 9);
  }
  return n;
}

function main(): i32 {
  let ts = [Term { kind: 5, targets: [1, 2, 3], f: 4 }, Term { kind: 2, targets: [], f: 7 }, Term { kind: 0, targets: [9], f: 1 }];
  return (sum_edges(ts) + widest(ts) * 100 + last_targets(ts)) % 256;
}
`

// A function that reads a field of a record only for its length or for a
// scalar element is a leaf, as a function that measures an array is.
func TestSelfHostInlineMeasuredField(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "measured_field.fern")
	if err := os.WriteFile(src, []byte(inlineMeasuredFieldProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		path := filepath.Join(dir, target+".s")
		out, err := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", path, src, h.stdlib).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", target, err, out)
		}
		asm, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		call := "call __fn_"
		if target == "arm64-linux" {
			call = "bl __fn_"
		}
		for _, caller := range []string{"sum_edges", "widest", "last_targets"} {
			if strings.Contains(condBranchBody(t, string(asm), caller), call+"edge_count") {
				t.Errorf("%s: %s still calls edge_count", target, caller)
			}
		}
		if !strings.Contains(condBranchBody(t, string(asm), "last_targets"), call+"position") {
			t.Errorf("%s: last_targets does not call position, which edge_to hands the field to", target)
		}
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "measured-field-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, code := h.runProduced(t, tg, bin); code != 169 {
			t.Errorf("%s: exit = %d, want 169", tg.target, code)
		}
	}
}
