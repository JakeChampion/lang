package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

func TestSelfHostScalarRecordReturns(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, c := range scalarReturnCases {
		t.Run(c.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(c.source), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				t.Run(target, func(t *testing.T) {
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
					if err != nil || string(out) != c.want {
						t.Errorf("%s: %v: got %q, want %q", target, err, out, c.want)
					}
				})
			}
		})
	}
}

const scalarRecordWide = `import "std/i64"; import "std/u64";
struct Quad { a: u64, b: u64, c: u64, d: u64 }
@noinline function quad(x: u64): Quad { return Quad {a:x,b:x+1u64,c:x+2u64,d:x+3u64}; }
function main(): i32 {
 let before=__heap_alloc_count(); let acc=0u64; let i=0;
 while(i<1000) {let q=quad((i+1) as u64);acc=acc+q.a+q.b+q.c+q.d;i=i+1;}
 let count=__heap_alloc_count()-before;
 print(count.to_string());print(acc.to_string());return 0;
}
`
const scalarRecordMixed = `import "std/i64";
struct Mixed { a: f64, b: f64, n: i32, flag: boolean }
@noinline function mixed(i: i32): Mixed {return Mixed {a:f64_from_bits(0x7ff8000000000042i64+(i as i64)),b:f64_from_bits(0x8000000000000000u64 as i64),n:0-i,flag:i%2==0};}
function main(): i32 {
 let before=__heap_alloc_count();let i=0;
 while(i<1000) {let q=mixed(i);if(f64_bits(q.a)!=(0x7ff8000000000042i64+(i as i64))) {return 11;}if(f64_bits(q.b)!=(0x8000000000000000u64 as i64)) {return 12;}if(q.n!=0-i || q.flag!=(i%2==0)) {return 13;}i=i+1;}
 let count=__heap_alloc_count()-before;print(count.to_string());return 0;
}
`
const scalarRecordNarrow = `import "std/i64";
struct Narrow { a: f32, b: u32, c: i64, flag: boolean }
@noinline function narrow(i: i32): Narrow {return Narrow {a:1.25 as f32,b:0xffff0000u32+(i as u32),c:0x123456789abcdef0i64+(i as i64),flag:i%2==0};}
function main(): i32 {
 let before=__heap_alloc_count();let i=0;
 while(i<1000) {let q=narrow(i);if((q.a as f64)!=1.25 || q.b!=0xffff0000u32+(i as u32) || q.c!=0x123456789abcdef0i64+(i as i64) || q.flag!=(i%2==0)) {return 14;}i=i+1;}
 let count=__heap_alloc_count()-before;print(count.to_string());return 0;
}
`
const scalarRecordReference = `import "std/i64";
struct Referenced { a: i64, b: i64, c: i64, xs: i64[] }
@noinline function record(i:i32,xs:i64[]):Referenced {return Referenced {a:i as i64,b:2i64,c:3i64,xs:xs};}
function main():i32 {let xs:i64[]=[17i64];let before=__heap_alloc_count();let i=0;while(i<1000){let q=record(i,xs);if(q.a!=(i as i64) || q.xs[0]!=17i64){return 15;}i=i+1;}let count=__heap_alloc_count()-before;print(count.to_string());return 0;}
`
const scalarRecordFive = `import "std/i64";
struct Five { a:i64,b:i64,c:i64,d:i64,e:i64 }
@noinline function record(i:i32):Five {return Five {a:i as i64,b:2i64,c:3i64,d:4i64,e:5i64};}
function main():i32 {let before=__heap_alloc_count();let i=0;while(i<1000){let q=record(i);if(q.a!=(i as i64)||q.e!=5i64){return 16;}i=i+1;}let count=__heap_alloc_count()-before;print(count.to_string());return 0;}
`
const scalarRecordEscapes = `import "std/i64";
struct Quad { a:i64,b:i64,c:i64,d:i64 }
@noinline function record(i:i32):Quad {return Quad {a:i as i64,b:2i64,c:3i64,d:4i64};}
@noinline function consume(own q:Quad,own held:Quad[]):Quad[] {return held.with(0,q);}
function main():i32 {
 let held:Quad[]=[record(0)];let before=__heap_alloc_count();let i=0;
 while(i<1000){
  held=consume(record(i),held);let q=held[0];
  if(q.a!=(i as i64)||q.b!=2i64||q.c!=3i64||q.d!=4i64||q.a+q.b+q.c+q.d!=(i as i64)+9i64){return 17;}
  i=i+1;
 }
 let count=__heap_alloc_count()-before;print(count.to_string());return 0;
}
`

