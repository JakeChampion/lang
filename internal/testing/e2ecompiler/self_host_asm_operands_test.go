package e2ecompiler

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"os/exec"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/envflag"
)

// asmForm is one instruction, split so that each operand can change alone.
type asmForm struct {
	mnem string
	ops  []string
	tail string
}

func (f asmForm) String() string {
	if len(f.ops) == 0 {
		return f.mnem + f.tail
	}
	return f.mnem + " " + strings.Join(f.ops, ", ") + f.tail
}

func (f asmForm) with(slot int, op string) asmForm {
	f.ops = slices.Clone(f.ops)
	f.ops[slot] = op
	return f
}

var asmPrefixes = []string{"lock", "rep", "repe", "repz", "repne", "repnz"}

func parseAsmForm(line string) asmForm {
	line, tail, more := strings.Cut(line, "\n")
	f := asmForm{}
	if more {
		f.tail = "\n" + tail
	}
	f.mnem, line, _ = strings.Cut(strings.TrimSpace(line), " ")
	if slices.Contains(asmPrefixes, f.mnem) {
		var second string
		second, line, _ = strings.Cut(line, " ")
		f.mnem += " " + second
	}
	depth, start := 0, 0
	for i, c := range line {
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				f.ops = append(f.ops, strings.TrimSpace(line[start:i]))
				start = i + 1
			}
		}
	}
	if last := strings.TrimSpace(line[start:]); last != "" {
		f.ops = append(f.ops, last)
	}
	return f
}

// asmOperands describes the operands of one instruction set.
type asmOperands struct {
	arch string
	// samples holds one operand of each class. A form changes its class of
	// operand through them.
	samples []string
	// class names the class of an operand. An operand of no class is a
	// literal, and it does not change.
	class func(op string) string
	// all holds each operand of the class of op. ends holds a few that
	// reach the limits, and each combination of them is a case.
	all, ends func(op string) []string
	// wide says that an operand of f has more bits than its field. The two
	// assemblers drop such bits, and the self-host refuses the line.
	wide func(f asmForm) bool
}

func (a asmOperands) shape(f asmForm) string {
	parts := []string{f.mnem}
	for _, op := range f.ops {
		c := a.class(op)
		if c == "" {
			c = op
		}
		parts = append(parts, c)
	}
	return strings.Join(parts, " ")
}

// reshape is f with one operand of another class, one operand less, or one
// operand more.
func (a asmOperands) reshape(f asmForm) []asmForm {
	var out []asmForm
	for i, op := range f.ops {
		for _, s := range a.samples {
			if a.class(s) != a.class(op) {
				out = append(out, f.with(i, s))
			}
		}
		// Operands of one class, such as the three of an addition, often
		// must change together.
		if slices.ContainsFunc(f.ops[i+1:], func(o string) bool { return a.class(o) == a.class(op) }) {
			for _, s := range a.samples {
				g := f
				for k := i; k < len(f.ops); k++ {
					if a.class(f.ops[k]) == a.class(op) {
						g = g.with(k, s)
					}
				}
				out = append(out, g)
			}
		}
		less := f
		less.ops = slices.Delete(slices.Clone(f.ops), i, i+1)
		out = append(out, less)
	}
	for _, s := range a.samples {
		first, last := f, f
		first.ops = append([]string{s}, f.ops...)
		last.ops = append(slices.Clone(f.ops), s)
		out = append(out, first, last)
	}
	return out
}

func (a asmOperands) vary(f asmForm) []asmForm {
	out := []asmForm{f}
	for i, op := range f.ops {
		for _, v := range a.all(op) {
			out = append(out, f.with(i, v))
		}
	}
	mix := []asmForm{f}
	for i, op := range f.ops {
		ends := a.ends(op)
		if len(ends) == 0 {
			continue
		}
		var next []asmForm
		for _, m := range mix {
			for _, v := range ends {
				next = append(next, m.with(i, v))
			}
		}
		mix = next
	}
	return append(out, mix...)
}

