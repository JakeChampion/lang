package e2e

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// cType is a scalar of C, or a struct with the layout of C.
type cType struct {
	fern, c string
	fields  []*cType
}

var (
	cInts   = []*cType{{fern: "bool", c: "_Bool"}, {fern: "u8", c: "uint8_t"}, {fern: "i16", c: "int16_t"}, {fern: "u16", c: "uint16_t"}, {fern: "i32", c: "int32_t"}, {fern: "u32", c: "uint32_t"}, {fern: "i64", c: "int64_t"}, {fern: "u64", c: "uint64_t"}, {fern: "usize", c: "size_t"}}
	cFloats = []*cType{{fern: "f32", c: "float"}, {fern: "f64", c: "double"}}
	cVoid   = &cType{fern: "()", c: "void"}
)

// cLeaf is one scalar of a value: its path from the value, and its literal in
// each language. `dirty` is the C form of a narrow integer that has other bits
// above it in its register.
type cLeaf struct{ path, fern, c, dirty string }

type cValue struct {
	typ    *cType
	leaves []cLeaf
	fern   string
}

// The parameters from index `fixed` are variadic, or none when it is -1.
type cSignature struct {
	params []cValue
	fixed  int
	result cValue
}

func (s cSignature) String() string {
	var ps []string
	for i, p := range s.params {
		if i == s.fixed {
			ps = append(ps, "...")
		}
		ps = append(ps, describeCType(p.typ))
	}
	return "(" + strings.Join(ps, ", ") + "): " + describeCType(s.result.typ)
}

func describeCType(t *cType) string {
	if t.fields == nil {
		return t.fern
	}
	var fs []string
	for _, f := range t.fields {
		fs = append(fs, describeCType(f))
	}
	return "{" + strings.Join(fs, ", ") + "}"
}

func anyOf[T any](r *rand.Rand, xs []T) T { return xs[r.Intn(len(xs))] }

func randomScalar(r *rand.Rand) *cType {
	if r.Intn(5) < 2 {
		return anyOf(r, cFloats)
	}
	return anyOf(r, cInts)
}

// randomStruct makes a struct of one float type more often than chance does,
// because arm64 passes one to four of these in vector registers.
func randomStruct(r *rand.Rand, index int, earlier []*cType) *cType {
	s := &cType{fern: fmt.Sprintf("S%d", index), c: fmt.Sprintf("struct S%d", index)}
	same := anyOf(r, cFloats)
	homogeneous := r.Intn(3) == 0
	for range 1 + r.Intn(5) {
		switch {
		case homogeneous:
			s.fields = append(s.fields, same)
		case len(earlier) > 0 && r.Intn(5) == 0:
			s.fields = append(s.fields, anyOf(r, earlier))
		default:
			s.fields = append(s.fields, randomScalar(r))
		}
	}
	return s
}

func randomScalarLeaf(r *rand.Rand, t *cType) cLeaf {
	narrow := func(v int64, bits uint) cLeaf {
		low := uint64(v) & (1<<bits - 1)
		garbage := r.Uint64() << bits
		return cLeaf{fern: strconv.FormatInt(v, 10), c: fmt.Sprintf("(%s)%dLL", t.c, v), dirty: fmt.Sprintf("(%s)opaque(0x%xull)", t.c, low|garbage)}
	}
	switch t.fern {
	case "bool":
		if r.Intn(2) == 0 {
			return cLeaf{fern: "false", c: "0"}
		}
		return cLeaf{fern: "true", c: "1"}
	case "u8":
		return narrow(int64(1+r.Intn(255)), 8)
	case "u16":
		return narrow(int64(1+r.Intn(65535)), 16)
	case "i16":
		return narrow(int64(r.Intn(65535)-32767), 16)
	case "i32":
		return narrow(int64(int32(r.Uint32()|1)), 32)
	case "u32":
		return narrow(int64(r.Uint32()|1), 32)
	case "i64":
		v := int64(r.Uint64() | 1)
		return cLeaf{fern: strconv.FormatInt(v, 10), c: fmt.Sprintf("%dLL", v)}
	case "u64", "usize":
		v := r.Uint64() | 1
		return cLeaf{fern: strconv.FormatUint(v, 10), c: fmt.Sprintf("%dull", v)}
	}
	v := strconv.FormatFloat(float64(r.Intn(1<<20)-1<<19)+0.25, 'f', 2, 64)
	return cLeaf{fern: v, c: "(" + t.c + ")" + v}
}

func randomValue(r *rand.Rand, t *cType) cValue {
	if t.fields == nil {
		l := randomScalarLeaf(r, t)
		return cValue{typ: t, leaves: []cLeaf{l}, fern: l.fern}
	}
	v := cValue{typ: t}
	var parts []string
	for i, f := range t.fields {
		name := fmt.Sprintf("m%d", i)
		x := randomValue(r, f)
		for _, l := range x.leaves {
			l.path = "." + name + l.path
			v.leaves = append(v.leaves, l)
		}
		parts = append(parts, name+": "+x.fern)
	}
	v.fern = t.fern + " { " + strings.Join(parts, ", ") + " }"
	return v
}

