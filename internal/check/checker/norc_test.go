package checker

import (
	"fmt"
	"strings"
	"testing"
)

func TestNoRCAcceptsScalarCode(t *testing.T) {
	src := `const UART: usize = 4096;
@norc
function split(n: i32): (i32, i64) {
  if (n > 9) {
    return split(n - 1);
  }
  return (n, 1i64);
}
@norc
function joined(n: i32): i32 {
  let (a, b) = split(n);
  split(a);
  return a + b as i32;
}
@norc
function put(b: i32): () {
  unsafe {
    while ((__mmio_load32(UART + 24) & 32) != 0) {
    }
    __mmio_store8(UART, b);
  }
}
@norc
function sum(n: i32): i32 {
  let t = 0;
  let i = 0;
  while (i < n) {
    t += i;
    i += 1;
  }
  put(t);
  return t as i32;
}
@norc
function run_user(frame: usize): i64 {
  unsafe {
    let kind = __user_run(frame);
    __atomic_store("64.release", frame, kind);
    return kind;
  }
}
@norc
function gain(p: usize, k: f32): f32 {
  unsafe {
    let x: f32 = f32_from_bits(__load_i32(p));
    let y: f32 = __fma_f32(x, k, 0.5f32);
    __store_i32(p, f32_bits(y));
    let wide: f64 = f64_from_bits(f64_bits(y as f64));
    let root: f64 = __sqrt_f64(__abs_f64(wide));
    return (__floor_f64(root) + __ceil_f64(root) + __round_f64(root) + __trunc_f64(root) + __fma_f64(root, 2.0, 1.0)) as f32;
  }
}
@norc
function clipped(x: f32): f32 {
  let top = if (x > 1.0f32) { 1.0f32 } else { x };
  return if (top < -1.0f32) { -1.0f32 } else if (top != top) { 0.0f32 } else { top };
}
@norc
function counted(p: usize, n: i32): i64 {
  let t = 0i64;
  for i in 0..n {
    unsafe { t += __load_i64(p + i as usize * 8); }
  }
  for i in 1..=2 {
    t += i as i64;
  }
  return t;
}
const PLAIN: i32 = 0;
@norc
function wave(kind: i32, t: f32): f32 {
  let scale = match (kind) { 0 => 1.0f32, 1 => 2.0f32, _ => 0.0f32 };
  match (kind) {
    PLAIN => { return t; },
    n @ 2..5 => { return scale * n as f32; },
    _ => { return scale; }
  }
}
@norc
function (n: i32) half(): i32 {
  return n / 2;
}
@norc
function (n: i64) half(): i32 {
  return 2;
}
@norc
function (x: f32) next(): f32 {
  return x + 1.0f32;
}
@norc
function halved(n: i32): i32 {
  return (n.half() as f32).next() as i32 + 6.half() + 5000000000.half();
}
@norc
function after_shadow(): i32 {
  if (true) { let sum = 1; }
  return sum(2);
}
function main(): i32 { return sum(5) - 10; }
`
	if errs := checkErrors(t, src); len(errs) != 0 {
		t.Fatalf("scalar @norc code refused: %v", errs)
	}
}

func TestNoRCCallsDirectCImports(t *testing.T) {
	const head = `@import("libc.so.6", "write")
function c_write(fd: i32, data: usize, len: usize): i64;
@import("libc.so.6", "sqrt")
function c_sqrt(x: f64): f64;
@import("libc.so.6", "seven")
function c_seven(a: usize, b: usize, c: usize, d: usize, e: usize, f: usize, g: usize): ();
@norc
function work(at: usize): () {
  `
	const tail = `
}
function main(): i32 { return 0; }
`
	if errs := checkErrors(t, head+"let n = c_write(1, at, 1 as usize);"+tail); len(errs) != 0 {
		t.Fatalf("a direct C import refused: %v", errs)
	}
	for _, call := range []string{"let r = c_sqrt(1.0);", "c_seven(at, at, at, at, at, at, at);"} {
		errs := checkErrors(t, head+call+tail)
		if len(errs) != 1 || errs[0].ErrCode != "E102" || !strings.Contains(errs[0].Msg, "C imports of at most six integers") {
			t.Errorf("%s: want one E102 about C imports, got %v", call, errs)
		}
	}
}

