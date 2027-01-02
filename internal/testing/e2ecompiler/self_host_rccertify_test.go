package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rccertifyCasesSource() string {
	return `import "./passing"; import "./rccertify"; import "./rcsigs"; import "./ast";
import "./ssa"; import "./ir"; import "./util";
import "std/process";

function inst(kind: ssa.InstKind, result: i32, args: i32[], imm: i32, str: string): ssa.SInst {
    return ssa.SInst { op: ast.NoOp, ir_kind: binary_kind(kind, str), kind_tag: kind, result: result, args: args, imm: imm, str: str, counted: false };
}
function binary_kind(kind: ssa.InstKind, str: string): ir.OpKind {
    if (kind != ssa.BinaryIns) { return ir.NoKind; }
    if (str == "eq") { return ir.EqKind; }
    if (str == "ne") { return ir.NeKind; }
    if (str == "add") { return ir.AddKind; }
    return ir.NoKind;
}
function call(result: i32, name: string, args: i32[]): ssa.SInst { return inst(ssa.CallIns, result, args, 0, name); }
function param(i: i32): ssa.SInst { return inst(ssa.ParamIns, i, [], i, ""); }
function const_int(result: i32, v: i32): ssa.SInst { return inst(ssa.ConstIntIns, result, [], v, ""); }
function fresh_box(result: i32): ssa.SInst { return inst(ssa.ArrBoxIns, result, [], 48, ""); }
function counted_load(result: i32, base: i32, off: i32): ssa.SInst { return ssa.SInst { ...inst(ssa.LdAtIns, result, [base], off, ""), counted: true }; }
function store(base: i32, off: i32, value: i32): ssa.SInst { return inst(ssa.StAtIns, 0 - 1, [base, value], off, ""); }
function ret(v: i32): ssa.STerm { return ssa.STerm { kind_tag: ssa.RetTerm, cond: 0, target: 0, t: 0, f: 0, value: v, targets: [] }; }
function br(target: i32): ssa.STerm { return ssa.STerm { kind_tag: ssa.BrTerm, cond: 0, target: target, t: 0, f: 0, value: 0 - 1, targets: [] }; }
function brif(cond: i32, t: i32, f: i32): ssa.STerm { return ssa.STerm { kind_tag: ssa.BrIfTerm, cond: cond, target: 0, t: t, f: f, value: 0 - 1, targets: [] }; }
function block(id: i32, preds: i32[], insts: ssa.SInst[], term: ssa.STerm): ssa.SBlock {
    return ssa.SBlock { id: id, insts: insts, term: term, preds: preds };
}
function func(nparams: i32, nvals: i32, blocks: ssa.SBlock[]): ssa.SFunc {
    return ssa.SFunc { name: "case", nparams: nparams, nvals: nvals, blocks: blocks, entry: 0, takes_env: false };
}

struct Case { f: ssa.SFunc, modes: passing.Mode[], returns_unit: bool }

function sparse_value(v: i32, nparams: i32): i32 {
    if (v < nparams) { return v; }
    return 256 + v * 3;
}

function sparse(c: Case): Case {
    let blocks: ssa.SBlock[] = [];
    for b in c.f.blocks {
        let insts: ssa.SInst[] = [];
        for x in b.insts {
            let args: i32[] = [];
            for arg in x.args { args = args.append(sparse_value(arg, c.f.nparams)); }
            insts = insts.append(ssa.SInst { ...x, result: sparse_value(x.result, c.f.nparams), args: args });
        }
        let term = b.term;
        if (term.kind_tag == ssa.RetTerm) { term = ret(sparse_value(term.value, c.f.nparams)); }
        if (term.kind_tag == ssa.BrIfTerm) { term = brif(sparse_value(term.cond, c.f.nparams), term.t, term.f); }
        blocks = blocks.append(block(b.id, b.preds, insts, term));
    }
    return Case { f: func(c.f.nparams, 256 + c.f.nvals * 3, blocks), modes: c.modes, returns_unit: c.returns_unit };
}

function pair_word_case(callee: string): ssa.SFunc {
    let b0: ssa.SBlock = block(0, [], [call(0, callee, []), inst(ssa.FlatOpIns, 1, [], 0, "call_word"), const_int(2, 0), inst(ssa.BinaryIns, 3, [0, 2], 0, "eq")], brif(3, 1, 2));
    let b1: ssa.SBlock = block(1, [0], [call(4, "__fern_rc_dec", [1])], br(4));
    let b2: ssa.SBlock = block(2, [0], [const_int(5, 1), inst(ssa.BinaryIns, 6, [0, 5], 0, "eq")], brif(6, 3, 4));
    let b3: ssa.SBlock = block(3, [2], [call(7, "__fern_rc_dec", [1])], br(4));
    let b4: ssa.SBlock = block(4, [1, 2, 3], [const_int(8, 0)], ret(8));
    return func(0, 9, [b0, b1, b2, b3, b4]);
}

function one_block(nparams: i32, nvals: i32, insts: ssa.SInst[], term: ssa.STerm): ssa.SFunc {
    return func(nparams, nvals, [block(0, [], insts, term)]);
}

function pick(name: string): Case {
    if (name == "reused-parent-phi-keeps-its-payload") {
        let c = pick("shell-slot-read-through-a-reused-parent-phi");
        let blocks: ssa.SBlock[] = [];
        for b in c.f.blocks {
            let insts: ssa.SInst[] = [];
            for x in b.insts {
                if (x.result != 14) { insts = insts.append(x); }
            }
            blocks = blocks.append(ssa.SBlock { ...b, insts: insts });
        }
        return Case { ...c, f: ssa.SFunc { ...c.f, blocks: blocks } };
    }
    if (name == "sparse-unused-terminator-field") {
        // A branch's inactive value field must not turn the unused retain
        // result into a use when the first defined ID is compacted to zero.
        let end = ssa.STerm { kind_tag: ssa.BrTerm, cond: 0, target: 1, t: 0, f: 0, value: 0, targets: [] };
        let b0 = block(0, [], [fresh_box(400), fresh_box(450), store(400, 8, 450), counted_load(300, 400, 8), call(200, "__fern_rc_inc", [300]), call(410, "__fern_rc_dec", [400])], end);
        let b1 = block(1, [0], [const_int(500, 0)], ret(500));
        return Case { f: func(0, 600, [b0, b1]), modes: [], returns_unit: false };
    }
    if (name == "sparse-leak") { return sparse(pick("leak")); }
    if (name == "sparse-counted-param") { return sparse(pick("counted-param-kept")); }
    if (name == "sparse-token") { return sparse(pick("token-retain-under-test-consumed-after-join")); }
    if (name == "sparse-null-phi") { return sparse(pick("null-tested-against-an-outside-null")); }
    if (name == "sparse-loop-leak") { return sparse(pick("leak-in-a-loop-body")); }
    let value: passing.Mode = passing.Value;
    let borrow: passing.Mode = passing.Borrow;
    let counted: passing.Mode = passing.Counted;
    if (name == "children-slot-read-twice-released-once" || name == "children-slot-released-twice" || name == "children-slot-read-again-after-a-store") {
        // #17136: an inlined finalizer reads a field of a children-only
        // drop's box, and the drop reads the field again to release it.
        let insts: ssa.SInst[] = [param(0), counted_load(1, 0, 8)];
        if (name == "children-slot-released-twice") {
            insts = insts.append(call(4, "__fern_rc_dec", [1]));
        }
        if (name == "children-slot-read-again-after-a-store") {
            insts = insts.append(call(4, "__fern_rc_dec", [1])).append(fresh_box(5)).append(store(0, 8, 5));
        }
        insts = insts.append(counted_load(2, 0, 8)).append(call(3, "__fern_rc_dec", [2])).append(const_int(6, 0));
        return Case { f: one_block(1, 7, insts, ret(6)), modes: [], returns_unit: false };
    }
    if (name == "balanced") {
        return Case { f: one_block(0, 3, [fresh_box(0), call(1, "__fern_rc_dec", [0]), const_int(2, 0)], ret(2)), modes: [], returns_unit: false };
    }
    if (name == "leak") {
        return Case { f: one_block(0, 2, [fresh_box(0), const_int(1, 0)], ret(1)), modes: [], returns_unit: false };
    }
    if (name == "double-release") {
        return Case { f: one_block(0, 4, [fresh_box(0), call(1, "__fern_rc_dec", [0]), call(2, "__fern_rc_dec", [0]), const_int(3, 0)], ret(3)), modes: [], returns_unit: false };
    }
    if (name == "fresh-returned") {
        return Case { f: one_block(0, 1, [fresh_box(0)], ret(0)), modes: [], returns_unit: true };
    }
    if (name == "borrowed-param-released") {
        return Case { f: one_block(1, 3, [param(0), call(1, "__fern_rc_dec", [0]), const_int(2, 0)], ret(2)), modes: [borrow], returns_unit: false };
    }
    if (name == "counted-param-returned") {
        return Case { f: one_block(1, 1, [param(0)], ret(0)), modes: [counted], returns_unit: true };
    }
    if (name == "counted-param-kept") {
        return Case { f: one_block(1, 2, [param(0), const_int(1, 0)], ret(1)), modes: [counted], returns_unit: false };
    }
    if (name == "read-after-release" || name == "read-before-release") {
        // A plain load has no count of its own, but it reads the box.
        let read = inst(ssa.LdAtIns, 1, [0], 8, "");
        let release = call(2, "__fern_rc_dec", [0]);
        let insts: ssa.SInst[] = if (name == "read-after-release") { [param(0), release, read] } else { [param(0), read, release] };
        return Case { f: one_block(1, 3, insts, ret(1)), modes: [counted], returns_unit: false };
    }
    if (name == "read-at-a-distance-after-release" || name == "read-at-a-distance-before-release" || name == "copy-at-a-distance-after-release") {
        // The program adds a number that it computes to the address of the box.
        let release = call(3, "__fern_rc_dec", [1]);
        let address = inst(ssa.BinaryIns, 2, [1, 0], 0, "add");
        let read = if (name == "copy-at-a-distance-after-release") { inst(ssa.FlatOpIns, 4, [0, 2, 0], 0, "memcpy") } else { inst(ssa.LdAtIns, 4, [2], 8, "") };
        let insts: ssa.SInst[] = if (name == "read-at-a-distance-before-release") { [param(0), fresh_box(1), address, read, release] } else { [param(0), fresh_box(1), address, release, read] };
        return Case { f: one_block(1, 5, insts, ret(0)), modes: [value], returns_unit: false };
    }
    if (name == "lent-after-release") {
        return Case { f: one_block(0, 4, [fresh_box(0), call(1, "__fern_rc_dec", [0]), call(2, "look", [0]), const_int(3, 0)], ret(3)), modes: [], returns_unit: false };
    }
    if (name == "read-after-release-of-a-shared-box") {
        // The box that holds the second unit keeps the read box alive.
        let insts: ssa.SInst[] = [param(0), fresh_box(1), call(2, "__fern_rc_inc", [1]), store(0, 8, 2), call(3, "__fern_rc_dec", [1]), inst(ssa.LdAtIns, 4, [1], 8, "")];
        return Case { f: one_block(1, 5, insts, ret(4)), modes: [borrow], returns_unit: false };
    }
    if (name == "read-through-a-phi-after-release" || name == "read-through-a-phi-before-release") {
        // Each arm makes an array, and the phi that joins them holds no unit.
        let early = name == "read-through-a-phi-after-release";
        let b0: ssa.SBlock = block(0, [], [param(0), fresh_box(1)], brif(0, 1, 2));
        let b1: ssa.SBlock = block(1, [0], if (early) { [call(2, "__fern_rc_dec", [1])] } else { [] }, br(3));
        let b2: ssa.SBlock = block(2, [0], if (early) { [call(3, "__fern_rc_dec", [1])] } else { [] }, br(3));
        let read: ssa.SInst[] = [inst(ssa.PhiIns, 4, [1, 7], 0, ""), const_int(5, 0), inst(ssa.ArrAtIns, 6, [4, 5], 2, "")];
        let b3: ssa.SBlock = block(3, [1, 2], if (early) { read } else { read.append(call(8, "__fern_rc_dec", [1])) }, ret(6));
        return Case { f: func(1, 9, [ssa.SBlock { ...b0, insts: b0.insts.append(inst(ssa.StrLitIns, 7, [], 0, "text")) }, b1, b2, b3]), modes: [value], returns_unit: false };
    }
    if (name == "release-before-a-read-through-a-phi") {
        let b0: ssa.SBlock = block(0, [], [param(0), fresh_box(1), inst(ssa.StrLitIns, 2, [], 0, "text")], brif(0, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [], br(3));
        let b2: ssa.SBlock = block(2, [0], [], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 3, [1, 2], 0, ""), call(4, "__fern_rc_dec", [1]), inst(ssa.LdAtIns, 5, [3], 8, "")], ret(5));
        return Case { f: func(1, 6, [b0, b1, b2, b3]), modes: [value], returns_unit: false };
    }
    if (name == "taken-part-read-after-release" || name == "taken-part-read-before-release") {
        // The token v3 decides whether the part v4 comes with its unit or the
        // frame retains it. The release of v4 ends its unit in both cases.
        let b0: ssa.SBlock = block(0, [], [fresh_box(0), call(1, "__fern_rc_is_unique", [0])], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [], br(3));
        let b2: ssa.SBlock = block(2, [0], [const_int(2, 0)], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 3, [0, 2], 0, ""), counted_load(4, 0, 8), const_int(5, 0), inst(ssa.BinaryIns, 6, [3, 5], 0, "eq")], brif(6, 4, 5));
        let b4: ssa.SBlock = block(4, [3], [call(7, "__fern_rc_inc", [4]), call(8, "__sem_release_Ip", [0])], br(6));
        let b5: ssa.SBlock = block(5, [3], [call(9, "__fern_rc_dec", [0])], br(6));
        let release = call(10, "__fern_rc_dec", [4]);
        let read = inst(ssa.LdAtIns, 11, [4], 8, "");
        let b6: ssa.SBlock = block(6, [4, 5], if (name == "taken-part-read-after-release") { [release, read] } else { [read, release] }, ret(11));
        return Case { f: func(0, 12, [b0, b1, b2, b3, b4, b5, b6]), modes: [], returns_unit: false };
    }
    if (name == "retained-into-box") {
        // A borrowed parameter retained once and stored into a fresh box the
        // frame then releases: the retain pays for the store.
        let insts: ssa.SInst[] = [param(0), fresh_box(1), call(2, "__fern_rc_inc", [0]), store(1, 8, 2), call(3, "__fern_rc_dec", [1]), const_int(4, 0)];
        return Case { f: one_block(1, 5, insts, ret(4)), modes: [borrow], returns_unit: false };
    }
    if (name == "stored-without-retain") {
        let insts: ssa.SInst[] = [param(0), fresh_box(1), store(1, 8, 0), call(2, "__fern_rc_dec", [1]), const_int(3, 0)];
        return Case { f: one_block(1, 4, insts, ret(3)), modes: [borrow], returns_unit: false };
    }
    if (name == "address-into-a-borrow-stored") {
        let insts: ssa.SInst[] = [param(0), const_int(1, 8), inst(ssa.BinaryIns, 2, [0, 1], 0, "add"), fresh_box(3), store(3, 8, 2), call(4, "__fern_rc_dec", [3]), const_int(5, 0)];
        return Case { f: one_block(1, 6, insts, ret(5)), modes: [borrow], returns_unit: false };
    }
    if (name == "address-into-a-released-box-stored") {
        // The address outlives its box; the box's unit is still released once.
        let insts: ssa.SInst[] = [fresh_box(0), const_int(1, 8), inst(ssa.BinaryIns, 2, [0, 1], 0, "add"), call(3, "__fern_rc_dec", [0]), fresh_box(4), store(4, 8, 2), call(5, "__fern_rc_dec", [4]), const_int(6, 0)];
        return Case { f: one_block(0, 7, insts, ret(6)), modes: [], returns_unit: false };
    }
    if (name == "unique-child-released") {
        // The child read off a box its frame proved unique is the frame's to
        // release; the same read without the proof is a borrow.
        let b0: ssa.SBlock = block(0, [], [param(0), call(1, "__fern_rc_is_unique", [0])], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [counted_load(2, 0, 8), call(3, "__fern_rc_dec", [2])], br(2));
        let b2: ssa.SBlock = block(2, [0, 1], [call(4, "__fern_rc_dec", [0]), const_int(5, 0)], ret(5));
        return Case { f: func(1, 6, [b0, b1, b2]), modes: [counted], returns_unit: false };
    }
    if (name == "unique-child-two-tested-edges") {
        // Both edges into b2 leave a branch that tested v0 unique, so b2 owns
        // the child of v0 as a block with one tested edge does.
        let b0: ssa.SBlock = block(0, [], [param(0), call(1, "__fern_rc_is_unique", [0])], brif(1, 2, 1));
        let b1: ssa.SBlock = block(1, [0], [call(6, "__fern_rc_is_unique", [0])], brif(6, 2, 3));
        let b2: ssa.SBlock = block(2, [0, 1], [counted_load(2, 0, 8), call(3, "__fern_rc_dec", [2])], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [call(4, "__fern_rc_dec", [0]), const_int(5, 0)], ret(5));
        return Case { f: func(1, 7, [b0, b1, b2, b3]), modes: [counted], returns_unit: false };
    }
    if (name == "unique-child-one-untested-edge") {
        // The edge from b1 branches on a word that tests nothing, so b2 does
        // not own the child.
        let b0: ssa.SBlock = block(0, [], [param(0), call(1, "__fern_rc_is_unique", [0])], brif(1, 2, 1));
        let b1: ssa.SBlock = block(1, [0], [const_int(6, 1)], brif(6, 2, 3));
        let b2: ssa.SBlock = block(2, [0, 1], [counted_load(2, 0, 8), call(3, "__fern_rc_dec", [2])], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [call(4, "__fern_rc_dec", [0]), const_int(5, 0)], ret(5));
        return Case { f: func(1, 7, [b0, b1, b2, b3]), modes: [counted], returns_unit: false };
    }
    if (name == "shared-child-released") {
        let insts: ssa.SInst[] = [param(0), counted_load(1, 0, 8), call(2, "__fern_rc_dec", [1]), call(3, "__fern_rc_dec", [0]), const_int(4, 0)];
        return Case { f: one_block(1, 5, insts, ret(4)), modes: [counted], returns_unit: false };
    }
    if (name == "shell-slot-read-twice") {
        // A box released as a shell (a call with imm 2) after two reads of
        // one slot: the release follows the second read, which takes the
        // payload; the first only borrowed it (#12189).
        let insts: ssa.SInst[] = [param(0), counted_load(1, 0, 8), inst(ssa.LdAtIns, 2, [1], 8, ""), counted_load(3, 0, 8),
            inst(ssa.CallIns, 4, [0], 2, "__fern_rc_dec"), call(5, "__fern_rc_dec", [3]), const_int(6, 0)];
        return Case { f: one_block(1, 7, insts, ret(6)), modes: [counted], returns_unit: false };
    }
    if (name == "shell-payload-kept") {
        let insts: ssa.SInst[] = [param(0), counted_load(1, 0, 8), inst(ssa.LdAtIns, 2, [1], 8, ""), inst(ssa.CallIns, 3, [0], 2, "__fern_rc_dec"), const_int(4, 0)];
        return Case { f: one_block(1, 5, insts, ret(4)), modes: [counted], returns_unit: false };
    }
    if (name == "shell-slot-read-through-a-reused-parent-phi") {
        let b0 = block(0, [], [param(0), param(1), counted_load(2, 0, 8), call(3, "__fern_rc_inc", [2])], brif(1, 1, 2));
        let b1 = block(1, [0], [call(4, "__fern_rc_is_unique", [0]), const_int(5, 0)], brif(4, 3, 4));
        let b2 = block(2, [0], [call(6, "__fern_rc_dec", [2])], br(6));
        let b3 = block(3, [1], [], br(5));
        let b4 = block(4, [1], [call(7, "__sem_release_T", [0])], br(5));
        let b5 = block(5, [3, 4], [inst(ssa.PhiIns, 8, [0, 5], 0, ""), inst(ssa.BinaryIns, 16, [8, 5], 0, "eq")], brif(16, 7, 8));
        let b7 = block(7, [5], [], br(9));
        let b8 = block(8, [5], [], br(9));
        let b9 = block(9, [7, 8], [const_int(9, 2), call(10, "__fern_alloc_reuse", [8, 9]), store(10, 8, 2)], br(6));
        let b6 = block(6, [2, 9], [inst(ssa.PhiIns, 11, [0, 10], 0, ""), counted_load(12, 11, 8), inst(ssa.CallIns, 13, [11], 2, "__fern_rc_dec"), call(14, "__fern_rc_dec", [12]), const_int(15, 0)], ret(15));
        return Case { f: func(2, 17, [b0, b1, b2, b3, b4, b5, b7, b8, b9, b6]), modes: [counted, value], returns_unit: false };
    }
    if (name == "shell-slot-read-again-through-a-carrying-phi") {
        // A loop reads a slot off its box, then reads it again on each arm: on
        // one off the box under its token before the reuse, on the other off
        // the phi that joins the reused box with the box itself, where a null
        // store takes it before that box is reused in turn. The take follows
        // the later read, whichever name the box has there; the first read
        // only borrowed (#13989).
        let b0: ssa.SBlock = block(0, [], [param(0), const_int(3, 1)], br(1));
        let b1: ssa.SBlock = block(1, [0, 8], [inst(ssa.PhiIns, 20, [0, 17], 0, ""), counted_load(1, 20, 8), inst(ssa.LdAtIns, 2, [1], 8, "")], brif(3, 2, 7));
        let b2: ssa.SBlock = block(2, [1], [call(4, "__fern_rc_is_unique", [20]), const_int(5, 0)], brif(4, 3, 4));
        let b3: ssa.SBlock = block(3, [2], [], br(5));
        let b4: ssa.SBlock = block(4, [2], [], br(5));
        let b5: ssa.SBlock = block(5, [3, 4], [inst(ssa.PhiIns, 6, [20, 5], 0, ""), counted_load(7, 20, 8), inst(ssa.BinaryIns, 8, [6, 5], 0, "eq")], brif(8, 6, 9));
        let b6: ssa.SBlock = block(6, [5], [call(9, "__fern_rc_inc", [7]), call(10, "__fern_rc_dec", [20])], br(9));
        let b7: ssa.SBlock = block(7, [1], [], br(8));
        let b8: ssa.SBlock = block(8, [9, 7], [inst(ssa.PhiIns, 13, [12, 20], 0, ""), counted_load(14, 13, 8), const_int(15, 0), store(13, 8, 15), const_int(16, 2), call(17, "__fern_alloc_reuse", [13, 16]), store(17, 8, 14)], brif(3, 1, 10));
        let b9: ssa.SBlock = block(9, [5, 6], [const_int(11, 2), call(12, "__fern_alloc_reuse", [6, 11]), store(12, 8, 7)], br(8));
        let b10: ssa.SBlock = block(10, [8], [], ret(17));
        return Case { f: func(1, 21, [b0, b1, b2, b3, b4, b5, b6, b7, b8, b9, b10]), modes: [counted], returns_unit: true };
    }
    if (name == "null-guarded-release") {
        // A counted parameter that may be null is released only where it is
        // not, and the null arm owes nothing.
        let b0: ssa.SBlock = block(0, [], [param(0), const_int(1, 0), inst(ssa.BinaryIns, 2, [0, 1], 0, "eq")], brif(2, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [const_int(3, 0)], ret(3));
        let b2: ssa.SBlock = block(2, [0], [call(4, "__fern_rc_dec", [0]), const_int(5, 0)], ret(5));
        return Case { f: func(1, 6, [b0, b1, b2]), modes: [counted], returns_unit: false };
    }
    if (name == "take-from-a-dominating-load") {
        // A null store into the slot a load in a dominating block read takes
        // the slot's unit for that load, which the frame then releases.
        let b0: ssa.SBlock = block(0, [], [param(0), counted_load(1, 0, 8), const_int(2, 0)], br(1));
        let b1: ssa.SBlock = block(1, [0], [store(0, 8, 2), call(3, "__fern_rc_dec", [1]), call(4, "__fern_rc_dec", [0]), const_int(5, 0)], ret(5));
        return Case { f: func(1, 6, [b0, b1]), modes: [counted], returns_unit: false };
    }
    if (name == "take-for-the-load-read-after") {
        // Two loads of the slot before its null store: the unit goes to the
        // older, which a later block reads, not to the nearer, read nowhere.
        let b0: ssa.SBlock = block(0, [], [param(0), counted_load(1, 0, 8), counted_load(2, 0, 8), const_int(3, 0), store(0, 8, 3)], br(1));
        let b1: ssa.SBlock = block(1, [0], [call(4, "__fern_rc_dec", [1]), call(5, "__fern_rc_dec", [0]), const_int(6, 0)], ret(6));
        return Case { f: func(1, 7, [b0, b1]), modes: [counted], returns_unit: false };
    }
    if (name == "take-after-a-retained-spend") {
        // The first load is retained into a new box. The second is retained
        // for a call that spends the retained unit, and then taken where the
        // parent is unique. Each load keeps its own unit, so the null store
        // is a take for the second load.
        let b0: ssa.SBlock = block(0, [], [param(0), counted_load(1, 0, 8), call(2, "__fern_rc_inc", [1]), fresh_box(3), store(3, 8, 1)], br(1));
        let b1: ssa.SBlock = block(1, [0], [counted_load(4, 0, 8), call(5, "__fern_rc_inc", [4]), call(6, "__fern_rc_dec", [4]), call(7, "__fern_rc_is_unique", [0])], brif(7, 2, 3));
        let b2: ssa.SBlock = block(2, [1], [const_int(8, 0), store(0, 8, 8)], br(4));
        let b3: ssa.SBlock = block(3, [1], [call(9, "__fern_rc_inc", [4])], br(4));
        let b4: ssa.SBlock = block(4, [2, 3], [call(10, "__fern_rc_dec", [4]), call(11, "__fern_rc_dec", [0])], ret(3));
        return Case { f: func(1, 12, [b0, b1, b2, b3, b4]), modes: [counted], returns_unit: true };
    }
    if (name == "null-overwrites-a-released-slot") {
        // The load is released before the null store, so the null is a None
        // that overwrites the slot and not a take.
        let b0: ssa.SBlock = block(0, [], [param(0), counted_load(1, 0, 8), call(2, "__fern_rc_dec", [1]), const_int(3, 0), store(0, 8, 3)], br(1));
        let b1: ssa.SBlock = block(1, [0], [call(4, "__fern_rc_dec", [0]), const_int(5, 0)], ret(5));
        return Case { f: func(1, 6, [b0, b1]), modes: [counted], returns_unit: false };
    }
    if (name == "resumed-frame-refused") {
        // A body that re-enters through the task stack is left alone, leak
        // and all: its tokens come back as popped words.
        let insts: ssa.SInst[] = [call(0, "__fern_task_mode", []), fresh_box(1), const_int(2, 0)];
        return Case { f: one_block(0, 3, insts, ret(2)), modes: [], returns_unit: false };
    }
    if (name == "released-on-one-arm") {
        let b0: ssa.SBlock = block(0, [], [param(0), fresh_box(1), const_int(2, 1)], brif(2, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [call(3, "__fern_rc_dec", [1])], br(2));
        let b2: ssa.SBlock = block(2, [0, 1], [const_int(4, 0)], ret(4));
        return Case { f: func(1, 5, [b0, b1, b2]), modes: [borrow], returns_unit: false };
    }
    if (name == "retained-on-one-arm-released-on-another" || name == "retained-on-one-arm-released-on-the-other-side") {
        // The second test of v1 decides the side of the twin that the join
        // of the first test gave v0.
        let second: ssa.STerm = brif(1, 3, 4);
        if (name == "retained-on-one-arm-released-on-the-other-side") { second = brif(1, 4, 3); }
        let b0: ssa.SBlock = block(0, [], [param(0), const_int(1, 1)], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [call(2, "__fern_rc_inc", [0])], br(2));
        let b2: ssa.SBlock = block(2, [0, 1], [], second);
        let b3: ssa.SBlock = block(3, [2], [call(3, "__fern_rc_dec", [0])], br(4));
        let b4: ssa.SBlock = block(4, [2, 3], [const_int(4, 0)], ret(4));
        return Case { f: func(1, 5, [b0, b1, b2, b3, b4]), modes: [borrow], returns_unit: false };
    }
    if (name == "literal-phi-released" || name == "literal-phi-returned" || name == "literal-phi-leaked" || name == "literal-phi-released-twice" || name == "borrow-phi-released") {
        // v4 is a literal on one path and a fresh box on the other.
        let lit: ssa.SInst = inst(ssa.StrLitIns, 3, [], 0, "x");
        if (name == "literal-phi-returned") { lit = inst(ssa.AggLitIns, 3, [], 0, "&arr|"); }
        let phi_args: i32[] = [2, 3];
        if (name == "borrow-phi-released") { phi_args = [2, 0]; }
        let b0: ssa.SBlock = block(0, [], [param(0), param(1)], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [fresh_box(2)], br(3));
        let b2: ssa.SBlock = block(2, [0], [lit], br(3));
        let tail: ssa.SInst[] = [inst(ssa.PhiIns, 4, phi_args, 0, "")];
        if (name == "literal-phi-released" || name == "borrow-phi-released") { tail = tail.append(call(5, "__fern_str_free", [4])); }
        if (name == "literal-phi-released-twice") { tail = tail.append(call(5, "__fern_str_free", [4])).append(call(6, "__fern_str_free", [4])); }
        tail = tail.append(const_int(7, 0));
        let r: i32 = 7;
        if (name == "literal-phi-returned") { r = 4; }
        let b3: ssa.SBlock = block(3, [1, 2], tail, ret(r));
        return Case { f: func(2, 8, [b0, b1, b2, b3]), modes: [borrow, passing.Value], returns_unit: name == "literal-phi-returned" };
    }
    if (name == "literal-phi-of-literals-returned" || name == "literal-phi-of-literals-leaked") {
        // v4 is a fresh box on one path, and on the other the phi v6 of two
        // literals, which is a literal too.
        let b0: ssa.SBlock = block(0, [], [param(0), param(1)], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [fresh_box(2)], br(5));
        let b2: ssa.SBlock = block(2, [0], [], brif(1, 3, 4));
        let b3: ssa.SBlock = block(3, [2], [inst(ssa.AggLitIns, 3, [], 0, "&arr|")], br(6));
        let b4: ssa.SBlock = block(4, [2], [inst(ssa.AggLitIns, 5, [], 0, "&arr|")], br(6));
        let b6: ssa.SBlock = block(6, [3, 4], [inst(ssa.PhiIns, 6, [3, 5], 0, "")], br(5));
        let r: i32 = 4;
        let tail: ssa.SInst[] = [inst(ssa.PhiIns, 4, [2, 6], 0, "")];
        if (name == "literal-phi-of-literals-leaked") {
            tail = tail.append(const_int(7, 0));
            r = 7;
        }
        let b5: ssa.SBlock = block(5, [1, 6], tail, ret(r));
        return Case { f: func(2, 8, [b0, b1, b2, b3, b4, b6, b5]), modes: [borrow, passing.Value], returns_unit: name == "literal-phi-of-literals-returned" };
    }
    if (name == "literal-zero-and-box-phi-released" || name == "literal-zero-and-box-phi-leaked") {
        // v6 is a literal, null or a fresh box, in that input order.
        let b0: ssa.SBlock = block(0, [], [param(0), param(1)], brif(1, 1, 5));
        let b5: ssa.SBlock = block(5, [0], [], brif(1, 2, 3));
        let b1: ssa.SBlock = block(1, [0], [fresh_box(2)], br(4));
        let b2: ssa.SBlock = block(2, [5], [inst(ssa.StrLitIns, 3, [], 0, "x")], br(4));
        let b3: ssa.SBlock = block(3, [5], [const_int(5, 0)], br(4));
        let tail: ssa.SInst[] = [inst(ssa.PhiIns, 6, [3, 5, 2], 0, "")];
        if (name == "literal-zero-and-box-phi-released") { tail = tail.append(call(7, "__fern_str_free", [6])); }
        tail = tail.append(const_int(8, 0));
        let b4: ssa.SBlock = block(4, [2, 3, 1], tail, ret(8));
        return Case { f: func(2, 9, [b0, b5, b1, b2, b3, b4]), modes: [borrow, passing.Value], returns_unit: false };
    }
    if (name == "token-of-a-literal-or-fresh-box-released" || name == "token-of-a-literal-or-fresh-box-leaked") {
        // v4 is a literal or a fresh box. v6 is a token of v4: null on the
        // path where v4 is not defined.
        let b0: ssa.SBlock = block(0, [], [param(0), param(1)], brif(1, 1, 7));
        let b7: ssa.SBlock = block(7, [0], [const_int(5, 0)], br(6));
        let b1: ssa.SBlock = block(1, [0], [], brif(1, 2, 8));
        let b2: ssa.SBlock = block(2, [1], [fresh_box(2)], br(3));
        let b8: ssa.SBlock = block(8, [1], [inst(ssa.StrLitIns, 3, [], 0, "x")], br(3));
        let b3: ssa.SBlock = block(3, [2, 8], [inst(ssa.PhiIns, 4, [2, 3], 0, "")], br(6));
        let tail: ssa.SInst[] = [inst(ssa.PhiIns, 6, [5, 4], 0, "")];
        if (name == "token-of-a-literal-or-fresh-box-released") { tail = tail.append(call(7, "__fern_str_free", [6])); }
        tail = tail.append(const_int(8, 0));
        let b6: ssa.SBlock = block(6, [7, 3], tail, ret(8));
        return Case { f: func(2, 9, [b0, b7, b1, b2, b8, b3, b6]), modes: [borrow, passing.Value], returns_unit: false };
    }
    if (name == "pair-word-released-on-each-payload-tag") {
        // A paired callee whose payload is a reference under tags 0 and 1:
        // the word is released on each, and the arm the two compares leave
        // (tag 2) owes nothing.
        return Case { f: pair_word_case("pair3"), modes: [], returns_unit: false };
    }
    if (name == "pair-word-unreleased-on-a-payload-tag") {
        return Case { f: pair_word_case("pair7"), modes: [], returns_unit: false };
    }
    if (name == "pair-lane-holds-no-unit") {
        // A paired call's 64-bit lane (op 1) holds an integer, not a
        // reference, so the frame owes nothing for it under any tag.
        let b0: ssa.SBlock = block(0, [], [call(0, "pair3", []), inst(ssa.FlatOpIns, 1, [], 1, "call_word"), const_int(2, 0)], ret(2));
        return Case { f: func(0, 3, [b0]), modes: [], returns_unit: false };
    }
    if (name == "token-retain-under-test-consumed-after-join") {
        // #12181: a field read off the token's box before any test of the
        // token, retained where the token is null (where the box is released
        // too), consumed after the join, and kept in place by the
        // construction the box is reused for. Where the token holds, the
        // frame holds no unit of it.
        let b0: ssa.SBlock = block(0, [], [param(0), call(1, "__fern_rc_is_unique", [0]), const_int(3, 0)], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [], br(3));
        let b2: ssa.SBlock = block(2, [0], [], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 2, [0, 3], 0, ""), counted_load(4, 0, 8), inst(ssa.BinaryIns, 5, [2, 3], 0, "eq")], brif(5, 4, 5));
        let b4: ssa.SBlock = block(4, [3], [call(6, "__fern_rc_inc", [4]), call(10, "__fern_rc_dec", [0])], br(5));
        let b5: ssa.SBlock = block(5, [3, 4], [call(7, "take", [4]), const_int(8, 2), call(9, "__fern_alloc_reuse", [2, 8])], ret(9));
        return Case { f: func(1, 11, [b0, b1, b2, b3, b4, b5]), modes: [counted], returns_unit: true };
    }
    if (name == "token-retain-under-test-released-under-test") {
        // The same read, retained where the token is null and released
        // where it is null again, the box released whole: balanced on both
        // values of the token.
        let b0: ssa.SBlock = block(0, [], [param(0), call(1, "__fern_rc_is_unique", [0]), const_int(3, 0)], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [], br(3));
        let b2: ssa.SBlock = block(2, [0], [], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 2, [0, 3], 0, ""), counted_load(4, 0, 8), inst(ssa.BinaryIns, 5, [2, 3], 0, "eq")], brif(5, 4, 5));
        let b4: ssa.SBlock = block(4, [3], [call(6, "__fern_rc_inc", [4])], br(5));
        let b5: ssa.SBlock = block(5, [3, 4], [inst(ssa.BinaryIns, 7, [2, 3], 0, "eq")], brif(7, 6, 7));
        let b6: ssa.SBlock = block(6, [5], [call(8, "__fern_rc_dec", [4])], br(7));
        let b7: ssa.SBlock = block(7, [5, 6], [call(9, "__sem_release_T", [0]), const_int(10, 0)], ret(10));
        return Case { f: func(1, 11, [b0, b1, b2, b3, b4, b5, b6, b7]), modes: [counted], returns_unit: false };
    }
    if (name == "two-names-take-a-field-of-one-box" || name == "two-names-take-a-field-of-one-box-unretained" || name == "two-names-take-a-field-of-one-box-read-unretained") {
        // #19880: two names hold one box, and each reads the same field under
        // a token of its own. The frame holds two units of the box at each
        // uniqueness test, so each token is null, and each read is retained
        // and released. The unretained variant holds one unit of the box,
        // and the read-unretained variant does not retain the first read.
        let made: ssa.SInst[] = [fresh_box(0), fresh_box(1), store(1, 8, 0)];
        if (name != "two-names-take-a-field-of-one-box-unretained") {
            made = made.append(call(2, "__fern_rc_inc", [1]));
        }
        made = made.append(inst(ssa.CopyIns, 3, [1], 0, "")).append(call(4, "__fern_rc_is_unique", [3])).append(const_int(5, 0));
        let b0: ssa.SBlock = block(0, [], made, brif(4, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [], br(3));
        let b2: ssa.SBlock = block(2, [0], [], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 6, [3, 5], 0, ""), counted_load(7, 3, 8), inst(ssa.BinaryIns, 8, [6, 5], 0, "eq")], brif(8, 4, 5));
        let retained: ssa.SInst[] = [];
        if (name != "two-names-take-a-field-of-one-box-read-unretained") {
            retained = retained.append(call(9, "__fern_rc_inc", [7]));
        }
        let b4: ssa.SBlock = block(4, [3], retained, br(5));
        let b5: ssa.SBlock = block(5, [3, 4], [call(10, "__fern_rc_dec", [7]), call(11, "__fern_rc_is_unique", [1])], brif(11, 6, 7));
        let b6: ssa.SBlock = block(6, [5], [], br(8));
        let b7: ssa.SBlock = block(7, [5], [], br(8));
        let b8: ssa.SBlock = block(8, [6, 7], [inst(ssa.PhiIns, 12, [1, 5], 0, ""), counted_load(13, 1, 8), inst(ssa.BinaryIns, 14, [12, 5], 0, "eq")], brif(14, 9, 10));
        let b9: ssa.SBlock = block(9, [8], [call(15, "__fern_rc_inc", [13])], br(10));
        let b10: ssa.SBlock = block(10, [8, 9], [inst(ssa.BinaryIns, 16, [12, 5], 0, "ne")], brif(16, 11, 12));
        let b11: ssa.SBlock = block(11, [10], [inst(ssa.CallIns, 17, [1], 2, "__fern_rc_dec")], br(13));
        let b12: ssa.SBlock = block(12, [10], [call(18, "__sem_release_T", [1])], br(13));
        let b13: ssa.SBlock = block(13, [11, 12], [call(19, "__fern_rc_dec", [13]), inst(ssa.BinaryIns, 20, [6, 5], 0, "ne")], brif(20, 14, 15));
        let b14: ssa.SBlock = block(14, [13], [inst(ssa.CallIns, 21, [3], 2, "__fern_rc_dec")], br(16));
        let b15: ssa.SBlock = block(15, [13], [call(22, "__sem_release_T", [3])], br(16));
        let b16: ssa.SBlock = block(16, [14, 15], [const_int(23, 0)], ret(23));
        return Case { f: func(0, 24, [b0, b1, b2, b3, b4, b5, b6, b7, b8, b9, b10, b11, b12, b13, b14, b15, b16]), modes: [], returns_unit: false };
    }
    if (name == "derived-token-test-skips-the-shell") {
        // #12181: the box's field read at the token's join and released
        // after it; a second phi of the box, null where the token is, tests
        // where the shell release sits. Where the token holds, that test
        // holds too, so every path from the read frees the shell: the field
        // was the frame's.
        let b0: ssa.SBlock = block(0, [], [param(0), call(1, "__fern_rc_is_unique", [0]), const_int(3, 0)], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [], br(3));
        let b2: ssa.SBlock = block(2, [0], [], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 2, [0, 3], 0, ""), counted_load(4, 0, 8), inst(ssa.BinaryIns, 5, [2, 3], 0, "eq")], brif(5, 4, 5));
        let b4: ssa.SBlock = block(4, [3], [call(6, "__fern_rc_inc", [4]), call(7, "__sem_release_T", [0])], br(6));
        let b5: ssa.SBlock = block(5, [3], [], br(6));
        let b6: ssa.SBlock = block(6, [4, 5], [inst(ssa.PhiIns, 8, [3, 0], 0, ""), inst(ssa.BinaryIns, 9, [8, 3], 0, "ne")], brif(9, 7, 8));
        let b7: ssa.SBlock = block(7, [6], [call(10, "__fern_rc_dec", [8])], br(8));
        let b8: ssa.SBlock = block(8, [6, 7], [call(11, "__sem_release_U", [4]), const_int(12, 0)], ret(12));
        return Case { f: func(1, 13, [b0, b1, b2, b3, b4, b5, b6, b7, b8]), modes: [counted], returns_unit: false };
    }
    if (name == "reuse-through-a-carried-token-writes-the-slot") {
        // #12181: one arm reads a field off the box under its token and moves
        // it; the other drops the box's children under a token of its own.
        // The arms' tokens meet in a phi the construction reuses, writing the
        // slot the field was read from. Where the first arm's token holds,
        // the path from the read gives that phi the box.
        let b0: ssa.SBlock = block(0, [], [param(0), param(1)], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [call(2, "__fern_rc_is_unique", [0]), const_int(3, 0)], brif(2, 3, 4));
        let b3: ssa.SBlock = block(3, [1], [], br(5));
        let b4: ssa.SBlock = block(4, [1], [], br(5));
        let b5: ssa.SBlock = block(5, [3, 4], [inst(ssa.PhiIns, 4, [0, 3], 0, ""), counted_load(5, 0, 8), inst(ssa.BinaryIns, 6, [4, 3], 0, "eq")], brif(6, 6, 7));
        let b6: ssa.SBlock = block(6, [5], [call(7, "__fern_rc_inc", [5])], br(7));
        let b7: ssa.SBlock = block(7, [5, 6], [call(8, "take", [5]), inst(ssa.BinaryIns, 9, [4, 3], 0, "ne")], brif(9, 8, 9));
        let b8: ssa.SBlock = block(8, [7], [], br(11));
        let b9: ssa.SBlock = block(9, [7], [call(10, "__sem_release_T", [0])], br(11));
        let b2: ssa.SBlock = block(2, [0], [call(11, "__fern_rc_is_unique", [0]), const_int(12, 0)], brif(11, 12, 13));
        let b12: ssa.SBlock = block(12, [2], [call(13, "__sem_drop_T", [0])], br(14));
        let b13: ssa.SBlock = block(13, [2], [call(14, "__fern_rc_dec", [0])], br(14));
        let b14: ssa.SBlock = block(14, [12, 13], [inst(ssa.PhiIns, 15, [0, 12], 0, "")], br(11));
        let b11: ssa.SBlock = block(11, [8, 9, 14], [inst(ssa.PhiIns, 16, [4, 4, 15], 0, ""), const_int(17, 2), call(18, "__fern_alloc_reuse", [16, 17]), fresh_box(19), store(18, 8, 19)], ret(18));
        return Case { f: func(2, 20, [b0, b1, b3, b4, b5, b6, b7, b8, b9, b2, b12, b13, b14, b11]), modes: [counted, value], returns_unit: true };
    }
    if (name == "reuse-through-a-phi-of-two-tokens" || name == "reuse-through-a-phi-of-two-tokens-leaked") {
        // Each arm makes a token of the box, and a block that only branches
        // on joins the two tokens. The construction after it reuses the box
        // through that phi, so the phi is a token of the box.
        let b0: ssa.SBlock = block(0, [], [param(0), param(1)], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [call(2, "__fern_rc_is_unique", [0]), const_int(3, 0)], brif(2, 3, 4));
        let b3: ssa.SBlock = block(3, [1], [call(4, "__sem_drop_T", [0])], br(5));
        let b4: ssa.SBlock = block(4, [1], [call(5, "__fern_rc_dec", [0])], br(5));
        let b5: ssa.SBlock = block(5, [3, 4], [inst(ssa.PhiIns, 6, [0, 3], 0, "")], br(10));
        let b2: ssa.SBlock = block(2, [0], [call(7, "__fern_rc_is_unique", [0]), const_int(8, 0)], brif(7, 6, 7));
        let b6: ssa.SBlock = block(6, [2], [call(9, "__sem_drop_T", [0])], br(8));
        let b7: ssa.SBlock = block(7, [2], [call(10, "__fern_rc_dec", [0])], br(8));
        if (name == "reuse-through-a-phi-of-two-tokens-leaked") {
            b7 = block(7, [2], [], br(8));
        }
        let b8: ssa.SBlock = block(8, [6, 7], [inst(ssa.PhiIns, 11, [0, 8], 0, "")], br(10));
        let b10: ssa.SBlock = block(10, [5, 8], [inst(ssa.PhiIns, 12, [6, 11], 0, "")], br(11));
        let b11: ssa.SBlock = block(11, [10], [const_int(13, 2), call(14, "__fern_alloc_reuse", [12, 13]), fresh_box(15), store(14, 8, 15)], ret(14));
        return Case { f: func(2, 16, [b0, b1, b3, b4, b5, b2, b6, b7, b8, b10, b11]), modes: [counted, value], returns_unit: true };
    }
    if (name == "token-reuse-through-a-phi-an-outside-arm-nulls") {
        // #12334: a match's arm reads the payload off the box under its
        // token and the next construction reuses the box through a phi the
        // other arm, outside the token's region, gives null. That null is
        // the base walk's, and the phi still carries the box where the
        // token holds, so the read was the frame's.
        let b0: ssa.SBlock = block(0, [], [param(0), param(1)], brif(1, 1, 10));
        let b1: ssa.SBlock = block(1, [0], [call(2, "__fern_rc_is_unique", [0]), const_int(3, 0)], brif(2, 2, 3));
        let b2: ssa.SBlock = block(2, [1], [], br(4));
        let b3: ssa.SBlock = block(3, [1], [], br(4));
        let b4: ssa.SBlock = block(4, [2, 3], [inst(ssa.PhiIns, 4, [0, 3], 0, ""), counted_load(5, 0, 8), inst(ssa.BinaryIns, 6, [4, 3], 0, "eq")], brif(6, 5, 6));
        let b5: ssa.SBlock = block(5, [4], [call(7, "__fern_rc_inc", [5])], br(6));
        let b6: ssa.SBlock = block(6, [4, 5], [inst(ssa.BinaryIns, 8, [4, 3], 0, "ne")], brif(8, 7, 8));
        let b7: ssa.SBlock = block(7, [6], [], br(9));
        let b8: ssa.SBlock = block(8, [6], [call(9, "__sem_release_T", [0])], br(9));
        let b9: ssa.SBlock = block(9, [7, 8], [inst(ssa.PhiIns, 10, [0, 3], 0, ""), call(11, "__fern_rc_dec", [5])], br(12));
        let b10: ssa.SBlock = block(10, [0], [call(12, "__fern_rc_dec", [0]), const_int(13, 0)], br(12));
        let b12: ssa.SBlock = block(12, [9, 10], [inst(ssa.PhiIns, 14, [10, 13], 0, ""), const_int(15, 2), call(16, "__fern_alloc_reuse", [14, 15]), fresh_box(17), store(16, 8, 17)], ret(16));
        return Case { f: func(2, 18, [b0, b1, b2, b3, b4, b5, b6, b7, b8, b9, b10, b12]), modes: [counted, value], returns_unit: true };
    }
    if (name == "token-reuse-writes-the-slot-read") {
        // token-retain-under-test-consumed-after-join with the construction
        // storing over the slot the field was read from: the field was the
        // frame's where the token holds, and the move spent it.
        let b0: ssa.SBlock = block(0, [], [param(0), call(1, "__fern_rc_is_unique", [0]), const_int(3, 0)], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [], br(3));
        let b2: ssa.SBlock = block(2, [0], [], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 2, [0, 3], 0, ""), counted_load(4, 0, 8), inst(ssa.BinaryIns, 5, [2, 3], 0, "eq")], brif(5, 4, 5));
        let b4: ssa.SBlock = block(4, [3], [call(6, "__fern_rc_inc", [4]), call(10, "__fern_rc_dec", [0])], br(5));
        let b5: ssa.SBlock = block(5, [3, 4], [call(7, "take", [4]), const_int(8, 2), call(9, "__fern_alloc_reuse", [2, 8]), fresh_box(11), store(9, 8, 11)], ret(9));
        return Case { f: func(1, 12, [b0, b1, b2, b3, b4, b5]), modes: [counted], returns_unit: true };
    }
    if (name == "token-reuse-takes-a-slot-of-the-reused-box") {
        // token-reuse-writes-the-slot-read, and the frame then reads the
        // slot of the reused box and nulls it: the read owns the unit that
        // the store put there, and the frame releases it.
        let b0: ssa.SBlock = block(0, [], [param(0), call(1, "__fern_rc_is_unique", [0]), const_int(3, 0)], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [], br(3));
        let b2: ssa.SBlock = block(2, [0], [], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 2, [0, 3], 0, ""), counted_load(4, 0, 8), inst(ssa.BinaryIns, 5, [2, 3], 0, "eq")], brif(5, 4, 5));
        let b4: ssa.SBlock = block(4, [3], [call(6, "__fern_rc_inc", [4]), call(10, "__fern_rc_dec", [0])], br(5));
        let b5: ssa.SBlock = block(5, [3, 4], [call(7, "take", [4]), const_int(8, 2), call(9, "__fern_alloc_reuse", [2, 8]), fresh_box(11), store(9, 8, 11), counted_load(12, 9, 8), store(9, 8, 3), call(13, "__fern_rc_dec", [12])], ret(9));
        return Case { f: func(1, 14, [b0, b1, b2, b3, b4, b5]), modes: [counted], returns_unit: true };
    }
    if (name == "token-reuse-nulls-the-slot-read") {
        // A null store into the reused box is not a take of the read off the
        // box it replaces: the shared arm does not retain the field, so the
        // move has no unit.
        let b0: ssa.SBlock = block(0, [], [param(0), call(1, "__fern_rc_is_unique", [0]), const_int(3, 0)], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [], br(3));
        let b2: ssa.SBlock = block(2, [0], [], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 2, [0, 3], 0, ""), counted_load(4, 0, 8), inst(ssa.BinaryIns, 5, [2, 3], 0, "eq")], brif(5, 4, 5));
        let b4: ssa.SBlock = block(4, [3], [call(10, "__fern_rc_dec", [0])], br(5));
        let b5: ssa.SBlock = block(5, [3, 4], [call(7, "take", [4]), const_int(8, 2), call(9, "__fern_alloc_reuse", [2, 8]), store(9, 8, 3)], ret(9));
        return Case { f: func(1, 11, [b0, b1, b2, b3, b4, b5]), modes: [counted], returns_unit: true };
    }
    if (name == "token-reuse-puts-back-and-stores-elsewhere" || name == "token-reuse-puts-back-and-stores-elsewhere-unretained") {
        // A field read off the token's box is stored back into its own slot
        // of the reused box and into a second slot: the first store keeps
        // the slot's unit, the second needs the retain.
        let second: ssa.SInst[] = [call(8, "__fern_rc_inc", [4]), inst(ssa.BinaryIns, 9, [3, 5], 0, "eq")];
        if (name == "token-reuse-puts-back-and-stores-elsewhere-unretained") {
            second = [inst(ssa.BinaryIns, 9, [3, 5], 0, "eq")];
        }
        let b0: ssa.SBlock = block(0, [], [param(0), call(1, "__fern_rc_is_unique", [0])], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [], br(3));
        let b2: ssa.SBlock = block(2, [0], [const_int(2, 0)], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 3, [0, 2], 0, ""), counted_load(4, 0, 8), const_int(5, 0), inst(ssa.BinaryIns, 6, [3, 5], 0, "eq")], brif(6, 4, 5));
        let b4: ssa.SBlock = block(4, [3], [call(7, "__fern_rc_inc", [4])], br(5));
        let b5: ssa.SBlock = block(5, [3, 4], second, brif(9, 6, 7));
        let b6: ssa.SBlock = block(6, [5], [const_int(10, 3), call(11, "__fern_alloc_reuse", [3, 10])], br(8));
        let b7: ssa.SBlock = block(7, [5], [], br(8));
        let b8: ssa.SBlock = block(8, [6, 7], [inst(ssa.PhiIns, 12, [11, 3], 0, ""), inst(ssa.BinaryIns, 13, [3, 5], 0, "ne")], brif(13, 9, 10));
        let b9: ssa.SBlock = block(9, [8], [counted_load(14, 0, 16), call(15, "__fern_rc_dec", [14])], br(11));
        let b10: ssa.SBlock = block(10, [8], [call(16, "__sem_release_T", [0])], br(11));
        let b11: ssa.SBlock = block(11, [9, 10], [store(12, 8, 4), store(12, 16, 4)], ret(12));
        return Case { f: func(1, 17, [b0, b1, b2, b3, b4, b5, b6, b7, b8, b9, b10, b11]), modes: [counted], returns_unit: true };
    }
    if (name == "reuse-of-a-loop-box-through-its-token") {
        // #12326: the box is a loop's phi (the message read each time round),
        // its token is tested, the field read off it is moved, and the box
        // is reused through a phi of the token for the next time round.
        let b0: ssa.SBlock = block(0, [], [param(0), param(1)], br(1));
        let b1: ssa.SBlock = block(1, [0, 9], [inst(ssa.PhiIns, 2, [0, 12], 0, ""), call(3, "__fern_rc_is_unique", [2]), const_int(4, 0)], brif(3, 2, 3));
        let b2: ssa.SBlock = block(2, [1], [], br(4));
        let b3: ssa.SBlock = block(3, [1], [], br(4));
        let b4: ssa.SBlock = block(4, [2, 3], [inst(ssa.PhiIns, 5, [2, 4], 0, ""), counted_load(6, 2, 8), inst(ssa.BinaryIns, 7, [5, 4], 0, "eq")], brif(7, 5, 6));
        let b5: ssa.SBlock = block(5, [4], [call(8, "__fern_rc_inc", [6])], br(6));
        let b6: ssa.SBlock = block(6, [4, 5], [call(9, "take", [6]), inst(ssa.BinaryIns, 10, [5, 4], 0, "ne")], brif(10, 7, 8));
        let b7: ssa.SBlock = block(7, [6], [], br(9));
        let b8: ssa.SBlock = block(8, [6], [call(11, "__sem_release_T", [2])], br(9));
        let b9: ssa.SBlock = block(9, [7, 8], [inst(ssa.PhiIns, 13, [2, 4], 0, ""), const_int(14, 2), call(12, "__fern_alloc_reuse", [13, 14]), fresh_box(15), store(12, 8, 15)], brif(1, 1, 10));
        let b10: ssa.SBlock = block(10, [9], [], ret(12));
        return Case { f: func(2, 16, [b0, b1, b2, b3, b4, b5, b6, b7, b8, b9, b10]), modes: [counted, value], returns_unit: true };
    }
    if (name == "pair-word-settled-past-its-token-test") {
        // #12326: a paired call's second word, made before the token's
        // block, is settled on the first word's tag inside the walk under
        // the token's value: the walk reads the word's tag off the base.
        let b0: ssa.SBlock = block(0, [], [param(0), call(1, "pair1", []), inst(ssa.FlatOpIns, 2, [], 0, "call_word"), call(3, "__fern_rc_is_unique", [0])], brif(3, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [], br(3));
        let b2: ssa.SBlock = block(2, [0], [call(4, "__fern_rc_dec", [0]), const_int(5, 0)], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 6, [0, 5], 0, ""), const_int(7, 0), inst(ssa.BinaryIns, 8, [1, 7], 0, "eq")], brif(8, 4, 5));
        let b4: ssa.SBlock = block(4, [3], [call(9, "__fern_rc_dec", [2])], br(6));
        let b5: ssa.SBlock = block(5, [3], [], br(6));
        let b6: ssa.SBlock = block(6, [4, 5], [inst(ssa.BinaryIns, 10, [6, 7], 0, "ne")], brif(10, 7, 8));
        let b7: ssa.SBlock = block(7, [6], [], br(9));
        let b8: ssa.SBlock = block(8, [6], [], br(9));
        let b9: ssa.SBlock = block(9, [7, 8], [const_int(11, 2), call(12, "__fern_alloc_reuse", [6, 11]), fresh_box(13), store(12, 8, 13)], ret(12));
        return Case { f: func(1, 14, [b0, b1, b2, b3, b4, b5, b6, b7, b8, b9]), modes: [counted], returns_unit: true };
    }
    if (name == "loop-box-copied-under-its-null-token") {
        // #12326: a box made each time round a loop, tested unique, is
        // reused in place through its token, or copied where the token is
        // null: its fields are read and retained into the copy and its own
        // unit released. The loop never leaves: round it the box is made
        // again, and the construction's store of the field is not an
        // overwrite of the slot the copy read.
        let b0: ssa.SBlock = block(0, [], [param(0)], br(1));
        let b1: ssa.SBlock = block(1, [0, 9], [fresh_box(1), fresh_box(2), store(1, 8, 2), call(3, "__fern_rc_is_unique", [1])], brif(3, 2, 3));
        let b2: ssa.SBlock = block(2, [1], [], br(4));
        let b3: ssa.SBlock = block(3, [1], [const_int(4, 0)], br(4));
        let b4: ssa.SBlock = block(4, [2, 3], [inst(ssa.PhiIns, 5, [1, 4], 0, ""), const_int(6, 0), inst(ssa.BinaryIns, 7, [5, 6], 0, "eq")], brif(7, 5, 6));
        let b5: ssa.SBlock = block(5, [4], [const_int(8, 2), call(9, "__fern_alloc_reuse", [5, 8]), counted_load(10, 1, 8), call(11, "__fern_rc_inc", [10]), store(9, 8, 11)], br(7));
        let b6: ssa.SBlock = block(6, [4], [], br(7));
        let b7: ssa.SBlock = block(7, [5, 6], [inst(ssa.PhiIns, 12, [9, 5], 0, ""), inst(ssa.BinaryIns, 13, [5, 6], 0, "ne")], brif(13, 9, 8));
        let b8: ssa.SBlock = block(8, [7], [call(14, "__sem_release_T", [1])], br(9));
        let b9: ssa.SBlock = block(9, [7, 8], [fresh_box(15), store(12, 16, 15), call(16, "take", [12])], br(1));
        return Case { f: func(1, 17, [b0, b1, b2, b3, b4, b5, b6, b7, b8, b9]), modes: [value], returns_unit: false };
    }
    if (name == "loop-reuses-its-carried-box" || name == "loop-reuses-its-carried-box-leaked" || name == "loop-reuses-its-carried-box-released-twice") {
        // The box that the loop carries in v2 is built again each time
        // round, in place through its token v5, or as a copy where v5 is
        // null. The copy arm releases the old box, and the reuse arm
        // releases only the field that the construction writes.
        let reused: ssa.SInst[] = [counted_load(14, 2, 16), call(15, "__fern_rc_dec", [14])];
        let copied: ssa.SInst[] = [call(16, "__sem_release_T", [2])];
        if (name == "loop-reuses-its-carried-box-leaked") { copied = []; }
        if (name == "loop-reuses-its-carried-box-released-twice") { reused = reused.append(call(18, "__sem_release_T", [2])); }
        let b0: ssa.SBlock = block(0, [], [param(0), param(1)], br(1));
        let b1: ssa.SBlock = block(1, [0, 11], [inst(ssa.PhiIns, 2, [0, 12], 0, "")], brif(1, 2, 12));
        let b2: ssa.SBlock = block(2, [1], [call(3, "__fern_rc_is_unique", [2])], brif(3, 3, 4));
        let b3: ssa.SBlock = block(3, [2], [], br(5));
        let b4: ssa.SBlock = block(4, [2], [const_int(4, 0)], br(5));
        let b5: ssa.SBlock = block(5, [3, 4], [inst(ssa.PhiIns, 5, [2, 4], 0, ""), const_int(6, 0), inst(ssa.BinaryIns, 7, [5, 6], 0, "eq")], brif(7, 6, 7));
        let b6: ssa.SBlock = block(6, [5], [const_int(8, 2), call(9, "__fern_alloc_reuse", [5, 8]), counted_load(10, 2, 8), call(11, "__fern_rc_inc", [10]), store(9, 8, 11)], br(8));
        let b7: ssa.SBlock = block(7, [5], [], br(8));
        let b8: ssa.SBlock = block(8, [6, 7], [inst(ssa.PhiIns, 12, [9, 5], 0, ""), inst(ssa.BinaryIns, 13, [5, 6], 0, "ne")], brif(13, 9, 10));
        let b9: ssa.SBlock = block(9, [8], reused, br(11));
        let b10: ssa.SBlock = block(10, [8], copied, br(11));
        let b11: ssa.SBlock = block(11, [9, 10], [fresh_box(17), store(12, 16, 17)], br(1));
        let b12: ssa.SBlock = block(12, [1], [], ret(2));
        return Case { f: func(2, 19, [b0, b1, b2, b3, b4, b5, b6, b7, b8, b9, b10, b11, b12]), modes: [counted, value], returns_unit: true };
    }
    if (name == "unique-test-of-a-literal-phi-feeds-a-reuse" || name == "unique-test-of-a-literal-phi-feeds-a-reuse-unreleased") {
        // v5 is a literal on one path and a fresh box on the other. A literal
        // is never unique, so where the test is true v5 holds 1 unit. Where it
        // is false, v5 is released, and the token v9 is null. The reuse takes
        // the token. Without the release, v5 keeps its unit on that path.
        let shared: ssa.SInst[] = [call(7, "__fern_rc_dec", [5]), const_int(8, 0)];
        if (name == "unique-test-of-a-literal-phi-feeds-a-reuse-unreleased") { shared = [const_int(8, 0)]; }
        let b0: ssa.SBlock = block(0, [], [param(0), const_int(1, 0), inst(ssa.BinaryIns, 2, [0, 1], 0, "eq")], brif(2, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [inst(ssa.AggLitIns, 3, [], 0, "&arr|")], br(3));
        let b2: ssa.SBlock = block(2, [0], [fresh_box(4)], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 5, [3, 4], 0, ""), call(6, "__fern_rc_is_unique", [5])], brif(6, 4, 5));
        let b4: ssa.SBlock = block(4, [3], [], br(6));
        let b5: ssa.SBlock = block(5, [3], shared, br(6));
        let b6: ssa.SBlock = block(6, [4, 5], [inst(ssa.PhiIns, 9, [5, 8], 0, ""), const_int(10, 2), call(11, "__fern_alloc_reuse", [9, 10])], ret(11));
        return Case { f: func(1, 12, [b0, b1, b2, b3, b4, b5, b6]), modes: [passing.Value], returns_unit: true };
    }
    if (name == "loop-updates-a-literal-record-in-two-arms" || name == "loop-updates-a-literal-record-in-two-arms-unreleased") {
        // The loop carries v2, a literal record on entry. One arm updates v2
        // under its token v9 and releases v2 where the token is null. The
        // other arm releases v2 and updates a fresh record under the token
        // v19. Each arm has its own token, so no walk under one token proves
        // v2. Without the release in the first arm, v2 keeps its unit there.
        let release: ssa.SInst[] = [call(14, "__fern_rc_dec", [2])];
        if (name == "loop-updates-a-literal-record-in-two-arms-unreleased") { release = []; }
        let b0: ssa.SBlock = block(0, [], [param(0), inst(ssa.AggLitIns, 1, [], 0, "&arr|")], br(1));
        let b1: ssa.SBlock = block(1, [0, 10], [inst(ssa.PhiIns, 2, [1, 20], 0, ""), const_int(3, 0), inst(ssa.BinaryIns, 4, [0, 3], 0, "eq")], brif(4, 11, 2));
        let b11: ssa.SBlock = block(11, [1], [], ret(2));
        let b2: ssa.SBlock = block(2, [1], [const_int(5, 1), inst(ssa.BinaryIns, 6, [0, 5], 0, "eq")], brif(6, 3, 6));
        let b3: ssa.SBlock = block(3, [2], [call(7, "__fern_rc_is_unique", [2])], brif(7, 4, 5));
        let b4: ssa.SBlock = block(4, [3], [], br(12));
        let b5: ssa.SBlock = block(5, [3], [const_int(8, 0)], br(12));
        let b12: ssa.SBlock = block(12, [4, 5], [inst(ssa.PhiIns, 9, [2, 8], 0, ""), const_int(10, 2), call(11, "__fern_alloc_reuse", [9, 10]), const_int(12, 0), inst(ssa.BinaryIns, 13, [9, 12], 0, "ne")], brif(13, 14, 13));
        let b13: ssa.SBlock = block(13, [12], release, br(14));
        let b14: ssa.SBlock = block(14, [12, 13], [], br(10));
        let b6: ssa.SBlock = block(6, [2], [call(15, "__fern_rc_dec", [2]), fresh_box(16), call(17, "__fern_rc_is_unique", [16])], brif(17, 7, 8));
        let b7: ssa.SBlock = block(7, [6], [], br(15));
        let b8: ssa.SBlock = block(8, [6], [const_int(18, 0)], br(15));
        let b15: ssa.SBlock = block(15, [7, 8], [inst(ssa.PhiIns, 19, [16, 18], 0, ""), const_int(21, 2), call(22, "__fern_alloc_reuse", [19, 21]), const_int(23, 0), inst(ssa.BinaryIns, 24, [19, 23], 0, "ne")], brif(24, 17, 16));
        let b16: ssa.SBlock = block(16, [15], [call(25, "__fern_rc_dec", [16])], br(17));
        let b17: ssa.SBlock = block(17, [15, 16], [], br(10));
        let b10: ssa.SBlock = block(10, [14, 17], [inst(ssa.PhiIns, 20, [11, 22], 0, "")], br(1));
        return Case { f: func(1, 26, [b0, b1, b11, b2, b3, b4, b5, b12, b13, b14, b6, b7, b8, b15, b16, b17, b10]), modes: [passing.Value], returns_unit: true };
    }
    if (name == "loop-takes-a-field-under-each-arms-token" || name == "loop-takes-a-field-under-each-arms-token-unretained") {
        // The loop carries v2. Each arm gives v2 to take, then reads the
        // field of a fresh record under the record's reuse token: retained
        // where the token is null, and the record's shell released where the
        // token is the box. The field goes round the loop as the next v2.
        // Each arm has its own token, so no walk under one token proves v2.
        let retain_b: ssa.SInst[] = [call(29, "__fern_rc_inc", [26])];
        if (name == "loop-takes-a-field-under-each-arms-token-unretained") { retain_b = []; }
        let b0: ssa.SBlock = block(0, [], [param(0), fresh_box(1)], br(1));
        let b1: ssa.SBlock = block(1, [0, 21, 18], [inst(ssa.PhiIns, 2, [1, 12, 26], 0, ""), const_int(3, 0), inst(ssa.BinaryIns, 4, [0, 3], 0, "eq")], brif(4, 2, 19));
        let b19: ssa.SBlock = block(19, [1], [const_int(6, 1), inst(ssa.BinaryIns, 7, [0, 6], 0, "eq")], brif(7, 10, 20));
        let b20: ssa.SBlock = block(20, [19], [], ret(2));
        let b2: ssa.SBlock = block(2, [1], [call(33, "take", [2]), fresh_box(8), call(9, "__fern_rc_is_unique", [8])], brif(9, 3, 4));
        let b3: ssa.SBlock = block(3, [2], [], br(5));
        let b4: ssa.SBlock = block(4, [2], [const_int(10, 0)], br(5));
        let b5: ssa.SBlock = block(5, [3, 4], [inst(ssa.PhiIns, 11, [8, 10], 0, ""), counted_load(12, 8, 8), const_int(13, 0), inst(ssa.BinaryIns, 14, [11, 13], 0, "eq")], brif(14, 6, 7));
        let b6: ssa.SBlock = block(6, [5], [call(15, "__fern_rc_inc", [12])], br(7));
        let b7: ssa.SBlock = block(7, [5, 6], [inst(ssa.BinaryIns, 16, [11, 13], 0, "ne")], brif(16, 8, 9));
        let b8: ssa.SBlock = block(8, [7], [call(17, "__fern_rc_dec", [8])], br(21));
        let b9: ssa.SBlock = block(9, [7], [call(18, "__sem_release_T", [8])], br(21));
        let b21: ssa.SBlock = block(21, [8, 9], [], br(1));
        let b10: ssa.SBlock = block(10, [19], [call(34, "take", [2]), fresh_box(22), call(23, "__fern_rc_is_unique", [22])], brif(23, 11, 12));
        let b11: ssa.SBlock = block(11, [10], [], br(13));
        let b12: ssa.SBlock = block(12, [10], [const_int(24, 0)], br(13));
        let b13: ssa.SBlock = block(13, [11, 12], [inst(ssa.PhiIns, 25, [22, 24], 0, ""), counted_load(26, 22, 8), const_int(27, 0), inst(ssa.BinaryIns, 28, [25, 27], 0, "eq")], brif(28, 14, 15));
        let b14: ssa.SBlock = block(14, [13], retain_b, br(15));
        let b15: ssa.SBlock = block(15, [13, 14], [inst(ssa.BinaryIns, 30, [25, 27], 0, "ne")], brif(30, 16, 17));
        let b16: ssa.SBlock = block(16, [15], [call(31, "__fern_rc_dec", [22])], br(18));
        let b17: ssa.SBlock = block(17, [15], [call(32, "__sem_release_T", [22])], br(18));
        let b18: ssa.SBlock = block(18, [16, 17], [], br(1));
        return Case { f: func(1, 35, [b0, b1, b19, b20, b2, b3, b4, b5, b6, b7, b8, b9, b21, b10, b11, b12, b13, b14, b15, b16, b17, b18]), modes: [passing.Value], returns_unit: true };
    }
    if (name == "concat-onto-its-parameter" || name == "concat-onto-its-parameter-unreleased") {
        // v5 is a push onto the borrowed v0. Where v5 is v0, a concat gives
        // v0 or a new box (v8). Where it is not, a concat gives v5 or a new
        // box (v10), and v5 is released where v10 is new. The join v13 is
        // retained where it is still v0. Without the release of v5, v5 keeps
        // its unit where v10 is new.
        let release: ssa.SInst[] = [call(12, "__fern_rc_dec", [5])];
        if (name == "concat-onto-its-parameter-unreleased") { release = []; }
        let b0: ssa.SBlock = block(0, [], [param(0), param(1), const_int(2, 1), const_int(3, 8), const_int(4, 7), inst(ssa.RtCallIns, 5, [0, 4], 0, "arr_push_u32"), inst(ssa.BinaryIns, 6, [5, 0], 0, "eq")], brif(6, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [inst(ssa.CallIns, 8, [2, 3, 4, 5], 0, "__fern_arr_concat")], br(5));
        let b2: ssa.SBlock = block(2, [0], [inst(ssa.CallIns, 10, [2, 3, 4, 5], 1, "__fern_arr_concat"), inst(ssa.BinaryIns, 11, [10, 5], 0, "ne")], brif(11, 3, 4));
        let b3: ssa.SBlock = block(3, [2], release, br(4));
        let b4: ssa.SBlock = block(4, [2, 3], [], br(5));
        let b5: ssa.SBlock = block(5, [1, 4], [inst(ssa.PhiIns, 13, [8, 10], 0, ""), inst(ssa.BinaryIns, 14, [13, 0], 0, "eq")], brif(14, 6, 7));
        let b6: ssa.SBlock = block(6, [5], [call(15, "__fern_rc_inc", [13])], br(7));
        let b7: ssa.SBlock = block(7, [5, 6], [], ret(13));
        return Case { f: func(2, 16, [b0, b1, b2, b3, b4, b5, b6, b7]), modes: [borrow, value], returns_unit: true };
    }
    if (name == "loop-pushes-onto-its-parameter" || name == "loop-pushes-onto-its-parameter-unretained") {
        // The loop carries v5, which starts as the borrowed v0. A test
        // against v0 selects the push: a copy where v5 is v0, and an owned
        // push where it is not. After the loop, the result is retained where
        // it is still v0. Without that retain, the result holds no unit
        // where it is v0.
        let back: ssa.SInst[] = [call(12, "__fern_rc_inc", [5])];
        if (name == "loop-pushes-onto-its-parameter-unretained") { back = []; }
        let b0: ssa.SBlock = block(0, [], [param(0), param(1), const_int(4, 7)], br(1));
        let b1: ssa.SBlock = block(1, [0, 5], [inst(ssa.PhiIns, 5, [0, 9], 0, "")], brif(1, 2, 6));
        let b2: ssa.SBlock = block(2, [1], [inst(ssa.BinaryIns, 7, [5, 0], 0, "eq")], brif(7, 3, 4));
        let b3: ssa.SBlock = block(3, [2], [inst(ssa.RtCallIns, 8, [5, 4], 0, "arr_push_u32")], br(5));
        let b4: ssa.SBlock = block(4, [2], [inst(ssa.RtCallIns, 10, [5, 4], 0, "arr_push_owned_u32")], br(5));
        let b5: ssa.SBlock = block(5, [3, 4], [inst(ssa.PhiIns, 9, [8, 10], 0, "")], br(1));
        let b6: ssa.SBlock = block(6, [1], [inst(ssa.BinaryIns, 11, [5, 0], 0, "eq")], brif(11, 7, 8));
        let b7: ssa.SBlock = block(7, [6], back, br(8));
        let b8: ssa.SBlock = block(8, [6, 7], [], ret(5));
        return Case { f: func(2, 13, [b0, b1, b2, b3, b4, b5, b6, b7, b8]), modes: [borrow, value], returns_unit: true };
    }
    if (name == "push-joins-its-parameter" || name == "push-joins-its-parameter-unretained") {
        // One arm pushes onto the borrowed v0, and the join v7 meets the push
        // with v0 itself. A test of v7 against v0 then decides whether the
        // next push may give up v7, and whether the result needs a retain.
        // Without that retain, the result holds no unit where it is v0 and
        // one unit where it is not: a return reads that as unproved.
        let back: ssa.SInst[] = [call(13, "__fern_rc_inc", [11])];
        if (name == "push-joins-its-parameter-unretained") { back = []; }
        let b0: ssa.SBlock = block(0, [], [param(0), param(1), const_int(4, 7)], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [inst(ssa.RtCallIns, 5, [0, 4], 0, "arr_push_u32"), inst(ssa.BinaryIns, 6, [5, 0], 0, "ne")], brif(6, 3, 4));
        let b3: ssa.SBlock = block(3, [1], [], br(4));
        let b4: ssa.SBlock = block(4, [1, 3], [], br(5));
        let b2: ssa.SBlock = block(2, [0], [], br(5));
        let b5: ssa.SBlock = block(5, [4, 2], [inst(ssa.PhiIns, 7, [5, 0], 0, ""), inst(ssa.BinaryIns, 8, [7, 0], 0, "eq")], brif(8, 6, 7));
        let b6: ssa.SBlock = block(6, [5], [inst(ssa.RtCallIns, 9, [7, 4], 0, "arr_push_u32")], br(8));
        let b7: ssa.SBlock = block(7, [5], [inst(ssa.RtCallIns, 10, [7, 4], 0, "arr_push_owned_u32")], br(8));
        let b8: ssa.SBlock = block(8, [6, 7], [inst(ssa.PhiIns, 11, [9, 10], 0, ""), inst(ssa.BinaryIns, 12, [11, 0], 0, "eq")], brif(12, 9, 10));
        let b9: ssa.SBlock = block(9, [8], back, br(10));
        let b10: ssa.SBlock = block(10, [8, 9], [], ret(11));
        return Case { f: func(2, 14, [b0, b1, b3, b4, b2, b5, b6, b7, b8, b9, b10]), modes: [borrow, value], returns_unit: true };
    }
    if (name == "element-taken-through-a-second-constant" || name == "element-taken-through-a-second-constant-other-slot") {
        // v2 is element 1 of the counted v0. Where v0 is unique, a store of
        // null clears that slot, so v2 takes its unit. The store writes the
        // index as a second constant v4. Where v0 is shared, v2 is retained.
        // A store into slot 2 leaves v2 with no unit where v0 is unique.
        let slot: i32 = 1;
        if (name == "element-taken-through-a-second-constant-other-slot") { slot = 2; }
        let b0: ssa.SBlock = block(0, [], [param(0), const_int(1, 1), ssa.SInst { ...inst(ssa.ArrAtIns, 2, [0, 1], 0, ""), counted: true }, call(3, "__fern_rc_is_unique", [0])], brif(3, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [const_int(4, slot), const_int(5, 0), inst(ssa.ArrStIns, 0 - 1, [0, 4, 5], 0, "")], br(3));
        let b2: ssa.SBlock = block(2, [0], [call(6, "__fern_rc_inc", [2])], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [call(7, "__fern_rc_dec", [0])], ret(2));
        return Case { f: func(1, 8, [b0, b1, b2, b3]), modes: [counted], returns_unit: true };
    }
    if (name == "push-onto-a-field-clears-its-slot" || name == "push-onto-a-field-keeps-its-slot") {
        // A push onto the field v11 of the borrowed v0, retained and released
        // around the push where v0 has another holder. Where the push keeps
        // the box, the slot is cleared and its unit goes to the result v16.
        // A slot left uncleared leaves v16 with no unit on that side, which
        // the store reads as unproved.
        let clear: ssa.SInst[] = [const_int(21, 0), store(0, 0, 21)];
        if (name == "push-onto-a-field-keeps-its-slot") { clear = []; }
        let b0: ssa.SBlock = block(0, [], [param(0), param(1), counted_load(11, 0, 0), call(12, "__fern_rc_is_unique", [0]), const_int(13, 0), inst(ssa.BinaryIns, 14, [12, 13], 0, "eq")], brif(14, 1, 3));
        let b1: ssa.SBlock = block(1, [0], [call(15, "__fern_arr_share_inc", [11])], br(3));
        let b3: ssa.SBlock = block(3, [0, 1], [inst(ssa.RtCallIns, 16, [11, 1], 0, "arr_push_u32"), const_int(17, 0), inst(ssa.BinaryIns, 18, [12, 17], 0, "eq")], brif(18, 4, 6));
        let b4: ssa.SBlock = block(4, [3], [call(19, "__fern_arr_share_dec", [11])], br(6));
        let b6: ssa.SBlock = block(6, [3, 4], [inst(ssa.BinaryIns, 20, [16, 11], 0, "eq")], brif(20, 7, 9));
        let b7: ssa.SBlock = block(7, [6], clear, br(9));
        let b9: ssa.SBlock = block(9, [6, 7], [fresh_box(27), store(27, 0, 16)], ret(27));
        return Case { f: func(2, 28, [b0, b1, b3, b4, b6, b7, b9]), modes: [borrow, value], returns_unit: true };
    }
    if (name == "token-box-copied-before-its-test") {
        // The box is reached through a copy made before its test, and the
        // token's walk inherits the copy: under the token holding the box,
        // the token phi is that copy, so the unit the base moved into the
        // phi is the box's again and the shell release spends it.
        let b0: ssa.SBlock = block(0, [], [fresh_box(0), fresh_box(1), store(0, 8, 1), inst(ssa.CopyIns, 2, [0], 0, ""), call(3, "__fern_rc_is_unique", [2])], brif(3, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [], br(3));
        let b2: ssa.SBlock = block(2, [0], [const_int(4, 0)], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 5, [2, 4], 0, ""), counted_load(6, 2, 8), const_int(7, 0), inst(ssa.BinaryIns, 8, [5, 7], 0, "eq")], brif(8, 4, 5));
        let b4: ssa.SBlock = block(4, [3], [call(9, "__fern_rc_inc", [6])], br(5));
        let b5: ssa.SBlock = block(5, [3, 4], [inst(ssa.BinaryIns, 10, [5, 7], 0, "ne")], brif(10, 6, 7));
        let b6: ssa.SBlock = block(6, [5], [call(11, "__fern_rc_dec", [2])], br(8));
        let b7: ssa.SBlock = block(7, [5], [call(12, "__sem_release_T", [2])], br(8));
        let b8: ssa.SBlock = block(8, [6, 7], [call(13, "__fern_rc_dec", [6]), const_int(14, 0)], ret(14));
        return Case { f: func(0, 15, [b0, b1, b2, b3, b4, b5, b6, b7, b8]), modes: [], returns_unit: false };
    }
    if (name == "reuse-past-a-join-null-first") {
        // token-reuse-through-a-phi-an-outside-arm-nulls with the phi's inputs
        // the other way round: the other arm's null, a constant the token's
        // region does not define, comes first, so the boxes a phi can carry
        // are found past it.
        let b0: ssa.SBlock = block(0, [], [param(0), param(1)], brif(1, 1, 5));
        let b1: ssa.SBlock = block(1, [0], [call(2, "__fern_rc_is_unique", [0]), const_int(3, 0)], brif(2, 2, 3));
        let b2: ssa.SBlock = block(2, [1], [], br(4));
        let b3: ssa.SBlock = block(3, [1], [], br(4));
        let b4: ssa.SBlock = block(4, [2, 3], [inst(ssa.PhiIns, 4, [0, 3], 0, ""), counted_load(5, 0, 8), inst(ssa.BinaryIns, 6, [4, 3], 0, "eq")], brif(6, 6, 7));
        let b6: ssa.SBlock = block(6, [4], [call(7, "__fern_rc_inc", [5])], br(7));
        let b7: ssa.SBlock = block(7, [4, 6], [inst(ssa.BinaryIns, 8, [4, 3], 0, "ne")], brif(8, 8, 9));
        let b8: ssa.SBlock = block(8, [7], [], br(10));
        let b9: ssa.SBlock = block(9, [7], [call(9, "__sem_release_T", [0]), const_int(10, 0)], br(10));
        let b10: ssa.SBlock = block(10, [8, 9], [inst(ssa.PhiIns, 11, [0, 10], 0, ""), call(12, "take", [5])], br(12));
        let b5: ssa.SBlock = block(5, [0], [call(13, "__fern_rc_dec", [0]), const_int(14, 0)], br(12));
        let b12: ssa.SBlock = block(12, [5, 10], [inst(ssa.PhiIns, 15, [14, 11], 0, ""), const_int(16, 2), call(17, "__fern_alloc_reuse", [15, 16]), fresh_box(18), store(17, 8, 18)], ret(17));
        return Case { f: func(2, 19, [b0, b1, b2, b3, b4, b6, b7, b8, b9, b10, b5, b12]), modes: [counted, value], returns_unit: true };
    }
    if (name == "leak-in-a-loop-body") {
        // The body's inputs are the same in the second round as the first,
        // so its finding there comes from replaying its first run.
        let b0: ssa.SBlock = block(0, [], [param(0)], br(1));
        let b1: ssa.SBlock = block(1, [0, 2], [], brif(0, 2, 3));
        let b2: ssa.SBlock = block(2, [1], [fresh_box(1)], br(1));
        let b3: ssa.SBlock = block(3, [1], [const_int(2, 0)], ret(2));
        return Case { f: func(1, 3, [b0, b1, b2, b3]), modes: [value], returns_unit: false };
    }
    if (name == "null-tested-against-an-outside-null") {
        // reuse-past-a-join-null-first with a second phi in the token's
        // block, a fresh box or the outside arm's null, released only on
        // the edge where it is not null.
        let b0: ssa.SBlock = block(0, [], [param(0), param(1)], brif(1, 1, 5));
        let b1: ssa.SBlock = block(1, [0], [call(2, "__fern_rc_is_unique", [0]), const_int(3, 0)], brif(2, 2, 3));
        let b2: ssa.SBlock = block(2, [1], [fresh_box(19)], br(4));
        let b3: ssa.SBlock = block(3, [1], [], br(4));
        let b4: ssa.SBlock = block(4, [2, 3], [inst(ssa.PhiIns, 4, [0, 3], 0, ""), inst(ssa.PhiIns, 20, [19, 3], 0, ""), counted_load(5, 0, 8), inst(ssa.BinaryIns, 6, [4, 3], 0, "eq")], brif(6, 6, 7));
        let b6: ssa.SBlock = block(6, [4], [call(7, "__fern_rc_inc", [5])], br(7));
        let b7: ssa.SBlock = block(7, [4, 6], [inst(ssa.BinaryIns, 8, [4, 3], 0, "ne")], brif(8, 8, 9));
        let b8: ssa.SBlock = block(8, [7], [], br(10));
        let b9: ssa.SBlock = block(9, [7], [call(9, "__sem_release_T", [0]), const_int(10, 0)], br(10));
        let b10: ssa.SBlock = block(10, [8, 9], [inst(ssa.PhiIns, 11, [0, 10], 0, ""), call(12, "take", [5]), inst(ssa.BinaryIns, 21, [20, 3], 0, "eq")], brif(21, 13, 14));
        let b13: ssa.SBlock = block(13, [10], [], br(12));
        let b14: ssa.SBlock = block(14, [10], [call(22, "__fern_rc_dec", [20])], br(12));
        let b5: ssa.SBlock = block(5, [0], [call(13, "__fern_rc_dec", [0]), const_int(14, 0)], br(12));
        let b12: ssa.SBlock = block(12, [5, 13, 14], [inst(ssa.PhiIns, 15, [14, 11, 11], 0, ""), const_int(16, 2), call(17, "__fern_alloc_reuse", [15, 16]), fresh_box(18), store(17, 8, 18)], ret(17));
        return Case { f: func(2, 23, [b0, b1, b2, b3, b4, b6, b7, b8, b9, b10, b13, b14, b5, b12]), modes: [counted, value], returns_unit: true };
    }
    if (name == "scalar-lanes-return-owned-primary") {
        let b = block(0, [], [param(0), const_int(1, 7), inst(ssa.FlatOpIns, 2, [1], 3, "ret_word")], ret(0));
        return Case { f: func(1, 3, [b]), modes: [passing.Counted], returns_unit: true };
    }
    if (name == "scalar-lanes-leaked-primary") {
        let b = block(0, [], [param(0), const_int(1, 7), inst(ssa.FlatOpIns, 2, [1], 3, "ret_word")], ret(1));
        return Case { f: func(1, 3, [b]), modes: [passing.Counted], returns_unit: false };
    }
    if (name == "scalar-lanes-call-owned-primary") {
        let b = block(0, [], [call(0, "case", []), inst(ssa.FlatOpIns, 1, [], 1, "call_word")], ret(0));
        return Case { f: func(0, 2, [b]), modes: [], returns_unit: true };
    }
    if (name == "scalar-lanes-call-primary-leaked") {
        let b = block(0, [], [call(0, "primary", []), inst(ssa.FlatOpIns, 1, [], 1, "call_word"), const_int(2, 0)], ret(2));
        return Case { f: func(0, 3, [b]), modes: [], returns_unit: false };
    }
    if (name == "scalar-lanes-call-primary-released") {
        let b = block(0, [], [call(0, "primary", []), inst(ssa.FlatOpIns, 1, [], 1, "call_word"), call(2, "__fern_rc_dec", [0]), const_int(3, 0)], ret(3));
        return Case { f: func(0, 4, [b]), modes: [], returns_unit: false };
    }
    if (name == "scalar-lane-word-freed") {
        // A word of a result that holds no unit is a raw word, as a scalar
        // result is.
        let b = block(0, [], [call(0, "primary", []), inst(ssa.FlatOpIns, 1, [], 1, "call_word"), const_int(2, 8), inst(ssa.FlatOpIns, 3, [1, 2], 0, "free"), call(4, "__fern_rc_dec", [0]), const_int(5, 0)], ret(5));
        return Case { f: func(0, 6, [b]), modes: [], returns_unit: false };
    }
    if (name == "pair-word-with-no-unit-freed") {
        let b = block(0, [], [call(0, "take", []), inst(ssa.FlatOpIns, 1, [], 0, "call_word"), const_int(2, 8), inst(ssa.FlatOpIns, 3, [1, 2], 0, "free"), const_int(4, 0)], ret(4));
        return Case { f: func(0, 5, [b]), modes: [], returns_unit: false };
    }
    if (name == "area-word-with-no-unit-freed") {
        let b = block(0, [], [param(0), inst(ssa.FlatOpIns, 1, [0], 0, "area_get"), const_int(2, 8), inst(ssa.FlatOpIns, 3, [1, 2], 0, "free"), const_int(4, 0)], ret(4));
        return Case { f: func(1, 5, [b]), modes: [passing.Value], returns_unit: false };
    }
    if (name == "op-result-with-no-unit-freed") {
        let b = block(0, [], [inst(ssa.FlatOpIns, 0, [], 0, "now"), const_int(1, 8), inst(ssa.FlatOpIns, 2, [0, 1], 0, "free"), const_int(3, 0)], ret(3));
        return Case { f: func(0, 4, [b]), modes: [], returns_unit: false };
    }
    if (name == "mixed-lanes-primary-tag") {
        let b = block(0, [], [call(0, "mixed", []), inst(ssa.FlatOpIns, 1, [], 1, "call_word"), inst(ssa.FlatOpIns, 2, [], 0, "call_word"), call(3, "__fern_rc_dec", [2]), const_int(4, 0)], ret(4));
        return Case { f: func(0, 5, [b]), modes: [], returns_unit: false };
    }
    if (name == "exit-ends-the-path") {
        // An inlined body that exits leaves a zero result that the dead
        // code after the exit takes apart.
        let b0 = block(0, [], [param(0), const_int(1, 1)], brif(1, 1, 2));
        let b1 = block(1, [0], [const_int(2, 3), inst(ssa.RtCallIns, 3, [2], 0, "exit"), const_int(4, 0), counted_load(5, 4, 8), call(6, "__fern_rc_dec", [5])], br(3));
        let b2 = block(2, [0], [call(7, "__fern_rc_dec", [0])], br(3));
        let b3 = block(3, [1, 2], [const_int(8, 0)], ret(8));
        return Case { f: func(1, 9, [b0, b1, b2, b3]), modes: [counted], returns_unit: false };
    }
    if (name == "unit-held-into-an-exit") {
        let b0 = block(0, [], [param(0), const_int(1, 1)], brif(1, 1, 2));
        let b1 = block(1, [0], [const_int(2, 3)], br(3));
        let b3 = block(3, [1], [inst(ssa.RtCallIns, 3, [2], 0, "exit"), const_int(4, 0)], ret(4));
        let b2 = block(2, [0], [call(5, "__fern_rc_dec", [0]), const_int(6, 0)], ret(6));
        return Case { f: func(1, 7, [b0, b1, b3, b2]), modes: [counted], returns_unit: false };
    }
    if (name == "borrow-released-before-an-exit") {
        let insts: ssa.SInst[] = [param(0), call(1, "__fern_rc_dec", [0]), const_int(2, 1), inst(ssa.RtCallIns, 3, [2], 0, "exit"), const_int(4, 0)];
        return Case { f: one_block(1, 5, insts, ret(4)), modes: [borrow], returns_unit: false };
    }
    if (name == "undecided-release-before-an-exit") {
        // One arm retains the load and the other does not. No value dies on a
        // path to exit, so the release itself is unproved.
        let b0 = block(0, [], [param(0), param(1), counted_load(2, 0, 8)], brif(1, 1, 2));
        let b1 = block(1, [0], [call(3, "__fern_rc_inc", [2])], br(2));
        let b2 = block(2, [0, 1], [call(4, "__fern_rc_dec", [2]), const_int(5, 1), inst(ssa.RtCallIns, 6, [5], 0, "exit"), const_int(7, 0)], ret(7));
        return Case { f: func(2, 8, [b0, b1, b2]), modes: [borrow, value], returns_unit: false };
    }
    if (name == "frame-view-kept") {
        // A view of a borrowed string in the frame, with no release.
        let insts: ssa.SInst[] = [param(0), inst(ssa.StrViewIns, 1, [0], 1, ""), const_int(2, 0)];
        return Case { f: one_block(1, 3, insts, ret(2)), modes: [borrow], returns_unit: false };
    }
    if (name == "loop-phi-borrows-a-held-box" || name == "loop-phi-borrows-a-box-never-released" || name == "loop-phi-released-with-its-box") {
        // The phi walks from the box to its children. Nothing spends the
        // phi in the first two cases, so the box keeps its unit.
        let b0 = block(0, [], [param(0), fresh_box(1)], br(1));
        let b1 = block(1, [0, 2], [inst(ssa.PhiIns, 2, [1, 3], 0, "")], brif(0, 2, 3));
        let b2 = block(2, [1], [counted_load(3, 2, 8)], br(1));
        let end: ssa.SInst[] = [];
        if (name == "loop-phi-released-with-its-box") {
            end = end.append(call(6, "__fern_rc_dec", [2]));
        }
        if (name != "loop-phi-borrows-a-box-never-released") {
            end = end.append(call(4, "__fern_rc_dec", [1]));
        }
        let b3 = block(3, [1], end.append(const_int(5, 0)), ret(5));
        return Case { f: func(1, 7, [b0, b1, b2, b3]), modes: [value], returns_unit: false };
    }
    if (name == "unknown-contract-returns-a-phi-of-a-fresh-box") {
        // The driver certifies this case with no contract for the function.
        // The return can still take the unit of the phi.
        let b0 = block(0, [], [param(0), const_int(1, 0)], brif(0, 1, 2));
        let b1 = block(1, [0], [fresh_box(2)], br(3));
        let b2 = block(2, [0], [], br(3));
        let b3 = block(3, [1, 2], [inst(ssa.PhiIns, 3, [2, 1], 0, "")], ret(3));
        return Case { f: func(1, 4, [b0, b1, b2, b3]), modes: [value], returns_unit: false };
    }
    if (name == "concat-result-is-its-operand" || name == "concat-new-box-keeps-the-operand") {
        // v5 is v0 grown in place, or a new array that leaves v0 its unit.
        let release: ssa.SInst[] = [call(7, "__fern_rc_dec", [0])];
        if (name == "concat-new-box-keeps-the-operand") { release = []; }
        let b0: ssa.SBlock = block(0, [], [param(0), const_int(2, 8), const_int(3, 1), const_int(4, 0), inst(ssa.CallIns, 5, [2, 3, 4, 0], 1, "__fern_arr_concat"), inst(ssa.BinaryIns, 6, [5, 0], 64, "ne")], brif(6, 1, 2));
        let b1: ssa.SBlock = block(1, [0], release, br(2));
        let b2: ssa.SBlock = block(2, [0, 1], [], ret(5));
        return Case { f: func(1, 8, [b0, b1, b2]), modes: [passing.Counted], returns_unit: true };
    }
    if (name == "push-onto-a-borrow-tested-back" || name == "push-onto-a-borrow-released-as-its-own") {
        // v2 is the borrowed v0 grown in place, or a new array.
        let fix: ssa.SInst[] = [call(4, "__fern_rc_inc", [2])];
        if (name == "push-onto-a-borrow-released-as-its-own") { fix = [call(4, "__fern_rc_dec", [2])]; }
        let b0: ssa.SBlock = block(0, [], [param(0), const_int(1, 7), inst(ssa.RtCallIns, 2, [0, 1], 0, "arr_push_u32"), inst(ssa.BinaryIns, 3, [2, 0], 64, "eq")], brif(3, 1, 2));
        let b1: ssa.SBlock = block(1, [0], fix, br(2));
        let b2: ssa.SBlock = block(2, [0, 1], [], ret(2));
        return Case { f: func(1, 5, [b0, b1, b2]), modes: [passing.Borrow], returns_unit: true };
    }
    if (name == "push-on-the-shared-arm" || name == "push-on-the-shared-arm-keeps-the-retain") {
        // The arm where v0 has another holder copies it.
        let shared: ssa.SInst[] = [inst(ssa.RtCallIns, 5, [0, 1], 0, "arr_push_u32"), call(6, "__fern_rc_dec", [0])];
        if (name == "push-on-the-shared-arm-keeps-the-retain") { shared = [inst(ssa.RtCallIns, 5, [0, 1], 0, "arr_push_u32")]; }
        let b0: ssa.SBlock = block(0, [], [param(0), const_int(1, 7), call(2, "__fern_rc_inc", [0]), call(3, "__fern_rc_is_unique", [0])], brif(3, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [inst(ssa.RtCallIns, 4, [0, 1], 0, "arr_push_owned_u32")], br(3));
        let b2: ssa.SBlock = block(2, [0], shared, br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 7, [4, 5], 0, "")], ret(7));
        return Case { f: func(1, 8, [b0, b1, b2, b3]), modes: [passing.Borrow], returns_unit: true };
    }
    if (name == "call-result-is-the-borrow" || name == "call-result-is-the-borrow-released") {
        // v1 holds a unit, and it may be the borrowed v0 retained by the callee.
        let back: ssa.SInst[] = [call(5, "__fern_rc_inc", [1])];
        if (name == "call-result-is-the-borrow-released") { back = [call(5, "__fern_rc_dec", [1])]; }
        let b0: ssa.SBlock = block(0, [], [param(0), call(1, "primary", [0]), inst(ssa.BinaryIns, 2, [1, 0], 64, "eq")], brif(2, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [call(3, "__fern_rc_dec", [1])], br(2));
        let b2: ssa.SBlock = block(2, [0, 1], [inst(ssa.BinaryIns, 4, [1, 0], 64, "eq")], brif(4, 3, 4));
        let b3: ssa.SBlock = block(3, [2], back, br(4));
        let b4: ssa.SBlock = block(4, [2, 3], [], ret(1));
        return Case { f: func(1, 6, [b0, b1, b2, b3, b4]), modes: [passing.Borrow], returns_unit: true };
    }
    if (name == "indirect-call-takes-its-operand") {
        // Operand 0 of the call through v1 hands its unit to the callee.
        let b0: ssa.SBlock = block(0, [], [fresh_box(0), const_int(1, 0), inst(ssa.CallIndIns, 2, [1, 0], 0, "1"), const_int(3, 0)], ret(3));
        return Case { f: func(0, 4, [b0]), modes: [], returns_unit: false };
    }
    if (name == "indirect-call-reads-a-phi" || name == "indirect-call-takes-a-phi") {
        // v5 is the fresh box v2 or a borrowed field of it. A call that only
        // reads v5 leaves the unit with v2.
        let units = if (name == "indirect-call-takes-a-phi") { "1" } else { "0" };
        let b0: ssa.SBlock = block(0, [], [param(0), param(1), fresh_box(2)], brif(1, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [counted_load(3, 2, 8)], br(3));
        let b2: ssa.SBlock = block(2, [0], [], br(3));
        let b3: ssa.SBlock = block(3, [1, 2], [inst(ssa.PhiIns, 5, [3, 2], 0, ""), inst(ssa.CallIndIns, 4, [0, 5], 0, units), call(6, "__fern_rc_dec", [2]), const_int(7, 0)], ret(7));
        return Case { f: func(2, 8, [b0, b1, b2, b3]), modes: [borrow, passing.Value], returns_unit: false };
    }
    if (name == "indirect-call-result-released" || name == "indirect-call-result-leaked") {
        // The result of the call through v0 holds a unit (ir.call_units_result).
        let release: ssa.SInst[] = [call(2, "__fern_rc_dec", [1])];
        if (name == "indirect-call-result-leaked") { release = []; }
        let insts: ssa.SInst[] = [const_int(0, 0), inst(ssa.CallIndIns, 1, [0], 0, "268435456")];
        for x in release { insts = insts.append(x); }
        let b0: ssa.SBlock = block(0, [], insts.append(const_int(3, 0)), ret(3));
        return Case { f: func(0, 4, [b0]), modes: [], returns_unit: false };
    }
    if (name == "slot-call-takes-its-operand") {
        // ssa.slot_calls keeps the contract of the call after "slot:".
        let b0: ssa.SBlock = block(0, [], [fresh_box(0), const_int(1, 0), inst(ssa.CallIndIns, 2, [1, 0], 0, "slot:1"), const_int(3, 0)], ret(3));
        return Case { f: func(0, 4, [b0]), modes: [], returns_unit: false };
    }
    if (name == "indirect-call-rewritten-by-a-pass") {
        // A slot call with no contract after "slot" leaves its operand and its result unproved.
        let b0: ssa.SBlock = block(0, [], [param(0), const_int(1, 0), inst(ssa.CallIndIns, 2, [1, 1, 0], 0, "slot"), const_int(3, 0)], ret(3));
        return Case { f: func(1, 4, [b0]), modes: [passing.Counted], returns_unit: false };
    }
    if (name == "indirect-call-with-no-contract") {
        // A raw call names no contract, so its result is unproved.
        let b0: ssa.SBlock = block(0, [], [const_int(0, 0), inst(ssa.CallIndIns, 1, [0], 0, ""), call(2, "__fern_rc_dec", [1]), const_int(3, 0)], ret(3));
        return Case { f: func(0, 4, [b0]), modes: [], returns_unit: false };
    }
    if (name == "unknown-callee-refused") {
        return Case { f: one_block(0, 3, [fresh_box(0), call(1, "mystery", [0]), const_int(2, 0)], ret(2)), modes: [], returns_unit: false };
    }
    if (name == "unknown-generated-callee-refused") {
        // A name that starts with "__" and matches no generated prefix has no signature either.
        return Case { f: one_block(0, 3, [fresh_box(0), call(1, "__sem_mystery", [0]), const_int(2, 0)], ret(2)), modes: [], returns_unit: false };
    }
    if (name == "send-helper-result-leaked") {
        // A send helper returns a fresh copy, so the caller owns its result.
        return Case { f: one_block(0, 2, [call(0, "__sem_send_T", []), const_int(1, 0)], ret(1)), modes: [], returns_unit: false };
    }
    if (name == "send-table-leaked" || name == "send-table-released") {
        // The caller owns the table of copied boxes until __sem_seen_free takes it.
        let insts: ssa.SInst[] = [param(0), call(1, "__sem_seen_new", []), call(2, "__sem_sendpart_T", [0, 1]), call(3, "__sem_release_T", [2])];
        if (name == "send-table-released") { insts = insts.append(call(4, "__sem_seen_free", [1])); }
        return Case { f: func(1, 6, [block(0, [], insts.append(const_int(5, 0)), ret(5))]), modes: [passing.Borrow], returns_unit: false };
    }
    if (name == "null-tested-against-an-i64-zero") {
        // A 64-bit zero is a constant whose text is its value.
        let b0: ssa.SBlock = block(0, [], [call(0, "__fern_str_own", []), inst(ssa.ConstI64Ins, 1, [], 64, "0"), inst(ssa.BinaryIns, 2, [0, 1], 64, "ne")], brif(2, 1, 2));
        let b1: ssa.SBlock = block(1, [0], [call(3, "__fern_rc_dec", [0])], br(2));
        let b2: ssa.SBlock = block(2, [0, 1], [const_int(4, 0)], ret(4));
        return Case { f: func(0, 5, [b0, b1, b2]), modes: [], returns_unit: false };
    }
    if (name == "leak-in-an-endless-loop") {
        let b0 = block(0, [], [], br(1));
        let b1 = block(1, [0, 1], [fresh_box(0)], br(1));
        return Case { f: func(0, 1, [b0, b1]), modes: [], returns_unit: false };
    }
    if (name == "kept-before-an-endless-loop") {
        // Nothing comes after the loop, so nothing has to release v0.
        let b0 = block(0, [], [fresh_box(0)], br(1));
        let b1 = block(1, [0, 1], [], br(1));
        return Case { f: func(0, 1, [b0, b1]), modes: [], returns_unit: false };
    }
    if (name == "leak-before-a-loop-in-an-endless-loop") {
        // Each turn of the outer loop makes a box, and the inner loop ends.
        let b0 = block(0, [], [param(0)], br(1));
        let b1 = block(1, [0, 2], [fresh_box(1)], br(2));
        let b2 = block(2, [1, 2], [], brif(0, 1, 2));
        return Case { f: func(1, 2, [b0, b1, b2]), modes: [value], returns_unit: false };
    }
    eprint("rccertify_cases: no case named " + name);
    exit(2);
    return Case { f: one_block(0, 0, [], ret(0 - 1)), modes: [], returns_unit: false };
}

function main(): i32 {
    let av: string[] = process.arguments();
    let c: Case = pick(av[1]);
    // pair1, pair3 and pair7 return a variant in two words whose payload is
    // a reference under tag 0, under tags 0 and 1, and under every tag of
    // 0..2.
    let abis: rccertify.Abis = rccertify.abis_of(["case", "pair1", "pair3", "pair7", "take", "primary", "mixed", "look"], [c.modes, [], [], [], [passing.Counted], [], [], [passing.Borrow]], [c.returns_unit, false, false, false, false, true, true, false], [false, false, false, false, false, false, false, false], [0, 1, 3, 7, 0, -2, -1, 0], [[0, 0], [0, 0], [0, 0], [0, 0], [0, 0], [0, 0], [0, 0], [0, 0]], [false, false, false, false, false, false, false, false]);
    // A case's call_word names op 0, the first pair word, or op 1, the
    // first slot's lane.
    let irops: ir.Op[] = [ir.op_call_pair_word(0), ir.op_call_scalar_word(0), ir.op_ret_pair_word(0), ir.op_ret_scalar_word(0)];
    let ops: rcsigs.OpTable = rcsigs.op_table();
    let own_abi = if (av[1] == "unknown-contract-returns-a-phi-of-a-fresh-box") { abis.lookup("no such function") } else if (av[1].starts_with("children-slot-")) { abis.lookup(rcsigs.children_drop_prefix() + "case") } else { abis.lookup("case") };
    let r: rccertify.Report = rccertify.certify(c.f, irops, own_abi, abis, rcsigs.table(), ops);
    for x in r.findings {
        print(rccertify.render("case", x));
    }
    if (r.failed != "") {
        print("case: cannot be certified: " + r.failed);
    }
    let at: string = "";
    for v in r.unproved_at {
        at = at + " at=v" + util.i32_to_string(v);
    }
    print("findings=" + util.i32_to_string(r.findings.len()) + " tracked=" + util.i32_to_string(r.tracked) + at + " unproved=" + util.i32_to_string(r.unproved));
    return 0;
}
`
}

