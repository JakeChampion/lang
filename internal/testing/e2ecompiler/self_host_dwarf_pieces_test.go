package e2ecompiler

import (
	"debug/dwarf"
	goelf "debug/elf"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The compiler can pass a record parameter as its parts, and it can keep the
// fields of a local record with a finalizer in their own places. DWARF then has one
// parameter of the record type at a DW_OP_piece composition of the parts.
func TestSelfHostDWARFSplitParams(t *testing.T) {
	cli := newStrictCLI(t)
	const source = `import "core/mem";
struct Span { sec: i64, nsec: i32 }
struct Point { x: i32, y: i32 }
struct FloatPoint { x: f64, y: f64 }
@noinline function sum(p: Point, k: i32): i32 { return p.x + p.y + k; }
@noinline function total(p: FloatPoint): f64 { return p.x + p.y; }
@noinline function read(d: Option[Span], k: i32): i32 {
  match (d) {
    Some(t) => { return (t.sec as i32) + t.nsec + k; },
    None => { return k; }
  }
}
struct Held { id: i32, size: i64 }
impl mem.Drop for Held { function (self: Held) drop(): () { eprint(if self.id > 0 { "drop" } else { "none" }); } }
@noinline function hold(n: i32): i32 {
  let h = Held { id: n + 6, size: n as i64 };
  eprint("held");
  return h.id + (h.size as i32);
}
function main(): i32 {
  let n = args().len();
  let i = sum(Point { x: n, y: n + 1 }, n);
  let j = read(Some(Span { sec: n as i64, nsec: n + 1 }), n);
  return i + j + hold(n) + (total(FloatPoint { x: n as f64 + 0.25, y: n as f64 + 1.5 }) as i32);
}
`
	dir := t.TempDir()
	entry := filepath.Join(dir, "pieces.fern")
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	bins := map[string]string{}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			path := filepath.Join(dir, "pieces-"+target)
			if out, err := runX86_64Bin(cli.runner, cli.bin, "-g", "-target", target, "-o", path, entry, cli.stdlib).CombinedOutput(); err != nil {
				t.Fatalf("compile: %v\n%s", err, out)
			}
			bins[target] = path
			f, err := goelf.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			d, err := f.DWARF()
			if err != nil {
				t.Fatal(err)
			}
			point, ok := dwarfVarType(t, d, "sum", "p").(*dwarf.StructType)
			if !ok {
				t.Fatal("sum.p has no record type")
			}
			checkDwarfStruct(t, point, "Point", 16, [][3]string{{"x", "0", "i32"}, {"y", "8", "i32"}})
			option, ok := dwarfVarType(t, d, "read", "d").(*dwarf.StructType)
			if !ok || option.ByteSize != 24 || len(option.Field) != 2 || option.Field[0].Name != "some" || option.Field[0].ByteOffset != 0 || option.Field[1].Name != "value" || option.Field[1].ByteOffset != 8 {
				t.Fatalf("read.d has a bad Option layout: %v", option)
			}
			span, ok := option.Field[1].Type.(*dwarf.StructType)
			if !ok {
				t.Fatal("read.d.value has no record type")
			}
			checkDwarfStruct(t, span, "Span", 16, [][3]string{{"sec", "0", "i64"}, {"nsec", "8", "i32"}})
			floating, ok := dwarfVarType(t, d, "total", "p").(*dwarf.StructType)
			if !ok {
				t.Fatal("total.p has no record type")
			}
			checkDwarfStruct(t, floating, "FloatPoint", 16, [][3]string{{"x", "0", "f64"}, {"y", "8", "f64"}})
			checkDwarfParamPieces(t, f, d, "sum", "p", 2)
			checkDwarfParamPieces(t, f, d, "read", "d", 3)
			checkDwarfParamPieces(t, f, d, "total", "p", 2)
		})
	}
	gdb, err := exec.LookPath("gdb")
	if err != nil || runtime.GOARCH != "amd64" {
		t.Skip("gdb on an amd64 host reads the x86-64 binary; none here")
	}
	if t.Failed() {
		return
	}
	// Lines 5, 9, 17 and 6 are in sum, read, hold and total. A breakpoint by name misses
	// the register entry (#19813).
	out, err := exec.Command(gdb, "-batch", "-ex", "break pieces.fern:5", "-ex", "break pieces.fern:9", "-ex", "break pieces.fern:17", "-ex", "break pieces.fern:6", "-ex", "run", "-ex", "print p", "-ex", "continue", "-ex", "print d", "-ex", "continue", "-ex", "print h", "-ex", "continue", "-ex", "print p", bins["x86-64-linux"]).CombinedOutput()
	if err != nil {
		t.Fatalf("gdb: %v\n%s", err, out)
	}
	for _, want := range []string{"x = 1, y = 2", "some = true", "sec = 1", "nsec = 2", "id = 7, size = 1", "x = 1.25, y = 2.5"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("gdb did not read %q\n%s", want, out)
		}
	}
}

