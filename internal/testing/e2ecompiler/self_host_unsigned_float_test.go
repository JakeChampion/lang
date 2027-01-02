package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

const unsignedFloatFuncs = `@noinline function of_byte(v: [u8], i: i32): f64 {
    return v[i] as f64;
}
@noinline function of_masked(n: u32): f64 {
    return (n & 1023u32) as f64;
}
@noinline function single_of_byte(v: [u8], i: i32): f32 {
    return v[i] as f32;
}
@noinline function of_u32(n: u32): f64 {
    return n as f64;
}
`

const unsignedFloatMain = `import "std/process";

function main(): i32 {
    let n = process.arguments().len();
    let v: u8[] = [(n * 255) as u8, (n * 128) as u8, 0u8];
    let big = n as u32 * 4000000000u32;
    let half = n as u32 * 2147483648u32;
    let sum = of_byte(v, 0) + of_byte(v, 1) + of_byte(v, 2) + of_masked(big) + of_masked(half + 1023u32) + single_of_byte(v, 0) as f64;
    if (of_u32(big) != 4000000000.0 || of_u32(half) != 2147483648.0) {
        return 1;
    }
    return 2 + (sum as i32) % 200;
}
`

// An unsigned integer that is below 2^31 converts to a float as a signed
// integer. On x86-64 the conversion then reads the register of the integer,
// with no zero-extension before it. A u32 that can be 2^31 or more keeps
// the zero-extension.
func TestSelfHostUnsignedBelowTheSignBitConvertsAsSigned(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "unsigned.fern")
	if err := os.WriteFile(src, []byte(unsignedFloatFuncs+unsignedFloatMain), 0o644); err != nil {
		t.Fatal(err)
	}
	oracle := exec.Command(h.native, "-interp", src)
	_ = oracle.Run()
	if oracle.ProcessState == nil || !oracle.ProcessState.Exited() {
		t.Fatalf("the interpreter did not exit normally: %v", oracle.ProcessState)
	}
	want := oracle.ProcessState.ExitCode()
	if want < 2 {
		t.Fatalf("the interpreter gives %d: a conversion of a u32 is wrong", want)
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "unsigned-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, the interpreter's is %d", tg.target, got, want)
		}
	}

	asm, err := os.ReadFile(buildSelfHostCLI(t).emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	convert := regexp.MustCompile(`    cvtsi2s[sd] %r\w+, %xmm\d+\n`)
	extended := regexp.MustCompile(`    movl %\w+, %r11d\n    xorpd %xmm\d+, %xmm\d+\n    cvtsi2s[sd] %r11, `)
	shapes := []struct {
		name     string
		extended bool
	}{
		{"__fn_of_byte:", false},
		{"__fn_of_masked:", false},
		{"__fn_single_of_byte:", false},
		{"__fn_of_u32:", true},
	}
	for _, sh := range shapes {
		body := asmFunction(string(asm), sh.name)
		if body == "" {
			t.Fatalf("no %s in the listing", sh.name)
		}
		if !convert.MatchString(body) {
			t.Errorf("%s has no conversion of a register:\n%s", sh.name, body)
		}
		if extended.MatchString(body) != sh.extended {
			t.Errorf("%s: a zero-extension before the conversion is %v, want %v:\n%s", sh.name, !sh.extended, sh.extended, body)
		}
	}
}
