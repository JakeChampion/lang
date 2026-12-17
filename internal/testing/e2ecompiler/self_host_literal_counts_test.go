package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Each walk instance holds keep as a closure literal. The closure that
// captures tag has the same type. It gives the drop of a closure value a
// uniqueness test and an environment drop. grow pushes onto an array literal.
const literalCountsProgram = `@noinline function grow(x: i32): i32[] {
  let xs = [1, 2, 3];
  return xs.append(x);
}

enum Node { Leaf(string), Pair(Node[]), One(Node[]) }

function walk[T](n: Node, own acc: T, visit: (string, own T) => T, enter: (Node) => boolean): T {
  if (!enter(n)) {
    return acc;
  }
  match (n) {
    Leaf(s) => {
      return visit(s, acc);
    },
    Pair(kids) => {
      return walk_all(kids, acc, visit, enter);
    },
    One(kids) => {
      for k in kids {
        acc = walk(k, acc, visit, enter);
      }
      return acc;
    }
  }
}

function walk_all[T](ns: Node[], own acc: T, visit: (string, own T) => T, enter: (Node) => boolean): T {
  for k in ns {
    acc = walk(k, acc, visit, enter);
  }
  return acc;
}

function keep(s: string, own names: string[]): string[] {
  return names.append(s);
}

function all(n: Node): boolean {
  return true;
}

function main(): i32 {
  let t = Node.Pair([Node.Leaf("ab"), Node.One([Node.Leaf("c" + "d")])]);
  print(walk(t, [], keep, all).len());
  let tag = "!" + "?";
  let tagged = walk(t, [], (s: string, own names: string[]) => names.append(s + tag), all);
  print(tagged.len());
  print(tagged[1]);
  print(grow(4).len());
  return 0;
}
`

var (
	literalDef  = regexp.MustCompile(`^\s*(v[0-9]+) = (agg_lit|str_lit) `)
	countOnLine = regexp.MustCompile(`call (__fern_rc_inc|__fern_rc_dec|__fern_rc_is_unique) (v[0-9]+)$`)
)

// A retain, a release or a uniqueness test of a static box has a known
// result. Thus the instance that holds a closure literal makes none (#20543).
// With no uniqueness test before it, a push onto a literal still certifies.
func TestSelfHostLiteralCountsFold(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(literalCountsProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	walks := literalCountsDump(t, h, src, "walk__*")
	if !strings.Contains(walks, "agg_lit &fn:keep$wrap") {
		t.Fatalf("no walk instance holds keep as a literal, so the test checks nothing:\n%s", walks)
	}
	if grow := literalCountsDump(t, h, src, "grow"); !strings.Contains(grow, "census grow ") {
		t.Errorf("no census line for grow:\n%s", grow)
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		if combined, err := exec.Command(h.cli, "-O", "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		run := exec.Command(bin)
		if len(tg.runner) > 0 {
			run = exec.Command(tg.runner[0], append(tg.runner[1:], bin)...)
		}
		got, err := run.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: running: %v\n%s", tg.target, err, got)
		}
		if want := "2\n2\ncd!?\n4\n"; string(got) != want {
			t.Errorf("%s: output %q, want %q", tg.target, got, want)
		}
	}
}

// literalCountsDump compiles src with the certifier in report mode and returns
// the dump of the functions that pattern names. Each such function must make
// no count call on a literal, and the certifier must prove it whole.
func literalCountsDump(t *testing.T, h ssaBackendHost, src, pattern string) string {
	t.Helper()
	cmd := exec.Command(h.cli, "-O", "-target", "x86-64-linux", "-emit", "asm", "-o", filepath.Join(t.TempDir(), "out.s"), src, h.stdlib)
	cmd.Env = append(os.Environ(), "FERN_RC_CERTIFY=report", "FERN_DEBUG_RC_CERTIFY_DUMP="+pattern)
	raw, err := cmd.CombinedOutput()
	out := string(raw)
	if err != nil {
		t.Fatalf("dumping %s: %v\n%s", pattern, err, out)
	}
	if strings.Contains(out, "FERN_RC_CERTIFY: finding") {
		t.Errorf("the certifier found a fault:\n%s", out)
	}
	prefix := strings.TrimSuffix(pattern, "*")
	literals := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		if m := literalDef.FindStringSubmatch(line); m != nil {
			literals[m[1]] = true
		}
		if m := countOnLine.FindStringSubmatch(strings.TrimSpace(line)); m != nil && literals[m[2]] {
			t.Errorf("%s calls %s on the literal %s:\n%s", pattern, m[1], m[2], out)
		}
		if strings.HasPrefix(line, "}") {
			literals = map[string]bool{}
		}
		if strings.HasPrefix(line, "FERN_RC_CERTIFY: census "+prefix) && !strings.Contains(line, " unproved=0 ") {
			t.Errorf("the certifier leaves a value unproved: %s", line)
		}
	}
	return out
}