func TestNoRCRefusesEachBreach(t *testing.T) {
	src := `function helper(x: i32): i32 {
  return x + 1;
}
@norc
function f(s: string, n: i32): i32 {
  let xs: i32[] = [1, 2];
  let t = "hi";
  let u = helper(n);
  for x in xs {
    u += x;
  }
  return u + xs.len();
}
@norc
function g(n: i32): i32 {
  match (n) {
    0 => { return 1; },
    other => { return other; }
  }
}
function (n: i32) plain(): i32 {
  return n;
}
@norc
function (n: i32) marked(): i32 {
  return n;
}
@norc
function k(n: i32): i32 {
  return n.marked() + n.plain();
}
@norc
function first[T](x: i32): i32 {
  return x;
}
struct Box { v: i32, w: i32 }
@norc
function (b: Box) get(): i32 {
  return 1;
}
function main(): i32 { return f("a", 1) + g(1); }
`
	want := []struct{ pos, fn, msg string }{
		{"5:12", "f", `takes "s" of type string, which is not a scalar`},
		{"6:3", "f", `declares "xs" of type i32[], which is not a scalar`},
		{"6:19", "f", "may not use an array literal"},
		{"7:11", "f", "may not use a string"},
		{"8:17", "f", "may call only `@norc` functions, C imports of at most six integers and the raw memory intrinsics, not \"helper\""},
		{"9:3", "f", "may not use a `for` loop that iterates a value; use a range or `while`"},
		{"12:20", "f", "may call a method only when it is a `@norc` method of a scalar, not \"len\""},
		{"18:5", "g", "may not use a `match` arm that is not a literal or `_`"},
		{"30:30", "k", "may call a method only when it is a `@norc` method of a scalar, not \"plain\""},
		{"33:1", "first", "must be a plain function or a method of a scalar, and not generic"},
		{"38:1", "get", "must be a plain function or a method of a scalar, and not generic"},
	}
	errs := checkErrors(t, src)
	got := map[string]string{}
	for _, e := range errs {
		if e.ErrCode == "E102" {
			got[e.Pos.String()] = e.Msg
		}
	}
	for _, w := range want {
		msg, ok := got[w.pos]
		if !ok || !strings.HasSuffix(msg, w.msg) || !strings.HasPrefix(msg, "`@norc` function \""+w.fn+"\" ") {
			t.Errorf("at %s: got %q, want E102 ending %q (all: %v)", w.pos, msg, w.msg, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %d E102 diagnostics, want %d: %v", len(got), len(want), got)
	}
}

func TestNoRCRefusesAMethod(t *testing.T) {
	src := `struct Box { v: i32, w: i32 }
@norc
function (b: Box) get(): i32 {
  return 1;
}
function main(): i32 { return 0; }
`
	for _, e := range checkErrors(t, src) {
		if e.ErrCode == "E102" && strings.HasSuffix(e.Msg, "must be a plain function or a method of a scalar, and not generic") {
			return
		}
	}
	t.Error("a @norc method was accepted")
}

func TestNoRCRefusesFunctionValues(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"shadowed callee", "let allowed = allocating; return allowed();", "may not call a function value"},
		{"inferred function value", "let value = allowed; return 0;", `uses "allowed" of type () => i32, which is not a scalar`},
		{"bare function value", "allowed; return 0;", `uses "allowed" of type () => i32, which is not a scalar`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "@norc\nfunction allowed(): i32 { return 1; }\n" +
				"function allocating(): i32 { let xs = [1]; return xs.len(); }\n" +
				"@norc\nfunction bad(): i32 { " + tc.body + " }\n" +
				"function main(): i32 { return 0; }\n"
			errs := checkErrors(t, src)
			for _, err := range errs {
				if err.ErrCode == "E102" && strings.HasSuffix(err.Msg, tc.want) {
					return
				}
			}
			t.Fatalf("want E102 ending %q, got %v", tc.want, errs)
		})
	}
}

func TestNoRCRefusesNonScalarReads(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prelude string
		body    string
		want    string
	}{
		{"enum", "enum Kind { One, Two }", "One;", `uses "One" of type Kind, which is not a scalar`},
		{"constant after local scope", `const text: string = "heap";`, "if (true) { let text = 1; } text;", `uses "text" of type string, which is not a scalar`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := tc.prelude + "\n@norc\nfunction bad(): i32 { " + tc.body +
				" return 0; }\nfunction main(): i32 { return 0; }\n"
			errs := checkErrors(t, src)
			if len(errs) != 1 || errs[0].ErrCode != "E102" || !strings.HasSuffix(errs[0].Msg, tc.want) {
				t.Fatalf("want one E102 ending %q, got %v", tc.want, errs)
			}
		})
	}
}

func TestEarlyHookRules(t *testing.T) {
	const main = "\nfunction main(): i32 { return 0; }\n"
	ok := "@early\nfunction setup(): () {\n  unsafe { __sysreg_write(\"tpidr_el1\", 1i64); }\n}" + main
	if errs := checkErrors(t, ok); len(errs) != 0 {
		t.Fatalf("a well-formed @early hook refused: %v", errs)
	}
	for name, c := range map[string]struct{ src, want string }{
		"a parameter":   {"@early\nfunction h(n: i32): () {}" + main, "must take no parameters and return ()"},
		"a result":      {"@early\nfunction h(): i32 { return 1; }" + main, "must take no parameters and return ()"},
		"two hooks":     {"@early\nfunction a(): () {}\n@early\nfunction b(): () {}" + main, "is a second hook"},
		"implies @norc": {"@early\nfunction h(): () { let s = \"x\"; }" + main, "`@early` function \"h\""},
	} {
		errs := checkErrors(t, c.src)
		if len(errs) == 0 || !strings.Contains(fmt.Sprint(errs), c.want) {
			t.Errorf("%s: errors %v, want %q", name, errs, c.want)
		}
	}
}

