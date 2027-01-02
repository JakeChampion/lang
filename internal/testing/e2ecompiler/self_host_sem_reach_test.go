package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const semReachProg = `struct Opts { fast: bool, level: i32 }

function opts(): Opts {
  return Opts { fast: false, level: 3 };
}

function (o: Opts) with_fast(): Opts {
  return Opts { ...o, fast: true };
}

enum Mode { Plain, Framed(i32[]) }

@noinline function heavy(xs: i32[]): i32 {
  let t: i32 = 0;
  for x in xs {
    t = t + x * 7 + 1;
  }
  return t;
}

@noinline function scale(o: Opts): (i32) => i32 {
  let k: i32 = o.level;
  if (o.fast) {
    return (x: i32): i32 => heavy([x, k]);
  }
  return (x: i32): i32 => x + k;
}

@noinline function step(o: Opts, m: Mode): Mode {
  match (m) {
    Framed(xs) => {
      return Framed(xs.append(heavy(xs)));
    },
    Plain => {}
  }
  if (o.fast) {
    return Framed([o.level]);
  }
  return Plain;
}

@noinline function count(m: Mode): i32 {
  match (m) {
    Framed(xs) => {
      return xs.len();
    },
    Plain => {
      return 0;
    }
  }
  return 0;
}

function main(): i32 {
  let o: Opts = OPTS;
  let m: Mode = step(o, step(o, Plain));
  let f: (i32) => i32 = scale(o);
  return count(m) * 10 + f(2);
}
`

func TestSelfHostSemReach(t *testing.T) {
	cli := buildSelfHostCLI(t)
	fern := buildLangBinForInterp(t)
	heavy := regexp.MustCompile(`(?m)^__fn_heavy:`)
	lambda := regexp.MustCompile(`(?m)^__fn_scale\$clo0:`)
	for _, tc := range []struct {
		name, opts string
		want       int
		kept       bool
	}{
		{"never-fast", "opts()", 5, false},
		{"fast", "opts().with_fast()", 57, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(semReachProg, "OPTS", tc.opts, 1)
			if got := interpExitStdin(t, fern, src, ""); got != tc.want {
				t.Fatalf("the interpreter exited %d, want %d", got, tc.want)
			}
			path := filepath.Join(t.TempDir(), "reach.fern")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux"} {
				asm := readFile(t, cli.emit(t, path, target))
				if heavy.MatchString(asm) != tc.kept || lambda.MatchString(asm) != tc.kept {
					t.Errorf("%s: heavy emitted %v and scale's fast lambda %v, want both %v", target, heavy.MatchString(asm), lambda.MatchString(asm), tc.kept)
				}
				off := readFile(t, cli.emit(t, path, target, "FERN_NO_SEM_REACH=1"))
				if !heavy.MatchString(off) || !lambda.MatchString(off) {
					t.Errorf("%s FERN_NO_SEM_REACH=1: heavy or scale's fast lambda dropped", target)
				}
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				if _, code := cli.exitOf(t, src, target); code != tc.want {
					t.Errorf("%s: exit %d, want %d", target, code, tc.want)
				}
			}
		})
	}
}

const semReachNoReturnProg = `struct Pair { a: string, b: i32[] }

function stop(code: i32): Pair {
  eprint("stopped");
  exit(code);
}

@noinline function after(p: Pair): i32 {
  return p.a.len() * 7 + p.b.len();
}

@noinline function k(n: i32, s: string): i32 {
  if (n > 100) {
    let p: Pair = stop(3);
    return after(p);
  }
  return n + s.len();
}

function main(): i32 {
  return k(N, "ab" + "cd");
}
`

