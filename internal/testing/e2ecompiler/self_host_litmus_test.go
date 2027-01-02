package e2ecompiler

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// CI-DARK: FERN_UPDATE_LITMUS — scripts/litmus sets it to write the tests; CI only compares them.

// A litmus test: some threads of tests/litmus/threads.fern, the values that
// they must not or can read, and what herd7 says for each architecture.
//
// `cond` is a condition of herd7. `N:rK` is the value that the thread N wrote
// to word K of its private words.
type litmusShape struct {
	name    string
	threads []string
	// The shared words that start with the value 1 and not 0.
	init string
	cond string
	// Whether an execution of the model can meet the condition.
	arm64, x86 bool
	// Emit the threads with no acquire, no release and no lock. This is the
	// control that shows that the condition needs them.
	weak bool
}

var litmusShapes = append([]litmusShape{
	// Message passing: a reader that sees the release store sees the data.
	{name: "MP", threads: []string{"store_then_release", "acquire_then_load"}, cond: "1:r0=1 /\\ 1:r1=0"},
	{name: "MP-weak", threads: []string{"store_then_release", "acquire_then_load"}, cond: "1:r0=1 /\\ 1:r1=0", weak: true, arm64: true},
	{name: "MP-plain", threads: []string{"store_then_store", "load_then_load"}, cond: "1:r0=1 /\\ 1:r1=0", arm64: true},
	{name: "MP-add", threads: []string{"store_then_add", "add_then_load"}, cond: "1:r0=1 /\\ 1:r1=0"},
	{name: "MP-add-weak", threads: []string{"store_then_add", "add_then_load"}, cond: "1:r0=1 /\\ 1:r1=0", weak: true, arm64: true},
	// A lock: the next owner sees the data that the owner before it wrote.
	{name: "LOCK", threads: []string{"store_then_unlock", "lock_then_load"}, init: "y", cond: "1:r0=0 /\\ 1:r1=0"},
	{name: "LOCK-weak", threads: []string{"store_then_unlock", "lock_then_load"}, init: "y", cond: "1:r0=0 /\\ 1:r1=0", weak: true, arm64: true},
	// Store buffering: a release store and an acquire load of a different
	// word have no order that a program can use on each target.
	{name: "SB-release-acquire", threads: []string{"release_then_acquire", "release_then_acquire:yx"}, cond: "0:r0=0 /\\ 1:r0=0", x86: true},
	{name: "SB-cas", threads: []string{"cas_then_acquire", "cas_then_acquire:yx"}, cond: "0:r0=0 /\\ 1:r0=0"},
	{name: "SB-cas-weak", threads: []string{"cas_then_acquire", "cas_then_acquire:yx"}, cond: "0:r0=0 /\\ 1:r0=0", weak: true, arm64: true, x86: true},
	{name: "SB-add", threads: []string{"add_then_acquire", "add_then_acquire:yx"}, cond: "0:r0=0 /\\ 1:r0=0"},
	{name: "SB-cas-plain", threads: []string{"cas_then_load", "cas_then_load:yx"}, cond: "0:r0=0 /\\ 1:r0=0"},
	// The park of std/handover: the producer publishes and then looks for a
	// parked consumer, and the consumer parks and then looks for a message.
	{name: "PARK", threads: []string{"release_then_cas", "cas_then_acquire:yx"}, cond: "0:r0=0 /\\ 1:r0=0"},
	{name: "PARK-weak", threads: []string{"release_then_cas", "cas_then_acquire:yx"}, cond: "0:r0=0 /\\ 1:r0=0", weak: true, arm64: true, x86: true},
	// Load buffering: two loads do not each see the store after the other.
	{name: "LB", threads: []string{"load_then_release", "acquire_then_store"}, cond: "0:r0=1 /\\ 1:r0=1"},
	{name: "LB-weak", threads: []string{"load_then_release", "acquire_then_store"}, cond: "0:r0=1 /\\ 1:r0=1", weak: true, arm64: true},
	// Write-to-read causality, through a thread between the other two.
	{name: "WRC", threads: []string{"store_one", "load_acquire_then_release", "acquire_then_load"}, cond: "1:r0=1 /\\ 2:r0=1 /\\ 2:r1=0"},
	{name: "WRC-weak", threads: []string{"store_one", "load_acquire_then_release", "acquire_then_load"}, cond: "1:r0=1 /\\ 2:r0=1 /\\ 2:r1=0", weak: true, arm64: true},
	// Two readers see two independent stores in the same order.
	{name: "IRIW", threads: []string{"release_one", "release_one:yx", "acquire_then_acquire", "acquire_then_acquire:yx"}, cond: "2:r0=1 /\\ 2:r1=0 /\\ 3:r0=1 /\\ 3:r1=0"},
	{name: "IRIW-weak", threads: []string{"release_one", "release_one:yx", "acquire_then_acquire", "acquire_then_acquire:yx"}, cond: "2:r0=1 /\\ 2:r1=0 /\\ 3:r0=1 /\\ 3:r1=0", weak: true, arm64: true},
	// A relaxed access and a fence next to it have the order of the fence.
	{name: "MP-fence", threads: []string{"store_then_fence", "fence_then_load"}, cond: "1:r0=1 /\\ 1:r1=0"},
	{name: "MP-fence-weak", threads: []string{"store_then_fence", "fence_then_load"}, cond: "1:r0=1 /\\ 1:r1=0", weak: true, arm64: true},
	{name: "MP-relaxed", threads: []string{"store_then_relaxed", "relaxed_then_load"}, cond: "1:r0=1 /\\ 1:r1=0", arm64: true},
	{name: "SB-fence", threads: []string{"full_fence", "full_fence:yx"}, cond: "0:r0=0 /\\ 1:r0=0"},
	{name: "SB-fence-weak", threads: []string{"full_fence", "full_fence:yx"}, cond: "0:r0=0 /\\ 1:r0=0", weak: true, arm64: true, x86: true},
	{name: "SB-relaxed", threads: []string{"relaxed_then_relaxed", "relaxed_then_relaxed:yx"}, cond: "0:r0=0 /\\ 1:r0=0", arm64: true, x86: true},
	{name: "SB-seqcst", threads: []string{"seqcst_then_seqcst", "seqcst_then_seqcst:yx"}, cond: "0:r0=0 /\\ 1:r0=0"},
}, litmusOperations()...)

