package ssatext

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// X86 is the AT&T text of the x86-64 emitter.
var X86 = newX86()

var x86Regs = []string{
	"rax", "rcx", "rdx", "rbx", "rsp", "rbp", "rsi", "rdi", "r8", "r9", "r10", "r11", "r12", "r13", "r14", "r15",
	"xmm0", "xmm1", "xmm2", "xmm3", "xmm4", "xmm5", "xmm6", "xmm7", "xmm8", "xmm9", "xmm10", "xmm11", "xmm12", "xmm13", "xmm14", "xmm15",
}

const (
	rax, rcx, rdx, rbx, rsp, rbp, rsi, rdi = 0, 1, 2, 3, 4, 5, 6, 7
	r11, xmm0, xmm3                        = 11, 16, 19
)

// x86Names gives the number and the size of each register name.
var x86Names = func() map[string][2]int8 {
	out := map[string][2]int8{}
	for i, n := range x86Regs {
		k := int8(i)
		switch {
		case i >= xmm0:
			out[n] = [2]int8{k, 16}
			out["y"+n[1:]] = [2]int8{k, 32}
		case i >= 8:
			out[n], out[n+"d"], out[n+"w"], out[n+"b"] = [2]int8{k, 8}, [2]int8{k, 4}, [2]int8{k, 2}, [2]int8{k, 1}
		case i < 4:
			out[n], out["e"+n[1:]], out[n[1:]] = [2]int8{k, 8}, [2]int8{k, 4}, [2]int8{k, 2}
			out[n[1:2]+"l"], out[n[1:2]+"h"] = [2]int8{k, 1}, [2]int8{k, 1}
		default:
			out[n], out["e"+n[1:]], out[n[1:]], out[n[1:]+"l"] = [2]int8{k, 8}, [2]int8{k, 4}, [2]int8{k, 2}, [2]int8{k, 1}
		}
	}
	return out
}()

func newX86() *ISA {
	m := &ISA{
		name:     "x86-64",
		comment:  "#",
		note:     "#@ ",
		jump:     "jmp",
		regs:     x86Regs,
		sp:       rsp,
		fp:       rbp,
		saved:    1<<rbx | 1<<rbp | 0xf<<12,
		results:  []int8{rax, rdx, rcx, r11, xmm0, xmm3},
		returned: []int8{rax, xmm3},
		exits:    []int64{60, 231},
		pushed:   8,
		argSize:  8,
		linkReg:  -1,
		bases:    1<<rsp | 1<<rbp,
		restored: 1<<rbx | 1<<rbp | 0xf<<12,
		probe:    []string{"subq $4096, %rsp", "movq $0, (%rsp)", "subq $4096, %r11", "cmpq $4095, %r11", "ja LOOP", "subq %r11, %rsp"},
		probeReg: r11,
		decode:   decodeX86,
	}
	m.place = func(s string) (place, bool) {
		o, err := x86Operand(s)
		switch {
		case err != nil:
			return place{}, false
		case o.kind == regOperand:
			return place{reg: o.reg, valid: true}, true
		case o.kind == memOperand && (o.base == rbp || o.base == rsp) && o.index < 0:
			return place{reg: -1, disp: o.disp, entry: o.base == rsp, valid: true}, true
		}
		return place{}, false
	}
	return m
}

func x86Operand(s string) (operand, error) {
	s = strings.TrimPrefix(s, "*")
	bad := fmt.Errorf("unknown operand %q", s)
	if s == "" {
		return operand{}, bad
	}
	if s[0] == '%' {
		if _, rest, ok := strings.Cut(s, ":"); ok { // a segment override
			_, err := strconv.ParseInt(rest, 0, 64)
			return operand{kind: memOperand, base: -1, index: -1}, err
		}
		r, ok := x86Names[s[1:]]
		if !ok {
			return operand{}, bad
		}
		return operand{kind: regOperand, reg: r[0], base: -1, index: -1, size: uint8(r[1])}, nil
	}
	if s[0] == '$' {
		if u, err := strconv.ParseUint(s[1:], 0, 64); err == nil {
			return operand{kind: immOperand, disp: int64(u)}, nil
		}
		if n, err := strconv.ParseInt(s[1:], 0, 64); err == nil {
			return operand{kind: immOperand, disp: n}, nil
		}
		return operand{kind: nameOperand, name: s[1:]}, nil
	}
	open := strings.IndexByte(s, '(')
	if open < 0 {
		return operand{kind: nameOperand, name: s}, nil
	}
	out := operand{kind: memOperand, base: -1, index: -1}
	if open > 0 {
		n, err := strconv.ParseInt(s[:open], 0, 64)
		if err != nil && !strings.HasSuffix(s, "(%rip)") {
			return operand{}, bad
		}
		out.disp = n
	}
	for i, w := range strings.Split(strings.TrimSuffix(s[open+1:], ")"), ",") {
		w = strings.TrimSpace(w)
		if i == 2 || w == "" || w == "%rip" {
			continue
		}
		r, ok := x86Names[strings.TrimPrefix(w, "%")]
		if !ok {
			return operand{}, bad
		}
		if i == 0 {
			out.base = r[0]
		} else {
			out.index = r[0]
		}
	}
	return out, nil
}