var x86RegClasses = func() map[string][]string {
	wide := []string{"ax", "cx", "dx", "bx", "sp", "bp", "si", "di"}
	m := map[string][]string{}
	for _, r := range wide {
		m["r16"] = append(m["r16"], "%"+r)
		m["r32"] = append(m["r32"], "%e"+r)
		m["r64"] = append(m["r64"], "%r"+r)
	}
	m["r8"] = []string{"%al", "%cl", "%dl", "%bl", "%spl", "%bpl", "%sil", "%dil"}
	for i := 8; i < 16; i++ {
		r := fmt.Sprintf("%%r%d", i)
		m["r8"] = append(m["r8"], r+"b")
		m["r16"] = append(m["r16"], r+"w")
		m["r32"] = append(m["r32"], r+"d")
		m["r64"] = append(m["r64"], r)
	}
	for i := 0; i < 16; i++ {
		m["xmm"] = append(m["xmm"], fmt.Sprintf("%%xmm%d", i))
		m["ymm"] = append(m["ymm"], fmt.Sprintf("%%ymm%d", i))
	}
	return m
}()

var x86RegClass = func() map[string]string {
	m := map[string]string{}
	for c, regs := range x86RegClasses {
		for _, r := range regs {
			m[r] = c
		}
	}
	return m
}()

var x86Memory = func() []string {
	disps := []string{"", "0", "1", "-1", "127", "128", "-128", "-129", "255", "256", "2147483647", "-2147483648", "2147483648", "-2147483649"}
	var out []string
	for _, d := range disps {
		out = append(out, d+"(%rip)", d+"(,%rcx,8)", d+"(%rax,%r14,2)")
		for _, b := range x86RegClasses["r64"] {
			out = append(out, d+"("+b+")")
		}
	}
	for _, x := range x86RegClasses["r64"] {
		for _, s := range []string{"", ",1", ",2", ",3", ",4", ",8", ",16"} {
			out = append(out, "(%rax,"+x+s+")")
		}
		for _, b := range x86RegClasses["r64"] {
			out = append(out, "-8("+b+","+x+",4)")
		}
		out = append(out, "(%rbp,"+x+")", "(%r13,"+x+",8)", "64(,"+x+",4)", "300(%r12,"+x+",2)")
	}
	return append(out, "(%rax,%rip)", "(%rax,%ecx)", "(%cx)", "(%xmm1)", "(%rax,%xmm1)")
}()

var x86Immediates = []string{
	"0", "1", "-1", "2", "3", "7", "8", "15", "16", "31", "32", "63", "64", "127", "128", "-128", "-129", "255", "256",
	"-255", "-256", "-257", "32767", "32768", "-32768", "-32769", "65535", "65536", "-65535", "-65536", "65537",
	"2147483647", "2147483648", "-2147483648", "-2147483649", "4294967295", "4294967296", "-4294967295", "-4294967296",
	"9223372036854775807", "-9223372036854775808", "0xffffffffffffff80", "0xffffffff80000000", "0xffffffff7fffffff", "0xffffffffffffffff",
}

func x86Operands() asmOperands {
	dollar := func(ns []string) []string {
		out := make([]string, len(ns))
		for i, n := range ns {
			out[i] = "$" + n
		}
		return out
	}
	star := func(op string, list func(string) []string) []string {
		bare, indirect := strings.CutPrefix(op, "*")
		out := list(bare)
		if indirect {
			out = slices.Clone(out)
			for i := range out {
				out[i] = "*" + out[i]
			}
		}
		return out
	}
	class := func(op string) string {
		bare, indirect := strings.CutPrefix(op, "*")
		c := x86RegClass[bare]
		switch {
		case strings.HasPrefix(bare, "$"):
			c = "imm"
		case strings.HasPrefix(bare, "%fs:") && strings.Contains(bare, "("):
			c = "fsmem"
		case strings.HasPrefix(bare, "%fs:"):
			c = "fs"
		case bare == "(%ecx)":
			c = "mem32"
		case strings.Contains(bare, "("):
			c = "mem"
		}
		if indirect && c != "" {
			c = "*" + c
		}
		return c
	}
	return asmOperands{
		arch: "x86",
		wide: x86WideImmediate,
		samples: []string{"%dl", "%dx", "%edx", "%rdx", "%cl", "%al", "%ax", "%eax", "%rax", "%xmm2", "%xmm0", "%ymm2",
			"$1", "(%rbx)", "(%ecx)", "*%rbx", "*(%rbx)", "%fs:0", "%fs:(%rax)"},
		class: class,
		all: func(op string) []string {
			return star(op, func(op string) []string {
				switch c := class(op); c {
				case "imm":
					return dollar(x86Immediates)
				case "mem":
					return x86Memory
				case "fs":
					return []string{"%fs:0", "%fs:40", "%fs:-8", "%fs:-129", "%fs:2147483647"}
				default:
					return x86RegClasses[c]
				}
			})
		},
		ends: func(op string) []string {
			return star(op, func(op string) []string {
				switch c := class(op); c {
				case "imm":
					return dollar([]string{"1", "3", "127", "-128", "128", "-129", "65535", "2147483647"})
				case "mem":
					return []string{"(%rax)", "(%r9)", "8(%rbp)", "-129(%r13)", "(%rsp)", "4(%r12)", "(%rax,%rcx,8)", "(%r8,%rcx,2)", "(%rax,%r15,4)",
						"1000(%r9,%r10)", "64(%rip)", "16(,%r11,8)"}
				case "", "fs":
					return nil
				default:
					regs := x86RegClasses[c]
					return []string{regs[0], regs[1], regs[5], regs[6], regs[8], regs[15]}
				}
			})
		},
	}
}

