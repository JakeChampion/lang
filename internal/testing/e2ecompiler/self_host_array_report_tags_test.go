package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelfHostArrayReportReasonTags(t *testing.T) {
	groups := []struct {
		reasons, table, tag string
		tags                []string
	}{
		{"Fusion", "fusion_reasons", "fusion_tag", []string{
			"fused", "no-producer", "intermediate-shared", "control-flow-boundary",
			"effect-boundary", "element-fn-unresolved", "element-fn-effectful",
			"non-scalar", "result-escapes", "no-reduction-sink", "operator-outside-algebra", "disabled",
			"element-fn-may-abort",
		}},
		{"MapStorage", "map_storage_reasons", "map_storage_tag", []string{
			"guarded-reuse", "reuse-disabled", "shape-unsupported", "borrow-linked-result",
			"receiver-not-consumed-param", "receiver-still-live", "receiver-supplied",
			"element-fn-unresolved", "element-fn-captures", "element-fn-effectful", "aliased-arguments",
		}},
		{"Kernel", "kernel_reasons", "kernel_tag", []string{
			"scale-kernel", "disabled", "layout-unknown", "layout-strided", "layout-row-major",
			"element-fn-unresolved", "element-fn-captures", "element-not-literal-scale",
			"constructor-unavailable", "builtin-shadowed", "unsupported-operation", "unsupported-element-type",
			"outer-mul-kernel", "element-not-binary-multiply",
			"inner-mul-add-kernel", "element-not-binary-add",
		}},
		{"ScaleStorage", "scale_storage_reasons", "scale_storage_tag", []string{
			"guarded-reuse", "reuse-disabled", "receiver-borrowed", "receiver-still-live",
			"receiver-supplied", "borrow-linked-result", "builtin-shadowed", "shape-unsupported",
		}},
		{"Update", "update_reasons", "update_tag", []string{
			"sole-owner", "guarded", "receiver-still-live", "receiver-retained",
			"receiver-borrowed", "field-grow", "borrow-linked",
		}},
		{"Constructor", "constructor_reasons", "constructor_tag", []string{
			"reuse", "static", "no-donor", "shape-unsupported", "reuse-disabled",
		}},
	}
	var src strings.Builder
	src.WriteString("import \"./semarrayreport\";\nfunction main(): i32 {\n")
	for _, group := range groups {
		fmt.Fprintf(&src, "let %s = semarrayreport.%s();\n", group.table, group.table)
		fmt.Fprintf(&src, "if (%s.len() != %d) { return 1; }\n", group.table, len(group.tags))
		for ordinal, tag := range group.tags {
			fmt.Fprintf(&src, "if (%s[%d] != semarrayreport.%s.%s || semarrayreport.%s(%s[%d]) != %q) { print(%q); return 2; }\n",
				group.table, ordinal, group.reasons, variantOfTag(tag), group.tag, group.table, ordinal, tag, group.reasons+":"+tag)
		}
	}
	src.WriteString("return 0;\n}\n")
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "semarrayreport.fern")
	if err := os.WriteFile(filepath.Join(dir, "tags.fern"), []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "tags.fern", "tags")
	if out, err := runX86_64Bin(runner, bin).CombinedOutput(); err != nil {
		t.Fatalf("reason mapping: %v\n%s", err, out)
	}
}

func variantOfTag(tag string) string {
	var name strings.Builder
	for _, word := range strings.Split(tag, "-") {
		name.WriteString(strings.ToUpper(word[:1]) + word[1:])
	}
	return name.String()
}
