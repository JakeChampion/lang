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
		s, _, _ = strings.Cut(s, "#")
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

func x86AsmJudge(t *testing.T) asmJudge {
	t.Helper()
	mc, err := exec.LookPath("llvm-mc")
	if err != nil {
		mc, err = exec.LookPath("llvm-mc-18")
	}
	if err != nil {
		if envflag.On("FERN_REQUIRE_LLVM_MC") {
			t.Fatal("llvm-mc not on PATH and FERN_REQUIRE_LLVM_MC=1: this lane installs it")
		}
		t.Skip("llvm-mc not on PATH")
	}
	gcc, runner := x86_64Tooling(t)
	j := asmJudge{arch: "x86", bin: buildAsmCasesDriver(t, gcc), runner: runner, gas: gnuX86Oracle(t), split: []byte{0x0f, 0xb9, 0xc0},
		mc: []string{"-triple=x86_64-linux-gnu", "-mcpu=x86-64-v3", "-mattr=+aes,+pclmul,+sha"}}
	j.llvm = j.gas
	j.llvm.as, j.llvm.asArgs = mc, append([]string{"-filetype=obj"}, j.mc...)
	return j
}

func TestSelfHostX86OperandsMatchAssemblers(t *testing.T) {
	x86AsmJudge(t).run(t, x86Operands(), append(x86TableCases(), x86FormCases()...))
}

// A fault in each part of an encoding must give a finding.
func TestAsmJudgeFindsPlantedFaults(t *testing.T) {
	j := x86AsmJudge(t)
	const line = "addq $5, 8(%rbx)"
	cases := []string{line}
	self, gas, llvm := j.ask(t, cases)
	judge := func(b []byte) (verdict, misread string) {
		planted := []gnuCase{{bytes: b}}
		return asmVerdict(planted[0], gas[0], llvm[0], true), j.misread(t, cases, planted, gas, llvm)[0]
	}
	if verdict, misread := judge(self[0].bytes); verdict != "" || misread != "" {
		t.Fatalf("%q has no fault, but the judge finds %q and %q", line, verdict, misread)
	}
	for _, c := range []struct {
		name    string
		bytes   []byte
		decodes bool
	}{
		{"no REX.W prefix", []byte{0x83, 0x43, 0x08, 0x05}, false},
		{"displacement of 32 bits", []byte{0x48, 0x83, 0x83, 0x08, 0, 0, 0, 0x05}, true},
		{"other immediate", []byte{0x48, 0x83, 0x43, 0x08, 0x06}, false},
		{"other base", []byte{0x49, 0x83, 0x43, 0x08, 0x05}, false},
	} {
		verdict, misread := judge(c.bytes)
		if verdict == "" {
			t.Errorf("%s: the comparison finds no fault", c.name)
		}
		if (misread == "") != c.decodes {
			t.Errorf("%s: the decoded text gives %q", c.name, misread)
		}
	}
	if asmVerdict(gnuCase{rejected: "unknown"}, gas[0], llvm[0], true) == "" {
		t.Error("the comparison finds no fault in a refusal")
	}
	if asmVerdict(self[0], gnuCase{rejected: "no"}, gnuCase{rejected: "no"}, true) == "" {
		t.Error("the comparison finds no fault in a line that the two assemblers refuse")
	}
}
