package e2ecompiler

import (
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// sharedEnvSrc has three closures that each capture a record and a string, and
// one that captures the string only. Each closure is made on each pass, and
// half of the lists share a closure with a second holder.
const sharedEnvSrc = `struct Keep { name: string, n: i32 }

@noinline
function make(a: Keep, b: string): ((i32) => i32)[] {
  let p = (x: i32): i32 => x + a.n + b.len();
  let q = (x: i32): i32 => x * a.n - b.len();
  let r = (x: i32): i32 => x - a.name.len() - b.len();
  let s = (x: i32): i32 => x + b.len();
  [p, q, r, s]
}

function main(): i32 {
  let t = 0;
  let kept: ((i32) => i32)[] = [];
  for i in 0..20 {
    let fs = make(Keep { name: f"k{i}", n: 3 }, f"b{i}");
    for f in fs {
      t += f(i);
    }
    if i % 2 == 0 {
      kept = kept.append(fs[i % 4]);
    }
  }
  for f in kept {
    t += f(1);
  }
  print(t);
  0
}
`

var envDropLabel = regexp.MustCompile(`(?m)^__fn___sem_drop___env\$[^.\s]*:$`)

// Closures with equal captures have one drop helper, whatever body they run.
func TestSelfHostClosuresWithEqualCapturesShareTheirDrop(t *testing.T) {
	asm := e2eharness.EmitAsmWithSelfHost(t, e2eharness.SelfHostCLI(t), e2eharness.TargetX86_64Linux, writeSrc(t, "main.fern", sharedEnvSrc))
	got := envDropLabel.FindAllString(asm, -1)
	want := []string{"__fn___sem_drop___env$Keep$string:", "__fn___sem_drop___env$string:"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("the drop helpers of the environments are %q, want %q", got, want)
	}
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			stdout, stderr := runLeakChecked(t, target, sharedEnvSrc)
			if stdout != "1161\n" {
				t.Errorf("stdout is %q", stdout)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("the program leaks:\n%s", stderr)
			}
		})
	}
}