// litmusOperations has a shape for each order of each operation that reads
// and writes a word, and the shapes of the widths below 64 bits.
func litmusOperations() []litmusShape {
	var out []litmusShape
	for _, op := range []string{"swap", "add", "and", "or", "cas"} {
		// `and` clears a word that starts with 1. Each other operation puts
		// 1 in a word that starts with 0.
		init, both, start, next := "", "", "0", "1"
		if op == "and" {
			init, both, start, next = "y", "xy", "1", "0"
		}
		acquire := litmusShape{name: "MP-" + op + "-acquire", threads: []string{"store_then_release", op + "_acquire_then_load"}, cond: "1:r0=1 /\\ 1:r1=0"}
		release := litmusShape{name: "MP-" + op + "-release", threads: []string{"store_then_" + op + "_release", "acquire_then_load"}, init: init, cond: "1:r0=" + next + " /\\ 1:r1=0"}
		for _, s := range []litmusShape{acquire, release} {
			out = append(out, s)
			s.name, s.weak, s.arm64 = s.name+"-weak", true, true
			out = append(out, s)
		}
		out = append(out, litmusShape{name: "SB-" + op + "-seqcst", threads: []string{op + "_seqcst_then_seqcst", op + "_seqcst_then_seqcst:yx"}, init: both, cond: "0:r0=" + start + " /\\ 1:r0=" + start})
		// Two relaxed operations do not each read the value at the start.
		for _, width := range []string{"", "8", "16", "32"} {
			name := op + width + "_relaxed"
			out = append(out, litmusShape{name: "ATOM-" + op + width, threads: []string{name, name}, init: strings.Trim(both, "y"), cond: "0:r0=" + start + " /\\ 1:r0=" + start})
		}
	}
	for _, width := range []string{"8", "16", "32"} {
		out = append(out, litmusShape{name: "MP-" + width, threads: []string{"store_then_release" + width, "acquire" + width + "_then_load"}, cond: "1:r0=1 /\\ 1:r1=0"})
	}
	return out
}

