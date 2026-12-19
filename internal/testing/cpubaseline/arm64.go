package cpubaseline

import (
	"encoding/binary"
	"regexp"
	"strings"

	"github.com/jakechampion/lang/internal/tables/arm64tbl"
)

type arm64Row struct {
	feature, feature1Q arm64tbl.Feature
	hint               bool
	// vector marks a row whose operands are vector registers.
	vector bool
	// lanesFP marks lane-wise floating point, which has half-precision
	// arrangements under FEAT_FP16.
	lanesFP bool
}

// arm64Rows maps each mnemonic to the rows that use it. A scalar row and a
// vector row share a mnemonic (add), and the operands select between them.
var arm64Rows = func() map[string][]arm64Row {
	m := map[string][]arm64Row{}
	add := func(s string, r arm64Row) {
		for _, have := range m[s] {
			if have == r {
				return
			}
		}
		m[s] = append(m[s], r)
	}
	isVector := func(f arm64tbl.Feature) bool {
		return f != arm64tbl.V8_0 && f != arm64tbl.FP && f != arm64tbl.CRC32 && f != arm64tbl.LSE &&
			f != arm64tbl.PAuth && f != arm64tbl.BTI && f != arm64tbl.MTE
	}
	for _, f := range arm64tbl.Scalar {
		for _, o := range f.Ops {
			add(o.Mnemonic, arm64Row{feature: f.FeatureOf(o), hint: o.Hint, vector: isVector(f.Feature)})
		}
	}
	for _, t := range arm64tbl.VecTables {
		for _, o := range t.Ops {
			add(o.Mnemonic, arm64Row{feature: t.Feature, feature1Q: t.Feature1Q, vector: true, lanesFP: strings.HasPrefix(t.FernFn, "arm64_vfp")})
		}
	}
	return m
}()

var (
	arm64Vector = regexp.MustCompile(`\bv[0-9]+\.`)
	arm64SVE    = regexp.MustCompile(`\b[zp][0-9]+\b|\bza\b`)
	arm64HalfFP = regexp.MustCompile(`\bh[0-9]+\b`)
	arm64HalfV  = regexp.MustCompile(`\.[48]h\b`)
	arm64Reg    = regexp.MustCompile(`^(x[0-9]+|xzr|#.*)$`)
)

func classifyArm64(mnem, ops string) verdict {
	if mnem == ".inst" || mnem == ".word" {
		return verdict{reason: "objdump knows no instruction with this encoding"}
	}
	if mnem == "udf" {
		// A permanently undefined encoding: it traps on every CPU.
		return arm64Verdict(arm64tbl.V8_0, false)
	}
	if strings.HasPrefix(mnem, "b.") {
		mnem = "b"
	}
	rows := arm64Rows[mnem]
	if len(rows) == 0 {
		return verdict{reason: "no row of internal/tables/arm64tbl gives the feature that it needs"}
	}
	if arm64SVE.MatchString(ops) {
		return arm64Verdict(arm64tbl.SVE, false)
	}
	row := rows[0]
	vector := arm64Vector.MatchString(ops)
	for _, r := range rows {
		if r.vector == vector {
			row = r
			break
		}
	}
	switch {
	case row.feature1Q != "" && strings.Contains(ops, ".1q"):
		return arm64Verdict(row.feature1Q, false)
	case row.lanesFP && arm64HalfV.MatchString(ops),
		row.feature == arm64tbl.FP && mnem != "fcvt" && arm64HalfFP.MatchString(ops):
		return arm64Verdict(arm64tbl.FP16, false)
	case mnem == "mrs" || mnem == "msr":
		return arm64SysReg(ops)
	}
	return arm64Verdict(row.feature, row.hint)
}

// arm64SysReg gives the feature of the system register that mrs or msr names.
func arm64SysReg(ops string) verdict {
	for _, op := range strings.Split(ops, ",") {
		op = strings.TrimSpace(op)
		if arm64Reg.MatchString(op) {
			continue
		}
		f, ok := arm64tbl.SysRegs[op]
		if !ok {
			return verdict{reason: "arm64tbl.SysRegs has no row for the system register " + op}
		}
		return arm64Verdict(f, false)
	}
	return verdict{reason: "no system register in the operands"}
}

func arm64Verdict(f arm64tbl.Feature, hint bool) verdict {
	return verdict{feature: string(f), allowed: hint || arm64tbl.Baseline[f]}
}

// arm64Literals finds the words inside the code that are not instructions:
// the constants, and the signature words of a -harden image. The
// assembler puts the constant of each `ldr reg, =value` in a pool between
// two functions, and a PC-relative load is the only reader of a pool word.
// A constant can have the encoding of a load, so a load inside a pool word
// marks nothing.
func arm64Literals(c Code) map[uint64]bool {
	n := len(c.Bytes) / 4
	type span struct{ at, words int }
	loads := make(map[int]span)
	sigs := arm64Signatures(c)
	for i := 0; i < n; i++ {
		w := binary.LittleEndian.Uint32(c.Bytes[4*i:])
		if w&0x3B000000 != 0x18000000 || sigs[i] {
			continue
		}
		opc, simd := w>>30, w>>26&1
		words := 1
		switch {
		case opc == 3:
			continue // prfm, which reads no constant
		case opc == 1:
			words = 2
		case opc == 2 && simd == 1:
			words = 4
		}
		rel := int(int32(w<<8) >> 13) // imm19, sign-extended
		if at := i + rel; at >= 0 && at+words <= n {
			loads[i] = span{at, words}
		}
	}
	mark := func(skip map[int]bool) map[int]bool {
		data := map[int]bool{}
		for i, s := range loads {
			if skip[i] {
				continue
			}
			for k := 0; k < s.words; k++ {
				data[s.at+k] = true
			}
		}
		return data
	}
	// The first pass counts every load, so it marks too much. Each later
	// pass ignores the loads that the pass before it marked as data.
	data := mark(mark(nil))
	for round := 0; round < 8; round++ {
		next := mark(data)
		if len(next) == len(data) {
			break
		}
		data = mark(next)
	}
	out := make(map[uint64]bool, len(data)+len(sigs))
	for i := range data {
		out[c.Addr+uint64(4*i)] = true
	}
	for i := range sigs {
		out[c.Addr+uint64(4*i)] = true
	}
	return out
}

// arm64Signatures finds the signature word of each indirect-call stub of a
// -harden image: the word ahead of `bti c` and a branch (docs/security/CFI.md).
func arm64Signatures(c Code) map[int]bool {
	const btiC, branchMask, branch = 0xD503245F, 0xFC000000, 0x14000000
	sigs := map[int]bool{}
	for i := 0; 4*i+12 <= len(c.Bytes); i++ {
		pad := binary.LittleEndian.Uint32(c.Bytes[4*i+4:])
		next := binary.LittleEndian.Uint32(c.Bytes[4*i+8:])
		if pad == btiC && next&branchMask == branch {
			sigs[i] = true
		}
	}
	return sigs
}
