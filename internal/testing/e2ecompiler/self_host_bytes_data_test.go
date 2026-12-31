package e2ecompiler

import (
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The three forms of a byte view: an owned array, a slice of one, and the
// bytes of a string.
const bytesDataProg = `function sum(p: usize, n: i32): i32 {
  let t = 0;
  unsafe {
    for i in 0..n {
      t += __load_u8(p + i as usize);
    }
  }
  return t;
}

@noinline function view_sum(b: [u8]): i32 {
  unsafe {
    return sum(__bytes_data(b), b.len());
  }
}

function main(): i32 {
  let xs: u8[] = [];
  for i in 0..10 {
    xs = xs.append((i + 1) as u8);
  }
  let s = "hello, world";
  let owned = unsafe { sum(__bytes_data(xs), xs.len()) };
  print(view_sum(xs).to_string() + " " + view_sum(xs[2:5]).to_string() + " " + view_sum(s.as_bytes()).to_string() + " " + owned.to_string() + " " + view_sum([]).to_string());
  return 0;
}
`

// __bytes_data gives the address of the bytes of each form of a byte view.
func TestSelfHostBytesDataEveryTarget(t *testing.T) {
	h := selfHostCLIForHost(t)
	h.cli = e2eharness.RuntimeCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			got, _ := routedMapRun(t, h.cli, h.stdlib, bytesDataProg, target)
			if got != "55 12 1160 55 0" {
				t.Fatalf("%s: got %q, want %q", target, got, "55 12 1160 55 0")
			}
		})
	}
}

const lastUseAddressProg = `struct Image { width: i32, height: i32, pixels: u8[] }

struct Name { text: string, line: i32 }

// The first copy is the last use of img.pixels, and img is then free for
// the result.
function (own img: Image) turned(kind: i32): Image {
  if kind < 2 {
    return img;
  }
  let w = img.height;
  let h = img.width;
  let n = w * h;
  let out = __alloc_u8(n);
  unsafe {
    let from = __alloc(n);
    let to = __alloc(n);
    __memcpy(from, __bytes_data(img.pixels), n);
    for y in 0..h {
      for x in 0..w {
        let v = __load_u8(from + (x * h + y) as usize);
        __store_u8(to + (y * w + x) as usize, v);
      }
    }
    __memcpy(__bytes_data(out), to, n);
    __free(from, n);
    __free(to, n);
  }
  Image { width: w, height: h, pixels: out }
}

// The same with the bytes of a string.
@noinline
function copied(own name: Name): i32 {
  let line = name.line;
  let n = name.text.len();
  let sum = 0;
  unsafe {
    let from = __alloc(n);
    let scratch = __alloc(16);
    __memcpy(from, __str_bytes(name.text, scratch), n);
    for i in 0..n {
      sum = sum * 3 + __load_u8(from + i as usize) & 65535;
    }
    __free(from, n);
    __free(scratch, 16);
  }
  sum + line
}

function made(n: i32): Image {
  let px: u8[] = [];
  for i in 0..n * 2 {
    px = px.append((i * 7) as u8);
  }
  Image { width: n, height: 2, pixels: px }
}

function both(k: i32): i32 {
  let a = made(k * 100).turned(k);
  let b = made(k * 60).turned(k + 1);
  let sum = a.width + b.width;
  for p in a.pixels {
    sum = sum + p as i32;
  }
  for p in b.pixels {
    sum = sum * 3 + p as i32 & 65535;
  }
  sum
}

function main(): i32 {
  let want = [23826, 19988, 63676, 19990];
  for k in 1..3 {
    if both(k) != want[2 * k - 2] {
      return k;
    }
    if copied(Name { text: "a longer text of the number " + k.to_string(), line: k }) != want[2 * k - 1] {
      return 10 + k;
    }
  }
  42
}
`

// The storage lives until the call that uses its address ends, also when the
// address is the last use of a value that the function owns.
func TestSelfHostAnAddressHoldsItsStorage(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, lastUseAddressProg, target, "FERN_SANITIZE=1")
			if code != 42 {
				t.Fatalf("exit = %d, want 42\n%s", code, stderr)
			}
		})
	}
}