// A value that a thread holds: a constant when `base` is "", and an address
// or a value that a load gave when it is not.
type litmusVal struct {
	base string
	off  int64
}

// An access of a thread to the low `bits` of a shared word, or a fence, which
// has no word. `args` are the values that it writes, and `out` is the number
// of the value that it reads, or -1.
type litmusAccess struct {
	op, word string
	bits     int
	args     []litmusVal
	out      int
}

// The state of a thread while the converter follows its instructions.
type litmusThread struct {
	regs   map[string]litmusVal
	stack  map[int64]litmusVal
	seq    []litmusAccess
	loads  int
	result map[int64]int
	// The loop that is an `and` or an `or` on x86-64: its operation, the
	// value of its operand, and the register with the new value.
	loop    string
	operand litmusVal
}

func (m *litmusThread) reg(name string) (litmusVal, error) {
	if v, ok := m.regs[name]; ok {
		return v, nil
	}
	return litmusVal{base: "?" + name}, nil
}

// load reads the word at `at`: a word of the stack, or a shared word.
func (m *litmusThread) load(op string, bits int, at litmusVal, args ...litmusVal) (litmusVal, error) {
	switch at.base {
	case "sp":
		v, ok := m.stack[at.off]
		if !ok {
			return v, fmt.Errorf("a load of the stack word %d, which has no value", at.off)
		}
		return v, nil
	case "x", "y":
		if at.off != 0 {
			return at, fmt.Errorf("an access at offset %d of %s", at.off, at.base)
		}
		m.seq = append(m.seq, litmusAccess{op: op, word: at.base, bits: bits, args: args, out: m.loads})
		m.loads++
		return litmusVal{base: "load" + strconv.Itoa(m.loads-1)}, nil
	}
	return at, fmt.Errorf("a load from %v", at)
}

func (m *litmusThread) store(op string, bits int, at, v litmusVal) error {
	switch at.base {
	case "sp":
		m.stack[at.off] = v
		return nil
	case "out":
		n, err := strconv.Atoi(strings.TrimPrefix(v.base, "load"))
		if err != nil {
			return fmt.Errorf("the result %v is not a value that the thread read", v)
		}
		m.result[at.off/8] = n
		return nil
	case "x", "y":
		if at.off != 0 || v.base != "" {
			return fmt.Errorf("a store of %v at %v", v, at)
		}
		m.seq = append(m.seq, litmusAccess{op: op, word: at.base, bits: bits, args: []litmusVal{v}, out: -1})
		return nil
	}
	return fmt.Errorf("a store to %v", at)
}

// move adds `by` to the stack pointer `sp`.
func (m *litmusThread) move(sp string, by int64) {
	v := m.regs[sp]
	v.off += by
	m.regs[sp] = v
}

var litmusArm64Atomic = regexp.MustCompile(`^(cas|swp|ldadd|ldclr|ldset)(?:al|a|l)?([bh]?)$`)