// The end of the first finding of a case: the reason a value was spent.
var spendReasons = map[string]string{
	"double-release":        "in b0: released by __fern_rc_dec",
	"stored-without-retain": "in b0: stored into a box",
}

func TestSelfHostRcCertifyCases(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := copySelfHostTree(t)
	if err := os.WriteFile(filepath.Join(dir, "rccertify_cases.fern"), []byte(rccertifyCasesSource()), 0o644); err != nil {
		t.Fatal(err)
	}
	driver := buildSelfHostBin(t, gcc, dir, "rccertify_cases.fern", "rccertify-driver")
	cases := []struct {
		name     string
		want     []string
		unproved int
	}{
		{"scalar-lanes-call-primary-leaked", []string{"leaked at return of v0"}, 0},
		{"scalar-lanes-call-primary-released", nil, 0},
		{"scalar-lane-word-freed", nil, 0},
		{"pair-word-with-no-unit-freed", nil, 0},
		{"area-word-with-no-unit-freed", nil, 0},
		{"op-result-with-no-unit-freed", []string{"spent a word nothing counts of v0"}, 0},
		{"mixed-lanes-primary-tag", nil, 0},
		{"scalar-lanes-return-owned-primary", nil, 0},
		{"scalar-lanes-leaked-primary", []string{"leaked at return of v0"}, 0},
		{"scalar-lanes-call-owned-primary", nil, 0},
		{"balanced", nil, 0},
		{"children-slot-read-twice-released-once", nil, 0},
		{"children-slot-released-twice", []string{"spent without a unit of v1"}, 0},
		{"children-slot-read-again-after-a-store", nil, 0},
		{"leak", []string{"leaked at return of v0"}, 0},
		{"sparse-leak", []string{"leaked at return of v256"}, 0},
		{"sparse-unused-terminator-field", nil, 0},
		{"sparse-counted-param", []string{"leaked at return of v0"}, 0},
		{"sparse-token", []string{"spent without a unit of v268"}, 0},
		{"sparse-null-phi", nil, 0},
		{"sparse-loop-leak", []string{"leaked where it dies of v259"}, 0},
		{"double-release", []string{"spent without a unit of v0"}, 0},
		{"fresh-returned", nil, 0},
		{"borrowed-param-released", []string{"spent without a unit of v0"}, 0},
		{"counted-param-returned", nil, 0},
		{"counted-param-kept", []string{"leaked at return of v0"}, 0},
		{"read-after-release", []string{"read after its last release of v0"}, 0},
		{"read-before-release", nil, 0},
		{"read-at-a-distance-after-release", []string{"read after its last release of v1"}, 0},
		{"read-at-a-distance-before-release", nil, 0},
		{"copy-at-a-distance-after-release", []string{"read after its last release of v1"}, 0},
		{"lent-after-release", []string{"read after its last release of v0"}, 0},
		{"read-after-release-of-a-shared-box", nil, 0},
		{"read-through-a-phi-after-release", []string{"read after its last release of v1"}, 0},
		{"read-through-a-phi-before-release", nil, 0},
		{"release-before-a-read-through-a-phi", []string{"read after its last release of v1"}, 0},
		{"taken-part-read-after-release", []string{"read after its last release of v4"}, 0},
		{"taken-part-read-before-release", nil, 0},
		{"retained-into-box", nil, 0},
		{"stored-without-retain", []string{"spent without a unit of v0"}, 0},
		{"address-into-a-borrow-stored", nil, 0},
		{"address-into-a-released-box-stored", nil, 0},
		{"unique-child-released", nil, 0},
		{"unique-child-two-tested-edges", nil, 0},
		{"unique-child-one-untested-edge", []string{"spent without a unit of v2"}, 0},
		{"shared-child-released", []string{"spent without a unit of v1"}, 0},
		{"shell-slot-read-twice", nil, 0},
		{"shell-payload-kept", []string{"of v1"}, 0},
		{"shell-slot-read-through-a-reused-parent-phi", nil, 0},
		{"reused-parent-phi-keeps-its-payload", []string{"of v12"}, 0},
		{"shell-slot-read-again-through-a-carrying-phi", nil, 0},
		{"null-guarded-release", nil, 0},
		{"take-from-a-dominating-load", nil, 0},
		{"take-for-the-load-read-after", nil, 0},
		{"take-after-a-retained-spend", nil, 0},
		{"null-overwrites-a-released-slot", nil, 0},
		{"released-on-one-arm", []string{"leaked where it dies of v1"}, 0},
		{"retained-on-one-arm-released-on-another", nil, 0},
		{"element-taken-through-a-second-constant", nil, 0},
		{"element-taken-through-a-second-constant-other-slot", nil, 1},
		{"push-onto-a-field-clears-its-slot", nil, 0},
		{"push-onto-a-field-keeps-its-slot", nil, 1},
		{"retained-on-one-arm-released-on-the-other-side", []string{"leaked where it dies of v0", "spent without a unit of v0"}, 0},
		{"literal-phi-released", nil, 0},
		{"literal-phi-returned", nil, 0},
		{"literal-phi-leaked", []string{"leaked where it dies of v2"}, 0},
		{"literal-phi-released-twice", []string{"spent without a unit of v4"}, 0},
		{"literal-phi-of-literals-returned", nil, 0},
		{"literal-phi-of-literals-leaked", []string{"leaked where it dies of v2"}, 0},
		{"literal-zero-and-box-phi-released", nil, 0},
		{"literal-zero-and-box-phi-leaked", []string{"leaked where it dies of v2"}, 0},
		{"token-of-a-literal-or-fresh-box-released", nil, 0},
		{"token-of-a-literal-or-fresh-box-leaked", []string{"leaked"}, 0},
		{"borrow-phi-released", nil, 1},
		{"resumed-frame-refused", []string{"cannot be certified: resumes from a task frame, which the certifier does not model"}, 0},
		{"pair-word-released-on-each-payload-tag", nil, 0},
		{"pair-word-unreleased-on-a-payload-tag", []string{"leaked where it dies of v1"}, 0},
		{"pair-lane-holds-no-unit", nil, 0},
		{"token-retain-under-test-consumed-after-join", []string{"spent without a unit of v4"}, 0},
		{"token-retain-under-test-released-under-test", nil, 0},
		{"derived-token-test-skips-the-shell", nil, 0},
		{"two-names-take-a-field-of-one-box", nil, 0},
		{"two-names-take-a-field-of-one-box-unretained", []string{"spent without a unit of v1", "spent without a unit of v1", "spent without a unit of v7"}, 0},
		{"two-names-take-a-field-of-one-box-read-unretained", []string{"spent without a unit of v7"}, 0},
		{"reuse-through-a-carried-token-writes-the-slot", nil, 1},
		{"token-reuse-writes-the-slot-read", nil, 0},
		{"token-reuse-takes-a-slot-of-the-reused-box", nil, 0},
		{"token-reuse-nulls-the-slot-read", []string{"spent without a unit of v4"}, 0},
		{"token-reuse-puts-back-and-stores-elsewhere", nil, 0},
		{"token-reuse-puts-back-and-stores-elsewhere-unretained", []string{"spent without a unit of v4"}, 0},
		{"reuse-through-a-phi-of-two-tokens", nil, 0},
		{"reuse-through-a-phi-of-two-tokens-leaked", []string{"leaked where it dies of v0"}, 0},
		{"token-reuse-through-a-phi-an-outside-arm-nulls", nil, 0},
		{"reuse-of-a-loop-box-through-its-token", nil, 0},
		{"pair-word-settled-past-its-token-test", nil, 0},
		{"loop-box-copied-under-its-null-token", nil, 0},
		{"loop-reuses-its-carried-box", nil, 0},
		{"unique-test-of-a-literal-phi-feeds-a-reuse", nil, 0},
		{"unique-test-of-a-literal-phi-feeds-a-reuse-unreleased", []string{"leaked where it dies of v5"}, 0},
		{"loop-updates-a-literal-record-in-two-arms", nil, 0},
		{"loop-updates-a-literal-record-in-two-arms-unreleased", []string{"leaked where it dies of v2"}, 0},
		{"loop-takes-a-field-under-each-arms-token", nil, 0},
		{"loop-takes-a-field-under-each-arms-token-unretained", nil, 1},
		{"concat-onto-its-parameter", nil, 0},
		{"concat-onto-its-parameter-unreleased", []string{"leaked where it dies of v5"}, 0},
		{"loop-pushes-onto-its-parameter", nil, 0},
		{"loop-pushes-onto-its-parameter-unretained", nil, 1},
		{"push-joins-its-parameter", nil, 0},
		{"push-joins-its-parameter-unretained", nil, 1},
		{"loop-reuses-its-carried-box-leaked", []string{"leaked where it dies of v2"}, 0},
		{"loop-reuses-its-carried-box-released-twice", []string{"spent without a unit of v2"}, 0},
		{"token-box-copied-before-its-test", nil, 0},
		{"reuse-past-a-join-null-first", nil, 0},
		{"null-tested-against-an-outside-null", nil, 0},
		{"leak-in-a-loop-body", []string{"leaked where it dies of v1"}, 0},
		{"exit-ends-the-path", nil, 0},
		{"unit-held-into-an-exit", nil, 0},
		{"borrow-released-before-an-exit", []string{"spent without a unit of v0"}, 0},
		{"undecided-release-before-an-exit", nil, 1},
		{"leak-in-an-endless-loop", []string{"leaked where it dies of v0"}, 0},
		{"kept-before-an-endless-loop", nil, 0},
		{"leak-before-a-loop-in-an-endless-loop", []string{"leaked where it dies of v1"}, 0},
		{"null-tested-against-an-i64-zero", nil, 0},
		{"concat-result-is-its-operand", nil, 0},
		{"concat-new-box-keeps-the-operand", []string{"leaked where it dies of v0"}, 0},
		{"push-onto-a-borrow-tested-back", nil, 0},
		{"push-onto-a-borrow-released-as-its-own", []string{"spent without a unit of v2"}, 1},
		{"push-on-the-shared-arm", nil, 0},
		{"push-on-the-shared-arm-keeps-the-retain", []string{"of v0"}, 0},
		{"call-result-is-the-borrow", nil, 0},
		{"call-result-is-the-borrow-released", []string{"spent without a unit of v1"}, 1},
		{"indirect-call-takes-its-operand", nil, 0},
		{"indirect-call-reads-a-phi", nil, 0},
		{"indirect-call-takes-a-phi", nil, 2},
		{"indirect-call-result-released", nil, 0},
		{"indirect-call-result-leaked", []string{"leaked at return of v1"}, 0},
		{"indirect-call-with-no-contract", nil, 1},
		{"slot-call-takes-its-operand", nil, 0},
		{"indirect-call-rewritten-by-a-pass", nil, 2},
		{"unknown-callee-refused", []string{"cannot be certified: calls mystery, which has no rc signature and no ABI"}, 0},
		{"unknown-generated-callee-refused", []string{"cannot be certified: calls __sem_mystery, which has no rc signature and no ABI"}, 0},
		{"send-helper-result-leaked", []string{"leaked at return of v0"}, 0},
		{"send-table-leaked", []string{"of v1"}, 0},
		{"send-table-released", nil, 0},
		{"unknown-contract-returns-a-phi-of-a-fresh-box", nil, 1},
		{"loop-phi-borrows-a-held-box", nil, 0},
		{"loop-phi-borrows-a-box-never-released", []string{"of v1"}, 0},
		{"loop-phi-released-with-its-box", []string{"spent without a unit of v1"}, 1},
		{"frame-view-kept", nil, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runX86_64Bin(runner, driver, tc.name).CombinedOutput()
			if err != nil {
				t.Fatalf("driver: %v\n%s", err, out)
			}
			text := string(out)
			lines := strings.Split(strings.TrimSpace(text), "\n")
			findings := lines[:len(lines)-1]
			if len(findings) != len(tc.want) {
				t.Fatalf("want %d finding(s) %q, got:\n%s", len(tc.want), tc.want, text)
			}
			for i, want := range tc.want {
				if !strings.Contains(findings[i], want) {
					t.Errorf("finding %d: want %q in %q", i, want, findings[i])
				}
			}
			if want := fmt.Sprintf(" unproved=%d", tc.unproved); !strings.HasSuffix(lines[len(lines)-1], want) {
				t.Errorf("want%s, got %q", want, lines[len(lines)-1])
			}
			if named := strings.Count(lines[len(lines)-1], " at=v"); named != tc.unproved {
				t.Errorf("want the summary to name %d unproved value(s), got %q", tc.unproved, lines[len(lines)-1])
			}
			if tc.name == "borrow-phi-released" && !strings.Contains(lines[len(lines)-1], " at=v4 ") {
				t.Errorf("want the unproved value v4 named, got %q", lines[len(lines)-1])
			}
			// A finding names the call that spent the value, or the place.
			if why, ok := spendReasons[tc.name]; ok && !strings.HasSuffix(findings[0], why) {
				t.Errorf("want the finding to end %q, got %q", why, findings[0])
			}
		})
	}
}

