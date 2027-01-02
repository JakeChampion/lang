package x86tbl

// Feature is the CPUID feature flag that an instruction needs.
type Feature string

const (
	// Base is long mode and the features AMD64 makes part of it: CMOV, CX8,
	// FXSR, MSR, TSC, CLFSH and SYSCALL.
	Base      Feature = "x86-64"
	SSE       Feature = "SSE"
	SSE2      Feature = "SSE2"
	SSSE3     Feature = "SSSE3"
	SSE41     Feature = "SSE4.1"
	SSE42     Feature = "SSE4.2"
	POPCNT    Feature = "POPCNT"
	AVX       Feature = "AVX"
	AVX2      Feature = "AVX2"
	FMA       Feature = "FMA"
	F16C      Feature = "F16C"
	BMI1      Feature = "BMI1"
	BMI2      Feature = "BMI2"
	LZCNT     Feature = "LZCNT"
	AES       Feature = "AES"
	PCLMULQDQ Feature = "PCLMULQDQ"
	SHA       Feature = "SHA"
	// CETIBT is indirect branch tracking. endbr64 is a NOP on a CPU without it.
	CETIBT Feature = "CET_IBT"
	AVX512 Feature = "AVX512"
)

// CPUID gives the leaf, register and bit that report each feature.
var CPUID = map[Feature]string{
	Base:      "CPUID.80000001H:EDX[29]",
	SSE:       "CPUID.01H:EDX[25]",
	SSE2:      "CPUID.01H:EDX[26]",
	SSSE3:     "CPUID.01H:ECX[9]",
	SSE41:     "CPUID.01H:ECX[19]",
	SSE42:     "CPUID.01H:ECX[20]",
	POPCNT:    "CPUID.01H:ECX[23]",
	AVX:       "CPUID.01H:ECX[28]",
	AVX2:      "CPUID.(EAX=07H,ECX=0):EBX[5]",
	FMA:       "CPUID.01H:ECX[12]",
	F16C:      "CPUID.01H:ECX[29]",
	BMI1:      "CPUID.(EAX=07H,ECX=0):EBX[3]",
	BMI2:      "CPUID.(EAX=07H,ECX=0):EBX[8]",
	LZCNT:     "CPUID.80000001H:ECX[5]",
	AES:       "CPUID.01H:ECX[25]",
	PCLMULQDQ: "CPUID.01H:ECX[1]",
	SHA:       "CPUID.(EAX=07H,ECX=0):EBX[29]",
	CETIBT:    "CPUID.(EAX=07H,ECX=0):EDX[20]",
	AVX512:    "CPUID.(EAX=07H,ECX=0):EBX[16]",
}

// Baseline holds each feature above that every x86-64 target assumes. The
// baseline is x86-64-v3 with AES-NI, PCLMULQDQ and the SHA extensions. When
// the project raises the baseline, change this set and the CPU model of the
// emulator legs (internal/testing/e2eharness) in the same pull request.
var Baseline = map[Feature]bool{
	Base: true, SSE: true, SSE2: true,
	SSSE3: true, SSE41: true, SSE42: true, POPCNT: true,
	AVX: true, AVX2: true, FMA: true, F16C: true, BMI1: true, BMI2: true, LZCNT: true,
	AES: true, PCLMULQDQ: true, SHA: true,
}

// Outside lists the mnemonics that compiler/x86_native.fern encodes with
// no row in the tables of this package. YMM is the feature of the form with
// a 256-bit operand, where that differs.
var Outside = []OutsideOp{
	{Spellings: []string{"rorx", "shlx", "sarx", "shrx", "mulx", "bzhi"}, Feature: BMI2},
	{Spellings: []string{"andn"}, Feature: BMI1},
	{Spellings: []string{"endbr64"}, Feature: CETIBT, Hint: true},
	{Spellings: []string{
		"vaddpd", "vaddps", "vsubpd", "vsubps", "vmulpd", "vmulps", "vdivpd", "vdivps", "vandpd",
		"vandps", "vorpd", "vorps", "vxorpd", "vxorps", "vandnpd", "vandnps", "vminpd", "vminps",
		"vmaxpd", "vmaxps", "vmovupd", "vmovdqu", "vmovq", "vmovmskpd", "vshufps", "vcmpps", "vcmppd", "vblendvps", "vzeroupper",
		"vcvtdq2ps",
	}, Feature: AVX},
	{Spellings: []string{"vbroadcastsd"}, Feature: AVX, YMM: AVX2},
	{Spellings: []string{"vbroadcasti128", "vperm2i128", "vpbroadcastb", "vpbroadcastw", "vpbroadcastd"}, Feature: AVX2},
	{Spellings: []string{
		"vfmadd213ps", "vfmadd213pd", "vfmadd213sd", "vfmadd213ss",
		"vfmadd231ps", "vfmadd231pd", "vfmadd231sd", "vfmadd231ss", "vfnmsub213ps",
	}, Feature: FMA},
	{Spellings: []string{"vcvtph2ps", "vcvtps2ph"}, Feature: F16C},
	// The 128-bit form of a VEX integer instruction is AVX.
	{Spellings: []string{
		"vpackssdw", "vpacksswb", "vpackusdw", "vpackuswb", "vpaddb", "vpaddd", "vpaddq", "vpaddsb",
		"vpaddsw", "vpaddusb", "vpaddusw", "vpaddw", "vpand", "vpavgb", "vpavgw", "vpcmpeqb", "vpcmpeqd",
		"vpcmpeqq", "vpcmpeqw", "vpcmpgtb", "vpcmpgtd", "vpcmpgtq", "vpcmpgtw", "vpmaddubsw", "vpmaddwd",
		"vpmaxsb", "vpmaxsd", "vpmaxsw", "vpmaxub", "vpmaxud", "vpmaxuw", "vpminsb", "vpminsd",
		"vpminsw", "vpminub", "vpminud", "vpminuw", "vpmulhuw", "vpmulld", "vpmullw", "vpmuludq", "vpor",
		"vpsadbw", "vpinsrw", "vpshufb", "vpslld", "vpsllq", "vpsllw", "vpsrad", "vpsraw", "vpsrld", "vpsrlq",
		"vpsrlw", "vpsubb", "vpsubd", "vpsubq", "vpsubsb", "vpsubsw", "vpsubusb", "vpsubusw", "vpsubw",
		"vpunpckhbw", "vpunpckhdq", "vpunpckhqdq", "vpunpckhwd", "vpunpcklbw", "vpunpckldq",
		"vpunpcklqdq", "vpunpcklwd", "vpxor", "vpmovmskb", "vpmovsxbw", "vpmovsxwd", "vpmovzxbw",
		"vpmovzxwd", "vpmovsxdq", "vpmovzxdq", "vphaddd",
	}, Feature: AVX, YMM: AVX2},
}

type OutsideOp struct {
	Spellings []string
	Feature   Feature
	YMM       Feature
	// Hint marks an instruction that a CPU without the feature runs as a NOP.
	Hint bool
}