// litmusArm64Op gives the name of the access `op` with no order, and its
// width if the name has one.
func litmusArm64Op(op string) (string, int) {
	widths := map[string]int{"b": 8, "h": 16}
	if m := litmusArm64Atomic.FindStringSubmatch(op); m != nil {
		return m[1], widths[m[2]]
	}
	switch op {
	case "ldr", "str", "dmb":
		return op, 0
	case "ldar", "ldarb", "ldarh":
		return "ldr", widths[op[4:]]
	case "stlr", "stlrb", "stlrh":
		return "str", widths[op[4:]]
	case "ldrb", "ldrh", "strb", "strh":
		return op[:3], widths[op[3:]]
	}
	return "", 0
}

// arm64 follows one instruction. The conversion refuses each instruction that
// it does not know, because that instruction could be an access.
func (m *litmusThread) arm64(op string, a []string) error {
	imm := func(s string) int64 {
		n, err := strconv.ParseInt(strings.TrimPrefix(s, "#"), 0, 64)
		if err != nil {
			panic(err)
		}
		return n
	}
	// The address operand from a[i]: [reg], [reg, #n], [reg, #n]! or [reg], #n.
	addr := func(i int) litmusVal {
		name := strings.Trim(a[i], "[]")
		at, _ := m.reg(name)
		if i+1 < len(a) {
			n := imm(strings.TrimRight(a[i+1], "]!"))
			switch {
			case strings.HasSuffix(a[i+1], "!"):
				m.move(name, n)
				at.off += n
			case strings.HasSuffix(a[i], "]"):
				m.move(name, n)
			default:
				at.off += n
			}
		}
		return at
	}
	// A register has the same value under its name of 32 bits.
	bits := 64
	for i, arg := range a {
		if n, ok := strings.CutPrefix(arg, "w"); ok {
			a[i], bits = "x"+n, 32
		}
	}
	atomic, width := litmusArm64Op(op)
	if width != 0 {
		bits = width
	}
	switch atomic {
	case "ldr":
		v, err := m.load(op, bits, addr(1))
		m.regs[a[0]] = v
		return err
	case "str":
		v, _ := m.reg(a[0])
		return m.store(op, bits, addr(1), v)
	case "cas":
		old, _ := m.reg(a[0])
		next, _ := m.reg(a[1])
		v, err := m.load(op, bits, addr(2), old, next)
		m.regs[a[0]] = v
		return err
	case "swp", "ldadd", "ldclr", "ldset":
		n, _ := m.reg(a[0])
		v, err := m.load(op, bits, addr(2), n)
		m.regs[a[1]] = v
		return err
	case "dmb":
		m.seq = append(m.seq, litmusAccess{op: op + " " + a[0], out: -1})
		return nil
	}
	switch op {
	case "mvn":
		v, err := m.reg(a[1])
		if v.base != "" {
			return fmt.Errorf("the complement of %v", v)
		}
		m.regs[a[0]] = litmusVal{off: ^v.off}
		return err
	case "mov":
		if strings.HasPrefix(a[1], "#") {
			m.regs[a[0]] = litmusVal{off: imm(a[1])}
			return nil
		}
		v, err := m.reg(a[1])
		m.regs[a[0]] = v
		return err
	case "stp", "ldp":
		at := addr(2)
		for i := range 2 {
			w := litmusVal{base: at.base, off: at.off + int64(i)*8}
			if w.base != "sp" {
				return fmt.Errorf("%s of shared words", op)
			}
			if op == "stp" {
				m.stack[w.off], _ = m.reg(a[i])
				continue
			}
			v, err := m.load(op, 64, w)
			if err != nil {
				return err
			}
			m.regs[a[i]] = v
		}
		return nil
	}
	return fmt.Errorf("an instruction that the converter does not know")
}

// litmusX86Reg gives the name of 64 bits of a register, and the width of
// `name`. The register of a smaller name has the value of its 64 bits here.
func litmusX86Reg(name string) (string, int) {
	for _, bits := range []int{64, 32, 16, 8} {
		for _, r := range []string{"rax", "rbx", "rcx", "rdx", "rsi", "rdi", "rsp", "rbp", "r8", "r9", "r10", "r11", "r12", "r13", "r14", "r15"} {
			if litmusX86Name(r, bits) == name {
				return r, bits
			}
		}
	}
	return name, 64
}