func randomSignature(r *rand.Rand, structs []*cType) cSignature {
	any := func(structPercent int) *cType {
		if r.Intn(100) < structPercent {
			return anyOf(r, structs)
		}
		return randomScalar(r)
	}
	n := r.Intn(9)
	if r.Intn(4) == 0 {
		n = r.Intn(25)
	}
	s := cSignature{fixed: -1, result: cValue{typ: cVoid}}
	for range n {
		s.params = append(s.params, randomValue(r, any(35)))
	}
	if r.Intn(8) == 0 {
		// va_start needs a last fixed parameter that C does not promote.
		s.params = append(s.params, randomValue(r, anyOf(r, []*cType{cInts[4], cInts[6], cFloats[1]})))
		s.fixed = len(s.params)
		for range 1 + r.Intn(16) {
			s.params = append(s.params, randomValue(r, randomScalar(r)))
		}
	}
	if r.Intn(10) > 0 {
		s.result = randomValue(r, any(50))
	}
	return s
}

// promotedCType is the type that C passes for a variadic argument of type t.
func promotedCType(t *cType) string {
	switch t.fern {
	case "bool", "u8", "i16", "u16":
		return "int"
	case "f32":
		return "double"
	}
	return t.c
}

// The side that sees a wrong value, in the first argument of note_wrong.
const (
	inCCallee = iota
	inFernCaller
	inFernCallee
	inCCaller
)

