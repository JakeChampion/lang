package arm64tbl

import "strings"

type Family struct {
	Name  string
	Doc   string
	Probe string
	Base  string
	Ops   []ScalarOp
	// Feature is the feature that a row needs when it names none.
	Feature Feature
}

// FeatureOf is the feature that a row of the family needs.
func (f Family) FeatureOf(o ScalarOp) Feature {
	if o.Feature != "" {
		return o.Feature
	}
	return f.Feature
}

type ScalarOp struct {
	Mnemonic string
	Word     uint32
	Probe    string
	Layout   bool
	// Feature is set where the row needs another feature than its family.
	Feature Feature
	// Hint marks an instruction in the HINT space. A CPU without the
	// feature runs it as a NOP.
	Hint bool
}

func (f Family) ProbeFor(o ScalarOp) string {
	p := o.Probe
	if p == "" {
		p = f.Probe
	}
	return strings.Replace(p, "%s", o.Mnemonic, 1)
}

var Scalar = []Family{
	{Name: "fixed", Feature: V8_0, Doc: "no operands", Probe: "%s",
		Ops: []ScalarOp{{Mnemonic: "ret"}, {Mnemonic: "nop"}, {Mnemonic: "yield"}, {Mnemonic: "paciasp", Feature: PAuth, Hint: true}, {Mnemonic: "autiasp", Feature: PAuth, Hint: true}, {Mnemonic: "xpaclri", Feature: PAuth, Hint: true}, {Mnemonic: "wfe"}, {Mnemonic: "wfi"}, {Mnemonic: "eret"}}},
	{Name: "sys", Feature: V8_0, Doc: "an imm16 exception class", Probe: "%s #1", Ops: []ScalarOp{{Mnemonic: "svc"}, {Mnemonic: "hvc"}, {Mnemonic: "smc"}, {Mnemonic: "brk"}}},
	{Name: "indirect", Feature: V8_0, Doc: "branch to a register", Probe: "%s x5", Ops: []ScalarOp{{Mnemonic: "br"}, {Mnemonic: "blr"}}},
	{Name: "branch", Feature: V8_0, Doc: "a label", Probe: "%s l0\nl0:", Ops: []ScalarOp{{Mnemonic: "b"}, {Mnemonic: "bl"}}},
	{Name: "cbranch", Feature: V8_0, Doc: "compare a register against zero and branch", Probe: "%s x0, l0\nl0:",
		Ops: []ScalarOp{{Mnemonic: "cbz"}, {Mnemonic: "cbnz"}}},
	{Name: "tbranch", Feature: V8_0, Doc: "test a bit and branch", Probe: "%s x0, #3, l0\nl0:",
		Ops: []ScalarOp{{Mnemonic: "tbz"}, {Mnemonic: "tbnz"}}},

	{Name: "movwide", Feature: V8_0, Doc: "mov and the move-wide trio", Probe: "%s x1, #7",
		Ops: []ScalarOp{{Mnemonic: "mov", Probe: "mov x0, #42"}, {Mnemonic: "movz"}, {Mnemonic: "movk"}, {Mnemonic: "movn"}}},
	{Name: "symaddr", Feature: V8_0, Doc: "PC-relative address of a symbol", Probe: "%s x0, l0\nl0:",
		Ops: []ScalarOp{
			{Mnemonic: "adrp", Probe: "adrp x0, sym\n.section .rodata\nsym:\n.quad 0", Layout: true},
			{Mnemonic: "adr"},
		}},
	{Name: "addsub", Feature: V8_0, Doc: "add/sub in every operand class, and the cmp/cmn aliases", Probe: "%s x0, x1, x2",
		Ops: []ScalarOp{
			{Mnemonic: "add"}, {Mnemonic: "sub"}, {Mnemonic: "adds"}, {Mnemonic: "subs"},
			{Mnemonic: "cmp", Probe: "cmp x1, x2"}, {Mnemonic: "cmn", Probe: "cmn x1, x2"},
		}},
	{Name: "neg", Feature: V8_0, Doc: "sub from the zero register", Probe: "%s x0, x1",
		Ops: []ScalarOp{{Mnemonic: "neg"}, {Mnemonic: "negs"}}},
	{Name: "logical3", Feature: V8_0, Doc: "the logical ops with an immediate form", Probe: "%s x0, x1, x2",
		Ops: []ScalarOp{{Mnemonic: "and"}, {Mnemonic: "orr"}, {Mnemonic: "eor"}}},
	{Name: "logical2", Feature: V8_0, Doc: "flag-setting and negated logicals, with the tst/mvn aliases",
		Probe: "%s x0, x1, x2", Base: "arm64_logical2_base",
		Ops: []ScalarOp{
			{Mnemonic: "ands", Word: 0xEA000000}, {Mnemonic: "bic", Word: 0x8A200000},
			{Mnemonic: "bics", Word: 0xEA200000}, {Mnemonic: "orn", Word: 0xAA200000},
			{Mnemonic: "eon", Word: 0xCA200000},
			{Mnemonic: "tst", Word: 0xEA000000, Probe: "tst x0, x1"},
			{Mnemonic: "mvn", Word: 0xAA200000, Probe: "mvn x0, x1"},
		}},
	{Name: "carry", Feature: V8_0, Doc: "add/sub with carry; ngc/ngcs are the Rn=XZR aliases",
		Probe: "%s x0, x1, x2", Base: "arm64_carry_base",
		Ops: []ScalarOp{
			{Mnemonic: "adc", Word: 0x9A000000}, {Mnemonic: "adcs", Word: 0xBA000000},
			{Mnemonic: "sbc", Word: 0xDA000000}, {Mnemonic: "sbcs", Word: 0xFA000000},
			{Mnemonic: "ngc", Word: 0xDA000000, Probe: "ngc x0, x1"},
			{Mnemonic: "ngcs", Word: 0xFA000000, Probe: "ngcs x0, x1"},
		}},
	{Name: "mulwide", Feature: V8_0, Doc: "the high-half and widening multiplies, and madd",
		Probe: "%s x0, x1, x2", Base: "arm64_mulwide_base",
		Ops: []ScalarOp{
			{Mnemonic: "umulh", Word: 0x9BC07C00}, {Mnemonic: "smulh", Word: 0x9B407C00},
			{Mnemonic: "madd", Word: 0x9B000000, Probe: "madd x0, x1, x2, x3"},
			{Mnemonic: "smull", Word: 0x9B200000, Probe: "smull x0, w1, w2"},
			{Mnemonic: "umull", Word: 0x9BA00000, Probe: "umull x0, w1, w2"},
			{Mnemonic: "smaddl", Word: 0x9B200000, Probe: "smaddl x0, w1, w2, x3"},
			{Mnemonic: "umaddl", Word: 0x9BA00000, Probe: "umaddl x0, w1, w2, x3"},
			{Mnemonic: "smsubl", Word: 0x9B208000, Probe: "smsubl x0, w1, w2, x3"},
			{Mnemonic: "umsubl", Word: 0x9BA08000, Probe: "umsubl x0, w1, w2, x3"},
		}},
	{Name: "muldiv", Feature: V8_0, Doc: "mul, the divides, and msub", Probe: "%s x0, x1, x2",
		Ops: []ScalarOp{{Mnemonic: "mul"}, {Mnemonic: "udiv"}, {Mnemonic: "sdiv"},
			{Mnemonic: "msub", Probe: "msub x0, x1, x2, x3"}}},
	{Name: "bitfield", Feature: V8_0, Doc: "the BFM-family insert aliases", Probe: "%s x0, x1, #4, #8",
		Ops: []ScalarOp{{Mnemonic: "bfi"}, {Mnemonic: "bfxil"}, {Mnemonic: "ubfiz"}, {Mnemonic: "sbfiz"}}},
	{Name: "bfx", Feature: V8_0, Doc: "the BFM-family extract aliases", Probe: "%s x0, x1, #4, #8",
		Ops: []ScalarOp{{Mnemonic: "ubfx"}, {Mnemonic: "sbfx"}}},
	{Name: "extr_ror", Feature: V8_0, Doc: "extract, and ror as its Rn=Rm alias or as RORV", Probe: "%s x0, x1, x2, #12",
		Ops: []ScalarOp{{Mnemonic: "extr"}, {Mnemonic: "ror", Probe: "ror x0, x1, #7"}}},
	{Name: "condsel", Feature: V8_0, Doc: "conditional select and compare, with the inverting aliases",
		Probe: "%s x0, x1, x2, lt", Base: "arm64_condsel_base",
		Ops: []ScalarOp{
			{Mnemonic: "csel", Word: 0x9A800000}, {Mnemonic: "csinc", Word: 0x9A800400},
			{Mnemonic: "csinv", Word: 0xDA800000}, {Mnemonic: "csneg", Word: 0xDA800400},
			{Mnemonic: "cset", Word: 0x9A800400, Probe: "cset x0, ne"},
			{Mnemonic: "csetm", Word: 0xDA800000, Probe: "csetm x0, lt"},
			{Mnemonic: "cinc", Word: 0x9A800400, Probe: "cinc x0, x1, lt"},
			{Mnemonic: "cinv", Word: 0xDA800000, Probe: "cinv x0, x1, lt"},
			{Mnemonic: "cneg", Word: 0xDA800400, Probe: "cneg x0, x1, lt"},
			{Mnemonic: "ccmp", Word: 0xFA400000, Probe: "ccmp x0, x1, #0, eq"},
			{Mnemonic: "ccmn", Word: 0xBA400000, Probe: "ccmn x0, #9, #15, lt"},
		}},
	{Name: "bitops", Feature: V8_0, Doc: "the one-source data-processing ops", Probe: "%s x0, x1",
		Ops: []ScalarOp{{Mnemonic: "clz"}, {Mnemonic: "cls"}, {Mnemonic: "rbit"},
			{Mnemonic: "rev"}, {Mnemonic: "rev16"}, {Mnemonic: "rev32"}}},
	{Name: "shift", Feature: V8_0, Doc: "shifts by immediate (BFM aliases) or by register", Probe: "%s x0, x1, #4",
		Ops: []ScalarOp{{Mnemonic: "lsl"}, {Mnemonic: "lsr"}, {Mnemonic: "asr"}}},
	{Name: "extend", Feature: V8_0, Doc: "the sign/zero extends (BFM aliases)", Probe: "%s x0, w1",
		Ops: []ScalarOp{{Mnemonic: "sxtb"}, {Mnemonic: "sxth"}, {Mnemonic: "sxtw"},
			{Mnemonic: "uxtb", Probe: "uxtb w0, w1"}, {Mnemonic: "uxth", Probe: "uxth w0, w1"}}},

	{Name: "ldst", Feature: V8_0, Doc: "the 32/64-bit and SIMD&FP single-register loads and stores", Probe: "%s x0, [x1, #16]",
		Ops: []ScalarOp{{Mnemonic: "ldr"}, {Mnemonic: "str"}}},
	{Name: "ldst_narrow", Feature: V8_0, Doc: "the byte and halfword accesses, and the sign-extending loads", Probe: "%s w0, [x1, #2]",
		Ops: []ScalarOp{{Mnemonic: "ldrb"}, {Mnemonic: "strb"}, {Mnemonic: "ldrh"}, {Mnemonic: "strh"},
			{Mnemonic: "ldrsb", Probe: "ldrsb x0, [x1, #2]"}, {Mnemonic: "ldrsh", Probe: "ldrsh x0, [x1, #2]"},
			{Mnemonic: "ldrsw", Probe: "ldrsw x0, [x1, #4]"}}},
	{Name: "unscaled", Feature: V8_0, Doc: "the explicit unscaled-offset 32/64-bit and SIMD&FP forms", Probe: "%s x0, [x1, #-8]",
		Ops: []ScalarOp{{Mnemonic: "ldur"}, {Mnemonic: "stur"}}},
	{Name: "unscaled2", Feature: V8_0, Doc: "unscaled byte/halfword accesses and sign-extending loads", Probe: "%s w0, [x1, #-1]",
		Ops: []ScalarOp{{Mnemonic: "ldurb"}, {Mnemonic: "sturb"}, {Mnemonic: "ldurh"}, {Mnemonic: "sturh"},
			{Mnemonic: "ldursb", Probe: "ldursb x0, [x1, #-1]"}, {Mnemonic: "ldursh", Probe: "ldursh x0, [x1, #-2]"},
			{Mnemonic: "ldursw", Probe: "ldursw x0, [x1, #-4]"}}},
	{Name: "pair", Feature: V8_0, Doc: "register pairs in the three addressing modes", Probe: "%s x0, x1, [x2, #16]",
		Ops: []ScalarOp{{Mnemonic: "stp"}, {Mnemonic: "ldp"}}},
	{Name: "excl_ld", Feature: V8_0, Doc: "load-exclusive, plain and acquire", Probe: "%s x0, [x1]",
		Ops: []ScalarOp{{Mnemonic: "ldxr"}, {Mnemonic: "ldaxr"},
			{Mnemonic: "ldxrb", Probe: "ldxrb w0, [x1]"}, {Mnemonic: "ldaxrb", Probe: "ldaxrb w0, [x1]"},
			{Mnemonic: "ldxrh", Probe: "ldxrh w0, [x1]"}, {Mnemonic: "ldaxrh", Probe: "ldaxrh w0, [x1]"}}},
	{Name: "excl_st", Feature: V8_0, Doc: "store-exclusive, plain and release", Probe: "%s w2, x0, [x1]",
		Ops: []ScalarOp{{Mnemonic: "stxr"}, {Mnemonic: "stlxr"},
			{Mnemonic: "stxrb", Probe: "stxrb w2, w0, [x1]"}, {Mnemonic: "stlxrb", Probe: "stlxrb w2, w0, [x1]"},
			{Mnemonic: "stxrh", Probe: "stxrh w2, w0, [x1]"}, {Mnemonic: "stlxrh", Probe: "stlxrh w2, w0, [x1]"}}},
	{Name: "acqrel", Feature: V8_0, Doc: "load-acquire and store-release", Probe: "%s x0, [x1]",
		Ops: []ScalarOp{{Mnemonic: "ldar"}, {Mnemonic: "stlr"},
			{Mnemonic: "ldarb", Probe: "ldarb w0, [x1]"}, {Mnemonic: "ldarh", Probe: "ldarh w0, [x1]"},
			{Mnemonic: "stlrb", Probe: "stlrb w0, [x1]"}, {Mnemonic: "stlrh", Probe: "stlrh w0, [x1]"}}},
	{Name: "barrier", Feature: V8_0, Doc: "the memory and instruction barriers", Probe: "%s ish",
		Ops: []ScalarOp{{Mnemonic: "dmb"}, {Mnemonic: "dsb"}, {Mnemonic: "isb", Probe: "isb"}}},
	{Name: "sysreg", Feature: V8_0, Doc: "system-register reads and writes", Probe: "%s x9, cntvct_el0",
		Ops: []ScalarOp{{Mnemonic: "mrs"}, {Mnemonic: "msr", Probe: "msr tpidr_el0, x9"}}},
	{Name: "memtag", Feature: MTE, Doc: "the memory tag instructions, which run only where the process has a tag check mode", Probe: "%s x0, [x2], #16",
		Ops: []ScalarOp{{Mnemonic: "irg", Probe: "irg x0, x1"}, {Mnemonic: "stg"}, {Mnemonic: "stzg"}}},

	{Name: "fp3", Feature: FP, Doc: "three-register scalar FP; the word is the double-precision form, single clears bit 22",
		Probe: "%s d0, d1, d2", Base: "arm64_fp3_base",
		Ops: []ScalarOp{
			{Mnemonic: "fadd", Word: 0x1E602800}, {Mnemonic: "fsub", Word: 0x1E603800},
			{Mnemonic: "fmul", Word: 0x1E600800}, {Mnemonic: "fdiv", Word: 0x1E601800},
			{Mnemonic: "fnmul", Word: 0x1E608800}, {Mnemonic: "fmin", Word: 0x1E605800},
			{Mnemonic: "fmax", Word: 0x1E604800}, {Mnemonic: "fminnm", Word: 0x1E607800},
			{Mnemonic: "fmaxnm", Word: 0x1E606800},
		}},
	{Name: "fp4", Feature: FP, Doc: "the fused multiply-adds", Probe: "%s d0, d1, d2, d3", Base: "arm64_fp4_base",
		Ops: []ScalarOp{
			{Mnemonic: "fmadd", Word: 0x1F400000}, {Mnemonic: "fmsub", Word: 0x1F408000},
			{Mnemonic: "fnmadd", Word: 0x1F600000}, {Mnemonic: "fnmsub", Word: 0x1F608000},
		}},
	{Name: "fpcond", Feature: FP, Doc: "conditional FP select and compare", Probe: "fcsel d0, d1, d2, lt",
		Ops: []ScalarOp{{Mnemonic: "fcsel"}, {Mnemonic: "fccmp", Probe: "fccmp d0, d1, #15, lt"}}},
	{Name: "fcmp", Feature: FP, Doc: "FP compare, quiet and signalling", Probe: "%s d1, d2",
		Ops: []ScalarOp{{Mnemonic: "fcmp"}, {Mnemonic: "fcmpe"}}},
	{Name: "funary", Feature: FP, Doc: "unary scalar FP; the word is the double-precision form", Probe: "%s d0, d1",
		Base: "arm64_funary_d_base",
		Ops: []ScalarOp{
			{Mnemonic: "fneg", Word: 0x1E614000}, {Mnemonic: "fabs", Word: 0x1E60C000},
			{Mnemonic: "fsqrt", Word: 0x1E61C000}, {Mnemonic: "frintm", Word: 0x1E654000},
			{Mnemonic: "frintp", Word: 0x1E64C000}, {Mnemonic: "frintz", Word: 0x1E65C000},
			{Mnemonic: "frinta", Word: 0x1E664000}, {Mnemonic: "frintn", Word: 0x1E644000},
		}},
	{Name: "fcvt", Feature: FP, Doc: "precision conversion", Probe: "fcvt d0, s1", Ops: []ScalarOp{{Mnemonic: "fcvt"}}},
	{Name: "fcvtz", Feature: FP, Doc: "FP to integer, toward zero", Probe: "%s x0, d1",
		Ops: []ScalarOp{{Mnemonic: "fcvtzs"}, {Mnemonic: "fcvtzu"}}},
	{Name: "cvtf", Feature: FP, Doc: "integer to FP", Probe: "%s d0, x1",
		Ops: []ScalarOp{{Mnemonic: "scvtf"}, {Mnemonic: "ucvtf"}}},
	{Name: "fmov", Feature: FP, Doc: "FP moves between register files and the FP immediate", Probe: "fmov d0, d1",
		Ops: []ScalarOp{{Mnemonic: "fmov"}}},

	{Name: "vecmov", Feature: AdvSIMD, Doc: "lane moves between the vector and general register files", Probe: "%s w0, v1.b[5]",
		Ops: []ScalarOp{{Mnemonic: "umov"}, {Mnemonic: "smov"},
			{Mnemonic: "ins", Probe: "ins v0.b[5], w1"}, {Mnemonic: "dup", Probe: "dup v0.16b, w1"}}},
	{Name: "movi", Feature: AdvSIMD, Doc: "the vector modified immediate", Probe: "movi v0.16b, #7", Ops: []ScalarOp{{Mnemonic: "movi"}}},
	{Name: "vecldst", Feature: AdvSIMD, Doc: "the vector structure loads and stores, over one register or a list", Probe: "%s {v1.16b}, [x0]",
		Ops: []ScalarOp{{Mnemonic: "ld1"}, {Mnemonic: "st1"}, {Mnemonic: "ld1r"},
			{Mnemonic: "ld2", Probe: "ld2 {v1.16b-v2.16b}, [x0]"}, {Mnemonic: "st2", Probe: "st2 {v1.16b-v2.16b}, [x0]"},
			{Mnemonic: "ld3", Probe: "ld3 {v1.16b-v3.16b}, [x0]"}, {Mnemonic: "st3", Probe: "st3 {v1.16b-v3.16b}, [x0]"},
			{Mnemonic: "ld4", Probe: "ld4 {v1.16b-v4.16b}, [x0]"}, {Mnemonic: "st4", Probe: "st4 {v1.16b-v4.16b}, [x0]"}}},
	{Name: "vecext", Feature: AdvSIMD, Doc: "byte extract, the table lookups, the AES rounds and the SHA-1 and SHA-256 instructions", Probe: "ext v0.16b, v1.16b, v2.16b, #5",
		Ops: []ScalarOp{{Mnemonic: "ext"}, {Mnemonic: "tbl", Probe: "tbl v0.16b, {v1.16b}, v2.16b"},
			{Mnemonic: "tbx", Probe: "tbx v0.16b, {v1.16b-v4.16b}, v2.16b"},
			{Mnemonic: "aese", Probe: "aese v0.16b, v1.16b", Feature: AES}, {Mnemonic: "aesmc", Probe: "aesmc v0.16b, v1.16b", Feature: AES},
			{Mnemonic: "aesd", Probe: "aesd v0.16b, v1.16b", Feature: AES}, {Mnemonic: "aesimc", Probe: "aesimc v0.16b, v1.16b", Feature: AES},
			{Mnemonic: "sha256h", Probe: "sha256h q0, q1, v2.4s", Feature: SHA256}, {Mnemonic: "sha256h2", Probe: "sha256h2 q0, q1, v2.4s", Feature: SHA256},
			{Mnemonic: "sha256su0", Probe: "sha256su0 v0.4s, v1.4s", Feature: SHA256}, {Mnemonic: "sha256su1", Probe: "sha256su1 v0.4s, v1.4s, v2.4s", Feature: SHA256},
			{Mnemonic: "sha1c", Probe: "sha1c q0, s1, v2.4s", Feature: SHA1}, {Mnemonic: "sha1p", Probe: "sha1p q0, s1, v2.4s", Feature: SHA1},
			{Mnemonic: "sha1m", Probe: "sha1m q0, s1, v2.4s", Feature: SHA1}, {Mnemonic: "sha1h", Probe: "sha1h s0, s1", Feature: SHA1},
			{Mnemonic: "sha1su0", Probe: "sha1su0 v0.4s, v1.4s, v2.4s", Feature: SHA1}, {Mnemonic: "sha1su1", Probe: "sha1su1 v0.4s, v1.4s", Feature: SHA1}}},
	{Name: "narrow", Feature: AdvSIMD, Doc: "the narrowing moves and shifts, and the FP narrowing and lengthening conversions", Probe: "%s v0.8b, v1.8h",
		Ops: []ScalarOp{{Mnemonic: "xtn"}, {Mnemonic: "xtn2", Probe: "xtn2 v0.16b, v1.8h"},
			{Mnemonic: "shrn", Probe: "shrn v1.8b, v1.8h, #4"}, {Mnemonic: "shrn2", Probe: "shrn2 v0.16b, v1.8h, #3"},
			{Mnemonic: "fcvtn", Probe: "fcvtn v0.2s, v1.2d"}, {Mnemonic: "fcvtn2", Probe: "fcvtn2 v2.4s, v17.2d"},
			{Mnemonic: "fcvtl", Probe: "fcvtl v3.2d, v1.2s"}, {Mnemonic: "fcvtl2", Probe: "fcvtl2 v0.2d, v18.4s"},
			{Mnemonic: "sqxtn"}, {Mnemonic: "sqxtn2", Probe: "sqxtn2 v0.16b, v1.8h"},
			{Mnemonic: "sqxtun"}, {Mnemonic: "sqxtun2", Probe: "sqxtun2 v0.16b, v1.8h"}}},
	{Name: "shll", Feature: AdvSIMD, Doc: "the widening shifts; the word is the packed kind: bit 0 unsigned, bit 1 the `2` suffix, bit 2 an sxtl/uxtl alias",
		Probe: "%s v0.8h, v1.8b, #3", Base: "arm64_gas_shll_kind",
		Ops: []ScalarOp{
			{Mnemonic: "sshll", Word: 0}, {Mnemonic: "sshll2", Word: 2, Probe: "sshll2 v0.8h, v1.16b, #3"},
			{Mnemonic: "ushll", Word: 1}, {Mnemonic: "ushll2", Word: 3, Probe: "ushll2 v0.2d, v1.4s, #17"},
			{Mnemonic: "sxtl", Word: 4, Probe: "sxtl v0.8h, v1.8b"}, {Mnemonic: "sxtl2", Word: 6, Probe: "sxtl2 v0.4s, v1.8h"},
			{Mnemonic: "uxtl", Word: 5, Probe: "uxtl v0.2d, v1.2s"}, {Mnemonic: "uxtl2", Word: 7, Probe: "uxtl2 v0.8h, v1.16b"},
		}},
	{Name: "landing", Feature: BTI, Doc: "a branch target identification landing pad: c for calls, j for jumps",
		Probe: "%s c", Ops: []ScalarOp{{Mnemonic: "bti", Hint: true}}},
	{Name: "lse", Feature: LSE, Doc: "the LSE swap, add, bit clear, bit set and compare-and-swap: plain, acquire, release and both, word or doubleword by register, byte and halfword by suffix",
		Probe: "%s x2, x0, [x1]", Ops: lseOps()},
	{Name: "crc", Feature: CRC32, Doc: "the reflected IEEE CRC-32 steps; the operand width follows the suffix",
		Probe: "%s w0, w1, w2", Base: "arm64_crc_base",
		Ops: []ScalarOp{
			{Mnemonic: "crc32b", Word: 0x1AC04000}, {Mnemonic: "crc32h", Word: 0x1AC04400},
			{Mnemonic: "crc32w", Word: 0x1AC04800}, {Mnemonic: "crc32x", Word: 0x9AC04C00, Probe: "crc32x w0, w1, x2"},
		}},
}

var scalarIndex = func() map[string][2]int {
	m := make(map[string][2]int, 256)
	for fi, f := range Scalar {
		for oi, o := range f.Ops {
			if _, dup := m[o.Mnemonic]; dup {
				panic("arm64tbl: " + o.Mnemonic + " listed twice")
			}
			m[o.Mnemonic] = [2]int{fi, oi}
		}
	}
	return m
}()

// LSEMnemonics is each LSE mnemonic that ends in one of sizes.
func LSEMnemonics(sizes ...string) []string {
	var out []string
	for _, op := range []string{"cas", "swp", "ldadd", "ldclr", "ldset"} {
		for _, order := range []string{"", "a", "l", "al"} {
			for _, size := range sizes {
				out = append(out, op+order+size)
			}
		}
	}
	return out
}

func lseOps() []ScalarOp {
	var ops []ScalarOp
	for _, m := range LSEMnemonics("") {
		ops = append(ops, ScalarOp{Mnemonic: m})
	}
	for _, m := range LSEMnemonics("b", "h") {
		ops = append(ops, ScalarOp{Mnemonic: m, Probe: m + " w2, w0, [x1]"})
	}
	return ops
}
