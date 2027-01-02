package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// The program reads float lanes from a view: an array, a part of an array,
// and a loop over a view. With an argument it reads lanes that are not all
// inside the view.
const floatLaneViewLoadProg = `import "std/process";

function sum4(xs: [f32], at: i32): i32 {
  let v = __f32x4_load_view(xs, at);
  return (__f32x4_lane(v, 0) + __f32x4_lane(v, 1) + __f32x4_lane(v, 2) + __f32x4_lane(v, 3)) as i32;
}

function sum2(xs: [f64], at: i32): i32 {
  let v = __f64x2_load_view(xs, at);
  return (__f64x2_lane(v, 0) + __f64x2_lane(v, 1)) as i32;
}

function total(xs: [f32]): i32 {
  let acc = __f32x4_splat(0.0);
  let i = 0;
  while (i + 4 <= xs.len()) {
    acc = acc + __f32x4_load_view(xs, i);
    i += 4;
  }
  return (__f32x4_lane(acc, 0) + __f32x4_lane(acc, 1) + __f32x4_lane(acc, 2) + __f32x4_lane(acc, 3)) as i32;
}

function main(): i32 {
  let fs: f32[] = [];
  let ds: f64[] = [];
  for i in 0..20 {
    fs = fs.append(i as f32);
    ds = ds.append((i * 2) as f64);
  }
  if (sum4(fs, 0) != 6 || sum4(fs, 16) != 70) {
    return 1;
  }
  let part: [f32] = fs[3:13];
  if (sum4(part, 0) != 18 || sum4(part, 6) != 42) {
    return 2;
  }
  if (total(fs) != 190 || total(part) != 52) {
    return 3;
  }
  if (sum2(ds, 18) != 74) {
    return 4;
  }
  let pair: [f64] = ds[5:8];
  if (sum2(pair, 0) != 22 || sum2(pair, 1) != 26) {
    return 5;
  }
  let a = process.arguments();
  if (a.len() > 1) {
    // 10 elements in the part: index 7 needs elements 7 to 10.
    if (a[1] == "past") {
      return sum4(part, 7);
    }
    if (a[1] == "far") {
      return sum4(part, 1000000);
    }
    if (a[1] == "negative") {
      return sum4(part, -1);
    }
    if (a[1] == "array") {
      return sum4(fs, 17);
    }
    if (a[1] == "double") {
      return sum2(pair, 2);
    }
  }
  return 0;
}
`

// A float lane load from a view gives the elements of the view, and stops
// the program when the lanes are not all inside the view.
func TestSelfHostFloatLaneLoadFromView(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(floatLaneViewLoadProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOfFileArgs(t, src, target, nil, nil); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
		for _, outside := range []string{"past", "far", "negative", "array", "double"} {
			if stderr, code := cli.exitOfFileArgs(t, src, target, nil, []string{outside}); code != 134 {
				t.Errorf("%s %s: exit %d, want 134\n%s", target, outside, code, stderr)
			}
		}
	}
}