const scalarRecordSmallPhis = `import "std/i64";
struct One {a:usize}
struct Two {a:i32,b:f64}
struct Three {a:u8,b:i64,c:boolean}
@noinline function one(x:usize):One{return One {a:x};}
@noinline function two(i:i32):Two {let q=Two {a:i,b:3.5};if(i%2==0){q=Two {a:0-i,b:0.0-2.5};}return q;}
@noinline function three(i:i32):Three {return Three {a:(i%251) as u8,b:0x123456789abcdef0i64+(i as i64),c:i%2==0};}
function main():i32 {let before=__heap_alloc_count();let i=0;while(i<1000){let x=one(0xfedcba9876543210u64 as usize);let y=two(i);let z=three(i);if(x.a!=(0xfedcba9876543210u64 as usize)){return 21;}if(i%2==0){if(y.a!=0-i || y.b!=0.0-2.5){return 22;}}else{if(y.a!=i||y.b!=3.5){return 23;}}if(z.a!=(i%251) as u8||z.b!=0x123456789abcdef0i64+(i as i64)||z.c!=(i%2==0)){return 24;}i=i+1;}let count=__heap_alloc_count()-before;print(count.to_string());return 0;}
`
const scalarRecordPressure = `import "std/i64";
struct Quad {a:i64,b:i64,c:i64,d:i64}
@noinline function lanes(own xs:i64[],a:i64,b:i64,c:i64,d:i64,e:i64,f:i64,g:i64,h:i64,i:i64,j:i64,k:i64,l:i64,m:i64):Quad {return Quad {a:xs[0]+a+b+c+d,b:e+f+g,c:h+i+j,d:k+l+m};}
@noinline function run(a:i64,b:i64,c:i64,d:i64,e:i64,f:i64,g:i64,h:i64,i:i64,j:i64,k:i64,l:i64,m:i64):i32 {
 let q=lanes([31i64],a,b,c,d,e,f,g,h,i,j,k,l,m);
 let r=lanes([53i64],m,l,k,j,i,h,g,f,e,d,c,b,a);
 if(q.a!=41i64||q.b!=18i64||q.c!=27i64||q.d!=36i64){return 25;}
 if(r.a!=99i64||r.b!=24i64||r.c!=15i64||r.d!=6i64){return 26;}
 if(a+b+c+d+e+f+g+h+i+j+k+l+m!=91i64){return 27;}return 0;
}
function main():i32 {let code=run(1i64,2i64,3i64,4i64,5i64,6i64,7i64,8i64,9i64,10i64,11i64,12i64,13i64);if(code!=0){return code;}print("0");return 0;}
`

