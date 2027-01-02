package tv

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// SSAProvedPasses are the passes of the machine SSA that change one instruction
// or one block. The prover validates each change that they make, with the
// exceptions of docs/TRANSLATION-VALIDATION.md.
var SSAProvedPasses = []string{
	"and-identities", "bit-fields", "bool-joins", "bool-selects", "conditional-operands",
	"constant-phis", "decided", "entry-homes", "extended-indices", "extended-reads",
	"f32-round-trips", "field-loads", "fold-constant-operations", "fold-extensions",
	"fold-identities", "fold-offsets", "forwarding-phis", "fuse-and-not", "fuse-carries",
	"fuse-low-bits", "fuse-rotates", "group-checks", "group-wraps", "hoist-constants",
	"hoist-invariants", "hoist-lengths", "joined-compares", "known-tests", "lane-identities",
	"lane-shuffles", "lane-wraps", "low-wraps", "mask-selects", "merge-dominated",
	"merge-duplicates", "product-operands", "prune-dead", "range-branches", "range-selects",
	"replaced-splats", "return-calls", "select-branches", "self-compare-identities",
	"self-compare-phis", "self-compares", "shape-loads", "shared-lengths", "shifted-operands",
	"shifted-products", "signed-conversions", "singles", "sink-loads", "sum-access",
	"sum-access-prune", "sum-offsets", "switch-chains", "thread-forwarding", "trivial-phis",
	"zero-splats",
}

// SSALimitMs is the most time that Z3 gets for one query of a change. The
// limit on its work usually comes first, and it does not depend on the machine.
const SSALimitMs = 20000

// SSACorpus has each change of the validated passes one time. The passes are
// those of the machine SSA and the semantic ones.
type SSACorpus struct {
	mu   sync.Mutex
	seen map[[sha256.Size]byte]SSAChange
}

func (c *SSACorpus) Add(changes []SSAChange) {
	for _, x := range changes {
		if !slices.Contains(SSAProvedPasses, x.Pass) && !slices.Contains(SemProvedPasses, x.Pass) {
			continue
		}
		key := sha256.Sum256(x.text())
		c.mu.Lock()
		if c.seen == nil {
			c.seen = map[[sha256.Size]byte]SSAChange{}
		}
		c.seen[key] = x
		c.mu.Unlock()
	}
}

// Changes gives the smallest changes first. The order does not depend on the
// order of the calls of Add.
func (c *SSACorpus) Changes() []SSAChange {
	keys := slices.SortedFunc(maps.Keys(c.seen), func(x, y [sha256.Size]byte) int {
		return cmp.Or(cmp.Compare(c.seen[x].Size(), c.seen[y].Size()), bytes.Compare(x[:], y[:]))
	})
	out := make([]SSAChange, len(keys))
	for i, k := range keys {
		out[i] = c.seen[k]
	}
	return out
}

// text has each part of the change.
func (c SSAChange) text() []byte {
	type change SSAChange
	return fmt.Appendf(nil, "%#v", change(c))
}

// Size is the count of instructions before the pass.
func (c SSAChange) Size() int {
	n := 0
	for _, b := range c.Before.Blocks {
		n += len(b.Insts)
	}
	return n
}

// ProveSSAAll gives the outcome of each change, with one Z3 for each processor.
func ProveSSAAll(z3 string, changes []SSAChange) ([]Outcome, error) {
	out := make([]Outcome, len(changes))
	errs := make([]error, runtime.NumCPU())
	work := make(chan int)
	var wg sync.WaitGroup
	for w := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			z, err := StartSolver(z3, SSALimitMs)
			for i := range work {
				if err == nil {
					out[i], err = ProveSSA(z, changes[i])
				}
			}
			if z != nil {
				z.Stop()
			}
			errs[w] = err
		}()
	}
	for i := range changes {
		work <- i
	}
	close(work)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// faults has the wrong operation that WithFault puts in place of each one.