// x86WideImmediate is an immediate that an instruction of the size that its
// suffix names cannot hold.
func x86WideImmediate(f asmForm) bool {
	if len(f.ops) == 0 || !strings.HasPrefix(f.ops[0], "$") {
		return false
	}
	bits := map[byte]uint{'b': 8, 'w': 16, 'l': 32}[f.mnem[len(f.mnem)-1]]
	n, ok := new(big.Int).SetString(f.ops[0][1:], 0)
	if bits == 0 || !ok {
		return false
	}
	limit := new(big.Int).Lsh(big.NewInt(1), bits)
	least := new(big.Int).Neg(new(big.Int).Rsh(limit, 1))
	return n.Cmp(limit) >= 0 || n.Cmp(least) < 0
}

// asmVerdict says what is wrong with the self-host's answer to a case, or "".
// The two assemblers can choose different bytes for one instruction, and the
// self-host can choose either of them.
func asmVerdict(self, gas, llvm gnuCase, sameShape bool) string {
	agrees := func(o gnuCase) bool { return o.rejected == "" && string(o.bytes) == string(self.bytes) }
	switch {
	case strings.HasPrefix(self.rejected, asmCrash):
		return self.rejected
	case self.rejected != "":
		if sameShape && gas.rejected == "" && llvm.rejected == "" {
			return fmt.Sprintf("refused; GNU as % x", gas.bytes)
		}
	case agrees(gas) || agrees(llvm):
	case gas.rejected != "" && llvm.rejected != "":
		return fmt.Sprintf("% x; GNU as refuses: %s; llvm-mc refuses: %s", self.bytes, gas.rejected, llvm.rejected)
	default:
		return fmt.Sprintf("% x; GNU as % x%s; llvm-mc % x%s", self.bytes, gas.bytes, gas.rejected, llvm.bytes, llvm.rejected)
	}
	return ""
}

type asmJudge struct {
	arch      string
	bin       string
	runner    []string
	gas, llvm gnuAsOracle
	// mc holds the llvm-mc options that name the target.
	mc []string
	// split is an instruction that no case has. It goes between the cases
	// of a disassembly.
	split []byte
	// comment starts a comment in the text of llvm-mc.
	comment string
}

const asmCrash = "crash: "

// selfHost assembles each case. A case that stops the driver has the fault as
// its answer, and a new driver takes the cases after it.
func (j asmJudge) selfHost(t *testing.T, cases []string) []gnuCase {
	t.Helper()
	res := make([]gnuCase, 0, len(cases))
	for len(res) < len(cases) {
		argv := append(slices.Clone(j.runner), j.bin, j.arch)
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Stdin = strings.NewReader(strings.Join(cases[len(res):], "\n%%\n"))
		var out, fault strings.Builder
		cmd.Stdout, cmd.Stderr = &out, &fault
		err := cmd.Run()
		for ln := range strings.Lines(out.String()) {
			ln = strings.TrimSpace(ln)
			if why, no := strings.CutPrefix(ln, "refused "); no {
				res = append(res, gnuCase{rejected: "unknown " + why})
				continue
			}
			b, bad := hex.DecodeString(strings.TrimSpace(strings.TrimPrefix(ln, "ok")))
			if bad != nil {
				t.Fatalf("%q: unreadable answer %q", cases[len(res)], ln)
			}
			res = append(res, gnuCase{bytes: b})
		}
		if err != nil && len(res) < len(cases) {
			why, _, _ := strings.Cut(fault.String(), "\n")
			res = append(res, gnuCase{rejected: asmCrash + why})
		} else if len(res) != len(cases) {
			t.Fatalf("the driver answered %d of %d cases: %v", len(res), len(cases), err)
		}
	}
	return res
}

