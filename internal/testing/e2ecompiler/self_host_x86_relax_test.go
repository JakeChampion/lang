package e2ecompiler

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestSelfHostX86GasRelaxation(t *testing.T) {
	nops := func(n int) string { return strings.Repeat("nop\n", n) }
	hexNops := func(n int) string { return strings.Repeat("90", n) }
	// far(n, tail) is n long jumps to a label tail bytes after the last one.
	far := func(n, tail int) string {
		var b strings.Builder
		for k := 0; k < n; k++ {
			d := 5*(n-k-1) + tail
			fmt.Fprintf(&b, "e9%02x%02x%02x%02x", d&255, d>>8&255, d>>16&255, d>>24&255)
		}
		return b.String()
	}
	cases := []struct{ src, want string }{
		{"L:\njmp L", "ebfe"},
		{"L:\njz L", "74fe"},
		{"L:\ncall L", "e8fbffffff"},
		{"jmp L\nret\nL:\nret", "eb01c3c3"},
		{"jne L\nret\nL:\nret", "7501c3c3"},
		{"jmp L\nL:\nret", "eb00c3"},
		{"jmp M\nL: jmp M\nM: ret", "eb02eb00c3"},
		{"jmp L\n" + nops(127) + "L: ret", "eb7f" + hexNops(127) + "c3"},
		{"jmp L\n" + nops(128) + "L: ret", "e980000000" + hexNops(128) + "c3"},
		{"L:\n" + nops(126) + "jmp L", hexNops(126) + "eb80"},
		{"L:\n" + nops(127) + "jmp L", hexNops(127) + "e97cffffff"},
		{"L:\n" + nops(126) + "jz L", hexNops(126) + "7480"},
		{"L:\n" + nops(127) + "jz L", hexNops(127) + "0f847bffffff"},
		{"jmp L1\n" + nops(124) + "jmp L2\nL2:\nL1: ret", "eb7e" + hexNops(124) + "eb00c3"},
		{"jmp L1\n" + nops(125) + "jmp L2\nL1:\n" + nops(200) + "L2: ret", "e982000000" + hexNops(125) + "e9c8000000" + hexNops(200) + "c3"},
		{"jz L1\n" + nops(124) + "jz L2\nL1:\n" + nops(200) + "L2: ret", "0f8482000000" + hexNops(124) + "0f84c8000000" + hexNops(200) + "c3"},
		{"A:\nnop\njmp A\njs L\n" + nops(120) + ".p2align 4\nL: ret", "90ebfd787b" + hexNops(120) + "0f1f00" + "c3"},
		{"A:\n" + nops(140) + "jle A\njno L\n" + nops(120) + ".p2align 4\nL: ret", hexNops(140) + "0f8e6effffff" + "717c" + hexNops(120) + "0f1f4000" + "c3"},
		{"jmp L\n" + nops(8) + "jmp M\n" + nops(124) + ".p2align 3\nM:\n" + nops(200) + "L: ret", "e953010000" + hexNops(8) + "e97e000000" + hexNops(124) + "6690" + hexNops(200) + "c3"},
		// The jumps before jb grow in the first pass, and its target is past a
		// pad. Without that growth the target is behind jb, so jb stays short.
		{strings.Repeat("jmp F\n", 80) + "jb L\n" + nops(10) + ".p2align 6\nL: ret\n" + nops(200) + "F: ret", far(80, 249) + "722e" + hexNops(10) + strings.Repeat("66662e0f1f840000000000", 3) + "0f1f00" + "c3" + hexNops(200) + "c3"},
		// The jumps grow by more than the pad after them, so the code past the
		// pad moves by 64 bytes. jz crosses that point and grows in the next pass.
		{strings.Repeat("jmp F\n", 20) + "jz L\n" + nops(10) + ".p2align 6\njmp X\nX:\n" + nops(110) + "L: ret\n" + nops(200) + "F: ret", far(20, 341) + "0f8486000000" + hexNops(10) + "66662e0f1f84000000000090" + "eb00" + hexNops(110) + "c3" + hexNops(200) + "c3"},
		// jz grows in the second pass and moves the code past the pad by 64
		// bytes. jnz crosses that point backward and grows in the same pass.
		{strings.Repeat("jmp F\n", 23) + "B:\n" + nops(2) + "jz L\n" + nops(6) + ".p2align 6\njmp X\nX:\n" + nops(82) + "jnz B\n" + nops(61) + "L: ret\n" + nops(200) + "F: ret", far(23, 429) + hexNops(2) + "0f84dc000000" + hexNops(6) + strings.Repeat("66662e0f1f840000000000", 5) + "0f1f840000000000" + "eb00" + hexNops(82) + "0f8559ffffff" + hexNops(61) + "c3" + hexNops(200) + "c3"},
	}
	var body strings.Builder
	for i, c := range cases {
		fmt.Fprintf(&body, "    if (relax_hex(%q) != %q) { return %d; }\n", c.src+"\n", c.want, i+1)
	}
	runX86GasWasmSelfTest(t, "x86_gas_relax", `
function relax_hex(src: string): string {
    let a: X86Asm = x86_gas_assemble(src);
    if (a.unknown.len() > 0) { return "unknown"; }
    let digits: string = "0123456789abcdef";
    let out: string = "";
    for c in a.text {
        let b: i32 = c as i32;
        out = out + slice_unchecked(digits, b / 16, b / 16 + 1) + slice_unchecked(digits, b % 16, b % 16 + 1);
    }
    return out;
}
function main(): i32 {
`+body.String()+`    return 0;
}
`)
}

