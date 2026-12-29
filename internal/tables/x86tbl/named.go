package x86tbl

type NamedOp struct {
	ATT             string
	Suffixed        bool
	Prefix, Op, Ext byte
	// No66 marks a 0F 38 or 0F 3A row that has no 66 prefix, as the SHA
	// extensions have none. opOnly packs it as No66Base + Op.
	No66     bool
	ATTProbe string
	// Feature is set where the row needs another feature than its family.
	Feature Feature
}

// No66Base is NO_66 in compiler/x86_native.fern.
const No66Base = 256

type NamedFamily struct {
	Name   string
	Doc    string
	FernFn string
	// Sentinel makes FernFn return an i32 with -1 for an unknown mnemonic.
	// The default is an Option[i32].
	Sentinel bool
	Pack     func(NamedOp) int
	Ops      []NamedOp
	// Feature is the feature that a row needs when it names none.
	Feature Feature
}

// FeatureOf is the feature that a row of the family needs.
func (f NamedFamily) FeatureOf(o NamedOp) Feature {
	if o.Feature != "" {
		return o.Feature
	}
	return f.Feature
}

func (f NamedFamily) PredicateName() string { return "x86_gas_is_" + f.Name }

func pfxOp(o NamedOp) int { return int(o.Prefix)*256 + int(o.Op) }
func opOnly(o NamedOp) int {
	if o.No66 {
		return No66Base + int(o.Op)
	}
	return int(o.Op)
}
func pfxOnly(o NamedOp) int  { return int(o.Prefix) }
func extOp(o NamedOp) int    { return int(o.Ext)*256 + int(o.Op) }
func extOnly(o NamedOp) int  { return int(o.Ext) }
func pfxExt(o NamedOp) int   { return int(o.Prefix)*256 + int(o.Ext) }
func pfxOpExt(o NamedOp) int { return int(o.Prefix)*65536 + int(o.Op)*256 + int(o.Ext) }

