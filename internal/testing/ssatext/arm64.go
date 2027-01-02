package ssatext

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ARM64 is the text of the arm64 emitter for Linux.
var ARM64 = newARM64()

// The registers are x0 to x30, sp, and v0 to v31.
const (
	armFP, armLR, armSP, armV = 29, 30, 31, 32
)

func newARM64() *ISA {
	var regs []string
	for i := range 31 {
		regs = append(regs, "x"+strconv.Itoa(i))
	}
	regs = append(regs, "sp")
	for i := range 32 {
		regs = append(regs, "v"+strconv.Itoa(i))
	}
	const ints, floats = 0x3ff << 19, 0xff << (armV + 8)
	m := &ISA{
		name:        "arm64",
		comment:     "//",
		note:        "//@ ",
		jump:        "b",
		targetFirst: true,
		regs:        regs,
		sp:          armSP,
		fp:          armFP,
		saved:       ints | 1<<armFP | floats,
		restored:    ints | 1<<armFP | 1<<armLR | floats,
		results:     []int8{0, 1, 2, 3, 4, armV},
		returned:    []int8{0, armV},
		exits:       []int64{93, 94},
		argSize:     16,
		linkReg:     armLR,
		bases:       1<<armSP | 1<<armFP | 1<<16,
		probe:       []string{"sub sp, sp, #4096", "str xzr, [sp, #0]", "sub x16, x16, #4096", "cmp x16, #4095", "b.hi LOOP", "sub sp, sp, x16"},
		probeReg:    16,
		decode:      decodeARM64,
	}
	m.place = func(s string) (place, bool) {
		o, _, err := armOperand(s)
		switch {
		case err != nil:
			return place{}, false
		case o.kind == regOperand:
			return place{reg: o.reg, valid: true}, true
		case o.kind == memOperand && (o.base == armFP || o.base == armSP) && o.index < 0:
			return place{reg: -1, disp: o.disp, entry: o.base == armSP, valid: true}, true
		}
		return place{}, false
	}
	return m
}

func armReg(s string) (operand, bool) {
	reg := func(r, size int) (operand, bool) {
		return operand{kind: regOperand, reg: int8(r), base: -1, index: -1, size: uint8(size)}, true
	}
	switch s {
	case "":
		return operand{}, false
	case "sp", "wsp":
		return reg(armSP, 8)
	case "xzr", "wzr":
		return operand{kind: immOperand}, true
	case "lr":
		return reg(armLR, 8)
	}
	digits, rest := s[1:], ""
	if i := strings.IndexAny(digits, ".["); i >= 0 {
		digits, rest = digits[:i], digits[i:]
	}
	n, err := strconv.Atoi(digits)
	if err != nil || n < 0 || n > 31 {
		return operand{}, false
	}
	size, ok := map[byte]int{'x': 8, 'w': 4, 'b': 1, 'h': 2, 's': 4, 'd': 8, 'q': 16, 'v': 16}[s[0]]
	if !ok || rest != "" && s[0] != 'v' || s[0] == 'v' && rest == "" && len(s) < 2 {
		return operand{}, false
	}
	if s[0] == 'x' || s[0] == 'w' {
		if n == 31 {
			return operand{}, false
		}
		return reg(n, size)
	}
	return reg(armV+n, size)
}

func armImm(s string) (int64, bool) {
	s = strings.TrimPrefix(s, "#")
	if n, err := strconv.ParseInt(s, 0, 64); err == nil {
		return n, true
	}
	if u, err := strconv.ParseUint(s, 0, 64); err == nil {
		return int64(u), true
	}
	return 0, false
}

// armOperand reads one operand. before is true for an address that changes its
// base before the access.
func armOperand(s string) (o operand, before bool, err error) {
	bad := fmt.Errorf("unknown operand %q", s)
	if r, ok := armReg(s); ok {
		return r, false, nil
	}
	if n, ok := armImm(s); ok {
		return operand{kind: immOperand, disp: n}, false, nil
	}
	if s[0] != '[' {
		if strings.ContainsAny(s, "{}[] ") {
			return operand{}, false, bad
		}
		return operand{kind: nameOperand, name: s}, false, nil
	}
	s, before = strings.CutSuffix(s, "!")
	parts := splitOperands(strings.TrimSuffix(s[1:], "]"))
	o = operand{kind: memOperand, base: -1, index: -1}
	for i, w := range parts {
		r, isReg := armReg(w)
		n, isImm := armImm(w)
		switch {
		case i == 0 && isReg && r.kind == regOperand:
			o.base = r.reg
		case i == 1 && isReg && r.kind == regOperand:
			o.index = r.reg
		case i == 1 && isReg: // the zero register
		case i == 1 && isImm:
			o.disp = n
		case i == 1 && strings.HasPrefix(w, ":lo12:"):
		case i == 2: // the extension of the index
		default:
			return operand{}, false, bad
		}
	}
	return o, before, nil
}