// checkDwarfParamPieces checks the location list of the parameter fn.name.
// Each expression must have `want` pieces of 8 bytes. One range must give a
// location to each piece.
func checkDwarfParamPieces(t *testing.T, f *goelf.File, d *dwarf.Data, fn, name string, want int) {
	t.Helper()
	r := d.Reader()
	current := ""
	for {
		e, err := r.Next()
		if err != nil {
			t.Fatal(err)
		}
		if e == nil {
			t.Fatalf("no parameter %s.%s", fn, name)
		}
		if e.Tag == dwarf.TagSubprogram {
			current, _ = e.Val(dwarf.AttrName).(string)
		}
		if current != fn || e.Val(dwarf.AttrName) != name || e.Tag != dwarf.TagFormalParameter {
			continue
		}
		offset, ok := e.Val(dwarf.AttrLocation).(int64)
		if !ok {
			t.Fatalf("%s.%s has no location list", fn, name)
		}
		loc, err := f.Section(".debug_loc").Data()
		if err != nil {
			t.Fatal(err)
		}
		complete := false
		for at := int(offset); ; {
			if at < 0 || at+16 > len(loc) {
				t.Fatal("truncated location range")
			}
			lo, hi := binary.LittleEndian.Uint64(loc[at:]), binary.LittleEndian.Uint64(loc[at+8:])
			at += 16
			if lo == 0 && hi == 0 {
				break
			}
			if at+2 > len(loc) {
				t.Fatal("truncated location length")
			}
			n := int(binary.LittleEndian.Uint16(loc[at:]))
			at += 2
			if at+n > len(loc) {
				t.Fatal("truncated location expression")
			}
			count, present := dwarfPieces(t, loc[at:at+n])
			at += n
			if count != want {
				t.Fatalf("%s.%s has %d pieces, want %d", fn, name, count, want)
			}
			complete = complete || present == want
		}
		if !complete {
			t.Fatalf("%s.%s has no range with a location for each piece", fn, name)
		}
		return
	}
}

// dwarfPieces gives the number of DW_OP_piece operations in expr and the
// number of pieces that have a location.
func dwarfPieces(t *testing.T, expr []byte) (count, present int) {
	t.Helper()
	leb := func(i int) int {
		for {
			if i >= len(expr) {
				t.Fatal("truncated LEB128 operand")
			}
			b := expr[i]
			i++
			if b&0x80 == 0 {
				return i
			}
		}
	}
	located := false
	for i := 0; i < len(expr); {
		op := expr[i]
		i++
		switch {
		case op == 0x93: // DW_OP_piece
			if i >= len(expr) || expr[i] != 8 {
				t.Fatal("piece is not 8 bytes")
			}
			i++
			count++
			if located {
				present++
			}
			located = false
		case op >= 0x50 && op <= 0x6f: // DW_OP_reg0..31
			located = true
		case op == 0x90, op >= 0x70 && op <= 0x8f, op == 0x91: // DW_OP_regx, DW_OP_breg0..31, DW_OP_fbreg
			i = leb(i)
			located = true
		default:
			t.Fatalf("unexpected location opcode %#x", op)
		}
	}
	return count, present
}
