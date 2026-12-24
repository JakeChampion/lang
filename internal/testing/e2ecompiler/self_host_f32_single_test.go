package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const f32SingleProgram = `import "std/f32";
@noinline function dot(xs: f32[], ys: f32[]): f32 {
  let sum = 0.0f32;
  for i in 0..xs.len() { sum += xs[i] * ys[i]; }
  return sum;
}
@noinline function mixed(xs: f32[], scale: f64): f64 {
  let p = xs[0] * xs[1];
  return p as f64 * scale;
}
@noinline function wide(a: f64, b: f64): f32 { return (a * b) as f32; }
@noinline function kept(xs: f32[]): f32[] {
  let out: f32[] = [];
  for i in 0..xs.len() { out = out.append(xs[i] / 3.0f32 - xs[0]); }
  return out;
}
@noinline function largest(xs: f32[]): i32 {
  let best = xs[0];
  let at = 0;
  for i in 1..xs.len() {
    if (xs[i] > best) { best = xs[i]; at = i; }
  }
  return at;
}
@noinline function norm(xs: f32[]): f32 {
  let sum = 0.0f32;
  for i in 0..xs.len() { sum += xs[i] * xs[i]; }
  return sum.sqrt();
}
@noinline function horner(xs: f32[], x: f32): f32 {
  let r = xs[0];
  for i in 1..xs.len() { r = r.mul_add(x, xs[i]); }
  return r;
}
@noinline function ramp(xs: f32[]): f32[] {
  let out: f32[] = [];
  for i in 0..xs.len() { out = out.append(i as f32 * -xs[i].abs()); }
  return out;
}
@noinline function wrapped(t: f32, dt: f32): f32 {
  let r = t / dt;
  return if (r >= dt) { r - dt } else { r };
}
@noinline function swept(t: f32, dt: f32, n: i32): f32 {
  let acc = 0.0f32;
  for i in 0..n {
    if (t < dt) { acc += t / dt; }
    t += dt;
  }
  return acc;
}
@noinline function below(x: f32, limit: f32): boolean { return x < limit; }
function main(): i32 {
  let xs: f32[] = [1.5f32, 0.1f32, 16777216.0f32, 3.0f32];
  let ys: f32[] = [0.3f32, 7.0f32, 1.0f32, 0.1f32];
  let third = 1.0f32 / 3.0f32;
  print(f32_bits(dot(xs, ys)).to_string() + " " + mixed(xs, 3.0).to_string() + " " + f32_bits(wide(third as f64, 3.0)).to_string());
  let k = kept(xs);
  print(f32_bits(k[0]).to_string() + " " + f32_bits(k[1]).to_string() + " " + f32_bits(k[2]).to_string() + " " + f32_bits(k[3]).to_string());
  let m = ramp(ys);
  print(largest(ys).to_string() + " " + f32_bits(norm(ys)).to_string() + " " + f32_bits(horner(ys, third)).to_string() + " " + f32_bits(m[1]).to_string() + " " + f32_bits(m[3]).to_string());
  print(f32_bits(wrapped(ys[1], ys[0])).to_string() + " " + f32_bits(wrapped(ys[3], ys[0])).to_string());
  print(f32_bits(swept(ys[3], ys[0], 40)).to_string() + " " + below(ys[3], ys[0]).to_string() + " " + below(ys[1], ys[0]).to_string());
  return 0;
}
`

