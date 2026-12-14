package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// Each test below is false on the first turn and true later. semreach walks
// a block again only when a value from another block, a phi input or an
// edge into it changes. In two_stage, the phi of b keeps the constant 0
// until the block after the test walks again with a = 1. A missed walk
// folds a live test to false and drops the arm, so the exit code changes.
const semReachWorklistMain = `function late_flag(n: i32): i32 {
  let flag = 0;
  let total = 0;
  let i = 0;
  while (i < n) {
    if (flag == 1) {
      total += 100;
    }
    flag = 1;
    total += 1;
    i += 1;
  }
  return total;
}

function seed(n: i32): i32 {
  return n - n + 2;
}

function cut_call(n: i32): i32 {
  let k = 0;
  let out = 0;
  for i in 0..n {
    if (k == 2) {
      out += 10;
    }
    k = seed(i);
  }
  return out;
}

function two_stage(n: i32): i32 {
  let a = 0;
  let b = 0;
  let out = 0;
  let i = 0;
  while (i < n) {
    if (b == 2) {
      out += 100;
    }
    b = a + a;
    a = 1;
    i += 1;
  }
  return out;
}

function main(): i32 {
  return late_flag(3) - 200 + cut_call(3) + two_stage(4) - 200;
}
`

func TestSelfHostSemReachWalksAgainAfterABackEdge(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(semReachWorklistMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if _, code := cli.exitOfFile(t, path, target, nil); code != 23 {
			t.Errorf("%s: exit %d, want 23", target, code)
		}
	}
}
