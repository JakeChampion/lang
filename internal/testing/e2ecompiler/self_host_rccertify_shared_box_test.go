package e2ecompiler

import (
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// Two names hold one record box. Each name reads the array field at its last
// use, under a uniqueness token of its own, and neither token can hold
// (#19880; nightly fuzz seed 219627). The record must not be a constant, so
// its first field comes from an array read. The array field is a box that the
// frame counts.
const sharedBoxFieldTakeSrc = `function id[T](x: T): T { return x; }
struct S0 { f0: i64, f1: boolean, f2: Option[i32], f3: i32[] }
function main(): i32 {
  let seed: i64[] = [505i64, 217i64];
  let first: i64 = seed[0i32];
  let cells: i32[] = [641i32].with(0i32, (first as i32) + 136i32);
  let a: S0 = S0 { f0: first, f1: true, f2: None, f3: cells };
  let b: S0 = a;
  let d: i32[] = b.f3;
  a = id[S0](a);
  for x in d {
  }
  return a.f3[0i32] + b.f3[0i32] + (if (a.f1) { 1i32 } else { 0i32 }) - 1283i32;
}
`

func TestSelfHostCertifiesAFieldTakeFromEachNameOfASharedBox(t *testing.T) {
	for _, target := range selfHostFusionTargets {
		t.Run(target, func(t *testing.T) {
			env := []string{"FERN_LEAKCHECK=1", "FERN_RC_CERTIFY_MEMO=0", "FERN_SEM_INLINE="}
			bin := e2eharness.CompileSelfHostSource(t, target, sharedBoxFieldTakeSrc, env)
			out, err := runScaleTarget(t, target, bin).CombinedOutput()
			if err != nil {
				t.Fatalf("%v:\n%s", err, out)
			}
			var allocs, frees, live int64
			if _, err := fmtSscan(leakSummaryLine(string(out)), &allocs, &frees, &live); err != nil || allocs == 0 || allocs != frees || live != 0 {
				t.Fatalf("ownership: %v\n%s", err, out)
			}
		})
	}
}