// The address of a box that a program computes does not hold a unit of the box.
func TestSelfHostRcCertifyRawAddress(t *testing.T) {
	cli := buildSelfHostCLI(t)
	program := func(access, last string) string {
		return `@noinline function at(i: i32): i32 { return i * 8; }
function main(): i32 {
  let raw = __alloc_u8(80);
  let q = at(3) as usize;
  unsafe {
    let p = raw as usize + 8 as usize;
    ` + access + `
  }
  return ` + last + `;
}`
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		for name, access := range map[string]string{
			"scalar": "for i in 0..4 { __store_i64(p + at(i) as usize, 5i64); }",
			"vector": "__f32x4_store(p + q, __f32x4_splat(1.0f32));",
			"copy":   "__memcpy(p + q, p, 16);",
		} {
			t.Run(target+"/"+name, func(t *testing.T) {
				src := filepath.Join(t.TempDir(), "main.fern")
				if err := os.WriteFile(src, []byte(program(access, "0")), 0o644); err != nil {
					t.Fatal(err)
				}
				msg, err := cli.compileCmd(target, filepath.Join(t.TempDir(), "out"), src).CombinedOutput()
				if err == nil || !strings.Contains(string(msg), "read after its last release") {
					t.Errorf("an access after the release compiles: %v\n%s", err, msg)
				}
				if msg, code := cli.exitOf(t, program(access, "raw.len() - 80"), target); code != 0 {
					t.Errorf("an access before the release: exit %d\n%s", code, msg)
				}
			})
		}
	}
}
