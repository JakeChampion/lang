package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// tok_at, text_at and args_at lend their result: each value that they return
// is a part of the borrowed parameter p or defs, or a constant. either
// returns a part of one of two parameters, and take_first a part of a
// parameter that it consumes, so neither lends. kept_past_update keeps a lent
// result past an update of the array that it is lent from. returned and
// stored keep lent results past the frame that owns the argument.
// other_slot grows a slot of its record while it keeps a part that is lent
// from another slot, and same_slot grows the slot that its lent part comes
// from: neither copies.
const lentReturnsProg = `struct Tok { kind: i32, text: string }
struct Par { toks: Tok[], pos: i32 }
struct Ins { kind: i32, args: i32[] }
struct Bag { name: string, items: i32[], rows: i32[][], tag: i32, size: i32 }

@noinline function tok_at(p: Par, i: i32): Tok {
    return p.toks[i];
}

@noinline function text_at(p: Par, i: i32): string {
    if (i < p.toks.len()) {
        return tok_at(p, i).text;
    }
    return "";
}

@noinline function args_at(defs: Ins[], v: i32): i32[] {
    if (v < 0 || v >= defs.len()) {
        return [];
    }
    return defs[v].args;
}

@noinline function either(a: Par, b: Par, i: i32): Tok {
    if (i < a.toks.len()) {
        return a.toks[i];
    }
    return b.toks[0];
}

@noinline function take_first(own p: Par): Tok {
    return p.toks[0];
}

@noinline function name_of(b: Bag): string {
    return b.name;
}

@noinline function row_of(b: Bag, i: i32): i32[] {
    return b.rows[i];
}

@noinline function other_slot(own b: Bag): Bag {
    let n = name_of(b);
    b = Bag { ...b, items: b.items.with(0, n.len()) };
    return Bag { ...b, tag: n.len() };
}

@noinline function same_slot(own b: Bag, i: i32): Bag {
    let r = row_of(b, i);
    b = Bag { ...b, rows: b.rows.with(i, []) };
    r = r.with(0, 9);
    return Bag { ...b, rows: b.rows.with(i, r) };
}

@noinline function bag(n: i32): Bag {
    let items: i32[] = [];
    let rows: i32[][] = [];
    for i in 0..n {
        items = items.append(i);
        rows = rows.append([i, i + 1]);
    }
    return Bag { name: "a" + n.to_string(), items: items, rows: rows, tag: 0, size: n };
}

@noinline function slots(): i32 {
    let b = bag(3);
    let mark = __heap_alloc_count();
    b = other_slot(b);
    b = same_slot(b, 1);
    if (__heap_alloc_count() != mark) {
        return -1000;
    }
    return b.items[0] + b.tag + b.rows[1][0];
}

function build(n: i32, base: i32): Par {
    let toks: Tok[] = [];
    for i in 0..n {
        toks = toks.append(Tok { kind: base + i, text: "t" + i.to_string() });
    }
    return Par { toks: toks, pos: 0 };
}

@noinline function kept_past_update(n: i32): i32 {
    let p = build(n, 0);
    let t = tok_at(p, 1);
    p = Par { ...p, toks: p.toks.with(1, Tok { kind: 50, text: "new!" }) };
    return t.kind + t.text.len() + p.toks[1].kind;
}

@noinline function returned(n: i32): Tok {
    let p = build(n, 10);
    return tok_at(p, 2);
}

@noinline function stored(n: i32): Tok[] {
    let p = build(n, 20);
    return [tok_at(p, 0), tok_at(p, 3)];
}

@noinline function walked(n: i32): i32 {
    let defs: Ins[] = [];
    for i in 0..n {
        defs = defs.append(Ins { kind: 7, args: [i - 1] });
    }
    let total = 0;
    let v = n - 1;
    while (v >= 0) {
        let a = args_at(defs, v);
        total = total + 7 * a.len();
        v = a[0];
    }
    return total + args_at(defs, n + 5).len();
}

function main(): i32 {
    let p = build(4, 100);
    let q = build(2, 200);
    let a = kept_past_update(4);
    let r = returned(4);
    let s = stored(4);
    let e = either(p, q, 9).kind;
    let f = take_first(build(3, 300)).kind;
    let t = text_at(p, 2).len() + text_at(p, 9).len();
    print((a + r.kind + r.text.len() + s[0].kind + s[1].kind + e - 200 + f - 300 + t + walked(5) + slots()).to_string());
    return 0;
}
`