// No return of stop is reached, so the walk ends its block at the call: after
// is never reached, and the code that would read the result is not emitted.
func TestSelfHostSemReachNoReturnCall(t *testing.T) {
	cli := buildSelfHostCLI(t)
	fern := buildLangBinForInterp(t)
	after := regexp.MustCompile(`(?m)^__fn_after:`)
	for _, tc := range []struct {
		name, n string
		want    int
	}{
		{"returns", "5", 9},
		{"stops", "200", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(semReachNoReturnProg, "N", tc.n, 1)
			if got := interpExitStdin(t, fern, src, ""); got != tc.want {
				t.Fatalf("the interpreter exited %d, want %d", got, tc.want)
			}
			path := filepath.Join(t.TempDir(), "noreturn.fern")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux"} {
				if after.MatchString(readFile(t, cli.emit(t, path, target))) {
					t.Errorf("%s: after is emitted, but only a call that never returns leads to it", target)
				}
				if !after.MatchString(readFile(t, cli.emit(t, path, target, "FERN_NO_SEM_REACH=1"))) {
					t.Errorf("%s FERN_NO_SEM_REACH=1: after dropped", target)
				}
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				if _, code := cli.exitOf(t, src, target); code != tc.want {
					t.Errorf("%s: exit %d, want %d", target, code, tc.want)
				}
			}
		})
	}
}

const semReachOptionProg = `import "core/map";
import "std/option";
import "std/array";

struct Key { bits: i32[] }
struct Pt { x: i32 }
struct Ref { y: i32 }
struct Opts { key: Option[Key], level: i32 }

function opts(): Opts {
  return Opts { key: None, level: 3 };
}

function (o: Opts) with_key(k: Key): Opts {
  return Opts { ...o, key: Some(k) };
}

@noinline function heavy_key(k: Key): i32 {
  let t: i32 = 0;
  for b in k.bits {
    t = t + b * 7 + 1;
  }
  return t;
}

@noinline function heavy_first(p: Pt): i32 {
  return p.x * 11 + 2;
}

@noinline function heavy_map(r: Ref): i32 {
  return r.y * 13 + 3;
}

struct Bad { why: i32[] }

@noinline function checked(n: i32): Result[i32, Bad] {
  return Ok(n + 1);
}

@noinline function heavy_err(b: Bad): i32 {
  return b.why.len() * 17;
}

@noinline function keyed(o: Opts): i32 {
  match (o.key) {
    Some(k) => {
      return heavy_key(k);
    },
    None => {
      return o.level;
    }
  }
  return 0;
}

@noinline function firsts(ps: Pt[]): i32 {
  match (ps.first()) {
    Some(p) => {
      return heavy_first(p);
    },
    None => {
      return 0;
    }
  }
  return 0;
}

@noinline function mapped(m: Map[string, Ref]): i32 {
  match (m.get("a")) {
    Some(r) => {
      return heavy_map(r);
    },
    None => {
      return 0;
    }
  }
  return 0;
}

function main(): i32 {
  let o: Opts = OPTS;
  let m: Map[string, Ref] = map_new(8);
  m = m.insert("a", Ref { y: 1 });
  let c: i32 = match (checked(o.level)) {
    Ok(v) => v,
    Err(b) => heavy_err(b),
  };
  return keyed(o) + firsts([Pt { x: 1 }]) + mapped(m) + c;
}
`

// An Option or a Result has variant facts as a declared enum does. The Some
// of a lookup or of an array's first element is made by a built-in, so its
// arm stays.
func TestSelfHostSemReachOption(t *testing.T) {
	cli := buildSelfHostCLI(t)
	fern := buildLangBinForInterp(t)
	key := regexp.MustCompile(`(?m)^__fn_heavy_key:`)
	kept := regexp.MustCompile(`(?m)^__fn_heavy_(first|map):`)
	errArm := regexp.MustCompile(`(?m)^__fn_heavy_err:`)
	for _, tc := range []struct {
		name, opts string
		want       int
		keyed      bool
	}{
		{"no-key", "opts()", 36, false},
		{"key", "opts().with_key(Key { bits: [1, 2] })", 56, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(semReachOptionProg, "OPTS", tc.opts, 1)
			if got := interpExitStdin(t, fern, src, ""); got != tc.want {
				t.Fatalf("the interpreter exited %d, want %d", got, tc.want)
			}
			path := filepath.Join(t.TempDir(), "reach.fern")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux"} {
				asm := readFile(t, cli.emit(t, path, target))
				if key.MatchString(asm) != tc.keyed {
					t.Errorf("%s: heavy_key emitted %v, want %v", target, key.MatchString(asm), tc.keyed)
				}
				if n := len(kept.FindAllString(asm, -1)); n != 2 {
					t.Errorf("%s: %d of heavy_first and heavy_map emitted, want both", target, n)
				}
				if errArm.MatchString(asm) {
					t.Errorf("%s: heavy_err emitted, but nothing builds an Err", target)
				}
				off := readFile(t, cli.emit(t, path, target, "FERN_NO_SEM_REACH=1"))
				if !key.MatchString(off) || !errArm.MatchString(off) {
					t.Errorf("%s FERN_NO_SEM_REACH=1: heavy_key or heavy_err dropped", target)
				}
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				if _, code := cli.exitOf(t, src, target); code != tc.want {
					t.Errorf("%s: exit %d, want %d", target, code, tc.want)
				}
			}
		})
	}
}

