package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// look hands a field of its borrowed record to a callee that only reads it.
// widen hands the same field to a callee that appends to it.
const handedFieldBracketProg = `struct Tab { set: u8[], other: u8[], name: string, a: i32, b: i32, c: i32, d: i32, e: i32, f: i32, g: i32 }
@noinline function reads(o: u8[]): i32 { return o.len(); }
@noinline function grows(o: u8[]): i32 { let x: u8[] = o.append(1 as u8); return x.len(); }
@noinline function look(t: Tab): i32 { return reads(t.set) + 1; }
@noinline function widen(t: Tab): i32 { return grows(t.set) + 1; }
function main(): i32 {
    let t = Tab { set: __alloc_u8(5), other: __alloc_u8(2), name: "n", a: 1, b: 2, c: 3, d: 4, e: 5, f: 6, g: 7 };
    let u = t;
    return (look(t) + widen(t) + look(u) + widen(u) + u.a) % 200;
}
`

// A field of a borrowed record that a call borrows is bracketed only when
// the callee can grow it: the bracket makes a shared buffer copy on growth.
func TestSelfHostHandedFieldBracket(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "handed.fern")
	if err := os.WriteFile(src, []byte(handedFieldBracketProg), 0o644); err != nil {
		t.Fatal(err)
	}
	bracket := regexp.MustCompile(`rcuniq[0-9]+:|_rcinc[0-9]+:|__fern_(arr|box)_dec`)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		out := filepath.Join(dir, target+".s")
		if combined, err := exec.Command(h.cli, "-O", "-target", target, "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if look := lentArrayBody(t, string(asm), "look"); bracket.MatchString(look) {
			t.Errorf("%s: look brackets a field that its callee only reads:\n%s", target, look)
		}
		if widen := lentArrayBody(t, string(asm), "widen"); !bracket.MatchString(widen) {
			t.Errorf("%s: widen lost the bracket around a callee that appends:\n%s", target, widen)
		}
	}
	want := 6 + 7 + 6 + 7 + 1
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		if combined, err := exec.Command(h.cli, "-O", "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		run := exec.Command(bin)
		if len(tg.runner) > 0 {
			run = exec.Command(tg.runner[0], append(tg.runner[1:], bin)...)
		}
		_ = run.Run()
		if got := run.ProcessState.ExitCode(); got != want {
			t.Errorf("%s: exit %d, want %d", tg.target, got, want)
		}
	}
}
