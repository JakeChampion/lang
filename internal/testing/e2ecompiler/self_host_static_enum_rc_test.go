package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Color has no payload, so each of its values is a static object. Mark has
// a payload variant, so its values are counted boxes.
const staticEnumProgram = `import "core/mem";
enum Color { Red, Black }
enum Mark { Plain, Tagged(string) }
enum Tree { Node(Color, Tree, i32, Tree), Leaf }
struct Pen { color: Color, mark: Mark, width: i32 }
struct Lens { color: Color, pen: Pen, key: u8[] }

@noinline
function paint(t: Tree, c: Color): Tree {
  match (t) {
    Node(_, l, k, r) => { return Node(c, l, k, r); },
    Leaf => { return Leaf; }
  }
}

@noinline
function shade(t: Tree): Color {
  match (t) {
    Node(c, _, _, _) => { return c; },
    Leaf => { return Black; }
  }
}

@noinline
function remark(p: Pen, m: Mark): Pen {
  return Pen { ...p, mark: m };
}

@noinline
function pen_of(c: Color, key: u8[]): Pen {
  return Pen { color: c, mark: Plain, width: key.len() };
}

@noinline
function with_pen(l: Lens, key: u8[]): Lens {
  return Lens { ...l, pen: pen_of(l.color, key) };
}

@noinline
function recolor(l: Lens): Lens {
  let m = Lens { ...l, color: Black };
  return with_pen(m, [9u8, 9u8]);
}

@noinline
function red(c: Color): boolean {
  match (c) {
    Red => { return true; },
    Black => { return false; }
  }
}

function count_red(cs: Color[]): i32 {
  let n = 0;
  for c in cs {
    if (red(c)) { n += 1; }
  }
  return n;
}

function main(): i32 {
  let t = Node(Red, Node(Black, Leaf, 1, Leaf), 2, Leaf);
  let u = paint(t, Black);
  if (red(shade(u))) { return 1; }
  if (!red(shade(t))) { return 2; }
  let cs: Color[] = [Red, Black, Red];
  cs = cs.append(shade(t));
  cs = cs.with(1, Red);
  if (count_red(cs) != 4) { return 3; }
  let o: Option[Color] = Some(Black);
  if let Some(c) = o {
    if (red(c)) { return 4; }
  }
  let p = Pen { color: Red, mark: Tagged("x"), width: 2 };
  let q = remark(p, Plain);
  if (!red(q.color) || q.width != 2) { return 5; }
  let pair = (Black, "two");
  if (red(pair.0)) { return 6; }
  let cell: Cell[Color] = cell_new(Red);
  cell.set(Black);
  if (red(cell.get())) { return 7; }
  let l = recolor(Lens { color: Red, pen: q, key: [1u8] });
  if (red(l.color) || red(l.pen.color) || l.pen.width != 2) { return 8; }
  print("ok");
  return 0;
}
`

// TestSelfHostStaticEnumHoldsNoCount checks that a value of an enum whose
// variants hold no field is not counted, and that an enum with a payload
// variant still is.
func TestSelfHostStaticEnumHoldsNoCount(t *testing.T) {
	h := selfHostCLIForHost(t)
	src := filepath.Join(t.TempDir(), "static_enum.fern")
	if err := os.WriteFile(src, []byte(staticEnumProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	paint := certifierDumpOf(t, h, src, "paint")
	// The Color and the i32 key of a Node share its first word.
	if !regexp.MustCompile(`(?m) = binary or v[0-9]+ v1$`).MatchString(paint) || strings.Contains(paint, "__fern_rc_inc v1\n") {
		t.Errorf("paint must put its Color parameter in the first word with no retain:\n%s", paint)
	}
	if strings.Contains(paint, " = ld_at rc v0\n") {
		t.Errorf("paint must not read the old Color field to release it:\n%s", paint)
	}
	if !strings.Contains(paint, "ld_at 8 rc v0") || !strings.Contains(paint, "ld_at 16 rc v0") {
		t.Errorf("paint must still count the Tree children it copies:\n%s", paint)
	}
	shade := certifierDumpOf(t, h, src, "shade")
	if !strings.Contains(shade, " = ld_at u8 v0\n") || strings.Contains(shade, "__fern_rc_inc") {
		t.Errorf("shade must read the Color field as a byte, with no retain:\n%s", shade)
	}
	// remark takes its Pen as fields: the Color and the width are words (1),
	// the Mark it replaces is borrowed (2), and the new Mark is owned (3).
	if abi := certifierABIOf(t, h, src, "remark"); abi != "1213" {
		t.Errorf("remark: abi=%s, want 1213: a Color holds no count and a Mark does", abi)
	}

	if out, err := exec.Command(buildLangBinForInterp(t), "-interp", src).CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "ok" {
		t.Fatalf("interpreter: %v\n%s", err, out)
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_STRICT_IR=1", "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("exit %d (1-8 name the check in main that failed): %s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
}

// certifierABIOf gives the modes of each parameter of name, as the census
// line of the certifier writes them.
func certifierABIOf(t *testing.T, h ssaBackendHost, src, name string) string {
	t.Helper()
	cmd := exec.Command(h.cli, "-O", "-target", "x86-64-linux", "-emit", "asm", "-o", filepath.Join(t.TempDir(), "out.s"), src, h.stdlib)
	cmd.Env = append(os.Environ(), "FERN_RC_CERTIFY=report", "FERN_RC_CERTIFY_MEMO=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("census of %s: %v\n%s", name, err, out)
	}
	m := regexp.MustCompile(`(?m)^FERN_RC_CERTIFY: census ` + regexp.QuoteMeta(name) + ` .* abi=(\S*)$`).FindSubmatch(out)
	if m == nil {
		t.Fatalf("no census line of %s:\n%s", name, out)
	}
	return string(m[1])
}