var scalarReturnCases = []struct{ name, source, want string }{
	{"four-wide", scalarRecordWide, "0\n2008000\n"},
	{"unrelated-record-donor", scalarRecordUnrelatedDonor, "10000\n200040000\n"},
	{"unrelated-same-layout-donor", scalarRecordUnrelatedSameLayout, "1000\n"},
	{"unrelated-tuple-donor", scalarTupleUnrelatedDonor, "1000\n"},
	{"split-variant-payload", scalarRecordSplitVariantPayload, "0\n503500\n"},
	{"mixed-float-bits", scalarRecordMixed, "0\n"},
	{"narrow-float", scalarRecordNarrow, "0\n"},
	{"one-two-three-phis", scalarRecordSmallPhis, "0\n"},
	{"cleanup-pressure", scalarRecordPressure, "0\n"},
	{"padding-tail-arguments", scalarPaddingTail, "0\n"},
	{"reference-field", scalarRecordReference, "0\n"},
	{"five-fields", scalarRecordFive, "0\n"},
	{"escaping-result", scalarRecordEscapes, "1000\n"},
	{"update-donor", scalarRecordUpdateDonor, "1000\n"},
	{"inferred-donor", scalarRecordInferredDonor, "1000\n"},
	{"function-value", scalarRecordFunctionValue, "1000\n"},
	{"finalizer", scalarRecordFinalizer, "1000\n"},
	{"tuple-lanes", scalarTupleLanes, "0\n"},
	{"tuple-area", scalarTupleArea, "0\n"},
}

const scalarTupleLanes = `import "std/i64";
@noinline function three(i:i32):(i32,u64,boolean){return (0-i,0xfedcba9876543210u64+(i as u64),i%2==0);}
@noinline function four(i:i32):(i64,i64,f64,u8){let t=(i as i64,2i64,0.5,(i%251) as u8);if(i%3==0){t=(0i64-1i64,0i64,0.0-1.5,7u8);}return t;}
@noinline function wide(i:i32):(i32,i64){return (i,0x123456789abcdef0i64+(i as i64));}
@noinline function float(i:i32):(i32,f64){return (i,0.25);}
function main():i32{let before=__heap_alloc_count();let i=0;
 while(i<1000){let (a,b,c)=three(i);if(a!=0-i||b!=0xfedcba9876543210u64+(i as u64)||c!=(i%2==0)){return 41;}
  let q=four(i);if(i%3==0){if(q.0!=0i64-1i64||q.1!=0i64||q.2!=0.0-1.5||q.3!=7u8){return 42;}}else{if(q.0!=(i as i64)||q.1!=2i64||q.2!=0.5||q.3!=(i%251) as u8){return 43;}}
  let (x,y)=wide(i);if(x!=i||y!=0x123456789abcdef0i64+(i as i64)){return 44;}
  let (u,v)=float(i);if(u!=i||v!=0.25){return 45;}
  i=i+1;}
 let count=__heap_alloc_count()-before;print(count.to_string());return 0;}
`

const scalarTupleArea = `import "std/i64";
@noinline function five(i:i32):(i64,i64,i64,i64,i64){return (i as i64,2i64,3i64,4i64,5i64);}
@noinline function held(i:i32,xs:i64[]):(i64,i64,i64[]){return (i as i64,2i64,xs);}
function main():i32{let xs:i64[]=[17i64];let before=__heap_alloc_count();let i=0;
 while(i<1000){let f=five(i);if(f.0!=(i as i64)||f.4!=5i64){return 46;}let (a,b,c)=held(i,xs);if(a!=(i as i64)||b+c[0]!=19i64){return 47;}i=i+1;}
 let count=__heap_alloc_count()-before;print(count.to_string());return 0;}
`