// cSignatureSources makes a Fern library and a C library. For signature i, the
// Fern function call_i calls the C function c_i, and the C function call_all
// calls the Fern function f_i. Only C has a variadic function. C gets the address of each second Fern function
// from a @callback declaration.
func cSignatureSources(structs []*cType, sigs []cSignature) (fern, c string, exports []string) {
	var f, h strings.Builder
	f.WriteString("import \"std/ffi\";\n@import(\"libmix.so\", \"note_wrong\")\nfunction note_wrong(side: i32, sig: i32, arg: i32): ();\n")
	h.WriteString("#include <dlfcn.h>\n#include <stdarg.h>\n#include <stddef.h>\n#include <stdint.h>\n#include <stdio.h>\n#include <string.h>\n" +
		"static int wrong;\nint wrong_count(void) { return wrong; }\n" +
		"void note_wrong(int side, int sig, int arg) { wrong++; printf(\"%d %d %d\\n\", side, sig, arg); }\n" +
		"static volatile uint64_t cell;\nstatic __attribute__((noinline)) uint64_t opaque(uint64_t x) { cell = x; return cell; }\n")
	for _, s := range structs {
		fmt.Fprintf(&f, "@derive(ffi.CLayout)\nstruct %s { ", s.fern)
		fmt.Fprintf(&h, "%s { ", s.c)
		for i, m := range s.fields {
			if i > 0 {
				f.WriteString(", ")
			}
			fmt.Fprintf(&f, "m%d: %s", i, m.fern)
			fmt.Fprintf(&h, "%s m%d; ", m.c, i)
		}
		f.WriteString(" }\n")
		h.WriteString("};\n")
	}
	check := func(b *strings.Builder, name string, v cValue, c bool, side, sig, arg int) {
		var tests []string
		for _, l := range v.leaves {
			lit := l.fern
			if c {
				lit = l.c
			}
			tests = append(tests, name+l.path+" != "+lit)
		}
		if len(tests) > 0 {
			open, shut := "if ", ""
			if c {
				open, shut = "if (", ")"
			}
			fmt.Fprintf(b, "  %s%s%s { note_wrong(%d, %d, %d); }\n", open, strings.Join(tests, " || "), shut, side, sig, arg)
		}
	}
	// The padding of a struct and the bits above a narrow integer have no
	// defined value, so they get values that are not zero.
	makeC := func(name string, v cValue) {
		if v.typ.fields == nil {
			l := v.leaves[0]
			if l.dirty == "" {
				l.dirty = l.c
			}
			fmt.Fprintf(&h, "  %s %s = %s;\n", v.typ.c, name, l.dirty)
			return
		}
		fmt.Fprintf(&h, "  %s %s; memset(&%s, 0xa5, sizeof %s);", v.typ.c, name, name, name)
		for _, l := range v.leaves {
			fmt.Fprintf(&h, " %s%s = %s;", name, l.path, l.c)
		}
		h.WriteString("\n")
	}
	var all, calls strings.Builder
	for i, s := range sigs {
		var fps, cps, cts, fvs, cvs []string
		for k, p := range s.params {
			fps = append(fps, fmt.Sprintf("p%d: %s", k, p.typ.fern))
			cps = append(cps, fmt.Sprintf("%s p%d", p.typ.c, k))
			cts = append(cts, p.typ.c)
			fvs = append(fvs, p.fern)
			cvs = append(cvs, fmt.Sprintf("a%d", k))
		}
		if len(cps) == 0 {
			cps, cts = []string{"void"}, []string{"void"}
		}
		void := s.result.typ == cVoid

		variadic := s.fixed >= 0
		form := ""
		if variadic {
			form = fmt.Sprintf(", variadic(%d)", s.fixed)
			cps = append(cps[:s.fixed:s.fixed], "...")
		}
		fmt.Fprintf(&f, "@import(\"libmix.so\", \"c_%d\"%s)\nfunction c_%d(%s): %s;\n", i, form, i, strings.Join(fps, ", "), s.result.typ.fern)
		fmt.Fprintf(&h, "%s c_%d(%s) {\n", s.result.typ.c, i, strings.Join(cps, ", "))
		if variadic {
			fmt.Fprintf(&h, "  va_list ap; va_start(ap, p%d);\n", s.fixed-1)
			for k, p := range s.params[s.fixed:] {
				fmt.Fprintf(&h, "  %s p%d = (%s)va_arg(ap, %s);\n", p.typ.c, s.fixed+k, p.typ.c, promotedCType(p.typ))
			}
			h.WriteString("  va_end(ap);\n")
		}
		for k, p := range s.params {
			check(&h, fmt.Sprintf("p%d", k), p, true, inCCallee, i, k)
		}
		if !void {
			makeC("r", s.result)
			h.WriteString("  return r;\n")
		}
		h.WriteString("}\n")

		fmt.Fprintf(&f, "function call_%d(): () {\n  ", i)
		if !void {
			f.WriteString("let r = ")
		}
		fmt.Fprintf(&f, "c_%d(%s);\n", i, strings.Join(fvs, ", "))
		check(&f, "r", s.result, false, inFernCaller, i, -1)
		f.WriteString("}\n")
		fmt.Fprintf(&all, "  call_%d();\n", i)
		if variadic {
			continue
		}

		fmt.Fprintf(&f, "function f_%d(%s): %s {\n", i, strings.Join(fps, ", "), s.result.typ.fern)
		for k, p := range s.params {
			check(&f, fmt.Sprintf("p%d", k), p, false, inFernCallee, i, k)
		}
		if !void {
			fmt.Fprintf(&f, "  %s\n", s.result.fern)
		}
		f.WriteString("}\n")
		symbol := fmt.Sprintf("dlsym(h, \"f_%d\")", i)
		if i%2 == 1 {
			fmt.Fprintf(&f, "@callback(\"f_%d\")\nfunction entry_%d(): usize;\nfunction address_%d(): usize { entry_%d() }\n", i, i, i, i)
			symbol = fmt.Sprintf("((void*(*)(void))dlsym(h, \"address_%d\"))()", i)
			exports = append(exports, fmt.Sprintf("address_%d", i))
		} else {
			exports = append(exports, fmt.Sprintf("f_%d", i))
		}

		fmt.Fprintf(&h, "static void call_%d(void* h) {\n  %s (*fn)(%s) = (%s (*)(%s))%s;\n", i, s.result.typ.c, strings.Join(cts, ", "), s.result.typ.c, strings.Join(cts, ", "), symbol)
		for k, p := range s.params {
			makeC(fmt.Sprintf("a%d", k), p)
		}
		if !void {
			fmt.Fprintf(&h, "  %s r = ", s.result.typ.c)
		}
		fmt.Fprintf(&h, "  fn(%s);\n", strings.Join(cvs, ", "))
		check(&h, "r", s.result, true, inCCaller, i, -1)
		h.WriteString("}\n")
		fmt.Fprintf(&calls, "  call_%d(h);\n", i)
	}
	fmt.Fprintf(&f, "function check(): () {\n%s}\nfunction main(): i32 { 0 }\n", all.String())
	fmt.Fprintf(&h, "void call_all(void* h) {\n%s}\n", calls.String())
	return f.String(), h.String(), append(exports, "check")
}

const signatureLoader = `#include <dlfcn.h>
#include <stdio.h>
int main(int n, char** v) {
  void* c = dlopen("libmix.so", RTLD_NOW); void* f = dlopen(v[1], RTLD_NOW);
  if (!c || !f) { puts(dlerror()); return 100; }
  ((void (*)(void))dlsym(f, "check"))();
  ((void (*)(void*))dlsym(c, "call_all"))(f);
  puts("end");
  return ((int (*)(void))dlsym(c, "wrong_count"))() ? 1 : 0;
}
`

