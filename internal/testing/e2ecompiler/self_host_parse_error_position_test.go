package e2ecompiler

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/parser"
)

// The probe parses every case in one interpreter run, because loading the
// parser closure costs far more than one parse. Each case's output ends
// with parseErrPosSep.
const parseErrPosProbe = `import "./lexer";
import "./parser"; import "./ast";
import "./asmcore";
import "./util";
function main(): i32 {
    let srcs: string[] = [%s];
    for src in srcs {
        let mod: ast.Module = parser.parse_module(lexer.tokenize(src));
        print(util.format_diags(asmcore.parse_unknown_errors_module(mod)));
        print("` + parseErrPosSep + `");
    }
    return 0;
}
`

const parseErrPosSep = "@@parse-probe-case@@"

// selfHostParseOutputs returns, for each source, what the self-host parser
// prints for it: its diagnostics and a newline.
func selfHostParseOutputs(t *testing.T, fernBin, stage string, srcs []string) []string {
	t.Helper()
	lits := make([]string, len(srcs))
	for i, src := range srcs {
		lits[i] = fernStringLit(src)
	}
	probe := filepath.Join(stage, "main.fern")
	if err := os.WriteFile(probe, []byte(fmt.Sprintf(parseErrPosProbe, strings.Join(lits, ", "))), 0o644); err != nil {
		t.Fatalf("write probe: %v", err)
	}
	var out, errb bytes.Buffer
	cmd := exec.Command(fernBin, "-interp", probe)
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("probe failed: %v\nstdout: %s\nstderr: %s", err, out.String(), errb.String())
	}
	parts := strings.Split(out.String(), parseErrPosSep+"\n")
	if len(parts) != len(srcs)+1 || parts[len(srcs)] != "" {
		t.Fatalf("probe printed %d case outputs for %d cases\nstdout: %s", len(parts)-1, len(srcs), out.String())
	}
	return parts[:len(srcs)]
}

var (
	selfHostDiagPos = regexp.MustCompile(`error\[(P\d+)\]: (.*) \((\d+):(\d+)\)`)
	nativeDiagPos   = regexp.MustCompile(`:(\d+):(\d+): error\[(P\d+)\]: (.*)`)
)