func splitOperands(s string) []string {
	var out []string
	depth, from := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[from:i]))
				from = i + 1
			}
		}
	}
	if rest := strings.TrimSpace(s[from:]); rest != "" {
		out = append(out, rest)
	}
	return out
}

func set(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

var (
	// These read each operand and write only the flags.
	x86Compares = set("cmpq cmpl cmpw cmpb testq testl testw testb ucomisd ucomiss comisd btq btl ptest vptest")
	// These move a whole value.
	x86Moves = set("movabs movabsq movq movaps movups movdqu movdqa movapd movupd movsd vmovdqu vmovdqa vmovups vmovupd vmovaps vmovapd vmovq")
	// These move a value and change its width.
	x86Extends = set("movl movd vmovd movss movslq movsxd movzbl movzbq movzwl movzwq movsbl movsbq movswl movswq")
	// These write the last operand and do not read it.
	x86Writes = set(`leal
		bsrl bsrq bsfl bsfq lzcntl lzcntq tzcntl tzcntq popcntl popcntq
		rorxl rorxq shlxl shlxq shrxl shrxq sarxl sarxq andnl andnq bzhil bzhiq pextq pdepq pextl pdepl bextrl bextrq
		pmovmskb aeskeygenassist pextrb pextrd pextrq pshufd sqrtsd sqrtss roundsd roundss
		cvtsi2sd cvtsi2sdl cvtsi2sdq cvtsi2ss cvtsi2ssq cvtsi2ssl cvttsd2si cvttsd2siq cvttsd2sil cvttss2si cvttss2siq cvtss2sd cvtsd2ss cvtdq2pd cvtdq2ps cvtpd2ps cvtps2pd cvttpd2dq cvttps2dq pextrw movmskps movmskpd sqrtpd sqrtps roundpd roundps pabsb pabsw pabsd aesimc`)
	// These read each operand and write the last one.
	x86Updates = set(`addq addl addw addb subq subl subw subb adcq adcl sbbq sbbl imulq imull andq andl andw andb orq orl orw orb xorq xorl xorw xorb
		shlq shll shrq shrl shrb sarq sarl rolq roll rolw rorq rorl rorw shldq shrdq salq sall
		negq negl notq notl incq incl incb decq decl decb bswapq bswapl btsq btrq btcq btsl btrl btcl adcxq adoxq
		addsd subsd mulsd divsd minsd maxsd addss subss mulss divss minss maxss movlhps movhlps xorpd xorps andpd andps andnpd andnps orpd orps pxor por pand pandn
		pinsrb pinsrw pinsrd pinsrq punpcklqdq punpckhqdq punpcklbw pshufb paddd paddq paddb psubb pcmpeqb pcmpeqd pminub pmaxub pslldq psrldq psllq psrlq pslld psrld
		aesenc aesenclast aesdec aesdeclast pclmulqdq palignr pblendw pblendvb shufps shufpd unpcklpd unpckhpd unpcklps unpckhps
		addpd subpd mulpd divpd minpd maxpd addps subps mulps divps minps maxps cmppd cmpps cmpsd cmpss
		psadbw packsswb packuswb packssdw packusdw pavgb pmaddwd pmulld pmullw psubd psubq
		paddw paddsb paddsw paddusb paddusw psubw psubsb psubsw psubusb psubusw pavgw pmulhw pmulhuw pmuludq phaddd pmaddubsw psllw psrlw psraw psrad
		pminsb pminsw pminsd pminuw pminud pmaxsb pmaxsw pmaxsd pmaxuw pmaxud pcmpeqw pcmpeqq pcmpgtb pcmpgtw pcmpgtd pcmpgtq
		punpcklwd punpckldq punpckhbw punpckhwd punpckhdq
		sha256rnds2 sha256msg1 sha256msg2 sha1rnds4 sha1nexte sha1msg1 sha1msg2 crc32q crc32b crc32l`)
	// A result that does not depend on an operand that appears twice.
	x86Zeros = set("xorq xorl subq subl pxor xorps xorpd")
	x86Ones  = set("pcmpeqb pcmpeqd sbbq sbbl")
	x86Idle  = set("cld std vzeroupper mfence lfence sfence pause nop endbr64")
)

var x86Syscall = func() []op {
	r := func(k int8) operand { return operand{kind: regOperand, reg: k, base: -1, index: -1, size: 8} }
	return []op{{kind: exitOp, from: r(rax)}, {kind: writeOp, to: r(rax)}, {kind: forgetOp, to: r(rcx)}, {kind: forgetOp, to: r(r11)}}
}()

func decodeX86(text string) (*inst, error) {
	name, rest, _ := strings.Cut(text, " ")
	repeat := false
	switch name {
	case "rep", "repe", "repne", "lock", "notrack":
		repeat = strings.HasPrefix(name, "rep")
		name, rest, _ = strings.Cut(strings.TrimSpace(rest), " ")
	}
	var o []operand
	for _, w := range splitOperands(rest) {
		x, err := x86Operand(w)
		if err != nil {
			return nil, fmt.Errorf("`%s`: %v", text, err)
		}
		o = append(o, x)
	}
	r := func(k int8) operand { return operand{kind: regOperand, reg: k, base: -1, index: -1, size: 8} }
	frame := func(disp int64) operand { return operand{kind: memOperand, base: rsp, index: -1, size: 8, disp: disp} }
	out := &inst{}
	add := func(x op) { out.ops = append(out.ops, x) }
	reads := func(list []operand) {
		for _, x := range list {
			if x.kind == regOperand || x.kind == memOperand {
				add(op{kind: readOp, from: x})
			}
		}
	}
	bad := fmt.Errorf("`%s` is an instruction that the check does not know", text)
	n := len(o)

	switch {
	case name == "ret":
		add(op{kind: retOp})
		return out, nil
	case name == "ud2" || name == "hlt":
		add(op{kind: stopOp})
		return out, nil
	case x86Idle[name]:
		return out, nil
	case name == "syscall":
		out.ops = x86Syscall
		return out, nil
	case name == "jmp" && n == 1:
		if o[0].kind == nameOperand {
			add(op{kind: jumpOp, target: o[0].name})
		} else {
			add(op{kind: tableOp, from: o[0]})
		}
		return out, nil
	case name[0] == 'j' && n == 1 && o[0].kind == nameOperand:
		add(op{kind: branchOp, target: o[0].name})
		return out, nil
	case name == "call" && n == 1:
		add(op{kind: callOp, from: o[0], target: o[0].name})
		return out, nil
	case name == "pushq" && n == 1:
		if o[0].kind == memOperand && o[0].base == rsp {
			o[0].disp += 8
		}
		add(op{kind: addressOp, to: r(rsp), from: frame(-8)})
		switch o[0].kind {
		case immOperand:
			add(op{kind: constOp, to: frame(0), n: o[0].disp})
		case nameOperand:
			add(op{kind: writeOp, to: frame(0)})
		default:
			add(op{kind: copyOp, to: frame(0), from: o[0]})
		}
		return out, nil
	case name == "popq" && n == 1:
		add(op{kind: copyOp, to: o[0], from: frame(0)})
		add(op{kind: addressOp, to: r(rsp), from: frame(8)})
		return out, nil
	case name == "leave":
		add(op{kind: addressOp, to: r(rsp), from: operand{kind: memOperand, base: rbp, index: -1, disp: 8}})
		add(op{kind: copyOp, to: r(rbp), from: frame(-8)})
		return out, nil
	case name == "cltq" || name == "cwtl":
		add(op{kind: copyOp, to: r(rax), from: r(rax), partial: true})
		return out, nil
	case name == "cltd" || name == "cqto":
		reads([]operand{r(rax)})
		add(op{kind: writeOp, to: r(rdx)})
		return out, nil
	case name == "cpuid" || name == "rdtsc" || name == "xgetbv":
		for i, k := range []int8{rax, rbx, rcx, rdx} {
			add(op{kind: writeOp, to: r(k), index: int8(i)})
		}
		return out, nil
	case n == 0 && (strings.HasPrefix(name, "stos") || strings.HasPrefix(name, "movs")):
		list := []operand{r(rdi), r(rax)}
		if name[0] == 'm' {
			list[1] = r(rsi)
		}
		if repeat {
			list = append(list, r(rcx))
		}
		reads(list)
		for i, x := range list {
			if x.reg != rax {
				add(op{kind: writeOp, to: x, index: int8(i)})
			}
		}
		return out, nil
	case n == 0:
		return nil, bad
	}

	to := o[n-1]
	size := x86Size(name, o)
	for i := range o {
		if o[i].kind == memOperand {
			o[i].size = size
		}
	}
	to = o[n-1]
	same := n >= 2 && o[0].kind == regOperand
	for _, x := range o {
		same = same && x == o[0]
	}
	switch {
	case x86Compares[name]:
		reads(o)
		if name[0] != 'v' && same {
			out.ops = out.ops[:1]
		}
	case to.kind != regOperand && to.kind != memOperand:
		return nil, bad
	case to.kind == regOperand && to.reg == rsp && (name == "subq" || name == "addq") && o[0].kind == immOperand:
		d := o[0].disp
		if name == "subq" {
			d = -d
		}
		add(op{kind: addressOp, to: to, from: frame(d)})
	case to.kind == regOperand && to.reg == rsp && name == "andq":
		add(op{kind: alignOp, to: to})
	case name == "leaq" && n == 2:
		add(op{kind: addressOp, to: to, from: o[0]})
	case x86Moves[name] && n == 2 || name == "movsd" && n == 2:
		switch o[0].kind {
		case immOperand:
			add(op{kind: constOp, to: to, n: o[0].disp})
		case nameOperand:
			add(op{kind: writeOp, to: to})
		default:
			add(op{kind: copyOp, to: to, from: o[0]})
		}
	case x86Extends[name] && n == 2:
		switch o[0].kind {
		case immOperand:
			add(op{kind: constOp, to: to, n: o[0].disp & math.MaxUint32})
		case nameOperand:
			add(op{kind: writeOp, to: to})
		default:
			add(op{kind: copyOp, to: to, from: o[0], partial: true})
		}
	case same && (x86Zeros[name] || name == "vpxor" || name == "vxorpd" || name == "vxorps"):
		add(op{kind: constOp, to: to})
	case name == "vpxor" && n == 3 && o[0] == o[1]:
		add(op{kind: constOp, to: to})
	case (x86Ones[name] || strings.HasPrefix(name, "vpcmpeq")) && (same || n == 3 && o[0] == o[1]):
		add(op{kind: writeOp, to: to})
	case (name == "xchgq" || name == "xchgl") && n == 2 && o[0].kind == regOperand && to.kind == regOperand:
		add(op{kind: swapOp, from: o[0], to: to})
	case (strings.HasPrefix(name, "xchg") || name == "xaddq" || name == "xaddl") && n == 2:
		reads(o)
		add(op{kind: writeOp, to: o[0]})
		add(op{kind: writeOp, to: to, index: 1})
	case n == 2 && strings.HasPrefix(name, "cmpxchg"):
		reads(append(o, r(rax)))
		add(op{kind: writeOp, to: to})
		add(op{kind: writeOp, to: r(rax), index: 1})
	case n == 1 && (strings.HasPrefix(name, "idiv") || strings.HasPrefix(name, "div")):
		reads([]operand{o[0], r(rax), r(rdx)})
		add(op{kind: writeOp, to: r(rax)})
		add(op{kind: writeOp, to: r(rdx), index: 1})
	case n == 1 && (name == "mulq" || name == "mull" || name == "imulq" || name == "imull"):
		reads([]operand{o[0], r(rax)})
		add(op{kind: writeOp, to: r(rax)})
		add(op{kind: writeOp, to: r(rdx), index: 1})
	case n == 3 && (name == "mulxq" || name == "mulxl"):
		reads([]operand{o[0], r(rdx)})
		add(op{kind: writeOp, to: o[1]})
		add(op{kind: writeOp, to: o[2], index: 1})
	case strings.HasPrefix(name, "vfmadd") || strings.HasPrefix(name, "vfnmadd") || strings.HasPrefix(name, "vfmsub") || strings.HasPrefix(name, "vfnmsub"):
		reads(o)
		add(op{kind: writeOp, to: to})
	case x86Writes[name] || strings.HasPrefix(name, "set") || name[0] == 'v' || n == 3 && strings.HasPrefix(name, "imul"):
		reads(o[:n-1])
		add(op{kind: writeOp, to: to})
	case x86Updates[name] || strings.HasPrefix(name, "cmov"):
		reads(o)
		add(op{kind: writeOp, to: to})
	case name == "movb" || name == "movw":
		reads(o[:n-1])
		add(op{kind: writeOp, to: to})
	default:
		return nil, bad
	}
	return out, nil
}

// x86Size gives the size of the memory operand: the size of a register
// operand of a move, or 8.
func x86Size(name string, o []operand) uint8 {
	if strings.HasSuffix(name, "sd") || strings.HasSuffix(name, "ss") || strings.HasSuffix(name, "q") && !strings.HasSuffix(name, "dq") {
		return 8
	}
	for _, x := range o {
		if x.kind == regOperand && x.reg >= xmm0 {
			return x.size
		}
	}
	return 8
}