// litmusX86Name is the name of the low `bits` of the register `r`.
func litmusX86Name(r string, bits int) string {
	if bits == 64 {
		return r
	}
	if r[1] >= '0' && r[1] <= '9' {
		return r + map[int]string{32: "d", 16: "w", 8: "b"}[bits]
	}
	switch {
	case bits == 32:
		return "e" + r[1:]
	case bits == 16:
		return r[1:]
	case strings.HasSuffix(r, "x"):
		return r[1:2] + "l"
	}
	return r[1:] + "l"
}

func (m *litmusThread) x86(op string, a []string) error {
	wide := func(s string) string {
		name, _ := litmusX86Reg(strings.TrimPrefix(s, "%"))
		return name
	}
	mem := func(s string) (litmusVal, bool) {
		i := strings.IndexByte(s, '(')
		if i < 0 {
			return litmusVal{}, false
		}
		at, _ := m.reg(wide(strings.TrimSuffix(s[i+1:], ")")))
		n, _ := strconv.ParseInt(s[:i], 0, 64)
		at.off += n
		return at, true
	}
	val := func(s string) (litmusVal, error) {
		if n, ok := strings.CutPrefix(s, "$"); ok {
			c, err := strconv.ParseInt(n, 0, 64)
			return litmusVal{off: c}, err
		}
		return m.reg(wide(s))
	}
	bits := map[byte]int{'b': 8, 'w': 16, 'l': 32, 'q': 64}[op[len(op)-1]]
	lock, name := "", op
	if n, ok := strings.CutPrefix(op, "lock "); ok {
		lock, name = "lock ", n
	}
	switch base := name[:len(name)-1]; {
	case base == "cmpxchg" && lock != "":
		next, _ := m.reg(wide(a[0]))
		at, _ := mem(a[1])
		if next.base == "loop" {
			// The load before the loop gives the first expected value.
			last := len(m.seq) - 1
			if last < 0 || m.seq[last].word != at.base || m.regs["rax"].base != "load"+strconv.Itoa(m.seq[last].out) {
				return fmt.Errorf("the loop does not start with a load of its word")
			}
			// Only the exchange that succeeds has an effect. It writes the
			// operand, because the words of the shapes are 0 or 1.
			if m.operand.off != map[string]int64{"and": 0, "or": 1}[m.loop] {
				return fmt.Errorf("the loop does not write its operand %d", m.operand.off)
			}
			m.seq[last].op, m.seq[last].args = m.loop, []litmusVal{m.operand}
			return nil
		}
		v, err := m.load("cmpxchg", bits, at, m.regs["rax"], next)
		m.regs["rax"] = v
		return err
	case base == "xadd" && lock != "", base == "xchg" && lock == "":
		n, _ := m.reg(wide(a[0]))
		at, _ := mem(a[1])
		v, err := m.load(base, bits, at, n)
		m.regs[wide(a[0])] = v
		return err
	case base == "and" || base == "or":
		at, ok := mem(a[0])
		v := m.stack[at.off]
		if !ok || at.base != "sp" || v.base != "" {
			break
		}
		m.loop, m.operand = base, v
		m.regs[wide(a[1])] = litmusVal{base: "loop"}
		return nil
	}
	switch op {
	case "jne":
		if m.loop == "" {
			break
		}
		m.loop = ""
		return nil
	case "mfence":
		m.seq = append(m.seq, litmusAccess{op: op, out: -1})
		return nil
	case "movzbl", "movzwl":
		if at, ok := mem(a[0]); ok {
			v, err := m.load("mov", map[string]int{"movzbl": 8, "movzwl": 16}[op], at)
			m.regs[wide(a[1])] = v
			return err
		}
		v, err := m.reg(wide(a[0]))
		m.regs[wide(a[1])] = v
		return err
	case "movq", "movl", "movw", "movb":
		if at, ok := mem(a[0]); ok {
			v, err := m.load("mov", bits, at)
			m.regs[wide(a[1])] = v
			return err
		}
		v, err := val(a[0])
		if err != nil {
			return err
		}
		if at, ok := mem(a[1]); ok {
			return m.store("mov", bits, at, v)
		}
		m.regs[wide(a[1])] = v
		return nil
	case "xorl":
		if a[0] != a[1] {
			break
		}
		m.regs[wide(a[0])] = litmusVal{}
		return nil
	case "pushq":
		v, err := val(a[0])
		m.move("rsp", -8)
		m.stack[m.regs["rsp"].off] = v
		return err
	case "popq":
		v, err := m.load("mov", 64, m.regs["rsp"])
		m.move("rsp", 8)
		m.regs[wide(a[0])] = v
		return err
	}
	return fmt.Errorf("an instruction that the converter does not know")
}