const semReachFieldVariantProg = `enum Mode { Off, On(i32) }

struct Cfg { extra: Option[i32], mode: Mode, n: i32 }

@noinline function first(xs: i32[]): Option[i32] {
  if xs.len() > 0 {
    return Some(xs[0]);
  }
  None
}

@noinline function mode_of(n: i32): Mode {
  if n > 2 { On(n) } else { Off }
}

@noinline function extra_cost(n: i32): i32 {
  let t = 0;
  for i in 0..n {
    t += i * 3;
  }
  t
}

@noinline function mode_cost(n: i32): i32 {
  let t = 1;
  for i in 0..n {
    t += i * 5;
  }
  t
}

@noinline function cost(c: Cfg): i32 {
  let t = c.n;
  if let Some(v) = c.extra {
    t += extra_cost(v);
  }
  match c.mode {
    Off => {},
    On(v) => {
      t += mode_cost(v);
    }
  }
  t
}

function main(): i32 {
  let base = Cfg { extra: None, mode: Off, n: 2 };
  let seen = match mode_of(base.n + 2) {
    On(v) => v,
    Off => 0,
  };
  let got = match first([seen, 1]) {
    Some(v) => v,
    None => 0,
  };
  cost(CFG) + got
}
`

// A field of an enum type holds one variant, although another part of the
// program builds the other variants of the type.
func TestSelfHostSemReachFieldVariant(t *testing.T) {
	cli := buildSelfHostCLI(t)
	fern := buildLangBinForInterp(t)
	extra := regexp.MustCompile(`(?m)^__fn_extra_cost:`)
	mode := regexp.MustCompile(`(?m)^__fn_mode_cost:`)
	for _, tc := range []struct {
		name, cfg   string
		want        int
		extra, mode bool
	}{
		{"neither", "base", 6, false, false},
		{"extra", "Cfg { ...base, extra: Some(3) }", 15, true, false},
		{"mode", "Cfg { ...base, mode: On(3) }", 22, false, true},
		{"call", "Cfg { ...base, extra: first([3]), mode: mode_of(3) }", 31, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(semReachFieldVariantProg, "CFG", tc.cfg, 1)
			if got := interpExitStdin(t, fern, src, ""); got != tc.want {
				t.Fatalf("the interpreter exited %d, want %d", got, tc.want)
			}
			path := filepath.Join(t.TempDir(), "reach.fern")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux"} {
				asm := readFile(t, cli.emit(t, path, target))
				if extra.MatchString(asm) != tc.extra || mode.MatchString(asm) != tc.mode {
					t.Errorf("%s: extra_cost emitted %v and mode_cost %v, want %v and %v", target, extra.MatchString(asm), mode.MatchString(asm), tc.extra, tc.mode)
				}
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				if _, code := cli.exitOf(t, src, target); code != tc.want {
					t.Errorf("%s: exit %d, want %d", target, code, tc.want)
				}
			}
		})
	}
}

const semReachCaptureProg = `import "std/process";

@noinline function each(xs: i32[], f: (i32) => i32): i32 {
  let t: i32 = 0;
  for x in xs {
    t = t + f(x);
  }
  return t;
}

@noinline function pick(flag: bool, xs: i32[]): i32 {
  return each(xs, (x: i32): i32 => {
    if (flag) {
      return x * 2;
    }
    return x + 1;
  });
}

function main(): i32 {
  return pick(process.arguments().len() > 0, [1, 2, 3]) + pick(process.arguments().len() > 5, [4]);
}
`