// armOperands reads the operands of an instruction. A list in braces gives one
// operand for each register, and a shift or an extension gives none.
func armOperands(rest string) (out []operand, lists int, before bool, shift string, err error) {
	for _, w := range splitOperands(rest) {
		if w[0] == '{' {
			end := strings.IndexByte(w, '}')
			if end < 0 {
				return nil, 0, false, "", fmt.Errorf("unknown operand %q", w)
			}
			for _, x := range splitOperands(w[1:end]) {
				from, to, isRange := strings.Cut(x, "-")
				r, ok := armReg(strings.TrimSpace(from))
				if !ok {
					return nil, 0, false, "", fmt.Errorf("unknown operand %q", w)
				}
				out = append(out, r)
				lists++
				if isRange {
					last, ok := armReg(strings.TrimSpace(to))
					for ok && r.reg < last.reg {
						r.reg++
						out = append(out, r)
						lists++
					}
				}
			}
			continue
		}
		if kind, _, ok := strings.Cut(w, " "); ok && armShifts[kind] || armShifts[w] {
			shift = w
			continue
		}
		o, b, err := armOperand(w)
		if err != nil {
			return nil, 0, false, "", err
		}
		before = before || b
		out = append(out, o)
	}
	return out, lists, before, shift, nil
}

var (
	armShifts   = set("lsl lsr asr ror msl uxtb uxth uxtw uxtx sxtb sxth sxtw sxtx")
	armCompares = set("cmp cmn tst ccmp ccmn fcmp fcmpe fccmp")
	armBranches = set("beq bne bcs bhs bcc blo bmi bpl bvs bvc bhi bls bge blt bgt ble")
	// These write the first operand and do not read it.
	armWrites = set(`add sub and orr eor bic orn eon adds subs ands bics neg negs mvn mul mneg madd msub smull umull smaddl umaddl smulh umulh sdiv udiv
		adc adcs sbc sbcs ngc ngcs lsl lsr asr ror lslv lsrv asrv rorv extr
		csel csinc csinv csneg cset csetm cinc cinv cneg clz cls rbit rev rev16 rev32 rev64
		sxtw sxth sxtb uxtw uxth uxtb ubfx sbfx ubfiz sbfiz ubfm sbfm crc32b crc32h crc32w crc32x crc32cb crc32cx
		adr adrp movi mvni dup umov smov cnt addv uaddlv umaxv uminv smaxv sminv addp uaddlp saddlp umaxp uminp
		cmeq cmhi cmhs cmgt cmge cmlt cmle cmtst shl sshl ushl ushr sshr shrn uqsub uqadd sqadd sqsub uabd abs sqabs sqneg sabd urhadd srhadd uhadd shadd umax umin smax smin
		ushll ushll2 sshll sshll2 uxtl uxtl2 sxtl sxtl2 xtn sqxtn uqxtn sqxtun ext zip1 zip2 uzp1 uzp2 trn1 trn2 tbl
		fadd fsub fmul fdiv fneg fabs fsqrt fmax fmin fmaxnm fminnm fmadd fmsub fnmadd fnmsub frintz frintp frintm frinta frintn frintx
		fcvt fcvtn fcvtl fcvtl2 fcvtzs fcvtzu fcvtas fcvtms fcvtns fcvtps scvtf ucvtf fcsel fcmeq fcmgt fcmge fcmlt fcmle faddp fmaxnmv fminnmv fmaxv fminv fmaxp fminp fabd
		pmull pmull2 pmul umull2 smull2 aesmc aesimc sha1h sha1su0x not mrs fmulx`)
	// These read and write the first operand.
	armUpdates = set(`bfi bfxil bfm ins bsl bit bif sli sri mla mls fmla fmls aese aesd sha256h sha256h2 sha256su0 sha256su1
		sha1c sha1p sha1m sha1su0 sha1su1 udot sdot tbx xtn2 shrn2 fcvtn2 sqxtn2 uqxtn2 sqxtun2 uadalp sadalp umlal umlal2 smlal eor3`)
	armZeros = set("eor sub")
	armIdle  = set("nop paciasp autiasp pacibsp autibsp bti dmb dsb isb yield hint prfm")
	// The start of a request to valgrind. The four rotations together keep x12.
	armClient = map[string]bool{"ror x12, x12, #3": true, "ror x12, x12, #13": true, "ror x12, x12, #51": true, "ror x12, x12, #61": true}
	// The size of one register of a load or a store, when the name gives it.
	armSizes = map[string]uint8{"b": 1, "h": 2, "sb": 1, "sh": 2, "sw": 4}
)

