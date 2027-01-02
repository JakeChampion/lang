package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// Each function reads lanes in a loop. dot reads two views, and the first
// load of its byte view is 16 bytes after the second. one starts its index
// at a parameter, and main gives it an offset below zero. down counts down.
// pairs reads f64 lanes, which are 8 bytes each, and words reads u16 lanes,
// which are 2 bytes each. find leaves its loop after
// the load, in a block that is not the last block of the loop. squares reads
// at an index that does not move by a constant, so it keeps the address of
// each load. again reads in an inner loop at the index of the outer loop: the
// load runs more than one time for each index, so it keeps its address also.
const lanePointerFuncs = `
@noinline function dot(a: [f32], at_a: i32, b: [u8], at_b: i32, count: i32): f32 {
    let s0 = __f32x4_splat(0.0f32);
    let s1 = s0;
    let i = 0;
    while (i + 8 <= count) {
        let w1 = __f32x4_from_bits(__u32x4_load_view(b, at_b + 4 * i + 16));
        let w0 = __f32x4_from_bits(__u32x4_load_view(b, at_b + 4 * i));
        s0 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i), w0, s0);
        s1 = __f32x4_mul_add(__f32x4_load_view(a, at_a + i + 4), w1, s1);
        i += 8;
    }
    let v = s0 + s1;
    return __f32x4_lane(v, 0) + __f32x4_lane(v, 1) + __f32x4_lane(v, 2) + __f32x4_lane(v, 3);
}
@noinline function one(a: [f32], at_a: i32, from: i32, count: i32): f32 {
    let s = __f32x4_splat(0.0f32);
    let i = from;
    while (i + 4 <= count) {
        s = s + __f32x4_load_view(a, at_a + i);
        i += 4;
    }
    return __f32x4_lane(s, 0) + __f32x4_lane(s, 1) + __f32x4_lane(s, 2) + __f32x4_lane(s, 3);
}
@noinline function down(a: [f32], count: i32): f32 {
    let s = __f32x4_splat(0.0f32);
    let i = count - 4;
    while (i >= 0) {
        s = s + __f32x4_load_view(a, i);
        i -= 4;
    }
    return __f32x4_lane(s, 0) + __f32x4_lane(s, 1) + __f32x4_lane(s, 2) + __f32x4_lane(s, 3);
}
@noinline function pairs(a: f64[], count: i32): f64 {
    let s = __f64x2_splat(0.0);
    let i = 0;
    while (i + 2 <= count) {
        s = s + __f64x2_load(a, i);
        i += 2;
    }
    return __f64x2_lane(s, 0) + __f64x2_lane(s, 1);
}
@noinline function words(a: [u16], count: i32): i32 {
    let s = __u16x8_splat(0);
    let i = 0;
    while (i + 8 <= count) {
        s = s + __u16x8_load_elems(a, i);
        i += 8;
    }
    return __u16x8_lane(s, 0) + __u16x8_lane(s, 7);
}
@noinline function find(b: [u8], x: u8): i32 {
    let want = __u8x16_splat(x);
    let i = 0;
    while (i + 16 <= b.len()) {
        let m = __u8x16_bitmask(__u8x16_eq(__u8x16_load_view(b, i), want));
        if (m != 0) {
            return i;
        }
        i += 16;
    }
    return -1;
}
@noinline function again(a: [f32], width: i32, count: i32): f32 {
    let s = __f32x4_splat(0.0f32);
    let i = 0;
    while (i + 4 <= width) {
        let r = 0;
        while (true) {
            s = s + __f32x4_load_view(a, i);
            r += 1;
            if (r >= count) {
                break;
            }
        }
        i += 4;
    }
    return __f32x4_lane(s, 0) + __f32x4_lane(s, 1) + __f32x4_lane(s, 2) + __f32x4_lane(s, 3);
}
@noinline function squares(a: [f32], count: i32): f32 {
    let s = __f32x4_splat(0.0f32);
    let i = 0;
    while (i * i + 4 <= count) {
        s = s + __f32x4_load_view(a, i * i);
        i += 1;
    }
    return __f32x4_lane(s, 0) + __f32x4_lane(s, 1) + __f32x4_lane(s, 2) + __f32x4_lane(s, 3);
}
`

