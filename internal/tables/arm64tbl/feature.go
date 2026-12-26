package arm64tbl

// Feature is the architecture feature that an instruction needs.
type Feature string

const (
	// V8_0 is the A64 integer instruction set of ARMv8.0-A.
	V8_0    Feature = "ARMv8.0-A"
	FP      Feature = "FEAT_FP"
	AdvSIMD Feature = "FEAT_AdvSIMD"
	CRC32   Feature = "FEAT_CRC32"
	LSE     Feature = "FEAT_LSE"
	AES     Feature = "FEAT_AES"
	PMULL   Feature = "FEAT_PMULL"
	SHA1    Feature = "FEAT_SHA1"
	SHA256  Feature = "FEAT_SHA256"
	PAuth   Feature = "FEAT_PAuth"
	BTI     Feature = "FEAT_BTI"
	// MTE instructions are undefined on a CPU without the feature, so
	// -harden runs them only where the kernel gave the process a tag check mode.
	MTE  Feature = "FEAT_MTE2"
	FP16 Feature = "FEAT_FP16"
	// DotProd is the dot product of bytes: sdot and udot.
	DotProd Feature = "FEAT_DotProd"
	SVE     Feature = "FEAT_SVE"
)

// IDField gives the ID register field that reports each feature, and the
// architecture version that makes the feature mandatory.
var IDField = map[Feature]string{
	V8_0:    "ARMv8.0-A",
	FP:      "ID_AA64PFR0_EL1.FP",
	AdvSIMD: "ID_AA64PFR0_EL1.AdvSIMD",
	CRC32:   "ID_AA64ISAR0_EL1.CRC32, mandatory from ARMv8.1-A",
	LSE:     "ID_AA64ISAR0_EL1.Atomic, mandatory from ARMv8.1-A",
	AES:     "ID_AA64ISAR0_EL1.AES",
	PMULL:   "ID_AA64ISAR0_EL1.AES = 2",
	SHA1:    "ID_AA64ISAR0_EL1.SHA1",
	SHA256:  "ID_AA64ISAR0_EL1.SHA2",
	PAuth:   "ID_AA64ISAR1_EL1.APA or API, mandatory from ARMv8.3-A",
	BTI:     "ID_AA64PFR1_EL1.BT, mandatory from ARMv8.5-A",
	MTE:     "ID_AA64PFR1_EL1.MTE = 2",
	FP16:    "ID_AA64PFR0_EL1.FP = 1",
	DotProd: "ID_AA64ISAR0_EL1.DP, mandatory from ARMv8.4-A",
	SVE:     "ID_AA64PFR0_EL1.SVE",
}

// Baseline holds each feature above that every arm64 target assumes. The
// baseline is ARMv8.2-A with the cryptographic extensions,
// half-precision floating point and the dot product of bytes. When the project
// raises the baseline, change this set and the CPU model of the emulator
// legs (internal/testing/e2eharness) in the same pull request.
var Baseline = map[Feature]bool{
	V8_0: true, FP: true, AdvSIMD: true,
	CRC32: true, LSE: true,
	AES: true, PMULL: true, SHA1: true, SHA256: true,
	FP16: true, DotProd: true,
}

// SysRegs gives the feature of each system register that mrs and msr name
// in the code of a user program.
var SysRegs = map[string]Feature{
	"tpidr_el0":  V8_0,
	"cntvct_el0": V8_0,
	"cntfrq_el0": V8_0,
	"nzcv":       V8_0,
	"fpcr":       FP,
	"fpsr":       FP,
	"tco":        MTE,
}
