package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Appending a million elements one at a time finishes well inside the budget:
// each append extends the array in place rather than copying it (#13394).
func TestSelfHostInterpAppendIsLinear(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "append_million.fern")
	prog := `function main(): i32 {
  let xs: i32[] = [];
  let i: i32 = 0;
  while (i < 1000000) {
    xs = xs.append(i);
    i = i + 1;
  }
  print(xs.len());
  print(xs[0] + xs[999999]);
  return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	const budget = 2 * time.Minute
	cmd := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	timer := time.AfterFunc(budget, func() { cmd.Process.Kill() })
	err := cmd.Wait()
	timer.Stop()
	elapsed := time.Since(start)
	if elapsed >= budget {
		t.Fatalf("fern -interp took longer than %v to append 1,000,000 elements", budget)
	}
	if want := "1000000\n999999\n"; err != nil || out.String() != want {
		t.Fatalf("fern -interp: %v, output %q; want %q", err, out.String(), want)
	}
	t.Logf("1,000,000 appends in %v", elapsed)
}

// An append, a with and a concat to an array with reserved slots do not copy
// it, and the reserved slots keep their values (#21411).
func TestSelfHostInterpReservedAppendIsLinear(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "append_reserved.fern")
	prog := `import "std/array";
function sum(xs: u8[]): i32 {
  let n = 0;
  for x in xs {
    n += x as i32;
  }
  return n;
}
function main(): i32 {
  unsafe {
    let n = 100000;
    let out: u8[] = __alloc_u8(n);
    __arr_set_len(out, 0);
    for i in 0..n / 2 {
      out = out.append((i & 7) as u8);
      out = out.with(i, (out[i] as i32 + 1) as u8);
    }
    let more: u8[] = [1u8];
    for i in 0..n / 4 {
      out = out.concat(more);
    }
    print(out.len());
    print(sum(out));
    let kept = out;
    out = out.append(9u8);
    __arr_set_len(kept, 3);
    print(sum(kept));
    print(out.len());

    // The slots after the length keep the elements that a truncate removes.
    let small: u8[] = __alloc_u8(8);
    for i in 0..8 {
      small = small.with(i, (i + 1) as u8);
    }
    __arr_set_len(small, 2);
    small = small.append(50u8);
    let held = cell_new(small);
    let seen = held.get();
    __arr_set_len(seen, 8);
    print(sum(seen));
    small = small.truncate(1);
    __arr_set_len(small, 4);
    print(sum(small));
    let words: u8[] = [1u8, 2u8, 3u8, 4u8];
    __arr_set_len(words, 1);
    words = words.append(70u8).swap(0, 1);
    print(words[0]);
    __arr_set_len(words, 4);
    print(sum(words));
  }
  return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	native, _, _ := runInterpCLI(t, runX86_64Bin(cli.runner, cli.x86Binary(t, src)), "")
	const want = "75000\n250000\n6\n75001\n83\n57\n70\n78\n"
	if native != want {
		t.Fatalf("x86-64 printed %q; want %q", native, want)
	}
	const budget = 20 * time.Second
	start := time.Now()
	out, stderr, code := runInterpCLI(t, runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib), "")
	if out != want || code != 0 {
		t.Fatalf("fern -interp: exit %d, stdout %q (stderr %q); want %q", code, out, stderr, want)
	}
	if elapsed := time.Since(start); elapsed > budget {
		t.Fatalf("fern -interp took %v; want less than %v", elapsed, budget)
	}
}

