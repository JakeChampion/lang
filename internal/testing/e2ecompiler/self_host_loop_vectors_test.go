package e2ecompiler

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const (
	vectorPrograms = 24
	vectorLoops    = 6
	vectorLengths  = 38
)

var vectorTypes = []string{"i32", "u32", "i64", "u64", "f32", "f64", "u8", "i16", "u16"}

var vectorWidths = map[string]int{"i32": 32, "u32": 32, "i64": 64, "u64": 64, "u8": 8, "i16": 16, "u16": 16}

type vectorArray struct{ name, elem, offset string }

// loopWriter makes the source of counted loops over arrays.
type loopWriter struct{ *rand.Rand }

func (w loopWriter) pick(from ...string) string { return from[w.Intn(len(from))] }

func (w loopWriter) literal(t string) string {
	switch t {
	case "f64":
		return w.pick("0.0", "1.5", "-2.25", "0.1", "-0.0", "3.0")
	case "f32":
		return "(" + w.literal("f64") + " as f32)"
	}
	return "(" + w.pick("0", "1", "2", "3", "7", "31", "100", "255") + " as " + t + ")"
}

func (w loopWriter) value(t string, arrays []vectorArray, depth int) string {
	if depth == 0 || w.Intn(4) == 0 {
		for _, k := range w.Perm(len(arrays)) {
			if arrays[k].elem == t && w.Intn(5) > 0 {
				return arrays[k].name + "[i" + arrays[k].offset + "]"
			}
		}
		if t == "i32" && w.Intn(3) == 0 {
			return "i"
		}
		if w.Intn(2) == 0 {
			return "k_" + t
		}
		return w.literal(t)
	}
	next := func(of string) string { return w.value(of, arrays, depth-1) }
	if w.Intn(3) == 0 {
		if from := w.pick(vectorTypes...); from != t {
			return "(" + next(from) + " as " + t + ")"
		}
	}
	if t == "f32" || t == "f64" {
		if w.Intn(10) == 0 {
			return "(-" + next(t) + ")"
		}
		return "(" + next(t) + " " + w.pick("+", "-", "*", "/") + " " + next(t) + ")"
	}
	op := w.pick("+", "-", "*", "&", "|", "^", "<<", ">>")
	if op == "<<" || op == ">>" {
		return fmt.Sprintf("(%s %s %d)", next(t), op, w.Intn(vectorWidths[t]))
	}
	return "(" + next(t) + " " + op + " " + next(t) + ")"
}

// test gives a condition on the elements of one pass.
func (w loopWriter) test(arrays []vectorArray, depth int) string {
	next := func() string { return w.test(arrays, depth-1) }
	if depth > 0 {
		switch w.Intn(6) {
		case 0:
			return "(" + next() + " && " + next() + ")"
		case 1:
			return "(" + next() + " || " + next() + ")"
		case 2:
			return "!" + next()
		}
	}
	if w.Intn(12) == 0 {
		return "yes"
	}
	t := w.pick(vectorTypes...)
	return "(" + w.value(t, arrays, 1) + " " + w.pick("<", "<=", ">", ">=", "==", "!=") + " " + w.value(t, arrays, w.Intn(2)) + ")"
}

// branches puts what `leaf` makes behind tests.
func (w loopWriter) branches(arrays []vectorArray, depth int, leaf func() string) string {
	next := func() string { return w.branches(arrays, depth-1, leaf) }
	if depth == 0 {
		return leaf()
	}
	switch w.Intn(5) {
	case 0:
		return leaf()
	case 1:
		return next() + " " + next()
	case 2:
		return "if " + w.test(arrays, 2) + " { " + next() + " } else { " + next() + " }"
	}
	return "if " + w.test(arrays, 2) + " { " + next() + " }"
}

// extreme gives a statement that keeps the smallest or the largest value.
func (w loopWriter) extreme(value string) string {
	op := w.pick("<", ">", "<=", ">=")
	return w.pick(
		"if "+value+" "+op+" t { t = "+value+"; }",
		"let e = "+value+"; if t "+op+" e { t = e; }",
		"let e = "+value+"; t = if t "+op+" e { t } else { e };")
}

