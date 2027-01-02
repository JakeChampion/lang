package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const checkPassesSrc = `struct Box { n: i32, xs: i32[] }

@noinline
function total(b: Box, extra: i32): i32 {
  let sum = 0;
  for x in b.xs {
    sum += x * b.n + extra;
  }
  if b.n > 2 { sum + b.n } else { b.n }
}

function main(): i32 {
  total(Box { n: 3, xs: [1, 2, 3] }, 4)
}
`

func compileWithPassCheck(t *testing.T, target, src string, env ...string) (string, error) {
	t.Helper()
	cmd := e2eharness.SelfHostCompileCmd(t, target, src, filepath.Join(t.TempDir(), "prog"))
	cmd.Env = e2eharness.SelfHostChildEnv(env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestSelfHostCheckPassesNamesTheBrokenPass(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(checkPassesSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	folded := e2eharness.RepoPath("conformance", "cases", "format_placeholders", "main.fern")
	for _, c := range []struct{ target, pass, src string }{
		{e2eharness.TargetX86_64Linux, "inline", src},
		{e2eharness.TargetX86_64Linux, "fold-constants", folded},
		{e2eharness.TargetX86_64Linux, "merge-duplicates", src},
		{e2eharness.TargetX86_64Linux, "select-branches", src},
		{e2eharness.TargetX86_64Linux, "hoist-constants", src},
		{e2eharness.TargetArm64Linux, "hoist-lengths", src},
	} {
		t.Run(c.target+"/"+c.pass, func(t *testing.T) {
			plant := "FERN_DEBUG_BREAK_PASS=" + c.pass
			out, err := compileWithPassCheck(t, c.target, c.src, "FERN_DEBUG_CHECK_PASSES=1", plant)
			want := regexp.MustCompile("^fern: internal error: FERN_DEBUG_CHECK_PASSES: the pass `" + c.pass + "` broke `\\w+`: v\\d+ is used before its definition: v\\d+ = \\w+.* in b\\d+\n")
			if err == nil || !want.MatchString(out) {
				t.Fatalf("a fault in %s gave err %v and\n%s", c.pass, err, out)
			}
			if out, err := compileWithPassCheck(t, c.target, c.src, plant); err != nil || out != "" {
				t.Fatalf("with the check off: %v\n%s", err, out)
			}
		})
	}
}

// Each pass leaves a correct graph, and the check changes no byte of the output.
func TestSelfHostCheckPassesAcceptsEachPass(t *testing.T) {
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, "wasm32-wasi"} {
		for _, name := range []string{"lanes_select_in_place", "worker_runs_on_the_simulation", "match_arm_tuple", "alloc_flat_read_chunk", "io_and_fetch_errors_box_into_dyn_error", "an_update_of_a_field_record_in_parts_has_no_base"} {
			t.Run(target+"/"+name, func(t *testing.T) {
				src := e2eharness.RepoPath("conformance", "cases", name, "main.fern")
				built := func(env ...string) string {
					bin := filepath.Join(t.TempDir(), "prog")
					cmd := e2eharness.SelfHostCompileCmd(t, target, src, bin)
					cmd.Env = e2eharness.SelfHostChildEnv(env...)
					if out, err := cmd.CombinedOutput(); err != nil {
						t.Fatalf("compile with %v: %v\n%s", env, err, out)
					}
					b, err := os.ReadFile(bin)
					if err != nil {
						t.Fatal(err)
					}
					return string(b)
				}
				if built() != built("FERN_DEBUG_CHECK_PASSES=1") {
					t.Error("the check changed the output")
				}
			})
		}
	}
}

// A check of the source makes no graph for an emitter, so no pass runs on a
// body that has no copies of its views yet.
func TestSelfHostCheckPassesAcceptsACheckOfViewsInALoop(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(`@noinline
function stop(): bool { false }

function last_head(n: i32): string {
  let o: Option[str] = None;
  let i: i32 = 0;
  while i < n {
    let s: string = "ab" + i.to_string();
    if stop() { break; }
    o = Some(slice_unchecked(s, 0, 2));
    i = i + 1;
  }
  match o { Some(v) => { return "" + v; }, None => { return "-"; } }
}

function main(): i32 { print(last_head(3)); 0 }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-check", src)
	cmd.Env = e2eharness.SelfHostChildEnv("FERN_DEBUG_CHECK_PASSES=1")
	if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("%v\n%s", err, out)
	}
}