// followLitmusThread gives the accesses of the function `name` in the
// assembly text to its shared words. `swapped` exchanges the two words.
func followLitmusThread(t *testing.T, text, arch, name string, swapped bool) *litmusThread {
	t.Helper()
	m := &litmusThread{regs: map[string]litmusVal{}, stack: map[int64]litmusVal{}, result: map[int64]int{}}
	params := []litmusVal{{base: "x"}, {base: "y"}, {base: "out"}}
	if swapped {
		params[0], params[1] = params[1], params[0]
	}
	// The stack at the entry has the parameters: each in 16 bytes on arm64,
	// and each in 8 bytes after the return address on x86-64.
	first, step, sp := int64(0), int64(16), "sp"
	if arch == "x86-64" {
		first, step, sp = 8, 8, "rsp"
	}
	m.regs[sp] = litmusVal{base: "sp"}
	for i, p := range params {
		m.stack[first+int64(i)*step] = p
	}
	for _, line := range strings.Split(asmBody(t, text, "__fn_"+name), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasSuffix(line, ":") || strings.HasPrefix(line, ".") {
			continue
		}
		if line == "ret" {
			return m
		}
		op, rest, _ := strings.Cut(line, " ")
		if op == "lock" {
			second, args, _ := strings.Cut(rest, " ")
			op, rest = op+" "+second, args
		}
		args := strings.Split(rest, ",")
		for i := range args {
			args[i] = strings.TrimSpace(args[i])
		}
		follow := m.arm64
		if arch == "x86-64" {
			follow = m.x86
		}
		if err := follow(op, args); err != nil {
			t.Fatalf("%s %s: %q: %v", arch, name, line, err)
		}
	}
	t.Fatalf("%s %s: the function has no `ret`", arch, name)
	return nil
}