// loop gives the function `name` with one loop, and a statement that calls it
// for each length.
func (w loopWriter) loop(name string) (string, string) {
	var arrays []vectorArray
	for k := range 1 + w.Intn(3) {
		arrays = append(arrays, vectorArray{fmt.Sprintf("a%d", k), w.pick(vectorTypes...), w.pick("", "", "", " + off", " + 1")})
	}
	inputs := len(arrays)
	writes, sums := w.Intn(3) > 0, w.Intn(3) == 0
	sums = sums || !writes
	elem := w.pick(vectorTypes...)
	var params, args, before, body, results []string
	from := w.pick("0", "1", "lo")
	// One array can be two arguments, and the loop then writes a copy of it.
	sharing := w.Intn(4) == 0
	shared := ""
	if sharing {
		shared = fmt.Sprintf("let s = fill_%s(n + 4, %d); ", elem, w.Intn(99))
	}
	if writes && sharing {
		params = append(params, "whole: "+elem+"[]")
		args = append(args, "s")
		before = append(before, "let c = whole;")
	} else if writes {
		params = append(params, "own c: "+elem+"[]")
		args = append(args, fmt.Sprintf("fill_%s(n + 4, %d)", elem, w.Intn(99)))
	}
	if writes {
		if w.Intn(3) == 0 {
			arrays = append(arrays, vectorArray{"c", elem, w.pick("", "", " + 1", " + 3", " - 1")})
			if arrays[inputs].offset == " - 1" {
				from = "1"
			}
		}
		results = append(results, "hash_"+elem+"(c)")
	}
	for _, a := range arrays[:inputs] {
		params = append(params, a.name+": "+a.elem+"[]")
		if sharing && a.elem == elem {
			args = append(args, "s")
		} else {
			args = append(args, fmt.Sprintf("fill_%s(n + 4, %d)", a.elem, w.Intn(99)))
		}
	}
	nested := 2 * w.Intn(2)
	if writes {
		body = append(body, w.branches(arrays, nested, func() string {
			return "c = c.with(i, " + w.value(elem, arrays, 1+w.Intn(3)) + ");"
		}))
	}
	if sums {
		t := w.pick("i32", "u32", "i64", "u64", "u8", "i16", "u16")
		before = append(before, fmt.Sprintf("let t: %s = %d;", t, w.Intn(90)))
		op := w.pick("+", "-", "*", "^", "&", "|")
		step := func() string { return fmt.Sprintf("t = t %s %s;", op, w.value(t, arrays[:inputs], 1+w.Intn(3))) }
		if w.Intn(3) == 0 {
			body = append(body, w.extreme(w.value(t, arrays[:inputs], 1+w.Intn(2))))
		} else {
			body = append(body, w.branches(arrays[:inputs], nested, step))
		}
		results = append(results, "t as u64")
	}
	w.Shuffle(len(body), func(i, j int) { body[i], body[j] = body[j], body[i] })
	params = append(params, "n: i32", "lo: i32", "off: i32")
	args = append(args, "n", fmt.Sprint(w.Intn(4)), fmt.Sprint(w.Intn(3)))
	for _, t := range vectorTypes {
		params = append(params, "k_"+t+": "+t)
		args = append(args, w.literal(t))
	}
	params = append(params, "yes: bool")
	args = append(args, w.pick("true", "false"))
	to := w.pick("..n", "..n", "..=n", "..a0.len() - 4")
	head := fmt.Sprintf("@noinline\nfunction %s(%s): u64 {\n  %s\n  for i in %s%s {\n    %s\n  }\n  let h: u64 = 7u64;\n", name, strings.Join(params, ", "), strings.Join(before, " "), from, to, strings.Join(body, "\n    "))
	for _, r := range results {
		head += "  h = mix(h, " + r + ");\n"
	}
	return head + "  h\n}\n", fmt.Sprintf("  for n in 0..%d { %sprint(f\"%s {n} {%s(%s)}\"); }\n", vectorLengths, shared, name, name, strings.Join(args, ", "))
}

