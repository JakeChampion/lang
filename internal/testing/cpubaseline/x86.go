package cpubaseline

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/jakechampion/lang/internal/tables/x86tbl"
)

type x86Row struct {
	feature, ymm x86tbl.Feature
	hint         bool
}

// x86Rows maps each spelling to the rows that use it. Two rows share a
// spelling where an SSE instruction has the name of an integer one (movsd).
var x86Rows = func() map[string][]x86Row {
	m := map[string][]x86Row{}
	add := func(s string, r x86Row) {
		for _, have := range m[s] {
			if have == r {
				return
			}
		}
		m[s] = append(m[s], r)
	}
	for _, g := range x86tbl.Groups {
		for _, s := range g.Spellings() {
			add(s, x86Row{feature: g.Feature})
		}
	}
	for _, s := range x86tbl.CondSpellings() {
		for _, stem := range []string{"j", "set", "cmov"} {
			add(stem+s, x86Row{feature: x86tbl.Base})
		}
	}
	for _, o := range x86tbl.FixedOps {
		for _, s := range o.Spellings {
			add(s, x86Row{feature: o.Feature})
		}
	}
	for _, f := range x86tbl.Named {
		for _, o := range f.Ops {
			if o.ATT != "" {
				add(o.ATT, x86Row{feature: f.FeatureOf(o)})
			}
		}
	}
	for _, o := range x86tbl.SSEOps {
		add(o.Mnemonic, x86Row{feature: o.Feature})
	}
	for _, o := range x86tbl.Outside {
		for _, s := range o.Spellings {
			add(s, x86Row{feature: o.Feature, ymm: o.YMM, hint: o.Hint})
		}
	}
	return m
}()

// objdump prints these as words of their own in front of the mnemonic.
var x86Prefixes = map[string]bool{
	"rep": true, "repz": true, "repe": true, "repnz": true, "repne": true, "lock": true,
	"data16": true, "addr32": true, "notrack": true,
	"cs": true, "ds": true, "es": true, "ss": true, "fs": true, "gs": true,
}

// objdump names each pclmulqdq by the halves that its immediate selects, and
// each packed compare by the predicate that its immediate selects.
var x86Aliases = func() map[string]string {
	m := map[string]string{
		"pclmullqlqdq": "pclmulqdq", "pclmulhqlqdq": "pclmulqdq",
		"pclmullqhqdq": "pclmulqdq", "pclmulhqhqdq": "pclmulqdq",
	}
	for _, pred := range []string{"eq", "lt", "le", "unord", "neq", "nlt", "nle", "ord"} {
		m["cmp"+pred+"ps"] = "cmpps"
		m["cmp"+pred+"pd"] = "cmppd"
		m["vcmp"+pred+"ps"] = "vcmpps"
		m["vcmp"+pred+"pd"] = "vcmppd"
	}
	return m
}()

// x86Signatures finds the signature word of each indirect-call stub of a
// -harden image: the four bytes ahead of endbr64 and a jmp of either length
// (docs/security/CFI.md). It gives the address of each byte of them.
func x86Signatures(c Code) map[uint64]bool {
	data := map[uint64]bool{}
	pad := []byte{0xF3, 0x0F, 0x1E, 0xFA}
	for at := 4; at < len(c.Bytes); at += len(pad) {
		i := bytes.Index(c.Bytes[at:], pad)
		if i < 0 {
			break
		}
		at += i
		if next := at + len(pad); next >= len(c.Bytes) || (c.Bytes[next] != 0xE9 && c.Bytes[next] != 0xEB) {
			continue
		}
		for k := 1; k <= 4; k++ {
			data[c.Addr+uint64(at-k)] = true
		}
	}
	return data
}

var (
	x86Wide   = regexp.MustCompile(`%zmm|%k[0-7]\b|\{|%[xy]mm(1[6-9]|2[0-9]|3[01])\b`)
	x86Vector = regexp.MustCompile(`%[xy]mm`)
)

func classifyX86(mnem, ops string) verdict {
	text := strings.Fields(mnem + " " + ops)
	for len(text) > 1 && x86Prefixes[text[0]] {
		text = text[1:]
	}
	mnem = text[0]
	ops = strings.Join(text[1:], " ")
	if x86Prefixes[mnem] {
		// A prefix that objdump could not join to an instruction.
		return x86Verdict(x86tbl.Base, false)
	}
	if x86Wide.MatchString(ops) {
		return x86Verdict(x86tbl.AVX512, false)
	}
	rows := x86Lookup(mnem)
	if len(rows) == 0 {
		return verdict{reason: "no row of internal/tables/x86tbl gives the feature that it needs"}
	}
	row := rows[0]
	vector := x86Vector.MatchString(ops)
	for _, r := range rows {
		if (r.feature != x86tbl.Base) == vector {
			row = r
			break
		}
	}
	if row.ymm != "" && strings.Contains(ops, "%ymm") {
		return x86Verdict(row.ymm, row.hint)
	}
	return x86Verdict(row.feature, row.hint)
}

func x86Verdict(f x86tbl.Feature, hint bool) verdict {
	return verdict{feature: string(f), allowed: hint || x86tbl.Baseline[f]}
}

// x86Lookup finds the rows of a mnemonic as objdump prints it. objdump
// writes a size suffix only where the operands do not give the size, and the
// tables spell some rows with one and some without.
func x86Lookup(mnem string) []x86Row {
	if a, ok := x86Aliases[mnem]; ok {
		mnem = a
	}
	if rows := x86Rows[mnem]; rows != nil {
		return rows
	}
	if n := len(mnem); n > 1 && strings.IndexByte("bwlq", mnem[n-1]) >= 0 {
		if rows := x86Rows[mnem[:n-1]]; rows != nil {
			return rows
		}
	}
	for _, suffix := range []string{"q", "l", "w", "b"} {
		if rows := x86Rows[mnem+suffix]; rows != nil {
			return rows
		}
	}
	return nil
}