// The instructions of the thread for herd7, and the register of each value
// that the thread reads. X0 and X1, or rsi and rdi, hold the addresses.
func (m *litmusThread) instructions(arch string, weak bool) ([]string, []string) {
	var code, outs []string
	if arch == "arm64" {
		next := 2
		reg := func() string { next++; return "X" + strconv.Itoa(next-1) }
		set := func(v litmusVal) string {
			r := reg()
			code = append(code, fmt.Sprintf("MOV %s,#%d", r, v.off))
			return r
		}
		for _, a := range m.seq {
			op, at := strings.ToUpper(a.op), "["+map[string]string{"x": "X0", "y": "X1"}[a.word]+"]"
			if a.word == "" {
				if !weak {
					code = append(code, op)
				}
				continue
			}
			if name, _ := litmusArm64Op(a.op); weak {
				op = strings.ToUpper(name) + map[int]string{8: "B", 16: "H"}[a.bits]
			}
			// The name of a register in an access of this width.
			w := func(r string) string {
				if a.bits < 64 {
					return "W" + r[1:]
				}
				return r
			}
			switch {
			case a.out < 0:
				code = append(code, fmt.Sprintf("%s %s,%s", op, w(set(a.args[0])), at))
			case len(a.args) == 0:
				r := reg()
				code = append(code, fmt.Sprintf("%s %s,%s", op, w(r), at))
				outs = append(outs, r)
			case len(a.args) == 1:
				n, r := set(a.args[0]), reg()
				code = append(code, fmt.Sprintf("%s %s,%s,%s", op, w(n), w(r), at))
				outs = append(outs, r)
			default:
				old, n := set(a.args[0]), set(a.args[1])
				code = append(code, fmt.Sprintf("%s %s,%s,%s", op, w(old), w(n), at))
				outs = append(outs, old)
			}
		}
		return code, outs
	}
	free := []string{"rbx", "rcx", "rdx", "r8", "r9", "r10", "r11"}
	reg := func() string { r := free[0]; free = free[1:]; return r }
	for _, a := range m.seq {
		if a.word == "" {
			if !weak {
				code = append(code, a.op)
			}
			continue
		}
		at := "(%" + map[string]string{"x": "rsi", "y": "rdi"}[a.word] + ")"
		size := map[int]string{8: "b", 16: "w", 32: "l", 64: "q"}[a.bits]
		w := func(r string) string { return "%" + litmusX86Name(r, a.bits) }
		// herd7 has no `xadd`. An exchange is also one locked read and
		// write of the word. No condition looks at the sum.
		lock, exchange := "lock ", "xchg"+size
		if weak {
			lock, exchange = "", "uxch"+size
		}
		switch {
		case a.out < 0:
			code = append(code, fmt.Sprintf("mov%s $%d,%s", size, a.args[0].off, at))
		case len(a.args) == 0:
			r := reg()
			code = append(code, fmt.Sprintf("mov%s %s,%s", size, at, w(r)))
			outs = append(outs, r)
		case len(a.args) == 1:
			r := reg()
			code = append(code, fmt.Sprintf("movq $%d,%%%s", a.args[0].off, r), fmt.Sprintf("%s %s,%s", exchange, w(r), at))
			outs = append(outs, r)
		default:
			n, r := reg(), reg()
			code = append(code, fmt.Sprintf("movq $%d,%%rax", a.args[0].off), fmt.Sprintf("movq $%d,%%%s", a.args[1].off, n),
				fmt.Sprintf("%scmpxchg%s %s,%s", lock, size, at, w(n)), fmt.Sprintf("movq %%rax,%%%s", r))
			outs = append(outs, r)
		}
	}
	return code, outs
}

var litmusResult = regexp.MustCompile(`(\d+):r(\d+)`)

