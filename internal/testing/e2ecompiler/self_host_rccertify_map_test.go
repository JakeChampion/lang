package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestSelfHostRcCertifyMapCopyOnWrite pins the count of a map that an insert
// copies before it writes. `__map_cow_inplace` returns its operand, or a copy
// when the operand is shared, and the caller releases the operand when the
// two differ. Thus the map that the loop carries holds one unit on each edge,
// also when it starts as a parameter.
func TestSelfHostRcCertifyMapCopyOnWrite(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `import "core/map";

@noinline
function f(m: Map[i32, i32], n: i32): Map[i32, i32] {
  for i in 0..n {
    if (m.get_or(i, -1) < 0) {
      m = m.insert(i, i * 2);
    }
  }
  return m;
}

function main(): i32 {
  let a: Map[i32, i32] = map_new(4);
  a = a.insert(9, 1);
  let b = f(a, 3);
  return b.len() + a.len();
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census f tracked=\d+ unproved=0 findings=0 rounds=\d+ `).MatchString(out) {
		t.Fatalf("f: want every value proved and no finding:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants f refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of f: want none missed:\n%s", out)
	}
}

// TestSelfHostRcCertifyMapPutOldBox pins the old value of an insert into a
// map of boxes. The put returns the old box with its unit when the map holds
// the key, and null when the key is new. The caller releases a result that is
// not null, so each path ends with no unit.
func TestSelfHostRcCertifyMapPutOldBox(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `import "core/map";

struct S { name: string, k: i32 }

@noinline
function f(m: Map[i32, S], k: i32, s: S): Map[i32, S] {
  m = m.insert(k, s);
  return m;
}

function main(): i32 {
  let a: Map[i32, S] = map_new(4);
  a = f(a, 7, S { name: "p", k: 1 });
  a = f(a, 7, S { name: "q", k: 2 });
  return a.len();
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census f tracked=\d+ unproved=0 findings=0 rounds=\d+ `).MatchString(out) {
		t.Fatalf("f: want every value proved and no finding:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants f refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of f: want none missed:\n%s", out)
	}
}

// A put over a held key releases the new string key, so the insert spends the key on each path.
func TestSelfHostRcCertifyMapPutStringKey(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `import "core/map";

@noinline
function f(m: Map[string, i32], k: string, v: i32): Map[string, i32] {
  m = m.insert(k, v);
  return m;
}

function main(): i32 {
  let a: Map[string, i32] = map_new(4);
  a = f(a, "key-" + "p", 1);
  a = f(a, "key-" + "p", 2);
  return a.len();
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census f tracked=\d+ unproved=0 findings=0 rounds=\d+ `).MatchString(out) {
		t.Fatalf("f: want every value proved and no finding:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants f refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of f: want none missed:\n%s", out)
	}
}