const lanePointerMain = `
import "std/process";

function main(): i32 {
    let a = __alloc_f32(64);
    let b = __alloc_u8(256);
    let d = __alloc_f64(16);
    for i in 0..64 {
        a = a.with(i, i as f32);
        b = b.with(4 * i + 3, 63 as u8);
    }
    for i in 0..16 {
        d = d.with(i, (3 * i) as f64);
    }
    let e: u16[] = [];
    for i in 0..41 {
        e = e.append((5 * i) as u16);
    }
    if process.arguments().len() > 99 { return dot(a, 0, b, 0, 8) as i32; }
    let sum = dot(a, 8, b, 32, 40) as i32 - 500;
    sum += 3 * (one(a, 3, 0, 20) as i32);
    sum += 5 * (one(a, -4, 4, 24) as i32);
    sum += 7 * (down(a, 16) as i32);
    sum += 11 * (pairs(d, 15) as i32);
    sum += 13 * (squares(a, 60) as i32);
    let text = __alloc_u8(100);
    text = text.with(70, 9 as u8);
    sum += 17 * find(text, 9 as u8);
    sum += 19 * (again(a, 16, 2) as i32);
    sum += 23 * words(e, 40);
    return sum % 251;
}
`

func TestSelfHostLanePointersAgreeWithInterp(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "lanes.fern")
	if err := os.WriteFile(src, []byte(lanePointerFuncs+lanePointerMain), 0o644); err != nil {
		t.Fatal(err)
	}
	oracle := exec.Command(h.native, "-interp", src)
	_ = oracle.Run()
	if oracle.ProcessState == nil || !oracle.ProcessState.Exited() {
		t.Fatalf("the interpreter did not exit normally: %v", oracle.ProcessState)
	}
	want := oracle.ProcessState.ExitCode()
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "lanes-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, the interpreter's is %d", tg.target, got, want)
		}
	}
}

// On arm64 a lane load whose index moves by a constant reads from a pointer
// of the loop, and the last load of an address moves the pointer.
func TestSelfHostLanePointerInstructions(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "lanes.fern")
	if err := os.WriteFile(src, []byte(lanePointerFuncs+lanePointerMain), 0o644); err != nil {
		t.Fatal(err)
	}
	asm, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	// moved is the step of the loads that move a pointer. loads is the
	// number of those loads, and other is the number of the loads that
	// have a check of their own in the loop.
	shapes := []struct {
		name  string
		want  []string
		moved string
		loads int
		other int
	}{
		{"__fn_dot:", []string{
			`ldr q\d+, \[(x\d+), #16\]\n\s+ldr q\d+, \[x\d+\], #32\n`,
			`ldr q\d+, \[(x\d+), #-16\]\n\s+fmla [^\n]+\n\s+ldr q\d+, \[x\d+\], #32\n`,
		}, "32", 6, 2},
		{"__fn_one:", nil, "16", 2, 0},
		{"__fn_down:", nil, "-16", 2, 0},
		{"__fn_pairs:", nil, "16", 2, 0},
		{"__fn_words:", nil, "16", 2, 0},
		{"__fn_find:", nil, "16", 1, 0},
		{"__fn_again:", nil, "16", 0, 2},
		{"__fn_squares:", []string{`lsl #2\n\s+ldr q\d+, \[x17, #8\]`}, "16", 0, 1},
	}
	load := regexp.MustCompile(`\bldr q\d+, \[`)
	for _, sh := range shapes {
		body := asmFunction(string(asm), sh.name)
		if body == "" {
			t.Fatalf("no %s in the listing", sh.name)
		}
		for _, re := range sh.want {
			if !regexp.MustCompile(re).MatchString(body) {
				t.Errorf("%s lacks %q:\n%s", sh.name, re, body)
			}
		}
		moved := len(regexp.MustCompile(`\bldr q\d+, \[x\d+\], #`+sh.moved+`\n`).FindAllString(body, -1))
		if all := len(load.FindAllString(body, -1)); moved != sh.loads || all-moved != sh.other {
			t.Errorf("%s has %d lane loads and %d move a pointer, want %d and %d:\n%s", sh.name, all, moved, sh.loads+sh.other, sh.loads, body)
		}
	}
}
