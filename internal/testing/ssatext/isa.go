package ssatext

import "fmt"

type operandKind uint8

const (
	noOperand operandKind = iota
	regOperand
	memOperand
	immOperand
	nameOperand
)

type operand struct {
	kind        operandKind
	reg         int8
	base, index int8 // -1 for none
	size        uint8
	disp        int64
	name        string
}

type opKind uint8

const (
	readOp    opKind = iota // reads from
	writeOp                 // writes a new result to `to`
	copyOp                  // moves from to `to`
	constOp                 // writes the constant n to `to`
	insertOp                // puts 16 bits of n in the constant in `to`, from bit `index`
	addressOp               // writes the address of from to `to`
	alignOp                 // rounds the stack pointer down
	swapOp                  // exchanges two registers
	branchOp                // can go to target
	jumpOp                  // goes to target
	tableOp                 // goes through a jump table
	callOp                  // calls target, or the address in from
	retOp
	stopOp // control does not continue
	exitOp // a system call with its number in from: control stops at an exit
	forgetOp
)

// op is one step of an instruction.
type op struct {
	kind     opKind
	from, to operand
	index    int8 // tells apart the results of one instruction
	partial  bool // a copy that changes the value: it is also a new result
	n        int64
	target   string
}

type inst struct{ ops []op }

// ISA is what the walk must know about one instruction set.
type ISA struct {
	name        string
	comment     string
	note        string // the start of a note line
	jump        string // the jump with no condition
	targetFirst bool   // a move names its target before its source
	regs        []string
	sp, fp      int8
	saved       uint64   // the registers that a call keeps
	results     []int8   // the registers that hold the results of a call
	returned    []int8   // the registers that can hold the first result
	exits       []int64  // the numbers of the system calls that do not return
	pushed      int64    // the size of the return address on the stack
	argSize     int64    // the size of an argument on the stack
	linkReg     int8     // the register that a call writes the return address to, or -1
	bases       uint64   // the registers that the emitter makes the address of a frame slot in
	restored    uint64   // the registers that hold at a return what they held at the entry
	probe       []string // the loop that touches each page of a frame, after its label LOOP
	probeReg    int8     // the size of the frame, for the loop
	place       func(string) (place, bool)
	decode      func(string) (*inst, error)
}

func (m *ISA) show(p place) string {
	if p.reg >= 0 {
		return m.regs[p.reg]
	}
	base := m.regs[m.fp]
	if p.entry {
		base = m.regs[m.sp] + " of the entry"
	}
	return fmt.Sprintf("%s%+d", base, p.disp)
}
