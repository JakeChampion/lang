package e2ecompiler

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A boolean array holds one byte for each element, as a u8 array does.
const bytePackedBoolProgram = `import "std/array";

function show(name: string, a: boolean[]): void {
  let s = name + " " + a.len().to_string() + ":";
  for x in a {
    s = s + if (x) { "1" } else { "0" };
  }
  print(s);
}

function flip(own a: boolean[], i: i32): boolean[] {
  return a.with(i, !a[i]);
}

struct Holder { flags: boolean[], n: i32 }

@noinline function ten(): i32 { return 10; }

function main(): void {
  let n = ten();
  let a = __alloc_bool(n);
  show("alloc", a);
  a = a.with(0, true).with(3, true).with(n - 1, true);
  show("with", a);
  let b = a;
  b = flip(b, 1);
  show("a", a);
  show("b", b);
  let lit = [true, false, true, true, false];
  show("lit", lit);
  let dv = [n > 3, n < 3, n == 10, true];
  show("dv", dv);
  let grown: boolean[] = [];
  for i in 0..37 {
    grown = grown.append(i % 3 == 0);
  }
  show("grown", grown);
  show("slice", grown.slice(5, 20));
  show("concat", lit.concat(dv));
  print((lit == [true, false, true, true, false]).to_string());
  print((lit == dv).to_string());
  let count = 0;
  for x in grown {
    if (x) {
      count += 1;
    }
  }
  print(count.to_string());
  let h = Holder { flags: grown, n: 3 };
  let h2 = Holder { ...h, flags: h.flags.with(1, true) };
  show("h", h.flags);
  show("h2", h2.flags);
  let rows: boolean[][] = [];
  for r in 0..4 {
    let row = __alloc_bool(r + 2);
    rows = rows.append(row.with(r, true));
  }
  for r in rows {
    show("row", r);
  }
  let big = __alloc_bool(1000 + n);
  big = big.with(999, true);
  let c2 = 0;
  for i in 0..big.len() {
    if (big[i]) {
      c2 += i;
    }
  }
  print(c2.to_string());
  let sw = lit.swap(0, 1);
  show("swap", sw);
  show("trunc", grown.truncate(4));
  show("clone", grown.clone());
  show("windows0", grown.windows(3)[2]);
  show("filter", grown.filter((x: boolean): boolean => x));
  show("map", lit.map((x: boolean): boolean => !x));
  show("rev", lit.reverse());
  show("take", grown.take(7));
  show("zipped", lit.zip(lit.reverse()).map((p: (boolean, boolean)): boolean => p.0 && !p.1));
  let before = __heap_bump_bytes();
  let wide = __alloc_bool(100000 + n).with(99999, true);
  let used = __heap_bump_bytes() - before;
  print((used < 150000i64 && wide[99999] && !wide[0]).to_string());
}
`

const bytePackedBoolOutput = `alloc 10:0000000000
with 10:1001000001
a 10:1001000001
b 10:1101000001
lit 5:10110
dv 4:1011
grown 37:1001001001001001001001001001001001001
slice 15:010010010010010
concat 9:101101011
true
false
13
h 37:1001001001001001001001001001001001001
h2 37:1101001001001001001001001001001001001
row 2:10
row 3:010
row 4:0010
row 5:00010
999
swap 5:01110
trunc 4:1001
clone 37:1001001001001001001001001001001001001
windows0 3:010
filter 13:1111111111111
map 5:01001
rev 5:01101
take 7:1001001
zipped 5:10010
true
`

func TestSelfHostBytePackedBool(t *testing.T) {
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			bin := e2eharness.CompileSelfHostSource(t, target, bytePackedBoolProgram, []string{"FERN_SANITIZE=1", "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1"})
			out, err := runScaleTarget(t, target, bin).CombinedOutput()
			if err != nil {
				t.Fatalf("byte-packed bool: %v\n%s", err, out)
			}
			if !strings.HasPrefix(string(out), bytePackedBoolOutput) {
				t.Fatalf("output:\n%s\nwant prefix:\n%s", out, bytePackedBoolOutput)
			}
			assertBalancedCensus(t, string(out))
		})
	}
}