// The jumps before each jb grow in the first pass by more than the distance to
// its target, which is past a pad. So jb stays short in that pass and grows in a
// later one. The second program has its first jb after branch 4096.
func TestSelfHostX86RelaxWaitingBranch(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	driver := buildX86AsmBenchDriver(t, gcc)
	as, objcopy, _ := findGNUToolsX86(t)
	nops := func(n int) string { return strings.Repeat("nop\n", n) }
	for _, c := range []struct{ jumps, blocks int }{{80, 1}, {5000, 1}, {30, 200}} {
		t.Run(fmt.Sprintf("%d/%d", c.jumps, c.blocks), func(t *testing.T) {
			var b strings.Builder
			b.WriteString(".text\n_start:\n")
			for i := 0; i < c.blocks; i++ {
				b.WriteString(strings.Repeat("jmp F\n", c.jumps))
				fmt.Fprintf(&b, "jb L%d\njz L%d\n%s.p2align 6\n%sL%d: ret\n", i, (i+7)%c.blocks, nops(10+i%50), nops(40+i*7%150), i)
			}
			b.WriteString(nops(200) + "F: ret\n")
			got := assembleSelfHostX86(t, driver, runner, b.String())
			want := gnuAsTextX86(t, as, objcopy, t.TempDir(), b.String())
			if !bytes.Equal(got, want) {
				t.Fatalf("self-host text has %d bytes; GNU as text has %d bytes, or the bytes differ", len(got), len(want))
			}
		})
	}
}

func TestSelfHostX86RelaxMovesRows(t *testing.T) {
	nops := strings.Repeat("nop\n", 8)
	src := "jmp L\n" + nops + "jmp M\n" + strings.Repeat("nop\n", 124) +
		".cfi_startproc\n.loc 1 1 1\n.p2align 3\n.cfi_def_cfa_offset 16\n.loc 1 2 1\nM:\n" +
		strings.Repeat("nop\n", 200) + "L: ret\n.cfi_endproc\n"
	runX86GasWasmSelfTest(t, "x86_relax_rows", fmt.Sprintf(`
function main(): i32 {
    let a: X86Asm = x86_gas_assemble(%q);
    if (a.unknown.len() > 0) { return 1; }
    if (a.text.len() != 345) { return 2; }
    if (a.loc_offs.len() != 2 || a.loc_offs[0] != 142 || a.loc_offs[1] != 144) { return 3; }
    if (a.cfi.fde_start.len() != 1 || a.cfi.fde_start[0] != 142) { return 4; }
    if (a.cfi.rule_off.len() != 1 || a.cfi.rule_off[0] != 144) { return 5; }
    if (a.cfi.fde_end.len() != 1 || a.cfi.fde_end[0] != 345) { return 6; }
    if (x86_label_off(a, "M") != 144) { return 7; }
    return 0;
}
`, src))
}
