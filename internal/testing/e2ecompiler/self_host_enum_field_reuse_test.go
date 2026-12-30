package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The read of a field whose enum has no payload copies the index of the
// variant. It does not keep the record alive, so an update in a function with
// an early return builds its result in the box of the record that it owns.
func TestSelfHostEnumFieldReadLeavesItsRecordFree(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(enumFieldReuseMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}

const enumFieldReuseMain = `import "core/cmp";

@derive(cmp.Eq)
enum Part { Size, Bytes, Last }
struct Decoder { part: Part, held: u8[], left: i32 }
enum Step { More(Decoder, i32), End(i32) }

@noinline function (d: Decoder) feed(n: i32): Step {
  let cur = Decoder { ...d, held: [] };
  for i in 0..n {
    if (cur.part == Size) {
      cur = Decoder { ...cur, part: Bytes, left: cur.left + 1 };
    } else {
      cur = Decoder { ...cur, part: Size };
    }
  }
  if (cur.left > 100000) {
    return End(cur.left);
  }
  return More(Decoder { ...cur, held: [1u8] }, n);
}

@noinline function decoder(part: Part, n: i32): Decoder {
  return Decoder { part: part, held: [n as u8], left: n };
}

// The record dies before the last use of the part.
@noinline function part_after(n: i32): Part {
  let part = decoder(if (n % 2 == 0) { Last } else { Bytes }, n).part;
  let other = decoder(Size, n);
  return if (other.left == n) { part } else { other.part };
}

@noinline function part_of_cell(c: Cell[Part], n: i32): Part {
  let before = c.get();
  c.set(if (n % 2 == 0) { Last } else { Bytes });
  return before;
}

function main(): i32 {
  let d = decoder(Size, 0);
  let fed = 0;
  let before = __heap_alloc_count();
  for i in 0..1000 {
    match (d.feed(i % 5)) {
      More(next, n) => {
        d = next;
        fed += n;
      },
      End(_) => {
        return 1;
      }
    }
  }
  // One allocation for each step, which is the box of the step.
  let made = __heap_alloc_count() - before;
  if (d.left != 1000 || fed != 2000) {
    return 2;
  }
  if (made > 1000) {
    eprint("allocations: " + made.to_string());
    return 3;
  }
  if (part_after(4) != Last || part_after(5) != Bytes) {
    return 4;
  }
  let c = cell_new(Size);
  if (part_of_cell(c, 4) != Size || part_of_cell(c, 5) != Last || c.get() != Bytes) {
    return 5;
  }
  return 0;
}
`