var asmCaseLabel = regexp.MustCompile(`\bl0\b`)

func (j asmJudge) ask(t *testing.T, cases []string) (self, gas, llvm []gnuCase) {
	t.Helper()
	unique := make([]string, len(cases))
	for i, c := range cases {
		unique[i] = asmCaseLabel.ReplaceAllString(c, "l0_"+strconv.Itoa(i))
	}
	return j.selfHost(t, cases), j.gas.assemble(t, unique), j.llvm.assemble(t, unique)
}

func (j asmJudge) llvmMC(t *testing.T, mode, input string) string {
	t.Helper()
	cmd := exec.Command(j.llvm.as, append([]string{mode}, j.mc...)...)
	cmd.Stdin = strings.NewReader(input)
	var out, fault strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &fault
	if err := cmd.Run(); err != nil {
		t.Fatalf("llvm-mc %s: %v\n%.2000s", mode, err, fault.String())
	}
	return out.String()
}

var asmPrintedNumber = regexp.MustCompile(`-?\b\d+\b`)

// sameAsmText compares two printed instructions. A number can have a sign in
// one and none in the other, so that they differ by a power of 2 that is the
// size of a field.
func sameAsmText(a, b string) bool {
	blank := func(s string) string { return asmPrintedNumber.ReplaceAllString(s, "N") }
	if a == b {
		return true
	}
	if blank(a) != blank(b) {
		return false
	}
	ns, ms := asmPrintedNumber.FindAllString(a, -1), asmPrintedNumber.FindAllString(b, -1)
	for i := range ns {
		n, _ := new(big.Int).SetString(ns[i], 10)
		m, _ := new(big.Int).SetString(ms[i], 10)
		switch n.Sub(n, m).Abs(n).String() {
		case "0", "256", "65536", "4294967296", "18446744073709551616":
		default:
			return false
		}
	}
	return true
}

func asmByteLine(b []byte) string {
	hex := make([]string, len(b))
	for i, v := range b {
		hex[i] = fmt.Sprintf("0x%02x", v)
	}
	return "[" + strings.Join(hex, ",") + "]\n"
}

func sameAsmOperands(a, b string) bool {
	words := func(s string) []string {
		w := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' })
		slices.Sort(w)
		return w
	}
	return slices.Equal(words(a), words(b))
}

// misread names each case whose bytes do not decode to the instruction that
// llvm-mc reads in its text. A case with a label has no such text, because
// the bytes hold a distance. llvm-mc exchanges the sources of an operation
// that commutes, so there the bytes of GNU as decide.
func (j asmJudge) misread(t *testing.T, cases []string, self, gas, llvm []gnuCase) map[int]string {
	t.Helper()
	var at []int
	var text, code strings.Builder
	for i, c := range cases {
		if self[i].rejected == "" && llvm[i].rejected == "" && len(self[i].bytes) > 0 && !asmCaseLabel.MatchString(c) {
			at = append(at, i)
			fmt.Fprintf(&text, "%s\nfern_case_%d:\n", c, i)
			code.WriteString(asmByteLine(self[i].bytes) + asmByteLine(j.split))
		}
	}
	if len(at) == 0 {
		return nil
	}
	tidy := func(s string) string {
		s, _, _ = strings.Cut(s, j.comment)
		return strings.Join(strings.Fields(s), " ")
	}
	parts := func(out, mark string) []string {
		var ps []string
		var cur []string
		for ln := range strings.Lines(out) {
			switch ln = tidy(ln); {
			case ln == "" || ln == ".text":
			case strings.HasPrefix(ln, mark):
				ps, cur = append(ps, strings.Join(cur, " ")), nil
			default:
				cur = append(cur, ln)
			}
		}
		return ps
	}
	mark := tidy(strings.TrimPrefix(strings.TrimSpace(j.llvmMC(t, "-disassemble", asmByteLine(j.split))), ".text"))
	want := parts(j.llvmMC(t, "-filetype=asm", text.String()), "fern_case_")
	got := parts(j.llvmMC(t, "-disassemble", code.String()), mark)
	if len(want) != len(at) || len(got) != len(at) {
		t.Fatalf("%d cases, but llvm-mc printed %d and decoded %d", len(at), len(want), len(got))
	}
	bad := map[int]string{}
	for k, i := range at {
		exchanged := string(self[i].bytes) == string(gas[i].bytes) && sameAsmOperands(got[k], want[k])
		if !sameAsmText(got[k], want[k]) && !exchanged {
			bad[i] = fmt.Sprintf("% x, which decodes as %q and not %q", self[i].bytes, got[k], want[k])
		}
	}
	return bad
}

