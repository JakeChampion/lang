package e2ecompiler

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const laneIRDriver = `import "./ir";
import "./irtables";
import "./ircore";
import "./lexer";
import "./parser";
import "./semlower"; import "./platforms";
import "./asmcore";
import "./asm_ir";
import "./asm_arm64_ir";
import "./wasm_ir";
import "./wasmframing";
import "std/process";

// Locals 0..3 hold lane values: a = [3.0, -2.5], b = [1.5, 4.0], the f32x4
// c = [1.5, 1.5, 1.5, -4.0], and a scratch.
function v(k: ir.OpKind): ir.Op { return ir.op_lane(k, 64); }
function v32(k: ir.OpKind): ir.Op { return ir.op_lane(k, 32); }
function f(t: string): ir.Op { return ir.op_const_f64_text(t); }
function f32_elem(): ir.Op { return ir.Op { ...ir.op_arr_get(32), unsigned: true }; }
function a(): ir.Op[] { return [ir.op_load_local(0)]; }
function b(): ir.Op[] { return [ir.op_load_local(1)]; }
function c(): ir.Op[] { return [ir.op_load_local(2)]; }
// check appends: the ops leave an f64; it must equal t or main exits n.
function check(own ops: ir.Op[], expr: ir.Op[], t: string, n: i32): ir.Op[] {
  for o in expr { ops = ops.append(o); }
  return ops.append(f(t)).append(ir.op_float(ir.FneKind)).append(ir.op_if(0)).append(ir.op_const_i32(n)).append(ir.op_return()).append(ir.op_end());
}
// held_check is check with the array in local 9 released on the way out, so
// the emitted-RC certifier finds no unit left held.
function held_check(own ops: ir.Op[], expr: ir.Op[], t: string, n: i32): ir.Op[] {
  for o in expr { ops = ops.append(o); }
  ops = ops.append(f(t)).append(ir.op_float(ir.FneKind)).append(ir.op_if(0));
  ops = ops.append(ir.op_load_local(9)).append(ir.op_call_direct("__fern_rc_dec", 1)).append(ir.op_drop());
  return ops.append(ir.op_const_i32(n)).append(ir.op_return()).append(ir.op_end());
}
function bin(k: ir.OpKind, x: ir.Op[], y: ir.Op[], lane: i32): ir.Op[] {
  let out: ir.Op[] = [];
  for o in x { out = out.append(o); }
  for o in y { out = out.append(o); }
  return out.append(v(k)).append(ir.op_lane_at(ir.VextractKind, 64, lane));
}
function un(k: ir.OpKind, x: ir.Op[], lane: i32): ir.Op[] {
  let out: ir.Op[] = [];
  for o in x { out = out.append(o); }
  return out.append(v(k)).append(ir.op_lane_at(ir.VextractKind, 64, lane));
}
// sel is vselect(a, b, cmp(a, b)) read at lane: a where the compare held.
function sel(cmp: ir.OpKind, lane: i32): ir.Op[] {
  let out: ir.Op[] = [ir.op_load_local(0), ir.op_load_local(1), ir.op_load_local(0), ir.op_load_local(1), v(cmp)];
  return out.append(v(ir.VselectKind)).append(ir.op_lane_at(ir.VextractKind, 64, lane));
}
// logic is vselect(a, b, OP(lt(a, b), gt(a, b))) at lane.
function logic(op: ir.OpKind, lane: i32): ir.Op[] {
  let out: ir.Op[] = [ir.op_load_local(0), ir.op_load_local(1),
    ir.op_load_local(0), ir.op_load_local(1), v(ir.VltKind), ir.op_load_local(0), ir.op_load_local(1), v(ir.VgtKind), v(op)];
  return out.append(v(ir.VselectKind)).append(ir.op_lane_at(ir.VextractKind, 64, lane));
}
function bin32(k: ir.OpKind, y: ir.Op[], lane: i32): ir.Op[] {
  let out: ir.Op[] = [ir.op_load_local(2)];
  for o in y { out = out.append(o); }
  return out.append(v32(k)).append(ir.op_lane_at(ir.VextractKind, 32, lane));
}
function un32(k: ir.OpKind, lane: i32): ir.Op[] {
  return [ir.op_load_local(2), v32(k), ir.op_lane_at(ir.VextractKind, 32, lane)];
}
function splat32(t: string): ir.Op[] { return [f(t), v32(ir.VsplatKind)]; }
// Locals 10 and 11 hold lanes of 8 bits: p is 200 with 7 in lane 3, and q
// is 100 with 250 in lane 3.
function vi(k: ir.OpKind): ir.Op { return ir.op_lane(k, 8); }
// icheck appends: the ops leave an i32; it must equal want or main exits n.
function icheck(own ops: ir.Op[], expr: ir.Op[], want: i32, n: i32): ir.Op[] {
  for o in expr { ops = ops.append(o); }
  return ops.append(ir.op_const_i32(want)).append(ir.op_bin(ir.NeKind, 0, false)).append(ir.op_if(0)).append(ir.op_const_i32(n)).append(ir.op_return()).append(ir.op_end());
}
// ibin is k(x, y) with lane read as an unsigned value.
function ibin(k: ir.OpKind, x: i32, y: i32, lane: i32): ir.Op[] {
  return [ir.op_load_local(x), ir.op_load_local(y), vi(k), ir.op_lane_at(ir.ViextractuKind, 8, lane)];
}
// imask is the mask of the lanes where the compare k(x, y) held.
function imask(k: ir.OpKind, x: i32, y: i32): ir.Op[] {
  return [ir.op_load_local(x), ir.op_load_local(y), vi(k), vi(ir.VibitmaskKind)];
}
// Locals 13 to 16 hold wider lanes. For 16 bits, h is 40000 with 9 in lane
// 5 and k is 30000. For 32 bits, t is 3000000000 with 5 in lane 2 and u is
// 70000.
function wi(k: ir.OpKind, w: i32): ir.Op { return ir.op_lane(k, w); }
// wbin is k(x, y) at the width w, with lane read with its sign.
function wbin(k: ir.OpKind, w: i32, x: i32, y: i32, lane: i32): ir.Op[] {
  return [ir.op_load_local(x), ir.op_load_local(y), wi(k, w), ir.op_lane_at(ir.ViextractsKind, w, lane)];
}
function wmask(k: ir.OpKind, w: i32, x: i32, y: i32): ir.Op[] {
  return [ir.op_load_local(x), ir.op_load_local(y), wi(k, w), wi(ir.VibitmaskKind, w)];
}
// wshift is k(x, count) at the width w, with lane read with its sign.
function wshift(k: ir.OpKind, w: i32, x: i32, count: i32, lane: i32): ir.Op[] {
  return [ir.op_load_local(x), ir.op_const_i32(count), wi(k, w), ir.op_lane_at(ir.ViextractsKind, w, lane)];
}
function wide_checks(own m: ir.Op[]): ir.Op[] {
  m = m.append(ir.op_const_i32(40000)).append(wi(ir.VisplatKind, 16)).append(ir.op_const_i32(9)).append(ir.op_lane_at(ir.VireplaceKind, 16, 5)).append(ir.op_store_local(13));
  m = m.append(ir.op_const_i32(30000)).append(wi(ir.VisplatKind, 16)).append(ir.op_store_local(14));
  m = m.append(ir.op_const_i32(0 - 1294967296)).append(wi(ir.VisplatKind, 32)).append(ir.op_const_i32(5)).append(ir.op_lane_at(ir.VireplaceKind, 32, 2)).append(ir.op_store_local(15));
  m = m.append(ir.op_const_i32(70000)).append(wi(ir.VisplatKind, 32)).append(ir.op_store_local(16));
  // 50..54: lanes of 16 bits.
  m = icheck(m, [ir.op_load_local(13), ir.op_lane_at(ir.ViextractuKind, 16, 0)], 40000, 50);
  m = icheck(m, [ir.op_load_local(13), ir.op_lane_at(ir.ViextractsKind, 16, 7)], 0 - 25536, 50);
  m = icheck(m, [ir.op_load_local(13), ir.op_lane_at(ir.ViextractuKind, 16, 5)], 9, 50);
  m = icheck(m, wbin(ir.ViaddKind, 16, 13, 14, 0), 4464, 51);
  m = icheck(m, wbin(ir.VisubKind, 16, 14, 13, 5), 29991, 51);
  m = icheck(m, wbin(ir.VimulKind, 16, 13, 14, 5), 7856, 51);
  m = icheck(m, wbin(ir.ViadduKind, 16, 13, 14, 0), 0 - 1, 51);
  m = icheck(m, wbin(ir.VisubuKind, 16, 13, 14, 5), 0, 51);
  m = icheck(m, wbin(ir.ViaddsKind, 16, 14, 14, 0), 32767, 51);
  m = icheck(m, wbin(ir.VisubsKind, 16, 13, 14, 0), 0 - 32768, 51);
  m = icheck(m, wbin(ir.ViminuKind, 16, 13, 14, 0), 30000, 52);
  m = icheck(m, wbin(ir.VimaxuKind, 16, 13, 14, 0), 0 - 25536, 52);
  m = icheck(m, wbin(ir.ViminsKind, 16, 13, 14, 0), 0 - 25536, 52);
  m = icheck(m, wbin(ir.VimaxsKind, 16, 13, 14, 0), 30000, 52);
  m = icheck(m, [ir.op_load_local(13), ir.op_load_local(14), wi(ir.ViavgKind, 16), ir.op_lane_at(ir.ViextractuKind, 16, 0)], 35000, 52);
  m = icheck(m, [ir.op_load_local(13), wi(ir.ViabsKind, 16), ir.op_lane_at(ir.ViextractsKind, 16, 0)], 25536, 52);
  m = icheck(m, [ir.op_load_local(14), wi(ir.VinegKind, 16), ir.op_lane_at(ir.ViextractsKind, 16, 0)], 0 - 30000, 52);
  m = icheck(m, [ir.op_load_local(13), ir.op_const_i32(9), wi(ir.VisplatKind, 16), wi(ir.VieqKind, 16), wi(ir.VibitmaskKind, 16)], 32, 53);
  m = icheck(m, [ir.op_load_local(13), ir.op_const_i32(9), wi(ir.VisplatKind, 16), wi(ir.VineKind, 16), wi(ir.VibitmaskKind, 16)], 223, 53);
  m = icheck(m, wmask(ir.ViltuKind, 16, 13, 14), 32, 53);
  m = icheck(m, wmask(ir.ViltsKind, 16, 13, 14), 255, 53);
  m = icheck(m, wmask(ir.ViltsKind, 16, 14, 13), 0, 53);
  m = icheck(m, wshift(ir.VishlKind, 16, 13, 4, 5), 144, 54);
  m = icheck(m, wshift(ir.VishruKind, 16, 13, 4, 0), 2500, 54);
  m = icheck(m, wshift(ir.VishrsKind, 16, 13, 4, 0), 0 - 1596, 54);
  // 55..59: lanes of 32 bits.
  m = icheck(m, [ir.op_load_local(15), ir.op_lane_at(ir.ViextractsKind, 32, 0)], 0 - 1294967296, 55);
  m = icheck(m, [ir.op_load_local(15), ir.op_lane_at(ir.ViextractuKind, 32, 2)], 5, 55);
  m = icheck(m, wbin(ir.ViaddKind, 32, 15, 16, 2), 70005, 56);
  m = icheck(m, wbin(ir.VisubKind, 32, 16, 15, 2), 69995, 56);
  m = icheck(m, wbin(ir.VimulKind, 32, 15, 16, 2), 350000, 56);
  m = icheck(m, wbin(ir.ViminuKind, 32, 15, 16, 0), 70000, 57);
  m = icheck(m, wbin(ir.VimaxuKind, 32, 15, 16, 0), 0 - 1294967296, 57);
  m = icheck(m, wbin(ir.ViminsKind, 32, 15, 16, 0), 0 - 1294967296, 57);
  m = icheck(m, wbin(ir.VimaxsKind, 32, 15, 16, 0), 70000, 57);
  m = icheck(m, [ir.op_load_local(15), wi(ir.ViabsKind, 32), ir.op_lane_at(ir.ViextractsKind, 32, 0)], 1294967296, 57);
  m = icheck(m, [ir.op_load_local(16), wi(ir.VinegKind, 32), ir.op_lane_at(ir.ViextractsKind, 32, 3)], 0 - 70000, 57);
  m = icheck(m, [ir.op_load_local(15), ir.op_const_i32(5), wi(ir.VisplatKind, 32), wi(ir.VieqKind, 32), wi(ir.VibitmaskKind, 32)], 4, 58);
  m = icheck(m, [ir.op_load_local(15), ir.op_const_i32(5), wi(ir.VisplatKind, 32), wi(ir.VineKind, 32), wi(ir.VibitmaskKind, 32)], 11, 58);
  m = icheck(m, wmask(ir.ViltuKind, 32, 15, 16), 4, 58);
  m = icheck(m, wmask(ir.ViltsKind, 32, 15, 16), 15, 58);
  m = icheck(m, wshift(ir.VishlKind, 32, 15, 4, 2), 80, 59);
  m = icheck(m, wshift(ir.VishruKind, 32, 15, 4, 0), 187500000, 59);
  m = icheck(m, wshift(ir.VishlKind, 16, 13, 20, 5), 144, 59);
  m = icheck(m, wshift(ir.VishruKind, 32, 15, 36, 0), 187500000, 59);
  m = icheck(m, wshift(ir.VishrsKind, 32, 15, 4, 0), 0 - 80935456, 59);
  return long_checks(shape_checks(m));
}
// lcheck appends: the ops leave an i64; it must equal the number of the
// text want or main exits n.
function lcheck(own ops: ir.Op[], expr: ir.Op[], want: string, n: i32): ir.Op[] {
  for o in expr { ops = ops.append(o); }
  return ops.append(ir.op_const_i64_text(want)).append(ir.op_bin(ir.NeKind, 64, false)).append(ir.op_if(0)).append(ir.op_const_i32(n)).append(ir.op_return()).append(ir.op_end());
}
// Locals 17 and 18 hold lanes of 64 bits: r is -5 with 9 in lane 1, and s
// is 9.
function long_checks(own m: ir.Op[]): ir.Op[] {
  m = m.append(ir.op_const_i64_text("-5")).append(wi(ir.VisplatKind, 64)).append(ir.op_const_i64_text("9")).append(ir.op_lane_at(ir.VireplaceKind, 64, 1)).append(ir.op_store_local(17));
  m = m.append(ir.op_const_i64_text("9")).append(wi(ir.VisplatKind, 64)).append(ir.op_store_local(18));
  // 67: the lane reads, which have no sign, and the arithmetic.
  m = lcheck(m, [ir.op_load_local(17), ir.op_lane_at(ir.ViextractsKind, 64, 0)], "-5", 67);
  m = lcheck(m, [ir.op_load_local(17), ir.op_lane_at(ir.ViextractuKind, 64, 1)], "9", 67);
  m = lcheck(m, wbin(ir.ViaddKind, 64, 17, 18, 0), "4", 67);
  m = lcheck(m, wbin(ir.VisubKind, 64, 18, 17, 0), "14", 67);
  m = lcheck(m, [ir.op_load_local(17), wi(ir.VinegKind, 64), ir.op_lane_at(ir.ViextractsKind, 64, 0)], "5", 67);
  // 68: the compares. As a u64, -5 is above 9.
  m = icheck(m, wmask(ir.VieqKind, 64, 17, 18), 2, 68);
  m = icheck(m, wmask(ir.VineKind, 64, 17, 18), 1, 68);
  m = icheck(m, wmask(ir.ViltsKind, 64, 17, 18), 1, 68);
  m = icheck(m, wmask(ir.ViltsKind, 64, 18, 17), 0, 68);
  m = icheck(m, wmask(ir.ViltuKind, 64, 17, 18), 0, 68);
  m = icheck(m, wmask(ir.ViltuKind, 64, 18, 17), 1, 68);
  m = icheck(m, [ir.op_load_local(17), wi(ir.VibitmaskKind, 64)], 1, 68);
  // 69: the shifts, with a count modulo 64.
  m = lcheck(m, wshift(ir.VishlKind, 64, 17, 60, 1), "-8070450532247928832", 69);
  m = lcheck(m, wshift(ir.VishruKind, 64, 17, 60, 0), "15", 69);
  m = lcheck(m, wshift(ir.VishrsKind, 64, 17, 1, 0), "-3", 69);
  m = lcheck(m, wshift(ir.VishrsKind, 64, 17, 65, 0), "-3", 69);
  m = lcheck(m, wshift(ir.VishrsKind, 64, 17, 63, 0), "-1", 69);
  m = lcheck(m, wshift(ir.VishrsKind, 64, 17, 63, 1), "0", 69);
  return lcheck(m, wshift(ir.VishrsKind, 64, 17, 0, 0), "-5", 69);
}
// widen is k(x) at the source width w, with a lane of the wide result read
// by the op named read.
function widen(k: ir.OpKind, w: i32, x: i32, read: ir.OpKind, lane: i32): ir.Op[] {
  return [ir.op_load_local(x), wi(k, w), ir.op_lane_at(read, w * 2, lane)];
}
// narrow is k(x, y) at the source width w, with a lane of the narrow result
// read by the op named read.
function narrow(k: ir.OpKind, w: i32, x: i32, y: i32, read: ir.OpKind, lane: i32): ir.Op[] {
  return [ir.op_load_local(x), ir.op_load_local(y), wi(k, w), ir.op_lane_at(read, w / 2, lane)];
}
// swizzle is p with the indexes 3, 0, 16, 3, 255, 3, ... read at lane.
function swizzle(lane: i32): ir.Op[] {
  return [ir.op_load_local(10), ir.op_const_i32(3), vi(ir.VisplatKind), ir.op_const_i32(0), ir.op_lane_at(ir.VireplaceKind, 8, 1), ir.op_const_i32(16), ir.op_lane_at(ir.VireplaceKind, 8, 2),
    ir.op_const_i32(255), ir.op_lane_at(ir.VireplaceKind, 8, 4), vi(ir.ViswizzleKind), ir.op_lane_at(ir.ViextractuKind, 8, lane)];
}
function shape_checks(own m: ir.Op[]): ir.Op[] {
  // 60..61: a lane of 8 bits to a lane of 16 bits. p is 200, which is -56
  // with a sign, and 7 in lane 3.
  m = icheck(m, widen(ir.ViwidenlouKind, 8, 10, ir.ViextractsKind, 0), 200, 60);
  m = icheck(m, widen(ir.ViwidenlouKind, 8, 10, ir.ViextractsKind, 3), 7, 60);
  m = icheck(m, widen(ir.ViwidenlosKind, 8, 10, ir.ViextractsKind, 0), 0 - 56, 60);
  m = icheck(m, widen(ir.ViwidenlosKind, 8, 10, ir.ViextractsKind, 3), 7, 60);
  m = icheck(m, widen(ir.ViwidenhiuKind, 8, 10, ir.ViextractsKind, 7), 200, 61);
  m = icheck(m, widen(ir.ViwidenhisKind, 8, 10, ir.ViextractsKind, 0), 0 - 56, 61);
  // 62..63: a lane of 16 bits to a lane of 32 bits. h is 40000, which is
  // -25536 with a sign, and 9 in lane 5.
  m = icheck(m, widen(ir.ViwidenlouKind, 16, 13, ir.ViextractsKind, 0), 40000, 62);
  m = icheck(m, widen(ir.ViwidenlosKind, 16, 13, ir.ViextractsKind, 3), 0 - 25536, 62);
  m = icheck(m, widen(ir.ViwidenhiuKind, 16, 13, ir.ViextractsKind, 1), 9, 63);
  m = icheck(m, widen(ir.ViwidenhisKind, 16, 13, ir.ViextractsKind, 0), 0 - 25536, 63);
  m = icheck(m, widen(ir.ViwidenhiuKind, 16, 13, ir.ViextractsKind, 3), 40000, 63);
  // 64: two values of 16 bits to one of 8 bits. h has its sign, so it is
  // below each limit, and k is 30000.
  m = icheck(m, narrow(ir.VinarrowsKind, 16, 13, 14, ir.ViextractsKind, 0), 0 - 128, 64);
  m = icheck(m, narrow(ir.VinarrowsKind, 16, 13, 14, ir.ViextractsKind, 5), 9, 64);
  m = icheck(m, narrow(ir.VinarrowsKind, 16, 13, 14, ir.ViextractsKind, 8), 127, 64);
  m = icheck(m, narrow(ir.VinarrowuKind, 16, 13, 14, ir.ViextractuKind, 0), 0, 64);
  m = icheck(m, narrow(ir.VinarrowuKind, 16, 13, 14, ir.ViextractuKind, 5), 9, 64);
  m = icheck(m, narrow(ir.VinarrowuKind, 16, 13, 14, ir.ViextractuKind, 15), 255, 64);
  // 65: two values of 32 bits to one of 16 bits. The result of k(u, t) has
  // the lanes of u first.
  m = icheck(m, narrow(ir.VinarrowsKind, 32, 15, 16, ir.ViextractsKind, 0), 0 - 32768, 65);
  m = icheck(m, narrow(ir.VinarrowsKind, 32, 15, 16, ir.ViextractsKind, 2), 5, 65);
  m = icheck(m, narrow(ir.VinarrowsKind, 32, 15, 16, ir.ViextractsKind, 4), 32767, 65);
  m = icheck(m, narrow(ir.VinarrowuKind, 32, 15, 16, ir.ViextractuKind, 1), 0, 65);
  m = icheck(m, narrow(ir.VinarrowuKind, 32, 16, 15, ir.ViextractuKind, 0), 65535, 65);
  m = icheck(m, narrow(ir.VinarrowuKind, 32, 16, 15, ir.ViextractuKind, 6), 5, 65);
  // 66: an index above 15 gives zero.
  m = icheck(m, swizzle(0), 7, 66);
  m = icheck(m, swizzle(1), 200, 66);
  m = icheck(m, swizzle(2), 0, 66);
  m = icheck(m, swizzle(4), 0, 66);
  return icheck(m, swizzle(15), 7, 66);
}
function int_checks(own m: ir.Op[]): ir.Op[] {
  m = m.append(ir.op_const_i32(200)).append(vi(ir.VisplatKind)).append(ir.op_const_i32(7)).append(ir.op_lane_at(ir.VireplaceKind, 8, 3)).append(ir.op_store_local(10));
  m = m.append(ir.op_const_i32(100)).append(vi(ir.VisplatKind)).append(ir.op_const_i32(250)).append(ir.op_lane_at(ir.VireplaceKind, 8, 3)).append(ir.op_store_local(11));
  // 40: the lane reads of each sign, and a write to the last lanes.
  m = icheck(m, [ir.op_load_local(10), ir.op_lane_at(ir.ViextractuKind, 8, 15)], 200, 40);
  m = icheck(m, [ir.op_load_local(10), ir.op_lane_at(ir.ViextractsKind, 8, 0)], 0 - 56, 40);
  m = icheck(m, [ir.op_load_local(10), ir.op_lane_at(ir.ViextractuKind, 8, 3)], 7, 40);
  m = icheck(m, [ir.op_load_local(10), ir.op_const_i32(77), ir.op_lane_at(ir.VireplaceKind, 8, 12), ir.op_lane_at(ir.ViextractuKind, 8, 12)], 77, 40);
  m = icheck(m, [ir.op_load_local(10), ir.op_const_i32(77), ir.op_lane_at(ir.VireplaceKind, 8, 12), ir.op_lane_at(ir.ViextractuKind, 8, 11)], 200, 40);
  // 41..42: the arithmetic that wraps, and the arithmetic that saturates.
  m = icheck(m, ibin(ir.ViaddKind, 10, 11, 15), 44, 41);
  m = icheck(m, ibin(ir.ViaddKind, 10, 11, 3), 1, 41);
  m = icheck(m, ibin(ir.VisubKind, 10, 11, 3), 13, 41);
  m = icheck(m, ibin(ir.VisubKind, 10, 11, 0), 100, 41);
  m = icheck(m, ibin(ir.ViadduKind, 10, 11, 0), 255, 42);
  m = icheck(m, ibin(ir.ViadduKind, 10, 11, 3), 255, 42);
  m = icheck(m, ibin(ir.VisubuKind, 10, 11, 3), 0, 42);
  m = icheck(m, ibin(ir.VisubuKind, 10, 11, 0), 100, 42);
  m = icheck(m, ibin(ir.ViaddsKind, 10, 10, 0), 144, 42);
  m = icheck(m, ibin(ir.ViaddsKind, 11, 11, 0), 127, 42);
  m = icheck(m, ibin(ir.VisubsKind, 11, 10, 0), 127, 42);
  m = icheck(m, ibin(ir.VisubsKind, 10, 11, 0), 128, 42);
  // 43: the minimum and the maximum of each sign, and the average.
  m = icheck(m, ibin(ir.ViminsKind, 10, 11, 0), 200, 43);
  m = icheck(m, ibin(ir.ViminsKind, 10, 11, 3), 250, 43);
  m = icheck(m, ibin(ir.ViminuKind, 10, 11, 0), 100, 43);
  m = icheck(m, ibin(ir.ViminuKind, 10, 11, 3), 7, 43);
  m = icheck(m, ibin(ir.VimaxsKind, 10, 11, 0), 100, 43);
  m = icheck(m, ibin(ir.VimaxsKind, 10, 11, 3), 7, 43);
  m = icheck(m, ibin(ir.VimaxuKind, 10, 11, 0), 200, 43);
  m = icheck(m, ibin(ir.VimaxuKind, 10, 11, 3), 250, 43);
  m = icheck(m, ibin(ir.ViavgKind, 10, 11, 0), 150, 43);
  m = icheck(m, ibin(ir.ViavgKind, 10, 11, 3), 129, 43);
  // 44: the compares, as the mask of the lanes where each held.
  m = icheck(m, imask(ir.VieqKind, 10, 10), 65535, 44);
  m = icheck(m, imask(ir.VieqKind, 10, 11), 0, 44);
  m = icheck(m, [ir.op_load_local(10), ir.op_const_i32(200), vi(ir.VisplatKind), vi(ir.VieqKind), vi(ir.VibitmaskKind)], 65527, 44);
  m = icheck(m, [ir.op_load_local(10), ir.op_const_i32(200), vi(ir.VisplatKind), vi(ir.VineKind), vi(ir.VibitmaskKind)], 8, 44);
  m = icheck(m, imask(ir.ViltsKind, 10, 11), 65527, 44);
  m = icheck(m, imask(ir.ViltsKind, 11, 10), 8, 44);
  m = icheck(m, imask(ir.ViltuKind, 10, 11), 8, 44);
  m = icheck(m, imask(ir.ViltuKind, 11, 10), 65527, 44);
  m = icheck(m, imask(ir.ViltuKind, 10, 10), 0, 44);
  // 45: the unary ops.
  m = icheck(m, [ir.op_load_local(11), vi(ir.VinegKind), ir.op_lane_at(ir.ViextractsKind, 8, 0)], 0 - 100, 45);
  m = icheck(m, [ir.op_load_local(10), vi(ir.ViabsKind), ir.op_lane_at(ir.ViextractsKind, 8, 0)], 56, 45);
  m = icheck(m, [ir.op_load_local(10), vi(ir.ViabsKind), ir.op_lane_at(ir.ViextractuKind, 8, 3)], 7, 45);
  // 47: the shifts of lanes of 8 bits, and a count modulo the lane width.
  m = icheck(m, wshift(ir.VishlKind, 8, 10, 3, 0), 64, 47);
  m = icheck(m, wshift(ir.VishlKind, 8, 10, 3, 3), 56, 47);
  m = icheck(m, wshift(ir.VishruKind, 8, 10, 3, 0), 25, 47);
  m = icheck(m, wshift(ir.VishrsKind, 8, 10, 3, 0), 0 - 7, 47);
  m = icheck(m, wshift(ir.VishrsKind, 8, 10, 3, 3), 0, 47);
  m = icheck(m, wshift(ir.VishrsKind, 8, 10, 0, 0), 0 - 56, 47);
  m = icheck(m, wshift(ir.VishrsKind, 8, 10, 7, 0), 0 - 1, 47);
  m = icheck(m, wshift(ir.VishrsKind, 8, 10, 11, 0), 0 - 7, 47);
  // 46: p + q held across a call, so it spills to a slot pair.
  m = m.append(ir.op_load_local(10)).append(ir.op_load_local(11)).append(vi(ir.ViaddKind)).append(ir.op_store_local(12));
  m = m.append(ir.op_call_direct("side", 0)).append(ir.op_drop());
  m = icheck(m, [ir.op_load_local(12), ir.op_lane_at(ir.ViextractuKind, 8, 3)], 1, 46);
  m = icheck(m, [ir.op_load_local(12), ir.op_load_local(10), vi(ir.VisubuKind), ir.op_lane_at(ir.ViextractuKind, 8, 15)], 0, 46);
  return icheck(m, [ir.op_load_local(12), vi(ir.VibitmaskKind)], 0, 46);
}
function main(): i32 {
  let av = process.arguments();
  let m: ir.Op[] = [f("3.0"), v(ir.VsplatKind), f("-2.5"), ir.op_lane_at(ir.VreplaceKind, 64, 1), ir.op_store_local(0),
    f("1.5"), v(ir.VsplatKind), f("4.0"), ir.op_lane_at(ir.VreplaceKind, 64, 1), ir.op_store_local(1),
    f("1.5"), v32(ir.VsplatKind), f("-4.0"), ir.op_lane_at(ir.VreplaceKind, 32, 3), ir.op_store_local(2)];
  // 1..6: the f64x2 arithmetic on both lanes.
  m = check(m, bin(ir.VaddKind, a(), b(), 0), "4.5", 1);
  m = check(m, bin(ir.VaddKind, a(), b(), 1), "1.5", 1);
  m = check(m, bin(ir.VsubKind, a(), b(), 1), "-6.5", 2);
  m = check(m, bin(ir.VmulKind, a(), b(), 1), "-10.0", 3);
  m = check(m, bin(ir.VdivKind, a(), b(), 0), "2.0", 4);
  m = check(m, bin(ir.VminKind, a(), b(), 0), "1.5", 5);
  m = check(m, bin(ir.VminKind, a(), b(), 1), "-2.5", 5);
  m = check(m, bin(ir.VmaxKind, a(), b(), 0), "3.0", 6);
  m = check(m, bin(ir.VmaxKind, a(), b(), 1), "4.0", 6);
  // 7..13: the unaries; round is half away from zero (-2.5 -> -3).
  m = check(m, un(ir.VabsKind, a(), 1), "2.5", 7);
  m = check(m, un(ir.VnegKind, a(), 0), "-3.0", 8);
  m = check(m, un(ir.VsqrtKind, b(), 1), "2.0", 9);
  m = check(m, un(ir.VfloorKind, a(), 1), "-3.0", 10);
  m = check(m, un(ir.VceilKind, b(), 0), "2.0", 11);
  m = check(m, un(ir.VtruncKind, a(), 1), "-2.0", 12);
  m = check(m, un(ir.VroundKind, a(), 1), "-3.0", 13);
  m = check(m, un(ir.VroundKind, b(), 0), "2.0", 13);
  m = check(m, un(ir.VroundKind, a(), 0), "3.0", 13);
  // 14: fma, a * b + a = [7.5, -12.5].
  m = check(m, [ir.op_load_local(0), ir.op_load_local(1), ir.op_load_local(0), v(ir.VfmaKind), ir.op_lane_at(ir.VextractKind, 64, 1)], "-12.5", 14);
  m = check(m, [ir.op_load_local(0), ir.op_load_local(1), ir.op_load_local(0), v(ir.VfmaKind), ir.op_lane_at(ir.VextractKind, 64, 0)], "7.5", 14);
  // 15..20: the compares through select: a where it held, else b.
  m = check(m, sel(ir.VltKind, 1), "-2.5", 15);
  m = check(m, sel(ir.VltKind, 0), "1.5", 15);
  m = check(m, sel(ir.VgtKind, 0), "3.0", 16);
  m = check(m, sel(ir.VgtKind, 1), "4.0", 16);
  m = check(m, sel(ir.VleKind, 1), "-2.5", 17);
  m = check(m, sel(ir.VleKind, 0), "1.5", 17);
  m = check(m, sel(ir.VgeKind, 0), "3.0", 18);
  m = check(m, sel(ir.VgeKind, 1), "4.0", 18);
  m = check(m, sel(ir.VeqKind, 0), "1.5", 19);
  m = check(m, sel(ir.VneKind, 0), "3.0", 20);
  m = check(m, sel(ir.VneKind, 1), "-2.5", 20);
  // 21..24: the bitwise ops on the two masks lt (lane 1) and gt (lane 0).
  m = check(m, logic(ir.VandKind, 0), "1.5", 21);
  m = check(m, logic(ir.VandKind, 1), "4.0", 21);
  m = check(m, logic(ir.VorKind, 0), "3.0", 22);
  m = check(m, logic(ir.VorKind, 1), "-2.5", 22);
  m = check(m, logic(ir.VxorKind, 1), "-2.5", 23);
  m = check(m, logic(ir.VandnotKind, 1), "-2.5", 24);
  m = check(m, logic(ir.VandnotKind, 0), "1.5", 24);
  // 25: store a into a fresh four-word box, 16 bytes in, and load it back.
  m = m.append(ir.op_const_i32(4)).append(ir.op_alloc()).append(ir.op_const_i32(16)).append(ir.op_raw_addr()).append(ir.op_store_local(4));
  m = m.append(ir.op_load_local(4)).append(ir.op_load_local(0)).append(v(ir.VstoreKind));
  m = check(m, [ir.op_load_local(4), v(ir.VloadKind), ir.op_lane_at(ir.VextractKind, 64, 1)], "-2.5", 25);
  m = check(m, [ir.op_load_local(4), v(ir.VloadKind), ir.op_lane_at(ir.VextractKind, 64, 0)], "3.0", 25);
  // 34: kern doubles the stored lanes with vload, vadd and vstore alone, a
  // body with no f64 value to seed the float class.
  m = m.append(ir.op_load_local(4)).append(ir.op_call_direct("kern", 1)).append(ir.op_drop());
  m = check(m, [ir.op_load_local(4), v(ir.VloadKind), ir.op_lane_at(ir.VextractKind, 64, 0)], "6.0", 34);
  m = check(m, [ir.op_load_local(4), v(ir.VloadKind), ir.op_lane_at(ir.VextractKind, 64, 1)], "-5.0", 34);
  // 33: a + b and a * b held across a call, so both spill to a slot pair;
  // then two f64s read out of them held across another call, so they spill
  // where the pairs were.
  m = m.append(ir.op_load_local(0)).append(ir.op_load_local(1)).append(v(ir.VaddKind)).append(ir.op_store_local(5));
  m = m.append(ir.op_load_local(0)).append(ir.op_load_local(1)).append(v(ir.VmulKind)).append(ir.op_store_local(6));
  m = m.append(ir.op_call_direct("side", 0)).append(ir.op_drop());
  m = check(m, [ir.op_load_local(5), ir.op_lane_at(ir.VextractKind, 64, 1)], "1.5", 33);
  m = check(m, [ir.op_load_local(6), ir.op_lane_at(ir.VextractKind, 64, 0)], "4.5", 33);
  m = m.append(ir.op_load_local(5)).append(ir.op_lane_at(ir.VextractKind, 64, 0)).append(ir.op_store_local(7));
  m = m.append(ir.op_load_local(6)).append(ir.op_lane_at(ir.VextractKind, 64, 1)).append(ir.op_store_local(8));
  m = m.append(ir.op_call_direct("side", 0)).append(ir.op_drop());
  m = check(m, [ir.op_load_local(7)], "4.5", 33);
  m = check(m, [ir.op_load_local(8)], "-10.0", 33);
  // 35: vget and vset on xs = [1.0, 2.0, 3.0, 4.0, 5.0] in local 9, first a
  // group of f64 elements, then of f32 elements that hold their 4-byte bits.
  m = m.append(f("1.0")).append(f("2.0")).append(f("3.0")).append(f("4.0")).append(f("5.0")).append(ir.op_arr_make(5, 64)).append(ir.op_store_local(9));
  m = held_check(m, [ir.op_load_local(9), ir.op_const_i32(3), v(ir.VgetKind), ir.op_lane_at(ir.VextractKind, 64, 1)], "5.0", 35);
  m = m.append(ir.op_load_local(9)).append(ir.op_const_i32(1)).append(ir.op_load_local(0)).append(v(ir.VsetKind));
  m = held_check(m, [ir.op_load_local(9), ir.op_const_i32(2), ir.op_arr_get(64)], "-2.5", 35);
  m = held_check(m, [ir.op_load_local(9), ir.op_const_i32(0), ir.op_arr_get(64)], "1.0", 35);
  m = m.append(ir.op_load_local(9)).append(ir.op_call_direct("__fern_rc_dec", 1)).append(ir.op_drop());
  for bits in [1065353216, 1073741824, 1077936128, 1082130432, 1084227584] {
    m = m.append(ir.op_const_i32(bits));
  }
  m = m.append(ir.op_arr_make(5, 32)).append(ir.op_store_local(9));
  m = held_check(m, [ir.op_load_local(9), ir.op_const_i32(1), v32(ir.VgetKind), ir.op_lane_at(ir.VextractKind, 32, 1)], "3.0", 35);
  m = held_check(m, [ir.op_load_local(9), ir.op_const_i32(1), v32(ir.VgetKind), ir.op_lane_at(ir.VextractKind, 32, 3)], "5.0", 35);
  m = m.append(ir.op_load_local(9)).append(ir.op_const_i32(1)).append(ir.op_load_local(2)).append(v32(ir.VsetKind));
  m = held_check(m, [ir.op_load_local(9), ir.op_const_i32(4), f32_elem(), ir.op_f32_from_bits()], "-4.0", 35);
  m = held_check(m, [ir.op_load_local(9), ir.op_const_i32(2), f32_elem(), ir.op_f32_from_bits()], "1.5", 35);
  m = held_check(m, [ir.op_load_local(9), ir.op_const_i32(0), f32_elem(), ir.op_f32_from_bits()], "1.0", 35);
  m = m.append(ir.op_load_local(9)).append(ir.op_call_direct("__fern_rc_dec", 1)).append(ir.op_drop());
  // 26..31: f32x4 on c = [1.5, 1.5, 1.5, -4.0].
  m = check(m, bin32(ir.VaddKind, c(), 3), "-8.0", 26);
  m = check(m, bin32(ir.VmulKind, c(), 0), "2.25", 26);
  m = check(m, bin32(ir.VdivKind, splat32("2.0"), 3), "-2.0", 27);
  m = check(m, bin32(ir.VminKind, splat32("0.0"), 3), "-4.0", 28);
  m = check(m, bin32(ir.VmaxKind, splat32("0.0"), 3), "0.0", 28);
  m = check(m, un32(ir.VabsKind, 3), "4.0", 29);
  m = check(m, un32(ir.VnegKind, 0), "-1.5", 29);
  m = check(m, un32(ir.VfloorKind, 0), "1.0", 30);
  m = check(m, un32(ir.VroundKind, 0), "2.0", 30);
  // 90..91: the whole numbers of c, and their floats.
  m = icheck(m, [ir.op_load_local(2), v32(ir.VtointKind), ir.op_lane_at(ir.ViextractsKind, 32, 0)], 1, 90);
  m = icheck(m, [ir.op_load_local(2), v32(ir.VtointKind), ir.op_lane_at(ir.ViextractsKind, 32, 3)], 0 - 4, 90);
  m = check(m, [ir.op_load_local(2), v32(ir.VtointKind), v32(ir.VfromintKind), ir.op_lane_at(ir.VextractKind, 32, 0)], "1.0", 91);
  m = check(m, [ir.op_load_local(2), v32(ir.VtointKind), v32(ir.VfromintKind), ir.op_lane_at(ir.VextractKind, 32, 3)], "-4.0", 91);
  m = check(m, [ir.op_load_local(2), ir.op_load_local(2), ir.op_load_local(2), v32(ir.VfmaKind), ir.op_lane_at(ir.VextractKind, 32, 3)], "12.0", 31);
  m = check(m, [ir.op_load_local(2), ir.op_load_local(2), ir.op_load_local(2), ir.op_load_local(2), v32(ir.VltKind), v32(ir.VselectKind), ir.op_lane_at(ir.VextractKind, 32, 3)], "-4.0", 31);
  // 32: a lane value held across a loop (a phi on every native), summed.
  m = m.append(ir.op_const_i32(0)).append(ir.op_store_local(4));
  m = m.append(ir.op_load_local(1)).append(ir.op_store_local(3));
  m = m.append(ir.op_loop(0));
  m = m.append(ir.op_load_local(3)).append(ir.op_load_local(0)).append(v(ir.VaddKind)).append(ir.op_store_local(3));
  m = m.append(ir.op_load_local(4)).append(ir.op_const_i32(1)).append(ir.op_bin(ir.AddKind, 0, false)).append(ir.op_store_local(4));
  m = m.append(ir.op_load_local(4)).append(ir.op_const_i32(3)).append(ir.op_bin(ir.LtSKind, 0, false)).append(ir.op_brif(0)).append(ir.op_end());
  m = check(m, [ir.op_load_local(3), ir.op_lane_at(ir.VextractKind, 64, 0)], "10.5", 32);
  m = check(m, [ir.op_load_local(3), ir.op_lane_at(ir.VextractKind, 64, 1)], "-3.5", 32);
  m = int_checks(m);
  m = wide_checks(m);
  m = m.append(ir.op_const_i32(0)).append(ir.op_return());
  let kern: ir.Op[] = [ir.op_load_local(0), ir.op_load_local(0), v(ir.VloadKind), ir.op_load_local(0), v(ir.VloadKind), v(ir.VaddKind), v(ir.VstoreKind),
    ir.op_const_i32(0), ir.op_return()];
  let mod = parser.parse_module(lexer.tokenize("@noinline function side(): i32 { return 7; } @noinline function kern(p: usize): i32 { return 0; } function main(): i32 { return side() + kern(0 as usize); }"));
  let Some(target) = platforms.named(av[1]) else { return 2; };
  let d = semlower.driven(mod, target);
  let g = if (target == platforms.Wasm32WasiTarget) {
    let wm = ircore.with_records(wasm_ir.route_normalized(d.full), d.sub);
    let l = match (ircore.gate(wm, d.sub)) { Some(g) => g, None => { return 3; } };
    ircore.Gated { im: wm, stab: irtables.struct_tab(wm.structs, wm.enums), cache: l.cache, physical: l.physical }
  } else { semlower.program(d) };
  let cache: irtables.LowerResult[] = [];
  let i: i32 = 0;
  for r in g.cache {
    let out = r;
    if (i < g.im.funcs.len() && g.im.funcs[i].name == "main") {
      out = irtables.LowerResult { ...r, ops: m, n_params: 0, n_locals: 19, v128_slots: [0, 1, 2, 3, 5, 6, 10, 11, 12, 13, 14, 15, 16, 17, 18], f64_slots: [7, 8] };
    }
    if (i < g.im.funcs.len() && g.im.funcs[i].name == "kern") {
      out = irtables.LowerResult { ...r, ops: kern, n_params: 1, n_locals: 1 };
    }
    cache = cache.append(out);
    i = i + 1;
  }
  if (target == platforms.X86LinuxTarget) {
    print(asm_ir.emit_module_ir_unit_flat(g.im, true, false, "", [], g.im.funcs, g.stab, 0, 0 - 1, cache, g.physical, d.sub.rt_lower, None, asmcore.env_switches()));
  } else if (target == platforms.Arm64LinuxTarget) {
    let state = asmcore.new_state();
    state = asmcore.EmitState { ...state, struct_decls: g.stab, funcs: g.im.funcs, rt_lower: d.sub.rt_lower };
    state = asm_arm64_ir.emit_body(g.im, state, false, cache, g.physical);
    state = asm_arm64_ir.emit_ir_runtime(state, false);
    print(state.take_text());
  } else { print(wasm_ir.emit_ir_module_mode(g.im, cache, wasmframing.CoreFraming, asmcore.env_switches(), g.physical, d.sub.rt_lower)); }
  return 0;
}
`