var faults = map[string]string{
	"add": "sub", "sub": "add", "mul": "add", "and": "or", "or": "and", "xor": "or",
	"shl": "shr_u", "shr_u": "shl", "shr_s": "shl", "and_not": "and", "low_bits": "and",
	"eq": "ne", "ne": "eq", "lt_s": "le_s", "le_s": "lt_s", "gt_s": "ge_s", "ge_s": "gt_s",
	"fadd": "fsub", "fsub": "fadd", "fmul": "fadd", "fs_add": "fs_sub", "fs_sub": "fs_add", "fs_mul": "fs_add",
	"flt": "fle", "fle": "flt", "feq": "fne", "fne": "feq", "fs_lt": "fs_le", "fs_eq": "fs_ne", "fs_ne": "fs_eq",
	"vadd": "vsub", "vand": "vor", "vor": "vand", "vreplace": "vadd", "vishl": "vishru", "vishru": "vishl", "vpermute": "vadd",
	"lt_u": "le_u", "le_u": "lt_u", "gt_u": "ge_u", "ge_u": "gt_u",
}

// WithFault plants the fault `n` in the graph after the pass, in a value that
// an effect or a terminator reads. It is false when there are `n` faults or
// less. A fault can have no effect on what the function does.
func (c SSAChange) WithFault(n int) (SSAChange, string, bool) {
	c.After = c.After.clone()
	def := map[int]*SSAInst{}
	var read []int
	for bi := range c.After.Blocks {
		b := &c.After.Blocks[bi]
		read = append(read, b.Term.operand())
		for k := range b.Insts {
			d := &b.Insts[k]
			if d.Result >= 0 {
				def[d.Result] = d
			}
			if classOf(*d) == effect && d.Kind != "line" {
				read = append(read, d.Args...)
			}
		}
	}
	live := map[int]bool{}
	for k := 0; k < len(read); k++ {
		if d := def[read[k]]; d != nil && !live[read[k]] {
			live[read[k]] = true
			read = append(read, d.Args...)
		}
	}
	for bi := range c.After.Blocks {
		for k := range c.After.Blocks[bi].Insts {
			d := &c.After.Blocks[bi].Insts[k]
			if !live[d.Result] || !canFault(d) {
				continue
			}
			if n > 0 {
				n--
				continue
			}
			was := d.String()
			plant(d)
			return c, fmt.Sprintf("v%d: %s became %s", d.Result, was, d), true
		}
		b := &c.After.Blocks[bi]
		if b.Term.Kind != "brif" || b.Term.T == b.Term.F {
			continue
		}
		if n > 0 {
			n--
			continue
		}
		b.Term.T, b.Term.F = b.Term.F, b.Term.T
		return c, fmt.Sprintf("the branch of block %d goes the other way", b.ID), true
	}
	return c, "", false
}

func canFault(d *SSAInst) bool {
	switch d.Kind {
	case "const_int", "ld_at", "ld_sum":
		return true
	case "phi":
		return len(d.Args) == 2 && d.Args[0] != d.Args[1]
	case "binary":
		return faults[d.Op] != ""
	case "pure":
		op, _ := semanticFault(d.Op)
		return op != ""
	}
	return false
}

// semanticFaults has the wrong operation in place of each one on strings and
// booleans. An operation on numbers is one of the machine SSA.
var semanticFaults = map[string]string{
	"+":  "-",
	"==": "!=", "!=": "==", "<": "<=", "<=": "<", ">": ">=", ">=": ">",
}

// semanticFault gives the operation with a wrong operator, or the same read of
// a field with the offset to the wrong field.
func semanticFault(op string) (string, int64) {
	words := strings.Split(op, " ")
	switch words[0] {
	case "binary":
		if wrong := semanticFaults[words[1]]; wrong != "" {
			words[1] = wrong
			return strings.Join(words, " "), 0
		}
	case "record_get", "tuple_get", "variant_get":
		return op, 1
	}
	return "", 0
}

func plant(d *SSAInst) {
	switch d.Kind {
	case "phi":
		d.Args[0], d.Args[1] = d.Args[1], d.Args[0]
	case "binary":
		d.Op = faults[d.Op]
	case "pure":
		op, field := semanticFault(d.Op)
		d.Op = op
		d.Imm += field
	default:
		d.Imm++
	}
}