func decodeARM64(text string) (*inst, error) {
	name, rest, _ := strings.Cut(text, " ")
	rest, _, _ = strings.Cut(rest, "//")
	rest = strings.TrimSpace(rest)
	out := &inst{}
	add := func(x op) { out.ops = append(out.ops, x) }
	r := func(k int8) operand { return operand{kind: regOperand, reg: k, base: -1, index: -1, size: 8} }
	reads := func(list []operand) {
		for _, x := range list {
			if x.kind == regOperand || x.kind == memOperand {
				add(op{kind: readOp, from: x})
			}
		}
	}
	bad := fmt.Errorf("`%s` is an instruction that the check does not know", text)
	if armIdle[name] || armClient[text] {
		return out, nil
	}
	if (name == "ldr") && strings.Contains(rest, ", =") {
		dst, value, _ := strings.Cut(rest, ", =")
		to, ok := armReg(dst)
		if !ok {
			return nil, bad
		}
		if n, ok := armImm(value); ok {
			add(op{kind: constOp, to: to, n: n})
		} else {
			add(op{kind: writeOp, to: to})
		}
		return out, nil
	}
	o, lists, before, shift, err := armOperands(rest)
	if err != nil {
		return nil, fmt.Errorf("`%s`: %v", text, err)
	}
	n := len(o)
	last := func() string { return o[n-1].name }

	switch {
	case name == "ret":
		add(op{kind: retOp})
		return out, nil
	case name == "brk" || name == "udf" || name == "hlt":
		add(op{kind: stopOp})
		return out, nil
	case name == "svc":
		add(op{kind: exitOp, from: r(8)})
		add(op{kind: writeOp, to: r(0)})
		return out, nil
	case n == 0:
		return nil, bad
	case name == "b" && o[0].kind == nameOperand:
		add(op{kind: jumpOp, target: o[0].name})
		return out, nil
	case (strings.HasPrefix(name, "b.") || armBranches[name]) && o[0].kind == nameOperand:
		add(op{kind: branchOp, target: o[0].name})
		return out, nil
	case (name == "cbz" || name == "cbnz" || name == "tbz" || name == "tbnz") && last() != "":
		reads(o[:1])
		add(op{kind: branchOp, target: last()})
		return out, nil
	case name == "bl" && o[0].kind == nameOperand:
		add(op{kind: callOp, target: o[0].name})
		return out, nil
	case name == "blr":
		add(op{kind: callOp, from: o[0]})
		return out, nil
	case name == "br":
		add(op{kind: tableOp, from: o[0]})
		return out, nil
	case strings.HasPrefix(name, "ld") || strings.HasPrefix(name, "st") || strings.HasPrefix(name, "swp") || strings.HasPrefix(name, "cas"):
		if err := armMemory(name, o, lists, before, add); err != nil {
			return nil, fmt.Errorf("`%s`: %v", text, err)
		}
		return out, nil
	case armCompares[name]:
		reads(o)
		return out, nil
	}

	to := o[0]
	if to.kind == immOperand && armWrites[name] { // the zero register
		reads(o[1:])
		return out, nil
	}
	if to.kind != regOperand {
		return nil, bad
	}
	mask := func(v int64) int64 {
		if to.size == 4 {
			return v & math.MaxUint32
		}
		return v
	}
	lsl := int64(0)
	if k, ok := strings.CutPrefix(shift, "lsl "); ok {
		lsl, _ = armImm(k)
	}
	element := strings.Contains(rest, "[")
	switch {
	case (name == "mov" || name == "movz") && n == 2 && o[1].kind == immOperand && !element:
		add(op{kind: constOp, to: to, n: mask(o[1].disp << lsl)})
	case name == "movn" && n == 2 && o[1].kind == immOperand:
		add(op{kind: constOp, to: to, n: mask(^(o[1].disp << lsl))})
	case name == "movk" && n == 2 && o[1].kind == immOperand:
		add(op{kind: insertOp, to: to, n: o[1].disp, index: int8(lsl)})
	case name == "fmov" && n == 2 && o[1].kind == immOperand:
		if o[1].disp == 0 {
			add(op{kind: constOp, to: to})
		} else {
			add(op{kind: writeOp, to: to})
		}
	case name == "fmov" && n == 2 && o[1].kind == nameOperand:
		add(op{kind: writeOp, to: to})
	case name == "movi" && n == 2 && o[1].disp == 0:
		add(op{kind: constOp, to: to})
	case (name == "mov" || name == "fmov") && n == 2 && !element:
		add(op{kind: copyOp, to: to, from: o[1], partial: to.size == 4})
	case (name == "mov" || name == "ins") && n == 2: // an insert in lane 0 starts a new value
		if dst := splitOperands(rest)[0]; strings.Contains(dst, "[") && !strings.HasSuffix(dst, "[0]") {
			reads(o)
		} else {
			reads(o[1:])
		}
		add(op{kind: writeOp, to: to})
	case name == "sxtw" && n == 2:
		add(op{kind: copyOp, to: to, from: o[1], partial: true})
	case (name == "add" || name == "sub") && n == 3 && to.size == 8 && to.reg < armV && o[1].kind == regOperand && o[2].kind == immOperand && (shift == "" || lsl != 0):
		d := o[2].disp << lsl
		if name == "sub" {
			d = -d
		}
		add(op{kind: addressOp, to: to, from: operand{kind: memOperand, base: o[1].reg, index: -1, disp: d}})
	case armZeros[name] && n == 3 && o[1] == o[2] && o[1].kind == regOperand && shift == "":
		add(op{kind: constOp, to: to})
	case name == "and" && to.reg == armSP:
		add(op{kind: alignOp, to: to})
	case armWrites[name]:
		reads(o[1:])
		add(op{kind: writeOp, to: to})
	case armUpdates[name]:
		reads(o)
		add(op{kind: writeOp, to: to})
	default:
		return nil, bad
	}
	return out, nil
}

