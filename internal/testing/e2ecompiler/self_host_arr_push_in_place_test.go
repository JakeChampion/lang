package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Each function builds an array with an append in a loop. forks appends to an
// array that the caller also holds, so each of its appends takes the slow path.
const arrPushInPlaceProg = `struct P { name: string, n: i32 }

@noinline
function bytes(n: i32): u8[] {
  let out: u8[] = [];
  for i in 0..n {
    out = out.append((i * 7 & 255) as u8);
  }
  return out;
}

@noinline
function words(n: i32): i32[] {
  let out: i32[] = [];
  for i in 0..n {
    out = out.append(i * 3 - 5);
  }
  return out;
}

@noinline
function wides(n: i32): i64[] {
  let out: i64[] = [];
  for i in 0..n {
    out = out.append(i as i64 * 1000000007i64);
  }
  return out;
}

@noinline
function records(n: i32, p: P): P[] {
  let out: P[] = [];
  for i in 0..n {
    out = out.append(p);
  }
  return out;
}

@noinline
function strings(n: i32, s: string): string[] {
  let out: string[] = [];
  for i in 0..n {
    out = out.append(s);
  }
  return out;
}

@noinline
function forks(base: i32[], n: i32): i32 {
  let total = 0;
  for i in 0..n {
    let c = base.append(i);
    total += c.len() + c[c.len() - 1];
  }
  return total;
}

function main(): i32 {
  let b = bytes(1000);
  let w = words(1000);
  let x = wides(1000);
  let p = records(300, P { name: "rec", n: 4 });
  let s = strings(300, "str");
  let base = words(10);
  let f = forks(base, 50);
  let sum = 0i64;
  for v in b { sum += v as i64; }
  for v in w { sum += v as i64; }
  for v in x { sum = sum ^ v; }
  for q in p { sum += (q.n + q.name.len()) as i64; }
  for t in s { sum += t.len() as i64; }
  print(sum.to_string() + " " + f.to_string() + " " + base.len().to_string() + "\n");
  return 0;
}
`

const arrPushInPlaceWant = "117527031840 1775 10\n"

// The fast path of an append stores through the register that holds the
// array. Only the slow path moves the array to the registers of the call.
func TestSelfHostArrPushInPlace(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "push.fern")
	if err := os.WriteFile(src, []byte(arrPushInPlaceProg), 0o644); err != nil {
		t.Fatal(err)
	}
	base := map[string]string{
		"x86-64-linux": `%(?:r[89]|r1[0-5]|rbx|rax|rsi)`,
		"arm64-linux":  `x(?:[1-9]|[12][0-9])`,
	}
	inPlace := map[string][]*regexp.Regexp{
		"x86-64-linux": {
			regexp.MustCompile(`movb %\w+, 8\(` + base["x86-64-linux"] + `,%rdx\)\n\s+incq \(` + base["x86-64-linux"] + `\)`),
			regexp.MustCompile(`movq %\w+, 8\(` + base["x86-64-linux"] + `,%rdx,8\)\n\s+incq \(` + base["x86-64-linux"] + `\)`),
		},
		"arm64-linux": {
			regexp.MustCompile(`add x3, ` + base["arm64-linux"] + `, x2\n\s+strb w\d+, \[x3, #8\]`),
			regexp.MustCompile(`add x2, x2, #1\n\s+str x\d+, \[` + base["arm64-linux"] + `, x2, lsl #3\]`),
		},
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		out := filepath.Join(dir, target+".s")
		if combined, err := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, re := range inPlace[target] {
			if !re.Match(asm) {
				t.Errorf("%s: no append stores through the register of its array (%s)", target, re)
			}
		}
	}
	for _, tg := range h.targets {
		for _, san := range []bool{false, true} {
			bin := filepath.Join(dir, tg.target+".bin")
			cmd := exec.Command(h.cli, "-target", tg.target, "-o", bin, src, h.stdlib)
			if san {
				cmd.Env = append(os.Environ(), "FERN_RC_FREE_DEBUG=1")
			}
			if combined, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
			}
			got, code := h.runProduced(t, tg, bin)
			if code != 0 || strings.TrimSpace(got) != strings.TrimSpace(arrPushInPlaceWant) {
				t.Errorf("%s (sanitizer %v): exit %d, output %q, want %q", tg.target, san, code, got, arrPushInPlaceWant)
			}
		}
	}
}
