package e2e

import (
	"debug/dwarf"
	goelf "debug/elf"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDWARFDebugInfo(t *testing.T) {
	src := `@noinline function helper(x: i32): i32 { return x * 2; }
function main(): i32 { return helper(21); }
`
	bin := buildFernCLI(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "prog.fern")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}

	plain := filepath.Join(dir, "plain.bin")
	if o, err := exec.Command(bin, "-target", "x86-64-linux", "-o", plain, p).CombinedOutput(); err != nil {
		t.Fatalf("plain build: %v\n%s", err, o)
	}
	if f, err := goelf.Open(plain); err == nil {
		if _, derr := f.DWARF(); derr == nil {
			t.Errorf("default build has DWARF; -g should be required")
		}
		f.Close()
	}

	out := filepath.Join(dir, "g.bin")
	if o, err := exec.Command(bin, "-g", "-target", "x86-64-linux", "-o", out, p).CombinedOutput(); err != nil {
		t.Fatalf("-g build: %v\n%s", err, o)
	}
	f, err := goelf.Open(out)
	if err != nil {
		t.Fatalf("open ELF: %v", err)
	}
	defer f.Close()
	d, err := f.DWARF()
	if err != nil {
		t.Fatalf("DWARF() on -g build: %v", err)
	}

	r := d.Reader()
	var cuLo, cuHi uint64
	subs := map[string][2]uint64{}
	for {
		e, err := r.Next()
		if err != nil {
			t.Fatalf("DWARF reader: %v", err)
		}
		if e == nil {
			break
		}
		switch e.Tag {
		case dwarf.TagCompileUnit:
			cuLo, _ = e.Val(dwarf.AttrLowpc).(uint64)
			cuHi, _ = e.Val(dwarf.AttrHighpc).(uint64)
			if prod, _ := e.Val(dwarf.AttrProducer).(string); prod != "fern" {
				t.Errorf("CU producer = %q, want %q", prod, "fern")
			}
			if nm, _ := e.Val(dwarf.AttrName).(string); nm == "" {
				t.Errorf("CU DW_AT_name is empty; want the source path")
			}
			if cd, _ := e.Val(dwarf.AttrCompDir).(string); cd == "" {
				t.Errorf("CU DW_AT_comp_dir is empty; want the compile directory")
			}
		case dwarf.TagSubprogram:
			name, _ := e.Val(dwarf.AttrName).(string)
			lo, _ := e.Val(dwarf.AttrLowpc).(uint64)
			hi, _ := e.Val(dwarf.AttrHighpc).(uint64)
			subs[name] = [2]uint64{lo, hi}
		}
	}
	if cuHi <= cuLo {
		t.Fatalf("CU pc range empty: [%#x,%#x)", cuLo, cuHi)
	}
	for _, name := range []string{"main", "helper"} {
		pc, ok := subs[name]
		if !ok {
			t.Errorf("missing subprogram DIE for %q (have %v)", name, keys(subs))
			continue
		}
		if pc[0] < cuLo || pc[1] > cuHi || pc[1] <= pc[0] {
			t.Errorf("%q pc range [%#x,%#x) not within CU [%#x,%#x)", name, pc[0], pc[1], cuLo, cuHi)
		}
	}
}