// armMemory decodes a load or a store.
func armMemory(name string, o []operand, lists int, before bool, add func(op)) error {
	at := -1
	for i, x := range o {
		if x.kind == memOperand {
			at = i
		}
	}
	if at < 1 {
		return fmt.Errorf("no address")
	}
	mem := o[at]
	base := operand{kind: regOperand, reg: mem.base, base: -1, index: -1, size: 8}
	move := func(d int64) {
		add(op{kind: addressOp, index: 7, to: base, from: operand{kind: memOperand, base: mem.base, index: -1, disp: d}})
	}
	if before {
		move(mem.disp)
		mem.disp = 0
	}
	regs := o[:at]
	suffix := strings.TrimLeft(name[2:], "u")
	suffix = strings.TrimPrefix(strings.TrimPrefix(suffix, "r"), "ur")
	size := armSizes[suffix]
	single := strings.HasPrefix(name, "ldr") || strings.HasPrefix(name, "ldur") || strings.HasPrefix(name, "str") || strings.HasPrefix(name, "stur")
	pair := name == "ldp" || name == "stp" || name == "ldnp" || name == "stnp"
	switch {
	case single || pair:
		load := name[0] == 'l'
		for i, x := range regs {
			m := mem
			m.size = x.size
			if x.kind == immOperand {
				m.size = 8
			}
			if size != 0 {
				m.size = size
			}
			m.disp += int64(i) * int64(m.size)
			whole := m.size >= 8
			switch {
			case load && x.kind == immOperand:
				add(op{kind: readOp, from: m})
			case load:
				add(op{kind: copyOp, index: int8(i), to: x, from: m, partial: !whole})
			case x.kind == immOperand:
				add(op{kind: constOp, index: int8(i), to: m})
			default:
				add(op{kind: copyOp, index: int8(i), to: m, from: x, partial: !whole})
			}
		}
	case lists > 0:
		m := mem
		m.size = 16
		for i, x := range regs {
			if name[0] == 'l' {
				add(op{kind: readOp, from: m})
				add(op{kind: writeOp, index: int8(i), to: x})
			} else {
				add(op{kind: readOp, from: x})
				add(op{kind: writeOp, index: int8(i), to: m})
			}
			m.disp += 16
		}
	default: // the atomic forms: the last register before the address is the result
		for _, x := range append(regs[:len(regs):len(regs)], mem) {
			if x.kind != immOperand {
				add(op{kind: readOp, from: x})
			}
		}
		for i, x := range regs {
			if x.kind == regOperand && (name[0] == 'l' && i == len(regs)-1 || strings.HasPrefix(name, "cas") && i == 0 || strings.HasPrefix(name, "stxr") && i == 0 || strings.HasPrefix(name, "stlxr") && i == 0 || strings.HasPrefix(name, "swp") && i == 1) {
				add(op{kind: writeOp, to: x})
			}
		}
	}
	if at+1 < len(o) {
		if o[at+1].kind != immOperand {
			add(op{kind: readOp, from: o[at+1]})
			add(op{kind: writeOp, index: 7, to: base})
			return nil
		}
		move(o[at+1].disp)
	}
	return nil
}
