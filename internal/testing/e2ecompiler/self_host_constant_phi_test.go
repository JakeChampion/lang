package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const constantPhiProgram = `struct Index { head: i32[], next: i32[], names: string[] }

struct Decl { init: string }

// A leaf: it measures head and reads one element of it.
function chain(ix: Index, name: string): i32 {
  if (ix.head.len() == 0) {
    return -1;
  }
  return ix.head[name.len() & (ix.head.len() - 1)];
}

// The splice of chain gives the loop two entry edges. init is None on both.
@noinline
function init_of(ix: Index, decls: Decl[], name: string): Option[string] {
  let init: Option[string] = None;
  let i = chain(ix, name);
  while (i >= 0) {
    if (ix.names[i] == name) {
      if let Some(_) = init {
        return None;
      }
      init = Some(decls[i].init);
    }
    i = ix.next[i];
  }
  return init;
}

function main(): i32 {
  let ix = Index { head: [0, 1], next: [-1, -1], names: ["ab", "abc"] };
  let decls = [Decl { init: "x" }, Decl { init: "yy" }];
  let n = 0;
  if let Some(s) = init_of(ix, decls, "ab") {
    n += s.len();
  }
  if let Some(s) = init_of(ix, decls, "abc") {
    n += s.len() * 10;
  }
  if let Some(_) = init_of(Index { head: [], next: [], names: [] }, decls, "ab") {
    n += 100;
  }
  return n;
}
`

// A phi that takes the same constant on each edge is that constant. On wasm
// the lift gives each entry edge of the loop in init_of its own copy of the
// None constants. The certifier proves the option only when the phi of the
// copies is one constant again.
func TestSelfHostCertifierFoldsConstantPhis(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "constant_phi.fern")
	if err := os.WriteFile(src, []byte(constantPhiProgram), 0o644); err != nil {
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
			if strings.HasPrefix(line, "FERN_RC_CERTIFY: census init_of ") {
				census = line
			}
		}
		if census == "" {
			t.Fatalf("%s: no census line for init_of\n%s", target, out)
		}
		if !strings.Contains(census, " unproved=0 ") {
			t.Errorf("%s: the certifier leaves values of init_of unproved: %s", target, census)
		}
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "constant-phi-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, code := h.runProduced(t, tg, bin); code != 21 {
			t.Errorf("%s: exit = %d, want 21", tg.target, code)
		}
	}
}