type asmFinding struct{ shape, line, why string }

func (j asmJudge) report(t *testing.T, found []asmFinding) {
	t.Helper()
	byShape := map[string][]asmFinding{}
	for _, f := range found {
		byShape[f.shape] = append(byShape[f.shape], f)
	}
	shapes := make([]string, 0, len(byShape))
	for s := range byShape {
		shapes = append(shapes, s)
	}
	sort.Strings(shapes)
	for _, s := range shapes {
		fs := byShape[s]
		t.Errorf("%s: %d case(s), first %q: self-host %s", s, len(fs), fs[0].line, fs[0].why)
	}
}

func (j asmJudge) run(t *testing.T, a asmOperands, seeds []string) {
	t.Helper()
	var found []asmFinding
	seen := map[string]bool{}
	var accepted, wave []asmForm
	for _, s := range seeds {
		f := parseAsmForm(s)
		if k := a.shape(f); !seen[k] {
			seen[k] = true
			wave = append(wave, f)
		}
	}
	judged := 0
	gaps := map[string]string{}
	for len(wave) > 0 {
		lines := make([]string, len(wave))
		for i, f := range wave {
			lines[i] = f.String()
		}
		self, gas, llvm := j.ask(t, lines)
		judged += len(lines)
		var next []asmForm
		for i, f := range wave {
			if why := asmVerdict(self[i], gas[i], llvm[i], false); why != "" {
				found = append(found, asmFinding{a.shape(f), lines[i], why})
				continue
			}
			if self[i].rejected != "" {
				if gas[i].rejected == "" && llvm[i].rejected == "" {
					gaps[a.shape(f)] = lines[i]
				}
				continue
			}
			accepted = append(accepted, f)
			for _, g := range a.reshape(f) {
				if k := a.shape(g); !seen[k] {
					seen[k] = true
					next = append(next, g)
				}
			}
		}
		wave = next
	}
	t.Logf("%d shapes tried, %d accepted, %d that only the self-host refuses", judged, len(accepted), len(gaps))
	var cases []string
	var forms []asmForm
	dup := map[string]bool{}
	for _, f := range accepted {
		for _, v := range a.vary(f) {
			c := v.String()
			if dup[c] {
				continue
			}
			dup[c] = true
			cases, forms = append(cases, c), append(forms, v)
		}
	}
	const batch = 200000
	for at := 0; at < len(cases); at += batch {
		part := cases[at:min(at+batch, len(cases))]
		self, gas, llvm := j.ask(t, part)
		misread := j.misread(t, part, self, gas, llvm)
		for i := range part {
			v := forms[at+i]
			why := asmVerdict(self[i], gas[i], llvm[i], !a.wide(v))
			if why == "" {
				why = misread[i]
			}
			if why != "" {
				found = append(found, asmFinding{a.shape(v), part[i], why})
			}
		}
	}
	t.Logf("%d operand cases", len(cases))
	j.report(t, found)
}

func buildAsmCasesDriver(t *testing.T, gcc string) string {
	t.Helper()
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_cases_run.fern")
	return buildSelfHostBin(t, gcc, dir, "drivers/asm_cases_run.fern", "asm_cases")
}

var arm64Conds = []string{"eq", "ne", "cs", "hs", "cc", "lo", "mi", "pl", "vs", "vc", "hi", "ls", "ge", "lt", "gt", "le", "al", "nv"}

var arm64Barriers = []string{"sy", "st", "ld", "ish", "ishst", "ishld", "nsh", "nshst", "nshld", "osh", "oshst", "oshld"}

var (
	arm64GPR    = regexp.MustCompile(`^(?:([wx])(?:\d+|zr)|(wsp)|sp|fp|lr)$`)
	arm64FPR    = regexp.MustCompile(`^([bhsdq])\d+$`)
	arm64Vec    = regexp.MustCompile(`^v\d+(\.\d*[bhsdq])(\[\d+\])?$`)
	arm64Number = regexp.MustCompile(`^(#?)[-+]?(?:0[xX][0-9a-fA-F]+|0[bB][01]+|\d+)$`)
	arm64FImm   = regexp.MustCompile(`^#-?\d+\.\d+$`)
	arm64Modify = regexp.MustCompile(`^(lsl|lsr|asr|ror|uxtb|uxth|uxtw|uxtx|sxtb|sxth|sxtw|sxtx)(?:\s*#?[-\w]+)?$`)
	arm64Mem    = regexp.MustCompile(`^\[([^\]]*)\](!?)$`)
	arm64List   = regexp.MustCompile(`^\{\s*v(\d+)(\.\w+)(?:\s*-\s*v(\d+)\.\w+)?\s*\}$`)
)