var parseErrPosCases = []struct {
	name string
	src  string
}{
	{"type-parameter-not-a-name", "function f[i32](x: i32): i32 {\n  return x;\n}\n"},
	{"nested-generic-function", "function main(): i32 {\n  function inner[T](y: T): T { return y; }\n  return 0;\n}\n"},
	{"missing-init-expression", "function main(): i32 {\n  let x: i32 = ;\n  return 0;\n}\n"},
	{"if-without-paren", "function main(): i32 {\n  if x > 1) { return 1; }\n  return 0;\n}\n"},
	{"nested-bad-punct", "function main(): i32 {\n  while (true) {\n    let y: i32 = @;\n  }\n  return 0;\n}\n"},
	{"assignment-in-let-init", "function main(): i32 {\n  let r = 0;\n  let a = r = 5;\n  return a;\n}\n"},
	{"assignment-in-condition", "function main(): i32 {\n  let r = 0;\n  while ((r = r + 1) < 3) { }\n  return r;\n}\n"},
	{"fstring-two-operands", "function main(): i32 {\n  let x = 5;\n  let y = 7;\n  let s = f\"[{x y}]\";\n  return 0;\n}\n"},
	{"fstring-comma-list", "function main(): i32 {\n  let x = 5;\n  let y = 7;\n  let s = f\"[{x, y}]\";\n  return 0;\n}\n"},
	{"fstring-stray-paren", "function main(): i32 {\n  let x = 5;\n  let s = f\"[{x)}]\";\n  return 0;\n}\n"},
	{"fstring-format-spec", "function main(): i32 {\n  let x = 5;\n  let s = f\"{x:04}\";\n  return 0;\n}\n"},
	{"fstring-nested-sentinel-then-trailing", "function main(): i32 {\n  let x = 5;\n  let s = f\"{x + @} {x y}\";\n  return 0;\n}\n"},
	{"fstring-placeholder-missing-type", "function main(): i32 {\n  let x = 5;\n  let s = f\"{(a: ) => a}\";\n  return 0;\n}\n"},
	{"pub-use-without-list", "pub use \"std/i32\";\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"pub-use-without-braces", "pub use \"std/i32\".to_string;\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"pub-use-empty-list", "pub use \"std/i32\".{};\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"pub-use-names-without-comma", "pub use \"./m\".{a b};\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"pub-use-leading-comma", "pub use \"./m\".{,a};\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"pub-use-list-at-eof", "pub use \"./m\".{a,"},
	{"pub-use-open-brace-at-eof", "pub use \"./m\".{"},
	{"pub-use-without-semicolon", "pub use \"./m\".{a}"},
	{"compound-in-chain-lead", "function main(): i32 {\n  let a = 0; let b = 0; let c = 0;\n  a += b = 1;\n  return a;\n}\n"},
	{"compound-in-chain-tail", "function main(): i32 {\n  let a = 0; let b = 0; let c = 0;\n  a = b += 5;\n  return a;\n}\n"},
	{"compound-in-chain-double", "function main(): i32 {\n  let a = 0; let b = 0; let c = 0;\n  a += b += 5;\n  return a;\n}\n"},
	{"compound-in-chain-deep", "function main(): i32 {\n  let a = 0; let b = 0; let c = 0;\n  a = b = c += 2;\n  return a;\n}\n"},
	{"assign-to-call-p003", "function main(): i32 {\n  foo() = 1;\n  return 0;\n}\n"},
	{"assign-to-literal-p003", "function main(): i32 {\n  42 = 1;\n  return 0;\n}\n"},
	{"chained-assign-inner-call-p003", "function foo(): i32 {\n  return 1;\n}\nfunction main(): i32 {\n  foo() = foo() = 1;\n  return 0;\n}\n"},
	{"chained-assign-middle-call-p003", "function foo(): i32 {\n  return 1;\n}\nfunction main(): i32 {\n  let x = 0;\n  x = foo() = 1;\n  return x;\n}\n"},
	{"chained-assign-outer-call-p003", "function main(): i32 {\n  let x = 0;\n  (x + 1) = x = 1;\n  return x;\n}\n"},
	{"compound-assign-to-binary-p003", "function main(): i32 {\n  let a = 1;\n  (a + 1) += 5;\n  return 0;\n}\n"},
	{"two-pipe-holes-p004", "function add(a: i32, b: i32): i32 {\n  return a + b;\n}\nfunction main(): i32 {\n  5 |> add(_, _);\n  return 0;\n}\n"},
	{"function-expression-p006", "function main(): i32 {\n  let f = function (x: i32): i32 { return x + 1; };\n  return f(41);\n}\n"},
	{"return-refused-paren", "function main(): i32 {\n  return (;\n}\n"},
	{"return-refused-paren-void", "function f(): void {\n  return (;\n}\nfunction main(): i32 {\n  f();\n  return 0;\n}\n"},
	{"return-refused-unary", "function main(): i32 {\n  return -;\n}\n"},
	{"return-refused-array", "function main(): i32 {\n  return [;\n}\n"},
	{"defer-refused-paren", "function main(): i32 {\n  defer (;\n  return 0;\n}\n"},
	{"errdefer-refused-paren", "function main(): i32 {\n  errdefer (;\n  return 0;\n}\n"},
	{"expr-stmt-refused-paren", "function main(): i32 {\n  (;\n  return 0;\n}\n"},
	{"lambda-return-refused-paren", "function main(): i32 {\n  let f = (): i32 => { return (; };\n  return f();\n}\n"},
	{"arrow-lambda-refused-body", "function main(): i32 {\n  let f = () => ;\n  return 0;\n}\n"},
	{"return-refused-fstring", "function main(): i32 {\n  return f\"{;}\";\n}\n"},
	{"array-refused-element", "function main(): i32 {\n  let x = [1, ;\n  return 0;\n}\n"},
	{"array-refused-nested-element", "function main(): i32 {\n  let x = [1 + ;\n  return 0;\n}\n"},
	{"call-refused-arg", "function main(): i32 {\n  let x = f(1, ;\n  return 0;\n}\n"},
	{"call-refused-named-arg", "function main(): i32 {\n  let x = f(a = ;\n  return 0;\n}\n"},
	{"index-refused", "function main(): i32 {\n  let x = a[;\n  return 0;\n}\n"},
	{"slice-refused-high", "function main(): i32 {\n  let x = a[1:;\n  return 0;\n}\n"},
	{"slice-refused-leading-colon", "function main(): i32 {\n  let x = a[:;\n  return 0;\n}\n"},
	{"struct-lit-refused-field", "struct Foo { x: i32 }\nfunction main(): i32 {\n  let x = Foo { x: ;\n  return 0;\n}\n"},
	{"struct-update-refused-field", "struct Foo { x: i32 }\nfunction main(): i32 {\n  let a = Foo { x: 1 };\n  let x = Foo { ...a, x: ;\n  return 0;\n}\n"},
	{"struct-update-refused-base", "struct Foo { x: i32 }\nfunction main(): i32 {\n  let x = Foo { ...(; ;\n  return 0;\n}\n"},
	{"struct-lit-missing-brace", "struct Foo { x: i32 }\nfunction main(): i32 {\n  let x = Foo { x: 1 ;\n  return 0;\n}\n"},
	{"float-let-annotation", "function main(): i32 {\n  let x: float = 1.0;\n  return 0;\n}\n"},
	{"float-generic-arg", "function f(x: Option[float]): i32 {\n  return 0;\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"float-bound-arg", "function f[T: Iterator[float]](x: T): T {\n  return x;\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"plus-outside-dyn-in-generic-arg", "trait A {}\nfunction f(x: Map[A + float, i32]): i32 {\n  return 0;\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"impl-names-float", "struct float { n: i32 }\nimpl float {\n  function get(): i32 { return 0; }\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"bound-assoc-pin", "trait Holder {\n  type Item;\n}\nfunction f[T: Holder[Item = i32]](x: T): i32 {\n  return 0;\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"array-missing-bracket", "function main(): i32 {\n  let x = [1 2];\n  return 0;\n}\n"},
	{"path-sep-call", "function main(): i32 {\n  return helpers::add5(10);\n}\n"},
	{"path-sep-const", "function main(): i32 {\n  let c = helpers::BONUS;\n  return c;\n}\n"},
	{"path-sep-type-keyword", "function main(): i32 {\n  let m = i32::MAX;\n  return 0;\n}\n"},
	{"path-sep-struct-literal", "function main(): i32 {\n  let b = m::Box { v: 1 };\n  return 0;\n}\n"},
	{"inherent-impl", "struct P { x: i32 }\nimpl P {\n  function (self: Self) get(): i32 { return self.x; }\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"generic-inherent-impl", "struct B[T] { v: T }\nimpl[T] B[T] {\n  function (self: Self) get(): T { return self.v; }\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"bound-path-sep", "function f[T: cmp::Ord](x: T): i32 {\n  return 0;\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"type-param-stray-token", "function f[T x](x: T): i32 {\n  return 0;\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"supertrait-path-sep", "trait A : cmp::Ord {\n  function (self: Self) f(): i32;\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"trait-stray-token", "trait A x {\n  function (self: Self) f(): i32;\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"call-missing-paren", "function f(a: i32, b: i32): i32 {\n  return a;\n}\nfunction main(): i32 {\n  return f(1\n  2);\n}\n"},
	{"index-missing-bracket", "function main(): i32 {\n  let a = [1, 2];\n  return a[0;\n}\n"},
	{"slice-missing-bracket", "function main(): i32 {\n  let a = [1, 2];\n  let b = a[0:1;\n  return 0;\n}\n"},
	{"struct-update-missing-brace", "struct Foo { x: i32 }\nfunction main(): i32 {\n  let a = Foo { x: 1 };\n  let b = Foo { ...a x: 2 };\n  return 0;\n}\n"},
	{"field-name-missing-after-dot", "function main(): i32 {\n  let a = 1;\n  a.;\n  return 0;\n}\n"},
	{"let-name-without-equals", "function main(): i32 {\n  let x 1;\n  return 0;\n}\n"},
	{"let-annotated-without-equals", "function main(): i32 {\n  let x: i32 1;\n  return 0;\n}\n"},
	{"struct-lit-field-name-missing", "struct P { a: i32 }\nfunction main(): i32 {\n  let p = P { 1 };\n  return 0;\n}\n"},
	{"struct-lit-colon-missing", "struct P { a: i32 }\nfunction main(): i32 {\n  let p = P { a 1 };\n  return 0;\n}\n"},
	{"for-paren-without-in", "function main(): i32 {\n  for (x of [1]) { }\n  return 0;\n}\n"},
	{"return-type-refused", "function f(): = {\n  return 0;\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"map-literal-in-if-let-source", "enum E { A(i32), B }\nfunction main(): i32 {\n  if let A(x) = Map { 1: 10 } { }\n  return 0;\n}\n"},
	{"for-paren-let-literal", "function main(): i32 {\n  for (let 1 in [1]) { }\n  return 0;\n}\n"},
	{"type-declaration", "struct A { x: i32 }\nstruct B { y: i32 }\ntype X = A | B;\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"empty-tuple-variant-payload", "function main(): i32 {\n  let r: Result[i32, string] = Ok(5);\n  match (r) {\n    Ok(()) => { return 1; },\n    Err(e) => { return 0; },\n  }\n}\n"},
	{"trait-item-receiver-default", "trait T {\n  function (self: Self = 1) m(): i32;\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"impl-item-receiver-default", "trait T {\n  function (self: Self) m(): i32;\n}\nstruct S { x: i32 }\nimpl T for S {\n  function (self: Self = 1) m(): i32 { return 1; }\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"impl-receiver-another-type", "trait Show {\n  function (self: Self) show(): string;\n}\nstruct P { x: i32 }\nstruct Q { y: string }\nimpl Show for P {\n  function (self: Q) show(): string { return \"q\"; }\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"impl-receiver-another-instance", "trait Size {\n  function (self: Self) size(): i32;\n}\nstruct Box[T] { v: T }\nimpl[T] Size for Box[T] {\n  function (own b: Box[i32]) size(): i32 { return 1; }\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
	{"impl-receiver-array-of-self", "trait Size {\n  function (self: Self) size(): i32;\n}\nstruct P { x: i32 }\nimpl Size for P {\n  function (self: Self[]) size(): i32 { return 1; }\n}\nfunction main(): i32 {\n  return 0;\n}\n"},
}

func TestSelfHostParseErrorPositions(t *testing.T) {
	fernBin := buildLangBinForInterp(t)
	stage := stageParseProbeTree(t)

	srcs := make([]string, len(parseErrPosCases))
	for i, tc := range parseErrPosCases {
		srcs[i] = tc.src
	}
	outs := selfHostParseOutputs(t, fernBin, stage, srcs)
	for i, tc := range parseErrPosCases {
		t.Run(tc.name, func(t *testing.T) {
			wantCode, wantLine, wantCol, wantMsg := nativeParsePos(t, fernBin, tc.src)
			got := outs[i]
			m := earliestSelfHostDiag(got)
			if m == nil {
				t.Fatalf("self-host raised no positioned parse diagnostic for this program\ngot: %q", got)
			}
			if m[1] != wantCode {
				t.Errorf("code %s, want native's %s\nself-host: %q", m[1], wantCode, got)
			}
			if m[3] == "0" {
				t.Errorf("self-host diagnostic has no position (line 0)\ngot: %q", got)
			}
			if m[3] != wantLine || m[4] != wantCol {
				t.Errorf("position %s:%s, want native's %s:%s\nself-host: %q", m[3], m[4], wantLine, wantCol, got)
			}
			if m[2] != wantMsg {
				t.Errorf("message %q, want native's %q", m[2], wantMsg)
			}
		})
	}
}

func earliestSelfHostDiag(out string) []string {
	var best []string
	bl, bc := 0, 0
	for _, m := range selfHostDiagPos.FindAllStringSubmatch(out, -1) {
		l, _ := strconv.Atoi(m[3])
		c, _ := strconv.Atoi(m[4])
		if best == nil || l < bl || l == bl && c < bc {
			best, bl, bc = m, l, c
		}
	}
	return best
}

func stageParseProbeTree(t *testing.T) string {
	t.Helper()
	stage := t.TempDir()
	for _, root := range []string{"lexer.fern", "parser.fern", "asmcore.fern", "util.fern"} {
		for _, p := range selfHostImportClosure(t, "../../../compiler", root) {
			base := filepath.Base(p)
			if _, err := os.Stat(filepath.Join(stage, base)); err == nil {
				continue
			}
			src, err := os.ReadFile(p)
			if err != nil {
				t.Fatalf("read %s: %v", p, err)
			}
			if err := os.WriteFile(filepath.Join(stage, base), src, 0o644); err != nil {
				t.Fatalf("stage %s: %v", base, err)
			}
		}
	}
	return stage
}

func TestSelfHostParseUnknownDiagSequence(t *testing.T) {
	fernBin := buildLangBinForInterp(t)
	stage := stageParseProbeTree(t)

	cases := []struct {
		name string
		src  string
		want string
	}{
		{"bare-return-clean",
			"function f(): void {\n  return;\n}\nfunction main(): i32 {\n  f();\n  return 0;\n}\n",
			""},
		{"var-init-sentinel",
			"function main(): i32 {\n  let x: i32 = ;\n  return 0;\n}\n",
			"error[P001]: expected an expression, got \";\" (2:16)"},
		{"refused-return-value",
			"function f(): void {\n  return (;\n}\nfunction main(): i32 {\n  f();\n  return 0;\n}\n",
			"error[P001]: expected an expression, got \";\" (2:11)\n" +
				"error[P001]: expected \")\" before the end of the input, to close the \"(\" at 2:10 (8:1)"},
		{"refused-arrow-lambda-body",
			"function main(): i32 {\n  let f = () => ;\n  return 0;\n}\n",
			"error[P001]: expected an expression, got \";\" (2:17)"},
		{"sentinel-nested-in-return",
			"function main(): i32 {\n  return 1 + ;\n}\n",
			"error[P001]: expected an expression, got \";\" (2:14)"},
		{"return-type-refused-one-error",
			"function f(): = {\n  return 0;\n}\nfunction main(): i32 {\n  return 0;\n}\n",
			"error[P001]: expected a type, got \"=\" (1:15)"},
		{"for-header-refused-one-error",
			"function main(): i32 {\n  let arr: i32[] = [1];\n  for in arr { let q = 1; }\n  return 0;\n}\n",
			"error[P001]: expected \"in\" after the `for` pattern (3:10)"},
		{"bare-if-head-needs-a-block",
			"function main(): i32 {\n  let n = 2;\n  if n > 1 return 1;\n  return 0;\n}\n",
			"error[P001]: expected \"{\", got \"return\" (3:12)"},
		{"bare-while-head-needs-a-block",
			"function main(): i32 {\n  let n = 2;\n  while n > 1 n -= 1;\n  return 0;\n}\n",
			"error[P001]: expected \"{\", got \"n\" (3:15)"},
		{"multi-error-two-fns-and-toplevel",
			"let g: i32 = ;\nfunction a(): i32 {\n  let x: i32 = ;\n  let y: i32 = @;\n  return 0;\n}\nfunction b(): i32 {\n  if x > 1) { return 1; }\n  return 1 + ;\n}\nfunction main(): i32 {\n  return a() + b() + g;\n}\n",
			"error[P001]: expected an expression, got \";\" (3:16)\n" +
				"error[P001]: expected an expression, got \"@\" (4:16)\n" +
				"error[P001]: expected \"{\", got \")\" (8:11)\n" +
				"error[P001]: expected \"function\", got \"let\" (1:1)"},
		{"missing-comma-between-expression-arms",
			"function main(): void {\n  let y = match (1) {\n    1 => \"one\"\n    _ => \"other\",\n  };\n  print(y);\n}\n",
			"error[P001]: expected \",\", got \"_\" (4:5)"},
		{"missing-comma-between-statement-arms",
			"enum E { A(i32), B }\nfunction main(): i32 {\n  match (A(1)) {\n    A(n) => { return n; }\n    B => { return 0; }\n  }\n  return 1;\n}\n",
			"error[P001]: expected \",\", got \"B\" (5:5)"},
		{"statement-fault-skips-to-its-end",
			"function main(): i32 {\n  let t = (1, 2);\n  let y = match (t) {\n    (1, b) => b\n    (_, _) => 0,\n  };\n  return y;\n}\n",
			"error[P001]: expected \"}\", got \"=>\" (5:12)"},
		{"end-of-input-in-a-block",
			"function main(): i32 {\n  return 1;\n",
			"error[P001]: expected \"}\" before the end of the input, to close the \"{\" at 1:22 (3:1)"},
		{"end-of-input-after-an-operator",
			"function main(): i32 {\n  let x = 1 +\n",
			"error[P001]: expected \"}\" before the end of the input, to close the \"{\" at 1:22 (3:1)"},
		{"end-of-input-in-an-array",
			"function main(): i32 { return [1, 2",
			"error[P001]: expected \"]\" before the end of the input, to close the \"[\" at 1:31 (1:36)"},
		{"end-of-input-in-a-call",
			"function main(): i32 { return f(1, 2",
			"error[P001]: expected \")\" before the end of the input, to close the \"(\" at 1:32 (1:37)"},
		{"end-of-input-in-parameters",
			"function f(",
			"error[P001]: expected \")\" before the end of the input, to close the \"(\" at 1:11 (1:12)"},
		{"end-of-input-in-match-arms",
			"function main(): i32 { match (1) { 1 => 2,",
			"error[P001]: expected \"}\" before the end of the input, to close the \"{\" at 1:34 (1:43)"},
		{"end-of-input-in-struct-fields",
			"struct S {\n  a: i32,\n",
			"error[P001]: expected \"}\" before the end of the input, to close the \"{\" at 1:10 (3:1)"},
		{"end-of-input-keeps-an-earlier-fault",
			"function main(): i32 {\n  if x > 1) { return 1;\n  return 2;\n}\n",
			"error[P001]: expected \"{\", got \")\" (2:11)\n" +
				"error[P001]: expected \"}\" before the end of the input, to close the \"{\" at 1:22 (5:1)"},
		{"end-of-input-with-no-bracket-open",
			"function f(): i32",
			"error[P001]: expected \"{\", got the end of the file (1:18)"},
		{"enum-at-the-end-of-input",
			"enum E",
			"error[P001]: expected \"{\", got the end of the file (1:7)"},
		{"enum-without-a-body",
			"enum E\nfunction main(): i32 { return 0; }\n",
			"error[P001]: expected \"{\", got \"function\" (2:1)"},
		{"struct-without-a-body",
			"struct S\nfunction main(): i32 { return 0; }\n",
			"error[P001]: expected \"{\", got \"function\" (2:1)"},
		{"enum-variants-without-a-brace",
			"enum E A, B }\nfunction main(): i32 { return 0; }\n",
			"error[P001]: expected \"{\", got \"A\" (1:8)"},
		{"function-without-a-body",
			"function f(): i32 return 1;\nfunction main(): i32 { return 0; }\n",
			"error[P001]: expected \"{\", got \"return\" (1:19)"},
		{"loop-without-a-block",
			"function main(): i32 { loop return 1; }\n",
			"error[P001]: expected \"{\", got \"return\" (1:29)"},
		{"for-without-a-block",
			"function main(): i32 { let xs = [1]; for x in xs return 1; return 0; }\n",
			"error[P001]: expected \"{\", got \"return\" (1:50)"},
		{"else-without-a-block",
			"function main(): i32 { if (true) { return 1; } else return 2; }\n",
			"error[P001]: expected \"{\", got \"return\" (1:53)"},
		{"paren-without-close",
			"function main(): i32 { let x = (1 + 2; let y = (3); return y; }\n",
			"error[P001]: expected \")\", got \";\" (1:38)\n" +
				"error[P001]: expected \")\" before the end of the input, to close the \"(\" at 1:32 (2:1)"},
		{"tuple-without-close",
			"function main(): i32 { let t = (1, 2; return 0; }\n",
			"error[P001]: expected \")\", got \";\" (1:37)\n" +
				"error[P001]: expected \")\" before the end of the input, to close the \"(\" at 1:32 (2:1)"},
		{"const-paren-without-close",
			"const N: i32 = (1 + 2;\nfunction main(): i32 { return N; }\n",
			"error[P001]: expected \")\", got \";\" (1:22)\n" +
				"error[P001]: expected \")\" before the end of the input, to close the \"(\" at 1:16 (3:1)"},
		{"parameters-without-close",
			"function f(a: i32, b: i32 { return a; }\nfunction main(): i32 { return 0; }\n",
			"error[P001]: expected \")\", got \"{\" (1:27)\n" +
				"error[P001]: expected \")\" before the end of the input, to close the \"(\" at 1:11 (3:1)"},
		{"default-closes-the-wrong-paren",
			"function f(a: i32 = (1 + 2): i32 { return a; }",
			"error[P001]: expected \")\", got \":\" (1:28)\n" +
				"error[P001]: expected \")\" before the end of the input, to close the \"(\" at 1:11 (1:47)"},
		{"pub-use-empty-list-without-semicolon",
			"pub use \"./m\".{}",
			"error[P001]: expected \";\", got the end of the file (1:17)"},
		{"path-sep-chain",
			"function main(): i32 {\n  return helpers::add5(10).x;\n}\n",
			"error[P001]: `::` is not a path separator; write `.` (2:17)"},
		{"inherent-impl-alone",
			"struct P { x: i32 }\nimpl P {\n  function (self: Self) get(): i32 { return self.x; }\n}\nfunction main(): i32 {\n  return 0;\n}\n",
			"error[P001]: `impl P` needs a trait, as in `impl cmp.Eq for P`; declare a method as `function (self: P) name(…)` and a constructor as a plain function (2:6)"},
		{"generic-inherent-impl-message",
			"struct B[T] { v: T }\nimpl[T] B[T] {\n  function (self: B[T]) get(): T { return self.v; }\n}\nfunction main(): i32 {\n  return 0;\n}\n",
			"error[P001]: `impl B[T]` needs a trait, as in `impl cmp.Eq for B[T]`; declare a method as `function (self: B[T]) name(…)` and a constructor as a plain function (2:9)"},
		{"defer-action-sentinel",
			"function main(): i32 {\n  defer print(;);\n  return 0;\n}\n",
			"error[P001]: expected an expression, got \";\" (2:15)\n" +
				"error[P001]: expected an expression, got \")\" (2:16)"},
		{"lambda-body-sentinel",
			"function main(): i32 {\n  let f = (): i32 => { let z: i32 = ;; return 0; };\n  return f();\n}\n",
			"error[P001]: expected an expression, got \";\" (2:37)\n" +
				"error[P001]: expected an expression, got \";\" (2:38)"},
		{"param-default-sentinel",
			"function f(x: i32 = ;): i32 {\n  return x;\n}\nfunction main(): i32 {\n  return 0;\n}\n",
			"error[P001]: expected an expression, got \";\" (1:21)"},
		{"param-default-nested-sentinel",
			"function f(x: i32 = 1 + ;): i32 {\n  return x;\n}\nfunction main(): i32 {\n  return 0;\n}\n",
			"error[P001]: expected an expression, got \";\" (1:25)"},
		{"param-default-two-params",
			"function f(a: i32 = 1, b: i32 = @): i32 {\n  return a + b;\n}\nfunction main(): i32 {\n  return 0;\n}\n",
			"error[P001]: expected an expression, got \"@\" (1:33)"},
		{"param-default-clean",
			"function f(x: i32 = 41): i32 {\n  return x;\n}\nfunction main(): i32 {\n  return f();\n}\n",
			""},
		{"float-range-p002",
			"function main(): i32 {\n  let big: f64 = 1e999;\n  return 0;\n}\n",
			"error[P002]: invalid float literal \"1e999\": value out of range (2:18)"},
		{"malformed-fn-decl",
			"function (): i32 {\n  return 1;\n}\nfunction main(): i32 {\n  return 0;\n}\n",
			"error[P001]: expected a name, got \"(\" (1:10)"},
		{"own-code-p003-p004-p006",
			"function add(a: i32, b: i32): i32 {\n  return a + b;\n}\nfunction main(): i32 {\n  42 = 1;\n  5 |> add(_, _);\n  let f = function (x: i32): i32 { return x; };\n  return 0;\n}\n",
			"error[P003]: left-hand side of assignment is not assignable (5:6)\n" +
				"error[P004]: at most one `_` placeholder in a piped call (6:15)\n" +
				"error[P006]: `function` introduces a named declaration; write an anonymous function as an arrow lambda — `(x: T): R => …` (7:11)"},
		{"p006-skips-the-retired-function",
			"function main(): i32 {\n  let k = (function (): i32 { return 7; })();\n  return k;\n}\n",
			"error[P006]: `function` introduces a named declaration; write an anonymous function as an arrow lambda — `(x: T): R => …` (2:12)"},
		{"fstring-trailing-tokens-once-per-fstring",
			"function main(): i32 {\n  let x = 5;\n  let y = 7;\n  let s = f\"[{x y}] [{x, y}] [{x)}]\";\n  let t = f\"{x} {x:04}\";\n  return 0;\n}\n",
			"error[P001]: f-string interpolation: unexpected trailing tokens after expression (4:17)\n" +
				"error[P001]: f-string interpolation: unexpected trailing tokens after expression (5:19)"},
		{"fstring-placeholder-type-error",
			"function main(): i32 {\n  let x = 5;\n  let s = f\"{x as}\";\n  return 0;\n}\n",
			"error[P001]: expected a type, got the end of the file (3:18)"},
		{"fstring-type-error-placeholder-ends-fstring",
			"function main(): i32 {\n  let x = 5;\n  let s = f\"{x as} {x as}\";\n  let t = f\"{x as} {x y}\";\n  return 0;\n}\n",
			"error[P001]: expected a type, got the end of the file (3:18)\n" +
				"error[P001]: expected a type, got the end of the file (4:18)"},
		{"fstring-nested-sentinel-placeholder-ends-fstring",
			"function main(): i32 {\n  let x = 5;\n  let s = f\"{x + @} {x y}\";\n  return 0;\n}\n",
			"error[P001]: expected an expression, got \"@\" (3:18)"},
		{"fstring-placeholders-clean",
			"function main(): i32 {\n  let s = \"ab\";\n  let t = f\"{s.repeat(s.len()).repeat(2).len()} {\"}{\".len()} {\"a{b}c\".index_of(\"}\")} [{f\"{s}\"}]\";\n  return 0;\n}\n",
			""},
	}

	srcs := make([]string, len(cases))
	for i, tc := range cases {
		srcs[i] = tc.src
	}
	outs := selfHostParseOutputs(t, fernBin, stage, srcs)
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.TrimRight(outs[i], "\n")
			if got != tc.want {
				t.Errorf("diagnostic sequence:\n%s\nwant:\n%s\n"+
					"    A change here means the pre-check's emission order, count, text or\n"+
					"    position moved. Decide whether the new sequence is right, then move\n"+
					"    this row.", got, tc.want)
			}
		})
	}
}

func nativeParsePos(t *testing.T, fernBin, src string) (code, line, col, msg string) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "prog.fern")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatalf("write native case: %v", err)
	}
	var errb bytes.Buffer
	cmd := exec.Command(fernBin, "-check", p)
	cmd.Stderr = &errb
	_ = cmd.Run()
	m := nativeDiagPos.FindStringSubmatch(errb.String())
	if m == nil {
		t.Fatalf("native raised no positioned parse diagnostic for this program, so it cannot serve as the oracle\nstderr: %s", errb.String())
	}
	return m[3], m[1], m[2], m[4]
}

func fernStringLit(src string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`)
	return `"` + r.Replace(src) + `"`
}

func TestSelfHostCheckParseGatesLeadWithPositionX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "fern.fern")
	driver := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	fernBin := buildLangBinForInterp(t)
	lead := regexp.MustCompile(`^(?:[^:\s]+:)?(\d+):(\d+): error\[(P\d+)\]: `)
	for _, tc := range parseErrPosCases {
		t.Run(tc.name, func(t *testing.T) {
			wantCode, wantLine, wantCol, _ := nativeParsePos(t, fernBin, tc.src)
			p := filepath.Join(t.TempDir(), "prog.fern")
			if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			var errb bytes.Buffer
			cmd := runX86_64Bin(runner, driver, "-check", p)
			cmd.Stderr = &errb
			if err := cmd.Run(); err == nil {
				t.Fatalf("self-host -check accepted the program")
			}
			m := lead.FindStringSubmatch(errb.String())
			if m == nil {
				t.Fatalf("-check did not lead with the position\nstderr: %q", errb.String())
			}
			if m[1] != wantLine || m[2] != wantCol || m[3] != wantCode {
				t.Errorf("%s at %s:%s, want native's %s at %s:%s\nstderr: %q", m[3], m[1], m[2], wantCode, wantLine, wantCol, errb.String())
			}
		})
	}
}

func TestSelfHostStatementTerminators(t *testing.T) {
	fernBin := buildLangBinForInterp(t)
	stage := stageParseProbeTree(t)

	cases := []struct {
		name string
		src  string
		want string
	}{
		{"break-with-value", "function main(): i32 { while (true) { break 5; } return 0; }\n",
			`error[P001]: expected ";", got "5" (1:45)`},
		{"continue-with-value", "function main(): i32 { while (false) { continue 5; } return 0; }\n",
			`error[P001]: expected ";", got "5" (1:49)`},
		{"break-before-brace", "function main(): i32 { while (true) { break } return 0; }\n",
			`error[P001]: expected ";", got "}" (1:45)`},
		{"return-before-brace", "function main(): i32 { return 0 }\n",
			`error[P001]: expected ";", got "}" (1:33)`},
		{"let", "function main(): i32 { let x: i32 = 1 return x; }\n",
			`error[P001]: expected ";", got "return" (1:39)`},
		{"assign", "function main(): i32 { let x: i32 = 1; x = 2 return x; }\n",
			`error[P001]: expected ";", got "return" (1:46)`},
		{"compound-assign", "function main(): i32 { let x: i32 = 1; x += 2 return x; }\n",
			`error[P001]: expected ";", got "return" (1:47)`},
		{"compound-in-chain", "function main(): i32 { let a = 0; let b = 0; a = b += (1; 2); return a; }\n",
			`error[P001]: a compound assignment stands alone: it cannot be part of an assignment chain (1:52)`},
		{"expression-statement", "function f(): void { }\nfunction main(): i32 { f() return 0; }\n",
			`error[P001]: expected ";", got "return" (2:28)`},
		{"tuple-destructure", "function main(): i32 { let (a, b) = (1, 2) return a + b; }\n",
			`error[P001]: expected ";", got "return" (1:44)`},
		{"const", "const K: i32 = 1\nfunction main(): i32 { return K; }\n",
			`error[P001]: expected ";", got "function" (2:1)`},
		{"import", "import \"std/i32\"\nfunction main(): i32 { return 0; }\n",
			`error[P001]: expected ";", got "function" (2:1)`},
		{"tuple-type-trailing-comma", "function main(): i32 { let o: Option[(i32, i32,)] = None; return 0; }\n",
			`error[P001]: expected a type, got ")" (1:48)`},
		{"defer-block-trailing-assign", "function main(): i32 { let r: i32 = 0; defer { r = 2 } return r; }\n",
			`error[P001]: expected ";", got "}" (1:54)`},
		{"defer-block-match-statement-clean", "function main(): i32 { let r: i32 = 0; let c: i32 = 1; defer { match (c) { 1 => { r = 2; }, _ => {} } } return r; }\n", ""},
		{"defer-block-trailing-let", "function main(): i32 { defer { let z: i32 = 1 } return 0; }\n",
			`error[P001]: expected ";", got "}" (1:47)`},
		{"bare-return-clean", "function f(): void { return; }\nfunction main(): i32 { f(); return 0; }\n", ""},
		{"three-part-for", "function main(): i32 { let t: i32 = 0; for (let i: i32 = 0; i < 3; i = i + 1) { t = t + i; } return t; }\n",
			"error[P001]: Fern has no three-part `for (init; cond; step)`. Write `for i in lo..hi { … }` or a `while` loop (1:44)"},
		{"refused-expression-one-error", "function main(): i32 { let x: i32 = 1; return x +; }\n",
			"error[P001]: expected an expression, got \";\" (1:50)"},
	}
	srcs := make([]string, len(cases))
	for i, tc := range cases {
		srcs[i] = tc.src
	}
	outs := selfHostParseOutputs(t, fernBin, stage, srcs)
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, goErr := parser.Parse(tc.src)
			if (goErr != nil) != (tc.want != "") {
				t.Fatalf("the Go parser's verdict (%v) disagrees with the row", goErr)
			}
			if got := strings.TrimSpace(outs[i]); got != tc.want {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}