func TestDWARFLineTable(t *testing.T) {
	src := "@noinline function helper(x: i32): i32 {\n    let y: i32 = x * 2;\n    return y + 1;\n}\nfunction main(): i32 {\n    let a: i32 = helper(20);\n    return a;\n}\n"
	bin := buildFernCLI(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "prog.fern")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}

	for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-darwin"} {
		t.Run(target, func(t *testing.T) {
			out := filepath.Join(dir, "g-"+target+".bin")
			if o, err := exec.Command(bin, "-g", "-target", target, "-o", out, p).CombinedOutput(); err != nil {
				t.Fatalf("-g build: %v\n%s", err, o)
			}
			d := openDWARF(t, out)

			r := d.Reader()
			cu, err := r.Next()
			if err != nil || cu == nil {
				t.Fatalf("no CU: %v", err)
			}
			type pcRange struct{ lo, hi uint64 }
			ranges := map[string]pcRange{}
			for {
				e, err := r.Next()
				if err != nil {
					t.Fatalf("reader: %v", err)
				}
				if e == nil {
					break
				}
				if e.Tag == dwarf.TagSubprogram {
					name, _ := e.Val(dwarf.AttrName).(string)
					lo, _ := e.Val(dwarf.AttrLowpc).(uint64)
					hi, _ := e.Val(dwarf.AttrHighpc).(uint64)
					ranges[name] = pcRange{lo, hi}
				}
			}

			lr, err := d.LineReader(cu)
			if err != nil {
				t.Fatalf("LineReader (expected .debug_line under -g): %v", err)
			}
			type row struct {
				addr uint64
				line int
			}
			var rows []row
			var le dwarf.LineEntry
			for {
				if err := lr.Next(&le); err != nil {
					break
				}
				if !le.EndSequence {
					rows = append(rows, row{le.Address, le.Line})
				}
			}
			spans := map[string][2]int{"helper": {1, 3}, "main": {5, 7}}
			for name, span := range spans {
				pc, ok := ranges[name]
				if !ok {
					t.Errorf("no subprogram %q", name)
					continue
				}
				seen := map[int]bool{}
				for _, rw := range rows {
					if rw.addr >= pc.lo && rw.addr < pc.hi && rw.line >= span[0] && rw.line <= span[1] {
						seen[rw.line] = true
					}
				}
				if len(seen) == 0 {
					t.Errorf("%s [%#x,%#x): no line-table row with line in %v (rows: %v)", name, pc.lo, pc.hi, span, rows)
				}
				if name == "helper" && len(seen) < 2 {
					t.Errorf("helper [%#x,%#x): want >=2 distinct source lines (per-statement), got %v (rows: %v)", pc.lo, pc.hi, seen, rows)
				}
			}
		})
	}

	plain := filepath.Join(dir, "plain.bin")
	if o, err := exec.Command(bin, "-target", "x86-64-linux", "-o", plain, p).CombinedOutput(); err != nil {
		t.Fatalf("plain build: %v\n%s", err, o)
	}
	if pf, err := goelf.Open(plain); err == nil {
		if pd, derr := pf.DWARF(); derr == nil {
			if pr := pd.Reader(); pr != nil {
				if pcu, _ := pr.Next(); pcu != nil {
					if _, lerr := pd.LineReader(pcu); lerr == nil {
						t.Errorf("default build has a .debug_line table; -g should be required")
					}
				}
			}
		}
		pf.Close()
	}
}

func openDWARF(t *testing.T, path string) *dwarf.Data {
	t.Helper()
	var d *dwarf.Data
	var err error
	if f, oerr := goelf.Open(path); oerr == nil {
		defer f.Close()
		d, err = f.DWARF()
	} else if m, merr := macho.Open(path); merr == nil {
		defer m.Close()
		d, err = m.DWARF()
	} else {
		t.Fatalf("%s is neither ELF (%v) nor Mach-O (%v)", path, oerr, merr)
	}
	if err != nil {
		t.Fatalf("DWARF(): %v", err)
	}
	return d
}

func keys(m map[string][2]uint64) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestDWARFMixedStructVars(t *testing.T) {
	// The function value of describe is describe$wrap, which takes the boxed ABI.
	src := "struct Person { name: string, age: i32, score: i32 }\n" +
		"@noinline function describe(p: Person): i32 { return p.age + p.score; }\n" +
		"function main(): i32 {\n" +
		"    let p: Person = Person { name: \"Ada\", age: 36, score: 99 };\n" +
		"    let f: (Person) => i32 = describe;\n" +
		"    return f(p);\n" +
		"}\n"
	bin := buildFernCLI(t)
	dir := t.TempDir()
	spath := filepath.Join(dir, "prog.fern")
	if err := os.WriteFile(spath, []byte(src), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			// The boxed ABI of the function value passes a pointer. The direct
			// call passes the fields, so the value record is in pieces.
			d := dwarfBuild(t, bin, spath, target)
			checkMixedPerson(t, dwarfParamStruct(t, d, "describe$wrap", "p"))
			if st, ok := dwarfParamType(t, d, "describe", "p").(*dwarf.StructType); !ok {
				t.Error("describe.p is not a struct value")
			} else {
				checkMixedPerson(t, st)
			}
		})
	}
}

