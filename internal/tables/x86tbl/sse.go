package x86tbl

type SSEHalf int

const (
	SSEFloatHalf SSEHalf = iota
	SSEIntHalf
	SSENoHalf
)

type SSEOp struct {
	Mnemonic string
	Prefix   byte
	Op       byte
	Half     SSEHalf
	Feature  Feature
}

var SSEOps = []SSEOp{
	{"addsd", 0xF2, 0x58, SSEFloatHalf, SSE2},
	{"subsd", 0xF2, 0x5C, SSEFloatHalf, SSE2},
	{"mulsd", 0xF2, 0x59, SSEFloatHalf, SSE2},
	{"divsd", 0xF2, 0x5E, SSEFloatHalf, SSE2},
	{"sqrtsd", 0xF2, 0x51, SSEFloatHalf, SSE2},
	{"minsd", 0xF2, 0x5D, SSEFloatHalf, SSE2},
	{"maxsd", 0xF2, 0x5F, SSEFloatHalf, SSE2},
	{"addss", 0xF3, 0x58, SSEFloatHalf, SSE},
	{"subss", 0xF3, 0x5C, SSEFloatHalf, SSE},
	{"mulss", 0xF3, 0x59, SSEFloatHalf, SSE},
	{"divss", 0xF3, 0x5E, SSEFloatHalf, SSE},
	{"sqrtss", 0xF3, 0x51, SSEFloatHalf, SSE},
	{"minss", 0xF3, 0x5D, SSEFloatHalf, SSE},
	{"maxss", 0xF3, 0x5F, SSEFloatHalf, SSE},
	{"ucomisd", 0x66, 0x2E, SSEFloatHalf, SSE2},
	{"comisd", 0x66, 0x2F, SSEFloatHalf, SSE2},
	{"ucomiss", 0x00, 0x2E, SSEFloatHalf, SSE},
	{"comiss", 0x00, 0x2F, SSEFloatHalf, SSE},
	{"cvtss2sd", 0xF3, 0x5A, SSEFloatHalf, SSE2},
	{"cvtsd2ss", 0xF2, 0x5A, SSEFloatHalf, SSE2},
	{"movapd", 0x66, 0x28, SSEFloatHalf, SSE2},
	{"movaps", 0x00, 0x28, SSEFloatHalf, SSE},
	{"xorpd", 0x66, 0x57, SSEFloatHalf, SSE2},
	{"xorps", 0x00, 0x57, SSEFloatHalf, SSE},
	{"andpd", 0x66, 0x54, SSEFloatHalf, SSE2},
	{"andps", 0x00, 0x54, SSEFloatHalf, SSE},
	{"andnpd", 0x66, 0x55, SSEFloatHalf, SSE2},
	{"andnps", 0x00, 0x55, SSEFloatHalf, SSE},
	{"orpd", 0x66, 0x56, SSEFloatHalf, SSE2},
	{"orps", 0x00, 0x56, SSEFloatHalf, SSE},
	{"addpd", 0x66, 0x58, SSEFloatHalf, SSE2},
	{"subpd", 0x66, 0x5C, SSEFloatHalf, SSE2},
	{"mulpd", 0x66, 0x59, SSEFloatHalf, SSE2},
	{"divpd", 0x66, 0x5E, SSEFloatHalf, SSE2},
	{"sqrtpd", 0x66, 0x51, SSEFloatHalf, SSE2},
	{"minpd", 0x66, 0x5D, SSEFloatHalf, SSE2},
	{"maxpd", 0x66, 0x5F, SSEFloatHalf, SSE2},
	{"addps", 0x00, 0x58, SSEFloatHalf, SSE},
	{"subps", 0x00, 0x5C, SSEFloatHalf, SSE},
	{"mulps", 0x00, 0x59, SSEFloatHalf, SSE},
	{"divps", 0x00, 0x5E, SSEFloatHalf, SSE},
	{"sqrtps", 0x00, 0x51, SSEFloatHalf, SSE},
	{"minps", 0x00, 0x5D, SSEFloatHalf, SSE},
	{"maxps", 0x00, 0x5F, SSEFloatHalf, SSE},
	{"unpcklpd", 0x66, 0x14, SSEFloatHalf, SSE2},
	{"unpckhpd", 0x66, 0x15, SSEFloatHalf, SSE2},
	{"cvtdq2ps", 0x00, 0x5B, SSEFloatHalf, SSE2},
	{"cvtps2dq", 0x66, 0x5B, SSEFloatHalf, SSE2},
	{"cvttps2dq", 0xF3, 0x5B, SSEFloatHalf, SSE2},
	{"cvtdq2pd", 0xF3, 0xE6, SSEFloatHalf, SSE2},
	{"cvtpd2dq", 0xF2, 0xE6, SSEFloatHalf, SSE2},
	{"cvttpd2dq", 0x66, 0xE6, SSEFloatHalf, SSE2},
	{"cvtps2pd", 0x00, 0x5A, SSEFloatHalf, SSE2},
	{"cvtpd2ps", 0x66, 0x5A, SSEFloatHalf, SSE2},
	{"movhlps", 0x00, 0x12, SSEFloatHalf, SSE},
	{"movlhps", 0x00, 0x16, SSEFloatHalf, SSE},
	{"pcmpeqb", 0x66, 0x74, SSEIntHalf, SSE2},
	{"pcmpeqw", 0x66, 0x75, SSEIntHalf, SSE2},
	{"pcmpeqd", 0x66, 0x76, SSEIntHalf, SSE2},
	{"pcmpgtb", 0x66, 0x64, SSEIntHalf, SSE2},
	{"pcmpgtw", 0x66, 0x65, SSEIntHalf, SSE2},
	{"pcmpgtd", 0x66, 0x66, SSEIntHalf, SSE2},
	{"punpcklbw", 0x66, 0x60, SSEIntHalf, SSE2},
	{"punpcklwd", 0x66, 0x61, SSEIntHalf, SSE2},
	{"punpckldq", 0x66, 0x62, SSEIntHalf, SSE2},
	{"punpcklqdq", 0x66, 0x6C, SSEIntHalf, SSE2},
	{"punpckhbw", 0x66, 0x68, SSEIntHalf, SSE2},
	{"punpckhwd", 0x66, 0x69, SSEIntHalf, SSE2},
	{"punpckhdq", 0x66, 0x6A, SSEIntHalf, SSE2},
	{"punpckhqdq", 0x66, 0x6D, SSEIntHalf, SSE2},
	{"por", 0x66, 0xEB, SSEIntHalf, SSE2},
	{"pand", 0x66, 0xDB, SSEIntHalf, SSE2},
	{"pxor", 0x66, 0xEF, SSEIntHalf, SSE2},
	{"pandn", 0x66, 0xDF, SSEIntHalf, SSE2},
	{"paddb", 0x66, 0xFC, SSEIntHalf, SSE2},
	{"paddw", 0x66, 0xFD, SSEIntHalf, SSE2},
	{"paddd", 0x66, 0xFE, SSEIntHalf, SSE2},
	{"paddq", 0x66, 0xD4, SSEIntHalf, SSE2},
	{"psubb", 0x66, 0xF8, SSEIntHalf, SSE2},
	{"psubw", 0x66, 0xF9, SSEIntHalf, SSE2},
	{"psubd", 0x66, 0xFA, SSEIntHalf, SSE2},
	{"psubq", 0x66, 0xFB, SSEIntHalf, SSE2},
	{"paddusb", 0x66, 0xDC, SSEIntHalf, SSE2},
	{"psubusb", 0x66, 0xD8, SSEIntHalf, SSE2},
	{"paddsb", 0x66, 0xEC, SSEIntHalf, SSE2},
	{"psubsb", 0x66, 0xE8, SSEIntHalf, SSE2},
	{"pavgb", 0x66, 0xE0, SSEIntHalf, SSE2},
	{"pminub", 0x66, 0xDA, SSEIntHalf, SSE2},
	{"pmaxub", 0x66, 0xDE, SSEIntHalf, SSE2},
	{"pminsw", 0x66, 0xEA, SSEIntHalf, SSE2},
	{"pmaxsw", 0x66, 0xEE, SSEIntHalf, SSE2},
	{"pmullw", 0x66, 0xD5, SSEIntHalf, SSE2},
	{"pmulhw", 0x66, 0xE5, SSEIntHalf, SSE2},
	{"pmulhuw", 0x66, 0xE4, SSEIntHalf, SSE2},
	{"pmuludq", 0x66, 0xF4, SSEIntHalf, SSE2},
	{"psadbw", 0x66, 0xF6, SSEIntHalf, SSE2},
	{"packsswb", 0x66, 0x63, SSEIntHalf, SSE2},
	{"packuswb", 0x66, 0x67, SSEIntHalf, SSE2},
	{"packssdw", 0x66, 0x6B, SSEIntHalf, SSE2},
	{"psllw", 0x66, 0xF1, SSEIntHalf, SSE2},
	{"pslld", 0x66, 0xF2, SSEIntHalf, SSE2},
	{"psllq", 0x66, 0xF3, SSEIntHalf, SSE2},
	{"psrlw", 0x66, 0xD1, SSEIntHalf, SSE2},
	{"psrld", 0x66, 0xD2, SSEIntHalf, SSE2},
	{"psrlq", 0x66, 0xD3, SSEIntHalf, SSE2},
	{"psraw", 0x66, 0xE1, SSEIntHalf, SSE2},
	{"psrad", 0x66, 0xE2, SSEIntHalf, SSE2},
	{"movdqu", 0xF3, 0x6F, SSENoHalf, SSE2},
	{"movdqa", 0x66, 0x6F, SSENoHalf, SSE2},
}

var SSERegOnly = []string{"movhlps", "movlhps"}

func SSEHalfOps(h SSEHalf) []SSEOp {
	var out []SSEOp
	for _, o := range SSEOps {
		if o.Half == h {
			out = append(out, o)
		}
	}
	return out
}
