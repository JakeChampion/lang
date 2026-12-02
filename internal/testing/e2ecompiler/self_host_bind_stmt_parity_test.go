package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

type bindStmtParityCase struct {
	name        string
	src         string
	minCompared int
}

var bindStmtParityCases = []bindStmtParityCase{
	{
		name: "let forms",
		src: `struct P { x: i32, y: string }
struct G { v: i32 }
enum Shape { P(P), G(G) }
function mk(): P { return P { x: 1, y: "a" }; }
function main(): i32 {
  let inferred = 41;
  let annotated: i32 = 1;
  let s: string = "hi";
  let sv: str = "view";
  let f: f64 = 1.5;
  let b: boolean = true;
  let arr: i32[] = [1, 2, 3];
  let arr2: string[][] = [];
  let p: P = mk();
  let u: Shape = P(mk());
  let m: Map[string, i32] = {};
  let tup: (i32, string) = (1, "a");
  let fnv: fn = (z: i32): i32 => { return z; };
  let unknownAnn: NoSuchType = 1;
  let mismatch: i32 = "not an i32";
  let slice: [i32] = arr;
  return annotated + inferred + p.x + arr[0];
}`,
		minCompared: 18,
	},
	{
		name: "destructuring",
		src: `struct P { x: i32, y: i32 }
struct One { only: i32 }
function main(): i32 {
  let p: P = P { x: 1, y: 2 };
  let (a, b) = (1, "two");
  let P { x, y } = p;
  let One { only } = One { only: 3 };
  let whole @ P { x: rx, y: ry } = p;
  let t3 = (1, 2, 3);
  let (c, d, e) = t3;
  return a + x + y + only + rx + ry + c + d + e + whole.x;
}`,
		minCompared: 8,
	},
	{
		name: "nested bodies",
		src: `function side(n: i32): i32 { return n; }
function main(): i32 {
  let n: i32 = 0;
  side(n);
  if (n > 0) { let t: i32 = 1; n = n + t; } else { let e: string = "x"; n = n + e.len(); }
  while (n < 5) { let w = n; if (w > 3) { break; } n = n + 1; continue; }
  let arr: i32[] = [1, 2];
  for x in arr { let q: i32 = x; n = n + q; }
  defer side(n);
  return n;
}`,
		minCompared: 21,
	},
	{
		name: "lambdas and recursive locals",
		src: `function main(): i32 {
  function rec(n: i32): i32 { if (n <= 0) { return 0; } return rec(n - 1); }
  let lam = (z: i32): i32 => { return z + 1; };
  let lam2: fn = (z: f64): f64 => { return z; };
  let arrfn: fn[] = [];
  let used = lam(1) + rec(2);
  return used + arrfn.len();
}`,
		minCompared: 6,
	},
	{
		name: "top-level statements",
		src: `struct P { x: i32 }
let top: i32 = 7;
let topInferred = top + 1;
let (ta, tb) = (1, 2);
function main(): i32 { return top + topInferred + ta + tb; }`,
		minCompared: 4,
	},
	{
		name: "unparseable statement",
		src: `function main(): i32 {
  let arr: i32[] = [1];
  for in arr { let q = 1; }
  let after: i32 = 2;
  return after;
}`,
		minCompared: 4,
	},
	{
		name: "match arms",
		src: `struct P { x: i32 }
struct Q { r: string }
enum Shape { P(P), Q(Q) }
function main(): i32 {
  let sh: Shape = P(P { x: 2 });
  let n: i32 = 0;
  match (sh) {
    P(pp) => { let mv: i32 = pp.x; n = n + mv; },
    Q(qq) => { let mq = qq.r; n = n + mq.len(); }
  }
  match (n) { 0 => { let z = 1; n = n + z; }, _ => { let o: i32 = 2; n = n + o; } }
  return n;
}`,
		minCompared: 13,
	},
}

var stmtEnumRE = regexp.MustCompile(`(?s)pub enum Stmt \{(.*?)\}`)