// A function that returns a part of a borrowed parameter returns it with no
// count, and its callers borrow the result from the argument (#20614).
func TestSelfHostLentReturns(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "lent_returns.fern")
	if err := os.WriteFile(src, []byte(lentReturnsProg), 0o644); err != nil {
		t.Fatal(err)
	}
	counted := regexp.MustCompile(`rcuniq[0-9]+:|rcinc[0-9]+:|rcdec[a-z]*[0-9]+:|__fern_(arr|box|str|rc)_(dec|free|inc)|__sem_release_`)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		out := filepath.Join(dir, target+".s")
		if combined, err := exec.Command(h.cli, "-O", "-target", target, "-emit", "asm", "-o", out, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: emitting: %v\n%s", target, err, combined)
		}
		asm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, fn := range []string{"tok_at", "text_at", "args_at", "either"} {
			body := regexp.MustCompile(`(?s)\n__fn_` + fn + `:\n(.*?)\.cfi_endproc`).FindStringSubmatch(string(asm))
			if body == nil {
				t.Fatalf("%s: __fn_%s not found in the listing", target, fn)
			}
			lends := fn != "either"
			if lends && counted.MatchString(body[1]) {
				t.Errorf("%s: %s counts the part that it lends:\n%s", target, fn, body[1])
			}
			if !lends && !counted.MatchString(body[1]) {
				t.Errorf("%s: %s returns a part of one of two parameters with no count:\n%s", target, fn, body[1])
			}
		}
	}
	want := (1 + 2 + 50) + (12 + 2) + (20 + 23) + 0 + 0 + (2 + 0) + 5*7 + (2 + 2 + 9)
	type run struct {
		target string
		runner []string
	}
	runs := []run{{target: "wasm32-wasi", runner: []string{"wasmtime", "run"}}}
	for _, tg := range h.targets {
		runs = append(runs, run{target: tg.target, runner: tg.runner})
	}
	leak := regexp.MustCompile(`leakcheck: allocs=(\d+) frees=(\d+) live_bytes=0`)
	for _, r := range runs {
		// FERN_NO_LEND=1 returns each result with a count. Lending must not
		// cost an allocation: kept_past_update holds its lent result, so the
		// update of the array stays in place.
		allocs := map[string]int{}
		for _, mode := range []string{"lend", "no-lend"} {
			bin := filepath.Join(dir, r.target+"-"+mode+".bin")
			build := exec.Command(h.cli, "-O", "-target", r.target, "-o", bin, src, h.stdlib)
			build.Env = append(os.Environ(), "FERN_LEAKCHECK=1")
			if mode == "no-lend" {
				build.Env = append(build.Env, "FERN_NO_LEND=1")
			}
			if combined, err := build.CombinedOutput(); err != nil {
				t.Fatalf("%s %s: building: %v\n%s", r.target, mode, err, combined)
			}
			cmd := exec.Command(bin)
			if len(r.runner) > 0 {
				cmd = exec.Command(r.runner[0], append(r.runner[1:], bin)...)
			}
			var stdout, stderr strings.Builder
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("%s %s: run: %v\n%s%s", r.target, mode, err, stdout.String(), stderr.String())
			}
			if got := strings.TrimSpace(stdout.String()); got != strconv.Itoa(want) {
				t.Errorf("%s %s: printed %q, want %d", r.target, mode, got, want)
			}
			assertBalancedCensus(t, stderr.String())
			m := leak.FindStringSubmatch(stderr.String())
			if m == nil {
				t.Fatalf("%s %s: no census in %q", r.target, mode, stderr.String())
			}
			allocs[mode], _ = strconv.Atoi(m[1])
		}
		if allocs["lend"] > allocs["no-lend"] {
			t.Errorf("%s: %d allocations with lent results, %d without", r.target, allocs["lend"], allocs["no-lend"])
		}
	}
}

// dest_path lends its parameter itself or a constant. keep is too large for
// the semantic inliner, so the call reaches the IR splice of tiny functions.
// A spliced lender hands the certifier a join of the argument that holds no
// unit, so the splice leaves a lender as a call. keep owns d and retains the
// lent result on one path.
func lentLeafProg() string {
	var b strings.Builder
	b.WriteString(`function dest_path(dest: string): string {
  if (dest.len() == 0) {
    return ".";
  }
  return dest;
}

@noinline
function mix(a: i32, b: i32): i32 {
  return a * 31 + b;
}

@noinline
function take(own s: string): i32 {
  return s.len();
}

@noinline
function keep(own d: string, n: i32): i32 {
  let acc = n;
`)
	for i := 0; i < 400; i++ {
		b.WriteString("  acc = mix(acc, " + strconv.Itoa(i) + ");\n")
	}
	b.WriteString(`  let p = dest_path(d);
  let r = 0;
  if (acc != 0) {
    r = take(p);
  }
  let q = dest_path(d).len();
  return r + q + take(d);
}

function main(): i32 {
  let d = "c" + mix(0, 7).to_string();
  print(keep(d, 3).to_string());
  print(keep("", 3).to_string());
  return 0;
}
`)
	return b.String()
}

func TestSelfHostLentLeafStaysCall(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "lent_leaf.fern")
	if err := os.WriteFile(src, []byte(lentLeafProg()), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		build := exec.Command(h.cli, "-target", tg.target, "-o", bin, src, h.stdlib)
		build.Env = append(os.Environ(), "FERN_LEAKCHECK=1")
		if combined, err := build.CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		cmd := exec.Command(bin)
		if len(tg.runner) > 0 {
			cmd = exec.Command(tg.runner[0], append(tg.runner[1:], bin)...)
		}
		var stdout, stderr strings.Builder
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s: run: %v\n%s%s", tg.target, err, stdout.String(), stderr.String())
		}
		if got := strings.TrimSpace(stdout.String()); got != "6\n2" {
			t.Errorf("%s: printed %q, want \"6\\n2\"", tg.target, got)
		}
		assertBalancedCensus(t, stderr.String())
	}
}