// checkMixedPerson checks that Person has only its scalar members, after the
// string field.
func checkMixedPerson(t *testing.T, st *dwarf.StructType) {
	t.Helper()
	byName := map[string]int64{}
	for _, f := range st.Field {
		byName[f.Name] = f.ByteOffset
		if f.Type.String() != "i32" {
			t.Errorf("field %s type = %q, want i32", f.Name, f.Type.String())
		}
	}
	if _, present := byName["name"]; present {
		t.Errorf("string field `name` should be omitted, got member at %d", byName["name"])
	}
	if len(st.Field) != 2 {
		t.Errorf("described %d fields, want 2 (age, score): %v", len(st.Field), st.Field)
	}
	for _, f := range []string{"age", "score"} {
		if _, ok := byName[f]; !ok {
			t.Errorf("missing scalar member %q (have %v)", f, byName)
		}
	}
	if byName["age"] == 0 {
		t.Errorf("age at offset 0; the string field should precede it")
	}
}

// dwarfParamType is the type of the parameter `name` among the children of
// the subprogram `fn`.
func dwarfParamType(t *testing.T, d *dwarf.Data, fn, name string) dwarf.Type {
	t.Helper()
	r := d.Reader()
	for {
		e, err := r.Next()
		if err != nil {
			t.Fatalf("reader: %v", err)
		}
		if e == nil {
			t.Fatalf("no subprogram %s", fn)
		}
		if e.Tag != dwarf.TagSubprogram || e.Val(dwarf.AttrName) != fn {
			if e.Children && e.Tag == dwarf.TagSubprogram {
				r.SkipChildren()
			}
			continue
		}
		for e.Children {
			c, err := r.Next()
			if err != nil {
				t.Fatalf("reader: %v", err)
			}
			if c == nil || c.Tag == 0 {
				break
			}
			if c.Tag != dwarf.TagFormalParameter || c.Val(dwarf.AttrName) != name {
				continue
			}
			off, ok := c.Val(dwarf.AttrType).(dwarf.Offset)
			if !ok {
				t.Fatalf("%s.%s has no type", fn, name)
			}
			typ, err := d.Type(off)
			if err != nil {
				t.Fatalf("%s.%s type: %v", fn, name, err)
			}
			return typ
		}
		t.Fatalf("%s has no parameter %s", fn, name)
	}
}

func TestDWARFNestedStructVars(t *testing.T) {
	// Each case calls area through a function value, so area$wrap takes r in
	// the boxed ABI. Two records keep r from being a constant.
	const point = "struct Point { x: i32, y: i32 }\n" +
		"struct Rect { origin: Point, w: i32, h: i32 }\n" +
		"@noinline function area(r: Rect): i32 { return r.w * r.h; }\n"
	cases := []struct {
		name, main string
		inPlace    bool
	}{
		// Every read of origin takes it apart, so Rect holds its fields in place.
		{"in-place", "function main(): i32 {\n" +
			"    let r: Rect = Rect { origin: Point { x: 3, y: 4 }, w: 5, h: 6 };\n" +
			"    let q: Rect = Rect { origin: Point { x: 7, y: 8 }, w: 9, h: 2 };\n" +
			"    let a: (Rect) => i32 = area;\n" +
			"    return a(r) + a(q) + r.origin.x;\n" +
			"}\n", true},
		// A function value takes origin whole, so it stays a box.
		{"boxed", "function px(p: Point): i32 { return p.x; }\n" +
			"function main(): i32 {\n" +
			"    let r: Rect = Rect { origin: Point { x: 3, y: 4 }, w: 5, h: 6 };\n" +
			"    let q: Rect = Rect { origin: Point { x: 7, y: 8 }, w: 9, h: 2 };\n" +
			"    let g: (Point) => i32 = px;\n" +
			"    let a: (Rect) => i32 = area;\n" +
			"    return a(r) + a(q) + g(r.origin);\n" +
			"}\n", false},
	}
	bin := buildFernCLI(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			spath := filepath.Join(dir, "prog.fern")
			if err := os.WriteFile(spath, []byte(point+c.main), 0o644); err != nil {
				t.Fatalf("write src: %v", err)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux"} {
				t.Run(target, func(t *testing.T) {
					// area takes the scalars of r, so a nested record is held in place over its parts.
					d := dwarfBuild(t, bin, spath, target)
					parts, ok := dwarfParamType(t, d, "area", "r").(*dwarf.StructType)
					if !ok {
						t.Fatal("area.r is not a struct value")
					}
					if got, want := dwarfShape(parts), "Rect{origin@0:Point{x@0:i32 y@8:i32} w@16:i32 h@24:i32}"; got != want {
						t.Errorf("area.r = %s, want %s", got, want)
					}
					st := dwarfParamStruct(t, d, "area$wrap", "r")
					if st.StructName != "Rect" {
						t.Errorf("struct name = %q, want Rect", st.StructName)
					}
					byName := map[string]*dwarf.StructField{}
					for _, f := range st.Field {
						byName[f.Name] = f
					}
					if len(st.Field) != 3 {
						t.Fatalf("Rect described %d fields, want 3 (origin, w, h): %v", len(st.Field), st.Field)
					}
					origin := byName["origin"]
					if origin == nil {
						t.Fatalf("missing nested member `origin` (have %v)", byName)
					}
					var pt *dwarf.StructType
					if c.inPlace {
						var ok bool
						if pt, ok = origin.Type.(*dwarf.StructType); !ok {
							t.Fatalf("origin type = %T, want *dwarf.StructType held in place", origin.Type)
						}
						if origin.ByteOffset != 0 {
							t.Errorf("origin at offset %d, want 0", origin.ByteOffset)
						}
					} else {
						optr, ok := origin.Type.(*dwarf.PtrType)
						if !ok {
							t.Fatalf("origin type = %T, want *dwarf.PtrType", origin.Type)
						}
						if pt, ok = optr.Type.(*dwarf.StructType); !ok {
							t.Fatalf("origin points to %T, want *dwarf.StructType", optr.Type)
						}
					}
					if pt.StructName != "Point" {
						t.Errorf("origin struct = %q, want Point", pt.StructName)
					}
					if len(pt.Field) != 2 || pt.Field[0].Name != "x" || pt.Field[1].Name != "y" {
						t.Fatalf("Point members = %v, want x,y", pt.Field)
					}
					if c.inPlace && (pt.Field[0].ByteOffset != 0 || pt.Field[1].ByteOffset != 8) {
						t.Errorf("in-place Point members at %d and %d, want 0 and 8", pt.Field[0].ByteOffset, pt.Field[1].ByteOffset)
					}
					for n, off := range map[string]int64{"w": 16, "h": 24} {
						f := byName[n]
						if f == nil {
							t.Errorf("missing scalar member %q", n)
							continue
						}
						if f.Type.String() != "i32" {
							t.Errorf("field %s type = %q, want i32", n, f.Type.String())
						}
						if want := off - 8; !c.inPlace && f.ByteOffset != want {
							t.Errorf("field %s at offset %d, want %d", n, f.ByteOffset, want)
						} else if c.inPlace && f.ByteOffset != off {
							t.Errorf("field %s at offset %d, want %d", n, f.ByteOffset, off)
						}
					}
				})
			}
		})
	}
}