// CI-DARK: FERN_C_SIGNATURES_KEEP — it only keeps the sources for a person to read.

// The signatures of one batch share a library and its structs.
const signatureBatch = 100

func envCount(t *testing.T, name string, or int) int {
	t.Helper()
	text := os.Getenv(name)
	if text == "" {
		return or
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		t.Fatalf("%s=%q: %v", name, text, err)
	}
	return n
}

// Fern and C agree on random signatures, in the two directions, with the C
// side from GCC and from Clang. FERN_C_SIGNATURES gives the count, and
// FERN_C_SIGNATURES_SEED the seed of the first batch. FERN_C_SIGNATURES_KEEP
// names a directory that gets the two sources of each batch.
func TestSharedCSignatures(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the C libraries of this test are ELF shared objects")
	}
	type leg struct {
		target, cc, runner string
		env, clang         []string
	}
	gcc, qemu := e2eharness.Arm64Tooling(t)
	e2eharness.Arm64CLibc(t, gcc)
	arm := leg{target: "arm64-linux", cc: gcc, runner: qemu, clang: []string{"--target=aarch64-linux-gnu"}}
	if qemu != "" {
		arm.env = []string{"QEMU_LD_PREFIX=/usr/aarch64-linux-gnu"}
	}
	legs := []leg{arm}
	if runtime.GOARCH == "amd64" {
		host, err := exec.LookPath("gcc")
		if err != nil {
			t.Fatal(err)
		}
		legs = append(legs, leg{target: "x86-64-linux", cc: host})
	}
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Fatal(err)
	}
	batches := (envCount(t, "FERN_C_SIGNATURES", 1000) + signatureBatch - 1) / signatureBatch
	seed := envCount(t, "FERN_C_SIGNATURES_SEED", 1)
	for b := range batches {
		t.Run(fmt.Sprintf("seed-%d", seed+b), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewSource(int64(seed + b)))
			var structs []*cType
			for i := range 16 {
				structs = append(structs, randomStruct(r, i, structs))
			}
			var sigs []cSignature
			for range signatureBatch {
				sigs = append(sigs, randomSignature(r, structs))
			}
			fern, c, exports := cSignatureSources(structs, sigs)
			if keep := os.Getenv("FERN_C_SIGNATURES_KEEP"); keep != "" {
				for ext, text := range map[string]string{".fern": fern, ".c": c} {
					if err := os.WriteFile(filepath.Join(keep, fmt.Sprintf("seed-%d%s", seed+b, ext)), []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, l := range legs {
				so, out := buildImportLib(t, l.target, fern, exports...)
				if so == "" {
					t.Fatalf("%s: %s", l.target, out)
				}
				dir := filepath.Dir(so)
				write := func(name, text string) string {
					path := filepath.Join(dir, name)
					if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
					return path
				}
				compile := func(cc string, args ...string) {
					if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
						t.Fatalf("%s: %v\n%s", cc, err, out)
					}
				}
				mix, bin := write("mix.c", c), filepath.Join(dir, "loader")
				compile(l.cc, "-o", bin, write("loader.c", signatureLoader), "-ldl")
				for _, cc := range [][]string{{l.cc}, append([]string{clang}, l.clang...)} {
					compile(cc[0], append(cc[1:], "-O2", "-shared", "-fPIC", "-o", filepath.Join(dir, "libmix.so"), mix, "-ldl")...)
					cmd := exec.Command(bin, so)
					if l.runner != "" {
						cmd = exec.Command(l.runner, bin, so)
					}
					cmd.Env = append(append(os.Environ(), l.env...), "LD_LIBRARY_PATH="+dir)
					out, err := cmd.CombinedOutput()
					if err != nil || string(out) != "end\n" {
						t.Errorf("%s with %s: %v\n%s", l.target, filepath.Base(cc[0]), err, describeWrong(string(out), sigs))
					}
				}
			}
		})
	}
}

// describeWrong puts the signature beside each of the first lines of note_wrong.
func describeWrong(out string, sigs []cSignature) string {
	sides := []string{"a C callee gets", "a Fern caller gets", "a Fern callee gets", "a C caller gets"}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var b strings.Builder
	for i, line := range lines {
		if i == 10 {
			fmt.Fprintf(&b, "and %d more lines\n", len(lines)-i)
			break
		}
		var side, sig, arg int
		if n, _ := fmt.Sscanf(line, "%d %d %d", &side, &sig, &arg); n != 3 || side >= len(sides) || sig >= len(sigs) {
			fmt.Fprintln(&b, line)
			continue
		}
		what := fmt.Sprintf("argument %d", arg)
		if arg < 0 {
			what = "the result"
		}
		fmt.Fprintf(&b, "%s a wrong value for %s of signature %d: %s\n", sides[side], what, sig, sigs[sig])
	}
	return b.String()
}