var Named = []NamedFamily{
	{Name: "rep", Feature: Base, Doc: "the repeat prefixes; Prefix is the byte — rep/repe/repz are one F3, repne/repnz the F2, since the condition only means anything on cmps/scas", FernFn: "x86_gas_rep_pfx", Pack: pfxOnly, Ops: []NamedOp{
		{ATT: "rep", Prefix: 0xF3, ATTProbe: "rep movsb"},
		{ATT: "repe", Prefix: 0xF3, ATTProbe: "repe cmpsb"},
		{ATT: "repz", Prefix: 0xF3, ATTProbe: "repz cmpsb"},
		{ATT: "repne", Prefix: 0xF2, ATTProbe: "repne scasb"},
		{ATT: "repnz", Prefix: 0xF2, ATTProbe: "repnz scasb"},
	}},
	{Name: "lock", Feature: Base, Doc: "the lock prefix, validated against Lockable", Ops: []NamedOp{
		{ATT: "lock", ATTProbe: "lock addq $1, (%rdi)"},
	}},
	{Name: "branch", Feature: Base, Doc: "call and jmp: a label, or `*` for an indirect target", Ops: []NamedOp{
		{ATT: "call", ATTProbe: "call *%rax"},
		{ATT: "jmp", ATTProbe: "jmp *%rdx"},
	}},
	{Name: "pushpop", Feature: Base, Doc: "push and pop: a register, memory, or (push) an immediate; Op is the register-form opcode base", Ops: []NamedOp{
		{ATT: "pushq", Op: 0x50, ATTProbe: "pushq %rbp"},
		{ATT: "popq", Op: 0x58, ATTProbe: "popq %rbp"},
	}},
	{Name: "lea", Feature: Base, Doc: "lea at every width AT&T spells; Ext is the destination size", FernFn: "x86_gas_lea_size", Pack: extOnly, Ops: []NamedOp{
		{ATT: "leaq", Ext: 64, ATTProbe: "leaq -8(%rbp), %rax"},
		{ATT: "leal", Ext: 32, ATTProbe: "leal -8(%rbp), %eax"},
		{ATT: "leaw", Ext: 16, ATTProbe: "leaw -8(%rbp), %ax"},
	}},
	{Name: "mov", Feature: Base, Doc: "the general-register move at every width; Ext is the operand size. AT&T's movq is also the SSE movq, which x86_gas_movq tells apart by operand", FernFn: "x86_gas_mov_size", Sentinel: true, Pack: extOnly, Ops: []NamedOp{
		{ATT: "movb", Ext: 8, ATTProbe: "movb %cl, (%rax)"},
		{ATT: "movw", Ext: 16, ATTProbe: "movw %cx, %ax"},
		{ATT: "movl", Ext: 32, ATTProbe: "movl %ecx, %eax"},
		{ATT: "movq", Ext: 64, ATTProbe: "movq %rcx, %rax"},
	}},
	{Name: "movabs", Feature: Base, Doc: "the 64-bit immediate move", Ops: []NamedOp{
		{ATT: "movabsq", ATTProbe: "movabsq $4294967296, %rax"},
		{ATT: "movabs", ATTProbe: "movabs $4294967296, %rax"},
	}},
	{Name: "extend", Feature: Base, Doc: "the zero- and sign-extending loads. Op is B6/B7 (movzx) or BE/BF (movsx) — a byte or word SOURCE — and Ext the destination size AT&T names in the suffix's second letter; packed as op*256 + size/8",
		FernFn: "x86_gas_extend_op", Pack: func(o NamedOp) int { return int(o.Op)*256 + int(o.Ext)/8 }, Ops: []NamedOp{
			{ATT: "movzbw", Op: 0xB6, Ext: 16, ATTProbe: "movzbw (%rdi), %ax"},
			{ATT: "movzbl", Op: 0xB6, Ext: 32, ATTProbe: "movzbl (%rdi), %eax"},
			{ATT: "movzbq", Op: 0xB6, Ext: 64, ATTProbe: "movzbq (%rdi), %rax"},
			{ATT: "movzwl", Op: 0xB7, Ext: 32, ATTProbe: "movzwl (%rdi), %eax"},
			{ATT: "movzwq", Op: 0xB7, Ext: 64, ATTProbe: "movzwq (%rdi), %rax"},
			{ATT: "movsbw", Op: 0xBE, Ext: 16, ATTProbe: "movsbw %al, %cx"},
			{ATT: "movsbl", Op: 0xBE, Ext: 32, ATTProbe: "movsbl %al, %ecx"},
			{ATT: "movsbq", Op: 0xBE, Ext: 64, ATTProbe: "movsbq %al, %rcx"},
			{ATT: "movswl", Op: 0xBF, Ext: 32, ATTProbe: "movswl %ax, %ecx"},
			{ATT: "movswq", Op: 0xBF, Ext: 64, ATTProbe: "movswq %ax, %rcx"},
		}},
	{Name: "movsxd", Feature: Base, Doc: "the sign-extending 32-to-64 load (REX.W 63 /r); gas takes both spellings in AT&T", Ops: []NamedOp{
		{ATT: "movslq", ATTProbe: "movslq %ecx, %rax"},
		{ATT: "movsxd", ATTProbe: "movsxd %ecx, %rax"},
	}},
	{Name: "test", Feature: Base, Doc: "test, at the suffix's width", Ops: []NamedOp{
		{ATT: "test", Suffixed: true, ATTProbe: "testq %rcx, %rax"},
	}},
	{Name: "imul", Feature: Base, Doc: "imul in its one-, two- and three-operand forms", Ops: []NamedOp{
		{ATT: "imul", Suffixed: true, ATTProbe: "imulq %rcx"},
	}},
	{Name: "bitscan", Feature: Base, Doc: "the bit scans and counts: [Prefix] [REX.W] 0F Op /r, Ext the REX.W bit; packed as pfx*65536 + op*256 + w",
		FernFn: "x86_gas_bitscan_op", Pack: pfxOpExt, Ops: []NamedOp{
			{ATT: "bsfl", Op: 0xBC, Ext: 0, ATTProbe: "bsfl %ecx, %eax"},
			{ATT: "bsfq", Op: 0xBC, Ext: 1, ATTProbe: "bsfq %rcx, %rax"},
			{ATT: "bsrl", Op: 0xBD, Ext: 0, ATTProbe: "bsrl %ecx, %eax"},
			{ATT: "bsrq", Op: 0xBD, Ext: 1, ATTProbe: "bsrq %rcx, %rax"},
			{ATT: "lzcntl", Prefix: 0xF3, Op: 0xBD, Ext: 0, ATTProbe: "lzcntl %ecx, %eax", Feature: LZCNT},
			{ATT: "lzcntq", Prefix: 0xF3, Op: 0xBD, Ext: 1, ATTProbe: "lzcntq %rcx, %rax", Feature: LZCNT},
			{ATT: "tzcntl", Prefix: 0xF3, Op: 0xBC, Ext: 0, ATTProbe: "tzcntl %ecx, %eax", Feature: BMI1},
			{ATT: "tzcntq", Prefix: 0xF3, Op: 0xBC, Ext: 1, ATTProbe: "tzcntq %rcx, %rax", Feature: BMI1},
			{ATT: "popcntl", Prefix: 0xF3, Op: 0xB8, Ext: 0, ATTProbe: "popcntl %ecx, %eax", Feature: POPCNT},
			{ATT: "popcntq", Prefix: 0xF3, Op: 0xB8, Ext: 1, ATTProbe: "popcntq %rcx, %rax", Feature: POPCNT},
		}},
	{Name: "shld", Feature: Base, Doc: "the double-precision shifts: 0F Op ib by immediate, 0F Op+1 by cl", FernFn: "x86_gas_shld_op", Pack: opOnly, Ops: []NamedOp{
		{ATT: "shld", Suffixed: true, Op: 0xA4, ATTProbe: "shldq %cl, %rdi, %rsi"},
		{ATT: "shrd", Suffixed: true, Op: 0xAC, ATTProbe: "shrdq $5, %rdi, %rsi"},
	}},
	{Name: "bswap", Feature: Base, Doc: "byte swap, 32- and 64-bit registers only", Ops: []NamedOp{
		{ATT: "bswap", Suffixed: true, ATTProbe: "bswapq %rax"},
	}},
	{Name: "rmw", Feature: Base, Doc: "the read-modify-write exchanges: 0F Op /r for the byte width, 0F Op+1 otherwise", FernFn: "x86_gas_rmw_op", Pack: opOnly, Ops: []NamedOp{
		{ATT: "xadd", Suffixed: true, Op: 0xC0, ATTProbe: "xaddq %rcx, %rax"},
		{ATT: "cmpxchg", Suffixed: true, Op: 0xB0, ATTProbe: "cmpxchgq %rcx, (%rdi)"},
	}},
	{Name: "xchg", Feature: Base, Doc: "exchange, register or memory on either side", Ops: []NamedOp{
		{ATT: "xchg", Suffixed: true, ATTProbe: "xchgq %rcx, (%rdi)"},
	}},
	{Name: "crc32", Feature: SSE42, Doc: "crc32 with the source width in the suffix", Ops: []NamedOp{
		{ATT: "crc32", Suffixed: true, ATTProbe: "crc32b %cl, %eax"},
	}},
	{Name: "port", Feature: Base, Doc: "port I/O between the accumulator of the suffix's width and the port in %dx; packed as prefix*256 + op", FernFn: "x86_gas_port_op", Pack: pfxOp, Ops: []NamedOp{
		{ATT: "inb", Op: 0xEC, ATTProbe: "inb %dx, %al"},
		{ATT: "inw", Prefix: 0x66, Op: 0xED, ATTProbe: "inw %dx, %ax"},
		{ATT: "inl", Op: 0xED, ATTProbe: "inl %dx, %eax"},
		{ATT: "outb", Op: 0xEE, ATTProbe: "outb %al, %dx"},
		{ATT: "outw", Prefix: 0x66, Op: 0xEF, ATTProbe: "outw %ax, %dx"},
		{ATT: "outl", Op: 0xEF, ATTProbe: "outl %eax, %dx"},
	}},
	{Name: "memext", Feature: Base, Doc: "a two-byte 0F op on a memory operand, with the ModRM reg field as an opcode extension; packed as ext*256 + op", FernFn: "x86_gas_memext_op", Pack: extOp, Ops: []NamedOp{
		{ATT: "clflush", Op: 0xAE, Ext: 7, ATTProbe: "clflush (%rax)"},
		{ATT: "invlpg", Op: 0x01, Ext: 7, ATTProbe: "invlpg 8(%r9)"},
		{ATT: "lidt", Op: 0x01, Ext: 3, ATTProbe: "lidt (%rsp)"},
		{ATT: "lgdt", Op: 0x01, Ext: 2, ATTProbe: "lgdt (%rsp)"},
		{ATT: "ltr", Op: 0x00, Ext: 3, ATTProbe: "ltr (%rax)"},
		{ATT: "ldmxcsr", Op: 0xAE, Ext: 2, ATTProbe: "ldmxcsr (%rsp)", Feature: SSE},
		{ATT: "stmxcsr", Op: 0xAE, Ext: 3, ATTProbe: "stmxcsr (%rsp)", Feature: SSE},
	}},

	{Name: "movqd", Feature: SSE2, Doc: "the GPR/xmm moves; direction from which operand is the xmm. AT&T's movq spelling is the mov family's, resolved there", Ops: []NamedOp{
		{ATT: "", ATTProbe: "movq %rax, %xmm0"},
		{ATT: "movd", ATTProbe: "movd %eax, %xmm0"},
	}},
	{Name: "mov10", Feature: SSE2, Doc: "the 0F 10/11 move family; Prefix is the mandatory prefix, 0 for movups", FernFn: "x86_gas_mov10_pfx", Pack: pfxOnly, Ops: []NamedOp{
		{ATT: "movsd", Prefix: 0xF2, ATTProbe: "movsd (%rdi), %xmm0"},
		{ATT: "movss", Prefix: 0xF3, ATTProbe: "movss %xmm2, %xmm1", Feature: SSE},
		{ATT: "movups", Prefix: 0x00, ATTProbe: "movups (%rdi), %xmm0", Feature: SSE},
		{ATT: "movupd", Prefix: 0x66, ATTProbe: "movupd %xmm0, (%rdi)"},
	}},
	{Name: "movdq", Feature: SSE2, Doc: "the 16-byte moves: 0F 6F load, 0F 7F store, direction from which side is memory", FernFn: "x86_gas_movdq_pfx", Sentinel: true, Pack: pfxOnly, Ops: []NamedOp{
		{ATT: "movdqu", Prefix: 0xF3, ATTProbe: "movdqu (%rdi), %xmm0"},
		{ATT: "movdqa", Prefix: 0x66, ATTProbe: "movdqa %xmm0, (%rdi)"},
	}},
	{Name: "cvt2s", Feature: SSE2, Doc: "integer to scalar float: Prefix 0F 2A, Ext the REX.W bit the AT&T suffix names; packed as pfx*256 + w",
		FernFn: "x86_gas_cvt2s_op", Pack: pfxExt, Ops: []NamedOp{
			{ATT: "cvtsi2sd", Prefix: 0xF2, Ext: 1, ATTProbe: "cvtsi2sd %rax, %xmm0"},
			{ATT: "cvtsi2sdq", Prefix: 0xF2, Ext: 1, ATTProbe: "cvtsi2sdq %rax, %xmm0"},
			{ATT: "cvtsi2sdl", Prefix: 0xF2, Ext: 0, ATTProbe: "cvtsi2sdl %eax, %xmm0"},
			{ATT: "cvtsi2ss", Prefix: 0xF3, Ext: 1, ATTProbe: "cvtsi2ss %rax, %xmm1", Feature: SSE},
			{ATT: "cvtsi2ssq", Prefix: 0xF3, Ext: 1, ATTProbe: "cvtsi2ssq %rax, %xmm1", Feature: SSE},
			{ATT: "cvtsi2ssl", Prefix: 0xF3, Ext: 0, ATTProbe: "cvtsi2ssl %eax, %xmm1", Feature: SSE},
		}},
	{Name: "cvt2si", Feature: SSE2, Doc: "scalar float to integer: Prefix 0F Op, 2C truncating and 2D rounding; the AT&T l/q suffix names the width the destination register carries; packed as pfx*256 + op",
		FernFn: "x86_gas_cvt2si", Pack: pfxOp, Ops: []NamedOp{
			{ATT: "cvttsd2si", Prefix: 0xF2, Op: 0x2C, ATTProbe: "cvttsd2si %xmm1, %eax"},
			{ATT: "cvttsd2sil", Prefix: 0xF2, Op: 0x2C, ATTProbe: "cvttsd2sil %xmm1, %eax"},
			{ATT: "cvttsd2siq", Prefix: 0xF2, Op: 0x2C, ATTProbe: "cvttsd2siq %xmm1, %rax"},
			{ATT: "cvtsd2si", Prefix: 0xF2, Op: 0x2D, ATTProbe: "cvtsd2si %xmm1, %eax"},
			{ATT: "cvtsd2sil", Prefix: 0xF2, Op: 0x2D, ATTProbe: "cvtsd2sil %xmm1, %eax"},
			{ATT: "cvtsd2siq", Prefix: 0xF2, Op: 0x2D, ATTProbe: "cvtsd2siq %xmm1, %rax"},
			{ATT: "cvttss2si", Prefix: 0xF3, Op: 0x2C, ATTProbe: "cvttss2si %xmm1, %eax", Feature: SSE},
			{ATT: "cvttss2sil", Prefix: 0xF3, Op: 0x2C, ATTProbe: "cvttss2sil %xmm1, %eax", Feature: SSE},
			{ATT: "cvttss2siq", Prefix: 0xF3, Op: 0x2C, ATTProbe: "cvttss2siq %xmm1, %rax", Feature: SSE},
			{ATT: "cvtss2si", Prefix: 0xF3, Op: 0x2D, ATTProbe: "cvtss2si %xmm1, %eax", Feature: SSE},
			{ATT: "cvtss2sil", Prefix: 0xF3, Op: 0x2D, ATTProbe: "cvtss2sil %xmm1, %eax", Feature: SSE},
			{ATT: "cvtss2siq", Prefix: 0xF3, Op: 0x2D, ATTProbe: "cvtss2siq %xmm1, %rax", Feature: SSE},
		}},
	{Name: "imm3a", Feature: SSE41, Doc: "the 66 0F 3A Op /r ib three-operand forms with an xmm destination. pclmulqdq's imm8 picks a 64-bit half of each source, which gas disassembles under a per-value alias name; the encoding is one row", FernFn: "x86_gas_imm3a_op", Pack: opOnly, Ops: []NamedOp{
		{ATT: "roundss", Op: 0x0A, ATTProbe: "roundss $0, %xmm1, %xmm0"},
		{ATT: "roundsd", Op: 0x0B, ATTProbe: "roundsd $0, %xmm1, %xmm0"},
		{ATT: "roundps", Op: 0x08, ATTProbe: "roundps $1, %xmm1, %xmm0"},
		{ATT: "roundpd", Op: 0x09, ATTProbe: "roundpd $1, %xmm1, %xmm0"},
		{ATT: "pcmpestri", Op: 0x61, ATTProbe: "pcmpestri $0, %xmm1, %xmm0", Feature: SSE42},
		{ATT: "pcmpistri", Op: 0x63, ATTProbe: "pcmpistri $0, %xmm1, %xmm0", Feature: SSE42},
		{ATT: "pclmulqdq", Op: 0x44, ATTProbe: "pclmulqdq $0, %xmm1, %xmm0", Feature: PCLMULQDQ},
		{ATT: "aeskeygenassist", Op: 0xDF, ATTProbe: "aeskeygenassist $1, %xmm1, %xmm0", Feature: AES},
		{ATT: "insertps", Op: 0x21, ATTProbe: "insertps $16, %xmm1, %xmm0"},
		{ATT: "palignr", Op: 0x0F, ATTProbe: "palignr $4, %xmm1, %xmm0", Feature: SSSE3},
		{ATT: "pblendw", Op: 0x0E, ATTProbe: "pblendw $5, %xmm1, %xmm0"},
		{ATT: "sha1rnds4", Op: 0xCC, No66: true, ATTProbe: "sha1rnds4 $1, %xmm1, %xmm0", Feature: SHA},
	}},
	{Name: "shuf", Feature: SSE2, Doc: "the [Prefix] 0F Op /r ib shuffles and the packed compares, whose imm8 is the predicate; packed as pfx*256 + op", FernFn: "x86_gas_shuf_op", Sentinel: true, Pack: pfxOp, Ops: []NamedOp{
		{ATT: "pshufd", Prefix: 0x66, Op: 0x70, ATTProbe: "pshufd $0, %xmm2, %xmm1"},
		{ATT: "shufps", Prefix: 0x00, Op: 0xC6, ATTProbe: "shufps $0, %xmm2, %xmm1", Feature: SSE},
		{ATT: "shufpd", Prefix: 0x66, Op: 0xC6, ATTProbe: "shufpd $1, %xmm2, %xmm1"},
		{ATT: "cmpps", Prefix: 0x00, Op: 0xC2, ATTProbe: "cmpps $1, %xmm2, %xmm1", Feature: SSE},
		{ATT: "cmppd", Prefix: 0x66, Op: 0xC2, ATTProbe: "cmppd $4, %xmm2, %xmm1"},
	}},
	{Name: "pextr", Feature: SSE41, Doc: "lane extract into a GPR or memory", Ops: []NamedOp{
		{ATT: "pextrb", ATTProbe: "pextrb $0, %xmm1, %eax"},
		{ATT: "pextrw", ATTProbe: "pextrw $0, %xmm1, %eax", Feature: SSE2},
		{ATT: "pextrd", ATTProbe: "pextrd $0, %xmm1, %eax"},
		{ATT: "pextrq", ATTProbe: "pextrq $0, %xmm1, %rax"},
	}},
	{Name: "pinsr", Feature: SSE41, Doc: "lane insert from a GPR or memory", Ops: []NamedOp{
		{ATT: "pinsrb", ATTProbe: "pinsrb $0, %eax, %xmm1"},
		{ATT: "pinsrw", ATTProbe: "pinsrw $0, %eax, %xmm1", Feature: SSE2},
		{ATT: "pinsrd", ATTProbe: "pinsrd $0, %eax, %xmm1"},
		{ATT: "pinsrq", ATTProbe: "pinsrq $0, %rax, %xmm1"},
	}},
	{Name: "movmsk", Feature: SSE2, Doc: "the sign-bit gathers into a GPR: [Prefix] 0F Op /r; packed as pfx*256 + op", FernFn: "x86_gas_movmsk_op", Pack: pfxOp, Ops: []NamedOp{
		{ATT: "pmovmskb", Prefix: 0x66, Op: 0xD7, ATTProbe: "pmovmskb %xmm0, %eax"},
		{ATT: "movmskps", Prefix: 0x00, Op: 0x50, ATTProbe: "movmskps %xmm0, %eax", Feature: SSE},
		{ATT: "movmskpd", Prefix: 0x66, Op: 0x50, ATTProbe: "movmskpd %xmm0, %eax"},
	}},
	{Name: "vshift", Feature: SSE2, Doc: "the vector shifts BY IMMEDIATE, the 66 0F Op /Ext ib groups; the by-register spellings are the SSE table's. pslldq/psrldq exist only here; packed as ext*256 + op",
		FernFn: "x86_gas_vshift_op", Sentinel: true, Pack: extOp, Ops: []NamedOp{
			{ATT: "psrlw", Op: 0x71, Ext: 2, ATTProbe: "psrlw $3, %xmm0"},
			{ATT: "psraw", Op: 0x71, Ext: 4, ATTProbe: "psraw $3, %xmm0"},
			{ATT: "psllw", Op: 0x71, Ext: 6, ATTProbe: "psllw $3, %xmm0"},
			{ATT: "psrld", Op: 0x72, Ext: 2, ATTProbe: "psrld $3, %xmm0"},
			{ATT: "psrad", Op: 0x72, Ext: 4, ATTProbe: "psrad $3, %xmm0"},
			{ATT: "pslld", Op: 0x72, Ext: 6, ATTProbe: "pslld $3, %xmm0"},
			{ATT: "psrlq", Op: 0x73, Ext: 2, ATTProbe: "psrlq $3, %xmm0"},
			{ATT: "psllq", Op: 0x73, Ext: 6, ATTProbe: "psllq $3, %xmm0"},
			{ATT: "psrldq", Op: 0x73, Ext: 3, ATTProbe: "psrldq $8, %xmm0"},
			{ATT: "pslldq", Op: 0x73, Ext: 7, ATTProbe: "pslldq $8, %xmm0"},
		}},
	{Name: "sse38", Feature: SSE41, Doc: "the 66 0F 38 Op /r forms with an xmm destination. SSSE3, SSE4.1, AES-NI and the SHA extensions, all inside the declared baseline", FernFn: "x86_gas_sse38_op", Pack: opOnly, Ops: []NamedOp{
		{ATT: "pshufb", Op: 0x00, ATTProbe: "pshufb %xmm1, %xmm0", Feature: SSSE3},
		{ATT: "ptest", Op: 0x17, ATTProbe: "ptest %xmm1, %xmm0"},
		{ATT: "pmulld", Op: 0x40, ATTProbe: "pmulld %xmm1, %xmm0"},
		{ATT: "pminsb", Op: 0x38, ATTProbe: "pminsb %xmm1, %xmm0"},
		{ATT: "pminsd", Op: 0x39, ATTProbe: "pminsd %xmm1, %xmm0"},
		{ATT: "pminuw", Op: 0x3A, ATTProbe: "pminuw %xmm1, %xmm0"},
		{ATT: "pminud", Op: 0x3B, ATTProbe: "pminud %xmm1, %xmm0"},
		{ATT: "pmaxsb", Op: 0x3C, ATTProbe: "pmaxsb %xmm1, %xmm0"},
		{ATT: "pmaxsd", Op: 0x3D, ATTProbe: "pmaxsd %xmm1, %xmm0"},
		{ATT: "pmaxuw", Op: 0x3E, ATTProbe: "pmaxuw %xmm1, %xmm0"},
		{ATT: "pmaxud", Op: 0x3F, ATTProbe: "pmaxud %xmm1, %xmm0"},
		{ATT: "aesenc", Op: 0xDC, ATTProbe: "aesenc %xmm1, %xmm0", Feature: AES},
		{ATT: "aesenclast", Op: 0xDD, ATTProbe: "aesenclast %xmm1, %xmm0", Feature: AES},
		{ATT: "aesdec", Op: 0xDE, ATTProbe: "aesdec %xmm1, %xmm0", Feature: AES},
		{ATT: "aesdeclast", Op: 0xDF, ATTProbe: "aesdeclast %xmm1, %xmm0", Feature: AES},
		{ATT: "aesimc", Op: 0xDB, ATTProbe: "aesimc %xmm1, %xmm0", Feature: AES},
		{ATT: "sha1nexte", Op: 0xC8, No66: true, ATTProbe: "sha1nexte %xmm1, %xmm0", Feature: SHA},
		{ATT: "sha1msg1", Op: 0xC9, No66: true, ATTProbe: "sha1msg1 %xmm1, %xmm0", Feature: SHA},
		{ATT: "sha1msg2", Op: 0xCA, No66: true, ATTProbe: "sha1msg2 %xmm1, %xmm0", Feature: SHA},
		{ATT: "sha256rnds2", Op: 0xCB, No66: true, ATTProbe: "sha256rnds2 %xmm2, %xmm1", Feature: SHA},
		{ATT: "sha256msg1", Op: 0xCC, No66: true, ATTProbe: "sha256msg1 %xmm1, %xmm0", Feature: SHA},
		{ATT: "sha256msg2", Op: 0xCD, No66: true, ATTProbe: "sha256msg2 %xmm1, %xmm0", Feature: SHA},
	}},
}
