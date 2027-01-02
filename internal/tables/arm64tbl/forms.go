package arm64tbl

import (
	"fmt"
	"slices"
	"strings"
)

// A Form is the operands of one shape that an instruction takes, in the order
// of the assembly text. Each operand names a class:
//
//	w x        a general register or the zero register
//	W X        a general register or the stack pointer
//	b h s d q  a scalar of the vector register file
//	v.4s       a vector register, and v.s[] one of its lanes
//	{2.4s}     a list of 2 registers that follow each other
//	#0:60*4    a number from 0 to 60 that is a multiple of 4
//	#add #mov64 #bits32 #bytes  a number that the named field can hold
//	lsl/lsr #0:31  a modifier and its number. Parentheses make a number optional.
//	[X, x]     an address, and [X]! one with writeback
//	cond       a condition, and cond! one that has an opposite
//	label page =lit  an operand that the linker or the literal pool supplies
//
// A "?" before the last operand makes it optional. The form "-" has no
// operands. The form "*" is for an instruction that checks its own operands.
type FormGroup struct {
	Mnemonics string
	Forms     []string
}

const (
	arrB    = "8b 16b"
	arrBH   = "8b 16b 4h 8h"
	arrBHS  = "8b 16b 4h 8h 2s 4s"
	arrBHSD = "8b 16b 4h 8h 2s 4s 2d"
	arrF    = "2s 4s 2d"
	arrHF   = "4h 8h 2s 4s 2d"
)

// each gives the form once for each arrangement, in the place of T.
func each(arrs, form string) []string {
	var out []string
	for _, a := range strings.Fields(arrs) {
		out = append(out, strings.ReplaceAll(form, "T", a))
	}
	return out
}

// both gives the forms for 32 bits and for 64 bits: r is w or x, R is W or X,
// #sh is a position in the register and #bits is an immediate of its width.
func both(forms ...string) []string {
	var out []string
	for _, f := range forms {
		out = append(out,
			strings.NewReplacer("r,", "w,", "R,", "W,", "#sh", "#0:31", "#bits", "#bits32", "#mov", "#mov32").Replace(f+","),
			strings.NewReplacer("r,", "x,", "R,", "X,", "#sh", "#0:63", "#bits", "#bits64", "#mov", "#mov64").Replace(f+","))
	}
	for i := range out {
		out[i] = strings.TrimSuffix(out[i], ",")
	}
	return out
}

func esize(arr string) int {
	return map[byte]int{'b': 8, 'h': 16, 's': 32, 'd': 64}[arr[len(arr)-1]]
}

// shifted gives the forms of a shift by an immediate that is less than the
// size of a lane, or from 1 to that size.
func shifted(arrs string, left bool) []string {
	var out []string
	for _, a := range strings.Fields(arrs) {
		lo, hi := 1, esize(a)
		if left {
			lo, hi = 0, esize(a)-1
		}
		out = append(out, fmt.Sprintf("v.%s, v.%s, #%d:%d", a, a, lo, hi))
	}
	return out
}

// address gives the modes of a load or a store of 1<<log bytes.
func address(reg string, log int) []string {
	size := 1 << log
	amount := fmt.Sprintf("#0:%d*%d", log, max(log, 1))
	return []string{
		fmt.Sprintf("%s, [X, ?#0:%d*%d]", reg, 4095*size, size),
		reg + ", [X, #-256:255]",
		reg + ", [X, #-256:255]!",
		reg + ", [X], #-256:255",
		reg + ", [X, x, ?lsl " + amount + "]",
		reg + ", [X, w, uxtw/sxtw (" + amount + ")]",
		reg + ", [X, x, sxtx (" + amount + ")]",
	}
}

func pair(reg string, size int) []string {
	offset := fmt.Sprintf("#%d:%d*%d", -64*size, 63*size, size)
	regs := reg + ", " + reg
	return []string{regs + ", [X, ?" + offset + "]", regs + ", [X, " + offset + "]!", regs + ", [X], " + offset}
}

