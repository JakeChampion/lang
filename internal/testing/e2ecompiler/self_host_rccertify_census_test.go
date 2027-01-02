package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The runtime is compiled as a unit with a gate of its own. Its census lines
// must reach the report like those of the program.
func TestSelfHostRcCertifyCensusCoversTheRuntime(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(sanSelfHostCleanSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=report", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("report compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census __fern_\S+ tracked=`).MatchString(out) {
		t.Fatalf("no census line for a runtime function:\n%s", out)
	}
}

var mutantLine = regexp.MustCompile(`^FERN_RC_CERTIFY: mutants \S+ refuted=(\d+) weakened=(\d+) missed=(\d+)$`)

// FERN_RC_CERTIFY=mutate certifies up to three mutants of each function that
// passes. main holds a counted box, so each of its mutants is an imbalance the
// certifier must refute. The compile still succeeds: no mutant is emitted.
func TestSelfHostRcCertifyMutants(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(sanSelfHostCleanSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	var mainLine []string
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "FERN_RC_CERTIFY: mutants ") {
			continue
		}
		m := mutantLine.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("malformed mutant line %q", line)
		}
		if strings.HasPrefix(line, "FERN_RC_CERTIFY: mutants main ") {
			mainLine = m
		}
	}
	if mainLine == nil {
		t.Fatalf("no mutants of main:\n%s", out)
	}
	refuted, _ := strconv.Atoi(mainLine[1])
	if refuted == 0 || mainLine[2] != "0" || mainLine[3] != "0" {
		t.Fatalf("mutants of main: %q, want each one refuted", mainLine[0])
	}
}

// An instance of walk holds its function arguments as aggregate literals. The
// IR drops each count of a literal, so no mutant of walk changes nothing.
func TestSelfHostRcCertifyNoMutantOfALiteral(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `enum Node { Leaf(string), Pair(Node[]), One(Node[]) }

function walk[T](n: Node, own acc: T, visit: (string, own T) => T, enter: (Node) => bool): T {
  if (!enter(n)) {
    return acc;
  }
  match (n) {
    Leaf(s) => {
      return visit(s, acc);
    },
    Pair(kids) => {
      return walk_all(kids, acc, visit, enter);
    },
    One(kids) => {
      for k in kids {
        acc = walk(k, acc, visit, enter);
      }
      return acc;
    }
  }
}

function walk_all[T](ns: Node[], own acc: T, visit: (string, own T) => T, enter: (Node) => bool): T {
  for k in ns {
    acc = walk(k, acc, visit, enter);
  }
  return acc;
}

function keep(s: string, own names: string[]): string[] {
  return names.append(s);
}

function all(n: Node): bool {
  return true;
}

function main(): i32 {
  let t = Node.Pair([Node.Leaf("ab"), Node.One([Node.Leaf("c" + "d")])]);
  print(walk(t, [], keep, all).len());
  return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census walk__\S+ tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
		t.Fatalf("walk: want every value proved and no finding:\n%s", out)
	}
	for _, m := range regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants (walk\S*) refuted=\d+ weakened=\d+ missed=(\d+)$`).FindAllStringSubmatch(out, -1) {
		if m[2] != "0" {
			t.Fatalf("mutants of %s: want none missed:\n%s", m[1], out)
		}
	}
}

// An instance of a generic function, such as identity[str], has a contract of
// its own, so a call to it is not opaque and the instance knows its own ABI.
func TestSelfHostRcCertifyCensusKnowsInstanceABIs(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := langSrcAbs(t, filepath.Join("conformance", "cases", "primitive_contextual_type_arguments", "main.fern"))
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=report", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("report compile: exit %d\n%s", code, out)
	}
	if strings.Contains(out, " opaque=") {
		t.Fatalf("a call has no ABI:\n%s", out)
	}
	instance := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census identity\$str .* abi=(\S*)$`).FindStringSubmatch(out)
	if instance == nil || instance[1] == "unknown" {
		t.Fatalf("identity$str: want a census line with a known ABI:\n%s", out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census main tracked=\d+ unproved=0 `).MatchString(out) {
		t.Fatalf("main: want no unproved value once its callee's ABI is known:\n%s", out)
	}
}

// f takes its Option counted, and the arm where the test finds None releases
// it. The release of a null does nothing, so each path of f is balanced.
func TestSelfHostRcCertifyReleaseOfAProvedNull(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `struct Scope { names: string[] }
struct Held { s: Option[Scope], k: i32 }

@noinline
function take(s: Option[Scope], k: i32): Held {
  return Held { s: s, k: k + 1 };
}

@noinline
function f(s: Option[Scope], xs: i32[]): bool {
  let n = take(s, 1);
  if let None = s {
    if (n.k > 3) { return true; }
  }
  for x in xs {
    if (take(s, x).k > 5) { return true; }
  }
  return false;
}

function main(): i32 {
  let s: Option[Scope] = Some(Scope { names: ["a" + "b"] });
  let r = f(s, [1, 2, 9]);
  let t = f(None, [1]);
  if (r && !t) { return 0; }
  return 1;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census f tracked=\d+ unproved=0 `).MatchString(out) {
		t.Fatalf("f: want no unproved value:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants f refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of f: want none missed:\n%s", out)
	}
}

// g takes its Option counted. On the path where the test finds None, the
// release of o does nothing, so the SSA form drops it. Otherwise the middle
// release is that one, and its mutants change no run (#20804).
func TestSelfHostRcCertifyNoReleaseOfATestedNull(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `struct Scope { names: string[] }

@noinline
function g(o: Option[Scope], k: i32): Scope[] {
  if (k > 2) {
    if let Some(s) = o {
      return [s];
    }
    return [];
  }
  return [];
}

function main(): i32 {
  let a = g(Some(Scope { names: ["a" + "b"] }), 3);
  let b = g(None, 4);
  let c = g(Some(Scope { names: ["c"] }), 0);
  if (a.len() == 1 && b.len() == 0 && c.len() == 0) { return 0; }
  return 1;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants g refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of g: want none missed:\n%s", out)
	}
}

// An Option that a function returns or replaces joins its payload with zero.
// The phi is a token of the payload's box, and where the token is zero, a
// release of it does nothing. Thus a release or a return on paths that the
// tag decides leaves no value unproved, for a flat payload (look) and a boxed
// one (look_big).
func TestSelfHostRcCertifyReleaseOfAnOwnToken(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `import "std/option";

struct Sig { name: string, fields: string[] }
struct Big { name: string, a: string[], b: string[], c: string[], d: string[], e: i32, f: string }

@noinline
function find(xs: Sig[], name: string): Option[Sig] {
  for x in xs {
    if (x.name == name) { return Some(x); }
  }
  return None;
}

@noinline
function find_big(xs: Big[], name: string): Option[Big] {
  for x in xs {
    if (x.name == name) { return Some(x); }
  }
  return None;
}

@noinline
function special(name: string): bool {
  return name.len() == 3;
}

@noinline
function look(xs: Sig[], name: string): Option[Sig] {
  let d = find(xs, name);
  if (d.is_none() && special(name)) {
    return Some(Sig { name: name, fields: ["fd"] });
  }
  return d;
}

@noinline
function look_big(xs: Big[], name: string): Option[Big] {
  let d = find_big(xs, name);
  if (d.is_none() && special(name)) {
    return Some(Big { name: name, a: ["fd"], b: [], c: [], d: [], e: 1, f: "" });
  }
  return d;
}

function main(): i32 {
  let xs = [Sig { name: "ab" + "c", fields: ["x" + "y"] }];
  let ys = [Big { name: "ab" + "c", a: [], b: [], c: [], d: [], e: 2, f: "q" + "r" }];
  let n = 0;
  for k in ["abc", "abcd", "xyz"] {
    match (look(xs, k)) {
      Some(s) => { n += s.fields.len(); },
      None => { n += 10; }
    }
    match (look_big(ys, k)) {
      Some(s) => { n += s.e; },
      None => { n += 100; }
    }
  }
  return n;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	for _, fn := range []string{"look", "look_big"} {
		if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census ` + fn + ` tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
			t.Fatalf("%s: want every value proved and no finding:\n%s", fn, out)
		}
		m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants ` + fn + ` refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
		if m == nil || m[1] != "0" {
			t.Fatalf("mutants of %s: want none missed:\n%s", fn, out)
		}
	}
}

// In the Ok variant of a Result[i32, E], the pair word is the i32 and holds
// no unit. A return of it as Ok (read), a store of it (fill) and a push of it
// (collect) hand on no unit, so no value is unproved.
func TestSelfHostRcCertifyWordOfAVariantWithNoUnit(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `struct Failure { msg: string, code: i32 }

@noinline
function count(n: i32): Result[i32, Failure] {
  if (n < 0) {
    return Err(Failure { msg: "bad " + "count", code: n });
  }
  return Ok(n * 2);
}

@noinline
function read(n: i32): Result[i32, Failure] {
  return count(n + 1);
}

@noinline
function fill(n: i32, max: i32): Result[u8[], Failure] {
  unsafe {
    let buf = __alloc_u8(max);
    let k = read(n)?;
    __arr_set_len(buf, k);
    return Ok(buf);
  }
}

@noinline
function collect(n: i32, xs: i32[]): Result[i32[], Failure] {
  let k = read(n)?;
  return Ok(xs.append(k));
}

function main(): i32 {
  let t = 0;
  for k in [-5, 3] {
    match (read(k)) {
      Ok(v) => { t += v; },
      Err(e) => { t += e.msg.len(); }
    }
  }
  match (fill(1, 8)) {
    Ok(xs) => { t += xs.len(); },
    Err(e) => { t += e.code; }
  }
  match (fill(-9, 8)) {
    Ok(xs) => { t += xs.len(); },
    Err(e) => { t += e.code; }
  }
  for k in [2, -7] {
    match (collect(k, [1, 2])) {
      Ok(xs) => { t += xs[2]; },
      Err(e) => { t += e.code; }
    }
  }
  return t;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	for _, fn := range []string{"read", "fill", "collect"} {
		if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census ` + fn + ` tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
			t.Fatalf("%s: want every value proved and no finding:\n%s", fn, out)
		}
		m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants ` + fn + ` refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
		if m != nil && m[1] != "0" {
			t.Fatalf("mutants of %s: want none missed:\n%s", fn, out)
		}
	}
}

// A counter of bytes starts as a call result, and a loop increments it with
// with. An update copies it with arr_slice_u8 unless the counter is unique.
// The copy is a new box, as for arr_slice, so the counter is proved.
func TestSelfHostRcCertifyByteCopyIsANewBox(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `@noinline
function copy_of(src: u8[]): u8[] {
  let out = __alloc_u8(16);
  let k = 0;
  while (k < 16 && k < src.len()) {
    out = out.with(k, src[k]);
    k += 1;
  }
  return out;
}

function inc32(c: u8[]): u8[] {
  let out = c;
  let i = 15;
  let carry = true;
  while (i >= 12 && carry) {
    let b = (out[i] as i32 + 1) & 255;
    out = out.with(i, b as u8);
    carry = b == 0;
    i -= 1;
  }
  return out;
}

@noinline
function count_up(counter: u8[], n: i32): i32 {
  let cb = copy_of(counter);
  let total = 0;
  let at = 0;
  while (at < n) {
    total += cb[15] as i32;
    cb = inc32(cb);
    at += 1;
  }
  return total;
}

function main(): i32 {
  let c: u8[] = [];
  for k in 0..16 {
    c = c.append(250 as u8);
  }
  return count_up(c, 3);
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census count_up tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
		t.Fatalf("count_up: want every value proved and no finding:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants count_up refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of count_up: want none missed:\n%s", out)
	}
}

// reads starts as the borrowed parameter uses. An update copies it with
// arr_slice unless the caller lent its last reference, and the exit releases
// reads only where it is not uses. The copy is a new box, so the phis of reads
// are twins of uses.
func TestSelfHostRcCertifyNewBoxBesideAParameter(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `@noinline
function f(n: i32, uses: i32[], args: i32[][]): i32 {
  let reads = uses;
  for row in args {
    for a in row {
      if (a >= 0 && a < n) {
        reads = reads.with(a, reads[a] - 1);
      }
    }
  }
  return reads[0];
}

function main(): i32 {
  let uses: i32[] = [2, 1, 3];
  return f(3, uses, [[0, 2], [1]]) + uses[0];
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census f tracked=\d+ unproved=0 `).MatchString(out) {
		t.Fatalf("f: want no unproved value:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants f refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of f: want none missed:\n%s", out)
	}
}

// A box in the frame has a release that makes no code, after the drop of its
// parts. A lost release and a second one are findings. The certifier walks a
// part of the loop of std/serve again, and the record comes from outside that
// part.
func TestSelfHostRcCertifyBoxInTheFrame(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range []struct{ name, fn, src string }{
		{"lent", "f", `import "core/mem";
struct G { n: i32, name: string }
impl mem.Drop for G { function (self: Self) drop(): () { print(self.name); } }
@noinline function read(g: G): i32 { return g.n + g.name.len(); }
@noinline function f(n: i32): i32 { let g = G { n: n, name: "g" + n.to_string() }; return read(g); }
function main(): i32 { return f(1); }
`},
		{"array", "f", `@noinline function text(i: i32): string { "t" + i.to_string() }
@noinline function total(xs: string[]): i32 { xs[0].len() + xs[1].len() }
@noinline function f(n: i32): i32 { total([text(n), text(n + 1)]) }
function main(): i32 { f(1) }
`},
		{"closure", "f", `@noinline function run(g: (i32) => i32, x: i32): i32 { g(x) }
@noinline function f(n: i32): i32 { let s = "t" + n.to_string(); run((x: i32): i32 => x * s.len(), n) }
function main(): i32 { f(1) }
`},
		{"walked-in-part", "serve____serve_loop", `import "std/http";
import "std/platform";
import "std/serve";
function main(): i32 {
  return serve.exit_code(serve.supervise_shutdown(8080, serve.config(), (req: HttpRequest, plat: platform.Host): HttpResponse => http.ok("ok"), (reason: string): () => eprint(reason)));
}
`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
			if code != 0 {
				t.Fatalf("mutate compile: exit %d\n%s", code, out)
			}
			m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants ` + tc.fn + ` refuted=(\d+) weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
			if m == nil || m[1] == "0" || m[2] != "0" {
				t.Fatalf("mutants of %s: want one refuted and none missed, got %v", tc.fn, m)
			}
		})
	}
}

// The drop of a tree walks its last child in a loop. The cursor is a phi of
// the parameter and children, and a test against the parameter decides
// whether to release it. A child is below the parameter, so it is not the
// box of the parameter, and the cursor is proved.
func TestSelfHostRcCertifyChildBelowAParameter(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `enum Tree { Leaf(string), Node(string, Tree[]) }

@noinline
function grow(depth: i32): Tree {
  if (depth == 0) {
    return Leaf("x" + "y");
  }
  return Node("n" + "m", [grow(depth - 1), grow(depth - 1)]);
}

@noinline
function size(t: Tree): i32 {
  match (t) {
    Leaf(_) => { return 1; },
    Node(_, kids) => {
      let n = 1;
      for k in kids {
        n += size(k);
      }
      return n;
    }
  }
}

function main(): i32 {
  let t = grow(6);
  return size(t) % 100;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	for _, fn := range []string{`__sem_drop_Tree`, `__sem_drop_Tree\$late`} {
		if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census ` + fn + ` tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
			t.Fatalf("%s: want every value proved and no finding:\n%s", fn, out)
		}
		m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants ` + fn + ` refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
		if m == nil || m[1] != "0" {
			t.Fatalf("mutants of %s: want none missed:\n%s", fn, out)
		}
	}
}

// A push onto a borrowed array gives that array or a new box. On the arm
// where the array is the parameter, the lowering tests the result against
// the array, not the parameter. That name is the box of the parameter on
// this path, so the test decides the side of the result.
func TestSelfHostRcCertifyTestAgainstANamedBox(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `import "std/array";
import "std/string";

function put_integer(out: u8[], pattern: i32, prefix: i32, value: i32): u8[] {
  let limit: i32 = (1 << prefix) - 1;
  if (value < limit) {
    return out.append((pattern | value) as u8);
  }
  let o = out.append((pattern | limit) as u8);
  let rest = value - limit;
  while (rest >= 128) {
    o = o.append((rest & 127 | 128) as u8);
    rest = rest >> 7;
  }
  return o.append(rest as u8);
}

@noinline
function finish(o: u8[], bytes: u8[]): u8[] {
  let r = o;
  for x in bytes {
    r = r.append(x);
  }
  return r;
}

@noinline
function put_string(out: u8[], packed: bool, s: string): u8[] {
  let bytes = s.bytes();
  if (packed) {
    return finish(put_integer(out, 128, 7, bytes.len()), bytes);
  }
  let o = put_integer(out, 0, 7, bytes.len());
  return o.concat(bytes);
}

function main(): i32 {
  let base: u8[] = [1, 2];
  let long = "x".repeat(300);
  let a = put_string(base, true, "abc");
  let b = put_string(base, false, long);
  let c = put_string(base, true, long);
  return a.len() + b.len() + c.len() - base.len();
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census put_string tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
		t.Fatalf("put_string: want every value proved and no finding:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants put_string refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of put_string: want none missed:\n%s", out)
	}
}

// An inlined match that returns Some from several arms gives a payload phi
// of the unit of each arm and zero. The phi holds one unit where it is not
// null (`null_or`), and the release of it is proved.
func TestSelfHostRcCertifyZeroPhiInputIsNullOr(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `import "std/option";

struct Ref { owner: string, name: string }

enum Entry { FieldRef(Ref), MethodRef(Ref), Other(i32) }

struct Class { entries: Entry[] }

function (c: Class) ref_at(i: i32): Option[Ref] {
  if (i <= 0 || i >= c.entries.len()) {
    return None;
  }
  match (c.entries[i]) {
    FieldRef(r) => { return Some(r); },
    MethodRef(r) => { return Some(r); },
    _ => { return None; }
  }
}

@noinline
function ref_at(c: Class, i: i32): Result[Ref, string] {
  return c.ref_at(i).ok_or("the constant " + i.to_string() + " is not a reference");
}

function main(): i32 {
  let c = Class { entries: [Other(0), FieldRef(Ref { owner: "a" + "b", name: "c" }), MethodRef(Ref { owner: "d", name: "e" + "f" }), Other(3)] };
  let n = 0;
  for i in [0, 1, 2, 3, 9] {
    match (ref_at(c, i)) {
      Ok(r) => { n += r.owner.len() + r.name.len(); },
      Err(e) => { n += 1; }
    }
  }
  return n;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census ref_at tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
		t.Fatalf("ref_at: want every value proved and no finding:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants ref_at refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of ref_at: want none missed:\n%s", out)
	}
}

// The payload word of an Option result, joined with zero, is a reuse token
// of that word. Where the token is not the word it is null, so as an input
// of a later phi it is `null_or` its units, and the payload is proved.
func TestSelfHostRcCertifyNullSideOfAToken(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `enum Sig { Union(string, string[]), Plain(i32) }

@noinline
function find1(name: string): Option[Sig] {
  if (name.len() > 3) { return Some(Union("m" + name, [])); }
  return None;
}

@noinline
function find2(name: string): Option[Sig] {
  if (name.len() > 1) { return Some(Union("k" + name, ["t"])); }
  return None;
}

@noinline
function owner(name: string): string {
  return name + "o";
}

@noinline
function shown(name: string): string {
  let found = find1(name);
  if (owner(name).len() > 2) {
    found = find2(owner(name));
  }
  let module: string = match (found) { Some(Union(m, _)) => m, _ => "" };
  return module + name;
}

function main(): i32 {
  return shown("abcd").len() + shown("a").len();
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census shown tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
		t.Fatalf("shown: want every value proved and no finding:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants shown refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of shown: want none missed:\n%s", out)
	}
}

// An Option local that a loop sets carries its payload in a phi of zero and
// of a phi of a new payload and itself. The loop defines the payload again on
// each turn, so the phi is not a reuse token of it, and the payload is proved.
func TestSelfHostRcCertifyLoopCarriedPayloadIsNotAToken(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `enum E { A(string), B(i32) }

struct Var { init: E, line: i32 }

struct Fx { names: string[], next: i32[], vars: Var[] }

@noinline
function init_of(fx: Fx, name: string): Option[E] {
  let init: Option[E] = None;
  let i = fx.names.len() - 1;
  while (i >= 0) {
    if (fx.names[i] == name) {
      if let Some(_) = init {
        return None;
      }
      init = Some(fx.vars[i].init);
    }
    i = fx.next[i];
  }
  return init;
}

function main(): i32 {
  let fx = Fx { names: ["a", "b" + "c", "a"], next: [-1, 0, 1], vars: [Var { init: A("x" + "y"), line: 1 }, Var { init: B(3), line: 2 }, Var { init: A("z"), line: 3 }] };
  let n = 0;
  match (init_of(fx, "bc")) { Some(_) => { n += 1; }, None => { n += 10; } }
  match (init_of(fx, "a")) { Some(_) => { n += 100; }, None => { n += 1000; } }
  return n % 256;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census init_of tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
		t.Fatalf("init_of: want every value proved and no finding:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants init_of refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of init_of: want none missed:\n%s", out)
	}
}

// A loop walks from a retained element to its children, and passes each to a
// function value that only reads it. The element keeps its unit for the release
// after the loop.
func TestSelfHostRcCertifyFunctionValueThatReadsItsArgument(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `import "std/process";

enum T { Leaf(i32), Arr(T) }

@noinline
function kinds(t: T): i32 {
  return match (t) { Leaf(n) => n, Arr(_) => 100 };
}

@noinline
function check(own ts: T[], at: i32, b: T, size: (T) => i32): i32 {
  let from = ts[at];
  let x = from;
  let depth = 0;
  while (kinds(x) != kinds(b)) {
    if let Arr(inner) = x {
      x = inner;
      depth += 1;
    } else {
      depth += size(x);
      break;
    }
  }
  if (depth > 9) { return depth; }
  return depth + kinds(from);
}

function main(): i32 {
  let base = process.arguments().len();
  let size = (t: T): i32 => kinds(t) + base;
  return check([Leaf(4), Leaf(base)], 0, Leaf(4), size) + check([Leaf(4), Arr(Arr(Leaf(5)))], 1, Leaf(5), size);
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census check tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
		t.Fatalf("check: want every value proved and no finding:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants check refuted=(\d+) weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] == "0" || m[2] != "0" {
		t.Fatalf("mutants of check: want some refuted and none missed:\n%s", out)
	}
}

// A loop of tail recursion modulo cons joins zero and the first cell in the
// head of its result. The head is zero exactly where the hole is zero, and the
// certifier does not link the two. Where the head dies on the path of an
// empty list it is `null_or(1)`, so it is unproved, not a finding.
func TestSelfHostRcCertifyZeroJoinedWithAHoleIsNoLeak(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `enum List { Cons(i32, List), Nil }

@noinline
function map_inc(own xs: List): List {
  match (xs) {
    Cons(h, t) => { return Cons(h + 1, map_inc(t)); },
    Nil => { return Nil; }
  }
}

@noinline
function build(n: i32): List {
  if (n == 0) { return Nil; }
  return Cons(n, build(n - 1));
}

function sum(l: List): i32 {
  match (l) { Cons(h, t) => { return h + sum(t); }, Nil => { return 0; } }
}

function main(): i32 { return sum(map_inc(build(5))); }
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	for _, fn := range []string{"map_inc", "build"} {
		if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census ` + fn + ` tracked=\d+ unproved=\d+ findings=0 `).MatchString(out) {
			t.Fatalf("%s: want no finding:\n%s", fn, out)
		}
	}
}

// A byte-view helper that only reads its views has no ABI of its own. Its
// parameters are borrows, so its body has no unproved value.
func TestSelfHostRcCertifyReadingHelpersBorrow(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `import "std/builder";
@noinline
function probe(b: u8[], c: u8[], set: u8[]): i32 {
  let v: [u8] = b[1:b.len()];
  let w: [u8] = c[0:c.len()];
  let n = __crc32_cksum_array(0, v) + __crc32_ieee_array(1, v) + __mismatch_bytes(v, 0, w, 0, 2);
  n += __sum_bytes_array(v) + __bsd_sum_bytes(v, 3) + __memchr_bytes(v, 7, 0) + __rmemchr_bytes(v, 7, 0);
  n += __scan_set_bytes(v, 0, set) + __scan_masks_bytes(v, 0, set);
  let out = builder.new(16);
  out.push_bytes_expanded(v, set);
  return n;
}

function main(): i32 {
  let b: u8[] = [1, 2, 3, 7, 9];
  let c: u8[] = [2, 3, 4];
  let set: u8[] = [0, 0, 0, 0];
  return probe(b, c, set);
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=report", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("report compile: exit %d\n%s", code, out)
	}
	for _, h := range []string{"crc32", "crc32_ieee", "mismatch", "sum", "bsd", "memchr", "rmemchr", "scan_set", "scan_masks", "expanded"} {
		re := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census __sem_byte_view_` + h + ` tracked=\d+ unproved=0 findings=0 .* abi=2+$`)
		if !re.MatchString(out) {
			t.Errorf("__sem_byte_view_%s: want borrowed parameters and no unproved value:\n%s", h, out)
		}
	}
}

// The helpers that copy a sent value have a contract, so the certifier decides
// their bodies. A new type of a sent value leaves nothing unproved.
func TestSelfHostRcCertifySendHelpers(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `import "core/map";
import "std/worker";
enum Shape { Dot, Line(string), Group(Place[]) }
struct Place { line: i32, name: string }
struct Edit { at: Place, text: string, all: Place[], shape: Shape, tags: Map[string, Place], last: Option[Place], twice: Option[Option[Place]], pair: (string, i32[]) }
function work(e: Edit): Edit { Edit { ...e, text: e.text + "!" } }
function main(): i32 {
  let p = Place { line: 3, name: "a" + 1.to_string() };
  let tags: Map[string, Place] = Map { };
  tags = tags.insert("k", p);
  let e = Edit { at: p, text: "x" + 2.to_string(), all: [p, p], shape: Group([p]), tags: tags, last: Some(p), twice: Some(Some(p)), pair: ("y", [1, 2]) };
  let r = worker.spawn((): Edit => work(e)).join();
  print(r.text + r.at.name);
  0
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=report", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("report compile: exit %d\n%s", code, out)
	}
	lines := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census (__sem_(?:send|seen)\S*) .*$`).FindAllStringSubmatch(out, -1)
	kinds := map[string]bool{}
	for _, l := range lines {
		if !strings.Contains(l[0], " unproved=0 findings=0 ") || strings.Contains(l[0], "abi=unknown") {
			t.Errorf("want a contract, no unproved value and no finding: %s", l[0])
		}
		kind, _, _ := strings.Cut(strings.TrimPrefix(l[1], "__sem_"), "_")
		if kind == "seen" {
			kind = l[1]
		}
		kinds[kind] = true
	}
	for _, k := range []string{"send", "sendpart", "sendbody", "__sem_seen_new", "__sem_seen_get", "__sem_seen_put", "__sem_seen_insert", "__sem_seen_grow", "__sem_seen_free"} {
		if !kinds[k] {
			t.Errorf("no census line for %s:\n%s", k, out)
		}
	}
}

// A struct that starts as a literal and is built again in a loop: the reuse
// token of a literal is zero, so its tests take one edge only.
func TestSelfHostRcCertifyTokenOfALiteral(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `struct Pair { same: i32[], kids: i32[][] }

@noinline
function grow(own t: Pair, v: i32): Pair {
  if (v % 3 == 0) {
    return t;
  }
  return Pair { same: t.same.with(v, v), kids: t.kids.with(v, t.kids[v].append(v)) };
}

@noinline
function f(n: i32): i32[] {
  let t = Pair { same: [], kids: [] };
  let v = 0;
  while (v < n) {
    t = Pair { same: t.same.append(-1), kids: t.kids.append([]) };
    v += 1;
  }
  for i in 0..n {
    t = grow(t, i);
  }
  return t.same;
}

function main(): i32 {
  return f(5)[4];
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census f tracked=\d+ unproved=0 `).MatchString(out) {
		t.Fatalf("f: want no unproved value:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants f refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of f: want none missed:\n%s", out)
	}
}

// TestSelfHostRcCertifyEmptyPairWordInAPhi pins that a phi of the int word of
// a Result is not a box. classfile.need gives back its offset in the word
// that holds the boxed error on Err. The loop in the inlined classfile.member
// keeps that word in phis only on the Ok side, so the phis hold no unit.
func TestSelfHostRcCertifyEmptyPairWordInAPhi(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `import "std/classfile";

@noinline
function f(files: u8[][]): Result[i32, string] {
  let classes: classfile.Class[] = [];
  for b in files {
    match (classfile.parse(b)) {
      Ok(c) => {
        classes = classes.append(c);
      },
      Err(e) => {
        return Err("dexer: " + e.message());
      }
    }
  }
  return Ok(classes.len());
}

function main(): i32 {
  let b: u8[] = [1, 2, 3, 4];
  match (f([b])) {
    Ok(n) => { return n; },
    Err(e) => { return e.len(); }
  }
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	c := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census f tracked=\d+ unproved=(\d+) findings=0 `).FindStringSubmatch(out)
	if c == nil {
		t.Fatalf("f: want a census line with no finding:\n%s", out)
	}
	if n, _ := strconv.Atoi(c[1]); n > 1 {
		t.Fatalf("f: %d values unproved, want at most 1:\n%s", n, out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants f refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of f: want none missed:\n%s", out)
	}
}

// A self-call that borrows a reassigned parameter retains and releases the
// loop's value around the call. That value is a twin with two sides.
func TestSelfHostRcCertifyRetainOfATwinWithTwoSides(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `@noinline
function f(xs: string[], names: string[], depth: i32): i32 {
  let total = 0;
  for n in names {
    if (n.len() > 2) {
      xs = xs.append(n);
    } else if (depth < 3) {
      total += f(xs, names, depth + 1);
    }
  }
  return total + xs.len();
}

function main(): i32 {
  let a: string[] = ["x"];
  return f(a, ["ab", "abc", "d"], 0) + a.len();
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census f tracked=\d+ unproved=0 `).MatchString(out) {
		t.Fatalf("f: want no unproved value:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants f refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of f: want none missed:\n%s", out)
	}
}

// TestSelfHostRcCertifyConcatOfALiveArray pins the count of an array that
// stays live after `__fern_arr_concat` grows a copy of it. On the edge where
// the result is the array, the result holds only the unit that the call took.
// On the other edge the caller releases that unit. Thus both edges give the
// array one unit. The array starts as a literal, and on that path the result
// is the literal too.
func TestSelfHostRcCertifyConcatOfALiveArray(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `function append_all(into: i32[], more: i32[]): i32[] {
  for i in 0..more.len() {
    into = into.append(more[i]);
  }
  return into;
}

@noinline
function f(xs: i32[]): i32 {
  let words: i32[] = [-1, -1];
  let scalar: i32[] = [-1, -1, -1];
  let n = 0;
  for x in xs {
    if (x == 1) {
      words = words.with(0, x);
      continue;
    }
    for lane in append_all(words, scalar) {
      if (lane >= n) {
        n = lane + 1;
      }
    }
  }
  return n;
}

function main(): i32 {
  return f([1, 2, 3]);
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census f tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
		t.Fatalf("f: want every value proved and no finding:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants f refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of f: want none missed:\n%s", out)
	}
}

// TestSelfHostRcCertifyCountedLoopBeforeExit pins that a counted loop before
// a call of exit ends (#19869). Inlined into main, inline_tiny_leaves indexes
// an empty literal, so the path goes to exit(134). On the way a loop releases
// the elements of mod.funcs, and the releases of two values come after the
// exit. The loop counts up to the length of an array that it only reads, so
// every path ends at the exit and those values do not leak.
func TestSelfHostRcCertifyCountedLoopBeforeExit(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(copySelfHostTree(t), "certify_probe.fern")
	prog := `import "./ircore";
import "./parser";
import "./lexer";
import "./irtables";

function main(): i32 {
  let m = parser.parse_module(lexer.tokenize("function main(): i32 { return 0; }"));
  let c: irtables.LowerResult[] = [];
  return ircore.inline_tiny_leaves(m, c, []).len();
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=report", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("report compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census main tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
		t.Fatalf("main: want every value proved and no finding:\n%s", strings.Join(regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: (census|finding) main\b.*$`).FindAllString(out, -1), "\n"))
	}
}

// whole returns a span in two words, or an error box in the first word. Its
// Ok return hands back the first word of the callee, which holds no unit in
// Ok. The certifier reads the masks of the three-word result, so the word is
// proved.
func TestSelfHostRcCertifyThreeWordReturnReadsItsSplitMask(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `enum ParseError { Short(string), Bad(string) }

struct Span { from: i32, to: i32 }

@noinline
function span_of(b: [u8], at: i32, what: string): Result[Span, ParseError] {
  if (at >= b.len()) {
    return Err(Short(what));
  }
  let to = at + 1 + b[at] as i32;
  if (to > b.len()) {
    return Err(Bad(what));
  }
  return Ok(Span { from: at + 1, to: to });
}

@noinline
function whole(b: [u8], what: string): Result[Span, ParseError] {
  let s = span_of(b, 0, what)?;
  if (s.to != b.len()) {
    return Err(Bad(what));
  }
  return Ok(s);
}

function main(): i32 {
  let b: u8[] = [2 as u8, 7 as u8, 9 as u8];
  return match (whole(b, "span")) {
    Ok(s) => s.to,
    Err(_) => 1,
  };
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census whole tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
		t.Fatalf("whole: want every value proved and no finding:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants whole refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of whole: want none missed:\n%s", out)
	}
}

// step updates a list in a record on N conditions. Each update has two
// uniqueness tokens, and one of them has its last use a few blocks below its
// test. The walks of that token end at that use, and they must still decide
// each load (#21729).
func TestSelfHostRcCertifyConditionalUpdates(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const updates = 40
	var b strings.Builder
	b.WriteString(`import "std/process";
struct E { a: i32[], n: i32 }
struct Walk { e: E, v: i32 }
@noinline function mk(own w: Walk, d: i32): Walk { if d > 0 { let c = mk(w, d - 1); return Walk { ...c, v: c.v + 1 }; } w }
@noinline function step(own w0: Walk, i: i32): Walk {
  let w = mk(w0, i & 1);
`)
	for k := range updates {
		fmt.Fprintf(&b, "  if (w.e.a[%d] & %d) == i { let s = w.e.a.with(i, %d); w = Walk { ...w, e: E { ...w.e, a: s, n: %d } }; }\n", k%4, k%7+1, k, k)
	}
	b.WriteString(`  w
}
function main(): i32 { step(Walk { e: E { a: [1, 2, 3, 4], n: 0 }, v: 0 }, process.arguments().len()).e.n }
`)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census step tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
		t.Fatalf("step: want every value proved and no finding:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants step refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of step: want none missed:\n%s", out)
	}
}

// inherited takes pair_words from its owned record on two paths, each under
// its own uniqueness token, and joins them before the result area. Each token
// proves its own input of the join. The walks of the other token see that
// input as proved because both of its walks agree on one unit (#19963).
func TestSelfHostRcCertifyJoinOfTwoTokens(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `import "std/process";

struct Origins { origin: i32[], why: i32[], opened: i32[], tag: i32[], mask: i32[], pair_words: i32[] }
struct Base { on: bool, origin: i32[], why: i32[], opened: i32[], tag: i32[], mask: i32[], pair_words: i32[] }

function outside(n: i32, v: i32): bool {
  return v % n == 1;
}

function inherited(own o: Origins, base: Base, local: i32[], n: i32): Origins {
  if (!base.on) {
    return o;
  }
  let out = Origins { origin: base.origin, why: base.why, opened: base.opened, tag: base.tag, mask: base.mask, pair_words: o.pair_words };
  for v in local {
    if (out.origin[v] != o.origin[v]) {
      out = Origins { ...out, origin: out.origin.with(v, o.origin[v]) };
    }
    if (out.why[v] != o.why[v]) {
      out = Origins { ...out, why: out.why.with(v, o.why[v]) };
    }
  }
  return words(out, base, n);
}

function words(own o: Origins, base: Base, n: i32): Origins {
  if (base.pair_words.len() == 0) {
    return o;
  }
  let v = 0;
  while (v < o.origin.len() && v < base.origin.len()) {
    if (outside(n, v) && v < base.tag.len() && base.tag[v] >= 0) {
      o = Origins { ...o, pair_words: o.pair_words.append(v) };
    }
    v += 1;
  }
  return o;
}

function mk(): Origins {
  return Origins { origin: [1, 2, 3], why: [0, 0, 0], opened: [0], tag: [1], mask: [2], pair_words: [] };
}

function main(): i32 {
  let b = Base { on: process.arguments().len() > 0, origin: [3, 2, 1], why: [1, 1, 1], opened: [5], tag: [0, 1, 2], mask: [4], pair_words: [1] };
  let r = inherited(mk(), b, [0, 2], 2);
  let r2 = inherited(mk(), b, [1], 3);
  print(r.pair_words.len().to_string() + " " + r2.origin[1].to_string());
  return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census inherited tracked=\d+ unproved=0 findings=0 `).MatchString(out) {
		t.Fatalf("inherited: want every value proved and no finding:\n%s", out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants inherited refuted=\d+ weakened=\d+ missed=(\d+)$`).FindStringSubmatch(out)
	if m == nil || m[1] != "0" {
		t.Fatalf("mutants of inherited: want none missed:\n%s", out)
	}
}

// The loop takes an element out of its array on a path that ends in exit. The
// mutant that loses the retain of the element must not pass as the function did.
func TestSelfHostRcCertifyLostRetainBeforeExit(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `struct Job { name: string, pid: Option[i32], size: i32, left: i32 }

@noinline
function shut(a: i32, b: i32): i32 {
  a + b
}

function (own j: Job) outcome(): Option[i32] {
  if let Some(p) = j.pid {
    if p == 9 {
      let a = j.size;
      let b = j.left;
      shut(a, b);
      return None;
    }
    return Some(p + j.name.len());
  }
  None
}

@noinline
function total(n: i32): i32 {
  let jobs: Job[] = [];
  for i in 0..n {
    jobs = jobs.append(Job { name: "a" + i.to_string(), pid: Some(i), size: i, left: 2 });
  }
  let t = 0;
  for j in jobs {
    match j.outcome() {
      Some(k) => { t += k; },
      None => { exit(3); }
    }
  }
  t
}

function main(): i32 {
  total(5)
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants total refuted=2 weakened=1 missed=0$`).MatchString(out) {
		t.Fatalf("mutants of total: want no missed mutant:\n%s", out)
	}
}

// The only release of f is on the path to exit, where the certifier ends each
// obligation. A deletion of it changes no run, so it is not a mutant. The
// doubled release is still one.
func TestSelfHostRcCertifyNoDeletionMutantOnAPathToExit(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	prog := `import "std/process"; @noinline
function f(own s: string, n: i32): string {
  if (n > 100) {
    exit(3);
  }
  return s;
}

function main(): i32 {
  let t = f("a" + "b", process.arguments().len());
  return t.len();
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := compileCapturing(t, cli, src, "FERN_RC_CERTIFY=mutate", "FERN_RC_CERTIFY_MEMO=0")
	if code != 0 {
		t.Fatalf("mutate compile: exit %d\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: mutants f refuted=1 weakened=0 missed=0$`).MatchString(out) {
		t.Fatalf("mutants of f: want only the doubled release, refuted:\n%s", out)
	}
}

// Each update reuses the record that the update before it made. The walk of
// the token of one update must end at that update, so four times the updates
// may take eight times the memory. Walks to the end of the function take 15.
func TestSelfHostRcCertifyRecordUpdatesTakeLinearMemory(t *testing.T) {
	cli := buildSelfHostCLI(t)
	emit := regexp.MustCompile(`(?m)^emit +\S+ +\S+ +\S+ +(\S+)$`)
	heap := func(updates int) float64 {
		var b strings.Builder
		b.WriteString(`struct E { a: i32[], n: i32 }
struct W { e: E, f: E, k: i32 }

@noinline function mark(own w: W, d: i32): W {
  if d > 0 {
    return mark(w, d - 1);
  }
  W { ...w, k: w.k + 1 }
}

@noinline function step(own w: W, i: i32): W {
  let c = mark(w, i);
  let t = c.e.a[0] + c.f.a[0];
`)
		for i := range updates {
			fmt.Fprintf(&b, "  if t == %d { t += 1; c = W { ...c, e: E { ...c.e, n: t } }; }\n", i)
		}
		b.WriteString(`  W { ...c, k: t }
}

function main(): i32 {
  step(W { e: E { a: [1], n: 1 }, f: E { a: [1], n: 1 }, k: 0 }, 1).k
}
`)
		src := filepath.Join(t.TempDir(), "main.fern")
		if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := runX86_64Bin(cli.runner, cli.bin, "-target", "x86-64-linux", "-jobs", "1", "-phase-report",
			"-emit", "asm", "-o", filepath.Join(t.TempDir(), "out.s"), src, cli.stdlib)
		cmd.Env = append(os.Environ(), "FERN_RC_CERTIFY_MEMO=0")
		out, err := cmd.CombinedOutput()
		m := emit.FindStringSubmatch(string(out))
		if err != nil || m == nil {
			t.Fatalf("compile of %d updates: %v\n%s", updates, err, out)
		}
		mb, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			t.Fatal(err)
		}
		return mb
	}
	short, long := heap(60), heap(240)
	t.Logf("60 updates: %.1f MB, 240 updates: %.1f MB", short, long)
	if long > 8*short {
		t.Errorf("60 updates take %.1f MB and 240 take %.1f MB: the memory grows faster than the count", short, long)
	}
}
