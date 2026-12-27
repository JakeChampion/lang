package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"github.com/jakechampion/lang/internal/testing/tv"
)

// Z3 gets this long for each try of a claim.
const boundsProofLimitMs = 20000

func boundsDump(t *testing.T, cli, src string) []tv.BoundsFunc {
	t.Helper()
	cmd := exec.Command(cli, "-O", "-target", "x86-64-linux", "-emit", "asm", "-o", filepath.Join(t.TempDir(), "main.s"), src, e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.SelfHostChildEnv("FERN_DEBUG_TV_DUMP=bounds")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("compile: %v\n%.4000s", err, stderr.String())
	}
	fs, err := tv.ParseBounds(stderr.String())
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

type boundsVerdict struct {
	claim   string
	verdict tv.Verdict
}

func proveBounds(t *testing.T, z3 string, fs []tv.BoundsFunc, limitMs int) []boundsVerdict {
	t.Helper()
	var out []boundsVerdict
	var mu sync.Mutex
	var wg sync.WaitGroup
	free := make(chan struct{}, runtime.NumCPU())
	for _, f := range fs {
		for _, c := range f.Claims() {
			wg.Add(1)
			go func() {
				defer wg.Done()
				free <- struct{}{}
				defer func() { <-free }()
				v, err := tv.ProveClaim(z3, f, c, limitMs)
				ins := f.Blocks[c.Block].Insts[c.Inst]
				claim := fmt.Sprintf("pass %s, function %s, block %d, value %d", f.Pass, f.Name, f.Blocks[c.Block].ID, ins.Result)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					t.Errorf("%s: %v", claim, err)
				}
				out = append(out, boundsVerdict{claim, v})
			}()
		}
	}
	wg.Wait()
	return out
}

// Z3 proves each check that the compiler removes from these programs. It
// reads the graph after the pass and not the reason of the pass.
func TestSelfHostRemovedBoundsChecksProved(t *testing.T) {
	z3 := tv.Z3(t)
	cli := buildSelfHostCLI(t)
	type program struct {
		name, src string
		some      bool
	}
	var programs []program
	for _, c := range guardBoundsCases {
		programs = append(programs, program{"safe/" + c.name, c.src, false})
	}
	for _, c := range guardBoundsTwins {
		programs = append(programs, program{"proven/" + c.name, c.proven, true}, program{"unproven/" + c.name, c.unproven, false})
	}
	for _, c := range guardBoundsUnsafe {
		programs = append(programs, program{"unsafe/" + c.name, c.src, false})
	}
	for _, c := range rangeProofPrograms {
		programs = append(programs, program{"range/" + c.name, c.src, false})
	}
	for _, p := range programs {
		t.Run(p.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(p.src+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			got := proveBounds(t, z3, boundsDump(t, cli.bin, src), boundsProofLimitMs)
			for _, v := range got {
				if v.verdict != tv.Proved {
					t.Errorf("%s: %s", v.claim, v.verdict)
				}
			}
			if p.some && len(got) == 0 {
				t.Error("the compiler removed no check, so the case shows nothing")
			}
		})
	}
}

// A check that the compiler keeps because the access can fail is not proved.
func TestSelfHostKeptBoundsChecksNotProved(t *testing.T) {
	z3 := tv.Z3(t)
	cli := buildSelfHostCLI(t)
	for _, c := range boundsControls {
		t.Run(c.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(c.src+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			tried := 0
			for _, f := range boundsDump(t, cli.bin, src) {
				if f.Name != c.function {
					continue
				}
				for b := range f.Blocks {
					for k := range f.Blocks[b].Insts {
						claim := tv.Claim{Block: b, Inst: k}
						forged, ok := f.WithClaim(claim)
						if !ok {
							continue
						}
						tried++
						v, err := tv.ProveClaim(z3, forged, claim, boundsProofLimitMs)
						if err != nil {
							t.Fatal(err)
						}
						if v == tv.Proved {
							t.Errorf("block %d, value %d: proved, but the access can fail", f.Blocks[b].ID, f.Blocks[b].Insts[k].Result)
						}
					}
				}
			}
			if tried == 0 {
				t.Errorf("no kept check in %s", c.function)
			}
		})
	}
}

// Each function has one access with a proof and one that can fail.
var boundsControls = []struct{ name, function, src string }{
	{"past_the_guard", "pick", `@noinline function pick(xs: i32[], k: i32): i32 { if (k >= 0 && k < xs.len()) { return xs[k] + xs[k + 1]; } return 0; }
function main(): i32 { return pick([1, 2, 3], 1); }`},
	{"another_array", "pick", `@noinline function pick(xs: i32[], ys: i32[], k: i32): i32 { if (k >= 0 && k < xs.len()) { return xs[k] + ys[k]; } return 0; }
function main(): i32 { return pick([1, 2, 3], [1, 2, 3, 4], 1); }`},
	{"second_turn_of_a_loop", "sum", `@noinline function sum(xs: i32[], ys: i32[]): i32 { let t: i32 = 0; let i: i32 = xs.len() - 1; let j: i32 = 0; while (i >= 0) { t = t + xs[i]; if (ys.len() > 0) { t = t + ys[j]; } j = j + 3; i = i - 1; } return t; }
function main(): i32 { return sum([1, 2, 3], [1, 2, 3, 4, 5, 6, 7]); }`},
}

// No check that the compiler removes from a large program has a path to a
// failure in the model. Z3 does not decide each claim of these programs in
// the time that it gets, and the log has the number.
func TestSelfHostRemovedBoundsChecksOfPrograms(t *testing.T) {
	z3 := tv.Z3(t)
	cli := buildSelfHostCLI(t)
	for _, src := range []string{"examples/pigz/pigz.fern", "examples/rg/rg.fern"} {
		t.Run(filepath.Base(src), func(t *testing.T) {
			count := map[tv.Verdict]int{}
			for _, v := range proveBounds(t, z3, boundsDump(t, cli.bin, e2eharness.RepoPath(src)), 1000) {
				count[v.verdict]++
				if v.verdict == tv.Refuted {
					t.Errorf("%s: %s", v.claim, v.verdict)
				}
			}
			t.Logf("%d proved, %d undecided", count[tv.Proved], count[tv.Undecided])
			if count[tv.Proved] <= count[tv.Undecided] {
				t.Error("less than half of the claims are proved")
			}
		})
	}
}