func TestSelfHostSemReachCapture(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if _, code := cli.exitOf(t, semReachCaptureProg, target); code != 17 {
			t.Errorf("%s: exit %d, want 17", target, code)
		}
	}
}

const semReachTransportProg = `import "std/process";

struct Cfg { loud: bool, n: i32 }

struct Job { id: i32, step: i32 }

@noinline function audit(c: Cfg): i32 {
  let t: i32 = 0;
  let i: i32 = 0;
  while (i < c.n) {
    t = t + i * 3 + 1;
    i = i + 1;
  }
  return t;
}

@noinline function run_job(j: Job): i32 {
  let t: i32 = 0;
  let i: i32 = 0;
  while (i < j.id) {
    t = t + i * j.step + 2;
    i = i + 1;
  }
  return t;
}

@noinline function made(mk: () => Cfg): Cfg {
  return mk();
}

@noinline function drain(jobs: Job[]): i32 {
  let t: i32 = 0;
  for j in jobs {
    t = t + run_job(j);
  }
  return t;
}

function main(): i32 {
  let c: Cfg = made((): Cfg => Cfg { loud: LOUD, n: process.arguments().len() + 2 });
  let jobs: Job[] = [];
  if (JOBS) {
    jobs = jobs.append(Job { id: c.n, step: 5 });
  }
  let r: i32 = drain(jobs);
  if (c.loud) {
    r = r + audit(c);
  }
  return r + c.n;
}
`

func TestSelfHostSemReachTransport(t *testing.T) {
	cli := buildSelfHostCLI(t)
	fern := buildLangBinForInterp(t)
	audit := regexp.MustCompile(`(?m)^__fn_audit:`)
	runJob := regexp.MustCompile(`(?m)^__fn_run_job:`)
	for _, tc := range []struct {
		name, loud, jobs string
		want             int
	}{
		{"neither", "false", "false", 3},
		{"loud", "true", "false", 15},
		{"jobs", "false", "true", 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.NewReplacer("LOUD", tc.loud, "JOBS", tc.jobs).Replace(semReachTransportProg)
			if got := interpExitStdin(t, fern, src, ""); got != tc.want {
				t.Fatalf("the interpreter exited %d, want %d", got, tc.want)
			}
			path := filepath.Join(t.TempDir(), "transport.fern")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux"} {
				asm := readFile(t, cli.emit(t, path, target))
				if audit.MatchString(asm) != (tc.loud == "true") {
					t.Errorf("%s: audit emitted %v with loud %s", target, audit.MatchString(asm), tc.loud)
				}
				if runJob.MatchString(asm) != (tc.jobs == "true") {
					t.Errorf("%s: run_job emitted %v with jobs %s", target, runJob.MatchString(asm), tc.jobs)
				}
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				if _, code := cli.exitOf(t, src, target); code != tc.want {
					t.Errorf("%s: exit %d, want %d", target, code, tc.want)
				}
			}
		})
	}
}

const serveWithoutH2Prog = `import "std/http";
import "std/process";
import "std/serve";
import "std/platform";
import "std/tls/identity";
import "std/tls/server";

import "std/rand";
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
  return http.ok("hello");
}

function main(): i32 {
  let opts: serve.Config = serve.Config { ...serve.config(), max_connections: 16384 };
  match (process.variable("TLS_PEM")) {
    Some(pem) => {
      match (identity.from_pem(pem, pem)) {
        Ok(id) => {
          let Ok(tickets) = server.config(id, rand.bytes(32)) else { return 2; };
          let Ok(secure) = opts.with_tls(tickets) else { return 2; };
          opts = secure;
        },
        Err(e) => {
          eprint(e.message());
          return 2;
        }
      }
    },
    None => {}
  }
  if (process.variable("H3").is_some()) {
    opts = opts.with_h3();
  }
  return serve.exit_code(serve.supervise(8080, opts, handle));
}
`