func TestSecondaryEntryRules(t *testing.T) {
	const main = "\nfunction main(): i32 { return 0; }\n"
	if errs := checkErrors(t, "@secondary\nfunction run(context: usize): () {}"+main); len(errs) != 0 {
		t.Fatalf("a well-formed @secondary entry refused: %v", errs)
	}
	for name, c := range map[string]struct{ src, want string }{
		"no parameter":  {"@secondary\nfunction s(): () {}" + main, "must take one usize, the context id, and return ()"},
		"an i32":        {"@secondary\nfunction s(n: i32): () {}" + main, "must take one usize, the context id, and return ()"},
		"a result":      {"@secondary\nfunction s(c: usize): i32 { return 1; }" + main, "must take one usize, the context id, and return ()"},
		"two entries":   {"@secondary\nfunction a(c: usize): () {}\n@secondary\nfunction b(c: usize): () {}" + main, "is a second entry"},
		"implies @norc": {"@secondary\nfunction s(c: usize): () { let t = \"x\"; }" + main, "`@secondary` function \"s\""},
	} {
		errs := checkErrors(t, c.src)
		if len(errs) == 0 || !strings.Contains(fmt.Sprint(errs), c.want) {
			t.Errorf("%s: errors %v, want %q", name, errs, c.want)
		}
	}
}

func TestInterruptRecursion(t *testing.T) {
	const main = "\nfunction main(): i32 { return 0; }\n"
	const twice = "@norc\nfunction (n: i64) twice(): i64 { return n * 2i64; }\n@norc\nfunction (n: i32) twice(): i32 { return (n as i64).twice() as i32; }\n"
	if errs := checkErrors(t, twice+"@interrupt(\"irq\")\nfunction h(): () { let a = 1i32; let b = a.twice() + a.twice(); }"+main); len(errs) != 0 {
		t.Fatalf("a handler with no recursion refused: %v", errs)
	}
	const loop = "@norc\nfunction again(n: i64): i64 { return if (n == 0i64) { 0i64 } else { again(n - 1i64) }; }\n"
	if errs := checkErrors(t, loop+main); len(errs) != 0 {
		t.Fatalf("a recursion that no handler reaches refused: %v", errs)
	}
	for name, c := range map[string]struct{ src, want string }{
		"the handler itself": {"@interrupt(\"irq\")\nfunction h(): () { h(); }" + main, "function \"h\" reaches \"h\", which can call itself again"},
		"a function":         {loop + "@interrupt(\"irq\")\nfunction h(): () { let n = again(3i64); }" + main, "function \"h\" reaches \"again\", which can call itself again"},
		"a method":           {"@norc\nfunction (n: i64) down(): i64 { return (n - 1i64).down(); }\n@interrupt(\"irq\")\nfunction h(): () { let n = 3i64; let m = n.down(); }" + main, "function \"h\" reaches \"down\", which can call itself again"},
	} {
		errs := checkErrors(t, c.src)
		if len(errs) != 1 || !strings.Contains(fmt.Sprint(errs), c.want) {
			t.Errorf("%s: errors %v, want one with %q", name, errs, c.want)
		}
	}
}

func TestNoRCStructOfOneInteger(t *testing.T) {
	const main = "\nfunction main(): i32 { return 0; }\n"
	ok := `struct Reg { at: usize }
@norc
function (r: Reg) next(): Reg { return Reg { at: r.at + 4 }; }
@norc
function f(r: Reg): usize { let s: Reg = r.next(); return s.at; }` + main
	if errs := checkErrors(t, ok); len(errs) != 0 {
		t.Fatalf("a struct of one integer refused: %v", errs)
	}
	for name, decl := range map[string]string{
		"a float":     "struct Reg { at: f64 }",
		"two fields":  "struct Reg { at: usize, n: i32 }",
		"a narrow":    "struct Reg { at: u8 }",
		"a secret":    "@secret struct Reg { at: usize }",
		"a finalizer": "trait Drop { function (self: Self) drop(): (); }\nstruct Reg { at: usize }\nimpl Drop for Reg { function (self: Self) drop(): () {} }",
	} {
		errs := checkErrors(t, decl+"\n@norc\nfunction f(r: Reg): i32 { return 1; }"+main)
		found := false
		for _, e := range errs {
			found = found || e.ErrCode == "E102" && strings.HasSuffix(e.Msg, `takes "r" of type Reg, which is not a scalar`)
		}
		if !found {
			t.Errorf("%s: want E102, got %v", name, errs)
		}
	}
}