func (w loopWriter) program() string {
	var b strings.Builder
	b.WriteString(`function mix(h: u64, x: u64): u64 {
  ((h ^ x) * 1099511628211u64) ^ (h >> 29)
}

function bits(x: f64): u64 {
  if x != x { 5u64 } else { __u64x2_lane(__f64x2_to_bits(__f64x2_splat(x)), 0) }
}
`)
	for _, t := range vectorTypes {
		made, word := "(v >> 24) as "+t, "x as u64"
		if t[0] == 'f' {
			made, word = "((v >> 40) as i32) as "+t+" / (8.0 as "+t+")", "bits(x as f64)"
		}
		fmt.Fprintf(&b, `
@noinline
function fill_%[1]s(n: i32, seed: i32): %[1]s[] {
  let out: %[1]s[] = [];
  let v: i64 = seed as i64;
  for i in 0..n {
    v = v * 6364136223846793005i64 + 1442695040888963407i64;
    out = out.append(%[2]s);
  }
  out
}

@noinline
function hash_%[1]s(xs: [%[1]s]): u64 {
  let h: u64 = 1469598103934665603u64;
  for x in xs {
    h = mix(h, %[3]s);
  }
  h
}
`, t, made, word)
	}
	var calls strings.Builder
	for k := range vectorLoops {
		f, call := w.loop(fmt.Sprintf("f%d", k))
		b.WriteString("\n" + f)
		calls.WriteString(call)
	}
	return b.String() + "\nfunction main(): i32 {\n" + calls.String() + "  0\n}\n"
}

func outputOf(t *testing.T, cmd *exec.Cmd) string {
	t.Helper()
	out, err := cmd.Output()
	if err != nil {
		t.Errorf("%v: %v", cmd.Args, err)
	}
	return string(out)
}

// A loop that the compiler does several passes at a time gives what the
// interpreter gives, for each length up to some vector passes (#22570).
func TestSelfHostLoopVectorsAgainstTheInterpreter(t *testing.T) {
	cli := buildSelfHostCLI(t)
	_, qemu := arm64Tooling(t)
	done := make([]int, vectorPrograms)
	t.Run("programs", func(t *testing.T) {
		for seed := range vectorPrograms {
			t.Run(fmt.Sprintf("seed%d", seed), func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				src := filepath.Join(dir, "main.fern")
				text := loopWriter{rand.New(rand.NewSource(int64(seed)))}.program()
				if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				_, stderr, code := arrayReportCLI(t, text, nil, "-O", "-q", "-target", "x86-64-linux", "-remarks", "vectors", "-o", filepath.Join(dir, "remarked"))
				if code != 0 {
					t.Fatalf("exit %d\n%s", code, stderr)
				}
				done[seed] = strings.Count(stderr, "[vectors/vectorized]")
				want := outputOf(t, exec.Command(e2eharness.SelfHostCLI(t), "-interp", "-stdlib", e2eharness.SelfHostStdlibRoot(t), src))
				wasm := filepath.Join(dir, "main.wasm")
				if out, err := e2eharness.SelfHostCompileCmd(t, e2eharness.TargetWasm32Wasi, src, wasm).CombinedOutput(); err != nil {
					t.Fatalf("compile for wasm: %v\n%s", err, out)
				}
				for target, cmd := range map[string]*exec.Cmd{
					"x86-64-linux": runX86_64Bin(cli.runner, cli.x86Binary(t, src)),
					"arm64-linux":  runArm64Bin(qemu, cli.arm64Binary(t, src)),
					"wasm32-wasi":  e2eharness.RunWasmCore(t, wasm),
				} {
					got := strings.Split(outputOf(t, cmd), "\n")
					for i, line := range strings.Split(want, "\n") {
						if i >= len(got) || got[i] != line {
							t.Errorf("%s: line %d is not %q\n%s", target, i+1, line, text)
							break
						}
					}
				}
			})
		}
	})
	total := 0
	for _, n := range done {
		total += n
	}
	if total < vectorPrograms {
		t.Errorf("the programs have %d loops with vector code, want %d or more", total, vectorPrograms)
	}
}