// A chain of f32 values stays in single precision on a native target. An
// f64 operation with a later conversion to f32 keeps its f64 instruction:
// its operands are not f32 values, so one f32 operation rounds differently.
// A compare, a square root, a product with a sum, a negate, an absolute value
// and an integer conversion in such a chain are single also. A parameter of
// type f32 is an f32 value. It gets its single copy for an operation in a
// loop, and for an operation with an operand that is single already.
func TestSelfHostF32SingleChain(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(f32SingleProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	interp, err := exec.Command(e2eharness.BuildLangBinForInterp(t), "-interp", src).Output()
	if err != nil {
		t.Fatalf("the Go interpreter: %v", err)
	}
	want := string(interp)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			if target != "wasm32-wasi" {
				raw, err := os.ReadFile(cli.emit(t, src, target))
				if err != nil {
					t.Fatal(err)
				}
				single := map[string]string{"mul": `(?m)^\s+mulss\s`, "add": `(?m)^\s+addss\s`, "div": `(?m)^\s+divss\s`, "sub": `(?m)^\s+subss\s`}
				double := map[string]string{"mul": `(?m)^\s+mulsd\s`, "add": `(?m)^\s+addsd\s`}
				convert := `(?m)^\s+cvts[sd]2s[sd]\s`
				if target == "arm64-linux" {
					single = map[string]string{"mul": `(?m)^\s+fmul s`, "add": `(?m)^\s+fadd s`, "div": `(?m)^\s+fdiv s`, "sub": `(?m)^\s+fsub s`}
					double = map[string]string{"mul": `(?m)^\s+fmul d`, "add": `(?m)^\s+fadd d`}
					convert = `(?m)^\s+fcvt\s`
				}
				has := func(fn, re string) bool {
					return regexp.MustCompile(re).MatchString(tailCallBody(t, string(raw), fn))
				}
				for _, op := range []string{"mul", "add"} {
					if !has("dot", single[op]) || has("dot", double[op]) {
						t.Errorf("dot does not do its %s in single precision:\n%s", op, tailCallBody(t, string(raw), "dot"))
					}
				}
				// The zero becomes an f32 one time and the result becomes an f64 one time.
				if n := len(regexp.MustCompile(convert).FindAllString(tailCallBody(t, string(raw), "dot"), -1)); n > 2 {
					t.Errorf("dot has %d conversions, want 2 at most:\n%s", n, tailCallBody(t, string(raw), "dot"))
				}
				for _, op := range []string{"div", "sub"} {
					if !has("kept", single[op]) {
						t.Errorf("kept does not do its %s in single precision:\n%s", op, tailCallBody(t, string(raw), "kept"))
					}
				}
				if !has("mixed", single["mul"]) || !has("mixed", double["mul"]) {
					t.Errorf("mixed needs one f32 product and one f64 product:\n%s", tailCallBody(t, string(raw), "mixed"))
				}
				if has("wide", single["mul"]) || !has("wide", double["mul"]) {
					t.Errorf("wide multiplies two f64 values, so its product is an f64 product:\n%s", tailCallBody(t, string(raw), "wide"))
				}
				// What each function must have, and how many conversions it can have.
				// A parameter becomes an f32 one time, and each of norm, horner,
				// wrapped and swept gives its result as an f64. The compare of below
				// reads two parameters only, so it stays an f64 compare.
				forms := []struct {
					fn, want, wide string
					conversions    int
				}{
					{"largest", `(?m)^\s+ucomiss\s`, `(?m)^\s+ucomisd\s`, 0},
					{"norm", `(?m)^\s+sqrtss\s`, `(?m)^\s+sqrtsd\s`, 1},
					{"horner", `(?m)^\s+vfmadd2[13][13]ss\s`, `(?m)^\s+vfmadd2[13][13]sd\s`, 2},
					{"ramp", `(?m)^\s+cvtsi2ss\s`, `(?m)^\s+cvtsi2sd\s`, 0},
					{"wrapped", `(?m)^\s+ucomiss\s`, `(?m)^\s+ucomisd\s`, 3},
					{"swept", `(?m)^\s+divss\s`, `(?m)^\s+(divsd|ucomisd)\s`, 3},
					{"below", `(?m)^\s+ucomisd\s`, `(?m)^\s+ucomiss\s`, 0},
				}
				if target == "arm64-linux" {
					forms[0].want, forms[0].wide = `(?m)^\s+fcmp s`, `(?m)^\s+fcmp d`
					forms[1].want, forms[1].wide = `(?m)^\s+fsqrt s`, `(?m)^\s+fsqrt d`
					forms[2].want, forms[2].wide = `(?m)^\s+fmadd s`, `(?m)^\s+fmadd d`
					forms[3].want, forms[3].wide = `(?m)^\s+scvtf s\d+, `, `(?m)^\s+scvtf d`
					forms[4].want, forms[4].wide = `(?m)^\s+fcmp s`, `(?m)^\s+fcmp d`
					forms[5].want, forms[5].wide = `(?m)^\s+fdiv s`, `(?m)^\s+(fdiv|fcmp) d`
					forms[6].want, forms[6].wide = `(?m)^\s+fcmp d`, `(?m)^\s+fcmp s`
				}
				for _, f := range forms {
					body := tailCallBody(t, string(raw), f.fn)
					if !has(f.fn, f.want) || has(f.fn, f.wide) {
						t.Errorf("%s does not have its single form %s:\n%s", f.fn, f.want, body)
					}
					if n := len(regexp.MustCompile(convert).FindAllString(body, -1)); n > f.conversions {
						t.Errorf("%s has %d conversions, want %d at most:\n%s", f.fn, n, f.conversions, body)
					}
				}
			}
			var cmd *exec.Cmd
			switch target {
			case "x86-64-linux":
				cmd = runX86_64Bin(cli.runner, cli.x86Binary(t, src))
			case "arm64-linux":
				_, qemu := arm64Tooling(t)
				cmd = runArm64Bin(qemu, cli.arm64Binary(t, src))
			default:
				cmd = exec.Command("wasmtime", "run", cli.emit(t, src, target))
			}
			out, err := cmd.CombinedOutput()
			if err != nil || string(out) != want {
				t.Fatalf("%s: %v: %s, want %s", target, err, out, want)
			}
		})
	}
}