func arm64Class(op string) string {
	if m := arm64GPR.FindStringSubmatch(op); m != nil {
		if m[1] == "w" || m[2] != "" {
			return "w"
		}
		return "x"
	}
	if m := arm64FPR.FindStringSubmatch(op); m != nil {
		return m[1]
	}
	if m := arm64Vec.FindStringSubmatch(op); m != nil {
		if m[2] != "" {
			return m[1] + "[]"
		}
		return m[1]
	}
	if m := arm64Modify.FindStringSubmatch(op); m != nil {
		if op == m[1] {
			return m[1]
		}
		return m[1] + "#"
	}
	if m := arm64Mem.FindStringSubmatch(op); m != nil {
		var parts []string
		for _, p := range strings.Split(m[1], ",") {
			c := arm64Class(strings.TrimSpace(p))
			if c == "" {
				return ""
			}
			parts = append(parts, c)
		}
		return "[" + strings.Join(parts, " ") + "]" + m[2]
	}
	if m := arm64List.FindStringSubmatch(op); m != nil {
		n := 1
		if m[3] != "" {
			lo, _ := strconv.Atoi(m[1])
			hi, _ := strconv.Atoi(m[3])
			n = (hi-lo+32)%32 + 1
		}
		return fmt.Sprintf("{%d%s}", n, m[2])
	}
	switch {
	case arm64Number.MatchString(op):
		return "#"
	case arm64FImm.MatchString(op):
		return "#."
	case slices.Contains(arm64Conds, op):
		return "cond"
	case slices.Contains(arm64Barriers, op):
		return "barrier"
	}
	return ""
}