// lists gives the forms of a load or a store of whole vectors.
func lists(counts []int, arrs string, postIndex bool) []string {
	var out []string
	for _, n := range counts {
		for _, a := range strings.Fields(arrs) {
			f := fmt.Sprintf("{%d.%s}, [X, ?#0:0]", n, a)
			out = append(out, f)
			if postIndex {
				size := 8
				if slices.Contains([]string{"16b", "8h", "4s", "2d"}, a) {
					size = 16
				}
				out = append(out, fmt.Sprintf("{%d.%s}, [X], #%d:%d", n, a, n*size, n*size))
			}
		}
	}
	return out
}

func narrow(from, to []string, tail func(int) string) []string {
	var out []string
	for i := range from {
		f := "v." + to[i] + ", v." + from[i]
		if tail != nil {
			f += tail(esize(to[i]))
		}
		out = append(out, f)
	}
	return out
}

func widen(to, from []string, tail func(int) string) []string {
	var out []string
	for i := range from {
		f := "v." + to[i] + ", v." + from[i]
		if tail != nil {
			f += tail(esize(from[i]))
		}
		out = append(out, f)
	}
	return out
}

var (
	wide     = []string{"8h", "4s", "2d"}
	lowHalf  = []string{"8b", "4h", "2s"}
	highHalf = []string{"16b", "8h", "4s"}

	rightShift = func(size int) string { return fmt.Sprintf(", #1:%d", size) }
	leftShift  = func(size int) string { return fmt.Sprintf(", #0:%d", size-1) }

	logicalShift = "?lsl/lsr/asr/ror #sh"
	addShift     = "?lsl/lsr/asr #sh"

	addRegister = both("r, r, r, "+addShift, "R, R, #add", "R, R, #-4095:4095, lsl #0:12*12")
	setRegister = both("r, r, r, "+addShift, "r, R, #add", "r, R, #-4095:4095, lsl #0:12*12")
	extended    = []string{
		"W, w, ?uxtb/uxth/uxtw/uxtx/sxtb/sxth/sxtw/sxtx/lsl (#0:4)",
		"X, w, uxtb/uxth/uxtw/sxtb/sxth/sxtw (#0:4)",
		"X, x, ?uxtx/sxtx/lsl (#0:4)",
	}
)

func prefixed(wd, xd string, forms []string) []string {
	var out []string
	for _, f := range forms {
		if strings.HasPrefix(f, "W") {
			out = append(out, wd+", "+f)
		} else {
			out = append(out, xd+", "+f)
		}
	}
	return out
}

