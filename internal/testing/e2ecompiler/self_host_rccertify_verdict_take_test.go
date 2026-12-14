package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const verdictTakeProgram = `struct Tables { names: string[], closers: i32[] }

struct P { n: i32, toks: string[], pos: i32, tables: Tables, verbatim: boolean, errs: string[], todos: string[], tail_at: i32[], tail_is: i32[] }

function inner(b: P): (i32, P) {
  let k = b.toks.len() + b.errs.len();
  return (k, P { ...b, errs: b.errs.append("e"), pos: b.pos + 1 });
}

function closers(t: string[]): i32[] {
  return [t.len()];
}

// The rebuild of outer takes each counted field of p but errs. The read of
// p.errs at the end is the death of p, and it takes errs. Where the first
// uniqueness read of p found it unique, the death drops nothing.
@noinline
function step(p: P, text: string): (i32, P, boolean) {
  let toks = [text];
  let sub = P { n: p.n, toks: toks, pos: 0, tables: Tables { names: p.tables.names, closers: closers(toks) }, verbatim: p.verbatim, errs: p.errs, todos: p.todos, tail_at: [], tail_is: [] };
  let (k, r) = inner(sub);
  let outer = P { ...p, n: r.n, errs: r.errs, todos: r.todos };
  if (r.pos > 100) {
    return (0, outer, true);
  }
  return (k, outer, r.errs.len() > p.errs.len() || k == 7);
}

function main(): i32 {
  let b = P { n: 1, toks: ["a"], pos: 0, tables: Tables { names: [], closers: [] }, verbatim: false, errs: ["x"], todos: [], tail_at: [], tail_is: [] };
  let (k, b2, bad) = step(b, "t");
  if (bad) {
    return k * 10 + b2.errs.len();
  }
  return 0;
}
`

// The death of p in step takes p.errs, and the uniqueness read of the
// earlier takes tells it that they cleared the other slots. Where that read
// found p shared, the death stores null in the errs slot and drops the rest.
// Elsewhere the death frees the box alone, and the shell release hands the
// errs unit to the load. The certifier counts that unit once on each path.
func TestSelfHostRcCertifyVerdictDeathTakesOneUnit(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "verdict_take.fern")
	if err := os.WriteFile(src, []byte(verdictTakeProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"wasm32-wasi", "x86-64-linux", "arm64-linux"} {
		cmd := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", filepath.Join(dir, target+".s"), src, h.stdlib)
		cmd.Env = append(os.Environ(), "FERN_RC_CERTIFY=report", "FERN_RC_CERTIFY_MEMO=0")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", target, err, out)
		}
		census := ""
		for _, line := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(line, "FERN_RC_CERTIFY: census step ") {
				census = line
			}
		}
		if census == "" {
			t.Fatalf("%s: no census line for step\n%s", target, out)
		}
		if !strings.Contains(census, " unproved=0 ") || !strings.Contains(census, " findings=0 ") {
			t.Errorf("%s: the certifier does not prove step: %s", target, census)
		}
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "verdict-take-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, code := h.runProduced(t, tg, bin); code != 22 {
			t.Errorf("%s: exit = %d, want 22", tg.target, code)
		}
	}
}