var arm64Immediates = func() []string {
	seen := map[string]bool{}
	var out []string
	add := func(n *big.Int) {
		if s := n.String(); !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for n := int64(-20); n <= 66; n++ {
		add(big.NewInt(n))
	}
	for bit := uint(3); bit <= 64; bit++ {
		for d := int64(-8); d <= 8; d++ {
			if bit > 16 && (d < -1 || d > 1) {
				continue
			}
			n := new(big.Int).Lsh(big.NewInt(1), bit)
			n.Add(n, big.NewInt(d))
			add(n)
			if bit < 64 {
				add(new(big.Int).Neg(n))
			}
		}
	}
	for _, n := range []int64{504, 1008, 1020, 4080, 4092, 8190, 16380, 32760, 65520, 65528, 65536, -1020, 12288, 16773120, 16777216, 16711680,
		4294901760, 0x5555, 0x55555555, 0x33333333, 0x0f0f0f0f, 0xff00ff, 0x7ffe, 0x1fffe0, 0x12345, 0x12340000, 0x5555555555555555, 0x0ff00ff00ff00ff0, 0x00007ffffffff000} {
		add(big.NewInt(n))
	}
	return out
}()

func arm64Registers(c string) []string {
	var out []string
	switch c {
	case "w", "x":
		for i := 0; i < 32; i++ {
			out = append(out, c+strconv.Itoa(i))
		}
		if c == "w" {
			return append(out, "wzr", "wsp")
		}
		return append(out, "xzr", "sp", "fp", "lr")
	case "b", "h", "s", "d", "q":
		for i := 0; i < 33; i++ {
			out = append(out, c+strconv.Itoa(i))
		}
	}
	return out
}

func arm64All(op string, few bool) []string {
	pick := func(all []string, at ...int) []string {
		if !few || len(all) == 0 {
			return all
		}
		var out []string
		for _, i := range at {
			out = append(out, all[i])
		}
		return out
	}
	c := arm64Class(op)
	if m := arm64Mem.FindStringSubmatch(op); m != nil && c != "" {
		parts := strings.Split(m[1], ",")
		var out []string
		for i := range parts {
			for _, v := range arm64All(strings.TrimSpace(parts[i]), few) {
				with := slices.Clone(parts)
				with[i] = v
				out = append(out, "["+strings.Join(with, ", ")+"]"+m[2])
			}
		}
		return out
	}
	if m := arm64Vec.FindStringSubmatch(op); m != nil {
		var out []string
		for i := 0; i < 32; i++ {
			out = append(out, fmt.Sprintf("v%d%s%s", i, m[1], m[2]))
		}
		out = pick(out, 0, 15, 16, 31)
		if m[2] != "" {
			for i := 0; i <= 16; i++ {
				out = append(out, fmt.Sprintf("v3%s[%d]", m[1], i))
			}
		}
		return out
	}
	if m := arm64List.FindStringSubmatch(op); m != nil {
		n := int(c[1] - '0')
		var out []string
		for i := 0; i < 32; i++ {
			if n == 1 {
				out = append(out, fmt.Sprintf("{v%d%s}", i, m[2]))
			} else {
				out = append(out, fmt.Sprintf("{v%d%s-v%d%s}", i, m[2], (i+n-1)%32, m[2]))
			}
		}
		return append(pick(out, 0, 17, 31), fmt.Sprintf("{v3%s-v3%s}", m[2], m[2]))
	}
	if m := arm64Modify.FindStringSubmatch(op); m != nil {
		if op == m[1] {
			return nil
		}
		var out []string
		for i := -1; i <= 65; i++ {
			out = append(out, fmt.Sprintf("%s #%d", m[1], i))
		}
		return append(pick(out, 1, 2, 4, 32, 33, 64), m[1]+" 1", m[1]+" 03", m[1]+"#1")
	}
	if m := arm64Number.FindStringSubmatch(op); m != nil {
		all := arm64Immediates
		if few {
			all = []string{"0", "1", "4", "7", "8", "15", "16", "31", "32", "63", "64", "255", "256", "4095", "-1", "-8", "-256"}
		}
		out := make([]string, len(all))
		for i, n := range all {
			out[i] = "#" + n
		}
		return append(out, "0", "1", "16", "-16", "+8", "010", "0x10", "#010", "#+0x10", "#0b1000")
	}
	switch c {
	case "#.":
		return []string{"#0.0", "#-0.0", "#0.125", "#0.0625", "#0.5", "#1.0", "#-1.0", "#1.9375", "#1.96875", "#2.0", "#2.5", "#31.0", "#-31.0", "#32.0", "#33.0", "#0.1"}
	case "cond":
		return pick(arm64Conds, 0, 1, 11)
	case "barrier":
		return arm64Barriers
	}
	return pick(arm64Registers(c), 0, 17, 30, 32)
}

func arm64Operands() asmOperands {
	samples := []string{"w3", "x3", "wsp", "sp", "b3", "h3", "s3", "d3", "q3", "#1", "#0.0", "#1.0", "eq", "ish",
		"[x3]", "[x3, #16]", "[x3, #16]!", "[x3, x4]", "[x3, x4, lsl #3]", "[x3, w4, uxtw]", "[x3, w4, uxtw #2]", "[x3, w4, sxtw]", "[x3, w4, sxtw #0]",
		"[x3, x4, sxtx]", "[x3, x4, sxtx #1]", "[x3, x4, lsl #0]", "[w3]", "[x3, w4]"}
	for _, t := range []string{".8b", ".16b", ".4h", ".8h", ".2s", ".4s", ".1d", ".2d", ".1q"} {
		samples = append(samples, "v3"+t, "{v3"+t+"}", "{v3"+t+"-v4"+t+"}", "{v3"+t+"-v5"+t+"}", "{v3"+t+"-v6"+t+"}")
	}
	for _, t := range []string{".b", ".h", ".s", ".d"} {
		samples = append(samples, "v3"+t+"[1]")
	}
	for _, m := range []string{"lsl", "lsr", "asr", "ror", "uxtb", "uxth", "uxtw", "uxtx", "sxtb", "sxth", "sxtw", "sxtx"} {
		samples = append(samples, m+" #1")
		if m[1] == 'x' {
			samples = append(samples, m)
		}
	}
	return asmOperands{
		arch:    "arm64",
		samples: samples,
		class:   arm64Class,
		all:     func(op string) []string { return arm64All(op, false) },
		ends:    func(op string) []string { return arm64All(op, true) },
		wide:    func(asmForm) bool { return false },
	}
}

func arm64AsmJudge(t *testing.T) asmJudge {
	t.Helper()
	return newAsmJudge(t, "arm64", gnuArm64Oracle(t), []byte{0x40, 0x05, 0, 0}, "//",
		"-triple=aarch64-linux-gnu", "-mattr=+v8.2a,+aes,+sha2,+fullfp16,+dotprod,+mte")
}

func TestSelfHostArm64OperandsMatchAssemblers(t *testing.T) {
	scalar, _ := arm64TableCases()
	arm64AsmJudge(t).run(t, arm64Operands(), slices.Concat(scalar, arm64VecTableCases(t), arm64FormCases()))
}

func newAsmJudge(t *testing.T, arch string, gas gnuAsOracle, split []byte, comment string, mc ...string) asmJudge {
	t.Helper()
	as, err := exec.LookPath("llvm-mc")
	if err != nil {
		as, err = exec.LookPath("llvm-mc-18")
	}
	if err != nil {
		if envflag.On("FERN_REQUIRE_LLVM_MC") {
			t.Fatal("llvm-mc not on PATH and FERN_REQUIRE_LLVM_MC=1: this lane installs it")
		}
		t.Skip("llvm-mc not on PATH")
	}
	gcc, runner := x86_64Tooling(t)
	j := asmJudge{arch: arch, bin: buildAsmCasesDriver(t, gcc), runner: runner, gas: gas, llvm: gas, split: split, comment: comment, mc: mc}
	j.llvm.as, j.llvm.asArgs = as, append([]string{"-filetype=obj"}, mc...)
	return j
}

func x86AsmJudge(t *testing.T) asmJudge {
	t.Helper()
	return newAsmJudge(t, "x86", gnuX86Oracle(t), []byte{0x0f, 0xb9, 0xc0}, "#",
		"-triple=x86_64-linux-gnu", "-mcpu=x86-64-v3", "-mattr=+aes,+pclmul,+sha")
}

func TestSelfHostX86OperandsMatchAssemblers(t *testing.T) {
	x86AsmJudge(t).run(t, x86Operands(), append(x86TableCases(), x86FormCases()...))
}

// A fault in each part of an encoding must give a finding.
func TestAsmJudgeFindsPlantedFaults(t *testing.T) {
	type fault struct {
		name    string
		bytes   []byte
		decodes bool
	}
	for _, c := range []struct {
		name   string
		judge  func(*testing.T) asmJudge
		line   string
		faults []fault
	}{
		{"x86-64", x86AsmJudge, "addq $5, 8(%rbx)", []fault{
			{"no REX.W prefix", []byte{0x83, 0x43, 0x08, 0x05}, false},
			{"displacement of 32 bits", []byte{0x48, 0x83, 0x83, 0x08, 0, 0, 0, 0x05}, true},
			{"other immediate", []byte{0x48, 0x83, 0x43, 0x08, 0x06}, false},
			{"other base", []byte{0x49, 0x83, 0x43, 0x08, 0x05}, false},
		}},
		{"arm64", arm64AsmJudge, "add x1, x2, w3, uxtw #1", []fault{
			{"32-bit operation", []byte{0x41, 0x44, 0x23, 0x0b}, false},
			{"flags set", []byte{0x41, 0x44, 0x23, 0xab}, false},
			{"other amount", []byte{0x41, 0x48, 0x23, 0x8b}, false},
			{"other base", []byte{0x61, 0x44, 0x23, 0x8b}, false},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			j := c.judge(t)
			cases := []string{c.line}
			self, gas, llvm := j.ask(t, cases)
			judge := func(b []byte) (verdict, misread string) {
				planted := []gnuCase{{bytes: b}}
				return asmVerdict(planted[0], gas[0], llvm[0], true), j.misread(t, cases, planted, gas, llvm)[0]
			}
			if verdict, misread := judge(self[0].bytes); verdict != "" || misread != "" {
				t.Fatalf("%q has no fault, but the judge finds %q and %q", c.line, verdict, misread)
			}
			for _, f := range c.faults {
				verdict, misread := judge(f.bytes)
				if verdict == "" {
					t.Errorf("%s: the comparison finds no fault", f.name)
				}
				if (misread == "") != f.decodes {
					t.Errorf("%s: the decoded text gives %q", f.name, misread)
				}
			}
			if asmVerdict(gnuCase{rejected: "unknown"}, gas[0], llvm[0], true) == "" {
				t.Error("the comparison finds no fault in a refusal")
			}
			if asmVerdict(self[0], gnuCase{rejected: "no"}, gnuCase{rejected: "no"}, true) == "" {
				t.Error("the comparison finds no fault in a line that the two assemblers refuse")
			}
		})
	}
}