// An Option field held in place reads as a record of its flag and its payload.
func TestDWARFInPlaceOptionVars(t *testing.T) {
	// A struct of one integer is that integer, so `Gap` holds a float.
	src := "struct Gap { nanos: f64 }\n" +
		"struct Wait { timeout: Option[i64], since: Option[Gap], n: i32 }\n" +
		"@noinline function total(w: Wait): i64 {\n" +
		"    let a: i64 = 0;\n" +
		"    match (w.timeout) {\n" +
		"        Some(t) => { a = t; },\n" +
		"        None => {}\n" +
		"    }\n" +
		"    match (w.since) {\n" +
		"        Some(s) => { a = a + s.nanos as i64; },\n" +
		"        None => {}\n" +
		"    }\n" +
		"    return a + w.n as i64;\n" +
		"}\n" +
		"function main(): i32 {\n" +
		"    let w: Wait = Wait { timeout: Some(7 as i64), since: Some(Gap { nanos: 30.0 }), n: 2 };\n" +
		"    return total(w) as i32;\n" +
		"}\n"
	bin := buildFernCLI(t)
	dir := t.TempDir()
	spath := filepath.Join(dir, "prog.fern")
	if err := os.WriteFile(spath, []byte(src), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			st := dwarfParamStruct(t, dwarfBuild(t, bin, spath, target), "total", "w")
			var got []string
			for _, f := range st.Field {
				got = append(got, fmt.Sprintf("%s@%d:%s", f.Name, f.ByteOffset, dwarfShape(f.Type)))
			}
			want := []string{
				"timeout@0:Option[i64]{some@0:bool value@8:i64}",
				"since@16:Option[Gap]{some@0:bool value@8:Gap{nanos@0:f64}}",
				"n@32:i32",
			}
			if strings.Join(got, " ") != strings.Join(want, " ") {
				t.Errorf("Wait members\n got %v\nwant %v", got, want)
			}
		})
	}
}