var Forms = []FormGroup{
	{"nop yield paciasp autiasp xpaclri wfe wfi eret", []string{"-"}},
	{"ret", []string{"-", "x"}},
	{"svc hvc smc brk", []string{"#0:65535"}},
	{"br blr", []string{"x"}},
	{"bti isb dmb dsb", []string{"*"}},
	{"msr", []string{"label, #0:15", "label, x"}},
	{"mrs", []string{"x, label"}},
	{"irg", []string{"X, X"}},
	{"stg stzg", []string{"X, [X], #-4096:4080*16"}},
	{"b bl", []string{"label"}},
	{"cbz cbnz", both("r, label")},
	{"tbz tbnz", both("r, #sh, label")},
	{"adr adrp", []string{"x, label"}},

	{"mov", slices.Concat(both("r, r", "R, R", "r, #mov"), []string{"W, #bits32", "X, #bits64"})},
	{"movz movn", []string{"w, #0:65535, ?lsl #0:16*16", "x, #0:65535, ?lsl #0:48*16"}},
	{"movk", []string{"w, #0:65535, ?lsl #0:16*16", "x, #0:65535, ?lsl #0:48*16"}},

	{"add", slices.Concat(addRegister, prefixed("W", "X", extended), []string{"W, W, page", "X, X, page"}, each(arrBHSD, "v.T, v.T, v.T"))},
	{"sub", slices.Concat(addRegister, prefixed("W", "X", extended), each(arrBHSD, "v.T, v.T, v.T"))},
	{"adds subs", slices.Concat(setRegister, prefixed("w", "x", extended))},
	{"cmp cmn", slices.Concat(both("r, r, "+addShift, "R, #add", "R, #-4095:4095, lsl #0:12*12"), extended)},
	{"neg", slices.Concat(both("r, r, "+addShift), each(arrBHSD, "v.T, v.T"))},
	{"negs", both("r, r, " + addShift)},
	{"and orr eor", slices.Concat(both("r, r, r, "+logicalShift, "R, r, #bits"), each(arrB, "v.T, v.T, v.T"))},
	{"ands", both("r, r, r, "+logicalShift, "r, r, #bits")},
	{"bic orn", slices.Concat(both("r, r, r, "+logicalShift), each(arrB, "v.T, v.T, v.T"))},
	{"bics eon", both("r, r, r, " + logicalShift)},
	{"tst", both("r, r, "+logicalShift, "r, #bits")},
	{"mvn", slices.Concat(both("r, r, "+logicalShift), each(arrB, "v.T, v.T"))},
	{"adc adcs sbc sbcs udiv sdiv", both("r, r, r")},
	{"mul", slices.Concat(both("r, r, r"), each(arrBHS, "v.T, v.T, v.T"))},
	{"ngc ngcs clz cls rbit rev", both("r, r")},
	{"rev16", slices.Concat(both("r, r"), each(arrB, "v.T, v.T"))},
	{"rev32", slices.Concat([]string{"x, x"}, each(arrBH, "v.T, v.T"))},
	{"rev64", each(arrBHS, "v.T, v.T")},
	{"umulh smulh", []string{"x, x, x"}},
	{"madd msub", both("r, r, r, r")},
	{"smull umull", []string{"x, w, w"}},
	{"smaddl umaddl smsubl umsubl", []string{"x, w, w, x"}},
	{"bfi bfxil ubfiz sbfiz ubfx sbfx", []string{"w, w, #0:31, #1:32", "x, x, #0:63, #1:64"}},
	{"extr", both("r, r, r, #sh")},
	{"ror lsl lsr asr", both("r, r, #sh", "r, r, r")},
	{"csel csinc csinv csneg", both("r, r, r, cond")},
	{"cset csetm", both("r, cond!")},
	{"cinc cinv cneg", both("r, r, cond!")},
	{"ccmp ccmn", both("r, r, #0:15, cond", "r, #0:31, #0:15, cond")},
	{"sxtb sxth", []string{"w, w", "x, w"}},
	{"sxtw", []string{"x, w"}},
	{"uxtb uxth", []string{"w, w", "x, w"}},
	{"crc32b crc32h crc32w", []string{"w, w, w"}},
	{"crc32x", []string{"w, w, x"}},

	{"ldr", slices.Concat(address("w", 2), address("x", 3), address("s", 2), address("d", 3), address("q", 4), []string{"w, [X, page]", "x, [X, page]", "w, =lit", "x, =lit", "s, =lit", "d, =lit"})},
	{"str", slices.Concat(address("w", 2), address("x", 3), address("s", 2), address("d", 3), address("q", 4), []string{"w, [X, page]", "x, [X, page]"})},
	{"ldrb strb", address("w", 0)},
	{"ldrh strh", address("w", 1)},
	{"ldrsb", slices.Concat(address("w", 0), address("x", 0))},
	{"ldrsh", slices.Concat(address("w", 1), address("x", 1))},
	{"ldrsw", address("x", 2)},
	{"ldur stur", []string{"w, [X, ?#-256:255]", "x, [X, ?#-256:255]", "s, [X, ?#-256:255]", "d, [X, ?#-256:255]", "q, [X, ?#-256:255]"}},
	{"ldurb sturb ldurh sturh", []string{"w, [X, ?#-256:255]"}},
	{"ldursb ldursh", both("r, [X, ?#-256:255]")},
	{"ldursw", []string{"x, [X, ?#-256:255]"}},
	{"stp ldp", slices.Concat(pair("w", 4), pair("x", 8), pair("d", 8), pair("q", 16))},
	{"ldxr ldaxr ldar stlr", both("r, [X, ?#0:0]")},
	{"ldxrb ldaxrb ldxrh ldaxrh ldarb ldarh stlrb stlrh", []string{"w, [X, ?#0:0]"}},
	{"stxr stlxr", []string{"w, w, [X, ?#0:0]", "w, x, [X, ?#0:0]"}},
	{"stxrb stlxrb stxrh stlxrh " + strings.Join(LSEMnemonics("b", "h"), " "), []string{"w, w, [X, ?#0:0]"}},
	{strings.Join(LSEMnemonics(""), " "), both("r, r, [X, ?#0:0]")},

	{"fadd fsub fmul fdiv fmin fmax", slices.Concat([]string{"s, s, s", "d, d, d"}, each(arrHF, "v.T, v.T, v.T"))},
	{"fnmul fminnm fmaxnm", []string{"s, s, s", "d, d, d"}},
	{"fmadd fmsub fnmadd fnmsub", []string{"s, s, s, s", "d, d, d, d"}},
	{"fcsel", []string{"s, s, s, cond", "d, d, d, cond"}},
	{"fccmp", []string{"s, s, #0:15, cond", "d, d, #0:15, cond"}},
	{"fcmp fcmpe", []string{"s, s", "d, d", "s, #0.0", "d, #0.0"}},
	{"fneg fabs fsqrt frintm frintp frintz frinta frintn", slices.Concat([]string{"s, s", "d, d"}, each(arrF, "v.T, v.T"))},
	{"frintx frinti", each(arrF, "v.T, v.T")},
	{"fcvt", []string{"d, s", "s, d"}},
	{"fcvtzs fcvtzu", slices.Concat([]string{"w, s", "x, s", "w, d", "x, d"}, each(arrF, "v.T, v.T"))},
	{"scvtf ucvtf", slices.Concat([]string{"s, w", "s, x", "d, w", "d, x"}, each(arrF, "v.T, v.T"))},
	{"fmov", []string{"d, d", "s, s", "d, x", "x, d", "s, w", "w, s", "s, #0.0", "d, #0.0", "s, #fp", "d, #fp"}},

	{"umov", []string{"w, v.b[]", "w, v.h[]", "w, v.s[]", "x, v.d[]"}},
	{"smov", []string{"w, v.b[]", "w, v.h[]", "x, v.b[]", "x, v.h[]", "x, v.s[]"}},
	{"ins", []string{"v.b[], w", "v.h[], w", "v.s[], w", "v.d[], x", "v.b[], v.b[]", "v.h[], v.h[]", "v.s[], v.s[]", "v.d[], v.d[]"}},
	{"dup", slices.Concat([]string{"s, v.s[]", "d, v.d[]", "v.2d, x", "v.2d, v.d[]"},
		each(arrBHS, "v.T, w"), each(arrB, "v.T, v.b[]"), each("4h 8h", "v.T, v.h[]"), each("2s 4s", "v.T, v.s[]"))},
	{"movi", slices.Concat(each(arrB, "v.T, #0:255, ?lsl #0:0"), each("4h 8h", "v.T, #0:255, ?lsl #0:8*8"), each("2s 4s", "v.T, #0:255, ?lsl #0:24*8"), []string{"v.2d, #bytes"})},
	{"ld1 st1", lists([]int{1, 2, 3, 4}, arrBHSD+" 1d", true)},
	{"ld2 st2", lists([]int{2}, arrBHSD, true)},
	{"ld3 st3", lists([]int{3}, arrBHSD, true)},
	{"ld4 st4", lists([]int{4}, arrBHSD, true)},
	{"ld1r", lists([]int{1}, arrBHSD+" 1d", false)},

	{"cmeq cmgt cmge", slices.Concat(each(arrBHSD, "v.T, v.T, v.T"), each(arrBHSD, "v.T, v.T, #0:0"))},
	{"cmle cmlt", each(arrBHSD, "v.T, v.T, #0:0")},
	{"cmtst cmhi cmhs sshl ushl sqadd uqadd sqsub uqsub addp zip1 zip2 uzp1 uzp2 trn1 trn2", each(arrBHSD, "v.T, v.T, v.T")},
	{"smax smin umax umin srhadd urhadd", each(arrBHS, "v.T, v.T, v.T")},
	{"bsl bit bif", each(arrB, "v.T, v.T, v.T")},
	{"abs", each(arrBHSD, "v.T, v.T")},
	{"not cnt", each(arrB, "v.T, v.T")},
	{"fcmeq fcmge fcmgt", slices.Concat(each(arrHF, "v.T, v.T, v.T"), each(arrF, "v.T, v.T, #0.0"))},
	{"fcmle fcmlt", each(arrF, "v.T, v.T, #0.0")},
	{"fmla fmls faddp", each(arrHF, "v.T, v.T, v.T")},
	{"shl sli", shifted(arrBHSD, true)},
	{"sshr ushr sri", shifted(arrBHSD, false)},
	{"addv smaxv sminv umaxv uminv", []string{"b, v.8b", "b, v.16b", "h, v.4h", "h, v.8h", "s, v.4s"}},
	{"saddlv uaddlv", []string{"h, v.8b", "h, v.16b", "s, v.4h", "s, v.8h", "d, v.4s"}},
	{"saddlp uaddlp sadalp uadalp", []string{"v.4h, v.8b", "v.8h, v.16b", "v.2s, v.4h", "v.4s, v.8h", "v.1d, v.2s", "v.2d, v.4s"}},
	{"pmull", []string{"v.8h, v.8b, v.8b", "v.1q, v.1d, v.1d"}},
	{"pmull2", []string{"v.8h, v.16b, v.16b", "v.1q, v.2d, v.2d"}},
	{"sdot udot", []string{"v.2s, v.8b, v.8b", "v.4s, v.16b, v.16b"}},
	{"aese aesd aesmc aesimc", []string{"v.16b, v.16b"}},
	{"sha1c sha1p sha1m", []string{"q, s, v.4s"}},
	{"sha1h", []string{"s, s"}},
	{"sha256h sha256h2", []string{"q, q, v.4s"}},
	{"sha256su0 sha1su1", []string{"v.4s, v.4s"}},
	{"sha256su1 sha1su0", []string{"v.4s, v.4s, v.4s"}},
	{"ext", []string{"v.8b, v.8b, v.8b, #0:7", "v.16b, v.16b, v.16b, #0:15"}},
	{"tbl tbx", slices.Concat(each(arrB, "v.T, {1.16b}, v.T"), each(arrB, "v.T, {2.16b}, v.T"), each(arrB, "v.T, {3.16b}, v.T"), each(arrB, "v.T, {4.16b}, v.T"))},
	{"xtn sqxtn sqxtun", narrow(wide, lowHalf, nil)},
	{"xtn2 sqxtn2 sqxtun2", narrow(wide, highHalf, nil)},
	{"shrn", narrow(wide, lowHalf, rightShift)},
	{"shrn2", narrow(wide, highHalf, rightShift)},
	{"sshll ushll", widen(wide, lowHalf, leftShift)},
	{"sshll2 ushll2", widen(wide, highHalf, leftShift)},
	{"sxtl uxtl", widen(wide, lowHalf, nil)},
	{"sxtl2 uxtl2", widen(wide, highHalf, nil)},
	{"fcvtl", []string{"v.4s, v.4h", "v.2d, v.2s"}},
	{"fcvtl2", []string{"v.4s, v.8h", "v.2d, v.4s"}},
	{"fcvtn", []string{"v.4h, v.4s", "v.2s, v.2d"}},
	{"fcvtn2", []string{"v.8h, v.4s", "v.4s, v.2d"}},
}
