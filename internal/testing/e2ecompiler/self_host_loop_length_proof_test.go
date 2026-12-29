package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// `joined` cuts a view of an array, which tests the array for null, after it
// loads the length. `outer` loads a length in the outer of two loops. `late`
// loads the length of an option of an array on one path only, so None must
// not reach a load in front of the loop.
const loopLengthProofProg = `@noinline
function total(v: [u8]): i32 {
  let t = 0;
  for b in v {
    t += b as i32;
  }
  return t;
}

@noinline
function joined(more: [u8], n: i32): i32 {
  let all: u8[] = [];
  for i in 0..more.len() {
    all = all.append(more[i]);
  }
  let t = all.len();
  if (t > n) {
    t += total(all[0:n]);
  }
  for k in 0..n {
    for i in 0..n {
      t = t * 31 + all[i & 3] as i32 + all[i * 5 & 7] as i32;
    }
    t += k;
  }
  return t;
}

@noinline
function outer(a: i32[], b: i32[], n: i32): i32 {
  let t = 0;
  for i in 0..n {
    if (i & 1 == 0) {
      t += i & a.len() - 1;
    }
    for j in 0..n {
      t = t * 31 + b[j & 3];
    }
  }
  return t;
}

@noinline
function late(o: Option[i32[]], n: i32): i32 {
  let t = 0;
  if let Some(a) = o {
    t = a.len();
  }
  for i in 0..n {
    if let Some(a) = o {
      t += a[i & 3] + a[i * 3 & 3] + (i & a.len() - 1);
    } else {
      t += 1;
    }
  }
  return t;
}

function main(): i32 {
  eprint(joined("abcdefgh".as_bytes(), 7).to_string());
  eprint(outer([1, 2, 3, 4], [5, 6, 7, 8], 5).to_string());
  eprint(late(Some([1, 2, 3, 4]), 9).to_string() + " " + late(None, 9).to_string());
  return 0;
}
`

// The two interpreters print these lines.
const loopLengthProofWant = `1426177311
-566467839
58 9
`

func TestSelfHostLoopLengthNeedsAProof(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(loopLengthProofProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if out, code := cli.exitOf(t, loopLengthProofProg, target); code != 0 || out != loopLengthProofWant {
			t.Errorf("%s: exit %d, stderr\n%s\nwant\n%s", target, code, out, loopLengthProofWant)
		}
	}

	asm, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	branch := regexp.MustCompile(`^\s+b\.lt (\.L\S+)$`)
	length := regexp.MustCompile(`(?m)^\s+ldr x\d+, \[x\d+, #0\]$`)
	if body := loopBody(t, functionListing(string(asm), "__fn_joined"), branch); length.MatchString(body) {
		t.Errorf("the inner loop of joined loads a length that is known in front of it:\n%s", body)
	}
	if body := loopBody(t, functionListing(string(asm), "__fn_outer"), branch); !length.MatchString(body) {
		t.Errorf("the length that only the outer loop reads holds a register in the inner loop:\n%s", body)
	}
}