// Arrays keep value semantics however they are shared: appending to one
// holder never shows in another, whether the other is a binding, a struct
// field, a closure capture, an argument, an element of another array, or an
// earlier state of the same binding. An array whose length a builtin set
// appends after that length.
func TestSelfHostInterpAppendKeepsValueSemantics(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := buildFernCLIBin(t)
	src := filepath.Join(t.TempDir(), "append_aliases.fern")
	prog := `struct Holder { xs: i32[] }

function grow(p: i32[], v: i32): i32[] {
  return p.append(v);
}

function show(label: string, xs: i32[]): void {
  let s: string = label + ":";
  for x in xs {
    s = s + " " + x.to_string();
  }
  print(s);
}

function show_bytes(label: string, xs: u8[]): void {
  let s: string = label + ":";
  for x in xs {
    s = s + " " + x.to_string();
  }
  print(s);
}

function main(): i32 {
  unsafe {
    let a: i32[] = [1, 2];
    let b: i32[] = a;
    b = b.append(3);
    a = a.append(4);
    show("a", a);
    show("b", b);

    let base: i32[] = [7];
    let h: Holder = Holder { xs: base };
    base = base.append(8);
    h = Holder { ...h, xs: h.xs.append(9) };
    let h2: Holder = h;
    h2 = Holder { ...h2, xs: h2.xs.append(10) };
    show("base", base);
    show("h.xs", h.xs);
    show("h2.xs", h2.xs);

    let c: i32[] = [10];
    let add = (v: i32): i32[] => { return c.append(v); };
    let c1: i32[] = add(11);
    let c2: i32[] = add(12);
    c = c.append(13);
    show("c", c);
    show("c1", c1);
    show("c2", c2);

    let d: i32[] = [20, 21];
    let e: i32[] = grow(d, 22);
    let g: i32[] = grow(d, 23);
    d = d.append(24);
    show("d", d);
    show("e", e);
    show("g", g);

    let inner: i32[] = [30];
    let outer: i32[][] = [inner];
    inner = inner.append(31);
    outer = outer.append(inner);
    inner = inner.append(32);
    show("outer[0]", outer[0]);
    show("outer[1]", outer[1]);
    show("inner", inner);

    let xs: i32[] = [];
    let snap: i32[] = [];
    let i: i32 = 0;
    while (i < 5) {
      xs = xs.append(i);
      if (i == 2) {
        snap = xs;
      }
      i = i + 1;
    }
    snap = snap.append(99);
    xs = xs.append(5);
    show("snap", snap);
    show("xs", xs);

    let buf: u8[] = [1u8, 2u8, 3u8, 4u8];
    let held: u8[] = buf;
    __arr_set_len(buf, 2);
    buf = buf.append(9u8);
    held = held.append(7u8);
    show_bytes("buf", buf);
    show_bytes("held", held);
    return 0;
  }
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "a: 1 2 4\nb: 1 2 3\n" +
		"base: 7 8\nh.xs: 7 9\nh2.xs: 7 9 10\n" +
		"c: 10 13\nc1: 10 11\nc2: 10 12\n" +
		"d: 20 21 24\ne: 20 21 22\ng: 20 21 23\n" +
		"outer[0]: 30\nouter[1]: 30 31\ninner: 30 31 32\n" +
		"snap: 0 1 2 99\nxs: 0 1 2 3 4 5\n" +
		"buf: 1 2 9\nheld: 1 2 7\n"
	sOut, sErr, sCode := runInterpCLI(t, runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib), "")
	oOut, oErr, oCode := runInterpCLI(t, exec.Command(oracle, "-interp", src), "")
	xOut, xErr, xCode := runInterpCLI(t, runX86_64Bin(cli.runner, cli.x86Binary(t, src)), "")
	if xOut != want || xCode != 0 {
		t.Fatalf("x86-64: exit %d, stdout %q (stderr %q); want %q", xCode, xOut, xErr, want)
	}
	if sOut != want || sCode != 0 {
		t.Errorf("fern -interp: exit %d, stdout %q (stderr %q); want %q", sCode, sOut, sErr, want)
	}
	if oOut != want || oCode != 0 {
		t.Errorf("fern-oracle -interp: exit %d, stdout %q (stderr %q); want %q", oCode, oOut, oErr, want)
	}
}

// A value block that reads an array does not move the array into a cell, so
// the append after it still extends the array in place (#15842).
func TestSelfHostInterpAppendBesideValueBlockIsLinear(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "append_beside_block.fern")
	prog := `function main(): i32 {
  let xs: i32[] = [0];
  let total = 0;
  for i in 0..200000 {
    let n = if (i >= 0) { xs.len() } else { -1 };
    total = total + n % 2;
    xs = xs.append(i);
  }
  print(xs.len());
  print(total);
  return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	const budget = 2 * time.Minute
	cmd := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	timer := time.AfterFunc(budget, func() { cmd.Process.Kill() })
	err := cmd.Wait()
	timer.Stop()
	elapsed := time.Since(start)
	if elapsed >= budget {
		t.Fatalf("fern -interp took longer than %v for 200,000 appends beside a value block", budget)
	}
	if want := "200001\n100000\n"; err != nil || out.String() != want {
		t.Fatalf("fern -interp: %v, output %q; want %q", err, out.String(), want)
	}
	t.Logf("200,000 appends beside a value block in %v", elapsed)
}

// A closure that a value block makes still reads the binding, not a copy: it
// sees a write after the block. A value block itself reads the value of the
// binding when it runs.
func TestSelfHostInterpValueBlockClosureSeesLaterWrite(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := buildFernCLIBin(t)
	src := filepath.Join(t.TempDir(), "block_closure_write.fern")
	prog := `function main(): i32 {
  let x = 1;
  let f = { let g = () => x; g };
  let h = if (x > 0) { let k = () => x + 10; k } else { () => 0 };
  let seen = { x };
  x = 2;
  print(f());
  print(h());
  print(seen);
  let xs: i32[] = [];
  let lens: i32[] = [];
  for i in 0..5 {
    let n = if (i % 2 == 0) { xs.len() } else { -1 };
    lens = lens.append(n);
    xs = xs.append(i);
  }
  print(xs.len());
  print(lens[0] + lens[2] + lens[4]);
  return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "2\n12\n1\n5\n6\n"
	sOut, sErr, sCode := runInterpCLI(t, runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib), "")
	oOut, oErr, oCode := runInterpCLI(t, exec.Command(oracle, "-interp", src), "")
	xOut, xErr, xCode := runInterpCLI(t, runX86_64Bin(cli.runner, cli.x86Binary(t, src)), "")
	if xOut != want || xCode != 0 {
		t.Fatalf("x86-64: exit %d, stdout %q (stderr %q); want %q", xCode, xOut, xErr, want)
	}
	if sOut != want || sCode != 0 {
		t.Errorf("fern -interp: exit %d, stdout %q (stderr %q); want %q", sCode, sOut, sErr, want)
	}
	if oOut != want || oCode != 0 {
		t.Errorf("fern-oracle -interp: exit %d, stdout %q (stderr %q); want %q", oCode, oOut, oErr, want)
	}
}

func TestSelfHostInterpBuilderReturn(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "builder_return.fern")
	const prog = `import "core/int";
import "core/map";
function array_case(stop: boolean): i32 {
  let out: i32[] = Array.build((b: ArrayBuilder[i32]): void => {
    b.append(3);
    if (stop) { return 42; }
    b.append(5);
  });
  return out[0] + out[1];
}
function map_case(stop: boolean): i32 {
  let out: Map[i32, i32] = Map.build((b: MapBuilder[i32, i32]): void => {
    b.insert(1, 4);
    if (stop) { return 43; }
    b.insert(2, 6);
  });
  return out.get_or(1, 0) + out.get_or(2, 0);
}
function main(): i32 {
  print(array_case(false));
  print(array_case(true));
  print(map_case(false));
  print(map_case(true));
  return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, cmd := range map[string]*exec.Cmd{
		"interp": runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib),
		"oracle": exec.Command(buildFernCLIBin(t), "-interp", src),
		"native": runX86_64Bin(cli.runner, cli.x86Binary(t, src)),
	} {
		t.Run(name, func(t *testing.T) {
			out, err := cmd.CombinedOutput()
			if err != nil || string(out) != "8\n42\n10\n43\n" {
				t.Fatalf("builder returns: %v, output %q", err, out)
			}
		})
	}
}
