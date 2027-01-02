package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const wasmAddressSrc = `struct Row { a: i32, b: i64, c: f64 }
@noinline function word(r: Row[]): i32 { r[0].a }
@noinline function wide(r: Row[]): i64 { r[0].b }
@noinline function real(r: Row[]): f64 { r[0].c }
@noinline function pair(t: (i32, i64)[]): i64 { t[0].1 }
@noinline function element(xs: i32[], i: i32): i32 { xs[i] }
@noinline function wide_element(xs: i64[], i: i32): i64 { xs[i] }
@noinline function byte(xs: u8[], i: i32): u8 { xs[i] }
@noinline function rows(n: i32): Row[] { [Row { a: n, b: n as i64 + 16, c: 5.0 }] }
function main(): i32 {
  let r = rows(4);
  let more = rows(5);
  let bytes: u8[] = [1, 2, 3];
  let sum = word(r) + wide(r) as i32 + real(r) as i32 + pair([(1, 2)]) as i32 + word(more) - more[0].a;
  for i in 1..3 {
    sum += element([1, 2, 1], i) + wide_element([4, 2, 1], i) as i32 + byte(bytes, i) as i32;
  }
  sum
}
`

// The offset of a field or of the first element is in the access.
func TestSelfHostWasmAccessHasItsOffset(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(wasmAddressSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	cli := e2eharness.ShippedFern(t)
	build := func(form string) string {
		out := filepath.Join(dir, form)
		if msg, err := exec.Command(cli, "-target", "wasm32-wasi", "-emit", form, "-o", out, src).CombinedOutput(); err != nil {
			t.Fatalf("-emit %s: %v\n%s", form, err, msg)
		}
		return out
	}
	text, err := os.ReadFile(build("asm"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		name   string
		access string
	}{
		{"word", "i32.load offset=8\n    return"},
		{"wide", "i64.load offset=16\n    return"},
		{"real", "f64.load offset=24\n    return"},
		{"pair", "i64.load offset=8\n    return"},
		{"element", "i32.mul\n    i32.add\n    i32.load offset=8\n    return"},
		{"wide_element", "i32.mul\n    i32.add\n    i64.load offset=8\n    return"},
		{"byte", "i32.add\n    i32.load8_u offset=8\n    return"},
		{"rows", "i64.store offset=16"},
	} {
		body := regexp.MustCompile(`(?s)  \(func \$` + want.name + ` .*?\n  \(`).FindString(string(text))
		if !strings.Contains(body, want.access) {
			t.Errorf("%s has no %s:\n%s", want.name, want.access, body)
		}
	}
	cmd := exec.Command("wasmtime", "run", build("core-module"))
	if out, _ := cmd.CombinedOutput(); cmd.ProcessState.ExitCode() != 42 {
		t.Errorf("exit %d, want 42\n%s", cmd.ProcessState.ExitCode(), out)
	}
}