// A struct with one integer field is that integer at run time. A debugger still
// reads the type that the program gives to the variable or to the member.
func TestDWARFNewtypeVars(t *testing.T) {
	src := `struct Gap { nanos: i64 }
struct Id { n: i32 }
struct Pair[T] { a: T, b: i32 }
struct Wait { since: Option[Gap], id: Id, name: string }
@noinline function total(w: Wait): i64 {
  let a = w.id.n as i64 + w.name.len() as i64;
  if let Some(s) = w.since { a += s.nanos; }
  a
}
@noinline function plain(g: Gap, o: Option[Gap]): i64 {
  match o { Some(x) => x.nanos + g.nanos, None => g.nanos }
}
@noinline function pairs(p: Pair[Gap], q: Pair[i64]): i64 {
  p.a.nanos + q.a + (p.b + q.b) as i64
}
function main(): i32 {
  let w = Wait { since: Some(Gap { nanos: 30 }), id: Id { n: 4 }, name: "abc" };
  let q: Pair[i64] = Pair { a: 8, b: 9 };
  print((total(w) + plain(Gap { nanos: 1 }, Some(Gap { nanos: 2 })) + pairs(Pair { a: Gap { nanos: 5 }, b: 6 }, q)).to_string());
  0
}
`
	bin := buildFernCLI(t)
	spath := filepath.Join(t.TempDir(), "prog.fern")
	if err := os.WriteFile(spath, []byte(src), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			d := dwarfBuild(t, bin, spath, target)
			for _, c := range []struct{ fn, param, want string }{
				{"total", "w", "Wait{since@0:Option[Gap]{some@0:bool value@8:Gap{nanos@0:i64}} id@16:Id{n@0:i32}}"},
				{"plain", "g", "Gap{nanos@0:i64}"},
				{"plain", "o", "Option[Gap]{some@0:bool value@8:Gap{nanos@0:i64}}"},
				{"pairs", "p", "Pair__Gap{a@0:Gap{nanos@0:i64} b@8:i32}"},
				{"pairs", "q", "Pair__i64{a@0:i64 b@8:i32}"},
			} {
				ty := dwarfParamType(t, d, c.fn, c.param)
				if p, ok := ty.(*dwarf.PtrType); ok {
					ty = p.Type
				}
				if got := dwarfShape(ty); got != c.want {
					t.Errorf("%s.%s\n got %s\nwant %s", c.fn, c.param, got, c.want)
				}
			}
		})
	}
}

// dwarfShape spells a member type with the members of any record it holds in place.
func dwarfShape(t dwarf.Type) string {
	st, ok := t.(*dwarf.StructType)
	if !ok {
		return t.String()
	}
	var parts []string
	for _, f := range st.Field {
		parts = append(parts, fmt.Sprintf("%s@%d:%s", f.Name, f.ByteOffset, dwarfShape(f.Type)))
	}
	return st.StructName + "{" + strings.Join(parts, " ") + "}"
}

// dwarfBuild builds src with -g for target and returns its DWARF.
func dwarfBuild(t *testing.T, bin, spath, target string) *dwarf.Data {
	t.Helper()
	out := filepath.Join(filepath.Dir(spath), "g-"+target+".bin")
	if o, err := exec.Command(bin, "-g", "-target", target, "-o", out, spath).CombinedOutput(); err != nil {
		t.Fatalf("-g build: %v\n%s", err, o)
	}
	ef, err := goelf.Open(out)
	if err != nil {
		t.Fatalf("open ELF: %v", err)
	}
	defer ef.Close()
	d, err := ef.DWARF()
	if err != nil {
		t.Fatalf("DWARF(): %v", err)
	}
	return d
}

// dwarfParamStruct is the record that the parameter param of fn points to.
func dwarfParamStruct(t *testing.T, d *dwarf.Data, fn, param string) *dwarf.StructType {
	t.Helper()
	ptr, ok := dwarfParamType(t, d, fn, param).(*dwarf.PtrType)
	if !ok {
		t.Fatalf("%s.%s is not a pointer", fn, param)
	}
	st, ok := ptr.Type.(*dwarf.StructType)
	if !ok {
		t.Fatalf("%s.%s does not point to a struct", fn, param)
	}
	return st
}