func TestSelfHostLaneIR(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := copySelfHostTree(t)
	if err := os.WriteFile(filepath.Join(dir, "lane_ir.fern"), []byte(laneIRDriver), 0o644); err != nil {
		t.Fatal(err)
	}
	driver := buildSelfHostBin(t, gcc, dir, "lane_ir.fern", "lane-ir")
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			cmd := runX86_64Bin(runner, driver, target)
			cmd.Env = append(os.Environ(), "FERN_STRICT_IR=1")
			output, err := cmd.Output()
			if err != nil {
				var ee *exec.ExitError
				if errors.As(err, &ee) {
					t.Fatalf("emit: %v\n%s", err, ee.Stderr)
				}
				t.Fatalf("emit: %v", err)
			}
			if target == "x86-64-linux" {
				for _, want := range []string{"vfmadd231pd", "vcmppd $1,", "roundpd $1,", "movupd", "vpaddusb", "vpminsb", "pmovmskb", "pinsrb $12,", "vpmullw", "vpmulld", "vpsraw", "vpsrld", "packsswb", "pinsrw $5,", "pinsrq $1,", "pextrq $1,", "vpcmpgtq", "vpcmpeqq", "vpsrlq", "movmskpd"} {
					if !strings.Contains(string(output), want) {
						t.Errorf("x86-64 text lacks %q", want)
					}
				}
			}
			run := physicalRCRun(t, gcc, runner, dir, "lane-ir", target, output)
			got, err := run.CombinedOutput()
			if err != nil {
				var ee *exec.ExitError
				if errors.As(err, &ee) && ee.ExitCode() > 0 {
					t.Fatalf("check %d failed on %s\n%s\n%s", ee.ExitCode(), target, got, laneMainText(string(output)))
				}
				t.Fatalf("run: %v\n%s", err, got)
			}
		})
	}
}

func laneMainText(asm string) string {
	i := strings.Index(asm, "\n__fn_main")
	if i < 0 {
		return asm
	}
	rest := asm[i+1:]
	at := 8
	for {
		j := strings.Index(rest[at:], "\n__fn_")
		if j < 0 {
			return rest
		}
		if !strings.HasPrefix(rest[at+j+1:], "__fn_main") {
			return rest[:at+j]
		}
		at = at + j + 1
	}
}
