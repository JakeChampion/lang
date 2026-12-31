package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestSelfHostIRKindRegistry(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/ir_kind_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/ir_kind_run.fern", "ir_kind_run")

	const want = "kinds=582\n" +
		"failures=0\n" +
		"neg_ok=16\n" +
		"neg_failures=0\n" +
		"is_const const_i32=1 const_str=1 add=0\n" +
		"is_term return=1 br=1 exit=1 brif=0\n" +
		"is_fold add=1 div_s=1 ge_s=1 fadd=0\n" +
		"is_commute add=1 xor=1 sub=0 shl=0\n" +
		"tag_consistency ok=291 bad=0\n"
	cmd := runX86_64Bin(runner, bin)
	out, _ := cmd.Output()
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		t.Fatalf("ir_kind_run did not exit normally")
	}
	if got := string(out); got != want {
		t.Errorf("kind registry report mismatch:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
	if code := cmd.ProcessState.ExitCode(); code != 0 {
		t.Errorf("ir_kind_run exit code = %d, want 0 (total registry failures)", code)
	}
}

// kindVariant is the enum variant of the kind that the compiler prints as name.
func kindVariant(name, suffix string) string {
	var b strings.Builder
	for _, part := range strings.Split(name, "_") {
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String() + suffix
}

func compilerSource(t *testing.T, module string) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", module))
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

func TestSelfHostIROpConstructorTags(t *testing.T) {
	src := compilerSource(t, "ir.fern")
	ctor := regexp.MustCompile(`(?m)^(?:pub )?function op_(\w+)\([^)]*\): Op \{\s*return (?:Op \{\s*\.\.\.|counted\()?op0\((\w+Kind)\)`)
	matches := ctor.FindAllStringSubmatch(src, -1)
	if len(matches) < 200 {
		t.Fatalf("found %d op0 constructors in ir.fern, want at least 200 — the pattern no longer matches", len(matches))
	}
	for _, m := range matches {
		if want := kindVariant(m[1], "Kind"); m[2] != want {
			t.Errorf("op_%s builds %s, want %s", m[1], m[2], want)
		}
	}
	if n := len(regexp.MustCompile(`\bop0\(`).FindAllString(src, -1)); n != len(matches)+1 {
		t.Errorf("ir.fern has %d op0 uses but %d matched constructors (+ the definition): an unchecked call site", n, len(matches))
	}
}

// The compiler checks that kind_name covers each variant. This checks that
// each name agrees with its variant and that all_kinds lists each variant once.
func TestSelfHostIRKindNames(t *testing.T) {
	src := compilerSource(t, "ir.fern")
	section := func(pattern string) string {
		m := regexp.MustCompile(pattern).FindStringSubmatch(src)
		if m == nil {
			t.Fatalf("ir.fern has no %s", pattern)
		}
		return m[1]
	}
	variant := regexp.MustCompile(`\b\w+Kind\b`)
	missing := map[string]bool{}
	for _, v := range variant.FindAllString(section(`(?s)pub enum OpKind \{(.*?)\n\}`), -1) {
		missing[v] = v != "NoKind"
	}
	for _, m := range regexp.MustCompile(`(\w+Kind) => "(\w+)"`).FindAllStringSubmatch(section(`(?s)pub function kind_name\(.*?\{(.*?)\n\}`), -1) {
		if want := kindVariant(m[2], "Kind"); m[1] != want && m[1] != "NoKind" {
			t.Errorf("kind_name(%s) is %q, the name of %s", m[1], m[2], want)
		}
	}
	for _, v := range variant.FindAllString(section(`(?s)pub function all_kinds\(.*?\{(.*?)\n\}`), -1) {
		if !missing[v] {
			t.Errorf("all_kinds lists %s twice, or it is not a kind", v)
		}
		missing[v] = false
	}
	for v, absent := range missing {
		if absent {
			t.Errorf("all_kinds does not list %s", v)
		}
	}
}