func TestSelfHostScalarRecordReturnsInstrumented(t *testing.T) {
	cli := buildSelfHostCLI(t)
	leak := regexp.MustCompile(`leakcheck: allocs=(\d+) frees=(\d+) live_bytes=0`)
	for _, c := range scalarReturnCases {
		t.Run(c.name, func(t *testing.T) {
			for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
				t.Run(target, func(t *testing.T) {
					bin := compileCPUProfile(t, cli, c.source, target, "", "-sanitize")
					var cmd *exec.Cmd
					switch target {
					case "x86-64-linux":
						cmd = runX86_64Bin(cli.runner, bin)
					case "arm64-linux":
						_, qemu := arm64Tooling(t)
						cmd = runArm64Bin(qemu, bin)
					default:
						cmd = exec.Command("wasmtime", "run", bin)
					}
					var stdout, stderr bytes.Buffer
					cmd.Stdout = &stdout
					cmd.Stderr = &stderr
					if err := cmd.Run(); err != nil || stdout.String() != c.want {
						t.Fatalf("%v: stdout %q, want %q; stderr %s", err, &stdout, c.want, &stderr)
					}
					m := leak.FindStringSubmatch(stderr.String())
					if len(m) != 3 || m[1] != m[2] {
						t.Fatalf("unbalanced sanitized run: %s", &stderr)
					}
				})
			}
		})
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		for _, mode := range []string{"cpu", "alloc"} {
			harden := []bool{false}
			if target == "arm64-linux" {
				harden = append(harden, true)
			}
			for _, h := range harden {
				label := target + "/" + mode
				if h {
					label += "/harden"
				}
				t.Run(label, func(t *testing.T) {
					flags := []string{"-sanitize"}
					if h {
						flags = append(flags, "-harden")
					}
					bin := compileCPUProfile(t, cli, scalarRecordPressure, target, mode, flags...)
					var cmd *exec.Cmd
					if target == "arm64-linux" {
						_, qemu := arm64Tooling(t)
						cmd = runArm64Bin(qemu, bin)
					} else {
						cmd = runX86_64Bin(cli.runner, bin)
					}
					var stdout, stderr bytes.Buffer
					cmd.Stdout = &stdout
					cmd.Stderr = &stderr
					if err := cmd.Run(); err != nil || stdout.String() != "0\n" {
						t.Fatalf("%v: stdout %q; stderr %s", err, &stdout, &stderr)
					}
					m := leak.FindStringSubmatch(stderr.String())
					if len(m) != 3 || m[1] != m[2] {
						t.Fatalf("unbalanced instrumented run: %s", &stderr)
					}
				})
			}
		}
	}
}

const scalarRecordFunctionValue = `import "std/i64";
struct Quad {a:i64,b:i64,c:i64,d:i64}
@noinline function record(i:i32):Quad {return Quad {a:i as i64,b:2i64,c:3i64,d:4i64};}
@noinline function via(f:(i32)=>Quad,i:i32):Quad{return f(i);}
function main():i32 {let f:(i32)=>Quad=record;let before=__heap_alloc_count();let i=0;while(i<1000){let q=via(f,i);if(q.a!=(i as i64)||q.b+q.c+q.d!=9i64){return 28;}i=i+1;}let count=__heap_alloc_count()-before;print(count.to_string());return 0;}
`
const scalarRecordFinalizer = `import "core/mem";import "std/i64";
struct Watched {a:i64,p:usize}
impl mem.Drop for Watched {function (self: Self) drop():void {unsafe {__store_i64(self.p,__load_i64(self.p)+1i64);}}}
@noinline function record(i:i32,p:usize):Watched {return Watched {a:i as i64,p:p};}
function main():i32 { unsafe { let counter:i64[]=__alloc_i64(1);let p=(counter as usize)+8;__store_i64(p,0i64);let before=__heap_alloc_count();let i=0;while(i<1000){let q=record(i,p);if(q.a!=(i as i64)){return 29;}i=i+1;}let count=__heap_alloc_count()-before;if(__load_i64(p)!=1000i64||counter.len()!=1){return 30;}print(count.to_string());return 0; } }
`

const scalarPaddingTail = `@noinline function increment(c:i64):i64{return c+1i64;}
@noinline function sum(a:i64,b:i64,c:i64):i64{return a+b+c;}
@noinline function tail(a:i64,b:i64,c:i64):i64{let d=increment(c);return sum(a,b,d);}
function main():i32{if(tail(1i64,2i64,3i64)!=7i64){return 31;}print("0");return 0;}
`