func TestDWARFMultiFile(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	lib := "@noinline pub function twice(x: i32): i32 {\n    let y: i32 = x * 2;\n    return y;\n}\n"
	main := "import \"./lib/util\";\nfunction main(): i32 {\n    let a: i32 = util.twice(20);\n    return a + 2;\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "lib", "util.fern"), []byte(lib), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
	addr2line, _ := exec.LookPath("addr2line")

	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			out := filepath.Join(dir, "prog-"+target)
			cmd := exec.Command(bin, "-g", "-target", target, "-o", out, src)
			cmd.Dir = dir
			if o, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("-g build: %v\n%s", err, o)
			}
			f, err := goelf.Open(out)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			d, err := f.DWARF()
			if err != nil {
				t.Fatal(err)
			}
			r := d.Reader()
			cu, err := r.Next()
			if err != nil || cu == nil {
				t.Fatalf("no CU: %v", err)
			}
			type span struct{ lo, hi uint64 }
			fns := map[string]span{}
			for {
				e, err := r.Next()
				if err != nil {
					t.Fatal(err)
				}
				if e == nil {
					break
				}
				if e.Tag == dwarf.TagSubprogram {
					name, _ := e.Val(dwarf.AttrName).(string)
					lo, _ := e.Val(dwarf.AttrLowpc).(uint64)
					hi, _ := e.Val(dwarf.AttrHighpc).(uint64)
					fns[name] = span{lo, hi}
				}
			}
			lr, err := d.LineReader(cu)
			if err != nil {
				t.Fatal(err)
			}
			var rows []dwarf.LineEntry
			for {
				var le dwarf.LineEntry
				if err := lr.Next(&le); err != nil {
					break
				}
				if !le.EndSequence {
					rows = append(rows, le)
				}
			}
			want := map[string]string{"util__twice": filepath.Join("lib", "util.fern"), "main": "main.fern"}
			for fn, file := range want {
				pc, ok := fns[fn]
				if !ok {
					t.Errorf("no subprogram %q in %v", fn, fns)
					continue
				}
				var inFn []dwarf.LineEntry
				for _, le := range rows {
					if le.Address >= pc.lo && le.Address < pc.hi {
						inFn = append(inFn, le)
					}
				}
				if len(inFn) < 2 {
					t.Errorf("%s: %d line rows, want per-statement rows", fn, len(inFn))
					continue
				}
				for i, le := range inFn {
					if le.File == nil || !strings.HasSuffix(le.File.Name, file) {
						t.Errorf("%s row %d at %#x names %v, want a path ending in %s", fn, i, le.Address, le.File, file)
					}
					if le.Column == 0 {
						t.Errorf("%s row %d at %#x has no column", fn, i, le.Address)
					}
					if le.PrologueEnd != (i == 1) {
						t.Errorf("%s row %d at %#x prologue_end=%v — exactly the first row after the declaration row should carry it", fn, i, le.Address, le.PrologueEnd)
					}
					if !le.IsStmt {
						t.Errorf("%s row %d at %#x is not is_stmt", fn, i, le.Address)
					}
				}
				if addr2line != "" {
					// addr2line reports the last row at an address. An empty prologue puts
					// the declaration row and the first statement row at one address.
					q := inFn[0]
					for _, le := range inFn[1:] {
						if le.Address != q.Address {
							break
						}
						q = le
					}
					o, err := exec.Command(addr2line, "-e", out, fmt.Sprintf("%#x", q.Address)).Output()
					if err != nil {
						t.Fatal(err)
					}
					if got := strings.TrimSpace(string(o)); !strings.HasSuffix(got, file+":"+strconv.Itoa(q.Line)) {
						t.Errorf("addr2line %#x = %q, want a path ending in %s:%d", q.Address, got, file, q.Line)
					}
				}
			}

			sec := f.Section(".debug_frame")
			if sec == nil {
				t.Fatal("no .debug_frame in the -g image")
			}
			df, err := sec.Data()
			if err != nil {
				t.Fatal(err)
			}
			covered := map[uint64]uint64{}
			for off := 0; off+8 <= len(df); {
				n := int(binary.LittleEndian.Uint32(df[off:]))
				if n == 0 {
					t.Fatalf(".debug_frame has a zero-length entry at %#x; that terminator belongs to .eh_frame", off)
				}
				if binary.LittleEndian.Uint32(df[off+4:]) != 0xffffffff {
					lo := binary.LittleEndian.Uint64(df[off+8:])
					covered[lo] = lo + binary.LittleEndian.Uint64(df[off+16:])
				}
				off += 4 + n
			}
			for fn := range want {
				pc := fns[fn]
				if hi, ok := covered[pc.lo]; !ok || hi != pc.hi {
					t.Errorf("%s [%#x,%#x): .debug_frame FDE covers [%#x,%#x)", fn, pc.lo, pc.hi, pc.lo, hi)
				}
			}
		})
	}
}