// litmusText is the test `s` in the format of herd7, from the assembly text
// of the threads.
func litmusText(t *testing.T, text, arch string, s litmusShape) string {
	t.Helper()
	var code, outs [][]string
	var results []map[int64]int
	bits := map[string]int{}
	for _, name := range s.threads {
		name, order, _ := strings.Cut(name, ":")
		m := followLitmusThread(t, text, arch, name, order == "yx")
		c, o := m.instructions(arch, s.weak)
		for _, a := range m.seq {
			if old := bits[a.word]; old != 0 && old != a.bits {
				t.Fatalf("%s %s: accesses of %d and %d bits to %s", arch, s.name, old, a.bits, a.word)
			}
			bits[a.word] = a.bits
		}
		code, outs, results = append(code, c), append(outs, o), append(results, m.result)
	}
	herdArch, rx, ry := "AArch64", "X0", "X1"
	if arch == "x86-64" {
		herdArch, rx, ry = "X86_64", "rsi", "rdi"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n{\n", herdArch, s.name)
	for _, w := range []string{"x", "y"} {
		start := 0
		if strings.Contains(s.init, w) {
			start = 1
		}
		width := bits[w]
		if width == 0 {
			width = 64
		}
		fmt.Fprintf(&b, "int%d_t %s=%d;\n", width, w, start)
	}
	for i := range s.threads {
		fmt.Fprintf(&b, "%d:%s=x; %d:%s=y;", i, rx, i, ry)
		if arch == "arm64" {
			for _, r := range outs[i] {
				fmt.Fprintf(&b, " int64_t %d:%s;", i, r)
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	rows, widths := 0, make([]int, len(code))
	for i, c := range code {
		rows, widths[i] = max(rows, len(c)), 2
		for _, line := range c {
			widths[i] = max(widths[i], len(line))
		}
	}
	for row := -1; row < rows; row++ {
		for i, c := range code {
			cell := ""
			if row < 0 {
				cell = "P" + strconv.Itoa(i)
			} else if row < len(c) {
				cell = c[row]
			}
			end := " |"
			if i == len(code)-1 {
				end = " ;\n"
			}
			fmt.Fprintf(&b, " %-*s%s", widths[i], cell, end)
		}
	}
	cond := litmusResult.ReplaceAllStringFunc(s.cond, func(w string) string {
		p := litmusResult.FindStringSubmatch(w)
		thread, _ := strconv.Atoi(p[1])
		word, _ := strconv.ParseInt(p[2], 10, 64)
		n, ok := results[thread][word]
		if !ok {
			t.Fatalf("%s %s: the thread %d writes no result %d", arch, s.name, thread, word)
		}
		return p[1] + ":" + outs[thread][n]
	})
	fmt.Fprintf(&b, "exists (%s)\n", cond)
	return b.String()
}

// The litmus tests in tests/litmus are the code that the compiler emits for
// the atomics now. herd7 gave the results in tests/litmus/herd7.txt for
// exactly these files (scripts/litmus), and the results are those of the
// shapes above. Thus a change of the emitted code
// that is not in the files stops here, and herd7 is not necessary to see it.
func TestSelfHostLitmus(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := filepath.Join(repoRootFromTest(t), "tests", "litmus")
	src := filepath.Join(dir, "threads.fern")
	update := os.Getenv("FERN_UPDATE_LITMUS") != ""
	verdicts, err := os.ReadFile(filepath.Join(dir, "herd7.txt"))
	if err != nil && !update {
		t.Fatal(err)
	}
	var want []string
	for _, c := range []struct{ arch, target, ram string }{{"arm64", "arm64-kernel", kernelRAM}, {"x86-64", "x86-64-kernel", kernelX86RAM}} {
		out := filepath.Join(t.TempDir(), "threads.s")
		if msg, err := cli.compileCmd(c.target, out, src, "-ram", c.ram, "-emit", "asm").CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", c.target, err, msg)
		}
		text, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range litmusShapes {
			got := litmusText(t, string(text), c.arch, s)
			path := filepath.Join(dir, c.arch, s.name+".litmus")
			if update {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			old, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(old) {
				t.Errorf("%s %s: the emitted code is not the code that herd7 examined. Run scripts/litmus.\nnow:\n%s\nin the file:\n%s", c.arch, s.name, got, old)
			}
		}
		for _, s := range litmusShapes {
			reach := s.arm64
			if c.arch == "x86-64" {
				reach = s.x86
			}
			result := "forbidden"
			if reach {
				result = "reachable"
			}
			file, err := os.ReadFile(filepath.Join(dir, c.arch, s.name+".litmus"))
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(file)
			want = append(want, fmt.Sprintf("%s %s %s %x", c.arch, s.name, result, sum[:8]))
		}
	}
	if update {
		return
	}
	have := strings.Split(strings.TrimSpace(string(verdicts)), "\n")
	slices.Sort(have)
	slices.Sort(want)
	if !slices.Equal(have, want) {
		t.Errorf("the results of herd7 are not the memory-ordering contract. Run scripts/litmus.\nherd7:\n%s\ncontract:\n%s", strings.Join(have, "\n"), strings.Join(want, "\n"))
	}
}