const scalarRecordUpdateDonor = `import "std/i64";
struct Quad {a:i64,b:i64,c:i64,d:i64}
@noinline function make(i:i32):Quad{return Quad {a:i as i64,b:2i64,c:3i64,d:4i64};}
@noinline function pass(own q:Quad):Quad{return q;}
@noinline function consume(q:Quad):i64{return q.a+q.b+q.c+q.d;}
function main():i32{
 let held:Quad[]=[make(0)];let before=__heap_alloc_count();let i=0;
 while(i<1000){
  let q=pass(make(i));let r=Quad {...q,a:q.a+1i64};held=held.with(0,r);
  let actual=held[0];
  if(actual.a!=(i as i64)+1i64||actual.b!=2i64||actual.c!=3i64||actual.d!=4i64||consume(actual)!=(i as i64)+10i64){return 32;}
  i=i+1;
 }
 let count=__heap_alloc_count()-before;print(count.to_string());return 0;
}
`

func TestSelfHostRecordUpdateDonorMetadata(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(scalarRecordUpdateDonor), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := runX86_64Bin(cli.runner, cli.bin, "-target", "x86-64-linux", "-emit", "asm", "-o", filepath.Join(dir, "main.s"), src, cli.stdlib)
	cmd.Env = childEnv("FERN_DEBUG_SEM_DUMP=main")
	dump, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("compile: %v: %s", err, dump)
	}
	call := regexp.MustCompile(`(?m)^\s+v(\d+) = k-7 \[[0-9,]+\] imm=0 pass$`).FindSubmatch(dump)
	update := regexp.MustCompile(`(?m)^\s+v\d+ = k-5 \[[0-9,]+\] imm=([1-9][0-9]*) *$`).FindSubmatch(dump)
	if len(call) != 2 || len(update) != 2 {
		t.Fatalf("missing call/update witnesses: %s", dump)
	}
	value, _ := strconv.Atoi(string(call[1]))
	immediate, _ := strconv.Atoi(string(update[1]))
	if immediate != value+1 {
		t.Fatalf("record update names v%d, want returned box v%d: %s", immediate-1, value, dump)
	}
}

// One caller keeps the result of pass whole, so pass returns the box of its
// parameter and the construction in the loop can reuse that box.
const scalarRecordInferredDonor = `import "std/i64";
struct Quad {a:i64,b:i64,c:i64,d:i64}
@noinline function make(i:i32):Quad{return Quad {a:i as i64,b:2i64,c:3i64,d:4i64};}
@noinline function pass(own q:Quad):Quad{return q;}
@noinline function consume(q:Quad):i64{return q.a+q.b+q.c+q.d;}
function main():i32{let held:Quad[]=[pass(make(7))];let before=__heap_alloc_count();let i=0;while(i<1000){let q=pass(make(i));let r=Quad {a:q.a+1i64,b:q.b,c:q.c,d:q.d};if(consume(r)!=(i as i64)+10i64){return 32;}i=i+1;}let count=__heap_alloc_count()-before;print(count.to_string());if(held[0].a!=7i64){return 33;}return 0;}
`

const scalarRecordUnrelatedDonor = `import "std/i64";
struct Costs { first: i64, second: i64, a: i32, b: i32 }
struct Plan { cost: i64, a: i32, b: i32, c: i32, d: i32 }
@noinline function costs(i: i32): Costs { return Costs { first: i as i64, second: (i + 1) as i64, a: i + 2, b: i + 3 }; }
@noinline function keep(own plan: Plan, own held: Plan[]): Plan[] { return held.with(0, plan); }
function main(): i32 {
  let held: Plan[] = [Plan { cost: 0i64, a: 0, b: 0, c: 0, d: 0 }];
  held = keep(Plan { cost: 0i64, a: 0, b: 0, c: 0, d: 0 }, held);
  let before = __heap_alloc_count();
  let sum = 0i64;
  for i in 0..10000 {
    let c = costs(i);
    held = keep(Plan { cost: c.first + c.second, a: c.a, b: c.b, c: 0, d: 0 }, held);
    let plan = held[0];
    sum += plan.cost + (plan.a + plan.b + plan.c + plan.d) as i64;
  }
  let count = __heap_alloc_count() - before;
  print(count.to_string());
  print(sum.to_string());
  return 0;
}
`