var stmtVariantRE = regexp.MustCompile(`^(\w+)\((\w+)\)$`)

func astStmtForms(t *testing.T) []string {
	t.Helper()
	p, err := filepath.Abs("../../../compiler/ast.fern")
	if err != nil {
		t.Fatalf("abs ast.fern: %v", err)
	}
	src, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read ast.fern: %v", err)
	}
	m := stmtEnumRE.FindStringSubmatch(string(src))
	if m == nil {
		t.Fatalf("ast.fern no longer declares `pub enum Stmt { … }`, so this gate cannot tell which statement forms the corpus has to cover")
	}
	var out []string
	for _, part := range strings.Split(m[1], ",") {
		variant := strings.TrimSpace(part)
		if variant == "" {
			continue
		}
		v := stmtVariantRE.FindStringSubmatch(variant)
		if v == nil || v[1] != v[2] || !strings.HasPrefix(v[1], "Stmt") {
			t.Fatalf("read %q out of ast.fern's Stmt enum, which is not a statement form — the declaration's shape changed and this gate is reading it wrong", variant)
		}
		out = append(out, v[1])
	}
	if len(out) < 8 {
		t.Fatalf("ast.fern's Stmt enum read as only %d forms (%s); the coverage check below would be vacuous", len(out), strings.Join(out, ", "))
	}
	sort.Strings(out)
	return out
}

func TestSelfHostBindStmtScopeParity(t *testing.T) {
	driver := hostDriverBin(t, "drivers/bind_stmt_parity_run.fern")

	covered := map[string]bool{}
	for _, tc := range bindStmtParityCases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(driver)
			cmd.Stdin = strings.NewReader(tc.src)
			var stderr strings.Builder
			cmd.Stderr = &stderr
			out, runErr := cmd.Output()

			var diffs []string
			compared := -1
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				switch {
				case line == "":
				case strings.HasPrefix(line, "# compared "):
					n, err := strconv.Atoi(strings.TrimPrefix(line, "# compared "))
					if err != nil {
						t.Fatalf("unreadable count line %q", line)
					}
					compared = n
				case strings.HasPrefix(line, "# forms "):
					for _, f := range strings.Split(strings.TrimPrefix(line, "# forms "), ",") {
						covered[f] = true
					}
				default:
					diffs = append(diffs, line)
				}
			}

			if compared < 0 {
				t.Fatalf("the driver reported no statement count — it did not run to the end.\nstdout:\n%s\nstderr:\n%s\nerr: %v", out, stderr.String(), runErr)
			}
			if compared < tc.minCompared {
				t.Errorf("the driver compared %d statements, fewer than the %d this row is written to reach — the program stopped parsing, or the walk stopped descending, so an agreement here proves nothing.\nstderr:\n%s",
					compared, tc.minCompared, stderr.String())
			}
			if len(diffs) > 0 {
				t.Errorf("bind_stmt and check_stmt left different bindings on %d statement(s):\n    %s\n\n"+
					"    bind_stmt is check_stmt's scope half, and twelve diagnostic walkers take their scope from it. A name that resolves\n"+
					"    in one and not the other shows up as a spurious or missing diagnostic far from the statement that caused it.\n"+
					"    Move the two into step in compiler/checker.fern; do not adjust the corpus to avoid the shape.",
					len(diffs), strings.Join(diffs, "\n    "))
			}
			if runErr != nil && len(diffs) == 0 && compared >= tc.minCompared {
				t.Errorf("driver exited non-zero with nothing to report: %v\nstderr:\n%s", runErr, stderr.String())
			}
		})
	}

	var missing []string
	for _, form := range astStmtForms(t) {
		if !covered[form] {
			missing = append(missing, form)
		}
	}
	if len(missing) > 0 {
		t.Errorf("no corpus row reaches %s, so bind_stmt and check_stmt are never compared on %s.\n"+
			"    Add a row that contains one (the driver reports the forms it walked on its `# forms` line).",
			strings.Join(missing, ", "), pluralForms(len(missing)))
	}
}

func pluralForms(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}
