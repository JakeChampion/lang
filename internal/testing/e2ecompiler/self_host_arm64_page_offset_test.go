package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The data words sit at offsets 8 and 16, and the byte puts the last quad
// at offset 25, which no scaled load can reach.
const arm64PageOffsetDriver = `import "./arm64_native"; import "./util";
function word(b: u8[], at: i32): i64 {
    return b[at] as i64 | (b[at + 1] as i64 << 8) | (b[at + 2] as i64 << 16) | (b[at + 3] as i64 << 24);
}
function report(name: string, src: string): i32 {
    let p = arm64_native.arm64_gas_link(arm64_native.arm64_gas_program(src), 4096i64, 131072i64);
    let line: string = name;
    for u in p.unknown { line = line + " [" + u + "]"; }
    let at: i32 = 0;
    while (p.unknown.len() == 0 && at + 4 <= p.asm.text.len()) {
        line = line + " " + util.i64_to_string(word(p.asm.text, at));
        at = at + 4;
    }
    print(line);
    return 0;
}
function main(): i32 {
    let data: string = ".data\nfirst:\n    .quad 1\nquad:\n    .quad 7\nwide:\n    .long 3\n    .long 0\nbyte:\n    .byte 1\nodd:\n    .quad 9\n";
    report("add_short", "add x0, :lo12:quad\n" + data);
    report("add_mixed", "add w0, x1, quad@PAGEOFF\n" + data);
    report("add_zr", "add xzr, x0, :lo12:quad\n" + data);
    report("add_x", "add x0, sp, quad@PAGEOFF\n" + data);
    report("add_wsp", "add wsp, w1, #:lo12:quad\n" + data);
    report("add_w", "add w1, w2, :lo12:quad\n" + data);
    report("adrp_short", "adrp x0");
    report("adrp_w", "adrp w0, quad\n" + data);
    report("adrp_no_symbol", "adrp x0, @PAGE");
    report("adr_fp", "adr d0, quad\n" + data);
    report("adrp_page", "adrp x0, quad@PAGE\n" + data);
    report("adr_near", "adr x1, near\nnear:\n");
    report("ldr_x", ".text\n    ldr x16, [x16, :lo12:quad]\n" + data);
    report("ldr_w", ".text\n    ldr w1, [x1, :lo12:wide]\n" + data);
    report("ldr_pageoff", ".text\n    ldr x16, [x16, quad@PAGEOFF]\n" + data);
    report("ldr_odd", ".text\n    ldr x0, [x0, :lo12:odd]\n" + data);
    report("str_x", ".text\n    str x0, [x1, :lo12:quad]\n" + data);
    report("str_w", ".text\n    str w1, [x1, :lo12:wide]\n" + data);
    report("add_pageoff_in_sub", ".text\n    sub x0, x1, :lo12:quad\n" + data);
    report("ldr_bad_mem", ".text\n    ldr x0, :lo12:quad\n" + data);
    report("ldr_empty_mem", ".text\n    ldr x0, []\n    ldr x0, [x0, :lo12:quad]\n" + data);
    report("ldr_missing", ".text\n    ldr :lo12:quad\n" + data);
    report("ldr_fp", ".text\n    ldr d0, [x0, :lo12:quad]\n" + data);
    return 0;
}
`

// TestSelfHostArm64PageOffsetLoads pins the low-12 load and store of a symbol
// in the in-process assembler. The offset is the symbol's page offset scaled by the
// access size, a misaligned target is refused, and a page offset in an
// instruction with no such fixup is refused rather than read as a number.
func TestSelfHostArm64PageOffsetLoads(t *testing.T) {
	target := e2eharness.HostSelfHostTarget()
	if target == "" {
		t.Skip("no native compiler target for this host")
	}
	dir := copySelfHostTree(t)
	if err := os.WriteFile(filepath.Join(dir, "pageoff.fern"), []byte(arm64PageOffsetDriver), 0o644); err != nil {
		t.Fatal(err)
	}
	driver := e2eharness.CachedDriverBinFor(t, dir, "pageoff.fern", target)
	cmd := exec.Command(driver)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("driver: %v\n%s", err, stderr.String())
	}
	for _, want := range []string{
		"add_short [add: no form takes the operands x0, :lo12:quad]\n",
		"add_mixed [add: no form takes the operands w0, x1, quad@PAGEOFF]\n",
		"add_zr [add: no form takes the operands xzr, x0, :lo12:quad]\n",
		"add_x 2432705504\n",
		"add_w 285220929\n",
		"add_wsp 285220927\n",
		"adrp_short [adrp: no form takes the operands x0]\n",
		"adrp_w [adrp: no form takes the operands w0, quad]\n",
		"adrp_no_symbol [adrp:operands]\n",
		"adr_fp [adr: no form takes the operands d0, quad]\n",
		// adrp x0 from page 1 to page 32; adr x1 to the following word.
		"adrp_page 4026532064\n",
		"adr_near 268435489\n",
		// ldr x16, [x16, #8]: 0xf9400610.
		"ldr_x 4181722640\n",
		// ldr w1, [x1, #16]: 0xb9401021.
		"ldr_w 3107983393\n",
		"ldr_pageoff 4181722640\n",
		"ldr_odd [ldr:align:odd]\n",
		// str x0, [x1, #8]: 0xf9000420.
		"str_x 4177527840\n",
		// str w1, [x1, #16]: 0xb9001021.
		"str_w 3103789089\n",
		"add_pageoff_in_sub [sub: no form takes the operands x0, x1, :lo12:quad]\n",
		"ldr_bad_mem [ldr: no form takes the operands x0, :lo12:quad]\n",
		"ldr_empty_mem [",
		"ldr_missing [",
		"ldr_fp [ldr: no form takes the operands d0, [x0, :lo12:quad]]\n",
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("driver output lacks %q:\n%s", want, out)
		}
	}
}