// The Dur in the Some goes to spend as words, so no box is there for the
// result of add to give.
const scalarRecordSplitVariantPayload = `import "std/i64";
struct Dur { sec: i64, nsec: i64 }
@noinline function carry(sec: i64, nsec: i64): Dur {
  if (nsec > 999i64) {
    return Dur { sec: sec + 1i64, nsec: nsec - 1000i64 };
  }
  return Dur { sec: sec, nsec: nsec };
}
@noinline function add(a: Dur, b: Dur): Dur {
  return carry(a.sec + b.sec, a.nsec + b.nsec);
}
@noinline function spend(limit: Option[Dur]): i64 {
  if let Some(d) = limit { return d.sec + d.nsec; }
  return 0i64;
}
function limit_of(left: i64): Option[Dur] {
  if (left < 500i64) {
    return None;
  }
  return Some(Dur { sec: left / 1000i64, nsec: left % 1000i64 });
}
function main(): i32 {
  let before = __heap_alloc_count();
  let sum = 0i64;
  for i in 0..1000 {
    let r = add(Dur { sec: i as i64, nsec: 1i64 }, Dur { sec: 1i64, nsec: 2i64 });
    let left = r.sec * 1000i64 + r.nsec;
    sum += spend(limit_of(left));
  }
  let count = __heap_alloc_count() - before;
  print(count.to_string());
  print(sum.to_string());
  return 0;
}
`

const scalarRecordUnrelatedSameLayout = `import "std/i64";
struct Source { a:i64,b:i64,c:i64,d:i64 }
struct Target { a:i64,b:i64,c:i64,d:i64 }
@noinline function make(i:i32):Source {return Source {a:i as i64,b:2i64,c:3i64,d:4i64};}
@noinline function keep(own x:Target,own held:Target[]):Target[] {return held.with(0,x);}
function main():i32 {
 let held:Target[]=[Target {a:0i64,b:0i64,c:0i64,d:0i64}];
 held=keep(Target {a:0i64,b:0i64,c:0i64,d:0i64},held);
 let before=__heap_alloc_count();
 for i in 0..1000 {let q=make(i);let alias=q;held=keep(Target {a:alias.a,b:q.b,c:q.c,d:q.d},held);if(held[0].a!=i as i64||held[0].b!=2i64||held[0].c!=3i64||held[0].d!=4i64){return 71;}}
 let count=__heap_alloc_count()-before;print(count.to_string());return 0;
}
`

const scalarTupleUnrelatedDonor = `import "std/i64";
struct Target { a:i64,b:i64,c:i64,d:i64,e:i64 }
@noinline function make(i:i32):(i64,i64) {return (i as i64,2i64);}
@noinline function keep(own x:Target,own held:Target[]):Target[] {return held.with(0,x);}
function main():i32 {
 let held:Target[]=[Target {a:0i64,b:0i64,c:0i64,d:0i64,e:0i64}];
 held=keep(Target {a:0i64,b:0i64,c:0i64,d:0i64,e:0i64},held);
 let before=__heap_alloc_count();
 for i in 0..1000 {
  let q=make(i);
  held=keep(Target {a:q.0,b:q.1,c:3i64,d:4i64,e:5i64},held);
  let x=held[0];
  if(x.a!=i as i64||x.b!=2i64||x.c!=3i64||x.d!=4i64||x.e!=5i64){return 72;}
 }
 let count=__heap_alloc_count()-before;print(count.to_string());return 0;
}
`