func TestSelfHostSemReachServeWithoutH2(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "server.fern")
	if err := os.WriteFile(path, []byte(serveWithoutH2Prog), 0o644); err != nil {
		t.Fatal(err)
	}
	h2 := regexp.MustCompile(`(?m)^__fn_h2__\w+:`)
	asm := readFile(t, cli.emit(t, path, "x86-64-linux", "FERN_SIZE=1"))
	if fns := h2.FindAllString(asm, 4); len(fns) > 0 {
		t.Errorf("the server links HTTP/2: %v", fns)
	}
	off := readFile(t, cli.emit(t, path, "x86-64-linux", "FERN_SIZE=1", "FERN_NO_SEM_REACH=1"))
	if !h2.MatchString(off) {
		t.Errorf("FERN_NO_SEM_REACH=1: the server links no HTTP/2 either, so this test shows nothing")
	}
	enabled := strings.Replace(serveWithoutH2Prog, "...serve.config(),", "...serve.config().with_h2(),", 1)
	if enabled == serveWithoutH2Prog {
		t.Fatal("the enabled control did not change the server configuration")
	}
	if err := os.WriteFile(path, []byte(enabled), 0o644); err != nil {
		t.Fatal(err)
	}
	on := readFile(t, cli.emit(t, path, "x86-64-linux", "FERN_SIZE=1"))
	if !h2.MatchString(on) {
		t.Error("the server with HTTP/2 enabled links no HTTP/2 functions")
	}
}

const serveWithoutH3Prog = `import "std/http";
import "std/process";
import "std/serve";
import "std/platform";
import "std/tls/identity";
import "std/tls/server";

import "std/rand";
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
  return http.ok("hello");
}

function main(): i32 {
  let opts: serve.Config = serve.Config { ...serve.config(), max_connections: 16384 };
  match (process.variable("TLS_PEM")) {
    Some(pem) => {
      match (identity.from_pem(pem, pem)) {
        Ok(id) => {
          let Ok(tickets) = server.config(id, rand.bytes(32)) else { return 2; };
          let Ok(secure) = opts.with_tls(tickets) else { return 2; };
          opts = secure;
        },
        Err(e) => {
          eprint(e.message());
          return 2;
        }
      }
    },
    None => {}
  }
  return serve.exit_code(serve.supervise(8080, opts, handle));
}
`

func TestSelfHostSemReachServeWithoutH3(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "server.fern")
	if err := os.WriteFile(path, []byte(serveWithoutH3Prog), 0o644); err != nil {
		t.Fatal(err)
	}
	h3 := regexp.MustCompile(`(?m)^__fn_(h3q|h3|qpack|packet|recovery)__\w+:`)
	asm := readFile(t, cli.emit(t, path, "x86-64-linux", "FERN_SIZE=1"))
	if fns := h3.FindAllString(asm, 4); len(fns) > 0 {
		t.Errorf("the server links HTTP/3: %v", fns)
	}
	off := readFile(t, cli.emit(t, path, "x86-64-linux", "FERN_SIZE=1", "FERN_NO_SEM_REACH=1"))
	if !h3.MatchString(off) {
		t.Errorf("FERN_NO_SEM_REACH=1: the server links no HTTP/3 either, so this test shows nothing")
	}
}

const serveWithoutTLSProg = `import "std/http";
import "std/serve";
import "std/platform";

function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
  return http.ok("hello");
}

function main(): i32 {
  return serve.exit_code(serve.run(8080, serve.config(), handle));
}
`

// A server whose Config has no TLS identity links no TLS code (#12885).
func TestSelfHostSemReachServeWithoutTLS(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := filepath.Join(t.TempDir(), "server.fern")
	if err := os.WriteFile(path, []byte(serveWithoutTLSProg), 0o644); err != nil {
		t.Fatal(err)
	}
	tls := regexp.MustCompile(`(?m)^__fn_(handshake|record|x509|ecdsa|p256|mlkem768)__\w+:`)
	asm := readFile(t, cli.emit(t, path, "x86-64-linux", "FERN_SIZE=1"))
	if fns := tls.FindAllString(asm, 4); len(fns) > 0 {
		t.Errorf("the server links TLS: %v", fns)
	}
	off := readFile(t, cli.emit(t, path, "x86-64-linux", "FERN_SIZE=1", "FERN_NO_SEM_REACH=1"))
	if !tls.MatchString(off) {
		t.Errorf("FERN_NO_SEM_REACH=1: the server links no TLS either, so this test shows nothing")
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
